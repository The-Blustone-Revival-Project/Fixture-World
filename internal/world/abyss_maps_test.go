// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"
)

const abyssSunday int64 = 1800000000 + 2*daySeconds

// Expectations are independent of the exporter. The first day is Sunday.
var wantAbyss = []struct {
	name, days, art string
	preview         [3]string
}{
	{"Cryogenic", "[0,1,4]", "UI_SP_ST01", [3]string{"local_skill_shell_low", "local_skill_shell_high", "local_metron_crystal"}},
	{"Electric", "[0,2,5]", "UI_SP_ST03", [3]string{"local_skill_metal_low", "local_skill_metal_high", "local_metron_crystal"}},
	{"Volcanic", "[0,3,6]", "UI_SP_ST02", [3]string{"local_skill_flamestone_low", "local_skill_flamestone_high", "local_metron_crystal"}},
	{"Golden", "[0,1,3,5]", "UI_SP_ST04", [3]string{"local_skill_herb_low", "local_skill_herb_high", "RP1"}},
	{"Metron", "[0,2,4,6]", "UI_SP_ST01", [3]string{"local_metron_fragment", "local_metron_fragment", "local_metron_fragment"}},
}

func TestAbyssLayout(t *testing.T) {
	s := server(t, ":memory:")
	const id = 81
	selector := call(t, s, "/reference/GetAbyss", id, 1).(Object)["list"].([]any)
	areas := call(t, s, "/reference/GetArea", id, 1).(Object)
	rows := areas["area"].([]any)
	links := areas["stage"].([]any)
	if len(selector) != 5 || len(rows) != 1+areaCount+5 || len(links) != stageCount+40 {
		t.Fatal("missing area or stage")
	}
	for i, want := range wantAbyss {
		key := fmt.Sprintf("Z90%d", i)
		a, row := rows[areaCount+1+i].(Object), selector[i].(Object)
		if a["id"] != key || a["type"] != float64(3) || a["serial"] != float64(i) || a["resource_id"] != fmt.Sprintf("ST90%dBG", i) || a["title"] != want.name+" Abyss" ||
			row["area_id"] != key || row["id"] != key || row["res_id"] != want.art || row["valid_day"] != want.days {
			t.Fatalf("wrong selector or map %s", key)
		}
		for k, ref := range want.preview {
			if row["reward_id_"+strconv.Itoa(k+1)] != ref {
				t.Fatalf("wrong preview %s/%d", key, k)
			}
		}
		loc := links[stageCount+i*8 : stageCount+(i+1)*8]
		if !reflect.DeepEqual(a["stage"], loc) {
			t.Fatalf("nested links disagree for %s", key)
		}
		for k, r := range loc {
			stage := fmt.Sprintf("a_%02d_%02d", i+1, k+1)
			if r.(Object)["stage_id"] != stage || r.(Object)["area_id"] != key || r.(Object)["serial"] != float64(k+1) {
				t.Fatal(r)
			}
			waves := call(t, s, "/reference/GetTargetStageMonster", id, 1, "stage_id", stage).(Object)[stage].(Object)["wave_list"].([]any)
			if len(waves) == 0 {
				t.Fatalf("no enemies for %s", stage)
			}
		}
	}
}

// Every scenario goes through registration of the tutorial and the first
// 17 wins, including the ordinary inventory those wins leave behind.
func openAbyss(t *testing.T, s *Server, id int) {
	t.Helper()
	opening(t, s, id)
	for i := 1; i <= 17; i++ {
		winStage(t, s, id, i)
	}
}

func TestAbyssWeek(t *testing.T) {
	s := server(t, ":memory:")
	const id = 79
	now := abyssSunday
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	openAbyss(t, s, id)
	for day, open := range []string{"01234", "03", "14", "23", "04", "13", "24"} {
		now = abyssSunday + int64(day)*daySeconds
		today := call(t, s, "/lobby/GetAbyss", id, 1).(Object)
		if today["target_day"] != float64(day) || len(today["list"].([]any)) != len(open) {
			t.Fatal(day, today)
		}
		for k, idx := range open {
			row := today["list"].([]any)[k].(Object)
			if row["abyss_id"] != "Z90"+string(idx) || row["remain_try_cnt"] != float64(3) || row["reset_cnt_gold"] != float64(0) {
				t.Fatal(day, row)
			}
		}
		for i, key := range abyssIDs {
			if slices.Contains([]byte(open), byte('0'+i)) {
				continue
			}
			call(t, s, "/abyss/Start", id, 2001, "abyss_id", key, "stage_id", abyssStageID(i, 0))
			call(t, s, "/abyss/Reset", id, 2001, "abyss_id", key, "price_type", "2")
		}
	}
}

