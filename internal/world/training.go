// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"slices"
)

type trainingCatalog struct {
	advanced advancedTraining
	prices   struct{ Level, Rank []int }
	hunters  map[string]skillRequirements
	skills   map[[2]int]skillFee
}
type skillRequirements struct {
	family string
	role   int
	unlock [5]int
}
type skillFee struct {
	rank, gold int
	materials  map[string]int
}

func (g *trainingCatalog) load(refs map[string]json.RawMessage, items map[string]int) error {
	var cards []struct {
		ID   string
		Base struct {
			Role   int
			Family string `json:"char_id"`
		}
		Skill []struct {
			Type   int
			Rank   int `json:"target_rank"`
			Effect []struct {
				Growth   float64 `json:"up_number"`
				Duration float64 `json:"duration_up"`
			}
		}
	}
	var levels struct{ Skill []map[string]any }
	if json.Unmarshal(refs["/reference/GetCard"], &cards) != nil || json.Unmarshal(refs["/reference/GetLevel"], &levels) != nil ||
		json.Unmarshal(refs["/reference/GetCardEnhancePrice"], &g.prices) != nil || len(g.prices.Level) != 5 || len(g.prices.Rank) != 4 {
		return errors.New("invalid training references")
	}
	g.hunters = make(map[string]skillRequirements)
	for _, c := range cards {
		h := skillRequirements{role: c.Base.Role, family: c.Base.Family}
		for _, r := range c.Skill {
			if r.Type < 1 || r.Type > 5 || r.Rank < 1 || r.Rank > 5 || h.unlock[r.Type-1] != 0 {
				return fmt.Errorf("invalid skill on %s", c.ID)
			}
			// The client constructs the training preview before it sends the
			// batch. An unchanged skill can leave its value list empty.
			changes := false
			for _, effect := range r.Effect {
				if effect.Growth != 0 || effect.Duration != 0 {
					changes = true
					break
				}
			}
			if !changes && !isTrainer(c.ID) {
				return fmt.Errorf("no training growth on %s skill %d, regenerate references", c.ID, r.Type)
			}
			h.unlock[r.Type-1] = r.Rank
		}
		g.hunters[c.ID] = h
	}
	g.skills = make(map[[2]int]skillFee)
	for _, row := range levels.Skill {
		key := [2]int{}
		fee := skillFee{materials: map[string]int{}}
		for name, field := range map[string]*int{"role": &key[0], "level": &key[1], "rank": &fee.rank, "gold": &fee.gold} {
			n, ok := row[name].(float64)
			if !ok || n < 1 || n > 100000 || float64(int(n)) != n {
				return errors.New("invalid skill price")
			}
			*field = int(n)
		}
		for i := 1; i <= 4; i++ {
			ref, ok := row[fmt.Sprintf("source_%d_ref_id", i)].(string)
			qty, q := row[fmt.Sprintf("source_%d_qty", i)].(float64)
			if !ok || !q || qty < 0 || qty > 100000 || float64(int(qty)) != qty {
				return errors.New("invalid skill material")
			}
			if qty == 0 {
				continue
			}
			if _, ok := items[ref]; !ok {
				return fmt.Errorf("unknown skill material %s", ref)
			}
			fee.materials[ref] += int(qty)
		}
		g.skills[key] = fee
	}
	if len(g.skills) != 200 {
		return errors.New("incomplete skill reference")
	}
	return nil
}

// Version 1 snapshots predating training implicitly have skill one at level one.
func (c Card) skillLevels() [5]int {
	levels := c.Skills
	levels[0] = max(1, levels[0])
	return levels
}

// A timed dispatch reserves hunter IDs and fixes the rewards at departure.
// Skills, gear and jewels can change without affecting settlement. Keep
// the guided dispatch and active combat locks until those activities end.
func (p *Player) loadoutLocked() bool {
	return p.Battle != nil || p.Club.Active != 0 || p.Search.Active != nil || p.Abyss.Active != nil ||
		(p.dispatchActive() && p.Dispatch.Count == 0)
}

func (p *Player) canImproveHunter() bool {
	return len(p.Stars) >= 7 && !p.loadoutLocked()
}

// Training that can consume or replace a hunter still requires an idle party.
func (p *Player) canTrain() bool {
	return p.canImproveHunter() && !p.dispatchActive()
}

func (p *Player) trainingTarget(f url.Values) *Card {
	if !p.canTrain() {
		return nil
	}
	return p.hunterTarget(f, "target_inst_id")
}

func (p *Player) hunterTarget(f url.Values, field string) *Card {
	id, valid := number(f, field)
	if !valid || slices.Contains(p.Trainers[:], id) {
		return nil
	}
	c := p.card(id)
	if c != nil && isTrainer(c.Ref) {
		return nil
	}
	return c
}

