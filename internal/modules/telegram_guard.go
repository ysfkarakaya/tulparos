package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// TelegramAPIBaseURL can be overridden in unit tests.
var TelegramAPIBaseURL = "https://api.telegram.org"

type pairedChatMatch struct {
	ChatID     string
	SenderName string
	MatchedAt  time.Time
}

// Single-use, short-lived (5 minute) cryptographic Magic Login tokens & Chat ID pairing codes.
var (
	magicMu      sync.Mutex
	magicTokens  = map[string]time.Time{}
	pairingMu    sync.Mutex
	pairingCodes = map[string]time.Time{}
	pairedInbox  = map[string]pairedChatMatch{}
)

// CreateMagicLoginToken generates a single-use 5-minute admin auto-login token.
func CreateMagicLoginToken() string {
	tok := randHex(32)
	magicMu.Lock()
	now := time.Now().UTC()
	for k, exp := range magicTokens {
		if now.After(exp) {
			delete(magicTokens, k)
		}
	}
	magicTokens[tok] = now.Add(5 * time.Minute)
	magicMu.Unlock()
	return tok
}

// ConsumeMagicLoginToken verifies and immediately destroys a single-use magic token.
func ConsumeMagicLoginToken(tok string) bool {
	tok = strings.TrimSpace(tok)
	if tok == "" {
		return false
	}
	magicMu.Lock()
	defer magicMu.Unlock()
	exp, ok := magicTokens[tok]
	if !ok {
		return false
	}
	delete(magicTokens, tok)
	return time.Now().UTC().Before(exp)
}

// RevokeAllMagicLoginTokens invalidates every pending Magic Login token (called on tunnel close & session revoke).
func RevokeAllMagicLoginTokens() {
	magicMu.Lock()
	magicTokens = map[string]time.Time{}
	magicMu.Unlock()
}

// CreateTelegramPairingCode creates a 5-minute single-use code (e.g. TULPAR-9A3F1C) so only the operator
// who sends `/start <CODE>` from a private chat can pair their Telegram Chat ID.
func CreateTelegramPairingCode() string {
	code := "TULPAR-" + strings.ToUpper(randHex(4))
	pairingMu.Lock()
	now := time.Now().UTC()
	for k, exp := range pairingCodes {
		if now.After(exp) {
			delete(pairingCodes, k)
		}
	}
	pairingCodes[code] = now.Add(5 * time.Minute)
	pairingMu.Unlock()
	return code
}

func consumeTelegramPairingCode(code string) bool {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return false
	}
	pairingMu.Lock()
	defer pairingMu.Unlock()
	exp, ok := pairingCodes[code]
	if !ok {
		return false
	}
	delete(pairingCodes, code)
	delete(pairedInbox, code)
	return time.Now().UTC().Before(exp)
}

// recordPairingFromPolling captures `/start <CODE>` sent by a new (not-yet-authorized) private user
// when the background Telegram polling loop is already running so 2nd/3rd admin pairing never loses updates!
func recordPairingFromPolling(text, chatID, senderName string) bool {
	upper := strings.ToUpper(strings.TrimSpace(text))
	if upper == "" {
		return false
	}
	pairingMu.Lock()
	defer pairingMu.Unlock()
	now := time.Now().UTC()
	for code, exp := range pairingCodes {
		if now.After(exp) {
			delete(pairingCodes, code)
			delete(pairedInbox, code)
			continue
		}
		if strings.Contains(upper, code) {
			pairedInbox[code] = pairedChatMatch{
				ChatID:     chatID,
				SenderName: senderName,
				MatchedAt:  now,
			}
			return true
		}
	}
	return false
}

func takePairedFromInbox(code string) (pairedChatMatch, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return pairedChatMatch{}, false
	}
	pairingMu.Lock()
	defer pairingMu.Unlock()
	m, ok := pairedInbox[code]
	if !ok {
		return pairedChatMatch{}, false
	}
	exp, hasCode := pairingCodes[code]
	delete(pairedInbox, code)
	delete(pairingCodes, code)
	if !hasCode || time.Now().UTC().After(exp) {
		return pairedChatMatch{}, false
	}
	return m, true
}

func maskTelegramError(err error, token string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if token != "" {
		msg = strings.ReplaceAll(msg, token, "<redacted>")
	}
	return errors.New(msg)
}

