package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/modules"
)

// --- 1. Public Multi-Server RemoteAgent Heartbeat (Bearer Token Authenticated) ---

func (s *Server) handleAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
	token := strings.TrimPrefix(authHdr, "Bearer ")
	if token == "" || token == authHdr {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing Bearer agent token"})
		return
	}
	var req struct {
		CPUPct       float64 `json:"cpu_pct"`
		MemPct       float64 `json:"mem_pct"`
		DiskPct      float64 `json:"disk_pct"`
		DomainsCount int     `json:"domains_count"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid heartbeat body"})
		return
	}
	node, err := s.hostingSvc.VerifyAndRecordAgentHeartbeat(r.Context(), token, req.CPUPct, req.MemPct, req.DiskPct, req.DomainsCount)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "node": node})
}

// --- 2. Real Usage Collector Manual Trigger ---

func (s *Server) handleUsageScan(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	res, err := s.hostingSvc.CollectDiskAndInodeUsage(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "system.usage_scan", fmt.Sprintf("files=%d", res.TotalFiles), r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

// --- 3. DDNS Watcher API ---

func (s *Server) handleGetDDNS(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.hostingSvc.GetDDNSConfig(r.Context(), r.URL.Query().Get("domain_id"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ddns": cfg})
}

func (s *Server) handleSaveDDNS(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role != core.RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "admin role required"})
		return
	}
	var req struct {
		DomainID    string `json:"domain_id"`
		Enabled     bool   `json:"enabled"`
		Provider    string `json:"provider"`
		IntervalSec int    `json:"interval_sec"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	cfg, err := s.hostingSvc.SaveDDNSConfig(r.Context(), req.DomainID, req.Enabled, req.IntervalSec)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "dns.ddns_updated", cfg.Provider, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"ddns": cfg})
}

func (s *Server) handleSyncDDNS(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	var req struct {
		DomainID string `json:"domain_id"`
		IP       string `json:"ip"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ip := strings.TrimSpace(req.IP)
	if ip == "" {
		m, err := s.adapter.CollectMetrics(r.Context())
		if err != nil {
			writeJSON(w, 502, map[string]string{"error": err.Error()})
			return
		}
		ip = m.LocalIP
	}
	changed, cfg, err := s.hostingSvc.SyncDDNSIP(r.Context(), req.DomainID, ip)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "dns.ddns_synced", fmt.Sprintf("%s (%d records)", ip, changed), r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"changed": changed, "ddns": cfg})
}

// --- 4. Mail Queue API (plan.md §11.1) ---

func (s *Server) handleListMailQueue(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	domainID := r.URL.Query().Get("domain_id")
	items, err := s.hostingSvc.ListMailQueue(r.Context(), domainID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"queue": items})
}

func (s *Server) handleEnqueueMail(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var req struct {
		DomainID  string `json:"domain_id"`
		Sender    string `json:"sender"`
		Recipient string `json:"recipient"`
		Subject   string `json:"subject"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	item, err := s.hostingSvc.EnqueueMail(r.Context(), req.DomainID, req.Sender, req.Recipient, req.Subject)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"item": item})
}

