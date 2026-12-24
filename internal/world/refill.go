// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
)

const refillLimit = 3

var refillNames = [...]string{"local_ap", "local_bp"}
var refillAmounts = [...]int{60, 2}
var refillPrices = [...]int{0, 5, 100}

// Fail closed if a new export changes an offer, including a later purchase tier.
func validRefillCatalog(raw []byte) bool {
	type offerRow struct {
		ID     string `json:"item_id"`
		Limit  int    `json:"buy_limit"`
		Qty    int    `json:"provide_qty"`
		Ticket string `json:"ticket_ref_id"`
		Cost   int    `json:"ticket_qty"`
		Prices []struct {
			Type  int `json:"price_type"`
			Count int `json:"buy_cnt"`
			Price int
		} `json:"price_list"`
	}
	var doc struct {
		Item   []struct{ ID, Effect string }
		Offers []offerRow `json:"global_item"`
	}
	if json.Unmarshal(raw, &doc) != nil || len(doc.Offers) != len(refillNames)+1 {
		return false
	}
	j := slices.IndexFunc(doc.Offers, func(r offerRow) bool { return r.ID == "LU003" })
	if j < 0 {
		return false
	}
	bait := doc.Offers[j]
	if bait.Qty != 10 || bait.Limit != refillLimit || bait.Ticket != "" || bait.Cost != 0 || len(bait.Prices) != refillLimit {
		return false
	}
	for i, row := range bait.Prices {
		if row.Type != 1 || row.Count != i+1 || row.Price != 6 {
			return false
		}
	}
	for i, id := range refillNames {
		if !slices.ContainsFunc(doc.Item, func(r struct{ ID, Effect string }) bool {
			return r.ID == id && r.Effect == strconv.Itoa(refillAmounts[i])
		}) {
			return false
		}
		j := slices.IndexFunc(doc.Offers, func(r offerRow) bool { return r.ID == id })
		if j < 0 {
			return false
		}
		offer := doc.Offers[j]
		if offer.Qty != 1 || offer.Limit != refillLimit || offer.Ticket != id+"_coupon" || offer.Cost != 1 || len(offer.Prices) != 2*refillLimit {
			return false
		}
		seen := [3][refillLimit + 1]bool{}
		for _, r := range offer.Prices {
			if r.Type < 1 || r.Type > 2 || r.Count < 1 || r.Count > refillLimit || seen[r.Type][r.Count] || r.Price != refillPrices[r.Type] {
				return false
			}
			seen[r.Type][r.Count] = true
		}
	}
	return true
}

// Counters are visible by payment type, with a shared limit per resource.
type purchases struct{ Manda, Gold, Coupon int }

func (c purchases) total() int { return c.Manda + c.Gold + c.Coupon }

type refillCounts [2]purchases

func (r refillCounts) valid() bool {
	for _, c := range r {
		if c.Manda < 0 || c.Gold < 0 || c.Coupon < 0 || c.Manda > refillLimit || c.Gold > refillLimit || c.Coupon > refillLimit || c.total() > refillLimit {
			return false
		}
	}
	return true
}
func (r refillCounts) inventory() []Object {
	rows := make([]Object, 0, 6)
	for i, c := range r {
		for _, v := range [][2]int{{1, c.Manda}, {2, c.Gold}, {4, c.Coupon}} {
			rows = append(rows, Object{"item_id": refillNames[i], "price_type": v[0], "buy_cnt": v[1]})
		}
	}
	return rows
}
func (p *Player) buyRefill(f url.Values) Reply {
	idx := slices.Index(refillNames[:], f.Get("target_ref_id"))
	qty, q := number(f, "qty")
	payment, m := number(f, "price_type")
	id, o := number(f, "item_inst_id")
	if idx < 0 || !q || qty != 1 || !m || !o || (payment == 4) != (id != 0) || p.Refills[idx].total() >= refillLimit {
		return reject("invalid or exhausted refill")
	}
	resource, current := "ap", &p.AP
	if idx == 1 {
		resource, current = "bp", &p.BP
	}
	if *current > 2147483647-refillAmounts[idx] {
		return reject("capacity exceeded")
	}
	c := &p.Refills[idx]
	var count *int
	user := Object{}
	out := Object{"achievement": []Object{}, "jackpot_level": 1, "jackpot_multiply": 1, "user": user, "consumed_inst_list": []Object{}}
	switch payment {
	case 1:
		if p.Free < refillPrices[1] {
			return reject("insufficient free Manda")
		}
		before := p.Free
		p.Free -= refillPrices[1]
		user["iap"] = p.manda(before)
		count = &c.Manda
	case 2:
		if p.Gold < refillPrices[2] {
			return reject("insufficient rupees")
		}
		before := p.Gold
		p.Gold -= refillPrices[2]
		user["gold"] = pair(before, p.Gold)
		count = &c.Gold
	case 4:
		n := slices.IndexFunc(p.Items, func(item Item) bool { return item.ID == id })
		if n < 0 || p.Items[n].Ref != refillNames[idx]+"_coupon" || p.Items[n].Lock != 0 || p.Items[n].Qty < 1 {
			return reject("coupon unavailable")
		}
		p.Items[n].Qty--
		out["target_item_inst"] = Object{"inst_id": id, "qty": p.Items[n].Qty}
		if p.Items[n].Qty == 0 {
			p.Items = slices.Delete(p.Items, n, n+1)
		}
		count = &c.Coupon
	default:
		return reject("unknown payment")
	}
	*count++
	out["target_inst"] = Object{"item_id": refillNames[idx], "price_type": payment, "buy_cnt": pair(*count-1, *count)}
	delta := pair(*current, *current+refillAmounts[idx])
	*current += refillAmounts[idx]
	delta[resource+"_charge_time"] = p.chargeTime(resource)
	user[resource] = delta
	return ok(out)
}
