// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestGuildAdministration(t *testing.T) {
	db := filepath.Join(t.TempDir(), "membership.db")
	s := server(t, db)
	const guest = 5 // collides with Cedar's normal slot
	opening(t, s, guest)
	op := func(name string, code int, pairs ...string) Object {
		return call(t, s, "/guild/"+name, guest, code, pairs...).(Object)
	}
	config := func(name, emblem string) []string {
		return []string{"name", name, "type", "2", "desc", "Practice together", "region", "CA", "fc_point_limit", "0", "emblem_id", emblem}
	}
	initial := config("Pines", "GD_IMG_1")
	op("Found", 2001, initial...)
	_, err := s.Store.apply(context.Background(), guest, func(p *Player, _ int64) Reply { p.Gold, p.Free = 60000, 75; return ok(nil) })
	if err != nil {
		t.Fatal(err)
	}
	op("Found", 2001, config("Snow Patrol", "GD_IMG_1")...)
	op("Found", 2001, config("Pines", "unknown")...)
	founded := op("Found", 1, initial...)
	if founded["my_guild"].(Object)["role"] != float64(1) || founded["user"].(Object)["gold"].(Object)["cur"] != float64(10000) {
		t.Fatal("founding cost")
	}
	op("Found", 2001, initial...)
	op("Leave", 2001)
	updated := config("Firs", "GD_IMG_2")
	for i := 0; i < 2; i++ {
		data := op("Update", 1, updated...)
		if data["user"].(Object)["iap"].(Object)["free_iap_qty"] != float64(0) {
			t.Fatal("rename and emblem")
		}
	}
	op("Update", 2001, initial...)
	if len(call(t, s, "/guild/Search", 6, 1, "keyword", "Firs").(Object)["guilds"].([]any)) != 0 {
		t.Fatal("guild exposed")
	}
	call(t, s, "/guild/Update", 6, 2001, initial...)
	req := op("GetApplicants", 1)["applicants"].([]any)
	if len(req) != 1 || req[0].(Object)["pvid"] != float64(7) {
		t.Fatal("applicant slot")
	}
	op("ConfirmApplication", 2001, "target_pvid", "5", "granted", "1")
	op("ConfirmApplication", 1, "target_pvid", "7", "granted", "1")
	op("ConfirmApplication", 2001, "target_pvid", "7", "granted", "1")
	op("Invite", 2001, "target_pvid", "7")
	op("Invite", 2001, "target_pvid", "399")
	op("Invite", 1, "target_pvid", "6")
	op("Invite", 2001, "target_pvid", "6")
	op("Appoint", 2001, "target_pvid", "7", "role", "1")
	op("Appoint", 1, "target_pvid", "7", "role", "2")
	s.Store.Close()
	s = server(t, db)
	row := op("GetDetailInfo", 1, "guild_id", "[13]")["guilds"].([]any)[0].(Object)
	if row["name"] != "Firs" || row["members"].([]any)[1].(Object)["role"] != float64(2) || len(row["invited_guests"].([]any)) != 1 {
		t.Fatal("lost roster")
	}
	if len(op("GetUserGuilds", 1, "target_pvid_list", "[5,6,7]")["user_guilds"].([]any)) != 2 {
		t.Fatal("association")
	}
	op("Banish", 2001, "target_pvid", "5")
	op("Banish", 1, "target_pvid", "7")
	op("Banish", 2001, "target_pvid", "7")
	op("Invite", 2001, "target_pvid", "7")
	if len(op("GetFuelRequests", 1)["fuel_requests"].([]any)) != 0 {
		t.Fatal("ghost member")
	}
}

func TestGuildFuelAndInvitations(t *testing.T) {
	const guest = 811
	db := filepath.Join(t.TempDir(), "support.db")
	s := server(t, db)
	now := int64(1800000000)
	clock := func() time.Time { return time.Unix(now, 0) }
	s.Store.now = clock
	opening(t, s, guest)
	op := func(name string, code int, pairs ...string) Object {
		return call(t, s, "/guild/"+name, guest, code, pairs...).(Object)
	}
	for _, agreed := range []string{"0", "1"} {
		op("Apply", 1, "guild_id", "12", "desc", "Ready")
		op("ConfirmInvitation", 2001, "guild_id", "12", "agreed", agreed)
		now += 60
		notes := op("GetNotifications", 1)["guild_notifications"].([]any)
		if len(notes) != 1 || notes[0].(Object)["message"] != float64(2) {
			t.Fatal("invitation")
		}
		op("ConfirmInvitation", 2001, "guild_id", "11", "agreed", agreed)
		op("ConfirmInvitation", 1, "guild_id", "12", "agreed", agreed)
		op("ConfirmInvitation", 2001, "guild_id", "12", "agreed", agreed)
	}
	op("Appoint", 2001, "target_pvid", "3", "role", "2")
	op("Banish", 2001, "target_pvid", "3")
	get := func() Object { return op("GetFuelRequests", 1)["fuel_requests"].([]any)[0].(Object) }
	first := get()
	if first["pvid"] != float64(3) || first["supported"] != float64(0) {
		t.Fatal(first)
	}
	id := fmt.Sprintf("%.0f", first["id"])
	op("SupportFuel", 2001, "request_id", "1")
	help := op("SupportFuel", 1, "request_id", id)
	if help["my_guild"].(Object)["contribution"] != float64(10) {
		t.Fatal("support contribution")
	}
	s.Store.Close()
	s = server(t, db)
	s.Store.now = clock
	op("SupportFuel", 2001, "request_id", id)
	if get()["supports"] != float64(1) {
		t.Fatal("lost support")
	}
	now += daySeconds
	op("SupportFuel", 2001, "request_id", id)
	if get()["supports"] != float64(0) {
		t.Fatal("no new request")
	}
	op("SupportFuel", 1, "request_id", fmt.Sprintf("%.0f", get()["id"]))
	op("Leave", 1)
	op("SupportFuel", 2001, "request_id", id)
}
