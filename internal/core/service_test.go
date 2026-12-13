package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func TestMultiTenantRBACImpersonationAndQuotas(t *testing.T) {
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

	svc := NewService(store, vault)

	needs, err := svc.NeedsSetup(ctx)
	if err != nil || !needs {
		t.Fatalf("expected NeedsSetup=true, got %v err=%v", needs, err)
	}

	admin, err := svc.SetupAdmin(ctx, "rootadmin", "admin@tulpar.test", "StrongPass#2026", "tr", true)
	if err != nil {
		t.Fatalf("SetupAdmin failed: %v", err)
	}

	// Authenticate admin
	token, loggedIn, totpReq, err := svc.Authenticate(ctx, "rootadmin", "StrongPass#2026", "", "127.0.0.1", "test")
	if err != nil || totpReq || token == "" || loggedIn.ID != admin.ID {
		t.Fatalf("Authenticate failed: err=%v totp=%v", err, totpReq)
	}

	ac, err := svc.ResolveSession(ctx, token)
	if err != nil || ac.User.Role != RoleAdmin {
		t.Fatalf("ResolveSession failed: %v", err)
	}

	// Verify seeded reseller & customers exist and Admin can impersonate customer
	users, err := svc.ListUsers(ctx, &ac.User)
	if err != nil || len(users) < 3 {
		t.Fatalf("expected seeded demo users, got %d err=%v", len(users), err)
	}

	var customer *User
	for i := range users {
		if users[i].Role == RoleCustomer {
			customer = &users[i]
			break
		}
	}
	if customer == nil || customer.Quota == nil {
		t.Fatalf("expected seeded customer with package quota")
	}

	// Impersonate customer & verify session switches cleanly
	if _, err := svc.Impersonate(ctx, ac, customer.ID, "127.0.0.1"); err != nil {
		t.Fatalf("Impersonate failed: %v", err)
	}
	acImp, err := svc.ResolveSession(ctx, token)
	if err != nil || acImp.User.ID != customer.ID || acImp.Impersonator == nil || acImp.Impersonator.ID != admin.ID {
		t.Fatalf("unexpected impersonated AuthContext: %+v err=%v", acImp, err)
	}

	// Stop impersonation restores admin
	restored, err := svc.StopImpersonate(ctx, acImp, "127.0.0.1")
	if err != nil || restored.ID != admin.ID {
		t.Fatalf("StopImpersonate failed: %v", err)
	}

	// Suspend & unsuspend customer
	susp, err := svc.SetUserStatus(ctx, admin, "", customer.ID, "suspended", "127.0.0.1")
	if err != nil || susp.Status != "suspended" {
		t.Fatalf("suspend failed: %v", err)
	}
	if _, _, _, err := svc.Authenticate(ctx, customer.Username, "DemoUser#2026", "", "127.0.0.1", "test"); err == nil {
		t.Fatalf("suspended user must not be able to login")
	}

	// API key creation & resolution
	plainKey, _, err := svc.CreateAPIKey(ctx, admin.ID, "WHMCS Bridge", []string{"read", "write"})
	if err != nil {
		t.Fatalf("CreateAPIKey failed: %v", err)
	}
	apiAC, err := svc.ResolveAPIKey(ctx, plainKey)
	if err != nil || apiAC.User.ID != admin.ID {
		t.Fatalf("ResolveAPIKey failed: %v", err)
	}

	// HMAC webhook signing check
	sig := SignWebhookPayload("whsec_test", []byte(`{"event":"user.created"}`))
	if len(sig) < 20 {
		t.Fatalf("invalid webhook signature: %s", sig)
	}
}

func TestDomainHubProSubdomainsPHPIniAndRedirects(t *testing.T) {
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
	svc := NewService(store, vault)
	admin, err := svc.SetupAdmin(ctx, "admin", "admin@hub.test", "StrongPass#2026", "tr", false)
	if err != nil {
		t.Fatal(err)
	}
	sitesDir := filepath.Join(tmp, "sites")
	parent, err := svc.CreateDomain(ctx, admin, sitesDir, Domain{
		Name: "hubpro.test", RuntimeType: "php", RuntimeVersion: "8.3", SSLEnabled: true, ForceHTTPS: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Subdomain creation & listing
	sub, err := svc.CreateSubdomain(ctx, admin, parent, sitesDir, "blog", "subdomain", "php", "8.3", "")
	if err != nil || sub.Name != "blog.hubpro.test" || sub.ParentDomainID != parent.ID {
		t.Fatalf("create subdomain failed: sub=%+v err=%v", sub, err)
	}
	subs, err := svc.ListSubdomains(ctx, parent)
	if err != nil || len(subs) != 1 || subs[0].Name != "blog.hubpro.test" {
		t.Fatalf("list subdomains failed: subs=%+v err=%v", subs, err)
	}

	// 2. Per-domain PHP.ini -> writes real .user.ini
	updated, err := svc.UpdateDomainPHPSettings(ctx, parent, DomainPHPSettings{
		MemoryLimit: "512M", UploadMaxFilesize: "128M", PostMaxSize: "128M",
		MaxExecutionTime: 180, MaxInputVars: 5000, DisplayErrors: true, Timezone: "Europe/Istanbul",
	})
	if err != nil || updated.PHPSettings.MemoryLimit != "512M" {
		t.Fatalf("update php settings failed: %+v err=%v", updated, err)
	}
	iniBytes, err := os.ReadFile(filepath.Join(parent.EffectiveDocumentRoot(), ".user.ini"))
	if err != nil || !strings.Contains(string(iniBytes), "memory_limit = 512M") || !strings.Contains(string(iniBytes), "upload_max_filesize = 128M") {
		t.Fatalf("expected real .user.ini with memory_limit=512M, got err=%v content=%s", err, string(iniBytes))
	}

	// 3. Per-domain 301 Redirects
	rd, err := svc.CreateDomainRedirect(ctx, parent.ID, "/old-blog", "https://blog.hubpro.test", 301)
	if err != nil || rd.StatusCode != 301 {
		t.Fatalf("create redirect failed: %+v err=%v", rd, err)
	}
	rds, err := svc.ListDomainRedirects(ctx, parent.ID)
	if err != nil || len(rds) != 1 {
		t.Fatalf("list redirects failed: %+v err=%v", rds, err)
	}
	if err := svc.DeleteDomainRedirect(ctx, parent.ID, rd.ID); err != nil {
		t.Fatal(err)
	}
}
