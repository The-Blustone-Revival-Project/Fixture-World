// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"strings"
	"testing"
)

func TestInspectorReport(t *testing.T) {
	s := server(t, ":memory:")
	const path = "/world/ReportCombatAbusing"
	const good = `{"_mode":"MISSION","_end_time":3456,"_camp_left":[1],"_camp_right":[901], "hack_log":[{"_user_atk":1,"_user_tgt":901,"_time":456,"log":[{"stat":"Damage","v1":123,"v2":-2}]}]}`
	for _, bad := range []string{"", "null", "{}", strings.Replace(good, "MISSION", "unknown-mode", 1), strings.Replace(good, "123", "1.4", 1), strings.Replace(good, "901", "-1", 1)} {
		call(t, s, path, 35, 2001, "log", bad)
	}
	for _, mode := range combatModes {
		call(t, s, path, 35, 1, "log", strings.Replace(good, "MISSION", mode, 1))
	}
	call(t, s, path, 35, 1, "log", `{"_mode":"BATTLE","_end_time":0,"_camp_right":null,"hack_log":null}`)
	var saved string
	if err := s.Store.db.QueryRow("SELECT state FROM players WHERE pvid=35").Scan(&saved); err != nil || strings.Contains(saved, "Damage") || !strings.Contains(saved, `"CombatReports":[1,2,1,1,1,1,1,1,1,1,1]`) {
		t.Fatal("expected only mode counters")
	}
}

func TestPrologueReset(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 24
	const reset = "/tuto/Reset"
	call(t, s, reset, uid, 2001)
	for n := 0; n < 5; n++ {
		ack(t, s, uid, 0, n, 1)
	}
	call(t, s, reset, uid, 2001, "step", "0")
	call(t, s, reset, 25, 2001)
	if call(t, s, reset, uid, 1).(Object)["reset_count"] != float64(5) {
		t.Fatal("prologue reset")
	}
	ack(t, s, uid, 0, 4, 2001)
	lobby := call(t, s, "/lobby/Enter", uid, 1).(Object)
	if len(lobby["tuto"].([]any)) != 0 || lobby["user"].(Object)["gold"] != float64(10000) {
		t.Fatal("changed balance")
	}
	opening(t, s, uid)
	call(t, s, reset, uid, 2001)
	winStage(t, s, uid, 1)
	call(t, s, reset, uid, 2001)
}
