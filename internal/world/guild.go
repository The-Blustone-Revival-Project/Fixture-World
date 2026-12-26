// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bluestone-fixture-world/internal/npc"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// Guild membership is local to the caller. The two captains use stable PV
// identities. Their hunters and battle stats come from the fixture.
type guildRow struct {
	ID, Kind                          int
	Name, Leader, Emblem, Description string
}

var guilds = []guildRow{
	{11, 1, "Snow Patrol", npc.Aurora, "GD_IMG_1", "Explore the Snowfields together."},
	{12, 2, "North Star", npc.Birch, "GD_IMG_2", "Apply to our expedition team."},
}

type Membership struct {
	Charter                *charter
	InviteAt, SupportedDay int64
	Blitz                  BlitzEntry
	ID                     int
	Joined                 int64
	LastDonation           int64
	LastAmount             int
	Contribution           int
	Claimed                bool
	Notice, Serial         int
	Read                   bool
}

func (g Membership) valid() bool {
	if !g.Blitz.valid(g.Joined) || (g.Charter != nil) != (g.ID == 13) || g.SupportedDay < 0 || g.InviteAt < 0 || g.InviteAt != 0 && (g.ID != 12 || g.Joined != 0) {
		return false
	}
	if g.Serial < 0 || g.Notice < 0 || g.Notice > g.Serial || g.Contribution < 0 || g.Joined < 0 {
		return false
	}
	switch g.ID {
	case 0:
		return g.Joined == 0 && g.Notice == 0
	case 11:
		return g.Joined > 0
	case 12:
		return g.Joined > 0 || g.Notice == 0 || g.InviteAt > 0
	case 13:
		return g.Joined > 0 && g.Charter.valid()
	}
	return false
}
func (g Membership) info() Object {
	out := guildless()
	if g.ID != 0 {
		out["guild_id"], out["status"] = g.ID, 1
	}
	if g.Joined != 0 {
		out["status"], out["role"], out["contribution"] = 3, 3, g.Contribution
		if g.Charter != nil {
			out["role"] = 1
		}
	}
	return out
}

const captainContribution = 100

// Use the same total for the guild screen and for supply eligibility.
// The two seeded guilds have a captain. A player-founded guild starts at zero.
func (g Membership) totalContribution() int {
	if g.Charter == nil {
		return g.Contribution + captainContribution
	}
	return g.Contribution
}

// Existing saves include this capacity increase. It is independent of the
// fuel delivered by Activity Supply.
func (g Membership) capacityBonus() int {
	if g.Joined == 0 {
		return 0
	}
	level := 0
	points := g.totalContribution()
	for _, threshold := range []int{1000, 5000, 10000} {
		if points >= threshold {
			level++
		}
	}
	return level
}
func (p *Player) guildLeader(g guildRow) uint32 {
	if g.ID == 13 {
		return p.PVID
	}
	id := uint32(2)
	if g.ID == 12 {
		id = 3
	}
	if id == p.PVID {
		id = 4
	}
	return id
}

// Both public guilds keep their own ten frozen PV accounts. Membership
// must resolve before the client has fetched (or even joined) a Blitz.
const rangersPerGuild = 10

type guildRanger struct {
	id   uint32
	name string
}

func (p *Player) guildRangers(guild int) []guildRanger {
	if guild != 11 && guild != 12 {
		return nil
	}
	first := npc.FirstRanger + uint32((guild-11)*rangersPerGuild)
	members := make([]guildRanger, rangersPerGuild)
	for i := range members {
		id := first + uint32(i)
		members[i] = guildRanger{id: id, name: npc.Name(id)}
		if id == p.PVID {
			// Only the isolated lab can issue a guest one of the reserved IDs.
			// Its PV contact adapter uses the same alternate portrait ID.
			members[i].id += 100
		}
	}
	return members
}

func (p *Player) rangerGuild(id uint32) int {
	if id < npc.FirstRanger || id > npc.LastRanger+100 {
		return 0
	}
	for _, guild := range guilds {
		if slices.ContainsFunc(p.guildRangers(guild.ID), func(r guildRanger) bool { return r.id == id }) {
			return guild.ID
		}
	}
	return 0
}

