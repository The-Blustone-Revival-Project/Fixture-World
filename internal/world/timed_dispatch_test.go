// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestOrdinaryDispatch(t *testing.T) {
	db := filepath.Join(t.TempDir(), "jobs.db")
	s := server(t, db)
	const uid = 36
	const epoch = 1800000000
	at := func(dt int64) { s.Store.now = func() time.Time { return time.Unix(epoch+dt, 0) } }
	begin := func(stage, qty string, code int) Object {
		t.Helper()
		return call(t, s, "/mission/Entrust", uid, code, "stage_id", stage, "cnt", qty, "is_tuto", "0", "deck_type", "2").(Object)
	}
	instant := func(code int) Object {
		return call(t, s, "/mission/EntrustByIAP", uid, code, "stage_id", stageID(4), "cnt", "1", "deck_type", "2").(Object)
	}
	end := func(id string, code int) Object {
		return call(t, s, "/mission/EndEntrust", uid, code, "entrust_id", id).(Object)
	}
	begin(stageID(4), "2", 2001)
	trainedParty(t, s, uid)
	begin(stageID(6), "2", 2001)
	begin(stageID(4), "21", 2001)
	instant(2001)
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		p.Free = 3
		p.AutoPassUntil = epoch + 400
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	start := begin(stageID(4), "2", 1)
	id := fmt.Sprint(start["entrust_id"])
	if !reflect.DeepEqual(begin(stageID(4), "2", 1), start) {
		t.Fatal("changed dispatch")
	}
	begin(stageID(4), "1", 2001)
	instant(2001)
	end(id, 2001)
	call(t, s, "/mission/RefreshEntrust", uid+1, 2001, "entrust_id", id)
	call(t, s, startPath, uid, 2001, "stage_id", stageID(6))
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	at(151)
	live := call(t, s, "/lobby/Enter", uid, 1).(Object)["entrust"].(Object)
	if live["skip_price"] != float64(1) || live["list"].([]any)[1].(Object)["begin_utc"] != float64(epoch+150) {
		t.Fatal(live)
	}
	skip := func(price string, code int) Object {
		return call(t, s, "/mission/SkipEntrust", uid, code, "is_tuto", "0", "serial", "-1", "entrust_id", id, "is_iap_pass", "0", "use_iap_qty", price).(Object)
	}
	skip("2", 2001)
	for range 2 {
		if skip("1", 1)["user"].(Object)["free_iap_qty"] != float64(2) {
			t.Fatal("duplicate charge")
		}
	}
	r := end(id, 1)
	if !reflect.DeepEqual(end(id, 1), r) {
		t.Fatal("retry")
	}
	result := r["result"].(Object)
	gold := result["gold"].(Object)
	if gold["cur"].(float64)-gold["prev"].(float64) != float64(2*s.stages[3].Gold) {
		t.Fatal("wrong terms")
	}
	compound := instant(1)
	second := fmt.Sprint(compound["entrust"].(Object)["data"].(Object)["entrust_id"])
	if second == id || !reflect.DeepEqual(end(second, 1), compound["end"].(Object)["data"]) {
		t.Fatal("compound settlement")
	}
	at(400)
	instant(2001)
	third := fmt.Sprint(begin(stageID(4), "1", 1)["entrust_id"])
	end(id, 2001)
	at(549)
	end(third, 2001)
	at(550)
	end(third, 1)
}
