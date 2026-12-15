package webstack

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/auth"
	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/filemgr"
	"github.com/ysfkarakaya/tulparos/internal/netguard"
)

// SiteRouterStatus reports the live state of TulparOS's built-in multi-domain HTTP site router.
type SiteRouterStatus struct {
	Running        bool   `json:"running"`
	ListenHost     string `json:"listen_host"`
	ListenPort     int    `json:"listen_port"`
	ListenAddr     string `json:"listen_addr"`
	TargetURL      string `json:"target_url"`
	RequestsServed int64  `json:"requests_served"`
	LastError      string `json:"last_error,omitempty"`
}

// DomainLookupFunc fetches all configured domains for host-based routing.
type DomainLookupFunc func(ctx context.Context) ([]core.Domain, error)

// RedirectLookupFunc fetches active redirect rules for a matched domain.
type RedirectLookupFunc func(ctx context.Context, domainID string) ([]core.DomainRedirect, error)

// ProtectionLookupFunc fetches active HTTP Basic Auth rules for a matched domain.
type ProtectionLookupFunc func(ctx context.Context, domainID string) ([]core.DomainProtection, error)

// BrandLookupFunc resolves optional White-Label branding (BrandName, AccentColor) for a domain owner.
type BrandLookupFunc func(ctx context.Context, userID string) (brandName, accentColor string)

// OwnerRoleLookupFunc resolves the role ("admin", "reseller", "customer") of a domain's owner.
type OwnerRoleLookupFunc func(ctx context.Context, userID string) string

// WebmailRootLookupFunc returns an installed open-source webmail root directory (Roundcube/SnappyMail)
// when auto_subdomain is enabled and host matches webmail.<hosted-domain>.
type WebmailRootLookupFunc func(ctx context.Context, baseDomain string) (docRoot string, ok bool)

// PMARootLookupFunc returns the installed phpMyAdmin directory if available for pma.<domain>/phpmyadmin.<domain>.
type PMARootLookupFunc func(ctx context.Context) (docRoot string, ok bool)

// DomainLogEntry is a structured per-domain HTTP access/error log entry served to Domain Hub Live Logs.
type DomainLogEntry struct {
	Timestamp  string  `json:"timestamp"`
	Host       string  `json:"host"`
	Method     string  `json:"method"`
	Path       string  `json:"path"`
	Status     int     `json:"status"`
	DurationMs float64 `json:"duration_ms"`
	ClientIP   string  `json:"client_ip"`
	IsError    bool    `json:"is_error"`
	Message    string  `json:"message,omitempty"`
}

// DomainAnalyticsSummary aggregates live traffic, status breakdown, top error URLs, and top IPs.
type DomainAnalyticsSummary struct {
	TotalRequests int                `json:"total_requests"`
	Status2xx     int                `json:"status_2xx"`
	Status3xx     int                `json:"status_3xx"`
	Status4xx     int                `json:"status_4xx"`
	Status5xx     int                `json:"status_5xx"`
	AvgLatencyMs  float64            `json:"avg_latency_ms"`
	TopErrorPaths []AnalyticsCounter `json:"top_error_paths"`
	TopClientIPs  []AnalyticsCounter `json:"top_client_ips"`
}

// AnalyticsCounter is a key+count pair for top IPs or top error paths.
type AnalyticsCounter struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// SiteRouter is TulparOS's lightweight, zero-trace, toggleable multi-domain HTTP server.
// It binds strictly to 127.0.0.1:<port> (default 8088) so Cloudflare Tunnel or local preview
// can serve TulparOS domains live without conflicting with port 80 or installing OS services.
type SiteRouter struct {
	mu               sync.Mutex
	lookup           DomainLookupFunc
	redirectLookup   RedirectLookupFunc
	protectionLookup ProtectionLookupFunc
	brandLookup        BrandLookupFunc
	ownerRoleLookup    OwnerRoleLookupFunc
	webmailLookup      WebmailRootLookupFunc
	webmailPanelTarget string
	pmaLookup          PMARootLookupFunc
	runtimesDir        string
	srv              *http.Server
	ln               net.Listener
	running          bool
	host             string
	port             int
	lastErr          string
	reqs             atomic.Int64
	logs             []string
	entries          []DomainLogEntry
}

// NewSiteRouter constructs a new toggleable multi-domain SiteRouter.
func NewSiteRouter(lookup DomainLookupFunc, runtimesDir string) *SiteRouter {
	return &SiteRouter{
		lookup:      lookup,
		runtimesDir: runtimesDir,
		host:        "127.0.0.1",
		port:        8088,
	}
}

