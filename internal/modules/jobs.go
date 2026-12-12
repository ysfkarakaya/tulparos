package modules

import (
	"context"
	"encoding/json"
	"time"
)

// Standard lifecycle statuses used across all long-running TulparOS operations.
const (
	JobStatusPending     = "pending"
	JobStatusRunning     = "running"
	JobStatusVerifying   = "verifying"
	JobStatusCompleted   = "completed"
	JobStatusFailed      = "failed"
	JobStatusRollingBack = "rolling_back"
	JobStatusRolledBack  = "rolled_back"
	JobStatusSimulated   = "simulated"
)

// JobRecord represents a persistent operation tracked in background_jobs.
type JobRecord struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Target     string         `json:"target"`
	Status     string         `json:"status"`
	Message    string         `json:"message"`
	Meta       map[string]any `json:"meta,omitempty"`
	StartedAt  string         `json:"started_at"`
	FinishedAt string         `json:"finished_at,omitempty"`
}

// StartJob inserts a persistent job entry with status='running' and returns its ID.
func (h *HostingService) StartJob(ctx context.Context, kind, target, message string) string {
	id := newModID("job")
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = h.store.Writer.ExecContext(ctx, `
		INSERT INTO background_jobs (id, kind, target, status, message, meta_json, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, '{}', ?, '')
	`, id, kind, target, JobStatusRunning, message, now)
	return id
}

// UpdateJob updates the status/message of an in-flight job without closing it.
func (h *HostingService) UpdateJob(ctx context.Context, id, status, message string) {
	if id == "" {
		return
	}
	_, _ = h.store.Writer.ExecContext(ctx, `
		UPDATE background_jobs SET status = ?, message = ? WHERE id = ?
	`, status, message, id)
}

// FinishJob finalizes a persistent job with its terminal status, message, and optional metadata.
func (h *HostingService) FinishJob(ctx context.Context, id, status, message string, meta map[string]any) {
	if id == "" {
		return
	}
	metaJSON := "{}"
	if len(meta) > 0 {
		if raw, err := json.Marshal(meta); err == nil {
			metaJSON = string(raw)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = h.store.Writer.ExecContext(ctx, `
		UPDATE background_jobs SET status = ?, message = ?, meta_json = ?, finished_at = ? WHERE id = ?
	`, status, message, metaJSON, now, id)
}

// ListJobs returns recent persistent background jobs in reverse chronological order.
func (h *HostingService) ListJobs(ctx context.Context, limit int) ([]JobRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id, kind, target, status, message, meta_json, started_at, finished_at
		FROM background_jobs
		ORDER BY started_at DESC, rowid DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := []JobRecord{}
	for rows.Next() {
		var r JobRecord
		var metaRaw string
		if err := rows.Scan(&r.ID, &r.Kind, &r.Target, &r.Status, &r.Message, &metaRaw, &r.StartedAt, &r.FinishedAt); err == nil {
			if metaRaw != "" && metaRaw != "{}" {
				var m map[string]any
				if json.Unmarshal([]byte(metaRaw), &m) == nil {
					r.Meta = m
				}
			}
			out = append(out, r)
		}
	}
	return out, nil
}