func (s *Server) handleRetryMailQueue(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.hostingSvc.RetryMailQueueItem(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

func (s *Server) handleDeleteMailQueue(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.hostingSvc.DeleteMailQueueItem(r.Context(), id); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// --- 5. Interactive WebSocket Terminal (/api/v1/terminal/ws for xterm.js) ---

func (s *Server) checkWSOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// Non-browser clients omit Origin; browsers always send it on WS upgrade.
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	if s.cfg.Dev {
		host := strings.ToLower(u.Hostname())
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return true
		}
	}
	return false
}

func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ac := getAuth(r)
	upgrader := websocket.Upgrader{
		ReadBufferSize:  2048,
		WriteBufferSize: 2048,
		CheckOrigin:     s.checkWSOrigin,
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()

	writeLine := func(line string) {
		_ = conn.WriteMessage(websocket.TextMessage, []byte(line))
	}

	writeLine(fmt.Sprintf("\x1b[36mTulparOS Interactive WebSocket Terminal\x1b[0m (%s/%s, mode=%s, user=%s)\r\n",
		runtime.GOOS, runtime.GOARCH, s.adapter.Mode(), ac.User.Username))
	writeLine("\x1b[90mCommands: help, status, services, runtimes, usage-scan, date, clear\x1b[0m\r\n")
	writeLine("\x1b[32mtulpar>\x1b[0m ")

	var cmdBuf strings.Builder
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if mt != websocket.TextMessage && mt != websocket.BinaryMessage {
			continue
		}
		input := string(data)
		for _, ch := range input {
			switch ch {
			case '\r', '\n':
				line := strings.TrimSpace(cmdBuf.String())
				cmdBuf.Reset()
				writeLine("\r\n")
				if line != "" {
					out := s.execTerminalLine(r.Context(), ac, line)
					if out == "__CLEAR__" {
						writeLine("\x1b[2J\x1b[H")
					} else if out != "" {
						writeLine(strings.ReplaceAll(out, "\n", "\r\n") + "\r\n")
					}
				}
				writeLine("\x1b[32mtulpar>\x1b[0m ")
			case 0x7f, '\b': // Backspace
				if cmdBuf.Len() > 0 {
					str := cmdBuf.String()
					cmdBuf.Reset()
					cmdBuf.WriteString(str[:len(str)-1])
					writeLine("\b \b")
				}
			case 0x03: // Ctrl+C
				cmdBuf.Reset()
				writeLine("^C\r\n\x1b[32mtulpar>\x1b[0m ")
			default:
				if ch >= 32 {
					cmdBuf.WriteRune(ch)
					writeLine(string(ch))
				}
			}
		}
	}
}

func (s *Server) execTerminalLine(ctx context.Context, ac *core.AuthContext, line string) string {
	low := strings.ToLower(strings.TrimSpace(line))
	switch {
	case low == "clear":
		return "__CLEAR__"
	case low == "help":
		return "Available commands:\n  status       Show TulparOS host & panel RAM status\n  services     List managed OSAdapter services\n  runtimes     List installed PHP/Node/Python runtimes\n  usage-scan   Run live disk & inode Usage Collector\n  date         Print current UTC server time\n  clear        Clear terminal screen"
	case low == "date":
		return time.Now().UTC().Format(time.RFC3339)
	case low == "status":
		m, _ := s.adapter.CollectMetrics(ctx)
		return fmt.Sprintf("Host: %s (%s/%s)\nCPU: %.1f%% (%d cores) | RAM: %.1f%% | Disk: %.1f%% | Panel RAM: %.1f MB",
			m.Hostname, m.OS, m.Arch, m.CPUPercent, m.CPUCores, m.MemPercent, m.DiskPercent, m.PanelRAMMB)
	case low == "services":
		svcs, _ := s.adapter.ListServices(ctx)
		var b strings.Builder
		for _, sv := range svcs {
			fmt.Fprintf(&b, "  [%-7s] %-20s port=%d\n", strings.ToUpper(sv.Status), sv.Name, sv.Port)
		}
		return strings.TrimRight(b.String(), "\n")
	case low == "runtimes":
		rts, _ := s.hostingSvc.ListRuntimes(ctx)
		var b strings.Builder
		for _, rt := range rts {
			ver := rt.InstalledVersion
			if ver == "" {
				ver = "available (" + rt.LatestVersion + ")"
			}
			fmt.Fprintf(&b, "  %-10s %-12s status=%-16s domains=%d\n", rt.Engine, rt.Channel, ver, rt.DomainsUsing)
		}
		return strings.TrimRight(b.String(), "\n")
	case low == "usage-scan":
		res, err := s.hostingSvc.CollectDiskAndInodeUsage(ctx)
		if err != nil {
			return "error: " + err.Error()
		}
		return fmt.Sprintf("Usage Collector complete: users=%d inodes=%d bytes=%d", res.UsersScanned, res.TotalFiles, res.TotalBytes)
	default:
		if ac.User.Role == core.RoleAdmin {
			code, dur, out := modules.ExecuteCronCommand(ctx, line, s.cfg.Sandbox)
			return fmt.Sprintf("[exit %d · %dms]\n%s", code, dur, out)
		}
		return fmt.Sprintf("unknown command: %s (type 'help')", line)
	}
}
