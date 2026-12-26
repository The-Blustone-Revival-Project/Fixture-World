// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

type chestItem struct {
	ID  string
	Qty int
}

type Chest struct {
	Area  string `json:"area_id"`
	Count int    `json:"achieve_cnt"`
	Gold  int
	Free  int    `json:"free_iap"`
	Items string `json:"item_list"`
}

// Keep the original first-area claims in place for version 1 saves.
func (p *Player) chestsFor(n int) *[3]int {
	if n == 0 {
		return &p.Chests
	}
	return &p.LaterChests[n-1]
}
func (p *Player) areaStars(n int) int {
	total := 0
	for i := 1; i <= 10; i++ {
		total += p.Stars[stageID(n*10+i)]
	}
	return total
}
func (p *Player) claimChest(f url.Values, rewards []Chest) Reply {
	target, valid := number(f, "target_achieve_cnt")
	area := f.Get("area_id")
	areaIndex := slices.Index(abyssIDs[:], area)
	step := 10
	if areaIndex >= 0 {
		step = 3
	}
	if !valid || target < step || target > step*3 || target%step != 0 {
		return reject("unknown chest")
	}
	var terms Chest
	n := 0
	for i, row := range rewards {
		if row.Area == area && row.Count == target {
			terms = row
			n = i / 3
			break
		}
	}
	var total int
	var chests *[3]int
	if areaIndex >= 0 {
		a := p.Abyss.progress(areaIndex)
		total, chests = a.stars(), &a.Chests
	} else if n < areaCount {
		total, chests = p.areaStars(n), p.chestsFor(n)
	}
	if terms.Count == 0 || total < target {
		return reject("not enough stars")
	}
	index := target/step - 1
	gold, free := p.Gold, p.Free
	items := []Object{}
	first := chests[index] == 0
	if first {
		var grants []chestItem
		if json.Unmarshal([]byte(terms.Items), &grants) != nil {
			return Reply{14, nil}
		}
		for _, item := range grants {
			// RP1 and FMD1 are previews of the currency fields, not inventory.
			if item.ID == "RP1" || item.ID == "FMD1" {
				continue
			}
			// Merge into the same spendable stack as mission drops. The
			// receipt reports both the added quantity and the current total.
			stack := p.grantStack(item.ID, item.Qty)
			stack["lock"] = 0
			items = append(items, stack)
		}
		p.Gold += terms.Gold
		p.Free += terms.Free
		chests[index] = 1
	}
	return ok(Object{"area_id": area, "achieve_cnt": target, "requested_target_achieve_cnt": target, "gold": pair(gold, p.Gold), "free_iap": pair(free, p.Free),
		"item": items, "authenticated": true, "claimed": first, "area_achieve_cnt": total, "required_achieve_cnt": target, "gold_balance": p.Gold,
		"reward": Object{"gold": p.Gold - gold, "items": items}})
}
