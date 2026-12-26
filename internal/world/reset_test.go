// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func seedReset(t *testing.T, s *Store) {
	t.Helper()
	for _, id := range []uint32{5, 6} {
		_, e := s.apply(context.Background(), id, func(p *Player, _ int64) Reply {
			p.Gold = 123456
			return ok(nil)
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.db.Exec("INSERT INTO pv_mail_grants VALUES('a',5,X'01'),('b',6,X'02')"); e != nil {
		t.Fatal(e)
	}
}

func assertOnlyOtherPlayer(t *testing.T, s *Store) {
	t.Helper()
	for _, table := range []string{"players", "pv_mail_grants"} {
		var n, id int
		if err := s.db.QueryRow("SELECT COUNT(*),MIN(pvid) FROM "+table).Scan(&n, &id); err != nil || n != 1 || id != 6 {
			t.Fatal(table, n, id, err)
		}
	}
}

func TestFixtureReset(t *testing.T) {
	ctx := context.Background()
	db := filepath.Join(t.TempDir(), "world.db")
	now := time.Unix(1800000000, 0)
	acks := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/fixture-reset-world-4/claim":
			fmt.Fprintf(w, `{"id":"job","lease":"token","scheduled_ms":%d,"expires_ms":%d,"until_ms":%d,"payload":{"type":"fixture.reset.v1","server_id":"4","pvid":"5"}}`, now.UnixMilli(), now.UnixMilli()+300000, now.UnixMilli()+120000)
		case "/v1/fixture-reset-world-4/jobs/job/ack":
			acks++
			if acks == 1 {
				w.WriteHeader(409)
			} else {
				w.WriteHeader(204)
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	open := func() (*Store, *ResetWorker) {
		s, e := Open(db, func() time.Time { return now })
		if e != nil {
			t.Fatal(e)
		}
		worker := ErasureWorker{s, server.Client(), server.URL + "/v1/account-delete-world-4/"}
		if _, e := worker.Resetter("5"); e == nil {
			t.Fatal("accepted another world")
		}
		w, e := worker.Resetter("4")
		if e != nil {
			t.Fatal(e)
		}
		return s, w
	}
	s, w := open()
	seedReset(t, s)
	if w.queue.consumeJob(ctx, w.reset) == nil || acks != 1 {
		t.Fatal("expected lost ack")
	}
	assertOnlyOtherPlayer(t, s)
	_, err := s.apply(ctx, 5, func(p *Player, _ int64) Reply {
		if p.Gold == 123456 || len(p.Stars) > 0 || p.Scenario != "tutorial-fresh" {
			t.Fatal("old progress retained")
		}
		p.Gold = 789
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, w = open()
	defer s.Close()
	if err = w.queue.consumeJob(ctx, w.reset); err != nil || acks != 2 {
		t.Fatal("redelivery", err)
	}
	var gold int
	if err = s.db.QueryRow("SELECT json_extract(CAST(state AS TEXT),'$.Gold') FROM players WHERE pvid=5").Scan(&gold); err != nil || gold != 789 {
		t.Fatal("new progress lost", gold, err)
	}
}

func TestResetValidationAndRollback(t *testing.T) {
	s, e := Open(":memory:", time.Now)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	seedReset(t, s)
	q := ErasureWorker{store: s, base: "https://queue.invalid/v1/account-delete-world-4/"}
	w, e := q.Resetter("4")
	if e != nil {
		t.Fatal(e)
	}
	now := s.now().UnixMilli()
	ctx := context.Background()
	valid := func() delivery {
		return delivery{ID: "retry", Scheduled: now, Until: now + 60000, Expires: now + 300000, Payload: map[string]string{"type": "fixture.reset.v1", "server_id": "4", "pvid": "5"}}
	}
	for _, bad := range []func(*delivery){
		func(j *delivery) { j.Payload["server_id"] = "5" },
		func(j *delivery) { j.Payload["discord_user_id"] = "extra" },
		func(j *delivery) { j.Payload["pvid"] = "05" },
		func(j *delivery) { j.Payload["type"] = "player.erasure_requested.v1" },
		func(j *delivery) { j.Expires = 0 },
		func(j *delivery) { j.Expires++ },
		func(j *delivery) { j.Until = now },
		func(j *delivery) { j.Scheduled = now + 60000 },
	} {
		j := valid()
		bad(&j)
		if w.reset(ctx, j) == nil {
			t.Fatal("accepted invalid reset")
		}
	}
	if _, e = s.db.Exec("CREATE TRIGGER stop_reset BEFORE DELETE ON players BEGIN SELECT RAISE(ABORT,'simulated'); END"); e != nil {
		t.Fatal(e)
	}
	if w.reset(ctx, valid()) == nil {
		t.Fatal("ignored transaction failure")
	}
	var n int
	if e = s.db.QueryRow("SELECT COUNT(*) FROM pv_mail_grants").Scan(&n); e != nil || n != 2 {
		t.Fatal("partial reset", e)
	}
	if _, e = s.db.Exec("DROP TRIGGER stop_reset"); e != nil {
		t.Fatal(e)
	}
	if e = w.reset(ctx, valid()); e != nil {
		t.Fatal(e)
	}
	assertOnlyOtherPlayer(t, s)
}

// Pair with a disposable workflow broker and Chat's synthetic player 5.
func TestLocalResetBroker(t *testing.T) {
	dir := os.Getenv("TEST_FIXTURE_RESET_QUEUE_DIR")
	if dir == "" {
		t.Skip("requires isolated reset broker")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s, e := Open(":memory:", time.Now)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	seedReset(t, s)
	q, e := NewErasureWorker(s, "https://127.0.0.1:18185", "4", dir)
	if e != nil {
		t.Fatal(e)
	}
	w, e := q.Resetter("4")
	if e != nil {
		t.Fatal(e)
	}
	for {
		if e = w.queue.consumeJob(ctx, w.reset); e != nil {
			t.Fatal(e)
		}
		var n int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM players").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n < 2 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	assertOnlyOtherPlayer(t, s)
}
