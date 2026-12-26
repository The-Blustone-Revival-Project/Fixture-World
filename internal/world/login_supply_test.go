// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestDailySignInCalendar(t *testing.T) {
	const uid = 703
	const claim = "/supply/LoginBonusReward"
	db := filepath.Join(t.TempDir(), "sign-in.db")
	s := server(t, db)
	now := time.Unix(1800000000, 0)
	s.Store.now = func() time.Time { return now }
	menu := call(t, s, "/reference/V2_GetSupply", uid, 1).(Object)["login_bonus"].([]any)
	// Independent transcription of the four rows on the Daily Sign In screen.
	want := []loginReward{
		{"RP1", 10000}, {"FMD1", 50}, {"AP1", 150}, {"local_toolbox_basic", 50}, {"AIRSHIP_TICKET", 8}, {"BP1", 6}, {"GC7", 2},
		{"RP1", 10000}, {"FMD1", 60}, {"AP1", 150}, {"local_toolbox_advanced", 20}, {"local_metron_crystal", 3}, {"local_burning_heart", 3}, {"GC10", 1},
		{"RP1", 10000}, {"FMD1", 50}, {"AP1", 150}, {"local_toolbox_basic", 50}, {"AIRSHIP_TICKET", 8}, {"local_frozen_heart", 3}, {"GC9", 1},
		{"RP1", 10000}, {"FMD1", 60}, {"AP1", 150}, {"local_toolbox_advanced", 20}, {"local_metron_crystal", 3}, {"local_sparkling_heart", 3}, {"GC12", 1},
	}
	if len(menu) != len(want) {
		t.Fatal("wrong login calendar length", len(menu))
	}
	stock := map[string]int{}
	instances := map[string]any{}
	wallet := map[string]int{"RP1": 10000, "FMD1": 0, "AP1": 50, "BP1": 10}
	fields := map[string]string{"RP1": "gold", "FMD1": "free_iap", "AP1": "ap", "BP1": "bp"}
	for i, expected := range want {
		day := i + 1
		row := menu[i].(Object)
		// The native login preview synthesizes RP1/FMD1. Other cells
		// read ref_id (not id) from a JSON-encoded item_list.
		var list []loginReward
		if err := json.Unmarshal([]byte(row["item_list"].(string)), &list); err != nil {
			t.Fatal(day, err)
		}
		for _, ref := range []string{"RP1", "FMD1"} {
			if n := int(row[fields[ref]].(float64)); n > 0 {
				list = append(list, loginReward{ref, n})
			}
		}
		if row["target_cnt"] != float64(day) || len(list) != 1 || list[0] != expected {
			t.Fatalf("day %d preview: %v", day, row)
		}
		if day == 15 {
			s.Store.Close()
			s = server(t, db)
			s.Store.now = func() time.Time { return now }
		}
		key := strconv.Itoa(day)
		state := call(t, s, "/lobby/V2_GetSupplyInst", uid, 1).(Object)["login_bonus"].(Object)
		if state["cur_value"] != float64(day) || len(state["cycle_log"].([]any)) != i {
			t.Fatal("unexpected login day", day, state)
		}
		receipt := call(t, s, claim, uid, 1, "target_cnt", key).(Object)["reward"].(Object)
		call(t, s, claim, uid, 2001, "target_cnt", key)
		user := receipt["user"].(Object)
		items := receipt["item"].([]any)
		ref := expected.Ref
		if field, ok := fields[ref]; ok {
			balance := user[field].(Object)
			wallet[ref] += expected.Qty
			if len(items) != 0 || balance["cur"] != float64(wallet[ref]) || balance["prev"] != float64(wallet[ref]-expected.Qty) {
				t.Fatal("wrong balance", day, balance)
			}
			if (field == "ap" || field == "bp") && balance[field+"_charge_time"] != float64(0) {
				t.Fatal("unexpected energy timer", day, balance)
			}
		} else {
			if len(items) != 1 {
				t.Fatal("missing item", day, items)
			}
			got := items[0].(Object)
			stock[ref] += expected.Qty
			if got["ref_id"] != ref || got["added"] != float64(expected.Qty) || got["qty"] != float64(stock[ref]) || got["inst_id"].(float64) <= 0 {
				t.Fatal("wrong ticket or material", day, got)
			}
			if prior, ok := instances[ref]; ok && prior != got["inst_id"] {
				t.Fatal("duplicate stack", day)
			}
			instances[ref] = got["inst_id"]
		}
		now = now.Add(24 * time.Hour)
	}
	user := call(t, s, "/lobby/Enter", uid, 1).(Object)["user"].(Object)
	if user["gold"] != float64(50000) || user["free_iap_qty"] != float64(220) || user["ap"] != float64(650) || user["bp"] != float64(16) || user["vip_exp"] != float64(560) {
		t.Fatal("incorrect cycle totals", user)
	}
	for _, raw := range call(t, s, "/lobby/GetItemInven", uid, 1).(Object)["item"].([]any) {
		item := raw.(Object)
		ref := item["ref_id"].(string)
		if item["qty"] != float64(stock[ref]) || item["inst_id"] != instances[ref] {
			t.Fatal("wrong inventory", item)
		}
		delete(stock, ref)
	}
	if len(stock) != 0 {
		t.Fatal("lost rewards", stock)
	}
	next := call(t, s, claim, uid, 1, "target_cnt", "1").(Object)
	if next["inst"].(Object)["cycle"] != float64(2) || next["reward"].(Object)["user"].(Object)["gold"].(Object)["cur"] != float64(60000) {
		t.Fatal("day 29 did not restart with rupees")
	}
}
