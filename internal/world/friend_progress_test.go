// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"path/filepath"
	"testing"
)

func TestFriendProgress(t *testing.T) {
	s := server(t, filepath.Join(t.TempDir(), "friends.db"))
	const id = 2
	const ranks = "/arena/GetFriendRankList"
	const floors = "/mirage/GetFriendInfo"
	const records = "/world/GetFriendMissionRecord"
	const practice = "/world/GetFriendlyBattleInfo"
	var accepted []uint32
	original := s.Validate
	s.Validate = func(ctx context.Context, pvid uint32, otp string) (Identity, error) {
		identity, err := original(ctx, pvid, otp)
		if ctx.Value(privateContacts{}) == true {
			identity.Friends = accepted
		}
		return identity, err
	}
	call(t, s, ranks, id, 2001)
	opening(t, s, id)
	call(t, s, "/arena/Enter", id, 1)
	call(t, s, practice, id, 10177, "target_pvid", "3")
	call(t, s, practice, id, 2001, "target_pvid", "2")
	list := func() []any { return call(t, s, ranks, id, 1, "accepted_ids", "[3,4]").(Object)["list"].([]any) }
	if len(list()) != 1 {
		t.Fatal("invented friend")
	}
	accepted = []uint32{3, 3, 89}
	missions := call(t, s, records, id, 1).([]any)
	if len(missions) != 1 || missions[0].(Object)["stage"] != stageID(25) || missions[0].(Object)["pvid"] != float64(3) {
		t.Fatal("invalid mission record")
	}
	rival := call(t, s, practice, id, 1, "target_pvid", "3").(Object)["rival"].(Object)
	if rival["nickname"] != "[NPC]Birch" || rival["deck"].(Object)["inst_1"].(Object)["inst_id"] != float64(9000000002) {
		t.Fatal("private defense")
	}
	call(t, s, practice, id, 2001, "target_pvid", "89")
	spar := func(code int) any {
		return call(t, s, "/arena/BattleStart", id, code, "target_pvid", "3", "is_friendship", "1", "is_revenge", "0", "bid", "0")
	}
	for i := 0; i < 2; i++ {
		reply := spar(1).(Object)
		if reply["user"].(Object)["bp"] != float64(10) || reply["arena"].(Object)["combat_info"].(Object)["nickname"] != "[NPC]Birch" {
			t.Fatal("friendly match charged or wrong target")
		}
	}
	call(t, s, "/arena/BattleComplete", id, 2001, "target_pvid", "3", "is_revenge", "0", "play_info", `{"is_win":1,"clear_time":5,"dead_cnt":0,"player_total_hp":5,"player_total_hp_max":5,"enemy_total_hp":0,"enemy_total_hp_max":15,"atk_max":5,"atk_total":15,"atk_cnt":3}`)
	if rows := list(); len(rows) != 2 || rows[0].(Object)["pvid"] != float64(3) || rows[0].(Object)["rank"] != float64(2) {
		t.Fatal(rows)
	}
	call(t, s, floors, id, 2001)
	for i := 1; i <= 25; i++ {
		winStage(t, s, id, i)
	}
	floor := func() []any { return call(t, s, floors, id, 1).([]any) }
	if len(floor()) != 1 || floor()[0].(Object)["nick_list"].([]any)[0] != "[NPC]Birch" {
		t.Fatal("wrong floor")
	}
	helper := func(leader string, code int) Object {
		return call(t, s, "/abyss/Start", id, code, "abyss_id", "Z901", "stage_id", "a_02_01", "friend_pvid", "3", "friend_leader_id", leader, "vfid", "").(Object)
	}
	helper("9000000001", 2001)
	if helper("9000000002", 1)["friend_leader"].(Object)["ref_id"] != "004" {
		t.Fatal("mismatched leader")
	}
	helper("9000000002", 1)
	call(t, s, practice, id, 2001, "target_pvid", "3")
	call(t, s, "/abyss/Complete", id, 1, "abyss_id", "Z901", "stage_id", "a_02_01", "log_id", "1", "play_info", `{"clear":1,"item_use":[]}`)
	helper("9000000002", 2001)
	used := func() []any { return call(t, s, "/abyss/GetHelperList", id, 1).(Object)["friend"].([]any) }
	if len(used()) != 1 || used()[0] != float64(3) {
		t.Fatal("friend use not recorded")
	}
	search := func(friend, leader string, code int) {
		call(t, s, "/explore/Begin", id, code, "owner", "0", "type", "1", "ref_id", "017", "inst_id", "0", "friend_pvid", friend, "friend_leader_id", leader, "vfid", "", "wave_info", "1")
	}
	search("3", "9000000002", 2001)
	accepted = []uint32{4}
	if len(used()) != 0 {
		t.Fatal("former friend leaked")
	}
	search("4", "9000000001", 1)
	call(t, s, "/explore/End", id, 1, "log_id", "1", "cleared_wave", "2", "play_info", `{"clear":1,"item_use":[]}`)
	if len(used()) != 1 || used()[0] != float64(4) {
		t.Fatal("search helper not recorded")
	}
	if len(floor()) != 1 || floor()[0].(Object)["nick_list"].([]any)[0] != "[NPC]Aurora" {
		t.Fatal("collision")
	}
	accepted = nil
	spar(10177)
	call(t, s, practice, id, 10177, "target_pvid", "3")
	if len(call(t, s, records, id, 1).([]any)) != 0 {
		t.Fatal("stale missions")
	}
	if len(floor()) != 0 || len(list()) != 1 {
		t.Fatal("stale contact")
	}
}
