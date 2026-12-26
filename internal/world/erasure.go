// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

type ErasureWorker struct {
	store  *Store
	client *http.Client
	base   string
}

var invalidJob = errors.New("invalid world queue request")
var jobToken = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")

func NewErasureWorker(store *Store, origin, id, dir string) (*ErasureWorker, error) {
	n, err := strconv.ParseInt(id, 10, 32)
	if err != nil || n < 1 || strconv.FormatInt(n, 10) != id {
		return nil, invalidJob
	}
	return privateEndpoint(store, origin, dir, "/v1/account-delete-world-"+id+"/")
}

func privateEndpoint(store *Store, origin, dir, path string) (*ErasureWorker, error) {
	u, e := url.Parse(origin)

	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") || dir == "" {
		return nil, invalidJob
	}
	roots := x509.NewCertPool()
	ca, e := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if e != nil || !roots.AppendCertsFromPEM(ca) {
		return nil, invalidJob
	}
	cert, e := tls.LoadX509KeyPair(filepath.Join(dir, "client.crt"), filepath.Join(dir, "client.key"))
	if e != nil {
		return nil, e
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, Certificates: []tls.Certificate{cert}}
	if path == "/internal/services/v1/messages/" {
		tlsConfig.CurvePreferences = []tls.CurveID{tls.SecP384r1MLKEM1024}
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{TLSClientConfig: tlsConfig}}
	return &ErasureWorker{store, client, "https://" + u.Host + path}, nil
}
func (w *ErasureWorker) Run(ctx context.Context, log *slog.Logger) {
	for ctx.Err() == nil {
		delay := 3 * time.Second
		if w.once(ctx) != nil {
			log.Warn("world_erasure_pending")
			delay = 30 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
func (w *ErasureWorker) post(ctx context.Context, path string, body any) (*http.Response, error) {
	raw, e := json.Marshal(body)
	if e != nil {
		return nil, e
	}
	r, e := http.NewRequestWithContext(ctx, "POST", w.base+path, bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	r.Header.Set("Content-Type", "application/json")
	return w.client.Do(r)
}
func (w *ErasureWorker) once(ctx context.Context) error { return w.consume(ctx, w.erase) }
func (w *ErasureWorker) consume(ctx context.Context, handle func(context.Context, map[string]string) error) error {
	return w.consumeJob(ctx, func(ctx context.Context, job delivery) error { return handle(ctx, job.Payload) })
}

type delivery struct {
	ID, Lease string
	Payload   map[string]string
	Scheduled int64 `json:"scheduled_ms"`
	Expires   int64 `json:"expires_ms"`
	Until     int64 `json:"until_ms"`
}

func (w *ErasureWorker) consumeJob(ctx context.Context, handle func(context.Context, delivery) error) error {
	res, e := w.post(ctx, "claim", map[string]int{"lease_seconds": 300})
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode == 204 {
		return nil
	}
	var job delivery
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 8192)).Decode(&job) != nil || !jobToken.MatchString(job.ID) || !jobToken.MatchString(job.Lease) {
		return invalidJob
	}
	err := handle(ctx, job)
	op := "ack"
	if err != nil {
		op = "retry"
	}
	done, e := w.post(ctx, "jobs/"+job.ID+"/"+op, map[string]string{"lease": job.Lease})
	if e != nil {
		return e
	}
	defer done.Body.Close()
	if done.StatusCode != 204 {
		return invalidJob
	}
	return err
}
func (w *ErasureWorker) erase(ctx context.Context, p map[string]string) error {
	id, e := strconv.ParseUint(p["pvid"], 10, 32)
	if len(p) != 2 || p["type"] != "player.erasure_requested.v1" || e != nil || id == 0 || strconv.FormatUint(id, 10) != p["pvid"] {
		return invalidJob
	}
	// PVIDs are permanently reserved by PV. Repeating this committed DELETE
	// after a lost acknowledgement is safe, including for an absent save.
	w.store.sessions.Lock()
	defer w.store.sessions.Unlock()
	tx, e := w.store.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = deletePlayer(ctx, tx, id); e != nil {
		return e
	}
	return tx.Commit()
}

func deletePlayer(ctx context.Context, tx *sql.Tx, id uint64) error {
	for _, q := range []string{"DELETE FROM pv_mail_grants WHERE pvid=?", "DELETE FROM players WHERE pvid=?"} {
		if _, e := tx.ExecContext(ctx, q, id); e != nil {
			return e
		}
	}
	return nil
}
