// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
)

// This story is local to the character collection. It has no stage or
// scenario reward. The player opens the dialogue ID itself as an asset key.
const (
	fateID       = "F046"
	fateDialog   = fateResource
	fateResource = "CM00845" // DIAL-EN entry 456, resource 0x8d17dd0fd
	fateTitle    = "A Meeting in Midgard"
	fateRank     = 1
)

var fateHunters = []string{"004", "009", "046"}

func fateActive(ref string, book map[string]int) bool {
	if !slices.Contains(fateHunters, ref) {
		return false
	}
	for _, id := range fateHunters {
		if book[id] < fateRank {
			return false
		}
	}
	return true
}

func (s *Server) linkStories(root string) error {
	const path = "/reference/GetCard"
	var cards []map[string]json.RawMessage
	if err := json.Unmarshal(s.refs[path], &cards); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(root, "Personal.json"))
	if err != nil {
		return err
	}
	var keys []string
	if json.Unmarshal(raw, &keys) != nil || len(keys) == 0 {
		return errors.New("invalid personal dialogue catalog")
	}
	personal := map[string]bool{}
	for _, k := range keys {
		if personal[k] {
			return errors.New("duplicate personal story")
		}
		personal[k] = true
	}
	rows := []Object{}
	for i, a := range archive {
		rows = append(rows, Object{"id": a.ID, "serial": i + 1, "type": 8, "type_param": 0, "title": a.Title, "desc": "Midgard", "playtime": 1, "res_prefix": a.Dialog, "movie_res": "", "thumb_res": a.Portrait})
	}
	rows = append(rows, Object{"id": fateDialog, "serial": len(rows) + 1, "type": 1, "type_param": 0, "title": fateTitle, "desc": "Midgard", "playtime": 1, "res_prefix": fateResource, "movie_res": "", "thumb_res": "C046"})
	seen := map[string]bool{}
	for _, row := range cards {
		var id string
		if json.Unmarshal(row["id"], &id) != nil {
			return errors.New("invalid card ID")
		}
		if s.birth[id] == 0 {
			continue
		}
		if seen[id] || string(row["dialog"]) != "[]" {
			return errors.New("ambiguous hunter dialogue")
		}
		links := []Object{}
		if slices.Contains(fateHunters, id) {
			links = append(links, Object{"dialog_id": fateDialog, "chain_id": fateID, "target_rank": fateRank})
		}
		var base struct {
			Name   string
			Prefix string `json:"res_prefix"`
		}
		if json.Unmarshal(row["base"], &base) != nil {
			return errors.New("invalid personal story owner")
		}
		for _, rank := range []int{1, 3, 5} {
			key := "DI" + id + "0" + strconv.Itoa(rank)
			if !personal[key] {
				continue
			}
			links = append(links, Object{"dialog_id": key, "chain_id": "", "target_rank": rank})
			rows = append(rows, Object{"id": key, "serial": len(rows) + 1, "type": 2, "type_param": rank, "title": base.Name + " · Part " + strconv.Itoa(1+rank/2),
				"desc": "Personal story", "playtime": 1, "res_prefix": key, "movie_res": "", "thumb_res": base.Prefix})
		}
		row["dialog"], err = json.Marshal(links)
		if err != nil {
			return err
		}
		seen[id] = true
	}
	for _, id := range fateHunters {
		if !seen[id] {
			return errors.New("missing Fate hunter")
		}
	}
	s.refs["/reference/GetDialog"], err = json.Marshal(rows)
	if err != nil {
		return err
	}
	s.refs[path], err = json.Marshal(cards)
	if err != nil {
		return err
	}
	s.refs["/reference/GetCardChain"], err = json.Marshal([]Object{{
		"id": fateID, "target_rank": fateRank, "title": fateTitle, "desc": "Harley, Tyltyl and the Captain",
		"related_list": fateHunters, "effect": `{"atk":0,"def":0,"hp":1}`,
	}})
	return err
}

// Type 8 joins each collection entry to a stage-gated scenario by ID.
// The replay keys come from SetHouseNPC, separate from synthetic wire IDs.
var archive = []struct {
	ID, Dialog, Title, Portrait string
	Stage                       int
}{
	{"village_supply", "NPC0062", "Supply Depot", "N007", 8},
	{"village_mail", "NPC0072", "Post Office", "N008", 8},
}

const storyGold = 100

func (p *Player) story(path string, f url.Values) Reply {
	rows := []Object{}
	rewards := []Object{}
	for i, s := range archive {
		switch path {
		case "/reference/GetScenario":
			rows = append(rows, Object{"serial": i, "id": s.ID, "dialog_id": s.ID, "stage_id": stageID(s.Stage), "res_id": s.Dialog})
		case "/scenario/GetList":
			if p.Stars[stageID(s.Stage)] == 0 {
				continue
			}
			read := 0
			if slices.Contains(p.Stories, s.ID) {
				read = 1
			}
			rows = append(rows, Object{"story_id": s.ID, "is_read": read})
		case "/scenario/Read":
			if f.Get("scenario_id") == s.ID && p.Stars[stageID(s.Stage)] > 0 {
				if !slices.Contains(p.Stories, s.ID) {
					p.Stories = append(p.Stories, s.ID)
				}
				return ok(s.ID)
			}
		}
	}
	switch path {
	case "/reference/GetScenario":
		rewards = append(rewards, Object{"target_cnt": len(archive), "gold": storyGold, "item_list": "[]", "card_list": "[]"})
	case "/scenario/GetList":
		if p.StoryReward {
			rewards = append(rewards, Object{"target_cnt": len(archive)})
		}
	case "/scenario/ReqReward":
		target, valid := number(f, "target_cnt")
		if !valid || target != len(archive) || len(p.Stories) != target || p.StoryReward {
			return reject("story reward unavailable")
		}
		p.StoryReward = true
		user := p.rewardUser(storyGold, 0, 0)
		return ok(Object{"target_cnt": target, "card": []Object{}, "item": []Object{}, "gold": user["gold"], "user": user})
	default:
		return reject("story unavailable")
	}
	return ok(Object{"scenario": rows, "reward": rewards})
}
