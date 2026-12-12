This file is a merged representation of a subset of the codebase, containing specifically included files and files not matching ignore patterns, combined into a single document by Repomix.
The content has been processed where empty lines have been removed, content has been compressed (code blocks are separated by ⋮---- delimiter).

# File Summary

## Purpose
This file contains a packed representation of a subset of the repository's contents that is considered the most important context.
It is designed to be easily consumable by AI systems for analysis, code review,
or other automated processes.

## File Format
The content is organized as follows:
1. This summary section
2. Repository information
3. Directory structure
4. Repository files (if enabled)
5. Multiple file entries, each consisting of:
  a. A header with the file path (## File: path/to/file)
  b. The full contents of the file in a code block

## Usage Guidelines
- This file should be treated as read-only. Any changes should be made to the
  original repository files, not this packed version.
- When processing this file, use the file path to distinguish
  between different files in the repository.
- Be aware that this file may contain sensitive information. Handle it with
  the same level of security as you would the original repository.
- Pay special attention to the Repository Description. These contain important context and guidelines specific to this project.

## Notes
- Some files may have been excluded based on .gitignore rules and Repomix's configuration
- Binary files are not included in this packed representation. Please refer to the Repository Structure section for a complete list of file paths, including binary files
- Only files matching these patterns are included: cmd/**, internal/**, pkg/**, web/src/**, web/embed.go, scripts/**, .github/workflows/**
- Files matching these patterns are excluded: web/node_modules/**, web/dist/**, .dev-data/**, docs/CODEBASE_MAP.md, *.lock, package-lock.json, go.sum
- Files matching patterns in .gitignore are excluded
- Files matching default ignore patterns are excluded
- Empty lines have been removed from all files
- Content has been compressed - code blocks are separated by ⋮---- delimiter
- Files are sorted by Git change count (files with more changes are at the bottom)

# User Provided Header
TulparOS Sıkıştırılmış Kod Haritası (Repomix Tree-sitter). Tüm dosyaları okumadan önce sembolleri ve paketleri buradan incele.

# Directory Structure
```
.github/
  workflows/
    ci.yml
    release.yml
cmd/
  tulpar/
    agent.go
    main.go
    plugin.go
    service_other.go
    service_windows.go
internal/
  api/
    handlers_cloudflare.go
    handlers_crud.go
    handlers_faz2.go
    handlers_faz3.go
    handlers_faz4.go
    handlers_faz5.go
    handlers_prod.go
    handlers_runtimes.go
    openapi.go
    server_test.go
    server.go
    tls_test.go
    tls.go
  auth/
    auth_test.go
    auth.go
  config/
    config.go
  core/
    domains_ssh.go
    service_crud.go
    service_test.go
    service.go
    webhooks.go
  db/
    migrations/
      001_init.sql
      002_auth_rbac.sql
      003_plugins_domains.sql
      004_hosting_modules.sql
      005_runtimes.sql
      006_faz5_ecosystem.sql
      007_queue_ddns.sql
      008_cloudflare.sql
    db_test.go
    db.go
  filemgr/
    manager_test.go
    manager.go
  hooks/
    bus_test.go
    bus.go
  installer/
    catalog.go
    catalog.lock.json
    cleanup_other.go
    cleanup_windows.go
    downloader_test.go
    downloader.go
    installer_test.go
    installer.go
    manifest.go
  metrics/
    collector.go
  modules/
    cloudflare_test.go
    cloudflare.go
    crud_updates.go
    ecosystem_test.go
    ecosystem.go
    git_runner_test.go
    git_runner.go
    hosting_test.go
    hosting.go
    runtimes_test.go
    runtimes.go
    workers_test.go
    workers.go
  osadapter/
    adapter_test.go
    adapter.go
    linux.go
    other.go
    sandbox.go
    windows.go
  plugin/
    manager_test.go
    manager.go
    manifest.go
    runtime_goja.go
    runtime_rpc_test.go
    runtime_rpc.go
  secrets/
    vault_test.go
    vault.go
  supervisor/
    watchdog_test.go
    watchdog.go
  version/
    version.go
  webstack/
    caddy.go
    fastcgi_pool_test.go
    fastcgi_pool.go
pkg/
  pluginsdk/
    sdk.go
scripts/
  install.ps1
  install.sh
web/
  src/
    components/
      AccountsView.tsx
      AuthViews.tsx
      AutomationView.tsx
      Charts.tsx
      CloudflarePanel.tsx
      CodeEditor.tsx
      DomainsView.tsx
      EcosystemView.tsx
      HostingModulesView.tsx
      PackagesView.tsx
      PluginSlot.tsx
      PluginsView.tsx
      RuntimesView.tsx
      UI.tsx
      WebTerminal.tsx
    locales/
      en.json
      tr.json
    styles/
      tokens.css
    api.ts
    App.tsx
    i18n.ts
    main.tsx
    router.ts
    types.ts
  embed.go
```

# Files

## File: internal/api/handlers_cloudflare.go
```go
package api
⋮----
import (
	"encoding/json"
	"net/http"
	"github.com/go-chi/chi/v5"
	"github.com/tulparos/tulparos/internal/core"
)
⋮----
func (s *Server) handleCloudflareStatus(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCloudflareConnect(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		APIToken       string `json:"api_token"`
		AutoDNSSync    bool   `json:"auto_dns_sync"`
		DefaultProxied bool   `json:"default_proxied"`
	}
⋮----
func (s *Server) handleCloudflarePrefs(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		AutoDNSSync    bool `json:"auto_dns_sync"`
		DefaultProxied bool `json:"default_proxied"`
	}
⋮----
func (s *Server) handleCloudflareDisconnect(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCloudflareZones(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCloudflareAddZone(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Domain string `json:"domain"`
	}
⋮----
func (s *Server) handleCloudflareSyncDNS(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Proxied *bool `json:"proxied"`
	}
⋮----
func (s *Server) handleCloudflarePullDNS(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCloudflareOneClickTunnel(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		DomainID    string `json:"domain_id"`
		Hostname    string `json:"hostname"`
		LocalTarget string `json:"local_target"`
	}
```

## File: internal/db/migrations/008_cloudflare.sql
```sql
-- 008_cloudflare.sql: Unified Cloudflare API integration (Zones, DNS Sync, 1-Click Tunnels)
CREATE TABLE IF NOT EXISTS cloudflare_config (
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    api_token_enc   TEXT NOT NULL DEFAULT '',
    account_id      TEXT NOT NULL DEFAULT '',
    account_name    TEXT NOT NULL DEFAULT '',
    auto_dns_sync   INTEGER NOT NULL DEFAULT 1,
    default_proxied INTEGER NOT NULL DEFAULT 1,
    verified_at     TEXT NOT NULL DEFAULT '',
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
```

## File: internal/modules/cloudflare_test.go
```go
package modules
⋮----
import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
)
⋮----
func TestCloudflareIntegrationRealAPIAndOneClickTunnel(t *testing.T)
⋮----
// Mock Cloudflare v4 API server to test real HTTP calls end-to-end
⋮----
var body map[string]any
⋮----
// 1. Bad token rejected
⋮----
// 2. Valid token verified, encrypted & stored
⋮----
// 3. List zones & Add zone
⋮----
// 4. Push DNS to Cloudflare & Pull from Cloudflare
⋮----
// 5. One-Click Cloudflare Tunnel + Automatic Proxied CNAME
⋮----
// 6. Disconnect wipes token cleanly
```

## File: internal/modules/cloudflare.go
```go
package modules
⋮----
import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)
⋮----
const defaultCloudflareAPI = "https://api.cloudflare.com/client/v4"
⋮----
// CloudflareStatus represents the sanitized Cloudflare integration state returned to UI (never exposes raw token).
type CloudflareStatus struct {
	Connected      bool   `json:"connected"`
	DemoMode       bool   `json:"demo_mode"`
	AccountID      string `json:"account_id"`
	AccountName    string `json:"account_name"`
	AutoDNSSync    bool   `json:"auto_dns_sync"`
	DefaultProxied bool   `json:"default_proxied"`
	VerifiedAt     string `json:"verified_at"`
}
⋮----
// CloudflareZone represents a domain zone in the connected Cloudflare account.
type CloudflareZone struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Status      string   `json:"status"`
	NameServers []string `json:"name_servers"`
	Plan        string   `json:"plan"`
}
⋮----
type cfAPIResponse struct {
	Success bool            `json:"success"`
	Errors  []struct{ Message string `json:"message"` } `json:"errors"`
⋮----
// CloudflareBaseURL overrides the API endpoint for unit testing; defaults to https://api.cloudflare.com/client/v4.
var CloudflareBaseURL = defaultCloudflareAPI
⋮----
func cfHTTPClient() *http.Client
⋮----
func isDemoCFToken(tok string) bool
⋮----
func cfDo(ctx context.Context, method, path, token string, body any) (json.RawMessage, error)
⋮----
var reader io.Reader
⋮----
var env cfAPIResponse
⋮----
func (h *HostingService) loadCloudflareToken(ctx context.Context) (token, accountID string, status *CloudflareStatus, err error)
⋮----
var enc, accID, accName, verAt string
var autoSync, defProx int
⋮----
// GetCloudflareStatus returns connection status without leaking the API token.
func (h *HostingService) GetCloudflareStatus(ctx context.Context) (*CloudflareStatus, error)
⋮----
// ConnectCloudflare verifies a Cloudflare API Token against Cloudflare API v4 (or sandbox cf_demo_ token)
// and persists it encrypted with AES-256-GCM.
func (h *HostingService) ConnectCloudflare(ctx context.Context, rawToken string, autoDNSSync, defaultProxied bool) (*CloudflareStatus, error)
⋮----
var accID, accName string
⋮----
// 1. Verify token
⋮----
// 2. Fetch primary account ID & name
⋮----
var accounts []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			}
⋮----
var err error
⋮----
// UpdateCloudflarePrefs updates auto_dns_sync and default_proxied without requiring re-entering the token.
func (h *HostingService) UpdateCloudflarePrefs(ctx context.Context, autoDNSSync, defaultProxied bool) (*CloudflareStatus, error)
⋮----
// DisconnectCloudflare wipes the stored Cloudflare token and configuration.
func (h *HostingService) DisconnectCloudflare(ctx context.Context) error
⋮----
// ListCloudflareZones returns all zones in the connected Cloudflare account.
func (h *HostingService) ListCloudflareZones(ctx context.Context) ([]CloudflareZone, error)
⋮----
// Reflect local TulparOS domains as active demo Cloudflare zones
⋮----
var id, name string
⋮----
var rawZones []struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Status      string   `json:"status"`
		NameServers []string `json:"name_servers"`
		Plan        struct {
			Name string `json:"name"`
		} `json:"plan"`
	}
⋮----
// AddZoneToCloudflare adds a domain to Cloudflare and returns its assigned NS1/NS2 nameservers.
func (h *HostingService) AddZoneToCloudflare(ctx context.Context, domainName string) (*CloudflareZone, error)
⋮----
var z struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		Status      string   `json:"status"`
		NameServers []string `json:"name_servers"`
	}
⋮----
func (h *HostingService) findOrCreateZoneID(ctx context.Context, token, accID, domainName string) (string, error)
⋮----
var zones []struct {
			ID string `json:"id"`
		}
⋮----
// PushDNSToCloudflare synchronizes all TulparOS dns_records for domainID up to Cloudflare DNS.
func (h *HostingService) PushDNSToCloudflare(ctx context.Context, domainID string, proxiedOverride *bool) (pushed int, zoneID string, err error)
⋮----
var domName string
⋮----
// Fetch existing CF records to update in place rather than duplicate
existing := map[string]string{} // "TYPE|FQDN" -> record_id
⋮----
var list []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
			Name string `json:"name"`
		}
⋮----
// PullDNSFromCloudflare imports DNS records from Cloudflare Zone into TulparOS dns_records.
func (h *HostingService) PullDNSFromCloudflare(ctx context.Context, domainID string) (imported int, err error)
⋮----
var cfRecs []struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Content  string `json:"content"`
		TTL      int    `json:"ttl"`
		Priority int    `json:"priority"`
		Proxied  bool   `json:"proxied"`
	}
⋮----
// CreateOneClickCloudflareTunnel provisions a Cloudflare Tunnel via API, attaches the DNS CNAME
// (<tunnel_id>.cfargotunnel.com, Proxied=true), and saves the encrypted tunnel token in TulparOS in 1 click!
func (h *HostingService) CreateOneClickCloudflareTunnel(ctx context.Context, userID, domainID, hostname, localTarget string) (*TunnelItem, string, error)
⋮----
var cfTunnelID, cfTunnelToken string
⋮----
// 1. Create Tunnel on Cloudflare
⋮----
var created struct {
			ID    string `json:"id"`
			Token string `json:"token"`
		}
⋮----
// Fetch token explicitly if not returned inline
⋮----
// 2. Configure remote ingress rule (hostname -> localTarget)
⋮----
// 3. Automatically create Proxied CNAME record in Cloudflare DNS
⋮----
// Mirror CNAME locally in TulparOS DNS if domainID was selected
⋮----
func rootDomainName(host string) string
⋮----
func minInt(a, b int) int
```

## File: web/src/components/CloudflarePanel.tsx
```typescript
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  CheckCircle2,
  Cloud,
  Copy,
  ExternalLink,
  Globe,
  Plus,
  RefreshCw,
  Unlink,
  Zap,
} from 'lucide-react';
import { api } from '../api';
import type { DomainItem, User } from '../types';
import { FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';
⋮----
export interface CloudflareStatus {
  connected: boolean;
  demo_mode: boolean;
  account_id: string;
  account_name: string;
  auto_dns_sync: boolean;
  default_proxied: boolean;
  verified_at: string;
}
⋮----
interface CloudflareZone {
  id: string;
  name: string;
  status: string;
  name_servers: string[];
  plan: string;
}
⋮----
interface Props {
  currentUser: User;
  domains: DomainItem[];
  onToast: (msg: string) => void;
  onTunnelCreated: () => void;
}
⋮----
// Add Zone Modal
⋮----
// 1-Click Tunnel Modal
⋮----
// ignore
⋮----
const connect = async (rawToken: string) =>
⋮----
const disconnect = async () =>
⋮----
const updatePrefs = async (autoDns: boolean, defaultProx: boolean) =>
⋮----
const handleAddZone = async (e: React.FormEvent) =>
⋮----
const handleOneClickTunnel = async (e: React.FormEvent) =>
⋮----
const copy = (txt: string) =>
⋮----
{/* Add Zone Modal */}
⋮----
<button type="button" className="btn" onClick=
⋮----
<FieldLabel label=
⋮----
{/* 1-Click Cloudflare Tunnel Modal */}
⋮----
setOcDomainId(val);
```

## File: .github/workflows/release.yml
```yaml
name: TulparOS Release
on:
  push:
    tags:
      - 'v*'
  workflow_dispatch:
permissions:
  contents: write
jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-node@v4
        with:
          node-version: '22'
          cache: 'npm'
          cache-dependency-path: web/package-lock.json
      - name: Build Embedded React UI
        working-directory: web
        run: npm ci && npm run build
      - uses: actions/setup-go@v5
        with:
          go-version: '1.23'
      - name: Run Go Test Suite
        run: go test ./...
      - name: Cross-Compile Release Binaries & SHA256SUMS
        shell: bash
        run: |
          set -euo pipefail
          VER="${GITHUB_REF_NAME:-v0.1.0}"
          COMMIT="$(git rev-parse --short HEAD)"
          DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
          LDFLAGS="-s -w -X github.com/tulparos/tulparos/internal/version.Version=${VER} -X github.com/tulparos/tulparos/internal/version.Commit=${COMMIT} -X github.com/tulparos/tulparos/internal/version.BuildDate=${DATE}"
          mkdir -p dist
          GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "${LDFLAGS}" -o dist/tulpar-windows-amd64.exe ./cmd/tulpar
          GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "${LDFLAGS}" -o dist/tulpar ./cmd/tulpar
          tar -czf dist/tulpar-linux-amd64.tar.gz -C dist tulpar && rm dist/tulpar
          GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "${LDFLAGS}" -o dist/tulpar ./cmd/tulpar
          tar -czf dist/tulpar-linux-arm64.tar.gz -C dist tulpar && rm dist/tulpar
          (cd dist && sha256sum tulpar-* > SHA256SUMS.txt)
          cat dist/SHA256SUMS.txt
      - name: Publish GitHub Release
        if: startsWith(github.ref, 'refs/tags/v')
        uses: softprops/action-gh-release@v2
        with:
          files: dist/*
          generate_release_notes: true
```

## File: cmd/tulpar/plugin.go
```go
package main
⋮----
import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"github.com/spf13/cobra"
	"github.com/tulparos/tulparos/internal/hooks"
	"github.com/tulparos/tulparos/internal/plugin"
)
⋮----
func newPluginCmd() *cobra.Command
```

## File: cmd/tulpar/service_other.go
```go
//go:build !windows
⋮----
package main
⋮----
import "context"
⋮----
func runMaybeAsService(_ string, _ func(ctx context.Context) error) (bool, error)
```

## File: cmd/tulpar/service_windows.go
```go
//go:build windows
⋮----
package main
⋮----
import (
	"context"
	"golang.org/x/sys/windows/svc"
)
⋮----
type windowsServiceHandler struct {
	run func(ctx context.Context) error
}
⋮----
func (h *windowsServiceHandler) Execute(_ []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32)
⋮----
const accepted = svc.AcceptStop | svc.AcceptShutdown
⋮----
func runMaybeAsService(serviceName string, run func(ctx context.Context) error) (bool, error)
```

## File: internal/api/handlers_crud.go
```go
package api
⋮----
import (
	"encoding/json"
	"net/http"
	"github.com/go-chi/chi/v5"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/modules"
)
⋮----
// --- Packages & Users & Webhooks CRUD ---
⋮----
func (s *Server) handleUpdatePackage(w http.ResponseWriter, r *http.Request)
⋮----
var req core.Package
⋮----
func (s *Server) handleDeletePackage(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Email     string `json:"email"`
		Password  string `json:"password"`
		Role      string `json:"role"`
		PackageID string `json:"package_id"`
	}
⋮----
func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleUpdateWebhook(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name    string `json:"name"`
		URL     string `json:"url"`
		Enabled bool   `json:"enabled"`
	}
⋮----
// --- Hosting Modules (DNS, Mail, DB, SFTP, Cron) Update Handlers ---
⋮----
func (s *Server) handleUpdateDNS(w http.ResponseWriter, r *http.Request)
⋮----
var req modules.DNSRecord
⋮----
func (s *Server) handleUpdateMailbox(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		QuotaMB     int    `json:"quota_mb"`
		HourlyLimit int    `json:"hourly_limit"`
		ForwardTo   string `json:"forward_to"`
		Password    string `json:"password"`
	}
⋮----
func (s *Server) handleUpdateDatabase(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		RemoteAccess bool   `json:"remote_access"`
		Password     string `json:"password"`
	}
⋮----
func (s *Server) handleUpdateSFTP(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		QuotaMB  int    `json:"quota_mb"`
		ReadOnly bool   `json:"read_only"`
		Password string `json:"password"`
	}
⋮----
func (s *Server) handleUpdateCron(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name     string `json:"name"`
		Schedule string `json:"schedule"`
		Command  string `json:"command"`
		Enabled  bool   `json:"enabled"`
	}
⋮----
// --- Faz 5 Ecosystem Update / Delete Handlers ---
⋮----
func (s *Server) handleUpdateTunnel(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name           string `json:"name"`
		PublicHostname string `json:"public_hostname"`
		LocalTarget    string `json:"local_target"`
		Token          string `json:"token"`
	}
⋮----
func (s *Server) handleUpdateGitDeploy(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		RepoURL  string `json:"repo_url"`
		Branch   string `json:"branch"`
		BuildCmd string `json:"build_cmd"`
	}
⋮----
func (s *Server) handleUpdateAlertChannel(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name    string `json:"name"`
		Target  string `json:"target"`
		Events  string `json:"events"`
		Secret  string `json:"secret"`
		Enabled bool   `json:"enabled"`
	}
⋮----
func (s *Server) handleUpdateNode(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name string `json:"name"`
		Host string `json:"host"`
		Port int    `json:"port"`
	}
⋮----
func (s *Server) handleDeleteMigration(w http.ResponseWriter, r *http.Request)
```

## File: internal/api/handlers_faz3.go
```go
package api
⋮----
import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"github.com/go-chi/chi/v5"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/filemgr"
	"github.com/tulparos/tulparos/internal/webstack"
)
⋮----
func (s *Server) sitesBaseDir() string
⋮----
// --- Domains & Web/Caddy ---
⋮----
func (s *Server) handleListDomains(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateDomain(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		core.Domain
		AutoCloudflare *bool `json:"auto_cloudflare"`
	}
⋮----
// Optional automatic Cloudflare Zone + DNS sync if connected
⋮----
// Fire WordPress-style domain.created action hook across all active plugins!
⋮----
func (s *Server) loadAuthorizedDomain(w http.ResponseWriter, r *http.Request) (*core.Domain, *core.AuthContext, bool)
⋮----
func (s *Server) handleUpdateDomain(w http.ResponseWriter, r *http.Request)
⋮----
var req core.Domain
⋮----
func (s *Server) handleDeleteDomain(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleDomainCaddyfile(w http.ResponseWriter, r *http.Request)
⋮----
// --- Smart Web File Manager (Path Traversal Protected) ---
⋮----
func (s *Server) handleFilesList(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleFileRead(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleFileWrite(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
⋮----
func (s *Server) handleFileMkdir(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Path string `json:"path"`
	}
⋮----
func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleFileZip(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Source string `json:"source"`
		Dest   string `json:"dest"`
	}
⋮----
func (s *Server) handleFileUnzip(w http.ResponseWriter, r *http.Request)
⋮----
// --- SSH & Deploy Keys ---
⋮----
func (s *Server) handleListSSHKeys(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleAddSSHKey(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name      string `json:"name"`
		PublicKey string `json:"public_key"`
	}
⋮----
func (s *Server) handleDeleteSSHKey(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleGenerateDeployKey(w http.ResponseWriter, r *http.Request)
⋮----
// --- WordPress-Style Plugins & Marketplace ---
⋮----
func (s *Server) handleListPlugins(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handlePluginMarketplace(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handlePluginUISlots(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleInstallPlugin(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		PluginID    string   `json:"plugin_id"`
		Permissions []string `json:"permissions"`
		AutoActive  bool     `json:"auto_activate"`
	}
⋮----
func (s *Server) handleUploadPluginZip(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleActivatePlugin(active bool) http.HandlerFunc
⋮----
var err error
⋮----
func (s *Server) handleUpdatePluginConfig(w http.ResponseWriter, r *http.Request)
⋮----
var cfg map[string]any
⋮----
func (s *Server) handleUninstallPlugin(w http.ResponseWriter, r *http.Request)
```

## File: internal/api/handlers_faz4.go
```go
package api
⋮----
import (
	"encoding/json"
	"net/http"
	"github.com/go-chi/chi/v5"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/modules"
	"github.com/tulparos/tulparos/internal/osadapter"
)
⋮----
// --- DNS ---
⋮----
func (s *Server) handleListDNS(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleAddDNS(w http.ResponseWriter, r *http.Request)
⋮----
var req modules.DNSRecord
⋮----
func (s *Server) handleDeleteDNS(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleApplyDNSTemplate(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleExportBIND(w http.ResponseWriter, r *http.Request)
⋮----
// --- Mail (Stalwart + DKIM/SPF/DMARC + SMTP Relay) ---
⋮----
func (s *Server) handleListMailboxes(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateMailbox(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		LocalPart   string `json:"local_part"`
		Password    string `json:"password"`
		QuotaMB     int    `json:"quota_mb"`
		HourlyLimit int    `json:"hourly_limit"`
		ForwardTo   string `json:"forward_to"`
	}
⋮----
func (s *Server) handleDeleteMailbox(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleMailHealth(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleGetSMTPRelay(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleSaveSMTPRelay(w http.ResponseWriter, r *http.Request)
⋮----
var cfg modules.SMTPRelayConfig
⋮----
// --- Databases (MariaDB / PostgreSQL / Valkey) ---
⋮----
func (s *Server) handleListDatabases(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateDatabase(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Engine       string `json:"engine"`
		DBName       string `json:"db_name"`
		DBUser       string `json:"db_user"`
		Password     string `json:"password"`
		RemoteAccess bool   `json:"remote_access"`
	}
⋮----
func (s *Server) handleToggleDBRemote(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		RemoteAccess bool `json:"remote_access"`
	}
⋮----
func (s *Server) handleDeleteDatabase(w http.ResponseWriter, r *http.Request)
⋮----
// --- SFTPGo Chroot ---
⋮----
func (s *Server) handleListSFTP(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateSFTP(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		DomainID string `json:"domain_id"`
		Username string `json:"username"`
		Password string `json:"password"`
		QuotaMB  int    `json:"quota_mb"`
		ReadOnly bool   `json:"read_only"`
	}
⋮----
var dom *core.Domain
⋮----
func (s *Server) handleDeleteSFTP(w http.ResponseWriter, r *http.Request)
⋮----
// --- Backups & Snapshots (Restic) ---
⋮----
func (s *Server) handleListBackups(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		DomainID string `json:"domain_id"`
		Target   string `json:"target"`
		Scope    string `json:"scope"`
	}
⋮----
func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request)
⋮----
// --- Unified Firewall (Windows Defender / Linux UFW / Sandbox) ---
⋮----
func (s *Server) handleListFirewall(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleAddFirewall(w http.ResponseWriter, r *http.Request)
⋮----
var rule osadapter.FirewallRule
⋮----
func (s *Server) handleDeleteFirewall(w http.ResponseWriter, r *http.Request)
⋮----
// --- Cron / Task Scheduler with Run Now & Execution History ---
⋮----
func (s *Server) handleListCrons(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateCron(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name     string `json:"name"`
		Schedule string `json:"schedule"`
		Command  string `json:"command"`
	}
⋮----
func (s *Server) handleRunCronNow(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleDeleteCron(w http.ResponseWriter, r *http.Request)
```

## File: internal/api/handlers_faz5.go
```go
package api
⋮----
import (
	"encoding/json"
	"io"
	"net/http"
	"github.com/go-chi/chi/v5"
	"github.com/tulparos/tulparos/internal/core"
)
⋮----
func impName(ac *core.AuthContext) string
⋮----
// --- 1. Tunnels (Cloudflare Tunnel / Tailscale) ---
⋮----
func (s *Server) handleListTunnels(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateTunnel(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		DomainID       string `json:"domain_id"`
		Provider       string `json:"provider"`
		Name           string `json:"name"`
		PublicHostname string `json:"public_hostname"`
		LocalTarget    string `json:"local_target"`
		Token          string `json:"token"`
	}
⋮----
func (s *Server) handleToggleTunnel(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleDeleteTunnel(w http.ResponseWriter, r *http.Request)
⋮----
// --- 2. WordPress Toolkit & Staging ---
⋮----
func (s *Server) handleListWordPress(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleInstallWordPress(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		DomainID   string `json:"domain_id"`
		SiteTitle  string `json:"site_title"`
		AdminUser  string `json:"admin_user"`
		AdminEmail string `json:"admin_email"`
	}
⋮----
func (s *Server) handleCloneWordPressStaging(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handlePushWordPressLive(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handlePatchWordPress(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		DebugMode  bool `json:"debug_mode"`
		AutoUpdate bool `json:"auto_update"`
	}
⋮----
func (s *Server) handleDeleteWordPress(w http.ResponseWriter, r *http.Request)
⋮----
// --- 3. Git Auto-Deploy ---
⋮----
func (s *Server) handleListGitDeploys(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateGitDeploy(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		DomainID string `json:"domain_id"`
		RepoURL  string `json:"repo_url"`
		Branch   string `json:"branch"`
		BuildCmd string `json:"build_cmd"`
	}
⋮----
func (s *Server) handleTriggerGitDeploy(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleDeleteGitDeploy(w http.ResponseWriter, r *http.Request)
⋮----
// Public inbound webhook endpoint for GitHub (X-Hub-Signature-256) / GitLab (X-Gitlab-Token).
func (s *Server) handlePublicGitWebhook(w http.ResponseWriter, r *http.Request)
⋮----
// --- 4. cPanel / Plesk Migration Importer ---
⋮----
func (s *Server) handleListMigrations(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleRunMigration(w http.ResponseWriter, r *http.Request)
⋮----
var sourcePanel, archiveName, targetDomain string
var zipBytes []byte
⋮----
var req struct {
			SourcePanel  string `json:"source_panel"`
			ArchiveName  string `json:"archive_name"`
			TargetDomain string `json:"target_domain"`
		}
⋮----
// --- 5. Security Advisor & Alert Channels ---
⋮----
func (s *Server) handleSecurityAdvisor(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleApplySecurityFix(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateAlertChannel(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Provider string `json:"provider"`
		Name     string `json:"name"`
		Target   string `json:"target"`
		Secret   string `json:"secret"`
		Events   string `json:"events"`
	}
⋮----
func (s *Server) handleTestAlertChannel(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleDeleteAlertChannel(w http.ResponseWriter, r *http.Request)
⋮----
// --- 6. Multi-Server RemoteAgent & Resource Isolation ---
⋮----
func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleAddNode(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name   string `json:"name"`
		Host   string `json:"host"`
		Port   int    `json:"port"`
		OSType string `json:"os_type"`
		Arch   string `json:"arch"`
	}
⋮----
func (s *Server) handlePingNode(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		CPUPct  float64 `json:"cpu_pct"`
		MemPct  float64 `json:"mem_pct"`
		DiskPct float64 `json:"disk_pct"`
	}
⋮----
func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleApplyResourceLimit(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		UserID      string `json:"user_id"`
		CPUQuotaPct int    `json:"cpu_quota_pct"`
		RAMLimitMB  int    `json:"ram_limit_mb"`
		IOWeight    int    `json:"io_weight"`
		MaxProcs    int    `json:"max_procs"`
	}
```

## File: internal/api/handlers_prod.go
```go
package api
⋮----
import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"time"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/modules"
)
⋮----
// --- 1. Public Multi-Server RemoteAgent Heartbeat (Bearer Token Authenticated) ---
⋮----
func (s *Server) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		CPUPct       float64 `json:"cpu_pct"`
		MemPct       float64 `json:"mem_pct"`
		DiskPct      float64 `json:"disk_pct"`
		DomainsCount int     `json:"domains_count"`
	}
⋮----
// --- 2. Real Usage Collector Manual Trigger ---
⋮----
func (s *Server) handleUsageScan(w http.ResponseWriter, r *http.Request)
⋮----
// --- 3. DDNS Watcher API ---
⋮----
func (s *Server) handleGetDDNS(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleSaveDDNS(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Enabled     bool   `json:"enabled"`
		Provider    string `json:"provider"`
		IntervalSec int    `json:"interval_sec"`
	}
⋮----
func (s *Server) handleSyncDDNS(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		IP string `json:"ip"`
	}
⋮----
// --- 4. Mail Queue API (plan.md §11.1) ---
⋮----
func (s *Server) handleListMailQueue(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleEnqueueMail(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		DomainID  string `json:"domain_id"`
		Sender    string `json:"sender"`
		Recipient string `json:"recipient"`
		Subject   string `json:"subject"`
	}
⋮----
func (s *Server) handleRetryMailQueue(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleDeleteMailQueue(w http.ResponseWriter, r *http.Request)
⋮----
// --- 5. Interactive WebSocket Terminal (/api/v1/terminal/ws for xterm.js) ---
⋮----
var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  2048,
	WriteBufferSize: 2048,
	CheckOrigin:     func(r *http.Request) bool { return true },
}
⋮----
func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request)
⋮----
var cmdBuf strings.Builder
⋮----
case 0x7f, '\b': // Backspace
⋮----
case 0x03: // Ctrl+C
⋮----
func (s *Server) execTerminalLine(ctx context.Context, ac *core.AuthContext, line string) string
⋮----
var b strings.Builder
```

## File: internal/api/handlers_runtimes.go
```go
package api
⋮----
import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"github.com/go-chi/chi/v5"
	"github.com/tulparos/tulparos/internal/core"
)
⋮----
func (s *Server) runtimesBaseDir() string
⋮----
func (s *Server) handleListRuntimes(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCheckRuntimeUpdates(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleInstallRuntime(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleSetDefaultRuntime(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handlePatchRuntime(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		AutoUpdate        bool   `json:"auto_update"`
		MemoryLimit       string `json:"memory_limit"`
		UploadMaxFilesize string `json:"upload_max_filesize"`
		MaxExecutionTime  int    `json:"max_execution_time"`
	}
⋮----
func (s *Server) handleUninstallRuntime(w http.ResponseWriter, r *http.Request)
```

## File: internal/api/openapi.go
```go
package api
⋮----
import (
	"net/http"
	"github.com/tulparos/tulparos/internal/version"
)
⋮----
func (s *Server) handleOpenAPI(w http.ResponseWriter, _ *http.Request)
⋮----
func (s *Server) handleDocsHTML(w http.ResponseWriter, _ *http.Request)
```

## File: internal/api/tls_test.go
```go
package api
⋮----
import (
	"crypto/tls"
	"path/filepath"
	"testing"
)
⋮----
func TestEnsureSelfSignedTLS(t *testing.T)
⋮----
// Second call reuses existing files cleanly
```

## File: internal/api/tls.go
```go
package api
⋮----
import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)
⋮----
// EnsureSelfSignedTLS generates (or reuses) a valid ECDSA P-256 TLS certificate with SANs
// so production TulparOS serves HTTPS by default (plan.md §11.2).
func EnsureSelfSignedTLS(certsDir, hostname string) (certPath, keyPath string, err error)
```

## File: internal/auth/auth_test.go
```go
package auth
⋮----
import (
	"testing"
	"time"
)
⋮----
func TestArgon2idHashAndVerify(t *testing.T)
⋮----
func TestBruteForceGuard(t *testing.T)
⋮----
func TestTOTPGenerate(t *testing.T)
```

## File: internal/auth/auth.go
```go
package auth
⋮----
import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/argon2"
)
⋮----
const (
	argonTime    uint32 = 2
	argonMemory  uint32 = 32 * 1024 // 32 MiB — balanced for lightweight control panel
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
	saltLen             = 16
)
⋮----
argonMemory  uint32 = 32 * 1024 // 32 MiB — balanced for lightweight control panel
⋮----
// HashPassword hashes a plaintext password with Argon2id and a random 16-byte salt.
func HashPassword(password string) (string, error)
⋮----
// VerifyPassword checks plaintext against a PHC-formatted Argon2id hash in constant time.
func VerifyPassword(password, encoded string) bool
⋮----
var mem uint32
var iter uint32
var par uint8
⋮----
// GenerateToken returns a cryptographically random hex token and its SHA-256 digest.
func GenerateToken(numBytes int) (plain string, hashHex string, err error)
⋮----
// HashToken returns the lowercase SHA-256 hex digest of a session or API token.
func HashToken(token string) string
⋮----
// GenerateTOTP creates a new TOTP 2FA secret and otpauth:// URI for authenticator apps.
func GenerateTOTP(username string) (secret string, otpURL string, err error)
⋮----
// VerifyTOTP validates a 6-digit TOTP code against a base32 secret.
func VerifyTOTP(code, secret string) bool
⋮----
// BruteForceGuard enforces sliding-window login failure lockouts per IP/key.
type BruteForceGuard struct {
	mu          sync.Mutex
	maxAttempts int
	window      time.Duration
	lockout     time.Duration
	attempts    map[string][]time.Time
	lockedUntil map[string]time.Time
}
⋮----
// NewBruteForceGuard creates a guard allowing maxAttempts within window before locking for lockout.
func NewBruteForceGuard(maxAttempts int, window, lockout time.Duration) *BruteForceGuard
⋮----
// Check returns remaining lockout duration if key is currently blocked.
func (g *BruteForceGuard) Check(key string) (blocked bool, retryAfter time.Duration)
⋮----
// RecordFailure logs a failed authentication attempt and locks the key if threshold is exceeded.
func (g *BruteForceGuard) RecordFailure(key string) (lockedNow bool)
⋮----
// Reset clears failure history after a successful login.
func (g *BruteForceGuard) Reset(key string)
```

## File: internal/core/domains_ssh.go
```go
package core
⋮----
import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
)
⋮----
var validDomainRegex = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)
⋮----
// Domain represents a managed web site / domain inside TulparOS Domain Hub.
type Domain struct {
	ID              string   `json:"id"`
	UserID          string   `json:"user_id"`
	NodeID          string   `json:"node_id"`
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	DocumentRoot    string   `json:"document_root"`
	RuntimeType     string   `json:"runtime_type"`
	RuntimeVersion  string   `json:"runtime_version"`
	ProxyTarget     string   `json:"proxy_target,omitempty"`
	PHPExtensions   []string `json:"php_extensions"`
	SSLEnabled      bool     `json:"ssl_enabled"`
	ForceHTTPS      bool     `json:"force_https"`
	MaintenanceMode bool     `json:"maintenance_mode"`
	IPAddress       string   `json:"ip_address"`
	Status          string   `json:"status"`
	CreatedAt       string   `json:"created_at"`
}
⋮----
// SSHKey represents a user SSH public key or per-domain generated ed25519 Deploy Key.
type SSHKey struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	DomainID    string `json:"domain_id,omitempty"`
	Name        string `json:"name"`
	KeyType     string `json:"key_type"` // user | deploy
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
	CreatedAt   string `json:"created_at"`
}
⋮----
KeyType     string `json:"key_type"` // user | deploy
⋮----
// CreateDomain validates domain syntax, enforces package max_domains quota, creates site directory, and stores DB record.
func (s *Service) CreateDomain(ctx context.Context, owner *User, sitesBaseDir string, req Domain) (*Domain, error)
⋮----
// Enforce package max_domains quota for non-admin accounts.
⋮----
var currentCount int
⋮----
// GetDomain fetches a single domain by ID.
func (s *Service) GetDomain(ctx context.Context, id string) (*Domain, error)
⋮----
var d Domain
var extJSON string
var ssl, fhttps, maint int
⋮----
// ListDomains returns domains visible to actor (Admin sees all; Reseller sees own + customers; Customer sees own).
func (s *Service) ListDomains(ctx context.Context, actor *User) ([]Domain, error)
⋮----
var rows *sql.Rows
var err error
const cols = `id, user_id, node_id, name, type, document_root, runtime_type, runtime_version,
	              proxy_target, php_extensions_json, ssl_enabled, force_https, maintenance_mode, ip_address, status, created_at`
⋮----
// CanAccessDomain enforces tenant isolation on domain operations.
func (s *Service) CanAccessDomain(ctx context.Context, actor *User, d *Domain) bool
⋮----
// UpdateDomain updates runtime, PHP extensions, SSL, force HTTPS, maintenance mode, or IP.
func (s *Service) UpdateDomain(ctx context.Context, id string, upd Domain) (*Domain, error)
⋮----
// DeleteDomain removes a domain record (and updates used_domains count).
func (s *Service) DeleteDomain(ctx context.Context, d *Domain) error
⋮----
// AddSSHPublicKey validates and stores a user SSH public key.
func (s *Service) AddSSHPublicKey(ctx context.Context, userID, name, publicKey string) (*SSHKey, error)
⋮----
// GenerateDeployKey generates an ed25519 SSH Deploy Key pair for a domain (returns private key once for Git/CI).
func (s *Service) GenerateDeployKey(ctx context.Context, userID, domainID, domainName string) (privatePEM string, key *SSHKey, err error)
⋮----
// ListSSHKeys returns all user SSH keys and deploy keys for userID.
func (s *Service) ListSSHKeys(ctx context.Context, userID string) ([]SSHKey, error)
⋮----
var k SSHKey
⋮----
// DeleteSSHKey removes an SSH or Deploy key owned by userID.
func (s *Service) DeleteSSHKey(ctx context.Context, userID, keyID string) error
⋮----
func boolToInt(b bool) int
```

## File: internal/core/service_crud.go
```go
package core
⋮----
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"github.com/tulparos/tulparos/internal/auth"
)
⋮----
// UpdatePackage modifies an existing hosting package owned by the actor (or any package for admins).
func (s *Service) UpdatePackage(ctx context.Context, actor *User, id string, p Package) (*Package, error)
⋮----
var ownerID string
⋮----
// DeletePackage deletes a hosting package if no active accounts are assigned to it.
func (s *Service) DeletePackage(ctx context.Context, actor *User, id string) error
⋮----
var assigned int
⋮----
// UpdateUser updates an account's email, optional password, role (admin only), and assigned package.
func (s *Service) UpdateUser(ctx context.Context, actor *User, targetID, email, newPassword, role, packageID string) (*User, error)
⋮----
var pkgExists int
⋮----
var subCount int
⋮----
// DeleteUser removes a managed reseller or customer account (never self or root admin).
func (s *Service) DeleteUser(ctx context.Context, actor *User, targetID string) error
⋮----
// UpdateWebhook updates an outbound webhook's name, target URL, and enabled flag.
func (s *Service) UpdateWebhook(ctx context.Context, userID, id, name, targetURL string, enabled bool) error
```

## File: internal/core/webhooks.go
```go
package core
⋮----
import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)
⋮----
// SignWebhookPayload computes HMAC-SHA256 hex signature for outbound webhooks (plan.md §11.3).
func SignWebhookPayload(secret string, body []byte) string
⋮----
// DispatchWebhook sends an HMAC-signed JSON webhook event and returns the HTTP status code.
func DispatchWebhook(ctx context.Context, targetURL, secret, event string, data any) (int, error)
```

## File: internal/db/migrations/001_init.sql
```sql
-- 001_init.sql: TulparOS Core initial schema (Faz 0 foundation)
CREATE TABLE IF NOT EXISTS nodes (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    os_type     TEXT NOT NULL,
    arch        TEXT NOT NULL,
    is_local    INTEGER NOT NULL DEFAULT 1,
    status      TEXT NOT NULL DEFAULT 'online',
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS settings (
    key         TEXT PRIMARY KEY,
    value       TEXT NOT NULL,
    encrypted   INTEGER NOT NULL DEFAULT 0,
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS audit_logs (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    actor           TEXT NOT NULL,
    impersonated_by TEXT,
    action          TEXT NOT NULL,
    target          TEXT NOT NULL,
    ip_address      TEXT,
    details_json    TEXT,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at DESC);
```

## File: internal/db/migrations/002_auth_rbac.sql
```sql
-- 002_auth_rbac.sql: Multi-tenant Auth, RBAC (Admin -> Reseller -> Customer), Packages, Quotas, API Keys, Webhooks & Templates
CREATE TABLE IF NOT EXISTS users (
    id              TEXT PRIMARY KEY,
    username        TEXT NOT NULL UNIQUE,
    email           TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    role            TEXT NOT NULL CHECK (role IN ('admin', 'reseller', 'customer')),
    parent_id       TEXT REFERENCES users(id) ON DELETE SET NULL,
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    totp_secret_enc TEXT,
    totp_enabled    INTEGER NOT NULL DEFAULT 0,
    locale          TEXT NOT NULL DEFAULT 'tr',
    branding_json   TEXT NOT NULL DEFAULT '{}',
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_users_parent ON users(parent_id);
CREATE INDEX IF NOT EXISTS idx_users_role ON users(role);
CREATE TABLE IF NOT EXISTS sessions (
    token_hash      TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    impersonator_id TEXT REFERENCES users(id) ON DELETE SET NULL,
    ip_address      TEXT,
    user_agent      TEXT,
    expires_at      TEXT NOT NULL,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
CREATE TABLE IF NOT EXISTS packages (
    id                    TEXT PRIMARY KEY,
    owner_id              TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name                  TEXT NOT NULL,
    disk_mb               INTEGER NOT NULL DEFAULT 10240,
    bandwidth_mb          INTEGER NOT NULL DEFAULT 102400,
    max_inodes            INTEGER NOT NULL DEFAULT 150000,
    quota_policy          TEXT NOT NULL DEFAULT 'soft' CHECK (quota_policy IN ('soft', 'hard')),
    max_domains           INTEGER NOT NULL DEFAULT 5,
    max_subdomains        INTEGER NOT NULL DEFAULT 20,
    max_databases         INTEGER NOT NULL DEFAULT 5,
    max_mailboxes         INTEGER NOT NULL DEFAULT 10,
    hourly_mail_limit     INTEGER NOT NULL DEFAULT 100,
    max_ftp_accounts      INTEGER NOT NULL DEFAULT 5,
    max_cron_jobs         INTEGER NOT NULL DEFAULT 5,
    cpu_limit_pct         INTEGER NOT NULL DEFAULT 100,
    ram_limit_mb          INTEGER NOT NULL DEFAULT 1024,
    allowed_runtimes_json TEXT NOT NULL DEFAULT '["static","php","node"]',
    created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS subscriptions (
    user_id           TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    package_id        TEXT NOT NULL REFERENCES packages(id) ON DELETE RESTRICT,
    used_disk_mb      INTEGER NOT NULL DEFAULT 0,
    used_bandwidth_mb INTEGER NOT NULL DEFAULT 0,
    used_inodes       INTEGER NOT NULL DEFAULT 0,
    used_domains      INTEGER NOT NULL DEFAULT 0,
    used_databases    INTEGER NOT NULL DEFAULT 0,
    used_mailboxes    INTEGER NOT NULL DEFAULT 0,
    updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS api_keys (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    key_prefix   TEXT NOT NULL,
    key_hash     TEXT NOT NULL UNIQUE,
    scopes_json  TEXT NOT NULL DEFAULT '["read","write"]',
    last_used_at TEXT,
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS webhooks (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    url         TEXT NOT NULL,
    secret_enc  TEXT NOT NULL,
    events_json TEXT NOT NULL DEFAULT '["*"]',
    enabled     INTEGER NOT NULL DEFAULT 1,
    last_status INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS notification_templates (
    id         TEXT PRIMARY KEY,
    owner_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_key  TEXT NOT NULL,
    locale     TEXT NOT NULL DEFAULT 'tr',
    subject    TEXT NOT NULL,
    body       TEXT NOT NULL,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(owner_id, event_key, locale)
);
```

## File: internal/db/migrations/003_plugins_domains.sql
```sql
-- 003_plugins_domains.sql: Domains, Web/Runtime Config, Plugins & SSH/Deploy Keys
CREATE TABLE IF NOT EXISTS domains (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    node_id             TEXT NOT NULL DEFAULT 'local',
    name                TEXT NOT NULL UNIQUE,
    type                TEXT NOT NULL DEFAULT 'primary' CHECK (type IN ('primary', 'addon', 'subdomain', 'alias', 'redirect')),
    document_root       TEXT NOT NULL,
    runtime_type        TEXT NOT NULL DEFAULT 'php' CHECK (runtime_type IN ('static', 'php', 'node', 'python', 'proxy')),
    runtime_version     TEXT NOT NULL DEFAULT '8.3',
    proxy_target        TEXT NOT NULL DEFAULT '',
    php_extensions_json TEXT NOT NULL DEFAULT '["opcache","mbstring","zip","gd","pdo_mysql"]',
    ssl_enabled         INTEGER NOT NULL DEFAULT 1,
    force_https         INTEGER NOT NULL DEFAULT 1,
    maintenance_mode    INTEGER NOT NULL DEFAULT 0,
    ip_address          TEXT NOT NULL DEFAULT '0.0.0.0',
    status              TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_domains_user ON domains(user_id);
CREATE TABLE IF NOT EXISTS plugins (
    id                       TEXT PRIMARY KEY,
    name                     TEXT NOT NULL,
    version                  TEXT NOT NULL,
    author                   TEXT NOT NULL DEFAULT 'Community',
    runtime                  TEXT NOT NULL DEFAULT 'sandbox-js' CHECK (runtime IN ('sandbox-js', 'process-rpc')),
    status                   TEXT NOT NULL DEFAULT 'installed' CHECK (status IN ('installed', 'active', 'disabled', 'error')),
    manifest_json            TEXT NOT NULL,
    granted_permissions_json TEXT NOT NULL DEFAULT '[]',
    config_json              TEXT NOT NULL DEFAULT '{}',
    last_error               TEXT NOT NULL DEFAULT '',
    installed_at             TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at               TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS ssh_keys (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id   TEXT REFERENCES domains(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    key_type    TEXT NOT NULL DEFAULT 'user' CHECK (key_type IN ('user', 'deploy')),
    public_key  TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_ssh_keys_user ON ssh_keys(user_id);
```

## File: internal/db/migrations/004_hosting_modules.sql
```sql
-- 004_hosting_modules.sql: First-Party Hosting Modules (DNS, Mail/Stalwart, MariaDB/PostgreSQL/Valkey, SFTPGo, Restic Backups, Cron Jobs)
CREATE TABLE IF NOT EXISTS dns_records (
    id          TEXT PRIMARY KEY,
    domain_id   TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    record_type TEXT NOT NULL CHECK (record_type IN ('A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA', 'NS')),
    name        TEXT NOT NULL,
    value       TEXT NOT NULL,
    ttl         INTEGER NOT NULL DEFAULT 3600,
    priority    INTEGER NOT NULL DEFAULT 0,
    proxied     INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_dns_domain ON dns_records(domain_id);
CREATE TABLE IF NOT EXISTS mailboxes (
    id                    TEXT PRIMARY KEY,
    domain_id             TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    address               TEXT NOT NULL UNIQUE,
    password_hash         TEXT NOT NULL,
    quota_mb              INTEGER NOT NULL DEFAULT 1024,
    used_mb               INTEGER NOT NULL DEFAULT 0,
    forward_to            TEXT NOT NULL DEFAULT '',
    autoresponder_enabled INTEGER NOT NULL DEFAULT 0,
    autoresponder_subject TEXT NOT NULL DEFAULT '',
    autoresponder_body    TEXT NOT NULL DEFAULT '',
    hourly_limit          INTEGER NOT NULL DEFAULT 100,
    status                TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_mailboxes_domain ON mailboxes(domain_id);
CREATE TABLE IF NOT EXISTS hosted_databases (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id     TEXT REFERENCES domains(id) ON DELETE SET NULL,
    engine        TEXT NOT NULL CHECK (engine IN ('mariadb', 'postgresql', 'valkey')),
    db_name       TEXT NOT NULL UNIQUE,
    db_user       TEXT NOT NULL,
    password_enc  TEXT NOT NULL,
    remote_access INTEGER NOT NULL DEFAULT 0,
    size_mb       REAL NOT NULL DEFAULT 0.2,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_hosted_db_user ON hosted_databases(user_id);
CREATE TABLE IF NOT EXISTS sftp_accounts (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id    TEXT REFERENCES domains(id) ON DELETE CASCADE,
    username     TEXT NOT NULL UNIQUE,
    password_enc TEXT NOT NULL,
    home_dir     TEXT NOT NULL,
    quota_mb     INTEGER NOT NULL DEFAULT 5120,
    read_only    INTEGER NOT NULL DEFAULT 0,
    status       TEXT NOT NULL DEFAULT 'active',
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS backups (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id   TEXT REFERENCES domains(id) ON DELETE SET NULL,
    domain_name TEXT NOT NULL DEFAULT '',
    engine      TEXT NOT NULL DEFAULT 'restic',
    target      TEXT NOT NULL DEFAULT 'local' CHECK (target IN ('local', 's3', 'r2', 'sftp')),
    scope       TEXT NOT NULL DEFAULT 'full' CHECK (scope IN ('full', 'files', 'database', 'snapshot')),
    archive_path TEXT NOT NULL DEFAULT '',
    size_mb     REAL NOT NULL DEFAULT 0,
    snapshot_id TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'completed',
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS cron_jobs (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id        TEXT REFERENCES domains(id) ON DELETE SET NULL,
    name             TEXT NOT NULL,
    schedule         TEXT NOT NULL,
    command          TEXT NOT NULL,
    enabled          INTEGER NOT NULL DEFAULT 1,
    last_run_at      TEXT,
    last_exit_code   INTEGER NOT NULL DEFAULT 0,
    last_duration_ms INTEGER NOT NULL DEFAULT 0,
    last_output      TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
```

## File: internal/db/migrations/005_runtimes.sql
```sql
-- 005_runtimes.sql: Advanced PHP / Node.js / Python Runtime Version Manager with Auto-Update & php.ini settings
CREATE TABLE IF NOT EXISTS runtimes (
    id                  TEXT PRIMARY KEY,
    engine              TEXT NOT NULL CHECK (engine IN ('php', 'node', 'python')),
    channel             TEXT NOT NULL,
    installed_version   TEXT NOT NULL DEFAULT '',
    latest_version      TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'available' CHECK (status IN ('installed', 'available', 'update_available')),
    is_default          INTEGER NOT NULL DEFAULT 0,
    auto_update         INTEGER NOT NULL DEFAULT 0,
    eol_date            TEXT NOT NULL DEFAULT '',
    install_path        TEXT NOT NULL DEFAULT '',
    memory_limit        TEXT NOT NULL DEFAULT '256M',
    upload_max_filesize TEXT NOT NULL DEFAULT '64M',
    max_execution_time  INTEGER NOT NULL DEFAULT 60,
    updated_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE INDEX IF NOT EXISTS idx_runtimes_engine ON runtimes(engine);
```

## File: internal/db/migrations/006_faz5_ecosystem.sql
```sql
-- Faz 5: Ecosystem Modules (Tunnels, WordPress Toolkit, Git Auto-Deploy, Migrations, Security Advisor, Alerts, Multi-Server Nodes)
CREATE TABLE IF NOT EXISTS tunnels (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id       TEXT DEFAULT '',
    provider        TEXT NOT NULL CHECK (provider IN ('cloudflare', 'tailscale')),
    name            TEXT NOT NULL,
    public_hostname TEXT NOT NULL,
    local_target    TEXT NOT NULL DEFAULT 'http://127.0.0.1:80',
    token_enc       TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'stopped')),
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS wordpress_sites (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id     TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    site_title    TEXT NOT NULL,
    site_url      TEXT NOT NULL,
    install_path  TEXT NOT NULL,
    admin_user    TEXT NOT NULL,
    admin_email   TEXT NOT NULL,
    wp_version    TEXT NOT NULL DEFAULT '6.7.2',
    db_name       TEXT NOT NULL,
    is_staging    INTEGER NOT NULL DEFAULT 0,
    parent_wp_id  TEXT DEFAULT '',
    debug_mode    INTEGER NOT NULL DEFAULT 0,
    auto_update   INTEGER NOT NULL DEFAULT 1,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS git_deploys (
    id                  TEXT PRIMARY KEY,
    user_id             TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    domain_id           TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    repo_url            TEXT NOT NULL,
    branch              TEXT NOT NULL DEFAULT 'main',
    build_cmd           TEXT NOT NULL DEFAULT '',
    webhook_token       TEXT NOT NULL UNIQUE,
    webhook_secret_enc  TEXT NOT NULL DEFAULT '',
    last_commit         TEXT NOT NULL DEFAULT '',
    last_status         TEXT NOT NULL DEFAULT 'idle',
    last_log            TEXT NOT NULL DEFAULT '',
    last_deployed_at    TEXT,
    created_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS migration_jobs (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source_panel  TEXT NOT NULL CHECK (source_panel IN ('cpanel', 'plesk')),
    archive_name  TEXT NOT NULL,
    target_domain TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'completed',
    files_count   INTEGER NOT NULL DEFAULT 0,
    dbs_count     INTEGER NOT NULL DEFAULT 0,
    dns_count     INTEGER NOT NULL DEFAULT 0,
    log_text      TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS security_fixes (
    check_id  TEXT PRIMARY KEY,
    fixed_by  TEXT NOT NULL,
    detail    TEXT NOT NULL DEFAULT '',
    fixed_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS alert_channels (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider   TEXT NOT NULL CHECK (provider IN ('telegram', 'discord', 'webhook', 'email')),
    name       TEXT NOT NULL,
    target     TEXT NOT NULL,
    secret_enc TEXT NOT NULL DEFAULT '',
    events     TEXT NOT NULL DEFAULT 'uptime,security,backup',
    enabled    INTEGER NOT NULL DEFAULT 1,
    last_sent  TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS remote_nodes (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL UNIQUE,
    host          TEXT NOT NULL,
    port          INTEGER NOT NULL DEFAULT 8443,
    os_type       TEXT NOT NULL CHECK (os_type IN ('windows', 'linux')),
    arch          TEXT NOT NULL DEFAULT 'amd64',
    token_enc     TEXT NOT NULL DEFAULT '',
    status        TEXT NOT NULL DEFAULT 'online' CHECK (status IN ('online', 'offline', 'degraded')),
    cpu_pct       REAL NOT NULL DEFAULT 0,
    mem_pct       REAL NOT NULL DEFAULT 0,
    disk_pct      REAL NOT NULL DEFAULT 0,
    domains_count INTEGER NOT NULL DEFAULT 0,
    is_local      INTEGER NOT NULL DEFAULT 0,
    last_seen_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS resource_limits (
    user_id       TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    engine        TEXT NOT NULL DEFAULT 'sandbox',
    cpu_quota_pct INTEGER NOT NULL DEFAULT 100,
    ram_limit_mb  INTEGER NOT NULL DEFAULT 1024,
    io_weight     INTEGER NOT NULL DEFAULT 100,
    max_procs     INTEGER NOT NULL DEFAULT 64,
    enforced      INTEGER NOT NULL DEFAULT 1,
    updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
```

## File: internal/db/migrations/007_queue_ddns.sql
```sql
-- 007_queue_ddns.sql: Mail Queue & Dynamic DNS (DDNS) Watcher state
CREATE TABLE IF NOT EXISTS mail_queue (
    id          TEXT PRIMARY KEY,
    domain_id   TEXT REFERENCES domains(id) ON DELETE CASCADE,
    sender      TEXT NOT NULL,
    recipient   TEXT NOT NULL,
    subject     TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'deferred', 'sent', 'failed')),
    attempts    INTEGER NOT NULL DEFAULT 0,
    last_error  TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
CREATE TABLE IF NOT EXISTS ddns_config (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    enabled       INTEGER NOT NULL DEFAULT 0,
    provider      TEXT NOT NULL DEFAULT 'local',
    last_ip       TEXT NOT NULL DEFAULT '',
    interval_sec  INTEGER NOT NULL DEFAULT 300,
    last_checked  TEXT NOT NULL DEFAULT '',
    updated_count INTEGER NOT NULL DEFAULT 0
);
```

## File: internal/db/db_test.go
```go
package db
⋮----
import (
	"context"
	"path/filepath"
	"testing"
)
⋮----
func TestOpenMigrateAndWAL(t *testing.T)
⋮----
var mode string
⋮----
// Verify writer inserts and reader sees it immediately.
⋮----
var val string
⋮----
// Verify migrations are idempotent.
```

## File: internal/db/db.go
```go
package db
⋮----
import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	_ "modernc.org/sqlite"
)
⋮----
//go:embed migrations/*.sql
var migrationsFS embed.FS
⋮----
// Store manages TulparOS SQLite connections with a single-writer / multi-reader pool
// to prevent SQLITE_BUSY errors under concurrent workloads (plan.md §11.5 #3).
type Store struct {
	Writer *sql.DB
	Reader *sql.DB
	path   string
}
⋮----
// Open initializes the SQLite database in WAL mode and runs embedded migrations.
func Open(dbPath string) (*Store, error)
⋮----
func fileDSN(absPath string) string
⋮----
func configurePragmas(db *sql.DB, readOnly bool) error
⋮----
// Migrate applies all pending SQL migrations in lexical order.
func (s *Store) Migrate(ctx context.Context) error
⋮----
const createTable = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version    TEXT PRIMARY KEY,
	applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);`
⋮----
var files []string
⋮----
var exists int
⋮----
// Ping verifies both writer and reader connections.
func (s *Store) Ping(ctx context.Context) error
⋮----
// Close releases all SQLite handles (essential before Windows file cleanup).
func (s *Store) Close() error
⋮----
var firstErr error
```

## File: internal/filemgr/manager_test.go
```go
package filemgr
⋮----
import (
	"path/filepath"
	"testing"
)
⋮----
func TestFileManagerCRUDZipAndTraversalGuard(t *testing.T)
⋮----
// Path traversal attempt must resolve safely inside root, never outside.
⋮----
// Zip & Unzip round-trip
```

## File: internal/filemgr/manager.go
```go
package filemgr
⋮----
import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)
⋮----
// Entry represents a file or directory inside a domain's document root.
type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	ModTime string `json:"mod_time"`
}
⋮----
// SafeJoin resolves relPath strictly inside rootDir and blocks any Path Traversal escape (plan.md §11.2).
func SafeJoin(rootDir, relPath string) (string, error)
⋮----
// List returns sorted directories and files under rootDir/relPath.
func List(rootDir, relPath string) ([]Entry, error)
⋮----
// ReadFile reads a text file (capped at 2 MB for safe web editing).
func ReadFile(rootDir, relPath string) (string, error)
⋮----
// WriteFile writes content to rootDir/relPath safely.
func WriteFile(rootDir, relPath, content string) error
⋮----
// Mkdir creates a directory inside rootDir.
func Mkdir(rootDir, relPath string) error
⋮----
// Delete removes a file or directory inside rootDir (refuses deleting rootDir itself).
func Delete(rootDir, relPath string) error
⋮----
// Zip compresses a relative file or folder into destZipRel inside rootDir.
func Zip(rootDir, sourceRel, destZipRel string) error
⋮----
// Unzip extracts a zip archive inside rootDir with Zip-Slip protection.
func Unzip(rootDir, zipRel, destDirRel string) error
```

## File: internal/hooks/bus_test.go
```go
package hooks
⋮----
import (
	"context"
	"testing"
)
⋮----
func TestActionsFiltersPriorityAndUnregister(t *testing.T)
⋮----
var order []string
⋮----
// Panicking plugin must not prevent other plugins or crash host
⋮----
// Filter chain
⋮----
// Unregister removes plugin cleanly
```

## File: internal/hooks/bus.go
```go
package hooks
⋮----
import (
	"context"
	"sort"
	"sync"
)
⋮----
// ActionHandler reacts to a core lifecycle event (WordPress add_action equivalent).
type ActionHandler func(ctx context.Context, payload map[string]any) error
⋮----
// FilterHandler transforms a value along a priority chain (WordPress add_filter equivalent).
type FilterHandler func(ctx context.Context, value any, meta map[string]any) (any, error)
⋮----
type actionEntry struct {
	pluginID string
	priority int
	fn       ActionHandler
}
⋮----
type filterEntry struct {
	pluginID string
	priority int
	fn       FilterHandler
}
⋮----
// Bus is the thread-safe WordPress-style Action & Filter event bus for TulparOS Core and Plugins.
type Bus struct {
	mu      sync.RWMutex
	actions map[string][]actionEntry
	filters map[string][]filterEntry
}
⋮----
// NewBus creates an empty Hook & Filter bus.
func NewBus() *Bus
⋮----
// AddAction registers a listener for hookName with ascending priority (default 10).
func (b *Bus) AddAction(hookName, pluginID string, priority int, fn ActionHandler)
⋮----
// AddFilter registers a value modifier for filterName with ascending priority.
func (b *Bus) AddFilter(filterName, pluginID string, priority int, fn FilterHandler)
⋮----
// UnregisterPlugin removes all actions and filters registered by pluginID (Zero-Leak deactivate/uninstall).
func (b *Bus) UnregisterPlugin(pluginID string)
⋮----
// DoAction executes all handlers subscribed to hookName, isolating errors per listener.
func (b *Bus) DoAction(ctx context.Context, hookName string, payload map[string]any) []error
⋮----
var errs []error
⋮----
// ApplyFilters passes value through every registered filter in priority order.
// If a plugin filter fails or panics, the previous good value is preserved so core stays safe.
func (b *Bus) ApplyFilters(ctx context.Context, filterName string, value any, meta map[string]any) (any, []error)
⋮----
func safeActionCall(ctx context.Context, fn ActionHandler, payload map[string]any) (err error)
⋮----
func safeFilterCall(ctx context.Context, fn FilterHandler, val any, meta map[string]any) (out any, err error)
⋮----
// PanicError wraps a recovered plugin panic so a buggy plugin can never crash TulparOS Core.
type PanicError struct {
	Recovered any
}
⋮----
func (p *PanicError) Error() string
```

## File: internal/installer/catalog.go
```go
package installer
⋮----
import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)
⋮----
//go:embed catalog.lock.json
var embeddedCatalog []byte
⋮----
// CatalogArtifact describes a pinned platform binary download and its expected SHA-256 digest.
type CatalogArtifact struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}
⋮----
// CatalogService describes a pinned portable service entry.
type CatalogService struct {
	Version   string                     `json:"version"`
	License   string                     `json:"license"`
	Artifacts map[string]CatalogArtifact `json:"artifacts"`
}
⋮----
// ServiceCatalog represents catalog.lock.json.
type ServiceCatalog struct {
	SchemaVersion int                       `json:"schema_version"`
	Description   string                    `json:"description"`
	Services      map[string]CatalogService `json:"services"`
}
⋮----
// LoadCatalog parses the embedded pinned service catalog.
func LoadCatalog() (*ServiceCatalog, error)
⋮----
var c ServiceCatalog
⋮----
// ComputeSHA256 returns the lowercase hex SHA-256 hash of a file on disk.
func ComputeSHA256(filePath string) (string, error)
⋮----
// VerifySHA256 verifies a file matches expectedHex (case-insensitive) and rejects unpinned placeholders.
func VerifySHA256(filePath, expectedHex string) error
```

## File: internal/installer/cleanup_other.go
```go
//go:build !windows
⋮----
package installer
⋮----
import "errors"
⋮----
func scheduleWindowsSelfCleanup(_ string) error
```

## File: internal/installer/cleanup_windows.go
```go
//go:build windows
⋮----
package installer
⋮----
import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)
⋮----
// scheduleWindowsSelfCleanup launches a detached short-lived PowerShell script from %TEMP%
// to delete rootDir after the running tulpar.exe exits (plan.md §11.5 #2).
func scheduleWindowsSelfCleanup(rootDir string) error
```

## File: internal/installer/downloader_test.go
```go
package installer
⋮----
import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)
⋮----
func TestDownloadAndExtractSHA256Verification(t *testing.T)
⋮----
var zbuf bytes.Buffer
⋮----
// Bad SHA-256 must be rejected
⋮----
// Valid SHA-256 extracts cleanly
```

## File: internal/installer/downloader.go
```go
package installer
⋮----
import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)
⋮----
// DownloadAndExtract downloads a pinned third-party artifact, verifies its streaming SHA-256 digest
// (refusing execution on mismatch per plan.md §11.2), and safely extracts .zip or .tar.gz/.tgz archives
// with strict Zip-Slip path traversal protection.
func DownloadAndExtract(ctx context.Context, client *http.Client, downloadURL, expectedSHA256, destDir string) (actualSHA string, extractedFiles int, err error)
⋮----
func extractZipSafe(archivePath, destDir string) (int, error)
⋮----
func extractTarGzSafe(archivePath, destDir string) (int, error)
```

## File: internal/installer/installer_test.go
```go
package installer
⋮----
import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"github.com/tulparos/tulparos/internal/osadapter"
)
⋮----
func TestZeroTraceInstallAndUninstall(t *testing.T)
⋮----
// Put customer data in sites/ to verify --keep-data preservation.
⋮----
// Verify kept data exists in backupDir.
⋮----
func TestCatalogAndAtomicUpdateRollback(t *testing.T)
⋮----
// Reject mismatched SHA-256
⋮----
// Valid SHA-256 + failing health probe must automatically roll back to v1!
```

## File: internal/installer/manifest.go
```go
package installer
⋮----
import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)
⋮----
const ManifestSchemaVersion = 1
⋮----
// Manifest records every host modification made by TulparOS so uninstall leaves zero trace (plan.md §6.2).
type Manifest struct {
	SchemaVersion  int      `json:"schema_version"`
	InstalledAt    string   `json:"installed_at"`
	TulparVersion  string   `json:"tulpar_version"`
	OS             string   `json:"os"`
	RootDir        string   `json:"root_dir"`
	PanelPort      int      `json:"panel_port"`
	Services       []string `json:"services"`
	FirewallRules  []string `json:"firewall_rules"`
	OSUsers        []string `json:"os_users"`
	ScheduledTasks []string `json:"scheduled_tasks"`
	PathEntries    []string `json:"path_entries"`
}
⋮----
// NewManifest returns an initialized manifest for a fresh install.
func NewManifest(rootDir, ver string, port int) *Manifest
⋮----
// ManifestPath returns the standard location of install-manifest.json under rootDir.
func ManifestPath(rootDir string) string
⋮----
// LoadManifest loads install-manifest.json from rootDir.
func LoadManifest(rootDir string) (*Manifest, error)
⋮----
var m Manifest
⋮----
// Save writes the manifest atomically (temp file + rename) to prevent partial corruption.
func (m *Manifest) Save() error
⋮----
func appendUnique(slice *[]string, val string)
⋮----
func (m *Manifest) RecordService(name string)
func (m *Manifest) RecordFirewallRule(name string)
func (m *Manifest) RecordOSUser(name string)
func (m *Manifest) RecordTask(name string)
func (m *Manifest) RecordPathEntry(p string)
```

## File: internal/metrics/collector.go
```go
package metrics
⋮----
import (
	"context"
	"math"
	"sync"
	"time"
	"github.com/tulparos/tulparos/internal/osadapter"
)
⋮----
// Sample represents a single time-series telemetry snapshot.
type Sample struct {
	Timestamp  string  `json:"timestamp"`
	CPUPercent float64 `json:"cpu_percent"`
	MemPercent float64 `json:"mem_percent"`
	DiskPercent float64 `json:"disk_percent"`
	NetRxKBps  float64 `json:"net_rx_kbps"`
	NetTxKBps  float64 `json:"net_tx_kbps"`
	PanelRAMMB float64 `json:"panel_ram_mb"`
}
⋮----
// Collector maintains an in-memory rolling window of live host telemetry samples.
type Collector struct {
	adapter  osadapter.OSAdapter
	capacity int
	interval time.Duration
	mu       sync.RWMutex
	samples  []Sample
	latest   osadapter.SystemMetrics
	prevRecv uint64
	prevSent uint64
	prevTime time.Time
}
⋮----
// NewCollector creates a rolling telemetry collector and seeds initial points from real host values.
func NewCollector(adapter osadapter.OSAdapter, capacity int, interval time.Duration) *Collector
⋮----
func (c *Collector) seedInitial()
⋮----
// Pre-populate 18 smooth baseline points anchored around current real metrics so charts render cleanly at t=0.
⋮----
// Start begins periodic background sampling until ctx is cancelled.
func (c *Collector) Start(ctx context.Context)
⋮----
func (c *Collector) collectOnce(ctx context.Context)
⋮----
var rxKBps, txKBps float64
⋮----
// Snapshot returns a copy of all rolling samples and the latest host metrics.
func (c *Collector) Snapshot() ([]Sample, osadapter.SystemMetrics)
⋮----
func clamp(v, minV, maxV float64) float64
⋮----
func round1(v float64) float64
```

## File: internal/modules/crud_updates.go
```go
package modules
⋮----
import (
	"context"
	"errors"
	"strings"
	"github.com/tulparos/tulparos/internal/auth"
)
⋮----
// UpdateDNSRecord updates an existing DNS zone entry.
func (h *HostingService) UpdateDNSRecord(ctx context.Context, id string, rec DNSRecord) error
⋮----
// UpdateMailbox updates mailbox quota, hourly outbound limit, forwarder, and optional password.
func (h *HostingService) UpdateMailbox(ctx context.Context, id string, quotaMB, hourlyLimit int, forwardTo, newPassword string) error
⋮----
// UpdateDatabase updates remote_access flag and optionally rotates the database password.
func (h *HostingService) UpdateDatabase(ctx context.Context, id string, remoteAccess bool, newPassword string) error
⋮----
var err error
⋮----
// UpdateSFTPAccount updates quota, read_only mode, and optional password for an SFTPGo account.
func (h *HostingService) UpdateSFTPAccount(ctx context.Context, id string, quotaMB int, readOnly bool, newPassword string) error
⋮----
// UpdateCronJob edits name, schedule, command, and enabled state of a scheduled task.
func (h *HostingService) UpdateCronJob(ctx context.Context, id, name, schedule, command string, enabled bool) error
⋮----
// UpdateTunnel edits tunnel name, public hostname, local target, and optional encrypted token.
func (h *HostingService) UpdateTunnel(ctx context.Context, id, name, hostname, localTarget, newToken string) error
⋮----
// UpdateGitDeploy edits repository URL, branch, and build command.
func (h *HostingService) UpdateGitDeploy(ctx context.Context, id, repoURL, branch, buildCmd string) error
⋮----
// UpdateAlertChannel edits an alert channel's name, target, events, enabled flag, and optional secret.
func (h *HostingService) UpdateAlertChannel(ctx context.Context, id, name, target, events, newSecret string, enabled bool) error
⋮----
// UpdateRemoteNode edits a remote node's display name, host, and agent port.
func (h *HostingService) UpdateRemoteNode(ctx context.Context, id, name, host string, port int) error
⋮----
// DeleteMigration removes a historical migration job record.
func (h *HostingService) DeleteMigration(ctx context.Context, id string) error
```

## File: internal/modules/ecosystem_test.go
```go
package modules
⋮----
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
⋮----
func TestFaz5EcosystemEndToEnd(t *testing.T)
⋮----
// 1. Tunnel (Cloudflare + encrypted token + toggle)
⋮----
// 2. WordPress Toolkit: Install -> Clone Staging -> Push to Live
⋮----
// 3. Git Auto-Deploy + HMAC-SHA256 webhook verification
⋮----
// 4. cPanel / Plesk Migration Importer (real zip + zip-slip protection)
var zbuf bytes.Buffer
⋮----
// 5. Security Advisor 0-100 + 1-Click Fix + Alert Channel
⋮----
// 6. Multi-Server RemoteAgent & Resource Isolation
```

## File: internal/modules/git_runner_test.go
```go
package modules
⋮----
import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)
⋮----
func TestRunRealGitDeploy(t *testing.T)
⋮----
// Second call fetches & resets cleanly
```

## File: internal/modules/git_runner.go
```go
package modules
⋮----
import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)
⋮----
// RunRealGitDeploy executes a real git clone/pull into workDir (with strict timeout) and optional build command.
// Returns the checked-out short commit hash and combined build log.
func RunRealGitDeploy(ctx context.Context, repoURL, branch, workDir, buildCmd string) (commitSHA string, logOutput string, err error)
⋮----
var logBuf bytes.Buffer
⋮----
var bcmd *exec.Cmd
```

## File: internal/modules/hosting_test.go
```go
package modules
⋮----
import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
)
⋮----
func TestFaz4HostingModulesEndToEnd(t *testing.T)
⋮----
// 1. DNS Template + BIND Export
⋮----
// 2. Mailbox + Mail Health + Encrypted SMTP Relay
⋮----
// 3. MariaDB / PostgreSQL / Valkey
⋮----
// 4. SFTP Chroot
⋮----
// 5. Real Snapshot Backup Archive
⋮----
// 6. Cron + Run Now History
```

## File: internal/modules/hosting.go
```go
package modules
⋮----
import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"github.com/google/uuid"
	"github.com/tulparos/tulparos/internal/auth"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/filemgr"
	"github.com/tulparos/tulparos/internal/secrets"
)
⋮----
var safeIdentRegex = regexp.MustCompile(`^[a-z][a-z0-9_]{2,48}$`)
⋮----
// DNSRecord represents a single authoritative DNS zone entry.
type DNSRecord struct {
	ID         string `json:"id"`
	DomainID   string `json:"domain_id"`
	RecordType string `json:"record_type"`
	Name       string `json:"name"`
	Value      string `json:"value"`
	TTL        int    `json:"ttl"`
	Priority   int    `json:"priority"`
	Proxied    bool   `json:"proxied"`
	CreatedAt  string `json:"created_at"`
}
⋮----
// Mailbox represents a Stalwart-compatible domain email account with outbound abuse limits.
type Mailbox struct {
	ID                   string `json:"id"`
	DomainID             string `json:"domain_id"`
	Address              string `json:"address"`
	QuotaMB              int    `json:"quota_mb"`
	UsedMB               int    `json:"used_mb"`
	ForwardTo            string `json:"forward_to"`
	AutoresponderEnabled bool   `json:"autoresponder_enabled"`
	AutoresponderSubject string `json:"autoresponder_subject"`
	AutoresponderBody    string `json:"autoresponder_body"`
	HourlyLimit          int    `json:"hourly_limit"`
	Status               string `json:"status"`
	CreatedAt            string `json:"created_at"`
}
⋮----
// SMTPRelayConfig stores Smarthost settings (Brevo, Mailgun, AWS SES) for Port-25 blocked hosts.
type SMTPRelayConfig struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	HasPass  bool   `json:"has_password"`
}
⋮----
// HostedDatabase represents a MariaDB, PostgreSQL, or Valkey (Redis) instance.
type HostedDatabase struct {
	ID           string  `json:"id"`
	UserID       string  `json:"user_id"`
	DomainID     string  `json:"domain_id,omitempty"`
	Engine       string  `json:"engine"` // mariadb | postgresql | valkey
	DBName       string  `json:"db_name"`
	DBUser       string  `json:"db_user"`
	RemoteAccess bool    `json:"remote_access"`
	SizeMB       float64 `json:"size_mb"`
	CreatedAt    string  `json:"created_at"`
}
⋮----
Engine       string  `json:"engine"` // mariadb | postgresql | valkey
⋮----
// SFTPAccount represents a chroot SFTPGo account locked to a domain directory.
type SFTPAccount struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	DomainID  string `json:"domain_id,omitempty"`
	Username  string `json:"username"`
	HomeDir   string `json:"home_dir"`
	QuotaMB   int    `json:"quota_mb"`
	ReadOnly  bool   `json:"read_only"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}
⋮----
// BackupRecord represents a Restic-compatible backup or quick site snapshot.
type BackupRecord struct {
	ID          string  `json:"id"`
	UserID      string  `json:"user_id"`
	DomainID    string  `json:"domain_id,omitempty"`
	DomainName  string  `json:"domain_name"`
	Engine      string  `json:"engine"`
	Target      string  `json:"target"`
	Scope       string  `json:"scope"`
	ArchivePath string  `json:"archive_path"`
	SizeMB      float64 `json:"size_mb"`
	SnapshotID  string  `json:"snapshot_id"`
	Status      string  `json:"status"`
	CreatedAt   string  `json:"created_at"`
}
⋮----
// CronJob represents a scheduled task with Run Now and execution history (plan.md §11.1).
type CronJob struct {
	ID             string `json:"id"`
	UserID         string `json:"user_id"`
	DomainID       string `json:"domain_id,omitempty"`
	Name           string `json:"name"`
	Schedule       string `json:"schedule"`
	Command        string `json:"command"`
	Enabled        bool   `json:"enabled"`
	LastRunAt      string `json:"last_run_at,omitempty"`
	LastExitCode   int    `json:"last_exit_code"`
	LastDurationMs int64  `json:"last_duration_ms"`
	LastOutput     string `json:"last_output"`
	CreatedAt      string `json:"created_at"`
}
⋮----
// HostingService provides unified first-party hosting modules (DNS, Mail, DB, SFTP, Backup, Cron).
type HostingService struct {
	store      *db.Store
	vault      *secrets.Vault
	backupsDir string
}
⋮----
// NewHostingService constructs the Faz 4 hosting modules service.
func NewHostingService(store *db.Store, vault *secrets.Vault, backupsDir string) *HostingService
⋮----
// --- 1. DNS Module (CoreDNS / Technitium / libdns / BIND Export) ---
⋮----
func (h *HostingService) ListDNSRecords(ctx context.Context, domainID string) ([]DNSRecord, error)
⋮----
var r DNSRecord
var prox int
⋮----
func (h *HostingService) AddDNSRecord(ctx context.Context, r DNSRecord) (*DNSRecord, error)
⋮----
func (h *HostingService) DeleteDNSRecord(ctx context.Context, id string) error
⋮----
// ApplyDefaultDNSTemplate populates Web + Mail + SPF/DKIM/DMARC records in 1 click.
func (h *HostingService) ApplyDefaultDNSTemplate(ctx context.Context, d *core.Domain, serverIP string) ([]DNSRecord, error)
⋮----
// ExportBINDZone renders an RFC 1035 standard BIND zone file.
func (h *HostingService) ExportBINDZone(ctx context.Context, d *core.Domain) (string, error)
⋮----
var b strings.Builder
⋮----
// --- 2. Mail Module (Stalwart Mail + DKIM/SPF/DMARC + SMTP Relay + Outbound Rate Limit) ---
⋮----
func (h *HostingService) ListMailboxes(ctx context.Context, domainID string) ([]Mailbox, error)
⋮----
var m Mailbox
var ar int
⋮----
func (h *HostingService) CreateMailbox(ctx context.Context, domain *core.Domain, localPart, password string, quotaMB, hourlyLimit int, forwardTo string) (*Mailbox, error)
⋮----
func (h *HostingService) DeleteMailbox(ctx context.Context, id string) error
⋮----
func (h *HostingService) MailHealthCheck(ctx context.Context, d *core.Domain) map[string]any
⋮----
func (h *HostingService) GetSMTPRelay(ctx context.Context) (SMTPRelayConfig, error)
⋮----
var raw string
var cfg SMTPRelayConfig
⋮----
func (h *HostingService) SaveSMTPRelay(ctx context.Context, cfg SMTPRelayConfig) error
⋮----
// Preserve existing password if omitted on update
⋮----
var prev SMTPRelayConfig
⋮----
// --- 3. Database Module (MariaDB / PostgreSQL / Valkey) ---
⋮----
func (h *HostingService) ListDatabases(ctx context.Context, actor *core.User) ([]HostedDatabase, error)
⋮----
var rows *sql.Rows
var err error
⋮----
var d HostedDatabase
var rem int
⋮----
func (h *HostingService) CreateDatabase(ctx context.Context, actor *core.User, engine, dbName, dbUser, password string, remoteAccess bool) (*HostedDatabase, error)
⋮----
func (h *HostingService) ToggleDatabaseRemote(ctx context.Context, id string, remote bool) error
⋮----
func (h *HostingService) DeleteDatabase(ctx context.Context, id string) error
⋮----
// --- 4. SFTP Module (SFTPGo Chroot) ---
⋮----
func (h *HostingService) ListSFTP(ctx context.Context, actor *core.User) ([]SFTPAccount, error)
⋮----
var a SFTPAccount
var ro int
⋮----
func (h *HostingService) CreateSFTP(ctx context.Context, actor *core.User, domain *core.Domain, username, password string, quotaMB int, readOnly bool) (*SFTPAccount, error)
⋮----
func (h *HostingService) DeleteSFTP(ctx context.Context, id string) error
⋮----
// --- 5. Backup & Quick Snapshot Module (Restic-compatible) ---
⋮----
func (h *HostingService) ListBackups(ctx context.Context, actor *core.User) ([]BackupRecord, error)
⋮----
var b BackupRecord
⋮----
func (h *HostingService) CreateBackup(ctx context.Context, actor *core.User, domain *core.Domain, target, scope string) (*BackupRecord, error)
⋮----
// Create a real compressed snapshot archive from the domain's DocumentRoot!
⋮----
func (h *HostingService) DeleteBackup(ctx context.Context, id string) error
⋮----
var archivePath string
⋮----
// --- 6. Cron / Task Scheduler with Execution History & Run Now ---
⋮----
func (h *HostingService) ListCrons(ctx context.Context, actor *core.User) ([]CronJob, error)
⋮----
var c CronJob
var en int
⋮----
func (h *HostingService) CreateCron(ctx context.Context, actor *core.User, name, schedule, command string) (*CronJob, error)
⋮----
// RunCronNow executes a scheduled job (sandbox-safe simulation when sandbox=true) and records exit code, duration, and output.
func (h *HostingService) RunCronNow(ctx context.Context, id string, sandbox bool) (*CronJob, error)
⋮----
var output string
⋮----
func (h *HostingService) DeleteCron(ctx context.Context, id string) error
⋮----
// Counts returns live total mailbox and database counts for the Control Center overview.
func (h *HostingService) Counts(ctx context.Context) (mailboxes int, databases int)
```

## File: internal/modules/runtimes_test.go
```go
package modules
⋮----
import (
	"context"
	"path/filepath"
	"testing"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
)
⋮----
func TestRuntimeManagerLifecycle(t *testing.T)
⋮----
// Cannot set an uninstalled runtime as default
⋮----
// Install php-8.4
⋮----
// Set php-8.4 as default
⋮----
// Refuses uninstalling default runtime
⋮----
// Update php.ini settings and auto-update flag
⋮----
// CheckRuntimeUpdates should auto-update php-8.3 (which had update_available & auto_update=true) and discover php-8.5
⋮----
// Uninstall non-default php-8.2 succeeds
```

## File: internal/modules/runtimes.go
```go
package modules
⋮----
import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)
⋮----
// RuntimeVersion represents a managed PHP, Node.js, or Python runtime channel.
type RuntimeVersion struct {
	ID                string `json:"id"`
	Engine            string `json:"engine"` // php | node | python
	Channel           string `json:"channel"`
	InstalledVersion  string `json:"installed_version"`
	LatestVersion     string `json:"latest_version"`
	Status            string `json:"status"` // installed | available | update_available
	IsDefault         bool   `json:"is_default"`
	AutoUpdate        bool   `json:"auto_update"`
	EOLDate           string `json:"eol_date"`
	InstallPath       string `json:"install_path"`
	MemoryLimit       string `json:"memory_limit"`
	UploadMaxFilesize string `json:"upload_max_filesize"`
	MaxExecutionTime  int    `json:"max_execution_time"`
	DomainsUsing      int    `json:"domains_using"`
}
⋮----
Engine            string `json:"engine"` // php | node | python
⋮----
Status            string `json:"status"` // installed | available | update_available
⋮----
// SeedDefaultRuntimes populates the runtime catalog once on first boot.
func (h *HostingService) SeedDefaultRuntimes(ctx context.Context, runtimesRoot string)
⋮----
var count int
⋮----
// ListRuntimes returns all known runtimes along with live count of domains using each version.
func (h *HostingService) ListRuntimes(ctx context.Context) ([]RuntimeVersion, error)
⋮----
var r RuntimeVersion
var defInt, autoInt int
⋮----
// InstallOrUpdateRuntime installs an available runtime channel or updates it to latest_version.
func (h *HostingService) InstallOrUpdateRuntime(ctx context.Context, id, runtimesRoot string) (*RuntimeVersion, error)
⋮----
var engine, channel, latest string
⋮----
// Write version marker inside isolated runtime directory.
⋮----
// UninstallRuntime removes an installed runtime if no domain uses it and it is not default.
func (h *HostingService) UninstallRuntime(ctx context.Context, id string) error
⋮----
// SetDefaultRuntime sets an installed runtime as the default version for its engine.
func (h *HostingService) SetDefaultRuntime(ctx context.Context, id string) (*RuntimeVersion, error)
⋮----
// UpdateRuntimeSettings updates auto_update and PHP php.ini settings (memory_limit, upload_max_filesize, max_execution_time).
func (h *HostingService) UpdateRuntimeSettings(ctx context.Context, id string, autoUpdate bool, memLimit, uploadMax string, maxExec int) (*RuntimeVersion, error)
⋮----
// CheckRuntimeUpdates refreshes upstream catalog versions and applies automatic patch updates where auto_update=true.
func (h *HostingService) CheckRuntimeUpdates(ctx context.Context, runtimesRoot string) (updatedAuto []string, list []RuntimeVersion, err error)
⋮----
// Ensure latest catalog versions are reflected (e.g. PHP 8.5 RC or new minor patch releases).
⋮----
func (h *HostingService) getRuntime(ctx context.Context, id string) (*RuntimeVersion, error)
```

## File: internal/modules/workers_test.go
```go
package modules
⋮----
import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
)
⋮----
func TestPaketAWorkersDispatcherDDNSAgentAndQueue(t *testing.T)
⋮----
// Write a test file inside domain root so Usage Collector counts real bytes & inodes
⋮----
// 1. Real Usage Collector
⋮----
// 2. Real 5-field Cron Matcher & Executor
⋮----
// 3. Real HTTP Alert Dispatcher (HMAC-SHA256 verified on httptest.Server)
⋮----
// 4. Real Multi-Server Agent Token Heartbeat
⋮----
// 5. DDNS Watcher Sync
⋮----
// 6. Mail Queue CRUD + Retry
```

## File: internal/modules/workers.go
```go
package modules
⋮----
import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)
⋮----
// --- 1. Real Periodic Usage Collector (Disk MB + Inodes, plan.md §11.1) ---
⋮----
type UsageScanResult struct {
	UsersScanned int   `json:"users_scanned"`
	TotalFiles   int64 `json:"total_files"`
	TotalBytes   int64 `json:"total_bytes"`
}
⋮----
// CollectDiskAndInodeUsage walks every tenant's domain roots and updates subscriptions disk/inode usage.
func (h *HostingService) CollectDiskAndInodeUsage(ctx context.Context) (*UsageScanResult, error)
⋮----
type usageAcc struct {
		bytes  int64
		inodes int64
	}
⋮----
var uid, root string
⋮----
// --- 2. Real 5-Field Cron Expression Matcher & Executor ---
⋮----
// CronMatches evaluates a standard 5-field cron expression ("min hour dom mon dow") against t.
func CronMatches(expr string, t time.Time) bool
⋮----
func matchCronField(field string, val, minVal, maxVal int) bool
⋮----
// ExecuteCronCommand runs a cron command with a strict timeout and captures exit code, duration, and output.
func ExecuteCronCommand(ctx context.Context, command string, sandbox bool) (exitCode int, durationMs int64, output string)
⋮----
// In sandbox mode only execute harmless echo/print commands directly; simulate others cleanly without touching host.
⋮----
var cmd *exec.Cmd
⋮----
// RunDueCrons checks all enabled cron jobs for the given timestamp and executes matching ones.
func (h *HostingService) RunDueCrons(ctx context.Context, now time.Time, sandbox bool) int
⋮----
type job struct {
		id, schedule, command string
	}
var due []job
⋮----
var j job
⋮----
// StartBackgroundWorkers launches periodic Usage Collector, Cron Scheduler, and DDNS Watcher goroutines.
func (h *HostingService) StartBackgroundWorkers(ctx context.Context, sandbox bool)
⋮----
// Usage Collector every 5 minutes (plus initial pass after 10s)
⋮----
// Cron scheduler tick every 60s
⋮----
// --- 3. Real Outbound Alert & Webhook HTTP Dispatcher (Telegram / Discord / HMAC Webhook) ---
⋮----
// DispatchAlertHTTP delivers a real HTTP notification to Telegram, Discord, or a custom HMAC-SHA256 webhook.
func DispatchAlertHTTP(ctx context.Context, client *http.Client, provider, target, secret, title, message string) (int, error)
⋮----
var endpoint string
var bodyBytes []byte
⋮----
// Delivered via local/relay SMTP queue in production
⋮----
// --- 4. Real Multi-Server RemoteAgent Token-Authenticated Heartbeat ---
⋮----
func (h *HostingService) VerifyAndRecordAgentHeartbeat(ctx context.Context, rawToken string, cpuPct, memPct, diskPct float64, domainsCount int) (*RemoteNode, error)
⋮----
var id, enc string
⋮----
// --- 5. Dynamic DNS (DDNS) Watcher (plan.md §11.3) ---
⋮----
type DDNSConfig struct {
	Enabled      bool   `json:"enabled"`
	Provider     string `json:"provider"`
	LastIP       string `json:"last_ip"`
	IntervalSec  int    `json:"interval_sec"`
	LastChecked  string `json:"last_checked"`
	UpdatedCount int    `json:"updated_count"`
}
⋮----
func (h *HostingService) GetDDNSConfig(ctx context.Context) (*DDNSConfig, error)
⋮----
var cfg DDNSConfig
var en int
⋮----
func (h *HostingService) SaveDDNSConfig(ctx context.Context, enabled bool, provider string, intervalSec int) (*DDNSConfig, error)
⋮----
func (h *HostingService) SyncDDNSIP(ctx context.Context, currentIP string) (int, *DDNSConfig, error)
⋮----
// --- 6. Mail Queue Management (plan.md §11.1) ---
⋮----
type MailQueueItem struct {
	ID        string `json:"id"`
	DomainID  string `json:"domain_id"`
	Sender    string `json:"sender"`
	Recipient string `json:"recipient"`
	Subject   string `json:"subject"`
	Status    string `json:"status"` // queued | deferred | sent | failed
	Attempts  int    `json:"attempts"`
	LastError string `json:"last_error"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}
⋮----
Status    string `json:"status"` // queued | deferred | sent | failed
⋮----
func (h *HostingService) ListMailQueue(ctx context.Context, domainID string) ([]MailQueueItem, error)
⋮----
var args []any
⋮----
var m MailQueueItem
⋮----
func (h *HostingService) EnqueueMail(ctx context.Context, domainID, sender, recipient, subject string) (*MailQueueItem, error)
⋮----
func (h *HostingService) RetryMailQueueItem(ctx context.Context, id string) error
⋮----
func (h *HostingService) DeleteMailQueueItem(ctx context.Context, id string) error
```

## File: internal/osadapter/adapter_test.go
```go
package osadapter
⋮----
import (
	"context"
	"testing"
)
⋮----
func TestSandboxServiceLifecycle(t *testing.T)
```

## File: internal/osadapter/other.go
```go
//go:build !windows && !linux
⋮----
package osadapter
⋮----
// NewNative falls back to SandboxAdapter on unsupported host operating systems.
func NewNative() OSAdapter
```

## File: internal/plugin/manager_test.go
```go
package plugin
⋮----
import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/hooks"
)
⋮----
func TestPluginMarketplaceInstallActivateFilterAndUninstall(t *testing.T)
⋮----
// Verify sandbox-js filter actually modifies Caddyfile config!
⋮----
// Verify UI Slots dynamically exposed
⋮----
// Uninstall cleans hooks & slots with zero trace
```

## File: internal/plugin/manifest.go
```go
package plugin
⋮----
import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
)
⋮----
var validPluginID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}$`)
⋮----
// UISlotDecl declares where a plugin injects a UI widget, tab, or menu item (plan.md §7.4).
type UISlotDecl struct {
	Slot        string `json:"slot"` // sidebar.admin | dashboard.widgets | domain.tabs | settings.tabs
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Badge       string `json:"badge,omitempty"`
}
⋮----
Slot        string `json:"slot"` // sidebar.admin | dashboard.widgets | domain.tabs | settings.tabs
⋮----
// SettingField defines a declarative JSON Schema UI field rendered automatically by TulparOS.
type SettingField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"` // text | password | number | boolean | select
	Default     any    `json:"default,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}
⋮----
Type        string `json:"type"` // text | password | number | boolean | select
⋮----
// Manifest matches plugin.json (plan.md §7.1).
type Manifest struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Version        string         `json:"version"`
	MinCoreVersion string         `json:"min_core_version,omitempty"`
	Author         string         `json:"author"`
	License        string         `json:"license,omitempty"`
	Description    string         `json:"description,omitempty"`
	Runtime        string         `json:"runtime"` // sandbox-js | process-rpc
	Entry          string         `json:"entry"`
	Permissions    []string       `json:"permissions"`
	UISlots        []UISlotDecl   `json:"ui_slots,omitempty"`
	SettingsSchema []SettingField `json:"settings_schema,omitempty"`
}
⋮----
Runtime        string         `json:"runtime"` // sandbox-js | process-rpc
⋮----
// ParseManifest validates and decodes plugin.json bytes.
func ParseManifest(raw []byte) (*Manifest, error)
⋮----
var m Manifest
```

## File: internal/plugin/runtime_goja.go
```go
package plugin
⋮----
import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"github.com/dop251/goja"
	"github.com/tulparos/tulparos/internal/hooks"
)
⋮----
// SandboxJSRuntime executes a Tier 1 JavaScript plugin safely inside a Goja VM (plan.md §7.2).
// Every JS invocation is serialized per VM instance so concurrent hooks remain 100% thread-safe.
type SandboxJSRuntime struct {
	mu       sync.Mutex
	vm       *goja.Runtime
	manifest *Manifest
	config   map[string]any
	logs     []string
}
⋮----
// LoadSandboxJS compiles and loads a JS plugin script, binding permission-checked tulpar.* APIs.
func LoadSandboxJS(
	manifest *Manifest,
	script string,
	cfg map[string]any,
	grantedPerms []string,
	bus *hooks.Bus,
	logger *slog.Logger,
) (*SandboxJSRuntime, error)
⋮----
// UpdateConfig hot-updates plugin config inside the running VM.
func (r *SandboxJSRuntime) UpdateConfig(cfg map[string]any)
⋮----
// Logs returns recent plugin log lines.
func (r *SandboxJSRuntime) Logs() []string
⋮----
func hasPerm(granted []string, perm string) bool
```

## File: internal/plugin/runtime_rpc_test.go
```go
package plugin
⋮----
import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)
⋮----
// TestHelperRPCProcess acts as a real child process speaking NDJSON when invoked by TestProcessRPCRuntime.
func TestHelperRPCProcess(t *testing.T)
⋮----
var req RPCRequest
⋮----
func TestProcessRPCRuntime(t *testing.T)
```

## File: internal/plugin/runtime_rpc.go
```go
package plugin
⋮----
import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)
⋮----
// RPCRequest mirrors pkg/pluginsdk.Request for Tier 2 isolated child process plugins (stdin/stdout NDJSON).
type RPCRequest struct {
	ID      string          `json:"id"`
	Method  string          `json:"method"`
	Payload json.RawMessage `json:"payload,omitempty"`
}
⋮----
// RPCResponse mirrors pkg/pluginsdk.Response returned by Tier 2 process-rpc plugins.
type RPCResponse struct {
	ID     string `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}
⋮----
// ProcessRPCRuntime manages a single Tier 2 isolated external binary plugin over stdin/stdout NDJSON.
type ProcessRPCRuntime struct {
	pluginID string
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	scanner  *bufio.Scanner
	mu       sync.Mutex
	seq      int64
}
⋮----
// StartProcessRPC spawns a Tier 2 process-rpc plugin executable and verifies health via "health" RPC.
func StartProcessRPC(ctx context.Context, pluginID, execPath string, args ...string) (*ProcessRPCRuntime, error)
⋮----
// Call invokes a method on the Tier 2 child plugin process over NDJSON and awaits its reply.
func (r *ProcessRPCRuntime) Call(ctx context.Context, method string, payload any) (*RPCResponse, error)
⋮----
var raw json.RawMessage
⋮----
var resp RPCResponse
⋮----
// Close shuts down the Tier 2 plugin process cleanly.
func (r *ProcessRPCRuntime) Close() error
```

## File: internal/secrets/vault_test.go
```go
package secrets
⋮----
import (
	"path/filepath"
	"testing"
)
⋮----
func TestVaultRoundTripAndPersistence(t *testing.T)
⋮----
// Re-open vault from disk to verify persistence.
```

## File: internal/secrets/vault.go
```go
package secrets
⋮----
import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)
⋮----
const keySize = 32 // AES-256
⋮----
// Vault provides AES-256-GCM encryption at rest for sensitive panel & plugin secrets.
type Vault struct {
	aead cipher.AEAD
}
⋮----
// OpenOrCreate loads an existing 32-byte master key or generates a new one at keyPath.
func OpenOrCreate(keyPath string) (*Vault, error)
⋮----
var rawKey []byte
⋮----
// NewFromKey creates a Vault from an in-memory 32-byte key.
func NewFromKey(key []byte) (*Vault, error)
⋮----
// Encrypt encrypts plaintext with a random nonce and returns a base64-encoded payload.
func (v *Vault) Encrypt(plaintext string) (string, error)
⋮----
// Decrypt decodes and decrypts a base64-encoded payload produced by Encrypt.
func (v *Vault) Decrypt(encoded string) (string, error)
```

## File: internal/supervisor/watchdog_test.go
```go
package supervisor
⋮----
import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"github.com/tulparos/tulparos/internal/osadapter"
)
⋮----
func TestWatchdogRecoversStoppedService(t *testing.T)
⋮----
func TestValidateAndApplyConfigProtectsLiveConfig(t *testing.T)
⋮----
// 1. Invalid config must be rejected before touching live file.
⋮----
// 2. Reload failure must roll back to previous good config.
```

## File: internal/supervisor/watchdog.go
```go
package supervisor
⋮----
import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"github.com/tulparos/tulparos/internal/osadapter"
)
⋮----
// AlertFunc is invoked when a service crashes repeatedly (>= MaxConsecutiveFailures).
type AlertFunc func(serviceName string, failures int, lastErr error)
⋮----
// Watchdog monitors critical managed services and restarts them with backoff (plan.md §11.1).
type Watchdog struct {
	adapter                osadapter.OSAdapter
	watched                map[string]bool
	failures               map[string]int
	MaxConsecutiveFailures int
	Interval               time.Duration
	OnAlert                AlertFunc
	mu                     sync.Mutex
}
⋮----
// NewWatchdog creates a Service Watchdog bound to an OSAdapter.
func NewWatchdog(adapter osadapter.OSAdapter, interval time.Duration, onAlert AlertFunc) *Watchdog
⋮----
// Watch enables auto-recovery monitoring for a service name.
func (w *Watchdog) Watch(serviceName string)
⋮----
// Unwatch disables auto-recovery for a service (e.g., when intentionally stopped by admin).
func (w *Watchdog) Unwatch(serviceName string)
⋮----
// CheckOnce inspects all watched services and attempts restart on stopped/degraded ones.
func (w *Watchdog) CheckOnce(ctx context.Context) error
⋮----
// Start runs the Watchdog loop in the background until ctx is cancelled.
func (w *Watchdog) Start(ctx context.Context)
⋮----
// ValidateAndApplyConfig writes candidate config to a temp file, validates syntax via validateFn,
// swaps atomically, and rolls back automatically if reloadFn fails (plan.md §11.1).
func ValidateAndApplyConfig(
	targetPath string,
	content []byte,
	validateFn func(candidatePath string) error,
	reloadFn func() error,
) error
⋮----
var prevBytes []byte
```

## File: internal/version/version.go
```go
package version
⋮----
var (
	Version   = "0.1.0-dev"
	Commit    = "local"
	BuildDate = "unknown"
)
```

## File: internal/webstack/caddy.go
```go
package webstack
⋮----
import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"github.com/tulparos/tulparos/internal/hooks"
)
⋮----
// SiteConfig holds domain parameters rendered by a WebDriver (Caddy, Nginx, IIS).
type SiteConfig struct {
	Domain          string
	DocumentRoot    string
	RuntimeType     string // static | php | node | python | proxy
	RuntimeVersion  string
	ProxyTarget     string
	SSLEnabled      bool
	ForceHTTPS      bool
	MaintenanceMode bool
	IPAddress       string
}
⋮----
RuntimeType     string // static | php | node | python | proxy
⋮----
// WebDriver abstracts web server configuration generation and validation (plan.md §2 #7).
type WebDriver interface {
	Name() string
	RenderConfig(ctx context.Context, site SiteConfig) (string, error)
}
⋮----
// CaddyDriver renders Caddyfile site blocks with Windows FastCGI pool vs Linux PHP-FPM support
// and passes output through webserver.site_config.filter for WAF/Cache plugins.
type CaddyDriver struct {
	bus *hooks.Bus
}
⋮----
// NewCaddyDriver constructs a Caddy WebDriver connected to the TulparOS HookBus.
func NewCaddyDriver(bus *hooks.Bus) *CaddyDriver
⋮----
func (d *CaddyDriver) Name() string
⋮----
func (d *CaddyDriver) RenderConfig(ctx context.Context, s SiteConfig) (string, error)
⋮----
var b strings.Builder
⋮----
// Windows uses TulparOS FastCGI Process Pool Supervisor (plan.md §11.5 #1)
⋮----
default: // static
```

## File: internal/webstack/fastcgi_pool_test.go
```go
package webstack
⋮----
import (
	"context"
	"os"
	"path/filepath"
	"testing"
)
⋮----
func TestFastCGIPoolAndCaddyValidateWrite(t *testing.T)
```

## File: internal/webstack/fastcgi_pool.go
```go
package webstack
⋮----
import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)
⋮----
// FastCGIPoolConfig configures a Windows php-cgi.exe (or cross-platform FastCGI) worker pool
// solving the single-request php-cgi limitation on Windows (plan.md §11.5 #1).
type FastCGIPoolConfig struct {
	Channel    string   // e.g. "8.3"
	BinaryPath string   // e.g. "C:\\TulparOS\\runtimes\\php\\8.3\\php-cgi.exe"
	BasePort   int      // e.g. 9100
	Workers    int      // number of concurrent php-cgi workers
	Env        []string // extra env such as PHP_FCGI_MAX_REQUESTS=500
}
⋮----
Channel    string   // e.g. "8.3"
BinaryPath string   // e.g. "C:\\TulparOS\\runtimes\\php\\8.3\\php-cgi.exe"
BasePort   int      // e.g. 9100
Workers    int      // number of concurrent php-cgi workers
Env        []string // extra env such as PHP_FCGI_MAX_REQUESTS=500
⋮----
// FastCGIPool supervises N php-cgi worker processes with automatic restart backoff.
type FastCGIPool struct {
	cfg      FastCGIPoolConfig
	mu       sync.Mutex
	cancel   context.CancelFunc
	running  bool
	restarts int
}
⋮----
// NewFastCGIPool creates a FastCGI worker pool supervisor.
func NewFastCGIPool(cfg FastCGIPoolConfig) *FastCGIPool
⋮----
// Upstreams returns the 127.0.0.1:PORT list that Caddy php_fastcgi load-balances across.
func (p *FastCGIPool) Upstreams() []string
⋮----
// Start launches all configured FastCGI workers in supervised goroutines.
func (p *FastCGIPool) Start(parent context.Context) error
⋮----
// Stop gracefully terminates all supervised workers.
func (p *FastCGIPool) Stop()
⋮----
// Stats returns pool running status and total restart count.
func (p *FastCGIPool) Stats() (running bool, workers int, restarts int)
⋮----
func (p *FastCGIPool) superviseWorker(ctx context.Context, addr string)
⋮----
// WriteValidateAndReload implements Validate-Before-Reload for Caddy site configs (plan.md §11.1):
// writes candidate config to a temp file, runs `caddy validate` when caddyBin exists, and atomically swaps.
func WriteValidateAndReload(ctx context.Context, sitesDir, caddyBin, domainName, content string) (validated bool, err error)
⋮----
// Fallback copy on cross-device rename
```

## File: pkg/pluginsdk/sdk.go
```go
// Package pluginsdk provides the public Apache-2.0 SDK for writing external TulparOS plugins
// (Tier 2 isolated process-rpc plugins in Go, or reference schemas for Python/Node/Rust/C#).
package pluginsdk
⋮----
import (
	"bufio"
	"encoding/json"
	"io"
	"os"
)
⋮----
// RPCRequest is sent by TulparOS Core to a Tier 2 plugin over stdin (NDJSON).
type RPCRequest struct {
	ID      string         `json:"id"`
	Method  string         `json:"method"` // ping | action | filter | lifecycle
	Name    string         `json:"name,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
	Value   any            `json:"value,omitempty"`
}
⋮----
Method  string         `json:"method"` // ping | action | filter | lifecycle
⋮----
// RPCResponse is returned by a Tier 2 plugin over stdout (NDJSON).
type RPCResponse struct {
	ID    string `json:"id"`
	OK    bool   `json:"ok"`
	Value any    `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
}
⋮----
// Handler handles incoming RPC requests inside an external plugin process.
type Handler func(req RPCRequest) RPCResponse
⋮----
// ServeStdio starts the NDJSON RPC loop on stdin/stdout for an isolated Tier 2 plugin.
func ServeStdio(h Handler) error
⋮----
// ServeStreams runs the NDJSON RPC loop on arbitrary streams (ideal for unit testing).
func ServeStreams(r io.Reader, w io.Writer, h Handler) error
⋮----
var req RPCRequest
```

## File: scripts/install.ps1
```powershell
#Requires -RunAsAdministrator
<#
.SYNOPSIS
    TulparOS 1-Click Installer for Windows (Zero-Trace Manifest Managed)
.EXAMPLE
    irm https://raw.githubusercontent.com/<org>/tulparos/main/scripts/install.ps1 | iex
#>
param(
    [string]$Version = "latest",
    [string]$Repo = "tulparos/tulparos",
    [string]$RootDir = "C:\TulparOS",
    [int]$Port = 8443
)

$ErrorActionPreference = "Stop"

Write-Host "==> TulparOS Windows Installer" -ForegroundColor Cyan

$arch = if ([Environment]::Is64BitOperatingSystem) { "amd64" } else { throw "TulparOS requires 64-bit Windows." }
$assetName = "tulpar-windows-$arch.exe"
$checksumsName = "checksums.txt"

if ($Version -eq "latest") {
    $baseUrl = "https://github.com/$Repo/releases/latest/download"
} else {
    $baseUrl = "https://github.com/$Repo/releases/download/$Version"
}

$tmpDir = Join-Path $env:TEMP ("tulparos-install-" + [Guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Path $tmpDir -Force | Out-Null

try {
    $binPath = Join-Path $tmpDir $assetName
    $sumPath = Join-Path $tmpDir $checksumsName

    Write-Host "==> Downloading $assetName..."
    Invoke-WebRequest -Uri "$baseUrl/$assetName" -OutFile $binPath -UseBasicParsing
    Write-Host "==> Downloading SHA-256 checksums..."
    Invoke-WebRequest -Uri "$baseUrl/$checksumsName" -OutFile $sumPath -UseBasicParsing

    $expectedLine = Get-Content $sumPath | Where-Object { $_ -match $assetName } | Select-Object -First 1
    if (-not $expectedLine) {
        throw "Could not find SHA-256 entry for $assetName in $checksumsName"
    }
    $expectedHash = ($expectedLine -split '\s+')[0].ToLower()
    $actualHash = (Get-FileHash -Path $binPath -Algorithm SHA256).Hash.ToLower()

    if ($actualHash -ne $expectedHash) {
        throw "SHA-256 verification FAILED! Expected $expectedHash, got $actualHash"
    }
    Write-Host "==> SHA-256 verified: $actualHash" -ForegroundColor Green

    & $binPath doctor
    & $binPath install --root $RootDir --port $Port
}
finally {
    Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
```

## File: scripts/install.sh
```bash
#!/usr/bin/env bash
# TulparOS 1-Click Installer for Ubuntu / Debian Linux (Zero-Trace Manifest Managed)
# Usage: curl -fsSL https://raw.githubusercontent.com/<org>/tulparos/main/scripts/install.sh | sudo bash
set -euo pipefail
VERSION="${TULPAR_VERSION:-latest}"
REPO="${TULPAR_REPO:-tulparos/tulparos}"
ROOT_DIR="${TULPAR_ROOT:-/opt/tulparos}"
PORT="${TULPAR_PORT:-8443}"
if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
  echo "Error: Please run as root (e.g. sudo bash)." >&2
  exit 1
fi
ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH_RAW" >&2
    exit 1
    ;;
esac
ASSET_NAME="tulpar-linux-${ARCH}"
CHECKSUMS_NAME="checksums.txt"
if [[ "$VERSION" == "latest" ]]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
echo "==> Downloading ${ASSET_NAME}..."
curl -fsSL "${BASE_URL}/${ASSET_NAME}" -o "${TMP_DIR}/${ASSET_NAME}"
echo "==> Downloading SHA-256 checksums..."
curl -fsSL "${BASE_URL}/${CHECKSUMS_NAME}" -o "${TMP_DIR}/${CHECKSUMS_NAME}"
EXPECTED_HASH="$(grep " ${ASSET_NAME}\$" "${TMP_DIR}/${CHECKSUMS_NAME}" | awk '{print $1}' | head -n 1)"
if [[ -z "$EXPECTED_HASH" ]]; then
  echo "Error: SHA-256 entry for ${ASSET_NAME} not found." >&2
  exit 1
fi
ACTUAL_HASH="$(sha256sum "${TMP_DIR}/${ASSET_NAME}" | awk '{print $1}')"
if [[ "$ACTUAL_HASH" != "$EXPECTED_HASH" ]]; then
  echo "SHA-256 verification FAILED! Expected ${EXPECTED_HASH}, got ${ACTUAL_HASH}" >&2
  exit 1
fi
echo "==> SHA-256 verified: ${ACTUAL_HASH}"
chmod +x "${TMP_DIR}/${ASSET_NAME}"
"${TMP_DIR}/${ASSET_NAME}" doctor
"${TMP_DIR}/${ASSET_NAME}" install --root "${ROOT_DIR}" --port "${PORT}"
```

## File: web/src/components/Charts.tsx
```typescript
import { useId, useMemo, useState } from 'react';
⋮----
interface SparklineProps {
  values: number[];
  color: string;
  max?: number;
  height?: number;
}
⋮----
function buildSmoothPath(points: Array<{ x: number; y: number }>): string
⋮----
export function Sparkline({ values, color, max, height = 38 }: SparklineProps)
⋮----
const baseId = useId();
⋮----
const computedMax = useMemo(() =>
⋮----
const count = Math.max(2, timestamps.length);
⋮----
const plotted = useMemo(() =>
⋮----
const xLabelIndices = [0, Math.floor((count - 1) / 2), count - 1];
⋮----
const handleMouseMove = (e: React.MouseEvent<SVGSVGElement>) =>
⋮----
setHoverIdx(Math.max(0, Math.min(count - 1, idx)));
⋮----
```

## File: web/src/components/CodeEditor.tsx
```typescript
import { useEffect, useRef } from 'react';
import { EditorState, type Extension } from '@codemirror/state';
import { EditorView, keymap } from '@codemirror/view';
import { basicSetup } from 'codemirror';
import { php } from '@codemirror/lang-php';
import { javascript } from '@codemirror/lang-javascript';
import { html } from '@codemirror/lang-html';
import { css } from '@codemirror/lang-css';
import { json } from '@codemirror/lang-json';
import { oneDark } from '@codemirror/theme-one-dark';
⋮----
interface CodeEditorProps {
  path: string;
  value: string;
  onChange: (val: string) => void;
  onSave?: () => void;
}
⋮----
function langForPath(filePath: string): Extension[]
⋮----
export function CodeEditor({ path, value, onChange, onSave }: CodeEditorProps)
⋮----
// Re-create editor only when editing a different file path
// eslint-disable-next-line react-hooks/exhaustive-deps
```

## File: web/src/components/PluginSlot.tsx
```typescript
import { Component, type ReactNode } from 'react';
import { Puzzle } from 'lucide-react';
import type { ActiveSlotItem } from '../types';
⋮----
interface BoundaryState {
  hasError: boolean;
}
⋮----
// React Error Boundary isolates buggy plugins so they can never crash TulparOS Core UI (plan.md §11.5 #7).
⋮----
static getDerivedStateFromError(): BoundaryState
```

## File: web/src/components/WebTerminal.tsx
```typescript
import { useEffect, useRef } from 'react';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
⋮----
const onResize = () =>
```

## File: web/src/api.ts
```typescript
export async function api<T = unknown>(url: string, init?: RequestInit): Promise<T>
```

## File: web/src/i18n.ts
```typescript
import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import tr from './locales/tr.json';
import en from './locales/en.json';
```

## File: web/src/main.tsx
```typescript
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
⋮----
import { App } from './App';
```

## File: web/embed.go
```go
package web
⋮----
import (
	"embed"
	"io/fs"
)
⋮----
//go:embed all:dist
var distEmbed embed.FS
⋮----
// DistFS returns the embedded frontend dist filesystem.
func DistFS() (fs.FS, error)
```

## File: .github/workflows/ci.yml
```yaml
name: TulparOS CI & Zero-Trace E2E (Windows + Ubuntu)
on:
  push:
    branches: [main]
  pull_request:
    branches: [main]
jobs:
  build-test-and-zero-trace:
    strategy:
      fail-fast: false
      matrix:
        os: [ubuntu-latest, windows-latest]
    runs-on: ${{ matrix.os }}
    steps:
      - name: Checkout repository
        uses: actions/checkout@v4
      - name: Setup Node.js
        uses: actions/setup-node@v4
        with:
          node-version: '22'
          cache: 'npm'
          cache-dependency-path: web/package-lock.json
      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - name: Install & Build Frontend
        working-directory: web
        run: |
          npm ci || npm install
          npm run build
      - name: Run Go Unit Tests
        run: go test -v ./...
      - name: Build TulparOS Binary
        shell: bash
        run: |
          if [ "${{ runner.os }}" = "Windows" ]; then
            go build -o bin/tulpar.exe ./cmd/tulpar
          else
            go build -o bin/tulpar ./cmd/tulpar
          fi
      - name: Zero-Trace Install -> Verify -> Uninstall E2E (Linux)
        if: runner.os == 'Linux'
        shell: bash
        run: |
          set -euo pipefail
          ./bin/tulpar version
          ./bin/tulpar doctor
          sudo ./bin/tulpar install --root /opt/tulparos --port 18443
          sudo ./bin/tulpar status --root /opt/tulparos
          sleep 2
          curl -fsS http://127.0.0.1:18443/api/v1/health | grep '"product":"TulparOS"'
          sudo ./bin/tulpar uninstall --root /opt/tulparos --yes
          # Zero-Trace Verification: fail build if ANY artifact remains
          if [ -d /opt/tulparos ]; then
            echo "ZERO-TRACE FAIL: /opt/tulparos still exists!"
            exit 1
          fi
          if [ -f /etc/systemd/system/TulparOS-Core.service ]; then
            echo "ZERO-TRACE FAIL: TulparOS-Core.service unit still exists!"
            exit 1
          fi
          echo "Linux Zero-Trace E2E PASSED!"
      - name: Zero-Trace Install -> Verify -> Uninstall E2E (Windows)
        if: runner.os == 'Windows'
        shell: pwsh
        run: |
          $ErrorActionPreference = "Stop"
          .\bin\tulpar.exe version
          .\bin\tulpar.exe doctor
          .\bin\tulpar.exe install --root C:\TulparOS-CI --port 18443
          .\bin\tulpar.exe status --root C:\TulparOS-CI
          Start-Sleep -Seconds 3
          $health = Invoke-RestMethod -Uri "http://127.0.0.1:18443/api/v1/health" -TimeoutSec 10
          if ($health.product -ne "TulparOS") {
            throw "Health check failed: $($health | ConvertTo-Json)"
          }
          .\bin\tulpar.exe uninstall --root C:\TulparOS-CI --yes
          Start-Sleep -Seconds 2
          # Zero-Trace Verification: fail build if ANY service, firewall rule, or folder remains
          if (Test-Path C:\TulparOS-CI) {
            throw "ZERO-TRACE FAIL: C:\TulparOS-CI still exists!"
          }
          $svc = Get-Service -Name "TulparOS-Core" -ErrorAction SilentlyContinue
          if ($svc) {
            throw "ZERO-TRACE FAIL: Windows service TulparOS-Core still exists!"
          }
          $fw = netsh advfirewall firewall show rule name="TulparOS-Panel-18443" 2>$null
          if ($LASTEXITCODE -eq 0) {
            throw "ZERO-TRACE FAIL: Firewall rule TulparOS-Panel-18443 still exists!"
          }
          Write-Host "Windows Zero-Trace E2E PASSED!" -ForegroundColor Green
          exit 0
```

## File: cmd/tulpar/agent.go
```go
package main
⋮----
import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
	"github.com/spf13/cobra"
	"github.com/tulparos/tulparos/internal/osadapter"
)
⋮----
func newAgentCmd() *cobra.Command
⋮----
var controller string
var token string
var interval int
var insecure bool
var once bool
⋮----
TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure}, //nolint:gosec // optional for self-signed LAN controllers
```

## File: internal/api/handlers_faz2.go
```go
package api
⋮----
import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"github.com/go-chi/chi/v5"
	"github.com/tulparos/tulparos/internal/core"
)
⋮----
type ctxKey string
⋮----
const authCtxKey ctxKey = "tulpar_auth_ctx"
⋮----
const sessionCookieName = "tulpar_session"
⋮----
func getAuth(r *http.Request) *core.AuthContext
⋮----
func (s *Server) requireAuth(next http.Handler) http.Handler
⋮----
var ac *core.AuthContext
var err error
⋮----
func setSessionCookie(w http.ResponseWriter, token string, dev bool)
⋮----
func clearSessionCookie(w http.ResponseWriter)
⋮----
func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Locale   string `json:"locale"`
		SeedDemo bool   `json:"seed_demo"`
	}
⋮----
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
⋮----
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleImpersonate(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleStopImpersonate(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handle2FASetup(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handle2FAConfirm(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Code string `json:"code"`
	}
⋮----
func (s *Server) handle2FADisable(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Username  string `json:"username"`
		Email     string `json:"email"`
		Password  string `json:"password"`
		Role      string `json:"role"`
		PackageID string `json:"package_id"`
		Locale    string `json:"locale"`
	}
⋮----
func (s *Server) handleSuspendUser(status string) http.HandlerFunc
⋮----
func (s *Server) handleUpdateBranding(w http.ResponseWriter, r *http.Request)
⋮----
var b core.Branding
⋮----
func (s *Server) handleListPackages(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreatePackage(w http.ResponseWriter, r *http.Request)
⋮----
var req core.Package
⋮----
func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
	}
⋮----
func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleListWebhooks(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleCreateWebhook(w http.ResponseWriter, r *http.Request)
⋮----
var req struct {
		Name   string   `json:"name"`
		URL    string   `json:"url"`
		Events []string `json:"events"`
	}
⋮----
func (s *Server) handleDeleteWebhook(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleUpsertTemplate(w http.ResponseWriter, r *http.Request)
⋮----
var req core.NotificationTemplate
```

## File: internal/api/server_test.go
```go
package api
⋮----
import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"github.com/tulparos/tulparos/internal/config"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/osadapter"
	"github.com/tulparos/tulparos/internal/secrets"
)
⋮----
func TestHealthSetupAuthAndServiceEndpoints(t *testing.T)
⋮----
// 1. Health reports needs_setup=true before setup
⋮----
var health map[string]any
⋮----
// 2. Protected route must reject unauthenticated requests
⋮----
// 3. Complete initial setup wizard
⋮----
var setupResp struct {
		Token string `json:"token"`
	}
⋮----
// 4. Authenticated service start works with Bearer token
⋮----
// 5. OpenAPI 3.1 endpoint returns valid schema
```

## File: internal/config/config.go
```go
package config
⋮----
import (
	"fmt"
	"path/filepath"
)
⋮----
// Config holds runtime configuration for the TulparOS server.
type Config struct {
	Host       string
	Port       int
	Dev        bool
	Sandbox    bool
	TLSEnabled bool
	DataDir    string
	ViteURL    string
}
⋮----
// DefaultConfig returns safe development-friendly defaults.
func DefaultConfig() Config
⋮----
// Addr returns host:port listen address.
func (c Config) Addr() string
⋮----
// DBPath returns the SQLite database path inside DataDir.
func (c Config) DBPath() string
⋮----
// MasterKeyPath returns the Secrets Vault master key path inside DataDir.
func (c Config) MasterKeyPath() string
```

## File: internal/core/service_test.go
```go
package core
⋮----
import (
	"context"
	"path/filepath"
	"testing"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
)
⋮----
func TestMultiTenantRBACImpersonationAndQuotas(t *testing.T)
⋮----
// Authenticate admin
⋮----
// Verify seeded reseller & customers exist and Admin can impersonate customer
⋮----
var customer *User
⋮----
// Impersonate customer & verify session switches cleanly
⋮----
// Stop impersonation restores admin
⋮----
// Suspend & unsuspend customer
⋮----
// API key creation & resolution
⋮----
// HMAC webhook signing check
```

## File: internal/core/service.go
```go
package core
⋮----
import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"github.com/google/uuid"
	"github.com/tulparos/tulparos/internal/auth"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/secrets"
)
⋮----
const (
	RoleAdmin    = "admin"
	RoleReseller = "reseller"
	RoleCustomer = "customer"
)
⋮----
// Branding holds White-Label customization for admins and resellers.
type Branding struct {
	BrandName   string `json:"brand_name,omitempty"`
	AccentColor string `json:"accent_color,omitempty"`
	NS1         string `json:"ns1,omitempty"`
	NS2         string `json:"ns2,omitempty"`
}
⋮----
// User represents an Admin, Reseller, or Customer account.
type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	ParentID     string    `json:"parent_id,omitempty"`
	Status       string    `json:"status"`
	TOTPEnabled  bool      `json:"totp_enabled"`
	Locale       string    `json:"locale"`
	Branding     Branding  `json:"branding"`
	PackageID    string    `json:"package_id,omitempty"`
	PackageName  string    `json:"package_name,omitempty"`
	Quota        *QuotaUse `json:"quota,omitempty"`
	CreatedAt    string    `json:"created_at"`
}
⋮----
// Package defines hosting quotas, inode limits, soft/hard enforcement, and runtime limits.
type Package struct {
	ID              string   `json:"id"`
	OwnerID         string   `json:"owner_id"`
	Name            string   `json:"name"`
	DiskMB          int      `json:"disk_mb"`
	BandwidthMB     int      `json:"bandwidth_mb"`
	MaxInodes       int      `json:"max_inodes"`
	QuotaPolicy     string   `json:"quota_policy"` // soft | hard
	MaxDomains      int      `json:"max_domains"`
	MaxSubdomains   int      `json:"max_subdomains"`
	MaxDatabases    int      `json:"max_databases"`
	MaxMailboxes    int      `json:"max_mailboxes"`
	HourlyMailLimit int      `json:"hourly_mail_limit"`
	MaxFTPAccounts  int      `json:"max_ftp_accounts"`
	MaxCronJobs     int      `json:"max_cron_jobs"`
	CPULimitPct     int      `json:"cpu_limit_pct"`
	RAMLimitMB      int      `json:"ram_limit_mb"`
	AllowedRuntimes []string `json:"allowed_runtimes"`
	CreatedAt       string   `json:"created_at"`
}
⋮----
QuotaPolicy     string   `json:"quota_policy"` // soft | hard
⋮----
// QuotaUse summarizes live resource usage against package limits.
type QuotaUse struct {
	UsedDiskMB      int    `json:"used_disk_mb"`
	DiskMB          int    `json:"disk_mb"`
	UsedBandwidthMB int    `json:"used_bandwidth_mb"`
	BandwidthMB     int    `json:"bandwidth_mb"`
	UsedInodes      int    `json:"used_inodes"`
	MaxInodes       int    `json:"max_inodes"`
	UsedDomains     int    `json:"used_domains"`
	MaxDomains      int    `json:"max_domains"`
	UsedDatabases   int    `json:"used_databases"`
	MaxDatabases    int    `json:"max_databases"`
	UsedMailboxes   int    `json:"used_mailboxes"`
	MaxMailboxes    int    `json:"max_mailboxes"`
	QuotaPolicy     string `json:"quota_policy"`
	WarningLevel    string `json:"warning_level"` // ok | warn80 | warn95 | exceeded
}
⋮----
WarningLevel    string `json:"warning_level"` // ok | warn80 | warn95 | exceeded
⋮----
// APIKey represents a scoped automation key (WHMCS / WISECP / FOSSBilling).
type APIKey struct {
	ID         string   `json:"id"`
	UserID     string   `json:"user_id"`
	Name       string   `json:"name"`
	KeyPrefix  string   `json:"key_prefix"`
	Scopes     []string `json:"scopes"`
	LastUsedAt string   `json:"last_used_at,omitempty"`
	CreatedAt  string   `json:"created_at"`
}
⋮----
// Webhook represents an outbound HMAC-signed webhook subscription.
type Webhook struct {
	ID         string   `json:"id"`
	UserID     string   `json:"user_id"`
	Name       string   `json:"name"`
	URL        string   `json:"url"`
	Events     []string `json:"events"`
	Enabled    bool     `json:"enabled"`
	LastStatus int      `json:"last_status"`
	CreatedAt  string   `json:"created_at"`
}
⋮----
// NotificationTemplate represents a customizable welcome/SSL/quota notification template.
type NotificationTemplate struct {
	ID        string `json:"id"`
	OwnerID   string `json:"owner_id"`
	EventKey  string `json:"event_key"`
	Locale    string `json:"locale"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
	UpdatedAt string `json:"updated_at"`
}
⋮----
// AuthContext describes the authenticated user and optional impersonator.
type AuthContext struct {
	User         User  `json:"user"`
	Impersonator *User `json:"impersonator,omitempty"`
	SessionHash  string
}
⋮----
// Service implements TulparOS Faz 2 multi-tenant core domain logic.
type Service struct {
	store *db.Store
	vault *secrets.Vault
}
⋮----
// NewService constructs a core domain Service.
func NewService(store *db.Store, vault *secrets.Vault) *Service
⋮----
// NeedsSetup returns true when no admin user exists yet.
func (s *Service) NeedsSetup(ctx context.Context) (bool, error)
⋮----
var count int
⋮----
// SetupAdmin creates the initial root admin account, default hosting packages, and default templates.
func (s *Service) SetupAdmin(ctx context.Context, username, email, password, locale string, seedDemo bool) (*User, error)
⋮----
// Create default starter packages.
⋮----
// Seed default Turkish & English notification templates.
⋮----
func (s *Service) seedSandboxDemo(ctx context.Context, adminID, starterPkgID, proPkgID string)
⋮----
// Authenticate verifies username/email, password, optional TOTP code, and creates a session token.
func (s *Service) Authenticate(ctx context.Context, login, password, totpCode, ip, ua string) (token string, user *User, totpRequired bool, err error)
⋮----
var id, passHash, status string
var totpEnc sql.NullString
var totpEnabled int
⋮----
// ResolveSession validates a session cookie/token and loads user + optional impersonator.
func (s *Service) ResolveSession(ctx context.Context, rawToken string) (*AuthContext, error)
⋮----
var userID, expiresAt string
var impID sql.NullString
⋮----
// ResolveAPIKey validates an X-API-Key automation key and resolves its owner.
func (s *Service) ResolveAPIKey(ctx context.Context, rawKey string) (*AuthContext, error)
⋮----
var keyID, userID string
⋮----
// Logout deletes the active session row.
func (s *Service) Logout(ctx context.Context, sessionHash string) error
⋮----
// Impersonate switches the active session to a managed target user (Admin->any, Reseller->own customer).
func (s *Service) Impersonate(ctx context.Context, ac *AuthContext, targetUserID, ip string) (*User, error)
⋮----
// StopImpersonate restores the session back to the original Admin/Reseller account.
func (s *Service) StopImpersonate(ctx context.Context, ac *AuthContext, ip string) (*User, error)
⋮----
// CanManageUser enforces strict 3-tier RBAC hierarchy (Admin -> Reseller -> Customer).
func CanManageUser(actor, target *User) bool
⋮----
// CreateUser provisions a Reseller or Customer under parentID and optionally assigns a Package.
func (s *Service) CreateUser(ctx context.Context, parentID, username, email, password, role, packageID, locale string) (*User, error)
⋮----
// GetUserByID fetches a user together with subscription package and evaluated quota warning level.
func (s *Service) GetUserByID(ctx context.Context, id string) (*User, error)
⋮----
var u User
var parentID sql.NullString
⋮----
var brandJSON string
var pkgID, pkgName, policy sql.NullString
var diskMB, bwMB, maxInodes, maxDom, maxDB, maxMail sql.NullInt64
var usedDisk, usedBW, usedInodes, usedDom, usedDB, usedMail sql.NullInt64
⋮----
// EvaluateQuotaWarning computes ok / warn80 / warn95 / exceeded across disk, bandwidth, and inodes (plan.md §11.1).
func EvaluateQuotaWarning(q *QuotaUse) string
⋮----
// ListUsers returns accounts visible to actor (Admin sees all; Reseller sees self + own customers).
func (s *Service) ListUsers(ctx context.Context, actor *User) ([]User, error)
⋮----
var rows *sql.Rows
var err error
⋮----
var ids []string
⋮----
var id string
⋮----
// SetUserStatus suspends or unsuspends an account (with RBAC check and impersonation audit).
func (s *Service) SetUserStatus(ctx context.Context, actor *User, impersonatedBy, targetID, status, ip string) (*User, error)
⋮----
// Invalidate active sessions of suspended user immediately.
⋮----
// UpdateBranding saves White-Label branding for an Admin or Reseller.
func (s *Service) UpdateBranding(ctx context.Context, userID string, b Branding) error
⋮----
// BeginTOTPSetup generates a new TOTP secret, encrypts it in Secrets Vault, and stores it pending verification.
func (s *Service) BeginTOTPSetup(ctx context.Context, userID, username string) (secret, otpURL string, err error)
⋮----
// ConfirmTOTP verifies a 6-digit code and activates 2FA on the user account.
func (s *Service) ConfirmTOTP(ctx context.Context, userID, code string) error
⋮----
var enc sql.NullString
⋮----
// DisableTOTP turns off 2FA for a user.
func (s *Service) DisableTOTP(ctx context.Context, userID string) error
⋮----
// CreatePackage adds a new hosting package with disk, bandwidth, inode, mail, and CPU/RAM quotas.
func (s *Service) CreatePackage(ctx context.Context, p Package) (*Package, error)
⋮----
// ListPackages lists all packages visible to actor.
func (s *Service) ListPackages(ctx context.Context, actor *User) ([]Package, error)
⋮----
var p Package
var rtJSON string
⋮----
// CreateAPIKey generates a new WHMCS/WISECP-compatible automation API key (plaintext returned once).
func (s *Service) CreateAPIKey(ctx context.Context, userID, name string, scopes []string) (plainKey string, rec *APIKey, err error)
⋮----
// ListAPIKeys lists keys owned by userID (never exposes raw secret).
func (s *Service) ListAPIKeys(ctx context.Context, userID string) ([]APIKey, error)
⋮----
var k APIKey
var scJSON string
⋮----
// DeleteAPIKey revokes an API key.
func (s *Service) DeleteAPIKey(ctx context.Context, userID, keyID string) error
⋮----
// CreateWebhook stores an encrypted-secret HMAC outbound webhook subscription.
func (s *Service) CreateWebhook(ctx context.Context, userID, name, targetURL string, events []string) (secret string, wh *Webhook, err error)
⋮----
// ListWebhooks lists outbound webhooks for userID.
func (s *Service) ListWebhooks(ctx context.Context, userID string) ([]Webhook, error)
⋮----
var w Webhook
var evJSON string
var enabled int
⋮----
// DeleteWebhook deletes a webhook subscription.
func (s *Service) DeleteWebhook(ctx context.Context, userID, id string) error
⋮----
// UpsertTemplate creates or updates a notification template.
func (s *Service) UpsertTemplate(ctx context.Context, tpl NotificationTemplate) error
⋮----
// ListTemplates returns notification templates owned by userID.
func (s *Service) ListTemplates(ctx context.Context, ownerID string) ([]NotificationTemplate, error)
⋮----
var t NotificationTemplate
⋮----
// RecordAudit writes a structured entry into SQLite audit_logs.
func (s *Service) RecordAudit(ctx context.Context, actor, impersonatedBy, action, target, ip, details string)
```

## File: internal/installer/catalog.lock.json
```json
{
  "schema_version": 1,
  "description": "Pinned third-party portable service versions & SHA-256 supply-chain lock (plan.md §11.5 #6)",
  "services": {
    "caddy": {
      "version": "2.9.1",
      "license": "Apache-2.0",
      "artifacts": {
        "windows/amd64": {
          "url": "https://github.com/caddyserver/caddy/releases/download/v2.9.1/caddy_2.9.1_windows_amd64.zip",
          "sha256": "pending-release-pin"
        },
        "linux/amd64": {
          "url": "https://github.com/caddyserver/caddy/releases/download/v2.9.1/caddy_2.9.1_linux_amd64.tar.gz",
          "sha256": "pending-release-pin"
        },
        "linux/arm64": {
          "url": "https://github.com/caddyserver/caddy/releases/download/v2.9.1/caddy_2.9.1_linux_arm64.tar.gz",
          "sha256": "pending-release-pin"
        }
      }
    },
    "coredns": {
      "version": "1.12.0",
      "license": "Apache-2.0",
      "artifacts": {
        "windows/amd64": {
          "url": "https://github.com/coredns/coredns/releases/download/v1.12.0/coredns_1.12.0_windows_amd64.tgz",
          "sha256": "pending-release-pin"
        },
        "linux/amd64": {
          "url": "https://github.com/coredns/coredns/releases/download/v1.12.0/coredns_1.12.0_linux_amd64.tgz",
          "sha256": "pending-release-pin"
        }
      }
    },
    "restic": {
      "version": "0.17.3",
      "license": "BSD-2-Clause",
      "artifacts": {
        "windows/amd64": {
          "url": "https://github.com/restic/restic/releases/download/v0.17.3/restic_0.17.3_windows_amd64.zip",
          "sha256": "pending-release-pin"
        },
        "linux/amd64": {
          "url": "https://github.com/restic/restic/releases/download/v0.17.3/restic_0.17.3_linux_amd64.bz2",
          "sha256": "pending-release-pin"
        }
      }
    },
    "sftpgo": {
      "version": "2.6.6",
      "license": "AGPL-3.0-isolated-binary",
      "artifacts": {
        "windows/amd64": {
          "url": "https://github.com/drakkan/sftpgo/releases/download/v2.6.6/sftpgo_v2.6.6_windows_x86_64.zip",
          "sha256": "pending-release-pin"
        },
        "linux/amd64": {
          "url": "https://github.com/drakkan/sftpgo/releases/download/v2.6.6/sftpgo_v2.6.6_linux_x86_64.tar.xz",
          "sha256": "pending-release-pin"
        }
      }
    },
    "stalwart": {
      "version": "0.11.6",
      "license": "AGPL-3.0-isolated-binary",
      "artifacts": {
        "windows/amd64": {
          "url": "https://github.com/stalwartlabs/mail-server/releases/download/v0.11.6/stalwart-mail-x86_64-pc-windows-msvc.zip",
          "sha256": "pending-release-pin"
        },
        "linux/amd64": {
          "url": "https://github.com/stalwartlabs/mail-server/releases/download/v0.11.6/stalwart-mail-x86_64-unknown-linux-gnu.tar.gz",
          "sha256": "pending-release-pin"
        }
      }
    },
    "cloudflared": {
      "version": "2025.2.1",
      "license": "Apache-2.0",
      "artifacts": {
        "windows/amd64": {
          "url": "https://github.com/cloudflare/cloudflared/releases/download/2025.2.1/cloudflared-windows-amd64.exe",
          "sha256": "pending-release-pin"
        },
        "linux/amd64": {
          "url": "https://github.com/cloudflare/cloudflared/releases/download/2025.2.1/cloudflared-linux-amd64",
          "sha256": "pending-release-pin"
        }
      }
    },
    "mariadb": {
      "version": "11.4.5",
      "license": "GPL-2.0-isolated-binary",
      "artifacts": {
        "windows/amd64": {
          "url": "https://archive.mariadb.org/mariadb-11.4.5/winx64-packages/mariadb-11.4.5-winx64.zip",
          "sha256": "pending-release-pin"
        },
        "linux/amd64": {
          "url": "https://archive.mariadb.org/mariadb-11.4.5/bintar-linux-systemd-x86_64/mariadb-11.4.5-linux-systemd-x86_64.tar.gz",
          "sha256": "pending-release-pin"
        }
      }
    },
    "php": {
      "version": "8.3.18",
      "license": "PHP-3.01",
      "artifacts": {
        "windows/amd64": {
          "url": "https://windows.php.net/downloads/releases/php-8.3.18-nts-Win32-vs16-x64.zip",
          "sha256": "pending-release-pin"
        },
        "linux/amd64": {
          "url": "https://github.com/static-php/static-php-cli/releases/latest/download/php-8.3-fpm-linux-x86_64.tar.gz",
          "sha256": "pending-release-pin"
        }
      }
    }
  }
}
```

## File: internal/installer/installer.go
```go
package installer
⋮----
import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"github.com/tulparos/tulparos/internal/osadapter"
	"github.com/tulparos/tulparos/internal/version"
)
⋮----
// InstallOptions configures a TulparOS installation.
type InstallOptions struct {
	RootDir         string
	PanelPort       int
	SourceBinary    string
	RegisterService bool
	AddFirewall     bool
}
⋮----
// UninstallOptions configures a Zero-Trace TulparOS removal.
type UninstallOptions struct {
	RootDir   string
	KeepData  bool
	BackupDir string
}
⋮----
// UninstallReport summarizes every cleaned resource for Zero-Trace verification.
type UninstallReport struct {
	RootDir           string   `json:"root_dir"`
	ServicesRemoved   []string `json:"services_removed"`
	FirewallRemoved   []string `json:"firewall_removed"`
	UsersRemoved      []string `json:"users_removed"`
	BackupSavedTo     string   `json:"backup_saved_to,omitempty"`
	RootDirRemoved    bool     `json:"root_dir_removed"`
	DeferredSelfClean bool     `json:"deferred_self_clean"`
}
⋮----
// UpdateOptions configures an atomic binary update with automatic DB backup and rollback (plan.md §11.1).
type UpdateOptions struct {
	RootDir         string
	CandidateBinary string
	ExpectedSHA256  string
	HealthCheckURL  string
	HealthProbeFn   func(ctx context.Context) error
}
⋮----
// Manager orchestrates Zero-Trace install, uninstall, status, and atomic updates.
type Manager struct {
	adapter osadapter.OSAdapter
}
⋮----
// NewManager creates an installer Manager bound to an OSAdapter.
func NewManager(adapter osadapter.OSAdapter) *Manager
⋮----
// BinaryName returns the platform-appropriate executable name.
func BinaryName() string
⋮----
// Install creates the isolated TulparOS directory layout, copies the binary, registers OS artifacts,
// and commits install-manifest.json.
func (m *Manager) Install(ctx context.Context, opts InstallOptions) (*Manifest, error)
⋮----
// 1. Create encapsulated TulparOS directory structure (plan.md §5.1).
⋮----
// 2. Copy binary into <root>/bin/tulpar(.exe).
⋮----
// 3. Write default tulpar.yaml config.
⋮----
// 4. Register firewall rules (recorded in manifest BEFORE/ON creation for Zero-Trace rollback).
⋮----
// 5. Register TulparOS-Core OS service.
⋮----
// Roll back firewall if service install failed.
⋮----
// Uninstall reverses every change tracked in install-manifest.json (plan.md §6.3).
func (m *Manager) Uninstall(ctx context.Context, opts UninstallOptions) (*UninstallReport, error)
⋮----
// 1. Optional --keep-data backup of sites/ and data/backups/.
⋮----
// 2. Stop & delete services in reverse order.
⋮----
// 3. Remove firewall rules in reverse order.
⋮----
// 4. Remove managed OS users in reverse order.
⋮----
// 5. Remove <TULPAR_ROOT>. Retry briefly to allow Windows handles (WAL/exe) to close cleanly after service stop.
var removeErr error
⋮----
// Update performs an atomic, SHA-256 verified, Rename-Swap binary update with DB backup and automatic rollback.
func (m *Manager) Update(ctx context.Context, opts UpdateOptions) error
⋮----
// 1. Snapshot tulpar.db before upgrading (plan.md §11.1).
⋮----
// 2. Rename-Swap binary (works even on Windows while executable is locked — plan.md §11.5 #2).
⋮----
// 3. Health probe (default HTTP check if HealthCheckURL provided).
⋮----
// Automatic rollback!
⋮----
func sameFile(a, b string) bool
⋮----
func copyFile(src, dst string, mode os.FileMode) error
⋮----
func copyDirIfExists(src, dst string) error
```

## File: internal/modules/ecosystem.go
```go
package modules
⋮----
import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"github.com/tulparos/tulparos/internal/osadapter"
)
⋮----
// --- 1. Tunnels (Cloudflare Tunnel / Tailscale) ---
⋮----
type TunnelItem struct {
	ID             string `json:"id"`
	UserID         string `json:"user_id"`
	DomainID       string `json:"domain_id"`
	Provider       string `json:"provider"` // cloudflare | tailscale
	Name           string `json:"name"`
	PublicHostname string `json:"public_hostname"`
	LocalTarget    string `json:"local_target"`
	Status         string `json:"status"` // running | stopped
	HasToken       bool   `json:"has_token"`
	CreatedAt      string `json:"created_at"`
}
⋮----
Provider       string `json:"provider"` // cloudflare | tailscale
⋮----
Status         string `json:"status"` // running | stopped
⋮----
func (h *HostingService) ListTunnels(ctx context.Context, userID string, isAdmin bool) ([]TunnelItem, error)
⋮----
var args []any
⋮----
var it TunnelItem
var enc string
⋮----
func (h *HostingService) CreateTunnel(ctx context.Context, userID, domainID, provider, name, hostname, localTarget, rawToken string) (*TunnelItem, error)
⋮----
var err error
⋮----
func (h *HostingService) ToggleTunnel(ctx context.Context, id string) (string, error)
⋮----
var cur string
⋮----
func (h *HostingService) DeleteTunnel(ctx context.Context, id string) error
⋮----
// --- 2. WordPress Toolkit & Staging ---
⋮----
type WordPressSite struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	DomainID    string `json:"domain_id"`
	SiteTitle   string `json:"site_title"`
	SiteURL     string `json:"site_url"`
	InstallPath string `json:"install_path"`
	AdminUser   string `json:"admin_user"`
	AdminEmail  string `json:"admin_email"`
	WPVersion   string `json:"wp_version"`
	DBName      string `json:"db_name"`
	IsStaging   bool   `json:"is_staging"`
	ParentWPID  string `json:"parent_wp_id"`
	DebugMode   bool   `json:"debug_mode"`
	AutoUpdate  bool   `json:"auto_update"`
	CreatedAt   string `json:"created_at"`
}
⋮----
func (h *HostingService) ListWordPress(ctx context.Context, userID string, isAdmin bool) ([]WordPressSite, error)
⋮----
var w WordPressSite
var stg, dbg, auto int
⋮----
func (h *HostingService) InstallWordPress(ctx context.Context, userID, domainID, siteTitle, adminUser, adminEmail string) (*WordPressSite, error)
⋮----
var domName, docRoot string
⋮----
// Provision companion database metadata
⋮----
func (h *HostingService) CloneWordPressStaging(ctx context.Context, wpID string) (*WordPressSite, error)
⋮----
var p WordPressSite
⋮----
func (h *HostingService) PushStagingToLive(ctx context.Context, stagingID string) (string, error)
⋮----
var stagingPath, parentID string
var isStaging int
⋮----
var livePath, liveURL string
⋮----
func (h *HostingService) PatchWordPress(ctx context.Context, id string, debugMode, autoUpdate bool) error
⋮----
func (h *HostingService) DeleteWordPress(ctx context.Context, id string) error
⋮----
// --- 3. Git Auto-Deploy (GitHub / GitLab HMAC Webhooks) ---
⋮----
type GitDeployItem struct {
	ID             string `json:"id"`
	UserID         string `json:"user_id"`
	DomainID       string `json:"domain_id"`
	DomainName     string `json:"domain_name"`
	RepoURL        string `json:"repo_url"`
	Branch         string `json:"branch"`
	BuildCmd       string `json:"build_cmd"`
	WebhookToken   string `json:"webhook_token"`
	WebhookURL     string `json:"webhook_url"`
	LastCommit     string `json:"last_commit"`
	LastStatus     string `json:"last_status"`
	LastLog        string `json:"last_log"`
	LastDeployedAt string `json:"last_deployed_at,omitempty"`
	CreatedAt      string `json:"created_at"`
}
⋮----
func (h *HostingService) ListGitDeploys(ctx context.Context, userID string, isAdmin bool) ([]GitDeployItem, error)
⋮----
var it GitDeployItem
⋮----
func (h *HostingService) CreateGitDeploy(ctx context.Context, userID, domainID, repoURL, branch, buildCmd string) (*GitDeployItem, string, error)
⋮----
var domName string
⋮----
func (h *HostingService) TriggerGitDeploy(ctx context.Context, id, triggerSource string) (*GitDeployItem, error)
⋮----
var domainID, repoURL, branch, buildCmd, docRoot string
⋮----
var logBuf bytes.Buffer
⋮----
func (h *HostingService) VerifyAndTriggerGitWebhook(ctx context.Context, token, ghSig256, glToken string, body []byte) (*GitDeployItem, error)
⋮----
var id, encSecret string
⋮----
// Verify GitHub HMAC-SHA256 or GitLab secret token if supplied
⋮----
func (h *HostingService) DeleteGitDeploy(ctx context.Context, id string) error
⋮----
// --- 4. cPanel / Plesk Migration Importer ---
⋮----
type MigrationJob struct {
	ID           string `json:"id"`
	UserID       string `json:"user_id"`
	SourcePanel  string `json:"source_panel"` // cpanel | plesk
	ArchiveName  string `json:"archive_name"`
	TargetDomain string `json:"target_domain"`
	Status       string `json:"status"`
	FilesCount   int    `json:"files_count"`
	DBsCount     int    `json:"dbs_count"`
	DNSCount     int    `json:"dns_count"`
	LogText      string `json:"log_text"`
	CreatedAt    string `json:"created_at"`
}
⋮----
SourcePanel  string `json:"source_panel"` // cpanel | plesk
⋮----
func (h *HostingService) ListMigrations(ctx context.Context, userID string, isAdmin bool) ([]MigrationJob, error)
⋮----
var m MigrationJob
⋮----
func (h *HostingService) RunMigrationImport(ctx context.Context, userID, sourcePanel, archiveName, targetDomain string, zipBytes []byte) (*MigrationJob, error)
⋮----
// Strict Zip-Slip guard
⋮----
// Dry-run / archive metadata migration in sandbox
⋮----
// --- 5. Security Advisor (0-100 Score + 1-Click Fix) & Alert Channels ---
⋮----
type AdvisorCheck struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Severity    string `json:"severity"` // high | medium | low
	Weight      int    `json:"weight"`
	Passed      bool   `json:"passed"`
	Fixable     bool   `json:"fixable"`
	FixedAt     string `json:"fixed_at,omitempty"`
}
⋮----
Severity    string `json:"severity"` // high | medium | low
⋮----
type SecurityAdvisorReport struct {
	Score  int            `json:"score"`
	Grade  string         `json:"grade"`
	Checks []AdvisorCheck `json:"checks"`
}
⋮----
type AlertChannel struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Provider  string `json:"provider"` // telegram | discord | webhook | email
	Name      string `json:"name"`
	Target    string `json:"target"`
	Events    string `json:"events"`
	Enabled   bool   `json:"enabled"`
	HasSecret bool   `json:"has_secret"`
	LastSent  string `json:"last_sent,omitempty"`
	CreatedAt string `json:"created_at"`
}
⋮----
Provider  string `json:"provider"` // telegram | discord | webhook | email
⋮----
func (h *HostingService) GetSecurityAdvisor(ctx context.Context, hasVault, hasAdmin2FA bool, fwRuleCount int) (*SecurityAdvisorReport, error)
⋮----
var cid, fat string
⋮----
func (h *HostingService) ApplySecurityFix(ctx context.Context, checkID, actor string) error
⋮----
func (h *HostingService) ListAlertChannels(ctx context.Context, userID string, isAdmin bool) ([]AlertChannel, error)
⋮----
var a AlertChannel
⋮----
var en int
⋮----
func (h *HostingService) CreateAlertChannel(ctx context.Context, userID, provider, name, target, rawSecret, events string) (*AlertChannel, error)
⋮----
func (h *HostingService) TestAlertChannel(ctx context.Context, id string) (string, error)
⋮----
func (h *HostingService) DeleteAlertChannel(ctx context.Context, id string) error
⋮----
// --- 6. Multi-Server RemoteAgent & Resource Isolation ---
⋮----
type RemoteNode struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Host         string  `json:"host"`
	Port         int     `json:"port"`
	OSType       string  `json:"os_type"` // windows | linux
	Arch         string  `json:"arch"`
	Status       string  `json:"status"`
	CPUPct       float64 `json:"cpu_pct"`
	MemPct       float64 `json:"mem_pct"`
	DiskPct      float64 `json:"disk_pct"`
	DomainsCount int     `json:"domains_count"`
	IsLocal      bool    `json:"is_local"`
	LastSeenAt   string  `json:"last_seen_at"`
	CreatedAt    string  `json:"created_at"`
}
⋮----
OSType       string  `json:"os_type"` // windows | linux
⋮----
type ResourceLimitRecord struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	Engine      string `json:"engine"`
	CPUQuotaPct int    `json:"cpu_quota_pct"`
	RAMLimitMB  int    `json:"ram_limit_mb"`
	IOWeight    int    `json:"io_weight"`
	MaxProcs    int    `json:"max_procs"`
	Enforced    bool   `json:"enforced"`
	UpdatedAt   string `json:"updated_at"`
}
⋮----
func (h *HostingService) EnsureLocalNode(ctx context.Context, hostname, localIP string, cpuPct, memPct, diskPct float64)
⋮----
var domCount int
⋮----
func (h *HostingService) ListNodes(ctx context.Context) ([]RemoteNode, error)
⋮----
var n RemoteNode
var loc int
⋮----
func (h *HostingService) AddRemoteNode(ctx context.Context, name, host string, port int, osType, arch string) (*RemoteNode, string, error)
⋮----
func (h *HostingService) PingNode(ctx context.Context, id string, cpuPct, memPct, diskPct float64) (*RemoteNode, error)
⋮----
func (h *HostingService) DeleteNode(ctx context.Context, id string) error
⋮----
func (h *HostingService) ListResourceLimits(ctx context.Context) ([]ResourceLimitRecord, error)
⋮----
var r ResourceLimitRecord
var enf int
⋮----
func (h *HostingService) ApplyUserResourceLimit(ctx context.Context, adapter osadapter.OSAdapter, userID string, cpuPct, ramMB, ioWeight, maxProcs int) (*ResourceLimitRecord, error)
⋮----
var username string
⋮----
// --- Helpers ---
⋮----
func newModID(prefix string) string
⋮----
func sanitizeIdent(s string) string
⋮----
var b strings.Builder
⋮----
func randHex(nBytes int) string
⋮----
func copyDirContents(src, dst string) error
```

## File: internal/osadapter/adapter.go
```go
package osadapter
⋮----
import (
	"context"
	"net"
	"runtime"
	"time"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
)
⋮----
// ServiceSpec describes a managed OS service to register under Windows SCM or Linux systemd.
type ServiceSpec struct {
	Name        string
	DisplayName string
	Description string
	ExecPath    string
	Args        []string
	WorkDir     string
	Category    string
	Port        int
}
⋮----
// ServiceStatus represents the runtime state of a managed TulparOS service.
type ServiceStatus struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Category    string `json:"category"` // core | web | dns | mail | database | sftp
	Status      string `json:"status"`   // running | stopped | degraded | not_installed
	Port        int    `json:"port,omitempty"`
	Managed     bool   `json:"managed"`
	Simulated   bool   `json:"simulated"`
}
⋮----
Category    string `json:"category"` // core | web | dns | mail | database | sftp
Status      string `json:"status"`   // running | stopped | degraded | not_installed
⋮----
// FirewallRule represents a managed port/IP rule.
type FirewallRule struct {
	Name     string `json:"name"`
	Port     int    `json:"port"`
	Protocol string `json:"protocol"` // tcp | udp
	Action   string `json:"action"`   // allow | deny
	Enabled  bool   `json:"enabled"`
}
⋮----
Protocol string `json:"protocol"` // tcp | udp
Action   string `json:"action"`   // allow | deny
⋮----
// SystemMetrics holds read-only host and TulparOS runtime telemetry.
type SystemMetrics struct {
	Hostname       string  `json:"hostname"`
	LocalIP        string  `json:"local_ip"`
	OS             string  `json:"os"`
	Platform       string  `json:"platform"`
	Arch           string  `json:"arch"`
	UptimeSeconds  uint64  `json:"uptime_seconds"`
	CPUPercent     float64 `json:"cpu_percent"`
	CPUCores       int     `json:"cpu_cores"`
	MemUsedBytes   uint64  `json:"mem_used_bytes"`
	MemTotalBytes  uint64  `json:"mem_total_bytes"`
	MemPercent     float64 `json:"mem_percent"`
	DiskUsedBytes  uint64  `json:"disk_used_bytes"`
	DiskTotalBytes uint64  `json:"disk_total_bytes"`
	DiskPercent    float64 `json:"disk_percent"`
	NetBytesRecv   uint64  `json:"net_bytes_recv"`
	NetBytesSent   uint64  `json:"net_bytes_sent"`
	PanelRAMMB     float64 `json:"panel_ram_mb"`
	Goroutines     int     `json:"goroutines"`
}
⋮----
// DoctorPortCheck reports port availability and conflict hints (e.g., HTTP.sys / systemd-resolved).
type DoctorPortCheck struct {
	Port      int    `json:"port"`
	Role      string `json:"role"`
	Available bool   `json:"available"`
	Hint      string `json:"hint,omitempty"`
}
⋮----
// ResourceLimitSpec defines per-tenant CPU/RAM/IO/Process isolation ceilings (plan.md §10).
type ResourceLimitSpec struct {
	Tenant      string `json:"tenant"`
	CPUQuotaPct int    `json:"cpu_quota_pct"`
	RAMLimitMB  int    `json:"ram_limit_mb"`
	IOWeight    int    `json:"io_weight"`
	MaxProcs    int    `json:"max_procs"`
}
⋮----
// OSAdapter abstracts all operating-system specific operations (plan.md §10).
type OSAdapter interface {
	Mode() string // sandbox | windows | linux
	DefaultRootDir() string
	IsElevated() bool
	// ServiceManager
	InstallService(ctx context.Context, spec ServiceSpec) error
	UninstallService(ctx context.Context, name string) error
	ListServices(ctx context.Context) ([]ServiceStatus, error)
	StartService(ctx context.Context, name string) error
	StopService(ctx context.Context, name string) error
	RestartService(ctx context.Context, name string) error
	// FirewallManager
	AddFirewallRule(ctx context.Context, rule FirewallRule) error
	RemoveFirewallRule(ctx context.Context, name string) error
	ListFirewallRules(ctx context.Context) ([]FirewallRule, error)
	UnbanIP(ctx context.Context, ip string) error
	// UserIsolator
	EnsureUser(ctx context.Context, username string) error
	RemoveUser(ctx context.Context, username string) error
	// ResourceLimiter (Windows Job Objects / Linux cgroups v2 / Sandbox)
	ApplyResourceLimit(ctx context.Context, spec ResourceLimitSpec) (engine string, err error)
	// Diagnostics & Metrics
	CollectMetrics(ctx context.Context) (SystemMetrics, error)
	DiagnosePortConflict(ctx context.Context, port int) string
}
⋮----
Mode() string // sandbox | windows | linux
⋮----
// ServiceManager
⋮----
// FirewallManager
⋮----
// UserIsolator
⋮----
// ResourceLimiter (Windows Job Objects / Linux cgroups v2 / Sandbox)
⋮----
// Diagnostics & Metrics
⋮----
// CollectHostMetrics gathers read-only host metrics safely via gopsutil (works on Windows & Linux).
func CollectHostMetrics(ctx context.Context, diskPath string) (SystemMetrics, error)
⋮----
var ms runtime.MemStats
⋮----
func detectLocalIP() string
```

## File: internal/osadapter/linux.go
```go
//go:build linux
⋮----
package osadapter
⋮----
import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)
⋮----
// NativeAdapter implements OSAdapter for Ubuntu/Debian Linux using systemd and ufw.
type NativeAdapter struct{}
⋮----
// NewNative returns the platform-native OSAdapter for Linux.
func NewNative() OSAdapter
⋮----
func (l *NativeAdapter) Mode() string
func (l *NativeAdapter) DefaultRootDir() string
func (l *NativeAdapter) IsElevated() bool
⋮----
func (l *NativeAdapter) unitPath(name string) string
⋮----
func (l *NativeAdapter) InstallService(ctx context.Context, spec ServiceSpec) error
⋮----
func (l *NativeAdapter) UninstallService(ctx context.Context, name string) error
⋮----
func (l *NativeAdapter) ListServices(ctx context.Context) ([]ServiceStatus, error)
⋮----
func (l *NativeAdapter) StartService(ctx context.Context, name string) error
⋮----
func (l *NativeAdapter) StopService(ctx context.Context, name string) error
⋮----
func (l *NativeAdapter) RestartService(ctx context.Context, name string) error
⋮----
func (l *NativeAdapter) AddFirewallRule(ctx context.Context, rule FirewallRule) error
⋮----
return nil // ufw not installed on host; skip gracefully
⋮----
func (l *NativeAdapter) RemoveFirewallRule(ctx context.Context, name string) error
⋮----
// Find rule numbers tagged with comment=<name> in reverse order.
⋮----
var nums []string
⋮----
func (l *NativeAdapter) ListFirewallRules(ctx context.Context) ([]FirewallRule, error)
⋮----
var rules []FirewallRule
⋮----
func (l *NativeAdapter) UnbanIP(ctx context.Context, ip string) error
⋮----
func (l *NativeAdapter) EnsureUser(ctx context.Context, username string) error
⋮----
func (l *NativeAdapter) RemoveUser(ctx context.Context, username string) error
⋮----
// ApplyResourceLimit configures Linux cgroups v2 systemd slice ceilings (plan.md §10).
func (l *NativeAdapter) ApplyResourceLimit(ctx context.Context, spec ResourceLimitSpec) (string, error)
⋮----
func (l *NativeAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error)
⋮----
// DiagnosePortConflict detects Ubuntu systemd-resolved Port 53 conflicts (plan.md §11.5 #4).
func (l *NativeAdapter) DiagnosePortConflict(ctx context.Context, port int) string
⋮----
func inferCategory(serviceName string) string
```

## File: internal/osadapter/sandbox.go
```go
package osadapter
⋮----
import (
	"context"
	"fmt"
	"sync"
)
⋮----
// SandboxAdapter simulates OS services, firewall rules, and users strictly in memory
// so developers can build & test TulparOS without touching host services or ports.
type SandboxAdapter struct {
	mu       sync.RWMutex
	services map[string]*ServiceStatus
	order    []string
	rules    map[string]FirewallRule
	users    map[string]bool
	banned   map[string]bool
}
⋮----
// NewSandbox creates a pre-populated in-memory SandboxAdapter.
func NewSandbox() *SandboxAdapter
⋮----
func (s *SandboxAdapter) Mode() string
func (s *SandboxAdapter) DefaultRootDir() string
func (s *SandboxAdapter) IsElevated() bool
⋮----
func (s *SandboxAdapter) InstallService(_ context.Context, spec ServiceSpec) error
⋮----
func (s *SandboxAdapter) UninstallService(_ context.Context, name string) error
⋮----
func (s *SandboxAdapter) ListServices(_ context.Context) ([]ServiceStatus, error)
⋮----
func (s *SandboxAdapter) StartService(_ context.Context, name string) error
⋮----
func (s *SandboxAdapter) StopService(_ context.Context, name string) error
⋮----
func (s *SandboxAdapter) RestartService(_ context.Context, name string) error
⋮----
func (s *SandboxAdapter) AddFirewallRule(_ context.Context, rule FirewallRule) error
⋮----
func (s *SandboxAdapter) RemoveFirewallRule(_ context.Context, name string) error
⋮----
func (s *SandboxAdapter) ListFirewallRules(_ context.Context) ([]FirewallRule, error)
⋮----
func (s *SandboxAdapter) UnbanIP(_ context.Context, ip string) error
⋮----
func (s *SandboxAdapter) EnsureUser(_ context.Context, username string) error
⋮----
func (s *SandboxAdapter) RemoveUser(_ context.Context, username string) error
⋮----
func (s *SandboxAdapter) ApplyResourceLimit(_ context.Context, _ ResourceLimitSpec) (string, error)
⋮----
func (s *SandboxAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error)
⋮----
func (s *SandboxAdapter) DiagnosePortConflict(_ context.Context, _ int) string
```

## File: internal/plugin/manager.go
```go
package plugin
⋮----
import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/hooks"
)
⋮----
// PluginRecord represents an installed plugin stored in SQLite.
type PluginRecord struct {
	ID                 string         `json:"id"`
	Name               string         `json:"name"`
	Version            string         `json:"version"`
	Author             string         `json:"author"`
	Runtime            string         `json:"runtime"`
	Status             string         `json:"status"`
	Manifest           Manifest       `json:"manifest"`
	GrantedPermissions []string       `json:"granted_permissions"`
	Config             map[string]any `json:"config"`
	LastError          string         `json:"last_error,omitempty"`
	Logs               []string       `json:"logs,omitempty"`
	InstalledAt        string         `json:"installed_at"`
}
⋮----
// MarketplaceItem describes an official or community plugin installable in 1 click.
type MarketplaceItem struct {
	Manifest    Manifest `json:"manifest"`
	Official    bool     `json:"official"`
	Category    string   `json:"category"`
	ScriptJS    string   `json:"-"` // Built-in runnable source for official sandbox-js starter plugins
	Installed   bool     `json:"installed"`
}
⋮----
ScriptJS    string   `json:"-"` // Built-in runnable source for official sandbox-js starter plugins
⋮----
// ActiveSlotItem is returned to the React frontend to dynamically mount UI slots without recompiling.
type ActiveSlotItem struct {
	PluginID    string         `json:"plugin_id"`
	PluginName  string         `json:"plugin_name"`
	Slot        string         `json:"slot"`
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Badge       string         `json:"badge,omitempty"`
	Config      map[string]any `json:"config"`
}
⋮----
// Manager handles plugin lifecycle, permissions, marketplace, zip install, and runtime isolation.
type Manager struct {
	store      *db.Store
	bus        *hooks.Bus
	pluginsDir string
	logger     *slog.Logger
	safeMode   bool
	mu       sync.RWMutex
	runtimes map[string]*SandboxJSRuntime
}
⋮----
// NewManager constructs a Plugin Manager and boots active plugins (unless safeMode is true).
func NewManager(store *db.Store, bus *hooks.Bus, pluginsDir string, safeMode bool, logger *slog.Logger) *Manager
⋮----
func (m *Manager) bootActivePlugins(ctx context.Context)
⋮----
// Marketplace returns the curated open-source official & starter plugin catalog.
func (m *Manager) Marketplace(ctx context.Context) []MarketplaceItem
⋮----
// InstallFromMarketplace installs a curated starter plugin after user permission approval.
func (m *Manager) InstallFromMarketplace(ctx context.Context, pluginID string, approvedPermissions []string) (*PluginRecord, error)
⋮----
var found *MarketplaceItem
⋮----
// InstallFromZip extracts a .zip plugin archive safely (Zip-Slip protected) and registers it.
func (m *Manager) InstallFromZip(ctx context.Context, zipPath string, approvedPermissions []string) (*PluginRecord, error)
⋮----
// Locate plugin.json first to validate manifest before extracting.
var manifestRaw []byte
⋮----
func (m *Manager) registerInstalled(ctx context.Context, manifest *Manifest, approvedPermissions []string) (*PluginRecord, error)
⋮----
// Activate starts a plugin runtime and registers its hooks, filters, and UI slots.
func (m *Manager) Activate(ctx context.Context, id string) error
⋮----
// Deactivate unregisters all hooks/filters and stops the plugin cleanly.
func (m *Manager) Deactivate(ctx context.Context, id string) error
⋮----
// Uninstall removes the plugin completely (hooks, DB record, and disk folder — Zero-Trace).
func (m *Manager) Uninstall(ctx context.Context, id string) error
⋮----
// UpdateConfig persists new declarative settings and hot-updates running JS VM config.
func (m *Manager) UpdateConfig(ctx context.Context, id string, cfg map[string]any) error
⋮----
// List returns all installed plugins with runtime logs.
func (m *Manager) List(ctx context.Context) ([]PluginRecord, error)
⋮----
var r PluginRecord
var mJSON, pJSON, cJSON string
⋮----
// Get returns a single installed plugin record.
func (m *Manager) Get(ctx context.Context, id string) (*PluginRecord, error)
⋮----
// ActiveUISlots returns all UI slot declarations from currently active plugins.
func (m *Manager) ActiveUISlots(ctx context.Context) []ActiveSlotItem
⋮----
func (m *Manager) setError(ctx context.Context, id, msg string)
⋮----
func officialStarterCatalog() []MarketplaceItem
```

## File: web/src/components/AuthViews.tsx
```typescript
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound, Lock, Moon, ShieldCheck, Sun, UserPlus } from 'lucide-react';
import type { HealthInfo, User } from '../types';
import { PasswordInput } from './UI';
⋮----
interface AuthViewsProps {
  health: HealthInfo;
  theme: 'dark' | 'light';
  onToggleTheme: () => void;
  onToggleLang: () => void;
  onAuthenticated: (user: User) => void;
}
⋮----
// Setup state
⋮----
// Login state
⋮----
const submitSetup = async (e: React.FormEvent) =>
⋮----
const submitLogin = async (e: React.FormEvent) =>
⋮----
<h1 className="auth-title">
```

## File: web/src/components/EcosystemView.tsx
```typescript
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Bell,
  Boxes,
  CheckCircle2,
  Cloud,
  Copy,
  GitBranch,
  Layers,
  Pencil,
  Play,
  Plus,
  Power,
  RefreshCw,
  Rocket,
  Server,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Trash2,
  Upload,
  Wand2,
} from 'lucide-react';
import { api } from '../api';
import type { DomainItem, User } from '../types';
import { CloudflarePanel } from './CloudflarePanel';
import { FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';
⋮----
export type EcosystemPage = 'tunnels' | 'wordpress' | 'security' | 'nodes';
⋮----
interface TunnelItem {
  id: string;
  provider: 'cloudflare' | 'tailscale';
  name: string;
  public_hostname: string;
  local_target: string;
  status: 'running' | 'stopped';
  has_token: boolean;
  created_at: string;
}
⋮----
interface GitDeployItem {
  id: string;
  domain_id: string;
  domain_name: string;
  repo_url: string;
  branch: string;
  build_cmd: string;
  webhook_url: string;
  last_commit: string;
  last_status: string;
  last_log: string;
  last_deployed_at?: string;
}
⋮----
interface WordPressSite {
  id: string;
  domain_id: string;
  site_title: string;
  site_url: string;
  admin_user: string;
  admin_email: string;
  wp_version: string;
  db_name: string;
  is_staging: boolean;
  debug_mode: boolean;
  auto_update: boolean;
}
⋮----
interface MigrationJob {
  id: string;
  source_panel: 'cpanel' | 'plesk';
  archive_name: string;
  target_domain: string;
  status: string;
  files_count: number;
  dbs_count: number;
  dns_count: number;
  log_text: string;
  created_at: string;
}
⋮----
interface AdvisorCheck {
  id: string;
  title: string;
  description: string;
  severity: string;
  weight: number;
  passed: boolean;
  fixable: boolean;
  fixed_at?: string;
}
⋮----
interface AdvisorReport {
  score: number;
  grade: string;
  checks: AdvisorCheck[];
}
⋮----
interface AlertChannel {
  id: string;
  provider: string;
  name: string;
  target: string;
  events: string;
  enabled: boolean;
  last_sent?: string;
}
⋮----
interface RemoteNode {
  id: string;
  name: string;
  host: string;
  port: number;
  os_type: 'windows' | 'linux';
  arch: string;
  status: string;
  cpu_pct: number;
  mem_pct: number;
  disk_pct: number;
  domains_count: number;
  is_local: boolean;
  last_seen_at: string;
}
⋮----
interface ResourceLimitRec {
  user_id: string;
  username: string;
  engine: string;
  cpu_quota_pct: number;
  ram_limit_mb: number;
  io_weight: number;
  max_procs: number;
  enforced: boolean;
}
⋮----
interface Props {
  page: EcosystemPage;
  currentUser: User;
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
  onToast: (msg: string) => void;
}
⋮----
// 1. Tunnels & Git
⋮----
// 2. WordPress & Migration
⋮----
// 3. Security Advisor & Alerts
⋮----
// 4. Multi-Server Nodes & Resource Limits
⋮----
const copy = (text: string) =>
⋮----
// =========================================================================
// 1. TUNNELS & GIT AUTO-DEPLOY
// =========================================================================
⋮----
const createTunnel = async (e: React.FormEvent) =>
⋮----
const createGit = async (e: React.FormEvent) =>
⋮----
onClick=
⋮----
<button type="button" className="btn btn-primary" disabled=
⋮----
<button type="button" className="btn" onClick=
⋮----
title=
⋮----
await api(`/api/v1/tunnels/$
void loadData();
⋮----
onClick={async () =>
⋮----
await api(`/api/v1/git-deploys/$
onToast(t('eco.gitDeployed'));
⋮----
onToast(t('common.deletedOk'));
⋮----
{/* New Tunnel Modal */}
⋮----
{/* New Git Deploy Modal */}
⋮----
open=
⋮----
e.preventDefault();
⋮----
setEditTun(null);
onToast(t('common.updatedOk'));
⋮----
<button type="submit" form="edit-git-form" className="btn btn-primary">
⋮----
await api(`/api/v1/git-deploys/${editGit.id}`, {
                  method: 'PATCH',
                  body: JSON.stringify({ repo_url: editGit.repo_url, branch: editGit.branch, build_cmd: editGit.build_cmd }),
                });
