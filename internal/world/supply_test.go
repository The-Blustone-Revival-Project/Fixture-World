// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestSupply(t *testing.T) {
	db := filepath.Join(t.TempDir(), "calendar.db")
	s := server(t, db)
	refs := call(t, s, "/reference/V2_GetSupply", 14, 1).(Object)
	for field, n := range map[string]int{"attend_newbie": 7, "attend": 28, "login_bonus": 28, "attend_progress": 4, "activity": 2} {
		if len(refs[field].([]any)) != n {
			t.Fatal(field)
		}
	}
	now := int64(1800000000/daySeconds*daySeconds + 100)
	clock := func() time.Time { return time.Unix(now, 0) }
	s.Store.now = clock
	normal := "/supply/AttendReward"
	welcomePath := "/supply/LoginBonusNewbieReward"
	week := "/supply/AttendProgressReward"
	login := "/supply/LoginBonusReward"
	key := "offer_target_cnt"
	inst := "/lobby/V2_GetSupplyInst"
	call(t, s, welcomePath, 14, 2001, key, "0")
	call(t, s, week, 14, 2001, key, "7")
	for day := 1; day <= 7; day++ {
		value := strconv.Itoa(day)
		call(t, s, inst, 14, 1)
		call(t, s, welcomePath, 14, 2001, key, strconv.Itoa(day+1))
		call(t, s, welcomePath, 14, 1, key, value)
		call(t, s, normal, 14, 1, key, value)
		call(t, s, login, 14, 1, "target_cnt", value)
		if day == 1 {
			s.Store.Close()
			s = server(t, db)
			s.Store.now = clock
		}
		call(t, s, welcomePath, 14, 2001, key, value)
		call(t, s, normal, 14, 2001, key, value)
		call(t, s, login, 14, 2001, "target_cnt", value)
		a := call(t, s, inst, 14, 1).(Object)["attend"].(Object)
		if len(a["attend_newbie_log"].([]any)) != day || a["attend_newbie_inst"].(Object)["offer_target_cnt"].(Object)["cur"] != float64(day) {
			t.Fatal("wrong highlighted day", a)
		}
		now += daySeconds
	}
	call(t, s, week, 14, 2001, key, "7", "card_ref_id", "001")
	call(t, s, week, 14, 1, key, "7")
	call(t, s, week, 14, 2001, key, "7")
	cards := call(t, s, "/lobby/GetCardInven", 14, 1).([]any)
	if len(cards) != 3 || cards[2].(Object)["ref_id"] != "001" {
		t.Fatal("missing day seven hunter")
	}
	u := call(t, s, "/lobby/Enter", 14, 1).(Object)["user"].(Object)
	if u["vip_exp"] != float64(140) || u["gold"] != float64(22950) ||
		u["free_iap_qty"] != float64(70) || u["ap"] != float64(250) || u["bp"] != float64(16) {
		t.Fatal(u)
	}
	if len(call(t, s, inst, 15, 1).(Object)["attend"].(Object)["attend_newbie_log"].([]any)) != 0 {
		t.Fatal("leaked attendance")
	}
	// Visiting without collecting must not permit a double grant the following day.
	now += daySeconds
	call(t, s, welcomePath, 15, 1, key, "1")
	call(t, s, welcomePath, 15, 2001, key, "2")
	now -= daySeconds
	call(t, s, inst, 15, 2001)
}

func TestFuelAndParcel(t *testing.T) {
	s := server(t, ":memory:")
	now := int64(1800000000/daySeconds*daySeconds + 100)
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	fuel := "/supply/ActivityReward"
	call(t, s, fuel, 14, 2001, "id", fuelIDs[1])
	call(t, s, fuel, 14, 1, "id", fuelIDs[0])
	call(t, s, fuel, 14, 2001, "id", fuelIDs[0])
	next := call(t, s, "/supply/Refresh", 14, 1).(Object)["activity_refresh_utc"]
	if next != float64(now+21600) {
		t.Fatal(next)
	}
	now += 21600
	call(t, s, fuel, 14, 1, "id", fuelIDs[1])
	call(t, s, fuel, 14, 2001, "id", fuelIDs[1])
	special := "/supply/RefreshSpecialList"
	grant := "/supply/SpecialListReward"
	for _, id := range []int{14, 16} {
		ack(t, s, id, 5, 0, 2001)
		for i := 0; i <= 5; i++ {
			ack(t, s, id, 0, i, 1)
		}
		for kind := 5; kind <= 7; kind++ {
			ack(t, s, id, kind, 0, 1)
			ack(t, s, id, kind, 0, 1)
			ack(t, s, id, kind, 1, 2001)
		}
	}
	rows := call(t, s, special, 14, 1).(Object)["special"].([]any)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	ids := fmt.Sprintf("[%v]", rows[0].(Object)["id"])
	for _, bad := range []string{"", "null", "[]", "[3,3]", "[4]"} {
		call(t, s, grant, 14, 2001, "id_list", bad)
	}
	call(t, s, grant, 15, 2001, "id_list", ids)
	call(t, s, grant, 14, 1, "id_list", ids)
	call(t, s, grant, 14, 2001, "id_list", ids)
	if len(call(t, s, special, 14, 1).(Object)["special"].([]any)) != 0 {
		t.Fatal("claimed parcel still visible")
	}
	u := call(t, s, "/lobby/Enter", 14, 1).(Object)["user"].(Object)
	if u["gold"] != float64(10250) || u["ap"] != float64(90) {
		t.Fatal(u)
	}
	now += 7 * daySeconds
	call(t, s, grant, 16, 2001, "id_list", ids)
	call(t, s, fuel, 14, 1, "id", fuelIDs[0])
}
