// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func registrationServer(t *testing.T, db string) *Server {
	t.Helper()
	s := server(t, db)
	if err := s.SetBlitzMode("registration"); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTeamStrength(t *testing.T) {
	s := server(t, ":memory:")
	total := 0
	for _, c := range []Card{{Ref: "009", Rank: 2}, {Ref: "004", Rank: 1, XP: 2800}, {Ref: "032", Rank: 2, XP: 1900}} {
		row, cp := s.strength.project(c, "Default_"+c.Ref)
		if row == nil || cp <= 0 {
			t.Fatal("missing strength", c.Ref)
		}
		total += cp
	}
	if total != 2125 {
		t.Fatal("party strength", total)
	}
}

func TestBlitzEntry(t *testing.T) {
	db := filepath.Join(t.TempDir(), "blitz.db")
	s := server(t, db)
	open, end := s.window(1800000000)
	at := func(sec int64) { s.Store.now = func() time.Time { return time.Unix(sec, 0) } }
	run := func(id int, path string, code int) Object {
		return call(t, s, "/gvg/"+path, id, code, "guild_id", "11").(Object)
	}
	inst := func(id int) Object { return call(t, s, "/gvg/GetInst", id, 1).(Object) }
	toggle := func(id int) Object { return call(t, s, "/gvg/ToggleAutoRegister", id, 1).(Object) }
	at(open - 1)
	ack(t, s, 8, 38, 0, 2001)
	call(t, s, "/gvg/ToggleAutoRegister", 8, 2001)
	for _, id := range []int{8, 9, 10} {
		opening(t, s, id)
		call(t, s, "/guild/Apply", id, 1, "guild_id", "11")
		ack(t, s, id, 38, 0, 1)
		run(id, "RegisterPending", 2001)
	}
	at(open)
	call(t, s, "/gvg/RegisterPending", 8, 2001, "guild_id", "12")
	plan := run(8, "RegisterPending", 1)
	if len(plan["card_list"].([]any)) != 2 || len(inst(8)["card_list"].([]any)) != 0 {
		t.Fatal("preview changed lineup")
	}
	if !reflect.DeepEqual(plan, run(8, "RegisterConfirm", 1)) {
		t.Fatal("preview changed")
	}
	if toggle(9)["auto_register"] != float64(1) {
		t.Fatal("opt-in")
	}
	if len(run(8, "GetRegisteredMemberList", 1)["list"].([]any)) != 1 || len(run(9, "GetRegisteredMemberList", 1)["list"].([]any)) != 0 {
		t.Fatal("membership leak")
	}
	winStage(t, s, 8, 1)
	s.Store.Close()
	s = server(t, db)
	at(end)
	if !reflect.DeepEqual(plan, inst(8)) || !reflect.DeepEqual(plan, run(8, "RegisterConfirm", 1)) {
		t.Fatal("frozen roster changed")
	}
	if len(inst(9)["card_list"].([]any)) != 2 {
		t.Fatal("automatic registration missed")
	}
	run(10, "RegisterConfirm", 2001)
	toggle(10)
	if len(inst(10)["card_list"].([]any)) != 0 {
		t.Fatal("late registration")
	}
	at(open + 604800)
	if len(inst(8)["card_list"].([]any)) != 0 {
		t.Fatal("stale week")
	}
	toggle(9)
	at(end + 604800)
	if len(inst(9)["card_list"].([]any)) != 0 || len(inst(10)["card_list"].([]any)) != 2 {
		t.Fatal("automatic policy wrong")
	}
	call(t, s, "/guild/Leave", 10, 1)
	if inst(10)["auto_register"] != float64(0) || len(inst(10)["card_list"].([]any)) != 0 {
		t.Fatal("registered after leaving")
	}
}

// Exercise both service startup (empty or explicit setting) and direct
// construction. A held calendar must not survive a switch back to weekly.
func TestBlitzWeeklyDefault(t *testing.T) {
	s := server(t, ":memory:")
	start := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.UTC).Unix()
	want := s.blitz.calendar(start)
	if want.ID != "blitz-2026-12-21" || want.Next != start+blitzWeek {
		t.Fatal("expected a Monday event", want)
	}
	// UTC hours from Monday. Client phase changes follow the last second
	// of the previous phase, including the hour after results close.
	for _, step := range []struct{ hour, before, after int }{
		{0, 8, 1}, {48, 1, 2}, {72, 2, 3}, {84, 3, deployment},
		{108, deployment, combat}, {156, combat, calculating},
		{157, calculating, results}, {167, results, 8}, {168, 8, 1},
	} {
		at := start + int64(step.hour)*3600
		if s.blitz.phase(at-1) != step.before || s.blitz.phase(at) != step.after {
			t.Fatalf("wrong phase at %v", time.Unix(at, 0).UTC())
		}
	}
	for _, mode := range []string{"", "weekly"} {
		if err := s.SetBlitzMode("registration"); err != nil {
			t.Fatal(err)
		}
		if err := s.SetBlitzMode(mode); err != nil {
			t.Fatal(err)
		}
		if got := s.blitz.calendar(start); got != want {
			t.Fatalf("mode %q failed to resume the weekly calendar: %+v", mode, got)
		}
	}
}