func (p *Player) guildView(g guildRow, rank int) Object {
	if g.ID == 13 {
		return p.charterView(rank)
	}
	members := []Object{{"pvid": p.guildLeader(g), "role": 1, "newbie": 0, "fc_point": 0, "contribution": captainContribution}}
	for _, peer := range p.guildRangers(g.ID) {
		members = append(members, Object{"pvid": peer.id, "role": 3, "newbie": 0, "fc_point": 0, "contribution": 0})
	}
	total := captainContribution
	if p.Guild.ID == g.ID && p.Guild.Joined > 0 {
		members = append(members, Object{"pvid": p.PVID, "role": 3, "newbie": 0, "contribution": p.Guild.Contribution, "fc_point": 0})
		total = p.Guild.totalContribution()
	}
	return Object{"id": g.ID, "name": g.Name, "type": g.Kind, "fc_point_limit": 0, "contribution": total, "region": "CA", "emblem_id": g.Emblem, "desc": g.Description,
		"rank": rank, "gvg_win_cnt": 0, "gvg_inf_win_cnt": 0, "member_cnt": len(members), "members": members, "banished": []int{}, "rejected": []int{}, "exited": []int{}, "invited_guests": []Object{}}
}

// RequestInfo puts an encoded list in the singular guild_id form field.
// Zero is an empty affiliation lookup, never a joinable guild ID.
func guildIDs(raw string) ([]uint32, bool) {
	var ids []uint32
	if len(raw) > 2048 || json.Unmarshal([]byte(raw), &ids) != nil || ids == nil || len(ids) > 100 {
		return nil, false
	}
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return nil, false
		}
	}
	return ids, true
}

