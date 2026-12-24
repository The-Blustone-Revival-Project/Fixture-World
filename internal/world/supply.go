// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/url"
)

const daySeconds = 86400

var fuelIDs = [...]string{"local_fuel_0", "local_fuel_1"}

// Counters advance on an actual supply visit. Missing a day never invents a claim.
type Calendar struct {
	PlatformVIP                                     *uint32 `json:"-"`
	QuizPage                                        int
	QuizClaimed                                     bool
	GiftXP                                          int `json:"-"` // Local captain projection only.
	BoxID                                           int
	BoxExpires                                      int64
	BoxOpened                                       bool
	Day                                             int64
	Visits                                          int
	CompletedLoginDays                              int
	Newbie, Attend, Progress, Login                 int
	Fuel                                            [2]int64
	WelcomeClaimed, AttendanceClaimed, LoginClaimed bool
	ParcelID                                        int
	Expires                                         int64
	Collected                                       bool
}

func (c Calendar) veteranXP() int {
	if c.PlatformVIP != nil {
		return int(*c.PlatformVIP)
	}
	return (c.CompletedLoginDays+c.Login)*20 + c.GiftXP
}
func (c Calendar) valid() bool {
	if c.QuizPage < 0 || c.QuizPage > 9999 {
		return false
	}
	if c.BoxID < 0 || c.BoxID == 0 && (c.BoxExpires != 0 || c.BoxOpened) || c.BoxID != 0 && (c.BoxExpires <= 0 || c.BoxID == c.ParcelID) {
		return false
	}
	return c.Visits >= 0 && c.Newbie >= 0 && c.Newbie <= min(7, c.Visits) && c.Attend >= 0 && c.Attend <= min(28, c.Visits) && c.Login >= 0 && c.Login <= min(28, c.Visits) && c.Progress >= 0 && c.Progress <= c.Attend/7
}

const quizManda = 2

// Four visible digits on the Supply Depot puzzle. The game displays them
// around an arrow and the player enters them using the shuffled keypad.
func (p *Player) quizDigits() string {
	if len(p.Stars) < 10 || p.Supply.QuizClaimed {
		return ""
	}
	return fmt.Sprintf("%04d", (int(p.PVID%10000)*137+1839+p.Supply.QuizPage*3571)%10000)
}

func (p *Player) supplyQuiz(path string, f url.Values, now int64) Reply {
	key := p.quizDigits()
	if key == "" {
		return reject("no supply puzzle")
	}
	if path == "/world/RefreshPMKey" {
		if f.Has("tried_key") || p.Supply.QuizPage == 9999 {
			return reject("refresh unavailable")
		}
		p.Supply.QuizPage++
		return ok(Object{"pm_key": p.quizDigits()})
	}
	if f.Get("tried_key") != key || p.Free > 2147483647-quizManda {
		return reject("invalid puzzle answer")
	}
	p.Supply.QuizClaimed = true
	out := p.collect(gift{free: quizManda}, now)
	out["pm_key"] = ""
	return ok(out)
}

func (c *Calendar) visit(now int64) {
	day := now / daySeconds
	if c.Visits == 0 || day > c.Day {
		if c.Visits > 0 && c.Visits%28 == 0 {
			c.CompletedLoginDays += c.Login
			c.Attend, c.Progress, c.Login = 0, 0, 0
		}
		c.Visits++
		c.Day = day
		c.Fuel = [2]int64{}
		c.WelcomeClaimed, c.AttendanceClaimed, c.LoginClaimed = false, false, false
	}
}

type gift struct {
	gold, ap, free int
	hunter         string
}

var welcome = [...]gift{{gold: 500}, {ap: 20}, {gold: 750}, {free: 10}, {ap: 30}, {gold: 1000}, {hunter: "001"}}
var regular = gift{gold: 100}
var weekly = gift{free: 10}
var loginGift = gift{free: 5}
var fuelGift = gift{ap: 20}

var summitPool = [...]gift{{gold: 750}, {ap: 30}, {free: 5}}

func (g gift) preview() Object {
	return Object{"gold": g.gold, "ap": g.ap, "bp": 0, "vip_exp": 0, "honor": 0, "paid_iap": 0, "free_iap": g.free, "item_list": "[]", "card_list": "[]", "skin_list": "[]"}
}