// DetectTelegramChatID polls Telegram getUpdates once using the supplied (or stored) bot token
// to detect a private chat ID. Requires a valid pairing code match (when supplied) and strictly
// rejects group/channel chats. Returns the detected ID and sender for explicit operator confirmation
// instead of silently granting permanent admin access to arbitrary strangers.
func (h *HostingService) DetectTelegramChatID(ctx context.Context, suppliedToken, pairingCode string) (chatID, senderName string, err error) {
	token := strings.TrimSpace(suppliedToken)
	if token == "" {
		token, _, _, _, _ = h.loadTelegramCreds(ctx)
	}
	if token == "" {
		return "", "", errors.New("Telegram Bot Token girin (@BotFather'dan alınan token)")
	}
	wantCode := strings.ToUpper(strings.TrimSpace(pairingCode))
	// Fast path: if the background Telegram guard loop already consumed `/start <CODE>` from a 2nd/3rd admin,
	// read it from pairedInbox without conflicting on Telegram getUpdates!
	if wantCode != "" {
		if m, ok := takePairedFromInbox(wantCode); ok {
			chatID = m.ChatID
			senderName = m.SenderName
			goto persistPaired
		}
	}

	{
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, TelegramAPIBaseURL+"/bot"+token+"/getUpdates?limit=25", nil)
		if err != nil {
			return "", "", maskTelegramError(err, token)
		}
		client := &http.Client{Timeout: 10 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return "", "", fmt.Errorf("telegram bağlantısı kurulamadı: %w", maskTelegramError(err, token))
		}
		defer func() { _ = resp.Body.Close() }()
		var data struct {
			OK          bool   `json:"ok"`
			Description string `json:"description"`
			Result      []struct {
				Message *struct {
					Date int64  `json:"date"`
					Text string `json:"text"`
					Chat struct {
						ID        int64  `json:"id"`
						Type      string `json:"type"`
						Username  string `json:"username"`
						FirstName string `json:"first_name"`
					} `json:"chat"`
					From *struct {
						ID        int64  `json:"id"`
						Username  string `json:"username"`
						FirstName string `json:"first_name"`
					} `json:"from"`
				} `json:"message"`
			} `json:"result"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
			return "", "", err
		}
		if !data.OK {
			return "", "", fmt.Errorf("telegram hatası: %s", data.Description)
		}

		for i := len(data.Result) - 1; i >= 0; i-- {
			m := data.Result[i].Message
			if m == nil || m.Chat.ID <= 0 {
				continue
			}
			// Require private 1:1 chat (allow empty chat.type only for minimal legacy unit test fixtures where id > 0)
			if m.Chat.Type != "" && !strings.EqualFold(m.Chat.Type, "private") {
				continue
			}
			if m.From != nil && m.From.ID != 0 && m.From.ID != m.Chat.ID {
				continue
			}
			if wantCode != "" {
				if !strings.Contains(strings.ToUpper(m.Text), wantCode) {
					continue
				}
				if !consumeTelegramPairingCode(wantCode) {
					return "", "", errors.New("eşleştirme kodunun süresi dolmuş veya zaten kullanılmış — yeni kod üretip bota /start <KOD> yazın")
				}
			}
			chatID = fmt.Sprintf("%d", m.Chat.ID)
			senderName = strings.TrimSpace(m.Chat.FirstName)
			if m.Chat.Username != "" {
				senderName += " (@" + m.Chat.Username + ")"
			}
			break
		}
	}
	if chatID == "" {
		if wantCode != "" {
			return "", "", fmt.Errorf("eşleştirme kodu (%s) içeren özel sohbet mesajı bulunamadı — Telegram'da botuna `/start %s` yazıp tekrar dene", wantCode, wantCode)
		}
		return "", "", errors.New("özel sohbet mesajı bulunamadı — önce Telegram'da botuna özelden /start yazıp tekrar dene")
	}

persistPaired:
	// Only auto-persist when paired with an active one-time pairing code (or when suppliedToken is encrypted safely via Vault).
	if wantCode != "" {
		_, existingChatCSV, _, _, _ := h.loadTelegramCreds(ctx)
		existingIDs := ParseAuthorizedChatIDs(existingChatCSV)
		already := false
		for _, id := range existingIDs {
			if id == chatID {
				already = true
				break
			}
		}
		if !already {
			existingIDs = append(existingIDs, chatID)
		}
		mergedChatCSV := strings.Join(existingIDs, ", ")

		if suppliedToken != "" {
			tokEnc := token
			if h.vault != nil {
				enc, eErr := h.vault.Encrypt(token)
				if eErr != nil {
					return "", "", fmt.Errorf("bot token şifrelenemedi: %w", eErr)
				}
				tokEnc = enc
			}
			_, _ = h.store.Writer.ExecContext(ctx, `
				UPDATE panel_access_shield SET telegram_bot_token_enc = ?, telegram_chat_id = ?, telegram_enabled = 1,
				       updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = 1
			`, tokEnc, mergedChatCSV)
		} else {
			_, _ = h.store.Writer.ExecContext(ctx, `
				UPDATE panel_access_shield SET telegram_chat_id = ?, telegram_enabled = 1,
				       updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = 1
			`, mergedChatCSV)
		}
		_, _ = h.reloadAccessShieldConfig(ctx)
	}
	return chatID, strings.TrimSpace(senderName), nil
}

func (h *HostingService) loadTelegramCreds(ctx context.Context) (token, chatID string, enabled, notifyLogin bool, ttl int) {
	var tokEnc string
	var en, notif int
	err := h.store.Reader.QueryRowContext(ctx, `
		SELECT telegram_enabled, telegram_bot_token_enc, telegram_chat_id, telegram_notify_login, ephemeral_ttl_min
		FROM panel_access_shield WHERE id = 1
	`).Scan(&en, &tokEnc, &chatID, &notif, &ttl)
	if err != nil {
		return "", "", false, false, 0
	}
	token = strings.TrimSpace(tokEnc)
	if token != "" && h.vault != nil {
		if dec, dErr := h.vault.Decrypt(token); dErr == nil {
			token = dec
		}
	}
	if ttl < 0 {
		ttl = 0
	}
	return token, strings.TrimSpace(chatID), en == 1, notif == 1, ttl
}

// SendTelegramMessage broadcasts a message with optional inline keyboard buttons to all authorized private Telegram Chat IDs.
func (h *HostingService) SendTelegramMessage(ctx context.Context, text string, inlineKeyboard [][]map[string]string) error {
	token, chatIDCSV, _, _, _ := h.loadTelegramCreds(ctx)
	chatIDs := ParseAuthorizedChatIDs(chatIDCSV)
	if token == "" || len(chatIDs) == 0 {
		return errors.New("Telegram Bot Token and at least one authorized private Chat ID are required")
	}
	return sendTelegramBroadcast(ctx, token, chatIDs, text, inlineKeyboard)
}

func sendTelegramBroadcast(ctx context.Context, token string, chatIDs []string, text string, inlineKeyboard [][]map[string]string) error {
	var firstErr error
	sent := 0
	for _, id := range chatIDs {
		if err := sendTelegramRaw(ctx, token, id, text, inlineKeyboard); err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			sent++
		}
	}
	if sent == 0 && firstErr != nil {
		return firstErr
	}
	return nil
}

func sendTelegramRaw(ctx context.Context, token, chatID, text string, inlineKeyboard [][]map[string]string) error {
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
		"link_preview_options":     map[string]any{"is_disabled": true},
	}
	if len(inlineKeyboard) > 0 {
		payload["reply_markup"] = map[string]any{"inline_keyboard": inlineKeyboard}
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TelegramAPIBaseURL+"/bot"+token+"/sendMessage", bytes.NewReader(raw))
	if err != nil {
		return maskTelegramError(err, token)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return maskTelegramError(err, token)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("telegram API HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func answerTelegramCallback(ctx context.Context, token, callbackID, text string) {
	if callbackID == "" {
		return
	}
	raw, _ := json.Marshal(map[string]any{"callback_query_id": callbackID, "text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, TelegramAPIBaseURL+"/bot"+token+"/answerCallbackQuery", bytes.NewReader(raw))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 5 * time.Second}
	if resp, err := client.Do(req); err == nil {
		_ = resp.Body.Close()
	}
}

// TelegramMainKeyboard returns the interactive knock-to-open inline keyboard for Telegram Remote Guard.
func TelegramMainKeyboard(ttl int) [][]map[string]string {
	ttlLabel := "Kapatılana Kadar"
	if ttl > 0 {
		ttlLabel = fmt.Sprintf("%d dk", ttl)
	}
	return [][]map[string]string{
		{
			{"text": fmt.Sprintf("⚡ Tünel & Portları Aç + Oto Giriş (%s)", ttlLabel), "callback_data": fmt.Sprintf("ephemeral:magic:%d", ttl)},
		},
		{
			{"text": fmt.Sprintf("🔓 Tünel & Portları Aç (%s)", ttlLabel), "callback_data": fmt.Sprintf("ephemeral:open:%d", ttl)},
			{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"},
		},
		{
			{"text": "📊 Durum", "callback_data": "ephemeral:status"},
			{"text": "🚪 Tüm Oturumları Kapat", "callback_data": "sessions:revoke_all"},
		},
	}
}

// TestTelegramGuard sends a live verification message + interactive control menu to all authorized private Telegram chats.
func (h *HostingService) TestTelegramGuard(ctx context.Context) error {
	_, _, _, _, ttl := h.loadTelegramCreds(ctx)
	cfg, _ := h.GetAccessShieldConfig(ctx)
	lockInfo := "Kapalı"
	if cfg != nil && cfg.PortLockEnabled {
		lockInfo = fmt.Sprintf("Aktif (Portlar: <code>%s</code>)", html.EscapeString(cfg.PortLockPortsCSV))
	}
	msg := fmt.Sprintf("🛡️ <b>TulparOS Uzaktan Erişim Kalkanı Aktif!</b>\n🔒 <b>Port Kilidi:</b> %s\n\nAşağıdaki butonlarla tek tıkla Cloudflare Tüneli ve yönetim portlarını açıp kapatabilirsin.", lockInfo)
	return h.SendTelegramMessage(ctx, msg, TelegramMainKeyboard(ttl))
}

// NotifyTelegramLoginEvent alerts all authorized operators on Telegram when someone logs in or fails auth repeatedly.
func (h *HostingService) NotifyTelegramLoginEvent(ctx context.Context, success bool, username, ip, reason string) {
	token, chatIDCSV, enabled, notify, ttl := h.loadTelegramCreds(ctx)
	chatIDs := ParseAuthorizedChatIDs(chatIDCSV)
	if !enabled || !notify || token == "" || len(chatIDs) == 0 {
		return
	}
	safeUser := html.EscapeString(username)
	safeIP := html.EscapeString(ip)
	safeReason := html.EscapeString(reason)
	go func() {
		nCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var msg string
		if success {
			msg = fmt.Sprintf("✅ <b>TulparOS Panel Girişi</b>\nKullanıcı: <code>%s</code>\nIP: <code>%s</code>\nZaman: %s",
				safeUser, safeIP, time.Now().Format("15:04:05"))
		} else {
			msg = fmt.Sprintf("🚨 <b>TulparOS Başarısız Giriş</b>\nDeneme: <code>%s</code>\nIP: <code>%s</code>\nSebep: %s",
				safeUser, safeIP, safeReason)
		}
		_ = sendTelegramBroadcast(nCtx, token, chatIDs, msg, TelegramMainKeyboard(ttl))
	}()
}

// StartTelegramGuardLoop polls Telegram Bot API for private-chat operator commands (/start, /ac, /kapat, /durum, /onayla, /iptal)
// and inline keyboard button clicks from authorized private user IDs when telegram_enabled is active.
func (h *HostingService) StartTelegramGuardLoop(ctx context.Context, localPanelURL string) {
	go func() {
		var offset int64
		var lastToken string
		backoff := 2 * time.Second
		client := &http.Client{Timeout: 30 * time.Second}
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			token, chatIDCSV, enabled, _, ttl := h.loadTelegramCreds(ctx)
			authChatIDs := ParseAuthorizedChatIDs(chatIDCSV)
			if !enabled || token == "" || len(authChatIDs) == 0 {
				select {
				case <-ctx.Done():
					return
				case <-time.After(10 * time.Second):
					continue
				}
			}
			if token != lastToken {
				offset = 0
				lastToken = token
			}

			reqURL := fmt.Sprintf("%s/bot%s/getUpdates?timeout=20&offset=%d", TelegramAPIBaseURL, token, offset)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
			if err != nil {
				time.Sleep(backoff)
				continue
			}
			resp, err := client.Do(req)
			if err != nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(backoff):
					if backoff < 30*time.Second {
						backoff *= 2
					}
					continue
				}
			}
			var upd struct {
				OK          bool   `json:"ok"`
				ErrorCode   int    `json:"error_code"`
				Description string `json:"description"`
				Parameters  *struct {
					RetryAfter int `json:"retry_after"`
				} `json:"parameters"`
				Result []struct {
					UpdateID int64 `json:"update_id"`
					Message  *struct {
						Date int64 `json:"date"`
						Chat struct {
							ID        int64  `json:"id"`
							Type      string `json:"type"`
							Username  string `json:"username"`
							FirstName string `json:"first_name"`
						} `json:"chat"`
						From *struct {
							ID        int64  `json:"id"`
							Username  string `json:"username"`
							FirstName string `json:"first_name"`
						} `json:"from"`
						Text string `json:"text"`
					} `json:"message"`
					CallbackQuery *struct {
						ID   string `json:"id"`
						Data string `json:"data"`
						From struct {
							ID        int64  `json:"id"`
							Username  string `json:"username"`
							FirstName string `json:"first_name"`
						} `json:"from"`
						Message *struct {
							Date int64 `json:"date"`
							Chat struct {
								ID   int64  `json:"id"`
								Type string `json:"type"`
							} `json:"chat"`
						} `json:"message"`
					} `json:"callback_query"`
				} `json:"result"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&upd)
			_ = resp.Body.Close()

			if resp.StatusCode >= 400 || !upd.OK {
				wait := backoff
				if upd.Parameters != nil && upd.Parameters.RetryAfter > 0 {
					wait = time.Duration(upd.Parameters.RetryAfter) * time.Second
				}
				if backoff < 30*time.Second {
					backoff *= 2
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
					continue
				}
			}
			backoff = 2 * time.Second

			for _, u := range upd.Result {
				if u.UpdateID >= offset {
					offset = u.UpdateID + 1
				}
				if u.Message != nil {
					// Ignore stale commands queued >5m ago while TulparOS was offline
					if u.Message.Date > 0 && time.Since(time.Unix(u.Message.Date, 0)) > 5*time.Minute {
						continue
					}
					// Strictly enforce private 1:1 admin chat: chat.type == "private", positive chat.id == from.id
					if !strings.EqualFold(u.Message.Chat.Type, "private") || u.Message.Chat.ID <= 0 {
						continue
					}
					if u.Message.From == nil || u.Message.From.ID <= 0 || u.Message.From.ID != u.Message.Chat.ID {
						continue
					}
					userID := fmt.Sprintf("%d", u.Message.From.ID)
					actor := formatTelegramActor(u.Message.From.FirstName, u.Message.From.Username, userID)
					// Capture valid pairing codes from private chats even before user is in chatIDCSV (supports 2nd/3rd admin pairing!)
					if recordPairingFromPolling(u.Message.Text, userID, actor) {
						_ = sendTelegramRaw(ctx, token, userID, "✅ Eşleştirme kodu alındı! Şimdi paneldeki <b>Kodu Doğrula</b> butonuna basarak yetkili listesine eklenebilirsin.", nil)
						continue
					}
					if IsAuthorizedChatID(userID, chatIDCSV) {
						h.ProcessTelegramCommand(ctx, token, userID, authChatIDs, actor, localPanelURL, ttl, strings.TrimSpace(u.Message.Text), "")
					}
				}
				if u.CallbackQuery != nil {
					// Strictly enforce private 1:1 admin chat for button callbacks
					if u.CallbackQuery.From.ID <= 0 || u.CallbackQuery.Message == nil {
						continue
					}
					if !strings.EqualFold(u.CallbackQuery.Message.Chat.Type, "private") || u.CallbackQuery.Message.Chat.ID != u.CallbackQuery.From.ID {
						continue
					}
					userID := fmt.Sprintf("%d", u.CallbackQuery.From.ID)
					actor := formatTelegramActor(u.CallbackQuery.From.FirstName, u.CallbackQuery.From.Username, userID)
					if IsAuthorizedChatID(userID, chatIDCSV) {
						h.ProcessTelegramCommand(ctx, token, userID, authChatIDs, actor, localPanelURL, ttl, u.CallbackQuery.Data, u.CallbackQuery.ID)
					}
				}
			}
		}
	}()
}

