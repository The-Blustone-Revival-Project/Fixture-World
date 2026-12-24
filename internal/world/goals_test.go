// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
	"time"
)

func TestGoals(t *testing.T) {
	db := filepath.Join(t.TempDir(), "goals.db")
	s := server(t, db)
	daily := func(code int) {
		call(t, s, "/dailyquest/RequestReward", 67, code, "daily_quest_id", "fixture_expedition", "target_val", "1")
	}
	linear := func(code int) {
		call(t, s, "/linearquest/Reward", 67, code, "serial", "1", "id", "village_route", "target_val", "8")
	}
	goal := func(id string, code int) {
		row := call(t, s, "/achievement/Reward", 67, code, "achievement_id", id, "target_step", "1").(Object)
		if code == 1 {
			if row["id"] != id || row["inst"].(Object)["last_step"] != float64(1) {
				t.Fatal("missing claimed goal")
			}
			user := row["reward"].(Object)["user"].(Object)
			if user["bp"] != nil || user["ap"] != nil || user["gold"] == nil {
				t.Fatal("unexpected goal balances")
			}
		}
	}
	daily(2001)
	linear(2001)
	goal("snowfields", 2001)
	trainedParty(t, s, 67)
	rows := call(t, s, "/achievement/GetInstList", 67, 1).([]any)
	if len(rows) != 3 || rows[0].(Object)["inst"].(Object)["cur_val"] != float64(5) || rows[1].(Object)["inst"].(Object)["cur_val"] != float64(3) {
		t.Fatal(rows)
	}
	balance := func() float64 { return call(t, s, "/lobby/Enter", 67, 1).(Object)["user"].(Object)["gold"].(float64) }
	prev := balance()
	daily(1)
	goal("snowfields", 1)
	goal("company", 2001)
	goal("summit", 2001)
	linear(2001)
	if balance()-prev != 250 {
		t.Fatal("daily and goal currency")
	}
	for i := 6; i <= 8; i++ {
		winStage(t, s, 67, i)
	}
	prev = balance()
	linear(1)
	if balance()-prev != 150 {
		t.Fatal("linear currency")
	}
	s.Store.Close()
	s = server(t, db)
	daily(2001)
	goal("snowfields", 2001)
	linear(2001)
	if call(t, s, "/achievement/GetInstList", 67, 1).([]any)[0].(Object)["inst"].(Object)["last_step"] != float64(1) {
		t.Fatal("lost claim")
	}
	call(t, s, "/achievement/Reward", 68, 2001, "achievement_id", "snowfields", "target_step", "1")
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	daily(2001)
	if call(t, s, "/dailyquest/GetInstList", 67, 1).([]any)[0].(Object)["cur_val"] != float64(0) {
		t.Fatal("stale daily progress")
	}
	winStage(t, s, 67, 8)
	daily(1)
	daily(2001)
}

func TestDailySummary(t *testing.T) {
	s := server(t, ":memory:")
	refs := call(t, s, "/dailyquest/GetRefList", 79, 1).([]any)
	if len(refs) != 2 || refs[1].(Object)["id"] != "TODAY_QUEST" || refs[1].(Object)["type"] != float64(1) {
		t.Fatal("daily summary reference")
	}
	opening(t, s, 79)
	winStage(t, s, 79, 1)
	claim := func(id string, code int) Object {
		return call(t, s, "/dailyquest/RequestReward", 79, code, "daily_quest_id", id, "target_val", "1").(Object)
	}
	claim("TODAY_QUEST", 2001)
	rows := claim("fixture_expedition", 1)["daily_quest"].([]any)
	if rows[1].(Object)["cur_val"] != float64(1) {
		t.Fatal("summary counter")
	}
	result := claim("TODAY_QUEST", 1)["reward"].(Object)["gold"].(Object)
	if result["cur"].(float64)-result["prev"].(float64) != 100 {
		t.Fatal("summary reward")
	}
	for i := 2; i <= 8; i++ {
		winStage(t, s, 79, i)
	}
	terminal := call(t, s, "/linearquest/Reward", 79, 1, "serial", "1", "id", "village_route", "target_val", "8").(Object)["linear_quest"].([]any)
	if len(terminal) != 1 || terminal[0].(Object)["id"] != "" {
		t.Fatal("missing linear removal")
	}
	replay := claim("TODAY_QUEST", 1)["reward"].(Object)["gold"].(Object)
	if replay["cur"] != replay["prev"] {
		t.Fatal("summary replay paid twice")
	}
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	claim("TODAY_QUEST", 2001)
	if call(t, s, "/dailyquest/GetInstList", 79, 1).([]any)[1].(Object)["is_rewarded"] != float64(0) {
		t.Fatal("rollover")
	}
}
