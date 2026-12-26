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
	// Count cruise coupons separately from the 50-point mileage coupon.
	tickets := 1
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
			chest := call(t, s, "/mission/ReqAchieveReward", 34, 1, "area_id", areaID(i/10-1), "target_achieve_cnt", "30").(Object)
			for _, raw := range chest["item"].([]any) {
				item := raw.(Object)
				if item["ref_id"] == "GC2" {
					tickets += int(item["added"].(float64))
				}
			}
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
	reward("99", 2001)
	stack := reward("50", 1)["item"].([]any)[0].(Object)
	if stack["added"] != 1.0 || stack["qty"] != float64(tickets) {
		t.Fatal("milestone and cruise tickets disagree", stack)
	}
	id := strconv.Itoa(int(stack["inst_id"].(float64)))
	s.Store.Close()
	s = server(t, db)
	reward("50", 2001)
	checkMileage(t, s, 34, 100, 1, 0)
	recruit(4, 1, id, 2001)
	for range tickets {
		if recruit(1, 1, id, 1)["cost"] != float64(0) {
			t.Fatal("coupon price")
		}
	}
	recruit(1, 1, id, 2001)
	guaranteed := reward("100", 1)
	if guaranteed["point"].(Object)["cur"] != float64(0) {
		t.Fatal("reset")
	}
	checkMileage(t, s, 34, 0, 0, 0)
	id = strconv.Itoa(int(guaranteed["item"].([]any)[0].(Object)["inst_id"].(float64)))
	if recruit(4, 1, id, 1)["card"].(Object)["rank"] != float64(3) {
		t.Fatal("guaranteed rank")
	}
	if recruit(1, 1, "0", 1)["user"].(Object)["free_iap_qty"] != float64(0) {
		t.Fatal("single price")
	}
	recruit(1, 1, "0", 2001)
	reward("100", 2001)
	if len(call(t, s, "/lobby/GetCardInven", 34, 1).([]any)) != 16+tickets {
		t.Fatal("card conservation")
	}
}

func checkMileage(t *testing.T, s *Server, uid, points, half, full int) {
	t.Helper()
	data := call(t, s, "/lobby/GetGachaMileage", uid, 1).(Object)
	flags, ok := data["list"].(Object)
	if !ok || len(flags) != 2 || data["point"] != float64(points) ||
		flags["50"] != float64(half) || flags["100"] != float64(full) {
		t.Fatalf("unexpected mileage state: %v", data)
	}
}

func TestMileageClaimOrderAndRollover(t *testing.T) {
	const uid = 444
	db := filepath.Join(t.TempDir(), "mileage.db")
	s := server(t, db)
	claim := func(point int, code int) Object {
		t.Helper()
		return call(t, s, "/shop/RewardGachaMileage", uid, code, "target_point", strconv.Itoa(point)).(Object)
	}
	fund := func(points int) {
		t.Helper()
		r, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
			p.Mileage = points
			return ok(nil)
		})
		if err != nil || r.Code != 1 {
			t.Fatal(r, err)
		}
	}
	// Before a click, the client looks up the selected reference point as
	// an exact key in the lobby response. Even unclaimed keys must exist.
	menu := call(t, s, "/reference/GetGacha", uid, 1).(Object)["mileage"].(Object)
	rows := menu["list"].([]any)
	if menu["max_point"] != float64(100) || len(rows) != 2 {
		t.Fatal("unexpected recruitment milestones")
	}
	fund(230)
	checkMileage(t, s, uid, 230, 0, 0)
	reward := func(point int, ticket string, qty, before, after int) {
		t.Helper()
		r := claim(point, 1)
		item := r["item"].([]any)[0].(Object)
		balance := r["point"].(Object)
		if r["target_point"] != float64(point) || item["ref_id"] != ticket || item["added"] != float64(1) ||
			item["qty"] != float64(qty) || balance["prev"] != float64(before) || balance["cur"] != float64(after) {
			t.Fatalf("wrong mileage reward: %v", r)
		}
	}
	expected := map[int]string{50: "GC2", 100: "GC8"}
	for _, row := range rows {
		tier := row.(Object)
		point := int(tier["point"].(float64))
		ticket := tier["item_list"].([]any)[0].(Object)
		if ref, ok := expected[point]; !ok || ticket["id"] != ref || ticket["qty"] != float64(1) {
			t.Fatal("unexpected recruitment reward", tier)
		}
		delete(expected, point)
	}
	reward(100, "GC8", 1, 230, 230)
	s.Store.Close()
	s = server(t, db)
	checkMileage(t, s, uid, 230, 0, 1)
	claim(100, 2001)
	reward(50, "GC2", 1, 230, 130)
	checkMileage(t, s, uid, 130, 0, 0)
	reward(50, "GC2", 2, 130, 130)
	claim(50, 2001)
	checkMileage(t, s, uid, 130, 1, 0)
	reward(100, "GC8", 2, 130, 30)
	checkMileage(t, s, uid, 30, 0, 0)
	claim(50, 2001)
	claim(100, 2001)

	fund(50)
	claim(100, 2001)
	reward(50, "GC2", 3, 50, 50)
	checkMileage(t, s, uid, 50, 1, 0)
	claim(50, 2001)
	fund(100)
	reward(100, "GC8", 3, 100, 0)
	checkMileage(t, s, uid, 0, 0, 0)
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
