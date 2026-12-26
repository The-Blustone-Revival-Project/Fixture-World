// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"bluestone-fixture-world/internal/npc"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
	"time"
)

// Compare the distinct wire views the client can cache. In particular, the
// member list it read before confirmation must already contain every defender.
func TestRangerMembership(t *testing.T) {
	for _, home := range []int{11, 12} {
		t.Run(strconv.Itoa(home), func(t *testing.T) {
			s := server(t, ":memory:")
			const uid = 95
			cal := s.blitz.calendar(1800000000)
			now := cal.Teaser + 1
			s.Store.now = func() time.Time { return time.Unix(now, 0) }
			trainedParty(t, s, uid)
			for stage := 6; stage <= 10; stage++ {
				winStage(t, s, uid, stage)
			}
			request := func(path string, args ...string) Object {
				t.Helper()
				return call(t, s, path, uid, 1, args...).(Object)
			}
			details := func() []any {
				return request("/guild/GetDetailInfo", "guild_id", "[11,12]")["guilds"].([]any)
			}
			initial := details()
			if len(initial) != 2 || !reflect.DeepEqual(initial, request("/guild/GetRecommendations")["guilds"]) {
				t.Fatal("guild directory disagrees before application")
			}
			rosters := map[int]map[uint32]bool{}
			ids := make([]uint32, 0, 20)
			for i, v := range initial {
				guild := i + 11
				g := v.(Object)
				members := g["members"].([]any)
				if g["id"] != float64(guild) || g["member_cnt"] != 11.0 || len(members) != 11 || members[0].(Object)["role"] != 1.0 {
					t.Fatalf("guild %d needs a leader and ten Rangers", guild)
				}
				rosters[guild] = map[uint32]bool{}
				for j, m := range members[1:] {
					id := uint32(m.(Object)["pvid"].(float64))
					if id != uint32(810001+10*i+j) || m.(Object)["role"] != 3.0 || npc.Name(id) == "" {
						t.Fatalf("bad Ranger %d in guild %d", id, guild)
					}
					rosters[guild][id] = true
					ids = append(ids, id)
				}
			}
			list, _ := json.Marshal(ids)
			checkProfiles := func() {
				t.Helper()
				affiliations := request("/guild/GetUserGuilds", "target_pvid_list", string(list))["user_guilds"].([]any)
				profiles := call(t, s, "/world/GetUserDetail", uid, 1, "list", string(list)).([]any)
				if len(affiliations) != 20 || len(profiles) != 20 {
					t.Fatal("missing Ranger affiliation or hunter data")
				}
				for i, id := range ids {
					aff, profile := affiliations[i].(Object), profiles[i].(Object)
					if aff["pvid"] != float64(id) || aff["id"] != float64(11+i/10) || profile["pvid"] != float64(id) || profile["ref_id_leader"] != npcRefs[0] {
						t.Fatalf("wrong identity for %d", id)
					}
				}
			}
			checkProfiles()
			g := strconv.Itoa(home)
			request("/guild/Apply", "guild_id", g)
			if home == 12 {
				if !reflect.DeepEqual(initial, details()) {
					t.Fatal("pending applicant changed guilds")
				}
				now += 61
				request("/guild/ConfirmInvitation", "guild_id", g, "agreed", "1")
			}
			joined := details()
			checkMembers := func() {
				t.Helper()
				mine := request("/lobby/GetGuildInfo")["guilds"].([]any)[0].(Object)
				if mine["member_cnt"] != 12.0 || !reflect.DeepEqual(mine, joined[home-11]) || !reflect.DeepEqual(joined, details()) {
					t.Fatalf("membership changed during phase %d", s.blitz.phase(now))
				}
				checkProfiles()
			}
			entries := func() []any { return request("/gvg/GetRegisteredMemberList", "guild_id", g)["list"].([]any) }
			checkMembers()
			now = cal.Register + 1
			request("/gvg/RegisterPending", "guild_id", g)
			if len(entries()) != 0 {
				t.Fatal("preview enrolled the guild")
			}
			checkMembers()
			request("/gvg/RegisterConfirm", "guild_id", g)
			for _, at := range []int64{now, cal.Match + 1, cal.Deploy + 1, cal.Combat + 1, cal.Calc + 1, cal.Result + 1} {
				now = at
				checkMembers()
				rows := entries()
				if len(rows) != 10 || rows[0].(Object)["pvid"] != float64(uid) {
					t.Fatal("wrong entry count or player")
				}
				active := now > cal.Deploy
				participants := map[uint32]bool{}
				power := 0.0
				for i, v := range rows {
					r := v.(Object)
					power += r["total_cp"].(float64)
					if i == 0 {
						continue
					}
					id := uint32(r["pvid"].(float64))
					if !rosters[home][id] || participants[id] || r["nickname"] != npc.Name(id) || (r["defense_point"] == 150.0) != active {
						t.Fatalf("inconsistent entry %d in phase %d", id, s.blitz.phase(now))
					}
					participants[id] = true
				}
				inst := request("/gvg/GetInst")
				if !active {
					if inst["enemy_guild_id"] != 0.0 {
						t.Fatal("early opponent")
					}
					continue
				}
				summary := request("/gvg/GetSummaryInfo")
				if inst["enemy_guild_id"] != float64(23-home) || summary["my"].(Object)["total_cp"] != power {
					t.Fatal("match or power mismatch")
				}
				for _, side := range []struct {
					key, flag string
					guild     int
				}{{"my", "1", home}, {"enemy", "0", 23 - home}} {
					sideSummary := summary[side.key].(Object)
					seen := map[uint32]bool{}
					for i := 0; i < 10; i++ {
						camp := strconv.Itoa(101 + i)
						slots := request("/gvg/GetDefenderList", "camp_id", camp, "is_myguild", side.flag)["camp"].([]any)
						count := 0
						for _, slot := range slots {
							r := slot.(Object)
							id := uint32(r["pvid"].(float64))
							if id == 0 {
								continue
							}
							if seen[id] || !rosters[side.guild][id] || r["nickname"] != npc.Name(id) || side.guild == home && !participants[id] {
								t.Fatalf("invalid defender %d in %s/%s", id, side.key, camp)
							}
							seen[id] = true
							count++
						}
						if sideSummary["camp_status"].(Object)[camp].(Object)["deploy_cnt"] != float64(count) {
							t.Fatal("summary disagrees with defenders", camp)
						}
					}
					if side.guild == home && !reflect.DeepEqual(seen, participants) || side.guild != home && !reflect.DeepEqual(seen, rosters[side.guild]) {
						t.Fatal("missing defenders", side.key)
					}
				}
			}
			mvps := request("/gvg/GetResult")["mvp"].([]any)
			if len(mvps) != 9 {
				t.Fatal("wrong number of ranked defenders")
			}
			for _, m := range mvps {
				id := uint32(m.(Object)["pvid"].(float64))
				if !rosters[home][id] || id == uint32(810010+10*(home-11)) {
					t.Fatal("nonparticipant ranked", id)
				}
			}
			for _, now = range []int64{cal.Finish + 1, cal.Next} {
				checkMembers()
				inst := request("/gvg/GetInst")
				if len(entries()) != 0 || inst["enemy_guild_id"] != 0.0 || inst["user"].(Object)["guild_id"] != 0.0 || len(inst["card_list"].([]any)) != 0 {
					t.Fatal("match survived end")
				}
			}
			request("/guild/Leave")
			if !reflect.DeepEqual(initial, details()) {
				t.Fatal("leaving removed permanent members")
			}
			checkProfiles()
		})
	}
}

