// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"path/filepath"
	"testing"
	"time"
)

func TestWheelAndLocalAd(t *testing.T) {
	db := filepath.Join(t.TempDir(), "wheel.db")
	s := server(t, db)
	const uid = 35
	const list = "/roulette/GetReference"
	const inst = "/roulette/GetInstance"
	const spin = "/roulette/DrawRoulette"
	const watch = "/world/WatchAd"
	const finish = "/world/FinishAd"
	left := func() float64 {
		return call(t, s, inst, uid, 1).(Object)["default"].(Object)["remain_ad_cnt"].(float64)
	}
	if left() != 0 {
		t.Fatal("early roulette")
	}
	call(t, s, spin, uid, 2001)
	call(t, s, watch, uid, 2001, "ad_id", localAdID)
	call(t, s, list, uid, 2001, "lang_code", "xx")
	call(t, s, inst, uid, 2001, "force", "1")
	var rewards []any
	for _, lang := range []string{"en", "ko", "ja", "zh", "zh-hant"} {
		ref := call(t, s, list, uid, 1, "lang_code", lang).(Object)["default"].(Object)
		rewards = ref["reward_list"].([]any)
		if ref["id"] != "DEFAULT" || len(rewards) != 12 || ref["str_ref"].(Object)["title"] == "" {
			t.Fatal(lang)
		}
		for i, r := range rewards {
			if r.(Object)["order"] != float64(i) {
				t.Fatal("wedge order")
			}
		}
	}
	opening(t, s, uid)
	for n := 1; n <= 8; n++ {
		winStage(t, s, uid, n)
	}
	if left() != 1 {
		t.Fatal("missing draw")
	}
	call(t, s, spin, uid, 2001, "order", "0")
	got := call(t, s, spin, uid, 1).(Object)["draw_result"].(Object)
	preview := rewards[int(got["order"].(float64))].(Object)
	if got["id"] != "DEFAULT" || left() != 0 || got["remain_ad_cnt"] != float64(0) {
		t.Fatal("roulette instance")
	}
	delta := func(u Object, k string) float64 { v := u[k].(Object); return v["cur"].(float64) - v["prev"].(float64) }
	for _, key := range []string{"ap", "gold", "free_iap"} {
		if delta(got["user"].(Object), key) != preview[key] {
			t.Fatal("wrong payout", key)
		}
	}
	ad := func(path string, code int) Object { return call(t, s, path, uid, code, "ad_id", localAdID).(Object) }
	ad(finish, 2001)
	call(t, s, watch, uid, 2001, "ad_id", "unknown")
	ad(watch, 1)
	call(t, s, finish, 36, 2001, "ad_id", localAdID)
	now := s.Store.now()
	s.Store.now = func() time.Time { return now.Add(299 * time.Second) }
	ad(watch, 1)
	s.Store.now = func() time.Time { return now.Add(300 * time.Second) }
	ad(finish, 2001)
	ad(watch, 1)
	s.Store.Close()
	s = server(t, db)
	s.Store.now = func() time.Time { return now.Add(301 * time.Second) }
	call(t, s, spin, uid, 2001)
	paid := ad(finish, 1)
	u := paid["user"].(Object)
	if delta(u, "ap") != 5 || delta(u, "gold") != 100 || u["ap"].(Object)["ap_charge_time"] == nil {
		t.Fatal("ad payment")
	}
	ad(finish, 2001)
	ad(watch, 2001)
	info := call(t, s, "/lobby/Enter", uid, 1).(Object)["ads"].([]any)[0].(Object)
	if info["cnt"] != float64(1) {
		t.Fatal(info)
	}
	s.Store.now = func() time.Time { return time.Unix(int64(info["next_utc"].(float64)), 0) }
	if left() != 1 {
		t.Fatal("reset")
	}
	ad(finish, 2001)
	ad(watch, 1)
}