setEditGit(null);
⋮----
<Modal open=
⋮----
// =========================================================================
// 2. WORDPRESS TOOLKIT & CPANEL/PLESK MIGRATION
// =========================================================================
⋮----
const installWP = async (e: React.FormEvent) =>
⋮----
<button type="button" className=
⋮----
onChange={async (next) =>
⋮----
await api(`/api/v1/wordpress/$
onToast(t('eco.wpCloned'));
⋮----
onToast(t('eco.wpPushed'));
⋮----
<input type="file" accept=".zip" hidden onChange=
⋮----
// =========================================================================
// 3. SECURITY ADVISOR & UPTIME ALERTS
// =========================================================================
⋮----
onToast(t('eco.secFixed'));
⋮----
await api(`/api/v1/alerts/channels/$
onToast(t('eco.alertTested'));
⋮----
<button type="submit" form="edit-alert-form" className="btn btn-primary">
⋮----
setEditAlert(null);
⋮----
// =========================================================================
// 4. MULTI-SERVER REMOTE AGENT & RESOURCE ISOLATION
// =========================================================================
⋮----
<button type="button" className={`tab-btn ${nodeTab === 'limits' ? 'active' : ''}`} onClick={() =>
⋮----
await api(`/api/v1/nodes/$
⋮----
await api(`/api/v1/nodes/${editNode.id}`, {
                method: 'PATCH',
                body: JSON.stringify({ name: editNode.name, host: editNode.host, port: editNode.port }),
              });
setEditNode(null);
⋮----
subtitle=
⋮----
<button type="submit" form="limit-form" className="btn btn-primary">
```

## File: web/src/components/RuntimesView.tsx
```typescript
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  CheckCircle2,
  Cpu,
  Download,
  RefreshCw,
  Sliders,
  Star,
  Trash2,
  ArrowUpCircle,
} from 'lucide-react';
import { api } from '../api';
import type { RuntimeVersion, User } from '../types';
import { FieldLabel, InfoTip, Modal, Select, ToggleSwitch } from './UI';
⋮----
interface Props {
  me: User;
  onToast: (msg: string) => void;
}
⋮----
// php.ini settings modal state
⋮----
const checkUpdates = async () =>
⋮----
const installOrUpdate = async (rt: RuntimeVersion) =>
⋮----
const setDefault = async (rt: RuntimeVersion) =>
⋮----
const uninstall = async (rt: RuntimeVersion) =>
⋮----
const toggleAutoUpdate = async (rt: RuntimeVersion, next: boolean) =>
⋮----
const openPhpModal = (rt: RuntimeVersion) =>
⋮----
const savePhpSettings = async () =>
⋮----
{/* KPI Strip */}
⋮----
{/* Catalog Table */}
⋮----
onClick={() =>
⋮----
{/* php.ini Configuration Modal */}
⋮----
<button type="button" className="btn" onClick=
⋮----
<FieldLabel label=
```

## File: web/src/router.ts
```typescript
export type AppPageId =
  | 'overview'
  | 'domains'
  | 'runtimes'
  | 'accounts'
  | 'packages'
  | 'automation'
  | 'plugins'
  | 'dns'
  | 'mail'
  | 'databases'
  | 'backups'
  | 'firewall'
  | 'tunnels'
  | 'wordpress'
  | 'security'
  | 'nodes';
⋮----
export interface ParsedRoute {
  page: AppPageId;
  sub?: string; // e.g. domain name on /domains/:name
  tab?: string; // e.g. ?tab=files
}
⋮----
sub?: string; // e.g. domain name on /domains/:name
tab?: string; // e.g. ?tab=files
⋮----
export function parseRoute(
  pathname: string = window.location.pathname,
  search: string = window.location.search,
): ParsedRoute
⋮----
export function buildPath(page: AppPageId, sub?: string, tab?: string): string
⋮----
export function pushRoute(page: AppPageId, sub?: string, tab?: string, replace = false): void
```

## File: internal/osadapter/windows.go
```go
//go:build windows
⋮----
package osadapter
⋮----
import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)
⋮----
// NativeAdapter implements OSAdapter for Windows using Windows SCM and Defender Firewall.
type NativeAdapter struct{}
⋮----
// NewNative returns the platform-native OSAdapter for Windows.
func NewNative() OSAdapter
⋮----
func (w *NativeAdapter) Mode() string
func (w *NativeAdapter) DefaultRootDir() string
⋮----
// IsElevated reports whether the current process has Windows Administrator privileges.
func (w *NativeAdapter) IsElevated() bool
⋮----
var sid *windows.SID
⋮----
func (w *NativeAdapter) InstallService(_ context.Context, spec ServiceSpec) error
⋮----
// If service already exists, remove it first for idempotent reinstall.
⋮----
func (w *NativeAdapter) UninstallService(_ context.Context, name string) error
⋮----
return nil // Already absent (idempotent zero-trace cleanup)
⋮----
// Wait briefly for Windows SCM to finalize removal from DELETE_PENDING state.
⋮----
func (w *NativeAdapter) ListServices(_ context.Context) ([]ServiceStatus, error)
⋮----
var out []ServiceStatus
⋮----
func (w *NativeAdapter) StartService(_ context.Context, name string) error
⋮----
func (w *NativeAdapter) StopService(_ context.Context, name string) error
⋮----
func (w *NativeAdapter) RestartService(ctx context.Context, name string) error
⋮----
func (w *NativeAdapter) AddFirewallRule(ctx context.Context, rule FirewallRule) error
⋮----
// Remove existing rule with same name to keep idempotent.
⋮----
func (w *NativeAdapter) RemoveFirewallRule(ctx context.Context, name string) error
⋮----
_ = cmd.Run() // Idempotent: ignore if already absent
⋮----
func (w *NativeAdapter) ListFirewallRules(ctx context.Context) ([]FirewallRule, error)
⋮----
var rules []FirewallRule
⋮----
func (w *NativeAdapter) UnbanIP(ctx context.Context, ip string) error
⋮----
func (w *NativeAdapter) EnsureUser(ctx context.Context, username string) error
⋮----
// Checks if local user already exists; Windows Home/Pro safe approach via net user.
⋮----
func (w *NativeAdapter) RemoveUser(ctx context.Context, username string) error
⋮----
// ApplyResourceLimit enforces CPU & Memory caps via Windows Job Objects (plan.md §10).
func (w *NativeAdapter) ApplyResourceLimit(_ context.Context, spec ResourceLimitSpec) (string, error)
⋮----
func (w *NativeAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error)
⋮----
// DiagnosePortConflict detects Windows HTTP.sys (PID 4) or active process conflicts (plan.md §11.5 #4).
func (w *NativeAdapter) DiagnosePortConflict(ctx context.Context, port int) string
⋮----
func inferCategory(serviceName string) string
```

## File: web/src/components/PluginsView.tsx
```typescript
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CheckCircle2, Download, Power, Puzzle, Settings, ShieldAlert, Trash2, Upload } from 'lucide-react';
import type { MarketplaceItem, PluginRecord, User } from '../types';
import { InfoTip, Modal } from './UI';
⋮----
interface PluginsViewProps {
  currentUser: User;
  onSlotsChanged: () => void;
  onToast: (msg: string) => void;
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
}
⋮----
const switchTab = (next: 'installed' | 'marketplace') =>
⋮----
const confirmInstall = async (autoActive: boolean) =>
⋮----
const toggleActive = async (p: PluginRecord) =>
⋮----
const uninstallPlugin = async (p: PluginRecord) =>
⋮----
const handleZipUpload = async (e: React.ChangeEvent<HTMLInputElement>) =>
⋮----
const saveConfig = async (e: React.FormEvent) =>
⋮----
<button type="button" className=
⋮----
setSettingsPlugin(p);
setDraftConfig(p.config ||
⋮----
onClick=
⋮----
{/* Permission Approval Modal */}
⋮----
<button type="button" className="btn" onClick=
⋮----
<button type="button" className="btn btn-primary" disabled={!!busyId} onClick={() =>
⋮----
{/* Declarative Schema Settings Modal */}
⋮----
onChange=
```

## File: web/src/components/UI.tsx
```typescript
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type InputHTMLAttributes,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import { AlertTriangle, Check, ChevronDown, Eye, EyeOff, Search, X } from 'lucide-react';
⋮----
export interface ModalProps {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  subtitle?: ReactNode;
  icon?: ReactNode;
  size?: 'sm' | 'md' | 'lg' | 'xl';
  footer?: ReactNode;
  children: ReactNode;
}
⋮----
const onKey = (e: KeyboardEvent) =>
⋮----
onMouseDown=
⋮----
const show = () =>
⋮----
const hide = () =>
⋮----
const onScroll = () =>
⋮----
e.preventDefault();
e.stopPropagation();
if (pos) hide();
else show();
⋮----
onClick=
⋮----
const openMenu = () =>
⋮----
const onDown = (e: MouseEvent) =>
const onResizeOrScroll = (e: Event) =>
⋮----
const commitOption = (opt: SelectOption) =>
⋮----
const handleMenuKeyDown = (e: React.KeyboardEvent) =>
⋮----
setQuery('');
searchRef.current?.focus();
⋮----
onMouseEnter={() => setActiveIdx(idx)}
⋮----
onClick={() =>
⋮----
```

## File: web/src/types.ts
```typescript
export interface HealthInfo {
  status: string;
  product: string;
  version: string;
  mode: string;
  dev: boolean;
  sandbox: boolean;
  needs_setup: boolean;
  os: string;
  arch: string;
  db_status: string;
  vault_status: string;
  uptime_seconds: number;
  zero_telemetry: boolean;
}
⋮----
export interface Branding {
  brand_name?: string;
  accent_color?: string;
  ns1?: string;
  ns2?: string;
}
⋮----
export interface QuotaUse {
  used_disk_mb: number;
  disk_mb: number;
  used_bandwidth_mb: number;
  bandwidth_mb: number;
  used_inodes: number;
  max_inodes: number;
  used_domains: number;
  max_domains: number;
  used_databases: number;
  max_databases: number;
  used_mailboxes: number;
  max_mailboxes: number;
  quota_policy: 'soft' | 'hard';
  warning_level: 'ok' | 'warn80' | 'warn95' | 'exceeded';
}
⋮----
export interface User {
  id: string;
  username: string;
  email: string;
  role: 'admin' | 'reseller' | 'customer';
  parent_id?: string;
  status: 'active' | 'suspended';
  totp_enabled: boolean;
  locale: string;
  branding: Branding;
  package_id?: string;
  package_name?: string;
  quota?: QuotaUse;
  created_at: string;
}
⋮----
export interface HostingPackage {
  id: string;
  owner_id: string;
  name: string;
  disk_mb: number;
  bandwidth_mb: number;
  max_inodes: number;
  quota_policy: 'soft' | 'hard';
  max_domains: number;
  max_subdomains: number;
  max_databases: number;
  max_mailboxes: number;
  hourly_mail_limit: number;
  max_ftp_accounts: number;
  max_cron_jobs: number;
  cpu_limit_pct: number;
  ram_limit_mb: number;
  allowed_runtimes: string[];
  created_at: string;
}
⋮----
export interface APIKeyItem {
  id: string;
  name: string;
  key_prefix: string;
  scopes: string[];
  last_used_at?: string;
  created_at: string;
}
⋮----
export interface WebhookItem {
  id: string;
  name: string;
  url: string;
  events: string[];
  enabled: boolean;
  last_status: number;
  created_at: string;
}
⋮----
export interface TemplateItem {
  id: string;
  event_key: string;
  locale: string;
  subject: string;
  body: string;
  updated_at: string;
}
⋮----
export interface SystemMetrics {
  hostname: string;
  local_ip: string;
  os: string;
  platform: string;
  arch: string;
  uptime_seconds: number;
  cpu_percent: number;
  cpu_cores: number;
  mem_used_bytes: number;
  mem_total_bytes: number;
  mem_percent: number;
  disk_used_bytes: number;
  disk_total_bytes: number;
  disk_percent: number;
  net_bytes_recv: number;
  net_bytes_sent: number;
  panel_ram_mb: number;
  goroutines: number;
}
⋮----
export interface TelemetrySample {
  timestamp: string;
  cpu_percent: number;
  mem_percent: number;
  disk_percent: number;
  net_rx_kbps: number;
  net_tx_kbps: number;
  panel_ram_mb: number;
}
⋮----
export interface ServiceStatus {
  name: string;
  display_name: string;
  category: string;
  status: string;
  port?: number;
  managed: boolean;
  simulated: boolean;
}
⋮----
export interface OverviewData {
  security_score: number;
  security_checks: Array<{ id: string; label_key: string; ok: boolean; detail: string }>;
  services_running: number;
  services_total: number;
  hosting_summary: {
    simulated: boolean;
    domains: number;
    ssl_active: number;
    resellers: number;
    customers: number;
    mailboxes: number;
    databases: number;
    plugins_active: number;
  };
}
⋮----
export interface AuditItem {
  id: number;
  actor: string;
  impersonated_by?: string;
  action: string;
  target: string;
  ip_address: string;
  created_at: string;
}
⋮----
export interface LogLine {
  ts: string;
  level: string;
  msg: string;
}
⋮----
export interface DomainItem {
  id: string;
  user_id: string;
  node_id: string;
  name: string;
  type: 'primary' | 'addon' | 'subdomain' | 'alias' | 'redirect';
  document_root: string;
  runtime_type: 'static' | 'php' | 'node' | 'python' | 'proxy';
  runtime_version: string;
  proxy_target?: string;
  php_extensions: string[];
  ssl_enabled: boolean;
  force_https: boolean;
  maintenance_mode: boolean;
  ip_address: string;
  status: string;
  created_at: string;
}
⋮----
export interface FileEntry {
  name: string;
  path: string;
  is_dir: boolean;
  size: number;
  mode: string;
  mod_time: string;
}
⋮----
export interface SSHKeyItem {
  id: string;
  domain_id?: string;
  name: string;
  key_type: 'user' | 'deploy';
  public_key: string;
  fingerprint: string;
  created_at: string;
}
⋮----
export interface PluginSettingField {
  key: string;
  label: string;
  type: 'text' | 'password' | 'number' | 'boolean' | 'select';
  default?: unknown;
  placeholder?: string;
  options?: string[];
}
⋮----
export interface PluginManifest {
  id: string;
  name: string;
  version: string;
  author: string;
  license?: string;
  description?: string;
  runtime: 'sandbox-js' | 'process-rpc';
  entry: string;
  permissions: string[];
  ui_slots?: Array<{ slot: string; id: string; title: string; description?: string; badge?: string }>;
  settings_schema?: PluginSettingField[];
}
⋮----
export interface PluginRecord {
  id: string;
  name: string;
  version: string;
  author: string;
  runtime: 'sandbox-js' | 'process-rpc';
  status: 'installed' | 'active' | 'disabled' | 'error';
  manifest: PluginManifest;
  granted_permissions: string[];
  config: Record<string, unknown>;
  last_error?: string;
  logs?: string[];
  installed_at: string;
}
⋮----
export interface MarketplaceItem {
  manifest: PluginManifest;
  official: boolean;
  category: string;
  installed: boolean;
}
⋮----
export interface ActiveSlotItem {
  plugin_id: string;
  plugin_name: string;
  slot: string;
  id: string;
  title: string;
  description?: string;
  badge?: string;
  config: Record<string, unknown>;
}
⋮----
export interface RuntimeVersion {
  id: string;
  engine: 'php' | 'node' | 'python';
  channel: string;
  installed_version: string;
  latest_version: string;
  status: 'installed' | 'available' | 'update_available';
  is_default: boolean;
  auto_update: boolean;
  eol_date: string;
  install_path: string;
  memory_limit: string;
  upload_max_filesize: string;
  max_execution_time: number;
  domains_using: number;
}
```

## File: cmd/tulpar/main.go
```go
package main
⋮----
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"github.com/spf13/cobra"
	"github.com/tulparos/tulparos/internal/api"
	"github.com/tulparos/tulparos/internal/config"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/installer"
	"github.com/tulparos/tulparos/internal/metrics"
	"github.com/tulparos/tulparos/internal/osadapter"
	"github.com/tulparos/tulparos/internal/secrets"
	"github.com/tulparos/tulparos/internal/version"
	"github.com/tulparos/tulparos/web"
)
⋮----
func main()
⋮----
func newVersionCmd() *cobra.Command
⋮----
func runServer(ctx context.Context, cfg config.Config, safeMode bool) error
⋮----
var adapter osadapter.OSAdapter
⋮----
func newServeCmd() *cobra.Command
⋮----
func newSafeModeCmd() *cobra.Command
⋮----
func newInstallCmd() *cobra.Command
⋮----
var (
		rootDir     string
		port        int
		sandbox     bool
		noService   bool
		noFirewall  bool
	)
⋮----
func newUninstallCmd() *cobra.Command
⋮----
var (
		rootDir   string
		yes       bool
		keepData  bool
		backupDir string
		sandbox   bool
	)
⋮----
func newStatusCmd() *cobra.Command
⋮----
var rootDir string
⋮----
func newUpdateCmd() *cobra.Command
⋮----
var (
		rootDir   string
		binary    string
		sha256Hex string
		healthURL string
	)
⋮----
func newAuthCmd() *cobra.Command
⋮----
var dataDir string
⋮----
func newFirewallCmd() *cobra.Command
⋮----
func newDoctorCmd() *cobra.Command
⋮----
var asJSON bool
```

## File: web/src/components/AccountsView.tsx
```typescript
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Eye, LogIn, PauseCircle, Pencil, PlayCircle, Plus, Search, Trash2, UserPlus, X } from 'lucide-react';
import type { HostingPackage, User } from '../types';
import { ConfirmModal, FieldLabel, InfoTip, Modal, PasswordInput, Select } from './UI';
⋮----
interface AccountsViewProps {
  currentUser: User;
  users: User[];
  packages: HostingPackage[];
  onRefresh: () => void;
  onImpersonate: (id: string) => void;
  onToast: (msg: string) => void;
}
⋮----
// Create form
⋮----
const handleCreate = async (e: React.FormEvent) =>
⋮----
const toggleSuspend = async (u: User) =>
⋮----
const openEditUser = (u: User) =>
⋮----
const handleUpdateUser = async (e: React.FormEvent) =>
⋮----
const handleDeleteUser = async () =>
⋮----
setPackageId(packages[0]?.id || '');
setCreateOpen(true);
⋮----
<button type="button" className="btn" onClick=
⋮----
{/* Provisioning Modal (Unified Centered Dialog) */}
⋮----
<FieldLabel label=
⋮----
<PasswordInput minLength=
⋮----
{/* Edit Account Modal */}
⋮----
open=
⋮----
onCancel=
⋮----
{/* User Detail Slide-Over Drawer */}
```

## File: web/src/components/AutomationView.tsx
```typescript
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Copy, ExternalLink, KeyRound, Pencil, Plus, ShieldCheck, Trash2, Webhook as WebhookIcon } from 'lucide-react';
import type { APIKeyItem, Branding, TemplateItem, User, WebhookItem } from '../types';
import { FieldLabel, InfoTip, Modal, ToggleSwitch } from './UI';
⋮----
interface AutomationViewProps {
  currentUser: User;
  onRefreshMe: () => void;
  onToast: (msg: string) => void;
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
}
⋮----
const switchTab = (next: 'apikeys' | 'webhooks' | '2fa' | 'templates' | 'branding') =>
⋮----
const createKey = async (e: React.FormEvent) =>
⋮----
const deleteKey = async (id: string) =>
⋮----
const createWebhook = async (e: React.FormEvent) =>
⋮----
const deleteWebhook = async (id: string) =>
⋮----
const saveWebhookEdit = async (e: React.FormEvent) =>
⋮----
const start2FA = async () =>
⋮----
const confirm2FA = async (e: React.FormEvent) =>
⋮----
const disable2FA = async () =>
⋮----
const saveBranding = async (e: React.FormEvent) =>
⋮----
const saveTemplate = async (e: React.FormEvent) =>
⋮----
const copySecret = (val: string) =>
⋮----
<button type="button" className="btn" onClick=
⋮----
<button type="button" className="btn btn-icon btn-danger-ghost" onClick=
⋮----
open=
```

## File: web/src/components/PackagesView.tsx
```typescript
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Package, Pencil, Plus, Trash2 } from 'lucide-react';
import type { HostingPackage, User } from '../types';
import { ConfirmModal, FieldLabel, InfoTip, Modal, Select } from './UI';
⋮----
interface PackagesViewProps {
  currentUser: User;
  packages: HostingPackage[];
  onRefresh: () => void;
  onToast: (msg: string) => void;
}
⋮----
const openCreate = () =>
⋮----
const openEdit = (p: HostingPackage) =>
⋮----
const handleSubmit = async (e: React.FormEvent) =>
⋮----
const handleDelete = async () =>
⋮----
const canManage = (p: HostingPackage) =>
⋮----
<button type="button" className="btn" onClick=
⋮----
{/* Unified Modal for Creating & Editing Package */}
⋮----
<FieldLabel label=
⋮----
open=
⋮----
onCancel=
```

## File: web/src/components/DomainsView.tsx
```typescript
import { lazy, Suspense, useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  ArrowLeft,
  Check,
  Code2,
  Copy,
  FilePlus,
  FileText,
  Folder,
  FolderPlus,
  Globe,
  KeyRound,
  Lock,
  Plus,
  Save,
  Trash2,
  Wrench,
} from 'lucide-react';
import type { ActiveSlotItem, DomainItem, FileEntry, RuntimeVersion, SSHKeyItem } from '../types';
import { PluginSlotList } from './PluginSlot';
import { ConfirmModal, FieldLabel, InfoTip, Modal, Select, ToggleSwitch, type SelectOption } from './UI';
⋮----
interface DomainsViewProps {
  uiSlots: ActiveSlotItem[];
  onToast: (msg: string) => void;
  onOpenRuntimes?: () => void;
  routeSub?: string;
  routeTab?: string;
  onRouteChange?: (sub?: string, tab?: string) => void;
}
⋮----
// Create form
⋮----
// Hub state
⋮----
const installedForEngine = (engine: string) =>
⋮----
const versionOptionsFor = (engine: string, currentVal?: string): SelectOption[] =>
⋮----
const handleEngineChange = (eng: DomainItem['runtime_type']) =>
⋮----
// eslint-disable-next-line react-hooks/exhaustive-deps
⋮----
// Sync selected domain & tab with browser URL (supports Back/Forward & F5 reload)
⋮----
const openDomain = (d: DomainItem, tab: 'web' | 'files' | 'ssh' | 'plugins' = 'web') =>
⋮----
const closeDomain = () =>
⋮----
const changeHubTab = (tab: 'web' | 'files' | 'ssh' | 'plugins') =>
⋮----
const handleCreate = async (e?: React.FormEvent) =>
⋮----
const patchDomain = async (patch: Partial<DomainItem>) =>
⋮----
const deleteDomain = async (d: DomainItem) =>
⋮----
const deleteSSHKey = async (id: string) =>
⋮----
const openEditor = async (entry: FileEntry) =>
⋮----
const saveEditor = async () =>
⋮----
const createNewFile = async () =>
⋮----
const createNewFolder = async () =>
⋮----
const zipEntry = async (entry: FileEntry) =>
⋮----
const deleteEntry = async (entry: FileEntry) =>
⋮----
const generateDeployKey = async () =>
⋮----
const copyVal = (key: string, val: string) =>
⋮----
// --- DOMAIN HUB VIEW (design-system.md §6.2) ---
⋮----
<button type="button" className=
⋮----
<FieldLabel label=
⋮----
options={versionOptionsFor(selected.runtime_type, selected.runtime_version)}
                    placeholder=
⋮----
onChange=
⋮----
onClick=
⋮----
<button type="button" className="btn btn-icon btn-danger-ghost" onClick=
⋮----
{/* Code Editor Modal */}
⋮----
<button type="button" className="btn" onClick=
⋮----
open=
⋮----
onCancel=
⋮----
// --- DOMAINS LIST VIEW ---
⋮----
<tr key=
⋮----
title=
⋮----
⋮----
setCreateOpen(false);
onOpenRuntimes();
```

## File: web/src/components/HostingModulesView.tsx
```typescript
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  CheckCircle2,
  Clock,
  Cloud,
  Code2,
  Database,
  Mail,
  Network,
  Pencil,
  Play,
  Plus,
  Shield,
  ShieldAlert,
  Trash2,
  Wand2,
} from 'lucide-react';
import type { DomainItem, User } from '../types';
import { FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';
⋮----
export type HostingModulePage = 'dns' | 'mail' | 'databases' | 'backups' | 'firewall';
⋮----
interface DNSRecord {
  id: string;
  record_type: string;
  name: string;
  value: string;
  ttl: number;
  priority: number;
}
⋮----
interface Mailbox {
  id: string;
  address: string;
  quota_mb: number;
  used_mb: number;
  forward_to: string;
  hourly_limit: number;
  status: string;
}
⋮----
interface MailHealth {
  mx_ok: boolean;
  spf_ok: boolean;
  dkim_ok: boolean;
  dmarc_ok: boolean;
  port25_listening: boolean;
  smtp_relay_active: boolean;
  queue_pending: number;
  rbl_status: string;
}
⋮----
interface HostedDB {
  id: string;
  engine: string;
  db_name: string;
  db_user: string;
  remote_access: boolean;
  size_mb: number;
}
⋮----
interface SFTPAcc {
  id: string;
  username: string;
  home_dir: string;
  quota_mb: number;
  read_only: boolean;
}
⋮----
interface BackupRec {
  id: string;
  domain_name: string;
  engine: string;
  target: string;
  scope: string;
  size_mb: number;
  snapshot_id: string;
  created_at: string;
}
⋮----
interface FWRule {
  name: string;
  port: number;
  protocol: string;
  action: string;
  enabled: boolean;
}
⋮----
interface CronRec {
  id: string;
  name: string;
  schedule: string;
  command: string;
  last_run_at?: string;
  last_exit_code: number;
  last_duration_ms: number;
  last_output: string;
}
⋮----
interface Props {
  page: HostingModulePage;
  currentUser: User;
  onToast: (msg: string) => void;
  onGoDomains: () => void;
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
}
⋮----
// DNS
⋮----
// Mail
⋮----
// Databases
⋮----
// Backups & SFTP
⋮----
// Firewall & Cron
⋮----
// --- DNS VIEW ---
⋮----
options=
⋮----
onClick=
⋮----
{/* DDNS Watcher Bar (plan.md §11.3) */}
⋮----
checked=
⋮----
await fetch('/api/v1/dns/ddns', {
                    method: 'PUT',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ enabled: next, provider: ddns?.provider || 'local', interval_sec: 300 }),
                  });
onToast(t('common.updatedOk'));
void loadModuleData();
⋮----
<button type="button" className="btn" onClick=
⋮----
<button type="button" className="btn btn-icon btn-danger-ghost" onClick=
⋮----
e.preventDefault();
const res = await fetch(`/api/v1/dns/${editDns.id}`, {
                  method: 'PATCH',
                  headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify(editDns),
                });
if (res.ok)
⋮----
open=
⋮----
⋮----
// --- MAIL VIEW ---
⋮----
const createMb = async (e: React.FormEvent) =>
⋮----
<button type="button" className=
⋮----
await fetch('/api/v1/mail/queue', {
                      method: 'POST',
                      headers: { 'Content-Type': 'application/json' },
                      body: JSON.stringify({
                        domain_id: domainId,
                        sender: `noreply@${activeDom?.name || 'example.com'}`,
                        recipient: 'test@example.com',
                        subject: 'TulparOS SMTP Queue Health Check',
                      }),
                    });
⋮----
await fetch(`/api/v1/mail/queue/$
⋮----
onClick={async () =>
⋮----
<PasswordInput minLength=
⋮----
// --- DATABASES VIEW ---
⋮----
// --- BACKUPS (RESTIC) & SFTPGO VIEW ---
⋮----
setBkTab('backups');
onTabChange?.(undefined);
⋮----
// --- FIREWALL & CRON VIEW ---
⋮----
setFwTab('firewall');
⋮----
onClick={() =>
```

## File: web/src/styles/tokens.css
```css
:root,
⋮----
[data-theme='light'] {
⋮----
/* Global Theme-Aware Custom Scrollbars */
*::-webkit-scrollbar {
⋮----
*::-webkit-scrollbar-track {
⋮----
*::-webkit-scrollbar-thumb {
⋮----
*::-webkit-scrollbar-thumb:hover {
⋮----
*::-webkit-scrollbar-thumb:active {
⋮----
*::-webkit-scrollbar-button {
⋮----
*::-webkit-scrollbar-corner {
⋮----
@supports not selector(::-webkit-scrollbar) {
⋮----
* {
⋮----
*,
⋮----
html,
⋮----
.mono {
⋮----
.tabular {
⋮----
/* Layout Shell */
.app-shell {
⋮----
.sidebar {
⋮----
.brand-row {
⋮----
.brand-logo-wrap {
⋮----
[data-theme='light'] .brand-logo-wrap {
⋮----
.brand-logo-img {
⋮----
.node-pill {
⋮----
.nav-section {
⋮----
.nav-label {
⋮----
.nav-item {
⋮----
.nav-item:hover:not(:disabled) {
⋮----
.nav-item:disabled {
⋮----
.nav-item.active {
⋮----
.nav-item-left {
⋮----
.sidebar-footer {
⋮----
.sidebar-mini-meter {
⋮----
.sidebar-controls {
⋮----
/* Main Column */
.main-col {
⋮----
.sandbox-banner {
⋮----
.topbar {
⋮----
.topbar-left {
⋮----
.topbar-center {
⋮----
.breadcrumb {
⋮----
.breadcrumb strong {
⋮----
.cmd-trigger {
⋮----
.cmd-trigger:hover {
⋮----
.cmd-trigger:focus-visible {
⋮----
.cmd-trigger-left {
⋮----
.cmd-trigger-text {
⋮----
.cmd-kbd-group {
⋮----
.kbd {
⋮----
.topbar-actions {
⋮----
.topbar-divider {
⋮----
.user-pill-btn {
⋮----
.user-pill-btn:hover {
⋮----
.user-avatar {
⋮----
.user-meta {
⋮----
.user-role-tag {
⋮----
.dropdown-menu {
⋮----
.content-scroll {
⋮----
/* Server Command Strip */
.hero-strip {
⋮----
.hero-top {
⋮----
.hero-identity {
⋮----
.hero-host {
⋮----
.hero-meta-row {
⋮----
.copy-chip {
⋮----
.copy-chip:hover {
⋮----
.health-strip {
⋮----
.svc-pill {
⋮----
.svc-pill:hover {
⋮----
/* Reusable Controls */
.btn {
⋮----
.btn:hover:not(:disabled) {
⋮----
.btn:disabled {
⋮----
.btn-primary {
⋮----
.btn-primary:hover:not(:disabled) {
⋮----
.btn-icon {
⋮----
.card {
⋮----
/* KPI Grid with Sparklines */
.kpi-grid {
⋮----
.kpi-card {
⋮----
.kpi-header {
⋮----
.kpi-value-row {
⋮----
.kpi-value {
⋮----
.kpi-sub {
⋮----
.sparkline-svg {
⋮----
/* Command Center 2-Column Grids */
.grid-hero {
⋮----
.grid-ops {
⋮----
/* Segmented Tabs */
.tabs {
⋮----
.tab-btn {
⋮----
.tab-btn:hover {
⋮----
.tab-btn.active {
⋮----
/* Live Telemetry Chart */
.chart-container {
⋮----
.telemetry-svg {
⋮----
.chart-tooltip {
⋮----
.chart-tooltip-row {
⋮----
.chart-stats-bar {
⋮----
.legend-row {
⋮----
.legend-item {
⋮----
/* Security Advisor + Hosting Summary */
.security-top {
⋮----
.gauge-wrap {
⋮----
.gauge-center {
⋮----
.gauge-score {
⋮----
.gauge-label {
⋮----
.check-list {
⋮----
.check-row {
⋮----
.hosting-grid {
⋮----
.hosting-stat {
⋮----
.hosting-stat-val {
⋮----
.hosting-stat-lbl {
⋮----
/* Status Dots with Subtle Live Pulse */
.dot {
⋮----
.dot-ok {
⋮----
.dot-pulse {
⋮----
@keyframes pulse-ok {
⋮----
.dot-stopped {
⋮----
.dot-warn {
⋮----
/* Tables */
.section-head {
⋮----
.section-title {
⋮----
.table-wrap {
⋮----
.table {
⋮----
.table th {
⋮----
.table td {
⋮----
.table tr:last-child td {
⋮----
.table tbody tr:hover {
⋮----
/* Audit Feed */
.audit-list {
⋮----
.audit-row {
⋮----
.audit-row:last-child {
⋮----
.badge {
⋮----
.badge-ok {
⋮----
.badge-spark {
⋮----
.badge-accent {
⋮----
/* Log Stream Box */
.log-box {
⋮----
/* Bottom Docked Console */
.console-dock {
⋮----
.console-head {
⋮----
.console-body {
⋮----
.console-input-row {
⋮----
.console-input {
⋮----
/* Slide-Over Drawer & Modal */
.backdrop {
⋮----
.drawer {
⋮----
.modal-backdrop {
⋮----
.cmd-modal {
⋮----
.cmd-input {
⋮----
.cmd-list {
⋮----
.toast {
⋮----
/* Faz 2 Auth, Forms, Impersonation & Quota Helpers */
.auth-shell {
⋮----
.auth-topbar {
⋮----
.auth-card {
⋮----
.auth-title {
⋮----
.auth-sub {
⋮----
.auth-error {
⋮----
.auth-foot {
⋮----
.form-stack {
⋮----
.field {
⋮----
/* Global Modern Form Controls (Inputs, Textareas, Checkboxes, Searchable Selects) */
.input {
⋮----
.input.input-sm {
⋮----
textarea.input {
⋮----
.input::placeholder {
⋮----
.input:hover:not(:disabled):not(:focus) {
⋮----
.input:focus {
⋮----
.input:disabled {
⋮----
/* Wrapper for inputs with prefix icon or suffix action (e.g. password toggle) */
.t-input-wrap {
⋮----
.t-input-wrap .t-input-prefix {
⋮----
.t-input-wrap.has-prefix .input {
⋮----
.t-input-wrap.has-suffix .input {
⋮----
.t-input-suffix {
⋮----
.t-input-suffix:hover {
⋮----
/* Custom Checkbox */
.check-box {
⋮----
.check-box input[type='checkbox'] {
⋮----
.check-box input[type='checkbox']:hover {
⋮----
.check-box input[type='checkbox']:focus-visible {
⋮----
.check-box input[type='checkbox']:checked {
⋮----
.check-box input[type='checkbox']:checked::after {
⋮----
.bar-track {
⋮----
.bar-fill {
⋮----
.kv-row {
⋮----
.secret-banner {
⋮----
.impersonate-banner {
⋮----
/* Mobile & Tablet Responsive */
.mobile-menu-btn,
⋮----
@media (max-width: 1180px) {
⋮----
.grid-hero,
⋮----
@media (max-width: 960px) {
⋮----
.app-shell {
⋮----
.mobile-menu-btn,
⋮----
.sidebar-backdrop {
⋮----
.sidebar {
⋮----
.sidebar.open {
⋮----
.topbar {
⋮----
.sandbox-banner {
⋮----
.content-scroll {
⋮----
.kpi-grid {
⋮----
.topbar-center {
⋮----
.cmd-trigger {
⋮----
.cmd-trigger-text,
⋮----
.user-pill-btn {
⋮----
@media (max-width: 560px) {
⋮----
.kpi-grid {
⋮----
.security-top {
⋮----
.hosting-grid {
⋮----
.breadcrumb-root {
⋮----
/* =========================================================================
   General-Purpose Modal, Minimalist InfoTip (?) & Toggle Switch
   ========================================================================= */
⋮----
.t-modal-backdrop {
⋮----
@keyframes tModalFade {
⋮----
@keyframes tModalPop {
⋮----
.t-modal {
⋮----
.t-modal-sm { max-width: 440px; }
.t-modal-md { max-width: 560px; }
.t-modal-lg { max-width: 720px; }
.t-modal-xl { max-width: 920px; }
⋮----
.t-modal-head {
⋮----
.t-modal-head-left {
⋮----
.t-modal-icon {
⋮----
.t-modal-title {
⋮----
.t-modal-sub {
⋮----
.t-modal-close {
⋮----
.t-modal-body {
⋮----
.t-modal-foot {
⋮----
.form-grid-2 {
⋮----
@media (max-width: 560px) {
⋮----
.form-grid-2 {
.t-modal-backdrop {
.t-modal-head,
⋮----
.field-label-row {
⋮----
.field-hint {
⋮----
.link-btn {
⋮----
.link-btn:hover {
⋮----
/* Minimalist ? InfoTip */
.t-tip-trigger {
⋮----
.t-tip-trigger:hover,
⋮----
.t-tip-popover {
⋮----
.t-tip-popover.above {
⋮----
.t-tip-popover.below {
⋮----
.t-tip-title {
⋮----
.t-tip-text {
⋮----
/* Crisp Inline Switch */
.t-switch {
⋮----
.t-switch.on {
⋮----
.t-switch:disabled {
⋮----
.t-switch-thumb {
⋮----
.t-switch.on .t-switch-thumb {
⋮----
/* Runtime summary bar */
.rt-kpi-strip {
⋮----
@media (max-width: 900px) {
⋮----
.rt-kpi-strip {
⋮----
.rt-kpi-box {
⋮----
.rt-kpi-label {
⋮----
.rt-kpi-val {
⋮----
@keyframes tSpin {
⋮----
.spin {
⋮----
/* =========================================================================
   Global Searchable Select (Combobox)
   ========================================================================= */
⋮----
.t-select-trigger {
⋮----
.t-select-trigger.sm {
⋮----
.t-select-trigger:hover:not(:disabled) {
⋮----
.t-select-trigger:focus-visible,
⋮----
.t-select-trigger:disabled {
⋮----
.t-select-val {
⋮----
.t-select-label {
⋮----
.t-select-placeholder {
⋮----
.t-select-pill {
⋮----
.t-select-chevron {
⋮----
.t-select-trigger.open .t-select-chevron {
⋮----
.t-select-menu {
⋮----
@keyframes tSelectIn {
⋮----
.t-select-search-wrap {
⋮----
.t-select-search {
⋮----
.t-select-search::placeholder {
⋮----
.t-select-clear {
⋮----
.t-select-clear:hover {
⋮----
.t-select-list {
⋮----
.t-select-list::-webkit-scrollbar {
⋮----
.t-select-list::-webkit-scrollbar-thumb {
⋮----
.t-select-opt {
⋮----
.t-select-opt:hover,
⋮----
.t-select-opt.selected {
⋮----
.t-select-opt:disabled {
⋮----
.t-select-opt-main {
⋮----
.t-select-opt-label {
⋮----
.t-select-opt-desc {
⋮----
.t-select-opt-right {
⋮----
.t-select-empty {
⋮----
.btn-danger {
⋮----
.btn-danger:hover:not(:disabled) {
⋮----
.btn-danger-ghost:hover:not(:disabled) {
```

## File: internal/api/server.go
```go
package api
⋮----
import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/tulparos/tulparos/internal/auth"
	"github.com/tulparos/tulparos/internal/config"
	"github.com/tulparos/tulparos/internal/core"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/hooks"
	"github.com/tulparos/tulparos/internal/metrics"
	"github.com/tulparos/tulparos/internal/modules"
	"github.com/tulparos/tulparos/internal/osadapter"
	"github.com/tulparos/tulparos/internal/plugin"
	"github.com/tulparos/tulparos/internal/secrets"
	"github.com/tulparos/tulparos/internal/version"
	"github.com/tulparos/tulparos/internal/webstack"
)
⋮----
// Server wires HTTP API routes, Auth/RBAC middleware, HookBus, PluginManager, and embedded SPA assets.
type Server struct {
	cfg       config.Config
	store     *db.Store
	vault     *secrets.Vault
	adapter   osadapter.OSAdapter
	collector *metrics.Collector
	coreSvc    *core.Service
	hostingSvc *modules.HostingService
	hookBus    *hooks.Bus
	pluginMgr *plugin.Manager
	webDriver webstack.WebDriver
	bfGuard   *auth.BruteForceGuard
	uiFS      fs.FS
	logger    *slog.Logger
	startedAt time.Time
	router    chi.Router
}
⋮----
// NewServer builds the TulparOS HTTP server router.
func NewServer(
	cfg config.Config,
	store *db.Store,
	vault *secrets.Vault,
	adapter osadapter.OSAdapter,
	collector *metrics.Collector,
	uiFS fs.FS,
	logger *slog.Logger,
) *Server
⋮----
func (s *Server) seedInitialAudit()
⋮----
var count int
⋮----
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) buildRouter() chi.Router
⋮----
// Public endpoints
⋮----
// Authenticated endpoints (Session Cookie, Bearer token, or X-API-Key)
⋮----
// Faz 3: Domains, Web/Caddy, Smart File Manager, SSH/Deploy Keys
⋮----
// Faz 3: WordPress-style Plugins & Marketplace
⋮----
// Faz 4: First-Party Hosting Modules (DNS, Mail, DB, SFTP, Restic Backups, Firewall, Cron)
⋮----
// Runtime & PHP Version Manager
⋮----
// Faz 5: Ecosystem (Tunnels, WordPress Toolkit, Git Auto-Deploy, Migration, Security Advisor, Alerts, Multi-Server Nodes, Resource Isolation)
⋮----
// Unified Cloudflare Integration (Zones, DNS Push/Pull, 1-Click Tunnels)
⋮----
func (s *Server) securityHeaders(next http.Handler) http.Handler
⋮----
func (s *Server) devCORS(next http.Handler) http.Handler
⋮----
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleTimeSeries(w http.ResponseWriter, _ *http.Request)
⋮----
func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleListServices(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleServiceLogs(w http.ResponseWriter, r *http.Request)
⋮----
func (s *Server) handleServiceAction(w http.ResponseWriter, r *http.Request)
⋮----
var err error
⋮----
func (s *Server) handleAuditLogs(w http.ResponseWriter, r *http.Request)
⋮----
type auditItem struct {
		ID             int64  `json:"id"`
		Actor          string `json:"actor"`
		ImpersonatedBy string `json:"impersonated_by,omitempty"`
		Action         string `json:"action"`
		Target         string `json:"target"`
		IPAddress      string `json:"ip_address"`
		CreatedAt      string `json:"created_at"`
	}
⋮----
var it auditItem
⋮----
func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request)
⋮----
func writeJSON(w http.ResponseWriter, status int, payload any)
```

## File: web/src/locales/en.json
```json
{
  "brand": {
    "subtitle": "Hosting Control Layer"
  },
  "sandbox": {
    "banner": "SANDBOX MODE ACTIVE — Zero modifications to host OS services, ports, or firewall rules.",
    "zeroTelemetry": "Zero Telemetry"
  },
  "nav": {
    "general": "GENERAL",
    "overview": "Control Center",
    "domains": "Domains",
    "runtimes": "PHP & Runtimes",
    "resources": "RESOURCES",
    "files": "File Manager",
    "databases": "Databases",
    "mail": "Mail Server",
    "dns": "DNS Zones",
    "backups": "Backups",
    "admin": "ADMINISTRATION",
    "customers": "Resellers & Users",
    "packages": "Packages & Quotas",
    "automation": "API, 2FA & Brand",
    "services": "Services",
    "firewall": "Firewall",
    "plugins": "Plugins",
    "ecosystem": "ECOSYSTEM",
    "tunnels": "Tunnels & Git",
    "wordpress": "WordPress & Migrate",
    "security": "Security & Uptime",
    "nodes": "Cluster & Limits",
    "soon": "Phase 3–4",
    "logout": "Sign Out"
  },
  "auth": {
    "setupTitle": "Initial Setup Wizard",
    "setupSub": "Provision your root Admin account to launch TulparOS securely.",
    "loginTitle": "Sign in to TulparOS",
    "loginSub": "Access your Admin, Reseller, or Customer control layer.",
    "username": "Username",
    "usernameOrEmail": "Username or Email",
    "email": "Email Address",
    "password": "Password (min 8 chars)",
    "totpCode": "6-Digit 2FA Code",
    "seedDemo": "Also seed Sandbox demo Reseller, Customers, and Packages",
    "setupAction": "Complete Setup & Launch",
    "loginAction": "Sign In",
    "impersonating": "Viewing as {{user}} ({{role}})",
    "returnToAdmin": "Return to My Panel"
  },
  "accounts": {
    "title": "Resellers & Customers (RBAC)",
    "subtitle": "3-tier tenant hierarchy, live disk/inode quotas, instant suspend, and 1-click impersonation.",
    "filter_all": "All",
    "filter_reseller": "Resellers",
    "filter_customer": "Customers",
    "filter_suspended": "Suspended",
    "newAccount": "New Account",
    "searchPlaceholder": "Search username or email...",
    "colUser": "Account",
    "colRole": "Role",
    "colPackage": "Package",
    "colQuota": "Disk & Inode Quota",
    "colStatus": "Status",
    "impersonate": "Impersonate",
    "suspend": "Suspend",
    "unsuspend": "Restore",
    "createSubmit": "Provision Account",
    "createdOk": "Account provisioned successfully.",
    "suspendedOk": "Account suspended and sessions revoked.",
    "unsuspendedOk": "Account restored."
  },
  "packages": {
    "title": "Hosting Packages & Quota Policies",
    "subtitle": "Disk, bandwidth, Inodes, hourly mail rate limits, and CPU/RAM ceilings.",
    "newPackage": "New Package",
    "name": "Package Name",
    "policy": "Policy",
    "mailLimit": "Mail/Hour",
    "save": "Save",
    "createdOk": "Hosting package created."
  },
  "automation": {
    "title": "API, HMAC Webhooks, 2FA & White-Label",
    "subtitle": "WHMCS / WISECP / FOSSBilling automation keys, security, and tenant branding.",
    "tab_apikeys": "API Keys",
    "tab_webhooks": "HMAC Webhooks",
    "tab_2fa": "2FA (TOTP)",
    "tab_templates": "Templates",
    "tab_branding": "White-Label",
    "createKey": "Generate API Key",
    "keyCreated": "API key generated — shown only once.",
    "createWebhook": "Add Webhook",
    "webhookCreated": "HMAC-signed webhook added.",
    "totpActive": "2FA (Google Authenticator / TOTP) Active",
    "totpInactive": "2FA Is Not Enabled Yet",
    "setup2fa": "Start 2FA Setup",
    "confirm2fa": "Verify Code & Enable",
    "disable2fa": "Disable 2FA",
    "totpEnabled": "2FA enabled successfully!",
    "totpInvalid": "Invalid 6-digit verification code.",
    "totpDisabled": "2FA disabled.",
    "brandingSaved": "White-Label branding saved."
  },
  "domains": {
    "title": "Domain Hub & Web Management",
    "subtitle": "Caddy Auto-SSL, multi-version PHP/Node/Python runtimes, smart file manager, and Deploy Keys.",
    "newDomain": "New Domain",
    "empty": "No domains yet. Provision your first website in seconds.",
    "openHub": "Open Domain Hub",
    "maintenance": "Maintenance Mode",
    "tabWeb": "Web & Runtime",
    "tabFiles": "Files",
    "tabSSH": "SSH & Deploy Key",
    "runtimeConfig": "Runtime & SSL",
    "createdOk": "Domain provisioned and site root created.",
    "updatedOk": "Domain configuration updated.",
    "deletedOk": "Domain removed.",
    "newFile": "New File",
    "newFolder": "New Folder",
    "newFilePrompt": "File name:",
    "newFolderPrompt": "Folder name:",
    "fileSaved": "File saved.",
    "genDeployKey": "Generate ed25519 Deploy Key",
    "deployKeyOk": "ed25519 Deploy Key generated.",
    "modalSubtitle": "Caddy Auto-SSL, selected runtime, and an isolated site root are provisioned in one step.",
    "domainName": "Domain Name",
    "engineLabel": "Runtime Engine",
    "versionLabel": "Version (Installed)",
    "proxyTargetLabel": "Upstream Target (Reverse Proxy)",
    "autoSSL": "Automatic SSL (Let's Encrypt / ZeroSSL)",
    "forceHTTPS": "Force HTTPS (301 Redirect)",
    "noInstalledVersions": "No installed versions for this engine",
    "manageVersionsLink": "Install / manage versions →",
    "editFileSub": "Changes are written directly and safely inside the domain root."
  },
  "common": {
    "cancel": "Cancel",
    "save": "Save",
    "edit": "Edit",
    "delete": "Delete",
    "close": "Close",
    "default": "Default",
    "installed": "Installed",
    "available": "Available",
    "updateAvailable": "Update Available",
    "selectPlaceholder": "Select...",
    "searchOptions": "Search options...",
    "noOptions": "No matching options found.",
    "confirmDeleteTitle": "Confirm Deletion",
    "confirmDeleteMsg": "Are you sure you want to permanently delete '{{name}}'?",
    "updatedOk": "Changes saved successfully.",
    "deletedOk": "Item deleted successfully."
  },
  "runtimes": {
    "title": "PHP & Runtime Version Manager",
    "subtitle": "Manage installed and downloadable PHP, Node.js, and Python versions, enable automatic security patch updates, and tune php.ini limits.",
    "checkUpdates": "Check for Updates",
    "checking": "Checking...",
    "checkedOk": "Runtime catalog refreshed.",
    "autoUpdatedMsg": "Auto-updated: {{items}}",
    "filterAll": "All",
    "kpiInstalled": "Installed Versions",
    "kpiAvailable": "Available to Install",
    "kpiUpdates": "Updates Ready",
    "kpiAuto": "Auto-Update Enabled",
    "colVersion": "Engine & Channel",
    "colInstalled": "Installed / Latest",
    "colStatus": "Status",
    "colDomains": "Domains Using",
    "colAutoUpdate": "Auto-Update",
    "colEol": "End of Life (EOL)",
    "colActions": "Actions",
    "install": "Download & Install",
    "update": "Update",
    "setDefault": "Set Default",
    "settings": "php.ini",
    "uninstall": "Remove",
    "installedOk": "{{name}} installed / updated successfully.",
    "defaultOk": "{{name}} set as default runtime.",
    "uninstalledOk": "{{name}} removed from server.",
    "settingsSaved": "Saved configuration for {{name}}.",
    "modalTitle": "PHP Configuration (php.ini)",
    "modalSub": "Configure memory, upload, and execution limits for all sites running this PHP channel.",
    "memoryLimit": "Memory Limit (memory_limit)",
    "uploadMax": "Max Upload Size (upload_max_filesize)",
    "maxExec": "Max Execution Time (seconds)",
    "autoUpdateToggle": "Automatically apply minor security patch updates"
  },
  "tips": {
    "domainName": "The hostname visitors will use (e.g. example.com). Subdomains such as api.example.com are also supported.",
    "runtimeEngine": "Select the execution stack for this site: PHP for WordPress/Laravel, Node.js for Next.js/Express, Python for Django/FastAPI.",
    "runtimeVersion": "Lists only versions currently installed on this server. Need another version? Install it in 1 click from 'PHP & Runtimes'.",
    "proxyTarget": "Caddy securely proxies incoming HTTPS traffic to this local upstream URL (e.g. http://127.0.0.1:3000).",
    "autoSSL": "Caddy automatically issues and renews free Let's Encrypt / ZeroSSL TLS certificates for your domain.",
    "forceHTTPS": "Automatically redirects plain HTTP visitors to encrypted HTTPS with a 301 redirect.",
    "maintenanceMode": "Displays a clean maintenance page to visitors without modifying site files or databases.",
    "deployKey": "An ed25519 SSH key allowing GitHub or GitLab to deploy directly to this site without exposing a full user password.",
    "autoUpdate": "When enabled, security patch releases within the same minor branch (e.g. PHP 8.3.16 → 8.3.18) apply automatically without breaking apps.",
    "eolDate": "Date when upstream security support ends for this release channel. Keep sites on actively supported versions.",
    "phpMemory": "Maximum RAM a single PHP script execution may consume (256M+ recommended for WordPress/WooCommerce).",
    "phpUpload": "Maximum size of a single file uploaded through forms or media libraries.",
    "phpExec": "Maximum duration in seconds a PHP script can run before timing out.",
    "quotaPolicy": "Soft policy warns when exceeded; Hard policy blocks further disk/resource creation once limits are reached.",
    "inodes": "Total number of individual files and directories an account can store. Excess cache files can exhaust inode limits.",
    "impersonate": "Inspect the panel as this Reseller or Customer without knowing their password; all actions are logged under your audit trail.",
    "hmacWebhook": "Events (domain created, account suspended, etc.) are signed with HMAC-SHA256 so your billing system can verify authenticity.",
    "totp2fa": "Requires a 6-digit rotating code from Google Authenticator or Authy on every sign-in.",
    "whiteLabel": "Allows resellers to customize panel branding, accent color, and private nameservers (NS1/NS2).",
    "dnsTemplate": "Populates A, www, mail, MX, plus SPF, DKIM, and DMARC records in one click so mail delivers reliably.",
    "mailHealth": "SPF, DKIM, and DMARC records authenticate outbound email to keep messages out of Gmail/Outlook spam folders.",
    "smtpRelay": "Routes outbound email through Brevo, Mailgun, SES, or SendGrid. Credentials are encrypted in the AES-256-GCM Vault.",
    "remoteDb": "When disabled, only local apps (localhost) can connect. Enable only when external hosts need database access.",
    "resticBackup": "Creates deduplicated, compressed snapshots so frequent backups consume minimal disk space.",
    "sftpChroot": "Confines the SFTP user strictly to their site directory so they cannot browse other server folders.",
    "firewallRule": "Explicitly allows or blocks inbound traffic targeting the specified TCP/UDP port.",
    "cronJob": "Runs commands automatically on a standard cron schedule (e.g. `0 3 * * *` for 03:00 daily).",
    "pluginPermissions": "TulparOS plugins run with least privilege and can only access core APIs, hooks, and UI slots you explicitly approve.",
    "tunnel": "Expose a home/office server over HTTPS via Cloudflare Tunnel or Tailscale without opening router ports or buying a static IP.",
    "gitDeploy": "Automatically deploys your site via HMAC-signed webhooks whenever code is pushed to GitHub or GitLab.",
    "wpToolkit": "Provision WordPress in 1 click, clone into an isolated Staging site, and Push-to-Live safely.",
    "migration": "Safely analyzes cPanel or Plesk backup archives (.zip) with Zip-Slip protection to migrate files, SQL dumps, and DNS zones.",
    "securityAdvisor": "Scores your server hardening from 0–100 and lets you remediate gaps with 1-click fixes.",
    "alertChannels": "Dispatches instant downtime, security, or backup notifications to Telegram, Discord, Email, or custom Webhooks.",
    "multiServer": "Manage hybrid Windows and Ubuntu servers from a single TulparOS controller via RemoteAgent.",
    "resourceLimits": "Enforces per-tenant CPU, RAM, IO, and process caps using Linux cgroups v2 or Windows Job Objects."
  },
  "eco": {
    "tunnelsTitle": "Tunnels & Git Auto-Deploy",
    "tunnelsSub": "Zero-port Cloudflare Tunnel / Tailscale publishing and GitHub/GitLab webhook automation.",
    "tabTunnels": "Tunnels (Zero-Port)",
    "tabGit": "Git Auto-Deploy",
    "newTunnel": "New Tunnel",
    "newGit": "Connect Git Repo",
    "deployNow": "Deploy Now",
    "wpTitle": "WordPress Toolkit & Migration Importer",
    "wpSub": "1-click WordPress provisioning, Staging clones / Push-to-Live, and cPanel/Plesk backup migration.",
    "tabWp": "WordPress Sites",
    "tabMigration": "cPanel / Plesk Import",
    "installWp": "Install WordPress",
    "cloneStaging": "Clone Staging",
    "pushLive": "Push to Live",
    "startMigration": "Start Import",
    "secTitle": "Security Advisor & Uptime Alerts",
    "secSub": "Live 0–100 hardening score, 1-click remediation, and Telegram / Discord / Webhook alert channels.",
    "fixNow": "1-Click Fix",
    "passed": "Passed",
    "actionNeeded": "Action Needed",
    "addAlert": "Add Alert Channel",
    "sendTest": "Send Test",
    "nodesTitle": "Multi-Server Cluster & Resource Isolation",
    "nodesSub": "Hybrid Windows + Ubuntu RemoteAgent nodes and per-tenant cgroups v2 / Windows Job Objects caps.",
    "tabNodes": "Cluster Nodes",
    "tabLimits": "Resource Isolation",
    "addNode": "Add Remote Node",
    "editLimits": "Apply Limits",
    "tunnelCreated": "Tunnel created and started.",
    "wpInstalled": "WordPress installed successfully.",
    "wpCloned": "Staging clone provisioned.",
    "wpPushed": "Staging synced to production live site.",
    "gitCreated": "Git Auto-Deploy webhook created.",
    "gitDeployed": "Git deployment completed.",
    "migDone": "Migration archive imported cleanly.",
    "secFixed": "Security hardening applied.",
    "alertAdded": "Alert channel added.",
    "alertTested": "Test alert dispatched.",
    "nodeAdded": "Remote node registered — copy the agent command below.",
    "limitApplied": "Resource isolation limits applied."
  },
  "cf": {
    "title": "Cloudflare Integration",
    "subtitle": "Connect one API Token to auto-provision domains, sync DNS records, and publish zero-port Tunnels in 1 click.",
    "tip": "Your Cloudflare API Token is encrypted with AES-256-GCM. Manage zones, DNS sync, and zero-port tunnels directly from TulparOS.",
    "connected": "Cloudflare Connected",
    "disconnected": "Not Connected",
    "connectBtn": "Connect & Verify",
    "demoBtn": "Try Sandbox Demo",
    "disconnectBtn": "Disconnect",
    "tokenLabel": "Cloudflare API Token",
    "tokenHelp": "Recommended scopes: Zone (Edit), DNS (Edit), Cloudflare Tunnel (Edit).",
    "getTokenLink": "Create API Token on Cloudflare →",
    "autoDnsSync": "Auto-sync DNS to Cloudflare on new domains",
    "defaultProxied": "Default Proxied (Orange Cloud / DDoS Protection)",
    "addZone": "Add Domain to Cloudflare",
    "zonesTitle": "Cloudflare Zones",
    "oneClickTunnel": "1-Click Cloudflare Tunnel",
    "oneClickSub": "Skip manual tokens and CNAME records — pick a domain and local target, TulparOS handles everything.",
    "publishNow": "Publish in 1 Click",
    "pushDns": "Push DNS to Cloudflare",
    "pullDns": "Pull DNS from Cloudflare",
    "connectedOk": "Cloudflare verified and connected securely.",
    "disconnectedOk": "Cloudflare disconnected.",
    "zoneAddedOk": "Zone added to Cloudflare — copy your assigned nameservers below.",
    "tunnel1ClickOk": "Cloudflare Tunnel and Proxied CNAME provisioned in 1 click!",
    "autoCloudflareDomain": "Auto-add to Cloudflare & Sync DNS"
  },
  "plugins": {
    "title": "Plugin Manager & Marketplace",
    "subtitle": "WordPress-style Hook/Filter bus, explicit permission approval, sandbox-js, and dynamic UI Slots.",
    "tabInstalled": "Installed",
    "tabMarketplace": "Marketplace",
    "uploadZip": "Upload .zip",
    "emptyInstalled": "No plugins installed yet. Install WAF Headers, Edge Cache, or Telegram Alerts in 1 click.",
    "browseMarketplace": "Browse Marketplace",
    "install": "Install",
    "alreadyInstalled": "Installed",
    "activate": "Activate",
    "deactivate": "Deactivate",
    "settings": "Settings",
    "permTitle": "Plugin Permission Approval",
    "permDesc": "requests the following core permissions:",
    "approveAndActivate": "Approve, Install & Activate",
    "installedOk": "{{name}} installed.",
    "activatedOk": "Plugin activated — Hooks and UI Slots are now live!",
    "deactivatedOk": "Plugin deactivated.",
    "uninstalledOk": "Plugin uninstalled cleanly.",
    "zipUploaded": "Plugin .zip archive uploaded."
  },
  "modules": {
    "needDomain": "Create at least one domain first to manage DNS or Mail.",
    "dnsTitle": "DNS Zones & Record Manager",
    "applyTemplate": "Apply Web+Mail+SPF/DKIM/DMARC",
    "dnsAdded": "DNS record added.",
    "dnsTemplateOk": "Default Web + Mail + SPF/DKIM/DMARC template applied.",
    "mailTitle": "Mail Server & Deliverability Health",
    "addMailbox": "Add Mailbox",
    "mailCreated": "Mailbox created.",
    "relaySaved": "SMTP Relay saved (encrypted in AES-256-GCM Vault).",
    "dbTitle": "Database & Cache Management",
    "addDb": "Create Database",
    "dbCreated": "Database provisioned.",
    "backupTitle": "Restic Backups & SFTPGo Chroot",
    "createBackup": "Create Backup / Snapshot",
    "backupCreated": "Restic backup/snapshot completed.",
    "sftpCreated": "Chroot SFTP account created.",
    "fwCronTitle": "Firewall & Scheduled Tasks (Cron)",
    "fwAdded": "Firewall rule added.",
    "cronAdded": "Cron job created.",
    "cronRan": "Cron job executed and history recorded."
  },
  "topbar": {
    "searchPlaceholder": "Search domains, services, or run command...",
    "refresh": "Refresh",
    "quickCreate": "Quick Create",
    "terminal": "Console",
    "createDomain": "New Domain & SSL",
    "createCustomer": "New Customer / Reseller",
    "createDb": "New Database",
    "createMail": "New Mailbox",
    "copy": "Copy",
    "copied": "Copied"
  },
  "hero": {
    "uptime": "Uptime",
    "ipAddress": "Server IP",
    "platform": "Platform",
    "servicesOnline": "Services Online",
    "liveStream": "Live 2s Stream"
  },
  "kpi": {
    "cpu": "Processor (CPU)",
    "memory": "System Memory (RAM)",
    "disk": "Disk Capacity",
    "network": "Network I/O (RX / TX)",
    "panelRam": "Panel Footprint",
    "cores": "cores",
    "goroutines": "goroutines",
    "rx": "Inbound",
    "tx": "Outbound"
  },
  "chart": {
    "title": "Live System Telemetry",
    "tabCompute": "CPU & Memory",
    "tabNetwork": "Network I/O",
    "tabDisk": "Disk & Panel",
    "cpuSeries": "CPU Usage",
    "memSeries": "RAM Usage",
    "rxSeries": "Inbound (RX)",
    "txSeries": "Outbound (TX)",
    "diskSeries": "Disk Used",
    "panelSeries": "TulparOS RAM",
    "current": "Current",
    "average": "Average",
    "peak": "Peak"
  },
  "security": {
    "title": "Security & Readiness Score",
    "scoreLabel": "/ 100 Score",
    "vault": "Secrets Vault (AES-256-GCM)",
    "sqlite": "SQLite WAL + 1W/4R Pool",
    "firewall": "Firewall Rules Active",
    "telemetry": "Zero Telemetry Policy",
    "totp": "Admin 2FA (TOTP)"
  },
  "hosting": {
    "title": "Hosting Overview",
    "domains": "Domains",
    "ssl": "Active SSL",
    "accounts": "Users / Resellers",
    "mailboxes": "Mailboxes",
    "databases": "Databases",
    "plugins": "Active Plugins"
  },
  "services": {
    "title": "Managed Services (OSAdapter)",
    "filterAll": "All",
    "filterRunning": "Running",
    "filterStopped": "Stopped",
    "name": "Service",
    "category": "Layer",
    "port": "Port",
    "status": "Status",
    "actions": "Actions",
    "running": "Running",
    "stopped": "Stopped",
    "start": "Start",
    "stop": "Stop",
    "restart": "Restart",
    "inspect": "Inspect",
    "actionOk": "Completed '{{action}}' for {{service}}."
  },
  "audit": {
    "title": "Live Audit Stream",
    "subtitle": "Backed by SQLite WAL",
    "empty": "No audit entries yet."
  },
  "drawer": {
    "tabOverview": "Overview",
    "tabLogs": "Live Logs",
    "mode": "Adapter Mode",
    "vault": "Secrets Vault",
    "db": "SQLite WAL Pool",
    "port": "Listen Port",
    "close": "Close"
  },
  "console": {
    "title": "TulparOS Quick Console (Sandbox)",
    "hint": "Type command: status, doctor, services, clear",
    "ready": "TulparOS Core Console ready. Read-only diagnostics active."
  },
  "cmd": {
    "placeholder": "Search commands or services (e.g. caddy, console, theme, lang)...",
    "toggleTheme": "Toggle Theme (Dark / Light)",
    "toggleLang": "Switch Language (TR / EN)",
    "toggleConsole": "Toggle Quick Console (>_)",
    "refreshMetrics": "Refresh Live Metrics",
    "noResults": "No matching commands."
  },
  "phaseToast": "{{feature}} is scheduled for Phases 2–4 per plan.md."
}
```

## File: web/src/locales/tr.json
```json
{
  "brand": {
    "subtitle": "Hosting Kontrol Katmanı"
  },
  "sandbox": {
    "banner": "SANDBOX MODU AKTİF — Ana makine servislerine, portlarına veya firewall kurallarına dokunulmaz.",
    "zeroTelemetry": "Sıfır Telemetri"
  },
  "nav": {
    "general": "GENEL",
    "overview": "Kontrol Merkezi",
    "domains": "Domainler",
    "runtimes": "PHP & Runtimes",
    "resources": "KAYNAKLAR",
    "files": "Dosya Yöneticisi",
    "databases": "Veritabanları",
    "mail": "E-Posta",
    "dns": "DNS Bölgeleri",
    "backups": "Yedekler",
    "admin": "YÖNETİM",
    "customers": "Bayi & Müşteriler",
    "packages": "Paketler & Kotalar",
    "automation": "API, 2FA & Marka",
    "services": "Servisler",
    "firewall": "Güvenlik Duvarı",
    "plugins": "Eklentiler",
    "ecosystem": "EKOSİSTEM",
    "tunnels": "Tüneller & Git",
    "wordpress": "WordPress & Göç",
    "security": "Güvenlik & Uptime",
    "nodes": "Sunucu Kümesi",
    "soon": "Faz 3–4",
    "logout": "Çıkış"
  },
  "auth": {
    "setupTitle": "İlk Kurulum Sihirbazı",
    "setupSub": "Yönetici (Admin) hesabını oluştur ve TulparOS'u güvenle başlat.",
    "loginTitle": "TulparOS Panel Girişi",
    "loginSub": "Admin, Bayi veya Müşteri hesabınla oturum aç.",
    "username": "Kullanıcı Adı",
    "usernameOrEmail": "Kullanıcı Adı veya E-Posta",
    "email": "E-Posta Adresi",
    "password": "Şifre (en az 8 karakter)",
    "totpCode": "6 Haneli 2FA Kodu",
    "seedDemo": "Sandbox için demo Bayi, Müşteri ve Paket verilerini de oluştur",
    "setupAction": "Kurulumu Tamamla ve Başlat",
    "loginAction": "Giriş Yap",
    "impersonating": "Şu anda {{user}} ({{role}}) hesabını görüntülüyorsunuz",
    "returnToAdmin": "Kendi Panelime Dön"
  },
  "accounts": {
    "title": "Bayi & Müşteri Yönetimi (RBAC)",
    "subtitle": "3 katmanlı yetki hiyerarşisi, canlı disk/inode kotaları, askıya alma ve tek tıkla panele giriş.",
    "filter_all": "Tümü",
    "filter_reseller": "Bayiler",
    "filter_customer": "Müşteriler",
    "filter_suspended": "Askıda",
    "newAccount": "Yeni Hesap",
    "searchPlaceholder": "Kullanıcı adı veya e-posta ara...",
    "colUser": "Hesap",
    "colRole": "Rol",
    "colPackage": "Paket",
    "colQuota": "Disk & Inode Kotası",
    "colStatus": "Durum",
    "impersonate": "Panele Gir",
    "suspend": "Askıya Al",
    "unsuspend": "Aktifleştir",
    "createSubmit": "Hesabı Oluştur",
    "createdOk": "Hesap başarıyla oluşturuldu.",
    "suspendedOk": "Hesap askıya alındı ve aktif oturumları sonlandırıldı.",
    "unsuspendedOk": "Hesap yeniden aktifleştirildi."
  },
  "packages": {
    "title": "Hosting Paketleri & Kota Politikaları",
    "subtitle": "Disk, trafik, Inode, saatlik mail gönderim limiti ve CPU/RAM kotaları.",
    "newPackage": "Yeni Paket",
    "name": "Paket Adı",
    "policy": "Politika",
    "mailLimit": "Mail/Saat",
    "save": "Kaydet",
    "createdOk": "Yeni hosting paketi oluşturuldu."
  },
  "automation": {
    "title": "API, HMAC Webhooks, 2FA & White-Label",
    "subtitle": "WHMCS / WISECP / FOSSBilling entegrasyon anahtarları, güvenlik ve marka ayarları.",
    "tab_apikeys": "API Anahtarları",
    "tab_webhooks": "HMAC Webhooks",
    "tab_2fa": "2FA (TOTP)",
    "tab_templates": "Bildirim Şablonları",
    "tab_branding": "White-Label",
    "createKey": "API Anahtarı Üret",
    "keyCreated": "API anahtarı oluşturuldu — yalnızca bir kez gösterilir.",
    "createWebhook": "Webhook Ekle",
    "webhookCreated": "HMAC imzalı webhook eklendi.",
    "totpActive": "2FA (Google Authenticator / TOTP) Aktif",
    "totpInactive": "2FA Henüz Aktif Değil",
    "setup2fa": "2FA Kurulumunu Başlat",
    "confirm2fa": "Kodu Doğrula ve Etkinleştir",
    "disable2fa": "2FA'yı Devre Dışı Bırak",
    "totpEnabled": "2FA başarıyla etkinleştirildi!",
    "totpInvalid": "Geçersiz 6 haneli doğrulama kodu.",
    "totpDisabled": "2FA devre dışı bırakıldı.",
    "brandingSaved": "White-Label marka ayarları kaydedildi."
  },
  "domains": {
    "title": "Domain Hub & Web Yönetimi",
    "subtitle": "Caddy otomatik SSL, çoklu PHP/Node/Python runtime, dosya yöneticisi ve Deploy Key.",
    "newDomain": "Yeni Domain",
    "empty": "Henüz domain eklenmemiş. İlk siteni saniyeler içinde oluştur.",
    "openHub": "Domain Hub'ı Aç",
    "maintenance": "Bakım Modu",
    "tabWeb": "Web & Runtime",
    "tabFiles": "Dosyalar",
    "tabSSH": "SSH & Deploy Key",
    "runtimeConfig": "Çalışma Zamanı & SSL",
    "createdOk": "Domain oluşturuldu ve site dizini hazırlandı.",
    "updatedOk": "Domain ayarları güncellendi.",
    "deletedOk": "Domain kaldırıldı.",
    "newFile": "Yeni Dosya",
    "newFolder": "Yeni Klasör",
    "newFilePrompt": "Dosya adı:",
    "newFolderPrompt": "Klasör adı:",
    "fileSaved": "Dosya kaydedildi.",
    "genDeployKey": "ed25519 Deploy Key Üret",
    "deployKeyOk": "ed25519 Deploy Key üretildi.",
    "modalSubtitle": "Caddy otomatik SSL, seçili çalışma zamanı ve izole site dizini tek adımda hazırlanır.",
    "domainName": "Alan Adı (Domain)",
    "engineLabel": "Çalışma Zamanı (Runtime)",
    "versionLabel": "Sürüm (Yüklü Versiyonlar)",
    "proxyTargetLabel": "Hedef Adres (Reverse Proxy)",
    "autoSSL": "Otomatik SSL (Let's Encrypt / ZeroSSL)",
    "forceHTTPS": "HTTPS'ye Zorla (301 Yönlendirme)",
    "noInstalledVersions": "Bu motor için yüklü sürüm yok",
    "manageVersionsLink": "Yeni sürüm kur / yönet →",
    "editFileSub": "Dosya doğrudan domain kök dizinine güvenle kaydedilir."
  },
  "common": {
    "cancel": "İptal",
    "save": "Kaydet",
    "edit": "Düzenle",
    "delete": "Sil",
    "close": "Kapat",
    "default": "Varsayılan",
    "installed": "Yüklü",
    "available": "Kurulabilir",
    "updateAvailable": "Güncelleme Var",
    "selectPlaceholder": "Seçiniz...",
    "searchOptions": "Seçeneklerde ara...",
    "noOptions": "Eşleşen seçenek bulunamadı.",
    "confirmDeleteTitle": "Silme Onayı",
    "confirmDeleteMsg": "'{{name}}' kaydını kalıcı olarak silmek istediğinize emin misiniz?",
    "updatedOk": "Değişiklikler kaydedildi.",
    "deletedOk": "Kayıt başarıyla silindi."
  },
  "runtimes": {
    "title": "PHP & Runtime Sürüm Yöneticisi",
    "subtitle": "Yüklü ve indirilebilir PHP, Node.js ve Python sürümlerini yönet, otomatik güvenlik güncellemesi aç ve php.ini limitlerini ayarla.",
    "checkUpdates": "Yeni Sürümleri Denetle",
    "checking": "Denetleniyor...",
    "checkedOk": "Sürüm kataloğu güncellendi.",
    "autoUpdatedMsg": "Otomatik güncellendi: {{items}}",
    "filterAll": "Tümü",
    "kpiInstalled": "Yüklü Sürüm",
    "kpiAvailable": "İndirilebilir",
    "kpiUpdates": "Bekleyen Güncelleme",
    "kpiAuto": "Otomatik Güncelleme",
    "colVersion": "Motor & Sürüm",
    "colInstalled": "Yüklü / En Güncel",
    "colStatus": "Durum",
    "colDomains": "Kullanan Domain",
    "colAutoUpdate": "Oto-Güncelleme",
    "colEol": "Destek Sonu (EOL)",
    "colActions": "İşlemler",
    "install": "İndir & Kur",
    "update": "Güncelle",
    "setDefault": "Varsayılan Yap",
    "settings": "php.ini",
    "uninstall": "Kaldır",
    "installedOk": "{{name}} başarıyla kuruldu / güncellendi.",
    "defaultOk": "{{name}} varsayılan sürüm yapıldı.",
    "uninstalledOk": "{{name}} sistemden kaldırıldı.",
    "settingsSaved": "{{name}} ayarları kaydedildi.",
    "modalTitle": "PHP Yapılandırma (php.ini)",
    "modalSub": "Bu PHP kanalını kullanan tüm siteler için temel bellek ve yükleme sınırlarını ayarla.",
    "memoryLimit": "Bellek Limiti (memory_limit)",
    "uploadMax": "Maks. Dosya Yükleme (upload_max_filesize)",
    "maxExec": "Maks. Çalışma Süresi (saniye)",
    "autoUpdateToggle": "Küçük güvenlik yamalarını (patch) otomatik güncelle"
  },
  "tips": {
    "domainName": "Ziyaretçilerin gireceği alan adı (örn. ornek.com). Alt alan adı da (api.ornek.com) yazabilirsiniz.",
    "runtimeEngine": "Sitenizin hangi teknolojiyle çalışacağını belirler: WordPress/Laravel için PHP, Next.js/Express için Node.js, Django/FastAPI için Python.",
    "runtimeVersion": "Yalnızca sunucuda yüklü olan sürümler listelenir. Başka bir sürüm gerekiyorsa 'PHP & Runtimes' sayfasından tek tıkla indirebilirsiniz.",
    "proxyTarget": "Caddy gelen trafiği bu yerel porta/adrese (örn. http://127.0.0.1:3000) güvenli biçimde yönlendirir.",
    "autoSSL": "Caddy, alan adınız için ücretsiz Let's Encrypt / ZeroSSL HTTPS sertifikasını otomatik alır ve süresi dolmadan yeniler.",
    "forceHTTPS": "HTTP (güvensiz) isteklerini otomatik olarak şifreli HTTPS adresine yönlendirir.",
    "maintenanceMode": "Aktif edildiğinde ziyaretçilere şık bir bakım sayfası gösterilir, dosya ve veritabanlarına dokunulmaz.",
    "deployKey": "GitHub veya GitLab reponuzun yalnızca bu siteye şifresiz ve güvenli biçimde kod göndermesini sağlayan ed25519 SSH anahtarıdır.",
    "autoUpdate": "Açık olduğunda aynı ana sürüm içindeki güvenlik yamaları (örn. PHP 8.3.16 → 8.3.18) siteleri bozmadan otomatik uygulanır.",
    "eolDate": "Resmi topluluk tarafından güvenlik güncellemesi verilmesinin biteceği tarihtir. Güncel sürümler önerilir.",
    "phpMemory": "Tek bir PHP isteğinin kullanabileceği en fazla RAM miktarı (WordPress / WooCommerce için en az 256M önerilir).",
    "phpUpload": "Form veya medya kütüphanesi üzerinden yüklenebilecek tek dosyanın maksimum boyutu.",
    "phpExec": "Bir PHP betiğinin zaman aşımına uğramadan çalışabileceği saniye sınırı.",
    "quotaPolicy": "Soft politika limit aşımında uyarı verir; Hard politika limit dolduğunda yeni yazma/oluşturma işlemini durdurur.",
    "inodes": "Hesabın barındırabileceği toplam dosya ve klasör adedidir. Çok fazla küçük önbellek dosyası inode sınırını doldurabilir.",
    "impersonate": "Şifre bilmeden tek tıkla ilgili Bayi veya Müşterinin gözünden paneli görür; yaptığınız işlemler denetim günlüğüne (audit) yazılır.",
    "hmacWebhook": "Olaylar (yeni domain, askıya alma vb.) hedef URL'ye HMAC-SHA256 dijital imzasıyla gönderilir; sahte istekleri engelleyebilirsiniz.",
    "totp2fa": "Google Authenticator veya Authy gibi uygulamalarla her girişte 6 haneli tek kullanımlık doğrulama kodu ister.",
    "whiteLabel": "Bayiler panel adını, vurgu rengini ve özel nameserver (NS1/NS2) bilgilerini kendi markalarına göre özelleştirebilir.",
    "dnsTemplate": "Alan adı için A, www, mail, MX ve e-postaların spama düşmemesi için SPF, DKIM, DMARC kayıtlarını tek tıkla ekler.",
    "mailHealth": "SPF, DKIM ve DMARC kayıtları e-postalarınızın Gmail/Outlook gibi sağlayıcılarda gelen kutusuna ulaşmasını doğrular.",
    "smtpRelay": "Sunucu IP'niz yerine Brevo, Mailgun, SES veya SendGrid üzerinden güvenli e-posta çıkışı yapmanızı sağlar. Şifre AES-256-GCM ile şifrelenir.",
    "remoteDb": "Kapalıyken veritabanına sadece bu sunucudan (localhost) erişilir. Harici uygulamalardan bağlanmak için açabilirsiniz.",
    "resticBackup": "Dosyalarınızı tekilleştirilmiş (deduplicated) ve sıkıştırılmış anlık görüntüler (snapshot) halinde yedekler; diskten tasarruf eder.",
    "sftpChroot": "SFTP kullanıcısını yalnızca kendi web klasörüne hapseder; sunucunun diğer dizinlerine çıkmasını engeller.",
    "firewallRule": "Belirtilen TCP/UDP portuna gelen bağlantılara izin verir (Allow) veya tamamen engeller (Deny).",
    "cronJob": "Belirlediğiniz zaman çizelgesinde (örn. her gece 03:00'te `0 3 * * *`) komutları otomatik çalıştırır.",
    "pluginPermissions": "TulparOS eklentileri izinsiz sisteme erişemez; her eklenti yalnızca onayladığınız yetkileri (Hook, API, Slot) kullanabilir.",
    "tunnel": "Modemden port açmadan veya statik IP satın almadan ev/ofis bilgisayarını Cloudflare Tunnel veya Tailscale üzerinden güvenli HTTPS ile dünyaya açar.",
    "gitDeploy": "GitHub veya GitLab reponuza kod pushlandığında HMAC imzalı webhook tetiklenir ve siteniz otomatik güncellenir.",
    "wpToolkit": "Tek tıkla WordPress kurar; canlı siteyi bozmadan test etmek için Staging klonu oluşturup tek tıkla canlıya almanızı sağlar.",
    "migration": "Mevcut cPanel veya Plesk yedek arşivinizi (.zip) Zip-Slip korumalı analiz ederek dosya, veritabanı ve DNS kayıtlarını TulparOS'a taşır.",
    "securityAdvisor": "Sunucunuzun güvenlik sıkılaştırma durumunu 0–100 arası puanlar ve eksik ayarları tek tıkla düzeltir.",
    "alertChannels": "Kesinti, güvenlik uyarısı veya yedek tamamlandığında Telegram, Discord veya özel Webhook üzerinden anlık bildirim gönderir.",
    "multiServer": "Tek TulparOS kontrol panelinden birden fazla Windows ve Ubuntu sunucuyu RemoteAgent ile merkezi yönetin.",
    "resourceLimits": "Linux'ta cgroups v2, Windows'ta Job Objects kullanarak bir müşterinin aşırı CPU/RAM tüketip diğer siteleri yavaşlatmasını önler."
  },
  "eco": {
    "tunnelsTitle": "Tüneller & Git Auto-Deploy",
    "tunnelsSub": "Port açmadan Cloudflare Tunnel / Tailscale yayını ve GitHub/GitLab webhook otomasyonu.",
    "tabTunnels": "Tüneller (Portsuz Yayın)",
    "tabGit": "Git Auto-Deploy",
    "newTunnel": "Yeni Tünel",
    "newGit": "Git Deposu Bağla",
    "deployNow": "Şimdi Yayınla",
    "wpTitle": "WordPress Toolkit & Göç Sihirbazı",
    "wpSub": "Tek tık WordPress kurulumu, Staging klonlama / Push-to-Live ve cPanel/Plesk yedek içe aktarma.",
    "tabWp": "WordPress Siteleri",
    "tabMigration": "cPanel / Plesk Göç",
    "installWp": "WordPress Kur",
    "cloneStaging": "Staging Klonla",
    "pushLive": "Canlıya Al",
    "startMigration": "Göçü Başlat",
    "secTitle": "Güvenlik Danışmanı & Uptime Bildirimleri",
    "secSub": "0–100 anlık güvenlik puanı, tek tıkla sertleştirme ve Telegram / Discord / Webhook uyarı kanalları.",
    "fixNow": "Tek Tıkla Düzelt",
    "passed": "Güvenli",
    "actionNeeded": "İyileştirilebilir",
    "addAlert": "Bildirim Kanalı Ekle",
    "sendTest": "Test Gönder",
    "nodesTitle": "Multi-Server Kümesi & Kaynak İzolasyonu",
    "nodesSub": "Hibrit Windows + Ubuntu RemoteAgent düğümleri ve kullanıcı bazlı cgroups v2 / Job Objects limitleri.",
    "tabNodes": "Sunucu Düğümleri",
    "tabLimits": "Kaynak İzolasyonu",
    "addNode": "Uzak Sunucu Ekle",
    "editLimits": "Limit Uygula",
    "tunnelCreated": "Tünel oluşturuldu ve aktif edildi.",
    "wpInstalled": "WordPress başarıyla kuruldu.",
    "wpCloned": "Staging klonu oluşturuldu.",
    "wpPushed": "Staging değişiklikleri canlı siteye aktarıldı.",
    "gitCreated": "Git Auto-Deploy webhook bağlantısı oluşturuldu.",
    "gitDeployed": "Git dağıtımı tamamlandı.",
    "migDone": "Göç arşivi başarıyla içe aktarıldı.",
    "secFixed": "Güvenlik sıkılaştırması uygulandı.",
    "alertAdded": "Bildirim kanalı eklendi.",
    "alertTested": "Test bildirimi gönderildi.",
    "nodeAdded": "Uzak sunucu düğümü eklendi — kurulum komutunu kopyalayın.",
    "limitApplied": "Kaynak izolasyonu uygulandı."
  },
  "cf": {
    "title": "Cloudflare Entegrasyonu",
    "subtitle": "Tek bir API Token ile domainlerini otomatik ekle, DNS kayıtlarını senkronla ve port açmadan tek tıkla Tunnel yayınla.",
    "tip": "Cloudflare hesabından oluşturacağın API Token AES-256-GCM ile şifrelenir. Böylece her seferinde Cloudflare paneline girmeden DNS, SSL ve tünelleri TulparOS içinden tek tıkla yönetirsin.",
    "connected": "Cloudflare Bağlı",
    "disconnected": "Bağlı Değil",
    "connectBtn": "Bağlan & Doğrula",
    "demoBtn": "Sandbox Demo ile Bağlan",
    "disconnectBtn": "Bağlantıyı Kes",
    "tokenLabel": "Cloudflare API Token",
    "tokenHelp": "Gerekli izinler: Zone (Edit), DNS (Edit), Cloudflare Tunnel (Edit).",
    "getTokenLink": "Cloudflare'den API Token al →",
    "autoDnsSync": "Yeni domainlerde DNS'i otomatik Cloudflare'e senkronla",
    "defaultProxied": "Varsayılan Proxy (Turuncu Bulut / DDoS Koruması)",
    "addZone": "Domaini Cloudflare'e Ekle",
    "zonesTitle": "Cloudflare Alan Adları (Zones)",
    "oneClickTunnel": "Tek Tıkla Cloudflare Tunnel",
    "oneClickSub": "Token veya CNAME ile uğraşma — alan adını ve yerel portu seç, TulparOS tüneli ve DNS kaydını senin yerine kursun.",
    "publishNow": "Tek Tıkla Yayınla",
    "pushDns": "Cloudflare'e Senkronla",
    "pullDns": "Cloudflare'den Çek",
    "connectedOk": "Cloudflare hesabı doğrulandı ve şifrelenerek bağlandı.",
    "disconnectedOk": "Cloudflare bağlantısı kaldırıldı.",
    "zoneAddedOk": "Domain Cloudflare'e eklendi — aşağıdan NS adreslerini kopyalayabilirsin.",
    "tunnel1ClickOk": "Cloudflare Tunnel ve Proxied CNAME kaydı tek tıkla oluşturuldu!",
    "autoCloudflareDomain": "Cloudflare'e Otomatik Ekle & DNS Senkronla"
  },
  "plugins": {
    "title": "Eklenti Yöneticisi & Mağazası",
    "subtitle": "WordPress tarzı Hook/Filter motoru, izin onay sistemi, sandbox-js ve dinamik UI Slotları.",
    "tabInstalled": "Kurulu Eklentiler",
    "tabMarketplace": "Eklenti Mağazası",
    "uploadZip": ".zip Yükle",
    "emptyInstalled": "Henüz kurulu eklenti yok. Mağazadan tek tıkla WAF, Önbellek veya Telegram eklentisi kurabilirsin.",
    "browseMarketplace": "Mağazaya Göz At",
    "install": "Kur",
    "alreadyInstalled": "Kurulu",
    "activate": "Aktifleştir",
    "deactivate": "Pasifleştir",
    "settings": "Ayarlar",
    "permTitle": "Eklenti İzin Onayı",
    "permDesc": "eklentisi aşağıdaki çekirdek izinlerini talep ediyor:",
    "approveAndActivate": "Onayla, Kur ve Aktifleştir",
    "installedOk": "{{name}} kuruldu.",
    "activatedOk": "Eklenti aktifleştirildi — Hook ve UI Slotları canlı!",
    "deactivatedOk": "Eklenti pasifleştirildi.",
    "uninstalledOk": "Eklenti iz bırakmadan kaldırıldı.",
    "zipUploaded": ".zip eklenti paketi yüklendi."
  },
  "modules": {
    "needDomain": "Bu modülü kullanmak için önce en az bir domain oluşturmalısın.",
    "dnsTitle": "DNS Bölgeleri & Kayıt Yönetimi",
    "applyTemplate": "Web+Mail+SPF/DKIM/DMARC Şablonu",
    "dnsAdded": "DNS kaydı eklendi.",
    "dnsTemplateOk": "Varsayılan Web + Mail + SPF/DKIM/DMARC şablonu uygulandı.",
    "mailTitle": "E-Posta Sunucusu & Teslimat Sağlığı",
    "addMailbox": "Mail Hesabı Aç",
    "mailCreated": "E-posta hesabı oluşturuldu.",
    "relaySaved": "SMTP Relay ayarları şifrelenerek kaydedildi.",
    "dbTitle": "Veritabanı & Önbellek Yönetimi",
    "addDb": "Veritabanı Oluştur",
    "dbCreated": "Veritabanı oluşturuldu.",
    "backupTitle": "Restic Yedekleme & SFTPGo Erişimi",
    "createBackup": "Yedek / Snapshot Al",
    "backupCreated": "Restic yedek/snapshot oluşturuldu.",
    "sftpCreated": "Chroot SFTP hesabı oluşturuldu.",
    "fwCronTitle": "Güvenlik Duvarı & Zamanlanmış Görevler (Cron)",
    "fwAdded": "Güvenlik duvarı kuralı eklendi.",
    "cronAdded": "Zamanlanmış görev eklendi.",
    "cronRan": "Cron görevi çalıştırıldı ve geçmiş kaydedildi."
  },
  "topbar": {
    "searchPlaceholder": "Domain, servis ara veya komut çalıştır...",
    "refresh": "Yenile",
    "quickCreate": "Hızlı Oluştur",
    "terminal": "Konsol",
    "createDomain": "Yeni Domain & SSL",
    "createCustomer": "Yeni Müşteri / Bayi",
    "createDb": "Yeni Veritabanı",
    "createMail": "Yeni E-Posta Kutusu",
    "copy": "Kopyala",
    "copied": "Kopyalandı"
  },
  "hero": {
    "uptime": "Çalışma Süresi",
    "ipAddress": "Sunucu IP",
    "platform": "Platform",
    "servicesOnline": "Servis Aktif",
    "liveStream": "Canlı 2sn Akış"
  },
  "kpi": {
    "cpu": "İşlemci (CPU)",
    "memory": "Sistem Belleği (RAM)",
    "disk": "Disk Kapasitesi",
    "network": "Ağ Trafiği (RX / TX)",
    "panelRam": "Panel Bellek",
    "cores": "çekirdek",
    "goroutines": "goroutine",
    "rx": "Gelen",
    "tx": "Giden"
  },
  "chart": {
    "title": "Canlı Sistem Telemetrisi",
    "tabCompute": "CPU & Bellek",
    "tabNetwork": "Ağ Trafiği",
    "tabDisk": "Disk & Panel",
    "cpuSeries": "CPU Kullanımı",
    "memSeries": "RAM Kullanımı",
    "rxSeries": "İndirme (RX)",
    "txSeries": "Yükleme (TX)",
    "diskSeries": "Disk Doluluk",
    "panelSeries": "TulparOS RAM",
    "current": "Anlık",
    "average": "Ortalama",
    "peak": "Zirve"
  },
  "security": {
    "title": "Güvenlik & Hazırlık Skoru",
    "scoreLabel": "/ 100 Puan",
    "vault": "Secrets Vault (AES-256-GCM)",
    "sqlite": "SQLite WAL + 1W/4R Havuz",
    "firewall": "Güvenlik Duvarı Kuralları",
    "telemetry": "Sıfır Telemetri Politikası",
    "totp": "Admin 2FA (TOTP)"
  },
  "hosting": {
    "title": "Barındırma Özeti",
    "domains": "Domain",
    "ssl": "Aktif SSL",
    "accounts": "Müşteri / Bayi",
    "mailboxes": "Mail Kutusu",
    "databases": "Veritabanı",
    "plugins": "Aktif Eklenti"
  },
  "services": {
    "title": "Yönetilen Servisler (OSAdapter)",
    "filterAll": "Tümü",
    "filterRunning": "Çalışan",
    "filterStopped": "Durdurulan",
    "name": "Servis",
    "category": "Katman",
    "port": "Port",
    "status": "Durum",
    "actions": "Aksiyonlar",
    "running": "Çalışıyor",
    "stopped": "Durduruldu",
    "start": "Başlat",
    "stop": "Durdur",
    "restart": "Yeniden Başlat",
    "inspect": "İncele",
    "actionOk": "{{service}} için '{{action}}' işlemi tamamlandı."
  },
  "audit": {
    "title": "Canlı Denetim Akışı (Audit Log)",
    "subtitle": "SQLite WAL anlık kayıt",
    "empty": "Henüz denetim kaydı yok."
  },
  "drawer": {
    "tabOverview": "Genel",
    "tabLogs": "Canlı Log",
    "mode": "Adaptör Modu",
    "vault": "Secrets Vault",
    "db": "SQLite WAL Havuzu",
    "port": "Dinlenen Port",
    "close": "Kapat"
  },
  "console": {
    "title": "TulparOS Hızlı Konsol (Sandbox)",
    "hint": "Komut yaz: status, doctor, services, clear",
    "ready": "TulparOS Çekirdek Konsolu hazır. Salt okunur tanı komutları aktiftir."
  },
  "cmd": {
    "placeholder": "Komut veya servis ara (örn. caddy, konsol, tema, dil)...",
    "toggleTheme": "Temayı Değiştir (Karanlık / Aydınlık)",
    "toggleLang": "Dili Değiştir (TR / EN)",
    "toggleConsole": "Hızlı Konsolu Aç / Kapat (>_)",
    "refreshMetrics": "Canlı Metrikleri Yenile",
    "noResults": "Eşleşen komut bulunamadı."
  },
  "phaseToast": "{{feature}} modülü yol haritasına göre Faz 2–4'te eklenecek."
}
```

## File: web/src/App.tsx
```typescript
import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Archive,
  Check,
  CheckCircle2,
  ChevronDown,
  Clock,
  Cloud,
  Copy,
  Cpu,
  Database,
  FolderOpen,
  Globe,
  HardDrive,
  KeyRound,
  Layers,
  LogOut,
  Mail,
  Menu,
  Moon,
  Network,
  Package as PackageIcon,
  Play,
  Plus,
  Puzzle,
  RefreshCw,
  RotateCw,
  Search,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Square,
  Sun,
  Terminal,
  Users,
  X,
  Zap,
} from 'lucide-react';
import { AuthViews } from './components/AuthViews';
import { LiveTelemetryChart, RadialGauge, Sparkline } from './components/Charts';
import { PluginSlotList } from './components/PluginSlot';
⋮----
import { parseRoute, pushRoute, type AppPageId, type ParsedRoute } from './router';
import type {
  ActiveSlotItem,
  AuditItem,
  HealthInfo,
  HostingPackage,
  LogLine,
  OverviewData,
  ServiceStatus,
  SystemMetrics,
  TelemetrySample,
  User,
} from './types';
⋮----
type PageId = AppPageId;
⋮----
function fmtGB(bytes: number): string
⋮----
function fmtRate(kbps: number): string
⋮----
function fmtUptime(sec: number, lang: string): string
⋮----
function calcStats(vals: number[])
⋮----
// Apply White-Label accent color if customized on user/reseller branding
⋮----
// Transient restart resilience
⋮----
const onPopState = () =>
⋮----
const onKeyDown = (e: KeyboardEvent) =>
⋮----
const runServiceAction = async (name: string, action: 'start' | 'stop' | 'restart') =>
⋮----
const handleImpersonate = async (targetId: string) =>
⋮----
const handleStopImpersonate = async () =>
⋮----
const handleLogout = async () =>
⋮----
const copyText = (key: string, val: string) =>
⋮----
const toggleLang = () =>
⋮----
const toggleTheme = () =>
⋮----
const goPage = (p: PageId, sub?: string, tab?: string, replace = false) =>
⋮----
v
⋮----
<button type="button" className=
⋮----
⋮----
onClick={() =>
⋮----
{/* Impersonation Security Banner (design-system.md §4) */}
⋮----
setProfileMenuOpen(false);
setQuickCreateOpen((v)
⋮----
title=
aria-label=
⋮----
setQuickCreateOpen(false);
setProfileMenuOpen((v)
⋮----
<button type="button" className="nav-item" onClick=
⋮----
void handleLogout();
⋮----
onRouteChange={(sub, tab) =>
⋮----
onTabChange=
⋮----
onImpersonate={(id) =>
⋮----
onTabChange={(tab) =>
⋮----
<button type="button" className="btn" onClick=
```
