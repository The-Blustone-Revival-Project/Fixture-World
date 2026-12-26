// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
)

func TestChestClaim(t *testing.T) {
	db := filepath.Join(t.TempDir(), "chest.db")
	s := server(t, db)
	opening(t, s, 18)
	const path = "/mission/ReqAchieveReward"
	claim := func(id, code int, area, target string) Object {
		return call(t, s, path, id, code, "area_id", area, "target_achieve_cnt", target).(Object)
	}
	claim(18, 2001, "Z001", "10")
	for n := 1; n <= 4; n++ {
		winStage(t, s, 18, n)
	}
	claim(18, 2001, "Z002", "10")
	claim(18, 2001, "Z001", "12")
	r := claim(18, 1, "Z001", "10")
	if r["claimed"] != true || r["gold_balance"] != float64(10518) || r["item"].([]any)[0].(Object)["ref_id"] != "local_rupee_coupon" {
		t.Fatal(r)
	}
	s.Store.Close()
	s = server(t, db)
	claim(19, 2001, "Z001", "10")
	replay := claim(18, 1, "Z001", "10")
	if replay["claimed"] != false || len(replay["item"].([]any)) != 0 || replay["gold_balance"] != r["gold_balance"] {
		t.Fatal("duplicate reward")
	}
	for n := 5; n <= 7; n++ {
		winStage(t, s, 18, n)
	}
	claim(18, 1, "Z001", "20")
	claim(18, 2001, "Z001", "30")
	if len(call(t, s, "/lobby/GetMissionInst", 18, 1).(Object)["area_achieve"].([]any)) != 2 ||
		len(call(t, s, "/lobby/GetItemInven", 18, 1).(Object)["item"].([]any)) != 1 {
		t.Fatal("missing claim or preview double counted")
	}
	for n := 8; n <= 10; n++ {
		winStage(t, s, 18, n)
	}
	last := claim(18, 1, "Z001", "30")
	if last["free_iap"].(Object)["cur"] != float64(30) || len(last["item"].([]any)) > 0 {
		t.Fatal("last chest")
	}
	if claim(18, 1, "Z001", "30")["free_iap"].(Object)["cur"] != float64(30) {
		t.Fatal("duplicate gems")
	}
	for _, chest := range s.rewards.Chests[1:3] {
		if chest.Items != "[]" {
			t.Fatal("duplicate currency preview")
		}
	}
}
