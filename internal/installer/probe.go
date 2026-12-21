package installer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Launch the exact staged executable with its own data directory, without
// migrating the live DB or checking the currently running service by mistake.
func probeCandidate(ctx context.Context, path, expected string) error {
	temp, err := os.MkdirTemp("", "tulpar-update-check-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr := listener.Addr().String()
	_, port, err := net.SplitHostPort(addr)
	listener.Close()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "serve", "--dev", "--sandbox", "--host", "127.0.0.1", "--port", port, "--data-dir", temp)
	cmd.Dir = temp
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("start candidate: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	defer func() { cancel(); <-done }()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("candidate health: %w", ctx.Err())
		case err := <-done:
			return errors.Join(errors.New("candidate exited before ready"), err)
		case <-ticker.C:
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/api/v1/health", nil)
			if err != nil {
				return err
			}
			resp, err := client.Do(req)
			if err != nil {
				continue
			}
			var result struct {
				Product, Version string
				Sandbox          bool
				DB               string `json:"db_status"`
				Vault            string `json:"vault_status"`
			}
			err = json.NewDecoder(resp.Body).Decode(&result)
			resp.Body.Close()
			if err != nil || resp.StatusCode != 200 || !result.Sandbox || result.Product != "TulparOS" || result.DB != "ok" || result.Vault != "ok" || result.Version == "" {
				return errors.New("candidate failed sandbox readiness")
			}
			if expected != "" && strings.TrimPrefix(result.Version, "v") != strings.TrimPrefix(expected, "v") {
				return errors.New("candidate release version mismatch")
			}
			return nil
		}
	}
}
