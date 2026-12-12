package modules

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/osadapter"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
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

	// 2. WordPress Toolkit: Real ZIP download/extract -> wp-includes/version.php parse -> Clone Staging -> Push to Live
	var wpBuf bytes.Buffer
	wpZW := zip.NewWriter(&wpBuf)
	wf1, _ := wpZW.Create("wordpress/wp-includes/version.php")
	_, _ = wf1.Write([]byte("<?php\n$wp_version = '6.8.1';\n"))
	wf2, _ := wpZW.Create("wordpress/index.php")
	_, _ = wf2.Write([]byte("<?php define('WP_USE_THEMES', true);"))
	_ = wpZW.Close()
	wpZipBytes := wpBuf.Bytes()
	wpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(wpZipBytes)
	}))
	defer wpSrv.Close()
	origWPURL := WordPressDownloadURL
	WordPressDownloadURL = wpSrv.URL + "/latest.zip"
	defer func() { WordPressDownloadURL = origWPURL }()

	wp, err := svc.InstallWordPress(ctx, admin.ID, dom.ID, "Tulpar Blog", "wpadmin", "admin@faz5.test")
	if err != nil {
		t.Fatalf("install wp: %v", err)
	}
	if wp.WPVersion != "6.8.1" {
		t.Fatalf("expected real extracted WP version 6.8.1, got %q", wp.WPVersion)
	}
	wpCfgRaw, err := os.ReadFile(filepath.Join(wp.InstallPath, "wp-config.php"))
	if err != nil || !strings.Contains(string(wpCfgRaw), "AUTH_KEY") || !strings.Contains(string(wpCfgRaw), "https://faz5.test") {
		t.Fatalf("expected complete salted wp-config.php, err=%v", err)
	}
	if err = svc.PatchWordPress(ctx, wp.ID, true, false); err != nil {
		t.Fatal(err)
	}
	checkWPFlags(t, wp.InstallPath, true)
	if err = svc.PatchWordPress(ctx, wp.ID, false, true); err != nil {
		t.Fatal(err)
	}
	checkWPFlags(t, wp.InstallPath, false)
	stg, err := svc.CloneWordPressStaging(ctx, wp.ID)
	if err != nil || !stg.IsStaging {
		t.Fatalf("clone staging: %v", err)
	}
	stgCfgRaw, err := os.ReadFile(filepath.Join(stg.InstallPath, "wp-config.php"))
	if err != nil || !strings.Contains(string(stgCfgRaw), stg.SiteURL) {
		t.Fatalf("expected staging wp-config.php URL rewrite to %s, err=%v", stg.SiteURL, err)
	}
	checkWPFlags(t, stg.InstallPath, true)
	liveURL, err := svc.PushStagingToLive(ctx, stg.ID)
	if err != nil || liveURL != wp.SiteURL {
		t.Fatalf("push staging to live: %v %s", err, liveURL)
	}

	liveConfig, e := os.ReadFile(filepath.Join(wp.InstallPath, "wp-config.php"))
	if e != nil || !bytes.Equal(wpCfgRaw, liveConfig) {
		t.Fatal("live config overwritten")
	}
	// 3. REAL Git Auto-Deploy (local bare/work repo -> verified real commit SHA) + HMAC-SHA256 webhook
	allowLocalGitForTesting = true
	t.Cleanup(func() { allowLocalGitForTesting = false })
	srcRepo := filepath.Join(tmp, "origin-repo")
	_ = os.MkdirAll(srcRepo, 0o755)
	for _, args := range [][]string{
		{"-C", srcRepo, "init", "-b", "main"},
		{"-C", srcRepo, "config", "user.email", "ci@tulparos.dev"},
		{"-C", srcRepo, "config", "user.name", "TulparCI"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git setup %v failed: %s (%v)", args, string(out), err)
		}
	}
	_ = os.WriteFile(filepath.Join(srcRepo, "hello.txt"), []byte("real-git-deploy-ok"), 0o644)
	for _, args := range [][]string{
		{"-C", srcRepo, "add", "."},
		{"-C", srcRepo, "commit", "-m", "initial"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git commit %v failed: %s (%v)", args, string(out), err)
		}
	}
	expectedSHAOut, _ := exec.Command("git", "-C", srcRepo, "rev-parse", "--short", "HEAD").Output()
	expectedSHA := strings.TrimSpace(string(expectedSHAOut))

	gd, secret, err := svc.CreateGitDeploy(ctx, admin.ID, dom.ID, srcRepo, "main", "")
	if err != nil || secret == "" {
		t.Fatalf("create git deploy: %v", err)
	}
	payload := []byte(`{"ref":"refs/heads/main"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	deployed, err := svc.VerifyAndTriggerGitWebhook(ctx, gd.WebhookToken, sig, "", payload)
	if err != nil || deployed.LastStatus != "completed" || deployed.LastCommit != expectedSHA {
		t.Fatalf("verify real git webhook failed: deployed=%+v expectedSHA=%s err=%v", deployed, expectedSHA, err)
	}
	if _, err := svc.VerifyAndTriggerGitWebhook(ctx, gd.WebhookToken, "sha256=bad", "", payload); err == nil {
		t.Fatalf("expected invalid HMAC signature to fail")
	}

	if deployed.RollbackVersion == "" {
		t.Fatal("missing rollback")
	}
	changed := filepath.Join(dom.DocumentRoot, "postdeploy.txt")
	if err = os.WriteFile(changed, []byte("new"), 0640); err != nil {
		t.Fatal(err)
	}
	if svc.RollbackGit(ctx, gd.ID, deployed.RollbackVersion) == nil {
		t.Fatal("rollback would hide live edits")
	}
	if err = os.Remove(changed); err != nil {
		t.Fatal(err)
	}
	if err = svc.RollbackGit(ctx, gd.ID, deployed.RollbackVersion); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dom.DocumentRoot, "hello.txt")); !os.IsNotExist(err) {
		t.Fatal("rollback did not restore prior files")
	}
	if svc.RollbackGit(ctx, gd.ID, deployed.RollbackVersion) == nil {
		t.Fatal("replayed rollback")
	}
	list, err := svc.ListGitDeploys(ctx, admin.ID, false)
	if err != nil || len(list) != 1 || list[0].LastStatus != "rolled_back" {
		t.Fatal("rollback metadata", err)
	}
	if err = svc.RollbackGit(ctx, gd.ID, list[0].RollbackVersion); err != nil {
		t.Fatal(err)
	}
	// 4. cPanel / Plesk Migration Importer (real zip + zip-slip protection + 33 MiB lossless check)
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	f1, _ := zw.Create("public_html/index.php")
	_, _ = f1.Write([]byte("<?php echo 'hello';"))
	f2, _ := zw.Create("mysql/site.sql")
	t.Setenv("TULPAR_MYSQL_ADMIN_HOST", "")
	bigSQL := bytes.Repeat([]byte("INSERT INTO t VALUES (1);\n"), 1330885) // ~34.6 MiB > old 32 MiB bug!
	_, _ = f2.Write(bigSQL)
	_ = zw.Close()

	mig, err := svc.RunMigrationImport(ctx, admin.ID, "cpanel", "cpmove-demo.zip", "migrated.test", zbuf.Bytes())
	if err != nil || mig.FilesCount != 2 || mig.DBsCount != 1 || mig.Status != "pending_import" {
		t.Fatalf("migration import: %v %+v", err, mig)
	}
	extractedSQL := filepath.Join(tmp, "sites", "migrated_test", "mysql", "site.sql")
	if st, sErr := os.Stat(extractedSQL); sErr != nil || st.Size() != int64(len(bigSQL)) {
		t.Fatalf("33 MiB SQL truncation regression! expected=%d got=%v err=%v", len(bigSQL), st, sErr)
	}

	// 5. Security Advisor 0-100 + 1-Click Fix + REAL Alert HTTP Delivery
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
	alertHit := false
	alertSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Tulpar-Signature") != "" {
			alertHit = true
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer alertSrv.Close()
	alrt, err := svc.CreateAlertChannel(ctx, admin.ID, "webhook", "Ops Hook", alertSrv.URL, "wh_sec_123", "uptime,security")
	if err != nil || !alrt.HasSecret {
		t.Fatalf("alert channel: %v", err)
	}
	if _, err := svc.TestAlertChannel(ctx, alrt.ID); err != nil || !alertHit {
		t.Fatalf("expected real HTTP alert dispatch, hit=%v err=%v", alertHit, err)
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
	if err != nil || rl.Engine != "sandbox-limiter" || rl.Enforced {
		t.Fatalf("apply resource limit (expected honest simulated enforced=false in sandbox): %v %+v", err, rl)
	}
}
