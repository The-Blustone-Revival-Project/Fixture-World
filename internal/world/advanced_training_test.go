// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
)

func TestAdvancedTraining(t *testing.T) {
	db := filepath.Join(t.TempDir(), "transcend.db")
	s := server(t, db)
	const uid = 107
	const normal = "/gym/Overcome"
	const awaken = "/gym/Awaken"
	const extra = "/gym/AwakenOvercome"
	trainedParty(t, s, uid)
	for n := 6; n <= 8; n++ {
		winStage(t, s, uid, n)
	}
	var target, wrong, locked, low int
	var partners []int
	edit := func(run func(*Player, int64)) {
		t.Helper()
		r, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply { run(p, now); return ok(Object{}) })
		if err != nil || r.Code != 1 {
			t.Fatal("fixture", err)
		}
	}
	edit(func(p *Player, now int64) {
		p.Gold = 375000
		p.Items = nil
		p.grantStack("local_metron_crystal", 275)
		p.grantStack("local_metron_fragment", 650)
		p.grantStack("local_frozen_heart", 8)
		target = p.issue("017", 5, 2900, now)
		locked = p.issue("017", 3, 0, now)
		p.card(locked).Lock = 1
		wrong = p.issue("004", 3, 0, now)
		low = p.issue("017", 1, 0, now)
		for range 9 {
			partners = append(partners, p.issue("017", 3, 0, now))
		}
	})
	id := fmt.Sprint(target)
	list := func(ids ...int) string { b, _ := json.Marshal(ids); return string(b) }
	overcome := func(code int, ids ...int) Object {
		return call(t, s, normal, uid, code, "target_inst_id", id, "src_inst_id_list", list(ids...)).(Object)
	}
	step := func(n, want int) Object {
		return call(t, s, awaken, uid, want, "target_inst_id", id, "target_step", fmt.Sprint(n)).(Object)
	}
	last := func(n, want int, ids ...int) Object {
		return call(t, s, extra, uid, want, "target_inst_id", id, "src_inst_id_list", list(ids...), "target_cnt", fmt.Sprint(n)).(Object)
	}
	call(t, s, normal, uid+1, 2001, "target_inst_id", id, "src_inst_id_list", list(partners[0]))
	for _, bad := range []int{target, wrong, low, locked, 0, 999} {
		overcome(2001, bad)
	}
	last(1, 2001, partners[0])
	step(2, 2001)
	before := 0
	for i := 1; i <= 3; i++ {
		group := partners[before : before+i]
		before += i
		if i == 2 {
			overcome(2001, group[0], group[0])
		}
		r := overcome(1, group...)
		if r["target"].(Object)["overcome_cnt"] != float64(i) || len(r["removed_card"].([]any)) != i || len(r["removed_item"].([]any)) != 2 {
			t.Fatal("overcome receipt")
		}
		overcome(2001, group...)
	}
	last(1, 2001, partners[6])
	for i := 1; i <= 3; i++ {
		if i == 3 {
			step(3, 2001)
			edit(func(p *Player, _ int64) {
				if p.Gold != 180000 || p.Items[0].Qty != 130 {
					t.Fatal("partially debited failed awakening")
				}
				p.grantStack("local_frozen_heart", 1)
			})
		}
		r := step(i, 1)["card"].(Object)["awaken"].(Object)
		if r["inst_id"] != float64(target) || r["step"] != float64(i) || r["exp"] != float64(2900) {
			t.Fatal("awakening receipt")
		}
		step(i, 2001)
	}
	step(4, 2001)
	last(1, 2001)
	last(1, 2001, wrong)
	last(2, 2001, partners[6])
	for i := 1; i <= 3; i++ {
		r := last(i, 1, partners[5+i])
		if len(r["removed_item"].([]any)) != 1 || r["user"].(Object)["gold"].(Object)["cur"] != float64(30000-2500*i*(i+1)) {
			t.Fatal("awakened receipt")
		}
		last(i, 2001, partners[5+i])
	}
	s.Store.Close()
	s = server(t, db)
	view := call(t, s, "/world/RefreshInven", uid, 1, "card_inst_list", list(target)).(Object)["card"].([]any)[0].(Object)
	for _, key := range []string{"overcome_cnt", "awk_step", "awk_overcome"} {
		if view[key] != float64(3) {
			t.Fatal(key, view[key])
		}
	}
	edit(func(p *Player, _ int64) {
		if p.Gold != 0 || len(p.Items) != 0 || p.card(locked) == nil || p.card(wrong) == nil || p.card(low) == nil || p.availablePartner(target) {
			t.Fatal("final balances")
		}
		for _, v := range partners {
			if p.card(v) != nil {
				t.Fatal("partner survived")
			}
		}
		base := *p.card(target)
		projected, after := s.strength.project(base, "")
		base.Awake, base.AwakeOvercome, base.Overcome = 0, 0, 0
		_, start := s.strength.project(base, "")
		if after <= start || projected["awk_step"] != 3 {
			t.Fatal("strength projection", after, start)
		}
	})
}

func TestAwakenWithoutPartner(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 114
	trainedParty(t, s, uid)
	for n := 6; n <= 8; n++ {
		winStage(t, s, uid, n)
	}
	var id int
	_, err := s.Store.apply(t.Context(), uid, func(p *Player, now int64) Reply {
		id = p.issue("026", 5, 2900, now)
		c := p.card(id)
		c.Awake, c.Overcome = 1, 3
		p.Gold = 30000
		p.grantStack("local_metron_crystal", 90)
		return ok(Object{})
	})
	if err != nil {
		t.Fatal(err)
	}
	send := func(tier int, sources string, want int) {
		call(t, s, "/gym/AwakenOvercome", uid, want, "target_inst_id", fmt.Sprint(id), "target_cnt", fmt.Sprint(tier), "src_inst_id_list", sources)
	}
	send(1, "[1]", 2001)
	send(1, "null", 1)
	send(1, "null", 2001)
	send(2, "[]", 1)
	send(3, "null", 1)
	send(4, "[]", 2001)
}
