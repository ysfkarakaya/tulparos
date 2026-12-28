package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/ysfkarakaya/tulparos/internal/core"
	"github.com/ysfkarakaya/tulparos/internal/installer"
)

type ctxKey string

const authCtxKey ctxKey = "tulpar_auth_ctx"

const sessionCookieName = "tulpar_session"

func getAuth(r *http.Request) *core.AuthContext {
	if v, ok := r.Context().Value(authCtxKey).(*core.AuthContext); ok {
		return v
	}
	return nil
}

func isRequestHTTPS(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if isTrustedProxyIP(parsePeerIP(r.RemoteAddr)) && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	return false
}

// isSameOriginCSRFAllowed enforces strict Origin/Referer + Sec-Fetch-Site verification for
// cookie-authenticated state-changing requests (defends against both cross-site and sibling-subdomain CSRF).
func isSameOriginCSRFAllowed(r *http.Request, dev bool) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
	if sfs == "cross-site" || sfs == "same-site" {
		return false
	}
	checkHostMatch := func(rawURL string) bool {
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return false
		}
		if strings.EqualFold(u.Host, r.Host) {
			return true
		}
		if dev {
			h := strings.ToLower(u.Hostname())
			if h == "localhost" || h == "127.0.0.1" || h == "::1" {
				return true
			}
		}
		return false
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		return checkHostMatch(origin)
	}
	if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" {
		return checkHostMatch(ref)
	}
	return true
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ac *core.AuthContext
		var err error
		usedCookie := false

		if apiKey := strings.TrimSpace(r.Header.Get("X-API-Key")); apiKey != "" {
			ac, err = s.coreSvc.ResolveAPIKey(r.Context(), apiKey)
		} else if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
			token := strings.TrimSpace(authz[7:])
			if strings.HasPrefix(token, "tlp_") {
				ac, err = s.coreSvc.ResolveAPIKey(r.Context(), token)
			} else {
				ac, err = s.coreSvc.ResolveSession(r.Context(), token)
			}
		} else if cookie, cErr := r.Cookie(sessionCookieName); cErr == nil && cookie.Value != "" {
			usedCookie = true
			ac, err = s.coreSvc.ResolveSession(r.Context(), cookie.Value)
		} else {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			return
		}

		if err != nil || ac == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid or expired session"})
			return
		}

		if usedCookie && !isSameOriginCSRFAllowed(r, s.cfg.Dev) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "CSRF origin validation failed"})
			return
		}

		// Enforce API key scopes: read-only keys may only perform safe read methods (GET, HEAD, OPTIONS)
		if ac.IsAPIKey && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			canWrite := false
			for _, sc := range ac.APIKeyScopes {
				switch strings.ToLower(strings.TrimSpace(sc)) {
				case "*", "write", "admin", "full":
					canWrite = true
				}
			}
			if !canWrite {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "api key lacks write scope"})
				return
			}
		}

		ctx := context.WithValue(r.Context(), authCtxKey, ac)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, dev bool) {
	secure := isRequestHTTPS(r)
	if !dev && r == nil {
		secure = true
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		MaxAge:   86400,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

// activeSetupToken returns the required first-boot setup token from TULPAR_SETUP_TOKEN
// or <DataDir>/setup.token (written by live `tulpar install` with mode 0600).
func (s *Server) activeSetupToken() string {
	if envTok := strings.TrimSpace(os.Getenv("TULPAR_SETUP_TOKEN")); envTok != "" {
		return envTok
	}
	if s.cfg.DataDir != "" {
		if raw, err := os.ReadFile(installer.SetupTokenPath(s.cfg.DataDir)); err == nil {
			if fileTok := strings.TrimSpace(string(raw)); fileTok != "" {
				return fileTok
			}
		}
	}
	return ""
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	clientIP := extractClientIP(r)
	guardKey := "setup|" + clientIP
	if blocked, retry := s.bfGuard.Check(guardKey); blocked {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":               "too many setup attempts",
			"retry_after_seconds": int(retry.Seconds()) + 1,
		})
		return
	}

	var req struct {
		Username   string `json:"username"`
		Email      string `json:"email"`
		Password   string `json:"password"`
		Locale     string `json:"locale"`
		SeedDemo   bool   `json:"seed_demo"`
		SetupToken string `json:"setup_token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	// Enforce one-time setup token (TULPAR_SETUP_TOKEN env or <DataDir>/setup.token) to eliminate first-boot hijacking.
	if expectedTok := s.activeSetupToken(); expectedTok != "" {
		provided := strings.TrimSpace(req.SetupToken)
		if provided == "" {
			provided = strings.TrimSpace(r.Header.Get("X-Setup-Token"))
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(expectedTok)) != 1 {
			s.bfGuard.RecordFailure(guardKey)
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "invalid or missing setup token"})
			return
		}
	}

	user, err := s.coreSvc.SetupAdmin(r.Context(), req.Username, req.Email, req.Password, req.Locale, req.SeedDemo)
	if err != nil {
		s.bfGuard.RecordFailure(guardKey)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	// Burn one-time setup token file immediately after the first admin is created.
	if s.cfg.DataDir != "" {
		_ = os.Remove(installer.SetupTokenPath(s.cfg.DataDir))
	}

	token, _, _, err := s.coreSvc.Authenticate(r.Context(), user.Username, req.Password, "", r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.bfGuard.Reset(guardKey)
	setSessionCookie(w, r, token, s.cfg.Dev)
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":  user,
		"token": token,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Login    string `json:"login"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}

	clientIP := extractClientIP(r)
	guardKey := clientIP + "|" + strings.ToLower(strings.TrimSpace(req.Login))
	if blocked, retry := s.bfGuard.Check(guardKey); blocked {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":               "too many failed login attempts",
			"retry_after_seconds": int(retry.Seconds()) + 1,
		})
		return
	}

	token, user, totpRequired, err := s.coreSvc.Authenticate(r.Context(), req.Login, req.Password, req.TOTPCode, clientIP, r.UserAgent())
	if totpRequired {
		writeJSON(w, http.StatusOK, map[string]any{"totp_required": true})
		return
	}
	if err != nil {
		locked := s.bfGuard.RecordFailure(guardKey)
		s.coreSvc.RecordAudit(r.Context(), req.Login, "", "auth.login_failed", req.Login, clientIP, "")
		s.hostingSvc.NotifyTelegramLoginEvent(r.Context(), false, req.Login, clientIP, err.Error())
		status := http.StatusUnauthorized
		if locked {
			status = http.StatusTooManyRequests
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	s.bfGuard.Reset(guardKey)
	s.hostingSvc.NotifyTelegramLoginEvent(r.Context(), true, user.Username, clientIP, "")
	setSessionCookie(w, r, token, s.cfg.Dev)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":  user,
		"token": token,
	})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":         ac.User,
		"impersonator": ac.Impersonator,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac != nil && ac.SessionHash != "" {
		_ = s.coreSvc.Logout(r.Context(), ac.SessionHash)
	}
	clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleImpersonate(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	targetID := chi.URLParam(r, "id")
	target, err := s.coreSvc.Impersonate(r.Context(), ac, targetID, r.RemoteAddr)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": target})
}

