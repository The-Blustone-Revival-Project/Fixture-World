// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/url"
	"strconv"
)

// The weekly summary includes an id. Requirement purchases carry only a
// type, so each type has one nonrenewable window in the player's history.
type dealHistory struct {
	WeeklyEnd int64
	Offers    [5]struct {
		End    int64
		Bought bool
	}
}

func (h dealHistory) valid() bool {
	if h.WeeklyEnd < 0 || h.WeeklyEnd != 0 && monday(h.WeeklyEnd) != h.WeeklyEnd {
		return false
	}
	for _, r := range h.Offers {
		if r.End < 0 || r.Bought && r.End == 0 {
			return false
		}
	}
	return true
}

type deal struct {
	title              string
	cost, gold, ap, bp int
}

var weeklyDeal = deal{"Village supplies", 2, 500, 12, 0}
var offers = [5]deal{
	{"Fuel reserve", 1, 0, 25, 0},
	{"Training funds", 2, 1200, 0, 0},
	{"Veteran hunter supplies", 3, 1500, 15, 0},
	{"Challenge supplies", 2, 250, 0, 3},
	{"Expedition supplies", 3, 500, 30, 1},
}

func (p *Player) eligibleDeal(i int) bool {
	if len(p.Stars) < 10 || p.Free > 100 {
		return false
	}
	switch i {
	case 0:
		return p.AP <= 100
	case 1:
		return p.Gold <= 50000
	case 2:
		for _, c := range p.Cards {
			if !isTrainer(c.Ref) && c.Rank == 4 && c.XP >= 2900 {
				return true
			}
		}
	case 3:
		return p.BP <= 5
	case 4:
		return len(p.Stars) >= 25
	}
	return false
}

func (d deal) detail(end int64) Object {
	// Both arrays are JSON strings in ParseDetail and ParseRequirement.
	return Object{"end_dtm": end, "title": d.title, "org_price": d.cost * 2, "price": d.cost, "price_type": 1,
		"rupee": d.gold, "ap": d.ap, "bp": d.bp, "item_list": "[]", "card_list": "[]"}
}

func (p *Player) hotDeal(path string, f url.Values, now int64) Reply {
	// No client-supplied amounts, currency choice or real billing receipts.
	for key := range f {
		switch key {
		case "app_code", "app_ver", "market", "pvid", "otp", "id", "type":
		default:
			return reject("unexpected offer field")
		}
	}
	switch path {
	case "/shop/GetHotDealRequirement", "/shop/BuyHotDealRequirementItem":
		index, err := strconv.Atoi(f.Get("type"))
		if err != nil || strconv.Itoa(index) != f.Get("type") || f.Has("id") || !p.eligibleDeal(index) {
			return reject("ineligible offer")
		}
		r := &p.Deals.Offers[index]
		if path == "/shop/GetHotDealRequirement" && r.End == 0 {
			r.End = now + 1800
		}
		if r.Bought || r.End <= now {
			return reject("offer unavailable")
		}
		if path == "/shop/GetHotDealRequirement" {
			return ok(offers[index].detail(r.End))
		}
		reply := p.buyOffer(offers[index])
		if reply.Code == 1 {
			r.Bought = true
		}
		return reply
	case "/shop/GetHotDealSummaryList", "/shop/GetHotDealDetail", "/shop/BuyHotDealItem":
		end := monday(now) + 7*daySeconds
		id := "village-" + strconv.FormatInt(end, 10)
		active := len(p.Stars) >= 10 && p.Deals.WeeklyEnd < end
		if f.Has("type") {
			return reject("wrong offer selector")
		}
		if path == "/shop/GetHotDealSummaryList" {
			if f.Has("id") {
				return reject("unexpected offer selector")
			}
			if !active {
				return ok([]Object{})
			}
			return ok([]Object{{"id": id, "end_dtm": end, "icon_res": "ICONHOTANI"}})
		}
		if !active || f.Get("id") != id {
			return reject("offer unavailable")
		}
		if path == "/shop/GetHotDealDetail" {
			item := weeklyDeal.detail(end)
			item["id"] = id
			return ok(item)
		}
		reply := p.buyOffer(weeklyDeal)
		if reply.Code == 1 {
			p.Deals.WeeklyEnd = end
		}
		return reply
	}
	return reject("unknown offer")
}

func (p *Player) buyOffer(d deal) Reply {
	if d.cost <= 0 || p.Free < d.cost || p.Gold > 2147483647-d.gold || p.AP > 2147483647-d.ap || p.BP > 2147483647-d.bp {
		return reject("insufficient balance or capacity")
	}
	p.Free -= d.cost
	p.Gold += d.gold
	p.AP += d.ap
	p.BP += d.bp
	ap, bp := pair(p.AP-d.ap, p.AP), pair(p.BP-d.bp, p.BP)
	ap["ap_charge_time"], bp["bp_charge_time"] = p.chargeTime("ap"), p.chargeTime("bp")
	// CSRIAPHotDeal::ParseBuy consumes absolute wallet values and stat pairs.
	user := Object{"iap": Object{"iap_qty": 0, "free_iap_qty": p.Free}, "gold": pair(p.Gold-d.gold, p.Gold),
		"exp": pair(p.XP, p.XP), "ap": ap, "bp": bp}
	return ok(Object{"user": user, "item": []Object{}, "card": []Object{}})
}
