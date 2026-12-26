// SPDX-License-Identifier: GPL-3.0-only
package world

import "testing"

func TestVillageReads(t *testing.T) {
	s := weeklyServer(t, ":memory:")
	for _, path := range []string{"/fishing/GetRecord", "/fishing/GetInven", "/world/GetIapMainIcon", "/shop/GetHotDealSummaryList"} {
		if len(call(t, s, path, 8, 1).([]any)) != 0 {
			t.Fatalf("unexpected starter %s", path)
		}
	}
	items := map[any]bool{}
	for _, r := range call(t, s, "/reference/GetItem", 8, 1).(Object)["item"].([]any) {
		items[r.(Object)["id"]] = true
	}
	prices := call(t, s, "/fishing/GetPriceRef", 8, 1, "fish_id", "").([]any)
	pool := call(t, s, "/fishing/GetFishingPool", 8, 1).([]any)[0].(Object)
	if !items[pool["fish_id"]] || !items[pool["lure_id"]] || prices[0].(Object)["fish_id"] != pool["fish_id"] {
		t.Fatal("fishing references")
	}
	call(t, s, "/fishing/GetPriceRef", 8, 1, "fish_id", pool["fish_id"].(string))
	call(t, s, "/fishing/GetPriceRef", 8, 2001, "fish_id", "bogus")
	if len(call(t, s, "/explore/GetRef", 8, 1).(Object)["ref"].([]any)) == 0 {
		t.Fatal("search")
	}
	next := float64(monday(1800000000) + 604800)
	blitz := call(t, s, "/gvg/GetRef", 8, 1).(Object)
	if blitz["gvg"].(Object)["next_gvg_dtm"] != next || len(blitz["camp"].([]any)) == 0 {
		t.Fatal("calendar")
	}
	mirage := call(t, s, "/mirage/GetInfo", 8, 1, "reset", "0").(Object)
	if mirage["ref_hero"].(Object)["end_ltime"] != next {
		t.Fatal("weekly reset")
	}
	call(t, s, "/mirage/GetInfo", 8, 2001, "reset", "1")
	if call(t, s, "/guild/GetNotifications", 8, 1).(Object)["my_guild"].(Object)["guild_id"] != float64(0) || call(t, s, "/lobby/GetNotiInfo", 8, 1).(Object)["defense_endtime"] != float64(0) {
		t.Fatal("guild or defense active")
	}
}

func TestOwnedDetail(t *testing.T) {
	s := server(t, ":memory:")
	const path = "/world/GetUserDetail"
	call(t, s, path, 8, 2001, "list", "[0]")
	call(t, s, path, 8, 2001, "list", "[]")
	contacts := call(t, s, path, 8, 1, "list", "[2,3,4]").([]any)
	if len(contacts) != 2 || contacts[0].(Object)["inst_id_1"] != float64(9000000001) || contacts[1].(Object)["ref_id_1"] != "004" {
		t.Fatal("NPC projection")
	}
	office := call(t, s, path, 8, 1, "list", "[1,1,9,8]").([]any)
	if len(office) != 2 || office[0].(Object)["inst_id_leader"] != float64(0) || office[1].(Object)["pvid"] != float64(8) {
		t.Fatal("office projection")
	}
	call(t, s, path, 8, 2001, "list", "[4294967296]")
	if len(call(t, s, path, 8, 1, "list", "[9]").([]any)) != 0 {
		t.Fatal("leaked profile")
	}
	rows := call(t, s, path, 8, 1, "list", "[9,8,8]").([]any)
	r := rows[0].(Object)
	if len(rows) != 1 || r["ref_id_leader"] != "009" || r["ref_id_2"] != "004" || r["inst_id_3"] != float64(0) || r["user"] != nil {
		t.Fatal("bad projection")
	}
}
