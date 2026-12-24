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
