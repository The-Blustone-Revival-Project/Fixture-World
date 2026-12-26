// SPDX-License-Identifier: GPL-3.0-only
package world

import "net/url"

// CSRApp::ProcessCMD describes a step reset. Bound it to replaying the
// uncompleted prologue. Never rewind a grant, nickname or mission.
func (p *Player) resetPrologue(f url.Values) Reply {
	if len(p.Tutorial) == 0 || len(p.Stars) > 0 || p.Battle != nil || p.Recruit != 0 || f.Has("type") || f.Has("step") {
		return reject("no replayable prologue")
	}
	for _, row := range p.Tutorial {
		if row.Kind != 0 || row.Step >= 5 {
			return reject("progressed tutorial")
		}
	}
	n := len(p.Tutorial)
	p.Tutorial = []Tutorial{}
	return ok(Object{"reset_count": n, "tuto": p.Tutorial})
}

func (p *Player) issue(ref string, rank, xp int, now int64) int {
	id := p.NextID
	p.NextID++
	p.Cards = append(p.Cards, Card{ID: id, Ref: ref, Rank: rank, XP: xp, Registered: now})
	p.Book[ref] = max(rank, p.Book[ref])
	return id
}

func (s *Server) acknowledge(p *Player, f url.Values, now int64) Reply {
	kind, k := number(f, "type")
	step, n := number(f, "step")
	if !k || !n {
		return reject("invalid tutorial step")
	}
	if p.done(kind, step) {
		return p.ackReply(kind, step)
	}
	switch kind {
	case 0:
		if step > 5 || (step > 0 && !p.done(0, step-1)) {
			return reject("story order")
		}
	case 1:
		if !p.done(0, 5) || step > 3 || (step > 1 && !p.done(1, step-1)) {
			return reject("airport order")
		}
		// Stock 28010 can first report step 1. Record the implicit entry
		// checkpoint together with that report so late step 0 is a replay.
		if step == 1 && !p.done(1, 0) {
			p.Tutorial = append(p.Tutorial, Tutorial{1, 0, 1})
		}
	case 45:
		if !p.done(1, 2) || step != 0 {
			return reject("map unavailable")
		}
	case 2:
		if p.Stars[stageID(3)] == 0 || step > 2 || (step == 1 && p.Recruit == 0) || (step == 2 && !p.done(2, 1)) {
			return reject("recruitment order")
		}
		// Some entry paths make the guided draw before the visit ACK.
		if step == 0 && p.Recruit == 0 && !p.done(2, 1) {
			p.Free += 30
		}
	case 4:
		if len(p.Stars) < 17 || step != 0 {
			return reject("abyss locked")
		}
	case 49:
		eligible := 0
		for _, c := range p.Cards {
			if c.Rank >= 4 && !isTrainer(c.Ref) {
				eligible++
			}
		}
		if step != 0 || eligible < 2 {
			return reject("two four-star hunters required")
		}
	case 27:
		if len(p.Stars) < 27 || (step != 0 && step != 2) || (step == 2 && !p.Fishing.Lesson) {
			return reject("fishing lesson locked")
		}
	case 25:
		if len(p.Stars) < 25 || step != 0 {
			return reject("mirage locked")
		}
	case 5:
		if step != 0 || !p.done(0, 5) {
			return reject("depot unavailable")
		}
		p.Supply.ParcelID = p.NextID
		p.NextID++
		p.Supply.Expires = now + 7*daySeconds
	case 3:
		if !p.done(0, 5) || step > 1 || step == 1 && (!p.done(3, 0) || len(p.Stars) < 30 || p.Club.Season == 0) {
			return reject("Fight Club introduction unavailable")
		}
	case 6, 7, 33, 34:
		// First visits to Village NPCs, Guild Bar and Boutique.
		if step != 0 || !p.done(0, 5) {
			return reject("village dialogue unavailable")
		}
	case 36:
		if len(p.Stars) < 15 || step != 0 {
			return reject("daily goals lesson unavailable")
		}
	case 35:
		// The new episode notice is emitted on login as well as on the map.
		if step != 0 || len(p.Stars) < 10 {
			return reject("episode notice unavailable")
		}
	case 31, 32, 48:
		// Old client startup requests after Area 34. Only accept the observed
		// step. No side effects, inferred predecessor steps or grants.
		if step != 0 || len(p.Stars) < 34 {
			return reject("late village notice unavailable")
		}
	case 37:
		if len(p.Stars) < 10 || step != 0 {
			return reject("Search lesson unavailable")
		}
	case 38:
		if step != 0 || p.Guild.Joined == 0 {
			return reject("Blitz requires guild membership")
		}
	case 39:
		// First visit to the deployment map sends this acknowledgement
		// before the player chooses a camp or places any defenders.
		if step != 1 || p.Guild.Blitz.Field == nil || s.blitz.phase(now) != deployment {
			return reject("Blitz deployment lesson unavailable")
		}
	case 40:
		// Build 28010 can report 40/2 directly on entering the attack map.
		// This dialogue grants nothing and cannot create a battle.
		if step != 2 || p.Guild.Blitz.Field == nil || s.blitz.phase(now) != combat {
			return reject("Blitz attack lesson unavailable")
		}
	case 24:
		// CSRTableCardList sends this on first entry, independently of the gym steps.
		if step != 0 || !p.done(0, 5) {
			return reject("card list unavailable")
		}
	case 18:
		// Entrust and the acknowledgement can arrive in either order.
		if p.Recruit == 0 || p.Stars[stageID(4)] == 0 || step > 1 ||
			(p.Dispatch == nil && (p.Last == nil || p.Last.Stage != stageID(5))) ||
			(step == 1 && p.Dispatch == nil) {
			return reject("dispatch lesson unavailable")
		}
	case 8:
		captain := p.card(1)
		if p.Stars[stageID(7)] == 0 || step > 1 || captain == nil || captain.Ref != "009" || captain.Rank != 1 {
			return reject("gym locked")
		}
		if step == 1 && (!p.done(8, 0) || captain.XP < 2900) {
			return reject("training required")
		}
		if p.Trainers[step] == 0 {
			p.Trainers[step] = p.issue([]string{"902", "901"}[step], 2-step, 2900, now)
		}
	default:
		return reject("unsupported tutorial step")
	}
	p.Tutorial = append(p.Tutorial, Tutorial{kind, step, 1})
	if kind == 27 && step == 2 {
		p.finishFishingNotice()
	}
	return p.ackReply(kind, step)
}

