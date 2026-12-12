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
	"time"
)

// TelegramAPIBaseURL can be overridden in unit tests.
var TelegramAPIBaseURL = "https://api.telegram.org"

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
			{"text": fmt.Sprintf("🔓 Panel Tüneli Aç (%d dk)", ttl), "callback_data": fmt.Sprintf("ephemeral:open:%d", ttl)},
			{"text": "🔓 Hızlı (15 dk)", "callback_data": "ephemeral:open:15"},
		},
		{
			{"text": "🔒 Tüneli Kapat", "callback_data": "ephemeral:close"},
			{"text": "📊 Durum", "callback_data": "ephemeral:status"},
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
