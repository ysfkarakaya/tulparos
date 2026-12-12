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
)

// SignWebhookPayload computes HMAC-SHA256 hex signature for outbound webhooks (plan.md §11.3).
func SignWebhookPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// DispatchWebhook sends an HMAC-signed JSON webhook event and returns the HTTP status code.
func DispatchWebhook(ctx context.Context, targetURL, secret, event string, data any) (int, error) {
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

	resp, err := http.DefaultClient.Do(req)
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
		SELECT url, events, secret_enc FROM webhooks WHERE active = 1
	`)
	if err != nil {
		return
	}
	type wh struct{ url, events, sec string }
	var targets []wh
	for rows.Next() {
		var w wh
		if rows.Scan(&w.url, &w.events, &w.sec) == nil {
			targets = append(targets, w)
		}
	}
	_ = rows.Close()

	for _, w := range targets {
		if w.events != "*" && w.events != "" && !containsEvent(w.events, event) {
			continue
		}
		sec := w.sec
		if s.vault != nil && sec != "" {
			if dec, dErr := s.vault.Decrypt(sec); dErr == nil {
				sec = dec
			}
		}
		go func(targetURL, secret string) {
			_, _ = DispatchWebhook(context.Background(), targetURL, secret, event, data)
		}(w.url, sec)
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
