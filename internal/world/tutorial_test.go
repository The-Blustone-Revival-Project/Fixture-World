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
		if r["card"].(Object)["lock"] != float64(1) {
			t.Fatal("guided recruit should arrive protected")
		}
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

func checkRecruitLock(t *testing.T, s *Server, id, want int) {
	t.Helper()
	cards := call(t, s, "/lobby/GetCardInven", id, 1).([]any)
	refresh := call(t, s, "/world/RefreshInven", id, 1, "card_inst_list", "[3]").(Object)["card"].([]any)
	for _, row := range []Object{cards[2].(Object), refresh[0].(Object)} {
		if row["inst_id"] != float64(3) || row["lock"] != float64(want) {
			t.Fatalf("guided recruit lock %v, want %d", row["lock"], want)
		}
	}
}

func TestRecruitLockFollowsDispatchWindow(t *testing.T) {
	db := filepath.Join(t.TempDir(), "recruit-lock.db")
	s := server(t, db)
	const toggle = "/card_handler/ToggleLock"
	for _, id := range []int{91, 92} {
		trainedParty(t, s, id)
		if id == 92 {
			// A player lock saved before the temporary lock was introduced.
			if _, err := s.Store.apply(t.Context(), 92, func(p *Player, _ int64) Reply {
				p.card(p.Recruit).Lock = 1
				return ok(nil)
			}); err != nil {
				t.Fatal(err)
			}
		}
		call(t, s, "/world/SetDeck", id, 1, "deck_info", `[{"type":1,"list":[1,2]},{"type":2,"list":[2,1]}]`)
		checkRecruitLock(t, s, id, 1)
		if call(t, s, toggle, id, 1, "target_inst_id", "3").(Object)["lock"] != float64(1) {
			t.Fatal("client unlock bypassed guided protection")
		}
		call(t, s, "/shop/SellCard", id, 2001, "inst_id_list", "[3]")
		winStage(t, s, id, 6)
		s.Store.Close()
		s = server(t, db)
		if id == 92 {
			checkRecruitLock(t, s, id, 1)
			call(t, s, "/shop/SellCard", id, 2001, "inst_id_list", "[3]")
			call(t, s, toggle, id, 1, "target_inst_id", "3")
		}
		checkRecruitLock(t, s, id, 0)
		call(t, s, "/shop/SellCard", id, 1, "inst_id_list", "[3]")
		call(t, s, "/shop/SellCard", id, 2001, "inst_id_list", "[3]")
		// A delayed formation acknowledgement still belongs to the completed draw.
		ack(t, s, id, 2, 2, 1)
	}
}
