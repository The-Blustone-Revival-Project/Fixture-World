// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

// Synthetic values published through GetExtra. Rank is the first base stat
// rank of the hunter reference, independent of promotions on this instance.
type releaseRate struct {
	Rank     int    `json:"rank"`
	Kind     int    `json:"profit_type"`
	Ref      string `json:"profit_target"`
	Quantity int    `json:"profit_qty"`
}

var releaseTerms = []releaseRate{
	{1, 2, "", 100}, {2, 2, "", 250}, {3, 5, "LCOIN", 5}, {4, 5, "LCOIN", 20}, {5, 5, "LCOIN", 50},
}

func (s *Server) release(p *Player, f url.Values) Reply {
	var list []int
	raw := f.Get("inst_id_list")
	if len(raw) > 4096 || json.Unmarshal([]byte(raw), &list) != nil || len(list) == 0 || len(list) > 100 ||
		p.Battle != nil || p.Search.Active != nil || p.Abyss.Active != nil || p.Club.Active != 0 || p.dispatchActive() {
		return reject("release unavailable")
	}
	ids := map[int]bool{}
	gold, coins := 0, 0
	for _, id := range list {
		if ids[id] || !p.availablePartner(id) {
			return reject("duplicate or unavailable hunter")
		}
		card := p.card(id)
		if isTrainer(card.Ref) {
			return reject("training material")
		}
		rank := s.birth[card.Ref]
		if rank < 1 || rank > len(releaseTerms) {
			return reject("unknown hunter")
		}
		row := releaseTerms[rank-1]
		if row.Kind == 2 {
			gold += row.Quantity
		} else {
			coins += row.Quantity
		}
		ids[id] = true
	}
	if len(ids) >= len(p.Cards) || p.Gold > 2147483647-gold {
		return reject("invalid release")
	}
	// Commit one receipt for the whole selection. A repeated request finds no
	// instances and never gives another reward. The collection book survives.
	p.Cards = slices.DeleteFunc(p.Cards, func(c Card) bool { return ids[c.ID] })
	p.Gold += gold
	items := []Object{}
	if coins > 0 {
		items = append(items, p.grantStack("LCOIN", coins))
	}
	return ok(Object{"user": Object{"gold": pair(p.Gold-gold, p.Gold)}, "item": items})
}

func (s *Server) collectTraces(p *Player, f url.Values) Reply {
	id, valid := number(f, "item_inst_id")
	if !valid || f.Get("cnt") != "1" || f.Get("gacha_type") != "2" || p.Battle != nil || p.Search.Active != nil || p.Abyss.Active != nil || p.Club.Active != 0 {
		return reject("invalid trace collection")
	}
	index := slices.IndexFunc(p.Items, func(it Item) bool { return it.ID == id && it.Ref == "GC1" && it.Lock == 0 && it.Qty > 0 })
	if index < 0 {
		return reject("trace request missing")
	}
	// One voucher grants a complete Lapis trace stack in this scenario.
	r := s.searches[guideSearch]
	p.Items[index].Qty--
	if p.Items[index].Qty == 0 {
		p.Items = slices.Delete(p.Items, index, index+1)
	}
	added := p.grantStack(r.TraceID, r.Collect)
	return ok(Object{"achievement": p.goals(), "item": []Object{added}, "consumed_inst_list": []Object{{"inst_id": id, "qty": 1}}})
}
