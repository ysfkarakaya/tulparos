package modules

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// ReconcileItem compares what TulparOS DB believes vs actual OS/disk truth.
type ReconcileItem struct {
	Resource    string `json:"resource"`
	Category    string `json:"category"` // backup | runtime | domain | tunnel | webstack | limits
	PanelState  string `json:"panel_state"`
	ActualState string `json:"actual_state"`
	Status      string `json:"status"` // ok | drift | simulated | missing
	Detail      string `json:"detail,omitempty"`
}

// PlatformCapability reports honest platform & environment readiness per module.
type PlatformCapability struct {
	Module   string `json:"module"`
	Label    string `json:"label"`
	Status   string `json:"status"` // ready | needs_install | needs_config | simulated | unsupported
	Platform string `json:"platform"`
	Detail   string `json:"detail"`
}

// ReconcileSummary aggregates counts for the dashboard strip.
type ReconcileSummary struct {
	Total     int    `json:"total"`
	OK        int    `json:"ok"`
	Drift     int    `json:"drift"`
	Simulated int    `json:"simulated"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	Sandbox   bool   `json:"sandbox"`
	CheckedAt string `json:"checked_at"`
}

// SystemReconcileReport is returned by GET /api/v1/system/reconcile.
type SystemReconcileReport struct {
	Summary      ReconcileSummary     `json:"summary"`
	Checks       []ReconcileItem      `json:"checks"`
	Capabilities []PlatformCapability `json:"capabilities"`
}

// ReconcileInput carries runtime context from Server into the reconciler.
type ReconcileInput struct {
	Sandbox           bool
	SiteRouterRunning bool
	SiteRouterAddr    string
}

// ReconcileSystem compares Panel DB records against actual OS/disk state and builds the Platform Capability Matrix.
func (h *HostingService) ReconcileSystem(ctx context.Context, in ReconcileInput) (*SystemReconcileReport, error) {
	checks := []ReconcileItem{}

	// 1. Audit Backups: verify every 'completed' local archive actually exists and opens as a valid ZIP!
	if bRows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id, COALESCE(domain_name, 'panel-all'), engine, status, archive_path, size_mb
		FROM backups ORDER BY created_at DESC LIMIT 30
	`); err == nil {
		for bRows.Next() {
			var id, dom, engine, status, filePath string
			var szMB float64
			if bRows.Scan(&id, &dom, &engine, &status, &filePath, &szMB) == nil {
				if status != "completed" {
					checks = append(checks, ReconcileItem{
						Resource: "Backup: " + dom, Category: "backup",
						PanelState: status, ActualState: status, Status: "ok", Detail: engine,
					})
					continue
				}
				if engine == "restic" {
					if _, lErr := exec.LookPath("restic"); lErr == nil {
						checks = append(checks, ReconcileItem{
							Resource: "Backup: " + dom, Category: "backup",
							PanelState: "completed (restic)", ActualState: "restic available", Status: "ok", Detail: filePath,
						})
					} else {
						checks = append(checks, ReconcileItem{
							Resource: "Backup: " + dom, Category: "backup",
							PanelState: "completed (restic)", ActualState: "restic binary missing", Status: "drift", Detail: filePath,
						})
					}
					continue
				}
				if filePath == "" {
					checks = append(checks, ReconcileItem{
						Resource: "Backup: " + dom, Category: "backup",
						PanelState: "completed", ActualState: "no archive path", Status: "drift", Detail: id,
					})
					continue
				}
				if actualBytes, vErr := verifyZipArchive(filePath); vErr != nil {
					checks = append(checks, ReconcileItem{
						Resource: "Backup: " + dom, Category: "backup",
						PanelState: "completed", ActualState: "archive missing/corrupt", Status: "drift", Detail: vErr.Error(),
					})
				} else {
					checks = append(checks, ReconcileItem{
						Resource: "Backup: " + dom, Category: "backup",
						PanelState: "completed", ActualState: fmt.Sprintf("verified ZIP (%d B)", actualBytes),
						Status: "ok", Detail: filePath,
					})
				}
			}
		}
		_ = bRows.Close()
	}

	// 2. Audit Runtimes: verify every installed/simulated runtime binary strictly matches its channel!
	if rRows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id, engine, channel, status, install_path
		FROM runtimes WHERE status IN ('installed', 'update_available', 'simulated', 'failed')
		ORDER BY engine, channel DESC
	`); err == nil {
		for rRows.Next() {
			var id, engine, channel, status, installPath string
			if rRows.Scan(&id, &engine, &channel, &status, &installPath) == nil {
				ver := VerifyRuntimeBinaryForChannel(engine, channel, installPath, true)
				label := fmt.Sprintf("Runtime: %s %s", strings.ToUpper(engine), channel)
				if ver.Found {
					checks = append(checks, ReconcileItem{
						Resource: label, Category: "runtime",
						PanelState: status, ActualState: fmt.Sprintf("verified %s (%s)", ver.ActualVersion, ver.Source),
						Status: "ok", Detail: ver.BinaryPath,
					})
				} else if ver.MismatchVer != "" {
					checks = append(checks, ReconcileItem{
						Resource: label, Category: "runtime",
						PanelState: status, ActualState: "version mismatch: found " + ver.MismatchVer,
						Status: "drift", Detail: installPath,
					})
				} else if status == "simulated" {
					checks = append(checks, ReconcileItem{
						Resource: label, Category: "runtime",
						PanelState: "simulated", ActualState: "no matching binary (simulated)",
						Status: "simulated", Detail: installPath,
					})
				} else {
					checks = append(checks, ReconcileItem{
						Resource: label, Category: "runtime",
						PanelState: status, ActualState: "channel " + channel + " binary not found",
						Status: "drift", Detail: "Install matching " + engine + " " + channel + " binary",
					})
				}
			}
		}
		_ = rRows.Close()
	}

	// 3. Audit Domains: verify document_root exists on disk
	if dRows, err := h.store.Reader.QueryContext(ctx, `
		SELECT name, document_root, status FROM domains ORDER BY name ASC LIMIT 50
	`); err == nil {
		for dRows.Next() {
			var name, docRoot, status string
			if dRows.Scan(&name, &docRoot, &status) == nil {
				if st, sErr := os.Stat(docRoot); sErr == nil && st.IsDir() {
					checks = append(checks, ReconcileItem{
						Resource: "Domain: " + name, Category: "domain",
						PanelState: status, ActualState: "docroot exists", Status: "ok", Detail: docRoot,
					})
				} else {
					checks = append(checks, ReconcileItem{
						Resource: "Domain: " + name, Category: "domain",
						PanelState: status, ActualState: "docroot missing", Status: "drift", Detail: docRoot,
					})
				}
			}
		}
		_ = dRows.Close()
	}

	// 4. Audit Cloudflare Tunnels: DB running vs live cloudflared child process
	cfSt, _ := h.GetCloudflareStatus(ctx)
	if tRows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id, name, hostname, status FROM tunnels ORDER BY created_at DESC LIMIT 30
	`); err == nil {
		for tRows.Next() {
			var id, name, host, status string
			if tRows.Scan(&id, &name, &host, &status) == nil {
				label := fmt.Sprintf("Tunnel: %s (%s)", name, host)
				connState := ""
				if h.cfRunner != nil {
					connState = h.cfRunner.Status(id)
				}
				if status == "running" {
					if connState == "connected" {
						checks = append(checks, ReconcileItem{
							Resource: label, Category: "tunnel",
							PanelState: "running", ActualState: "cloudflared live (connected)",
							Status: "ok",
						})
					} else if connState == "sandbox_connected" || (cfSt != nil && !cfSt.LiveConnector) {
						checks = append(checks, ReconcileItem{
							Resource: label, Category: "tunnel",
							PanelState: "running", ActualState: "simulation mode",
							Status: "simulated", Detail: "Enable Live Connector in /tunnels to spawn cloudflared",
						})
					} else {
						checks = append(checks, ReconcileItem{
							Resource: label, Category: "tunnel",
							PanelState: "running", ActualState: "cloudflared process not running (" + connState + ")",
							Status: "drift", Detail: "Restart tunnel or install cloudflared binary",
						})
					}
				} else {
					checks = append(checks, ReconcileItem{
						Resource: label, Category: "tunnel",
						PanelState: status, ActualState: "stopped", Status: "ok",
					})
				}
			}
		}
		_ = tRows.Close()
	}

	// 5. Site Router check
	if in.SiteRouterRunning {
		checks = append(checks, ReconcileItem{
			Resource: "TulparOS Site Router", Category: "webstack",
			PanelState: "enabled", ActualState: "listening on " + in.SiteRouterAddr,
			Status: "ok",
		})
	} else {
		checks = append(checks, ReconcileItem{
			Resource: "TulparOS Site Router", Category: "webstack",
			PanelState: "disabled", ActualState: "stopped",
			Status: "simulated", Detail: "Can be enabled from /tunnels",
		})
	}

	// 6. Resource Limits check
	if rlRows, err := h.store.Reader.QueryContext(ctx, `
		SELECT u.username, rl.engine, rl.enforced, rl.ram_limit_mb
		FROM resource_limits rl JOIN users u ON u.id = rl.user_id
	`); err == nil {
		for rlRows.Next() {
			var uname, engine string
			var enforced, ramMB int
			if rlRows.Scan(&uname, &engine, &enforced, &ramMB) == nil {
				st := "ok"
				actual := fmt.Sprintf("enforced via %s (%d MB)", engine, ramMB)
				if enforced == 0 || engine == "sandbox-limiter" {
					st = "simulated"
					actual = fmt.Sprintf("simulated in sandbox (%d MB)", ramMB)
				}
				checks = append(checks, ReconcileItem{
					Resource: "Limits: " + uname, Category: "limits",
					PanelState: engine, ActualState: actual, Status: st,
				})
			}
		}
		_ = rlRows.Close()
	}

	// Build Platform Capability Matrix
	caps := h.buildPlatformCapabilities(ctx, in, cfSt)

	sum := ReconcileSummary{
		Total:     len(checks),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		Sandbox:   in.Sandbox,
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
	}
	for _, c := range checks {
		switch c.Status {
		case "ok":
			sum.OK++
		case "simulated":
			sum.Simulated++
		default:
			sum.Drift++
		}
	}

	return &SystemReconcileReport{
		Summary:      sum,
		Checks:       checks,
		Capabilities: caps,
	}, nil
}

