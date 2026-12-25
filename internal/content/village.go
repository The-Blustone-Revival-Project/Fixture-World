// SPDX-License-Identifier: GPL-3.0-only
package content

import (
	"bluestone-fixture-world/internal/npc"
	_ "embed"
	"html/template"
	"log/slog"
	"net/http"
)

type story struct{ Topic, Title, Body string }
type bulletin struct {
	Slug, Title, Intro string
	Entries            []story
}

var villagePages = []bulletin{
	{"news", "Village news", "The latest from the Snowfields.", []story{
		{"Expedition", "Three chests per region", "Earn stars as you clear areas. Open the map and tap a chest at 10, 20 or 30 stars to collect its contents."},
		{"Area 30", "A parcel at the summit", "After clearing Area 30, visit Supply and open Special. The Summit parcel contains one of three rewards. Check the parcel before it expires."},
		{"Area 37", "A gift for a friend", "Check the silver chest in the fourth region for a Veteran ticket. Choose a friend in Manage Friends to give it away."},
	}},
	{"forums", "Village forums", "Read-only posts from local practice captains.", []story{
		{npc.Birch + " · Team building", "Where can I try a new lineup?", "Open Manage Friends and choose a friend. Friendly battles let you practice against their lineup without changing Fight Club rank."},
		{npc.Aurora + " · Equipment", "Where do gems go?", "Visit Mine to find gems. Pick a hunter and review the equipment slots before using the Forge."},
		{npc.Birch + " · Recruitment", "What are traces for?", "Open Recruit and look for the trace collection. Check how many traces you have for a hunter before you exchange them."},
	}},
	{"tips", "Captain’s tips", "Short guides for your next expedition.", []story{
		{"01 · Fuel", "Dispatch a team", "Select a cleared area and choose your number of runs. The dispatch reserves fuel. Return after the timer finishes to collect the rewards."},
		{"02 · Training", "Prepare for the Gym", "Level training and rank training use different materials. To advance a hunter, reach the current level cap first."},
		{"03 · Wardrobe", "Try an outfit", "Visit Boutique and choose a hunter you own. Preview outfits before spending free Manda. You can change back to the original look."},
	}},
	{"support", "Local help", "This Village runs on a private test server.", []story{
		{"Returning", "Keep your guest", "Reopen the same app to return to your guest. Clearing app data can remove your access."},
		{"Rewards", "Check your balance", "If a reward window closes, return to the Village and check your inventory. Collected chests and parcels can only pay once."},
		{"Services", "Offline features", "Billing, public posting and external account linking are unavailable here. This page sends no support requests."},
	}},
	{"play", "Playing locally", "A guide to this test world.", []story{
		{"Guest play", "One guest, one roster", "Progress and rewards belong to the current guest. This world uses synthetic neighbors and local practice matches."},
		{"Shop", "No real checkout", "In-game items use earned resources. This world does not accept money or store receipts."},
	}},
	{"privacy", "Local data", "What this test world stores.", []story{
		{"Accounts", "Guest identity", "The local account service issues guest credentials. Game progress, inventory and tutorial checkpoints are stored under a numeric player ID."},
		{"Village pages", "Read-only access", "These pages use no sign-in form, cookies or external services. The server records which page was opened."},
	}},
}

//go:embed village.html
var villageHTML string
var villageTemplate = template.Must(template.New("village").Parse(villageHTML))

// Registration is an explicit allowlist. No credentials, names, page URLs
// or text from a client are rendered or sent on to another service.
func RegisterVillage(mux *http.ServeMux, log *slog.Logger) {
	for _, page := range villagePages {
		mux.HandleFunc("GET /resources/village/"+page.Slug, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RawQuery != "" {
				http.Error(w, "No parameters expected", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
			w.Header().Set("Referrer-Policy", "no-referrer")
			if log != nil {
				log.Info("village_page", "page", page.Slug)
			}
			_ = villageTemplate.Execute(w, struct {
				bulletin
				Tabs []bulletin
			}{page, villagePages[:4]})
		})
	}
}
