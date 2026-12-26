// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"encoding/json"
	"errors"
	"time"
)

// SetBlitzMode runs once before serving requests. Both the zero value and
// an unset WORLD_BLITZ_MODE follow the weekly UTC calendar.
func (s *Server) SetBlitzMode(mode string) error {
	switch mode {
	case "", "weekly":
		s.blitz.holdRegistration = false
	case "registration":
		s.blitz.holdRegistration = true
	default:
		return errors.New("WORLD_BLITZ_MODE must be registration or weekly")
	}
	return nil
}

const blitzWeek = 7 * daySeconds

// The client changes phase strictly AFTER each _begin_dtm timestamp.
type blitzCalendar struct {
	ID       string `json:"id"`
	Minimum  int    `json:"min_entry_cnt"`
	Teaser   int64  `json:"teaser_begin_dtm"`
	Register int64  `json:"register_begin_dtm"`
	Match    int64  `json:"matching_begin_dtm"`
	Deploy   int64  `json:"deploy_begin_dtm"`
	Combat   int64  `json:"combat_begin_dtm"`
	Calc     int64  `json:"calc_begin_dtm"`
	Result   int64  `json:"result_begin_dtm"`
	Finish   int64  `json:"finish_dtm"`
	Next     int64  `json:"next_gvg_dtm"`
}

func (t blitzCalendar) validTemplate() bool {
	return t.Minimum == 10 && t.Next > blitzWeek && t.Teaser == t.Next-blitzWeek-1 &&
		t.Teaser < t.Register && t.Register < t.Match && t.Match < t.Deploy &&
		t.Deploy < t.Combat && t.Combat < t.Calc && t.Calc < t.Result &&
		t.Result < t.Finish && t.Finish < t.Next
}

// Both GetRef and server-side gates use this calendar. The client needs a
// real, ordered set of dates for its countdown. In registration mode each
// refresh extends the horizon without changing the event or starting a match.
func (b *blitzRules) calendar(now int64) blitzCalendar {
	t := b.phases
	start := monday(now)
	early := start + blitzWeek - t.Next
	late := early
	if b.holdRegistration {
		t.ID = "blitz-open"
		// Keep the original opening if it is already in the past.
		// This also keeps older entry timestamps within the event.
		early = min(0, early-2*blitzWeek)
		late += 4 * blitzWeek
	} else {
		t.ID = time.Unix(start, 0).UTC().Format("blitz-2006-01-02")
	}
	t.Teaser += early
	t.Register += early
	t.Match += late
	t.Deploy += late
	t.Combat += late
	t.Calc += late
	t.Result += late
	t.Finish += late
	t.Next += late
	return t
}

func (s *Server) window(now int64) (int64, int64) {
	t := s.blitz.calendar(now)
	return t.Register + 1, t.Match + 1
}

func (b *blitzRules) phase(now int64) int {
	t := b.calendar(now)
	for i, boundary := range [...]int64{t.Teaser, t.Register, t.Match, t.Deploy, t.Combat, t.Calc, t.Result, t.Finish, t.Next} {
		if now <= boundary {
			return i
		}
	}
	return 9
}

func (b *blitzRules) reference(now int64) Reply {
	var rows Object
	if json.Unmarshal(b.raw, &rows) != nil {
		return Reply{14, nil}
	}
	rows["gvg"] = b.calendar(now)
	return ok(rows)
}
