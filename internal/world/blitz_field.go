// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type blitzField struct {
	Joined  int64
	Orders  map[string]string
	Hold    *defensePick
	Teams   []defenseTeam
	Attacks map[string]string
	Target  *attackPick
	Camps   [10]campBattle
	Last    *blitzReceipt
	Paid    bool
}
type defensePick struct {
	Camp, Order string
	At          int64
}
type defenseTeam struct {
	Camp, Order string
	Cards       []string
}
type attackPick struct {
	Camp  string
	At    int64
	Cards []string
}
type campBattle struct {
	Attempts, Defenses int
	HP                 [4]int
	Cleared            int64
	Score              int
}
type blitzReceipt struct {
	My, Enemy string
	Data      json.RawMessage
}

func (e BlitzEntry) offense() int {
	score := 0
	if e.Field != nil {
		for _, c := range e.Field.Camps {
			score += c.Score
		}
	}
	return score
}
func (e BlitzEntry) defense() int {
	if e.Field == nil {
		return 0
	}
	return len(e.Field.Teams) * 150
}

func validOrder(key, msg string) bool {
	if !utf8.ValidString(msg) || strings.ContainsRune(msg, 0) || utf8.RuneCountInString(msg) > 64 {
		return false
	}
	side, camp, _ := strings.Cut(key, "_")
	return key == "main" || (side == "my" || side == "enemy") && campID(camp)
}
func slot(camp, order string) bool { return campID(camp) && (order == "1" || order == "2") }
func (b *blitzField) valid(e BlitzEntry) bool {
	// In open registration the player can reach the tenth clear in a
	// later week. Weekly events expire in advanceBlitz before field access.
	if b.Joined < e.Registered || len(b.Teams) > len(e.Cards)/4 {
		return false
	}
	for k, v := range b.Orders {
		if !validOrder(k, v) {
			return false
		}
	}
	if h := b.Hold; h != nil && (!slot(h.Camp, h.Order) || h.At < b.Joined) {
		return false
	}
	owned := map[string]bool{}
	for _, data := range e.Cards {
		var row struct {
			Ref string `json:"ref_id"`
		}
		if json.Unmarshal(data, &row) != nil {
			return false
		}
		owned[row.Ref] = true
	}
	for ref, camp := range b.Attacks {
		if !owned[ref] || !campID(camp) {
			return false
		}
		delete(owned, ref)
	}
	slots := map[string]bool{}
	for _, team := range b.Teams {
		key := team.Camp + team.Order
		if !slot(team.Camp, team.Order) || slots[key] || len(team.Cards) != 4 || team.Order == "1" && team.Camp != "110" {
			return false
		}
		slots[key] = true
		for _, ref := range team.Cards {
			if !owned[ref] {
				return false
			}
			delete(owned, ref)
		}
	}
	if a := b.Target; a != nil {
		if !campID(a.Camp) || a.At < b.Joined || len(a.Cards) > 4 {
			return false
		}
		for i, ref := range a.Cards {
			if b.Attacks[ref] != a.Camp || slices.Contains(a.Cards[:i], ref) {
				return false
			}
		}
	}
	for _, c := range b.Camps {
		if c.Attempts < 0 || c.Defenses < 0 || c.Defenses > c.Attempts || c.Score < 0 || (c.Cleared != 0) != (c.Score != 0) {
			return false
		}
		for _, hp := range c.HP {
			if hp < 0 || hp > 10000 || c.Cleared > 0 && hp != 0 {
				return false
			}
		}
	}
	return b.Last == nil || json.Valid(b.Last.Data)
}

func (e BlitzEntry) registeredCards() map[string]Object {
	cards := map[string]Object{}
	for _, raw := range e.Cards {
		var card Object
		if json.Unmarshal(raw, &card) == nil {
			cards[card["ref_id"].(string)] = card
		}
	}
	return cards
}
func (b *blitzField) used(ref string) bool {
	if b.Attacks[ref] != "" {
		return true
	}
	for _, team := range b.Teams {
		if slices.Contains(team.Cards, ref) {
			return true
		}
	}
	return false
}

