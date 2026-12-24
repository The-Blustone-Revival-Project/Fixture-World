// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// Reuse the queue's private HTTPS transport with a distinct PV client identity.
type ExportWorker struct{ queue, pv *ErasureWorker }

func (w *ErasureWorker) Exporter(origin, dir string) (*ExportWorker, error) {
	pv, e := privateEndpoint(w.store, origin, dir, "/internal/services/v1/messages/")
	if e != nil {
		return nil, e
	}

	q := *w
	q.base = strings.Replace(w.base, "/v1/account-delete-world-", "/v1/export-world-", 1)
	return &ExportWorker{&q, pv}, nil
}
func (w *ExportWorker) Run(ctx context.Context, log *slog.Logger) {
	for ctx.Err() == nil {
		if e := w.queue.consume(ctx, w.contribute); e != nil {
			log.Warn("world_export_pending")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
func (w *ExportWorker) contribute(ctx context.Context, p map[string]string) error {
	id, e := strconv.ParseUint(p["pvid"], 10, 32)
	if len(p) != 3 || p["type"] != "world.export.v1" || len(p["part_id"]) != 43 || !jobToken.MatchString(p["part_id"]) || e != nil || id == 0 || strconv.FormatUint(id, 10) != p["pvid"] {
		return invalidJob
	}
	// A missing save is an empty contribution. Never initialize a player on read.
	var raw []byte
	e = w.queue.store.db.QueryRowContext(ctx, "SELECT state FROM players WHERE pvid=?", id).Scan(&raw)
	if errors.Is(e, sql.ErrNoRows) {
		raw = []byte("null")
	} else if e != nil {
		return e
	}
	body := map[string]any{"part_id": p["part_id"], "status": "completed", "data": map[string]any{"save": json.RawMessage(raw)}}
	encoded, e := json.Marshal(body)
	if e != nil {
		return e
	}
	if len(encoded) > 2<<20 {
		delete(body, "data")
		body["status"] = "too_large"
	}
	res, e := w.pv.post(ctx, "export", body)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 410 {
		return invalidJob
	}
	return nil
}
