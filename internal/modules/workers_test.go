package modules

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
)

func TestPaketAWorkersDispatcherDDNSAgentAndQueue(t *testing.T) {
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
	admin, err := coreSvc.SetupAdmin(ctx, "admin", "admin@a.test", "StrongPass#2026", "tr", true)
	if err != nil {
		t.Fatal(err)
	}
	dom, err := coreSvc.CreateDomain(ctx, admin, filepath.Join(tmp, "sites"), core.Domain{
		Name: "worker.test", RuntimeType: "php", RuntimeVersion: "8.3",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Write a test file inside domain root so Usage Collector counts real bytes & inodes
	_ = os.WriteFile(filepath.Join(dom.DocumentRoot, "payload.bin"), make([]byte, 2048), 0o640)

	svc := NewHostingService(store, vault, filepath.Join(tmp, "backups"))

	// 1. Real Usage Collector
	scan, err := svc.CollectDiskAndInodeUsage(ctx)
	if err != nil || scan.TotalFiles < 2 || scan.TotalBytes < 2048 {
		t.Fatalf("usage collector failed: %v %+v", err, scan)
	}

	// 2. Real 5-field Cron Matcher & Executor
	ref := time.Date(2026, 12, 12, 3, 15, 0, 0, time.UTC)
	if !CronMatches("*/15 3 * * *", ref) {
		t.Fatalf("expected */15 3 * * * to match 03:15")
	}
	if CronMatches("0 4 * * *", ref) {
		t.Fatalf("did not expect 0 4 * * * to match 03:15")
	}
	code, _, out := ExecuteCronCommand(ctx, "echo hello-tulpar", true)
	if code != 0 || out != "hello-tulpar" {
		t.Fatalf("cron exec failed: code=%d out=%q", code, out)
	}

	// 3. Real HTTP Alert Dispatcher (HMAC-SHA256 verified on httptest.Server)
	gotSig := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-Tulpar-Signature")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	status, err := DispatchAlertHTTP(ctx, srv.Client(), "webhook", srv.URL, "super_secret", "Uptime", "Server OK")
	if err != nil || status != 200 || gotSig == "" {
		t.Fatalf("alert dispatch failed: status=%d sig=%q err=%v", status, gotSig, err)
	}

	// 4. Real Multi-Server Agent Token Heartbeat
	node, rawToken, err := svc.AddRemoteNode(ctx, "edge-01", "10.0.0.99", 8443, "linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	hb, err := svc.VerifyAndRecordAgentHeartbeat(ctx, rawToken, 33.3, 44.4, 55.5, 7)
	if err != nil || hb.ID != node.ID || hb.DomainsCount != 7 {
		t.Fatalf("agent heartbeat failed: %v %+v", err, hb)
	}
	if _, err := svc.VerifyAndRecordAgentHeartbeat(ctx, "wrong_token", 1, 1, 1, 0); err == nil {
		t.Fatalf("expected wrong agent token to fail")
	}

	// 5. DDNS Watcher Sync
	_, _ = svc.ApplyDefaultDNSTemplate(ctx, dom, "1.1.1.1")
	other, err := coreSvc.CreateDomain(ctx, admin, filepath.Join(tmp, "sites"), core.Domain{Name: "other.test", RuntimeType: "static"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.ApplyDefaultDNSTemplate(ctx, other, "192.0.2.2"); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.SaveDDNSConfig(ctx, dom.ID, true, 60); err != nil {
		t.Fatal(err)
	}
	svc.runDDNS(ctx, time.Now(), func() (string, error) { return "192.0.2.1", nil })
	svc.runDDNS(ctx, time.Now(), func() (string, error) { t.Fatal("interval ignored"); return "", nil })
	rows, err := svc.ListDNSRecords(ctx, other.ID)
	if err != nil || len(rows) == 0 {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.RecordType == "A" && row.Value != "192.0.2.2" {
			t.Fatal("other zone modified")
		}
	}
	changed, cfg, err := svc.SyncDDNSIP(ctx, dom.ID, "9.9.9.9")
	if err != nil || changed < 1 || cfg.LastIP != "9.9.9.9" {
		t.Fatalf("ddns sync failed: changed=%d cfg=%+v err=%v", changed, cfg, err)
	}

	// 6. Mail Queue CRUD + Retry
	mq, err := svc.EnqueueMail(ctx, dom.ID, "info@worker.test", "user@gmail.com", "Hello")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.RetryMailQueueItem(ctx, mq.ID); err == nil {
		t.Fatal("SMTP acceptance required")
	}
	list, err := svc.ListMailQueue(ctx, dom.ID)
	if err != nil || len(list) != 1 || list[0].Status != "deferred" || list[0].Attempts != 1 {
		t.Fatalf("mail queue mismatch: %v %+v", err, list)
	}
}

func TestDurableMailRetry(t *testing.T) {
	h, _, d := schedulerFixture(t)
	ctx := t.Context()
	item, err := h.QueueMIME(ctx, d.ID, "a@example.test", []string{"b@example.test", "c@example.test"}, "hello", []byte("body and attachments"))
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	submit := func(sender string, m queuedMessage) error {
		calls++
		if sender != "a@example.test" || len(m.Recipients) != 2 || string(m.MIME) != "body and attachments" {
			t.Fatal("incomplete MIME envelope")
		}
		if calls == 1 {
			return context.DeadlineExceeded
		}
		return nil
	}
	if h.submitQueued(ctx, item.ID, submit) == nil {
		t.Fatal("failed submission marked sent")
	}
	if err = h.submitQueued(ctx, item.ID, submit); err != nil {
		t.Fatal(err)
	}
	if h.submitQueued(ctx, item.ID, submit) == nil || calls != 2 {
		t.Fatal("duplicate delivery")
	}
	if h.submitQueued(ctx, "absent", submit) == nil {
		t.Fatal("unknown mail accepted")
	}
}

func TestCronRejectsInvalidSchedule(t *testing.T) {
	h, u, _ := schedulerFixture(t)
	if _, err := h.CreateCron(t.Context(), u, "job", "61 * * * *", "echo x"); err == nil {
		t.Fatal("invalid schedule")
	}
	var log cronLog
	if n, _ := log.Write(make([]byte, 1<<20)); n != 1<<20 || log.buf.Len() != 2049 {
		t.Fatal("unbounded output")
	}
}
