// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// NPC applicants and invitation targets are private to the founding guest.
// Integrated deployments provision frozen portraits at the two primary IDs.
func (p *Player) guildPeer(index uint32) uint32 {
	if p.PVID == index+5 {
		return 7
	}
	return index + 5
}

type charter struct {
	Row                                   guildRow
	Region                                string
	Minimum                               int
	Members                               map[uint32]int
	Applicants, Invited, Rejected, Banned []uint32
}

func (m *Membership) join(now int64) {
	m.Joined, m.InviteAt = now, 0
	m.Serial++
	m.Notice = m.Serial
	m.Read = false
}

func (g *charter) valid() bool {
	if g.Row.ID != 13 || g.Row.Kind < 1 || g.Row.Kind > 2 || g.Members == nil || g.Row.Name == "" || len(g.Region) != 2 || g.Minimum < 0 {
		return false
	}
	seen := map[uint32]bool{}
	for id, role := range g.Members {
		if id < 5 || id > 7 || role < 2 || role > 3 {
			return false
		}
		seen[id] = true
	}
	for _, list := range [][]uint32{g.Applicants, g.Invited, g.Rejected, g.Banned} {
		for _, id := range list {
			if id < 5 || id > 7 || seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	return len(seen) <= 2
}

func (p *Player) charterView(rank int) Object {
	m := &p.Guild
	g := m.Charter
	members := []Object{{"pvid": p.PVID, "role": 1, "newbie": 0, "contribution": m.Contribution, "fc_point": p.Club.Rating}}
	invited := []Object{}
	for i := range uint32(2) {
		id := p.guildPeer(i)
		if role := g.Members[id]; role > 0 {
			members = append(members, Object{"pvid": id, "role": role, "newbie": 0, "contribution": 0, "fc_point": 0})
		}
		if slices.Contains(g.Invited, id) {
			invited = append(invited, Object{"pvid": id})
		}
	}
	return Object{"id": g.Row.ID, "name": g.Row.Name, "type": g.Row.Kind, "region": g.Region, "fc_point_limit": g.Minimum, "emblem_id": g.Row.Emblem, "desc": g.Row.Description, "rank": rank, "member_cnt": len(members), "members": members, "contribution": m.Contribution,
		"gvg_win_cnt": 0, "gvg_inf_win_cnt": 0, "exited": []int{}, "banished": append([]uint32{}, g.Banned...), "rejected": append([]uint32{}, g.Rejected...), "invited_guests": invited}
}

func (p *Player) writeCharter(f url.Values, now int64, found bool, out Object) bool {
	m := &p.Guild
	kind, known := number(f, "type")
	limit, valid := number(f, "fc_point_limit")
	name, desc, emblem, region := strings.TrimSpace(f.Get("name")), f.Get("desc"), f.Get("emblem_id"), f.Get("region")
	if !known || kind < 1 || kind > 2 || !valid || !utf8.ValidString(name+desc) || name == "" || utf8.RuneCountInString(name) > 24 || utf8.RuneCountInString(desc) > 128 || strings.IndexFunc(name+desc, unicode.IsControl) >= 0 || len(region) != 2 || strings.Trim(region, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" || !slices.Contains([]string{"GD_IMG_1", "GD_IMG_2"}, emblem) {
		return false
	}
	for _, row := range guilds {
		if strings.EqualFold(name, row.Name) {
			return false
		}
	}
	if found {
		if !p.done(0, 5) || m.ID != 0 || p.Gold < 50000 {
			return false
		}
		p.Gold -= 50000
		out["user"] = Object{"gold": pair(p.Gold+50000, p.Gold)}
		m.ID = 13
		m.join(now)
		m.Charter = &charter{Members: map[uint32]int{}, Applicants: []uint32{p.guildPeer(0)}}
	} else {
		if m.Charter == nil {
			return false
		}
		cost := 0
		if m.Charter.Row.Name != name {
			cost += 50
		}
		if m.Charter.Row.Emblem != emblem {
			cost += 25
		}
		if p.Free < cost {
			return false
		}
		p.Free -= cost
		out["user"] = Object{"iap": p.manda(p.Free + cost)}
	}
	g := m.Charter
	g.Region, g.Minimum = region, limit
	g.Row = guildRow{ID: 13, Kind: kind, Name: name, Emblem: emblem, Description: desc}
	return true
}

func (p *Player) manageGuild(path string, f url.Values, now int64, out Object) bool {
	m := &p.Guild
	g := m.Charter
	out["achievement"] = []Object{}
	switch path {
	case "/guild/Found", "/guild/Update":
		return p.writeCharter(f, now, path == "/guild/Found", out)
	case "/guild/ConfirmInvitation":
		id, valid := number(f, "guild_id")
		agree := f.Get("agreed")
		if !valid || id != 12 || m.ID != id || m.Joined != 0 || m.InviteAt == 0 || now < m.InviteAt || agree != "0" && agree != "1" {
			return false
		}
		if agree == "1" {
			m.join(now)
		} else {
			m.ID, m.Notice, m.InviteAt = 0, 0, 0
		}
		return true
	case "/guild/GetApplicants":
		if m.Joined == 0 {
			return false
		}
		if g == nil {
			out["applicants"] = []Object{}
			return true
		}
	}
	if g == nil {
		return false
	}
	target, valid := number(f, "target_pvid")
	id := uint32(target)
	if path != "/guild/GetApplicants" && (!valid || id != p.guildPeer(0) && id != p.guildPeer(1)) {
		return false
	}
	switch path {
	case "/guild/ConfirmApplication":
		index := slices.Index(g.Applicants, id)
		granted := f.Get("granted")
		if index < 0 || granted != "1" && granted != "0" {
			return false
		}
		g.Applicants = slices.Delete(g.Applicants, index, index+1)
		if granted == "1" {
			g.Members[id] = 3
		} else {
			g.Rejected = append(g.Rejected, id)
		}
	case "/guild/Invite":
		if g.Members[id] != 0 || slices.Contains(g.Applicants, id) || slices.Contains(g.Invited, id) || slices.Contains(g.Banned, id) || slices.Contains(g.Rejected, id) {
			return false
		}
		g.Invited = append(g.Invited, id)
	case "/guild/Banish":
		if g.Members[id] == 0 {
			return false
		}
		delete(g.Members, id)
		g.Banned = append(g.Banned, id)
	case "/guild/Appoint":
		role, parsed := number(f, "role")
		if !parsed || role < 2 || role > 3 || g.Members[id] == 0 {
			return false
		}
		g.Members[id] = role
	case "/guild/GetApplicants":
	default:
		return false
	}
	applicants := []Object{}
	for _, peer := range g.Applicants {
		applicants = append(applicants, Object{"pvid": peer, "desc": "I can help with expeditions.", "applied": m.Joined, "fc_point": 0})
	}
	out["applicants"] = applicants
	return true
}

// A private guildmate requests help once per UTC day. Fuel belongs to the
// requester. The supporter earns the published ten contribution points.
func (p *Player) fuelSupport(f url.Values, now int64, give bool, out Object) bool {
	m := &p.Guild
	if m.Joined == 0 {
		return false
	}
	day := now / daySeconds
	if day < m.SupportedDay {
		return false
	}
	rows := []Object{}
	var peer uint32
	if m.Charter == nil {
		peer = p.guildLeader(guilds[m.ID-11])
	} else {
		for i := range uint32(2) {
			if id := p.guildPeer(i); m.Charter.Members[id] != 0 {
				peer = id
				break
			}
		}
	}
	id := int(day)*100 + m.ID
	if give {
		req, valid := number(f, "request_id")
		if peer == 0 || !valid || req != id || m.SupportedDay == day || m.Contribution > 2147483537 {
			return false
		}
		m.SupportedDay = day
		m.Contribution += 10
	}
	if peer != 0 {
		used := 0
		if m.SupportedDay == day {
			used = 1
		}
		rows = append(rows, Object{"pvid": peer, "id": id, "regdate": max(day*daySeconds, m.Joined), "expdate": (day + 1) * daySeconds, "supports": used, "supported": used, "type": 1})
	}
	out["fuel_requests"] = rows
	return true
}
