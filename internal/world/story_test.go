// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestStories(t *testing.T) {
	db := filepath.Join(t.TempDir(), "stories.db")
	s := server(t, db)
	scripts := call(t, s, "/reference/GetDialog", 56, 1).([]any)
	refs := call(t, s, "/reference/GetScenario", 56, 1).(Object)["scenario"].([]any)
	if len(refs) != 2 || len(scripts) != 264 {
		t.Fatal("empty story collection")
	}
	for i, r := range refs {
		row := r.(Object)
		if row["dialog_id"] != scripts[i].(Object)["id"] || row["stage_id"] != "n_01_08" || row["res_id"] != scripts[i].(Object)["res_prefix"] {
			t.Fatal("unlinked story")
		}
	}
	const read = "/scenario/Read"
	const grant = "/scenario/ReqReward"
	call(t, s, read, 56, 2001, "scenario_id", "village_supply")
	opening(t, s, 56)
	for i := 1; i <= 8; i++ {
		winStage(t, s, 56, i)
	}
	state := call(t, s, "/scenario/GetList", 56, 1).(Object)
	if len(state["scenario"].([]any)) != 2 {
		t.Fatal("missing unlocked stories")
	}
	for i := 0; i < 2; i++ {
		if call(t, s, read, 56, 1, "scenario_id", "village_supply") != "village_supply" {
			t.Fatal("read receipt")
		}
	}
	call(t, s, grant, 56, 2001, "target_cnt", "2")
	call(t, s, read, 56, 1, "scenario_id", "village_mail")
	call(t, s, grant, 56, 2001, "target_cnt", "1")
	result := call(t, s, grant, 56, 1, "target_cnt", "2").(Object)["gold"].(Object)
	if result["cur"].(float64)-result["prev"].(float64) != 100 {
		t.Fatal("wrong currency")
	}
	s.Store.Close()
	s = server(t, db)
	call(t, s, grant, 56, 2001, "target_cnt", "2")
	if len(call(t, s, "/scenario/GetList", 56, 1).(Object)["reward"].([]any)) != 1 || len(call(t, s, "/scenario/GetList", 57, 1).(Object)["scenario"].([]any)) != 0 {
		t.Fatal("story persistence")
	}
}

func TestFateReferences(t *testing.T) {
	s := server(t, ":memory:")
	chain := call(t, s, "/reference/GetCardChain", 83, 1).([]any)[0].(Object)
	if chain["id"] != fateID || chain["target_rank"] != float64(1) || chain["effect"] != `{"atk":0,"def":0,"hp":1}` {
		t.Fatal("effect")
	}
	scripts := call(t, s, "/reference/GetDialog", 83, 1).([]any)
	script := scripts[len(archive)].(Object)
	if script["res_prefix"] != fateResource || script["id"] != fateDialog {
		t.Fatal("story")
	}
	var resource uint64
	const symbols = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-_"
	for _, ch := range fateResource {
		digit := strings.IndexRune(symbols, ch)
		if digit < 0 {
			t.Fatal(ch)
		}
		resource = 38*resource + uint64(digit)
	}
	if resource != 0x8d17dd0fd {
		t.Fatal("DIAL catalog mismatch")
	}
	members := map[string]bool{}
	personal := map[string]bool{}
	for _, r := range scripts[len(archive)+1:] {
		v := r.(Object)
		k := v["id"].(string)
		if k != v["res_prefix"] || len(k) != 7 || personal[k] || v["title"] == "" {
			t.Fatal("personal key", k)
		}
		personal[k] = true
	}
	if !personal["DI04601"] || !personal["DI04603"] || !personal["DI04605"] || personal["DI00901"] {
		t.Fatal("personal rank links")
	}
	for _, id := range chain["related_list"].([]any) {
		members[id.(string)] = true
	}
	for _, v := range call(t, s, "/reference/GetCard", 83, 1).([]any) {
		row := v.(Object)
		for _, d := range row["dialog"].([]any) {
			link := d.(Object)
			if link["chain_id"] == "" {
				k := link["dialog_id"].(string)
				if !personal[k] || k[2:5] != row["id"] || float64(k[6]-'0') != link["target_rank"] {
					t.Fatal("personal link", k)
				}
				delete(personal, k)
				continue
			}
			if !members[row["id"].(string)] || link["chain_id"] != chain["id"] || link["target_rank"] != chain["target_rank"] || link["dialog_id"] != script["id"] {
				t.Fatal("unlinked story")
			}
			delete(members, row["id"].(string))
		}
	}
	if len(members) != 0 || len(personal) != 0 {
		t.Fatal("missing link")
	}
	call(t, s, "/scenario/Read", 83, 2001, "scenario_id", fateDialog)
}
