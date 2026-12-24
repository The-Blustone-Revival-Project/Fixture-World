// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
)

// The guide identifies the route selector and the two equal ID fields.
// The daily schedule, local prices and contents are fixture choices.
type campaignOffer struct {
	path, title, card string
	cost              int
}

var campaigns = [...]campaignOffer{
	{"/shop/GachaEvent", "Snowfield patrol", "015", 1},
	{"/gacha_period/DrawGacha", "Daily recruit", "021", 0},
	{"/skin/Gacha", "Tyltyl's wardrobe", outfitCard, 1},
}

func (p *Player) nextOutfit() string {
	if !p.done(34, 0) || !slices.ContainsFunc(p.Cards, func(c Card) bool { return c.Ref == outfitCard }) {
		return ""
	}
	for _, ref := range []string{"S1_local_outfit_c004a", "S1_local_outfit_c004b", "S1_local_outfit_c004c"} {
		if !slices.ContainsFunc(p.Skins, func(s Skin) bool { return s.Ref == ref }) {
			return ref
		}
	}
	return ""
}

func (s *Server) campaign(p *Player, path string, f url.Values, now int64) Reply {
	list := path == "/shop/GetGachaEventRef2" || path == "/gacha_period/GetInst"
	rows := []Object{}
	periods := []Object{}
	start := p.Journal.Day * daySeconds
	end := start + daySeconds
	for i, c := range campaigns {
		if len(p.Stars) < 8 || !p.done(2, 1) || p.Journal.RecruitDraws[i] {
			continue
		}
		period := c.path == "/gacha_period/DrawGacha"
		skin := c.path == "/skin/Gacha"
		ref := c.card
		if skin {
			ref = p.nextOutfit()
			if ref == "" {
				continue
			}
		} else if len(p.Cards) >= 100 || s.strength[hunterRank{ref, 2}] == nil {
			continue
		}
		id := "local_" + strconv.FormatInt(p.Journal.Day, 10) + "_" + strconv.Itoa(i)
		// A direct Boutique purchase can advance nextOutfit between preview
		// and draw. Both native selectors must still identify the same prize.
		if skin {
			id += "_" + ref
		}
		if list {
			if path == "/gacha_period/GetInst" {
				if period {
					rows = append(rows, Object{"event_id": id, "cnt": 0})
				}
				continue
			}
			// FUN_0161a9dc in the recovered global.cpp parses the event
			// array separately from its period bindings. The target list is
			// JSON inside a string. CreateEventCell appends .png to res_id.
			flag, art := 0, "patrol"
			if skin {
				flag, art = 1, "wardrobe"
			}
			prices := []Object{}
			if period {
				art = "daily"
				periods = append(periods, Object{"event_id": id, "binding_event_id": id, "is_skin_gacha": 0,
					"max_cnt_per_day": 1, "price": c.cost, "price_type": 8, "draw_cnt": 1,
					"begin_utc": start, "end_utc": end, "title": c.title, "desc": "One free draw"})
			} else {
				prices = append(prices, Object{"price_type": 8, "price": c.cost, "cnt": 1})
			}
			targets, _ := json.Marshal([]Object{{"id": c.card}})
			row := Object{"id": id, "title": c.title, "desc": "One draw per day", "option": "",
				"res_id": eventRoot + art, "uri": "", "end_dtm": end, "is_contain_skin": flag,
				"target_char_id": string(targets), "price_list": prices}
			if skin {
				row["skin_list"] = []string{ref}
			}
			rows = append(rows, row)
			continue
		}
		if c.path != path || f.Get("event_id") != id || f.Get("ge_id") != id {
			continue
		}
		bonus, err := strconv.ParseInt(f.Get("bonus_level"), 10, 32)
		if err != nil || bonus < 0 || bonus > 2 || f.Get("cnt") != "1" || p.Battle != nil || p.Abyss.Active != nil || p.Free < c.cost {
			return reject("event draw unavailable")
		}
		before := p.Free
		p.Free -= c.cost
		p.Journal.RecruitDraws[i] = true
		out := Object{"cnt": 1, "cost": c.cost, "granted": 1, "event_id": id, "left_count": 0,
			"user":  Object{"iap_qty": 0, "free_iap_qty": p.Free, "iap": p.manda(before), "gold": Object{"cur": p.Gold}},
			"point": pair(p.Mileage, p.Mileage), "consumed_inst_list": []Object{},
			"item": []Object{}, "card_list": []Object{}, "skin_list": []Object{}}
		if skin {
			item := Skin{ID: p.NextID, Ref: ref}
			p.NextID++
			p.Skins = append(p.Skins, item)
			out["skin_list"] = []Object{{"inst_id": item.ID, "ref_id": item.Ref, "is_skin": 1, "index_id": 0, "is_duplicate": 0}}
		} else {
			duplicate := 0
			if p.Book[ref] > 0 {
				duplicate = 1
			}
			key := p.issue(ref, 2, 0, now)
			card := p.card(key).wire()
			card["index_id"], card["is_duplicate"], card["is_skin"] = 0, duplicate, 0
			card["reward"] = Object{"ref_id": ref, "qty": 1}
			out["card_list"] = []Object{card}
		}
		out["achievement"] = p.goals()
		return ok(out)
	}
	if path == "/shop/GetGachaEventRef2" {
		return ok(Object{"event": rows, "period": periods})
	}
	if list {
		return ok(Object{"period_inst": rows})
	}
	return reject("event closed or unknown")
}
