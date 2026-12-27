package clock

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// failed is the one token either side prints for a call that fails, whatever the error.
const failed = "error"

// compareRecorded is testdata/py/clock.json: what bin/lib/clock.py gave under python3 (the version the
// file names) for each zone and SWARM_DASH_NOW pin, recorded before the Python was retired. A line is
// now() as "%.9f", today() as an ISO date and utc_now() with its microseconds and offset, tabs
// between them, each field the failed token when its call raised.
type compareRecorded struct {
	Zones map[string]map[string]string `json:"zones"`
}

// utcLayout is the Go layout of the recorded utc_now() format. Go truncates to the microsecond
// where Python rounds; no pin here has a fraction finer than that.
const utcLayout = "2006-01-02T15:04:05.000000-0700"

// pythonClock is what clock.py printed under the zone for the pins, a line each, from the recording. It
// fails unless the recording holds exactly these pins.
func pythonClock(t *testing.T, zone string, pins ...string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/py/clock.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec compareRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Zones[zone]) != len(pins) {
		t.Fatalf("testdata/py/clock.json holds %d pins under TZ=%s, the test has %d", len(rec.Zones[zone]), zone, len(pins))
	}
	var b strings.Builder
	for _, pin := range pins {
		line, ok := rec.Zones[zone][pin]
		if !ok {
			t.Fatalf("testdata/py/clock.json has no answer for %s=%q under TZ=%s", pinVar, pin, zone)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// epochSeconds is t as signed epoch seconds to the nanosecond, the digits Python's "%.9f" prints for
// now() when t is that float rounded to the nanosecond.
func epochSeconds(t time.Time) string {
	ns := t.UnixNano()
	sign := ""
	if ns < 0 {
		sign, ns = "-", -ns
	}
	return fmt.Sprintf("%s%d.%09d", sign, ns/int64(time.Second), ns%int64(time.Second))
}

// goClock is what Now, Today and UTCNow give for the pins in time.Local, in the recording's lines.
func goClock(t *testing.T, pins ...string) string {
	t.Helper()
	var b strings.Builder
	for _, pin := range pins {
		t.Setenv(pinVar, pin)
		fields := []string{failed, failed, failed}
		if now, err := Now(); err == nil {
			fields[0] = epochSeconds(now)
		}
		if today, err := Today(); err == nil {
			fields[1] = today.Format(time.DateOnly)
		}
		if utc, err := UTCNow(); err == nil {
			fields[2] = utc.Format(utcLayout)
		}
		b.WriteString(strings.Join(fields, "\t") + "\n")
	}
	return b.String()
}

// sameLines fails on each pin whose line differs between the two outputs, and on outputs whose line
// counts differ.
func sameLines(t *testing.T, zone string, pins []string, goOut, pyOut string) {
	t.Helper()
	if goOut == pyOut {
		return
	}
	g, p := strings.Split(goOut, "\n"), strings.Split(pyOut, "\n")
	if len(g) != len(p) {
		t.Errorf("under TZ=%s, Go printed %d lines and clock.py %d:\nGo:\n%sclock.py:\n%s", zone, len(g), len(p), goOut, pyOut)
		return
	}
	for i := range g {
		if g[i] != p[i] {
			t.Errorf("under TZ=%s with %s=%q:\n  Go       %s\n  clock.py %s", zone, pinVar, pins[i], g[i], p[i])
		}
	}
}

// If Now, Today or UTCNow read a pin other than clock.py's now(), today() or utc_now() does, a line
// here differs. The pins are the ones TestPinParsing says float() reads alike or refuses alike; the
// five forms it pins as different (hex, spaces, Unicode digits, inf, nan) are left out on purpose.
// Etc/GMT-14 is UTC+14 with no DST or history, so the 2023 pins' local day there is the day after
// their UTC day.
func TestCompareParsedPins(t *testing.T) {
	const zone = "Etc/GMT-14"
	pins := []string{
		"1700000000", "+1700000000", "-1.5", "1700000000.25", "1700000000.", ".5", "17E8", "1.7e+9",
		"1_700_000_000", "1_700.5_5",
		"_1700", "1700_", "17__00",
	}
	loc, err := time.LoadLocation(zone) // from time/tzdata, which clock_test.go links in
	if err != nil {
		t.Fatal(err)
	}
	withLocal(t, loc)
	sameLines(t, zone, pins, goClock(t, pins...), pythonClock(t, zone, pins...))
}

// If Today or today() took the UTC day, or either moved a day across a DST change, a line here
// differs. Each instant is a second either side of a 2024 change, or late enough in the local day
// that the UTC day is the next or the one before.
func TestCompareDaysAcrossDST(t *testing.T) {
	for _, c := range []struct {
		zone string
		pins []string
	}{
		// 03-10 01:59:59 EST and 03:00 EDT; 03-10 23:30 EDT is 03-11 in UTC. 11-03 01:30 EDT and
		// 01:30 EST; 11-03 23:30 EST is 11-04 in UTC.
		{"America/New_York", []string{"1710053999", "1710054000", "1710127800", "1730611800", "1730615400", "1730694600"}},
		// 04-07 00:30 AEDT and 02:30 AEST, both 04-06 in UTC; 10-06 01:59:59 AEST and 03:00 AEDT.
		{"Australia/Sydney", []string{"1712410200", "1712421000", "1728143999", "1728144000"}},
		// 09-07 23:59:59 and then 09-08 01:00, the midnight between skipped; 04-06 23:30 twice and
		// then 04-07 00:00, all 04-07 in UTC.
		{"America/Santiago", []string{"1725767999", "1725768000", "1712457000", "1712460600", "1712462400"}},
	} {
		loc, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		withLocal(t, loc)
		sameLines(t, c.zone, c.pins, goClock(t, c.pins...), pythonClock(t, c.zone, c.pins...))
	}
}

// If Today took the UTC day, or a pin outlived its unsetting, a day here differs. With no pin, Today is
// the real clock's day in the local zone, which no recorded date can stand in for. The two zones put
// the local time an hour before and an hour after one midnight, whenever the test runs, so their days
// differ and at most one of them is the UTC day.
func TestUnsetTodayAcrossMidnight(t *testing.T) {
	t.Setenv(pinVar, "1700000000") // a pin to drop, and what puts the variable back after the test
	if err := os.Unsetenv(pinVar); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		local time.Time // what the zone's clocks read at now
		want  time.Time // their day
	}{
		{midnight.Add(-time.Hour), midnight.AddDate(0, 0, -1)},
		{midnight.Add(time.Hour), midnight},
	} {
		withLocal(t, time.FixedZone("local", int(c.local.Sub(now).Seconds())))
		today, err := Today()
		if err != nil {
			t.Fatalf("with %s unset, Today() failed: %v", pinVar, err)
		}
		if !today.Equal(c.want) {
			t.Errorf("with %s unset at %s local time, Today() = %s; want %s",
				pinVar, c.local.Format(time.DateTime), today.Format(time.DateOnly), c.want.Format(time.DateOnly))
		}
	}
}
