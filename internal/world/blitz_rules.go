// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bluestone-fixture-world/internal/npc"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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

	phases struct {
		Next    int64 `json:"next_gvg_dtm"`
		Deploy  int64 `json:"deploy_begin_dtm"`
		Combat  int64 `json:"combat_begin_dtm"`
		Calc    int64 `json:"calc_begin_dtm"`
		Result  int64 `json:"result_begin_dtm"`
		Finish  int64 `json:"finish_dtm"`
		Minimum int   `json:"min_entry_cnt"`
	}
	incoming map[string][]string
	roster   [4]Object
	power    int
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
	if json.Unmarshal(s.village.Blitz, &raw) != nil || json.Unmarshal(raw.GVG, &b.phases) != nil || json.Unmarshal(s.village.Blitz, b) != nil {
		return fail
	}
	t := b.phases
	if t.Minimum != 10 || len(b.Camp) != 10 || len(b.Point) != 5 || !(t.Deploy < t.Combat && t.Combat < t.Calc && t.Calc < t.Result && t.Result < t.Finish && t.Finish < t.Next) {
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

func (b *blitzRules) phase(now int64) int {
	t := b.phases
	when := now - monday(now) + t.Next - 604800
	for i, boundary := range []int64{t.Deploy, t.Combat, t.Calc, t.Result, t.Finish} {
		if when <= boundary {
			return i + 3
		}
	}
	return 8
}

func campID(id string) bool {
	return len(id) == 3 && id >= "101" && id <= "110" && id[1] >= '0' && id[1] <= '1' && id[2] >= '0' && id[2] <= '9'
}
func campIndex(id string) int { v, _ := strconv.Atoi(id); return v - 101 }

type blitzPeer struct {
	id   uint32
	name string
}

// Only the two public fixture guilds have synthetic entrants. Their leaders
// stay observers. Private charters never gain members by registering.
func (p *Player) prepareField(now, end int64) {
	e := &p.Guild.Blitz
	if e.Registered != 0 && e.Field == nil && p.Guild.Charter == nil && len(p.Stars) >= 10 && now <= e.Week+end {
		e.Field = &blitzField{Joined: now}
	}
}

func (p *Player) blitzMembers(guild int) []blitzPeer {
	if p.Guild.Blitz.Field == nil || guild != 11 && guild != 12 {
		return nil
	}
	count := 10
	if guild == p.Guild.ID {
		count--
	}
	peers := make([]blitzPeer, count)
	for i := range peers {
		slot := (guild-11)*10 + i + 1
		id := npc.FirstRanger + uint32(slot-1)
		name := npc.Name(id)
		if id == p.PVID {
			id += 100
		}
		peers[i] = blitzPeer{id, name}
	}
	return peers
}
func (p *Player) blitzGuild(id uint32) int {
	if p.Guild.Blitz.Field == nil {
		return 0
	}
	for _, guild := range guilds {
		if slices.ContainsFunc(p.blitzMembers(guild.ID), func(peer blitzPeer) bool { return peer.id == id }) {
			return guild.ID
		}
	}
	return 0
}

func (s *Server) entryList(p *Player, name string, now int64) []Object {
	e := p.Guild.Blitz
	rows := []Object{{"pvid": p.PVID, "nickname": name, "total_cp": e.Power, "offense_point": e.offense(), "defense_point": e.defense(), "reg_dtm": e.Registered}}
	for _, peer := range p.blitzMembers(p.Guild.ID) {
		points := 0
		if s.blitz.phase(now) >= deployment {
			points = 150
		}
		rows = append(rows, Object{"pvid": peer.id, "nickname": peer.name, "total_cp": s.blitz.power, "offense_point": 0, "defense_point": points, "reg_dtm": e.Field.Joined})
	}
	return rows
}
