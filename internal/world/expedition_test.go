// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestExpeditionCatalog(t *testing.T) {
	db := filepath.Join(t.TempDir(), "expedition.db")
	s := server(t, db)
	opening(t, s, 15)
	areas := call(t, s, "/reference/GetArea", 15, 1).(Object)["area"].([]any)
	if len(areas) != 1+50+abyssCount {
		t.Fatal("expected 50 destinations and a hidden tutorial")
	}
	seen := [3]map[string]bool{{}, {}, {}}

	for i := 0; i < areaCount; i++ {
		claim := func(tier, expected int) Object {
			return call(t, s, "/mission/ReqAchieveReward", 15, expected, "area_id", areaID(i), "target_achieve_cnt", strconv.Itoa(10*tier)).(Object)
		}
		claim(1, 2001)
		call(t, s, startPath, 15, 2001, "stage_id", stageID(i*10+2))
		for j := 1; j <= 10; j++ {
			winStage(t, s, 15, i*10+j)
			if j == 4 || j == 7 || j == 10 {
				tier := j / 3
				preview := areas[i+1].(Object)["achieve_reward"].([]any)[tier-1].(Object)
				checkProgressPrize(t, preview, claim(tier, 1), claim(tier, 1))
				if i >= 4 {
					items := preview["item_list"].([]any)
					if len(items) != 1 {
						t.Fatal("missing varied bonus", i, tier)
					}
					seen[tier-1][items[0].(Object)["id"].(string)] = true
				}
			}
		}
	}
	for tier, choices := range seen {
		if len(choices) < 4 {
			t.Fatal("repetitive progress prizes", tier+1)
		}
	}
	call(t, s, startPath, 15, 2001, "stage_id", "b_00_01")
	call(t, s, startPath, 15, 2001, "stage_id", "n_51_01")
	s.Store.Close()
	s = server(t, db)
	m := call(t, s, "/lobby/GetMissionInst", 15, 1).(Object)
	if len(m["stage"].([]any)) != 500 || len(m["area_achieve"].([]any)) != 150 || len(m["area_progress"].(Object)) != 50 {
		t.Fatal("catalog progress")
	}
	for _, area := range m["area_progress"].(Object) {
		if area.(Object)["achieve_cnt"] != float64(30) {
			t.Fatal("area total")
		}
	}
	if call(t, s, "/lobby/Enter", 15, 1).(Object)["stage_id"] != "n_50_10" {
		t.Fatal("end stage")
	}
	// Reopen early maps from the end of the campaign without resetting progress.
	for _, stage := range []int{1, 4, 10, 11, 20, 21, 30, 190, 191, 500} {
		winStage(t, s, 15, stage)
	}
	after := call(t, s, "/lobby/GetMissionInst", 15, 1).(Object)
	if !reflect.DeepEqual(m, after) {
		t.Fatal("replay changed stars or chests")
	}
	for _, key := range []string{"Z001", "Z050"} {
		if call(t, s, "/mission/ReqAchieveReward", 15, 1, "area_id", key, "target_achieve_cnt", "30").(Object)["claimed"] != false {
			t.Fatal("chest reopened", key)
		}
	}
	call(t, s, "/mission/ReqAchieveReward", 15, 2001, "area_id", "Z000", "target_achieve_cnt", "10")
}

func checkProgressPrize(t *testing.T, preview, granted, replay Object) {
	t.Helper()
	delta := func(reply Object, key string) float64 {
		balance := reply[key].(Object)
		return balance["cur"].(float64) - balance["prev"].(float64)
	}
	if granted["claimed"] != true || replay["claimed"] != false || len(replay["item"].([]any)) != 0 {
		t.Fatal("duplicate progress reward", preview)
	}
	for _, key := range []string{"gold", "free_iap"} {
		if delta(granted, key) != preview[key] || delta(replay, key) != 0 || granted[key].(Object)["cur"] != replay[key].(Object)["cur"] {
			t.Fatal("wrong chest balance", key, preview)
		}
	}
	want, got := preview["item_list"].([]any), granted["item"].([]any)
	if len(want) != len(got) {
		t.Fatal("wrong item count", preview)
	}
	for i, v := range want {
		row, paid := v.(Object), got[i].(Object)
		if paid["ref_id"] != row["id"] || paid["added"] != row["qty"] || paid["qty"].(float64) < paid["added"].(float64) || paid["inst_id"].(float64) <= 0 {
			t.Fatal("wrong chest item", row, paid)
		}
	}
}

// Existing saves use a separate first map and eighteen additional claim
// slots. Neither the stars nor the claims are keyed by the old area names.
func TestCruiseOldSave(t *testing.T) {
	p := fresh(17, 1800000000)
	for n := 1; n <= 190; n++ {
		p.Stars[stageID(n)] = 3
	}
	p.Chests[0] = 1
	p.LaterChests[0][1] = 1
	p.LaterChests[17][2] = 1
	old := struct {
		*Player
		LaterChests [18][3]int
	}{Player: p}
	copy(old.LaterChests[:], p.LaterChests[:18])
	raw, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	var restored Player
	if err = json.Unmarshal(raw, &restored); err != nil || !restored.valid(17) {
		t.Fatal("pre-expansion save rejected", err)
	}
	progress := restored.progress()
	want := []Object{{"area_id": "Z001", "achieve_cnt": 10}, {"area_id": "Z002", "achieve_cnt": 20}, {"area_id": "Z019", "achieve_cnt": 30}}
	if !reflect.DeepEqual(progress["area_achieve"], want) || restored.areaStars(19) != 0 || *restored.chestsFor(19) != [3]int{} {
		t.Fatal("claim bits moved or a new region was pre-claimed")
	}
}
