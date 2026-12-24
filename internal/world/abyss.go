// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

const cavern = "Z900"

var cavernDrops = []string{"local_skill_metal_low", "local_skill_shell_low", "local_skill_metal_mid"}
var cavernStages = []string{"a_01_01", "a_01_02", "a_01_03"}

type Excavation struct {
	Cleared               [3]bool
	Chests                [3]int
	Day                   int64
	Remaining, Reset, Log int
	Active                *Battle
	Helper                string
	Last                  *Settlement
}

func (x *Excavation) cleared(i int) bool {
	// The original v1 excavation state retained the last settlement.
	return x.Cleared[i] || (x.Last != nil && x.Last.Stage == cavernStages[i] && x.Last.Clear == 1)
}
func (x *Excavation) stars() int {
	count := 0
	for i := range cavernStages {
		if x.cleared(i) {
			count += 3
		}
	}
	return count
}

func (x *Excavation) row() Object {
	return Object{"abyss_id": cavern, "remain_try_cnt": x.Remaining, "reset_cnt_gold": x.Reset, "reset_cnt_iap": 0}
}
func (p *Player) validExcavation() bool {
	x := &p.Abyss
	if x.Reset < 0 || x.Reset > 1 || x.Remaining < 0 || x.Remaining > 3 || x.Log < 0 {
		return false
	}
	b := x.Active
	return b == nil || (x.Log > 0 && x.Log == b.ID && b.Deck == p.Deck && slices.Contains(cavernStages, b.Stage.ID) &&
		p.Battle == nil && p.Search.Active == nil && p.Club.Active == 0 && !p.dispatchActive())
}
func (s *Server) excavate(p *Player, path string, f url.Values, now int64, who Identity) Reply {
	x := &p.Abyss
	day := now / daySeconds
	for i := range cavernStages {
		x.Cleared[i] = x.cleared(i)
	}
	if day < x.Day {
		return reject("invalid excavation day")
	}
	if x.Day < day && x.Active == nil {
		x.Day, x.Remaining, x.Reset = day, 3, 0
	}
	open := len(p.Stars) >= 17
	if path == "/lobby/GetAbyss" {
		list := []Object{}
		if open {
			list = append(list, x.row())
		}
		return ok(Object{"target_day": (day + 4) % 7, "list": list})
	}
	if !open || f.Get("abyss_id") != cavern {
		return reject("unknown or locked excavation")
	}
	if path == "/abyss/Reset" {
		if x.Active != nil || x.Remaining != 0 || x.Reset != 0 || f.Get("price_type") != "2" || p.Gold < 500 {
			return reject("no reset available")
		}
		x.Reset, x.Remaining = 1, 3
		p.Gold -= 500
		return ok(Object{"abyss": x.row(), "user": Object{"gold": pair(p.Gold+500, p.Gold), "iap": p.manda(p.Free)}, "achievement": p.goals()})
	}
	stage := f.Get("stage_id")
	index := slices.Index(cavernStages, stage)
	if index < 0 {
		return reject("invalid excavation stage")
	}
	switch path {
	case "/abyss/Start":
		if index > 0 && !x.cleared(index-1) {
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
			i := slices.IndexFunc(s.stages, func(row Stage) bool { return row.ID == stage })
			if i < 0 || p.AP < s.stages[i].Cost || x.Remaining <= 0 || p.Battle != nil || p.dispatchActive() || p.Search.Active != nil || p.Club.Active != 0 || p.Search.spent(helper) {
				return reject("excavation unavailable")
			}
			x.Log++
			x.Remaining--
			x.Helper = helper
			p.Search.useHelper(helper)
			p.AP -= s.stages[i].Cost
			x.Active = &Battle{ID: x.Log, Deck: p.Deck, Stage: s.stages[i], Started: now}
		}
		row := x.row()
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
			x.Cleared[index] = true
			gold = b.Stage.Gold
			cards = p.hunterXP(b.Deck, b.Stage.Hunter)
			for _, ref := range cavernDrops[:index+1] {
				items = append(items, p.grantStack(ref, 2))
			}
		}
		out := p.quests()
		out["achievement"], out["achieve"], out["stage_id"] = p.goals(), stars(win*3), stage
		out["abyss"], out["user"] = x.row(), p.rewardUser(gold, 0, 0)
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
