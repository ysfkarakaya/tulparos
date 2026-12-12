package modules

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func TestCloudflareIntegrationRealAPIAndOneClickTunnel(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	store, err := db.Open(filepath.Join(tmp, "tulpar.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	vault, err := secrets.OpenOrCreate(filepath.Join(tmp, "master.key"))
	if err != nil {
		t.Fatal(err)
	}

	coreSvc := core.NewService(store, vault)
	admin, err := coreSvc.SetupAdmin(ctx, "admin", "admin@cf.test", "StrongPass#2026", "tr", false)
	if err != nil {
		t.Fatal(err)
	}
	dom, err := coreSvc.CreateDomain(ctx, admin, filepath.Join(tmp, "sites"), core.Domain{
		Name: "tulparcloud.test", RuntimeType: "php", RuntimeVersion: "8.3",
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := NewHostingService(store, vault, filepath.Join(tmp, "backups"))
	_, _ = svc.ApplyDefaultDNSTemplate(ctx, dom, "198.51.100.10")

	// Mock Cloudflare v4 API server to test real HTTP calls end-to-end
	dnsPushed := 0
	tunnelCreated := false
	cfMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cf_live_test_token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"message":"invalid token"}]}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/tokens/verify":
			_, _ = w.Write([]byte(`{"success":true,"result":{"status":"active"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/accounts":
			_, _ = w.Write([]byte(`{"success":true,"result":[{"id":"acc-123","name":"AnadoluCloud CF"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/zones":
			_, _ = w.Write([]byte(`{"success":true,"result":[{"id":"zone-1","name":"tulparcloud.test","status":"active","name_servers":["ada.ns.cloudflare.com","bob.ns.cloudflare.com"],"plan":{"name":"Free"}}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/zones":
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"zone-2","name":"newsite.test","status":"pending","name_servers":["ada.ns.cloudflare.com","bob.ns.cloudflare.com"]}}`))
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/dns_records"):
			_, _ = w.Write([]byte(`{"success":true,"result":[{"id":"rec-1","type":"A","name":"tulparcloud.test","content":"1.1.1.1","ttl":300,"proxied":true}]}`))
		case (r.Method == http.MethodPost || r.Method == http.MethodPut) && strings.Contains(r.URL.Path, "/dns_records"):
			dnsPushed++
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"rec-ok"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/accounts/acc-123/cfd_tunnel":
			tunnelCreated = true
			_, _ = w.Write([]byte(`{"success":true,"result":{"id":"tun-uuid-77","token":"cf_tun_jwt_secret"}}`))
		case r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/configurations"):
			_, _ = w.Write([]byte(`{"success":true,"result":{}}`))
		default:
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			_, _ = w.Write([]byte(`{"success":true,"result":{}}`))
		}
	}))
	defer cfMock.Close()

	prevBase := CloudflareBaseURL
	CloudflareBaseURL = cfMock.URL
	defer func() { CloudflareBaseURL = prevBase }()

	// 1. Bad token rejected
	if _, err := svc.ConnectCloudflare(ctx, "wrong_tok", true, true); err == nil {
		t.Fatalf("expected invalid Cloudflare token to be rejected")
	}

	// 2. Valid token verified, encrypted & stored
	st, err := svc.ConnectCloudflare(ctx, "cf_live_test_token", true, true)
	if err != nil || !st.Connected || st.AccountID != "acc-123" || st.AccountName != "AnadoluCloud CF" {
		t.Fatalf("connect failed: %v %+v", err, st)
	}

	// 3. List zones & Add zone
	zones, err := svc.ListCloudflareZones(ctx)
	if err != nil || len(zones) != 1 || zones[0].Name != "tulparcloud.test" {
		t.Fatalf("list zones failed: %v %+v", err, zones)
	}
	nz, err := svc.AddZoneToCloudflare(ctx, "newsite.test")
	if err != nil || len(nz.NameServers) != 2 {
		t.Fatalf("add zone failed: %v %+v", err, nz)
	}

	// 4. Push DNS to Cloudflare & Pull from Cloudflare
	pushed, zID, err := svc.PushDNSToCloudflare(ctx, dom.ID, nil)
	if err != nil || pushed == 0 || zID != "zone-1" || dnsPushed == 0 {
		t.Fatalf("push DNS failed: pushed=%d zID=%s err=%v", pushed, zID, err)
	}
	pulled, err := svc.PullDNSFromCloudflare(ctx, dom.ID)
	if err != nil || pulled != 1 {
		t.Fatalf("pull DNS failed: pulled=%d err=%v", pulled, err)
	}

	// 5. One-Click Cloudflare Tunnel + Automatic Proxied CNAME + Auto Connector
	res, err := svc.CreateOneClickCloudflareTunnel(ctx, admin.ID, dom.ID, "app.tulparcloud.test", "http://127.0.0.1:3000")
	if err != nil || !tunnelCreated || !res.Tunnel.HasToken || res.CNameTarget != "tun-uuid-77.cfargotunnel.com" || !res.IngressConfigured || !res.DNSUpserted || res.ConnectorStatus != "sandbox_connected" {
		t.Fatalf("one-click tunnel failed: res=%+v err=%v", res, err)
	}

	// 5b. Multi-part ccTLD (.com.tr) root domain resolution
	if got := rootDomainName("app.yusufkarakaya.com.tr"); got != "yusufkarakaya.com.tr" {
		t.Fatalf("expected yusufkarakaya.com.tr, got %s", got)
	}

	// 5c. Auto-Tunnel preference toggle & Private IP filter
	stPrefs, err := svc.UpdateCloudflarePrefs(ctx, true, true, true)
	if err != nil || !stPrefs.AutoTunnel {
		t.Fatalf("auto_tunnel pref update failed: %v %+v", err, stPrefs)
	}
	if !isPrivateIP("192.168.1.104") || !isPrivateIP("10.0.0.5") || !isPrivateIP("127.0.0.1") || isPrivateIP("198.51.100.10") {
		t.Fatalf("isPrivateIP classification mismatch")
	}

	// 5d. Live connector toggle off/on without auto-install
	stLive, err := svc.SetCloudflareLiveConnector(ctx, true, false)
	if err != nil || !stLive.LiveConnector || stLive.Connector.Mode != "live" {
		t.Fatalf("live connector toggle failed: %v %+v", err, stLive)
	}
	stSim, err := svc.SetCloudflareLiveConnector(ctx, false, false)
	if err != nil || stSim.LiveConnector || stSim.Connector.Mode != "sandbox" {
		t.Fatalf("sandbox connector revert failed: %v %+v", err, stSim)
	}

	// 6. Disconnect wipes token cleanly
	if err := svc.DisconnectCloudflare(ctx); err != nil {
		t.Fatal(err)
	}
	st2, _ := svc.GetCloudflareStatus(ctx)
	if st2.Connected {
		t.Fatalf("expected disconnected status after DisconnectCloudflare")
	}
}
