// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

type Village struct {
	Fishing struct {
		Casts  []castTerms
		Pools  []Object
		Prices []Object
	}
	Blitz   json.RawMessage
	Explore json.RawMessage
}

func monday(now int64) int64 {
	day := now / 86400
	return (day - (day+3)%7) * 86400
}

// Blitz is exported at a fixed Monday. Shift its phase boundaries together,
// preserving the native end-of-interval convention and the weekly ID.
func (v Village) blitz(now int64) Reply {
	var rows Object
	if json.Unmarshal(v.Blitz, &rows) != nil {
		return Reply{14, nil}
	}
	cal, valid := rows["gvg"].(Object)
	if !valid {
		return Reply{14, nil}
	}
	begin := monday(now)
	base, valid := cal["next_gvg_dtm"].(float64)
	if !valid {
		return Reply{14, nil}
	}
	for k, x := range cal {
		if strings.HasSuffix(k, "_dtm") {
			cal[k] = begin + 604800 + int64(x.(float64)-base)
		}
	}
	cal["id"] = time.Unix(begin, 0).UTC().Format("blitz-2006-01-02")
	return ok(rows)
}
func (v Village) arrival(p *Player, path string, f url.Values, who Identity, now int64) Reply {
	switch path {
	case "/fishing/GetRecord", "/fishing/GetInven", "/fishing/Begin", "/fishing/EndWithSell", "/fishing/SellFish":
		return v.fish(p, path, f)
	case "/fishing/GetFishingPool":
		return ok(v.Fishing.Pools)
	case "/fishing/GetPriceRef":
		key := f.Get("fish_id")
		if !f.Has("fish_id") {
			return reject("missing fish filter")
		}
		if key == "" {
			return ok(v.Fishing.Prices)
		}
		for _, row := range v.Fishing.Prices {
			if row["fish_id"] == key {
				return ok([]Object{row})
			}
		}
		return reject("unknown fish")
	case "/explore/GetRef":
		return ok(v.Explore)
	case "/gvg/GetRef":
		return v.blitz(now)
	case "/lobby/GetNotiInfo":
		return p.villageNotices(f, now)
	case "/scheduler/RefreshFuel":
		return ok(Object{"ap": p.AP, "bp": p.BP, "ap_charge_time": p.chargeTime("ap"), "bp_charge_time": p.chargeTime("bp"), "achievement": p.goals()})
	case "/lobby/RefreshUserData":
		return ok(Object{"inst": Object{"ap": p.AP, "ap_charge_time": p.chargeTime("ap"), "gold": p.Gold}, "iap": Object{"iap": 0, "free_iap": p.Free}})
	case "/shop/GetHotDealSummaryList", "/shop/GetHotDealDetail", "/shop/BuyHotDealItem",
		"/shop/GetHotDealRequirement", "/shop/BuyHotDealRequirementItem":
		return p.hotDeal(path, f, now)
	case "/world/GetIapMainIcon", "/shop/IAPAchieveReward":
		return p.sampleOffer(path, f, who.Offer, now)
	case "/mirage/GetInfo":
		switch f.Get("reset") {
		case "", "0", "false", "f":
		default:
			return reject("no mirage run")
		}
		return ok(Object{"entry": []Object{}, "inst_base": Object{"bg_res": "", "dlg_begin": "", "dlg_end": "", "new_record": 0, "floor": 0, "stair": 0, "state": 0, "deck": []int{}, "tier_percent": 0, "highest": 0, "revive_price": 0, "begin_ltime": 0},
			"inst_enemy": []Object{}, "ref_stair": Object{"res_prefix": "", "res_postfix_list": []string{}, "list": []Object{}},
			"ref_hero": Object{"bonus": 0, "end_ltime": monday(now) + 604800, "cur": []Object{}, "next": []Object{}}})
	}
	if strings.HasPrefix(path, "/guild/") || path == "/lobby/GetGuildInfo" {
		return p.guild(path, f, now)
	}
	return p.route(path, f, who, now)
}
func guildless() Object {
	return Object{"guild_id": 0, "newbie": 0, "role": 0, "status": 0, "contribution": 0}
}
