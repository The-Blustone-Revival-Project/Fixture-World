// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strconv"
	"testing"
)

const ruinsNow int64 = 1800000000

func ruinsPlayer() *Player {
	p := fresh(72, ruinsNow)
	for i := 1; i <= 25; i++ {
		p.Stars[stageID(i)] = 3
	}
	return p
}

func TestMirageAllEncounters(t *testing.T) {
	s := server(t, ":memory:")
	p := ruinsPlayer()
	victories, chests, fragments, gold := 0, 0, 0, p.Gold
	for floor := 1; floor <= 250; floor++ {
		now := ruinsNow + int64(floor)*daySeconds
		// Exercise every destination without depending on the power curve.
		roster, _ := p.mirageRoster(s.strength)
		p.enterRuins(now, floor, roster)
		board := s.ruins.board(floor)["list"].([]Object)
		count := 9
		if floor <= 20 {
			count = 3
		} else if floor <= 40 {
			count = 6
		}
		if len(board) != count {
			t.Fatalf("floor %d has %d stages", floor, len(board))
		}
		seen := map[[5]string]bool{}
		for i, row := range board {
			stage := i + 1
			grade := 1
			if stage%3 == 0 {
				grade = 2
			}
			if stage == count {
				grade = 3
			}
			if row["grade"] != grade || row["balance"].(int) <= 0 {
				t.Fatalf("wrong appearance %d/%d", floor, stage)
			}
			lineup := p.Mirage.team()
			if seen[lineup] || len(p.Mirage.enemies()) != 5 {
				t.Fatalf("formation %d/%d", floor, stage)
			}
			seen[lineup] = true
			f := url.Values{"floor": {strconv.Itoa(floor)}, "stair": {strconv.Itoa(stage)},
				"remain_deck_hp":  {`[{"inst_id":1,"hp_percent":8000},{"inst_id":2,"hp_percent":6200}]`},
				"remain_enemy_hp": {"[0,0,0,0,0]"}}
			op := func(path string) Reply { return s.ruins.handle(p, "/mirage/"+path, f, now, s.strength) }
			win := op("End")
			if win.Code != 1 || !reflect.DeepEqual(win, op("End")) || !p.validMirage() {
				t.Fatalf("victory %d/%d", floor, stage)
			}
			reward := op("Reward")
			if reward.Code != 1 || op("Reward").Code == 1 || !p.validMirage() {
				t.Fatalf("claim %d/%d", floor, stage)
			}
			victories++
			gold += stage * 100
			out := reward.Data.(Object)
			items := out["item"].([]Object)
			if stage%3 == 0 {
				want := 500 + 5*(floor-1)
				if len(items) != 1 || items[0]["ref_id"] != "EM02" || items[0]["added"] != want {
					t.Fatalf("chest %d/%d", floor, stage)
				}
				chests++
				fragments += want
			} else if len(items) != 0 {
				t.Fatal("unexpected chest")
			}
			if stage < count && (len(out["inst_enemy"].([]Object)) != 5 || p.Mirage.HP[1] != 8000 || p.Mirage.Stair != stage+1) {
				t.Fatal("did not carry party to next stage")
			}
		}
		if p.Mirage.Highest != floor || p.Mirage.State != 0 || !p.valid(p.PVID) {
			t.Fatalf("floor %d incomplete", floor)
		}
	}
	if victories != 2070 || chests != 690 || p.Gold != gold || len(p.Items) != 1 || p.Items[0].Qty != fragments {
		t.Fatal("wrong aggregate payout")
	}
}

