// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
)

// Daily Sign In Supply is the 28-cell login_bonus popup. The Supply Depot's
// attendance, weekly progress and seven-day welcome offers are independent.
type loginReward struct {
	Ref string `json:"ref_id"`
	Qty int    `json:"qty"`
}

// Each pair of lines is one row of the calendar. A reference ID identifies
// the artwork even for balances that are credited directly to the player.
var dailySignIn = [28]loginReward{
	{"RP1", 10000}, {"FMD1", 50}, {"AP1", 150}, {"local_toolbox_basic", 50},
	{"AIRSHIP_TICKET", 8}, {"BP1", 6}, {"GC7", 2},

	{"RP1", 10000}, {"FMD1", 60}, {"AP1", 150}, {"local_toolbox_advanced", 20},
	{"local_metron_crystal", 3}, {"local_burning_heart", 3}, {"GC10", 1},

	{"RP1", 10000}, {"FMD1", 50}, {"AP1", 150}, {"local_toolbox_basic", 50},
	{"AIRSHIP_TICKET", 8}, {"local_frozen_heart", 3}, {"GC9", 1},

	{"RP1", 10000}, {"FMD1", 60}, {"AP1", 150}, {"local_toolbox_advanced", 20},
	{"local_metron_crystal", 3}, {"local_sparkling_heart", 3}, {"GC12", 1},
}

func (r loginReward) reference(day int) Object {
	row := gift{}.reference(day)
	switch r.Ref {
	case "RP1":
		row["gold"] = r.Qty
	case "FMD1":
		row["free_iap"] = r.Qty
	default:
		// The login parser reads a JSON string with ref_id, unlike the
		// attendance parser's id. AP and BP also need item previews here.
		items, _ := json.Marshal([]loginReward{r})
		row["item_list"] = string(items)
	}
	return row
}

func (p *Player) collectLoginReward(r loginReward, now int64) Reply {
	const maxBalance = 1<<31 - 1
	g := gift{}
	bp := 0
	stock := false
	switch r.Ref {
	case "RP1":
		g.gold = r.Qty
	case "FMD1":
		g.free = r.Qty
	case "AP1":
		g.ap = r.Qty
	case "BP1":
		bp = r.Qty
	default:
		for _, item := range p.Items {
			if item.Ref == r.Ref && item.Lock == 0 && item.Qty > maxBalance-r.Qty {
				return reject("login item capacity")
			}
		}
		stock = true
	}
	if p.Gold > maxBalance-g.gold || p.Free > maxBalance-g.free ||
		p.AP > maxBalance-g.ap || p.BP > maxBalance-bp {
		return reject("login balance capacity")
	}

	c := &p.Supply
	beforeVIP := c.veteranXP()
	c.Login++
	c.LoginClaimed = true
	reward := p.collect(g, now)
	if stock {
		reward["item"] = []Object{p.grantStack(r.Ref, r.Qty)}
	}
	user := reward["user"].(Object)
	user["vip_exp"] = pair(beforeVIP, c.veteranXP())
	p.BP += bp
	user["bp"] = pair(p.BP-bp, p.BP)
	// The login callback reads timers inside the corresponding balance pairs.
	user["bp_charge_time"] = p.chargeTime("bp")
	user["bp"].(Object)["bp_charge_time"] = user["bp_charge_time"]
	user["ap"].(Object)["ap_charge_time"] = user["ap_charge_time"]
	out := Object{"reward": reward, "inst": c.bonus()}
	maps.Copy(out, p.quests())
	return ok(out)
}
