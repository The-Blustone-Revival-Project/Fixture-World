// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestRosterAndItems(t *testing.T) {
	db := filepath.Join(t.TempDir(), "inven.db")
	s := server(t, db)
	trainedParty(t, s, 31)
	winStage(t, s, 31, 6) // The tutorial no longer controls the lock.
	const sync = "/world/RefreshInven"
	const lock = "/card_handler/ToggleLock"
	const leader = "/card_handler/SetLeader"
	const sale = "/shop/SellItem"
	for _, path := range []string{lock, leader} {
		call(t, s, path, 31, 2001, "target_inst_id", "99")
		call(t, s, path, 32, 2001, "target_inst_id", "3")
	}
	if call(t, s, lock, 31, 1, "target_inst_id", "3").(Object)["lock"] != float64(1) {
		t.Fatal("lock")
	}
	if call(t, s, leader, 31, 1, "target_inst_id", "3") != float64(3) {
		t.Fatal("leader")
	}
	for _, bad := range []string{" ", "[0]", "[1,999]", "null", "[1.2]", "[]"} {
		call(t, s, sync, 31, 2001, "card_inst_list", bad)
	}
	for _, field := range []string{"card_inst_list", "item_ref_list"} {
		result := call(t, s, sync, 31, 1, field, "").(Object)
		if len(result) != 1 || len(result[field[:4]].([]any)) != 0 {
			t.Fatal("empty selector returned unrequested data")
		}
	}
	row := call(t, s, sync, 31, 1, "card_inst_list", "", "item_ref_list", "").(Object)
	if len(row["card"].([]any)) != 0 || len(row["item"].([]any)) != 0 {
		t.Fatal("empty combined refresh")
	}
	call(t, s, sync, 31, 2001, "card_inst_list", "", "item_ref_list", "[]")
	call(t, s, sync, 31, 2001, "item_ref_list", `["missing"]`)
	call(t, s, sync, 31, 2001)
	grant := call(t, s, "/mission/ReqAchieveReward", 31, 1, "area_id", "Z001", "target_achieve_cnt", "10").(Object)
	id := fmt.Sprint(grant["item"].([]any)[0].(Object)["inst_id"])
	s.Store.Close()
	s = server(t, db)
	u := call(t, s, "/lobby/Enter", 31, 1).(Object)
	if u["inst_id_leader"] != float64(3) || u["user"].(Object)["leader_inst_id"] != float64(3) {
		t.Fatal("leader did not persist")
	}
	items := func() []any {
		row := call(t, s, sync, 31, 1, "card_inst_list", "[3,1,3]", "item_ref_list", `["local_rupee_coupon","local_rupee_coupon"]`).(Object)
		cards := row["card"].([]any)
		if len(cards) != 2 || cards[0].(Object)["lock"] != float64(1) {
			t.Fatal("refresh")
		}
		return row["item"].([]any)
	}
	if len(items()) != 1 {
		t.Fatal("chest")
	}
	sell := func(player, code int, ref, qty string) Object {
		return call(t, s, sale, player, code, "inst_id", id, "ref_id", ref, "qty", qty).(Object)
	}
	const coupon = "local_rupee_coupon"
	sell(32, 2001, coupon, "1")
	sell(31, 2001, "RP1", "1")
	sell(31, 2001, coupon, "2")
	sell(31, 2001, coupon, "0")
	if len(items()) != 1 {
		t.Fatal("bad sale mutated inventory")
	}
	gold := sell(31, 1, coupon, "1")["user"].(Object)["gold"].(Object)
	if gold["cur"].(float64)-gold["prev"].(float64) != 100 || len(items()) != 0 {
		t.Fatal("sale")
	}
	sell(31, 2001, coupon, "1")
	if call(t, s, lock, 31, 1, "target_inst_id", "3").(Object)["lock"] != float64(0) {
		t.Fatal("unlock")
	}
}

func TestAdvancementTicket(t *testing.T) {
	db := filepath.Join(t.TempDir(), "tickets.db")
	s := server(t, db)
	const uid = 337
	trainedParty(t, s, uid)
	for n := 6; n <= 8; n++ {
		winStage(t, s, uid, n)
	}
	var a, b, low, high, locked int
	_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		a = p.issue("001", 3, 800, now)
		p.card(a).Promotions = 1
		b = p.issue("010", 4, 0, now)
		low = p.grantStack("SU1", 2)["inst_id"].(int)
		locked = p.grantStack("SU2", 1)["inst_id"].(int)
		p.Items[len(p.Items)-1].Lock = 1
		high = p.grantStack("SU2", 1)["inst_id"].(int)
		return ok(Object{})
	})
	if err != nil {
		t.Fatal(err)
	}
	use := func(who, ticket, hunter, qty, code int) Object {
		return call(t, s, "/world/UseItem", who, code, "inst_id", fmt.Sprint(ticket), "target_id", fmt.Sprint(hunter), "qty", fmt.Sprint(qty)).(Object)
	}
	use(uid+1, low, a, 1, 2001)
	use(uid, high, a, 1, 2001)
	use(uid, low, 1, 1, 2001)
	use(uid, locked, b, 1, 2001)
	use(uid, low, a, 2, 2001)
	use(uid, low, a, 0, 2001)
	r := use(uid, low, a, 1, 1)
	target := r["card"].(Object)["target_inst"].(Object)
	if target["rank"].(Object)["cur"] != float64(4) || target["exp"].(Object)["prev"] != float64(800) ||
		target["rank_up_cnt"].(Object)["prev"] != float64(1) || r["consumed_item_list"].([]any)[0].(Object)["inst_id"] != float64(low) {
		t.Fatal("receipt")
	}
	use(uid, high, a, 1, 2001)
	use(uid, high, b, 1, 1)
	s.Store.Close()
	s = server(t, db)
	use(uid, low, a, 1, 2001)
	use(uid, high, b, 1, 2001)
	offer := call(t, s, "/world/RefreshInven", uid, 1, "card_inst_list", fmt.Sprintf("[%d,%d]", a, b), "item_ref_list", `["SU1","SU2"]`).(Object)
	cards, items := offer["card"].([]any), offer["item"].([]any)
	if len(items) != 2 || items[0].(Object)["qty"] != float64(1) || items[1].(Object)["inst_id"] != float64(locked) ||
		cards[0].(Object)["rank"] != float64(4) || cards[1].(Object)["rank"] != float64(5) || cards[0].(Object)["exp"] != float64(0) {
		t.Fatal("restart")
	}
}
