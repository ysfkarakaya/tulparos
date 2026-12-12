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

// CreateMagicLoginToken generates a single-use 2-minute admin auto-login token.
func CreateMagicLoginToken() string {
	tok := randHex(32)
	magicMu.Lock()
	now := time.Now().UTC()
	for k, exp := range magicTokens {
		if now.After(exp) {
			delete(magicTokens, k)
		}
	}
	magicTokens[tok] = now.Add(2 * time.Minute)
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

	// Persist detected Chat ID (and encrypted token if newly supplied) immediately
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
		`, tokEnc, chatID)
	} else {
		_, _ = h.store.Writer.ExecContext(ctx, `
			UPDATE panel_access_shield SET telegram_chat_id = ?, telegram_enabled = 1,
			       updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = 1
		`, chatID)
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
		return "", "", false, false, 30
	}
	token = strings.TrimSpace(tokEnc)
	if token != "" && h.vault != nil {
		if dec, dErr := h.vault.Decrypt(token); dErr == nil {
			token = dec
		}
	}
	if ttl < 5 {
		ttl = 30
	}
	return token, strings.TrimSpace(chatID), en == 1, notif == 1, ttl
}

// SendTelegramMessage sends a message with optional inline keyboard buttons via Telegram Bot API.
func (h *HostingService) SendTelegramMessage(ctx context.Context, text string, inlineKeyboard [][]map[string]string) error {
	token, chatID, _, _, _ := h.loadTelegramCreds(ctx)
	if token == "" || chatID == "" {
		return errors.New("Telegram Bot Token and Chat ID are required")
	}
	return sendTelegramRaw(ctx, token, chatID, text, inlineKeyboard)
}

func sendTelegramRaw(ctx context.Context, token, chatID, text string, inlineKeyboard [][]map[string]string) error {
	payload := map[string]any{
		"chat_id":    chatID,
		"text":       text,
		"parse_mode": "HTML",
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
	return [][]map[string]string{
		{
			{"text": fmt.Sprintf("⚡ Tünel Aç & Otomatik Gir (%d dk)", ttl), "callback_data": fmt.Sprintf("ephemeral:magic:%d", ttl)},
		},
		{
			{"text": fmt.Sprintf("🔓 Sadece Tünel Aç (%d dk)", ttl), "callback_data": fmt.Sprintf("ephemeral:open:%d", ttl)},
			{"text": "🔒 Tüneli Kapat", "callback_data": "ephemeral:close"},
		},
		{
			{"text": "📊 Durum", "callback_data": "ephemeral:status"},
			{"text": "🚪 Tüm Oturumları Kapat", "callback_data": "sessions:revoke_all"},
		},
	}
}

// TestTelegramGuard sends a live verification message + interactive control menu to the configured Telegram chat.
func (h *HostingService) TestTelegramGuard(ctx context.Context) error {
	_, _, _, _, ttl := h.loadTelegramCreds(ctx)
	msg := "🛡️ <b>TulparOS Uzaktan Erişim Kalkanı Aktif!</b>\nAşağıdaki butonlarla tek tıkla geçici panel tüneli açıp kapatabilirsin."
	return h.SendTelegramMessage(ctx, msg, TelegramMainKeyboard(ttl))
}

// NotifyTelegramLoginEvent alerts the operator on Telegram when someone logs in or fails auth repeatedly.
func (h *HostingService) NotifyTelegramLoginEvent(ctx context.Context, success bool, username, ip, reason string) {
	token, chatID, enabled, notify, ttl := h.loadTelegramCreds(ctx)
	if !enabled || !notify || token == "" || chatID == "" {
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
		_ = sendTelegramRaw(nCtx, token, chatID, msg, TelegramMainKeyboard(ttl))
	}()
}

// StartTelegramGuardLoop polls Telegram Bot API for operator commands (/start, /ac, /kapat, /durum)
// and inline keyboard button clicks when telegram_enabled is active.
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
			token, chatID, enabled, _, ttl := h.loadTelegramCreds(ctx)
			if !enabled || token == "" || chatID == "" {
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
							ID int64 `json:"id"`
						} `json:"chat"`
						Text string `json:"text"`
					} `json:"message"`
					CallbackQuery *struct {
						ID   string `json:"id"`
						Data string `json:"data"`
						From struct {
							ID int64 `json:"id"`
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
				if u.Message != nil && fmt.Sprintf("%d", u.Message.Chat.ID) == chatID {
					h.handleTelegramCommand(ctx, token, chatID, localPanelURL, ttl, strings.TrimSpace(u.Message.Text), "")
				}
				if u.CallbackQuery != nil {
					senderChat := fmt.Sprintf("%d", u.CallbackQuery.From.ID)
					if u.CallbackQuery.Message != nil {
						senderChat = fmt.Sprintf("%d", u.CallbackQuery.Message.Chat.ID)
					}
					if senderChat == chatID {
						h.handleTelegramCommand(ctx, token, chatID, localPanelURL, ttl, u.CallbackQuery.Data, u.CallbackQuery.ID)
					}
				}
			}
		}
	}()
}

func (h *HostingService) handleTelegramCommand(ctx context.Context, token, chatID, localPanelURL string, defaultTTL int, cmd, callbackID string) {
	lower := strings.ToLower(strings.TrimSpace(cmd))
	switch {
	case lower == "/start" || lower == "/menu":
		answerTelegramCallback(ctx, token, callbackID, "Menü açıldı")
		_ = sendTelegramRaw(ctx, token, chatID,
			"🛡️ <b>TulparOS Uzaktan Erişim Kalkanı</b>\nBir buton seçerek geçici Cloudflare Panel Tünelini yönetebilirsin:",
			TelegramMainKeyboard(defaultTTL))

	case lower == "/giris" || lower == "/magic" || strings.HasPrefix(lower, "ephemeral:magic"):
		ttl := defaultTTL
		answerTelegramCallback(ctx, token, callbackID, "Tünel & tek kullanımlık giriş hazırlanıyor...")
		_ = sendTelegramRaw(ctx, token, chatID, "⏳ Geçici tünel ve tek kullanımlık şifresiz giriş linki oluşturuluyor...", nil)
		st := GetEphemeralTunnelState()
		if !st.Active {
			var err error
			st, err = h.OpenEphemeralPanelTunnel(ctx, localPanelURL, ttl, "telegram-magic")
			if err != nil {
				_ = sendTelegramRaw(ctx, token, chatID, "❌ Tünel açılamadı: "+err.Error(), TelegramMainKeyboard(defaultTTL))
				return
			}
		}
		magicTok := CreateMagicLoginToken()
		magicURL := fmt.Sprintf("%s/api/v1/auth/magic?token=%s&gate=%s", strings.TrimRight(st.PublicURL, "/"), magicTok, st.GateToken)
		msg := fmt.Sprintf("⚡ <b>Tek Tıkla Otomatik Giriş Hazır!</b>\n\n🔗 <b>Şifresiz Admin Linki (2 dk / Tek Kullanım):</b>\n%s\n\n⏱️ <b>Tünel Kapanış:</b> %d dk",
			magicURL, st.TTLMinutes)
		_ = sendTelegramRaw(ctx, token, chatID, msg, [][]map[string]string{
			{{"text": "🔒 Tüneli Kapat", "callback_data": "ephemeral:close"}, {"text": "🚪 Oturumları Kapat", "callback_data": "sessions:revoke_all"}},
		})

	case lower == "/oturumlari_kapat" || lower == "sessions:revoke_all":
		res, _ := h.store.Writer.ExecContext(ctx, `DELETE FROM sessions`)
		var count int64
		if res != nil {
			count, _ = res.RowsAffected()
		}
		answerTelegramCallback(ctx, token, callbackID, "Tüm oturumlar kapatıldı")
		_ = sendTelegramRaw(ctx, token, chatID, fmt.Sprintf("🚪 <b>Tüm aktif panel oturumları sonlandırıldı</b> (%d oturum kapatıldı).", count), TelegramMainKeyboard(defaultTTL))

	case lower == "/ac" || lower == "/open" || strings.HasPrefix(lower, "ephemeral:open"):
		ttl := defaultTTL
		if strings.HasSuffix(lower, ":15") {
			ttl = 15
		}
		answerTelegramCallback(ctx, token, callbackID, "Geçici tünel açılıyor...")
		_ = sendTelegramRaw(ctx, token, chatID, "⏳ Geçici Cloudflare Panel Tüneli başlatılıyor...", nil)
		st, err := h.OpenEphemeralPanelTunnel(ctx, localPanelURL, ttl, "telegram")
		if err != nil {
			_ = sendTelegramRaw(ctx, token, chatID, "❌ Tünel açılamadı: "+err.Error(), TelegramMainKeyboard(defaultTTL))
			return
		}
		modeNote := "Canlı Cloudflare Quick Tunnel"
		if st.Simulated {
			modeNote = "Simülasyon Modu (cloudflared binary kurulu değil)"
		}
		msg := fmt.Sprintf("🔓 <b>Geçici Panel Tüneli Açıldı!</b>\n\n🔗 <b>Giriş Linki:</b>\n%s\n\n⏱️ <b>Otomatik Kapanış:</b> %d dk (%s)\n📡 <b>Mod:</b> %s",
			st.AccessURL, st.TTLMinutes, st.ExpiresAt, modeNote)
		_ = sendTelegramRaw(ctx, token, chatID, msg, [][]map[string]string{
			{{"text": "🔒 Tüneli Şimdi Kapat", "callback_data": "ephemeral:close"}},
		})

	case lower == "/kapat" || lower == "/close" || lower == "ephemeral:close":
		closed := h.CloseEphemeralPanelTunnel("telegram command")
		answerTelegramCallback(ctx, token, callbackID, "Tünel kapatıldı")
		if closed {
			_ = sendTelegramRaw(ctx, token, chatID, "🔒 <b>Geçici Panel Tüneli Kapatıldı.</b> Bağlantı ve giriş anahtarı iptal edildi.", TelegramMainKeyboard(defaultTTL))
		} else {
			_ = sendTelegramRaw(ctx, token, chatID, "ℹ️ Şu anda aktif bir geçici panel tüneli yok.", TelegramMainKeyboard(defaultTTL))
		}

	case lower == "/durum" || lower == "/status" || lower == "ephemeral:status":
		st := GetEphemeralTunnelState()
		answerTelegramCallback(ctx, token, callbackID, "Durum yenilendi")
		if st.Active {
			_ = sendTelegramRaw(ctx, token, chatID,
				fmt.Sprintf("🟢 <b>Geçici Tünel Aktif</b>\n🔗 %s\n⏱️ Bitiş: %s", st.AccessURL, st.ExpiresAt),
				TelegramMainKeyboard(defaultTTL))
		} else {
			_ = sendTelegramRaw(ctx, token, chatID,
				"🛡️ <b>TulparOS Aktif</b> — Geçici panel tüneli şu an <b>kapalı</b>.",
				TelegramMainKeyboard(defaultTTL))
		}
	}
}