func TestMirageFloorOffer(t *testing.T) {
	for _, c := range []struct{ floor, state, power, want int }{
		{0, 0, 82, 1}, {1, 0, 35, 35}, {35, 0, 72, 72}, {72, 0, 72, 73}, {73, 1, 65, 65},
		{90, 1, 180, 89}, {1, 1, 90, 1}, {248, 0, 290, 250}, {250, 0, 300, 250},
	} {
		if got := (Mirage{Floor: c.floor, State: c.state}).destination(c.power); got != c.want {
			t.Fatalf("%+v got %d", c, got)
		}
	}
	s := server(t, ":memory:")
	p := ruinsPlayer()
	p.Cards = append(p.Cards, Card{Ref: "046", Rank: 4, ID: 3}, Card{Ref: "046", Rank: 3, ID: 4})
	p.NextID = 5
	best, _ := p.mirageRoster(s.strength)
	if len(best) != 3 || best["046"] != 3 {
		t.Fatal("wrong strongest-copy enrollment")
	}
	now := ruinsNow
	p.Mirage = Mirage{Floor: 1, Highest: 1, Stair: 3, Began: now - 100, Completed: now - 1}
	next := func() int {
		return s.ruins.handle(p, "/mirage/GetNextFloor", nil, now, s.strength).Data.(Object)["next_floor"].(int)
	}
	reset := func(stay string) int {
		return s.ruins.info(p, url.Values{"reset": {"1"}, "stay": {stay}}, now, false, s.strength).Code
	}
	gold := p.Gold
	offer := next()
	if offer < 3 || offer != next() || reset("0") == 1 {
		t.Fatal("expected a stable jump offer, locked until midnight")
	}
	now = (now/daySeconds + 1) * daySeconds
	if reset("0") != 1 || p.Mirage.Floor != offer || p.Mirage.Highest != 1 || p.Gold != gold || len(p.Items) != 0 || reset("1") == 1 {
		t.Fatal("jump, quota or unearned rewards")
	}
	now += daySeconds
	if next() >= offer || reset("1") != 1 || p.Mirage.Floor != offer {
		t.Fatal("could not decline retreat")
	}
	now += daySeconds
	retreat := next()
	if reset("0") != 1 || p.Mirage.Floor != retreat || !p.validMirage() {
		t.Fatal("wrong retreat")
	}
	// A lower floor can be completed without losing a previous record.
	p.Mirage.Highest = 150
	p.Mirage.Stair = mirageStairs(retreat)
	p.Mirage.State = 2
	p.Mirage.EnemyHP = make([]int, 5)
	p.Mirage.Last = &mirageEnd{Floor: retreat, Stair: p.Mirage.Stair}
	now += daySeconds
	if reset("0") == 1 {
		t.Fatal("pending chest lost")
	}
	reward := s.ruins.handle(p, "/mirage/Reward", url.Values{"floor": {strconv.Itoa(retreat)}, "stair": {strconv.Itoa(p.Mirage.Stair)}}, now, s.strength)
	if reward.Code != 1 || !p.validMirage() || p.Mirage.Highest != 150 || next() != offer {
		t.Fatal("historical best hijacked destination")
	}
}

