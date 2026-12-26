// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

const (
	startPath = "/mission/Start"
	endPath   = "/mission/Complete"
)

func opening(t *testing.T, s *Server, id int) {
	t.Helper()
	for i := 0; i <= 5; i++ {
		call(t, s, "/tuto/Clear", id, 1, "type", "0", "step", strconv.Itoa(i))
	}
}
func TestEpisodeWaves(t *testing.T) {
	s := server(t, ":memory:")
	const path = "/reference/GetTargetStageMonster"
	call(t, s, path, 13, 2001)
	call(t, s, path, 13, 2001, "stage_id", "0")
	if call(t, s, path, 13, 1, "stage_id", "").(Object)["M001"] == nil {
		t.Fatal("opening wave missing")
	}
}
func TestBattleLifecycle(t *testing.T) {
	db := filepath.Join(t.TempDir(), "missions.db")
	s := server(t, db)
	const stage = "n_01_01"
	call(t, s, startPath, 9, 2001, "stage_id", stage)
	opening(t, s, 9)
	call(t, s, startPath, 9, 2001, "stage_id", stageID(2))
	call(t, s, startPath, 9, 2001, "stage_id", stage, "deck_inst_id_1", "3")
	call(t, s, startPath, 9, 2001, "stage_id", stage, "deck_inst_id_1", "2")
	for i := 0; i < 2; i++ {
		r := call(t, s, startPath, 9, 1, "stage_id", stage, "deck_inst_id_1", "1", "deck_inst_id_2", "2", "deck_inst_id_3", "0", "deck_inst_id_4", "0").(Object)
		if r["ap"] != float64(44) || r["idempotent"] != (i == 1) || r["battle_id"] != float64(1) {
			t.Fatal(r)
		}
	}
	call(t, s, "/world/SetDeck", 9, 2001, "deck_info", `[{"type":1,"list":[2,1]}]`)
	call(t, s, endPath, 9, 2001, "stage_id", stageID(2), "play_info", `{"clear":1}`)
	for _, bad := range []string{`{}`, `null`, `{"clear":2}`, `{"clear":[]}`, `{"clear":"1"}`} {
		call(t, s, endPath, 9, 2001, "stage_id", stage, "play_info", bad)
	}
	s.Store.Close()
	s = server(t, db)
	loss := call(t, s, endPath, 9, 1, "stage_id", stage, "play_info", `{"clear":0}`).(Object)
	if loss["ap"] != float64(50) || loss["gold"] != float64(10000) || len(loss["achieve"].([]any)) != 0 {
		t.Fatal(loss)
	}
	call(t, s, endPath, 9, 2001, "stage_id", stage, "play_info", `{"clear":1}`)
	call(t, s, startPath, 9, 1, "stage_id", stage)
	win := call(t, s, endPath, 9, 1, "stage_id", stage, "play_info", `{"clear":1}`, "deck_type", "1").(Object)
	if win["ap"] != float64(104) || win["gold"] != float64(10056) || win["card"].(Object)["2"].(Object)["cur"] != float64(100) || len(win["achieve"].([]any)) != 3 {
		t.Fatal(win)
	}
	s.Store.Close()
	s = server(t, db)
	if !reflect.DeepEqual(win, call(t, s, endPath, 9, 1, "stage_id", stage, "play_info", `{"clear":true}`)) {
		t.Fatal("receipt changed")
	}
	if call(t, s, "/lobby/Enter", 9, 1).(Object)["user"].(Object)["gold"] != float64(10056) {
		t.Fatal("duplicate payout")
	}
	if call(t, s, "/lobby/GetMissionInst", 9, 1).(Object)["stage"].([]any)[0].(Object)["achieve"] != `[{"order":0},{"order":1},{"order":2}]` {
		t.Fatal("stars")
	}
	call(t, s, endPath, 10, 2001, "stage_id", stage, "play_info", `{"clear":1}`)
	call(t, s, startPath, 9, 1, "stage_id", stage)
	replay := call(t, s, endPath, 9, 1, "stage_id", stage, "play_info", `{"clear":1}`).(Object)
	if len(replay["achieve"].([]any)) != 0 {
		t.Fatal("duplicate stars")
	}
}
func TestGuidedArea(t *testing.T) {
	s := server(t, ":memory:")
	data := call(t, s, "/reference/GetArea", 5, 1).(Object)
	tutorial := data["area"].([]any)[0].(Object)
	if tutorial["id"] != "Z000" || tutorial["serial"] != 0.0 || len(tutorial["stage"].([]any)) != 4 || len(tutorial["achieve_reward"].([]any)) != 0 {
		t.Fatal("guided map must have four links and no separate rewards")
	}
	for i, entry := range tutorial["stage"].([]any) {
		link := entry.(Object)
		if link["stage_id"] != guidedID(i+1) || link["area_id"] != "Z000" || link["serial"] != float64(i+1) {
			t.Fatal(link)
		}
	}
	stage := data["stage"].([]any)[0].(Object)
	nested := data["area"].([]any)[1].(Object)
	if stage["stage_id"] != "n_01_01" || stage["area_id"] != "Z001" || nested["id"] != stage["area_id"] || !reflect.DeepEqual(nested["stage"].([]any)[0], stage) || data["achieve_reward"].([]any)[0].(Object)["area_id"] != stage["area_id"] {
		t.Fatal("opening area has no linked stages")
	}
	if call(t, s, "/lobby/GetMissionInst", 5, 1).(Object)["area_progress"].(Object)["Z001"] == nil {
		t.Fatal("missing opening area progress")
	}
}

func TestGuidedVictoryUsesNormalStage(t *testing.T) {
	s := server(t, ":memory:")
	opening(t, s, 6)
	call(t, s, startPath, 6, 2001, "stage_id", guidedID(2))
	call(t, s, startPath, 6, 2001, "stage_id", guidedID(5))
	for n := 1; n <= tutorialLinks; n++ {
		start := call(t, s, startPath, 6, 1, "stage_id", guidedID(n)).(Object)
		retry := call(t, s, startPath, 6, 1, "stage_id", stageID(n)).(Object)
		if retry["idempotent"] != true || retry["battle_id"] != start["battle_id"] || retry["ap"] != start["ap"] {
			t.Fatal("duplicate battle", n)
		}
		win := func(key string) any {
			return call(t, s, endPath, 6, 1, "stage_id", key, "play_info", `{"clear":1}`)
		}
		if !reflect.DeepEqual(win(guidedID(n)), win(stageID(n))) {
			t.Fatal("duplicate settlement", n)
		}
	}
	progress := call(t, s, "/lobby/GetMissionInst", 6, 1).(Object)
	if len(progress["stage"].([]any)) != 4 || progress["area_progress"].(Object)["Z001"].(Object)["achieve_cnt"] != float64(12) {
		t.Fatal("tutorial credits must belong to Midgard")
	}
}
