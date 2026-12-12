package core

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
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
