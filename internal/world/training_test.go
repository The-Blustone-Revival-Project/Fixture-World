// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillGrowth(t *testing.T) {
	s := server(t, ":memory:")
	const path = "/reference/GetCard"
	cards := call(t, s, path, 72, 1).([]any)
	var primary Object
	trainable := 0
	for _, row := range cards {
		id := row.(Object)["id"].(string)
		for _, slot := range row.(Object)["skill"].([]any) {
			skill := slot.(Object)
			idx := int(skill["type"].(float64))
			effects := skill["effect"].([]any)
			if isTrainer(id) {
				if len(effects) != 0 {
					t.Fatal("material card gained combat effects", id)
				}
				continue
			}
			trainable++
			var growing int
			for _, v := range effects {
				e := v.(Object)
				if e["up_number"].(float64) != 0 || e["duration_up"].(float64) != 0 {
					growing++
				}
			}
			if growing == 0 {
				t.Fatal(id, idx, "no preview value")
			}
			first := effects[0].(Object)
			switch {
			case id == "046" && idx == 1:
				primary = first
				if first["up_number"] != -24.0 || growing != 1 || effects[1].(Object)["base_number"] != -9999.0 {
					t.Fatal("damage or sentinel", effects)
				}
			case id == "046" && idx == 3:
				if first["up_number"] != 0.4 || first["duration_up"] != 0.0 {
					t.Fatal("changed existing Defense Boost", effects)
				}
			case (id == "003" && idx == 2) || (id == "069" && idx == 4):
				if first["duration_up"] != 10.0 || first["up_number"] != 0.0 {
					t.Fatal("timed effect", effects)
				}
			}
		}
	}
	if primary == nil || trainable != 565 {
		t.Fatal("unexpected training roster", trainable)
	}
	primary["up_number"] = 0
	var err error
	s.refs[path], err = json.Marshal(cards)
	if err != nil {
		t.Fatal(err)
	}
	var catalog trainingCatalog
	if err := catalog.load(s.refs, s.itemPrices); err == nil || !strings.Contains(err.Error(), "046 skill 1") {
		t.Fatal("accepted stale flat damage skill", err)
	}
}

func TestRegularGym(t *testing.T) {
	db := filepath.Join(t.TempDir(), "train.db")
	s := server(t, db)
	const id = 16
	trainedParty(t, s, id)
	level := func(ids string, code int) Object {
		return call(t, s, "/gym/LevelUp", id, code, "target_inst_id", "3", "is_tuto", "0", "source_inst_list", ids).(Object)
	}
	rank := func(ids string, code int) Object {
		return call(t, s, "/gym/RankUp", id, code, "target_inst_id", "3", "is_tuto", "0", "source_inst_list", ids).(Object)
	}
	skill := func(index string, code int) Object {
		return call(t, s, "/gym/SkillUp", id, code, "target_inst_id", "3", "skill_idx", index).(Object)
	}
	multi := func(count string, code int) Object {
		return call(t, s, "/gym/MultiSkillUp", id, code, "target_inst_id", "3", "mulit_skill_up_count", count).(Object)
	}
	skill("1", 2001)
	for i := 6; i <= 8; i++ {
		winStage(t, s, id, i)
	}
	var first int
	_, err := s.Store.apply(t.Context(), id, func(p *Player, now int64) Reply {
		first = p.issue("017", 1, 2900, now)
		p.issue("032", 2, 0, now)
		p.issue("032", 2, 0, now)
		p.grantStack("local_skill_metal_low", 2)
		return ok(Object{})
	})
	if err != nil {
		t.Fatal(err)
	}
	source := func(i int) string { return fmt.Sprintf("[%d]", first+i) }
	for _, ids := range []string{"[]", "[1]", "[2]", "[3]", "[999]", fmt.Sprintf("[%d,%d]", first, first)} {
		level(ids, 2001)
	}
	rank(source(1), 2001)
	if level(source(0), 1)["card"].(Object)["target_inst"].(Object)["exp"].(Object)["cur"] != float64(2900) {
		t.Fatal("training cap")
	}
	level(source(0), 2001)
	rank(source(1), 1)
	s.Store.Close()
	s = server(t, db)
	rank(source(1), 2001)
	if rank(source(2), 1)["card"].(Object)["target_inst"].(Object)["rank"].(Object)["cur"] != float64(3) {
		t.Fatal("promotion")
	}
	skill("4", 2001)
	if skill("1", 1)["target_inst"].(Object)["skill_1_level"].(Object)["cur"] != float64(2) {
		t.Fatal("first skill")
	}
	for _, counts := range []string{"[0,0,0,0,0]", "[1]", "[1,1,1,0,1]", "[-1,0,0,0,0]", "[49,0,0,0,0]", "[6,0,0,0,0]"} {
		multi(counts, 2001)
	}
	row := multi("[4,1,0,0,0]", 1)
	if row["consumed_inst_list"].([]any)[0].(Object)["remain"] != float64(1) {
		t.Fatal(row)
	}
	if skill("1", 1)["consumed_inst_list"].([]any)[0].(Object)["qty"] != float64(1) {
		t.Fatal("material cost")
	}
	skill("1", 2001)
	s.Store.Close()
	s = server(t, db)
	cards := call(t, s, "/lobby/GetCardInven", id, 1).([]any)
	c := cards[2].(Object)
	if len(cards) != 3 || c["rank"] != float64(3) || c["exp"] != float64(0) || c["skill_1_level"] != float64(7) || c["skill_2_level"] != float64(1) {
		t.Fatal(c)
	}
	call(t, s, "/gym/SkillUp", 17, 2001, "target_inst_id", "3", "skill_idx", "1")
}

