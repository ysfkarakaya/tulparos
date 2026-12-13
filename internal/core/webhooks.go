package core

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/netguard"
)

// SignWebhookPayload computes HMAC-SHA256 hex signature for outbound webhooks (plan.md §11.3).
func SignWebhookPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// DispatchWebhook sends an HMAC-signed JSON webhook event using SSRF-protected transport.
func DispatchWebhook(ctx context.Context, targetURL, secret, event string, data any) (int, error) {
	return dispatchWebhookWithPolicy(ctx, targetURL, secret, event, data, false)
}

func dispatchWebhookWithPolicy(ctx context.Context, targetURL, secret, event string, data any, allowPrivate bool) (int, error) {
	if _, err := netguard.ValidateOutboundURL(targetURL, allowPrivate); err != nil {
		return 0, fmt.Errorf("webhook target blocked: %w", err)
	}
	envelope := map[string]any{
		"event":     event,
		"product":   "TulparOS",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"data":      data,
	}
	payload, err := json.Marshal(envelope)
	if err != nil {
		return 0, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, targetURL, bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TulparOS-Webhook/1.0")
	req.Header.Set("X-TulparOS-Event", event)
	req.Header.Set("X-TulparOS-Signature", SignWebhookPayload(secret, payload))

	client := netguard.NewSafeHTTPClient(8*time.Second, allowPrivate)
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return resp.StatusCode, fmt.Errorf("webhook target returned HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

// EmitWebhookEvent delivers an HMAC-SHA256 signed event to all enabled webhooks subscribed to event (or "*").
func (s *Service) EmitWebhookEvent(ctx context.Context, event string, data any) {
	rows, err := s.store.Reader.QueryContext(ctx, `
		SELECT w.url, w.events_json, w.secret_enc, COALESCE(u.role, '')
		FROM webhooks w
		LEFT JOIN users u ON u.id = w.user_id
		WHERE w.enabled = 1
	`)
	if err != nil {
		return
	}
	type wh struct{ url, eventsJSON, sec, role string }
	var targets []wh
	for rows.Next() {
		var w wh
		if rows.Scan(&w.url, &w.eventsJSON, &w.sec, &w.role) == nil {
			targets = append(targets, w)
		}
	}
	_ = rows.Close()

	for _, w := range targets {
		var events []string
		if err := json.Unmarshal([]byte(w.eventsJSON), &events); err != nil {
			events = splitComma(w.eventsJSON)
		}
		matched := len(events) == 0
		for _, ev := range events {
			if ev == "*" || ev == event {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		sec := w.sec
		if s.vault != nil && sec != "" {
			if dec, dErr := s.vault.Decrypt(sec); dErr == nil {
				sec = dec
			}
		}
		allowPrivate := w.role == RoleAdmin
		go func(targetURL, secret string, priv bool) {
			_, _ = dispatchWebhookWithPolicy(context.Background(), targetURL, secret, event, data, priv)
		}(w.url, sec, allowPrivate)
	}
}

func containsEvent(csv, target string) bool {
	for _, part := range splitComma(csv) {
		if part == target || part == "*" {
			return true
		}
	}
	return false
}

func splitComma(s string) []string {
	var out []string
	cur := ""
	for i := 0; i < len(s); i++ {
		if s[i] == ',' || s[i] == ' ' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
		} else {
			cur += string(s[i])
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
