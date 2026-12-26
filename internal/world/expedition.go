// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"slices"
)

const (
	areaCount     = 50
	stageCount    = 10 * areaCount
	tutorialLinks = 4
	cruiseLinks   = stageCount + tutorialLinks
)

func stageID(n int) string { return fmt.Sprintf("n_%02d_%02d", 1+(n-1)/10, 1+(n-1)%10) }

func guidedID(slot int) string { return fmt.Sprintf("t_00_%02d", slot) }

// A guided battle cannot earn another set of stars or a second first-clear drop.
func cruiseStage(id string) string {
	for slot := 1; slot <= tutorialLinks; slot++ {
		if id == guidedID(slot) {
			return stageID(slot)
		}
	}
	return id
}

// Save slots are zero-based. Only the wire ID changes. Z000 is the
// client's hidden tutorial map, and Z001 starts the visible list.
func areaID(index int) string { return fmt.Sprintf("Z%03d", index+1) }

type mapLink struct {
	Area   string `json:"area_id"`
	ID     string `json:"stage_id"`
	Serial int
}
type mapCatalog struct {
	Area []struct {
		ID         string
		Type       int
		Serial     int
		Title      string
		Background string `json:"resource_id"`
		Stage      []mapLink
	}
	Stage []mapLink
}

// Validate the same serials the native client uses to choose PA_MAP0
// through PA_MAP50. Keep the reverse lookup by stage ID unambiguous.
func (s *Server) loadMaps() error {
	var world mapCatalog
	if err := json.Unmarshal(s.refs["/reference/GetArea"], &world); err != nil {
		return err
	}
	if len(world.Area) != 1+areaCount+abyssCount || len(world.Stage) != cruiseLinks+abyssCount*abyssStages {
		return fmt.Errorf("invalid map or stage link count")
	}
	for serial, area := range world.Area[:areaCount+1] {
		id := fmt.Sprintf("Z%03d", serial)
		first, count := (serial-1)*10, 10
		if serial == 0 {
			first, count = stageCount, tutorialLinks
		}
		links := world.Stage[first : first+count]
		if area.Type != 1 || area.ID != id || area.Serial != serial || area.Title == "" || area.Background == "" || !slices.Equal(area.Stage, links) {
			return fmt.Errorf("invalid cruise map %s", id)
		}
		for slot, link := range links {
			want := stageID(first + slot + 1)
			if serial == 0 {
				want = guidedID(slot + 1)
				if len(s.stages) <= first+slot || s.stages[first+slot].ID != want {
					return fmt.Errorf("missing tutorial reference %s", want)
				}
			}
			if link.Area != id || link.Serial != slot+1 || link.ID != want || len(s.waves[link.ID]) == 0 {
				return fmt.Errorf("invalid cruise link %s/%d", id, slot+1)
			}
		}
		if serial == 0 {
			continue
		}
		for tier := range 3 {
			chest := s.rewards.Chests[(serial-1)*3+tier]
			var items []chestItem
			if chest.Area != id || chest.Count != 10*(tier+1) || chest.Gold < 0 || chest.Free < 0 ||
				json.Unmarshal([]byte(chest.Items), &items) != nil || items == nil || (chest.Gold == 0 && chest.Free == 0 && len(items) == 0) {
				return fmt.Errorf("invalid cruise chest %s/%d", id, tier+1)
			}
			for _, item := range items {
				if _, ok := s.itemPrices[item.ID]; !ok || item.Qty <= 0 || item.ID == "FMD1" || item.ID == "RP1" {
					return fmt.Errorf("invalid cruise reward %s/%d", id, tier+1)
				}
			}
		}
	}
	return s.loadAbysses(world)
}
