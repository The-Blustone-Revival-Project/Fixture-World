// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestFightClub(t *testing.T) {
	db := filepath.Join(t.TempDir(), "club.db")
	s := server(t, db)
	arena := func(path string, code int, fields ...string) any {
		return call(t, s, "/arena/"+path, 2, code, fields...)
	}
	arena("Enter", 2001)
	opening(t, s, 2)
	call(t, s, "/tuto/Clear", 2, 1, "type", "3", "step", "0")
	if len(arena("Enter", 1).(Object)["deck"].([]any)) != 3 {
		t.Fatal("attack/defense missing")
	}
	arena("WeeklyReward", 2001)
	defenses := func() []any { return arena("GetDefenseList", 1).(Object)["arena"].(Object)["defense_list"].([]any) }
	if len(defenses()) != 0 {
		t.Fatal("premature practice match")
	}
	ack(t, s, 2, 3, 1, 2001)
	arena("SaveComment", 2001, "comment_info", `{"name":"other"}`)
	arena("SaveComment", 1, "comment_info", `{"start_message":"Ready!"}`)
	arena("GetGlobalRankList", 2001, "page", "0", "page_scale", "1")
	rows := arena("GetGlobalRankList", 1, "page", "1", "page_scale", "5").(Object)["list"].([]any)
	if len(rows) != 3 || rows[0].(Object)["battle"].(Object)["pvid"] != float64(4) || rows[2].(Object)["battle"].(Object)["start_message"] != "Ready!" {
		t.Fatal("standings")
	}
	arena("FindRival", 1)
	arena("RefreshRival", 2001, "price", "0", "price_type", "2")
	arena("RefreshRival", 1, "price", "100", "price_type", "2")
	start := func(target string, code int) any {
		return arena("BattleStart", code, "target_pvid", target, "is_friendship", "0", "is_revenge", "0", "bid", "0")
	}
	start("2", 2001)
	start("4", 2001)
	r := start("3", 1)
	wave := call(t, s, "/reference/GetTargetStageMonster", 2, 1, "stage_id", "b_00_01").(Object)["b_00_01"].(Object)
	if len(wave["wave_list"].([]any)) != 0 || r.(Object)["arena"].(Object)["combat_info"].(Object)["deck"].(Object)["inst_1"].(Object)["ref_id"] != "004" {
		t.Fatal("Fight Club must load Birch, not an expedition monster")
	}
	if r.(Object)["user"].(Object)["bp"] != float64(9) || !reflect.DeepEqual(r, start("3", 1)) {
		t.Fatal("double charge")
	}
	arena("RefreshRival", 2001, "price", "100", "price_type", "2")
	call(t, s, "/world/SetDeck", 2, 2001, "deck_info", `[{"type":4,"list":[2]}]`)
	call(t, s, "/world/SetDeck", 2, 1, "deck_info", `[{"type":5,"list":[2]}]`)
	call(t, s, "/world/SetDeck", 2, 2001, "deck_info", `[{"type":5,"list":[90000]}]`)
	arena("BattleComplete", 2001, "target_pvid", "3", "is_revenge", "0", "play_info", `{"is_win":1}`)
	settle := func(id string, code int) any {
		return arena("BattleComplete", code, "target_pvid", id, "is_revenge", "0", "play_info", `{"is_win":1,"clear_time":9,"dead_cnt":0,"player_total_hp":51,"player_total_hp_max":60,"enemy_total_hp":0,"enemy_total_hp_max":15,"atk_max":5,"atk_total":15,"atk_cnt":3}`)
	}
	settle("4", 2001)
	win := settle("3", 1)
	records := defenses()
	if len(records) != 1 {
		t.Fatal("missing defense")
	}
	first := records[0].(Object)
	practice := first["defense"].(Object)
	if practice["is_friendship"] != float64(1) || practice["delta_rating_point"] != float64(0) || first["battle"].(Object)["pvid"] != float64(3) || first["nickname"] != "[NPC]Birch" || practice["nickname"] != nil {
		t.Fatal("invalid spar")
	}
	nested := Object{}
	for k, v := range practice {
		nested[k] = v
	}
	for k, v := range first {
		if k != "defense" && k != "bid" && k != "revenged" && k != "tried_revenge" {
			nested[k] = v
		}
	}
	old := Club{Practice: []Object{{"defense": nested, "bid": first["bid"], "tried_revenge": first["tried_revenge"], "revenged": first["revenged"]}}}
	if !reflect.DeepEqual(old.defenseList()[0], first) || old.Practice[0]["nickname"] != nil {
		t.Fatal("legacy defense view")
	}
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	if !reflect.DeepEqual(win, settle("3", 1)) || arena("GetMyRank", 1).(Object)["rank"] != float64(2) {
		t.Fatal("unstable settlement", win, settle("3", 1), arena("GetMyRank", 1))
	}
	if !reflect.DeepEqual(records, defenses()) {
		t.Fatal("practice repeated or changed")
	}
	lobby := func() Object { return call(t, s, "/lobby/Enter", 2, 1).(Object)["user"].(Object) }
	if u := lobby(); u["gold"] != float64(9900) || u["honor"] != float64(25) || u["bp"] != float64(9) {
		t.Fatal("wallet")
	}
	s.Store.now = func() time.Time { return time.Unix(1800000000+7*daySeconds, 0) }
	if len(arena("PrevSeasonRanking", 1).([]any)) != 3 {
		t.Fatal("previous standings")
	}
	arena("WeeklyReward", 1)
	if len(defenses()) != 0 {
		t.Fatal("stale practice")
	}
	arena("WeeklyReward", 2001)
	if lobby()["honor"] != float64(75) {
		t.Fatal("weekly payout")
	}
}