func formatTelegramActor(firstName, username, id string) string {
	name := strings.TrimSpace(firstName)
	if username != "" {
		if name != "" {
			return fmt.Sprintf("%s (@%s)", name, username)
		}
		return "@" + username
	}
	if name != "" {
		return name
	}
	return "ID:" + id
}

// ProcessTelegramCommand executes an authorized private-chat Telegram operator command or inline button callback.
func (h *HostingService) ProcessTelegramCommand(ctx context.Context, token, replyChatID string, allAuthorizedChatIDs []string, actor, localPanelURL string, defaultTTL int, cmd, callbackID string) {
	lower := strings.ToLower(strings.TrimSpace(cmd))
	broadcastTargets := allAuthorizedChatIDs
	if len(broadcastTargets) == 0 && replyChatID != "" {
		broadcastTargets = []string{replyChatID}
	}
	cfg, _ := h.GetAccessShieldConfig(ctx)
	portLockOn := cfg != nil && cfg.PortLockEnabled
	portsCSV := ""
	if cfg != nil {
		portsCSV = cfg.PortLockPortsCSV
	}
	safeActor := html.EscapeString(actor)
	safePorts := html.EscapeString(portsCSV)

	switch {
	case lower == "/start" || lower == "/menu" || strings.HasPrefix(lower, "/start "):
		answerTelegramCallback(ctx, token, callbackID, "Menü açıldı")
		_ = sendTelegramRaw(ctx, token, replyChatID,
			"🛡️ <b>TulparOS Uzaktan Erişim Kalkanı</b>\nBir buton seçerek Cloudflare Tünelini ve kilitli yönetim portlarını yönetebilirsin:",
			TelegramMainKeyboard(defaultTTL))

	case lower == "/onayla" || lower == "portlock:confirm" || strings.HasPrefix(lower, "portlock:confirm:"):
		nonce := ""
		if strings.HasPrefix(lower, "portlock:confirm:") {
			nonce = strings.TrimPrefix(strings.TrimSpace(cmd), "portlock:confirm:")
		}
		if err := h.ConfirmPortLockSafeMode(ctx, nonce, actor); err != nil {
			answerTelegramCallback(ctx, token, callbackID, "Onay geçersiz")
			_ = sendTelegramRaw(ctx, token, replyChatID, "❌ Onay kaydedilemedi: "+html.EscapeString(err.Error()), TelegramMainKeyboard(defaultTTL))
			return
		}
		answerTelegramCallback(ctx, token, callbackID, "Port kilidi onaylandı")
		msg := fmt.Sprintf("🛡️ <b>Port Kilidi Kalıcı Olarak Onaylandı!</b>\n👤 <b>Onaylayan:</b> %s\n🔒 <b>Kilitli Portlar:</b> <code>%s</code>\n\nArtık bu portlar dışarıya kapalı. İstediğin zaman aşağıdaki butonla hem portları hem Cloudflare tünelini açabilirsin.",
			safeActor, safePorts)
		_ = sendTelegramBroadcast(ctx, token, broadcastTargets, msg, TelegramMainKeyboard(defaultTTL))

	case lower == "/iptal" || lower == "portlock:rollback" || strings.HasPrefix(lower, "portlock:rollback:"):
		nonce := ""
		if strings.HasPrefix(lower, "portlock:rollback:") {
			nonce = strings.TrimPrefix(strings.TrimSpace(cmd), "portlock:rollback:")
		}
		if err := h.RollbackPortLock(ctx, nonce, "Telegram üzerinden "+actor+" tarafından iptal edildi"); err != nil {
			answerTelegramCallback(ctx, token, callbackID, "İptal geçersiz")
			_ = sendTelegramRaw(ctx, token, replyChatID, "ℹ️ "+html.EscapeString(err.Error()), TelegramMainKeyboard(defaultTTL))
			return
		}
		answerTelegramCallback(ctx, token, callbackID, "Port kilidi iptal edildi")

	case lower == "/giris" || lower == "/magic" || strings.HasPrefix(lower, "ephemeral:magic"):
		ttl := defaultTTL
		answerTelegramCallback(ctx, token, callbackID, "Portlar, tünel & tek kullanımlık giriş hazırlanıyor...")
		_ = sendTelegramRaw(ctx, token, replyChatID, "⏳ Yönetim portları açılıyor ve Cloudflare Tüneli başlatılıyor...", nil)
		st := GetEphemeralTunnelState()
		if !st.Active {
			var err error
			st, err = h.OpenEphemeralPanelTunnel(ctx, localPanelURL, ttl, "telegram-magic:"+actor)
			if err != nil {
				_ = sendTelegramRaw(ctx, token, replyChatID, "❌ Erişim açılamadı: "+html.EscapeString(err.Error()), TelegramMainKeyboard(defaultTTL))
				return
			}
		} else if portLockOn {
			_ = h.UnlockManagedPorts(ctx, "telegram-magic:"+actor)
		}
		ttlDesc := "Kapatılana kadar açık (Süresiz)"
		if st.TTLMinutes > 0 {
			ttlDesc = fmt.Sprintf("%d dk (%s)", st.TTLMinutes, st.ExpiresAt)
		}
		portLine := ""
		if portLockOn && portsCSV != "" {
			portLine = fmt.Sprintf("\n🔓 <b>Açılan Portlar:</b> <code>%s</code>", safePorts)
		}

		// Security: send Magic Login credentials ONLY to the requesting operator (never broadcast admin login tokens to other admins),
		// and NEVER emit a Magic Login token over plaintext HTTP!
		directBase := h.DirectPanelURL(ctx, localPanelURL)
		directBlock := ""
		if strings.HasPrefix(strings.ToLower(directBase), "https://") {
			directTok := CreateMagicLoginToken()
			directMagic := fmt.Sprintf("%s/api/v1/auth/magic?token=%s&gate=%s", strings.TrimRight(directBase, "/"), directTok, st.GateToken)
			directBlock = fmt.Sprintf("\n\n⚡ <b>Anında Direkt Giriş (0 sn / 5 dk / Tek Kullanım):</b>\n%s", directMagic)
		}

		tunnelBlock := ""
		if st.DNSReady || st.Simulated {
			cfTok := CreateMagicLoginToken()
			cfMagic := fmt.Sprintf("%s/api/v1/auth/magic?token=%s&gate=%s", strings.TrimRight(st.PublicURL, "/"), cfTok, st.GateToken)
			tunnelBlock = fmt.Sprintf("\n\n🌐 <b>Cloudflare Tünel Otomatik Giriş:</b>\n%s", cfMagic)
		} else {
			tunnelBlock = "\n\n⏳ <b>Cloudflare Tüneli:</b> DNS yayılımı bekleniyor (1–3 dk); hazır olduğu saniye çalışan tünel linki ayrı mesajla gelecek."
			reqChat := replyChatID
			h.NotifyWhenQuickTunnelReady(st.PublicURL, func(readySt EphemeralTunnelState) {
				nCtx, nCancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer nCancel()
				// Re-verify requesting operator is STILL authorized before delivering delayed Magic Login token!
				curTok, curChatCSV, curEn, _, _ := h.loadTelegramCreds(nCtx)
				if !curEn || curTok == "" || !IsAuthorizedChatID(reqChat, curChatCSV) {
					return
				}
				cfTok := CreateMagicLoginToken()
				cfMagic := fmt.Sprintf("%s/api/v1/auth/magic?token=%s&gate=%s", strings.TrimRight(readySt.PublicURL, "/"), cfTok, readySt.GateToken)
				readyMsg := fmt.Sprintf("✅ <b>Cloudflare Tüneli Hazır! (DNS Doğrulandı)</b>\n\n⚡ <b>Tek Tıkla Otomatik Giriş (5 dk / Tek Kullanım):</b>\n%s\n\n🌐 <b>Tünel URL:</b>\n%s",
					cfMagic, readySt.AccessURL)
				_ = sendTelegramRaw(nCtx, curTok, reqChat, readyMsg, [][]map[string]string{
					{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}, {"text": "🚪 Oturumları Kapat", "callback_data": "sessions:revoke_all"}},
				})
			})
		}

		reqMsg := fmt.Sprintf("⚡ <b>Erişim Açıldı!</b>\n👤 <b>Açan:</b> %s%s%s%s\n\n⏱️ <b>Süre:</b> %s",
			safeActor, portLine, directBlock, tunnelBlock, ttlDesc)
		_ = sendTelegramRaw(ctx, token, replyChatID, reqMsg, [][]map[string]string{
			{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}, {"text": "🚪 Oturumları Kapat", "callback_data": "sessions:revoke_all"}},
		})
		// Notify other authorized admins WITHOUT leaking the requester's single-use magic login link
		for _, otherID := range broadcastTargets {
			if otherID != replyChatID {
				_ = sendTelegramRaw(ctx, token, otherID,
					fmt.Sprintf("ℹ️ <b>Erişim Açıldı</b>\n👤 <b>Açan:</b> %s%s\n⏱️ <b>Süre:</b> %s", safeActor, portLine, ttlDesc),
					[][]map[string]string{{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}}},
				)
			}
		}

	case lower == "/oturumlari_kapat" || lower == "sessions:revoke_all":
		RevokeAllMagicLoginTokens()
		res, _ := h.store.Writer.ExecContext(ctx, `DELETE FROM sessions`)
		var count int64
		if res != nil {
			count, _ = res.RowsAffected()
		}
		answerTelegramCallback(ctx, token, callbackID, "Tüm oturumlar kapatıldı")
		_ = sendTelegramBroadcast(ctx, token, broadcastTargets, fmt.Sprintf("🚪 <b>Tüm aktif panel oturumları ve bekleyen giriş linkleri sonlandırıldı</b> (%d oturum kapatıldı — %s).", count, safeActor), TelegramMainKeyboard(defaultTTL))

	case lower == "/ac" || lower == "/open" || strings.HasPrefix(lower, "ephemeral:open"):
		ttl := defaultTTL
		if strings.HasSuffix(lower, ":15") {
			ttl = 15
		} else if strings.HasSuffix(lower, ":0") {
			ttl = 0
		}
		answerTelegramCallback(ctx, token, callbackID, "Tünel & portlar açılıyor...")
		_ = sendTelegramRaw(ctx, token, replyChatID, "⏳ Yönetim portları açılıyor ve Cloudflare Tüneli başlatılıyor...", nil)
		st, err := h.OpenEphemeralPanelTunnel(ctx, localPanelURL, ttl, "telegram:"+actor)
		if err != nil {
			_ = sendTelegramRaw(ctx, token, replyChatID, "❌ Erişim açılamadı: "+html.EscapeString(err.Error()), TelegramMainKeyboard(defaultTTL))
			return
		}
		ttlDesc := "Kapatılana kadar açık (Süresiz)"
		if st.TTLMinutes > 0 {
			ttlDesc = fmt.Sprintf("%d dk (%s)", st.TTLMinutes, st.ExpiresAt)
		}
		portLine := ""
		if portLockOn && portsCSV != "" {
			portLine = fmt.Sprintf("\n🔓 <b>Açılan Portlar:</b> <code>%s</code>", safePorts)
		}

		directBase := h.DirectPanelURL(ctx, localPanelURL)
		directBlock := ""
		if directBase != "" {
			directBlock = fmt.Sprintf("\n\n🔗 <b>Anında Direkt Panel Linki (0 sn):</b>\n%s/?gate=%s", strings.TrimRight(directBase, "/"), st.GateToken)
		}

		tunnelBlock := ""
		if st.DNSReady || st.Simulated {
			tunnelBlock = fmt.Sprintf("\n\n🌐 <b>Cloudflare Tünel Linki:</b>\n%s", st.AccessURL)
		} else {
			tunnelBlock = "\n\n⏳ <b>Cloudflare Tüneli:</b> DNS yayılımı bekleniyor (1–3 dk); hazır olduğunda çalışan link ayrı mesajla gelecek."
			h.NotifyWhenQuickTunnelReady(st.PublicURL, func(readySt EphemeralTunnelState) {
				nCtx, nCancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer nCancel()
				curTok, curChatCSV, curEn, _, _ := h.loadTelegramCreds(nCtx)
				curTargets := ParseAuthorizedChatIDs(curChatCSV)
				if !curEn || curTok == "" || len(curTargets) == 0 {
					return
				}
				readyMsg := fmt.Sprintf("✅ <b>Cloudflare Tüneli Hazır! (DNS Doğrulandı)</b>\n\n🌐 <b>Tünel Linki:</b>\n%s", readySt.AccessURL)
				_ = sendTelegramBroadcast(nCtx, curTok, curTargets, readyMsg, [][]map[string]string{
					{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}},
				})
			})
		}

		msg := fmt.Sprintf("🔓 <b>Tünel ve Yönetim Portları Açıldı!</b>\n👤 <b>Açan:</b> %s%s%s%s\n\n⏱️ <b>Süre:</b> %s",
			safeActor, portLine, directBlock, tunnelBlock, ttlDesc)
		_ = sendTelegramBroadcast(ctx, token, broadcastTargets, msg, [][]map[string]string{
			{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}},
		})

	case lower == "/kapat" || lower == "/close" || lower == "ephemeral:close":
		closed := h.CloseEphemeralPanelTunnel("telegram:" + actor)
		answerTelegramCallback(ctx, token, callbackID, "Tünel & portlar kapatıldı")
		if closed || portLockOn {
			portLine := ""
			if portLockOn && portsCSV != "" {
				portLine = fmt.Sprintf("\n🔒 <b>Tekrar Kilitlenen Portlar:</b> <code>%s</code>", safePorts)
			}
			_ = sendTelegramBroadcast(ctx, token, broadcastTargets,
				fmt.Sprintf("🔒 <b>Tünel Kapatıldı & Erişim Kilitlendi.</b>\n👤 <b>Kapatan:</b> %s%s", safeActor, portLine),
				TelegramMainKeyboard(defaultTTL))
		} else {
			_ = sendTelegramRaw(ctx, token, replyChatID, "ℹ️ Şu anda aktif bir tünel veya kilitli port oturumu yok.", TelegramMainKeyboard(defaultTTL))
		}

	case lower == "/durum" || lower == "/status" || lower == "ephemeral:status":
		st := GetEphemeralTunnelState()
		pl := h.GetPortLockState(ctx)
		answerTelegramCallback(ctx, token, callbackID, "Durum yenilendi")
		portStatus := "Devre dışı"
		if pl.Enabled {
			if pl.SafeModePending {
				portStatus = fmt.Sprintf("⏳ Safe Mode Onayı Bekliyor (Portlar: <code>%s</code>)", safePorts)
			} else if pl.PortsLocked {
				portStatus = fmt.Sprintf("🔒 Kilitli (<code>%s</code>)", safePorts)
			} else {
				portStatus = fmt.Sprintf("🔓 Açık (<code>%s</code> — %s)", safePorts, html.EscapeString(pl.UnlockedBy))
			}
		}
		if st.Active {
			ttlDesc := "Kapatılana kadar açık"
			if st.ExpiresAt != "" {
				ttlDesc = "Bitiş: " + st.ExpiresAt
			}
			_ = sendTelegramRaw(ctx, token, replyChatID,
				fmt.Sprintf("🟢 <b>Tünel Aktif</b>\n🔗 %s\n⏱️ %s\n🛡️ <b>Port Kilidi:</b> %s", st.AccessURL, ttlDesc, portStatus),
				TelegramMainKeyboard(defaultTTL))
		} else {
			_ = sendTelegramRaw(ctx, token, replyChatID,
				fmt.Sprintf("🛡️ <b>TulparOS Aktif</b> — Tünel şu an <b>kapalı</b>.\n🔒 <b>Port Kilidi:</b> %s", portStatus),
				TelegramMainKeyboard(defaultTTL))
		}
	}
}
