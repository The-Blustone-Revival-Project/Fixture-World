// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

const (
	runs       = 20
	runSeconds = 150
)

func (p *Player) dispatchActive() bool { return p.Dispatch != nil && p.Dispatch.Receipt == nil }

func (p *Player) setDeck(f url.Values) Reply {
	var rows []struct {
		Type int
		List []int
	}
	if json.Unmarshal([]byte(f.Get("deck_info")), &rows) != nil || len(rows) == 0 || len(rows) > 4 {
		return reject("invalid deck")
	}
	decks := p.formations()
	seen := [5]bool{}
	for _, row := range rows {
		index := row.Type - 1
		if index < 0 || index >= len(seen) || index == 2 || index >= 3 && p.Club.Season == 0 || seen[index] || len(row.List) == 0 || len(row.List) > 5 {
			return reject("invalid preset")
		}
		seen[index] = true
		var deck [5]int
		copy(deck[:], row.List)
		if !p.formation(deck) {
			return reject("unowned, duplicate or invalid member")
		}
		if decks[index] != deck && ((index == 0 && (p.Battle != nil || p.Search.Active != nil)) || index < 2 && p.dispatchActive() || index == 3 && p.Club.Active != 0) {
			return reject("party busy")
		}
		decks[index] = deck
	}
	p.Deck, p.Preset = decks[0], decks[1]
	p.Club.Attack, p.Club.Defense = decks[3], decks[4]
	return ok(Object{"deck": p.deck()})
}

func (j *Dispatch) view(now int64) Object {
	if j.Count > 0 {
		return j.timedView(now)
	}
	rows := make([]Object, 0, runs)
	for i := 0; i < runs; i++ {
		start := j.Ends - int64((runs-i)*runSeconds)
		end := start + runSeconds
		if start > now {
			start, end = 0, 0
		}
		gold := 55
		if i < 2 {
			gold = 54
		}
		rows = append(rows, Object{"serial": i, "gold": gold, "user_exp": 0, "card_exp": 100, "item": "[]", "begin_utc": start, "end_utc": end})
	}
	return Object{"entrust_id": j.ID, "stage_id": j.Stage, "cnt": runs, "complete_second": runSeconds,
		"skip_price": 0, "entrust_second_per_cost": runSeconds, "list": rows}
}
func (p *Player) dispatchStart(f url.Values, now int64) Reply {
	deckType := f.Get("deck_type")
	stage := f.Get("stage_id")
	if f.Get("is_tuto") != "1" || stage != stageID(4) || f.Get("cnt") != "20" || (deckType != "1" && deckType != "2") {
		return reject("guided dispatch only")
	}
	if p.Last == nil || p.Last.Stage != stageID(5) || p.Stars[stage] == 0 || p.Stars[stageID(6)] != 0 || p.Battle != nil || p.Recruit == 0 {
		return reject("dispatch locked")
	}
	deck := p.Deck
	if deckType == "2" && p.Preset[0] != 0 {
		deck = p.Preset
	}
	if !p.formation(deck) || !slices.Contains(deck[:], p.Recruit) {
		return reject("invalid training party")
	}
	if p.Dispatch == nil {
		// The opening lesson costs no fuel. The identifier is local to this PVID.
		p.Dispatch = &Dispatch{ID: p.Attempt + 1, Stage: stage, Deck: deck, Ends: now + runs*runSeconds}
	} else if !p.dispatchActive() || deck != p.Dispatch.Deck {
		return reject("lesson already used")
	}
	out := p.Dispatch.view(now)
	out["user"] = Object{"ap": p.AP, "ap_charge_time": p.chargeTime("ap")}
	return ok(out)
}

func (p *Player) dispatchAction(path string, f url.Values, now int64) Reply {
	j := p.Dispatch
	id, valid := number(f, "entrust_id")
	if j == nil || !valid || id != j.ID {
		return reject("unknown dispatch")
	}
	if j.Receipt != nil {
		if path == "/mission/EndEntrust" {
			return ok(j.Receipt)
		}
		return reject("collected dispatch")
	}
	if j.Count > 0 {
		return p.timedAction(path, f, now)
	}
	switch path {
	case "/mission/RefreshEntrust":
		return ok(j.view(now))
	case "/mission/SkipEntrust":
		// The Android client submits a time estimate even when displaying free.
		estimate, v := number(f, "use_iap_qty")
		if !v || estimate > runs+1 || f.Get("is_iap_pass") != "0" || f.Get("is_tuto") != "1" || f.Get("serial") != "-1" {
			return reject("invalid tutorial quote")
		}
		j.Ends = min(j.Ends, now)
		out := j.view(now)
		out["user"] = Object{"iap_qty": 0, "free_iap_qty": p.Free}
		return ok(out)
	case "/mission/EndEntrust":
		if now < j.Ends {
			return reject("still running")
		}
		old := p.Gold
		p.Gold += 1098
		cards := []Object{}
		for _, id := range j.Deck {
			if id == 0 {
				continue
			}
			c := p.card(id)
			if c == nil {
				return reject("invalid dispatch member")
			}
			before, amount := c.XP, 2000
			if id == p.Recruit {
				amount = 1500
			}
			c.XP = max(before, min(2900, before+amount))
			cards = append(cards, Object{"inst_id": id, "prev": before, "cur": c.XP})
		}
		xp := pair(p.XP, p.XP)
		xp["max_ap"], xp["ap"] = pair(p.MaxAP, p.MaxAP), Object{"cur": p.AP, "ap_charge_time": p.chargeTime("ap")}
		receipt, err := json.Marshal(Object{"user": nil, "result": Object{"gold": pair(old, p.Gold), "user_exp": xp, "card_exp": cards, "item": []Object{}}})
		if err != nil {
			return Reply{14, nil}
		}
		j.Receipt = receipt
		return ok(j.Receipt)
	}
	return Reply{}
}
