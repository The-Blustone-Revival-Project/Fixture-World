// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"math/rand/v2"
	"net/url"
)

// The scene selects one of twelve 30-degree wedges by order. Both maps
// must contain DEFAULT even when no timed roulette is running.
var wheel = [...]gift{{gold: 100}, {ap: 3}, {gold: 200}, {free: 1}, {ap: 5}, {gold: 300},
	{ap: 10}, {gold: 400}, {free: 2}, {gold: 500}, {ap: 15}, {gold: 1000}}

var wheelText = map[string][2]string{
	"en":      {"Daily supplies", "One spin each day."},
	"ko":      {"매일 보급품", "하루에 한 번 돌릴 수 있습니다."},
	"ja":      {"毎日の補給品", "1日1回まわせます。"},
	"zh":      {"每日补给", "每天可以转一次。"},
	"zh-hant": {"每日補給", "每天可以轉一次。"},
}

func (p *Player) roulette(path string, f url.Values, now int64) Reply {
	for key := range f {
		switch key {
		case "app_code", "app_ver", "market", "pvid", "otp":
		case "lang_code":
			if path != "/roulette/GetReference" {
				return reject("unexpected roulette language")
			}
		default:
			return reject("unexpected roulette selector")
		}
	}
	const id = "DEFAULT"
	base := Object{"id": id}
	response := Object{"default": base, "event_list": []Object{}}
	if path == "/roulette/GetReference" {
		text, known := wheelText[f.Get("lang_code")]
		if !known {
			return reject("unknown roulette language")
		}
		base["ad_max_cnt"], base["begin_dtm"], base["end_dtm"] = 1, 1, 2147483647
		base["str_ref"] = Object{"title": text[0], "desc": text[1]}
		slots := make([]Object, len(wheel))
		for index, g := range wheel {
			slots[index] = g.preview()
			slots[index]["order"] = index
		}
		base["reward_list"] = slots
		return ok(response)
	}
	left := 0
	if len(p.Stars) >= 8 && !p.Journal.WheelDrawn {
		left = 1
	}
	if path == "/roulette/GetInstance" {
		base["remain_ad_cnt"] = left
		return ok(response)
	}
	if left == 0 {
		return reject("daily roulette exhausted")
	}
	rng := rand.New(rand.NewPCG(uint64(p.PVID), uint64(p.Journal.Day)))
	order := rng.IntN(len(wheel))
	g := wheel[order]
	if p.AP > 2147483647-g.ap || p.Gold > 2147483647-g.gold || p.Free > 2147483647-g.free {
		return reject("reward overflow")
	}
	result := p.collect(g, now)
	result["id"], result["order"], result["remain_ad_cnt"] = id, order, 0
	p.Journal.WheelDrawn = true
	return ok(Object{"draw_result": result})
}

// Synthetic callback fixture only. The reference table advertises no SDK
// placements. No external ad service or purchase is involved.
const localAdID = "local_supply"

type adVisit struct {
	Start int64
	Paid  bool
}

func (p *Player) adRows() []Object {
	a := p.Journal.Ad
	if a.Start == 0 {
		return []Object{}
	}
	count, next := 0, int64(0)
	if a.Paid {
		count, next = 1, (p.Journal.Day+1)*daySeconds
	}
	return []Object{{"id": localAdID, "cnt": count, "next_utc": next}}
}

func (p *Player) localAd(path string, f url.Values, now int64) Reply {
	a := &p.Journal.Ad
	if len(p.Stars) < 8 || f.Get("ad_id") != localAdID || a.Paid || now < a.Start {
		return reject("unavailable placement")
	}
	active := a.Start != 0 && now-a.Start < 300
	if path == "/world/WatchAd" {
		if !active {
			a.Start = now
		}
		return ok(Object{"ads": p.adRows(), "achievement": p.goals()})
	}
	if !active || p.AP > 2147483647-5 || p.Gold > 2147483647-100 {
		return reject("no active placement")
	}
	a.Paid = true
	out := p.collect(gift{gold: 100, ap: 5}, now)
	out["user"].(Object)["ap"].(Object)["ap_charge_time"] = p.chargeTime("ap")
	out["ads"] = p.adRows()
	return ok(out)
}
