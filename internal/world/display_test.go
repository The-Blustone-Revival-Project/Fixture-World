// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDisplay(t *testing.T) {
	s, err := Open(":memory:", func() time.Time { return time.Unix(1800000000, 0) })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	check := func(id string, code int, free float64, area bool) {
		t.Helper()
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		s.display(w, r)
		if w.Code != code {
			t.Fatalf("%s returned %d", id, w.Code)
		}
		if code != 200 {
			return
		}
		var data Object
		if json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data) != 2 || data["free"] != free || data["area10"] != area {
			t.Fatal(data)
		}
	}
	check("0", 400, 0, false)
	check("4294967296", 400, 0, false)
	check("21", 200, 0, false)
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM players").Scan(&count); err != nil || count != 0 {
		t.Fatal("display initialized state")
	}
	_, err = s.apply(context.Background(), 21, func(p *Player, _ int64) Reply {
		p.Free = 5
		for i := 1; i <= 10; i++ {
			p.Stars[stageID(i)] = 3
		}
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	check("21", 200, 5, true)
	check("22", 200, 0, false)
	if _, err = s.db.Exec("UPDATE players SET state='{}'"); err != nil {
		t.Fatal(err)
	}
	check("21", 503, 0, false)
}
