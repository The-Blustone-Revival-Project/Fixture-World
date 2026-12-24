// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"slices"
)

// The opening lesson is deliberately narrower than general training.
// Trainer IDs remain reserved after consumption and cannot be reassigned.
func (p *Player) lesson(path string, f url.Values) Reply {
	step := 0
	if path == "/gym/RankUp" {
		step = 1
	}
	id, valid := number(f, "target_inst_id")
	var ids []int
	if !valid || id != 1 || f.Get("is_tuto") != "1" || !p.done(8, step) ||
		json.Unmarshal([]byte(f.Get("source_inst_list")), &ids) != nil || len(ids) != 1 ||
		ids[0] <= 0 || ids[0] != p.Trainers[step] {
		return reject("select the captain and issued trainer")
	}
	c := p.card(id)
	if c == nil || c.Ref != "009" || p.Battle != nil || p.dispatchActive() {
		return reject("captain unavailable")
	}
	if receipt := p.Lessons[step]; receipt != nil {
		if c.Rank != step+1 {
			return reject("lesson superseded")
		}
		return ok(json.RawMessage(receipt))
	}
	trainer := p.card(ids[0])
	if c.Rank != 1 || trainer == nil || trainer.Lock != 0 || trainer.Rank != 2-step ||
		trainer.Ref != []string{"902", "901"}[step] || trainer.XP != 2900 ||
		slices.Contains(p.Deck[:], trainer.ID) || slices.Contains(p.Preset[:], trainer.ID) ||
		(step == 1 && c.XP != 2900) {
		return reject("invalid trainer or progress")
	}
	xp := c.XP
	target := Object{"inst_id": id}
	var removed any
	if step == 0 {
		c.XP = 2900
		removed = []Object{{"inst_id": trainer.ID}}
	} else {
		c.XP = 0
		c.Rank++
		p.Book[c.Ref] = c.Rank
		target["rank"] = pair(1, c.Rank)
		target["rank_up_cnt"] = pair(0, 0)
		removed = ids
	}
	target["exp"] = pair(xp, c.XP)
	p.Cards = slices.DeleteFunc(p.Cards, func(row Card) bool { return row.ID == ids[0] })
	receipt, err := json.Marshal(Object{"user": Object{"gold": pair(p.Gold, p.Gold), "deck": p.deck()},
		"card": Object{"target_inst": target, "removed_inst_list": removed}})
	if err != nil {
		return Reply{14, nil}
	}
	p.Lessons[step] = receipt
	return ok(json.RawMessage(receipt))
}