func (p *Player) openBox(path string, f url.Values, now int64) Reply {
	if path == "/random_box/RewardList" {
		if f.Get("pool_id") != "local_summit" || f.Has("special_inst_id") {
			return reject("unknown box pool")
		}
		rows := []Object{}
		for _, g := range summitPool {
			rows = append(rows, g.preview())
		}
		return ok(Object{"reward_list": rows})
	}
	c := &p.Supply
	id, valid := number(f, "special_inst_id")
	if !valid || id == 0 || id != c.BoxID || c.BoxOpened || now >= c.BoxExpires || f.Has("pool_id") {
		return reject("no available box")
	}
	// Stable for a given owner and box even if the transaction is retried.
	rng := rand.New(rand.NewPCG(uint64(p.PVID), uint64(id)))
	g := summitPool[rng.IntN(len(summitPool))]
	if p.AP > 2147483647-g.ap || p.Gold > 2147483647-g.gold || p.Free > 2147483647-g.free {
		return reject("reward overflow")
	}
	c.BoxOpened = true
	return ok(Object{"reward_list": []Object{p.collect(g, now)}})
}

func (g gift) reference(day int) Object {
	cards := "[]"
	if g.hunter != "" {
		cards = `[{"id":"` + g.hunter + `","qty":1}]`
	}
	return Object{"target_cnt": day, "ap": g.ap, "bp": 0, "gold": g.gold, "group_exp": 0, "vip_exp": 0, "free_iap": g.free, "iap": 0, "item_list": "[]", "card_list": cards}
}

func supplyReference() Object {
	var newbie, attend, progress, login, activity []Object
	for i, g := range welcome {
		newbie = append(newbie, g.reference(i+1))
	}
	for i := 1; i <= 28; i++ {
		r := regular.reference(i)
		r["type"] = 1
		attend = append(attend, r)
		login = append(login, loginGift.reference(i))
		if i%7 == 0 {
			progress = append(progress, weekly.reference(i))
		}
	}
	for _, id := range fuelIDs {
		r := fuelGift.reference(0)
		r["id"], r["start_time"], r["end_time"] = id, "00:00", "23:59"
		activity = append(activity, r)
	}
	return Object{"attend_newbie": newbie, "attend": attend, "attend_progress": progress, "login_bonus": login, "activity": activity}
}

func history(n, step int) []Object {
	rows := make([]Object, n)
	for i := range rows {
		rows[i] = Object{"offer_target_cnt": (i + 1) * step}
	}
	return rows
}
func (c Calendar) bonus() Object {
	log := make([]int, c.Login)
	for i := range log {
		log[i] = i + 1
	}
	return Object{"cur_value": offer(c.Login, c.LoginClaimed, (c.Visits-1)%28+1), "cycle": (c.Visits-1)/28 + 1, "cycle_log": log}
}
func offer(count int, claimed bool, limit int) int {
	if claimed {
		return count
	}
	return min(limit, count+1)
}
func (c Calendar) attendance() Object {
	return Object{"attend_inst": Object{"type": Object{"cur": 1}, "offer_target_cnt": Object{"cur": offer(c.Attend, c.AttendanceClaimed, (c.Visits-1)%28+1)}},
		"attend_log": history(c.Attend, 1), "progress_cnt": c.Attend, "progress_log": history(c.Progress, 7),
		"attend_newbie_inst": Object{"offer_target_cnt": Object{"cur": offer(c.Newbie, c.WelcomeClaimed, min(7, c.Visits))}}, "attend_newbie_log": history(c.Newbie, 1)}
}
func (c Calendar) specials(now int64) []Object {
	rows := c.welcomeParcel(now)
	if c.BoxID != 0 && !c.BoxOpened && now < c.BoxExpires {
		rows = append(rows, Object{"id": c.BoxID, "expire_date": c.BoxExpires, "npc_id": "N001", "title": "Summit supplies",
			"gold": 0, "ap": 0, "bp": 0, "honor": 0, "free_iap": 0, "iap": 0, "user_exp": 0, "vip_exp": 0,
			"is_skin_duplicate": 0, "str_id": "", "str_param": "", "item_list": `[{"id":"local_summit_box","qty":1}]`,
			"card_list": "[]", "gem_list": "[]", "skin_list": "[]"})
	}
	return rows
}
func (c Calendar) welcomeParcel(now int64) []Object {
	if c.ParcelID == 0 || c.Collected || now >= c.Expires {
		return []Object{}
	}
	return []Object{{"id": c.ParcelID, "expire_date": c.Expires, "npc_id": "N001", "title": "Supply Depot welcome", "gold": 250, "ap": 0, "bp": 0, "honor": 0, "free_iap": 0, "iap": 0, "user_exp": 0, "vip_exp": 0, "is_skin_duplicate": 0, "str_id": "", "str_param": "", "item_list": "[]", "card_list": "[]", "gem_list": "[]", "skin_list": "[]"}}
}
func (c Calendar) activities(now int64) Object {
	rows := []Object{}
	next := (c.Day + 1) * daySeconds
	for i, id := range fuelIDs {
		status := 1
		if c.Fuel[i] != 0 {
			status = 2
		} else if i == 1 {
			if c.Fuel[0] == 0 {
				status = 0
			} else if ready := c.Fuel[0] + 6*3600; now < ready {
				status = 0
				next = min(next, ready)
			}
		}
		rows = append(rows, Object{"id": id, "status": status})
	}
	return Object{"activity": rows, "activity_refresh_utc": next, "special": c.specials(now)}
}
func (p *Player) manda(previous int) Object {
	return Object{"prev": 0, "cur": 0, "paid": pair(0, 0), "free": pair(previous, p.Free), "iap_qty": 0, "free_iap_qty": p.Free}
}

