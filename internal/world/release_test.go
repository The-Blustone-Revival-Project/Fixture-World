// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
)

func TestTraceLottery(t *testing.T) {
	db := filepath.Join(t.TempDir(), "lottery.db")
	s := server(t, db)
	const uid = 49
	opening(t, s, uid)
	for n := 1; n <= 24; n++ {
		winStage(t, s, uid, n)
	}
	claim := func() []any {
		return call(t, s, "/mission/ReqAchieveReward", uid, 1, "area_id", "Z002", "target_achieve_cnt", "10").(Object)["item"].([]any)
	}
	rows := claim()
	if len(rows) != 1 || len(claim()) != 0 || rows[0].(Object)["ref_id"] != "GC1" {
		t.Fatalf("ticket %v", rows)
	}
	id := fmt.Sprint(rows[0].(Object)["inst_id"])
	draw := func(who int, kind, inst, count string, code int) Object {
		t.Helper()
		return call(t, s, "/shop/GachaGeneral", who, code, "gacha_type", kind, "cnt", count, "item_inst_id", inst).(Object)
	}
	var magnifier string
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		magnifier = fmt.Sprint(p.grantStack("STP1", 1)["inst_id"])
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	draw(uid+1, "2", id, "1", 2001)
	draw(uid, "2", magnifier, "1", 2001)
	draw(uid, "1", id, "1", 2001)
	draw(uid, "2", id, "2", 2001)
	receipt := draw(uid, "2", id, "1", 1)
	row := receipt["item"].([]any)[0].(Object)
	if row["added"] != float64(10) || row["ref_id"] != s.searches[guideSearch].TraceID {
		t.Fatal(receipt)
	}
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	draw(uid, "2", id, "1", 2001)
	trace := fmt.Sprint(row["inst_id"])
	card := call(t, s, "/shop/PieceExchange", uid, 1, "item_inst_id", trace, "cnt", "1").(Object)["card"].([]any)[0].(Object)
	if card["ref_id"] != "017" {
		t.Fatal(card)
	}
	call(t, s, "/shop/PieceExchange", uid, 2001, "item_inst_id", trace, "cnt", "1")
}

func TestRelease(t *testing.T) {
	db := filepath.Join(t.TempDir(), "release.db")
	s := server(t, db)
	const uid = 50
	terms := call(t, s, "/reference/GetExtra", uid, 1).(Object)["card_sell_profit"].([]any)
	if len(terms) != 5 || terms[1].(Object)["profit_qty"] != float64(250) || terms[2].(Object)["profit_target"] != "LCOIN" {
		t.Fatal(terms)
	}
	var bronze, silver int
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, now int64) Reply {
		bronze = p.issue("002", 3, 0, now)
		silver = p.issue("001", 3, 0, now)
		p.card(silver).Lock = 1
		p.issue("901", 1, 0, now)
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	sale := func(id int, ids string, code int) Object {
		t.Helper()
		return call(t, s, "/shop/SellCard", id, code, "inst_id_list", ids).(Object)
	}
	for _, ids := range []string{"[]", "null", "[3,3]", "[1]", "[3,2]", "[3,4]", "[5]", "[3,99]"} {
		sale(uid, ids, 2001)
	}
	call(t, s, "/card_handler/ToggleLock", uid, 1, "target_inst_id", strconv.Itoa(silver))
	list := fmt.Sprintf("[%d,%d]", bronze, silver)
	sale(uid+1, list, 2001)
	r := sale(uid, list, 1)
	if r["user"].(Object)["gold"].(Object)["cur"] != float64(10250) || r["item"].([]any)[0].(Object)["added"] != float64(5) {
		t.Fatal(r)
	}
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	sale(uid, list, 2001)
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		if p.Book["002"] != 3 || p.card(bronze) != nil || p.card(silver) != nil || len(p.Cards) != 3 || p.Gold != 10250 || p.Items[0].Qty != 5 {
			t.Error("release changed book or repeated")
		}
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
}
func TestTraceSaleReducesExchange(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "trace_sale.db"))
	const uid = 51
	r := s.searches[guideSearch]
	if _, err := s.Store.apply(context.Background(), uid, func(p *Player, _ int64) Reply {
		p.grantStack(r.TraceID, r.Collect)
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	out := call(t, s, "/shop/SellItem", uid, 1, "inst_id", "3", "ref_id", r.TraceID, "qty", "1").(Object)
	if out["user"].(Object)["gold"].(Object)["cur"] != float64(10010) {
		t.Fatal("trace price")
	}
	call(t, s, "/shop/PieceExchange", uid, 2001, "item_inst_id", "3", "cnt", "1")
}
