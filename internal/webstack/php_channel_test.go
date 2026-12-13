package webstack

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/core"
)

func TestChannelPortsAndMissingPHP(t *testing.T) {
	used := map[int]bool{}
	for _, channel := range []string{"7.4", "8.0", "8.1", "8.2", "8.3", "8.4", "8.5"} {
		base := FastCGIPortForChannel(channel)
		for _, port := range []int{base, base + 1} {
			if used[port] || port <= 0 {
				t.Fatalf("overlapping port %d", port)
			}
			used[port] = true
		}
	}
	if _, _, ok := resolvePHP(context.Background(), t.TempDir(), "missing", false); ok {
		t.Fatal("invalid version accepted")
	}
}

func TestPHPSites(t *testing.T) {
	root := os.Getenv("TULPAR_PHP_TEST_DIR")
	if root == "" {
		t.Skip("set TULPAR_PHP_TEST_DIR with PHP CGI 8.2 and 8.4")
	}
	sites := []core.Domain{
		{Name: "example.test", RuntimeVersion: "8.2", PHPSettings: core.DomainPHPSettings{MemoryLimit: "96M"}},
		{Name: "blog.example.test", RuntimeVersion: "8.4", PHPSettings: core.DomainPHPSettings{MemoryLimit: "128M"}},
		{Name: "www.example.test", RuntimeVersion: "8.4", PHPSettings: core.DomainPHPSettings{MemoryLimit: "256M"}},
		{Name: "missing.example.test", RuntimeVersion: "9.9"},
	}
	router := NewSiteRouter(func(context.Context) ([]core.Domain, error) { return sites, nil }, root)
	router.SetOwnerRoleLookup(func(context.Context, string) string { return "admin" })
	for i := range sites {
		d := &sites[i]
		d.RuntimeType = "php"
		d.DocumentRoot = t.TempDir()
		d.UserID = "sandbox"
		if err := os.WriteFile(filepath.Join(d.DocumentRoot, "index.php"), []byte(`<?php echo PHP_MAJOR_VERSION.".".PHP_MINOR_VERSION." ".ini_get("memory_limit");`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, i := range []int{0, 1, 2, 0, 3} {
		d := sites[i]
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest("GET", "http://"+d.Name+"/", nil))
		if i == 3 {
			if res.Code != 503 {
				t.Fatal("unexpected fallback", res.Code)
			}
			continue
		}
		if res.Code != 200 || strings.TrimSpace(res.Body.String()) != d.RuntimeVersion+" "+d.PHPSettings.MemoryLimit {
			t.Fatalf("%s: %d %s", d.Name, res.Code, res.Body.String())
		}
	}
}