func TestOpenBlitzLateEligibility(t *testing.T) {
	s := registrationServer(t, ":memory:")
	now := int64(1800000000)
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	const uid = 91
	trainedParty(t, s, uid)
	call(t, s, "/guild/Apply", uid, 1, "guild_id", "11")
	call(t, s, "/gvg/RegisterConfirm", uid, 1, "guild_id", "11")
	size := func() int {
		return len(call(t, s, "/gvg/GetRegisteredMemberList", uid, 1, "guild_id", "11").(Object)["list"].([]any))
	}
	if size() != 1 {
		t.Fatal("ineligible entry got a field")
	}
	now += 2 * blitzWeek
	for stage := 6; stage <= 10; stage++ {
		winStage(t, s, uid, stage)
	}
	if size() != 10 {
		t.Fatal("early registration stranded after a Monday")
	}
	now += blitzWeek
	if size() != 10 {
		t.Fatal("late eligibility was not preserved")
	}
	ack(t, s, uid, 39, 1, 2001)
	call(t, s, "/gvg/GetSummaryInfo", uid, 2001)
}

func TestRangerGuestCollision(t *testing.T) {
	// Lab-only alternate IDs have to agree with PV's local contact adapter.
	p := &Player{PVID: npc.FirstRanger}
	if p.rangerGuild(p.PVID) != 0 || p.rangerGuild(810101) != 11 || p.rangerGuild(810102) != 0 {
		t.Fatal("collision aliases must be local to the guest")
	}
	if p.guildRangers(13) != nil || p.blitzRangers(11) != nil {
		t.Fatal("unexpected charter membership or automatic enrollment")
	}
	p.Guild = Membership{ID: 11, Blitz: BlitzEntry{Field: &blitzField{}}}
	if first := p.blitzRangers(11)[0]; first.id != 810101 || first.name != "[NPC]Ranger01" {
		t.Fatal("Blitz disagrees with the lab portrait")
	}
}
