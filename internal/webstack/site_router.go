package webstack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tulparos/tulparos/internal/auth"
	"github.com/tulparos/tulparos/internal/core"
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

// SiteRouter is TulparOS's lightweight, zero-trace, toggleable multi-domain HTTP server.
// It binds strictly to 127.0.0.1:<port> (default 8088) so Cloudflare Tunnel or local preview
// can serve TulparOS domains live without conflicting with port 80 or installing OS services.
type SiteRouter struct {
	mu               sync.Mutex
	lookup           DomainLookupFunc
	redirectLookup   RedirectLookupFunc
	protectionLookup ProtectionLookupFunc
	runtimesDir      string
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
		if dn == host || dn == hostNoWWW {
			matched = &domains[i]
			break
		}
	}

	if matched == nil {
		r.serveStatusPage(rec, host, domains)
		return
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
		_, _ = fmt.Fprintf(rec, `<!doctype html><html lang="tr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%s</title><style>body{font-family:system-ui,sans-serif;background:#0b0d11;color:#e2e8f0;display:grid;place-items:center;min-height:100vh;margin:0}main{max-width:460px;padding:30px;border:1px solid #242b38;border-radius:12px;background:#12161f;text-align:center}h1{margin:0 0 10px;font-size:20px}p{color:#94a3b8;font-size:14px;line-height:1.6;margin:0}</style></head><body><main><h1>%s</h1><p>%s</p></main></body></html>`,
			html.EscapeString(mTitle), html.EscapeString(mTitle), html.EscapeString(mMsg))
		return
	}

	// Reverse proxy for proxy / node / python apps
	if (matched.RuntimeType == "proxy" || matched.RuntimeType == "node" || matched.RuntimeType == "python") && strings.TrimSpace(matched.ProxyTarget) != "" {
		if targetURL, pErr := url.Parse(strings.TrimSpace(matched.ProxyTarget)); pErr == nil && targetURL.Scheme != "" && targetURL.Host != "" {
			proxy := httputil.NewSingleHostReverseProxy(targetURL)
			proxy.ErrorHandler = func(pw http.ResponseWriter, _ *http.Request, perr error) {
				pw.Header().Set("Content-Type", "text/html; charset=utf-8")
				pw.WriteHeader(http.StatusBadGateway)
				_, _ = fmt.Fprintf(pw, "<h3>TulparOS Upstream Unreachable</h3><p>%s (%s)</p>", html.EscapeString(matched.ProxyTarget), html.EscapeString(perr.Error()))
			}
			proxy.ServeHTTP(rec, req)
			return
		}
	}

	r.serveDocumentRoot(rec, req, matched)
}

func (r *SiteRouter) serveDocumentRoot(w http.ResponseWriter, req *http.Request, dom *core.Domain) {
	rootAbs, err := filepath.Abs(dom.EffectiveDocumentRoot())
	if err != nil {
		http.Error(w, "Invalid document root", http.StatusInternalServerError)
		return
	}

	cleanPath := filepath.Clean("/" + req.URL.Path)
	rel := strings.TrimPrefix(cleanPath, string(filepath.Separator))
	target := filepath.Join(rootAbs, rel)

	// Strict path traversal containment check
	if target != rootAbs && !strings.HasPrefix(target, rootAbs+string(filepath.Separator)) {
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
			candPath := filepath.Join(target, c)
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
		// SPA fallback if static index.html exists
		if dom.RuntimeType == "static" {
			idx := filepath.Join(rootAbs, "index.html")
			if _, iErr := os.Stat(idx); iErr == nil {
				http.ServeFile(w, req, idx)
				return
			}
		}
		http.NotFound(w, req)
		return
	}

	// Dynamic PHP execution if requested file is .php and PHP runtime domain
	if dom.RuntimeType == "php" && strings.EqualFold(filepath.Ext(target), ".php") {
		if phpBin, ok := r.findPHPBinary(); ok {
			r.execPHPFile(w, req, phpBin, target, dom.PHPSettings)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, `<!doctype html><html><body style="font-family:system-ui;background:#0b0d11;color:#e2e8f0;padding:32px"><h2>PHP Binary Bulunamadı</h2><p><strong>%s</strong> çalıştırmak için PHP &amp; Runtimes bölümünden PHP kurun veya sistem PATH'ine ekleyin.</p></body></html>`,
			html.EscapeString(filepath.Base(target)))
		return
	}

	http.ServeFile(w, req, target)
}

