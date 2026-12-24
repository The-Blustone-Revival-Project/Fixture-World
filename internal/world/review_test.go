// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
	"time"
)

func TestReviewPrompt(t *testing.T) {
	db := filepath.Join(t.TempDir(), "prompt.db")
	s := server(t, db)
	prompt := func(state string, code int) { call(t, s, "/world/UpdateReviewState", 8, code, "state", state) }
	prompt("write_review", 2001)
	opening(t, s, 8)
	prompt("other", 2001)
	prompt("write_review", 1)
	prompt("write_review", 1)
	s.Store.Close()
	s = server(t, db)
	if call(t, s, "/lobby/Enter", 8, 1).(Object)["reviewed"] != float64(1) || call(t, s, "/lobby/Enter", 9, 1).(Object)["reviewed"] != float64(0) {
		t.Fatal("review flag")
	}
	prompt("feed_back", 1)
	prompt("none", 1)
	if call(t, s, "/lobby/Enter", 8, 1).(Object)["reviewed"] != float64(1) {
		t.Fatal("deferral missing")
	}
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	if call(t, s, "/lobby/Enter", 8, 1).(Object)["reviewed"] != float64(0) {
		t.Fatal("permanent deferral")
	}
}