// Registration remains open on both sides of every weekly phase boundary.
// Use the dates delivered to the client as well as the server's own gates.
func TestBlitzOpenCalendar(t *testing.T) {
	s := server(t, ":memory:")
	if err := s.SetBlitzMode("weeky"); err == nil {
		t.Fatal("unknown mode accepted")
	}
	base := monday(1800000000)
	if err := s.SetBlitzMode("registration"); err != nil {
		t.Fatal(err)
	}
	for d := 0; d < 14; d++ {
		for _, sec := range []int64{0, 12 * 3600, daySeconds - 1} {
			now := base + int64(d)*daySeconds + sec
			s.Store.now = func() time.Time { return time.Unix(now, 0) }
			ref := call(t, s, "/gvg/GetRef", 8, 1).(Object)["gvg"].(Object)
			if ref["id"] != "blitz-open" || ref["min_entry_cnt"] != 10.0 || s.blitz.phase(now) != 2 {
				t.Fatal("wrong event", ref)
			}
			var previous int64
			for j, key := range []string{"teaser_begin_dtm", "register_begin_dtm", "matching_begin_dtm", "deploy_begin_dtm", "combat_begin_dtm", "calc_begin_dtm", "result_begin_dtm", "finish_dtm", "next_gvg_dtm"} {
				stamp := int64(ref[key].(float64))
				if stamp <= previous || (stamp < now) != (j < 2) {
					t.Fatalf("invalid registration calendar at %d: %v", now, ref)
				}
				previous = stamp
			}
		}
	}
}

func TestBlitzOpenRegistration(t *testing.T) {
	db := filepath.Join(t.TempDir(), "registration.db")
	s := registrationServer(t, db)
	now := monday(1800000000) + 5*daySeconds // Saturday, normally combat
	at := func() { s.Store.now = func() time.Time { return time.Unix(now, 0) } }
	at()
	op := func(id int, path string, code int) Object {
		t.Helper()
		return call(t, s, "/gvg/"+path, id, code, "guild_id", "11").(Object)
	}
	for _, id := range []int{8, 9} {
		opening(t, s, id)
		call(t, s, "/guild/Apply", id, 1, "guild_id", "11")
		ack(t, s, id, 38, 0, 1)
	}
	_, end := s.window(now)
	banner := call(t, s, "/lobby/GetFrontbanner", 8, 1).([]any)[0].(Object)
	if banner["id"] != 3.0 || banner["end_utc"] != float64(end) {
		t.Fatal("missing or stale registration banner")
	}
	call(t, s, "/gvg/RegisterConfirm", 8, 2001, "guild_id", "12")
	preview := op(8, "RegisterPending", 1)
	if len(op(8, "GetRegisteredMemberList", 1)["list"].([]any)) != 0 || !reflect.DeepEqual(preview, op(8, "RegisterConfirm", 1)) {
		t.Fatal("preview changed the registration")
	}
	op(9, "ToggleAutoRegister", 1)
	s.Store.Close()
	s = registrationServer(t, db)
	now = end + 52*blitzWeek
	at()
	if !reflect.DeepEqual(preview, op(8, "GetInst", 1)) || !reflect.DeepEqual(preview, op(8, "RegisterConfirm", 1)) || len(op(8, "GetRegisteredMemberList", 1)["list"].([]any)) != 1 {
		t.Fatal("registration lost or duplicated after the advertised deadline")
	}
	if inst := op(9, "GetInst", 1); inst["auto_register"] != 1.0 || len(inst["card_list"].([]any)) != 0 {
		t.Fatal("the preference must survive without enrolling the player")
	}
	op(9, "RegisterConfirm", 1)
	call(t, s, "/guild/Leave", 8, 1)
	op(8, "RegisterConfirm", 2001)
	if len(op(8, "GetInst", 1)["card_list"].([]any)) != 0 {
		t.Fatal("roster survived leaving guild")
	}

	// Restart on the normal schedule. Keep this week's entry, expire it
	// on Monday, then use the existing auto preference at the next cutoff.
	s.Store.Close()
	s = server(t, db)
	at()
	enrolled := func() bool {
		t.Helper()
		inst := op(9, "GetInst", 1)
		if inst["auto_register"] != 1.0 {
			t.Fatal("lost auto preference")
		}
		return len(inst["card_list"].([]any)) != 0
	}
	if !enrolled() {
		t.Fatal("lost this week's registration on restart")
	}
	now = monday(now) + blitzWeek
	if enrolled() {
		t.Fatal("carried a previous entry into Monday")
	}
	_, now = s.window(now)
	if !enrolled() {
		t.Fatal("auto enrollment did not resume")
	}
}
