// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"testing"
)

func TestDecorationJoin(t *testing.T) {
	s := server(t, ":memory:")
	catalog := call(t, s, "/reference/GetExtra", 17, 1).(Object)["game_deco_ref"].([]any)
	owned := call(t, s, "/lobby/Enter", 17, 1).(Object)["game_deco_inst"].([]any)
	if len(owned) != 2 || len(catalog) != 2 {
		t.Fatal("default options")
	}
	for n, row := range catalog {
		r := row.(Object)
		for _, k := range []string{"ref_id", "type", "name_str", "rank"} {
			if r[k] != owned[n].(Object)[k] || r[k] == nil {
				t.Fatal("unmatched decoration", k)
			}
		}
		if r["name_str"] != []string{"BASE", "LUPA"}[n] || r["name_str"] == r["ref_id"] {
			t.Fatal("incorrect resource stem")
		}
		for _, k := range []string{"display_name", "desc"} {
			var m map[string]string
			if json.Unmarshal([]byte(r[k].(string)), &m) != nil || m["EN"] == "" {
				t.Fatal("invalid localization", k)
			}
		}
	}
}
