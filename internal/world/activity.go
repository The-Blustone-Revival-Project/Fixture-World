// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

const baseFuel = 45

// PV supplies the player's daily UTC boundaries. Standalone games use UTC.
// Preserve the first two IDs so existing receipts still apply on upgrade.
var fuelWindows = [...]struct {
	id         string
	start, end int64 // local hours, exclusive end
}{
	{"local_fuel_0", 8, 12},
	{"local_fuel_1", 12, 16},
	{"local_fuel_2", 16, 20},
	{"local_fuel_3", 20, 24},
}

func fuelReference() []Object {
	rows := make([]Object, len(fuelWindows))
	for i, w := range fuelWindows {
		row := gift{ap: baseFuel}.reference(0)
		row["id"] = w.id
		row["start_time"] = fmt.Sprintf("%02d:00", w.start)
		row["end_time"] = fmt.Sprintf("%02d:00", w.end)
		rows[i] = row
	}
	return rows
}

type fuelStep struct{ minimum, amount int }
type fuelBenefits struct{ veteran, guild []fuelStep }

// Read the same tables the client uses for the two bonus icons. A veteran
// upgrade replaces the previous amount and carries across later sub-ranks.
func loadFuelBenefits(refs map[string]json.RawMessage) (fuelBenefits, error) {
	var levels struct {
		VIP []struct {
			Min     int `json:"min_exp"`
			Benefit []struct {
				ID    string `json:"benefit_id"`
				Param string
			}
		}
	}
	var guild []struct{ Level, Contribution, AP int }
	if json.Unmarshal(refs["/reference/GetLevel"], &levels) != nil || len(levels.VIP) != 16 ||
		json.Unmarshal(refs["/reference/GetGuildLevelBenefits"], &guild) != nil || len(guild) == 0 {
		return fuelBenefits{}, errors.New("invalid activity supply tables, regenerate references")
	}
	var b fuelBenefits
	for i, rank := range levels.VIP {
		if i == 0 && rank.Min != 0 || i > 0 && rank.Min <= levels.VIP[i-1].Min {
			return fuelBenefits{}, errors.New("invalid veteran XP thresholds")
		}
		for _, perk := range rank.Benefit {
			if perk.ID == "UPGRADE_REWARD_ACTIVITY_SUPPLY_AP" {
				n, err := strconv.ParseUint(perk.Param, 10, 31)
				if err != nil {
					return fuelBenefits{}, errors.New("invalid veteran fuel bonus")
				}
				b.veteran = append(b.veteran, fuelStep{rank.Min, int(n)})
				break
			}
		}
	}
	for i, g := range guild {
		if g.Level != i || g.AP < 0 || g.AP > 1<<31-1 ||
			i == 0 && g.Contribution != 0 || i > 0 && g.Contribution <= guild[i-1].Contribution {
			return fuelBenefits{}, errors.New("invalid guild fuel benefits")
		}
		b.guild = append(b.guild, fuelStep{g.Contribution, g.AP})
	}
	return b, nil
}

func fuelBonus(steps []fuelStep, points int) int {
	for i := len(steps) - 1; i >= 0; i-- {
		if points >= steps[i].minimum {
			return steps[i].amount
		}
	}
	return 0
}

// PV sends UTC instants instead of a private city or device address.
// The offset drives only the native wall-clock gauge and civil date.
type activityClock struct {
	Offset int64    `json:"offset_seconds"`
	Ends   [5]int64 `json:"boundaries_utc"`
}

func (a activityClock) valid(now int64) bool {
	if a.Offset < -12*3600 || a.Offset > 14*3600 || a.Ends[4] <= now || a.Ends[4] > now+26*3600 {
		return false
	}
	for i := 1; i < len(a.Ends); i++ {
		if d := a.Ends[i] - a.Ends[i-1]; d <= 0 || d > 6*3600 {
			return false
		}
	}
	return true
}
func (c Calendar) localTime(now int64) int64 {
	if c.Clock == nil {
		return now
	}
	return now + c.Clock.Offset
}
func (c Calendar) boundaries(now int64) [5]int64 {
	if c.Clock != nil {
		return c.Clock.Ends
	}
	midnight := now / daySeconds * daySeconds
	var times [5]int64
	for i, w := range fuelWindows {
		times[i] = midnight + w.start*3600
	}
	times[4] = midnight + daySeconds
	return times
}

// Both the availability display and the grant check use the server clock.
// A missed delivery never blocks a later one.
func (c Calendar) fuelStatus(i int, now int64) int {
	if c.localTime(now)/daySeconds < c.FuelDay {
		return 0
	}
	if c.Fuel[i] != 0 {
		return 2
	}
	bounds := c.boundaries(now)
	if now >= bounds[i] && now < bounds[i+1] {
		return 1
	}
	return 0
}

func (c Calendar) activities(now int64) Object {
	rows := make([]Object, len(fuelWindows))
	bounds := c.boundaries(now)
	next := bounds[4]
	for i, w := range fuelWindows {
		if start := bounds[i]; start > now {
			next = min(next, start)
		}
		rows[i] = Object{"id": w.id, "status": c.fuelStatus(i, now)}
	}
	return Object{"activity": rows, "activity_refresh_utc": next, "special": c.specials(now)}
}

func (b fuelBenefits) claim(p *Player, id string, now int64) Reply {
	c := &p.Supply
	for i, w := range fuelWindows {
		if id != w.id || c.fuelStatus(i, now) != 1 {
			continue
		}
		// Only joined members receive the benefit. The client combines
		// the reference amounts for the receipt and syncs one AP balance.
		amount := baseFuel + fuelBonus(b.veteran, c.veteranXP())
		if p.Guild.Joined > 0 {
			amount += fuelBonus(b.guild, p.Guild.totalContribution())
		}
		if p.AP > 1<<31-1-amount {
			return reject("fuel balance capacity")
		}
		c.Fuel[i] = now
		out := p.collect(gift{ap: amount}, now)
		user := out["user"].(Object)
		user["ap"].(Object)["ap_charge_time"] = user["ap_charge_time"]
		user["bp"].(Object)["bp_charge_time"] = user["bp_charge_time"]
		out["target_inst"] = Object{"id": id, "status": 2}
		out["special"] = c.specials(now)
		return ok(out)
	}
	return reject("fuel unavailable")
}
