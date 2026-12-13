package webmail

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildMIMEMessageAndClientConfig(t *testing.T) {
	raw, msgID, err := BuildMIMEMessage(SendPayload{
		FromName:  "Yusuf",
		FromAddr:  "info@servisdefterim.com",
		To:        []string{"musteri@example.com"},
		CC:        []string{"ekip@servisdefterim.com"},
		Subject:   "TulparOS Pro Test",
		HTMLBody:  "<h1>Merhaba</h1><p>Test mesajı</p>",
		TextBody:  "Merhaba Test mesajı",
		InReplyTo: "<prev@servisdefterim.com>",
		Attachments: []UploadAttachment{
			{Filename: "rapor.txt", ContentType: "text/plain", Data: []byte("rapor-icerigi")},
		},
	})
	if err != nil {
		t.Fatalf("BuildMIMEMessage failed: %v", err)
	}
	if !strings.HasPrefix(msgID, "<") || !strings.HasSuffix(msgID, "@servisdefterim.com>") {
		t.Fatalf("unexpected Message-ID: %s", msgID)
	}
	s := string(raw)
	for _, want := range []string{"multipart/mixed", "multipart/alternative", "rapor.txt", "In-Reply-To: <prev@servisdefterim.com>", "Cc: ekip@servisdefterim.com"} {
		if !strings.Contains(s, want) {
			t.Fatalf("MIME output missing %q", want)
		}
	}

	cc := BuildClientConfig("info@servisdefterim.com", "", 0, true, "", 0, true, "", "")
	if cc.IMAPHost != "mail.servisdefterim.com" || cc.IMAPPort != 993 || cc.SMTPHost != "mail.servisdefterim.com" {
		t.Fatalf("unexpected client config defaults: %+v", cc)
	}
	appleXML := RenderAppleMobileConfig(cc)
	if !strings.Contains(appleXML, "<string>info@servisdefterim.com</string>") || !strings.Contains(appleXML, "<integer>993</integer>") {
		t.Fatalf("invalid Apple mobileconfig XML")
	}
	tbXML := RenderThunderbirdAutoConfig(cc)
	if !strings.Contains(tbXML, "<hostname>mail.servisdefterim.com</hostname>") || !strings.Contains(tbXML, `<outgoingServer type="smtp">`) {
		t.Fatalf("invalid Thunderbird autoconfig XML")
	}
}

func TestInstallConfigureAndUninstallOpenSourceEngines(t *testing.T) {
	// Serve mock Roundcube .tar.gz and SnappyMail .zip archives over httptest
	var tarBuf bytes.Buffer
	gzw := gzip.NewWriter(&tarBuf)
	tw := tar.NewWriter(gzw)
	indexContent := []byte("<?php echo 'Roundcube OK'; ?>")
	_ = tw.WriteHeader(&tar.Header{Name: "roundcubemail-1.7.7/index.php", Mode: 0o644, Size: int64(len(indexContent))})
	_, _ = tw.Write(indexContent)
	_ = tw.Close()
	_ = gzw.Close()

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	zf, _ := zw.Create("index.php")
	_, _ = zf.Write([]byte("<?php echo 'SnappyMail OK'; ?>"))
	_ = zw.Close()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".tar.gz") {
			_, _ = w.Write(tarBuf.Bytes())
			return
		}
		_, _ = w.Write(zipBuf.Bytes())
	}))
	defer ts.Close()

	dataDir := t.TempDir()
	mailCfg := EngineMailSettings{
		IMAPHost: "mail.tulpar.test", IMAPPort: 993, IMAPTLS: true,
		SMTPHost: "mail.tulpar.test", SMTPPort: 465, SMTPTLS: true,
		Domains: []string{"tulpar.test", "demo.tulpar.test"},
	}

	// 1. Roundcube install + SQLite auto-config verification
	rcMeta, err := InstallEngine(context.Background(), dataDir, EngineRoundcube, mailCfg, ts.URL+"/roundcube.tar.gz")
	if err != nil {
		t.Fatalf("InstallEngine(roundcube) failed: %v", err)
	}
	if rcMeta.SHA256 == "" {
		t.Fatal("expected non-empty SHA256 for Roundcube")
	}
	rcCfg, err := os.ReadFile(filepath.Join(dataDir, "apps", "webmail", "roundcube", "config", "config.inc.php"))
	if err != nil || !strings.Contains(string(rcCfg), "sqlite:///") || !strings.Contains(string(rcCfg), "ssl://mail.tulpar.test:993") {
		t.Fatalf("Roundcube config.inc.php invalid: %v %s", err, string(rcCfg))
	}

	// 2. SnappyMail install + per-domain JSON profile verification
	smMeta, err := InstallEngine(context.Background(), dataDir, EngineSnappyMail, mailCfg, ts.URL+"/snappymail.zip")
	if err != nil {
		t.Fatalf("InstallEngine(snappymail) failed: %v", err)
	}
	if smMeta.SHA256 == "" {
		t.Fatal("expected non-empty SHA256 for SnappyMail")
	}
	domJSON, err := os.ReadFile(filepath.Join(dataDir, "apps", "webmail", "snappymail", "data", "_data_", "_default_", "domains", "tulpar.test.json"))
	if err != nil || !strings.Contains(string(domJSON), `"mail.tulpar.test"`) {
		t.Fatalf("SnappyMail domain profile missing: %v %s", err, string(domJSON))
	}

	// 3. ListEngines shows both installed
	list := ListEngines(dataDir, EngineRoundcube)
	installedCount := 0
	for _, e := range list {
		if e.Installed {
			installedCount++
		}
	}
	if installedCount != 3 {
		t.Fatalf("expected 3 installed engines (builtin+roundcube+snappymail), got %d", installedCount)
	}

	// 4. Uninstall cleans up Zero-Trace
	if err := UninstallEngine(dataDir, EngineRoundcube); err != nil {
		t.Fatalf("UninstallEngine failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "apps", "webmail", "roundcube")); !os.IsNotExist(err) {
		t.Fatalf("expected Roundcube dir removed after uninstall")
	}
}
