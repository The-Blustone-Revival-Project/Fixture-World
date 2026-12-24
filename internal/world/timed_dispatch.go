// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

// Capture the complete terms when spending fuel. Existing jobs must still
// settle at their quoted rates if a reference export changes mid-flight.
func (s *Server) ordinaryDispatch(p *Player, f url.Values, now int64, instant bool) Reply {
	n, valid := number(f, "cnt")
	stage := f.Get("stage_id")
	if !valid || n < 1 || n > runs || len(p.Stars) < 5 || p.Stars[stage] != 3 ||
		f.Get("deck_type") != "2" || !p.formation(p.Preset) ||
		p.Battle != nil || p.Search.Active != nil || p.Abyss.Active != nil || p.Club.Active != 0 {
		return reject("dispatch unavailable")
	}
	if instant && (f.Has("is_tuto") || p.AutoPassUntil <= now) || !instant && f.Get("is_tuto") != "0" {
		return reject("invalid dispatch mode")
	}
	reply := func() Object {
		out := p.Dispatch.view(now)
		out["user"] = Object{"ap": p.AP, "ap_charge_time": p.chargeTime("ap")}
		return out
	}
	if p.dispatchActive() {
		j := p.Dispatch
		if instant || j.Count != n || j.Stage != stage || j.Deck != p.Preset {
			return reject("dispatch in progress")
		}
		return ok(reply())
	}
	i := slices.IndexFunc(s.stages[:stageCount], func(r Stage) bool { return r.ID == stage })
	if i < 0 || s.stages[i].Cost < 1 || n > p.AP/s.stages[i].Cost {
		return reject("insufficient fuel")
	}
	terms := s.stages[i]
	id := p.Attempt + 1
	if p.Dispatch != nil {
		id = max(id, p.Dispatch.ID+1)
	}
	p.AP -= n * terms.Cost
	p.Dispatch = &Dispatch{ID: id, Stage: stage, Deck: p.Preset, Started: now, Ends: now + int64(n*runSeconds), Count: n, Terms: terms}
	if !instant {
		return ok(reply())
	}
	p.Dispatch.Finished = now
	start := reply()
	skip := p.finishView(now)
	end := p.settleDispatch()
	if end.Code != 1 {
		return end
	}
	return ok(Object{"entrust": Object{"data": start}, "skip": Object{"data": skip}, "end": Object{"data": end.Data}})
}

// The client divides whole seconds remaining by the rate and adds one.
// A full-price finish is only accepted for a currently running job.
func (j *Dispatch) quote(now int64) int {
	if j.Finished != 0 || now >= j.Ends {
		return 0
	}
	return int((j.Ends-now)/runSeconds) + 1
}
func (j *Dispatch) timedView(now int64) Object {
	list := make([]Object, 0, j.Count)
	for i := 0; i < j.Count; i++ {
		start := j.Started + int64(i*runSeconds)
		end := start + runSeconds
		if j.Finished != 0 {
			start, end = min(start, j.Finished), min(end, j.Finished)
		} else if start > now {
			start, end = 0, 0
		}
		list = append(list, Object{"serial": i, "gold": j.Terms.Gold, "user_exp": j.Terms.Team, "card_exp": j.Terms.Hunter, "item": "[]", "begin_utc": start, "end_utc": end})
	}
	return Object{"entrust_id": j.ID, "stage_id": j.Stage, "cnt": j.Count, "complete_second": runSeconds, "skip_price": j.quote(now), "entrust_second_per_cost": runSeconds, "list": list}
}
func (p *Player) finishView(now int64) Object {
	out := p.Dispatch.view(now)
	out["user"] = Object{"iap_qty": 0, "free_iap_qty": p.Free}
	return out
}

func (p *Player) timedAction(path string, f url.Values, now int64) Reply {
	j := p.Dispatch
	if now < j.Started {
		return reject("clock precedes dispatch")
	}
	switch path {
	case "/mission/RefreshEntrust":
		return ok(j.view(now))
	case "/mission/SkipEntrust":
		fee, okFee := number(f, "use_iap_qty")
		pass := f.Get("is_iap_pass")
		if !okFee || f.Get("serial") != "-1" || f.Get("is_tuto") != "0" || (pass != "0" && pass != "1") {
			return reject("invalid finish request")
		}
		if j.Finished != 0 {
			if j.Fee == fee && (pass == "1") == (fee == 0) {
				return ok(p.finishView(now))
			}
			return reject("dispatch finished")
		}
		if now >= j.Ends {
			return reject("collect finished dispatch")
		}
		if pass == "1" {
			if p.AutoPassUntil <= now || fee != 0 {
				return reject("pass unavailable")
			}
		} else if fee != j.quote(now) || p.Free < fee {
			return reject("invalid finish price")
		}
		p.Free -= fee
		j.Finished, j.Fee = now, fee
		return ok(p.finishView(now))
	case "/mission/EndEntrust":
		if j.Finished == 0 && now < j.Ends {
			return reject("still running")
		}
		return p.settleDispatch()
	}
	return reject("unknown dispatch action")
}
func (p *Player) settleDispatch() Reply {
	j := p.Dispatch
	if p.Gold > 2147483647-j.Terms.Gold*j.Count {
		return reject("wallet capacity")
	}
	user := p.rewardUser(j.Terms.Gold*j.Count, j.Terms.Team*j.Count, 0)
	xp := user["exp"].(Object)
	xp["ap"] = Object{"cur": p.AP, "ap_charge_time": p.chargeTime("ap")}
	cards := []Object{}
	for _, id := range j.Deck {
		if id == 0 {
			continue
		}
		c := p.card(id)
		if c == nil {
			return reject("dispatch member unavailable")
		}
		before := c.XP
		c.XP = max(before, min(2900, before+j.Count*j.Terms.Hunter))
		cards = append(cards, Object{"inst_id": id, "prev": before, "cur": c.XP})
	}
	receipt, err := json.Marshal(Object{"user": nil, "result": Object{"gold": user["gold"], "user_exp": xp, "card_exp": cards, "item": []Object{}}})
	if err != nil {
		return Reply{14, nil}
	}
	j.Receipt = receipt
	return ok(j.Receipt)
}
