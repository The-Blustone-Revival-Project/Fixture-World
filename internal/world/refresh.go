// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/url"
	"strconv"
)

const (
	apInterval = 360
	bpInterval = 1800
)

// Anchors record the beginning of the incomplete charging interval. Unspent
// time at or above the cap cannot be banked for a subsequent battle.
func (p *Player) advanceEnergy(now int64) {
	p.clock = now
	accrue := func(amount *int, capacity int, anchor *int64, interval int64) {
		if *amount >= capacity {
			*anchor = 0
			return
		}
		if *anchor == 0 {
			*anchor = now
			return
		}
		if now <= *anchor {
			return
		}
		ticks := (now - *anchor) / interval
		if ticks >= int64(capacity-*amount) {
			*amount = capacity
			*anchor = 0
			return
		}
		*amount += int(ticks)
		*anchor += ticks * interval
	}
	accrue(&p.AP, p.MaxAP, &p.APAnchor, apInterval)
	accrue(&p.BP, 10, &p.BPAnchor, bpInterval)
}

func (p *Player) chargeTime(resource string) int64 {
	amount, capacity, anchor := p.AP, p.MaxAP, p.APAnchor
	if resource == "bp" {
		amount, capacity, anchor = p.BP, 10, p.BPAnchor
	}
	if amount >= capacity {
		return 0
	}
	if anchor == 0 {
		return p.clock
	}
	return anchor
}

// CSRPlayData::ParseNotiEvent reads four one-byte flags. The defense cursor
// belongs to the requesting client. Polling must not consume its matches.
func (p *Player) villageNotices(f url.Values, now int64) Reply {
	var after, latest int64
	if f.Has("defense_endtime") {
		n, err := strconv.ParseInt(f.Get("defense_endtime"), 10, 64)
		if err != nil || n < 0 {
			return reject("invalid defense cursor")
		}
		after = n
	}
	for _, entry := range p.Club.defenseList() {
		record, _ := entry["defense"].(Object)
		switch v := record["complete_datetime"].(type) {
		case int64:
			latest = max(latest, v)
		case float64:
			latest = max(latest, int64(v))
		}
	}
	flag := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	ready := p.dispatchActive() && (p.Dispatch.Finished > 0 || p.Dispatch.Ends <= now)
	return ok(Object{"find": flag(p.Search.Retry != "" && p.Search.Day == now/daySeconds),
		"complete": flag(ready), "defense_records": flag(latest > after), "defense_endtime": latest,
		"supply_special": flag(len(p.Supply.specials(now)) > 0), "notice": []Object{}, "popup": []Object{}})
}
