// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBlitzField(t *testing.T) {
	const uid = 81
	db := filepath.Join(t.TempDir(), "blitz.db")
	s := weeklyServer(t, db)
	open, end := s.window(1800000000)
	set := func(sec int64) { s.Store.now = func() time.Time { return time.Unix(sec, 0) } }
	run := func(op string, code int, fields ...string) Object {
		t.Helper()
		return call(t, s, "/gvg/"+op, uid, code, fields...).(Object)
	}
	set(open)
	trainedParty(t, s, uid)
	for i := 6; i <= 10; i++ {
		winStage(t, s, uid, i)
	}
	call(t, s, "/guild/Apply", uid, 1, "guild_id", "11")
	// Fund a test squad in the isolated DB, not in the live guest save.
	_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		for _, id := range []string{"009", "004", "032", "046"} {
			p.issue(id, 5, 2900, now)
		}
		for _, id := range []string{"017", "003", "005", "006"} {
			p.issue(id, s.birth[id], 0, now)
		}
		return ok(Object{})
	})
	if err != nil {
		t.Fatal(err)
	}
	run("RegisterPending", 1, "guild_id", "11")
	entries := func() []any { return run("GetRegisteredMemberList", 1, "guild_id", "11")["list"].([]any) }
	if len(entries()) != 0 {
		t.Fatal("preview populated match")
	}
	run("RegisterConfirm", 1, "guild_id", "11")
	if len(entries()) != 10 {
		t.Fatal("missing entrants")
	}
	members := call(t, s, "/guild/GetDetailInfo", uid, 1, "guild_id", "[11,12]").(Object)["guilds"].([]any)
	for _, row := range members {
		want := 11.0
		if row.(Object)["id"] == 11.0 {
			want++ // The player joins the permanent captain and ten Rangers.
		}
		if row.(Object)["member_cnt"] != want {
			t.Fatal("wrong guild size")
		}
	}
	peer := call(t, s, "/world/GetUserDetail", uid, 1, "list", "[810001,810010,810020]").([]any)
	if len(peer) != 3 {
		t.Fatal("incorrect peer lookup")
	}
	run("GetSummaryInfo", 2001)
	cal := run("GetRef", 1)["gvg"].(Object)
	phase := func(key string) int64 { return int64(cal[key+"_begin_dtm"].(float64)) + 1 }
	deploy, fight, calc, result := phase("deploy"), phase("combat"), phase("calc"), phase("result")
	set(end)
	ack(t, s, uid, 39, 1, 2001)
	run("OccupyDefender", 2001, "camp_id", "101", "order", "2")
	set(deploy)
	ack(t, s, uid, 39, 0, 2001)
	ack(t, s, uid, 39, 1, 1)
	ack(t, s, uid, 39, 1, 1)
	ack(t, s, uid, 40, 2, 2001)
	if run("GetInst", 1)["enemy_guild_id"] != 12.0 {
		t.Fatal("match missing")
	}
	if run("GetSummaryInfo", 1)["max_deck_cnt"] != 2.0 {
		t.Fatal("capacity")
	}
	call(t, s, "/gvg/GetSummaryInfo", 82, 2001)
	run("UpdateStrategy", 2001, "type", "my_000", "msg", "go")
	run("UpdateStrategy", 2001, "type", "main", "msg", strings.Repeat("a", 65))
	run("UpdateStrategy", 1, "type", "enemy_101", "msg", "Left")
	if run("GetStrategy", 1)["message"].(Object)["enemy_101"] != "Left" {
		t.Fatal("order")
	}
	run("GetDefenderList", 2001, "camp_id", "101", "is_myguild", "true")
	run("OccupyDefender", 2001, "camp_id", "101", "order", "1")
	reserve := func() { run("OccupyDefender", 1, "camp_id", "101", "order", "2") }
	reserve()
	rows := run("GetDefenderList", 1, "camp_id", "101", "is_myguild", "1")["camp"].([]any)
	if rows[1].(Object)["pvid"] != float64(uid) || rows[1].(Object)["card_1"] != nil {
		t.Fatal("hold")
	}
	deployTeam := func(code int, team string) {
		t.Helper()
		run("DeployDefender", code, "camp_id", "101", "order", "2", "card_list", team)
	}
	const defense = `["009","004","032","046"]`
	set(deploy + 180)
	deployTeam(2001, defense)
	reserve()
	deployTeam(2001, `["009","004","032","017"]`)
	deployTeam(2001, `["009","004","009","046"]`)
	deployTeam(1, defense)
	deployTeam(1, defense)
	if len(run("GetInst", 1)["deployed_list"].([]any)) != 1 {
		t.Fatal("duplicate deployment")
	}
	set(fight)
	// Holding registration on a saved weekly deployment must not expose
	// scores or allow commands, and must not destroy the saved formation.
	if err := s.SetBlitzMode("registration"); err != nil {
		t.Fatal(err)
	}
	if inst := run("GetInst", 1); inst["enemy_guild_id"] != 0.0 || len(inst["deployed_list"].([]any)) != 0 {
		t.Fatal("registration showed a live match")
	}
	for _, row := range entries() {
		if row.(Object)["defense_point"] != 0.0 || row.(Object)["offense_point"] != 0.0 {
			t.Fatal("weekly points leaked into registration")
		}
	}
	ack(t, s, uid, 40, 2, 2001)
	run("GetStrategy", 2001)
	run("GetSummaryInfo", 2001)
	run("OccupyDefender", 2001, "camp_id", "101", "order", "1")
	run("CombatReady", 2001, "camp_id", "101", "order", "1")
	run("GetResult", 2001)
	if err := s.SetBlitzMode("weekly"); err != nil {
		t.Fatal(err)
	}
	if len(run("GetInst", 1)["deployed_list"].([]any)) != 1 {
		t.Fatal("saved formation lost")
	}
	ack(t, s, uid, 40, 0, 2001)
	ack(t, s, uid, 40, 2, 1)
	ack(t, s, uid, 40, 2, 1)
	deployTeam(2001, defense)
	run("GetResult", 2001)
	ready := func(id string, code int) Object {
		t.Helper()
		return run("CombatReady", code, "camp_id", id, "order", "1")
	}
	begin := func(cards string, code int) Object { t.Helper(); return run("CombatBegin", code, "card_list", cards) }
	ready("102", 2001)
	ready("101", 1)
	if run("GetCampDetail", 1, "camp_id", "101")["camp"].([]any)[0].(Object)["challenger"] != float64(uid) {
		t.Fatal("challenge")
	}
	run("CombatCancel", 1)
	begin(`["017"]`, 2001)
	ready("101", 1)
	begin(defense, 2001)
	begin(`["017","017"]`, 2001)
	begin("null", 2001)
	start := begin(`["017"]`, 1)
	if !reflect.DeepEqual(start, begin(`["017"]`, 1)) {
		t.Fatal("begin retry")
	}
	begin(`["003"]`, 2001)
	s.Store.Close()
	s = weeklyServer(t, db)
	set(fight + 1)
	finish := func(my, enemy string, code int) Object {
		t.Helper()
		return run("CombatEnd", code, "my", my, "enemy", enemy)
	}
	log := func(refs []string, hp int) string {
		rows := []Object{}
		for _, id := range refs {
			rows = append(rows, Object{"ref_id": id, "remain_hp": hp, "tank": 12, "dmg": 1500, "heal": 0})
		}
		data, _ := json.Marshal(rows)
		return string(data)
	}
	finish("null", "null", 2001)
	finish(log([]string{"003"}, 0), "null", 2001)
	finish("null", log([]string{"009"}, 10001), 2001)
	finish("null", log([]string{"009", "009"}, 0), 2001)
	finish(log([]string{"017"}, 0), log([]string{"009"}, 0), 1)
	if ready("101", 1)["camp"].(Object)["card_1"].(Object)["remain_hp"] != 0.0 {
		t.Fatal("lost HP")
	}
	begin(`["017"]`, 2001)
	begin(`["003"]`, 1)
	finish("null", log([]string{"009"}, 1), 2001)
	enemy := log(npcRefs[:], 0)
	my := log([]string{"003"}, 4500)
	got := finish(my, enemy, 1)
	if !reflect.DeepEqual(got, finish(my, enemy, 1)) || got["user"].(Object)["offense_point"] != 70.0 {
		t.Fatal("incorrect settlement", got)
	}
	ready("101", 2001)
	ready("102", 1)
	begin(`["005"]`, 1)
	run("CombatCancel", 1)
	ready("103", 1)
	begin(`["005"]`, 2001)
	begin(`["006"]`, 1)
	set(fight + 601)
	finish(log([]string{"006"}, 5000), enemy, 2001)
	points := run("GetCampClearPointLog", 1, "camp_id", "101", "is_myteam", "0")["point_list"].([]any)
	if len(points) != 1 || points[0].(Object)["total_point"] != 70.0 {
		t.Fatal(points)
	}
	if run("GetSummaryInfo", 1)["my"].(Object)["point"] != 3870.0 {
		t.Fatal("occupation points")
	}
	set(calc)
	run("UpdateStrategy", 2001, "type", "main", "msg", "x")
	run("GetResult", 2001)
	set(result)
	claim := run("GetResult", 1)
	if claim["reward"] == nil || claim["summary"].(Object)["my"].(Object)["gold"] != 5000.0 {
		t.Fatal("prize must use the combined guild strength")
	}
	if claim["reward"].(Object)["add"].(Object)["item"].([]any)[0].(Object)["qty"] != 20.0 {
		t.Fatal("unexpected fragment quantity")
	}
	inventory := func() any { return call(t, s, "/lobby/GetItemInven", uid, 1) }
	before := inventory()
	s.Store.Close()
	s = weeklyServer(t, db)
	set(result + 1)
	if run("GetResult", 1)["reward"] != nil || !reflect.DeepEqual(before, inventory()) {
		t.Fatal("paid twice")
	}
	set(open + 604800)
	if run("GetInst", 1)["enemy_guild_id"] != 0.0 {
		t.Fatal("stale match")
	}
	run("GetResult", 2001)
}