func (s *Server) handleStopImpersonate(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	restored, err := s.coreSvc.StopImpersonate(r.Context(), ac, r.RemoteAddr)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": restored})
}

func (s *Server) handle2FASetup(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	secret, otpURL, err := s.coreSvc.BeginTOTPSetup(r.Context(), ac.User.ID, ac.User.Username)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "otpauth_url": otpURL})
}

func (s *Server) handle2FAConfirm(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	if err := s.coreSvc.ConfirmTOTP(r.Context(), ac.User.ID, req.Code); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "auth.2fa_enabled", ac.User.Username, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "enabled"})
}

func (s *Server) handle2FADisable(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
		Code     string `json:"code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	code := req.TOTPCode
	if code == "" {
		code = req.Code
	}
	if err := s.coreSvc.VerifyUserPasswordOrTOTP(r.Context(), ac.User.ID, req.Password, code); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	if err := s.coreSvc.DisableTOTP(r.Context(), ac.User.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "auth.2fa_disabled", ac.User.Username, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]string{"status": "disabled"})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	users, err := s.coreSvc.ListUsers(r.Context(), &ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role == core.RoleCustomer {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "customers cannot create accounts"})
		return
	}
	var req struct {
		Username  string `json:"username"`
		Email     string `json:"email"`
		Password  string `json:"password"`
		Role      string `json:"role"`
		PackageID string `json:"package_id"`
		Locale    string `json:"locale"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if ac.User.Role == core.RoleReseller && req.Role != core.RoleCustomer {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "resellers can only provision customer accounts"})
		return
	}

	created, err := s.coreSvc.CreateUser(r.Context(), ac.User.ID, req.Username, req.Email, req.Password, req.Role, req.PackageID, req.Locale)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.ensureTenantOSUser(r.Context(), created)
	impName := ""
	if ac.Impersonator != nil {
		impName = ac.Impersonator.Username
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName, "user.created", created.Username, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"user": created})
}

