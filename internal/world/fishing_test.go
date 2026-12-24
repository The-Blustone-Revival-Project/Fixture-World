// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFishing(t *testing.T) {
	db := filepath.Join(t.TempDir(), "ice.db")
	s := server(t, db)
	const id = 312
	const fish = "LOCAL_PRACTICE_FISH"
	const inventory = "/fishing/GetInven"
	const record = "/fishing/GetRecord"
	opening(t, s, id)
	end := func(who, code int, log, win string) Object {
		return call(t, s, "/fishing/EndWithSell", who, code, "log_id", log, "is_win", win).(Object)
	}
	begin := func(code int, d string) Object {
		return call(t, s, "/fishing/Begin", id, code, "place_id", "PLC001", "lure_id", "LU003", "cast_dist", d).(Object)
	}
	sell := func(code int, g, q string) Object {
		return call(t, s, "/fishing/SellFish", id, code, "fish_id", fish, "grade", g, "qty", q).(Object)
	}
	end(id, 2001, "-1", "1")
	ack(t, s, id, 27, 0, 2001)
	for n := 1; n <= 27; n++ {
		winStage(t, s, id, n)
	}
	ack(t, s, id, 27, 2, 2001)
	begin(2001, "1")
	end(id, 2001, "-1", "0")
	lesson := end(id, 1, "-1", "1")
	gold := lesson["sell"].(Object)["user"].(Object)["gold"].(Object)
	if len(lesson["item"].([]any)) != 2 || gold["cur"].(float64)-gold["prev"].(float64) != 10 {
		t.Fatal("practice sale")
	}
	end(id, 2001, "-1", "1")
	ack(t, s, id, 27, 2, 1)
	// Retained inventory is a separate fixture. BlueStacks expects immediate sale.
	for index := range s.village.Fishing.Casts {
		s.village.Fishing.Casts[index].Settlement = "keep"
	}
	begin(2001, "0")
	missed := begin(1, "2")
	cast := begin(1, "3")
	log := fmt.Sprint(cast["log_id"])
	end(id, 2001, fmt.Sprint(missed["log_id"]), "1")
	end(id+1, 2001, log, "1")
	end(id, 2001, log, "2")
	s.Store.Close()
	s = server(t, db)
	s.village.Fishing.Casts[0].Settlement = "keep"
	if !reflect.DeepEqual(cast, begin(1, "3")) {
		t.Fatal("cast changed at restart")
	}
	catch := end(id, 1, log, "1")
	if catch["grade"] != float64(3) || len(catch["consumed_inst_list"].([]any)) != 1 {
		t.Fatal("gold fish")
	}
	end(id, 2001, log, "1")
	end(id, 1, fmt.Sprint(begin(1, "1")["log_id"]), "1")
	lost := end(id, 1, fmt.Sprint(begin(1, "2")["log_id"]), "0")
	if lost["grade"] != float64(0) || lost["item"] != nil {
		t.Fatal("loss granted a catch")
	}
	begin(2001, "2")
	if got := call(t, s, inventory, id, 1).([]any)[0].(Object); got["g_cnt"] != float64(1) || got["b_cnt"] != float64(1) {
		t.Fatal("counts")
	}
	sell(2001, "3", "2")
	sell(2001, "2", "1")
	sale := sell(1, "3", "1")
	if sale["sell_result"].(Object)["b_cnt"] != float64(1) || sale["item"].([]any)[0].(Object)["inst_id"] != catch["item"].([]any)[0].(Object)["inst_id"] {
		t.Fatal("grade binding")
	}
	sell(2001, "3", "1")
	sell(1, "1", "1")
	if len(call(t, s, inventory, id, 1).([]any)) != 0 || len(call(t, s, record, id+1, 1).([]any)) != 0 || call(t, s, record, id, 1).([]any)[0].(Object)["length"] != float64(15000) {
		t.Fatal("record or stock")
	}
	buy := func(code int) Object {
		return call(t, s, "/shop/BuyGlobalItem", id, code, "target_ref_id", "LU003", "item_inst_id", "0", "price_type", "1", "qty", "1").(Object)
	}
	buy(2001)
	call(t, s, "/mission/ReqAchieveReward", id, 1, "area_id", "Z000", "target_achieve_cnt", "30")
	for n := 1; n <= 3; n++ {
		r := buy(1)
		if r["item"].([]any)[0].(Object)["added"] != float64(10) || r["target_inst"].(Object)["buy_cnt"].(Object)["cur"] != float64(n) {
			t.Fatal("bait ledger")
		}
	}
	buy(2001)
	caught := end(id, 1, fmt.Sprint(begin(1, "3")["log_id"]), "1")
	if caught["sell"].(Object)["sell_result"].(Object)["g_cnt"] != float64(0) {
		t.Fatal("automatic sale")
	}
	sell(2001, "3", "1")
}
