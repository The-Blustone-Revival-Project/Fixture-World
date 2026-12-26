// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"strconv"
	"testing"
)

// Keep purchase tests independent of the daily sign-in calendar.
func seedFreeManda(t *testing.T, s *Server, uid uint32, amount int) {
	t.Helper()
	r, err := s.Store.apply(t.Context(), uid, func(p *Player, _ int64) Reply {
		p.Free = amount
		return ok(nil)
	})
	if err != nil || r.Code != 1 {
		t.Fatal("fund test wallet", r, err)
	}
}

func TestBoutique(t *testing.T) {
	db := filepath.Join(t.TempDir(), "wardrobe.db")
	s := server(t, db)
	const route = "/lobby/GetSkinInst"
	const ref = "S1_local_outfit_c004a"
	if len(call(t, s, route, 9, 1).(Object)["skin"].([]any)) != 0 {
		t.Fatal("fresh outfit")
	}
	ack(t, s, 9, 34, 0, 2001)
	opening(t, s, 9)
	ack(t, s, 9, 34, 1, 2001)
	ack(t, s, 9, 34, 0, 1)
	ack(t, s, 9, 34, 0, 1)
	buy := func(ref, price string, code int) Object {
		return call(t, s, "/skin/Buy", 9, code, "ref_id", ref, "type", "1", "value", price).(Object)
	}
	buy(ref, "1", 2001)
	seedFreeManda(t, s, 9, 5)
	buy(ref, "0", 2001)
	buy("C004A", "1", 2001)
	result := buy(ref, "1", 1)
	if result["user"].(Object)["iap"].(Object)["free_iap_qty"] != float64(4) {
		t.Fatal("incorrect earned balance")
	}
	id := strconv.Itoa(int(result["inst_id"].(float64)))
	buy(ref, "1", 2001)
	buy("S1_local_outfit_c004b", "2", 1)
	buy("S1_local_outfit_c004c", "3", 2001)
	for range 2 {
		call(t, s, "/skin/Seen", 9, 1, "inst_id", id)
		call(t, s, "/skin/PutOn", 9, 1, "inst_id", id, "target_card_ref", "004")
	}
	call(t, s, "/skin/Seen", 10, 2001, "inst_id", id)
	call(t, s, "/skin/PutOn", 9, 2001, "inst_id", id, "target_card_ref", "009")
	call(t, s, "/skin/PutOn", 9, 2001, "inst_id", "1", "target_card_ref", "004")
	s.Store.Close()
	s = server(t, db)
	skins := call(t, s, route, 9, 1).(Object)["skin"].([]any)
	if len(skins) != 2 || skins[0].(Object)["is_seen"] != float64(1) || skins[0].(Object)["is_equiped"] != float64(1) {
		t.Fatal(skins)
	}
	card := func() Object { return call(t, s, "/lobby/GetCardInven", 9, 1).([]any)[1].(Object) }
	if card()["skin_ref_id"] != ref || card()["skin_total_count"] != float64(2) {
		t.Fatal(card())
	}
	call(t, s, "/skin/PutOn", 9, 1, "inst_id", "-1", "target_card_ref", "004")
	if card()["skin_ref_id"] != "Default_004" {
		t.Fatal(card())
	}
}
