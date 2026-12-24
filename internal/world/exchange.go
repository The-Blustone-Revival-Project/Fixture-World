// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"maps"
	"net/url"
	"slices"
)

// The client uses two receipts for the same trace economy. Count means
// hunters. Both routes debit one owned stack in the transaction granting
// the cards and updating the book. An ACK retry must not spend twice.
func (s *Server) exchange(p *Player, f url.Values, now int64, lesson bool) Reply {
	var offer searchOffer
	index := -1
	count := 1
	if lesson {
		if p.done(37, 1) {
			return p.ackReply(37, 1)
		}
		if !p.done(37, 0) || !p.Search.Cleared[guideSearch] {
			return reject("finish Search first")
		}
		offer = s.searches[guideSearch]
		index = slices.IndexFunc(p.Items, func(i Item) bool { return i.Ref == offer.TraceID && i.Lock == 0 && i.Qty >= offer.Collect })
	} else {
		id, k := number(f, "item_inst_id")
		n, v := number(f, "cnt")
		if !k || !v || n == 0 {
			return reject("invalid exchange")
		}
		count = n
		index = slices.IndexFunc(p.Items, func(i Item) bool { return i.ID == id && i.Lock == 0 })
		if index >= 0 {
			for _, row := range s.searches {
				if row.TraceID == p.Items[index].Ref {
					offer = row
					break
				}
			}
		}
	}
	if index < 0 || offer.Collect < 1 || len(p.Cards)+count > 100 || p.Search.Active != nil || p.Club.Active != 0 || p.Battle != nil {
		return reject("trace exchange unavailable")
	}
	item := p.Items[index]
	if count > item.Qty/offer.Collect {
		return reject("insufficient traces")
	}
	qty := count * offer.Collect
	p.Items[index].Qty -= qty
	if qty == item.Qty {
		p.Items = slices.Delete(p.Items, index, index+1)
	}
	spent := []Object{{"inst_id": item.ID, "qty": qty}}
	cards := []Object{}
	for range count {
		id := p.issue(offer.CardID, offer.Rank, 0, now)
		cards = append(cards, p.cardView(p.card(id)))
	}
	if lesson {
		p.Tutorial = append(p.Tutorial, Tutorial{37, 1, 1})
		return ok(Object{"type": 37, "step": 1, "card": cards, "consume_result": Object{"item": spent}, "achievement": p.goals()})
	}
	out := Object{"card": cards, "consumed_inst_list": spent, "achievement": p.goals()}
	maps.Copy(out, p.quests())
	return ok(out)
}
