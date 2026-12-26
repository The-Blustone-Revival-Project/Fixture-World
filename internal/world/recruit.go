// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/url"
	"slices"
)

// Use wire IDs with a matching base rank and a complete hunter reference.
func (s *Server) recruitPool(rank int) []string {
	refs := []string{}
	for _, offer := range s.searches {
		if offer.Rank == rank && s.strength[hunterRank{offer.CardID, rank}] != nil {
			refs = append(refs, offer.CardID)
		}
	}
	slices.Sort(refs)
	return slices.Compact(refs)
}

// No billing. A ticket request is always bound to its exact inventory row.
// A missing, locked or incompatible ticket cannot fall back to Manda.
func (s *Server) recruit(p *Player, f url.Values, now int64) Reply {
	count, okCount := number(f, "cnt")
	kind, okKind := number(f, "gacha_type")
	ticket, okTicket := number(f, "item_inst_id")
	if !okCount || !okKind || (!okTicket && f.Get("item_inst_id") != "") || p.Battle != nil || (count != 1 && count != 11) || len(p.Cards)+count > 100 {
		return reject("invalid recruit request")
	}
	cost, rank, slot := 0, 0, -1
	if ticket != 0 {
		slot = slices.IndexFunc(p.Items, func(row Item) bool { return row.ID == ticket && row.Lock == 0 && row.Qty > 0 })
		if slot < 0 {
			return reject("ticket unavailable")
		}
		offer := map[string]struct{ kind, count, rank int }{
			"GC2": {1, 1, 0}, "GC7": {3, 1, 2}, "GC8": {4, 1, 3},
			"GC10": {7, 11, 0}, "GC11": {8, 1, 4},
		}[p.Items[slot].Ref]
		// The 10+1 coupon button and repeat-draw popup use type 7.
		// Keep the existing fixture type 2 limited to that same coupon.
		if kind == 2 && p.Items[slot].Ref == "GC10" {
			kind = 7
		}
		if offer.kind != kind || offer.count != count {
			return reject("wrong recruitment ticket")
		}
		rank = offer.rank
	} else {
		switch {
		case count == 1 && kind == 1:
			cost = 30
		case count == 11 && (kind == 1 || kind == 2):
			// The stock 300-Manda button sends type 1 for ten draws plus a
			// bonus hunter. Keep type 2 for existing bundle callers. Tickets
			// stay on the inventory-only path above.
			cost = 300
		default:
			return reject("unknown recruit option")
		}
		if p.Free < cost {
			return reject("insufficient free Manda")
		}
	}
	// Deterministic fixture sequence. The final bundle slot is always rank 3+.
	cards := []Object{}
	for i := 0; i < count; i++ {
		n := p.RecruitCount + 1
		base := rank
		if base == 0 {
			switch {
			case n%10 == 0:
				base = 4
			case n%3 == 0 || i == 10:
				base = 3
			default:
				base = 2
			}
		}
		pool := s.recruitPool(base)
		if len(pool) == 0 {
			return reject("no eligible recruit")
		}
		ref := pool[(n-1)%len(pool)]
		duplicate := 0
		if p.Book[ref] > 0 {
			duplicate = 1
		}
		id := p.issue(ref, base, 0, now)
		row := p.card(id).wire()
		row["index_id"], row["is_duplicate"] = i, duplicate
		row["reward"] = Object{"ref_id": ref, "qty": 1}
		cards = append(cards, row)
		p.RecruitCount++
	}
	consumed := []Object{}
	if slot >= 0 {
		consumed = append(consumed, p.spendRecruitmentTicket(slot))
	}
	before := p.Mileage
	p.Mileage += cost / 3
	p.Free -= cost
	out := Object{"cnt": count, "cost": cost, "granted": count, "card": cards, "achievement": p.goals(),
		"user":               Object{"iap_qty": 0, "free_iap_qty": p.Free, "gold": Object{"cur": p.Gold}},
		"consumed_inst_list": consumed, "point": pair(before, p.Mileage)}
	if count == 1 {
		out["card"] = cards[0]
	}
	return ok(out)
}

func (p *Player) spendRecruitmentTicket(slot int) Object {
	id := p.Items[slot].ID
	p.Items[slot].Qty--
	if p.Items[slot].Qty == 0 {
		p.Items = slices.Delete(p.Items, slot, slot+1)
	}
	return Object{"inst_id": id, "qty": 1}
}

// Selection tickets name a hunter reference. Advancement tickets use the
// same endpoint but name an owned hunter instance and include a quantity.
func (s *Server) selectRecruit(p *Player, f url.Values, now int64) Reply {
	ticket, valid := number(f, "inst_id")
	if !valid || ticket == 0 || f.Has("target_id") || f.Has("qty") || p.loadoutLocked() || len(p.Cards) >= 100 {
		return reject("selection unavailable")
	}
	slot := slices.IndexFunc(p.Items, func(row Item) bool { return row.ID == ticket && row.Lock == 0 && row.Qty > 0 })
	if slot < 0 {
		return reject("selection ticket unavailable")
	}
	rank := map[string]int{"GC9": 3, "GC12": 4}[p.Items[slot].Ref]
	ref := f.Get("target_ref_id")
	if rank == 0 || !slices.Contains(s.recruitPool(rank), ref) {
		return reject("hunter outside selection list")
	}
	used := p.spendRecruitmentTicket(slot)
	id := p.issue(ref, rank, 0, now)
	return ok(Object{
		"gacha":              Object{"card": []Object{p.card(id).wire()}},
		"consumed_item_list": []Object{used},
	})
}

// The client draws buttons from GetGacha, but only sends a claim if the
// selected point exists in this object. A missing key disables the click.
func (p *Player) gachaMileage() Object {
	flags := Object{"50": 0, "100": 0}
	if p.MileageHalf {
		flags["50"] = 1
	}
	if p.MileageFull {
		flags["100"] = 1
	}
	return Object{"point": p.Mileage, "list": flags}
}

func (p *Player) claimMileage(f url.Values) Reply {
	target, valid := number(f, "target_point")
	if !valid || p.Mileage < target {
		return reject("insufficient mileage")
	}
	before := p.Mileage
	var ref string
	switch {
	case target == 50 && !p.MileageHalf:
		p.MileageHalf = true
		ref = "GC2"
	case target == 100 && !p.MileageFull:
		p.MileageFull = true
		ref = "GC8"
	default:
		return reject("mileage tier unavailable")
	}
	// Both buttons can be active at once. A decrease clears every receipt
	// on the client, so deduct one cycle only after both tickets are granted.
	if p.MileageHalf && p.MileageFull {
		p.Mileage -= 100
		p.MileageHalf, p.MileageFull = false, false
	}
	return ok(Object{"point": pair(before, p.Mileage), "target_point": target, "achievement": p.goals(), "item": []Object{p.grantStack(ref, 1)}})
}
