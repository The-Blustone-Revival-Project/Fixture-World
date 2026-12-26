// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A guest and two private NPCs make up the local league. No PV user lookup
// may grant access to another guest's party, comments or battle history.
type Club struct {
	Season                      int64
	Attack, Defense             [5]int
	Honor, Wins, Losses, Rating int
	Start, Win, Lose            string
	Next                        int
	Active                      uint32
	Last                        *ClubResult
	Previous                    []Object
	Practice                    []Object
	Pending                     *Standing
}
type Standing struct {
	Season               int64
	Rank, Rating, League int
}

func (p *Player) validClub() bool {
	c := &p.Club
	if c.Season == 0 {
		return c.Active == 0 && c.Attack == [5]int{} && c.Defense == [5]int{}
	}
	return c.Season > 0 && p.formation(c.Attack) && p.formation(c.Defense) && c.Honor >= 0 && c.Wins >= 0 && c.Losses >= 0 && c.Rating >= 0 && c.Next >= 0 && c.Next < 2 && (c.Active == 0 || c.Active == p.guildLeader(guilds[c.Next]))
}
func (c *Club) league() int { return min(6, 1+c.Wins/6) }
func (c *Club) rank() int {
	switch {
	case c.Rating >= 20:
		return 1
	case c.Rating >= 10:
		return 2
	default:
		return 3
	}
}
func (c *Club) profile(id uint32) Object {
	return Object{"pvid": id, "rank": c.rank(), "season_no": c.Season, "weekly_no": 1, "league_level": c.league(), "rating_point": c.Rating, "league_win": min(6, c.Wins-6*(c.league()-1)), "win": c.Wins, "lose": c.Losses, "refresh_datetime": 0, "start_message": c.Start, "win_message": c.Win, "lose_message": c.Lose}
}
func (c *Club) summary(row Object) {
	row["league_level"], row["rating_point"], row["win_message"], row["lose_message"] = c.league(), c.Rating, c.Win, c.Lose
}
func (p *Player) localHunter(id uint32) *Player {
	target := &Player{PVID: id}
	if id != 0 && p.VeteranGiftTo == id {
		target.Supply.GiftXP = 20
	}
	if p.rangerGuild(id) != 0 {
		target.Cards = blitzHunters(id)
		for i, c := range target.Cards {
			target.Deck[i] = c.ID
		}
		target.Leader = target.Deck[0]
		return target
	}
	for i := range uint32(2) {
		if id == p.guildPeer(i) {
			key := 9000000003 + int(i)
			target.Cards = []Card{{ID: key, Ref: []string{"009", "004"}[i], Rank: 1, Registered: 1}}
			target.Deck[0], target.Leader = key, key
			return target
		}
	}
	for i, g := range guilds {
		if p.guildLeader(g) != id {
			continue
		}
		// Reserve IDs outside the guest's allocation space for read-only opponents.
		key := 9000000001 + i
		target.Cards = []Card{{ID: key, Ref: []string{"009", "004"}[i], Rank: 1, Registered: 1}}
		target.Stars = map[string]int{}
		for n := 1; n <= 30-5*i; n++ {
			target.Stars[stageID(n)] = 3
		}
		target.Deck[0], target.Leader = key, key
		target.Club = Club{Season: p.Club.Season, Defense: target.Deck, Attack: target.Deck, Wins: 2 - i, Rating: 10 * (2 - i), Start: "Ready to spar?", Win: "Good match!", Lose: "Well fought!"}
	}
	return target
}
func (p *Player) defender(index int, name string) Object {
	actor := p
	rank := p.Club.rank()
	if index >= 0 {
		g := guilds[index]
		actor, name = p.localHunter(p.guildLeader(g)), g.Leader
		rank = index + 1
		if rank >= p.Club.rank() {
			rank++
		}
	}
	deck := Object{}
	for i, id := range actor.Club.Defense {
		slot := Object{"inst_id": 0}
		if c := actor.card(id); c != nil {
			slot = actor.cardView(c)
		}
		deck[fmt.Sprintf("inst_%d", i+1)] = slot
	}
	profile := actor.Club.profile(actor.PVID)
	profile["rank"] = rank
	return Object{"nickname": name, "thumbnail": actor.card(actor.Leader).Ref, "profile_status": "", "status": 1, "country_code": actor.ProfileCountry, "user_exp": actor.XP, "vip_exp": actor.Supply.veteranXP(), "chain_bonus": []Object{}, "card_book": Object{"atk": 0, "def": 0, "hp": 0, "crt_dmg": 0, "crt_chance": 0}, "battle": profile, "deck": deck, "gem": []Object{}}
}
func (p *Player) standings(name string) []Object {
	rows := make([]Object, 3)
	for i := -1; i < 2; i++ {
		row := p.defender(i, name)
		rows[row["battle"].(Object)["rank"].(int)-1] = row
	}
	return rows
}
func (p *Player) rollSeason(now int64, name string) bool {
	n := (now/daySeconds + 3) / 7
	c := &p.Club
	if n < c.Season {
		return false
	}
	if n == c.Season {
		return true
	}
	if c.Season == 0 {
		c.Attack, c.Defense = p.Deck, p.Deck
		c.Start, c.Win, c.Lose = "Ready to spar?", "Good match!", "Well fought!"
	} else {
		c.Previous = nil
		c.Practice = nil
		c.Pending = nil
		if n == c.Season+1 {
			for _, row := range p.standings(name) {
				b := row["battle"].(Object)
				c.Previous = append(c.Previous, Object{"country": "", "nick": row["nickname"], "point": b["rating_point"], "msg": b["win_message"], "img": row["thumbnail"], "pvid": b["pvid"]})
			}
			if c.Wins > 0 {
				c.Pending = &Standing{c.Season, c.rank(), c.Rating, c.league()}
			}
		}
		c.Active, c.Last, c.Next, c.Rating, c.Wins, c.Losses = 0, nil, 0, 0, 0, 0
	}
	c.Season = n
	return true
}
func (c *Club) season() Object {
	start := (c.Season*7 - 3) * daySeconds
	end := start + 7*daySeconds
	return Object{"season_no": c.Season, "weekly_no": 1, "start_datetime": start, "end_datetime": end, "next_datetime": end, "weekly_start_datetime": start, "weekly_end_datetime": end, "weekly_next_datetime": end}
}
func (c *Club) comment(raw string) bool {
	var edits map[string]string
	if json.Unmarshal([]byte(raw), &edits) != nil || len(edits) == 0 {
		return false
	}
	next := *c
	for key, s := range edits {
		if !utf8.ValidString(s) || strings.TrimSpace(s) == "" || utf8.RuneCountInString(s) > 128 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return false
		}
		switch key {
		case "start_message":
			next.Start = s
		case "win_message":
			next.Win = s
		case "lose_message":
			next.Lose = s
		default:
			return false
		}
	}
	*c = next
	return true
}
func (p *Player) arena(name, path string, f url.Values, now int64) Reply {
	c := &p.Club
	if path == "/arena/Enter" {
		if !p.done(0, 5) || !p.rollSeason(now, name) {
			return reject("Fight Club unavailable")
		}
		reward := 0
		if c.Pending != nil {
			reward = 1
		}
		return ok(Object{"arena": Object{"status": 1, "season": c.season()}, "user": Object{"battle": c.profile(p.PVID), "is_weekly_reward": reward}, "deck": p.deck()})
	}
	if c.Season == 0 {
		return reject("enter Fight Club first")
	}
	switch path {
	case "/arena/GetMyRank":
		return ok(Object{"rank": c.rank()})
	case "/arena/GetGlobalRankList":
		page, a := number(f, "page")
		size, b := number(f, "page_scale")
		if !a || !b || page < 1 || size < 1 || size > 100 {
			return reject("invalid rank page")
		}
		all := p.standings(name)
		start := min(len(all), (page-1)*size)
		return ok(Object{"season_no": c.Season, "list": all[start:min(len(all), start+size)]})
	case "/arena/PrevSeasonRanking":
		return ok(append([]Object{}, c.Previous...))
	case "/arena/GetDefenseList":
		return ok(Object{"arena": Object{"defense_list": c.defenseList()}})
	case "/arena/SaveComment":
		if !c.comment(f.Get("comment_info")) {
			return reject("invalid message")
		}
		return ok(Object{"user": Object{"battle": c.profile(p.PVID)}})
	case "/arena/FindRival", "/arena/RefreshRival":
		out := Object{"refresh_price": clubPrice(), "achievement": []Object{}}
		if path == "/arena/RefreshRival" {
			if c.Active != 0 || f.Get("price_type") != "2" || f.Get("price") != "100" || p.Gold < 100 {
				return reject("refresh unavailable")
			}
			c.Next = 1 - c.Next
			p.Gold -= 100
			out["user"] = Object{"gold": pair(p.Gold+100, p.Gold)}
		}
		out["arena"] = Object{"rival_list": []Object{p.defender(c.Next, name)}, "rival_pvid": p.guildLeader(guilds[c.Next])}
		return ok(out)
	case "/arena/BattleStart":
		return p.clubStart(f)
	case "/arena/BattleComplete":
		return p.clubComplete(f, now)
	case "/arena/WeeklyReward":
		r := c.Pending
		if r == nil {
			return reject("no weekly reward")
		}
		c.Pending = nil
		c.Honor += 50
		return ok(Object{"achievement": []Object{}, "user": Object{"reward": Object{"ranking": r.Rank, "season_no": r.Season, "league_level": r.League, "rating_point": r.Rating, "exp": pair(0, 0), "gold": pair(0, 0), "honor": pair(c.Honor-50, c.Honor), "free_iap": pair(0, 0), "item": []Object{}}}})
	}
	return Reply{}
}
func clubPrice() Object { return Object{"price_type": 2, "price": 100} }
