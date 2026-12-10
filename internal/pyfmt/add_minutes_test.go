package pyfmt

import "testing"

// TestAddMinutesMatchesPython pins AddMinutes and DeltaMinutes to what python3 3.14.7 printed under
// TZ=America/New_York, from TZ=America/New_York python3 -c 'import datetime as d; ...' run once: a
// naive hour added across the spring-forward change moves the clock fields only, a negative count
// crosses a day back and an aware time keeps its offset, year 9999's last half hour has no minute
// after it, and a timedelta past 999999999 days either side fails before any addition. It goes red
// if the minutes are added to the instant in place of the clock fields, or if the days are cut
// toward zero in place of down.
func TestAddMinutesMatchesPython(t *testing.T) {
	timeLoad(t)
	for _, c := range []struct {
		in      string
		minutes int
		iso     string
		ts      float64
		err     string
	}{
		{in: "2026-03-08T01:30:00", minutes: 60, iso: "2026-03-08T02:30:00", ts: 1772955000.0},
		{in: "2026-10-31T23:50:00+05:30", minutes: -1450, iso: "2026-10-30T23:40:00+05:30", ts: 1793383800.0},
		{in: "9999-12-31T23:30:00", minutes: 30, err: "date value out of range"},
		{in: "2026-01-01", minutes: 1440 * 1000000000, err: "days=1000000000; must have magnitude <= 999999999"},
		{in: "2026-01-01", minutes: -1440*999999999 - 1, err: "days=-1000000000; must have magnitude <= 999999999"},
	} {
		d, ok := FromISO(c.in)
		if !ok {
			t.Fatalf("FromISO(%q) refused it", c.in)
		}
		got, err := AddMinutes(d, c.minutes)
		if c.err != "" {
			if err == nil || err.Error() != c.err {
				t.Errorf("AddMinutes(%s, %d) gave %v, python3 raised %q", c.in, c.minutes, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("AddMinutes(%s, %d): %v", c.in, c.minutes, err)
		}
		ts, err := Timestamp(got)
		if s := timeISOFormat(got); s != c.iso || err != nil || ts != c.ts {
			t.Errorf("AddMinutes(%s, %d) is %s at %v (%v), python3 %s at %v", c.in, c.minutes, s, ts, err, c.iso, c.ts)
		}
	}
	if err := DeltaMinutes(1440*999999999 + 1439); err != nil {
		t.Errorf("DeltaMinutes at the largest timedelta python3 holds: %v", err)
	}
}
