// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
)

type trainingEffects struct {
	partial            [6]int
	ordinary, awakened [4]map[string]float32
}

type trainingBill struct {
	Gold  int
	Items []struct {
		Ref string `json:"ref_id"`
		Qty int
	} `json:"item_list"`
}

type advancementRecipe struct {
	trainingBill
	Sources int `json:"card_cnt"`
	MinRank int `json:"card_required_rank"`
}

type advancedTraining struct {
	effects      trainingEffects
	ordinary     map[[2]int]advancementRecipe
	awake, extra map[hunterRank]advancementRecipe // keyed by base hunter and requested tier
}

func (b trainingBill) valid(items map[string]int) bool {
	if b.Gold < 1 || b.Gold > 10000000 || len(b.Items) == 0 || len(b.Items) > 16 {
		return false
	}
	for _, i := range b.Items {
		if _, ok := items[i.Ref]; !ok || i.Qty < 1 || i.Qty > 100000 {
			return false
		}
	}
	return true
}

func loadEffects(rows []map[string]float32, dst *[4]map[string]float32) bool {
	if len(rows) != 3 {
		return false
	}
	for _, r := range rows {
		n := int(r["cnt"])
		if n < 1 || n > 3 || float32(n) != r["cnt"] || dst[n] != nil {
			return false
		}
		dst[n] = map[string]float32{}
		for _, k := range []string{"hp", "atk", "def"} {
			pct, ok := r[k+"_percent"]
			if !ok || pct < 0 || pct > 100 {
				return false
			}
			dst[n][k] = pct
		}
	}
	return true
}

func (g *advancedTraining) load(s *Server) error {
	var ordinary struct {
		Effect []map[string]float32
		Src    []struct {
			advancementRecipe
			Rank int `json:"target_base_rank"`
			Tier int `json:"overcome_cnt"`
		}
	}
	var awake struct {
		Overcome []map[string]float32
		Base     []struct {
			Ref   string `json:"card_ref_id"`
			Step  int    `json:"awk_step"`
			Rank  int
			Price trainingBill `json:"src_list"`
		}
		Extra []struct {
			trainingBill
			Ref     string `json:"card_ref_id"`
			Cnt     int
			Sources int `json:"src_card_cnt"`
		} `json:"overcome_src_list"`
	}
	var ranks []struct {
		Rank  int
		Bonus int `json:"stat_bonus"`
	}
	invalid := errors.New("invalid advanced training reference")
	if json.Unmarshal(s.refs["/reference/GetCardOvercome"], &ordinary) != nil ||
		json.Unmarshal(s.refs["/reference/GetCardAwaken"], &awake) != nil ||
		json.Unmarshal(s.refs["/reference/GetCardRankUp"], &ranks) != nil ||
		len(ranks) != 5 || !loadEffects(ordinary.Effect, &g.effects.ordinary) || !loadEffects(awake.Overcome, &g.effects.awakened) {
		return invalid
	}
	for _, r := range ranks {
		if r.Rank < 1 || r.Rank > 5 || r.Bonus < 1 || r.Bonus > 100 || g.effects.partial[r.Rank] != 0 {
			return invalid
		}
		g.effects.partial[r.Rank] = r.Bonus
	}
	g.ordinary = map[[2]int]advancementRecipe{}
	for _, r := range ordinary.Src {
		key := [2]int{r.Rank, r.Tier}
		if r.Rank < 1 || r.Rank > 4 || r.Tier < 1 || r.Tier > 3 || g.ordinary[key].Gold != 0 ||
			!r.valid(s.itemPrices) || r.MinRank < 1 || r.MinRank > 5 || r.Sources < 1 || r.Sources > 5 {
			return invalid
		}
		g.ordinary[key] = r.advancementRecipe
	}
	g.awake = map[hunterRank]advancementRecipe{}
	g.extra = map[hunterRank]advancementRecipe{}
	for _, r := range awake.Base {
		key := hunterRank{r.Ref, r.Step}
		h := s.strength[hunterRank{r.Ref, 5}]
		if h == nil || r.Rank != 5 || r.Step < 1 || r.Step > 3 || h.awake[r.Step] == nil || g.awake[key].Gold != 0 || !r.Price.valid(s.itemPrices) {
			return invalid
		}
		g.awake[key] = advancementRecipe{trainingBill: r.Price}
	}
	for _, r := range awake.Extra {
		key := hunterRank{r.Ref, r.Cnt}
		if g.awake[key].Gold == 0 || g.extra[key].Gold != 0 || !r.valid(s.itemPrices) || r.Sources < 0 || r.Sources > 5 {
			return invalid
		}
		g.extra[key] = advancementRecipe{trainingBill: r.trainingBill, Sources: r.Sources, MinRank: 1}
	}
	if len(g.ordinary) != 12 || len(g.awake) == 0 || len(g.extra) != len(g.awake) {
		return invalid
	}
	for k := range g.awake {
		for tier := 1; tier <= 3; tier++ {
			if g.awake[hunterRank{k.Ref, tier}].Gold == 0 {
				return invalid
			}
		}
	}
	for _, h := range s.strength {
		h.effects = &g.effects
	}
	return nil
}

