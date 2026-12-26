// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestJewelMine(t *testing.T) {
	db := filepath.Join(t.TempDir(), "jewels.db")
	s := server(t, db)
	const id = 312
	const info = "/lobby/GetGemGachaInfo"
	const inventory = "/lobby/GetGemInven"
	const free = "/gem/DailyFreeGacha"
	const sell = "/gem/Sell"
	const mount = "/card_handler/EquipGem"
	const polish = "/gem/LevelUp"
	const mileage = "/gem/MileageGacha"
	draw := func(code int) Object { return call(t, s, free, id, code, "effect_id", "1").(Object) }
	paid := func(n, code int) Object {
		return call(t, s, "/gem/PaidGacha", id, code, "pool_id", "1", "price_type", "1", "repat_count", fmt.Sprint(n)).(Object)
	}
	inv := func() []any { return call(t, s, inventory, id, 1).([]any) }
	draw(2001)
	trainedParty(t, s, id)
	for n := 6; n <= 34; n++ {
		winStage(t, s, id, n)
	}
	hunter := ""
	for i, zone := range []string{"Z003", "Z004"} {
		ticket := call(t, s, "/mission/ReqAchieveReward", id, 1, "area_id", zone, "target_achieve_cnt", []string{"30", "10"}[i]).(Object)["item"].([]any)[0].(Object)
		card := call(t, s, "/shop/GachaPremium", id, 1, "gacha_type", "8", "cnt", "1", "item_inst_id", fmt.Sprint(ticket["inst_id"]), "bonus_level", "2").(Object)["card"].(Object)
		hunter = fmt.Sprint(card["inst_id"])
	}
	call(t, s, "/tuto/Clear", id, 1, "type", "49", "step", "0")
	call(t, s, free, id, 2001, "effect_id", "13")
	first := draw(1)["gem"].([]any)[0].(Object)
	j := fmt.Sprint(first["inst_id"])
	if first["ref_id"] != "local_jewel_1_1_1" || !reflect.DeepEqual(inv()[0], first) {
		t.Fatal("first draw")
	}
	draw(2001)
	paid(2, 2001)
	paid(10, 2001)
	if len(inv()) != 1 || len(call(t, s, inventory, id+1, 1).([]any)) != 0 {
		t.Fatal("isolation")
	}
	if call(t, s, info, id, 1).(Object)["daily_free"] != float64(0) {
		t.Fatal("free replay")
	}
	put := func(weapon, armor string, code int) Object {
		return call(t, s, mount, id, code, "target_inst_id", hunter, "price_type", "2", "combination", fmt.Sprintf(`{"weapons":[%s],"armors":[%s],"accessories":[0,0]}`, weapon, armor)).(Object)
	}
	put(j+","+j, "0,0", 2001)
	put("0,"+j, "0,0", 2001)
	put("0,0", j+",0", 2001)
	receipt := put(j+",0", "0,0", 1)
	call(t, s, mount, id, 2001, "target_inst_id", hunter, "price_type", "0", "combination", `{"weapons":[0,0],"armors":[0,0],"accessories":[0,0]}`)
	if !reflect.DeepEqual(receipt, put(j+",0", "0,0", 1)) {
		t.Fatal("mount retry")
	}
	call(t, s, sell, id, 2001, "inst_id", j)
	call(t, s, "/shop/SellCard", id, 2001, "inst_id_list", "["+j+"]")
	call(t, s, polish, id, 2001, "inst_id", j, "max_tries", "0")
	before := receipt["user"].(Object)["gold"].(Object)["cur"].(float64)
	result := call(t, s, polish, id, 1, "inst_id", j, "max_tries", "2").(Object)
	if result["gem"].(Object)["level"] != float64(2) || result["user"].(Object)["gold"].(Object)["cur"] != before-500 {
		t.Fatal("polish")
	}
	snapshot := inv()
	s.Store.Close()
	s = server(t, db)
	draw(2001)
	if !reflect.DeepEqual(snapshot, inv()) || fmt.Sprint(inv()[0].(Object)["target_inst_id"]) != hunter {
		t.Fatal("restart")
	}
	detached := put("0,0", "0,0", 1)
	if detached["user"].(Object)["gold"].(Object)["cur"] != before-5500 {
		t.Fatal("removal")
	}
	if !reflect.DeepEqual(detached["user"], put("0,0", "0,0", 1)["user"]) {
		t.Fatal("duplicate removal")
	}
	if call(t, s, sell, id, 1, "inst_id", j).(Object)["user"].(Object)["gold"].(Object)["cur"] != before-5500+75 {
		t.Fatal("sale")
	}
	call(t, s, sell, id, 2001, "inst_id", j)
	call(t, s, mileage, id, 2001, "mile", "100", "effect_id", "1")
	_, err := s.Store.apply(context.Background(), id, func(p *Player, _ int64) Reply { p.Free = 250; return ok(nil) })
	if err != nil {
		t.Fatal(err)
	}
	bundle := paid(10, 1)
	if len(inv()) != 11 || inv()[10].(Object)["rank"] != float64(4) || bundle["user"].(Object)["free_iap_qty"] != float64(0) {
		t.Fatal("bundle")
	}
	call(t, s, mileage, id, 1, "mile", "10", "effect_id", "1")
	call(t, s, mileage, id, 2001, "mile", "10", "effect_id", "1")
	call(t, s, mileage, id, 2001, "mile", "30", "effect_id", "1")
	a, b := inv()[0].(Object)["inst_id"], inv()[1].(Object)["inst_id"]
	for _, v := range []string{fmt.Sprintf("[%v,%v]", a, a), fmt.Sprintf("[%v,99999999]", a), "[0]", "[2.5]", "[]"} {
		call(t, s, sell, id, 2001, "inst_id_list", v)
	}
	call(t, s, sell, id, 1, "inst_id_list", fmt.Sprintf("[%v,%v]", a, b))
	if len(inv()) != 10 {
		t.Fatal("atomic batch")
	}
	s.Store.now = func() time.Time { return time.Unix(1800000000+daySeconds, 0) }
	other := call(t, s, free, id, 1, "effect_id", "12").(Object)
	if other["daily_free"] != float64(0) || other["gem"].([]any)[0].(Object)["ref_id"] != "local_jewel_2_12_1" {
		t.Fatal("targeted free draw")
	}
	draw(2001)
	for day := 1; day <= 4; day++ {
		s.Store.now = func() time.Time { return time.Unix(1800000000+int64(day)*daySeconds, 0) }
		if _, err := s.Store.apply(context.Background(), id, func(p *Player, _ int64) Reply { p.Free = 250; return ok(nil) }); err != nil {
			t.Fatal(err)
		}
		paid(10, 1)
	}
	for _, step := range []int{30, 50} {
		call(t, s, mileage, id, 1, "mile", fmt.Sprint(step), "effect_id", "1")
		call(t, s, mileage, id, 2001, "mile", fmt.Sprint(step), "effect_id", "1")
	}
	balance := call(t, s, info, id, 1).(Object)["mileage"].(Object)
	if balance["mile"] != float64(50) {
		t.Fatal("lifetime mileage")
	}
	for _, v := range balance["status"].([]any) {
		if v.(Object)["used"] != float64(1) || v.(Object)["remain"] != float64(0) {
			t.Fatal("reward reset")
		}
	}
}

