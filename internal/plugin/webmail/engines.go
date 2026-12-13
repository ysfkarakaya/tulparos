package webmail

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	EngineBuiltin    = "builtin"
	EngineRoundcube  = "roundcube"
	EngineSnappyMail = "snappymail"

	maxEngineArchiveBytes = 160 << 20 // 160 MiB cap
)

// EngineInfo describes a webmail engine available in TulparOS.
type EngineInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	License     string `json:"license"`
	Kind        string `json:"kind"` // native | php-opensource
	DownloadURL string `json:"download_url,omitempty"`
	Homepage    string `json:"homepage"`
	Installed   bool   `json:"installed"`
	Active      bool   `json:"active"`
	InstallDir  string `json:"install_dir,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	InstalledAt string `json:"installed_at,omitempty"`
	PHPRequired bool   `json:"php_required"`
}

// EngineInstallMeta is written inside the installed engine directory for audit & Zero-Trace tracking.
type EngineInstallMeta struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	SHA256      string `json:"sha256"`
	DownloadURL string `json:"download_url"`
	InstalledAt string `json:"installed_at"`
}

// EngineMailSettings configures IMAP/SMTP endpoints written into Roundcube & SnappyMail configs.
type EngineMailSettings struct {
	IMAPHost string
	IMAPPort int
	IMAPTLS  bool
	SMTPHost string
	SMTPPort int
	SMTPTLS  bool
	Domains  []string
}

// Catalog returns the pinned open-source & native webmail engines supported by TulparOS.
func Catalog() []EngineInfo {
	return []EngineInfo{
		{
			ID:          EngineBuiltin,
			Name:        "TulparOS Pro Webmail",
			Version:     "1.0.0",
			License:     "Apache-2.0",
			Kind:        "native",
			Homepage:    "https://github.com/ysfkarakaya/tulparos",
			Installed:   true,
			PHPRequired: false,
		},
		{
			ID:          EngineRoundcube,
			Name:        "Roundcube Webmail",
			Version:     "1.7.7",
			License:     "GPL-3.0",
			Kind:        "php-opensource",
			DownloadURL: "https://github.com/roundcube/roundcubemail/releases/download/1.7.7/roundcubemail-1.7.7-complete.tar.gz",
			Homepage:    "https://roundcube.net",
			PHPRequired: true,
		},
		{
			ID:          EngineSnappyMail,
			Name:        "SnappyMail",
			Version:     "3.3.1",
			License:     "AGPL-3.0",
			Kind:        "php-opensource",
			DownloadURL: "https://github.com/the-djmaze/snappymail/releases/download/v3.3.1/snappymail-3.3.1.zip",
			Homepage:    "https://snappymail.eu",
			PHPRequired: true,
		},
	}
}

// EngineDir returns the isolated Zero-Trace installation folder for an open-source webmail engine.
func EngineDir(dataDir, engineID string) (string, error) {
	switch engineID {
	case EngineRoundcube, EngineSnappyMail:
		return filepath.Join(dataDir, "apps", "webmail", engineID), nil
	default:
		return "", fmt.Errorf("unsupported webmail engine: %s", engineID)
	}
}

// ListEngines inspects the local data directory and returns live status for all engines.
func ListEngines(dataDir, activeProvider string) []EngineInfo {
	if activeProvider == "" {
		activeProvider = EngineBuiltin
	}
	list := Catalog()
	for i := range list {
		list[i].Active = list[i].ID == activeProvider
		if list[i].ID == EngineBuiltin {
			continue
		}
		dir, err := EngineDir(dataDir, list[i].ID)
		if err != nil {
			continue
		}
		metaPath := filepath.Join(dir, ".tulpar-engine.json")
		if raw, err := os.ReadFile(metaPath); err == nil {
			var m EngineInstallMeta
			if json.Unmarshal(raw, &m) == nil {
				if _, statErr := os.Stat(filepath.Join(dir, "index.php")); statErr == nil {
					list[i].Installed = true
					list[i].InstallDir = dir
					list[i].SHA256 = m.SHA256
					list[i].InstalledAt = m.InstalledAt
					if m.Version != "" {
						list[i].Version = m.Version
					}
				}
			}
		}
	}
	return list
}

// InstallEngine downloads and extracts an official Roundcube or SnappyMail release and auto-configures it.
// If overrideURL is non-empty (e.g. unit tests), it downloads from overrideURL instead of the catalog URL.
func InstallEngine(ctx context.Context, dataDir, engineID string, mailCfg EngineMailSettings, overrideURL string) (*EngineInstallMeta, error) {
	var spec *EngineInfo
	for _, e := range Catalog() {
		if e.ID == engineID {
			cp := e
			spec = &cp
			break
		}
	}
	if spec == nil || spec.ID == EngineBuiltin {
		return nil, fmt.Errorf("cannot install engine %q", engineID)
	}
	targetDir, err := EngineDir(dataDir, engineID)
	if err != nil {
		return nil, err
	}
	dlURL := spec.DownloadURL
	if strings.TrimSpace(overrideURL) != "" {
		dlURL = strings.TrimSpace(overrideURL)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "TulparOS-WebmailInstaller/1.0")
	httpClient := &http.Client{Timeout: 5 * time.Minute}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s failed: %w", engineID, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s returned HTTP %d", engineID, resp.StatusCode)
	}

	tmpDir, err := os.MkdirTemp("", "tulpar-webmail-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	archivePath := filepath.Join(tmpDir, "archive.pkg")
	outFile, err := os.Create(archivePath)
	if err != nil {
		return nil, err
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(outFile, hasher), io.LimitReader(resp.Body, maxEngineArchiveBytes+1))
	_ = outFile.Close()
	if copyErr != nil {
		return nil, fmt.Errorf("read archive failed: %w", copyErr)
	}
	if written > maxEngineArchiveBytes {
		return nil, errors.New("webmail archive exceeds 160 MiB safety limit")
	}
	sum := hex.EncodeToString(hasher.Sum(nil))

	stageDir := filepath.Join(tmpDir, "extracted")
	if err := os.MkdirAll(stageDir, 0o750); err != nil {
		return nil, err
	}

	lowerURL := strings.ToLower(dlURL)
	if strings.HasSuffix(lowerURL, ".tar.gz") || strings.HasSuffix(lowerURL, ".tgz") {
		if err := extractTarGzSafe(archivePath, stageDir); err != nil {
			return nil, fmt.Errorf("extract tar.gz failed: %w", err)
		}
	} else {
		if err := extractZipSafe(archivePath, stageDir); err != nil {
			return nil, fmt.Errorf("extract zip failed: %w", err)
		}
	}

	// Unwrap single top-level directory (e.g. roundcubemail-1.7.7/) if present
	rootDir := stageDir
	if entries, err := os.ReadDir(stageDir); err == nil && len(entries) == 1 && entries[0].IsDir() {
		candidate := filepath.Join(stageDir, entries[0].Name())
		if _, err := os.Stat(filepath.Join(candidate, "index.php")); err == nil {
			rootDir = candidate
		}
	}

	if err := os.MkdirAll(filepath.Dir(targetDir), 0o750); err != nil {
		return nil, err
	}
	_ = os.RemoveAll(targetDir)
	if err := copyDirSafe(rootDir, targetDir); err != nil {
		_ = os.RemoveAll(targetDir)
		return nil, fmt.Errorf("install webmail files failed: %w", err)
	}

	if err := ConfigureEngine(dataDir, engineID, mailCfg); err != nil {
		return nil, fmt.Errorf("auto-configure %s failed: %w", engineID, err)
	}

	meta := &EngineInstallMeta{
		ID:          engineID,
		Version:     spec.Version,
		SHA256:      sum,
		DownloadURL: dlURL,
		InstalledAt: time.Now().UTC().Format(time.RFC3339),
	}
	metaBytes, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(targetDir, ".tulpar-engine.json"), metaBytes, 0o640); err != nil {
		return nil, err
	}
	return meta, nil
}

// ConfigureEngine writes/updates Roundcube or SnappyMail configuration with SQLite + IMAP/SMTP settings.
func ConfigureEngine(dataDir, engineID string, cfg EngineMailSettings) error {
	dir, err := EngineDir(dataDir, engineID)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("%s is not installed", engineID)
	}
	imapHost := strings.TrimSpace(cfg.IMAPHost)
	if imapHost == "" {
		imapHost = "127.0.0.1"
	}
	imapPort := cfg.IMAPPort
	if imapPort <= 0 {
		if cfg.IMAPTLS {
			imapPort = 993
		} else {
			imapPort = 143
		}
	}
	smtpHost := strings.TrimSpace(cfg.SMTPHost)
	if smtpHost == "" {
		smtpHost = imapHost
	}
	smtpPort := cfg.SMTPPort
	if smtpPort <= 0 {
		if cfg.SMTPTLS {
			smtpPort = 465
		} else {
			smtpPort = 587
		}
	}

	switch engineID {
	case EngineRoundcube:
		dbDir := filepath.Join(dir, "db")
		cfgDir := filepath.Join(dir, "config")
		_ = os.MkdirAll(dbDir, 0o750)
		_ = os.MkdirAll(cfgDir, 0o750)
		_ = os.MkdirAll(filepath.Join(dir, "temp"), 0o750)
		_ = os.MkdirAll(filepath.Join(dir, "logs"), 0o750)

		desKey := randomHexString(12) // 24 ASCII chars required by Roundcube
		imapScheme := ""
		if cfg.IMAPTLS {
			imapScheme = "ssl://"
		}
		smtpScheme := "tls://"
		if cfg.SMTPTLS && smtpPort == 465 {
			smtpScheme = "ssl://"
		}
		sqlitePath := filepath.ToSlash(filepath.Join(dbDir, "sqlite.db"))
		phpCfg := fmt.Sprintf(`<?php
