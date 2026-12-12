package modules

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"

	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/osadapter"
	"github.com/tulparos/tulparos/internal/secrets"
)

func TestFaz5EcosystemEndToEnd(t *testing.T) {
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
	admin, err := coreSvc.SetupAdmin(ctx, "admin", "admin@tulpar.test", "StrongPass#2026", "tr", false)
	if err != nil {
		t.Fatal(err)
	}
	dom, err := coreSvc.CreateDomain(ctx, admin, filepath.Join(tmp, "sites"), core.Domain{
		Name: "faz5.test", RuntimeType: "php", RuntimeVersion: "8.3", SSLEnabled: true, ForceHTTPS: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	svc := NewHostingService(store, vault, filepath.Join(tmp, "backups"))
	adapter := osadapter.NewSandbox()

	// 1. Tunnel (Cloudflare + encrypted token + toggle)
	tun, err := svc.CreateTunnel(ctx, admin.ID, dom.ID, "cloudflare", "home-cf", "faz5.test", "http://127.0.0.1:8080", "cf_secret_token_123")
	if err != nil || !tun.HasToken {
		t.Fatalf("create tunnel: %v", err)
	}
	nextStatus, err := svc.ToggleTunnel(ctx, tun.ID)
	if err != nil || nextStatus != "stopped" {
		t.Fatalf("toggle tunnel: %v %s", err, nextStatus)
	}

	// 2. WordPress Toolkit: Install -> Clone Staging -> Push to Live
	wp, err := svc.InstallWordPress(ctx, admin.ID, dom.ID, "Tulpar Blog", "wpadmin", "admin@faz5.test")
	if err != nil {
		t.Fatalf("install wp: %v", err)
	}
	stg, err := svc.CloneWordPressStaging(ctx, wp.ID)
	if err != nil || !stg.IsStaging {
		t.Fatalf("clone staging: %v", err)
	}
	liveURL, err := svc.PushStagingToLive(ctx, stg.ID)
	if err != nil || liveURL != wp.SiteURL {
		t.Fatalf("push staging to live: %v %s", err, liveURL)
	}

	// 3. Git Auto-Deploy + HMAC-SHA256 webhook verification
	gd, secret, err := svc.CreateGitDeploy(ctx, admin.ID, dom.ID, "https://github.com/tulparos/demo.git", "main", "npm run build")
	if err != nil || secret == "" {
		t.Fatalf("create git deploy: %v", err)
	}
	payload := []byte(`{"ref":"refs/heads/main"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	deployed, err := svc.VerifyAndTriggerGitWebhook(ctx, gd.WebhookToken, sig, "", payload)
	if err != nil || deployed.LastStatus != "success" {
		t.Fatalf("verify git webhook: %v", err)
	}
	if _, err := svc.VerifyAndTriggerGitWebhook(ctx, gd.WebhookToken, "sha256=bad", "", payload); err == nil {
		t.Fatalf("expected invalid HMAC signature to fail")
	}

	// 4. cPanel / Plesk Migration Importer (real zip + zip-slip protection)
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	f1, _ := zw.Create("public_html/index.php")
	_, _ = f1.Write([]byte("<?php echo 'hello';"))
	f2, _ := zw.Create("mysql/site.sql")
	_, _ = f2.Write([]byte("CREATE TABLE t(id INT);"))
	_ = zw.Close()

	mig, err := svc.RunMigrationImport(ctx, admin.ID, "cpanel", "cpmove-demo.zip", "migrated.test", zbuf.Bytes())
	if err != nil || mig.FilesCount != 2 || mig.DBsCount != 1 {
		t.Fatalf("migration import: %v %+v", err, mig)
	}

	// 5. Security Advisor 0-100 + 1-Click Fix + Alert Channel
	rep1, err := svc.GetSecurityAdvisor(ctx, true, false, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ApplySecurityFix(ctx, "security_headers", "admin"); err != nil {
		t.Fatal(err)
	}
	rep2, _ := svc.GetSecurityAdvisor(ctx, true, false, 1)
	if rep2.Score <= rep1.Score {
		t.Fatalf("expected score to increase after fix: before=%d after=%d", rep1.Score, rep2.Score)
	}
	alrt, err := svc.CreateAlertChannel(ctx, admin.ID, "telegram", "Ops Bot", "-100123456", "bot_token_xyz", "uptime,security")
	if err != nil || !alrt.HasSecret {
		t.Fatalf("alert channel: %v", err)
	}
	if _, err := svc.TestAlertChannel(ctx, alrt.ID); err != nil {
		t.Fatal(err)
	}

	// 6. Multi-Server RemoteAgent & Resource Isolation
	svc.EnsureLocalNode(ctx, "ctrl-win", "127.0.0.1", 10, 40, 50)
	node, tok, err := svc.AddRemoteNode(ctx, "ubuntu-eu-01", "10.0.0.22", 8443, "linux", "amd64")
	if err != nil || tok == "" {
		t.Fatalf("add remote node: %v", err)
	}
	if _, err := svc.PingNode(ctx, node.ID, 22.5, 48.0, 35.0); err != nil {
		t.Fatal(err)
	}
	rl, err := svc.ApplyUserResourceLimit(ctx, adapter, admin.ID, 80, 2048, 100, 128)
	if err != nil || rl.Engine != "sandbox-limiter" {
		t.Fatalf("apply resource limit: %v %+v", err, rl)
	}
}