func (p *Player) guild(path string, f url.Values, now int64) Reply {
	m := &p.Guild
	oldBonus := m.capacityBonus()
	available := guilds
	if m.Charter != nil {
		available = append(slices.Clone(guilds), m.Charter.Row)
	}
	rows := []Object{}
	out := Object{}
	switch path {
	case "/lobby/GetGuildInfo":
		out["chat_option"] = Object{}
	case "/guild/GetRecommendations":
		for i, g := range guilds {
			rows = append(rows, p.guildView(g, i+1))
		}
	case "/guild/GetRanking":
		size, okSize := number(f, "size")
		page, okPage := number(f, "page")
		if !okSize || !okPage || size == 0 || size > 100 {
			return reject("invalid ranking page")
		}
		start := page * size
		for i, g := range available {
			if i >= start && i-start < size {
				rows = append(rows, p.guildView(g, i+1))
			}
		}
		return ok(rows)
	case "/guild/Search":
		keyword := strings.ToLower(strings.TrimSpace(f.Get("keyword")))
		if keyword == "" || len(keyword) > 80 {
			return reject("invalid search")
		}
		for i, g := range available {
			if strings.Contains(strings.ToLower(g.Name), keyword) {
				rows = append(rows, p.guildView(g, i+1))
			}
		}
	case "/guild/GetDetailInfo":
		ids, valid := guildIDs(f.Get("guild_id"))
		if !valid {
			return reject("invalid guild IDs")
		}
		for _, id := range ids {
			for i, g := range available {
				if uint32(g.ID) == id {
					rows = append(rows, p.guildView(g, i+1))
				}
			}
		}
	case "/guild/GetUserGuilds":
		ids, valid := guildIDs(f.Get("target_pvid_list"))
		if !valid || len(ids) == 0 {
			return reject("invalid member IDs")
		}
		for _, id := range ids {
			for i, g := range available {
				if id != p.guildLeader(g) && !(id == p.PVID && m.ID == g.ID && m.Joined != 0) && !(g.ID == 13 && m.Charter.Members[id] > 0) && p.rangerGuild(id) != g.ID {
					continue
				}
				guild := p.guildView(g, i+1)
				row := Object{"pvid": id}
				for _, key := range []string{"id", "name", "type", "fc_point_limit", "contribution", "region", "emblem_id"} {
					row[key] = guild[key]
				}
				rows = append(rows, row)
			}
		}
		return ok(Object{"user_guilds": rows})
	case "/guild/Apply":
		id, valid := number(f, "guild_id")
		if !valid || m.ID != 0 || !p.done(0, 5) || !utf8.ValidString(f.Get("desc")) || len(f.Get("desc")) > 512 {
			return reject("application unavailable")
		}
		for _, g := range guilds {
			if g.ID != id {
				continue
			}
			m.ID = id
			if g.Kind == 1 {
				m.join(now)
			} else {
				// North Star replies privately after the review period.
				m.Read = false
				m.InviteAt = now + 60
			}
		}
		if m.ID == 0 {
			return reject("unknown guild")
		}
	case "/guild/CancelApplication":
		if m.ID == 0 || m.Joined != 0 {
			return reject("no application")
		}
		m.ID, m.InviteAt, m.Notice = 0, 0, 0
	case "/guild/Leave":
		if m.Joined == 0 || m.Charter != nil {
			return reject("not a member")
		}
		m.ID, m.Joined, m.Notice = 0, 0, 0
		m.Blitz = BlitzEntry{}
	case "/guild/GetNotifications", "/guild/ReadNotifications", "/guild/DeleteNotifications":
		if path == "/guild/GetNotifications" && m.InviteAt > 0 && now >= m.InviteAt && m.Notice == 0 && !m.Read {
			m.Serial++
			m.Notice = m.Serial
		}
		if path != "/guild/GetNotifications" {
			ids, valid := guildIDs(f.Get("notification_id"))
			if !valid || len(ids) != 1 || m.Notice == 0 || m.Notice != int(ids[0]) {
				return reject("unknown notification")
			}
			if path == "/guild/ReadNotifications" {
				m.Read = true
			} else {
				m.Notice = 0
				m.Read = true
			}
		}
		notes := []Object{}
		if m.Notice != 0 {
			read := 0
			if m.Read {
				read = 1
			}
			message, stamp := 3, m.Joined
			if m.Joined == 0 {
				message, stamp = 2, m.InviteAt
			}
			notes = append(notes, Object{"id": m.Notice, "guild_id": m.ID, "sender": p.guildLeader(available[m.ID-11]), "message": message, "read": read, "regdate": stamp, "supplement": ""})
		}
		out["guild_notifications"] = notes
	case "/guild/GetChattingLog":
		if m.Joined == 0 {
			return Reply{10232, nil}
		}
		if m.Charter != nil {
			return ok([]Object{})
		}
		g := available[m.ID-11]
		return ok([]Object{{"sent": m.Joined * 1000, "type": 0, "pvid": p.guildLeader(g), "name": g.Leader, "message": "Welcome to " + g.Name + "!"}})
	case "/guild/Donate":
		amount, valid := number(f, "amount")
		if m.Joined == 0 || !valid || amount < 1000 || amount > 100000 || amount%1000 != 0 || amount > p.Gold || m.Contribution > 2147483547-amount/10 {
			return reject("invalid donation")
		}
		// Amount is the only payload. Reject a likely immediate retransmit.
		if now < m.LastDonation || (amount == m.LastAmount && now-m.LastDonation < 5) {
			return reject("duplicate donation")
		}
		m.LastDonation, m.LastAmount = now, amount
		m.Contribution += amount / 10
		p.Gold -= amount
		out["user"] = Object{"gold": pair(p.Gold+amount, p.Gold), "guild_contribution": m.Contribution}
	case "/guild/ReceiveContributionReward":
		// UpdateReawrd polls even on entry by a new, zero-point member.
		if m.Joined == 0 {
			return reject("membership required")
		}
		before := p.Gold
		if !m.Claimed && m.Contribution >= 100 {
			p.Gold += 100
			m.Claimed = true
		}
		out["user"] = Object{"gold": pair(before, p.Gold), "guild_contribution": m.Contribution}
		out["item"], out["card"], out["special"], out["achievement"] = []Object{}, []Object{}, []Object{}, []Object{}
	case "/guild/GetFuelRequests", "/guild/SupportFuel":
		if !p.fuelSupport(f, now, path == "/guild/SupportFuel", out) {
			return reject("fuel request unavailable")
		}
	case "/guild/Found", "/guild/Update", "/guild/GetApplicants", "/guild/ConfirmApplication", "/guild/Invite", "/guild/Appoint", "/guild/Banish", "/guild/ConfirmInvitation":
		if !p.manageGuild(path, f, now, out) {
			return reject("guild action unavailable")
		}
		if m.Charter != nil {
			available = append(slices.Clone(guilds), m.Charter.Row)
		}
	default:
		return Reply{}
	}
	out["my_guild"] = m.info()
	if delta := m.capacityBonus() - oldBonus; delta != 0 {
		p.MaxAP += delta
		user, _ := out["user"].(Object)
		if user == nil {
			user = Object{}
		}
		user["max_ap"] = pair(p.MaxAP-delta, p.MaxAP)
		out["user"] = user
	}
	if len(rows) == 0 && m.ID != 0 && path != "/guild/Search" && path != "/guild/GetDetailInfo" {
		for i, g := range available {
			if g.ID == m.ID {
				rows = append(rows, p.guildView(g, i+1))
			}
		}
	}
	out["guilds"] = rows
	return ok(out)
}
