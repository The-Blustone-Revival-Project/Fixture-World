// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strconv"
	"testing"
)

func TestAirportEntryVariants(t *testing.T) {
	var s Server
	for _, first := range []int{0, 1} {
		p := fresh(1, 100)
		clear := func(step, want int) {
			t.Helper()
			got := s.acknowledge(p, url.Values{"type": {"1"}, "step": {strconv.Itoa(step)}}, 100)
			if got.Code != want {
				t.Fatalf("first %d step %d: %v", first, step, got)
			}
		}
		clear(first, 2001)
		p.Tutorial = []Tutorial{{0, 5, 1}}
		clear(2, 2001)
		clear(3, 2001)
		for step := first; step <= 3; step++ {
			clear(step, 1)
			clear(step, 1)
			if step == 1 {
				clear(0, 1)
				clear(3, 2001)
			}
		}
		clear(4, 2001)
		if !reflect.DeepEqual(p.Tutorial, []Tutorial{{0, 5, 1}, {1, 0, 1}, {1, 1, 1}, {1, 2, 1}, {1, 3, 1}}) {
			t.Fatal(p.Tutorial)
		}
	}
}

func TestStagePreviewAndReplay(t *testing.T) {
	st := Stage{ID: "n_01_01", Cost: 6, Gold: 56, Team: 100, Hunter: 100}
	p := fresh(1, 100)
	p.Tutorial = []Tutorial{{0, 5, 1}}
	// Simulate a battle saved before the upgrade. The current reference
	// may have changed, but the existing reservation still owns its terms.
	p.Battle = &Battle{ID: 1, Stage: st, Deck: p.Deck, Started: 99}
	p.AP -= st.Cost
	changed := st
	changed.Cost, changed.Gold = 12, 111
	result := p.start([]Stage{changed}, url.Values{"stage_id": {st.ID}}, 100)
	data := result.Data.(Object)
	if result.Code != 1 || data["idempotent"] != true || p.AP != 44 || data["battle"].(Object)["ap_spent"] != 6 || !reflect.DeepEqual(data["mission"], Object{"item": "[]", "gold": 56, "group_exp": 100, "character_exp": 100}) {
		t.Fatal(result)
	}
}

func TestMissionPreviewEveryStage(t *testing.T) {
	s := server(t, ":memory:")
	p := fresh(1, 100)
	p.Tutorial = []Tutorial{{0, 5, 1}}
	for i, st := range s.stages[:stageCount] {
		p.AP = 1000
		form := url.Values{"stage_id": {st.ID}, "play_info": {`{"clear":1}`}}
		before, _ := json.Marshal(p.Items)
		r := p.start(s.stages[:stageCount], form, 100)
		if r.Code != 1 {
			t.Fatal(st.ID, r)
		}
		data := r.Data.(Object)
		m := data["mission"].(Object)
		var drops []string
		if json.Unmarshal([]byte(m["item"].(string)), &drops) != nil || drops == nil || m["gold"] != st.Gold || m["character_exp"] != st.Hunter || m["group_exp"] != st.Team || data["user"].(Object)["bp"] != p.BP || data["achievement"] == nil {
			t.Fatal(st.ID, m)
		}
		replay := p.start(s.stages[:stageCount], form, 102)
		after, _ := json.Marshal(p.Items)
		if !reflect.DeepEqual(m, replay.Data.(Object)["mission"]) || p.AP != 1000-st.Cost || string(before) != string(after) {
			t.Fatal("reservation drift", st.ID)
		}
		win := p.complete(form)
		var receipt struct {
			Items []struct {
				Ref   string `json:"ref_id"`
				Added int    `json:"added"`
			} `json:"item"`
		}
		if win.Code != 1 || json.Unmarshal(win.Data.(json.RawMessage), &receipt) != nil {
			t.Fatal("receipt mismatch", st.ID)
		}
		earned := []string{}
		for _, item := range receipt.Items {
			if item.Ref == "" || item.Added < 1 {
				t.Fatal(st.ID, item)
			}
			for range item.Added {
				earned = append(earned, item.Ref)
			}
		}
		if !reflect.DeepEqual(earned, drops) {
			t.Fatal(st.ID, earned, drops)
		}
		if (i == 0 && len(drops) != 0) || (i == 9 && len(drops) != 2) {
			t.Fatal(st.ID, drops)
		}
	}
}
