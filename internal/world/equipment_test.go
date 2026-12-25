// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestEquipment(t *testing.T) {
	db := filepath.Join(t.TempDir(), "gear.db")
	s := server(t, db)
	const id = 337
	const level = "/card_handler/LevelUpEquipment"
	const rank = "/card_handler/RankUpEquipment"
	trainedParty(t, s, id)
	target := "1"
	upgrade := func(slot string, code int) Object {
		return call(t, s, level, id, code, "inst_id", target, "part", slot, "price_type", "2").(Object)
	}
	promote := func(list string, code int) Object {
		return call(t, s, rank, id, code, "inst_id", target, "part", "1", "price_type", "2", "source_inst_ids", list).(Object)
	}
	inv := func() any { return call(t, s, "/lobby/GetItemInven", id, 1) }
	for n := 6; n <= 20; n++ {
		winStage(t, s, id, n)
	}
	upgrade("1", 2001)
	for n := 21; n <= 30; n++ {
		winStage(t, s, id, n)
	}
	upgrade("1", 2001)
	chest := func() Object {
		return call(t, s, "/mission/ReqAchieveReward", id, 1, "area_id", "Z002", "target_achieve_cnt", "30").(Object)
	}
	ticket := chest()["item"].([]any)[0].(Object)
	if ticket["ref_id"] != "GC11" || chest()["claimed"] != false {
		t.Fatal("coupon")
	}
	draw := func(code int) Object {
		return call(t, s, "/shop/GachaPremium", id, code, "gacha_type", "8", "cnt", "1", "item_inst_id", fmt.Sprint(ticket["inst_id"]), "bonus_level", "2").(Object)
	}
	hunter := draw(1)["card"].(Object)
	draw(2001)
	if hunter["rank"] != float64(4) {
		t.Fatal("expected four-star recruit")
	}
	target = fmt.Sprint(hunter["inst_id"])
	before := inv()
	call(t, s, endPath, id, 1, "stage_id", stageID(30), "deck_type", "1", "play_info", `{"clear":1}`)
	promote("[]", 2001)
	upgrade("0", 2001)
	upgrade("4", 2001)
	call(t, s, level, id, 2001, "inst_id", "2", "part", "1", "price_type", "1")
	call(t, s, level, id, 2001, "inst_id", "999", "part", "1", "price_type", "2")
	if !reflect.DeepEqual(inv(), before) {
		t.Fatal("duplicate receipt or invalid upgrade changed inventory")
	}
	for n := 2; n <= 9; n++ {
		user := upgrade("1", 1)["user"].(Object)
		row := user["card"].([]any)[0].(Object)
		if row["weapon_level"] != float64(n) || row["armor_level"] != float64(1) {
			t.Fatal("wrong equipment slot")
		}
		if n == 2 && user["item"].([]any)[0].(Object)["qty"] != float64(58) {
			t.Fatal("remaining material")
		}
	}
	upgrade("1", 2001) // 60 basic boxes, 64 required
	winStage(t, s, id, 30)
	upgrade("1", 1)
	upgrade("1", 2001)
	promote("[2]", 2001)
	// Exercise the stock form at the actual level-10 gate. Only a recent
	// credential on the same trusted connection context can supply its OTP.
	uri, _ := url.Parse("spiffe://example/transport")
	leaf := &x509.Certificate{URIs: []*url.URL{uri}}
	handler := (&Integration{store: s.Store, transport: uri.String()}).Handler(s)
	form := url.Values{"pvid": {"337"}, "app_code": {"_SR"}, "app_ver": {"2.8.0.1"}, "market": {"1"}, "inst_id": {target}, "part": {"1"}, "price_type": {"2"}, "source_inst_ids": {"null"}}
	handle := strings.Repeat("b", 64)
	send := func(path, key string, trusted bool, code int) any {
		t.Helper()
		req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Blustone-Session", key)
		rec := httptest.NewRecorder()
		if trusted {
			req.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf}}, PeerCertificates: []*x509.Certificate{leaf}}
			handler.ServeHTTP(rec, req)
		} else {
			s.ServeHTTP(rec, req)
		}
		var out Reply
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Code != code {
			t.Fatalf("expected %d for %s, received %d (%v)", code, path, out.Code, err)
		}
		return out.Data
	}
	send(rank, handle, true, 3)
	form.Set("otp", "synthetic")
	send("/lobby/GetItemInven", handle, true, 1)
	form.Set("otp", "")
	send(rank, handle, true, 3)
	form.Set("otp", "bad")
	send(rank, handle, true, 3)
	form.Del("otp")
	send(level, handle, true, 3)
	send(rank, handle, false, 3)
	send(rank, strings.Repeat("c", 64), true, 3)
	form.Set("pvid", "338")
	send(rank, handle, true, 3)
	form.Set("pvid", "337")
	validate := s.Validate
	s.Validate = func(context.Context, uint32, string) (Identity, error) { return Identity{}, nil }
	send(rank, handle, true, 3)
	s.Validate = validate
	row := send(rank, handle, true, 1).(Object)["user"].(Object)["card"].([]any)[0].(Object)
	if row["weapon_rank"] != float64(2) || row["weapon_level"] != float64(10) {
		t.Fatal("rank must retain level")
	}
	promote("[]", 2001)
	s.Store.Close()
	s = server(t, db)
	cards := call(t, s, "/lobby/GetCardInven", id, 1).([]any)
	if card := cards[len(cards)-1].(Object); card["weapon_rank"] != float64(2) || card["inst_id"] != hunter["inst_id"] {
		t.Fatal("restart lost equipment")
	}
	upgrade("2", 1)
	upgrade("3", 2001)
	call(t, s, level, id+1, 2001, "inst_id", "1", "part", "2", "price_type", "2")
	_, err := s.Store.apply(context.Background(), id, func(p *Player, _ int64) Reply {
		c := *p.card(int(hunter["inst_id"].(float64)))
		bonus := s.strength[hunterRank{c.Ref, c.Rank}].bonuses(c)
		if bonus["atk"] != 10 || bonus["def"] != 1 || bonus["hp"] != 0 {
			t.Fatal("equipment scaling", bonus)
		}
		stats, power := s.strength.project(c, "")
		c.Equipment = [3]equipmentPart{}
		base, prior := s.strength.project(c, "")
		if stats["atk"] == base["atk"] || stats["def"] == base["def"] || stats["hp"] != base["hp"] || power <= prior {
			t.Fatal("combat projection")
		}
		return ok(nil)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHarleyPower(t *testing.T) {
	s := server(t, ":memory:")
	c := Card{Ref: "046", Rank: 4}
	for n, want := range []int{5893, 5899, 5911} {
		if _, got := s.strength.project(c, ""); got != want {
			t.Errorf("step %d got %d want %d", n, got, want)
		}
		if n == 0 {
			c.Equipment[0] = equipmentPart{1, 2}
		} else {
			c.Equipment[1], c.Equipment[2] = c.Equipment[0], c.Equipment[0]
		}
	}
}

func TestBindingExpiryAndAccountSwitch(t *testing.T) {
	cache := &bindingCache{entries: make(map[string]*verifiedPlayer)}
	b := binding{cache, "test"}
	b.remember(7, "first")
	b.remember(8, "second")
	if b.lookup(7) != "" || b.lookup(8) != "second" {
		t.Fatal("previous account retained")
	}
	cache.mu.Lock()
	cache.entries[b.handle].expires = time.Now().Add(-time.Second)
	cache.mu.Unlock()
	if b.lookup(8) != "" {
		t.Fatal("expired credential returned")
	}
	b.expire()
	if len(cache.entries) != 0 {
		t.Fatal("expired credential retained")
	}
}