func TestJewelReferences(t *testing.T) {
	s := server(t, ":memory:")
	var refs []struct {
		ID           string
		Rank, Target int
		Family       int `json:"set_effect_id"`
	}
	if json.Unmarshal(s.refs["/reference/GetGem"], &refs) != nil || len(refs) != 180 {
		t.Fatal("jewel catalog")
	}
	for _, r := range refs {
		j := jewel{Rank: r.Rank, Part: r.Target, Family: r.Family, Level: 1}
		if j.ref() != r.ID {
			t.Fatal(r)
		}
	}
	c := Card{ID: 10, Ref: "046", Rank: 4}
	h := s.strength
	_, base := h.project(c, "")
	gems := []jewel{{Hunter: 10, Part: 1, Family: 1, Rank: 1, Level: 1}, {Hunter: 10, Part: 2, Family: 1, Rank: 1, Level: 1}}
	_, mounted := h.withJewels(c, "", gems)
	_, unchanged := h.project(c, "")
	if mounted <= base || unchanged != base {
		t.Fatal("leaked stats")
	}
}

// Level-seven Harley with all three parts at level two, measured in Forge.
func TestJewelPreview(t *testing.T) {
	s := server(t, ":memory:")
	c := Card{ID: 10, Ref: "046", Rank: 4, XP: 600}
	for i := range c.Equipment {
		c.Equipment[i] = equipmentPart{1, 2}
	}
	jewels := []jewel{{Hunter: 10, Part: 1, Family: 1, Rank: 1, Level: 2}, {Hunter: 10, Part: 2, Family: 1, Rank: 3, Level: 1}}
	before, power := s.strength.project(c, "")
	after, combined := s.strength.withJewels(c, "", jewels)
	if power != 7017 || combined != 7259 || before["hp"] != "1162" || after["hp"] != "1246" {
		t.Fatalf("Forge: %v/%d -> %v/%d", before["hp"], power, after["hp"], combined)
	}
	c.Overcome = 1
	if _, got := s.strength.withJewels(c, "", jewels); got != 8389 {
		t.Errorf("Harley first Transcendence preview: %d", got)
	}
	book := map[string]int{"009": 2, "046": 4}
	if fateActive(c.Ref, book) {
		t.Fatal("missing Tyltyl")
	}
	book["004"] = 1
	if fateActive("017", book) {
		t.Fatal("unrelated Fate bonus")
	}
	if _, got := s.strength.projectHunter(c, "", jewels, book); got != 8427 {
		t.Errorf("Harley Transcendence with Fate: %d", got)
	}
	c.Overcome = 0
	if view, got := s.strength.projectHunter(c, "", jewels, book); got != 7292 || view["hp"] != "1258" {
		t.Errorf("Harley with Fate: %d HP %v", got, view["hp"])
	}
}