// The stage screen checks 27/0 for its unlock banner. Entering the fishing
// lesson directly can send only 27/2. Require both the practice catch and
// its completion report before filling the missing, reward-free checkpoint.
func (p *Player) finishFishingNotice() {
	if p.Fishing.Lesson && p.done(27, 2) && !p.done(27, 0) {
		p.Tutorial = append(p.Tutorial, Tutorial{27, 0, 1})
	}
}

func (p *Player) ackReply(kind, step int) Reply {
	data := Object{"type": kind, "step": step}
	if kind == 8 && step < 2 {
		if c := p.card(p.Trainers[step]); c != nil {
			data["card"] = []Object{c.wire()}
		}
	}
	return ok(data)
}

// The tutorial needs this particular hunter for the first dispatch. Some
// client paths reach stage six without reporting the dispatch lesson. Once
// stage six is cleared the guided dispatch can no longer be started.
func (p *Player) tutorialRecruitLocked(id int) bool {
	if id == 0 || id != p.Recruit {
		return false
	}
	collected := p.Dispatch != nil && p.Dispatch.Count == 0 && p.Dispatch.Receipt != nil
	return !p.done(2, 1) || (!collected && p.Stars[stageID(6)] == 0)
}

func (p *Player) guidedRecruit(f url.Values, now int64) Reply {
	if p.Stars[stageID(3)] == 0 || f.Get("cnt") != "1" || f.Get("gacha_type") != "1" || f.Get("bonus_level") != "2" ||
		(f.Has("item_inst_id") && f.Get("item_inst_id") != "0" && f.Get("item_inst_id") != "") || p.done(2, 1) || p.Battle != nil {
		return reject("guided recruitment unavailable")
	}
	granted := 0
	if p.Recruit == 0 {
		if !p.done(2, 0) {
			p.Free += 30
		}
		if p.Free < 30 || len(p.Cards) >= 100 {
			return reject("insufficient free currency or space")
		}
		p.Free -= 30
		p.Recruit = p.issue("032", 2, 0, now)
		granted = 1
	}
	c := p.card(p.Recruit)
	if c == nil || c.Ref != "032" {
		return reject("missing recruit")
	}
	card := p.cardView(c)
	card["index_id"], card["is_duplicate"] = 0, 0
	card["reward"] = Object{"ref_id": c.Ref, "qty": 1}
	return ok(Object{"cnt": 1, "card": card, "cost": 30 * granted, "granted": granted,
		"user": Object{"iap_qty": 0, "free_iap_qty": p.Free, "gold": Object{"cur": p.Gold}}})
}