// Auto-generated by TulparOS Webmail Manager
$config = [];
$config['db_dsnw'] = 'sqlite:///%s?mode=0640';
$config['imap_host'] = '%s%s:%d';
$config['smtp_host'] = '%s%s:%d';
$config['smtp_user'] = '%%u';
$config['smtp_pass'] = '%%p';
$config['support_url'] = '';
$config['product_name'] = 'TulparOS Webmail (Roundcube)';
$config['des_key'] = '%s';
$config['skin'] = 'elastic';
$config['language'] = 'tr_TR';
$config['plugins'] = ['archive', 'zipdownload', 'markasjunk', 'managesieve'];
$config['enable_installer'] = false;
$config['session_lifetime'] = 60;
`, sqlitePath, imapScheme, escapePHPString(imapHost), imapPort, smtpScheme, escapePHPString(smtpHost), smtpPort, desKey)
		return os.WriteFile(filepath.Join(cfgDir, "config.inc.php"), []byte(phpCfg), 0o640)

	case EngineSnappyMail:
		baseData := filepath.Join(dir, "data", "_data_", "_default_")
		configsDir := filepath.Join(baseData, "configs")
		domainsDir := filepath.Join(baseData, "domains")
		_ = os.MkdirAll(configsDir, 0o750)
		_ = os.MkdirAll(domainsDir, 0o750)

		appINI := `; Auto-generated by TulparOS Webmail Manager
