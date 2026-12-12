package modules

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"net"
	"strings"
	"testing"
)

func TestDomainDKIM(t *testing.T) {
	h, _, d := schedulerFixture(t)
	ctx := t.Context()
	rec := DNSRecord{DomainID: d.ID, RecordType: "TXT", Name: defaultSelector, Value: oldPlaceholder}
	if _, err := h.AddDNSRecord(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if h.MailHealthCheck(ctx, d)["dkim_ok"] != false {
		t.Fatal("placeholder accepted")
	}
	apply := func() []DNSRecord {
		records, err := h.ApplyDefaultDNSTemplate(ctx, d, "192.0.2.1")
		if err != nil {
			t.Fatal(err)
		}
		return records
	}
	first := apply()
	selector, key := localDKIM(first, d.Name)
	if selector != defaultSelector || key == "" {
		t.Fatal("missing key")
	}
	other := apply()
	if _, second := localDKIM(other, d.Name); len(other) != len(first) || key != second {
		t.Fatal("template changed key or duplicated records")
	}
	var enc string
	if err := h.store.Reader.QueryRow("SELECT private_enc FROM domain_dkim WHERE domain_id=?", d.ID).Scan(&enc); err != nil {
		t.Fatal(err)
	}
	raw, err := h.vault.Decrypt(enc)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := base64.StdEncoding.DecodeString(raw)
	priv, err := x509.ParsePKCS1PrivateKey(der)
	if err != nil || priv.N.BitLen() != 2048 {
		t.Fatal("invalid key")
	}
	pub, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if base64.StdEncoding.EncodeToString(pub) != key {
		t.Fatal("wrong private key")
	}
	zone, err := h.ExportBINDZone(ctx, d)
	if err != nil || strings.Contains(zone, raw) || !strings.Contains(zone, `" "`) || !strings.Contains(strings.ReplaceAll(zone, `" "`, ""), key) {
		t.Fatal("invalid TXT export")
	}
	if h.CheckPublishedDKIM(ctx, d) != "sandbox" {
		t.Fatal("sandbox made external query")
	}
	for _, test := range []struct {
		answers []string
		err     error
		want    string
	}{
		{[]string{"v=DKIM1; p=" + key}, nil, "matched"},
		{[]string{"v=DKIM1; p="}, nil, "mismatch"},
		{[]string{"p=" + key, "p=" + key}, nil, "mismatch"},
		{nil, &net.DNSError{IsNotFound: true}, "missing"},
		{nil, context.DeadlineExceeded, "unavailable"},
	} {
		got := checkPublishedDKIM(ctx, "default._domainkey.test.", key, func(context.Context, string) ([]string, error) { return test.answers, test.err })
		if got != test.want {
			t.Fatal(got)
		}
	}
	for _, r := range first {
		if r.Name == defaultSelector {
			if err = h.DeleteDNSRecord(ctx, r.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, again := localDKIM(apply(), d.Name); again != key {
		t.Fatal("lost original key")
	}
}
func TestTemplatePreservesCustomDKIM(t *testing.T) {
	h, _, d := schedulerFixture(t)
	ctx := t.Context()
	if _, err := h.AddDNSRecord(ctx, DNSRecord{DomainID: d.ID, RecordType: "CNAME", Name: defaultSelector, Value: "selector.provider.test."}); err != nil {
		t.Fatal(err)
	}
	records, err := h.ApplyDefaultDNSTemplate(ctx, d, "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range records {
		if r.Name == defaultSelector {
			n++
			if r.Value != "selector.provider.test." {
				t.Fatal("custom DKIM overwritten")
			}
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
}
