// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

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
