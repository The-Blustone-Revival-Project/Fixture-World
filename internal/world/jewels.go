// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
)

type jewelMine struct {
	Day      int64
	FreeUsed bool
	// Mile is stored in tenths to preserve the first fixture receipts.
	// Awards counts complete cycles, Claimed covers this cycle only.
	Paid, Mile, Awards, Draws int
	Claimed                   [3]bool
	Owned                     []jewel
}

var mineSteps = [3]int{10, 30, 50}

type jewel struct {
	ID, Part, Family, Rank, Level int
	Hunter, Position              int
}

var jewelStats = [...]string{"", "hp", "atk", "def", "crt_chance", "crt_dmg", "block_chance", "block_dec_dmg", "attr_enhance", "attr_resist", "spd", "hp_regen", "penetration"}
var jewelScale = [...]float64{0, 300, 100, 100, 1, 100, 1, 100, 100, 100, 0.05, 100, 1}

func (j jewel) ref() string { return fmt.Sprintf("local_jewel_%d_%d_%d", j.Part, j.Family, j.Rank) }

func (j jewel) view() Object {
	main := Object{"rank": j.Rank, "awk_step": 0, "hp_up": "0", "atk_up": "0", "def_up": "0"}
	for _, key := range jewelStats[1:] {
		main[key] = "0"
	}
	main[jewelStats[j.Family]] = strconv.FormatFloat(jewelScale[j.Family]*float64(j.Level+j.Rank-1), 'f', 2, 64)
	abilities := Object{"level_up_failed": 0, "main": main, "sub": []Object{}}
	encoded, _ := json.Marshal(abilities)
	return Object{"inst_id": j.ID, "ref_id": j.ref(), "rank": j.Rank, "level": j.Level, "target_inst_id": j.Hunter, "position": j.Position, "abilities": abilities, "ability": string(encoded)}
}

func (p *Player) validJewels(ids map[int]bool) bool {
	m := &p.Mine
	if m.Day < 0 || m.Paid < 0 || m.Paid > 10 || m.Mile < 0 || m.Mile > 500 || m.Mile%10 != 0 || m.Awards < 0 || m.Draws < len(m.Owned) {
		return false
	}
	for i, taken := range m.Claimed {
		if taken && m.Mile < 10*mineSteps[i] {
			return false
		}
	}
	slots := map[[3]int]bool{}
	for _, j := range m.Owned {
		if j.ID <= 0 || j.ID >= p.NextID || ids[j.ID] || j.Part < 1 || j.Part > 3 || j.Family < 1 || j.Family >= len(jewelStats) || j.Rank < 1 || j.Rank > 5 || j.Level < 1 || j.Level > 15 {
			return false
		}
		ids[j.ID] = true
		if j.Hunter == 0 && j.Position == 0 {
			continue
		}
		key := [3]int{j.Hunter, j.Part, j.Position}
		c := p.card(j.Hunter)
		if slots[key] || c == nil || c.Rank < 4 || j.Position < 1 || j.Position > 2 || j.Position == 2 && c.Equipment[j.Part-1].current().Rank < 3 {
			return false
		}
		slots[key] = true
	}
	return len(m.Owned)-len(slots) <= 300
}

func (m *jewelMine) balance() Object {
	status := []Object{}
	for i, step := range mineSteps {
		used, remain := m.Awards, 0
		if m.Claimed[i] {
			used++
		} else if m.Mile >= 10*step {
			remain = 1
		}
		status = append(status, Object{"mile": step, "used": used, "remain": remain})
	}
	return Object{"mile": m.Awards*50 + m.Mile/10, "status": status}
}

func (m *jewelMine) spare() int {
	n := 0
	for _, j := range m.Owned {
		if j.Hunter == 0 {
			n++
		}
	}
	return n
}

