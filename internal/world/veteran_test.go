// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"strconv"
	"testing"
)

func TestVeteranGift(t *testing.T) {
	db := filepath.Join(t.TempDir(), "veteran.db")
	s := server(t, db)
	const uid = 17
	opening(t, s, uid)
	for i := 1; i <= 37; i++ {
		winStage(t, s, uid, i)
	}
	chest := func() Object {
		return call(t, s, "/mission/ReqAchieveReward", uid, 1, "area_id", "Z004", "target_achieve_cnt", "20").(Object)
	}
	ticket := chest()["item"].([]any)[0].(Object)
	if ticket["ref_id"] != "GC6" {
		t.Fatal("missing Veteran ticket")
	}
	key := strconv.Itoa(int(ticket["inst_id"].(float64)))
	send := func(user, code int, target, qty, item string) Object {
		return call(t, s, "/world/UseVIPTicket", user, code, "inst_id", item, "target_pvid", target, "qty", qty).(Object)
	}
	xp := func(user int) float64 {
		return call(t, s, "/world/GetUserDetail", user, 1, "list", "[2]").([]any)[0].(Object)["vip_exp"].(float64)
	}
	send(uid, 2001, "2", "0", key)
	send(uid, 2001, "2", "2", key)
	send(uid, 2001, "17", "1", key)
	send(uid, 2001, "18", "1", key)
	send(uid, 2001, "2", "1", "1")
	send(18, 2001, "2", "1", key)
	if xp(uid) != 0 {
		t.Fatal("rejected gift changed profile")
	}
	granted := send(uid, 1, "2", "1", key)["consumed_item_list"].([]any)[0].(Object)
	if granted["inst_id"] != ticket["inst_id"] || granted["qty"] != float64(1) {
		t.Fatal(granted)
	}
	s.Store.Close()
	s = server(t, db)
	send(uid, 2001, "3", "1", key)
	if xp(uid) != 20 || xp(18) != 0 || chest()["claimed"] != false {
		t.Fatal("gift not isolated or persisted")
	}
}