// SetRedirectLookup attaches a per-domain HTTP redirect rule provider.
func (r *SiteRouter) SetRedirectLookup(fn RedirectLookupFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.redirectLookup = fn
}

// SetProtectionLookup attaches a per-domain HTTP Basic Auth rule provider.
func (r *SiteRouter) SetProtectionLookup(fn ProtectionLookupFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.protectionLookup = fn
}

// SetBrandLookup attaches a White-Label branding provider for Maintenance & Unmapped pages.
func (r *SiteRouter) SetBrandLookup(fn BrandLookupFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.brandLookup = fn
}

// SetOwnerRoleLookup attaches a role resolver for domain owners.
func (r *SiteRouter) SetOwnerRoleLookup(fn OwnerRoleLookupFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ownerRoleLookup = fn
}

// SetWebmailRootLookup attaches a resolver for automatic webmail.<domain> hosting of Roundcube/SnappyMail.
func (r *SiteRouter) SetWebmailRootLookup(fn WebmailRootLookupFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.webmailLookup = fn
}

// SetWebmailPanelTarget sets the local TulparOS panel URL used to serve standalone /webmail on webmail.<domain>
// when no external PHP engine (Roundcube/SnappyMail) is active.
func (r *SiteRouter) SetWebmailPanelTarget(panelURL string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.webmailPanelTarget = strings.TrimRight(strings.TrimSpace(panelURL), "/")
}

// SetPMARootLookup attaches a resolver for automatic pma.<domain> / phpmyadmin.<domain> hosting.
func (r *SiteRouter) SetPMARootLookup(fn PMARootLookupFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pmaLookup = fn
}

func (r *SiteRouter) isAdminOwnedDomain(ctx context.Context, dom *core.Domain) bool {
	if dom == nil || strings.TrimSpace(dom.UserID) == "" {
		return false
	}
	r.mu.Lock()
	fn := r.ownerRoleLookup
	r.mu.Unlock()
	if fn == nil {
		return false
	}
	return fn(ctx, dom.UserID) == core.RoleAdmin
}

// DomainAnalytics computes live status breakdown, average latency, top error URLs, and top IPs for domainName.
func (r *SiteRouter) DomainAnalytics(domainName string) DomainAnalyticsSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	dn := strings.ToLower(strings.TrimSpace(domainName))
	var sum DomainAnalyticsSummary
	errPaths := map[string]int{}
	ipHits := map[string]int{}
	var totalMs float64

	for _, e := range r.entries {
		eNoWWW := strings.TrimPrefix(strings.ToLower(e.Host), "www.")
		if dn != "" && eNoWWW != dn {
			continue
		}
		sum.TotalRequests++
		totalMs += e.DurationMs
		switch {
		case e.Status >= 500:
			sum.Status5xx++
			errPaths[fmt.Sprintf("%d %s", e.Status, e.Path)]++
		case e.Status >= 400:
			sum.Status4xx++
			errPaths[fmt.Sprintf("%d %s", e.Status, e.Path)]++
		case e.Status >= 300:
			sum.Status3xx++
		default:
			sum.Status2xx++
		}
		if e.ClientIP != "" {
			ipHits[e.ClientIP]++
		}
	}
	if sum.TotalRequests > 0 {
		sum.AvgLatencyMs = totalMs / float64(sum.TotalRequests)
	}
	sum.TopErrorPaths = topCounters(errPaths, 8)
	sum.TopClientIPs = topCounters(ipHits, 8)
	return sum
}

func topCounters(m map[string]int, limit int) []AnalyticsCounter {
	out := make([]AnalyticsCounter, 0, len(m))
	for k, v := range m {
		out = append(out, AnalyticsCounter{Key: k, Count: v})
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].Count > out[i].Count {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// DomainLogs returns structured access/error logs filtered for domainName (newest first).
func (r *SiteRouter) DomainLogs(domainName string, errorsOnly bool) []DomainLogEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	dn := strings.ToLower(strings.TrimSpace(domainName))
	out := make([]DomainLogEntry, 0, 64)
	for i := len(r.entries) - 1; i >= 0; i-- {
		e := r.entries[i]
		eNoWWW := strings.TrimPrefix(strings.ToLower(e.Host), "www.")
		if dn != "" && eNoWWW != dn {
			continue
		}
		if errorsOnly && !e.IsError {
			continue
		}
		out = append(out, e)
		if len(out) >= 150 {
			break
		}
	}
	return out
}

// Start binds 127.0.0.1:<port> and starts serving all TulparOS domains by Host header.
func (r *SiteRouter) Start(host string, port int) error {
	if strings.TrimSpace(host) == "" {
		host = "127.0.0.1"
	}
	if port < 1 || port > 65535 {
		port = 8088
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.running && r.host == host && r.port == port {
		return nil
	}
	r.stopLocked()

	addr := fmt.Sprintf("%s:%d", host, port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		r.lastErr = err.Error()
		return fmt.Errorf("site router cannot listen on %s: %w", addr, err)
	}

	srv := &http.Server{
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}
	r.srv = srv
	r.ln = ln
	r.host = host
	r.port = port
	r.running = true
	r.lastErr = ""
	r.appendLogLocked(fmt.Sprintf("[%s] TulparOS Site Router started on http://%s", time.Now().Format("15:04:05"), addr))

	go func(s *http.Server, l net.Listener) {
		if err := s.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			r.mu.Lock()
			if r.srv == s {
				r.running = false
				r.lastErr = err.Error()
				r.appendLogLocked(fmt.Sprintf("[%s] Site Router stopped with error: %v", time.Now().Format("15:04:05"), err))
			}
			r.mu.Unlock()
		}
	}(srv, ln)

	return nil
}

// Stop gracefully shuts down the SiteRouter listener immediately.
func (r *SiteRouter) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopLocked()
}

