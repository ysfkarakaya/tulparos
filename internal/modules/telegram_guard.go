package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// TelegramAPIBaseURL can be overridden in unit tests.
var TelegramAPIBaseURL = "https://api.telegram.org"

// Single-use, short-lived (2 minute) cryptographic Magic Login tokens.
var (
	magicMu     sync.Mutex
	magicTokens = map[string]time.Time{}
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

// DetectTelegramChatID polls Telegram getUpdates once using the supplied (or stored) bot token
// to automatically detect the operator's Chat ID after they send /start to their bot!
func (h *HostingService) DetectTelegramChatID(ctx context.Context, suppliedToken string) (chatID, senderName string, err error) {
	token := strings.TrimSpace(suppliedToken)
	if token == "" {
		token, _, _, _, _ = h.loadTelegramCreds(ctx)
	}
	if token == "" {
		return "", "", errors.New("Telegram Bot Token girin (@BotFather'dan alınan token)")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, TelegramAPIBaseURL+"/bot"+token+"/getUpdates?limit=25", nil)
	if err != nil {
		return "", "", err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("telegram bağlantısı kurulamadı: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var data struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		Result      []struct {
			Message *struct {
				Chat struct {
					ID        int64  `json:"id"`
					Username  string `json:"username"`
					FirstName string `json:"first_name"`
				} `json:"chat"`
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
		if m := data.Result[i].Message; m != nil && m.Chat.ID != 0 {
			chatID = fmt.Sprintf("%d", m.Chat.ID)
			senderName = strings.TrimSpace(m.Chat.FirstName)
			if m.Chat.Username != "" {
				senderName += " (@" + m.Chat.Username + ")"
			}
			break
		}
	}
	if chatID == "" {
		return "", "", errors.New("henüz mesaj bulunamadı — önce Telegram'da botuna /start yazıp tekrar dene")
	}

	// Persist detected Chat ID (appending to existing authorized list instead of overwriting other admins)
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
			if enc, eErr := h.vault.Encrypt(token); eErr == nil {
				tokEnc = enc
			}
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

// SendTelegramMessage broadcasts a message with optional inline keyboard buttons to all authorized Telegram Chat IDs.
func (h *HostingService) SendTelegramMessage(ctx context.Context, text string, inlineKeyboard [][]map[string]string) error {
	token, chatIDCSV, _, _, _ := h.loadTelegramCreds(ctx)
	chatIDs := ParseAuthorizedChatIDs(chatIDCSV)
	if token == "" || len(chatIDs) == 0 {
		return errors.New("Telegram Bot Token and at least one authorized Chat ID are required")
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
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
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

// TestTelegramGuard sends a live verification message + interactive control menu to all authorized Telegram chats.
func (h *HostingService) TestTelegramGuard(ctx context.Context) error {
	_, _, _, _, ttl := h.loadTelegramCreds(ctx)
	cfg, _ := h.GetAccessShieldConfig(ctx)
	lockInfo := "Kapalı"
	if cfg != nil && cfg.PortLockEnabled {
		lockInfo = fmt.Sprintf("Aktif (Portlar: <code>%s</code>)", cfg.PortLockPortsCSV)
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
	go func() {
		nCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		var msg string
		if success {
			msg = fmt.Sprintf("✅ <b>TulparOS Panel Girişi</b>\nKullanıcı: <code>%s</code>\nIP: <code>%s</code>\nZaman: %s",
				username, ip, time.Now().Format("15:04:05"))
		} else {
			msg = fmt.Sprintf("🚨 <b>TulparOS Başarısız Giriş</b>\nDeneme: <code>%s</code>\nIP: <code>%s</code>\nSebep: %s",
				username, ip, reason)
		}
		_ = sendTelegramBroadcast(nCtx, token, chatIDs, msg, TelegramMainKeyboard(ttl))
	}()
}

// StartTelegramGuardLoop polls Telegram Bot API for operator commands (/start, /ac, /kapat, /durum, /onayla, /iptal)
// and inline keyboard button clicks from any authorized Chat ID when telegram_enabled is active.
func (h *HostingService) StartTelegramGuardLoop(ctx context.Context, localPanelURL string) {
	go func() {
		var offset int64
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

			reqURL := fmt.Sprintf("%s/bot%s/getUpdates?timeout=20&offset=%d", TelegramAPIBaseURL, token, offset)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
			if err != nil {
				time.Sleep(5 * time.Second)
				continue
			}
			resp, err := client.Do(req)
			if err != nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(5 * time.Second):
					continue
				}
			}
			var upd struct {
				OK     bool `json:"ok"`
				Result []struct {
					UpdateID int64 `json:"update_id"`
					Message  *struct {
						Chat struct {
							ID        int64  `json:"id"`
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
							Chat struct {
								ID int64 `json:"id"`
							} `json:"chat"`
						} `json:"message"`
					} `json:"callback_query"`
				} `json:"result"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&upd)
			_ = resp.Body.Close()

			for _, u := range upd.Result {
				if u.UpdateID >= offset {
					offset = u.UpdateID + 1
				}
				if u.Message != nil {
					senderChat := fmt.Sprintf("%d", u.Message.Chat.ID)
					fromID := senderChat
					actor := formatTelegramActor(u.Message.Chat.FirstName, u.Message.Chat.Username, senderChat)
					if u.Message.From != nil && u.Message.From.ID != 0 {
						fromID = fmt.Sprintf("%d", u.Message.From.ID)
						actor = formatTelegramActor(u.Message.From.FirstName, u.Message.From.Username, fromID)
					}
					if IsAuthorizedChatID(senderChat, chatIDCSV) || IsAuthorizedChatID(fromID, chatIDCSV) {
						h.ProcessTelegramCommand(ctx, token, senderChat, authChatIDs, actor, localPanelURL, ttl, strings.TrimSpace(u.Message.Text), "")
					}
				}
				if u.CallbackQuery != nil {
					fromID := fmt.Sprintf("%d", u.CallbackQuery.From.ID)
					replyChat := fromID
					if u.CallbackQuery.Message != nil && u.CallbackQuery.Message.Chat.ID != 0 {
						replyChat = fmt.Sprintf("%d", u.CallbackQuery.Message.Chat.ID)
					}
					actor := formatTelegramActor(u.CallbackQuery.From.FirstName, u.CallbackQuery.From.Username, fromID)
					if IsAuthorizedChatID(replyChat, chatIDCSV) || IsAuthorizedChatID(fromID, chatIDCSV) {
						h.ProcessTelegramCommand(ctx, token, replyChat, authChatIDs, actor, localPanelURL, ttl, u.CallbackQuery.Data, u.CallbackQuery.ID)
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

// ProcessTelegramCommand executes an authorized Telegram operator command or inline button callback.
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

	switch {
	case lower == "/start" || lower == "/menu":
		answerTelegramCallback(ctx, token, callbackID, "Menü açıldı")
		_ = sendTelegramRaw(ctx, token, replyChatID,
			"🛡️ <b>TulparOS Uzaktan Erişim Kalkanı</b>\nBir buton seçerek Cloudflare Tünelini ve kilitli yönetim portlarını yönetebilirsin:",
			TelegramMainKeyboard(defaultTTL))

	case lower == "/onayla" || lower == "portlock:confirm":
		answerTelegramCallback(ctx, token, callbackID, "Port kilidi onaylandı")
		if err := h.ConfirmPortLockSafeMode(ctx, actor); err != nil {
			_ = sendTelegramRaw(ctx, token, replyChatID, "❌ Onay kaydedilemedi: "+err.Error(), TelegramMainKeyboard(defaultTTL))
			return
		}
		msg := fmt.Sprintf("🛡️ <b>Port Kilidi Kalıcı Olarak Onaylandı!</b>\n👤 <b>Onaylayan:</b> %s\n🔒 <b>Kilitli Portlar:</b> <code>%s</code>\n\nArtık bu portlar dışarıya kapalı. İstediğin zaman aşağıdaki butonla hem portları hem Cloudflare tünelini açabilirsin.",
			actor, portsCSV)
		_ = sendTelegramBroadcast(ctx, token, broadcastTargets, msg, TelegramMainKeyboard(defaultTTL))

	case lower == "/iptal" || lower == "portlock:rollback":
		answerTelegramCallback(ctx, token, callbackID, "Port kilidi iptal edildi")
		_ = h.RollbackPortLock(ctx, "Telegram üzerinden "+actor+" tarafından iptal edildi")

	case lower == "/giris" || lower == "/magic" || strings.HasPrefix(lower, "ephemeral:magic"):
		ttl := defaultTTL
		answerTelegramCallback(ctx, token, callbackID, "Portlar, tünel & tek kullanımlık giriş hazırlanıyor...")
		_ = sendTelegramRaw(ctx, token, replyChatID, "⏳ Yönetim portları açılıyor ve Cloudflare Tüneli başlatılıyor...", nil)
		st := GetEphemeralTunnelState()
		if !st.Active {
			var err error
			st, err = h.OpenEphemeralPanelTunnel(ctx, localPanelURL, ttl, "telegram-magic:"+actor)
			if err != nil {
				_ = sendTelegramRaw(ctx, token, replyChatID, "❌ Erişim açılamadı: "+err.Error(), TelegramMainKeyboard(defaultTTL))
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
			portLine = fmt.Sprintf("\n🔓 <b>Açılan Portlar:</b> <code>%s</code>", portsCSV)
		}

		directBase := h.DirectPanelURL(ctx, localPanelURL)
		directBlock := ""
		if directBase != "" {
			directTok := CreateMagicLoginToken()
			directMagic := fmt.Sprintf("%s/api/v1/auth/magic?token=%s&gate=%s", strings.TrimRight(directBase, "/"), directTok, st.GateToken)
			directBlock = fmt.Sprintf("\n\n⚡ <b>Anında Direkt Giriş (0 sn / Tek Kullanım):</b>\n%s", directMagic)
		}

		tunnelBlock := ""
		if st.DNSReady || st.Simulated {
			cfTok := CreateMagicLoginToken()
			cfMagic := fmt.Sprintf("%s/api/v1/auth/magic?token=%s&gate=%s", strings.TrimRight(st.PublicURL, "/"), cfTok, st.GateToken)
			tunnelBlock = fmt.Sprintf("\n\n🌐 <b>Cloudflare Tünel Otomatik Giriş:</b>\n%s", cfMagic)
		} else {
			tunnelBlock = "\n\n⏳ <b>Cloudflare Tüneli:</b> DNS yayılımı bekleniyor (1–3 dk); hazır olduğu saniye çalışan tünel linki ayrı mesajla gelecek."
			targetsCopy := append([]string(nil), broadcastTargets...)
			h.NotifyWhenQuickTunnelReady(st.PublicURL, func(readySt EphemeralTunnelState) {
				cfTok := CreateMagicLoginToken()
				cfMagic := fmt.Sprintf("%s/api/v1/auth/magic?token=%s&gate=%s", strings.TrimRight(readySt.PublicURL, "/"), cfTok, readySt.GateToken)
				nCtx, nCancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer nCancel()
				readyMsg := fmt.Sprintf("✅ <b>Cloudflare Tüneli Hazır! (DNS Doğrulandı)</b>\n\n⚡ <b>Tek Tıkla Otomatik Giriş (5 dk / Tek Kullanım):</b>\n%s\n\n🌐 <b>Tünel URL:</b>\n%s",
					cfMagic, readySt.AccessURL)
				_ = sendTelegramBroadcast(nCtx, token, targetsCopy, readyMsg, [][]map[string]string{
					{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}, {"text": "🚪 Oturumları Kapat", "callback_data": "sessions:revoke_all"}},
				})
			})
		}

		msg := fmt.Sprintf("⚡ <b>Erişim Açıldı!</b>\n👤 <b>Açan:</b> %s%s%s%s\n\n⏱️ <b>Süre:</b> %s",
			actor, portLine, directBlock, tunnelBlock, ttlDesc)
		_ = sendTelegramBroadcast(ctx, token, broadcastTargets, msg, [][]map[string]string{
			{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}, {"text": "🚪 Oturumları Kapat", "callback_data": "sessions:revoke_all"}},
		})

	case lower == "/oturumlari_kapat" || lower == "sessions:revoke_all":
		res, _ := h.store.Writer.ExecContext(ctx, `DELETE FROM sessions`)
		var count int64
		if res != nil {
			count, _ = res.RowsAffected()
		}
		answerTelegramCallback(ctx, token, callbackID, "Tüm oturumlar kapatıldı")
		_ = sendTelegramBroadcast(ctx, token, broadcastTargets, fmt.Sprintf("🚪 <b>Tüm aktif panel oturumları sonlandırıldı</b> (%d oturum kapatıldı — %s).", count, actor), TelegramMainKeyboard(defaultTTL))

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
			_ = sendTelegramRaw(ctx, token, replyChatID, "❌ Erişim açılamadı: "+err.Error(), TelegramMainKeyboard(defaultTTL))
			return
		}
		ttlDesc := "Kapatılana kadar açık (Süresiz)"
		if st.TTLMinutes > 0 {
			ttlDesc = fmt.Sprintf("%d dk (%s)", st.TTLMinutes, st.ExpiresAt)
		}
		portLine := ""
		if portLockOn && portsCSV != "" {
			portLine = fmt.Sprintf("\n🔓 <b>Açılan Portlar:</b> <code>%s</code>", portsCSV)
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
			targetsCopy := append([]string(nil), broadcastTargets...)
			h.NotifyWhenQuickTunnelReady(st.PublicURL, func(readySt EphemeralTunnelState) {
				nCtx, nCancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer nCancel()
				readyMsg := fmt.Sprintf("✅ <b>Cloudflare Tüneli Hazır! (DNS Doğrulandı)</b>\n\n🌐 <b>Tünel Linki:</b>\n%s", readySt.AccessURL)
				_ = sendTelegramBroadcast(nCtx, token, targetsCopy, readyMsg, [][]map[string]string{
					{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}},
				})
			})
		}

		msg := fmt.Sprintf("🔓 <b>Tünel ve Yönetim Portları Açıldı!</b>\n👤 <b>Açan:</b> %s%s%s%s\n\n⏱️ <b>Süre:</b> %s",
			actor, portLine, directBlock, tunnelBlock, ttlDesc)
		_ = sendTelegramBroadcast(ctx, token, broadcastTargets, msg, [][]map[string]string{
			{{"text": "🔒 Tüneli & Portları Kapat", "callback_data": "ephemeral:close"}},
		})

	case lower == "/kapat" || lower == "/close" || lower == "ephemeral:close":
		closed := h.CloseEphemeralPanelTunnel("telegram:" + actor)
		answerTelegramCallback(ctx, token, callbackID, "Tünel & portlar kapatıldı")
		if closed || portLockOn {
			portLine := ""
			if portLockOn && portsCSV != "" {
				portLine = fmt.Sprintf("\n🔒 <b>Tekrar Kilitlenen Portlar:</b> <code>%s</code>", portsCSV)
			}
			_ = sendTelegramBroadcast(ctx, token, broadcastTargets,
				fmt.Sprintf("🔒 <b>Tünel Kapatıldı & Erişim Kilitlendi.</b>\n👤 <b>Kapatan:</b> %s%s", actor, portLine),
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
				portStatus = fmt.Sprintf("⏳ Safe Mode Onayı Bekliyor (Portlar: <code>%s</code>)", portsCSV)
			} else if pl.PortsLocked {
				portStatus = fmt.Sprintf("🔒 Kilitli (<code>%s</code>)", portsCSV)
			} else {
				portStatus = fmt.Sprintf("🔓 Açık (<code>%s</code> — %s)", portsCSV, pl.UnlockedBy)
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
