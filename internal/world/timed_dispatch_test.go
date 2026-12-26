// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestHunterLoadoutLocks(t *testing.T) {
	for name, p := range map[string]Player{
		"guided dispatch": {Dispatch: &Dispatch{}},
		"mission":         {Battle: &Battle{}},
		"fight club":      {Club: Club{Active: 1}},
		"search":          {Search: Search{Active: &searchRun{}}},
		"abyss":           {Abyss: Excavation{Active: &Battle{}}},
	} {
		if !p.loadoutLocked() {
			t.Errorf("%s allowed loadout changes", name)
		}
	}
}

func TestDispatchedHunterUpgrades(t *testing.T) {
	const uid = 37
	s := server(t, ":memory:")
	trainedParty(t, s, uid)
	for n := 6; n <= 7; n++ {
		winStage(t, s, uid, n)
	}
	var hunter int
	seed, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		hunter = p.issue("047", 4, 0, now)
		p.issue("046", 4, 0, now) // Second four-star hunter unlocks the Jewel Mine.
		p.Preset = [5]int{hunter}
		return ok(nil)
	})
	if err != nil || seed.Code != 1 {
		t.Fatal("seed party", seed, err)
	}
	call(t, s, "/tuto/Clear", uid, 1, "type", "49", "step", "0")
	draw := call(t, s, "/gem/DailyFreeGacha", uid, 1, "effect_id", "1").(Object)
	gem := fmt.Sprint(draw["gem"].([]any)[0].(Object)["inst_id"])
	call(t, s, "/mission/Entrust", uid, 1, "stage_id", stageID(4), "cnt", "2", "is_tuto", "0", "deck_type", "2")
	load := func() *Player {
		t.Helper()
		p, err := saved(t.Context(), s.Store.db, uid)
		if err != nil || p == nil {
			t.Fatal("load dispatch", err)
		}
		return p
	}
	target := fmt.Sprint(hunter)
	job := load().Dispatch

	call(t, s, "/gym/MultiSkillUp", uid, 1, "target_inst_id", target, "mulit_skill_up_count", "[1,0,0,0,0]")
	call(t, s, "/gym/SkillUp", uid, 1, "target_inst_id", target, "skill_idx", "1")
	if load().card(hunter).skillLevels()[0] != 3 {
		t.Fatal("skill upgrades did not persist")
	}

	put := func(slots, price string, code int) {
		t.Helper()
		grid := fmt.Sprintf(`{"weapons":[%s],"armors":[0,0],"accessories":[0,0]}`, slots)
		call(t, s, "/card_handler/EquipGem", uid, code, "target_inst_id", target, "price_type", price, "combination", grid)
	}
	before := load().Gold
	put("0,"+gem, "0", 2001) // Second socket still locked.
	put(gem+",0", "0", 1)
	call(t, s, "/gem/LevelUp", uid, 1, "inst_id", gem, "max_tries", "1")
	put("0,0", "0", 2001) // A mounted jewel cannot be removed for free.
	state := load()
	mounted := state.Mine.Owned[0]
	if mounted.Hunter != hunter || mounted.Position != 1 || mounted.Level != 2 || state.Gold != before-500 {
		t.Fatal("mounted jewel, polish or fee changed unexpectedly")
	}

	s.Store.now = func() time.Time { return time.Unix(job.Ends, 0) }
	put("0,0", "2", 1)
	put(gem+",0", "0", 1)
	if p := load(); p.Gold != before-5500 || p.Mine.Owned[0] != mounted {
		t.Fatal("pending dispatch lost the jewel or charged the wrong fee")
	}
	if !reflect.DeepEqual(job, load().Dispatch) {
		t.Fatal("upgrades changed the dispatch")
	}
	call(t, s, "/mission/EndEntrust", uid, 1, "entrust_id", fmt.Sprint(job.ID))
	p := load()
	if p.card(hunter).skillLevels()[0] != 3 || p.Mine.Owned[0].Hunter != hunter || p.card(hunter).XP != 2*job.Terms.Hunter {
		t.Fatal("collection must preserve upgrades and grant dispatch XP")
	}
}

func TestOrdinaryDispatch(t *testing.T) {
	db := filepath.Join(t.TempDir(), "jobs.db")
	s := server(t, db)
	const uid = 36
	const epoch = 1800000000
	at := func(dt int64) { s.Store.now = func() time.Time { return time.Unix(epoch+dt, 0) } }
	begin := func(stage, qty string, code int) Object {
		t.Helper()
		return call(t, s, "/mission/Entrust", uid, code, "stage_id", stage, "cnt", qty, "is_tuto", "0", "deck_type", "2").(Object)
	}
	instant := func(code int) Object {
		return call(t, s, "/mission/EntrustByIAP", uid, code, "stage_id", stageID(4), "cnt", "1", "deck_type", "2").(Object)
	}
	end := func(id string, code int) Object {
		return call(t, s, "/mission/EndEntrust", uid, code, "entrust_id", id).(Object)
	}
	begin(stageID(4), "2", 2001)
	trainedParty(t, s, uid)
	begin(stageID(6), "2", 2001)
	begin(stageID(4), "21", 2001)
	instant(2001)
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		p.Free = 3
		p.AutoPassUntil = epoch + 400
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	start := begin(stageID(4), "2", 1)
	id := fmt.Sprint(start["entrust_id"])
	if !reflect.DeepEqual(begin(stageID(4), "2", 1), start) {
		t.Fatal("changed dispatch")
	}
	begin(stageID(4), "1", 2001)
	instant(2001)
	end(id, 2001)
	call(t, s, "/mission/RefreshEntrust", uid+1, 2001, "entrust_id", id)
	call(t, s, startPath, uid, 2001, "stage_id", stageID(6))
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	at(151)
	live := call(t, s, "/lobby/Enter", uid, 1).(Object)["entrust"].(Object)
	if live["skip_price"] != float64(1) || live["list"].([]any)[1].(Object)["begin_utc"] != float64(epoch+150) {
		t.Fatal(live)
	}
	skip := func(price string, code int) Object {
		return call(t, s, "/mission/SkipEntrust", uid, code, "is_tuto", "0", "serial", "-1", "entrust_id", id, "is_iap_pass", "0", "use_iap_qty", price).(Object)
	}
	skip("2", 2001)
	for range 2 {
		if skip("1", 1)["user"].(Object)["free_iap_qty"] != float64(2) {
			t.Fatal("duplicate charge")
		}
	}
	r := end(id, 1)
	if !reflect.DeepEqual(end(id, 1), r) {
		t.Fatal("retry")
	}
	result := r["result"].(Object)
	gold := result["gold"].(Object)
	if gold["cur"].(float64)-gold["prev"].(float64) != float64(2*s.stages[3].Gold) {
		t.Fatal("wrong terms")
	}
	compound := instant(1)
	second := fmt.Sprint(compound["entrust"].(Object)["data"].(Object)["entrust_id"])
	if second == id || !reflect.DeepEqual(end(second, 1), compound["end"].(Object)["data"]) {
		t.Fatal("compound settlement")
	}
	at(400)
	instant(2001)
	third := fmt.Sprint(begin(stageID(4), "1", 1)["entrust_id"])
	end(id, 2001)
	at(549)
	end(third, 2001)
	at(550)
	end(third, 1)
}
