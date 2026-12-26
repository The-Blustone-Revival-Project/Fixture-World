// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
)

// Registration freezes the strongest owned instance per hunter family.
// A guild membership alone never signs a player up or creates an opponent.
type BlitzEntry struct {
	Field      *blitzField `json:",omitempty"`
	Auto       bool
	EnabledAt  int64
	Week       int64
	Registered int64
	Power      int
	Cards      []json.RawMessage
}

func (e BlitzEntry) valid(joined int64) bool {
	if e.Field != nil && (e.Registered == 0 || !e.Field.valid(e)) {
		return false
	}
	if joined == 0 {
		return !e.Auto && e.Registered == 0 && len(e.Cards) == 0 && e.Power == 0 && e.EnabledAt == 0
	}
	if e.Auto && e.EnabledAt < joined {
		return false
	}
	if e.Registered == 0 {
		return len(e.Cards) == 0 && e.Power == 0
	}
	if e.Registered < joined || monday(e.Registered) != e.Week || len(e.Cards) == 0 {
		return false
	}
	seen := map[string]bool{}
	total := 0
	for _, row := range e.Cards {
		var c struct {
			Ref   string `json:"ref_id"`
			Power int    `json:"cp"`
		}
		if json.Unmarshal(row, &c) != nil || c.Ref == "" || seen[c.Ref] || c.Power < 0 || c.Power > 2147483647-total {
			return false
		}
		seen[c.Ref] = true
		total += c.Power
	}
	return e.Power == total
}

func (e BlitzEntry) instance(id int) Object {
	if e.Registered == 0 {
		id = 0
	}
	auto := 0
	if e.Auto {
		auto = 1
	}
	return Object{"enemy_guild_id": 0, "inf_gvg": 0, "auto_register": auto,
		"user":      Object{"guild_id": id, "total_cp": e.Power, "offense_point": 0, "defense_point": 0, "commander": 0},
		"card_list": append([]json.RawMessage{}, e.Cards...), "deployed_list": []Object{}}
}

func (s *Server) blitzRoster(p *Player, when int64) (BlitzEntry, bool) {
	e := BlitzEntry{Week: monday(when), Auto: p.Guild.Blitz.Auto, EnabledAt: p.Guild.Blitz.EnabledAt, Registered: when}
	slots := map[string]int{}
	best := map[string]int{}
	for _, c := range p.Cards {
		if isTrainer(c.Ref) {
			continue
		}
		skin, _ := p.cardView(&c)["skin_ref_id"].(string)
		if skin == "" {
			skin = "Default_" + c.Ref
		}
		card, power := s.strength.projectHunter(c, skin, p.Mine.Owned, p.Book)
		if card == nil {
			return BlitzEntry{}, false
		}
		index, exists := slots[c.Ref]
		if exists && best[c.Ref] >= power {
			continue
		}
		if !exists {
			index = len(e.Cards)
			slots[c.Ref] = index
			e.Cards = append(e.Cards, nil)
		}
		data, err := json.Marshal(card)
		if err != nil {
			return BlitzEntry{}, false
		}
		e.Cards[index] = data
		e.Power += power - best[c.Ref]
		best[c.Ref] = power
	}
	return e, len(e.Cards) > 0
}

func (s *Server) advanceBlitz(p *Player, now int64) bool {
	e := &p.Guild.Blitz
	week := monday(now)
	if e.Week > week || e.Registered > now {
		return false
	}
	// Keep the saved roster and auto preference across Mondays. Without
	// a closing deadline there is no automatic enrollment or match.
	if s.blitz.holdRegistration {
		s.blitz.prepareField(p, now)
		return true
	}
	if e.Week != week {
		*e = BlitzEntry{Auto: e.Auto, EnabledAt: e.EnabledAt, Week: week}
	}
	if !e.Auto || e.Registered != 0 {
		s.blitz.prepareField(p, now)
		return true
	}
	_, closeAt := s.window(now)
	if now < closeAt || p.Guild.Joined >= closeAt {
		return true
	}
	// Realize the deadline before any API can mutate the roster. A later
	// opt-in takes effect next week only.
	if e.EnabledAt >= closeAt {
		return true
	}
	team, ok := s.blitzRoster(p, closeAt)
	if !ok {
		return false
	}
	*e = team
	s.blitz.prepareField(p, closeAt)
	return true
}
func (s *Server) blitzRequest(p *Player, name, path string, f url.Values, now int64) Reply {
	m := &p.Guild
	e := &m.Blitz
	switch path {
	case "/gvg/GetRef":
		return s.blitz.reference(now)
	case "/gvg/GetInst":
		return ok(p.blitzInstance(now, s))
	case "/gvg/ToggleAutoRegister":
		if m.Joined == 0 {
			return reject("membership required")
		}
		e.Auto = !e.Auto
		e.EnabledAt = now
		return ok(p.blitzInstance(now, s))
	case "/gvg/GetRegisteredMemberList", "/gvg/RegisterPending", "/gvg/RegisterConfirm":
		id, valid := number(f, "guild_id")
		if m.Joined == 0 || !valid || m.ID != id {
			return reject("wrong guild")
		}
	default:
		return s.onField(p, name, path, f, now)
	}
	if path == "/gvg/GetRegisteredMemberList" {
		list := []Object{}
		if e.Registered != 0 && s.blitz.phase(now) <= results {
			list = s.entryList(p, name, now)
		}
		return ok(Object{"list": list})
	}
	if s.blitz.phase(now) > results {
		return reject("registration closed")
	}
	if e.Registered == 0 {
		open, closeAt := s.window(now)
		if now < open || now >= closeAt {
			return reject("registration closed")
		}
		planned, valid := s.blitzRoster(p, now)
		if !valid {
			return reject("no eligible lineup")
		}
		if path == "/gvg/RegisterPending" {
			return ok(planned.instance(m.ID))
		}
		*e = planned
		s.blitz.prepareField(p, now)
	}
	return ok(p.blitzInstance(now, s))
}
