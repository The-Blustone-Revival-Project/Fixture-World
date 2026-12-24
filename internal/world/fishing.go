// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"maps"
	"net/url"
	"slices"
)

type fishResult struct {
	Fish   string `json:"fish_id"`
	Grade  int    `json:"grade"`
	Length int    `json:"length"`
}
type castTerms struct {
	Settlement string
	Place      string `json:"place_id"`
	Lure       string `json:"lure_id"`
	Distance   int    `json:"cast_dist"`
	Tuning     Object
	Outcomes   []fishResult
}
type cast struct {
	Log, Bait int
	Terms     castTerms
}
type Fishing struct {
	Purchases int
	Lesson    bool
	Active    *cast
	Best      *fishResult
	// Each grade is bound to the actual instance returned by ParseEnd.
	Grades map[int]int
}

func (v Village) fishPrice(ref string, grade int) int {
	if grade < 1 || grade > 3 {
		return 0
	}
	for _, r := range v.Fishing.Prices {
		if r["fish_id"] == ref {
			price, _ := r[[]string{"b_price", "s_price", "g_price"}[grade-1]].(float64)
			if price > 0 && price <= 2147483647 && float64(int(price)) == price {
				return int(price)
			}
		}
	}
	return 0
}

func (v Village) validFishing(items map[string]int) bool {
	if len(v.Fishing.Casts) != 3 || len(v.Fishing.Pools) != 1 || len(v.Fishing.Prices) != 1 {
		return false
	}
	pool := v.Fishing.Pools[0]
	for i, t := range v.Fishing.Casts {
		if t.Settlement != "sell" && t.Settlement != "keep" {
			return false
		}
		if t.Distance != i+1 || t.Place == "" || len(t.Outcomes) != 1 || t.Lure != pool["lure_id"] || t.Tuning["wait_time"] == nil {
			return false
		}
		r := t.Outcomes[0]
		if r.Fish != pool["fish_id"] || r.Grade != i+1 || r.Length <= 0 || v.fishPrice(r.Fish, r.Grade) == 0 {
			return false
		}
		// Neither the reserved lure nor graded fish may be sold at ordinary item prices.
		for _, ref := range []string{r.Fish, t.Lure} {
			if price, ok := items[ref]; !ok || price != 0 {
				return false
			}
		}
	}
	return true
}

func (p *Player) validFishing() bool {
	state := p.Fishing
	if state.Purchases < 0 || state.Purchases > refillLimit {
		return false
	}
	if !state.Lesson {
		return state.Active == nil && state.Best == nil && len(state.Grades) == 0
	}
	if len(p.Stars) < 27 || state.Best == nil || state.Best.Fish == "" || state.Best.Grade < 1 || state.Best.Grade > 3 || state.Best.Length <= 0 {
		return false
	}
	matched := 0
	bait := false
	for _, it := range p.Items {
		if grade, ok := state.Grades[it.ID]; ok {
			if grade < 1 || grade > 3 || it.Ref != state.Best.Fish || it.Qty != 1 {
				return false
			}
			matched++
		}
		if a := state.Active; a != nil && it.ID == a.Bait && it.Ref == a.Terms.Lure && it.Lock == 0 {
			bait = true
		}
	}
	a := state.Active
	return matched == len(state.Grades) && (a == nil || bait && a.Log > 0 && a.Log < p.NextID && len(a.Terms.Outcomes) == 1)
}

func (state Fishing) counts(ref string) Object {
	var n [4]int
	for _, grade := range state.Grades {
		n[grade]++
	}
	return Object{"fish_id": ref, "b_cnt": n[1], "s_cnt": n[2], "g_cnt": n[3]}
}