func (h *HostingService) buildPlatformCapabilities(_ context.Context, in ReconcileInput, cfSt *CloudflareStatus) []PlatformCapability {
	plat := runtime.GOOS + "/" + runtime.GOARCH
	caps := []PlatformCapability{}

	// 1. Web Stack & Site Router
	if in.SiteRouterRunning {
		caps = append(caps, PlatformCapability{
			Module: "webstack", Label: "Web Router & Caddy", Status: "ready", Platform: plat,
			Detail: "Site Router active on " + in.SiteRouterAddr + " + Caddy Validate-Before-Reload wired",
		})
	} else if _, err := exec.LookPath("caddy"); err == nil {
		caps = append(caps, PlatformCapability{
			Module: "webstack", Label: "Web Router & Caddy", Status: "ready", Platform: plat,
			Detail: "Caddy binary detected in PATH",
		})
	} else {
		caps = append(caps, PlatformCapability{
			Module: "webstack", Label: "Web Router & Caddy", Status: "needs_config", Platform: plat,
			Detail: "Enable built-in Site Router or install Caddy binary",
		})
	}

	// 2. PHP Runtime
	if bin, ver, ok := VerifyRuntimeBinary("php", ""); ok {
		caps = append(caps, PlatformCapability{
			Module: "php", Label: "PHP Runtime Engine", Status: "ready", Platform: plat,
			Detail: ver + " (" + bin + ")",
		})
	} else {
		caps = append(caps, PlatformCapability{
			Module: "php", Label: "PHP Runtime Engine", Status: "needs_install", Platform: plat,
			Detail: "No verified php executable found on host",
		})
	}

	// 3. Git Auto-Deploy
	if p, err := exec.LookPath("git"); err == nil {
		caps = append(caps, PlatformCapability{
			Module: "git_deploy", Label: "Git Auto-Deploy", Status: "ready", Platform: plat,
			Detail: "Real git runner wired (" + p + ")",
		})
	} else {
		caps = append(caps, PlatformCapability{
			Module: "git_deploy", Label: "Git Auto-Deploy", Status: "needs_install", Platform: plat,
			Detail: "Install git CLI to enable live repository deploys",
		})
	}

	// 4. Backups (Local ZIP + Restic)
	if _, err := exec.LookPath("restic"); err == nil && strings.TrimSpace(os.Getenv("RESTIC_REPOSITORY")) != "" {
		caps = append(caps, PlatformCapability{
			Module: "backups", Label: "Backups (ZIP + Restic)", Status: "ready", Platform: plat,
			Detail: "Verified local ZIP + Restic remote repository active",
		})
	} else {
		caps = append(caps, PlatformCapability{
			Module: "backups", Label: "Backups (ZIP + Restic)", Status: "ready", Platform: plat,
			Detail: "Verified local ZIP + WAL SQLite snapshot ready (set RESTIC_REPOSITORY for S3/R2/SFTP)",
		})
	}

	// 5. Migration Importer
	caps = append(caps, PlatformCapability{
		Module: "migration", Label: "cPanel/Plesk Migration", Status: "ready", Platform: plat,
		Detail: "Streaming up to 1 GiB archive / 512 MiB per file with rollback & BIND DNS import",
	})

	// 6. Cloudflare Tunnel & DNS
	if cfSt != nil && cfSt.Connected && cfSt.LiveConnector && cfSt.Connector.BinaryAvailable {
		caps = append(caps, PlatformCapability{
			Module: "cloudflare", Label: "Cloudflare Tunnel & DNS", Status: "ready", Platform: plat,
			Detail: "API connected + Live cloudflared binary active",
		})
	} else if cfSt != nil && cfSt.Connected {
		caps = append(caps, PlatformCapability{
			Module: "cloudflare", Label: "Cloudflare Tunnel & DNS", Status: "simulated", Platform: plat,
			Detail: "API connected; cloudflared connector in simulation mode",
		})
	} else {
		caps = append(caps, PlatformCapability{
			Module: "cloudflare", Label: "Cloudflare Tunnel & DNS", Status: "needs_config", Platform: plat,
			Detail: "Connect a Cloudflare API token in /tunnels",
		})
	}

	// 7. OS Resource Isolation
	if in.Sandbox {
		caps = append(caps, PlatformCapability{
			Module: "resource_limits", Label: "OS Resource Isolation", Status: "simulated", Platform: plat,
			Detail: "Sandbox mode active — limits are recorded without touching host OS",
		})
	} else if runtime.GOOS == "windows" {
		caps = append(caps, PlatformCapability{
			Module: "resource_limits", Label: "OS Resource Isolation", Status: "ready", Platform: plat,
			Detail: "Windows Job Objects (Memory & Active Process limits)",
		})
	} else {
		caps = append(caps, PlatformCapability{
			Module: "resource_limits", Label: "OS Resource Isolation", Status: "ready", Platform: plat,
			Detail: "Linux systemd cgroups v2 slices (requires root)",
		})
	}

	// 8. WordPress Toolkit
	caps = append(caps, PlatformCapability{
		Module: "wordpress", Label: "WordPress Toolkit", Status: "ready", Platform: plat,
		Detail: "Downloads official wordpress.org/latest.zip + salted wp-config.php + staging rewrite",
	})

	// 9. Alerts & Webhooks
	caps = append(caps, PlatformCapability{
		Module: "alerts", Label: "Watchdog, Alerts & Webhooks", Status: "ready", Platform: plat,
		Detail: "Real HTTP HMAC-SHA256 webhook & alert dispatch + 30s service watchdog",
	})

	return caps
}
