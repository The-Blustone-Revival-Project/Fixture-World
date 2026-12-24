// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestSearch(t *testing.T) {
	db := filepath.Join(t.TempDir(), "search.db")
	s := server(t, db)
	call(t, s, "/explore/GetInst", 9, 2001)
	opening(t, s, 9)
	for i := 1; i <= 10; i++ {
		winStage(t, s, 9, i)
	}
	op := func(path string, code int, fields ...string) Object {
		return call(t, s, "/explore/"+path, 9, code, fields...).(Object)
	}
	start := func(id, h string, code int) Object {
		return op("Begin", code, "owner", "0", "type", "1", "ref_id", id, "inst_id", "0", "friend_pvid", "0", "friend_leader_id", "0", "vfid", h, "wave_info", "1")
	}
	finish := func(id, n, code int) Object {
		return op("End", code, "log_id", strconv.Itoa(id), "cleared_wave", strconv.Itoa(n), "play_info", `{"clear":1,"item_use":[]}`)
	}
	ack := func(step string, code int) { call(t, s, "/tuto/Clear", 9, code, "type", "37", "step", step) }
	ack("1", 2001)
	ack("0", 1)
	start("017", "other", 2001)
	start("local_search_card_001", "", 2001)
	if len(start("017", lantern, 1)["consume_result"].([]any)) != 0 {
		t.Fatal("free lesson")
	}
	call(t, s, startPath, 9, 2001, "stage_id", "n_02_01")
	s.Store.Close()
	s = server(t, db)
	if start("017", lantern, 1)["log_id"] != float64(1) {
		t.Fatal("repeat begin")
	}
	finish(1, 1, 2001)
	first := finish(1, 2, 1)
	if first["item"].([]any)[0].(Object)["ref_id"] != "local_library_trace_017" || first["item"].([]any)[0].(Object)["added"] != float64(10) || len(finish(1, 2, 1)["item"].([]any)) != 0 {
		t.Fatal("trace replay")
	}
	if start("017", lantern, 1)["log_id"] != float64(1) || len(finish(1, 2, 1)["item"].([]any)) != 0 {
		t.Fatal("lesson replay")
	}
	ack("1", 1)
	ack("1", 1)
	if len(op("GetInst", 1)["inst"].([]any)) != 0 {
		t.Fatal("lesson issued owner prize")
	}
	if len(call(t, s, "/lobby/GetCardInven", 9, 1).([]any)) != 3 || len(call(t, s, "/lobby/GetItemInven", 9, 1).(Object)["item"].([]any)) != 1 {
		t.Fatal("guided recruitment must issue one card and consume only the traces")
	}
	if len(call(t, s, "/abyss/GetHelperList", 9, 1).(Object)["virtual"].([]any)) != 1 {
		t.Fatal("helper status")
	}
	start("017", "", 2001)
	op("Retry", 2001, "ref_id", "017", "price", "10", "price_type", "1")
	call(t, s, "/mission/ReqAchieveReward", 9, 1, "area_id", "Z000", "target_achieve_cnt", "30")
	for i := 0; i < 2; i++ {
		r := op("Retry", 1, "ref_id", "017", "price", "10", "price_type", "1")
		if r["user"].(Object)["free_iap_qty"] != float64(20) {
			t.Fatal("retry debit")
		}
	}
	op("Entrust", 1, "owner", "0", "type", "1", "ref_id", "017", "inst_id", "0")
	expiring := op("GetInst", 1)["inst"].([]any)[0].(Object)
	op("Reset", 2001, "price_type", "1", "price", "30")
	if _, err := s.Store.apply(context.Background(), 9, func(p *Player, _ int64) Reply { p.Free += 10; return ok(nil) }); err != nil {
		t.Fatal(err)
	}
	op("Reset", 1, "price_type", "1", "price", "30")
	op("Reset", 1, "price_type", "1", "price", "30")
	if len(op("GetInst", 1)["play_log"].([]any)) != 0 {
		t.Fatal("reset")
	}
	start("local_search_card_004", "", 2001)
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	op("Reward", 2001, "ref_id", "017", "inst_id", strconv.Itoa(int(expiring["inst_id"].(float64))))
	winStage(t, s, 9, 11)
	if len(start("local_search_card_004", lantern, 1)["consume_result"].([]any)) != 1 {
		t.Fatal("missing spend")
	}
	if len(start("local_search_card_004", lantern, 1)["consume_result"].([]any)) != 0 {
		t.Fatal("double spend")
	}
	if len(finish(3, 4, 1)["reward_item"].([]any)) != 4 {
		t.Fatal("boxes")
	}
	state := op("GetInst", 1)
	row := state["inst"].([]any)[0].(Object)
	play := state["play_log"].([]any)[0].(Object)
	if row["pvid"] != 9.0 || row["inst_id"] != play["inst_id"] || play["owner"] != row["pvid"] || row["ref_id"] != play["ref_id"] {
		t.Fatal("missing host join")
	}
	i := strconv.Itoa(int(row["inst_id"].(float64)))
	op("Reward", 2001, "ref_id", "017", "inst_id", i)
	op("Reward", 2001, "ref_id", "local_search_card_004", "inst_id", "0")
	call(t, s, "/explore/Reward", 10, 2001, "ref_id", "local_search_card_004", "inst_id", i)
	s.Store.Close()
	s = server(t, db)
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	prize := op("Reward", 1, "ref_id", "local_search_card_004", "inst_id", i)["item"].([]any)[0].(Object)
	if prize["ref_id"] != "local_library_trace_004" || prize["added"] != 1.0 || len(op("GetInst", 1)["inst"].([]any)) != 0 {
		t.Fatal(prize)
	}
	op("Reward", 2001, "ref_id", "local_search_card_004", "inst_id", i)
}
