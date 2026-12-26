// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

type equipmentPart struct{ Rank, Level int }

// The original version-one rows have no equipment fields.
func (v equipmentPart) current() equipmentPart {
	if v == (equipmentPart{}) {
		return equipmentPart{1, 1}
	}
	return v
}

func (v equipmentPart) valid() bool {
	return v.Rank >= 1 && v.Rank <= 5 && v.Level >= max(1, (v.Rank-1)*10) && v.Level <= v.Rank*10
}

type equipmentBonus struct {
	Type, Rank int
	Awake      int `json:"awk_step"`
	HP         int `json:"hp,string"`
	Attack     int `json:"atk,string"`
	Defense    int `json:"def,string"`
	HPUp       int `json:"hp_up,string"`
	AttackUp   int `json:"atk_up,string"`
	DefenseUp  int `json:"def_up,string"`
}

func (r *hunterRow) bonuses(c Card) map[string]int {
	out := map[string]int{}
	for slot, part := range c.Equipment {
		v := part.current()
		b := r.gear[[2]int{slot + 1, v.Rank}]
		steps := v.Level - (v.Rank-1)*10
		if v.Rank == 1 {
			steps--
		}
		// Equipment reference fields use hundredths. Hunter base fields use units.
		out["hp"] += (b.HP + steps*b.HPUp) / 100
		out["atk"] += (b.Attack + steps*b.AttackUp) / 100
		out["def"] += (b.Defense + steps*b.DefenseUp) / 100
	}
	return out
}

type equipmentPrices struct {
	levels map[int]equipmentCost
	ranks  map[[2]int]equipmentCost
}
type equipmentCost struct {
	gold      int
	materials map[string]int
}

func (g *equipmentPrices) load(refs map[string]json.RawMessage, items map[string]int) bool {
	var benefits []struct {
		Multiplier int `json:"equipment_level_up"`
	}
	if json.Unmarshal(refs["/reference/GetGuildLevelBenefits"], &benefits) != nil || len(benefits) == 0 {
		return false
	}
	for _, b := range benefits {
		if b.Multiplier != 1000 {
			return false
		}
	}
	var levels []struct {
		Level, Price int
		Type         int    `json:"price_type"`
		Ref1         string `json:"item1_ref_id"`
		Ref2         string `json:"item2_ref_id"`
		Qty1         int    `json:"item1_qty"`
		Qty2         int    `json:"item2_qty"`
		Qty3         int    `json:"item3_qty"`
		Qty4         int    `json:"item4_qty"`
	}
	var ranks []struct {
		Rank, Attr, Price int
		Type              int    `json:"price_type"`
		Sources           int    `json:"card_qty"`
		Ref               string `json:"item_ref_id"`
		Qty               int    `json:"item_qty"`
	}
	if json.Unmarshal(refs["/reference/GetCardEquipmentLevelUpPrice"], &levels) != nil ||
		json.Unmarshal(refs["/reference/GetCardEquipmentRankUpPrice"], &ranks) != nil || len(levels) != 49 || len(ranks) != 12 {
		return false
	}
	g.levels = map[int]equipmentCost{}
	g.ranks = map[[2]int]equipmentCost{}
	for _, r := range levels {
		if r.Level < 2 || r.Level > 50 || r.Price < 1 || r.Type != 2 || r.Qty1 <= 0 || r.Qty2 < 0 || r.Qty3 != 0 || r.Qty4 != 0 || r.Ref1 != "local_toolbox_basic" {
			return false
		}
		if _, ok := items[r.Ref1]; !ok {
			return false
		}
		cost := equipmentCost{r.Price, map[string]int{r.Ref1: r.Qty1}}
		if r.Qty2 > 0 {
			if _, ok := items[r.Ref2]; !ok || r.Ref2 != "local_toolbox_advanced" {
				return false
			}
			cost.materials[r.Ref2] = r.Qty2
		}
		g.levels[r.Level] = cost
	}
	for _, r := range ranks {
		if r.Rank < 2 || r.Rank > 5 || r.Attr < 1 || r.Attr > 3 || r.Type != 2 || r.Price < 1 || r.Sources != 0 || r.Qty <= 0 {
			return false
		}
		if _, ok := items[r.Ref]; !ok {
			return false
		}
		g.ranks[[2]int{r.Rank, r.Attr}] = equipmentCost{r.Price, map[string]int{r.Ref: r.Qty}}
	}
	return len(g.levels) == 49 && len(g.ranks) == 12
}

func (s *Server) upgradeEquipment(p *Player, path string, f url.Values) Reply {
	// A timed dispatch reserves hunter IDs and quotes its rewards at departure.
	// Gear changes neither, even for a dispatched hunter. Keep the guided
	// dispatch and real-time combat locks, and never consume source hunters.
	if !p.canImproveHunter() || (p.dispatchActive() && p.Dispatch.Count == 0) {
		return reject("equipment upgrade locked")
	}
	c := p.hunterTarget(f, "inst_id")
	if c == nil || c.Rank < 4 {
		return reject("invalid equipment target")
	}
	slot, valid := number(f, "part")
	if !valid || slot < 1 || slot > 3 || f.Get("price_type") != "2" {
		return reject("invalid equipment part or price type")
	}
	ref := s.strength[hunterRank{c.Ref, c.Rank}]
	if ref == nil || len(ref.gear) == 0 {
		return reject("equipment unavailable")
	}
	next := c.Equipment[slot-1].current()
	var cost equipmentCost
	// No source hunters are consumed by the twelve published promotions.
	if path == "/card_handler/RankUpEquipment" {
		var ids []int
		raw := f.Get("source_inst_ids")
		if len(raw) > 40 || json.Unmarshal([]byte(raw), &ids) != nil || len(ids) != 0 || next.Level != next.Rank*10 || next.Rank == 5 {
			return reject("rank unavailable")
		}
		next.Rank++
		cost = s.gear.ranks[[2]int{next.Rank, ref.attr}]
	} else {
		if f.Has("source_inst_ids") || next.Level >= 10*next.Rank {
			return reject("equipment level capped")
		}
		next.Level++
		cost = s.gear.levels[next.Level]
	}
	if cost.gold <= 0 || p.Gold < cost.gold || !next.valid() {
		return reject("equipment price unavailable")
	}
	// The fixture guild has no equipment discount. Plan against a copy so a
	// missing second material cannot partially debit the first.
	items := slices.Clone(p.Items)
	changed := []Object{}
	needed := 0
	for _, qty := range cost.materials {
		needed += qty
	}
	used := map[string]int{}
	for i, item := range items {
		if item.Lock != 0 {
			continue
		}
		take := min(item.Qty, cost.materials[item.Ref]-used[item.Ref])
		if take == 0 {
			continue
		}
		used[item.Ref] += take
		needed -= take
		items[i].Qty -= take
		changed = append(changed, Object{"inst_id": item.ID, "qty": items[i].Qty})
	}
	if needed != 0 {
		return reject("insufficient equipment materials")
	}
	p.Items = slices.DeleteFunc(items, func(i Item) bool { return i.Qty == 0 })
	p.Gold -= cost.gold
	c.Equipment[slot-1] = next
	return ok(Object{"user": Object{"gold": Object{"cur": p.Gold}, "card": []Object{p.cardView(c)}, "item": changed}})
}
