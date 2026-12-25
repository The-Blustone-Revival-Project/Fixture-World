// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func trainedParty(t *testing.T, s *Server, id int) {
	t.Helper()
	opening(t, s, id)
	for i := 1; i <= 3; i++ {
		winStage(t, s, id, i)
	}
	ack(t, s, id, 2, 0, 1)
	draw(t, s, id, 1)
	ack(t, s, id, 2, 1, 1)
	call(t, s, "/world/SetDeck", id, 1, "deck_info", `[{"type":1,"list":[1,2,3]},{"type":2,"list":[3,2,1]}]`)
	winStage(t, s, id, 4)
	winStage(t, s, id, 5)
}

func TestDispatch(t *testing.T) {
	db := filepath.Join(t.TempDir(), "timed.db")
	s := server(t, db)
	const path = "/mission/Entrust"
	const collect = "/mission/EndEntrust"
	const skip = "/mission/SkipEntrust"
	for _, id := range []int{14, 15} {
		start := func(code int) Object {
			return call(t, s, path, id, code, "is_tuto", "1", "cnt", "20", "stage_id", "n_01_04", "deck_type", "2").(Object)
		}
		start(2001)
		ack(t, s, id, 18, 0, 2001)
		trainedParty(t, s, id)
		if id == 14 {
			ack(t, s, id, 18, 0, 1)
		}
		data := start(1)
		ack(t, s, id, 18, 0, 1)
		serial := strconv.Itoa(int(data["entrust_id"].(float64)))
		if data["cnt"] != float64(20) || !reflect.DeepEqual(start(1), data) {
			t.Fatal("lost reservation")
		}
		call(t, s, collect, id, 2001, "entrust_id", serial)
		call(t, s, collect, 22, 2001, "entrust_id", serial)
		call(t, s, startPath, id, 2001, "stage_id", stageID(6))
		call(t, s, "/world/SetDeck", id, 2001, "deck_info", `[{"type":2,"list":[1,2]}]`)
		s.Store.Close()
		s = server(t, db)
		if call(t, s, "/lobby/GetMissionInst", id, 1).(Object)["entrust"].(Object)["entrust_id"] != data["entrust_id"] {
			t.Fatal("lost job")
		}
		progress := call(t, s, "/mission/RefreshEntrust", id, 1, "entrust_id", serial).(Object)
		if progress["list"].([]any)[19].(Object)["end_utc"] != float64(0) {
			t.Fatal("early completion")
		}
		if id == 14 {
			call(t, s, skip, id, 2001, "entrust_id", serial, "is_tuto", "0", "serial", "-1", "use_iap_qty", "19", "is_iap_pass", "0")
			for i := 0; i < 2; i++ {
				call(t, s, skip, id, 1, "entrust_id", serial, "is_tuto", "1", "serial", "-1", "use_iap_qty", "19", "is_iap_pass", "0")
			}
		} else {
			s.Store.now = func() time.Time { return time.Unix(1800003000, 0) }
		}
		checkRecruitLock(t, s, id, 1)
		r := call(t, s, collect, id, 1, "entrust_id", serial).(Object)
		checkRecruitLock(t, s, id, 0)
		result := r["result"].(Object)
		if result["gold"].(Object)["cur"] != float64(11372) || result["card_exp"].([]any)[0].(Object)["cur"] != float64(1650) {
			t.Fatal(result)
		}
		if !reflect.DeepEqual(call(t, s, collect, id, 1, "entrust_id", serial), r) {
			t.Fatal("duplicate collection")
		}
		start(2001)
		winStage(t, s, id, 6)
	}
}
