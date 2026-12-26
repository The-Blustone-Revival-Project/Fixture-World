// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestMirageFloor(t *testing.T) {
	db := filepath.Join(t.TempDir(), "ruins.db")
	s := server(t, db)
	const uid = 66
	const info = "/mirage/GetInfo"
	opening(t, s, uid)
	ack(t, s, uid, 25, 0, 2001)
	call(t, s, info, uid, 2001, "reset", "1")
	for i := 1; i <= 25; i++ {
		winStage(t, s, uid, i)
	}
	ack(t, s, uid, 25, 0, 1)
	call(t, s, "/mission/ReqAchieveReward", uid, 1, "area_id", "Z001", "target_achieve_cnt", "30")
	peek := call(t, s, info, uid, 1, "inst_base", "1").(Object)
	if len(peek) != 1 || peek["inst_base"].(Object)["floor"] != float64(0) {
		t.Fatal("login started run")
	}
	get := func() Object { return call(t, s, info, uid, 1, "reset", "0").(Object) }
	fresh := get()
	if len(fresh["entry"].([]any)) != 2 || len(fresh["ref_stair"].(Object)["list"].([]any)) != 3 {
		t.Fatal("incomplete floor")
	}
	register := func(ids string, code int) {
		t.Helper()
		call(t, s, "/mirage/RegisterDeck", uid, code, "inst_list", ids)
	}
	register("[1,1]", 2001)
	register("[3]", 2001)
	register("[1,0,2]", 1)
	call(t, s, info, uid, 2001, "reset", "1")
	stair := 1
	end := func(hp, other, enemy, code int) Object {
		t.Helper()
		actors := fmt.Sprintf(`[{"inst_id":2,"hp_percent":%d},{"inst_id":1,"hp_percent":%d}]`, other, hp)
		return call(t, s, "/mirage/End", uid, code, "floor", "1", "stair", fmt.Sprint(stair), "remain_deck_hp", actors, "remain_enemy_hp", fmt.Sprintf("[%d,0,0,0,0]", enemy)).(Object)
	}
	claim := func(code int) Object {
		t.Helper()
		return call(t, s, "/mirage/Reward", uid, code, "floor", "1", "stair", fmt.Sprint(stair)).(Object)
	}
	revive := func(id string, code int) Object {
		return call(t, s, "/mirage/Revive", uid, code, "target_inst_id", id).(Object)
	}
	claim(2001)
	end(10001, 1, 0, 2001)
	end(5, 2, 500, 2001)
	end(0, 0, 0, 2001)
	revive("1", 2001)
	loss := end(0, 0, 4880, 1)
	if !reflect.DeepEqual(loss, end(0, 0, 4880, 1)) {
		t.Fatal("loss replay")
	}
	if err := s.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s = server(t, db)
	carry := get()
	if carry["inst_enemy"].([]any)[0].(Object)["hp_percent"] != float64(4880) || carry["entry"].([]any)[0].(Object)["mirage_remain_hp"] != float64(0) {
		t.Fatal("lost health")
	}
	register("[1,2]", 2001)
	for i, id := range []string{"1", "1", "2"} {
		row := revive(id, 1)
		if row["user"].(Object)["iap"].(Object)["free_iap_qty"] != []float64{25, 25, 15}[i] {
			t.Fatal(row)
		}
	}
	register("[1,2]", 1)
	end(0, 0, 5000, 2001)
	for ; stair <= 3; stair++ {
		result := end(300, 500, 0, 1)
		if result["state"] != float64(2) || !reflect.DeepEqual(result, end(300, 500, 0, 1)) {
			t.Fatal("win replay")
		}
		register("[2]", 2001)
		out := claim(1)
		delta := out["user"].(Object)["gold"].(Object)
		if delta["cur"].(float64)-delta["prev"].(float64) != float64(stair*100) {
			t.Fatal(out)
		}
		if stair == 3 && (out["state"] != float64(0) || out["item"].([]any)[0].(Object)["added"] != float64(500)) {
			t.Fatal(out)
		}
		claim(2001)
	}
	if len(get()["entry"].([]any)) != 0 {
		t.Fatal("enrollments not released")
	}
	offered := call(t, s, "/mirage/GetNextFloor", uid, 1).(Object)["next_floor"].(float64)
	if offered <= 1 || offered > 250 {
		t.Fatal("next floor")
	}
	call(t, s, info, uid, 2001, "reset", "1")
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	next := call(t, s, info, uid, 1, "reset", "1", "stay", "0").(Object)
	if next["inst_base"].(Object)["floor"] != offered {
		t.Fatal("wrong floor")
	}
	if call(t, s, info, uid+1, 1).(Object)["inst_base"].(Object)["floor"] != float64(0) {
		t.Fatal("isolation")
	}
}