func (v Village) fish(p *Player, path string, f url.Values) Reply {
	state := &p.Fishing
	switch path {
	case "/fishing/GetInven":
		if len(state.Grades) == 0 {
			return ok([]Object{})
		}
		return ok([]Object{state.counts(state.Best.Fish)})
	case "/fishing/GetRecord":
		if state.Best == nil {
			return ok([]Object{})
		}
		return ok([]fishResult{*state.Best})
	}
	if len(p.Stars) < 27 {
		return reject("ice fishing locked")
	}
	switch path {
	case "/fishing/Begin":
		distance, okDist := number(f, "cast_dist")
		if !okDist || !state.Lesson || distance < 1 || distance > len(v.Fishing.Casts) {
			return reject("invalid cast")
		}
		t := v.Fishing.Casts[distance-1]
		if f.Get("place_id") != t.Place || f.Get("lure_id") != t.Lure {
			return reject("unknown fishing site or lure")
		}
		// Missing the pull returns bait locally without EndWithSell. A different
		// cast replaces that reservation and invalidates the old log.
		if a := state.Active; a == nil || a.Terms.Distance != distance || a.Terms.Place != t.Place || a.Terms.Lure != t.Lure {
			i := slices.IndexFunc(p.Items, func(it Item) bool { return it.Ref == t.Lure && it.Lock == 0 && it.Qty > 0 })
			if i < 0 {
				return reject("bait unavailable")
			}
			state.Active = &cast{p.NextID, p.Items[i].ID, t}
			p.NextID++
		}
		out := maps.Clone(state.Active.Terms.Tuning)
		out["log_id"] = state.Active.Log
		out["achievement"] = p.goals()
		return ok(out)
	case "/fishing/SellFish":
		grade, _ := number(f, "grade")
		qty, _ := number(f, "qty")
		return v.sellFish(p, f.Get("fish_id"), grade, qty)
	case "/fishing/EndWithSell":
		win, valid := number(f, "is_win")
		if !valid || win > 1 {
			return reject("invalid catch result")
		}
		lesson := f.Get("log_id") == "-1"
		autoSell := lesson
		consumed := []Object{}
		result := v.Fishing.Casts[0].Outcomes[0]
		if lesson {
			if state.Lesson || win != 1 {
				return reject("invalid practice catch")
			}
			state.Lesson = true
		} else {
			id, valid := number(f, "log_id")
			a := state.Active
			if !valid || a == nil || a.Log != id {
				return reject("missing cast")
			}
			index := slices.IndexFunc(p.Items, func(it Item) bool { return it.ID == a.Bait && it.Ref == a.Terms.Lure && it.Lock == 0 })
			if index < 0 {
				return reject("reserved bait missing")
			}
			p.Items[index].Qty--
			if p.Items[index].Qty == 0 {
				p.Items = slices.Delete(p.Items, index, index+1)
			}
			consumed = append(consumed, Object{"inst_id": a.Bait, "qty": 1})
			result = a.Terms.Outcomes[0]
			autoSell = a.Terms.Settlement == "sell"
			state.Active = nil
		}
		out := Object{"consumed_inst_list": consumed, "achievement": p.goals(), "fish_id": "", "grade": 0, "length": 0}
		if win == 0 {
			return ok(out)
		}
		if state.Best == nil || state.Best.Length < result.Length {
			state.Best = &result
		}
		if state.Grades == nil {
			state.Grades = map[int]int{}
		}
		id := p.NextID
		p.NextID++
		p.Items = append(p.Items, Item{ID: id, Ref: result.Fish, Qty: 1})
		state.Grades[id] = result.Grade
		added := []Object{{"inst_id": id, "ref_id": result.Fish, "added": 1}}
		out["fish_id"], out["grade"], out["length"] = result.Fish, result.Grade, result.Length
		if autoSell {
			sale := v.sellFish(p, result.Fish, result.Grade, 1)
			if sale.Code != 1 {
				return sale
			}
			out["sell"] = sale.Data
		}
		if lesson {
			added = append(added, p.grantStack(v.Fishing.Casts[0].Lure, 3))
		}
		out["item"] = added
		return ok(out)
	}
	return reject("unknown fishing operation")
}

// Use spent quantities for item deltas and absolute remaining counts for ParseSell.
func (v Village) sellFish(p *Player, ref string, grade, qty int) Reply {
	price := v.fishPrice(ref, grade)
	if qty < 1 || qty > len(p.Fishing.Grades) || price <= 0 || price > (4294967295-p.Gold)/qty {
		return reject("invalid sale")
	}
	items := []Object{}
	for _, it := range p.Items {
		if it.Ref == ref && p.Fishing.Grades[it.ID] == grade && it.Lock == 0 {
			items = append(items, Object{"inst_id": it.ID, "qty": 1})
			if len(items) == qty {
				break
			}
		}
	}
	if len(items) != qty {
		return reject("fish unavailable")
	}
	sold := map[int]bool{}
	for _, row := range items {
		id := row["inst_id"].(int)
		delete(p.Fishing.Grades, id)
		sold[id] = true
	}
	p.Items = slices.DeleteFunc(p.Items, func(i Item) bool { return sold[i.ID] })
	before := p.Gold
	p.Gold += price * qty
	return ok(Object{"user": Object{"gold": pair(before, p.Gold)}, "item": items, "sell_result": p.Fishing.counts(ref)})
}

func (p *Player) buyBait(f url.Values) Reply {
	if len(p.Stars) < 27 || f.Get("qty") != "1" || f.Get("price_type") != "1" || f.Get("item_inst_id") != "0" || p.Free < 6 || p.Fishing.Purchases >= refillLimit {
		return reject("bait purchase unavailable")
	}
	p.Free -= 6
	p.Fishing.Purchases++
	change := p.grantStack("LU003", 10)
	change["qty"] = 10
	return ok(Object{"item": []Object{change}, "jackpot_level": 1, "jackpot_multiply": 1, "user": Object{"iap": Object{"iap_qty": 0, "free_iap_qty": p.Free}},
		"target_inst": Object{"item_id": "LU003", "price_type": 1, "buy_cnt": pair(p.Fishing.Purchases-1, p.Fishing.Purchases)}, "consumed_inst_list": []Object{}})
}
