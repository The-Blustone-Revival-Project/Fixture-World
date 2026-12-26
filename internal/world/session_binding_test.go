// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPrivateInstanceNamespace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(path, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	get := func(id uint32) string {
		if _, e := db.apply(t.Context(), id, func(p *Player, _ int64) Reply { return ok(nil) }); e != nil {
			t.Fatal(e)
		}
		p, e := saved(t.Context(), db.db, id)
		if e != nil || len(p.InstanceNamespace) != 32 || p.Cards[0].ID != 1 || p.NextID != 3 {
			t.Fatal("bad namespace or renumbered inventory", e)
		}
		return p.InstanceNamespace
	}
	ns := get(123)
	if ns != get(123) || ns == get(124) {
		t.Fatal("instance identities not stable and distinct")
	}
	// Simulate an older save with an extension the current Player type
	// doesn't recognize. No gameplay request runs during the backfill.
	if _, err := db.db.Exec(`UPDATE players SET state=json_set(json_remove(CAST(state AS TEXT),'$.instance_namespace'),'$.extension',42) WHERE pvid=123`); err != nil {
		t.Fatal(err)
	}
	state := func() Object {
		t.Helper()
		var raw []byte
		var data Object
		if err := db.db.QueryRow("SELECT state FROM players WHERE pvid=123").Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	before := state()
	other := get(124)
	var assigned string
	for range 2 {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		reopened, err := Open(path, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		db = reopened
		after := state()
		got, _ := after["instance_namespace"].(string)
		delete(after, "instance_namespace")
		if len(got) != 32 || got == ns || got == other || (assigned != "" && got != assigned) || !reflect.DeepEqual(before, after) {
			t.Fatal("migration changed existing data or assigned an unstable namespace")
		}
		assigned = got
		if p, err := saved(t.Context(), db.db, 124); err != nil || p.InstanceNamespace != other {
			t.Fatal("existing namespace changed", err)
		}
	}
}

func TestLegacyValidatorNotReady(t *testing.T) {
	db, e := Open(filepath.Join(t.TempDir(), "test.db"), time.Now)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	pv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Object{"world_id": 4}) }))
	defer pv.Close()
	i := Integration{store: db, admit: true, world: 4, origin: pv.URL, client: pv.Client()}
	result := httptest.NewRecorder()
	i.Ready(result, httptest.NewRequest("GET", "/readyz", nil))
	if result.Code != 503 {
		t.Fatal("a validator without combined context was admitted")
	}
}

func TestIntegratedProofAndCallCount(t *testing.T) {
	alias := strings.Repeat("c", 64)
	var count atomic.Int32
	pv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := count.Add(1)
		var v Object
		if r.URL.Path != "/internal/accounts/v1/resolve-player-context" || json.NewDecoder(r.Body).Decode(&v) != nil || v["include_world_context"] != nil {
			t.Error("wrong validation request")
		}
		if n == 1 {
			if v["session"] != alias || v["operation"] != equipmentPromotion || v["omit_friends"] != true || v["otp"] != nil {
				t.Error("wrong equipment proof")
			}
		} else if v["otp"] != "bad" || v["session"] != nil || v["operation"] != nil {
			t.Error("mixed proofs")
		}
		if n == 2 {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(Object{"valid": true, "pvid": 42, "world_context": Object{"world_id": 4, "pvid": 42, "vip_exp": 0}})
	}))
	defer pv.Close()
	i := Integration{world: 4, client: pv.Client(), origin: pv.URL}
	ctx := context.WithValue(t.Context(), bindingKey{}, alias)
	if who, e := i.Validate(ctx, 42, ""); e != nil || !who.Valid {
		t.Fatal("first call", e)
	}
	if who, e := i.Validate(ctx, 42, "bad"); e != nil || who.Valid {
		t.Fatal("invalid credential accepted")
	}
	if who, e := i.Validate(t.Context(), 42, ""); e != nil || who.Valid || count.Load() != 2 {
		t.Fatal("missing binding accepted or redundant request")
	}
}
