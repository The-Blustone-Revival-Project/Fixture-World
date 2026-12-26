// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

type Stage struct {
	Items  []string `json:"item"`
	ID     string   `json:"id"`
	Gold   int      `json:"gold"`
	Cost   int      `json:"ap_cost"`
	Team   int      `json:"group_exp"`
	Hunter int      `json:"character_exp"`
}
type Battle struct {
	ID      int    `json:"battle_id"`
	Stage   Stage  `json:"terms"`
	Deck    [5]int `json:"deck_inst_ids"`
	Started int64  `json:"started_at"`
}
type Settlement struct {
	Stage   string
	Clear   int
	Receipt json.RawMessage `json:",omitempty"`
}
type Dispatch struct {
	// Zero Count identifies a guided dispatch, including existing version 1 jobs.
	Count    int
	Terms    Stage
	Started  int64
	Finished int64
	Fee      int
	ID       int
	Stage    string
	Deck     [5]int
	Ends     int64
	Receipt  json.RawMessage `json:",omitempty"`
}

func (p *Player) start(stages []Stage, f url.Values, now int64) Reply {
	var st Stage
	stage := cruiseStage(f.Get("stage_id"))
	for i, v := range stages {
		if v.ID == stage && i <= len(p.Stars) {
			st = v
			break
		}
	}
	if st.ID == "" || !p.done(0, 5) {
		return reject("stage locked")
	}
	deck := p.Deck
	for i := 0; i < 4; i++ {
		key := "deck_inst_id_" + strconv.Itoa(i+1)
		if f.Has(key) {
			id, valid := number(f, key)
			if !valid {
				return reject("invalid member")
			}
			deck[i] = id
		}
	}
	if !p.formation(deck) {
		return reject("invalid party")
	}
	replay := p.Battle != nil
	if replay {
		if p.Battle.Stage.ID != st.ID || p.Battle.Deck != deck {
			return reject("battle in progress")
		}
	} else {
		if p.AP < st.Cost || (p.Dispatch != nil && p.Dispatch.Receipt == nil) {
			return reject("unavailable")
		}
		p.AP -= st.Cost
		p.Attempt++
		p.Battle = &Battle{p.Attempt, st, deck, now}
	}
	b := p.Battle
	// The client writes mission.item to LevelDB before entering combat.
	// It must be a nonempty string even when no drops are due. Replay uses
	// the saved battle terms, including for reservations made before this fix.
	st = b.Stage
	// MStageStart converts each element to text, then the battle callback
	// saves the vector length. Objects would turn into empty strings.
	refs := []string{}
	for _, drop := range p.victoryDrops(st) {
		for range drop.Qty {
			refs = append(refs, drop.Ref)
		}
	}
	preview, err := json.Marshal(refs)
	if err != nil {
		return Reply{14, nil}
	}
	return ok(Object{
		"accepted": true, "idempotent": replay, "stage_id": st.ID, "battle_id": b.ID, "mission_id": st.ID,
		"user":        Object{"ap": p.AP, "ap_charge_time": p.chargeTime("ap"), "bp": p.BP, "bp_charge_time": p.chargeTime("bp")},
		"mission":     Object{"item": string(preview), "gold": st.Gold, "character_exp": st.Hunter, "group_exp": st.Team},
		"achievement": p.goals(), "ap": p.AP,
		"battle": Object{"battle_id": b.ID, "stage_id": st.ID, "deck_inst_ids": b.Deck, "ap_spent": st.Cost, "started_at": b.Started, "state": "active"},
	})
}

type missionDrop struct {
	Ref string
	Qty int
}

// Project a win before applying stars or updating the daily win counter.
// Stage item references are possible drops, not inventory grants.
func (p *Player) victoryDrops(st Stage) []missionDrop {
	cleared := len(p.Stars)
	if p.Stars[st.ID] == 0 {
		cleared++
	}
	drops := []missionDrop{}
	if cleared >= 10 && p.Journal.Wins < 5 {
		drops = append(drops, missionDrop{"AIRSHIP_TICKET", 2})
	}
	if cleared >= 21 {
		for _, ref := range st.Items {
			switch {
			case ref == "local_toolbox_basic":
				drops = append(drops, missionDrop{ref, 6})
			case ref == "local_toolbox_advanced", strings.HasPrefix(ref, "local_element_") && strings.HasSuffix(ref, "_material"):
				drops = append(drops, missionDrop{ref, 1})
			}
		}
	}
	return drops
}