func (r *SiteRouter) findPHPBinary() (string, bool) {
	binName := "php"
	if runtime.GOOS == "windows" {
		binName = "php.exe"
	}
	if p, err := exec.LookPath(binName); err == nil {
		return p, true
	}
	// Check TulparOS runtimes directory & Laragon PHP installations on Windows
	if r.runtimesDir != "" {
		if matches, _ := filepath.Glob(filepath.Join(r.runtimesDir, "php*", "*", binName)); len(matches) > 0 {
			return matches[0], true
		}
	}
	if runtime.GOOS == "windows" {
		if matches, _ := filepath.Glob(`C:\laragon\bin\php\php*\php.exe`); len(matches) > 0 {
			return matches[len(matches)-1], true
		}
	}
	return "", false
}

func (r *SiteRouter) execPHPFile(w http.ResponseWriter, req *http.Request, phpBin, scriptPath string, phpCfg core.DomainPHPSettings) {
	timeoutSec := 15
	if phpCfg.MaxExecutionTime > 15 && phpCfg.MaxExecutionTime <= 120 {
		timeoutSec = phpCfg.MaxExecutionTime
	}
	ctx, cancel := context.WithTimeout(req.Context(), time.Duration(timeoutSec)*time.Second)
	defer cancel()

	args := []string{}
	if phpCfg.MemoryLimit != "" {
		args = append(args, "-d", "memory_limit="+phpCfg.MemoryLimit)
	}
	if phpCfg.UploadMaxFilesize != "" {
		args = append(args, "-d", "upload_max_filesize="+phpCfg.UploadMaxFilesize)
	}
	if phpCfg.PostMaxSize != "" {
		args = append(args, "-d", "post_max_size="+phpCfg.PostMaxSize)
	}
	if phpCfg.MaxExecutionTime > 0 {
		args = append(args, "-d", fmt.Sprintf("max_execution_time=%d", phpCfg.MaxExecutionTime))
	}
	if phpCfg.MaxInputVars > 0 {
		args = append(args, "-d", fmt.Sprintf("max_input_vars=%d", phpCfg.MaxInputVars))
	}
	if phpCfg.DisplayErrors {
		args = append(args, "-d", "display_errors=1")
	} else {
		args = append(args, "-d", "display_errors=0")
	}
	if phpCfg.Timezone != "" {
		args = append(args, "-d", "date.timezone="+phpCfg.Timezone)
	}
	args = append(args, "-f", scriptPath)

	cmd := exec.CommandContext(ctx, phpBin, args...)
	cmd.Dir = filepath.Dir(scriptPath)
	cmd.Env = append(os.Environ(),
		"REQUEST_METHOD="+req.Method,
		"REQUEST_URI="+req.URL.RequestURI(),
		"QUERY_STRING="+req.URL.RawQuery,
		"SERVER_NAME="+req.Host,
	)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("PHP Execution Error:\n" + errBuf.String() + "\n" + err.Error()))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(out.Bytes())
}

func (r *SiteRouter) serveStatusPage(w http.ResponseWriter, host string, domains []core.Domain) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	var items strings.Builder
	for _, d := range domains {
		items.WriteString(fmt.Sprintf(`<li><code>%s</code> (%s %s)</li>`,
			html.EscapeString(d.Name), html.EscapeString(d.RuntimeType), html.EscapeString(d.RuntimeVersion)))
	}
	_, _ = fmt.Fprintf(w, `<!doctype html><html lang="tr"><head><meta charset="utf-8"><title>TulparOS Live Site Router</title><style>body{font-family:system-ui,sans-serif;background:#0b0d11;color:#e2e8f0;display:grid;place-items:center;min-height:100vh;margin:0}main{max-width:520px;width:90%%;padding:28px;border:1px solid #242b38;border-radius:12px;background:#12161f}h1{margin:0 0 8px;font-size:20px;color:#38bdf8}p,li{color:#94a3b8;font-size:14px;line-height:1.6}code{color:#e2e8f0;background:#1c2230;padding:2px 6px;border-radius:5px}</style></head><body><main><h1>TulparOS Canlı Site Router Aktif</h1><p>Gelen Host: <code>%s</code> — bu host ile eşleşen bir TulparOS domaini bulunamadı.</p><p><strong>Kayıtlı Domainler:</strong></p><ul>%s</ul></main></body></html>`,
		html.EscapeString(host), items.String())
}

func routerClientIP(req *http.Request) string {
	if cf := strings.TrimSpace(req.Header.Get("CF-Connecting-IP")); cf != "" {
		return cf
	}
	if xff := strings.TrimSpace(req.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if p := strings.TrimSpace(parts[0]); p != "" {
			return p
		}
	}
	if h, _, err := net.SplitHostPort(req.RemoteAddr); err == nil {
		return h
	}
	return req.RemoteAddr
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
