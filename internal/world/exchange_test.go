// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"testing"
)

func TestExchangeTraces(t *testing.T) {
	s := server(t, ":memory:")
	r := s.searches[guideSearch]
	if r.CardID != "017" || r.Collect != 10 || r.Rank != 1 {
		t.Fatal(r)
	}
	if _, err := s.Store.apply(context.Background(), 15, func(p *Player, _ int64) Reply {
		p.grantStack(r.TraceID, 20)
		p.grantStack("AIRSHIP_TICKET", 20)
		return ok(nil)
	}); err != nil {
		t.Fatal(err)
	}
	exchange := func(uid int, id, n string, code int) Object {
		return call(t, s, "/shop/PieceExchange", uid, code, "item_inst_id", id, "cnt", n).(Object)
	}
	exchange(16, "3", "1", 2001)
	exchange(15, "4", "1", 2001)
	exchange(15, "3", "3", 2001)
	receipt := exchange(15, "3", "2", 1)
	cards := receipt["card"].([]any)
	if len(cards) != 2 || cards[0].(Object)["ref_id"] != "017" || cards[0].(Object)["inst_id"] == cards[1].(Object)["inst_id"] || receipt["consumed_inst_list"].([]any)[0].(Object)["qty"] != float64(20) {
		t.Fatal("wrong exchange")
	}
	exchange(15, "3", "1", 2001)
	if len(call(t, s, "/lobby/GetCardInven", 15, 1).([]any)) != 4 || len(call(t, s, "/lobby/GetItemInven", 15, 1).(Object)["item"].([]any)) != 1 {
		t.Fatal("inventory mismatch")
	}
}
