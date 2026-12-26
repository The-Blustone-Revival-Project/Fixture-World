// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"slices"
)

const (
	cavern            = "Z900" // first map, also the original single-map save
	abyssCount        = 5
	abyssStages       = 8
	abyssTries        = 3
	abyssResetCost    = 500
	abyssItemQuantity = 2 // provisional units per distinct material on victory
)

var abyssIDs = [abyssCount]string{cavern, "Z901", "Z902", "Z903", "Z904"}

func abyssStageID(area, slot int) string {
	return fmt.Sprintf("a_%02d_%02d", area+1, slot+1)
}

type abyssMap struct {
	days   [7]bool
	stages [abyssStages]Stage
}

// Resolve the same tables we publish to the client. In particular, the
// selector's three icons, the stage's item list and the payout must agree.
func (s *Server) loadAbysses() error {
	// Type and zero-based serial select the layout in build 28010.
	// An event serial outside the panel set can close the client.
	var world struct {
		Area []struct {
			ID         string
			Type       int
			Serial     int
			Background string `json:"resource_id"`
		}
		Stage []struct {
			Area   string `json:"area_id"`
			ID     string `json:"stage_id"`
			Serial int
		}
	}
	if err := json.Unmarshal(s.refs["/reference/GetArea"], &world); err != nil {
		return err
	}
	if len(world.Area) != 1+areaCount+abyssCount || len(world.Stage) != stageCount+abyssCount*abyssStages {
		return fmt.Errorf("invalid Abyss area or stage link count")
	}
	var catalog struct {
		List []struct {
			ID     string
			Area   string `json:"area_id"`
			Panel  string `json:"res_id"`
			Days   string `json:"valid_day"`
			Tries  int    `json:"try_cnt"`
			Resets int    `json:"reset_cnt"`
			First  string `json:"reward_id_1"`
			Second string `json:"reward_id_2"`
			Third  string `json:"reward_id_3"`
		}
		Prices []struct {
			ID    string
			Count int `json:"cnt"`
			Kind  int `json:"price_type"`
			Price int
		} `json:"reset_price"`
	}
	if err := json.Unmarshal(s.refs["/reference/GetAbyss"], &catalog); err != nil {
		return err
	}
	if len(catalog.List) != abyssCount || len(catalog.Prices) != abyssCount {
		return fmt.Errorf("expected %d Abyss maps and reset prices", abyssCount)
	}
	for i, id := range abyssIDs {
		area := world.Area[1+areaCount+i] // serial-zero map origin and ordinary expedition maps
		if area.ID != id || area.Type != 3 || area.Serial != i || area.Background != fmt.Sprintf("ST90%dBG", i) {
			return fmt.Errorf("invalid Abyss layout for %s", id)
		}
		row, price := catalog.List[i], catalog.Prices[i]
		if row.ID != id || row.Area != id || row.Panel == "" || row.Tries != abyssTries || row.Resets != 1 ||
			price.ID != id || price.Kind != 2 || price.Count != 1 || price.Price != abyssResetCost {
			return fmt.Errorf("inconsistent Abyss terms for %s", id)
		}
		var days []int
		var m abyssMap
		if json.Unmarshal([]byte(row.Days), &days) != nil || len(days) == 0 {
			return fmt.Errorf("missing weekdays for %s", id)
		}
		for _, day := range days {
			if day < 0 || day >= len(m.days) || m.days[day] {
				return fmt.Errorf("bad weekday for %s", id)
			}
			m.days[day] = true
		}
		var items []string
		rupees := false
		for _, ref := range []string{row.First, row.Second, row.Third} {
			if _, ok := s.itemPrices[ref]; !ok {
				return fmt.Errorf("unknown Abyss reward %q for %s", ref, id)
			}
			if ref == "RP1" {
				rupees = true
			} else if !slices.Contains(items, ref) {
				items = append(items, ref)
			}
		}
		for slot := range m.stages {
			key := abyssStageID(i, slot)
			link := world.Stage[stageCount+i*abyssStages+slot]
			if link.ID != key || link.Area != id || link.Serial != slot+1 {
				return fmt.Errorf("invalid Abyss link for %s", key)
			}
			pos := slices.IndexFunc(s.stages, func(st Stage) bool { return st.ID == key })
			if pos < stageCount || len(s.waves[key]) == 0 {
				return fmt.Errorf("missing Abyss stage or wave %s", key)
			}
			stage := s.stages[pos]
			if stage.Cost <= 0 || stage.Gold < 0 || (stage.Gold > 0) != rupees || !slices.Equal(stage.Items, items) {
				return fmt.Errorf("inconsistent Abyss stage rewards for %s", key)
			}
			m.stages[slot] = stage
		}
		for tier := range 3 {
			chest := s.rewards.Chests[(areaCount+i)*3+tier]
			if chest.Area != id || chest.Count != 3*(tier+1) || chest.Gold < 0 || chest.Free < 0 {
				return fmt.Errorf("invalid Abyss chest for %s", id)
			}
		}
		s.abysses[i] = m
	}
	return nil
}

func (m *abyssMap) slot(id string) int {
	return slices.IndexFunc(m.stages[:], func(st Stage) bool { return st.ID == id })
}
