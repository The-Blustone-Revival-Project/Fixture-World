// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
)

type blitzRules struct {
	Camp []struct {
		ID   string `json:"camp_id"`
		Min  int    `json:"min_cp"`
		Link string `json:"link_camp"`
	}
	Point  []struct{ ID, Val int }
	Reward []struct {
		Min       int `json:"min_cp"`
		Max       int `json:"max_cp"`
		Gold      int
		Items     string `json:"item_list"`
		fragments int
	}

	raw              json.RawMessage
	phases           blitzCalendar
	holdRegistration bool
	incoming         map[string][]string
	roster           [4]Object
	power            int
}

const (
	deployment  = 4
	combat      = 5
	calculating = 6
	results     = 7
	capacity    = 2 // ten entries on each side, five entries per slot
)

var npcRefs = [4]string{"009", "004", "032", "046"}

func blitzHunters(owner uint32) []Card {
	team := make([]Card, 4)
	for i, id := range npcRefs {
		team[i] = Card{ID: 9100000000 + int(owner)*10 + i, Ref: id, Rank: 5, XP: 2900, Registered: 1, Skills: [5]int{20, 20, 20, 20, 20}}
	}
	return team
}

func (b *blitzRules) load(s *Server) error {
	var raw struct{ GVG json.RawMessage }
	fail := errors.New("invalid Blitz field references")
	if json.Unmarshal(b.raw, &raw) != nil || json.Unmarshal(raw.GVG, &b.phases) != nil || json.Unmarshal(b.raw, b) != nil {
		return fail
	}
	t := b.phases
	if !t.validTemplate() || len(b.Camp) != 10 || len(b.Point) != 5 {
		return fail
	}
	b.incoming = map[string][]string{}
	for i, camp := range b.Camp {
		var links []string
		if camp.ID != strconv.Itoa(i+101) || camp.Min <= 0 || json.Unmarshal([]byte(camp.Link), &links) != nil {
			return fail
		}
		for _, dst := range links {
			if !campID(dst) || dst <= camp.ID {
				return fail
			}
			b.incoming[dst] = append(b.incoming[dst], camp.ID)
		}
	}
	for i, row := range b.Point {
		if row.ID != i+1 || row.Val < 0 {
			return fail
		}
	}
	minCP := 0
	for i, row := range b.Reward {
		var items []struct {
			ID  string
			Qty int
		}
		if row.Min != minCP || row.Max <= row.Min || row.Gold <= 0 || json.Unmarshal([]byte(row.Items), &items) != nil || len(items) != 1 || items[0].ID != "local_metron_fragment" || items[0].Qty <= 0 {
			return fail
		}
		if _, ok := s.itemPrices[items[0].ID]; !ok {
			return fail
		}
		b.Reward[i].fragments = items[0].Qty
		minCP = row.Max
	}
	if minCP != 2147483647 {
		return fail
	}
	b.power = 0
	for i, c := range blitzHunters(0) {
		card, cp := s.strength.project(c, "Default_"+c.Ref)
		for _, camp := range b.Camp {
			if cp < camp.Min {
				return fmt.Errorf("Blitz defender %s below camp minimum (%d)", c.Ref, cp)
			}
		}
		b.roster[i] = card
		b.power += cp
	}
	return nil
}

func campID(id string) bool {
	return len(id) == 3 && id >= "101" && id <= "110" && id[1] >= '0' && id[1] <= '1' && id[2] >= '0' && id[2] <= '9'
}
func campIndex(id string) int { v, _ := strconv.Atoi(id); return v - 101 }

// Only the two public fixture guilds have synthetic entrants. Their leaders
// stay observers. Private charters never gain members by registering.
func (b *blitzRules) prepareField(p *Player, now int64) {
	e := &p.Guild.Blitz
	if e.Registered == 0 || e.Field != nil || p.Guild.Charter != nil || len(p.Stars) < 10 {
		return
	}
	if now <= b.calendar(now).Match+1 {
		e.Field = &blitzField{Joined: now}
	}
}

// Only the selected participants deploy or earn points. The player fills
// the last home slot, so the tenth Ranger remains in the guild as a reserve.
// The opposing guild fields all ten. Neither captain enters the battle.
func (p *Player) blitzRangers(guild int) []guildRanger {
	if p.Guild.Blitz.Field == nil {
		return nil
	}
	members := p.guildRangers(guild)
	if guild == p.Guild.ID && len(members) > 0 {
		return members[:len(members)-1]
	}
	return members
}

func matchPhase(phase int) bool {
	return phase >= deployment && phase <= results
}

func (s *Server) entryList(p *Player, name string, now int64) []Object {
	e := p.Guild.Blitz
	// A saved weekly campaign may have points. Keep them out of the
	// registration view just as GetInst hides the opponent and defenses.
	var offense, defense, peerDefense int
	if matchPhase(s.blitz.phase(now)) {
		offense, defense, peerDefense = e.offense(), e.defense(), 150
	}
	rows := []Object{{"pvid": p.PVID, "nickname": name, "total_cp": e.Power, "offense_point": offense, "defense_point": defense, "reg_dtm": e.Registered}}
	for _, peer := range p.blitzRangers(p.Guild.ID) {
		rows = append(rows, Object{"pvid": peer.id, "nickname": peer.name, "total_cp": s.blitz.power, "offense_point": 0, "defense_point": peerDefense, "reg_dtm": e.Field.Joined})
	}
	return rows
}
