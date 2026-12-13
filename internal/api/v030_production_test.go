package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPanelDomainAndChecklistAndSandboxReleaseGuard(t *testing.T) {
	srv, adminTok, cleanup := newTestServerWithAuth(t)
	defer cleanup()

	// 1. Initial checklist should show panel_domain=false
	rec := doReq(srv, "GET", "/api/v1/system/checklist", adminTok, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("checklist failed: %d %s", rec.Code, rec.Body.String())
	}
	var cl struct {
		Completed int `json:"completed"`
		Total     int `json:"total"`
		Percent   int `json:"percent"`
		Items     []struct {
			ID   string `json:"id"`
			Done bool   `json:"done"`
		} `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &cl)
	if cl.Total != 6 {
		t.Fatalf("expected 6 checklist items, got %d", cl.Total)
	}
	if cl.Items[0].ID != "panel_domain" || cl.Items[0].Done {
		t.Fatalf("expected panel_domain initially false, got %+v", cl.Items[0])
	}

	// 2. Reject invalid / injection panel domain
	badRec := doReq(srv, "PUT", "/api/v1/system/panel-domain", adminTok, map[string]string{
		"domain": "evil.com { respond 200 }",
	}, nil)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid panel domain, got %d", badRec.Code)
	}

	// 3. Configure valid panel domain -> writes _tulpar_panel.caddy
	okRec := doReq(srv, "PUT", "/api/v1/system/panel-domain", adminTok, map[string]string{
		"domain": "https://Panel.TulparOS.Test/",
	}, nil)
	if okRec.Code != http.StatusOK {
		t.Fatalf("save panel domain failed: %d %s", okRec.Code, okRec.Body.String())
	}
	var pd struct {
		Domain      string `json:"domain"`
		HTTPSURL    string `json:"https_url"`
		CaddyActive bool   `json:"caddy_active"`
	}
	_ = json.Unmarshal(okRec.Body.Bytes(), &pd)
	if pd.Domain != "panel.tulparos.test" || pd.HTTPSURL != "https://panel.tulparos.test" || !pd.CaddyActive {
		t.Fatalf("unexpected panel domain response: %+v", pd)
	}

	caddyFile := filepath.Join(srv.cfg.DataDir, "caddy", "sites", "_tulpar_panel.caddy")
	rawCaddy, err := os.ReadFile(caddyFile)
	if err != nil {
		t.Fatalf("expected _tulpar_panel.caddy to exist: %v", err)
	}
	if !strings.Contains(string(rawCaddy), "panel.tulparos.test {") || !strings.Contains(string(rawCaddy), "Strict-Transport-Security") {
		t.Fatalf("unexpected caddyfile contents:\n%s", string(rawCaddy))
	}

	// 4. Checklist now marks panel_domain=true
	rec2 := doReq(srv, "GET", "/api/v1/system/checklist", adminTok, nil, nil)
	_ = json.Unmarshal(rec2.Body.Bytes(), &cl)
	if !cl.Items[0].Done || cl.Completed < 1 {
		t.Fatalf("expected panel_domain done in checklist, got %+v", cl)
	}

	// 5. Delete panel domain cleans up file and setting
	delRec := doReq(srv, "DELETE", "/api/v1/system/panel-domain", adminTok, nil, nil)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete panel domain failed: %d %s", delRec.Code, delRec.Body.String())
	}
	if _, err := os.Stat(caddyFile); !os.IsNotExist(err) {
		t.Fatalf("expected _tulpar_panel.caddy to be removed")
	}

	// 6. Release self-update must refuse cleanly in sandbox mode (AGENTS.md host protection)
	relRec := doReq(srv, "POST", "/api/v1/system/update/release", adminTok, nil, nil)
	if relRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 in sandbox mode for release self-update, got %d %s", relRec.Code, relRec.Body.String())
	}
}
