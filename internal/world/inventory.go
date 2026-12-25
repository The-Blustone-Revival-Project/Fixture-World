// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

func (p *Player) changeHunter(path string, f url.Values) Reply {
	id, valid := number(f, "target_inst_id")
	c := p.card(id)
	if !valid || c == nil || isTrainer(c.Ref) {
		return reject("hunter unavailable")
	}
	if path == "/card_handler/SetLeader" {
		p.Leader = id
		return ok(id)
	}
	// The request is an edge-triggered toggle. There is no desired-state field.
	if p.tutorialRecruitLocked(id) {
		return ok(Object{"inst_id": id, "lock": 1})
	}
	c.Lock = 1 - c.Lock
	return ok(Object{"inst_id": id, "lock": c.Lock})
}

func selector[T comparable](s string) ([]T, bool) {
	// RefreshInven serializes an included empty vector as empty form text.
	// The caller distinguishes it from an omitted field via Values.Has.
	if s == "" {
		return []T{}, true
	}
	var values []T
	if len(s) > 32768 || json.Unmarshal([]byte(s), &values) != nil || len(values) == 0 || len(values) > 1024 {
		return nil, false
	}
	seen := map[T]bool{}
	out := values[:0]
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, true
}

func (p *Player) refreshInventory(f url.Values, prices map[string]int) Reply {
	result := Object{}
	if f.Has("card_inst_list") {
		ids, valid := selector[int](f.Get("card_inst_list"))
		if !valid {
			return reject("invalid card selector")
		}
		cards := []Object{}
		for _, id := range ids {
			c := p.card(id)
			if c == nil {
				return reject("unknown card")
			}
			cards = append(cards, p.cardView(c))
		}
		result["card"] = cards
	}
	if f.Has("item_ref_list") {
		refs, valid := selector[string](f.Get("item_ref_list"))
		if !valid {
			return reject("invalid item selector")
		}
		items := []Item{}
		for _, ref := range refs {
			if _, published := prices[ref]; !published {
				return reject("unknown item reference")
			}
			for _, row := range p.Items {
				if row.Ref == ref {
					items = append(items, row)
				}
			}
		}
		result["item"] = items
	}
	if len(result) == 0 {
		return reject("selector required")
	}
	return ok(result)
}

func (p *Player) sellItem(f url.Values, prices map[string]int) Reply {
	id, iok := number(f, "inst_id")
	qty, qok := number(f, "qty")
	ref := f.Get("ref_id")
	price := prices[ref]
	if !iok || !qok || qty < 1 || price <= 0 || price > (4294967295-p.Gold)/qty {
		return reject("invalid sale")
	}
	for i, item := range p.Items {
		if item.ID != id {
			continue
		}
		if item.Ref != ref || item.Lock != 0 || qty > item.Qty {
			return reject("item unavailable")
		}
		if qty == item.Qty {
			p.Items = slices.Delete(p.Items, i, i+1)
		} else {
			p.Items[i].Qty -= qty
		}
		return ok(Object{"item": []Object{{"inst_id": id, "qty": qty}}, "user": p.rewardUser(qty*price, 0, 0), "achievement": []Object{}})
	}
	return reject("unknown item")
}

func (p *Player) giftRecipient(id uint32) bool {
	return id != p.PVID && (id == p.guildLeader(guilds[0]) || id == p.guildLeader(guilds[1]))
}

// Only one GC6 exists in the expedition catalog. Its gift stays in the
// sender's private world and is reflected by the local captain's profile.
func (p *Player) giftVeteranTicket(f url.Values) Reply {
	id, valid := number(f, "inst_id")
	target, found := number(f, "target_pvid")
	if !valid || !found || f.Get("qty") != "1" || !p.giftRecipient(uint32(target)) || p.VeteranGiftTo != 0 || p.chestsFor(3)[1] != 1 {
		return reject("invalid Veteran gift")
	}
	i := slices.IndexFunc(p.Items, func(item Item) bool { return item.ID == id && item.Ref == "GC6" && item.Lock == 0 && item.Qty == 1 })
	if i < 0 {
		return reject("Veteran ticket unavailable")
	}
	p.Items = slices.Delete(p.Items, i, i+1)
	p.VeteranGiftTo = uint32(target)
	return ok(Object{"consumed_item_list": []Object{{"inst_id": id, "qty": 1}}, "achievement": []Object{}})
}

// The immediate advancement dialog can spend an existing ticket. Neither
// refreshing the dialog nor a request for an absent ticket creates one.
func (s *Server) advanceWithTicket(p *Player, f url.Values) Reply {
	id, valid := number(f, "inst_id")
	target := p.trainingTarget(url.Values{"target_inst_id": f["target_id"]})
	if !valid || f.Get("qty") != "1" || target == nil ||
		s.birth[target.Ref] != target.Rank || target.Rank < 3 || target.Rank > 4 ||
		s.strength[hunterRank{target.Ref, target.Rank + 1}] == nil {
		return reject("advancement unavailable")
	}
	required := [2]string{"SU1", "SU2"}[target.Rank-3]
	i := slices.IndexFunc(p.Items, func(item Item) bool { return item.ID == id })
	if i < 0 || p.Items[i].Ref != required || p.Items[i].Lock != 0 || p.Items[i].Qty < 1 {
		return reject("matching advancement ticket required")
	}
	before := *target
	p.Items[i].Qty--
	if p.Items[i].Qty == 0 {
		p.Items = slices.Delete(p.Items, i, i+1)
	}
	target.Rank++
	target.Promotions, target.XP = 0, 0
	p.Book[target.Ref] = max(p.Book[target.Ref], target.Rank)
	return ok(Object{
		"consumed_item_list": []Object{{"inst_id": id, "qty": 1}},
		"card": Object{"target_inst": Object{"inst_id": target.ID, "rank": pair(before.Rank, target.Rank),
			"rank_up_cnt": pair(before.Promotions, 0), "exp": pair(before.XP, 0)}},
		"achievement": []Object{},
	})
}
