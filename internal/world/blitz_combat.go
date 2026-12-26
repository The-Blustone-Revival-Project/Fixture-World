// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
)

func (r *blitzRules) summary(p *Player, name string, own bool) Object {
	e := p.Guild.Blitz
	b := e.Field
	guild := 23 - p.Guild.ID
	if own {
		guild = p.Guild.ID
	}
	def := guilds[guild-11]
	rangers := p.blitzRangers(guild)
	cp, points := len(rangers)*r.power, len(rangers)*150
	orders := []Object{}
	if own {
		cp += e.Power
		points += e.offense() + e.defense()
		for _, k := range slices.Sorted(maps.Keys(b.Orders)) {
			orders = append(orders, Object{"type": k, "msg": b.Orders[k]})
		}
	}
	status := Object{}
	for i, camp := range r.Camp {
		count, survive, life := 1, 1, 10000
		mvp := Object{"pvid": 0, "nickname": "", "profile": ""}
		state := b.Camps[i]
		if own {
			if i >= len(rangers) {
				count = 0
			}
			for _, team := range b.Teams {
				if team.Camp == camp.ID {
					count++
				}
			}
			survive = count
			if count == 0 {
				life = 0
			}
			if state.Cleared > 0 {
				points += 2250 + 50
				if camp.Link == "[]" {
					points += 2250
				}
			}
		} else {
			hp := state.life()
			life = (hp[0] + hp[1] + hp[2] + hp[3] + 3) / 4
			if state.Cleared != 0 {
				survive = 0
				mvp = Object{"pvid": p.PVID, "nickname": name, "profile": defaultPhoto}
			}
		}
		status[camp.ID] = Object{"deploy_cnt": count, "survive_cnt": survive, "remain_hp": life, "mvp": mvp}
	}
	return Object{"guild_id": guild, "guild_name": def.Name, "icon_url": def.Emblem, "total_cp": cp, "point": points, "message": orders, "camp_status": status}
}

func (r *blitzRules) reachable(b *blitzField, camp string) bool {
	parents := r.incoming[camp]
	if len(parents) == 0 {
		return true
	}
	for _, parent := range parents {
		if b.Camps[campIndex(parent)].Cleared > 0 {
			return true
		}
	}
	return false
}
func (c campBattle) result() Object {
	row := Object{"order": "1"}
	for i, id := range npcRefs {
		row[cardKey(i)] = Object{"ref_id": id, "remain_hp": c.life()[i]}
	}
	return row
}

func (r *blitzRules) battle(p *Player, path string, f url.Values, now int64, phase int) Reply {
	e := &p.Guild.Blitz
	b := e.Field
	if path == "/gvg/GetResult" && phase == results {
		return r.reward(p)
	}
	if phase != combat {
		return reject("combat closed")
	}
	a := b.Target
	switch path {
	case "/gvg/CombatCancel":
		if a == nil {
			return reject("no active challenge")
		}
		b.Target = nil // attackers spent by Begin stay spent
		return ok(Object{})
	case "/gvg/CombatReady":
		id := f.Get("camp_id")
		if f.Get("order") != "1" || !campID(id) || !r.reachable(b, id) {
			return reject("camp unavailable")
		}
		c := b.Camps[campIndex(id)]
		if c.Cleared != 0 || a != nil && a.Camp != id {
			return reject("unavailable defense")
		}
		if a == nil {
			b.Target = &attackPick{Camp: id, At: now}
			b.Last = nil
		}
		return ok(Object{"camp": c.result()})
	case "/gvg/CombatBegin":
		if a == nil {
			return reject("no opponent selected")
		}
		c := &b.Camps[campIndex(a.Camp)]
		raw := f.Get("card_list")
		if len(a.Cards) > 0 {
			var retry []string
			if len(raw) > 512 || json.Unmarshal([]byte(raw), &retry) != nil || !slices.Equal(retry, a.Cards) {
				return reject("different active formation")
			}
		} else {
			cards := e.pick(raw, 1, 0)
			if cards == nil {
				return reject("invalid attackers")
			}
			a.Cards, a.At = cards, now
			if b.Attacks == nil {
				b.Attacks = map[string]string{}
			}
			for _, id := range cards {
				b.Attacks[id] = a.Camp
			}
			if c.Attempts == 0 {
				c.HP = c.life()
			}
			c.Attempts++
		}
		allies, defenders := []Object{}, []Object{}
		for _, id := range a.Cards {
			allies = append(allies, Object{"ref_id": id, "enemy_camp_id": a.Camp})
		}
		for i, row := range r.roster {
			card := maps.Clone(row)
			card["remain_hp"] = c.HP[i]
			defenders = append(defenders, card)
		}
		return ok(Object{"card_list": allies, "enemy_list": defenders})
	case "/gvg/CombatEnd":
		my, enemy := f.Get("my"), f.Get("enemy")
		if a == nil && b.Last != nil && b.Last.My == my && b.Last.Enemy == enemy {
			return ok(b.Last.Data)
		}
		if a == nil || len(a.Cards) == 0 {
			return reject("no active attack")
		}
		return r.finish(e, my, enemy, now)
	}
	return reject("no result in this phase")
}

