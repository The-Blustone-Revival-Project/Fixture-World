// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEventCalendar(t *testing.T) {
	s := weeklyServer(t, ":memory:")
	open, end := s.window(1800000000)
	clock := open
	s.Store.now = func() time.Time { return time.Unix(clock, 0) }
	mux := http.NewServeMux()
	RegisterEvents(mux, nil, "../../.local/reference")
	list := func(expected int) {
		t.Helper()
		rows := call(t, s, "/lobby/GetFrontbanner", 51, 1).([]any)
		if len(rows) != expected {
			t.Fatalf("%d notices wanted %d", len(rows), expected)
		}
		for _, row := range rows {
			url := row.(Object)["img_path"].(string)
			if !strings.HasPrefix(url, eventRoot) {
				t.Fatal("wrong origin")
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
			c, err := png.DecodeConfig(w.Body)
			if err != nil || w.Code != 200 || c.Width != 640 || c.Height != 280 {
				t.Fatal("missing banner", err)
			}
		}
	}
	list(2)
	opening(t, s, 51)
	call(t, s, "/guild/Apply", 51, 1, "guild_id", "11")
	list(3)
	call(t, s, "/supply/LoginBonusReward", 51, 1, "target_cnt", "1")
	list(2)
	ack(t, s, 51, 34, 0, 1)
	list(3)
	clock = end
	list(3)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", eventRoot+"GetCard.json", nil))
	if w.Code != 404 {
		t.Fatal("event directory exposed")
	}
}
