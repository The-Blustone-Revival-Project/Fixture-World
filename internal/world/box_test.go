// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestSpecialBox(t *testing.T) {
	const list = "/random_box/RewardList"
	const draw = "/random_box/Reward"
	db := filepath.Join(t.TempDir(), "box.db")
	s := server(t, db)
	const uid = 18
	specials := func() []any { return call(t, s, "/supply/RefreshSpecialList", uid, 1).(Object)["special"].([]any) }
	inventory := func() Object { return call(t, s, "/lobby/Enter", uid, 1).(Object)["user"].(Object) }
	call(t, s, list, uid, 2001, "pool_id", "bad")
	call(t, s, draw, uid, 2001, "special_inst_id", "0")
	trainedParty(t, s, uid)
	ack(t, s, uid, 5, 0, 1)
	for n := 6; n < 30; n++ {
		winStage(t, s, uid, n)
	}
	if len(specials()) != 1 {
		t.Fatal("early box")
	}
	winStage(t, s, uid, 30)
	rows := specials()
	if len(rows) != 2 {
		t.Fatal("lost parcel")
	}
	box := rows[1].(Object)
	var reward []Object
	if json.Unmarshal([]byte(box["item_list"].(string)), &reward) != nil || len(reward) != 1 {
		t.Fatal("box item")
	}
	var effect map[string]string
	for _, v := range call(t, s, "/reference/GetItem", uid, 1).(Object)["item"].([]any) {
		item := v.(Object)
		if item["id"] == reward[0]["id"] && item["use_type"] == 30.0 {
			if json.Unmarshal([]byte(item["effect"].(string)), &effect) != nil {
				t.Fatal("bad pool")
			}
		}
	}
	preview := call(t, s, list, uid, 1, "pool_id", effect["pool_id"]).(Object)["reward_list"].([]any)
	if len(preview) != 3 {
		t.Fatal("preview")
	}
	key := strconv.Itoa(int(box["id"].(float64)))
	call(t, s, draw, 19, 2001, "special_inst_id", key)
	call(t, s, "/supply/SpecialListReward", uid, 2001, "id_list", "["+key+"]")
	call(t, s, "/supply/SpecialListReward", uid, 1, "id_list", "["+strconv.Itoa(int(rows[0].(Object)["id"].(float64)))+"]")
	if len(specials()) != 1 {
		t.Fatal("box consumed as parcel")
	}
	before := inventory()
	got := call(t, s, draw, uid, 1, "special_inst_id", key).(Object)["reward_list"].([]any)
	if len(got) != 1 {
		t.Fatal(got)
	}
	u := got[0].(Object)["user"].(Object)
	after := inventory()
	matched := 0
	for _, v := range preview {
		row := v.(Object)
		if row["ap"] == after["ap"].(float64)-before["ap"].(float64) && row["gold"] == after["gold"].(float64)-before["gold"].(float64) && row["free_iap"] == after["free_iap_qty"].(float64)-before["free_iap_qty"].(float64) {
			matched++
		}
	}
	if matched != 1 || u["gold"].(Object)["cur"] != after["gold"] || u["ap"].(Object)["cur"] != after["ap"] || u["free_iap_qty"] != after["free_iap_qty"] {
		t.Fatal("unpublished reward")
	}
	s.Store.Close()
	s = server(t, db)
	call(t, s, draw, uid, 2001, "special_inst_id", key)
	if len(specials()) != 0 || !reflect.DeepEqual(after, inventory()) {
		t.Fatal("box replay")
	}
	p := fresh(uid, 100)
	p.Supply.BoxID, p.Supply.BoxExpires = 10, 300
	if len(p.Supply.specials(300)) != 0 || p.openBox(draw, map[string][]string{"special_inst_id": {"10"}}, 300).Code != 2001 {
		t.Fatal("expired box")
	}
}