func (p *Player) blitzInstance(now int64, s *Server) Object {
	e := p.Guild.Blitz
	phase := s.blitz.phase(now)
	if phase > results {
		// The weekly result window has closed. Keep the saved receipt
		// until rollover, but stop advertising a team the player cannot see.
		return BlitzEntry{Auto: e.Auto}.instance(0)
	}
	out := e.instance(p.Guild.ID)
	if e.Field == nil || !matchPhase(phase) {
		return out
	}
	out["enemy_guild_id"] = 23 - p.Guild.ID
	user := out["user"].(Object)
	user["commander"] = p.PVID
	user["offense_point"], user["defense_point"] = e.offense(), e.defense()
	cards := make([]Object, len(e.Cards))
	for i, raw := range e.Cards {
		_ = json.Unmarshal(raw, &cards[i])
		if camp := e.Field.Attacks[cards[i]["ref_id"].(string)]; camp != "" {
			cards[i]["enemy_camp_id"] = camp
		}
	}
	out["card_list"] = cards
	teams := []Object{}
	for _, team := range e.Field.Teams {
		row := Object{"camp_id": team.Camp, "order": team.Order}
		for i, ref := range team.Cards {
			row[cardKey(i)] = ref
		}
		teams = append(teams, row)
	}
	out["deployed_list"] = teams
	return out
}

func cardKey(i int) string { return "card_" + strconv.Itoa(i+1) }
func (c campBattle) life() [4]int {
	if c.Attempts == 0 {
		return [4]int{10000, 10000, 10000, 10000}
	}
	return c.HP
}
func (b *blitzField) expire(now int64) {
	if h := b.Hold; h != nil && now >= h.At+180 {
		b.Hold = nil
	}
	if a := b.Target; a != nil {
		limit := int64(180)
		if len(a.Cards) != 0 {
			limit = 600
		}
		if now >= a.At+limit {
			b.Target = nil
		}
	}
}

func (s *Server) onField(p *Player, name, path string, f url.Values, now int64) Reply {
	e := &p.Guild.Blitz
	b := e.Field
	phase := s.blitz.phase(now)
	if b == nil || !matchPhase(phase) {
		return reject("no active match")
	}
	b.expire(now)
	camp, order := f.Get("camp_id"), f.Get("order")
	switch path {
	case "/gvg/GetStrategy":
		msg := map[string]string{"main": b.Orders["main"]}
		for _, c := range s.blitz.Camp {
			for _, prefix := range []string{"my_", "enemy_"} {
				key := prefix + c.ID
				msg[key] = b.Orders[key]
			}
		}
		return ok(Object{"message": msg})
	case "/gvg/UpdateStrategy":
		key, msg := f.Get("type"), f.Get("msg")
		if phase > combat || !f.Has("msg") || !validOrder(key, msg) {
			return reject("invalid Blitz order")
		}
		if b.Orders == nil {
			b.Orders = map[string]string{}
		}
		if msg == "" {
			delete(b.Orders, key)
		} else {
			b.Orders[key] = msg
		}
		return ok(Object{"message": []Object{{"type": key, "msg": msg}}})
	case "/gvg/GetSummaryInfo":
		return ok(Object{"max_deck_cnt": capacity, "my": s.blitz.summary(p, name, true), "enemy": s.blitz.summary(p, name, false)})
	case "/gvg/GetCampClearPointLog", "/gvg/GetCampDetail", "/gvg/GetDefenderList":
		if !campID(camp) {
			return reject("invalid camp")
		}
		side := "0"
		if path == "/gvg/GetCampClearPointLog" {
			side = f.Get("is_myteam")
		} else if path == "/gvg/GetDefenderList" {
			side = f.Get("is_myguild")
		}
		if side != "0" && side != "1" {
			return reject("invalid camp side")
		}
		log := []Object{}
		c := b.Camps[campIndex(camp)]
		if side == "0" && c.Cleared != 0 {
			log = append(log, Object{"pvid": p.PVID, "nickname": name, "reg_dtm": c.Cleared, "total_point": c.Score})
		}
		if path == "/gvg/GetCampClearPointLog" {
			return ok(Object{"camp_id": camp, "point_list": log})
		}
		return ok(Object{"camp": s.blitz.defenders(p, name, camp, side == "1", phase), "point_list": log})
	case "/gvg/OccupyDefender", "/gvg/DeployDefender":
		if phase != deployment || !slot(camp, order) || order == "1" && campIndex(camp) < len(p.blitzRangers(p.Guild.ID)) {
			return reject("unavailable slot")
		}
		for _, t := range b.Teams {
			if t.Camp != camp || t.Order != order {
				continue
			}
			var refs []string
			if path == "/gvg/DeployDefender" && json.Unmarshal([]byte(f.Get("card_list")), &refs) == nil && slices.Equal(refs, t.Cards) {
				return ok(Object{})
			}
			return reject("occupied slot")
		}
		if path == "/gvg/OccupyDefender" {
			b.Hold = &defensePick{camp, order, now}
			return ok(Object{})
		}
		if b.Hold == nil || b.Hold.Camp != camp || b.Hold.Order != order {
			return reject("no reservation")
		}
		refs := e.pick(f.Get("card_list"), 4, s.blitz.Camp[campIndex(camp)].Min)
		if refs == nil {
			return reject("invalid defenders")
		}
		b.Teams = append(b.Teams, defenseTeam{camp, order, refs})
		b.Hold = nil
		return ok(Object{})
	}
	return s.blitz.battle(p, path, f, now, phase)
}