[webmail]
title = "TulparOS Webmail (SnappyMail)"
theme = "Default"
language = "tr"
allow_languages_on_login = On
attachment_size_limit = 25

[interface]
show_attachment_thumbnail = On

[security]
csrf_protection = On
`
		if err := os.WriteFile(filepath.Join(configsDir, "application.ini"), []byte(appINI), 0o640); err != nil {
			return err
		}
		imapSec := 0
		if cfg.IMAPTLS {
			imapSec = 1 // SSL/TLS
		} else {
			imapSec = 2 // STARTTLS
		}
		smtpSec := 2
		if cfg.SMTPTLS && smtpPort == 465 {
			smtpSec = 1
		}
		domSpec := map[string]any{
			"IMAP": map[string]any{
				"host":      imapHost,
				"port":      imapPort,
				"type":      imapSec,
				"shortLogin": false,
			},
			"SMTP": map[string]any{
				"host":      smtpHost,
				"port":      smtpPort,
				"type":      smtpSec,
				"useAuth":   true,
				"shortLogin": false,
			},
		}
		domBytes, _ := json.MarshalIndent(domSpec, "", "  ")
		// Write default wildcard + each hosted domain profile
		_ = os.WriteFile(filepath.Join(domainsDir, "default.json"), domBytes, 0o640)
		for _, dom := range cfg.Domains {
			clean := strings.ToLower(strings.TrimSpace(dom))
			if clean == "" || strings.ContainsAny(clean, `/\:*?"<>|`) {
				continue
			}
			_ = os.WriteFile(filepath.Join(domainsDir, clean+".json"), domBytes, 0o640)
		}
		return nil
	}
	return nil
}

