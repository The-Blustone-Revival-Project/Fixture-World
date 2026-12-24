// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Only the accounts container has a read-only mount of this socket directory.
// Never attach this handler to the diagnostic or Transport listener.
func (s *Store) display(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.ParseUint(r.PathValue("id"), 10, 32)
	if err != nil || n == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var raw []byte
	var p Player
	err = s.db.QueryRowContext(r.Context(), "SELECT state FROM players WHERE pvid=?", n).Scan(&raw)
	if !errors.Is(err, sql.ErrNoRows) && (err != nil || json.Unmarshal(raw, &p) != nil || !p.valid(uint32(n))) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	// An authenticated account may not yet have entered this world. Looking
	// at its display fields must not create a save or trigger daily resets.
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(Object{"free": p.Free, "area10": p.Stars[stageID(10)] > 0})
}

func (s *Store) ListenDisplay(dir string) (*http.Server, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "world.sock")
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("unexpected file at display socket path")
		}
		conn, e := net.DialTimeout("unix", path, time.Second)
		if e == nil {
			conn.Close()
			return nil, fmt.Errorf("display socket already active")
		}
		if err = os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		l.Close()
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/display/{id}", s.display)
	srv := &http.Server{Handler: mux, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 4096}
	go func() { _ = srv.Serve(l) }()
	return srv, nil
}
