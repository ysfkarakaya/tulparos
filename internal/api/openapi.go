package api

import (
	"net/http"

	"github.com/ysfkarakaya/tulparos/internal/version"
)

func (s *Server) handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	spec := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "TulparOS Control Plane API",
			"version":     version.Version,
			"description": "Cross-platform hosting control panel & WHMCS/WISECP automation REST API (Apache-2.0).",
		},
		"servers": []map[string]string{
			{"url": "/api/v1", "description": "TulparOS API v1"},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"ApiKeyAuth": map[string]any{
					"type": "apiKey",
					"in":   "header",
					"name": "X-API-Key",
				},
				"SessionCookie": map[string]any{
					"type": "apiKey",
					"in":   "cookie",
					"name": "tulpar_session",
				},
			},
		},
		"paths": map[string]any{
			"/health":                map[string]any{"get": map[string]any{"summary": "System health & setup status"}},
			"/auth/setup":            map[string]any{"post": map[string]any{"summary": "Initial root admin provisioning wizard"}},
			"/auth/login":            map[string]any{"post": map[string]any{"summary": "Authenticate with Argon2id + optional TOTP 2FA"}},
			"/auth/me":               map[string]any{"get": map[string]any{"summary": "Current user & impersonation context"}},
			"/auth/impersonate/{id}": map[string]any{"post": map[string]any{"summary": "Impersonate managed reseller or customer"}},
			"/auth/stop-impersonate": map[string]any{"post": map[string]any{"summary": "Return from impersonation to original account"}},
			"/users":                 map[string]any{"get": map[string]any{"summary": "List visible accounts"}, "post": map[string]any{"summary": "Provision reseller or customer"}},
			"/users/{id}/suspend":    map[string]any{"post": map[string]any{"summary": "Suspend account (WHMCS/WISECP hook)"}},
			"/users/{id}/unsuspend":  map[string]any{"post": map[string]any{"summary": "Restore suspended account"}},
			"/packages":              map[string]any{"get": map[string]any{"summary": "List hosting packages"}, "post": map[string]any{"summary": "Create package with disk/bandwidth/inode/mail quotas"}},
			"/api-keys":              map[string]any{"get": map[string]any{"summary": "List automation API keys"}, "post": map[string]any{"summary": "Create scoped API key"}},
			"/webhooks":              map[string]any{"get": map[string]any{"summary": "List HMAC-SHA256 outbound webhooks"}, "post": map[string]any{"summary": "Register webhook"}},
			"/system/metrics":        map[string]any{"get": map[string]any{"summary": "Host CPU/RAM/Disk/Network metrics"}},
			"/system/timeseries":     map[string]any{"get": map[string]any{"summary": "Rolling 2s telemetry time-series"}},
			"/services":              map[string]any{"get": map[string]any{"summary": "Managed OSAdapter services"}},
		},
	}
	writeJSON(w, http.StatusOK, spec)
}

func (s *Server) handleDocsHTML(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>TulparOS OpenAPI 3.1 Docs</title>
<style>
  body { font-family: Inter, system-ui, sans-serif; background: #090b10; color: #f1f5f9; max-width: 860px; margin: 40px auto; padding: 0 20px; }
  code { background: #161b26; padding: 2px 6px; border-radius: 4px; color: #38bdf8; }
  a { color: #38bdf8; }
  pre { background: #10141c; border: 1px solid #202736; padding: 16px; border-radius: 8px; overflow: auto; }
</style>
</head>
<body>
  <h1>TulparOS API v1 — OpenAPI 3.1</h1>
  <p>Machine-readable specification: <a href="/api/v1/openapi.json"><code>/api/v1/openapi.json</code></a></p>
  <p>Automation Authentication: Pass <code>X-API-Key: tlp_...</code> header (compatible with WHMCS, WISECP, FOSSBilling).</p>
  <pre id="out">Loading OpenAPI 3.1 schema...</pre>
  <script>
    fetch('/api/v1/openapi.json').then(r => r.json()).then(d => {
      document.getElementById('out').textContent = JSON.stringify(d, null, 2);
    });
  </script>
</body>
</html>`))
}
