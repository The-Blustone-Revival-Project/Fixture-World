// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
	"net/url"
)

type Journal struct {
	WheelDrawn                            bool
	Ad                                    adVisit
	RecruitDraws                          [3]bool
	SummaryClaimed                        bool
	Wins                                  int
	Day                                   int64
	WonToday, DailyClaimed, LinearClaimed bool
	Claimed                               map[string]bool
}

type goal struct {
	id, group, npc, title, desc string
	current, target, gold       int
}

func (p *Player) objectives() []goal {
	hunters := 0
	for id := range p.Book {
		if !isTrainer(id) {
			hunters++
		}
	}
	return []goal{
		{"snowfields", "expedition", "N001", "Snowfields scout", "Clear 5 areas in the Snowfields.", len(p.Stars), 5, 200},
		{"company", "hunters", "N007", "New recruits", "Collect 4 different hunters.", hunters, 4, 250},
		{"summit", "expedition", "N008", "Over the pass", "Clear Area 10.", len(p.Stars), 10, 300},
	}
}

func (p *Player) goals() []Object {
	rows := []Object{}
	for _, g := range p.objectives() {
		last := 0
		if p.Journal.Claimed[g.id] {
			last = 1
		}
		rows = append(rows, Object{"id": g.id, "group": g.group, "npc_id": g.npc,
			"inst": Object{"cur_val": min(g.current, g.target), "target_step": 1, "last_step": last},
			"ref":  Object{"title": g.title, "desc": g.desc, "step": 1, "max_step": 1, "target_val": g.target, "gold": g.gold, "ap": 0, "bp": 0, "free_iap": 0, "iap": 0, "item_list": "[]", "card_list": "[]"}})
	}
	return rows
}

func (p *Player) quests() Object {
	current, claimed := 0, 0
	if p.Journal.WonToday {
		current = 1
	}
	if p.Journal.DailyClaimed {
		claimed = 1
	}
	summary := 0
	if p.Journal.SummaryClaimed {
		summary = 1
	}
	daily := []Object{{"daily_quest_id": "fixture_expedition", "is_rewarded": claimed, "cur_val": current},
		{"daily_quest_id": "TODAY_QUEST", "is_rewarded": summary, "cur_val": claimed}}
	linear := []Object{}
	if p.Journal.LinearClaimed {
		// ParseLobbyEnter processes removals inside its loop over incoming
		// linear rows. An empty array leaves the previous mission visible.
		reward, _ := json.Marshal(Object{"gold": 0, "vip_exp": 0, "ap": 0, "bp": 0, "exp": 0, "honor": 0, "free_iap": 0, "iap": 0, "item_list": []any{}, "card_list": []any{}})
		linear = append(linear, Object{"id": "", "serial": 0, "title": "", "desc": "", "npc_id": "", "go_to": "", "target_val": 0, "option_val": 0, "cur_val": 0, "reward": string(reward)})
	} else if p.Stars[stageID(1)] > 0 {
		reward, _ := json.Marshal(Object{"gold": 150, "vip_exp": 0, "ap": 0, "bp": 0, "exp": 0, "honor": 0, "free_iap": 0, "iap": 0, "item_list": []any{}, "card_list": []any{}})
		linear = append(linear, Object{"id": "village_route", "serial": 1, "title": "Beyond the Village", "desc": "Complete eight areas.", "npc_id": "N001", "go_to": "", "target_val": 8, "option_val": 0, "cur_val": min(len(p.Stars), 8), "reward": string(reward)})
	}
	return Object{"dailyquest_min_stage": "n_01_01", "daily_quest": daily, "linear_quest": linear}
}
func (p *Player) claimGoal(path string, f url.Values) Reply {
	gold := 0
	switch path {
	case "/dailyquest/RequestReward":
		if f.Get("daily_quest_id") == "TODAY_QUEST" {
			if f.Get("target_val") != "1" || !p.Journal.DailyClaimed {
				return reject("daily summary unavailable")
			}
			if p.Journal.SummaryClaimed {
				// A later linear claim can trigger another summary request.
				out := p.quests()
				out["reward"] = Object{"gold": pair(p.Gold, p.Gold)}
				return ok(out)
			}
			p.Journal.SummaryClaimed = true
			gold = 100
			break
		}
		if f.Get("daily_quest_id") != "fixture_expedition" || f.Get("target_val") != "1" || !p.Journal.WonToday || p.Journal.DailyClaimed {
			return reject("daily quest unavailable")
		}
		p.Journal.DailyClaimed = true
		gold = 50
	case "/linearquest/Reward":
		if f.Get("id") != "village_route" || f.Get("serial") != "1" || f.Get("target_val") != "8" || len(p.Stars) < 8 || p.Journal.LinearClaimed {
			return reject("quest unavailable")
		}
		p.Journal.LinearClaimed = true
		gold = 150
	case "/achievement/Reward":
		for _, g := range p.objectives() {
			if g.id != f.Get("achievement_id") || f.Get("target_step") != "1" || p.Journal.Claimed[g.id] || g.current < g.target {
				continue
			}
			if p.Journal.Claimed == nil {
				p.Journal.Claimed = map[string]bool{}
			}
			p.Journal.Claimed[g.id] = true
			gold = g.gold
			break
		}
	}
	if gold <= 0 {
		return reject("goal unavailable")
	}
	// Only changed balances belong in this reward. In this client build
	// CreateAchievementReward also passes a non-null BP field to SyncAP.
	before := p.Gold
	p.Gold += gold
	u := Object{"gold": pair(before, p.Gold)}
	out := p.quests()
	out["reward"] = Object{"user": u, "gold": u["gold"], "item": []Object{}, "card": []Object{}}
	goals := p.goals()
	out["achievement"] = goals
	// Keep the reward and its newly claimed goal in the same result. The
	// individual goal parser expects id, inst and ref together.
	if path == "/achievement/Reward" {
		for _, row := range goals {
			if row["id"] == f.Get("achievement_id") {
				maps.Copy(out, row)
				break
			}
		}
	}
	return ok(out)
}