func (s *Server) advancedTraining(p *Player, path string, f url.Values) Reply {
	c := p.trainingTarget(f)
	if c == nil || s.strength[hunterRank{c.Ref, c.Rank}] == nil {
		return reject("hunter unavailable")
	}
	g := &s.training.advanced
	var recipe advancementRecipe
	var tier *int
	switch path {
	case "/gym/Overcome":
		tier = &c.Overcome
		recipe = g.ordinary[[2]int{s.birth[c.Ref], *tier + 1}]
	case "/gym/Awaken":
		step, ok := number(f, "target_step")
		if !ok || step != c.Awake+1 || c.Rank != 5 || c.XP != 2900 || f.Has("src_inst_id_list") {
			return reject("awakening unavailable")
		}
		tier = &c.Awake
		recipe = g.awake[hunterRank{c.Ref, step}]
	case "/gym/AwakenOvercome":
		cnt, ok := number(f, "target_cnt")
		if !ok || cnt != c.AwakeOvercome+1 || c.Awake == 0 || c.Overcome != 3 {
			return reject("awakened training unavailable")
		}
		tier = &c.AwakeOvercome
		recipe = g.extra[hunterRank{c.Ref, cnt}]
	default:
		return reject("unknown training")
	}
	if recipe.Gold <= 0 || recipe.Gold > p.Gold {
		return reject("training price unavailable")
	}
	partners := []int{}
	if path != "/gym/Awaken" {
		raw := f.Get("src_inst_id_list")
		if len(raw) > 160 || json.Unmarshal([]byte(raw), &partners) != nil || len(partners) != recipe.Sources {
			return reject("invalid partner count")
		}
		family := s.training.hunters[c.Ref].family
		for i, id := range partners {
			if id == c.ID || slices.Contains(partners[:i], id) || !p.availablePartner(id) {
				return reject("partner unavailable")
			}
			h := p.card(id)
			// Special transcendence trainers are distinct from level and rank trainers.
			special := path == "/gym/Overcome" && s.birth[c.Ref] >= 2 && h.Rank == s.birth[c.Ref] && h.Ref == strconv.Itoa(910+s.birth[c.Ref])
			if !special && (family == "" || s.training.hunters[h.Ref].family != family || h.Rank < recipe.MinRank || s.strength[hunterRank{h.Ref, h.Rank}] == nil) {
				return reject("wrong partner family or rank")
			}
		}
	}
	needed := map[string]int{}
	for _, item := range recipe.Items {
		needed[item.Ref] += item.Qty
	}
	spent, paid := p.spendMaterials(needed, false)
	if !paid {
		return reject("missing training materials")
	}
	(*tier)++
	p.Gold -= recipe.Gold
	out := Object{"achievement": []Object{}, "removed_item": spent, "user": Object{"deck": p.deck(), "gold": pair(p.Gold+recipe.Gold, p.Gold)}}
	switch path {
	case "/gym/Overcome":
		out["target"] = Object{"inst_id": c.ID, "overcome_cnt": c.Overcome}
		out["removed_card"] = partners
	case "/gym/Awaken":
		out["card"] = Object{"awaken": Object{"inst_id": c.ID, "step": c.Awake, "exp": c.XP}}
	}
	p.Cards = slices.DeleteFunc(p.Cards, func(card Card) bool { return slices.Contains(partners, card.ID) })
	return ok(out)
}
