// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
)

func TestSupplyQuiz(t *testing.T) {
	const uid = 20
	const refresh = "/world/RefreshPMKey"
	const confirm = "/world/ConfirmPMKey"
	db := filepath.Join(t.TempDir(), "puzzle.db")
	s := server(t, db)
	key := func() string { return call(t, s, "/lobby/Enter", uid, 1).(Object)["pm_key"].(string) }
	if key() != "" {
		t.Fatal("unexpected puzzle")
	}
	call(t, s, refresh, uid, 2001)
	opening(t, s, uid)
	for i := 1; i <= 10; i++ {
		winStage(t, s, uid, i)
	}
	if key() != "" {
		t.Fatal("layout unavailable")
	}
	s.quizLayoutReady = true
	old := key()
	next := call(t, s, refresh, uid, 1).(Object)["pm_key"].(string)
	if len(old) != 4 || len(next) != 4 || old == next || key() != next {
		t.Fatal("puzzle refresh")
	}
	for _, input := range []string{"", old, " " + next, next + " "} {
		call(t, s, confirm, uid, 2001, "tried_key", input)
	}
	s.Store.Close()
	s = server(t, db)
	s.quizLayoutReady = true
	if key() != next {
		t.Fatal("lost page")
	}
	call(t, s, confirm, 21, 2001, "tried_key", next)
	user := call(t, s, confirm, uid, 1, "tried_key", next).(Object)["user"].(Object)
	reward := user["free_iap"].(Object)
	price := call(t, s, "/reference/GetExtra", uid, 1).(Object)["pm_pass_reward"]
	if reward["cur"].(float64)-reward["prev"].(float64) != price || key() != "" {
		t.Fatal("quiz payout")
	}
	call(t, s, confirm, uid, 2001, "tried_key", next)
	call(t, s, refresh, uid, 2001)
}
