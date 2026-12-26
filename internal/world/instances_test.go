// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestFreshInstances(t *testing.T) {
	s := server(t, ":memory:")
	for path, expected := range map[string]Object{
		"/lobby/GetGachaMileage":  {"point": float64(0), "list": Object{"50": float64(0), "100": float64(0)}},
		"/lobby/GetWeather":       {"weather": float64(0)},
		"/lobby/GetGemGachaInfo":  {"daily_free": float64(1)},
		"/lobby/GetItemInven":     {"item": []any{}},
		"/lobby/GetGuildInfo":     {"my_guild": Object{"guild_id": float64(0), "status": float64(0), "role": float64(0), "contribution": float64(0), "newbie": float64(0)}},
		"/lobby/GetAbyss":         {"list": []any{}},
		"/lobby/V2_GetSupplyInst": {"activity_refresh_utc": float64((1800000000/86400 + 1) * 86400)},
		"/scenario/GetList":       {"reward": []any{}, "scenario": []any{}},
		"/episode/GetLog":         {"read_log": []any{}, "reward_log": []any{}},
	} {
		data := call(t, s, path, 72, 1).(Object)
		for k, v := range expected {
			if !reflect.DeepEqual(data[k], v) {
				t.Fatal(path, k)
			}
		}
		call(t, s, path, 72, 3, "otp", "stale")
	}
	if len(call(t, s, "/lobby/GetGemInven", 72, 1).([]any)) != 0 {
		t.Fatal("fresh gems")
	}
	defs := call(t, s, "/reference/GetShop", 72, 1).(Object)["list"].([]any)
	stores := call(t, s, "/lobby/GetShopInst", 72, 1).(Object)["list"].([]any)
	if len(stores) == 0 || len(stores) != len(defs) {
		t.Fatal("missing market")
	}
	for i, row := range stores {
		if row.(Object)["shop_id"] != defs[i].(Object)["id"] {
			t.Fatal("wrong market")
		}
	}
	quest := call(t, s, "/dailyquest/GetInstList", 72, 1).([]any)[0].(Object)
	ref := call(t, s, "/dailyquest/GetRefList", 72, 1).([]any)[0].(Object)
	if ref["type"] != float64(2) || quest["daily_quest_id"] != ref["id"] || quest["cur_val"] != float64(0) {
		t.Fatal("quest mismatch")
	}
	for i := 0; i < 2; i++ {
		call(t, s, "/episode/Read", 72, 1, "id", "r_E01_S01")
	}
	call(t, s, "/episode/Read", 72, 2001, "id", "nonexistent")
	if len(call(t, s, "/episode/GetLog", 72, 1).(Object)["read_log"].([]any)) != 1 || len(call(t, s, "/episode/GetLog", 73, 1).(Object)["read_log"].([]any)) != 0 {
		t.Fatal("episode log")
	}
}

func TestBookRoleCoverage(t *testing.T) {
	s := server(t, ":memory:")
	limits := [5]int{}
	for _, row := range call(t, s, "/reference/GetCard", 72, 1).([]any) {
		limits[0]++
		limits[int(row.(Object)["base"].(Object)["role"].(float64))]++
	}
	next := [5]int{}
	for _, row := range call(t, s, "/reference/GetCardBook", 72, 1).([]any) {
		r := row.(Object)
		role := int(r["card_role"].(float64))
		if role < 0 || role > 4 || r["target_cnt"] != float64(next[role]) {
			t.Fatal("missing or unordered threshold", role, r)
		}
		var stats map[string]int
		if json.Unmarshal([]byte(r["effect"].(string)), &stats) != nil || len(stats) != 5 {
			t.Fatal("invalid role effect")
		}
		for _, k := range []string{"atk", "def", "hp", "crt_chance", "crt_dmg"} {
			if v, ok := stats[k]; !ok || v != 0 {
				t.Fatal("unexpected bonus", k)
			}
		}
		next[role]++
	}
	for role, maxCount := range limits {
		if maxCount < 2 || next[role] != maxCount+1 {
			t.Fatal("short role table", role, next[role], maxCount)
		}
	}
}
