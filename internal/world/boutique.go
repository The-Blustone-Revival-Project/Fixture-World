// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
)

// These are fixture reference IDs for three Tyltyl variants. Type 1 is
// CSRCellSkinSel's Manda button. Only earned local currency can be spent.
const outfitCard = "004"

var outfitPrices = map[string]int{"S1_local_outfit_c004a": 1, "S1_local_outfit_c004b": 2, "S1_local_outfit_c004c": 3}

type Skin struct {
	ID       int    `json:"inst_id"`
	Ref      string `json:"ref_id"`
	Seen     int    `json:"is_seen"`
	Equipped int    `json:"is_equiped"`
}

func priceOutfits(data []byte) ([]byte, error) {
	var catalog struct {
		Skin  []Object        `json:"skin"`
		Bonus json.RawMessage `json:"bonus"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, row := range catalog.Skin {
		ref, _ := row["ref_id"].(string)
		// GetAction selects a direct sale only for reference IDs starting with S1.
		ref = "S1_" + ref
		row["ref_id"] = ref
		if found[ref] || outfitPrices[ref] <= 0 || row["target_card"] != outfitCard {
			return nil, errors.New("unexpected outfit")
		}
		found[ref] = true
		row["price"] = []Object{{"type": 1, "value": outfitPrices[ref], "begin_utc": 1, "end_utc": 2147483647}}
	}
	if len(found) != len(outfitPrices) {
		return nil, errors.New("incomplete outfit catalog")
	}
	return json.Marshal(catalog)
}

func (p *Player) validSkins(ids map[int]bool) bool {
	refs := map[string]bool{}
	worn := 0
	for _, s := range p.Skins {
		if ids[s.ID] || s.ID < 1 || s.ID >= p.NextID || refs[s.Ref] || outfitPrices[s.Ref] == 0 || s.Seen < 0 || s.Seen > 1 || s.Equipped < 0 || s.Equipped > 1 {
			return false
		}
		refs[s.Ref] = true
		ids[s.ID] = true
		worn += s.Equipped
	}
	return worn <= 1 && (len(p.Skins) == 0 || p.Book[outfitCard] != 0)
}

func (p *Player) cardView(c *Card) Object {
	row := c.wire()
	// Overlay the temporary lock on reads. Card.Lock belongs to the player.
	if p.tutorialRecruitLocked(c.ID) {
		row["lock"] = 1
	}
	if p.Mirage.State != 0 {
		hp, ok := p.Mirage.HP[c.ID]
		if !ok {
			hp = -1
		}
		row["mirage_remain_hp"] = hp
	}
	if c.Ref == outfitCard && len(p.Skins) > 0 {
		ref := "Default_" + c.Ref
		for _, s := range p.Skins {
			if s.Equipped == 1 {
				ref = s.Ref
			}
		}
		row["skin_ref_id"], row["skin_id"], row["skin_total_count"] = ref, ref, len(p.Skins)
	}
	return row
}

func (p *Player) boutique(path string, f url.Values) Reply {
	if path == "/lobby/GetSkinInst" {
		return ok(Object{"skin": append([]Skin{}, p.Skins...)})
	}
	if !p.done(34, 0) || !slices.ContainsFunc(p.Cards, func(c Card) bool { return c.Ref == outfitCard }) {
		return reject("boutique unavailable")
	}
	id, valid := number(f, "inst_id")
	switch path {
	case "/skin/Buy":
		ref := f.Get("ref_id")
		cost := outfitPrices[ref]
		price, valid := number(f, "value")
		if !valid || cost <= 0 || price != cost || f.Get("type") != "1" || p.Free < cost || slices.ContainsFunc(p.Skins, func(s Skin) bool { return s.Ref == ref }) {
			return reject("outfit unavailable")
		}
		s := Skin{ID: p.NextID, Ref: ref}
		p.NextID++
		p.Skins = append(p.Skins, s)
		before := p.Free
		p.Free -= cost
		return ok(Object{"inst_id": s.ID, "ref_id": s.Ref, "skin": s,
			"user": Object{"iap": p.manda(before)}})
	case "/skin/Seen":
		for i := range p.Skins {
			if valid && p.Skins[i].ID == id {
				p.Skins[i].Seen = 1
				return ok(Object{"inst_id": id, "skin": p.Skins[i]})
			}
		}
	case "/skin/PutOn":
		if f.Get("target_card_ref") != outfitCard {
			return reject("wrong hunter")
		}
		if f.Get("inst_id") == "-1" {
			id = -1
		} else if !valid || !slices.ContainsFunc(p.Skins, func(s Skin) bool { return s.ID == id }) {
			return reject("unknown outfit")
		}
		ref := "Default_" + outfitCard
		for i, s := range p.Skins {
			p.Skins[i].Equipped = 0
			if s.ID == id {
				p.Skins[i].Equipped = 1
				ref = s.Ref
			}
		}
		return ok(Object{"inst_id": id, "target_card_ref": outfitCard, "ref_id": ref})
	}
	return reject("unknown outfit")
}
