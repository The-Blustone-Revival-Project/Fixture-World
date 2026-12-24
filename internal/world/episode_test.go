// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
)

func TestEpisodeRewards(t *testing.T) {
	db := filepath.Join(t.TempDir(), "chapter.db")
	s := server(t, db)
	read := func(id string, code int) { call(t, s, "/episode/Read", 14, code, "id", id) }
	claim := func(id string, code int) Object { return call(t, s, "/episode/Reward", 14, code, "id", id).(Object) }
	read("E01_S01", 2001)
	opening(t, s, 14)
	for i := 1; i <= 13; i++ {
		winStage(t, s, 14, i)
	}
	read("E01_S02", 2001)
	claim("unknown", 2001)
	if len(s.episodes.IDs) != 147 || len(s.episodes.Chapters) != 18 {
		t.Fatal("S01 catalog")
	}
	for _, chapter := range s.episodes.Chapters {
		for _, id := range chapter.Stories {
			read("r_"+id, 1)
		}
		claim(chapter.ID, 2001)
		for _, id := range chapter.Stories {
			read(id, 1)
		}
		out := claim(chapter.ID, 1)
		switch chapter.ID {
		case "E02", "E18":
			key, qty := "gold", 100000
			if chapter.ID == "E02" {
				key, qty = "free_iap", 30
			}
			pair := out["user"].(Object)[key].(Object)
			if pair["cur"].(float64)-pair["prev"].(float64) != float64(qty) || len(out["item"].([]any)) != 0 {
				t.Fatal(out)
			}
		default:
			rows := out["item"].([]any)
			if len(rows) != len(chapter.Items) {
				t.Fatal(out)
			}
			for j, want := range chapter.Items {
				row := rows[j].(Object)
				if row["ref_id"] != want.Ref || row["added"] != float64(want.Qty) || row["inst_id"] == nil {
					t.Fatal(row)
				}
			}
		}
		claim(chapter.ID, 2001)
	}
	s.Store.Close()
	s = server(t, db)
	claim("E01", 2001)
	for id, want := range map[int]int{14: 18, 15: 0} {
		log := call(t, s, "/episode/GetLog", id, 1).(Object)
		if len(log["reward_log"].([]any)) != want {
			t.Fatal("reward history")
		}
	}
}