func (r *SiteRouter) stopLocked() {
	if r.srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = r.srv.Shutdown(ctx)
		cancel()
		r.srv = nil
	}
	if r.ln != nil {
		_ = r.ln.Close()
		r.ln = nil
	}
	if r.running {
		r.appendLogLocked(fmt.Sprintf("[%s] TulparOS Site Router stopped", time.Now().Format("15:04:05")))
	}
	r.running = false
}

// Status returns current listener metadata and hit count.
func (r *SiteRouter) Status() SiteRouterStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	addr := fmt.Sprintf("%s:%d", r.host, r.port)
	return SiteRouterStatus{
		Running:        r.running,
		ListenHost:     r.host,
		ListenPort:     r.port,
		ListenAddr:     addr,
		TargetURL:      "http://" + addr,
		RequestsServed: r.reqs.Load(),
		LastError:      r.lastErr,
	}
}

// Logs returns the most recent HTTP access log entries.
func (r *SiteRouter) Logs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.logs) == 0 {
		return []string{"Henüz Site Router trafik kaydı yok."}
	}
	out := make([]string, len(r.logs))
	copy(out, r.logs)
	return out
}

func (r *SiteRouter) appendLogLocked(line string) {
	r.logs = append(r.logs, line)
	if len(r.logs) > 80 {
		r.logs = r.logs[len(r.logs)-80:]
	}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (w *statusRecorder) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// ServeHTTP routes incoming HTTP requests to the matching TulparOS domain.
func (r *SiteRouter) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	start := time.Now()
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	rec.Header().Set("X-Powered-By", "TulparOS")

	host := req.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.ToLower(strings.TrimSpace(host))
	hostNoWWW := strings.TrimPrefix(host, "www.")

	clientIP := routerClientIP(req)

	defer func() {
		r.reqs.Add(1)
		dur := time.Since(start)
		line := fmt.Sprintf("[%s] %s %s%s -> %d (%s)",
			time.Now().Format("15:04:05"), req.Method, host, req.URL.Path, rec.status, dur.Round(time.Microsecond))
		entry := DomainLogEntry{
			Timestamp:  time.Now().UTC().Format(time.RFC3339),
			Host:       host,
			Method:     req.Method,
			Path:       req.URL.Path,
			Status:     rec.status,
			DurationMs: float64(dur.Microseconds()) / 1000.0,
			ClientIP:   clientIP,
			IsError:    rec.status >= 400,
		}
		r.mu.Lock()
		r.appendLogLocked(line)
		r.entries = append(r.entries, entry)
		if len(r.entries) > 400 {
			r.entries = r.entries[len(r.entries)-400:]
		}
		r.mu.Unlock()
	}()

	domains, err := r.lookup(req.Context())
	if err != nil {
		http.Error(rec, "TulparOS Site Router: domain lookup failed", http.StatusInternalServerError)
		return
	}

	var matched *core.Domain
	for i := range domains {
		dn := strings.ToLower(strings.TrimSpace(domains[i].Name))
		if dn == hostNoWWW {
			matched = &domains[i]
		}
		if dn == host {
			matched = &domains[i]
			break
		}
	}

	if matched == nil && strings.HasPrefix(host, "webmail.") {
		baseDomain := strings.TrimPrefix(host, "webmail.")
		r.mu.Lock()
		wmLookup := r.webmailLookup
		panelTarget := r.webmailPanelTarget
		r.mu.Unlock()
		if baseDomain != "" {
			for i := range domains {
				if strings.EqualFold(strings.TrimSpace(domains[i].Name), baseDomain) {
					if wmLookup != nil {
						if wmRoot, ok := wmLookup(req.Context(), baseDomain); ok && wmRoot != "" {
							matched = &core.Domain{
								ID:              "webmail-" + domains[i].ID,
								UserID:          "admin",
								Name:            host,
								RuntimeType:     "php",
								RuntimeVersion:  "8.3",
								DocumentRoot:    wmRoot,
								SecurityHeaders: true,
							}
							break
						}
					}
					// Built-in standalone Webmail proxy: ONLY expose /webmail, /assets/*, /favicon*, and /api/v1/wm-client/*
					if panelTarget != "" {
						if targetURL, pErr := url.Parse(panelTarget); pErr == nil {
							p := req.URL.Path
							allowed := p == "/" || p == "/webmail" || strings.HasPrefix(p, "/webmail/") ||
								strings.HasPrefix(p, "/assets/") || strings.HasPrefix(p, "/api/v1/wm-client/") ||
								p == "/favicon.png" || p == "/favicon.ico"
							if !allowed {
								http.NotFound(rec, req)
								return
							}
							if p == "/" {
								req.URL.Path = "/webmail"
							}
							proxy := httputil.NewSingleHostReverseProxy(targetURL)
							proxy.ServeHTTP(rec, req)
							return
						}
					}
				}
			}
		}
	}

	if matched == nil && (req.URL.Path == "/phpmyadmin" || strings.HasPrefix(req.URL.Path, "/phpmyadmin/")) {
		r.mu.Lock()
		pLookup := r.pmaLookup
		r.mu.Unlock()
		if pLookup != nil {
			if pmaRoot, ok := pLookup(req.Context()); ok && pmaRoot != "" {
				if req.URL.Path == "/phpmyadmin" {
					target := "/phpmyadmin/"
					if req.URL.RawQuery != "" {
						target += "?" + req.URL.RawQuery
					}
					http.Redirect(rec, req, target, http.StatusMovedPermanently)
					return
				}
				cloned := req.Clone(req.Context())
				u2 := *req.URL
				u2.Path = strings.TrimPrefix(req.URL.Path, "/phpmyadmin")
				if u2.Path == "" {
					u2.Path = "/"
				}
				cloned.URL = &u2
				pmaDom := &core.Domain{
					ID:              "pma-local",
					UserID:          "admin",
					Name:            host,
					RuntimeType:     "php",
					RuntimeVersion:  "8.3",
					DocumentRoot:    pmaRoot,
					SecurityHeaders: true,
				}
				r.serveDocumentRoot(rec, cloned, pmaDom, true)
				return
			}
		}
	}

	if matched == nil && (strings.HasPrefix(host, "pma.") || strings.HasPrefix(host, "phpmyadmin.")) {
		baseDomain := strings.TrimPrefix(strings.TrimPrefix(host, "phpmyadmin."), "pma.")
		r.mu.Lock()
		pLookup := r.pmaLookup
		r.mu.Unlock()
		if pLookup != nil && baseDomain != "" {
			for i := range domains {
				if strings.EqualFold(strings.TrimSpace(domains[i].Name), baseDomain) {
					if pmaRoot, ok := pLookup(req.Context()); ok && pmaRoot != "" {
						matched = &core.Domain{
							ID:              "pma-" + domains[i].ID,
							UserID:          "admin",
							Name:            host,
							RuntimeType:     "php",
							RuntimeVersion:  "8.3",
							DocumentRoot:    pmaRoot,
							SecurityHeaders: true,
						}
						break
					}
				}
			}
		}
	}

	if matched == nil {
		r.serveUnmappedHostPage(rec, host)
		return
	}

	if matched.IsPreview {
		rec.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}

	if matched.SecurityHeaders {
		rec.Header().Set("X-Frame-Options", "SAMEORIGIN")
		rec.Header().Set("X-Content-Type-Options", "nosniff")
		rec.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	}

	// 1. Per-domain IP Blocker enforcement
	if strings.TrimSpace(matched.BlockedIPsCSV) != "" && ipMatchesCSV(clientIP, matched.BlockedIPsCSV) {
		rec.Header().Set("Content-Type", "text/plain; charset=utf-8")
		rec.WriteHeader(http.StatusForbidden)
		_, _ = rec.Write([]byte("403 Forbidden — Access denied by domain IP policy"))
		return
	}

	// 2. Per-domain HTTP Basic Auth Directory/Site Protection
	r.mu.Lock()
	protLookup := r.protectionLookup
	rdLookup := r.redirectLookup
	r.mu.Unlock()
	if protLookup != nil {
		if prots, pErr := protLookup(req.Context(), matched.ID); pErr == nil && len(prots) > 0 {
			var matchedRules []core.DomainProtection
			for _, pr := range prots {
				if !pr.Enabled {
					continue
				}
				if pathMatchesPrefix(req.URL.Path, pr.PathPrefix) {
					matchedRules = append(matchedRules, pr)
				}
			}
			if len(matchedRules) > 0 {
				u, pw, hasAuth := req.BasicAuth()
				authorized := false
				if hasAuth {
					for _, pr := range matchedRules {
						if pr.Username == u && auth.VerifyPassword(pw, pr.PasswordHash) {
							authorized = true
							break
						}
					}
				}
				if !authorized {
					realm := matchedRules[0].Realm
					if realm == "" {
						realm = "Protected Area"
					}
					rec.Header().Set("WWW-Authenticate", fmt.Sprintf(`Basic realm="%s"`, strings.ReplaceAll(realm, `"`, "")))
					http.Error(rec, "401 Unauthorized", http.StatusUnauthorized)
					return
				}
			}
		}
	}

	// 3. Check active per-domain 301/302 redirect rules
	if rdLookup != nil {
		if rules, rErr := rdLookup(req.Context(), matched.ID); rErr == nil {
			for _, rule := range rules {
				if !rule.Enabled {
					continue
				}
				if rule.SourcePath == "/*" || rule.SourcePath == req.URL.Path || (strings.HasSuffix(rule.SourcePath, "/*") && strings.HasPrefix(req.URL.Path, strings.TrimSuffix(rule.SourcePath, "*"))) {
					code := rule.StatusCode
					if code != 301 && code != 302 && code != 307 && code != 308 {
						code = http.StatusMovedPermanently
					}
					http.Redirect(rec, req, rule.TargetURL, code)
					return
				}
			}
		}
	}

	if matched.MaintenanceMode {
		brandName, brandAccent := "TulparOS", "#0ea5e9"
		r.mu.Lock()
		bLookup := r.brandLookup
		r.mu.Unlock()
		if bLookup != nil {
			if bn, ba := bLookup(req.Context(), matched.UserID); bn != "" {
				brandName = bn
				if ba != "" {
					brandAccent = ba
				}
			}
		}
		mTitle := strings.TrimSpace(matched.MaintenanceTitle)
		if mTitle == "" {
			mTitle = matched.Name + " — Bakım Modu"
		}
		mMsg := strings.TrimSpace(matched.MaintenanceMessage)
		if mMsg == "" {
			mMsg = "Bu site şu anda kısa süreli bakım çalışması nedeniyle geçici olarak kapalıdır."
		}
		rec.Header().Set("Content-Type", "text/html; charset=utf-8")
		rec.WriteHeader(http.StatusServiceUnavailable)
		_, _ = fmt.Fprintf(rec, `<!doctype html><html lang="tr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title><style>body{font-family:system-ui,sans-serif;background:#070a10;color:#e2e8f0;display:grid;place-items:center;min-height:100vh;margin:0;padding:20px}main{max-width:480px;width:100%%;padding:32px;border:1px solid #242b38;border-top:3px solid %s;border-radius:14px;background:#10141c;text-align:center}h1{margin:0 0 10px;font-size:21px}p{color:#94a3b8;font-size:14px;line-height:1.65;margin:0}footer{margin-top:18px;font-size:11.5px;color:#64748b}</style></head><body><main><h1>%s</h1><p>%s</p><footer>Powered by %s</footer></main></body></html>`,
			html.EscapeString(mTitle), html.EscapeString(brandAccent), html.EscapeString(mTitle), html.EscapeString(mMsg), html.EscapeString(brandName))
		return
	}

	isAdminOwner := r.isAdminOwnedDomain(req.Context(), matched)

	// Reverse proxy for proxy / node / python apps (SSRF protected)
	if (matched.RuntimeType == "proxy" || matched.RuntimeType == "node" || matched.RuntimeType == "python") && strings.TrimSpace(matched.ProxyTarget) != "" {
		targetURL, vErr := netguard.ValidateOutboundURL(matched.ProxyTarget, isAdminOwner)
		if vErr != nil {
			http.Error(rec, "403 Forbidden — Upstream proxy target blocked by SSRF policy", http.StatusForbidden)
			return
		}
		proxy := httputil.NewSingleHostReverseProxy(targetURL)
		proxy.Transport = netguard.NewSafeTransport(isAdminOwner)
		proxy.ErrorHandler = func(pw http.ResponseWriter, _ *http.Request, perr error) {
			pw.Header().Set("Content-Type", "text/html; charset=utf-8")
			pw.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprintf(pw, "<h3>TulparOS Upstream Unreachable</h3><p>%s (%s)</p>", html.EscapeString(matched.ProxyTarget), html.EscapeString(perr.Error()))
		}
		proxy.ServeHTTP(rec, req)
		return
	}

	r.serveDocumentRoot(rec, req, matched, isAdminOwner)
}

