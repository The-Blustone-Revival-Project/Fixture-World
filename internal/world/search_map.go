// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
)

// Village to summit in the recorded Searching Hunter map. These are base
// card IDs. Only the display serial changes, never a saved search ref_id.
var searchRoute = [...]string{
	"017", "002", "003", // Lapis, Mowgli, Nene
	"020", "030", "001", // Sienna, Acerola, Lantern
	"018", "013", "023", // Robin, Denali, Hermes
	"019", "021", "050", // Balian, Rebecca, Therapy
	"007", "015", "029", // Metis, Levi, Kain
	"006", "024", "033", // Sylvester, Riko, Patrone
	"011", "032", "035", // Hecate, Scar, Joy
	"014", "005", "012", // Locke, Gerard, Karl Steiner
	"016", "025", "031", // Bruce Bang, Teddy Bomber, Diana
	"008", "027", "028", // Akasha, Athena, Octavia
}

// The exporter supplies a wider catalog for recruitment and trace exchange.
// Project just the ordinary map once at startup. Leave event_ref untouched.
func (s *Server) loadSearchMap() error {
	var catalog struct {
		Ref    []Object        `json:"ref"`
		Events json.RawMessage `json:"event_ref"`
	}
	if err := json.Unmarshal(s.village.Explore, &catalog); err != nil {
		return err
	}
	byCard := make(map[string]Object, len(catalog.Ref))
	for _, row := range catalog.Ref {
		card, _ := row["target_card_id"].(string)
		if card == "" || byCard[card] != nil {
			return fmt.Errorf("missing or duplicate Search card %q", card)
		}
		byCard[card] = row
	}
	s.searchTargets = make(map[string]bool, len(searchRoute))
	catalog.Ref = make([]Object, 0, len(searchRoute))
	for i, card := range searchRoute {
		row := byCard[card]
		id, _ := row["id"].(string)
		offer, ok := s.searches[id]
		if !ok || id == "" || s.searchTargets[id] || offer.CardID != card || (i == 0 && id != guideSearch) {
			return fmt.Errorf("missing or duplicate Search reference for card %q", card)
		}
		if row["target_stage_id"] != offer.Stage || row["cost"] != float64(offer.Cost) || row["max_play_cnt"] != float64(offer.Limit) {
			return fmt.Errorf("invalid Search target %q at position %d", card, i+1)
		}
		s.searchTargets[id] = true
		row["serial"] = i + 1
		catalog.Ref = append(catalog.Ref, row)
	}
	var err error
	s.village.Explore, err = json.Marshal(catalog)
	return err
}

// An older save can have a paid run on a node the client can no longer
// select. Allow a running client to finish normally. At the next login,
// return the capsules for an unfinished run and release its helper.
func (s *Server) reconcileSearch(p *Player, now int64, login bool) {
	x := &p.Search
	if run := x.Active; login && run != nil && !s.searchTargets[run.Play.Ref] && !run.Guided {
		p.grantStack("AIRSHIP_TICKET", run.Terms.Cost)
		if run.Helper == lantern {
			x.HelperUsed = false
		} else if id, err := strconv.ParseUint(run.Helper, 10, 32); err == nil {
			x.FriendsUsed = slices.DeleteFunc(x.FriendsUsed, func(used uint32) bool { return used == uint32(id) })
		}
		x.Active = nil
	}
	if x.Active == nil && !s.searchTargets[x.Target] {
		x.Target = ""
	}
	if !s.searchTargets[x.Retry] {
		x.Retry = ""
	}
	// A host bonus can only be claimed once per day. Keep the receipt
	// after delivering the trace so a second clear cannot create another.
	if prize := x.Prize; prize != nil && !prize.Claimed && !s.searchTargets[prize.Ref] && x.Day == now/daySeconds {
		if offer, ok := s.searches[prize.Ref]; ok {
			p.grantStack(offer.TraceID, 1)
			prize.Claimed = true
		}
	}
}
