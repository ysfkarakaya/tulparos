package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

func TestV040LiveCaddyPHPZoneAndPMARouting(t *testing.T) {
	srv, adminTok, cleanup := newTestServerWithAuth(t)
	defer cleanup()

	// 1. ResolveMainCaddyfile finds <root>/config/Caddyfile
	rootDir := filepath.Dir(srv.cfg.DataDir)
	mainCfg := filepath.Join(rootDir, "config", "Caddyfile")
	if err := os.MkdirAll(filepath.Dir(mainCfg), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mainCfg, []byte("import sites/*.caddy\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if got := webstack.ResolveMainCaddyfile(srv.cfg.DataDir); got != mainCfg {
		t.Fatalf("expected ResolveMainCaddyfile=%s, got %s", mainCfg, got)
	}

	// 2. CaddyDriver renders cross-platform TCP FastCGI (no broken unix//run socket) and supports FrankenPHP fallback
	drv := webstack.NewCaddyDriver(nil)
	cfgFastCGI, err := drv.RenderConfig(context.Background(), webstack.SiteConfig{
		Domain: "phpapp.test", DocumentRoot: "/sites/phpapp", RuntimeType: "php", RuntimeVersion: "8.3", SSLEnabled: true,
	})
	if err != nil {
		t.Fatalf("RenderConfig fastcgi: %v", err)
	}
	if strings.Contains(cfgFastCGI, "unix//run/tulpar-php") || !strings.Contains(cfgFastCGI, "php_fastcgi 127.0.0.1:") {
		t.Fatalf("expected cross-platform tcp php_fastcgi, got:\n%s", cfgFastCGI)
	}

	cfgFallback, err := drv.RenderConfig(context.Background(), webstack.SiteConfig{
		Domain: "franken.test", DocumentRoot: "/sites/franken", RuntimeType: "php", RuntimeVersion: "8.3",
		SSLEnabled: true, PHPProxyFallback: "127.0.0.1:8088",
	})
	if err != nil {
		t.Fatalf("RenderConfig fallback: %v", err)
	}
	if !strings.Contains(cfgFallback, "reverse_proxy 127.0.0.1:8088") {
		t.Fatalf("expected reverse_proxy fallback for FrankenPHP, got:\n%s", cfgFallback)
	}

	// 3. Adding DNS records writes CoreDNS BIND zone file; deleting domain removes zone file
	domRec := doReq(srv, "POST", "/api/v1/domains", adminTok, map[string]any{
		"name": "zone-live.test", "runtime_type": "php", "runtime_version": "8.3",
	}, nil)
	if domRec.Code != http.StatusCreated {
		t.Fatalf("create domain failed: %d %s", domRec.Code, domRec.Body.String())
	}
	var created struct {
		Domain struct {
			ID string `json:"id"`
		} `json:"domain"`
	}
	_ = json.Unmarshal(domRec.Body.Bytes(), &created)

	addRec := doReq(srv, "POST", "/api/v1/domains/"+created.Domain.ID+"/dns", adminTok, map[string]any{
		"record_type": "A", "name": "@", "value": "203.0.113.10", "ttl": 300,
	}, nil)
	if addRec.Code != http.StatusCreated {
		t.Fatalf("add DNS failed: %d %s", addRec.Code, addRec.Body.String())
	}
	zoneFile := filepath.Join(srv.cfg.DataDir, "dns", "zones", "zone-live.test.db")
	rawZone, err := os.ReadFile(zoneFile)
	if err != nil {
		t.Fatalf("expected CoreDNS zone file %s: %v", zoneFile, err)
	}
	if !strings.Contains(string(rawZone), "$ORIGIN zone-live.test.") || !strings.Contains(string(rawZone), "203.0.113.10") {
		t.Fatalf("unexpected zone file content:\n%s", string(rawZone))
	}

	delRec := doReq(srv, "DELETE", "/api/v1/domains/"+created.Domain.ID, adminTok, nil, nil)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete domain failed: %d %s", delRec.Code, delRec.Body.String())
	}
	if _, err := os.Stat(zoneFile); !os.IsNotExist(err) {
		t.Fatalf("expected CoreDNS zone file removed after domain delete")
	}

	// 4. Local phpMyAdmin auto-exposes /phpmyadmin/index.php in /api/v1/databases and flips checklist database_ready=true
	pmaDir := filepath.Join(srv.cfg.DataDir, "apps", "phpmyadmin")
	if err := os.MkdirAll(pmaDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pmaDir, "index.php"), []byte("<?php echo 'pma'; ?>"), 0o640); err != nil {
		t.Fatal(err)
	}
	dbListRec := doReq(srv, "GET", "/api/v1/databases", adminTok, nil, nil)
	if dbListRec.Code != http.StatusOK {
		t.Fatalf("list databases failed: %d", dbListRec.Code)
	}
	var dbList struct {
		PMAURL string `json:"phpmyadmin_url"`
	}
	_ = json.Unmarshal(dbListRec.Body.Bytes(), &dbList)
	if dbList.PMAURL != "/phpmyadmin/index.php" {
		t.Fatalf("expected automatic /phpmyadmin/index.php, got %q", dbList.PMAURL)
	}

	clRec := doReq(srv, "GET", "/api/v1/system/checklist", adminTok, nil, nil)
	var cl struct {
		Items []struct {
			ID   string `json:"id"`
			Done bool   `json:"done"`
		} `json:"items"`
	}
	_ = json.Unmarshal(clRec.Body.Bytes(), &cl)
	for _, it := range cl.Items {
		if it.ID == "database_ready" && !it.Done {
			t.Fatalf("expected database_ready=true when phpMyAdmin installed")
		}
	}
}
