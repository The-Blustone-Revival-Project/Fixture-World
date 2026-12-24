// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestErasureWorker(t *testing.T) {
	s, e := Open(":memory:", time.Now)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = s.db.Exec("INSERT INTO players VALUES(5,'a'),(6,'b')"); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	ack := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/claim":
			fmt.Fprint(w, `{"id":"job","lease":"token","payload":{"type":"player.erasure_requested.v1","pvid":"5"}}`)
		case "/jobs/job/ack":
			ack++
			if ack == 1 {
				w.WriteHeader(409)
			} else {
				w.WriteHeader(204)
			}
		default:
			t.Error("unexpected path")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	worker := ErasureWorker{s, server.Client(), server.URL + "/"}
	if worker.once(ctx) == nil || worker.once(ctx) != nil || ack != 2 {
		t.Fatal("lost ack replay")
	}
	if worker.erase(ctx, map[string]string{"type": "player.erasure_requested.v1", "pvid": "6", "discord_user_id": "1"}) == nil {
		t.Fatal("mixed payload")
	}
	var id int
	if e = s.db.QueryRow("SELECT SUM(pvid) FROM players").Scan(&id); e != nil || id != 6 {
		t.Fatal("wrong save erased")
	}
	if dir := os.Getenv("TEST_WORLD_QUEUE_DIR"); dir != "" {
		real, e := NewErasureWorker(s, "https://127.0.0.1:19443", "4", dir)
		if e != nil {
			t.Fatal(e)
		}
		if e = real.once(ctx); e != nil {
			t.Fatal(e)
		}
	}
}