func (g trainingCatalog) skill(p *Player, path string, f url.Values) Reply {
	if !p.canImproveHunter() {
		return reject("skill upgrade locked")
	}
	c := p.hunterTarget(f, "target_inst_id")
	if c == nil {
		return reject("hunter unavailable")
	}
	levels := c.skillLevels()
	h := g.hunters[c.Ref]
	batch := path == "/gym/MultiSkillUp"
	counts := make([]int, 5)
	result := Object{}
	if batch {
		// The misspelling is in the request contract.
		raw := f.Get("mulit_skill_up_count")
		if len(raw) > 128 || json.Unmarshal([]byte(raw), &counts) != nil || len(counts) != 5 {
			return reject("invalid training counts")
		}
	} else {
		index, okIndex := number(f, "skill_idx")
		if !okIndex || index < 1 || index > 5 {
			return reject("unknown skill")
		}
		counts[index-1] = 1
		result["skill_idx"] = index
	}
	target := Object{"inst_id": c.ID}
	needed := map[string]int{}
	cost := 0
	for i, count := range counts {
		if count == 0 {
			continue
		}
		if count < 0 || count > 50 || h.unlock[i] < 1 || h.unlock[i] > c.Rank {
			return reject("skill locked")
		}
		before := levels[i]
		for range count {
			levels[i]++
			fee, available := g.skills[[2]int{h.role, levels[i]}]
			if !available || fee.rank > c.Rank {
				return reject("skill limit")
			}
			cost += fee.gold
			for ref, qty := range fee.materials {
				needed[ref] += qty
			}
		}
		target[fmt.Sprintf("skill_%d_level", i+1)] = pair(before, levels[i])
	}
	if cost <= 0 || cost > p.Gold {
		return reject("invalid training cost")
	}
	consumed, paid := p.spendMaterials(needed, batch)
	if !paid {
		return reject("missing training material")
	}
	c.Skills = levels
	result["user"] = Object{"gold": pair(p.Gold, p.Gold-cost)}
	result["target_inst"], result["consumed_inst_list"] = target, consumed
	p.Gold -= cost
	return ok(result)
}

// Call inside Store.apply with a private demand map. An unpaid bill aborts
// the entire transaction, including deductions from partially funded stacks.
func (p *Player) spendMaterials(needed map[string]int, batch bool) ([]Object, bool) {
	consumed := []Object{}
	for i := range p.Items {
		row := &p.Items[i]
		qty := min(row.Qty, needed[row.Ref])
		if row.Lock != 0 || qty == 0 {
			continue
		}
		row.Qty -= qty
		needed[row.Ref] -= qty
		use := Object{"inst_id": row.ID, "qty": qty}
		if batch {
			use = Object{"inst_id": row.ID, "remain": row.Qty}
		}
		consumed = append(consumed, use)
	}
	for _, qty := range needed {
		if qty != 0 {
			return nil, false
		}
	}
	p.Items = slices.DeleteFunc(p.Items, func(r Item) bool { return r.Qty == 0 })
	return consumed, true
}

// Keep the stricter selection for group training, release and transcendence.
// Only explicit gym selections clean up an idle Mirage entry.
func (p *Player) availablePartner(id int) bool {
	_, enrolled := p.Mirage.HP[id]
	return !enrolled && p.availableGymSource(id)
}

func (p *Player) availableGymSource(id int) bool {
	for _, j := range p.Mine.Owned {
		if j.Hunter == id {
			return false
		}
	}
	// Mirage tracks one hunter of each kind, even on the bench. Only
	// members of the actual formation are committed to this battle.
	if slices.Contains(p.Mirage.Deck, id) {
		return false
	}
	if p.tutorialRecruitLocked(id) {
		return false
	}
	c := p.card(id)
	if c == nil || id == 1 || id == p.Leader || c.Lock != 0 || c.Awake != 0 || c.Overcome != 0 || slices.Contains(p.Trainers[:], id) {
		return false
	}
	for _, deck := range p.formations() {
		if slices.Contains(deck[:], id) {
			return false
		}
	}
	return true
}