// The two JSON form fields start as null. Negative one is the client's
// unchanged-HP sentinel. Reject duplicate, unregistered, or oversized logs.
func combatLog(raw string, refs []string) (map[string]int, bool) {
	var rows []Object
	if len(raw) > 4096 || json.Unmarshal([]byte(raw), &rows) != nil || len(rows) > len(refs) {
		return nil, false
	}
	hp := map[string]int{}
	for _, row := range rows {
		id, _ := row["ref_id"].(string)
		if _, seen := hp[id]; seen || !slices.Contains(refs, id) {
			return nil, false
		}
		for _, key := range []string{"remain_hp", "dmg", "heal", "tank"} {
			n, valid := row[key].(float64)
			if !valid || n > 2147483647 || n != float64(int(n)) {
				return nil, false
			}
			if key == "remain_hp" {
				if n < -1 || n > 10000 {
					return nil, false
				}
				hp[id] = int(n)
			} else if n < 0 {
				return nil, false
			}
		}
	}
	return hp, true
}

func (r *blitzRules) finish(e *BlitzEntry, my, enemy string, now int64) Reply {
	b := e.Field
	a := b.Target
	c := &b.Camps[campIndex(a.Camp)]
	own, okOwn := combatLog(my, a.Cards)
	opp, okOpp := combatLog(enemy, npcRefs[:])
	if !okOwn || !okOpp || len(own)+len(opp) == 0 {
		return reject("invalid combat log")
	}
	next := c.HP
	for i, ref := range npcRefs {
		v, found := opp[ref]
		if !found || v < 0 {
			continue
		}
		if c.HP[i] == 0 && v > 0 {
			return reject("defeated hunter cannot return")
		}
		next[i] = v
	}
	c.HP = next
	detail := []Object{}
	if c.HP == [4]int{} {
		c.Cleared = now
		survivors := len(a.Cards)
		for _, hp := range own {
			if hp == 0 {
				survivors--
			}
		}
		for i, multi := range []int{1, 1, 1, survivors, 4 - len(a.Cards)} {
			if multi == 0 || i == 1 && c.Attempts != 1 || i == 2 && c.Attempts != 2 {
				continue
			}
			price := r.Point[i].Val
			c.Score += price * multi
			detail = append(detail, Object{"point_id": i + 1, "val": price, "multi": multi})
		}
	} else {
		c.Defenses++
	}
	data := Object{"user": Object{"offense_point": e.offense(), "defense_point": e.defense()}, "point_detail": detail, "camp": c.result()}
	wire, err := json.Marshal(data)
	if err != nil {
		return reject("invalid combat receipt")
	}
	b.Target = nil
	b.Last = &blitzReceipt{my, enemy, wire}
	return ok(data)
}

func (r *blitzRules) reward(p *Player) Reply {
	e := &p.Guild.Blitz
	guild := r.summary(p, "", true)
	mine := guild["point"].(int)
	power := guild["total_cp"].(int)
	other := r.summary(p, "", false)["point"].(int)
	personal := e.offense() + e.defense()
	gold, pieces, contribution, win := 0, 0, 0, 0
	if mine > other {
		win = 1
	}
	mvp := []Object{}
	if personal > 0 {
		mvp = append(mvp, Object{"pvid": p.PVID, "point": personal})
	}
	for _, peer := range p.blitzRangers(p.Guild.ID) {
		mvp = append(mvp, Object{"pvid": peer.id, "point": 150})
	}
	slices.SortStableFunc(mvp, func(a, b Object) int { return b["point"].(int) - a["point"].(int) })
	if personal > 0 && mine >= 3000 {
		for _, tier := range r.Reward {
			if power >= tier.Min && power < tier.Max {
				gold, pieces, contribution = tier.Gold, tier.fragments, 10
				if win == 0 {
					gold /= 2
					pieces /= 2
				}
			}
		}
	}
	items := []Object{}
	if pieces > 0 {
		items = append(items, Object{"id": "local_metron_fragment", "qty": pieces})
	}
	list, _ := json.Marshal(items)
	summary := Object{"point": mine, "is_win": win, "contribution_multi": contribution, "gold": gold, "ap": 0, "bp": 0, "free_iap": 0, "item_list": string(list)}
	out := Object{"summary": Object{"my": summary, "opposite": Object{"point": other}}, "mvp": mvp}
	if e.Field.Paid || gold == 0 {
		return ok(out)
	}
	bonus := p.Guild.Contribution / 10
	if p.Gold > 2147483647-gold || p.Guild.Contribution > 2147483647-bonus {
		return reject("reward overflow")
	}
	p.Gold += gold
	p.Guild.Contribution += bonus
	stack := p.grantStack("local_metron_fragment", pieces)
	out["reward"] = Object{"update": Object{"rupee": p.Gold, "contribution": p.Guild.Contribution}, "add": Object{"item": []Object{{"inst_id": stack["inst_id"], "ref_id": stack["ref_id"], "qty": pieces}}}}
	e.Field.Paid = true
	return ok(out)
}
