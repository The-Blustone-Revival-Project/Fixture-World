// SPDX-License-Identifier: GPL-3.0-only
package world

import "encoding/json"

// These are always-owned appearance options. Settings caches the selected
// reference ID locally. Only name_str is a resource stem.
func decorations(catalog bool) []Object {
	rows := []Object{}
	localized := func(text string) string {
		encoded, _ := json.Marshal(Object{"EN": text, "KO": text, "JA": text, "ZH": text})
		return string(encoded)
	}
	for _, v := range []struct{ id, kind, stem, name, description string }{
		{"fixture_font_01", "font", "BASE", "Classic", "Standard damage numbers."},
		{"fixture_pet_01", "pet", "LUPA", "Lupa", "A companion for snowy expeditions."},
	} {
		row := Object{"ref_id": v.id, "type": v.kind, "name_str": v.stem, "rank": 1}
		if catalog {
			row["display_name"], row["desc"] = localized(v.name), localized(v.description)
		}
		rows = append(rows, row)
	}
	return rows
}
