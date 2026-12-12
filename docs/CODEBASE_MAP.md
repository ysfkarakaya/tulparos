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
cmd/
  tulpar/
    main.go
    service_other.go
    service_windows.go
internal/
  api/
    server_test.go
    server.go
  config/
    config.go
  db/
    migrations/
      001_init.sql
    db_test.go
    db.go
  installer/
    catalog.go
    catalog.lock.json
    cleanup_other.go
    cleanup_windows.go
    installer_test.go
    installer.go
    manifest.go
  metrics/
    collector.go
  osadapter/
    adapter_test.go
    adapter.go
    linux.go
    other.go
    sandbox.go
    windows.go
  secrets/
    vault_test.go
    vault.go
  supervisor/
    watchdog_test.go
    watchdog.go
  version/
    version.go
scripts/
  install.ps1
  install.sh
web/
  src/
    components/
      Charts.tsx
    locales/
      en.json
      tr.json
    styles/
      tokens.css
    App.tsx
    i18n.ts
    main.tsx
  embed.go
```

# Files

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

## File: internal/api/server_test.go
```go
package api
⋮----
import (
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
func TestHealthAndServiceEndpoints(t *testing.T)
⋮----
// 1. Check /api/v1/health
⋮----
var health map[string]any
⋮----
// 2. Check /api/v1/services and restart action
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
	"runtime"
	"strings"
	"time"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/tulparos/tulparos/internal/config"
	"github.com/tulparos/tulparos/internal/db"
	"github.com/tulparos/tulparos/internal/metrics"
	"github.com/tulparos/tulparos/internal/osadapter"
	"github.com/tulparos/tulparos/internal/secrets"
	"github.com/tulparos/tulparos/internal/version"
)
⋮----
// Server wires HTTP API routes, Vite dev proxy, and embedded SPA assets.
type Server struct {
	cfg       config.Config
	store     *db.Store
	vault     *secrets.Vault
	adapter   osadapter.OSAdapter
	collector *metrics.Collector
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
// UI serving: Vite proxy in dev mode when ViteURL is specified, otherwise embedded dist/.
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
// Award bonus when majority of services are healthy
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
		ID        int64  `json:"id"`
		Actor     string `json:"actor"`
		Action    string `json:"action"`
		Target    string `json:"target"`
		IPAddress string `json:"ip_address"`
		CreatedAt string `json:"created_at"`
	}
⋮----
var it auditItem
⋮----
func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request)
⋮----
func writeJSON(w http.ResponseWriter, status int, payload any)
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
	Host    string
	Port    int
	Dev     bool
	Sandbox bool
	DataDir string
	ViteURL string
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
    }
  }
}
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
// 5. Remove <TULPAR_ROOT>. On Windows, if running binary is inside absRoot, schedule delayed self-delete.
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
func (l *NativeAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error)
⋮----
// DiagnosePortConflict detects Ubuntu systemd-resolved Port 53 conflicts (plan.md §11.5 #4).
func (l *NativeAdapter) DiagnosePortConflict(ctx context.Context, port int) string
⋮----
func inferCategory(serviceName string) string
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
func (s *SandboxAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error)
⋮----
func (s *SandboxAdapter) DiagnosePortConflict(_ context.Context, _ int) string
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
func (w *NativeAdapter) CollectMetrics(ctx context.Context) (SystemMetrics, error)
⋮----
// DiagnosePortConflict detects Windows HTTP.sys (PID 4) or active process conflicts (plan.md §11.5 #4).
func (w *NativeAdapter) DiagnosePortConflict(ctx context.Context, port int) string
⋮----
func inferCategory(serviceName string) string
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
interface LiveTelemetryChartProps {
  timestamps: string[];
  series: ChartSeries[];
  yMax?: number;
  yUnit: string;
}
⋮----
const handleMouseMove = (e: React.MouseEvent<SVGSVGElement>) =>
⋮----
onMouseLeave=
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
    "resources": "RESOURCES",
    "files": "File Manager",
    "databases": "Databases",
    "mail": "Mail Server",
    "dns": "DNS Zones",
    "backups": "Backups",
    "admin": "ADMINISTRATION",
    "customers": "Resellers & Users",
    "services": "Services",
    "firewall": "Firewall",
    "plugins": "Plugins",
    "soon": "Phase 2–4"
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
    "resources": "KAYNAKLAR",
    "files": "Dosya Yöneticisi",
    "databases": "Veritabanları",
    "mail": "E-Posta",
    "dns": "DNS Bölgeleri",
    "backups": "Yedekler",
    "admin": "YÖNETİM",
    "customers": "Bayi & Müşteriler",
    "services": "Servisler",
    "firewall": "Güvenlik Duvarı",
    "plugins": "Eklentiler",
    "soon": "Faz 2–4"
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

