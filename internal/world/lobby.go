// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"fmt"
	"maps"
	"slices"
)

func (c Card) wire() Object {
	skills := c.skillLevels()
	weapon, armor, accessory := c.Equipment[0].current(), c.Equipment[1].current(), c.Equipment[2].current()
	return Object{"inst_id": c.ID, "ref_id": c.Ref, "rank": c.Rank, "rank_up_cnt": c.Promotions, "overcome_cnt": c.Overcome, "exp": c.XP, "lock": c.Lock,
		"regdate": c.Registered, "mirage_remain_hp": 1000, "equipment_exp": 0, "awk_step": c.Awake, "awk_overcome": c.AwakeOvercome,
		"weapon_rank": weapon.Rank, "weapon_level": weapon.Level, "armor_rank": armor.Rank, "armor_level": armor.Level, "accessory_rank": accessory.Rank, "accessory_level": accessory.Level,
		"skill_1_level": skills[0], "skill_2_level": skills[1], "skill_3_level": skills[2], "skill_4_level": skills[3], "skill_5_level": skills[4],
		"skin_ref_id": "", "skin_id": "", "skin_total_count": 0}
}
func (p *Player) book() []Object {
	rows := []Object{}
	for _, ref := range slices.Sorted(maps.Keys(p.Book)) {
		rows = append(rows, Object{"ref_id": ref, "rank": p.Book[ref]})
	}
	return rows
}
func (p *Player) formations() [5][5]int {
	return [5][5]int{p.Deck, p.Preset, {}, p.Club.Attack, p.Club.Defense}
}
func (p *Player) deck() []Object {
	rows := []Object{}
	for index, deck := range p.formations() {
		if deck[0] == 0 {
			continue
		}
		row := Object{"type": index + 1}
		for i, id := range deck {
			row[fmt.Sprintf("inst_id_%d", i+1)] = id
		}
		rows = append(rows, row)
	}
	return rows
}
func (p *Player) lobby(who Identity) Object {
	// Repair older saves before serializing either tutorial list.
	p.finishFishingNotice()
	progress := p.progress()
	user := Object{"ap": p.AP, "bp": p.BP, "gdp": 0, "max_ap": p.MaxAP, "max_bp": 10, "max_gdp": 100,
		"gold": p.Gold, "iap_qty": 0, "free_iap_qty": p.Free, "honor": 0, "group_exp": p.XP, "vip_exp": p.Supply.veteranXP(), "card_inven_max": 100, "ap_charge_time": p.chargeTime("ap"), "bp_charge_time": p.chargeTime("bp"),
		"leader_inst_id": p.Leader, "is_newbiew": 1, "is_dailyquest_newbie": 1, "is_shared": 0, "tuto": p.Tutorial}
	out := Object{"pvid": p.PVID, "country_code": who.Country, "nick_name": who.Name, "nickname": who.Name, "group_exp": p.XP, "vip_exp": p.Supply.veteranXP(), "league_level": 0,
		"rating_point": 0, "awake": 0, "stage_id": stageID(min(stageCount, len(p.Stars)+1)), "prev_rank": 0, "win_message": "", "lose_message": "",
		"tuto": p.Tutorial, "user": user, "deck": p.deck(), "linear_quest": []Object{}, "daily_quest": []Object{},
		"battle": Object{"league_level": 0, "rating_point": 0, "rank": 0, "league_win": 0, "win": 0, "lose": 0, "maintenance": 0,
			"battle_server_maintenance": 0, "server_maintenance": 0, "state": 1}, "iap_bonus": []Object{}, "iap_achieve_reward": []Object{}, "special": []Object{}, "nickname_list": []string{}}
	user["guild_contribution"] = p.Guild.info()["contribution"]
	out["game_deco_inst"] = decorations(false)
	out["ads"] = p.adRows()
	if p.SampleClaimed {
		out["iap_achieve_reward"] = []Object{{"iap_code": sampleCode, "type": 1, "order": 1}}
	}
	// This flag records the in-game prompt only. No external review is sent.
	out["reviewed"] = 0
	if p.ReviewPrompt != "" {
		out["reviewed"] = 1
	}
	user["honor"] = p.Club.Honor
	if p.Club.Season != 0 {
		maps.Copy(out["battle"].(Object), p.Club.profile(p.PVID))
		p.Club.summary(out)
	}
	for _, key := range []string{"area_progress", "area_achieve", "stage"} {
		user[key] = progress[key]
		out[key] = progress[key]
	}
	p.party(out)
	maps.Copy(out, p.quests())
	return out
}

func (p *Player) party(out Object) {
	for i, id := range append(p.Deck[:], p.Leader) {
		suffix := fmt.Sprint(i + 1)
		if i == 5 {
			suffix = "leader"
		}
		out["inst_id_"+suffix] = 0
		if c := p.card(id); c != nil {
			row := p.cardView(c)
			for _, key := range []string{"inst_id", "ref_id", "skin_ref_id", "rank_up_cnt", "awk_step", "overcome_cnt", "awk_overcome", "rank", "exp", "skill_1_level", "skill_2_level", "skill_3_level", "skill_4_level", "skill_5_level"} {
				out[key+"_"+suffix] = row[key]
			}
		}
	}
}
