// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"strconv"
	"testing"
)

func TestRecruitMenu(t *testing.T) {
	s := server(t, ":memory:")
	menu := call(t, s, "/shop/GetGachaEventRef2", 12, 1).(Object)
	if len(call(t, s, "/gacha_period/GetInst", 12, 1).(Object)["period_inst"].([]any))+len(menu["event"].([]any))+len(menu["period"].([]any)) != 0 {
		t.Fatal("unexpected timed event")
	}
	rows := call(t, s, "/shop/GachaSpecificList", 12, 1).([]any)
	if len(rows) != 30 {
		t.Fatal(len(rows))
	}
	last := ""
	for _, raw := range rows {
		ref := raw.(string)
		if ref <= last || s.strength[hunterRank{ref, 3}] == nil {
			t.Fatal(ref)
		}
		last = ref
	}
}

func TestOrdinaryRecruit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "recruit.db")
	s := server(t, db)
	trainedParty(t, s, 34)
	recruit := func(kind, count int, id string, code int) Object {
		return call(t, s, "/shop/GachaPremium", 34, code, "cnt", strconv.Itoa(count), "gacha_type", strconv.Itoa(kind), "item_inst_id", id, "bonus_level", "2").(Object)
	}
	reward := func(point string, code int) Object {
		return call(t, s, "/shop/RewardGachaMileage", 34, code, "target_point", point).(Object)
	}
	recruit(1, 1, "0", 2001)
	for i := 6; i <= 110; i++ {
		winStage(t, s, 34, i)
		if i == 14 {
			ack(t, s, 34, 36, 0, 2001)
		}
		if i == 15 {
			ack(t, s, 34, 36, 0, 1)
			ack(t, s, 34, 36, 0, 1)
		}
		if i%10 == 0 {
			call(t, s, "/mission/ReqAchieveReward", 34, 1, "area_id", areaID(i/10-1), "target_achieve_cnt", "30")
		}
	}
	reward("50", 2001)
	recruit(1, 1, "234", 2001)
	recruit(8, 1, "0", 2001)
	bundle := recruit(2, 11, "0", 1)
	cards := bundle["card"].([]any)
	if len(cards) != 11 || cards[10].(Object)["rank"].(float64) < 3 || bundle["user"].(Object)["free_iap_qty"] != float64(30) {
		t.Fatal("bundle")
	}
	reward("100", 2001)
	id := strconv.Itoa(int(reward("50", 1)["item"].([]any)[0].(Object)["inst_id"].(float64)))
	s.Store.Close()
	s = server(t, db)
	reward("50", 2001)
	if len(call(t, s, "/lobby/GetGachaMileage", 34, 1).(Object)["list"].([]any)) != 1 {
		t.Fatal("receipt")
	}
	recruit(4, 1, id, 2001)
	if recruit(1, 1, id, 1)["cost"] != float64(0) {
		t.Fatal("coupon price")
	}
	recruit(1, 1, id, 2001)
	guaranteed := reward("100", 1)
	if guaranteed["point"].(Object)["cur"] != float64(0) {
		t.Fatal("reset")
	}
	id = strconv.Itoa(int(guaranteed["item"].([]any)[0].(Object)["inst_id"].(float64)))
	if recruit(4, 1, id, 1)["card"].(Object)["rank"] != float64(3) {
		t.Fatal("guaranteed rank")
	}
	if recruit(1, 1, "0", 1)["user"].(Object)["free_iap_qty"] != float64(0) {
		t.Fatal("single price")
	}
	recruit(1, 1, "0", 2001)
	reward("100", 2001)
	if len(call(t, s, "/lobby/GetCardInven", 34, 1).([]any)) != 17 {
		t.Fatal("card conservation")
	}
}

func TestMandaTenPlusOne(t *testing.T) {
	db := filepath.Join(t.TempDir(), "bundle.db")
	s := server(t, db)
	const id = 802
	trainedParty(t, s, id)
	draw := func(kind, count, item string, code int) Object {
		t.Helper()
		return call(t, s, "/shop/GachaPremium", id, code, "gacha_type", kind, "cnt", count, "item_inst_id", item, "bonus_level", "0").(Object)
	}
	fund := func(balance int) {
		t.Helper()
		if _, err := s.Store.apply(t.Context(), id, func(p *Player, _ int64) Reply { p.Free = balance; return ok(nil) }); err != nil {
			t.Fatal(err)
		}
	}
	inventory := func() []any { return call(t, s, "/lobby/GetCardInven", id, 1).([]any) }
	before := len(inventory())
	fund(299)
	draw("1", "11", "0", 2001)
	fund(300)
	draw("1", "10", "0", 2001)
	draw("1", "11", "999999", 2001)
	draw("4", "11", "0", 2001)
	if len(inventory()) != before {
		t.Fatal("rejected draw granted cards")
	}
	result := draw("1", "11", "0", 1)
	cards := result["card"].([]any)
	if len(cards) != 11 || result["cnt"] != float64(11) || result["granted"] != float64(11) || result["cost"] != float64(300) ||
		result["user"].(Object)["free_iap_qty"] != float64(0) || result["point"].(Object)["cur"] != float64(100) {
		t.Fatal("unexpected charge, mileage or bundle size")
	}
	seen := map[float64]bool{}
	for i, v := range cards {
		row := v.(Object)
		instance := row["inst_id"].(float64)
		reward := row["reward"].(Object)
		if instance <= 0 || seen[instance] || row["index_id"] != float64(i) || row["is_duplicate"] == nil ||
			reward["qty"] != float64(1) || reward["ref_id"] != row["ref_id"] || row["ref_id"] == "" {
			t.Fatalf("invalid result slot %d", i)
		}
		seen[instance] = true
	}
	s.Store.Close()
	s = server(t, db)
	draw("1", "11", "0", 2001)
	saved := inventory()
	if len(saved) != before+11 {
		t.Fatal("bundle lost or duplicated")
	}
	for _, v := range saved {
		delete(seen, v.(Object)["inst_id"].(float64))
	}
	if len(seen) != 0 {
		t.Fatal("missing hunter after restart")
	}
}

func TestFullDormRejectsBundle(t *testing.T) {
	p := fresh(12, 100)
	p.Cards = make([]Card, 90)
	p.Free = 300
	r := new(Server).recruit(p, map[string][]string{"cnt": {"11"}, "gacha_type": {"1"}, "item_inst_id": {"0"}}, 100)
	if r.Code != 2001 || p.Free != 300 || len(p.Cards) != 90 || p.Mileage != 0 {
		t.Fatal("accepted partial bundle")
	}
}
