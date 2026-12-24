// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTimedRecruit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "campaign.db")
	s := server(t, db)
	const uid = 18
	const menu = "/shop/GetGachaEventRef2"
	const periods = "/gacha_period/GetInst"
	rows := func(path string) []any {
		data := call(t, s, path, uid, 1)
		if path == menu {
			return data.(Object)["event"].([]any)
		}
		return data.(Object)["period_inst"].([]any)
	}
	draw := func(path, id, alias, count, bonus string, code int) Object {
		return call(t, s, path, uid, code, "event_id", id, "ge_id", alias, "cnt", count, "bonus_level", bonus).(Object)
	}
	if len(rows(menu))+len(rows(periods)) != 0 {
		t.Fatal("fresh user offered campaign")
	}
	trainedParty(t, s, uid)
	for i := 6; i <= 8; i++ {
		winStage(t, s, uid, i)
	}
	if len(rows(menu)) != 2 {
		t.Fatal(rows(menu))
	}
	ack(t, s, uid, 34, 0, 1)
	offers := rows(menu)
	if len(offers) != 3 {
		t.Fatal(offers)
	}
	offer := offers[0].(Object)["id"].(string)
	period := rows(periods)[0].(Object)["event_id"].(string)
	outfit := offers[2].(Object)["id"].(string)
	schedule := call(t, s, menu, uid, 1).(Object)["period"].([]any)[0].(Object)
	if period != offers[1].(Object)["id"] || schedule["binding_event_id"] != period || schedule["event_id"] != period || offers[2].(Object)["is_contain_skin"] != float64(1) {
		t.Fatal("unlinked period or outfit")
	}
	if offers[0].(Object)["target_char_id"] != `[{"id":"015"}]` || offers[0].(Object)["price_list"].([]any)[0].(Object)["cnt"] != float64(1) {
		t.Fatal("recruit display")
	}
	const regular = "/shop/GachaEvent"
	const free = "/gacha_period/DrawGacha"
	const dress = "/skin/Gacha"
	draw(regular, offer, offer, "1", "2", 2001)
	call(t, s, "/supply/LoginBonusReward", uid, 1, "target_cnt", "1")
	draw(regular, offer, period, "1", "2", 2001)
	draw(regular, period, period, "1", "2", 2001)
	draw(regular, offer, offer, "11", "2", 2001)
	draw(regular, offer, offer, "1", "-1", 2001)
	first := draw(regular, offer, offer, "1", "2", 1)
	if len(first["skin_list"].([]any)) != 0 || len(first["card_list"].([]any)) != 1 || first["user"].(Object)["free_iap_qty"] != float64(4) || first["card_list"].([]any)[0].(Object)["ref_id"] != "015" {
		t.Fatal(first)
	}
	next := draw(free, period, period, "1", "0", 1)
	if next["card_list"].([]any)[0].(Object)["ref_id"] != "021" || next["cost"] != float64(0) || len(rows(periods)) != 0 {
		t.Fatal(next)
	}
	gear := draw(dress, outfit, outfit, "1", "1", 1)
	if len(gear["card_list"].([]any)) != 0 || len(gear["skin_list"].([]any)) != 1 || gear["user"].(Object)["free_iap_qty"] != float64(3) || gear["skin_list"].([]any)[0].(Object)["ref_id"] != "S1_local_outfit_c004a" {
		t.Fatal(gear)
	}
	s.Store.Close()
	s = server(t, db)
	draw(regular, offer, offer, "1", "2", 2001)
	draw(free, period, period, "1", "2", 2001)
	draw(dress, outfit, outfit, "1", "2", 2001)
	if len(rows(menu)) != 0 || len(call(t, s, "/lobby/GetSkinInst", uid, 1).(Object)["skin"].([]any)) != 1 {
		t.Fatal("draw did not persist")
	}
	end := int64(offers[0].(Object)["end_dtm"].(float64))
	s.Store.now = func() time.Time { return time.Unix(end, 0) }
	draw(free, period, period, "1", "0", 2001)
	newID := rows(periods)[0].(Object)["event_id"].(string)
	if newID == period || len(rows(menu)) != 3 {
		t.Fatal("rotation")
	}
	if draw(free, newID, newID, "1", "0", 1)["card_list"].([]any)[0].(Object)["is_duplicate"] != float64(1) {
		t.Fatal("duplicate history")
	}
	// Buying the displayed outfit elsewhere invalidates that draw, even
	// though another item from this event is available on the same day.
	stale := rows(menu)[1].(Object)
	oldKey := stale["id"].(string)
	if stale["skin_list"].([]any)[0] != "S1_local_outfit_c004b" {
		t.Fatal("unexpected second outfit")
	}
	call(t, s, "/skin/Buy", uid, 1, "ref_id", "S1_local_outfit_c004b", "type", "1", "value", "2")
	draw(dress, oldKey, oldKey, "1", "1", 2001)
	freshOffer := rows(menu)[1].(Object)
	key := freshOffer["id"].(string)
	if key == oldKey || freshOffer["skin_list"].([]any)[0] != "S1_local_outfit_c004c" {
		t.Fatal("outfit selector was reused")
	}
	draw(dress, key, oldKey, "1", "1", 2001)
	last := draw(dress, key, key, "1", "1", 1)
	if last["skin_list"].([]any)[0].(Object)["ref_id"] != "S1_local_outfit_c004c" || last["user"].(Object)["free_iap_qty"] != float64(0) {
		t.Fatal("changed prize or duplicate debit")
	}
}
