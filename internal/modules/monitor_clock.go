package modules

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

// Periodic checks use the managed domain, not previously submitted ad-hoc URLs.
// Resolve at dial time and use the vetted address for that connection only.
func monitorClient() *http.Client {
	return &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil || port != "80" && port != "443" {
				return nil, errors.New("invalid monitor destination")
			}
			ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			var dialer net.Dialer
			for _, ip := range ips {
				ip = ip.Unmap()
				if !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) {
					continue
				}
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
			}
			return nil, errors.New("no reachable public address")
		}},
	}
}

func (h *HostingService) SetMonitorEnabled(ctx context.Context, d *core.Domain, enabled bool) error {
	_, err := h.store.Writer.ExecContext(ctx, `INSERT INTO domain_monitors(domain_id,enabled,check_url) VALUES(?,?,?)
 ON CONFLICT(domain_id) DO UPDATE SET enabled=excluded.enabled,check_url=excluded.check_url`, d.ID, enabled, defaultCheckURL(d))
	return err
}

func (h *HostingService) runMonitorClock(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			h.checkDueDomains(ctx, now, monitorClient())
		}
	}
}

func (h *HostingService) checkDueDomains(ctx context.Context, now time.Time, client *http.Client) {
	svc := core.NewService(h.store, h.vault)
	for _, m := range h.ListDomainMonitors(ctx) {
		if ctx.Err() != nil {
			return
		}
		last, _ := time.Parse(time.RFC3339, m.LastCheckedAt)
		if !m.Enabled || now.Sub(last) < 5*time.Minute {
			continue
		}
		d, err := svc.GetDomain(ctx, m.DomainID)
		if err != nil || d == nil {
			continue
		}
		owner, err := svc.GetUserByID(ctx, d.UserID)
		if err != nil || owner.Status != "active" {
			continue
		}
		_, _ = h.checkDomainHealth(ctx, d, defaultCheckURL(d), client)
	}
}
