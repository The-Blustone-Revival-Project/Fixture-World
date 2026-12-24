// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"strconv"
	"testing"
)

func ack(t *testing.T, s *Server, id, kind, step, code int) Object {
	t.Helper()
	return call(t, s, "/tuto/Clear", id, code, "type", strconv.Itoa(kind), "step", strconv.Itoa(step)).(Object)
}
func winStage(t *testing.T, s *Server, id, stage int) {
	t.Helper()
	call(t, s, startPath, id, 1, "stage_id", stageID(stage))
	call(t, s, endPath, id, 1, "stage_id", stageID(stage), "deck_type", "1", "play_info", `{"clear":1}`)
}
func draw(t *testing.T, s *Server, id, code int) Object {
	t.Helper()
	return call(t, s, "/shop/GachaPremium", id, code, "cnt", "1", "gacha_type", "1", "item_inst_id", "0", "bonus_level", "2").(Object)
}
func TestGuidedRecruit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "recruit.db")
	s := server(t, db)
	ack(t, s, 7, 1, 0, 2001)
	ack(t, s, 7, 49, 0, 2001)
	draw(t, s, 7, 2001)
	for _, id := range []int{7, 8} {
		opening(t, s, id)
		for step := 0; step <= 3; step++ {
			ack(t, s, id, 1, step, 1)
		}
		ack(t, s, id, 2, 0, 2001)
		for i := 1; i <= 3; i++ {
			winStage(t, s, id, i)
		}
		if id == 7 {
			ack(t, s, id, 2, 0, 1)
			ack(t, s, id, 2, 0, 1)
			if call(t, s, "/lobby/Enter", id, 1).(Object)["user"].(Object)["free_iap_qty"] != float64(30) {
				t.Fatal("visit doubled")
			}
		}
		ack(t, s, id, 2, 1, 2001)
		r := draw(t, s, id, 1)
		if r["cost"] != float64(30) || r["card"].(Object)["ref_id"] != "032" || r["card"].(Object)["rank"] != float64(2) {
			t.Fatal(r)
		}
		s.Store.Close()
		s = server(t, db)
		ack(t, s, id, 2, 0, 1)
		replay := draw(t, s, id, 1)
		if replay["granted"] != float64(0) || replay["user"].(Object)["free_iap_qty"] != float64(0) || len(call(t, s, "/lobby/GetCardInven", id, 1).([]any)) != 3 {
			t.Fatal(replay)
		}
		ack(t, s, id, 2, 2, 2001)
		ack(t, s, id, 2, 1, 1)
		draw(t, s, id, 2001)
		call(t, s, "/world/SetDeck", id, 1, "deck_info", `[{"type":1,"list":[1,2,3,0]}]`)
		ack(t, s, id, 2, 2, 1)
	}
}
