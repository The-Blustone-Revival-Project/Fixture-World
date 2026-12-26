// SPDX-License-Identifier: GPL-3.0-only
package world

import "slices"

const (
	lastMirageFloor = 250
	mirageTeamSize  = 5
	fullMirageHP    = 10000
	mirageWeek      = 7 * daySeconds
)

// These values are fixture tuning. Keep them separate from the client's
// board layout and the rules for re-entry, claiming and carrying damage.
const (
	powerPerFloor     = 75
	firstBalance      = 5000
	balancePerFloor   = 40
	balancePerStage   = 100
	floorsPerRank     = 80
	activeHunterBonus = 1500 // 15% in the client's ten-thousandths
	goldPerStair      = 100
	fragmentsPerChest = 500
	fragmentsPerFloor = 5
)

// In order of increasing depth. Changing combat tuning must never change
// the number of battles in an existing attempt.
func mirageStairs(floor int) int {
	switch {
	case floor <= 20:
		return 3
	case floor <= 40:
		return 6
	default:
		return 9
	}
}

// The client supplies the stage number and final label. A zero grade
// selects empty resource suffixes and leaves the center of the row blank.
func stairGrade(stair, count int) int {
	if stair == count {
		return 3 // gold
	}
	if stair%3 == 0 {
		return 2 // silver
	}
	return 1 // bronze
}

// Both rotation lists are independent. The first two bonus cohorts follow
// an archived Current Tips screen. Their calendar and the rest are modeled.
var activeHunters = [...][4]string{
	{"001", "003", "002", "004"},
	{"008", "005", "021", "006"},
	{"015", "013", "017", "019"},
	{"020", "012", "007", "014"},
}

func mirageHeroes(now int64, clock Calendar) Object {
	start := monday(now)
	i := start / mirageWeek % int64(len(activeHunters))
	return Object{"cur": activeHunters[i], "next": activeHunters[(i+1)%int64(len(activeHunters))],
		"bonus": activeHunterBonus, "end_ltime": clock.localTime(start + mirageWeek)}
}

// Each row is an ordered five-hunter encounter. Starting on a different
// row each floor and week gives every nine-stage floor all nine teams.
// Never use the current time here. Positions correspond to saved HP slots.
var mirageTeams = [...][mirageTeamSize]string{
	{"004", "002", "003", "001", "008"},
	{"006", "005", "021", "014", "007"},
	{"013", "016", "018", "019", "015"},
	{"022", "011", "023", "020", "017"},
	{"025", "024", "001", "007", "003"},
	{"008", "012", "005", "021", "006"},
	{"015", "014", "020", "002", "022"},
	{"017", "018", "004", "013", "023"},
	{"001", "024", "016", "011", "008"},
}

func (m Mirage) team() [mirageTeamSize]string {
	index := monday(m.Began)/mirageWeek + int64(m.Floor-1) + int64(m.Stair-1)
	return mirageTeams[index%int64(len(mirageTeams))]
}

type mirageRef struct {
	Background string   `json:"bg_res"`
	Prefix     string   `json:"res_prefix"`
	Suffix     []string `json:"res_postfix_list"`
}

func (r mirageRef) valid(s *Server) bool {
	if r.Background == "" || r.Prefix == "" || len(r.Suffix) == 0 {
		return false
	}
	if _, ok := s.itemPrices["EM02"]; !ok {
		return false
	}
	for _, team := range mirageTeams {
		for i, id := range team {
			if slices.Contains(team[:i], id) {
				return false
			}
			for rank := 3; rank <= 5; rank++ {
				if s.strength[hunterRank{id, rank}] == nil {
					return false
				}
			}
		}
	}
	for _, group := range activeHunters {
		for i, id := range group {
			if s.birth[id] == 0 || slices.Contains(group[:i], id) {
				return false
			}
		}
	}
	return true
}

func (r mirageRef) board(floor int) Object {
	count := mirageStairs(floor)
	stairs := make([]Object, count)
	for i := range stairs {
		stairs[i] = Object{"grade": stairGrade(i+1, count), "balance": firstBalance + max(0, floor-1)*balancePerFloor + i*balancePerStage}
	}
	return Object{"res_prefix": r.Prefix, "res_postfix_list": r.Suffix, "list": stairs}
}

func mirageOpponent(id string, rank, hp int) Object {
	return Object{"ref_id": id, "hp_percent": hp, "rank": rank, "rank_up_cnt": 0, "overcome_cnt": 0, "exp": 0,
		"skill_1_level": 1, "skill_2_level": 1, "skill_3_level": 1, "skill_4_level": 0, "skill_5_level": 0}
}

func (m Mirage) enemies() []Object {
	if m.State == 0 {
		return []Object{}
	}
	if len(m.EnemyHP) == 0 {
		// A battle already issued by the original fixture still has one
		// opponent. Finish that encounter before switching formations.
		return []Object{mirageOpponent("003", 3, m.Enemy)}
	}
	rank := min(5, 3+(m.Floor-1)/floorsPerRank)
	enemies := make([]Object, mirageTeamSize)
	for i, id := range m.team() {
		enemies[i] = mirageOpponent(id, rank, m.EnemyHP[i])
	}
	return enemies
}

// Use the strongest five distinct eligible hunters, regardless of the last
// party sent into battle. A player can finish with just one surviving hunter.
// The original score thresholds are unknown. Average combat power supplies
// a repeatable target without charging players for skipped floors.
func (p *Player) mirageRoster(stats hunterStats) (map[string]int, int) {
	best := make(map[string]int)
	power := make(map[string]int)
	for _, c := range p.Cards {
		if isTrainer(c.Ref) {
			continue
		}
		_, cp := stats.projectHunter(c, "", p.Mine.Owned, p.Book)
		prev, ok := best[c.Ref]
		if !ok || cp > power[c.Ref] || cp == power[c.Ref] && c.ID < prev {
			best[c.Ref] = c.ID
			power[c.Ref] = cp
		}
	}
	values := make([]int, 0, len(power))
	for _, cp := range power {
		values = append(values, cp)
	}
	slices.Sort(values)
	values = values[max(0, len(values)-mirageTeamSize):]
	total := 0
	for _, cp := range values {
		total += cp
	}
	target := total / max(1, len(values)) / powerPerFloor
	return best, min(lastMirageFloor, max(1, target))
}

// A clear allows a jump of any size. An incomplete run can only retreat.
// The historical record is deliberately not the starting floor.
func (m Mirage) destination(target int) int {
	if m.Floor == 0 {
		return 1
	}
	if m.State == 0 {
		return min(lastMirageFloor, max(m.Floor+1, target))
	}
	return max(1, min(m.Floor-1, target))
}
