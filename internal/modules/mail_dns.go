package modules

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"github.com/google/uuid"
	"github.com/ysfkarakaya/tulparos/internal/core"
	"net"
	"strings"
	"time"
)

const defaultSelector = "default._domainkey"
const oldPlaceholder = "v=DKIM1; k=rsa; p=TulparOSManagedKeyPlaceholder"

func (h *HostingService) applyZone(ctx context.Context, d *core.Domain, template []DNSRecord) error {
	tx, err := h.store.Writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var custom int
	err = tx.QueryRowContext(ctx, `SELECT count(*) FROM dns_records WHERE domain_id=? AND lower(rtrim(name,'.')) IN (?,?) AND record_type IN ('CNAME','TXT') AND value<>?`, d.ID, defaultSelector, defaultSelector+"."+strings.ToLower(d.Name), oldPlaceholder).Scan(&custom)
	if err != nil {
		return err
	}
	var generatedKey *rsa.PrivateKey
	if custom == 0 {
		if h.vault == nil {
			return errors.New("DKIM vault unavailable")
		}
		var enc string
		var key *rsa.PrivateKey
		err = tx.QueryRowContext(ctx, "SELECT private_enc FROM domain_dkim WHERE domain_id=?", d.ID).Scan(&enc)
		if errors.Is(err, sql.ErrNoRows) {
			key, err = rsa.GenerateKey(rand.Reader, 2048)
			if err != nil {
				return err
			}
			enc, err = h.vault.Encrypt(base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(key)))
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "INSERT INTO domain_dkim(domain_id,private_enc) VALUES(?,?)", d.ID, enc)
			if err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			raw, e := h.vault.Decrypt(enc)
			if e != nil {
				return e
			}
			der, e := base64.StdEncoding.DecodeString(raw)
			if e != nil {
				return e
			}
			key, err = x509.ParsePKCS1PrivateKey(der)
			if err != nil {
				return err
			}
		}
		generatedKey = key
		der, e := x509.MarshalPKIXPublicKey(&key.PublicKey)
		if e != nil {
			return e
		}
		template = append(template, DNSRecord{RecordType: "TXT", Name: defaultSelector, Value: "v=DKIM1; k=rsa; p=" + base64.StdEncoding.EncodeToString(der), TTL: 3600})
	}
	// Remove only the known synthetic value written by older panel templates.
	if _, err = tx.ExecContext(ctx, "DELETE FROM dns_records WHERE domain_id=? AND record_type='TXT' AND name=? AND value=?", d.ID, defaultSelector, oldPlaceholder); err != nil {
		return err
	}
	for _, r := range template {
		_, err = tx.ExecContext(ctx, `INSERT INTO dns_records(id,domain_id,record_type,name,value,ttl,priority)
 SELECT ?,?,?,?,?,?,? WHERE NOT EXISTS(SELECT 1 FROM dns_records WHERE domain_id=? AND record_type=? AND lower(name)=lower(?) AND value=?)`, uuid.NewString(), d.ID, r.RecordType, r.Name, r.Value, r.TTL, r.Priority, d.ID, r.RecordType, r.Name, r.Value)
		if err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if generatedKey != nil {
		pemBytes := pem.EncodeToMemory(&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(generatedKey),
		})
		_, _ = h.SyncDKIMToStalwart(ctx, d.Name, "default", string(pemBytes))
	}
	return nil
}

func dkimKey(txt string) string {
	fields := map[string]string{}
	for _, part := range strings.Split(strings.Trim(txt, " \""), ";") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		k = strings.ToLower(strings.TrimSpace(k))
		if _, dup := fields[k]; !ok || dup {
			return ""
		}
		fields[k] = strings.TrimSpace(v)
	}
	if v, ok := fields["v"]; ok && v != "DKIM1" {
		return ""
	}
	data, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(fields["p"]), ""))
	if err != nil {
		return ""
	}
	switch fields["k"] {
	case "ed25519":
		if len(data) != 32 {
			return ""
		}
	case "", "rsa":
		pub, err := x509.ParsePKIXPublicKey(data)
		key, ok := pub.(*rsa.PublicKey)
		if err != nil || !ok || key.N.BitLen() < 1024 {
			return ""
		}
	default:
		return ""
	}
	return base64.StdEncoding.EncodeToString(data)
}
func localDKIM(records []DNSRecord, domain string) (string, string) {
	keys := map[string]string{}
	for _, r := range records {
		name := strings.TrimSuffix(strings.ToLower(strings.TrimSuffix(r.Name, ".")), "."+strings.ToLower(domain))
		if r.RecordType != "TXT" || !strings.HasSuffix(name, "._domainkey") || len(name) <= len("._domainkey") {
			continue
		}
		if _, dup := keys[name]; dup {
			keys[name] = ""
		} else {
			keys[name] = dkimKey(r.Value)
		}
	}
	if keys[defaultSelector] != "" {
		return defaultSelector, keys[defaultSelector]
	}
	selected := ""
	for name, key := range keys {
		if key != "" && (selected == "" || name < selected) {
			selected = name
		}
	}
	return selected, keys[selected]
}

type txtLookup func(context.Context, string) ([]string, error)

func checkPublishedDKIM(ctx context.Context, host, key string, lookup txtLookup) string {
	answers, err := lookup(ctx, host)
	if err != nil {
		var e *net.DNSError
		if errors.As(err, &e) && e.IsNotFound {
			return "missing"
		}
		return "unavailable"
	}
	if len(answers) == 0 {
		return "missing"
	}
	if len(answers) == 1 && key != "" && dkimKey(answers[0]) == key {
		return "matched"
	}
	return "mismatch"
}
func (h *HostingService) CheckPublishedDKIM(ctx context.Context, d *core.Domain) string {
	if h.sandbox {
		return "sandbox"
	}
	records, err := h.ListDNSRecords(ctx, d.ID)
	if err != nil {
		return "unavailable"
	}
	selector, key := localDKIM(records, d.Name)
	if key == "" {
		return "invalid"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return checkPublishedDKIM(ctx, selector+"."+strings.TrimSuffix(d.Name, ".")+".", key, net.DefaultResolver.LookupTXT)
}
