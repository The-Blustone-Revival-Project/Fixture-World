// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

// Keep the original fields at their old JSON keys for Cryogenic. Decoding
// a three-slot save into the larger array leaves stages 4 through 8 locked.
// Other maps have their own clocks, attempts and permanent chest claims.
type AbyssProgress struct {
	Cleared          [abyssStages]bool
	Chests           [3]int
	Day              int64
	Remaining, Reset int
}

type Excavation struct {
	AbyssProgress
	Others [abyssCount - 1]AbyssProgress
	// A player can be in only one battle. Share the log sequence and the
	// most recent settlement across all maps to disambiguate retries.
	Log    int
	Active *Battle
	Helper string
	Last   *Settlement
}

func (x *Excavation) progress(area int) *AbyssProgress {
	if area == 0 {
		// Very early saves kept only the last settlement.
		if x.Last != nil && x.Last.Clear == 1 {
			if slot := slices.Index([]string{"a_01_01", "a_01_02", "a_01_03"}, x.Last.Stage); slot >= 0 {
				x.Cleared[slot] = true
			}
		}
		return &x.AbyssProgress
	}
	return &x.Others[area-1]
}

func (a *AbyssProgress) stars() int {
	n := 0
	for _, clear := range a.Cleared {
		if clear {
			n += 3
		}
	}
	return n
}

func (a *AbyssProgress) row(id string) Object {
	return Object{"abyss_id": id, "remain_try_cnt": a.Remaining, "reset_cnt_gold": a.Reset, "reset_cnt_iap": 0}
}

func (p *Player) validExcavation() bool {
	x := &p.Abyss
	activeKnown := false
	for i := range abyssIDs {
		a := x.progress(i)
		if a.Reset < 0 || a.Reset > 1 || a.Remaining < 0 || a.Remaining > abyssTries || a.Day < 0 {
			return false
		}
		for _, claimed := range a.Chests {
			if claimed != 0 && claimed != 1 {
				return false
			}
		}
		if x.Active != nil {
			for j := range a.Cleared {
				if x.Active.Stage.ID == abyssStageID(i, j) {
					activeKnown = true
				}
			}
		}
	}
	b := x.Active
	return x.Log >= 0 && (b == nil || (activeKnown && x.Log > 0 && x.Log == b.ID && b.Deck == p.Deck &&
		p.Battle == nil && p.Search.Active == nil && p.Club.Active == 0 && !p.dispatchActive()))
}