func (r *SiteRouter) serveDocumentRoot(w http.ResponseWriter, req *http.Request, dom *core.Domain, isAdminOwner bool) {
	rootAbs, err := filepath.Abs(dom.EffectiveDocumentRoot())
	if err != nil {
		http.Error(w, "Invalid document root", http.StatusInternalServerError)
		return
	}

	cleanPath := filepath.Clean("/" + req.URL.Path)
	rel := strings.TrimPrefix(cleanPath, string(filepath.Separator))
	rel = strings.TrimPrefix(rel, "/")

	// Strict path traversal + symlink containment check (blocks external and dangling symlinks)
	target, err := filemgr.SafeJoin(rootAbs, rel)
	if err != nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	info, err := os.Stat(target)
	if err == nil && info.IsDir() {
		// Resolve directory index: prefer index.php for PHP domains when present, else index.html
		candidates := []string{"index.html", "index.htm"}
		if dom.RuntimeType == "php" {
			candidates = []string{"index.php", "index.html", "index.htm"}
		}
		found := ""
		for _, c := range candidates {
			candRel := c
			if rel != "" && rel != "." {
				candRel = rel + "/" + c
			}
			candPath, sJoinErr := filemgr.SafeJoin(rootAbs, candRel)
			if sJoinErr != nil {
				continue
			}
			if st, sErr := os.Stat(candPath); sErr == nil && !st.IsDir() {
				found = candPath
				break
			}
		}
		if found == "" {
			http.NotFound(w, req)
			return
		}
		target = found
	} else if err != nil {
		// Front-controller fallback: index.php for PHP apps (WordPress/Laravel pretty URLs) or index.html for SPAs
		if dom.RuntimeType == "php" {
			if idx, idxErr := filemgr.SafeJoin(rootAbs, "index.php"); idxErr == nil {
				if st, iErr := os.Stat(idx); iErr == nil && !st.IsDir() {
					if !isAdminOwner {
						http.Error(w, "403 Forbidden — PHP execution via built-in SiteRouter is restricted to admin-owned domains until per-tenant OS user / PHP-FPM isolation is enabled", http.StatusForbidden)
						return
					}
					if phpBin, isCGI, ok := resolvePHP(req.Context(), r.runtimesDir, dom.RuntimeVersion, false); ok {
						r.execPHPFile(w, req, phpBin, isCGI, rootAbs, idx, dom.PHPSettings)
						return
					}
				}
			}
		}
		if dom.RuntimeType == "static" {
			if idx, idxErr := filemgr.SafeJoin(rootAbs, "index.html"); idxErr == nil {
				if st, iErr := os.Stat(idx); iErr == nil && !st.IsDir() {
					http.ServeFile(w, req, idx)
					return
				}
			}
		}
		http.NotFound(w, req)
		return
	}

	// Dynamic PHP execution if requested file is .php and PHP runtime domain
	if dom.RuntimeType == "php" && strings.EqualFold(filepath.Ext(target), ".php") {
		if !isAdminOwner {
			http.Error(w, "403 Forbidden — PHP execution via built-in SiteRouter is restricted to admin-owned domains until per-tenant OS user / PHP-FPM isolation is enabled", http.StatusForbidden)
			return
		}
		if phpBin, isCGI, ok := resolvePHP(req.Context(), r.runtimesDir, dom.RuntimeVersion, false); ok {
			r.execPHPFile(w, req, phpBin, isCGI, rootAbs, target, dom.PHPSettings)
			return
		}
		http.Error(w, "Selected PHP runtime is not available", http.StatusServiceUnavailable)
		return
	}

	http.ServeFile(w, req, target)
}

