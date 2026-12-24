// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
)

func TestGym(t *testing.T) {
	db := filepath.Join(t.TempDir(), "gym.db")
	s := server(t, db)
	ack(t, s, 27, 24, 0, 2001)
	trainedParty(t, s, 27)
	ack(t, s, 27, 24, 0, 1)
	ack(t, s, 27, 24, 0, 1)
	ack(t, s, 27, 24, 1, 2001)
	ack(t, s, 27, 8, 0, 2001)
	winStage(t, s, 27, 6)
	winStage(t, s, 27, 7)
	ack(t, s, 27, 8, 1, 2001)
	for step, path := range []string{"/gym/LevelUp", "/gym/RankUp"} {
		claim := ack(t, s, 27, 8, step, 1)
		issued := claim["card"].([]any)[0].(Object)
		if !reflect.DeepEqual(claim, ack(t, s, 27, 8, step, 1)) {
			t.Fatal("trainer duplicated")
		}
		materials := fmt.Sprintf("[%v]", issued["inst_id"])
		run := func(who, code int, ids string) Object {
			return call(t, s, path, who, code, "is_tuto", "1", "source_inst_list", ids, "target_inst_id", "1").(Object)
		}
		call(t, s, "/world/SetDeck", 27, 2001, "deck_info", fmt.Sprintf(`[{"type":1,"list":[1,%v]}]`, issued["inst_id"]))
		run(28, 2001, materials)
		for _, bad := range []string{"[]", "[2]", "[1,2]", "[3]", "[0]", "[1]"} {
			run(27, 2001, bad)
		}
		r := run(27, 1, materials)
		s.Store.Close()
		s = server(t, db)
		if !reflect.DeepEqual(run(27, 1, materials), r) {
			t.Fatal("retry changed")
		}
		if ack(t, s, 27, 8, step, 1)["card"] != nil {
			t.Fatal("trainer reissued")
		}
		inv := call(t, s, "/lobby/GetCardInven", 27, 1).([]any)
		if len(inv) != 3 || inv[0].(Object)["rank"] != float64(step+1) || inv[0].(Object)["exp"] != float64(2900*(1-step)) {
			t.Fatal("training failed")
		}
	}
	if call(t, s, "/lobby/Enter", 27, 1).(Object)["rank_leader"] != float64(2) {
		t.Fatal("stale leader")
	}
}