func (m *jewelMine) info() Object {
	free := 1
	if m.FreeUsed {
		free = 0
	}
	return Object{"daily_free": free, "mileage": m.balance()}
}
func (p *Player) jewels(path string, f url.Values, now int64) Reply {
	m := &p.Mine
	if day := now / daySeconds; day > m.Day {
		m.Day, m.FreeUsed, m.Paid = day, false, 0
	}
	switch path {
	case "/lobby/GetGemInven":
		rows := []Object{}
		for _, j := range m.Owned {
			rows = append(rows, j.view())
		}
		return ok(rows)
	case "/lobby/GetGemGachaInfo":
		return ok(m.info())
	}
	if now/daySeconds < m.Day || !p.done(49, 0) {
		return reject("Jewel Mine unavailable")
	}
	switch path {
	case "/gem/Sell":
		return p.sellJewels(f)
	case "/gem/LevelUp":
		return p.polish(f)
	case "/card_handler/EquipGem":
		return p.mountJewels(f)
	}
	count, rank := 1, 1
	key := "effect_id"
	if path == "/gem/PaidGacha" {
		key = "pool_id"
	}
	family, valid := number(f, key)
	if !valid || family < 1 || family >= len(jewelStats) {
		return reject("unknown jewel family")
	}
	switch path {
	case "/gem/DailyFreeGacha":
		if m.FreeUsed {
			return reject("free draw unavailable")
		}
		m.FreeUsed = true
	case "/gem/PaidGacha":
		n, valid := number(f, "repat_count")
		if !valid || n != 1 && n != 10 || f.Get("price_type") != "1" || m.Paid+n > 10 || p.Free < 25*n || m.Mile+10*n > 500 {
			return reject("invalid premium draw")
		}
		p.Free -= 25 * n
		m.Mile += 10 * n
		m.Paid += n
		count, rank = n, 3
		if n == 10 {
			count++
		}
	case "/gem/MileageGacha":
		step, valid := number(f, "mile")
		i := slices.Index(mineSteps[:], step)
		if !valid || i < 0 || m.Mile < 10*step || m.Claimed[i] {
			return reject("no mileage reward")
		}
		m.Claimed[i] = true
		rank = 3 + i
		if !slices.Contains(m.Claimed[:], false) {
			m.Awards++
			m.Mile = 0
			m.Claimed = [3]bool{}
		}
	default:
		return reject("unknown jewel operation")
	}
	if m.spare()+count > 300 {
		return reject("jewel inventory full")
	}
	// Cycle through the three parts within the chosen family. Use the
	// displayed minimum rank and guarantee a four-star bonus in a bundle.
	rows := []Object{}
	for i := 0; i < count; i++ {
		if i == 10 {
			rank = 4
		}
		j := jewel{ID: p.NextID, Part: 1 + m.Draws%3, Family: family, Rank: rank, Level: 1}
		p.NextID++
		m.Draws++
		m.Owned = append(m.Owned, j)
		rows = append(rows, j.view())
	}
	out := m.info()
	out["user"] = Object{"iap_qty": 0, "free_iap_qty": p.Free}
	out["gem"], out["special"] = rows, []Object{}
	return ok(out)
}

func (p *Player) sellJewels(f url.Values) Reply {
	ids := []json.Number{}
	if f.Has("inst_id") == f.Has("inst_id_list") {
		return reject("expected single or batch sale")
	}
	if f.Has("inst_id") {
		ids = append(ids, json.Number(f.Get("inst_id")))
	} else if json.Unmarshal([]byte(f.Get("inst_id_list")), &ids) != nil {
		return reject("invalid jewel list")
	}
	if len(ids) == 0 || len(ids) > 300 {
		return reject("empty or oversized sale")
	}
	sale := map[int]bool{}
	for _, v := range ids {
		id, err := strconv.Atoi(v.String())
		if err != nil || id <= 0 || strconv.Itoa(id) != v.String() || sale[id] {
			return reject("invalid jewel ID")
		}
		sale[id] = true
	}
	total, found := 0, 0
	for _, j := range p.Mine.Owned {
		if sale[j.ID] && j.Hunter == 0 {
			total += 25 * j.Rank * (1 + j.Level)
			found++
		}
	}
	if found != len(ids) || p.Gold > 2147483647-total {
		return reject("missing or mounted jewel")
	}
	p.Mine.Owned = slices.DeleteFunc(p.Mine.Owned, func(j jewel) bool { return sale[j.ID] })
	p.Gold += total
	return ok(Object{"user": Object{"gold": Object{"cur": p.Gold}, "item": []Object{}}})
}

// Published polish prices are all 100% success. Reserve the maximum budget
// requested and charge only the first successful try.
func (p *Player) polish(f url.Values) Reply {
	id, valid := number(f, "inst_id")
	tries, okTries := number(f, "max_tries")
	if !valid || !okTries || tries < 1 || tries > 100 {
		return reject("invalid polish request")
	}
	for i := range p.Mine.Owned {
		j := &p.Mine.Owned[i]
		if id != j.ID {
			continue
		}
		fee := 250 * (j.Level + 1)
		if j.Level == 15 || fee*tries > p.Gold || j.Hunter != 0 && p.jewelBusy() {
			return reject("polish unavailable")
		}
		j.Level++
		p.Gold -= fee
		return ok(Object{"user": Object{"gold": Object{"cur": p.Gold}, "item": []Object{}}, "achievement": nil, "tries": 1, "gem": j.view()})
	}
	return reject("unknown jewel")
}

