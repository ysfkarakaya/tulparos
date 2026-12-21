package modules

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
)

type DDNSConfig struct {
	DomainID     string `json:"domain_id"`
	Enabled      bool   `json:"enabled"`
	Provider     string `json:"provider"`
	LastIP       string `json:"last_ip"`
	IntervalSec  int    `json:"interval_sec"`
	LastChecked  string `json:"last_checked"`
	UpdatedCount int    `json:"updated_count"`
	LastError    string `json:"last_error"`
}

func (h *HostingService) GetDDNSConfig(ctx context.Context, id string) (*DDNSConfig, error) {
	if id == "" {
		return nil, errors.New("select a DNS zone")
	}
	cfg := DDNSConfig{DomainID: id, IntervalSec: 300, Provider: "local"}
	err := h.store.Reader.QueryRowContext(ctx, `SELECT enabled, last_ip, interval_sec, last_checked, updated_count, last_error FROM domain_ddns WHERE domain_id=?`, id).Scan(&cfg.Enabled, &cfg.LastIP, &cfg.IntervalSec, &cfg.LastChecked, &cfg.UpdatedCount, &cfg.LastError)
	if errors.Is(err, sql.ErrNoRows) {
		return &cfg, nil
	}
	return &cfg, err
}

func (h *HostingService) SaveDDNSConfig(ctx context.Context, id string, enabled bool, interval int) (*DDNSConfig, error) {
	if interval == 0 {
		interval = 300
	}
	if id == "" || interval < 60 || interval > 86400 {
		return nil, errors.New("invalid zone or interval")
	}
	_, err := h.store.Writer.ExecContext(ctx, `INSERT INTO domain_ddns(domain_id, enabled, interval_sec) VALUES(?,?,?)
	ON CONFLICT(domain_id) DO UPDATE SET enabled=excluded.enabled,interval_sec=excluded.interval_sec`, id, enabled, interval)
	if err != nil {
		return nil, err
	}
	return h.GetDDNSConfig(ctx, id)
}

func (h *HostingService) SyncDDNSIP(ctx context.Context, id, currentIP string) (int, *DDNSConfig, error) {
	ip := net.ParseIP(strings.TrimSpace(currentIP))
	if id == "" || ip.To4() == nil || !ip.IsGlobalUnicast() {
		return 0, nil, errors.New("select a zone and a valid unicast IPv4 address")
	}
	d, err := core.NewService(h.store, h.vault).GetDomain(ctx, id)
	if err != nil {
		return 0, nil, err
	}
	tx, err := h.store.Writer.BeginTx(ctx, nil)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE dns_records SET value=? WHERE domain_id=? AND record_type='A' AND name IN ('@','www') AND value<>?`, ip.String(), id, ip.String())
	if err != nil {
		return 0, nil, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, nil, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO domain_ddns(domain_id,last_ip,last_checked,updated_count) VALUES(?,?,?,?)
	ON CONFLICT(domain_id) DO UPDATE SET last_ip=excluded.last_ip,last_checked=excluded.last_checked,updated_count=domain_ddns.updated_count+excluded.updated_count,last_error=''`, id, ip.String(), time.Now().UTC().Format(time.RFC3339), n)
	if err != nil {
		return 0, nil, err
	}
	if err = tx.Commit(); err != nil {
		return 0, nil, err
	}
	if err = h.SyncDomainZoneFile(ctx, filepath.Dir(h.backupsDir), d); err != nil {
		h.recordDDNSError(ctx, id, err)
		return int(n), nil, err
	}
	cfg, err := h.GetDDNSConfig(ctx, id)
	return int(n), cfg, err
}

func (h *HostingService) recordDDNSError(ctx context.Context, id string, err error) {
	_, _ = h.store.Writer.ExecContext(ctx, "UPDATE domain_ddns SET last_error=?, last_checked=? WHERE domain_id=?", err.Error(), time.Now().UTC().Format(time.RFC3339), id)
}

func (h *HostingService) runDDNS(ctx context.Context, now time.Time, getIP func() (string, error)) {
	rows, err := h.store.Reader.QueryContext(ctx, `SELECT domain_id FROM domain_ddns WHERE enabled=1 AND (last_checked='' OR unixepoch(last_checked)+interval_sec<=?)`, now.Unix())
	if err != nil {
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	if len(ids) == 0 {
		return
	}
	ip, err := getIP()
	for _, id := range ids {
		cfg, e := h.GetDDNSConfig(ctx, id)
		if e != nil || !cfg.Enabled {
			continue
		}
		if err != nil {
			h.recordDDNSError(ctx, id, err)
			continue
		}
		if _, _, e = h.SyncDDNSIP(ctx, id, ip); e != nil {
			h.recordDDNSError(ctx, id, e)
		}
	}
}

func (h *HostingService) watchDDNS(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			h.runDDNS(ctx, now, func() (string, error) {
				m, err := osadapter.NewNative().CollectMetrics(ctx)
				return m.LocalIP, err
			})
		}
	}
}