// UninstallEngine removes an installed open-source webmail engine cleanly (Zero-Trace).
func UninstallEngine(dataDir, engineID string) error {
	dir, err := EngineDir(dataDir, engineID)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

func escapePHPString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	return strings.ReplaceAll(s, "\n", "")
}

func randomHexString(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func extractZipSafe(archivePath, destDir string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for _, f := range zr.File {
		target := filepath.Join(destDir, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
			return fmt.Errorf("zip-slip blocked: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o750); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue // skip symlinks in archives for security
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, io.LimitReader(rc, 64<<20))
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}

func extractTarGzSafe(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	cleanDest := filepath.Clean(destDir) + string(os.PathSeparator)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		target := filepath.Join(destDir, filepath.FromSlash(hdr.Name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanDest) && filepath.Clean(target) != filepath.Clean(destDir) {
			return fmt.Errorf("tar-slip blocked: %s", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o750); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(out, io.LimitReader(tr, 64<<20))
			_ = out.Close()
			if copyErr != nil {
				return copyErr
			}
		}
	}
	return nil
}

func copyDirSafe(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
		if err != nil {
			return err
		}
		defer func() { _ = out.Close() }()
		_, err = io.Copy(out, in)
		return err
	})
}

// --- cPanel / Plesk Connect Devices (Client Auto-Config) ---

type ClientConfig struct {
	Email      string `json:"email"`
	Domain     string `json:"domain"`
	Username   string `json:"username"`
	IMAPHost   string `json:"imap_host"`
	IMAPPort   int    `json:"imap_port"`
	IMAPSec    string `json:"imap_security"`
	POP3Host   string `json:"pop3_host"`
	POP3Port   int    `json:"pop3_port"`
	POP3Sec    string `json:"pop3_security"`
	SMTPHost   string `json:"smtp_host"`
	SMTPPort   int    `json:"smtp_port"`
	SMTPSec    string `json:"smtp_security"`
	WebmailURL string `json:"webmail_url"`
	JMAPURL    string `json:"jmap_url,omitempty"`
}

func BuildClientConfig(address, imapHost string, imapPort int, imapTLS bool, smtpHost string, smtpPort int, smtpTLS bool, webmailURL, jmapOrigin string) ClientConfig {
	parts := strings.SplitN(strings.TrimSpace(address), "@", 2)
	domain := "example.com"
	if len(parts) == 2 && parts[1] != "" {
		domain = parts[1]
	}
	if strings.TrimSpace(imapHost) == "" {
		imapHost = "mail." + domain
	}
	if imapPort <= 0 {
		imapPort = 993
		imapTLS = true
	}
	if strings.TrimSpace(smtpHost) == "" {
		smtpHost = "mail." + domain
	}
	if smtpPort <= 0 {
		smtpPort = 465
		smtpTLS = true
	}
	if strings.TrimSpace(webmailURL) == "" {
		webmailURL = "https://webmail." + domain
	}
	imapSec := "STARTTLS"
	if imapTLS || imapPort == 993 {
		imapSec = "SSL/TLS"
	}
	smtpSec := "STARTTLS"
	if smtpTLS || smtpPort == 465 {
		smtpSec = "SSL/TLS"
	}
	return ClientConfig{
		Email:      address,
		Domain:     domain,
		Username:   address,
		IMAPHost:   imapHost,
		IMAPPort:   imapPort,
		IMAPSec:    imapSec,
		POP3Host:   imapHost,
		POP3Port:   995,
		POP3Sec:    "SSL/TLS",
		SMTPHost:   smtpHost,
		SMTPPort:   smtpPort,
		SMTPSec:    smtpSec,
		WebmailURL: webmailURL,
		JMAPURL:    jmapOrigin,
	}
}

func xmlEsc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// RenderAppleMobileConfig builds an Apple iOS/macOS Mail .mobileconfig profile XML.
func RenderAppleMobileConfig(c ClientConfig) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>PayloadContent</key>
  <array>
    <dict>
      <key>EmailAccountDescription</key><string>%s</string>
      <key>EmailAccountName</key><string>%s</string>
      <key>EmailAccountType</key><string>EmailTypeIMAP</string>
      <key>EmailAddress</key><string>%s</string>
      <key>IncomingMailServerAuthentication</key><string>EmailAuthPassword</string>
      <key>IncomingMailServerHostName</key><string>%s</string>
      <key>IncomingMailServerPortNumber</key><integer>%d</integer>
      <key>IncomingMailServerUseSSL</key><true/>
      <key>IncomingMailServerUsername</key><string>%s</string>
      <key>OutgoingMailServerAuthentication</key><string>EmailAuthPassword</string>
      <key>OutgoingMailServerHostName</key><string>%s</string>
      <key>OutgoingMailServerPortNumber</key><integer>%d</integer>
      <key>OutgoingMailServerUseSSL</key><true/>
      <key>OutgoingMailServerUsername</key><string>%s</string>
      <key>PayloadDescription</key><string>TulparOS Mail Configuration</string>
      <key>PayloadDisplayName</key><string>%s</string>
      <key>PayloadIdentifier</key><string>com.tulparos.mail.%s</string>
      <key>PayloadType</key><string>com.apple.mail.managed</string>
      <key>PayloadUUID</key><string>TULPAR-MAIL-0001</string>
      <key>PayloadVersion</key><integer>1</integer>
    </dict>
  </array>
  <key>PayloadDisplayName</key><string>TulparOS Mail — %s</string>
  <key>PayloadIdentifier</key><string>com.tulparos.profile.%s</string>
  <key>PayloadOrganization</key><string>TulparOS</string>
  <key>PayloadType</key><string>Configuration</string>
  <key>PayloadUUID</key><string>TULPAR-PROFILE-0001</string>
  <key>PayloadVersion</key><integer>1</integer>
</dict>
</plist>
`, xmlEsc(c.Email), xmlEsc(c.Email), xmlEsc(c.Email), xmlEsc(c.IMAPHost), c.IMAPPort, xmlEsc(c.Username),
		xmlEsc(c.SMTPHost), c.SMTPPort, xmlEsc(c.Username), xmlEsc(c.Email), xmlEsc(c.Domain), xmlEsc(c.Email), xmlEsc(c.Domain))
}

// RenderThunderbirdAutoConfig builds a Mozilla Thunderbird / Outlook autoconfig.xml document.
func RenderThunderbirdAutoConfig(c ClientConfig) string {
	imapSocket := "SSL"
	if c.IMAPSec == "STARTTLS" {
		imapSocket = "STARTTLS"
	}
	smtpSocket := "SSL"
	if c.SMTPSec == "STARTTLS" {
		smtpSocket = "STARTTLS"
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<clientConfig version="1.1">
  <emailProvider id="%s">
    <domain>%s</domain>
    <displayName>%s Mail (TulparOS)</displayName>
    <displayShortName>%s</displayShortName>
    <incomingServer type="imap">
      <hostname>%s</hostname>
      <port>%d</port>
      <socketType>%s</socketType>
      <authentication>password-cleartext</authentication>
      <username>%s</username>
    </incomingServer>
    <incomingServer type="pop3">
      <hostname>%s</hostname>
      <port>%d</port>
      <socketType>SSL</socketType>
      <authentication>password-cleartext</authentication>
      <username>%s</username>
    </incomingServer>
    <outgoingServer type="smtp">
      <hostname>%s</hostname>
      <port>%d</port>
      <socketType>%s</socketType>
      <authentication>password-cleartext</authentication>
      <username>%s</username>
    </outgoingServer>
  </emailProvider>
</clientConfig>
`, xmlEsc(c.Domain), xmlEsc(c.Domain), xmlEsc(c.Domain), xmlEsc(c.Domain),
		xmlEsc(c.IMAPHost), c.IMAPPort, imapSocket, xmlEsc(c.Username),
		xmlEsc(c.POP3Host), c.POP3Port, xmlEsc(c.Username),
		xmlEsc(c.SMTPHost), c.SMTPPort, smtpSocket, xmlEsc(c.Username))
}