## File: web/src/styles/tokens.css
```css
:root,
⋮----
[data-theme='light'] {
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
.breadcrumb {
⋮----
.breadcrumb strong {
⋮----
.cmd-trigger {
⋮----
.cmd-trigger:hover {
⋮----
.kbd {
⋮----
.topbar-actions {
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
.cmd-trigger {
⋮----
.cmd-trigger-text,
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
```

## File: web/src/App.tsx
```typescript
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Archive,
  Check,
  CheckCircle2,
  ChevronDown,
  Clock,
  Copy,
  Cpu,
  Database,
  FolderOpen,
  Globe,
  HardDrive,
  Layers,
  Mail,
  Menu,
  Moon,
  Network,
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
import { LiveTelemetryChart, RadialGauge, Sparkline } from './components/Charts';
⋮----
interface HealthInfo {
  status: string;
  product: string;
  version: string;
  mode: string;
  dev: boolean;
  sandbox: boolean;
  os: string;
  arch: string;
  db_status: string;
  vault_status: string;
  uptime_seconds: number;
  zero_telemetry: boolean;
}
⋮----
interface SystemMetrics {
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
interface TelemetrySample {
  timestamp: string;
  cpu_percent: number;
  mem_percent: number;
  disk_percent: number;
  net_rx_kbps: number;
  net_tx_kbps: number;
  panel_ram_mb: number;
}
⋮----
interface ServiceStatus {
  name: string;
  display_name: string;
  category: string;
  status: string;
  port?: number;
  managed: boolean;
  simulated: boolean;
}
⋮----
interface OverviewData {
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
interface AuditItem {
  id: number;
  actor: string;
  action: string;
  target: string;
  ip_address: string;
  created_at: string;
}
⋮----
interface LogLine {
  ts: string;
  level: string;
  msg: string;
}
⋮----
function fmtGB(bytes: number): string
⋮----
function fmtRate(kbps: number): string
⋮----
function fmtUptime(sec: number, lang: string): string
⋮----
function calcStats(vals: number[])
⋮----
// Transient restart resilience
⋮----
const onKeyDown = (e: KeyboardEvent) =>
⋮----
const runServiceAction = async (name: string, action: 'start' | 'stop' | 'restart') =>
⋮----
const copyText = (key: string, val: string) =>
⋮----
const toggleLang = () =>
⋮----
const toggleTheme = () =>
⋮----
const handleConsoleSubmit = (e: React.FormEvent) =>
⋮----
onClick=
aria-label=
⋮----
<button type="button" className="btn btn-icon" onClick=
⋮----
{/* 1. Server Identity + Service Health Strip */}
⋮----
title=
⋮----
{/* 2. 4 Precision Telemetry KPI Cards with Live Sparklines */}
⋮----
{/* 3. Hero Telemetry Area Chart + Security Advisor & Hosting Overview */}
⋮----
{/* 4. Bottom Operations Grid: Services Table + Live SQLite Audit Feed */}
⋮----
<button type="button" className="btn" onClick=
⋮----
{/* Docked Bottom Quick Console */}
⋮----
{/* Tabbed Service Inspector Slide-Over Drawer */}
⋮----
{/* Ctrl+K Command Palette Modal */}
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
