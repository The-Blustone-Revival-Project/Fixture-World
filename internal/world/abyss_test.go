// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func TestExcavation(t *testing.T) {
	db := filepath.Join(t.TempDir(), "abyss.db")
	s := server(t, db)
	const id = 82
	s.Store.now = func() time.Time { return time.Unix(abyssSunday, 0) }
	opening(t, s, id)
	stage := "a_01_01"
	reset := func(code int) Object {
		return call(t, s, "/abyss/Reset", id, code, "abyss_id", cavern, "price_type", "2").(Object)
	}
	start := func(help string, code int) Object {
		return call(t, s, "/abyss/Start", id, code, "abyss_id", cavern, "stage_id", stage, "friend_leader_id", "0", "friend_pvid", "0", "vfid", help).(Object)
	}
	end := func(log int, code int) Object {
		return call(t, s, "/abyss/Complete", id, code, "abyss_id", cavern, "stage_id", stage, "log_id", strconv.Itoa(log), "play_info", `{"clear":1,"item_use":[]}`).(Object)
	}
	ack(t, s, id, 4, 0, 2001)
	start("", 2001)
	for i := 1; i <= 17; i++ {
		winStage(t, s, id, i)
	}
	ack(t, s, id, 4, 0, 1)
	reset(2001)
	start("unknown", 2001)
	for i := 1; i <= 3; i++ {
		helper := ""
		if i == 1 {
			helper = lantern
		}
		r := start(helper, 1)
		if !reflect.DeepEqual(r, start(helper, 1)) || int(r["abyss"].(Object)["log_id"].(float64)) != i {
			t.Fatal("start replay")
		}
		call(t, s, startPath, id, 2001, "stage_id", stageID(1))
		if i == 1 {
			s.Store.Close()
			s = server(t, db)
			s.Store.now = func() time.Time { return time.Unix(abyssSunday, 0) }
		}
		end(i+1, 2001)
		result := end(i, 1)
		if !reflect.DeepEqual(result, end(i, 1)) || int(result["item"].([]any)[0].(Object)["qty"].(float64)) != i*2 {
			t.Fatal("excavation grant")
		}
		start(lantern, 2001)
	}
	start("", 2001)
	if reset(1)["abyss"].(Object)["remain_try_cnt"] != float64(3) {
		t.Fatal("tries")
	}
	reset(2001)
	// Spending a reset in one map must not debit attempts or resets in another.
	for i, row := range call(t, s, "/lobby/GetAbyss", id, 1).(Object)["list"].([]any) {
		if (row.(Object)["reset_cnt_gold"] == float64(1)) != (i == 0) || row.(Object)["remain_try_cnt"] != float64(3) {
			t.Fatal("shared reset state", row)
		}
	}
	if len(call(t, s, "/lobby/GetAbyss", 83, 1).(Object)["list"].([]any)) != 0 {
		t.Fatal("guest leakage")
	}
	lobby := call(t, s, "/lobby/Enter", id, 1).(Object)
	if len(lobby["stage"].([]any)) != 18 || lobby["stage_id"] != "n_02_08" {
		t.Fatal("changed campaign")
	}
	chest := func(tier string, code int) Object {
		return call(t, s, "/mission/ReqAchieveReward", id, code, "area_id", cavern, "target_achieve_cnt", tier).(Object)
	}
	if chest("3", 1)["claimed"] != true || chest("3", 1)["claimed"] != false {
		t.Fatal("abyss chest")
	}
	chest("6", 2001)
	stage = "a_01_03"
	start("", 2001)
	stage = "a_01_02"
	start("", 1)
	end(4, 1)
	chest("6", 1)
	s.Store.now = func() time.Time { return time.Unix(abyssSunday+daySeconds, 0) }
	stage = "a_01_03"
	start(lantern, 1)
	if len(end(5, 1)["item"].([]any)) != 3 {
		t.Fatal("tier rewards")
	}
	chest("9", 1)
}