var (
	validPHPSizeRe     = regexp.MustCompile(`^[0-9]{1,5}[KMGkmg]?$`)
	validPHPTimezoneRe = regexp.MustCompile(`^[A-Za-z0-9_/+.-]{1,64}$`)
)

func minimalPHPEnv() []string {
	env := []string{}
	for _, k := range []string{"PATH", "TMP", "TEMP", "TMPDIR", "SYSTEMROOT", "WINDIR"} {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func (r *SiteRouter) execPHPFile(w http.ResponseWriter, req *http.Request, phpBin string, isCGI bool, docRoot, scriptPath string, phpCfg core.DomainPHPSettings) {
	timeoutSec := 15
	if phpCfg.MaxExecutionTime > 15 && phpCfg.MaxExecutionTime <= 120 {
		timeoutSec = phpCfg.MaxExecutionTime
	}
	ctx, cancel := context.WithTimeout(req.Context(), time.Duration(timeoutSec)*time.Second)
	defer cancel()

	args := []string{}
	if isFrankenPHP(phpBin) {
		args = append(args, "php-cli")
	}
	args = append(args, "-d", "expose_php=0")
	if docRoot != "" {
		openBase := docRoot + string(os.PathListSeparator) + os.TempDir()
		args = append(args, "-d", "open_basedir="+openBase)
	}
	if dis := effectivePHPDisableFunctions(); dis != "" {
		args = append(args, "-d", "disable_functions="+dis)
	}
	if validPHPSizeRe.MatchString(strings.TrimSpace(phpCfg.MemoryLimit)) {
		args = append(args, "-d", "memory_limit="+strings.TrimSpace(phpCfg.MemoryLimit))
	}
	if validPHPSizeRe.MatchString(strings.TrimSpace(phpCfg.UploadMaxFilesize)) {
		args = append(args, "-d", "upload_max_filesize="+strings.TrimSpace(phpCfg.UploadMaxFilesize))
	}
	if validPHPSizeRe.MatchString(strings.TrimSpace(phpCfg.PostMaxSize)) {
		args = append(args, "-d", "post_max_size="+strings.TrimSpace(phpCfg.PostMaxSize))
	}
	if phpCfg.MaxExecutionTime > 0 && phpCfg.MaxExecutionTime <= 120 {
		args = append(args, "-d", fmt.Sprintf("max_execution_time=%d", phpCfg.MaxExecutionTime))
	}
	if phpCfg.MaxInputVars > 0 && phpCfg.MaxInputVars <= 100000 {
		args = append(args, "-d", fmt.Sprintf("max_input_vars=%d", phpCfg.MaxInputVars))
	}
	if phpCfg.DisplayErrors {
		args = append(args, "-d", "display_errors=1")
	} else {
		args = append(args, "-d", "display_errors=0")
	}
	if validPHPTimezoneRe.MatchString(strings.TrimSpace(phpCfg.Timezone)) {
		args = append(args, "-d", "date.timezone="+strings.TrimSpace(phpCfg.Timezone))
	}
	if !isCGI {
		args = append(args, "-f", scriptPath)
	}

	cmd := exec.CommandContext(ctx, phpBin, args...)
	cmd.Dir = filepath.Dir(scriptPath)

	env := minimalPHPEnv()
	hostOnly := req.Host
	portStr := strconv.Itoa(r.port)
	if h, p, err := net.SplitHostPort(req.Host); err == nil {
		hostOnly = h
		portStr = p
	}
	var bodyBytes []byte
	if isCGI && req.Body != nil {
		bodyBytes, _ = io.ReadAll(io.LimitReader(req.Body, 10<<20))
		cmd.Stdin = bytes.NewReader(bodyBytes)
	}
	env = append(env,
		"REDIRECT_STATUS=200",
		"GATEWAY_INTERFACE=CGI/1.1",
		"SERVER_PROTOCOL="+req.Proto,
		"REQUEST_METHOD="+req.Method,
		"REQUEST_URI="+req.URL.RequestURI(),
		"QUERY_STRING="+req.URL.RawQuery,
		"SCRIPT_FILENAME="+scriptPath,
		"SCRIPT_NAME="+req.URL.Path,
		"DOCUMENT_ROOT="+docRoot,
		"SERVER_NAME="+hostOnly,
		"SERVER_PORT="+portStr,
		"REMOTE_ADDR="+routerClientIP(req),
		"CONTENT_TYPE="+req.Header.Get("Content-Type"),
		"CONTENT_LENGTH="+strconv.Itoa(len(bodyBytes)),
		"HTTP_HOST="+req.Host,
		"HTTP_COOKIE="+req.Header.Get("Cookie"),
		"HTTP_USER_AGENT="+req.Header.Get("User-Agent"),
		"HTTP_ACCEPT="+req.Header.Get("Accept"),
		"HTTP_REFERER="+req.Header.Get("Referer"),
	)
	cmd.Env = env

	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("PHP Execution Error:\n" + errBuf.String() + "\n" + err.Error()))
		return
	}

	rawOut := out.Bytes()
	if isCGI {
		writeCGIResponse(w, rawOut)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(rawOut)
}

func writeCGIResponse(w http.ResponseWriter, raw []byte) {
	sep := []byte("\r\n\r\n")
	idx := bytes.Index(raw, sep)
	if idx < 0 {
		sep = []byte("\n\n")
		idx = bytes.Index(raw, sep)
	}
	if idx < 0 {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(raw)
		return
	}
	hdrBytes := raw[:idx]
	body := raw[idx+len(sep):]
	statusCode := http.StatusOK
	hasContentType := false

	sc := bufio.NewScanner(bytes.NewReader(hdrBytes))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if strings.EqualFold(k, "Status") {
			if fields := strings.Fields(v); len(fields) > 0 {
				if code, err := strconv.Atoi(fields[0]); err == nil && code >= 100 && code <= 599 {
					statusCode = code
				}
			}
			continue
		}
		if strings.EqualFold(k, "Content-Type") {
			hasContentType = true
		}
		w.Header().Add(k, v)
	}
	if !hasContentType {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	w.WriteHeader(statusCode)
	_, _ = w.Write(body)
}

func (r *SiteRouter) serveUnmappedHostPage(w http.ResponseWriter, host string) {
	brandName := ""
	r.mu.Lock()
	bLookup := r.brandLookup
	r.mu.Unlock()
	if bLookup != nil {
		brandName, _ = bLookup(context.Background(), "")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(core.RenderUnmappedHostPage(host, brandName)))
}

var siteRouterCloudflareCIDRs = func() []*net.IPNet {
	raw := []string{
		"173.245.48.0/20", "103.21.244.0/22", "103.22.200.0/22", "103.31.4.0/22",
		"141.101.64.0/18", "108.162.192.0/18", "190.93.240.0/20", "188.114.96.0/20",
		"197.234.240.0/22", "198.41.128.0/17", "162.158.0.0/15", "104.16.0.0/13",
		"104.24.0.0/14", "172.64.0.0/13", "131.0.72.0/22",
		"2400:cb00::/32", "2606:4700::/32", "2803:f800::/32", "2405:b500::/32",
		"2405:8100::/32", "2a06:98c0::/29", "2c0f:f248::/32",
	}
	out := make([]*net.IPNet, 0, len(raw))
	for _, c := range raw {
		if _, n, err := net.ParseCIDR(c); err == nil {
			out = append(out, n)
		}
	}
	return out
}()

func isRouterTrustedProxy(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, cidr := range siteRouterCloudflareCIDRs {
		if cidr.Contains(ip) {
			return true
		}
	}
	if extra := strings.TrimSpace(os.Getenv("TULPAR_TRUSTED_PROXIES")); extra != "" {
		for _, entry := range strings.Split(extra, ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if strings.Contains(entry, "/") {
				if _, cidr, err := net.ParseCIDR(entry); err == nil && cidr.Contains(ip) {
					return true
				}
			} else if p := net.ParseIP(entry); p != nil && p.Equal(ip) {
				return true
			}
		}
	}
	return false
}

func routerClientIP(req *http.Request) string {
	rawPeer := strings.TrimSpace(req.RemoteAddr)
	if h, _, err := net.SplitHostPort(rawPeer); err == nil && h != "" {
		rawPeer = h
	}
	peer := net.ParseIP(strings.Trim(rawPeer, "[]"))
	if isRouterTrustedProxy(peer) {
		if cf := strings.TrimSpace(req.Header.Get("CF-Connecting-IP")); cf != "" {
			if parsed := net.ParseIP(cf); parsed != nil {
				return parsed.String()
			}
		}
		if xff := strings.TrimSpace(req.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			var fallback net.IP
			for i := len(parts) - 1; i >= 0; i-- {
				candidate := net.ParseIP(strings.TrimSpace(parts[i]))
				if candidate == nil {
					continue
				}
				fallback = candidate
				if !isRouterTrustedProxy(candidate) {
					return candidate.String()
				}
			}
			if fallback != nil {
				return fallback.String()
			}
		}
	}
	if peer != nil {
		return peer.String()
	}
	return rawPeer
}

func ipMatchesCSV(clientIP, csv string) bool {
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	for _, raw := range strings.Split(csv, ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if _, cidr, err := net.ParseCIDR(entry); err == nil && ip != nil && cidr.Contains(ip) {
				return true
			}
		} else if strings.EqualFold(entry, strings.TrimSpace(clientIP)) {
			return true
		}
	}
	return false
}

func pathMatchesPrefix(reqPath, prefix string) bool {
	p := strings.TrimSpace(prefix)
	if p == "" || p == "/" {
		return true
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = strings.TrimRight(p, "/")
	return reqPath == p || strings.HasPrefix(reqPath, p+"/")
}