func TestAbyssPayouts(t *testing.T) {
	// Revisit on successive Sundays so the same player can finish all maps.
	// Every stage settles twice, but only the first call can change a balance.
	db := filepath.Join(t.TempDir(), "maps.db")
	const id = 78
	now := abyssSunday
	s := server(t, db)
	clock := func() time.Time { return time.Unix(now, 0) }
	s.Store.now = clock
	openAbyss(t, s, id)
	inventory := func() map[string]int {
		out := map[string]int{}
		for _, raw := range call(t, s, "/lobby/GetItemInven", id, 1).(Object)["item"].([]any) {
			item := raw.(Object)
			out[item["ref_id"].(string)] += int(item["qty"].(float64))
		}
		return out
	}
	for slot := range 8 {
		if slot == 3 || slot == 6 {
			now += 7 * daySeconds
			s.Store.Close()
			s = server(t, db)
			s.Store.now = clock
		}
		for i, want := range wantAbyss {
			area, stage := abyssIDs[i], abyssStageID(i, slot)
			expected := inventory()
			for _, item := range slices.Compact(slices.Clone(want.preview[:])) {
				if item != "RP1" {
					expected[item] += 2
				}
			}
			start := func(code int) Object {
				return call(t, s, "/abyss/Start", id, code, "abyss_id", area, "stage_id", stage, "friend_pvid", "0", "friend_leader_id", "0", "vfid", "").(Object)
			}
			b := start(1)["abyss"].(Object)
			log := strconv.Itoa(int(b["log_id"].(float64)))
			if b["remain_try_cnt"] != float64(2-slot%3) || b["abyss_id"] != area {
				t.Fatal(stage, b)
			}
			complete := func() Object {
				return call(t, s, "/abyss/Complete", id, 1, "abyss_id", area, "stage_id", stage, "log_id", log, "play_info", `{"clear":1,"item_use":[]}`).(Object)
			}
			r := complete()
			if !reflect.DeepEqual(r, complete()) || !reflect.DeepEqual(expected, inventory()) {
				t.Fatalf("incorrect payout or replay for %s", stage)
			}
			gold := r["user"].(Object)["gold"].(Object)
			amount := 0
			if want.preview[2] == "RP1" {
				amount = 100 * (slot + 1)
			}
			if gold["cur"].(float64)-gold["prev"].(float64) != float64(amount) {
				t.Fatal(stage, gold)
			}
			if slot < 3 {
				for _, first := range []bool{true, false} {
					rr := call(t, s, "/mission/ReqAchieveReward", id, 1, "area_id", area, "target_achieve_cnt", strconv.Itoa(3*(slot+1))).(Object)
					if rr["claimed"] != first {
						t.Fatalf("incorrect chest for %s", stage)
					}
				}
			}
		}
	}
	lobby := call(t, s, "/lobby/Enter", id, 1).(Object)
	if len(lobby["stage"].([]any)) != 17+40 || lobby["stage_id"] != "n_02_08" || len(lobby["area_achieve"].([]any)) != 15 {
		t.Fatal("lost stage history or chest claims")
	}
	for _, id := range abyssIDs {
		if lobby["area_progress"].(Object)[id].(Object)["achieve_cnt"] != float64(24) {
			t.Fatal("lost stars", id)
		}
	}
}

func TestAbyssCrossMapAndMidnight(t *testing.T) {
	s := server(t, ":memory:")
	const id = 80
	now := abyssSunday
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	openAbyss(t, s, id)
	start := func(area, stage string, code int) {
		call(t, s, "/abyss/Start", id, code, "abyss_id", area, "stage_id", stage, "friend_leader_id", "0", "friend_pvid", "0", "vfid", "")
	}
	start("Z900", "a_02_01", 2001)
	start("Z901", "a_02_01", 1)
	start("Z900", "a_01_01", 2001)
	now += daySeconds // Monday closes Electric.
	start("Z901", "a_02_01", 1)
	finish := func(area, stage string, code int) Object {
		return call(t, s, "/abyss/Complete", id, code, "abyss_id", area, "stage_id", stage, "log_id", "1", "play_info", `{"clear":0}`).(Object)
	}
	finish("Z900", "a_02_01", 2001)
	finish("Z900", "a_01_01", 2001)
	result := finish("Z901", "a_02_01", 1)
	if len(result["item"].([]any)) != 0 || !reflect.DeepEqual(result, finish("Z901", "a_02_01", 1)) {
		t.Fatal("loss awarded items or lost receipt")
	}
	start("Z901", "a_02_01", 2001)
	now += daySeconds
	start("Z901", "a_02_02", 2001)
	start("Z901", "a_02_01", 1)
}

func TestAbyssOldSave(t *testing.T) {
	var x Excavation
	if err := json.Unmarshal([]byte(`{"Cleared":[true,true,false],"Chests":[1,0,0],"Day":20340,"Remaining":1,"Reset":1,"Log":7,"Last":{"Clear":1,"Stage":"a_01_03"}}`), &x); err != nil {
		t.Fatal(err)
	}
	if x.progress(0).stars() != 9 || x.Chests[0] != 1 || x.Remaining != 1 || x.Reset != 1 || x.Log != 7 || x.progress(1).stars() != 0 {
		t.Fatal("legacy progress not preserved")
	}
}

func TestAbyssRejectsMismatchedReferences(t *testing.T) {
	s := server(t, ":memory:")
	// A bad layout number can exit the native app before its next request.
	// Refuse the entire table before clients have a chance to download it.
	const path = "/reference/GetArea"
	raw := s.refs[path]
	var catalog Object
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	catalog["area"].([]any)[areaCount+abyssCount].(Object)["serial"] = 5
	data, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	s.refs[path] = data
	if s.loadAbysses() == nil {
		t.Fatal("accepted out-of-range Metron panel")
	}
	s.refs[path] = raw
	for i, st := range s.stages {
		if st.ID == "a_01_01" {
			s.stages[i].Items = []string{"local_skill_metal_low"}
			if s.loadAbysses() == nil {
				t.Fatal("accepted metal in Cryogenic")
			}
			return
		}
	}
	t.Fatal("no Cryogenic stage")
}
