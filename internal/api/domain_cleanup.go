package api

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

var cleanupLock sync.Mutex

func (s *Server) flushDomainCleanup(ctx context.Context, user string) error {
	cleanupLock.Lock()
	defer cleanupLock.Unlock()
	rows, err := s.store.Reader.QueryContext(ctx, `SELECT domain_id,name,kind FROM pending_domain_cleanup WHERE ?='' OR user_id=?`, user, user)
	if err != nil {
		return err
	}
	defer rows.Close()
	type record struct{ id, name, kind string }
	var jobs []record
	for rows.Next() {
		var r record
		if err = rows.Scan(&r.id, &r.name, &r.kind); err != nil {
			return err
		}
		jobs = append(jobs, r)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(jobs) == 0 {
		return nil
	}
	for _, job := range jobs {
		var exists bool
		if err = s.store.Reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM domains WHERE name=?)", job.name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		for _, file := range []string{filepath.Join("caddy", "sites", job.name+".caddy"), filepath.Join("dns", "zones", job.name+".db")} {
			if err = os.Remove(filepath.Join(s.cfg.DataDir, file)); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
		if job.kind == "subdomain" {
			s.hostingSvc.RemoveHostnameFromCloudflare(ctx, job.name)
		}
	}
	if err = webstack.ReloadCaddyMain(ctx, s.cfg.DataDir, s.resolveLiveCaddyBinary()); err != nil {
		return err
	}
	for _, job := range jobs {
		if _, err = s.store.Writer.ExecContext(ctx, "DELETE FROM pending_domain_cleanup WHERE domain_id=?", job.id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) retryDomainCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.flushDomainCleanup(ctx, "")
		}
	}
}