// Roll attempts independently. A reserved battle keeps its original terms
// until completion, including when its map closes at midnight.
func (s *Server) excavate(p *Player, path string, f url.Values, now int64, who Identity) Reply {
	x := &p.Abyss
	day := now / daySeconds
	weekday := (day + 4) % 7 // Unix epoch was Thursday, Sunday is zero.
	unlocked := len(p.Stars) >= 17
	list := []Object{}
	if unlocked {
		for i, id := range abyssIDs {
			a := x.progress(i)
			if day < a.Day {
				return reject("invalid excavation day")
			}
			m := &s.abysses[i]
			if a.Day < day && (x.Active == nil || m.slot(x.Active.Stage.ID) < 0) {
				a.Day, a.Remaining, a.Reset = day, abyssTries, 0
			}
			// The reference list draws every map. A live counter of zero
			// offers a refill, so send counters only for today's maps.
			if path == "/lobby/GetAbyss" && m.days[weekday] {
				list = append(list, a.row(id))
			}
		}
	}
	if path == "/lobby/GetAbyss" {
		return ok(Object{"target_day": weekday, "list": list})
	}
	id := f.Get("abyss_id")
	area := slices.Index(abyssIDs[:], id)
	if !unlocked || area < 0 {
		return reject("unknown or locked excavation")
	}
	a, m := x.progress(area), &s.abysses[area]
	if path == "/abyss/Reset" {
		if !m.days[weekday] || x.Active != nil || a.Remaining != 0 || a.Reset != 0 || f.Get("price_type") != "2" || p.Gold < abyssResetCost {
			return reject("no reset available")
		}
		a.Reset, a.Remaining = 1, abyssTries
		p.Gold -= abyssResetCost
		return ok(Object{"abyss": a.row(id), "user": Object{"gold": pair(p.Gold+abyssResetCost, p.Gold), "iap": p.manda(p.Free)}, "achievement": p.goals()})
	}
	stage := f.Get("stage_id")
	index := m.slot(stage)
	if index < 0 {
		return reject("invalid excavation stage")
	}
	switch path {
	case "/abyss/Start":
		if index > 0 && !a.Cleared[index-1] {
			return reject("previous excavation incomplete")
		}
		helper, leader, valid := p.helper(f, who)
		if !valid {
			return reject("unknown expedition helper")
		}
		p.Search.roll(day)
		if x.Active != nil {
			if x.Active.Stage.ID != stage || helper != x.Helper {
				return reject("different excavation in progress")
			}
		} else {
			terms := m.stages[index]
			if !m.days[weekday] || p.AP < terms.Cost || a.Remaining <= 0 || p.Battle != nil || p.dispatchActive() || p.Search.Active != nil || p.Club.Active != 0 || p.Search.spent(helper) {
				return reject("excavation unavailable")
			}
			x.Log++
			a.Remaining--
			x.Helper = helper
			p.Search.useHelper(helper)
			p.AP -= terms.Cost
			x.Active = &Battle{ID: x.Log, Deck: p.Deck, Stage: terms, Started: now}
		}
		row := a.row(id)
		row["log_id"], row["reward"] = x.Log, []Object{}
		out := Object{"user": Object{"ap": p.AP, "bp": p.BP, "ap_charge_time": p.chargeTime("ap"), "bp_charge_time": p.chargeTime("bp")}, "achievement": p.goals(), "abyss": row, "friend_leader": nil}
		if helper != "" {
			out["friend_leader"] = leader
		}
		return ok(out)
	case "/abyss/Complete":
		log, valid := number(f, "log_id")
		var play struct {
			Clear any
			Items []Object `json:"item_use"`
		}
		if !valid || log != x.Log || json.Unmarshal([]byte(f.Get("play_info")), &play) != nil || len(play.Items) > 0 {
			return reject("invalid excavation result")
		}
		win := 0
		switch play.Clear {
		case true, float64(1):
			win = 1
		case false, float64(0):
		default:
			return reject("missing excavation outcome")
		}
		if x.Active == nil {
			if x.Last != nil && x.Last.Stage == stage && x.Last.Clear == win {
				return ok(x.Last.Receipt)
			}
			return reject("no excavation")
		}
		if x.Active.Stage.ID != stage {
			return reject("excavation mismatch")
		}
		b := x.Active
		x.Active = nil
		items := []Object{}
		cards := Object{}
		gold := 0
		if win == 1 {
			a.Cleared[index] = true
			// Use the current catalog for pre-upgrade battles too. Old saves
			// may still carry the original practice metal drops.
			terms := m.stages[index]
			gold = terms.Gold
			cards = p.hunterXP(b.Deck, b.Stage.Hunter)
			for _, ref := range terms.Items {
				items = append(items, p.grantStack(ref, abyssItemQuantity))
			}
		}
		out := p.quests()
		out["achievement"], out["achieve"], out["stage_id"] = p.goals(), stars(win*3), stage
		out["abyss"], out["user"] = a.row(id), p.rewardUser(gold, 0, 0)
		out["card"], out["item"], out["scenario"], out["consumed_inst_list"] = cards, items, []Object{}, []Object{}
		receipt, err := json.Marshal(out)
		if err != nil {
			return Reply{14, nil}
		}
		x.Last = &Settlement{Stage: stage, Clear: win, Receipt: receipt}
		return ok(out)
	}
	return reject("unknown excavation action")
}