func (s *Server) handleSuspendUser(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac := getAuth(r)
		targetID := chi.URLParam(r, "id")
		impName := ""
		if ac.Impersonator != nil {
			impName = ac.Impersonator.Username
		}
		updated, err := s.coreSvc.SetUserStatus(r.Context(), &ac.User, impName, targetID, status, r.RemoteAddr)
		if err != nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		if status == "suspended" && s.fcgiMgr != nil && updated != nil && updated.Role != core.RoleAdmin {
			s.fcgiMgr.StopTenantPools(updated.ID)
		}
		writeJSON(w, http.StatusOK, map[string]any{"user": updated})
	}
}

func (s *Server) handleUpdateBranding(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role == core.RoleCustomer {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "branding is available for admin and reseller accounts"})
		return
	}
	var b core.Branding
	if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid branding payload"})
		return
	}
	if err := s.coreSvc.UpdateBranding(r.Context(), ac.User.ID, b); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "branding.updated", ac.User.Username, r.RemoteAddr, "")
	writeJSON(w, http.StatusOK, map[string]any{"branding": b})
}

func (s *Server) handleListPackages(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	pkgs, err := s.coreSvc.ListPackages(r.Context(), &ac.User)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"packages": pkgs})
}

func (s *Server) handleCreatePackage(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	if ac.User.Role == core.RoleCustomer {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden"})
		return
	}
	var req core.Package
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid package payload"})
		return
	}
	req.OwnerID = ac.User.ID
	created, err := s.coreSvc.CreatePackage(r.Context(), req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "package.created", created.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"package": created})
}

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	keys, err := s.coreSvc.ListAPIKeys(r.Context(), ac.User.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"api_keys": keys})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	plain, rec, err := s.coreSvc.CreateAPIKey(r.Context(), ac.User.ID, req.Name, req.Scopes)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "apikey.created", rec.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"api_key": rec, "secret": plain})
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if err := s.coreSvc.DeleteAPIKey(r.Context(), ac.User.ID, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleListWebhooks(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	hooks, err := s.coreSvc.ListWebhooks(r.Context(), ac.User.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": hooks})
}

func (s *Server) handleCreateWebhook(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req struct {
		Name   string   `json:"name"`
		URL    string   `json:"url"`
		Events []string `json:"events"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	secret, wh, err := s.coreSvc.CreateWebhook(r.Context(), ac.User.ID, req.Name, req.URL, req.Events)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, "", "webhook.created", wh.Name, r.RemoteAddr, "")
	writeJSON(w, http.StatusCreated, map[string]any{"webhook": wh, "secret": secret})
}

func (s *Server) handleDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	id := chi.URLParam(r, "id")
	if err := s.coreSvc.DeleteWebhook(r.Context(), ac.User.ID, id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	tpls, err := s.coreSvc.ListTemplates(r.Context(), ac.User.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": tpls})
}

func (s *Server) handleUpsertTemplate(w http.ResponseWriter, r *http.Request) {
	ac := getAuth(r)
	var req core.NotificationTemplate
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	req.OwnerID = ac.User.ID
	if err := s.coreSvc.UpsertTemplate(r.Context(), req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "saved", "updated_at": time.Now().UTC().Format(time.RFC3339)})
}
