// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"strconv"
)

type hunterRank struct {
	Ref  string
	Rank int
}
type hunterRow struct {
	base    map[string]float32
	attr    int
	gear    map[[2]int]equipmentBonus
	awake   [4]map[string]float32
	effects *trainingEffects
}
type hunterStats map[hunterRank]*hunterRow

func readHunterStats(data []byte, birth map[string]int) (hunterStats, error) {
	var refs []struct {
		ID        string
		Equipment []equipmentBonus
		Stat      []map[string]json.Number
		Base      struct {
			Attr   int
			Source int `json:"is_source"`
		}
	}
	if err := json.Unmarshal(data, &refs); err != nil {
		return nil, err
	}
	stats := hunterStats{}
	for _, ref := range refs {
		if ref.Base.Source != 0 {
			continue
		}
		gear := map[[2]int]equipmentBonus{}
		for _, b := range ref.Equipment {
			key := [2]int{b.Type, b.Rank}
			if _, dup := gear[key]; dup || b.Type < 1 || b.Type > 3 || b.Rank < 1 || b.Rank > 5 || b.Awake != 0 {
				return nil, errors.New("invalid equipment slot")
			}
			gear[key] = b
		}
		if len(gear) != 0 && len(gear) != 15 {
			return nil, errors.New("missing equipment rank")
		}
		for _, r := range ref.Stat {
			rank, err := r["rank"].Int64()
			if err != nil {
				return nil, err
			}
			step, err := r["awk_step"].Int64()
			if err != nil || step < 0 || step > 3 {
				return nil, errors.New("invalid awakening step")
			}
			key := hunterRank{ref.ID, int(rank)}
			if step != 0 && stats[key] == nil {
				// Standalone awakened display rows have no base instance.
				continue
			}
			if birth[ref.ID] == 0 {
				birth[ref.ID] = int(rank)
			}
			if step == 0 && stats[key] != nil {
				return nil, errors.New("ambiguous hunter rank")
			}
			row := map[string]float32{}
			for _, k := range []string{"hp", "atk", "def", "hp_up", "atk_up", "def_up", "spd", "crt_chance", "crt_dmg", "penetration", "block_chance", "block_dec_dmg", "attr_enhance", "attr_resist", "hp_regen"} {
				v, err := strconv.ParseFloat(r[k].String(), 32)
				if err != nil {
					return nil, err
				}
				row[k] = float32(v)
			}
			if step == 0 {
				stats[key] = &hunterRow{base: row, attr: ref.Base.Attr, gear: gear}
			} else {
				if rank != 5 || stats[key].awake[step] != nil {
					return nil, errors.New("ambiguous awakened rank")
				}
				stats[key].awake[step] = row
			}
		}
	}
	return stats, nil
}

// Keep the client's float32 rounding for the combined combat stats.
func (h hunterStats) project(c Card, skin string) (Object, int) {
	return h.withJewels(c, skin, nil)
}
func (h hunterStats) withJewels(c Card, skin string, owned []jewel) (Object, int) {
	return h.projectHunter(c, skin, owned, nil)
}

func (h hunterStats) projectHunter(c Card, skin string, owned []jewel, book map[string]int) (Object, int) {
	ref := h[hunterRank{c.Ref, c.Rank}]
	if ref == nil {
		return nil, 0
	}
	stats := ref.base
	if c.Awake != 0 {
		if c.Awake < 1 || c.Awake > 3 || ref.awake[c.Awake] == nil {
			return nil, 0
		}
		stats = ref.awake[c.Awake]
	}
	row := maps.Clone(stats)
	bonus := ref.bonuses(c)
	multiplier := jewelBonuses(row, c.ID, owned)
	if fateActive(c.Ref, book) {
		multiplier["hp"] += 0.01
	}
	level := 1 + min(29, c.XP/100)
	skills, _ := json.Marshal(c.skillLevels())
	data := Object{"ref_id": c.Ref, "skin_id": skin, "rank": c.Rank, "level": level, "skill_level": string(skills), "overcome_cnt": c.Overcome, "awk_step": c.Awake, "awk_overcome": c.AwakeOvercome}
	for key, v := range row {
		data[key] = strconv.FormatFloat(float64(v), 'f', -1, 32)
	}
	core := func(k string) float32 {
		base := float32(int(stats[k]) + level*int(row[k+"_up"]))
		if e := ref.effects; e != nil {
			base *= 1 + 0.01*float32(c.Promotions*e.partial[c.Rank])
			base *= 1 + 0.01*(e.ordinary[c.Overcome][k]+e.awakened[c.AwakeOvercome][k])
		}
		// Strength retains the fractional set bonus. The stat label truncates it.
		v := base + base*multiplier[k] + (row[k] - stats[k]) + float32(bonus[k])
		data[k], data[k+"_up"] = strconv.Itoa(int(v)), "0"
		return v
	}
	hp, atk, def := core("hp"), core("atk"), core("def")
	extra := max(0, (row["crt_dmg"]-100)*row["crt_chance"]*0.01)
	attack := (100 + extra) * (float32(c.Rank*2+8) * atk) * 0.006
	guard := (hp + 100) * def * (row["block_chance"] + 100) * (row["block_dec_dmg"] + 200) * 2e-7
	power := max(0, int(float32(math.Sqrt(float64(attack*guard)))+10-335))
	data["cp"] = power
	return data, power
}
