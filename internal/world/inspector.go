// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"slices"
	"strings"
)

// Fixed native order (inspector-mode-values-trace.md). The final fallback
// is produced when the inspector cannot identify the mode.
var combatModes = [...]string{"MISSION", "BATTLE", "MIRAGE", "ABYSS", "EXPLORE", "TUTORIAL", "CINEMA", "EPISODE", "TUTORIAL_NEW", "GVG", "unknown"}

// Never retain the submitted log, infer a sanction, grant rewards or resolve
// submitted actors against another save. Count only accepted reports per mode.
func (p *Player) reportCombat(raw string) Reply {
	var doc struct {
		Mode  string   `json:"_mode"`
		Left  []uint64 `json:"_camp_left"`
		Right []uint64 `json:"_camp_right"`
		End   *int32   `json:"_end_time"`
		Flags []struct {
			Attacker    *uint64 `json:"_user_atk"`
			Target      *uint64 `json:"_user_tgt"`
			Time        *int32  `json:"_time"`
			Diagnostics []struct {
				Stat   string
				V1, V2 *int32
			} `json:"log"`
		} `json:"hack_log"`
	}
	if len(raw) > 64<<10 || json.Unmarshal([]byte(raw), &doc) != nil || doc.End == nil || len(doc.Left)+len(doc.Right) > 512 || len(doc.Flags) > 512 {
		return reject("invalid inspection report")
	}
	i := slices.Index(combatModes[:], doc.Mode)
	if i < 0 || p.CombatReports[i] == ^uint32(0) {
		return reject("invalid inspection mode")
	}
	for _, flag := range doc.Flags {
		if flag.Attacker == nil || flag.Target == nil || flag.Time == nil || len(flag.Diagnostics) == 0 {
			return reject("invalid inspection entry")
		}
		for _, d := range flag.Diagnostics {
			if d.V1 == nil || d.V2 == nil || len(d.Stat) > 64 || strings.TrimSpace(d.Stat) == "" {
				return reject("invalid inspection stat")
			}
		}
	}
	p.CombatReports[i]++
	return ok(Object{"accepted": true})
}