func (e BlitzEntry) pick(raw string, minimum, power int) []string {
	var refs []string
	if len(raw) > 512 || json.Unmarshal([]byte(raw), &refs) != nil || len(refs) < minimum || len(refs) > 4 {
		return nil
	}
	cards := e.registeredCards()
	for i, ref := range refs {
		card := cards[ref]
		cp, ok := card["cp"].(float64)
		if !ok || cp < float64(power) || slices.Contains(refs[:i], ref) || e.Field.used(ref) {
			return nil
		}
	}
	return refs
}

func (r *blitzRules) defenders(p *Player, name, camp string, own bool, phase int) []Object {
	e := p.Guild.Blitz
	b := e.Field
	guild := 23 - p.Guild.ID
	if own {
		guild = p.Guild.ID
	}
	peers := p.blitzRangers(guild)
	rows := []Object{}
	for _, order := range []string{"1", "2"} {
		row := Object{"order": order, "pvid": 0, "nickname": "", "defense_cnt": 0, "challenger": 0}
		for i := range 4 {
			row[cardKey(i)] = nil
		}
		idx := campIndex(camp)
		if order == "1" && idx < len(peers) {
			row["pvid"], row["nickname"] = peers[idx].id, peers[idx].name
			c := campBattle{}
			if !own {
				c = b.Camps[idx]
				if a := b.Target; a != nil && a.Camp == camp && phase == combat {
					row["challenger"] = p.PVID
				}
			}
			row["defense_cnt"] = c.Defenses
			for i, card := range r.roster {
				copy := maps.Clone(card)
				copy["remain_hp"] = c.life()[i]
				row[cardKey(i)] = copy
			}
		} else if own {
			if h := b.Hold; phase == deployment && h != nil && h.Camp == camp && h.Order == order {
				row["pvid"], row["nickname"] = p.PVID, name
			}
			for _, team := range b.Teams {
				if team.Camp != camp || team.Order != order {
					continue
				}
				row["pvid"], row["nickname"] = p.PVID, name
				cards := e.registeredCards()
				for i, ref := range team.Cards {
					cards[ref]["remain_hp"] = 10000
					row[cardKey(i)] = cards[ref]
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}
