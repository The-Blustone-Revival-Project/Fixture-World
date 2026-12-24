// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"strconv"
	"testing"
)

func TestExpeditionCatalog(t *testing.T) {
	db := filepath.Join(t.TempDir(), "expedition.db")
	s := server(t, db)
	opening(t, s, 15)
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
				if claim(tier, 1)["claimed"] != true || claim(tier, 1)["claimed"] != false {
					t.Fatal("chest replay", i, tier)
				}
			}
		}
	}
	call(t, s, startPath, 15, 2001, "stage_id", "b_00_01")
	call(t, s, startPath, 15, 2001, "stage_id", "n_20_01")
	s.Store.Close()
	s = server(t, db)
	m := call(t, s, "/lobby/GetMissionInst", 15, 1).(Object)
	if len(m["stage"].([]any)) != 190 || len(m["area_achieve"].([]any)) != 57 || len(m["area_progress"].(Object)) != 19 {
		t.Fatal("catalog progress")
	}
	for _, area := range m["area_progress"].(Object) {
		if area.(Object)["achieve_cnt"] != float64(30) {
			t.Fatal("area total")
		}
	}
	if call(t, s, "/lobby/Enter", 15, 1).(Object)["stage_id"] != "n_19_10" {
		t.Fatal("end stage")
	}
}