func (p *Player) collect(g gift, now int64) Object {
	u := p.rewardUser(g.gold, 0, g.ap)
	u["free_iap"] = pair(p.Free, p.Free+g.free)
	p.Free += g.free
	u["free_iap_qty"] = p.Free
	u["iap"] = p.manda(p.Free - g.free)
	u["vip_exp"], u["card_inven_max"] = pair(p.Supply.veteranXP(), p.Supply.veteranXP()), pair(100, 100)
	cards := []Object{}
	if g.hunter != "" {
		id := p.issue(g.hunter, 1, 0, now)
		cards = append(cards, p.card(id).wire())
	}
	return Object{"user": u, "item": []Object{}, "card": cards, "achievement": []Object{}}
}

func (p *Player) supply(path string, f url.Values, now int64) Reply {
	c := &p.Supply
	c.visit(now)
	if now/daySeconds < c.Day {
		return reject("supply clock moved backwards")
	}
	switch path {
	case "/lobby/V2_GetSupplyInst":
		out := c.activities(now)
		out["attend"], out["login_bonus"] = c.attendance(), c.bonus()
		return ok(out)
	case "/supply/Refresh":
		return ok(c.activities(now))
	case "/supply/RefreshSpecialList":
		return ok(Object{"special": c.specials(now), "gacha_specific": []Object{}})
	case "/supply/SpecialListReward":
		var ids []int
		if json.Unmarshal([]byte(f.Get("id_list")), &ids) != nil || len(ids) != 1 || ids[0] != c.ParcelID || len(c.welcomeParcel(now)) != 1 {
			return reject("invalid parcel list")
		}
		c.Collected = true
		out := p.collect(gift{gold: 250}, now)
		out["target_inst_id"], out["gem"], out["skin"] = ids, []Object{}, []Object{}
		return ok(out)
	case "/supply/ActivityReward":
		for i, row := range c.activities(now)["activity"].([]Object) {
			if f.Get("id") == row["id"] && row["status"] == 1 {
				c.Fuel[i] = now
				row["status"] = 2
				out := p.collect(fuelGift, now)
				out["target_inst"] = row
				out["special"] = c.specials(now)
				return ok(out)
			}
		}
		return reject("fuel unavailable")
	}
	key := "offer_target_cnt"
	if path == "/supply/LoginBonusReward" {
		key = "target_cnt"
	}
	day, valid := number(f, key)
	if !valid || day < 1 || day > 28 {
		return reject("invalid calendar target")
	}
	cycleDay := (c.Visits-1)%28 + 1
	switch path {
	case "/supply/LoginBonusNewbieReward":
		if c.WelcomeClaimed || day > len(welcome) || day > c.Visits || day != c.Newbie+1 {
			return reject("welcome unavailable")
		}
		g := welcome[day-1]
		if g.hunter != "" && len(p.Cards) >= 100 {
			return reject("inventory full")
		}
		c.Newbie++
		c.WelcomeClaimed = true
		out := p.collect(g, now)
		out["attend_newbie"] = Object{"offer_target_cnt": day}
		return ok(out)
	case "/supply/AttendReward":
		if c.AttendanceClaimed || day != c.Attend+1 || day > cycleDay {
			return reject("attendance unavailable")
		}
		c.Attend++
		c.AttendanceClaimed = true
		out := p.collect(regular, now)
		out["attend"] = Object{"offer_target_cnt": day, "progress_cnt": day}
		return ok(out)
	case "/supply/AttendProgressReward":
		if day != (c.Progress+1)*7 || day > c.Attend || f.Get("card_ref_id") != "" {
			return reject("weekly reward unavailable")
		}
		c.Progress++
		out := p.collect(weekly, now)
		out["progress_cnt"] = day
		return ok(out)
	case "/supply/LoginBonusReward":
		if c.LoginClaimed || day != c.Login+1 || day > cycleDay {
			return reject("bonus unavailable")
		}
		c.Login++
		c.LoginClaimed = true
		reward := p.collect(loginGift, now)
		if c.PlatformVIP == nil {
			reward["user"].(Object)["vip_exp"] = pair(c.veteranXP()-20, c.veteranXP())
		}
		out := Object{"reward": reward, "inst": c.bonus()}
		maps.Copy(out, p.quests())
		return ok(out)
	}
	return reject("unknown supply")
}
