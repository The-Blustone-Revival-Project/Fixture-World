// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/url"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func TestDealRequirements(t *testing.T) {
	const now = 1800000000
	for i, d := range offers {
		p := fresh(19, now)
		for n := 1; n <= 25; n++ {
			p.Stars[stageID(n)] = 3
		}
		p.Free, p.BP = 10, 5
		p.issue("046", 4, 2900, now)
		if !p.valid(19) {
			t.Fatal("invalid funded player")
		}
		f := url.Values{"type": {strconv.Itoa(i)}}
		if p.hotDeal("/shop/GetHotDealRequirement", f, now).Code != 1 {
			t.Fatal(i)
		}
		buy := func() int { return p.hotDeal("/shop/BuyHotDealRequirementItem", f, now+1).Code }
		p.Free = 0
		if buy() != 2001 || p.Deals.Offers[i].Bought {
			t.Fatal("unfunded", i)
		}
		p.Free = 10
		if buy() != 1 || buy() != 2001 || !p.valid(19) || p.Free != 10-d.cost || p.Gold != 10000+d.gold || p.AP != 50+d.ap || p.BP != 5+d.bp {
			t.Fatal("invalid settlement", i)
		}
	}
}

func TestHotDeals(t *testing.T) {
	const list = "/shop/GetHotDealSummaryList"
	const detail = "/shop/GetHotDealDetail"
	const buy = "/shop/BuyHotDealItem"
	const request = "/shop/GetHotDealRequirement"
	const accept = "/shop/BuyHotDealRequirementItem"
	const now = 1800000000
	db := filepath.Join(t.TempDir(), "deals.db")
	s := server(t, db)
	listFor := func(id int) []any { return call(t, s, list, id, 1).([]any) }
	user := func() Object { return call(t, s, "/lobby/Enter", 19, 1).(Object)["user"].(Object) }
	fund := func(amount int) {
		t.Helper()
		result, err := s.Store.apply(t.Context(), 19, func(p *Player, _ int64) Reply { p.Free = amount; p.AP = 55; return ok(Object{}) })
		if err != nil || result.Code != 1 {
			t.Fatal(err, result)
		}
	}
	for _, id := range []int{19, 20} {
		trainedParty(t, s, id)
		if len(listFor(id)) != 0 {
			t.Fatal("premature offer")
		}
		call(t, s, request, id, 2001, "type", "0")
		for i := 6; i <= 10; i++ {
			winStage(t, s, id, i)
		}
	}
	rows := listFor(19)
	if len(rows) != 1 || !reflect.DeepEqual(rows, listFor(20)) {
		t.Fatal(rows)
	}
	row := rows[0].(Object)
	key := row["id"].(string)
	terms := call(t, s, detail, 19, 1, "id", key).(Object)
	end := int64(row["end_dtm"].(float64))
	if terms["id"] != key || terms["price"] != 2.0 || terms["item_list"] != "[]" || terms["card_list"] != "[]" || end != monday(now)+604800 || row["end_dtm"] != terms["end_dtm"] {
		t.Fatal(terms)
	}
	fund(1)
	call(t, s, buy, 19, 2001, "id", key)
	fund(9)
	before := user()
	call(t, s, buy, 19, 2001, "id", key, "price", "0")
	call(t, s, buy, 19, 2001, "id", key+"x")
	call(t, s, buy, 19, 3, "id", key, "otp", "stale")
	if !reflect.DeepEqual(before, user()) {
		t.Fatal("failed offer mutated player")
	}
	u := call(t, s, buy, 19, 1, "id", key).(Object)["user"].(Object)
	if u["iap"].(Object)["free_iap_qty"] != 7.0 || u["gold"].(Object)["cur"] != before["gold"].(float64)+500 || u["ap"].(Object)["cur"] != before["ap"].(float64)+12 || u["bp"].(Object)["cur"] != before["bp"] {
		t.Fatal(u)
	}
	s.Store.Close()
	s = server(t, db)
	call(t, s, detail, 19, 2001, "id", key)
	call(t, s, buy, 19, 2001, "id", key)
	if len(listFor(19)) != 0 || len(listFor(20)) != 1 || user()["free_iap_qty"] != 7.0 || user()["ap"] != u["ap"].(Object)["cur"] {
		t.Fatal("consumption or isolation")
	}
	for _, value := range []string{"", "01", "-1", "8", "2", "3", "4"} {
		call(t, s, request, 19, 2001, "type", value)
	}
	call(t, s, accept, 19, 2001, "type", "1")
	offer := call(t, s, request, 19, 1, "type", "1").(Object)
	if offer["end_dtm"] != float64(now+1800) || offer["id"] != nil {
		t.Fatal(offer)
	}
	call(t, s, request, 19, 1, "type", "0")
	s.Store.now = func() time.Time { return time.Unix(now+1799, 0) }
	if !reflect.DeepEqual(offer, call(t, s, request, 19, 1, "type", "1")) {
		t.Fatal("changed deadline")
	}
	call(t, s, accept, 19, 1, "type", "1")
	call(t, s, accept, 19, 2001, "type", "1")
	if user()["free_iap_qty"] != 5.0 || user()["gold"] != before["gold"].(float64)+1700 {
		t.Fatal("wrong wallet")
	}
	s.Store.now = func() time.Time { return time.Unix(now+1800, 0) }
	call(t, s, request, 19, 2001, "type", "0")
	call(t, s, accept, 19, 2001, "type", "0")
	s.Store.now = func() time.Time { return time.Unix(end, 0) }
	call(t, s, buy, 20, 2001, "id", key)
	if listFor(19)[0].(Object)["id"] == key {
		t.Fatal("week failed to roll")
	}
}