func (p *Player) jewelBusy() bool {
	return p.Battle != nil || p.Abyss.Active != nil || p.Search.Active != nil || p.Club.Active != 0 || p.dispatchActive()
}

func (p *Player) mountJewels(f url.Values) Reply {
	c := p.trainingTarget(f)
	mode := f.Get("price_type")
	if c == nil || c.Rank < 4 || p.jewelBusy() || mode != "0" && mode != "1" && mode != "2" {
		return reject("invalid mount target")
	}
	var raw map[string][]json.Number
	if json.Unmarshal([]byte(f.Get("combination")), &raw) != nil || len(raw) != 3 {
		return reject("invalid mount grid")
	}
	type cell struct{ part, pos int }
	grid := map[int]cell{}
	for part, key := range []string{"weapons", "armors", "accessories"} {
		if len(raw[key]) != 2 {
			return reject("invalid mount grid")
		}
		for pos, v := range raw[key] {
			id, err := strconv.Atoi(v.String())
			if err != nil || id < 0 || strconv.Itoa(id) != v.String() {
				return reject("invalid jewel")
			}
			if id == 0 {
				continue
			}
			if grid[id].part != 0 || pos == 1 && c.Equipment[part].current().Rank < 3 {
				return reject("slot locked or duplicate")
			}
			grid[id] = cell{part + 1, pos + 1}
		}
	}
	rows := []Object{}
	fee := 0
	for i := range p.Mine.Owned {
		j := &p.Mine.Owned[i]
		wanted, present := grid[j.ID]
		if present && (j.Part != wanted.part || j.Hunter != 0 && j.Hunter != c.ID) {
			return reject("wrong part or hunter")
		}
		if j.Hunter == c.ID && wanted.pos != j.Position {
			price := 5 * j.Level / 2
			if j.Level == 15 {
				price = 40
			}
			if mode == "2" {
				price = 2500 * j.Level
				if j.Level == 15 {
					price = 40000
				}
			}
			fee += price
		}
		if present || j.Hunter == c.ID {
			j.Position, j.Hunter = wanted.pos, 0
			if present {
				j.Hunter = c.ID
				delete(grid, j.ID)
			}
			rows = append(rows, j.view())
		}
	}
	if len(grid) > 0 || p.Mine.spare() > 300 || mode == "0" && fee > 0 || mode == "1" && fee > p.Free || mode == "2" && fee > p.Gold {
		return reject("mount unavailable")
	}
	if mode == "1" {
		p.Free -= fee
	} else {
		p.Gold -= fee
	}
	return ok(Object{"user": Object{"gold": Object{"cur": p.Gold}, "gdp": Object{"cur": 0}, "iap_qty": 0, "free_iap_qty": p.Free, "item": []Object{}}, "achievement": nil, "gems": rows})
}

// Normalize GetGemCombinationEffect and main abilities from wire units.
// Only the three core set bonuses multiply the underlying stat.
func jewelBonuses(row map[string]float32, target int, owned []jewel) map[string]float32 {
	var counts [13]int
	var sets = [...]float32{0, 0.06, 0.06, 0.06, 6, 60, 5, 10, 35, 35, 1.72, 30, 16}
	var pieces = [...]int{0, 2, 2, 2, 2, 4, 2, 4, 4, 4, 4, 4, 4}
	for _, j := range owned {
		if j.Hunter == 0 || j.Hunter != target {
			continue
		}
		family := j.Family
		counts[family]++
		value := jewelScale[family] * float64(j.Rank+j.Level-1)
		switch family {
		case 4, 6, 10, 12:
		default:
			value /= 100
		}
		row[jewelStats[family]] += float32(value)
	}
	multiplier := map[string]float32{}
	for family, key := range jewelStats {
		if counts[family] == 0 {
			continue
		}
		value := sets[family] * float32(counts[family]/pieces[family])
		if family <= 3 {
			multiplier[key] = value
		} else {
			row[key] += value
		}
	}
	return multiplier
}
