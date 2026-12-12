package modules

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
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
	JobStatusCancelled   = "cancelled"
)

// JobRecord represents a persistent operation tracked in background_jobs.
type JobRecord struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Target      string         `json:"target"`
	Status      string         `json:"status"`
	ProgressPct int            `json:"progress_pct"`
	Cancellable bool           `json:"cancellable"`
	Message     string         `json:"message"`
	Meta        map[string]any `json:"meta,omitempty"`
	StartedAt   string         `json:"started_at"`
	FinishedAt  string         `json:"finished_at,omitempty"`
}

var (
	jobCancelMu  sync.Mutex
	jobCancels   = map[string]context.CancelFunc{}
	jobSlotMu    sync.Mutex
	jobSlots     = map[string]chan struct{}{}
)

// AcquireJobSlot limits concurrent heavy jobs of the same kind (max 2 parallel per kind).
func AcquireJobSlot(ctx context.Context, kind string) (release func(), err error) {
	jobSlotMu.Lock()
	ch, ok := jobSlots[kind]
	if !ok {
		ch = make(chan struct{}, 2)
		jobSlots[kind] = ch
	}
	jobSlotMu.Unlock()

	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// RegisterJobCancel binds a cancellation function to an active job ID.
func RegisterJobCancel(id string, cancel context.CancelFunc) {
	if id == "" || cancel == nil {
		return
	}
	jobCancelMu.Lock()
	jobCancels[id] = cancel
	jobCancelMu.Unlock()
}

func clearJobCancel(id string) {
	jobCancelMu.Lock()
	delete(jobCancels, id)
	jobCancelMu.Unlock()
}

// RecoverInterruptedJobs marks any in-flight jobs left behind by an unclean restart as failed.
func (h *HostingService) RecoverInterruptedJobs(ctx context.Context) int64 {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := h.store.Writer.ExecContext(ctx, `
		UPDATE background_jobs
		SET status = ?, message = 'Interrupted by panel restart — recovered cleanly', finished_at = ?
		WHERE status IN ('pending', 'running', 'verifying', 'rolling_back') AND finished_at = ''
	`, JobStatusFailed, now)
	if err != nil {
		return 0
	}
	n, _ := res.RowsAffected()
	return n
}

// CancelJob cancels an in-flight job if active and updates its persistent status to 'cancelled'.
func (h *HostingService) CancelJob(ctx context.Context, id string) error {
	if id == "" {
		return errors.New("job id is required")
	}
	jobCancelMu.Lock()
	cancel, active := jobCancels[id]
	if active {
		delete(jobCancels, id)
	}
	jobCancelMu.Unlock()
	if active && cancel != nil {
		cancel()
	}
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := h.store.Writer.ExecContext(ctx, `
		UPDATE background_jobs
		SET status = ?, message = 'Cancelled by operator', finished_at = ?
		WHERE id = ? AND status IN ('pending', 'running', 'verifying')
	`, JobStatusCancelled, now, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 && !active {
		return errors.New("job is not currently running")
	}
	return nil
}

// StartJob inserts a persistent job entry with status='running' and returns its ID.
func (h *HostingService) StartJob(ctx context.Context, kind, target, message string) string {
	id := newModID("job")
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = h.store.Writer.ExecContext(ctx, `
		INSERT INTO background_jobs (id, kind, target, status, progress_pct, cancellable, message, meta_json, started_at, finished_at)
		VALUES (?, ?, ?, ?, 5, 1, ?, '{}', ?, '')
	`, id, kind, target, JobStatusRunning, message, now)
	return id
}

// UpdateJob updates the status/message of an in-flight job without closing it.
func (h *HostingService) UpdateJob(ctx context.Context, id, status, message string) {
	h.UpdateJobProgress(ctx, id, status, 50, message)
}

// UpdateJobProgress updates the status, percentage (0-100), and message of an in-flight job.
func (h *HostingService) UpdateJobProgress(ctx context.Context, id, status string, pct int, message string) {
	if id == "" {
		return
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 99 && status != JobStatusCompleted {
		pct = 99
	}
	_, _ = h.store.Writer.ExecContext(ctx, `
		UPDATE background_jobs SET status = ?, progress_pct = ?, message = ? WHERE id = ?
	`, status, pct, message, id)
}

// FinishJob finalizes a persistent job with its terminal status, message, and optional metadata.
func (h *HostingService) FinishJob(ctx context.Context, id, status, message string, meta map[string]any) {
	if id == "" {
		return
	}
	clearJobCancel(id)
	metaJSON := "{}"
	if len(meta) > 0 {
		if raw, err := json.Marshal(meta); err == nil {
			metaJSON = string(raw)
		}
	}
	pct := 100
	if status == JobStatusFailed || status == JobStatusRolledBack || status == JobStatusCancelled {
		pct = 0
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, _ = h.store.Writer.ExecContext(ctx, `
		UPDATE background_jobs SET status = ?, progress_pct = ?, cancellable = 0, message = ?, meta_json = ?, finished_at = ? WHERE id = ?
	`, status, pct, message, metaJSON, now, id)
}

// ListJobs returns recent persistent background jobs in reverse chronological order.
func (h *HostingService) ListJobs(ctx context.Context, limit int) ([]JobRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := h.store.Reader.QueryContext(ctx, `
		SELECT id, kind, target, status, COALESCE(progress_pct, 0), COALESCE(cancellable, 0), message, meta_json, started_at, finished_at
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
		var canc int
		if err := rows.Scan(&r.ID, &r.Kind, &r.Target, &r.Status, &r.ProgressPct, &canc, &r.Message, &metaRaw, &r.StartedAt, &r.FinishedAt); err == nil {
			r.Cancellable = canc == 1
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
