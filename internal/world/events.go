// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"log/slog"
	"net/http"
	"path/filepath"
)

// Set once at startup before accepting requests. The lab keeps its emulator URLs.
var eventRoot = "http://10.0.2.2:18180/resources/events/v2/"
var defaultPhoto = "http://10.0.2.2:18180/profiles/default-v1.png"

// Serve a fixed allowlist, never a caller-selected path into reference data.
func RegisterEvents(mux *http.ServeMux, log *slog.Logger, root string) {
	for _, name := range []string{"stars", "blitz", "supply", "outfits", "patrol", "daily", "wardrobe"} {
		mux.HandleFunc("GET /resources/events/v2/"+name+".png", func(w http.ResponseWriter, r *http.Request) {
			if log != nil {
				log.Info("event_image", "name", name)
			}
			w.Header().Set("Content-Type", "image/png")
			http.ServeFile(w, r, filepath.Join(root, name+".png"))
		})
	}
}
func (s *Server) events(p *Player, now int64) Reply {
	rows := []Object{}
	add := func(id int, name string, end int64) {
		rows = append(rows, Object{"id": id, "img_path": eventRoot + name + ".png", "img_width": 640, "img_height": 280,
			"target_link": "", "detail": 0, "timer": 0, "end_utc": end})
	}
	open, end := s.window(now)
	if p.Guild.Joined > 0 && open <= now && now < end {
		add(3, "blitz", end)
	}
	if p.Chests[2] == 0 {
		add(2, "stars", 0)
	}
	if !p.Supply.LoginClaimed || p.Supply.Day < now/daySeconds {
		add(1, "supply", (now/daySeconds+1)*daySeconds)
	}
	if p.done(34, 0) && len(p.Skins) < len(outfitPrices) {
		add(4, "outfits", 0)
	}
	return ok(rows)
}