// Unawakened GetLevel rows run from zero to 2900 by 100 for each rank.
// Every source uses the price at its own rank. A promotion can be partial.
func (g trainingCatalog) train(p *Player, path string, f url.Values, stats hunterStats) Reply {
	target := p.trainingTarget(f)
	promote := path == "/gym/RankUp"
	var ids []int
	raw := f.Get("source_inst_list")
	if target == nil || f.Get("is_tuto") != "0" || len(raw) > 160 || json.Unmarshal([]byte(raw), &ids) != nil || len(ids) == 0 || len(ids) > 5 {
		return reject("invalid training request")
	}
	if promote {
		if target.XP != 2900 || target.Rank >= 5 || target.Promotions+len(ids) > target.Rank || stats[hunterRank{target.Ref, target.Rank + 1}] == nil {
			return reject("promotion unavailable")
		}
	} else if target.XP >= 2900 {
		return reject("level cap")
	}
	cost, gain := 0, 0
	remaining := len(p.Mirage.HP)
	seen := map[int]bool{target.ID: true}
	removed := []Object{}
	for _, id := range ids {
		if seen[id] || !p.availableGymSource(id) {
			return reject("unavailable partner")
		}
		seen[id] = true
		if _, enrolled := p.Mirage.HP[id]; enrolled {
			remaining--
		}
		src := p.card(id)
		if promote {
			// A hunter promoted from a lower starting rank qualifies at
			// its current stars, just like a naturally higher-rank hunter.
			if src.Rank != target.Rank {
				return reject("wrong partner rank")
			}
			cost += g.prices.Rank[src.Rank-1]
		} else {
			cost += g.prices.Level[src.Rank-1]
			gain += (src.XP/100 + 1) * 100
		}
		removed = append(removed, Object{"inst_id": id})
	}
	if cost <= 0 || p.Gold < cost {
		return reject("insufficient rupees")
	}
	// Keep the current Mirage run playable. Only detach consumed IDs
	// after validating the full selection, including the price.
	if p.Mirage.State != 0 && remaining == 0 {
		return reject("last Mirage hunter")
	}
	before := *target
	var spent any = removed
	changed := Object{"inst_id": target.ID}
	if promote {
		spent = ids
		target.Promotions += len(ids)
		if target.Promotions == target.Rank {
			target.Rank++
			target.XP, target.Promotions = 0, 0
			p.Book[target.Ref] = max(p.Book[target.Ref], target.Rank)
		}
		changed["rank"] = pair(before.Rank, target.Rank)
		changed["rank_up_cnt"] = pair(before.Promotions, target.Promotions)
	} else {
		target.XP = min(2900, before.XP+gain)
	}
	changed["exp"] = pair(before.XP, target.XP)
	p.consumeHunters(ids)
	p.Gold -= cost
	return ok(Object{"card": Object{"target_inst": changed, "removed_inst_list": spent}, "user": Object{"gold": pair(p.Gold+cost, p.Gold), "deck": p.deck()}})
}

// Call only after validating every source. Historical tutorial completion
// and collection records survive the removal of the original instance.
func (p *Player) consumeHunters(ids []int) {
	for _, id := range ids {
		delete(p.Mirage.HP, id)
		if id == p.Recruit {
			p.Recruit = 0
		}
	}
	p.Cards = slices.DeleteFunc(p.Cards, func(c Card) bool { return slices.Contains(ids, c.ID) })
}

// CSRPopUpGroupRankUpStar sends counts and a quote, never the identities.
// Each group keeps one hunter and spends two for levels plus rank for promotion.
func (g trainingCatalog) groupTraining(p *Player, f url.Values, stats hunterStats) Reply {
	rank, a := number(f, "src_rank")
	sources, b := number(f, "src_cnt")
	next, c := number(f, "target_rank")
	count, d := number(f, "target_cnt")
	price, e := number(f, "price")
	if !a || !b || !c || !d || !e || !p.canTrain() || rank < 1 || rank > 2 || next != rank+1 ||
		count < 1 || count > len(p.Cards)/(rank+3) || sources != (rank+3)*count {
		return reject("invalid advancement group")
	}
	unit := 2*g.prices.Level[rank-1] + rank*g.prices.Rank[rank-1]
	if unit <= 0 || price != unit*count || price > p.Gold {
		return reject("invalid advancement price")
	}
	eligible := []int{}
	for _, hunter := range p.Cards {
		if hunter.Rank == rank && hunter.Promotions == 0 && !isTrainer(hunter.Ref) && p.availablePartner(hunter.ID) &&
			stats[hunterRank{hunter.Ref, rank}] != nil && stats[hunterRank{hunter.Ref, next}] != nil {
			eligible = append(eligible, hunter.ID)
		}
	}
	if len(eligible) < sources {
		return reject("not enough available hunters")
	}
	// Reproducible random selection without replacement for this guest roster.
	slices.Sort(eligible)
	rng := rand.New(rand.NewPCG(uint64(p.PVID), uint64(eligible[0])<<32|uint64(len(eligible))))
	rng.Shuffle(len(eligible), func(i, j int) { eligible[i], eligible[j] = eligible[j], eligible[i] })
	changed := make([]Object, 0, count)
	for _, id := range eligible[:count] {
		h := p.card(id)
		changed = append(changed, Object{"inst_id": id, "rank": pair(rank, next), "exp": pair(h.XP, 0), "rank_up_cnt": pair(0, 0)})
		h.Rank, h.XP = next, 0
		p.Book[h.Ref] = max(next, p.Book[h.Ref])
	}
	removed := eligible[count:sources]
	p.consumeHunters(removed)
	p.Gold -= price
	return ok(Object{"user": Object{"gold": pair(p.Gold+price, p.Gold)}, "card": Object{"target_list": changed, "removed_inst_id_list": removed}})
}
