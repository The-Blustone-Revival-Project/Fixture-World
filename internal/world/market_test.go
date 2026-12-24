// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestMarket(t *testing.T) {
	db := filepath.Join(t.TempDir(), "market.db")
	s := server(t, db)
	const uid = 42
	start := time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC)
	at := func(hours int) { s.Store.now = func() time.Time { return start.Add(time.Duration(hours) * time.Hour) } }
	at(0)
	opening(t, s, uid)
	refresh := func(shop string) Object {
		return call(t, s, "/shop/Refresh", uid, 1, "shop_id", "local_market_"+shop).(Object)
	}
	offerFor := func(shop, item string) Object {
		t.Helper()
		for _, r := range refresh(shop)["item_list"].([]any) {
			if r.(Object)["item_id"] == item {
				return r.(Object)
			}
		}
		t.Fatal("not listed", shop, item)
		return nil
	}
	buy := func(shop string, r Object, code int) Object {
		t.Helper()
		return call(t, s, "/shop/BuyItem", uid, code, "shop_id", "local_market_"+shop, "item_id", fmt.Sprint(r["item_id"]), "price", fmt.Sprint(r["price"]), "cnt", "1", "serial", fmt.Sprintf("%.0f", r["serial"])).(Object)
	}
	reset := func(shop, price string, code int) Object {
		return call(t, s, "/shop/Reset", uid, code, "shop_id", "local_market_"+shop, "price", price).(Object)
	}
	const metal = "local_skill_metal_low"
	before := offerFor("rupee", metal)
	buy("rupee", before, 2001)
	reset("rupee", "5", 2001)
	for i := 1; i <= 21; i++ {
		winStage(t, s, uid, i)
	}
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		p.Gold, p.Free = 30000, 100
		p.grantStack("LCOIN", 16)
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	fake := offerFor("rupee", metal)
	fake["price"] = 1
	buy("rupee", fake, 2001)
	buy("rupee", Object{"item_id": "unknown", "price": 1000, "serial": before["serial"]}, 2001)
	receipt := buy("rupee", before, 1)
	if receipt["user"].(Object)["gold"].(Object)["cur"] != float64(29000) || receipt["add_result"].(Object)["item"].([]any)[0].(Object)["added"] != float64(10) {
		t.Fatal(receipt)
	}
	buy("rupee", before, 2001)
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	at(0)
	if offerFor("rupee", metal)["sold_out"] != true {
		t.Fatal("reopened sold lot")
	}
	other := call(t, s, "/lobby/GetShopInst", uid+1, 1).(Object)["list"].([]any)
	if other[0].(Object)["item_list"].([]any)[1].(Object)["sold_out"] != false {
		t.Fatal("shared inventory")
	}
	deadline := refresh("rupee")["refresh_datetime"]
	reset("rupee", "1", 2001)
	if row := reset("rupee", "5", 1); row["refresh_datetime"] != deadline || row["user"].(Object)["iap"].(Object)["free_iap_qty"] != float64(95) {
		t.Fatal(row)
	}
	reset("fight_chips", "5", 2001)
	reset("rupee", "5", 2001)
	buy("rupee", before, 2001)
	buy("rupee", offerFor("rupee", metal), 1)
	for i := 0; i < 2; i++ {
		call(t, s, "/shop/BuyGlobalItem", uid, 1, "qty", "1", "target_ref_id", "local_ap", "price_type", "2", "item_inst_id", "0")
	}
	buy("rupee", offerFor("rupee", "local_ap"), 1)
	call(t, s, "/shop/BuyGlobalItem", uid, 2001, "qty", "1", "target_ref_id", "local_ap", "price_type", "2", "item_inst_id", "0")
	card := buy("secret", offerFor("secret", "904"), 1)
	tr := card["add_result"].(Object)["card"].([]any)[0].(Object)
	if tr["rank"] != float64(4) || card["consume_result"].(Object)["item"].([]any)[0].(Object)["qty"] != float64(16) {
		t.Fatal(card)
	}
	call(t, s, "/card_handler/SetLeader", uid, 2001, "target_inst_id", fmt.Sprint(tr["inst_id"]))
	buy("secret", offerFor("secret", "904"), 2001)
	const crystal = "local_metron_crystal"
	first := offerFor("manda", crystal)
	buy("manda", first, 1)
	buy("manda", first, 2001)
	buy("manda", offerFor("manda", crystal), 1)
	if offerFor("manda", crystal)["sold_out"] != true {
		t.Fatal("weekly cap")
	}
	stale := offerFor("rupee", "local_skill_shell_low")
	at(12)
	buy("rupee", stale, 2001)
	if offerFor("rupee", metal)["sold_out"] != true {
		t.Fatal("reset evaded day limit")
	}
	at(24)
	if offerFor("rupee", metal)["sold_out"] != false || offerFor("manda", crystal)["sold_out"] != true {
		t.Fatal("daily rollover")
	}
	buy("rupee", offerFor("rupee", "901"), 1)
	buy("manda", offerFor("manda", "901"), 1)
	reset("fight_chips", "5", 1)
	at(24 * 5)
	if offerFor("manda", crystal)["sold_out"] != false {
		t.Fatal("week rollover")
	}
}
