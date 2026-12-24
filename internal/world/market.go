// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/url"
	"slices"
	"time"
)

type shelf struct {
	ID, Currency string
	Interval     int64
	Reset        int
	Pages        [2][]marketOffer
}
type marketOffer struct {
	Serial, Price, Qty                   int
	Item                                 string `json:"item_id"`
	Sold                                 bool   `json:"sold_out"`
	Product                              int    `json:"product_type"`
	Rank, Daily, Weekly, Monthly, Shared int
}

// Store one counter per offer and period, independent of the number of
// refreshes. Sequence invalidates retries on shelves that don't rotate.
type MarketState struct {
	ResetShop           string
	ResetDay, ResetSlot int64
	Lots                map[string]lot
	Shared              map[string]lotCount
}
type lot struct {
	Issue            int64
	Sequence         int
	Day, Week, Month lotCount
}
type lotCount struct {
	Period int64
	N      int
}

func (c lotCount) exhausted(period int64, max int) bool {
	return max > 0 && c.Period == period && c.N >= max
}
func (c *lotCount) buy(period int64) {
	if c.Period != period {
		*c = lotCount{Period: period}
	}
	c.N++
}

func isTrainer(ref string) bool {
	switch ref {
	case "901", "902", "903", "904", "912", "913", "914":
		return true
	}
	return false
}

type window struct {
	day, week, month, slot, issue, deadline int64
	page, used                              int
}

func (shop shelf) window(m MarketState, now int64) window {
	utc := time.Unix(now, 0).UTC()
	day := now / daySeconds
	w := window{day: day, week: (day + 3) / 7, month: int64(utc.Year()*12 + int(utc.Month()))}
	if shop.Reset == 0 || m.ResetShop != "" && m.ResetDay == day {
		w.used = 1
	}
	if shop.Interval > 0 {
		w.slot = now / shop.Interval
		w.deadline = (w.slot + 1) * shop.Interval
		w.issue = w.slot * 2
		w.page = int(w.slot % 2)
		if m.ResetShop == shop.ID && m.ResetSlot == w.slot {
			w.issue++
			w.page = 1 - w.page
		}
	}
	return w
}

func (shop shelf) quote(p *Player, w window, r marketOffer) (int, bool) {
	m := p.Market
	l := m.Lots[shop.ID+"/"+r.Item]
	sold := r.Sold || l.Day.exhausted(w.day, r.Daily) || l.Week.exhausted(w.week, r.Weekly) ||
		l.Month.exhausted(w.month, r.Monthly) || m.Shared[r.Item].exhausted(w.day, r.Shared)
	if i := slices.Index(refillNames[:], r.Item); i >= 0 && p.Refills[i].total() >= refillLimit {
		sold = true
	}
	seq := l.Sequence
	if shop.Interval > 0 {
		seq = int(w.issue)
		sold = sold || l.Sequence > 0 && l.Issue == w.issue
	}
	serial := seq*64 + r.Serial
	return serial, sold || serial > 2147483647
}

func (shop shelf) view(p *Player, now int64) Object {
	w := shop.window(p.Market, now)
	rows := []Object{}
	for _, r := range shop.Pages[w.page] {
		serial, sold := shop.quote(p, w, r)
		rows = append(rows, Object{"serial": serial, "item_id": r.Item, "price": r.Price, "qty": r.Qty, "sold_out": sold, "product_type": r.Product, "res_id": ""})
	}
	return Object{"shop_id": shop.ID, "refresh_datetime": w.deadline, "reset_cnt": w.used, "item_list": rows}
}

