// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"net/url"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestHomeRefresh(t *testing.T) {
	db := filepath.Join(t.TempDir(), "refresh.db")
	s := server(t, db)
	const id = 604
	const base = 1800000000
	now := int64(base)
	clock := func() time.Time { return time.Unix(now, 0) }
	s.Store.now = clock
	fuel := func() Object { return call(t, s, "/scheduler/RefreshFuel", id, 1).(Object) }
	user := func() Object { return call(t, s, "/lobby/RefreshUserData", id, 1).(Object) }
	if fuel()["ap"] != float64(50) || fuel()["ap_charge_time"] != float64(0) {
		t.Fatal("fresh cap")
	}
	set := func(ap, bp int) {
		_, err := s.Store.apply(context.Background(), id, func(p *Player, _ int64) Reply { p.AP, p.BP, p.Free = ap, bp, 31; return ok(nil) })
		if err != nil {
			t.Fatal(err)
		}
	}
	set(40, 8)
	now += 359
	if vals := fuel(); vals["ap"] != float64(40) || vals["ap_charge_time"] != float64(base) {
		t.Fatal("early tick", vals)
	}
	now += 2
	if user()["inst"].(Object)["ap"] != float64(41) || user()["iap"].(Object)["free_iap"] != float64(31) {
		t.Fatal("wallet")
	}
	s.Store.Close()
	s = server(t, db)
	s.Store.now = clock
	now = base + 1800
	snapshot := fuel()
	if snapshot["ap"] != float64(45) || snapshot["bp"] != float64(9) || snapshot["bp_charge_time"] != float64(now) || !reflect.DeepEqual(snapshot, fuel()) {
		t.Fatal("restart or retry", snapshot)
	}
	now += 1801
	if vals := fuel(); vals["ap"] != float64(50) || vals["bp"] != float64(10) || vals["bp_charge_time"] != float64(0) {
		t.Fatal("caps")
	}
	set(82, 12)
	now += daySeconds
	if fuel()["ap"] != float64(82) || fuel()["bp"] != float64(12) {
		t.Fatal("lost overflow")
	}
	if call(t, s, "/scheduler/RefreshFuel", id+1, 1).(Object)["ap"] != float64(50) {
		t.Fatal("shared balances")
	}
	set(49, 9)
	if fuel()["ap_charge_time"] != float64(now) {
		t.Fatal("banked overflow")
	}
}

func TestHomeNotices(t *testing.T) {
	s := server(t, ":memory:")
	const id = 605
	const path = "/lobby/GetNotiInfo"
	call(t, s, path, id, 2001, "defense_endtime", "-1")
	for _, k := range []int{31, 32, 35, 48} {
		ack(t, s, id, k, 0, 2001)
	}
	trainedParty(t, s, id)
	for i := 6; i <= 34; i++ {
		winStage(t, s, id, i)
	}
	before := call(t, s, "/lobby/RefreshUserData", id, 1)
	for _, k := range []int{31, 32, 35, 48} {
		ack(t, s, id, k, 1, 2001)
		ack(t, s, id, k, 0, 1)
		ack(t, s, id, k, 0, 1)
	}
	if !reflect.DeepEqual(before, call(t, s, "/lobby/RefreshUserData", id, 1)) {
		t.Fatal("unexpected notice reward")
	}
	p := fresh(id, 1800000000)
	p.Supply.ParcelID, p.Supply.Expires = 3, 1800000010
	p.Search.Day, p.Search.Retry = 1800000000/daySeconds, "stage"
	p.Dispatch = &Dispatch{Ends: 1800000001}
	p.Club.Practice = []Object{{"defense": Object{"complete_datetime": int64(1800000000)}}}
	f := url.Values{}
	flags := p.villageNotices(f, 1800000000).Data.(Object)
	if flags["complete"] != 0 || flags["defense_records"] != 1 || flags["find"] != 1 || flags["supply_special"] != 1 {
		t.Fatal(flags)
	}
	f.Set("defense_endtime", "1800000000")
	flags = p.villageNotices(f, 1800000010).Data.(Object)
	if flags["complete"] != 1 || flags["defense_records"] != 0 || flags["supply_special"] != 0 {
		t.Fatal(flags)
	}
}
