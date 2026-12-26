// SPDX-License-Identifier: GPL-3.0-only
package world

import (
	"context"
	"testing"
	"time"
)

func TestActivityLocalClockAcrossUTCMidnight(t *testing.T) {
	s := server(t, ":memory:")
	const uid = 708
	const midnight = int64(1800000000 / daySeconds * daySeconds)
	now := midnight - 3600 // 08:00 in Tokyo, still the previous UTC date
	s.Store.now = func() time.Time { return time.Unix(now, 0) }
	clock := &activityClock{Offset: 9 * 3600}
	for i := range clock.Ends {
		clock.Ends[i] = now + int64(i)*4*3600
	}
	validate := s.Validate
	s.Validate = func(ctx context.Context, id uint32, otp string) (Identity, error) {
		who, e := validate(ctx, id, otp)
		who.Clock, who.Country = clock, "CA"
		return who, e
	}
	extra := call(t, s, "/reference/GetExtra", uid, 1).(Object)
	for _, k := range []string{"server_utc", "utc_0", "server_timestamp"} {
		if extra[k] != float64(now) {
			t.Fatalf("shifted %s", k)
		}
	}
	if extra["local_time"] != float64(midnight+8*3600) {
		t.Fatal("wrong local gauge")
	}
	state := call(t, s, "/lobby/V2_GetSupplyInst", uid, 1).(Object)
	if state["activity_refresh_utc"] != float64(midnight+3*3600) {
		t.Fatal("refresh must be an absolute instant")
	}
	call(t, s, activityClaim, uid, 1, "id", "local_fuel_0")
	now = midnight
	call(t, s, activityClaim, uid, 2001, "id", "local_fuel_0")
	now = midnight + 3*3600
	call(t, s, activityClaim, uid, 1, "id", "local_fuel_1")
	now = clock.Ends[4]
	call(t, s, "/supply/Refresh", uid, 6) // previous-day context is no longer usable
	for i := range clock.Ends {
		clock.Ends[i] += daySeconds
	}
	now = clock.Ends[0]
	call(t, s, activityClaim, uid, 1, "id", "local_fuel_0")
}

func TestActivityOldSaveAndDateLine(t *testing.T) {
	const day = int64(20500)
	c := Calendar{Visits: 2, Day: day}
	c.Fuel[0] = day*daySeconds + 8*3600
	c.visit(day*daySeconds + 10*3600)
	if c.FuelDay != day || c.Fuel[0] == 0 {
		t.Fatal("lost old UTC claim")
	}
	// Midnight under the old schedule is noon on the same date to the west.
	now := (day + 1) * daySeconds
	c.Clock = &activityClock{Offset: -12 * 3600}
	c.visit(now)
	if c.FuelDay != day || c.Fuel[0] == 0 || c.Visits != 3 {
		t.Fatal("westbound reset or shifted attendance")
	}
	c.visit(now + 12*3600)
	if c.FuelDay != day+1 || c.Fuel[0] != 0 || c.Visits != 3 {
		t.Fatal("local midnight did not reset fuel alone")
	}
}