func (s *Server) market(p *Player, path string, f url.Values, now int64) Reply {
	if path == "/lobby/GetShopInst" {
		rows := []Object{}
		for _, shop := range s.stock {
			rows = append(rows, shop.view(p, now))
		}
		return ok(Object{"list": rows})
	}
	i := slices.IndexFunc(s.stock, func(shop shelf) bool { return shop.ID == f.Get("shop_id") })
	if i < 0 {
		return reject("unknown market")
	}
	shop := s.stock[i]
	if path == "/shop/Refresh" {
		return ok(shop.view(p, now))
	}
	if len(p.Stars) < 21 {
		return reject("clear Area 21 first")
	}
	price, v := number(f, "price")
	if !v || price < 1 {
		return reject("invalid price")
	}
	w := shop.window(p.Market, now)
	if path == "/shop/Reset" {
		if w.used != 0 || price != shop.Reset || p.Free < price {
			return reject("reset unavailable")
		}
		p.Free -= price
		p.Market.ResetShop, p.Market.ResetDay, p.Market.ResetSlot = shop.ID, w.day, w.slot
		out := shop.view(p, now)
		out["user"] = Object{"iap": p.manda(p.Free + price)}
		out["achievement"] = []Object{}
		return ok(out)
	}
	serial, valid := number(f, "serial")
	if !valid || f.Get("cnt") != "1" {
		return reject("invalid purchase")
	}
	for _, r := range shop.Pages[w.page] {
		id, sold := shop.quote(p, w, r)
		if !sold && serial == id && r.Item == f.Get("item_id") && price == r.Price {
			return shop.purchase(p, w, r, id, now)
		}
	}
	return reject("unavailable or stale offer")
}

func debitMarket(p *Player, currency string, price int, user Object) ([]Object, bool) {
	items := []Object{}
	switch currency {
	case "FMD1":
		if p.Free < price {
			return nil, false
		}
		p.Free -= price
		user["iap"] = p.manda(p.Free + price)
	case "RP1", "FC1":
		balance, field := &p.Gold, "gold"
		if currency == "FC1" {
			balance, field = &p.Club.Honor, "honor"
		}
		if *balance < price {
			return nil, false
		}
		*balance -= price
		user[field] = pair(*balance+price, *balance)
	case "EM02", "LCOIN", "HMEDAL":
		index := -1
		for i, it := range p.Items {
			if it.Ref != currency {
				continue
			}
			if index >= 0 || it.Lock != 0 || it.Qty < price {
				return nil, false
			}
			index = i
		}
		if index < 0 {
			return nil, false
		}
		it := &p.Items[index]
		it.Qty -= price
		items = append(items, Object{"inst_id": it.ID, "qty": price})
		if it.Qty == 0 {
			p.Items = slices.Delete(p.Items, index, index+1)
		}
	default:
		return nil, false
	}
	return items, true
}

func (shop shelf) purchase(p *Player, w window, r marketOffer, serial int, now int64) Reply {
	user, add := Object{}, Object{}
	consumed, paid := debitMarket(p, shop.Currency, r.Price, user)
	if !paid {
		return reject("insufficient market balance")
	}
	switch i := slices.Index(refillNames[:], r.Item); {
	case i >= 0:
		// The market posts its own rupee price, but shares the refill cap.
		if r.Qty != refillAmounts[i] || shop.Currency != "RP1" {
			return reject("invalid resource")
		}
		balance, field := &p.AP, "ap"
		if i == 1 {
			balance, field = &p.BP, "bp"
		}
		if *balance > 2147483647-r.Qty {
			return reject("capacity")
		}
		*balance += r.Qty
		p.Refills[i].Gold++
		d := pair(*balance-r.Qty, *balance)
		d[field+"_charge_time"] = p.chargeTime(field)
		user[field] = d
	case r.Product == 1:
		if !isTrainer(r.Item) || r.Rank < 1 || r.Rank > 5 || len(p.Cards)+r.Qty > 100 {
			return reject("trainer unavailable")
		}
		cards := []Object{}
		for n := 0; n < r.Qty; n++ {
			cards = append(cards, p.card(p.issue(r.Item, r.Rank, 0, now)).wire())
		}
		add["card"] = cards
	default:
		add["item"] = []Object{p.grantStack(r.Item, r.Qty)}
	}
	m := &p.Market
	if m.Lots == nil {
		m.Lots = map[string]lot{}
	}
	key := shop.ID + "/" + r.Item
	l := m.Lots[key]
	l.Sequence++
	l.Issue = w.issue
	l.Day.buy(w.day)
	l.Week.buy(w.week)
	l.Month.buy(w.month)
	m.Lots[key] = l
	if r.Shared > 0 {
		if m.Shared == nil {
			m.Shared = map[string]lotCount{}
		}
		count := m.Shared[r.Item]
		count.buy(w.day)
		m.Shared[r.Item] = count
	}
	return ok(Object{"shop_id": shop.ID, "serial": serial, "achievement": []Object{}, "user": user, "consume_result": Object{"item": consumed}, "add_result": add})
}