func stars(n int) []Object {
	out := []Object{}
	for i := 0; i < n; i++ {
		out = append(out, Object{"order": i})
	}
	return out
}
func starLog(n int) string  { raw, _ := json.Marshal(stars(n)); return string(raw) }
func pair(a, b int) Object  { return Object{"prev": a, "cur": b} }
func teamLevel(exp int) int { return min(100, 1+exp/100) }

func (p *Player) rewardUser(gold, exp, refund int) Object {
	goldBefore, expBefore, apBefore, capBefore := p.Gold, p.XP, p.AP, p.MaxAP
	p.Gold += gold
	p.XP += exp
	previous, current := teamLevel(expBefore), teamLevel(p.XP)
	p.MaxAP += current - previous
	p.AP += refund + 60*(current-previous)
	xp := pair(expBefore, p.XP)
	xp["level"] = pair(previous, current)
	xp["max_ap"] = pair(capBefore, p.MaxAP)
	return Object{"gold": pair(goldBefore, p.Gold), "exp": xp, "max_ap": xp["max_ap"], "ap": pair(apBefore, p.AP), "free_iap": pair(p.Free, p.Free),
		"iap_qty": 0, "free_iap_qty": p.Free, "bp": pair(p.BP, p.BP), "ap_charge_time": p.chargeTime("ap"), "bp_charge_time": p.chargeTime("bp")}
}
func (p *Player) hunterXP(deck [5]int, amount int) Object {
	diff := Object{}
	for _, id := range deck[:4] {
		if c := p.card(id); c != nil {
			before := c.XP
			c.XP = max(before, min(2900, before+amount))
			diff[strconv.Itoa(id)] = pair(before, c.XP)
		}
	}
	return diff
}
func (p *Player) complete(f url.Values) Reply {
	var play struct {
		Clear any `json:"clear"`
	}
	if json.Unmarshal([]byte(f.Get("play_info")), &play) != nil || (f.Has("deck_type") && f.Get("deck_type") != "1") {
		return reject("invalid result")
	}
	win := 0
	switch play.Clear {
	case float64(1), true:
		win = 1
	case float64(0), false:
	default:
		return reject("missing result")
	}
	stage := cruiseStage(f.Get("stage_id"))
	b := p.Battle
	if b == nil {
		if prev := p.Last; prev != nil && prev.Stage == stage && prev.Clear == win {
			return ok(prev.Receipt)
		}
		return reject("battle missing")
	}
	if b.Stage.ID != stage {
		return reject("stage mismatch")
	}
	st := b.Stage
	earned, gold, exp, refund := 0, 0, 0, st.Cost
	cards := Object{}
	var drops []missionDrop
	if win == 1 {
		drops = p.victoryDrops(st)
		if p.Stars[stage] == 0 {
			earned = 3
			p.Stars[stage] = 3
		}
		gold, exp, refund = st.Gold, st.Team, 0
		p.Journal.WonToday = true
		cards = p.hunterXP(b.Deck, st.Hunter)
	}
	user := p.rewardUser(gold, exp, refund)
	out := p.quests()
	out["achievement"] = p.goals()
	out["stage_id"], out["battle_id"], out["accepted"] = stage, b.ID, true
	out["clear"], out["win"], out["result"] = win, win, win
	out["achieve"], out["stars"] = stars(earned), p.Stars[stage]
	out["user"], out["card"], out["consumed_inst_list"] = user, cards, []int{}
	if win == 1 && len(p.Stars) >= 10 {
		p.Journal.Wins++
	}
	items := make([]Object, 0, len(drops))
	for _, drop := range drops {
		items = append(items, p.grantStack(drop.Ref, drop.Qty))
	}
	out["item"] = items
	out["level"], out["max_ap"] = user["exp"].(Object)["level"], user["max_ap"]
	out["reward"], out["gold"], out["ap"], out["exp"] = Object{"gold": gold, "items": []Object{}}, p.Gold, p.AP, p.XP
	receipt, e := json.Marshal(out)
	if e != nil {
		return Reply{14, nil}
	}
	p.Last = &Settlement{stage, win, receipt}
	p.Battle = nil
	return ok(p.Last.Receipt)
}
