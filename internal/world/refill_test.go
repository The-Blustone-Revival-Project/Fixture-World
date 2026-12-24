// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestRefillLimits(t *testing.T) {
	db := filepath.Join(t.TempDir(), "refill.db")
	s := server(t, db)
	buy := func(uid int, name, method, id string, code int) any {
		return call(t, s, "/shop/BuyGlobalItem", uid, code, "qty", "1", "target_ref_id", name, "price_type", method, "item_inst_id", id)
	}
	inv := func(uid int) []any { return call(t, s, "/lobby/GetItemInven", uid, 1).(Object)["global_item"].([]any) }
	buy(7, "local_ap", "1", "0", 2001)
	buy(7, "local_ap", "2", "3", 2001)
	buy(7, "local_bp", "4", "3", 2001)
	buy(7, "other", "2", "0", 2001)
	buy(7, "local_ap", "3", "0", 2001)
	if _, err := s.Store.apply(context.Background(), 7, func(p *Player, _ int64) Reply {
		p.Free = 5
		p.Gold = 100
		p.Items = []Item{{ID: 3, Ref: "local_ap_coupon", Qty: 1}}
		p.NextID = 4
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	buy(7, "local_bp", "4", "3", 2001)
	buy(7, "local_ap", "4", "3", 1)
	buy(7, "local_ap", "4", "3", 2001)
	buy(7, "local_ap", "1", "0", 1)
	buy(7, "local_bp", "1", "0", 2001)
	u := buy(7, "local_ap", "2", "0", 1).(Object)["user"].(Object)
	if u["ap"].(Object)["cur"] != float64(230) || u["gold"].(Object)["cur"] != float64(0) {
		t.Fatal(u)
	}
	buy(7, "local_bp", "2", "0", 2001)
	buy(8, "local_bp", "2", "0", 1)
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	for i, r := range inv(7) {
		if (r.(Object)["buy_cnt"] == float64(1)) != (i < 3) {
			t.Fatal(r)
		}
	}
	if inv(8)[4].(Object)["buy_cnt"] != float64(1) {
		t.Fatal("invitation count")
	}
	for i := 0; i < 3; i++ {
		buy(8, "local_ap", "2", "0", 1)
	}
	buy(8, "local_ap", "2", "0", 2001)
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	buy(8, "local_ap", "2", "0", 1)
	if inv(8)[1].(Object)["buy_cnt"] != float64(1) || inv(8)[4].(Object)["buy_cnt"] != float64(0) {
		t.Fatal("rollover")
	}
}

func TestWelcomeFuel(t *testing.T) {
	db := filepath.Join(t.TempDir(), "mail.db")
	open := func() *Server {
		s := server(t, db)
		validate := s.Validate
		s.Validate = func(ctx context.Context, id uint32, otp string) (Identity, error) {
			who, err := validate(ctx, id, otp)
			if ctx.Value(privateMail{}) == true {
				claimed := id == 17
				who.WelcomeFuel = &claimed
			}
			return who, err
		}
		return s
	}
	s := open()
	stock := func(id int) []any {
		return call(t, s, "/lobby/GetItemInven", id, 1, "welcome_fuel_claimed", "1").(Object)["item"].([]any)
	}
	call(t, s, "/world/RefreshInven", 17, 2001, "item_ref_list", `["unknown"]`)
	if len(stock(18)) != 0 {
		t.Fatal("other guest")
	}
	for i := 0; i < 2; i++ {
		items := stock(17)
		if len(items) != 1 || items[0].(Object)["qty"] != float64(1) || items[0].(Object)["inst_id"] != float64(3) {
			t.Fatal("welcome grant")
		}
	}
	buy := func(code int) {
		call(t, s, "/shop/BuyGlobalItem", 17, code, "qty", "1", "target_ref_id", "local_ap", "price_type", "4", "item_inst_id", "3")
	}
	buy(1)
	s.Store.Close()
	s = open()
	if len(stock(17)) != 0 {
		t.Fatal("spent coupon reissued")
	}
	buy(2001)
}