func TestRankUpWithPromotedTutorialRecruit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "promoted.db")
	s := server(t, db)
	const id = 82
	trainedParty(t, s, id)
	for n := 6; n <= 25; n++ {
		winStage(t, s, id, n)
	}
	// Remove the guided recruit from both formations. Raise this natural
	// two-star hunter to three stars through the regular advancement path.
	call(t, s, "/world/SetDeck", id, 1, "deck_info", `[{"type":1,"list":[1,2]},{"type":2,"list":[2,1]}]`)
	var recruit, lower, other, last, sourceA, sourceB int
	const gold = 100000
	_, err := s.Store.apply(t.Context(), id, func(p *Player, now int64) Reply {
		recruit = p.Recruit
		p.card(recruit).XP = 2900
		p.card(1).Rank, p.card(1).XP, p.Book[p.card(1).Ref] = 3, 2900, 3
		p.Gold = gold
		lower = p.issue("032", 2, 0, now)
		other = p.issue("032", 3, 0, now)
		last = p.issue("032", 3, 0, now)
		sourceA = p.issue("032", 2, 0, now)
		sourceB = p.issue("032", 2, 0, now)
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	rank := func(code, target int, ids ...int) Object {
		t.Helper()
		raw, _ := json.Marshal(ids)
		return call(t, s, "/gym/RankUp", id, code, "target_inst_id", fmt.Sprint(target), "is_tuto", "0", "source_inst_list", string(raw)).(Object)
	}
	rank(1, recruit, sourceA, sourceB)
	call(t, s, "/mirage/GetInfo", id, 1, "reset", "0")
	register := func(member int) {
		t.Helper()
		call(t, s, "/mirage/RegisterDeck", id, 1, "inst_list", fmt.Sprintf("[%d]", member))
	}
	register(recruit)
	rank(2001, 1, recruit) // Currently deployed in Mirage.
	register(1)
	for range 2 {
		lock := call(t, s, "/card_handler/ToggleLock", id, 1, "target_inst_id", fmt.Sprint(recruit)).(Object)
		if lock["lock"] == float64(1) {
			rank(2001, 1, recruit)
		}
	}
	rank(2001, 1, recruit, lower) // Same reference, wrong current rank.
	rank(2001, 1, recruit, recruit)
	before, err := saved(t.Context(), s.Store.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, enrolled := before.Mirage.HP[recruit]; !enrolled || before.card(recruit).Rank != 3 || before.availablePartner(recruit) || before.card(1).Promotions != 0 {
		t.Fatal("expected an idle Mirage entry, intact and protected from automatic selection")
	}
	rank(1, 1, recruit)
	s.Store.Close()
	s = server(t, db)
	rank(2001, 1, recruit)
	p, err := saved(t.Context(), s.Store.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, enrolled := p.Mirage.HP[recruit]; enrolled || p.Recruit != 0 || p.card(recruit) != nil || p.card(lower) == nil || p.card(1).Promotions != 1 || p.Gold != before.Gold-s.training.prices.Rank[2] || p.Book["032"] != 3 {
		t.Fatal("partial advancement did not persist exactly once")
	}
	rank(1, 1, other, last)
	p, err = saved(t.Context(), s.Store.db, id)
	if err != nil || p.card(1).Rank != 4 || p.card(1).Promotions != 0 || p.Gold != before.Gold-3*s.training.prices.Rank[2] {
		t.Fatal("remaining partners did not complete advancement")
	}
}

func TestLevelUpWithIdleMirageHunter(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "idle.db"))
	const id = 83
	opening(t, s, id)
	for n := 1; n <= 25; n++ {
		winStage(t, s, id, n)
	}
	var target, source int
	_, err := s.Store.apply(t.Context(), id, func(p *Player, now int64) Reply {
		target = p.issue("032", 2, 0, now)
		source = p.issue("017", 1, 0, now)
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	call(t, s, "/mirage/GetInfo", id, 1, "reset", "0")
	call(t, s, "/gym/LevelUp", id, 1, "target_inst_id", fmt.Sprint(target), "is_tuto", "0", "source_inst_list", fmt.Sprintf("[%d]", source))
	p, err := saved(t.Context(), s.Store.db, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, enrolled := p.Mirage.HP[source]; enrolled || p.card(source) != nil || p.card(target).XP != 100 || p.Mirage.HP[target] != 10000 {
		t.Fatal("incorrectly updated Mirage roster or hunter inventory")
	}
}

func TestGroupAdvancement(t *testing.T) {
	for _, row := range []struct{ rank, count, cost int }{{1, 2, 2400}, {2, 1, 3400}} {
		t.Run(fmt.Sprint(row.rank), func(t *testing.T) {
			db := filepath.Join(t.TempDir(), "groups.db")
			s := server(t, db)
			const uid = 77
			trainedParty(t, s, uid)
			for n := 6; n <= 8; n++ {
				winStage(t, s, uid, n)
			}
			need := (row.rank + 3) * row.count
			batch := func(who, qty, rank, to, count, cost, want int) Object {
				return call(t, s, "/gym/RankUpBundle", who, want, "src_rank", fmt.Sprint(rank), "src_cnt", fmt.Sprint(qty), "target_rank", fmt.Sprint(to), "target_cnt", fmt.Sprint(count), "price", fmt.Sprint(cost)).(Object)
			}
			eligible := map[int]bool{}
			var protected, trainer int
			_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
				p.Gold = row.cost - 1
				protected = p.issue("017", row.rank, 0, now)
				p.card(protected).Lock = 1
				trainer = p.issue(fmt.Sprint(900+row.rank), row.rank, 0, now)
				for range need {
					eligible[p.issue("017", row.rank, 0, now)] = true
				}
				return ok(Object{})
			})
			if err != nil {
				t.Fatal(err)
			}
			buy := func(code int) Object { return batch(uid, need, row.rank, row.rank+1, row.count, row.cost, code) }
			buy(2001)
			_, err = s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply { p.Gold++; return ok(Object{}) })
			if err != nil {
				t.Fatal(err)
			}
			batch(uid+1, need, row.rank, row.rank+1, row.count, row.cost, 2001)
			batch(uid, need-1, row.rank, row.rank+1, row.count, row.cost, 2001)
			batch(uid, need, row.rank, row.rank+1, row.count, row.cost-1, 2001)
			batch(uid, need, row.rank, row.rank, row.count, row.cost, 2001)
			batch(uid, need, 3, 4, row.count, row.cost, 2001)
			batch(uid, need, row.rank, row.rank+1, 0, row.cost, 2001)
			result := buy(1)
			gold := result["user"].(Object)["gold"].(Object)
			if gold["cur"] != float64(0) || gold["prev"] != float64(row.cost) {
				t.Fatal("price")
			}
			card := result["card"].(Object)
			targets := card["target_list"].([]any)
			removed := card["removed_inst_id_list"].([]any)
			if len(targets) != row.count || len(removed) != need-row.count {
				t.Fatal("selection sizes")
			}
			for _, target := range targets {
				v := target.(Object)
				if v["rank"].(Object)["cur"] != float64(row.rank+1) {
					t.Fatal("rank")
				}
				delete(eligible, int(v["inst_id"].(float64)))
			}
			for _, id := range removed {
				delete(eligible, int(id.(float64)))
			}
			if len(eligible) != 0 {
				t.Fatal("protected or repeated source")
			}
			s.Store.Close()
			s = server(t, db)
			_, err = s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
				if p.Gold != 0 || p.Book["017"] != row.rank+1 || p.card(protected) == nil || p.card(trainer) == nil {
					t.Fatal("persistence")
				}
				for _, target := range targets {
					h := p.card(int(target.(Object)["inst_id"].(float64)))
					if h == nil || h.Rank != row.rank+1 || h.XP != 0 {
						t.Fatal("target")
					}
				}
				for _, id := range removed {
					if p.card(int(id.(float64))) != nil {
						t.Fatal("removed still present")
					}
				}
				p.Gold = row.cost
				return ok(Object{})
			})
			if err != nil {
				t.Fatal(err)
			}
			buy(2001)
		})
	}
}
