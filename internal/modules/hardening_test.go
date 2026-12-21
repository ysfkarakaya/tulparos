package modules

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/db"
	"github.com/ysfkarakaya/tulparos/internal/secrets"
	"github.com/ysfkarakaya/tulparos/internal/webstack"
)

func TestAuditHardeningRealOutputs(t *testing.T) {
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
	admin, err := coreSvc.SetupAdmin(ctx, "admin", "admin@harden.test", "StrongPass#2026", "tr", false)
	if err != nil {
		t.Fatal(err)
	}
	dom, err := coreSvc.CreateDomain(ctx, admin, filepath.Join(tmp, "sites"), core.Domain{
		Name: "harden.test", RuntimeType: "php", RuntimeVersion: "8.3", SSLEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dom.DocumentRoot, "index.php"), []byte("<?php echo 'real-site';"), 0o640); err != nil {
		t.Fatal(err)
	}

	svc := NewHostingService(store, vault, filepath.Join(tmp, "backups"))

	// HATA 01: Remote target without restic/RESTIC_REPOSITORY MUST fail (never fake completed)
	t.Setenv("RESTIC_REPOSITORY_S3", "")
	t.Setenv("RESTIC_REPOSITORY", "")
	if _, err := svc.CreateBackup(ctx, admin, dom, "s3", "full"); err == nil {
		t.Fatalf("expected s3 backup without RESTIC_REPOSITORY to fail")
	}

	// HATA 01: Missing domain DocumentRoot MUST fail (never fake completed)
	missingDom := &core.Domain{ID: dom.ID, Name: "missing.test", DocumentRoot: filepath.Join(tmp, "does-not-exist")}
	if _, err := svc.CreateBackup(ctx, admin, missingDom, "local", "files"); err == nil {
		t.Fatalf("expected backup of missing document_root to fail")
	}

	// HATA 01: Real local backup creates verified ZIP + WAL SQLite snapshot and passes VerifyBackup
	bkp, err := svc.CreateBackup(ctx, admin, dom, "local", "full")
	if err != nil {
		t.Fatalf("expected real local backup to succeed: %v", err)
	}
	if bkp.Engine != "zip-local" || bkp.Status != "completed" {
		t.Fatalf("unexpected backup record: %+v", bkp)
	}
	sz, err := svc.VerifyBackup(ctx, bkp.ID)
	if err != nil || sz <= 0 {
		t.Fatalf("VerifyBackup failed: sz=%d err=%v", sz, err)
	}

	// Reconciler sees valid backup as OK first...
	rep1, err := svc.ReconcileSystem(ctx, ReconcileInput{Sandbox: true, SiteRouterRunning: true, SiteRouterAddr: "127.0.0.1:8088"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep1.Capabilities) < 6 {
		t.Fatalf("expected >=6 platform capabilities, got %d", len(rep1.Capabilities))
	}
	if rep1.Summary.Drift != 0 {
		t.Fatalf("expected 0 drift before archive deletion, got %d: %+v", rep1.Summary.Drift, rep1.Checks)
	}

	// ...then deleting the backup ZIP on disk MUST cause Reconciler to flag DRIFT!
	if err := os.Remove(bkp.ArchivePath); err != nil {
		t.Fatal(err)
	}
	rep2, err := svc.ReconcileSystem(ctx, ReconcileInput{Sandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Summary.Drift == 0 {
		t.Fatalf("expected Reconciler to detect deleted backup archive as drift!")
	}

	// HATA 02: Migration file limit overflow MUST return explicit error + rollback staging dir (never truncate silently)
	origMax := MaxMigrationFileBytes
	MaxMigrationFileBytes = 1024
	defer func() { MaxMigrationFileBytes = origMax }()

	var overBuf bytes.Buffer
	zw := zip.NewWriter(&overBuf)
	f, _ := zw.Create("mysql/too_big.sql")
	_, _ = f.Write(bytes.Repeat([]byte("A"), 4096))
	_ = zw.Close()

	if _, err := svc.RunMigrationImport(ctx, admin.ID, "cpanel", "overflow.zip", "overflow.test", overBuf.Bytes()); err == nil {
		t.Fatalf("expected oversized migration file to return explicit error and roll back")
	}
	// Restore limit and test real BIND DNS import during migration
	MaxMigrationFileBytes = origMax
	var dnsBuf bytes.Buffer
	dzw := zip.NewWriter(&dnsBuf)
	df, _ := dzw.Create("dnszones/harden.test.db")
	_, _ = df.Write([]byte("api 3600 IN A 203.0.113.42\nwww 3600 IN CNAME harden.test.\n"))
	_ = dzw.Close()

	mig, err := svc.RunMigrationImport(ctx, admin.ID, "cpanel", "dns.zip", "harden.test", dnsBuf.Bytes())
	if err != nil || mig.Status != "completed" || mig.DNSCount < 2 {
		t.Fatalf("expected BIND DNS records imported from migration zip: mig=%+v err=%v", mig, err)
	}
	recs, err := svc.ListDNSRecords(ctx, dom.ID)
	if err != nil || len(recs) < 2 {
		t.Fatalf("expected >=2 real DNS records persisted in dns_records, got %d (err=%v)", len(recs), err)
	}

	// Persistent Job Manager recorded failed, completed, and rolled_back jobs!
	jobs, err := svc.ListJobs(ctx, 20)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, j := range jobs {
		seen[j.Status] = true
	}
	if !seen[JobStatusCompleted] || !seen[JobStatusFailed] || !seen[JobStatusRolledBack] {
		t.Fatalf("expected persistent jobs with completed, failed, and rolled_back statuses; got %+v", seen)
	}
}

func TestSecondAuditAllEightFindings(t *testing.T) {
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
	admin, err := coreSvc.SetupAdmin(ctx, "admin", "admin@audit2.test", "StrongPass#2026", "tr", false)
	if err != nil {
		t.Fatal(err)
	}
	dom, err := coreSvc.CreateDomain(ctx, admin, filepath.Join(tmp, "sites"), core.Domain{
		Name: "tenant.test", RuntimeType: "php", RuntimeVersion: "8.4", SSLEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dom.DocumentRoot, "hello.txt"), []byte(strings.Repeat("TulparOS-CRC-Verify-Payload-", 200)), 0o640)

	svc := NewHostingService(store, vault, filepath.Join(tmp, "backups"))

	// FINDING #3: Bit-flipping 1 byte inside compressed ZIP payload MUST FAIL VerifyBackup!
	bkp, err := svc.CreateBackup(ctx, admin, dom, "local", "files")
	if err != nil {
		t.Fatalf("create domain files backup: %v", err)
	}
	// FINDING #4: Domain backup MUST NOT contain tulparos-panel.sqlite!
	zr, err := zip.OpenReader(bkp.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if strings.Contains(strings.ToLower(f.Name), "tulparos-panel.sqlite") {
			_ = zr.Close()
			t.Fatalf("SECURITY VIOLATION: panel SQLite leaked into customer domain backup: %s", f.Name)
		}
	}
	_ = zr.Close()

	// Domain database-only backup with no tenant DB MUST fail (never fall back to panel SQLite!)
	if _, err := svc.CreateBackup(ctx, admin, dom, "local", "database"); !errors.Is(err, ErrNoDomainDatabase) {
		t.Fatalf("expected domain database backup without tenant DB to fail instead of backing up panel SQLite")
	}

	// Admin panel-wide database backup MUST contain panel/tulparos-panel.sqlite
	panelBkp, err := svc.CreateBackup(ctx, admin, nil, "local", "database")
	if err != nil {
		t.Fatalf("admin panel database backup failed: %v", err)
	}
	pzr, err := zip.OpenReader(panelBkp.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}
	hasPanelDB := false
	for _, f := range pzr.File {
		if f.Name == "panel/tulparos-panel.sqlite" {
			hasPanelDB = true
		}
	}
	_ = pzr.Close()
	if !hasPanelDB {
		t.Fatalf("expected panel/tulparos-panel.sqlite inside admin panel backup")
	}

	// Corrupt 1 byte inside the ACTUAL compressed deflate payload (via f.DataOffset()) -> VerifyBackup MUST detect it!
	zrOff, err := zip.OpenReader(bkp.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}
	dataOff, err := zrOff.File[0].DataOffset()
	_ = zrOff.Close()
	if err != nil {
		t.Fatal(err)
	}
	rawZip, err := os.ReadFile(bkp.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}
	rawZip[dataOff+2] ^= 0xFF
	if err := os.WriteFile(bkp.ArchivePath, rawZip, 0o640); err != nil {
		t.Fatal(err)
	}
	if _, vErr := svc.VerifyBackup(ctx, bkp.ID); vErr == nil {
		t.Fatalf("CORRUPT ZIP PASSED VERIFICATION! Expected CRC/flate error after flipping compressed payload byte at offset %d", dataOff+2)
	}

	// FINDING #1 & #2: Compile real fake PHP 8.1.0 binary inside runtimes/php/8.4 -> MUST FAIL version mismatch (NEVER mark 8.4 installed!)
	rtDir := filepath.Join(tmp, "runtimes")
	svc.SeedDefaultRuntimes(ctx, rtDir)
	php84Dir := filepath.Join(rtDir, "php", "8.4")
	_ = os.MkdirAll(php84Dir, 0o750)
	binName := "php"
	if runtime.GOOS == "windows" {
		binName = "php.exe"
	}
	buildFakePHP := func(verStr, outPath string) {
		srcDir := t.TempDir()
		src := `package main
import "fmt"
func main() { fmt.Println("PHP ` + verStr + ` (cli)") }
`
		_ = os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(src), 0o644)
		cmd := exec.Command("go", "build", "-o", outPath, filepath.Join(srcDir, "main.go"))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build fake php stub failed: %s (%v)", string(out), err)
		}
	}
	buildFakePHP("8.1.0", filepath.Join(php84Dir, binName))
	if _, err := svc.InstallOrUpdateRuntime(ctx, "php-8.4", rtDir); err == nil {
		t.Fatalf("VERSION MISMATCH BUG: PHP 8.1.0 binary was accepted as PHP 8.4!")
	}
	// Replace with matching PHP 8.4.7 binary -> MUST SUCCEED and record actual patch version 8.4.7 & source='managed'!
	buildFakePHP("8.4.7", filepath.Join(php84Dir, binName))
	rt84, err := svc.InstallOrUpdateRuntime(ctx, "php-8.4", rtDir)
	if err != nil {
		t.Fatalf("expected matching PHP 8.4.7 binary to succeed: %v", err)
	}
	if rt84.Status != "installed" || rt84.InstalledVersion != "8.4.7" || rt84.Source != "managed" {
		t.Fatalf("unexpected verified runtime record: %+v", rt84)
	}

	// FINDING #6: Dynamic Multi-PHP FastCGIPoolManager ports
	if webstack.FastCGIPortForChannel("7.4") == webstack.FastCGIPortForChannel("8.4") {
		t.Fatalf("FastCGI channels must not share the same port")
	}
	mgr := webstack.NewFastCGIPoolManager(rtDir, 2)
	if len(mgr.ActiveChannels()) != 0 {
		t.Fatalf("expected 0 idle FastCGI pools before on-demand start")
	}

	// Job Manager restart recovery & cancel
	stuckID := svc.StartJob(ctx, "backup", "stuck.test", "simulating crash")
	recovered := svc.RecoverInterruptedJobs(ctx)
	if recovered < 1 {
		t.Fatalf("expected RecoverInterruptedJobs to recover stuck job %s", stuckID)
	}
	cancID := svc.StartJob(ctx, "migration", "cancel.test", "running")
	if err := svc.CancelJob(ctx, cancID); err != nil {
		t.Fatalf("CancelJob failed: %v", err)
	}
}
func TestDomainBackupContents(t *testing.T) {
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
	admin, err := coreSvc.SetupAdmin(ctx, "admin", "admin@audit2.test", "StrongPass#2026", "tr", false)
	if err != nil {
		t.Fatal(err)
	}
	dom, err := coreSvc.CreateDomain(ctx, admin, filepath.Join(tmp, "sites"), core.Domain{
		Name: "tenant.test", RuntimeType: "php", RuntimeVersion: "8.4", SSLEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dom.DocumentRoot, "hello.txt"), []byte(strings.Repeat("TulparOS-CRC-Verify-Payload-", 200)), 0o640)

	svc := NewHostingService(store, vault, filepath.Join(tmp, "backups"))
	if runtime.GOOS == "windows" {
		t.Skip("POSIX dump fixture")
	}
	t.Setenv("PATH", tmp)
	t.Setenv("RESTIC_REPOSITORY_S3", "")
	t.Setenv("RESTIC_REPOSITORY", "")
	add := func(name string, linked bool) {
		domainID := ""
		if linked {
			domainID = dom.ID
		}
		if _, err := svc.CreateDomainDatabase(ctx, admin.ID, domainID, "mariadb", name, "sampleuser", "PassForTest", false); err != nil {
			t.Fatal(err)
		}
	}
	add("firstdb", true)
	add("unlinked", false)
	if _, e := svc.CreateBackup(ctx, admin, dom, "local", "full"); e == nil {
		t.Error("full backup accepted missing dump tool")
	}
	if e := os.WriteFile(filepath.Join(tmp, "mysqldump"), []byte("#!/bin/sh\nfor arg do name=$arg; done\n[ \"$name\" != seconddb ] || exit 1\necho \"SELECT '$name';\"\n"), 0700); e != nil {
		t.Fatal(e)
	}
	panel, err := svc.CreateBackup(ctx, admin, nil, "local", "full")
	if err != nil {
		t.Fatal(err)
	}
	panelZip, err := zip.OpenReader(panel.ArchivePath)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"databases/firstdb.sql", "databases/unlinked.sql", "panel/tulparos-panel.sqlite"} {
		if _, err = fs.Stat(&panelZip.Reader, path); err != nil {
			t.Fatal(path, err)
		}
	}
	panelZip.Close()
	for _, scope := range []string{"database", "full"} {
		b, e := svc.CreateBackup(ctx, admin, dom, "local", scope)
		if e != nil {
			t.Fatal(e)
		}
		z, e := zip.OpenReader(b.ArchivePath)
		if e != nil {
			t.Fatal(e)
		}
		data, e := fs.ReadFile(&z.Reader, "databases/firstdb.sql")
		if e != nil || string(data) != "SELECT 'firstdb';\n" {
			t.Fatalf("bad dump: %q %v", data, e)
		}
		for _, f := range z.File {
			if f.Name != "databases/firstdb.sql" && !(scope == "full" && strings.HasPrefix(f.Name, "files/")) {
				t.Fatal(f.Name)
			}
		}
		z.Close()
	}
	add("seconddb", true)
	for _, scope := range []string{"database", "full"} {
		if _, e := svc.CreateBackup(ctx, admin, dom, "local", scope); e == nil || !strings.Contains(e.Error(), "seconddb") {
			t.Fatalf("missing failure: %v", e)
		}
	}
}

func TestResticArchiveRoundTrip(t *testing.T) {
	bin, err := exec.LookPath("restic")
	if err != nil {
		t.Skip("restic unavailable")
	}
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	t.Setenv("RESTIC_PASSWORD", "disposable-test")
	t.Setenv("RESTIC_CACHE_DIR", filepath.Join(tmp, "cache"))
	if err := exec.Command(bin, "-r", repo, "init").Run(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(tmp, "test.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, err := z.Create("test.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte("SELECT 1;")); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id, err := uploadArchive(ctx, repo, "sample", path)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := verifyRemote(ctx, repo, id, ""); err != nil || n == 0 {
		t.Fatal(n, err)
	}
	if _, err := verifyRemote(ctx, repo, "00000000", ""); err == nil {
		t.Fatal("missing snapshot accepted")
	}
}