func TestMirageMidnightRotationAndCarry(t *testing.T) {
	s := server(t, ":memory:")
	p := ruinsPlayer()
	const offset = 9 * 3600
	start := monday(ruinsNow) + mirageWeek
	midnight := start - offset
	// The first availability boundary arrives one minute after enrollment.
	clock := &activityClock{Offset: offset}
	p.Supply.Clock = clock
	setDay := func(end int64) {
		for i := range clock.Ends {
			clock.Ends[i] = end - int64(4-i)*4*3600
		}
	}
	setDay(midnight)
	info := func(now int64, reset string) Reply {
		return s.ruins.info(p, url.Values{"reset": {reset}, "stay": {"1"}}, now, false, s.strength)
	}
	received := info(midnight-60, "0").Data.(Object)
	base := received["inst_base"].(Object)
	if base["begin_ltime"].(int64)+daySeconds+1 != midnight+offset || info(midnight-1, "1").Code == 1 {
		t.Fatal("incorrect countdown")
	}
	setDay(midnight + daySeconds)
	if info(midnight, "1").Code != 1 || info(midnight, "1").Code == 1 {
		t.Fatal("reset must be available exactly once")
	}
	before := info(start-1, "0").Data.(Object)
	bonus := before["ref_hero"].(Object)
	if bonus["end_ltime"] != start+offset || bonus["bonus"] != 1500 {
		t.Fatal("incorrect rotation deadline or bonus")
	}
	loss := url.Values{"remain_deck_hp": {`[{"inst_id":1,"hp_percent":0},{"inst_id":2,"hp_percent":0}]`}}
	for _, bad := range []string{"[0]", "[0,1,2,3,null]", "[0,0,1,2,10001]", "[0,-1,2,3,4]"} {
		loss.Set("remain_enemy_hp", bad)
		if p.finishRuins(loss).Code == 1 {
			t.Fatalf("accepted %s", bad)
		}
	}
	loss.Set("remain_enemy_hp", "[0,100,5000,7500,10000]")
	if p.finishRuins(loss).Code != 1 {
		t.Fatal("five-hunter loss rejected")
	}
	saved, err := json.Marshal(p.Mirage)
	if err != nil {
		t.Fatal(err)
	}
	var restored Mirage
	if err = json.Unmarshal(saved, &restored); err != nil {
		t.Fatal(err)
	}
	p.Mirage = restored
	after := info(start, "0").Data.(Object)
	if !reflect.DeepEqual(bonus["next"], after["ref_hero"].(Object)["cur"]) || p.Mirage.Began != midnight || !p.validMirage() {
		t.Fatal("weekly refresh reset the run")
	}
	for i, expected := range []int{0, 100, 5000, 7500, 10000} {
		old := before["inst_enemy"].([]Object)[i]
		enemy := after["inst_enemy"].([]Object)[i]
		if enemy["ref_id"] != old["ref_id"] || enemy["hp_percent"] != expected {
			t.Fatalf("enemy %d changed across midnight", i)
		}
	}
	if p.finishRuins(loss).Code != 1 {
		t.Fatal("lost retry after reload")
	}
	first := p.Mirage.team()
	setDay(midnight + 2*daySeconds)
	restarted := info(midnight+daySeconds, "1")
	if restarted.Code != 1 || p.Mirage.team() == first || p.Mirage.EnemyHP[0] != 10000 {
		t.Fatal("new attempt did not rotate")
	}
	entries := restarted.Data.(Object)["entry"].([]Object)
	if len(entries) != 2 || len(p.Mirage.Healed) != 0 || p.Mirage.Last != nil {
		t.Fatal("retry lost a hunter or retained first aid")
	}
	for _, entry := range entries {
		id := entry["id"].(int)
		if entry["mirage_remain_hp"] != 10000 || p.Mirage.HP[id] != 10000 || p.cardView(p.card(id))["mirage_remain_hp"] != 10000 {
			t.Fatal("retry did not restore an exhausted hunter in the entry list, save and inventory")
		}
	}
}

func TestMirageExistingAttempt(t *testing.T) {
	s := server(t, ":memory:")
	p := ruinsPlayer()
	p.Mirage = Mirage{Began: ruinsNow, Floor: 1, Stair: 2, State: 1, Deck: []int{1}, HP: map[int]int{1: 1800}, Enemy: 2000}
	if !p.validMirage() || len(p.Mirage.enemies()) != 1 || p.Mirage.enemies()[0]["hp_percent"] != 2000 {
		t.Fatal("old opponent changed")
	}
	f := url.Values{"floor": {"1"}, "stair": {"2"}, "remain_enemy_hp": {"[0]"}, "remain_deck_hp": {`[{"inst_id":1,"hp_percent":1200}]`}}
	for _, path := range []string{"End", "End", "Reward"} {
		if out := s.ruins.handle(p, "/mirage/"+path, f, ruinsNow, s.strength); out.Code != 1 {
			t.Fatal(path, out)
		}
	}
	if p.Mirage.Stair != 3 || len(p.Mirage.enemies()) != 5 || p.Mirage.HP[1] != 1200 || !p.validMirage() {
		t.Fatal("transition from old stage")
	}
}
