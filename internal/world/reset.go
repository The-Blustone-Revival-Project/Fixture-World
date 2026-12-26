// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// ResetWorker is an opt-in test-world consumer. Its broker grant and payload
// are separate from account erasure. PV keeps the account active.
type ResetWorker struct {
	queue *ErasureWorker
	world string
}

func (w *ErasureWorker) Resetter(id string) (*ResetWorker, error) {
	from := "/v1/account-delete-world-" + id + "/"
	if id == "" || !strings.HasSuffix(w.base, from) {
		return nil, invalidJob
	}
	q := *w
	q.base = strings.TrimSuffix(w.base, from) + "/v1/fixture-reset-world-" + id + "/"
	_, err := q.store.db.Exec(`CREATE TABLE IF NOT EXISTS fixture_reset_receipts(
		job TEXT PRIMARY KEY, expires_ms INTEGER NOT NULL)`)
	if err != nil {
		return nil, err
	}
	return &ResetWorker{queue: &q, world: id}, nil
}

func (w *ResetWorker) Run(ctx context.Context, log *slog.Logger) {
	for ctx.Err() == nil {
		delay := 2 * time.Second
		if err := w.queue.consumeJob(ctx, w.reset); err != nil {
			log.Warn("world_reset_pending")
			delay = 10 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (w *ResetWorker) reset(ctx context.Context, job delivery) error {
	p := job.Payload
	id, err := strconv.ParseUint(p["pvid"], 10, 32)
	if len(p) != 3 || p["type"] != "fixture.reset.v1" || p["server_id"] != w.world ||
		err != nil || id == 0 || strconv.FormatUint(id, 10) != p["pvid"] || !jobToken.MatchString(job.ID) {
		return invalidJob
	}

	// Wait for in-flight gameplay before checking the lease. Never carry a
	// destructive instruction across a long outage or into a later session.
	s := w.queue.store
	s.sessions.Lock()
	defer s.sessions.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now().UnixMilli()
	if job.Scheduled <= 0 || job.Scheduled > now || job.Expires <= now || job.Until <= now ||
		job.Expires-job.Scheduled > (5*time.Minute).Milliseconds() {
		return invalidJob
	}

	// A player can start a new save immediately after commit. If the ack is
	// lost, the same job must never delete that new save. Keep only opaque
	// job IDs, and forget them once the broker can no longer deliver them.
	if _, err = tx.ExecContext(ctx, "DELETE FROM fixture_reset_receipts WHERE expires_ms<=?", now); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO fixture_reset_receipts VALUES(?,?) ON CONFLICT(job) DO NOTHING", job.ID, job.Expires)
	if err != nil {
		return err
	}
	inserted, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if inserted == 1 {
		if err = deletePlayer(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
