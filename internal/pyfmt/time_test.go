package pyfmt

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"
	_ "time/tzdata" // the recorded zone, wherever the test runs
)

// timeRecordedZone is the TZ python3 ran under when testdata/time.json was recorded.
const timeRecordedZone = "America/New_York"

// timeRecording is testdata/time.json: each case's input and what python3 printed for it.
type timeRecording struct {
	Recorded struct{ Python, TZ string }
	ISO      []struct {
		Name, In       string
		OK, Aware      bool
		ISO            string
		Timestamp      *float64
		TimestampError string  `json:"timestamp_error"`
		LocalDate      *string `json:"local_date"`
		LocalDateError string  `json:"local_date_error"`
	} `json:"fromisoformat"`
	Pairs []struct {
		Name, A, B   string
		Compare      *int
		CompareError string   `json:"compare_error"`
		SubSeconds   *float64 `json:"sub_seconds"`
		SubError     string   `json:"sub_error"`
	}
	Stamps []struct {
		Name          string
		TS            string // Python's repr, which ParseFloat reads back exactly, nan and inf too
		Date          *string
		DateError     string `json:"date_error"`
		Datetime      *string
		DatetimeError string `json:"datetime_error"`
	} `json:"fromtimestamp"`
}

// timeStoryCases are the cases the recording must hold, so a re-recording that drops one fails.
var timeStoryCases = []string{
	"Z", "+05:30", "-00:00", "+05:30:15", "naive", "date alone",
	"fraction of 1 digit", "fraction of 2 digits", "fraction of 3 digits", "fraction of 4 digits",
	"fraction of 6 digits", "fraction of 9 digits", "comma fraction", "basic", "hour alone",
	"space for T", "naive in the spring-forward gap", "naive on the first day", "naive in the fall-back repeat",
	"fraction .9999996 cut", "naive where the two roundings differ",
	"aware where the two roundings differ", ".9999996 before local midnight",
}

// timeLoad reads the recording and sets time.Local to the zone it was made in, until the test ends.
func timeLoad(t *testing.T) timeRecording {
	t.Helper()
	b, err := os.ReadFile("testdata/time.json")
	if err != nil {
		t.Fatal(err)
	}
	var r timeRecording
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Recorded.TZ != timeRecordedZone {
		t.Fatalf("time.json was recorded under TZ=%s, want %s", r.Recorded.TZ, timeRecordedZone)
	}
	zone, err := time.LoadLocation(timeRecordedZone)
	if err != nil {
		t.Fatal(err)
	}
	saved := time.Local
	time.Local = zone
	t.Cleanup(func() { time.Local = saved })
	return r
}

// timeISOFormat is t.isoformat() as Python writes it: the clock fields, microseconds only when not
// zero, and an aware time's offset with its seconds, and their fraction, only when not zero.
func timeISOFormat(t timeDatetime) string {
	s := timeClockText(t.wall.Format("2006-01-02T15:04:05"), t.wall.Nanosecond())
	if !t.aware {
		return s
	}
	off, sign := t.offset, "+"
	if off < 0 {
		off, sign = -off, "-"
	}
	s += fmt.Sprintf("%s%02d:%02d", sign, int(off.Hours()), int(off.Minutes())%60)
	if rest := off % time.Minute; rest != 0 {
		s += timeClockText(fmt.Sprintf(":%02d", int(rest.Seconds())), int(rest%time.Second))
	}
	return s
}

// timeClockText is text, then the nanoseconds nsec as Python's .ffffff when not zero.
func timeClockText(text string, nsec int) string {
	if us := nsec / int(time.Microsecond); us != 0 {
		return text + fmt.Sprintf(".%06d", us)
	}
	return text
}

func TestTimeRecordingHoldsTheStoryCases(t *testing.T) {
	r := timeLoad(t)
	var names []string
	for _, c := range r.ISO {
		names = append(names, c.Name)
	}
	for _, c := range r.Stamps {
		names = append(names, c.Name)
	}
	for _, want := range timeStoryCases {
		if !slices.Contains(names, want) {
			t.Errorf("testdata/time.json has no case %q", want)
		}
	}
}

func TestTimeFromISO(t *testing.T) {
	r := timeLoad(t)
	t.Logf("recorded with python3 %s under TZ=%s", r.Recorded.Python, r.Recorded.TZ)
	for _, c := range r.ISO {
		t.Run(c.Name, func(t *testing.T) {
			got, ok := timeFromISO(c.In)
			if ok != c.OK {
				t.Fatalf("timeFromISO(%q) read %v, python3 %v", c.In, ok, c.OK)
			}
			if !ok {
				return
			}
			if got.aware != c.Aware {
				t.Errorf("timeFromISO(%q) aware %v, python3 %v", c.In, got.aware, c.Aware)
			}
			if s := timeISOFormat(got); s != c.ISO {
				t.Errorf("timeFromISO(%q) is %s, python3 %s", c.In, s, c.ISO)
			}
			ts, err := timeTimestamp(got)
			var tsText *string
			if c.Timestamp != nil {
				text := strconv.FormatFloat(*c.Timestamp, 'g', -1, 64)
				tsText = &text
			}
			timeCheckResult(t, "timestamp of "+c.In, strconv.FormatFloat(ts, 'g', -1, 64), err, tsText, c.TimestampError)
			day, err := timeLocalDate(got)
			timeCheckResult(t, "local date of "+c.In, day, err, c.LocalDate, c.LocalDateError)
		})
	}
}

func TestTimeCompareAndSub(t *testing.T) {
	r := timeLoad(t)
	for _, c := range r.Pairs {
		t.Run(c.Name, func(t *testing.T) {
			a, okA := timeFromISO(c.A)
			b, okB := timeFromISO(c.B)
			if !okA || !okB {
				t.Fatalf("timeFromISO refused %q or %q", c.A, c.B)
			}
			cmp, err := timeCompare(a, b)
			switch {
			case c.Compare == nil && (err == nil || err.Error() != c.CompareError):
				t.Errorf("compare gave %d, %v; python3 raised %q", cmp, err, c.CompareError)
			case c.Compare != nil && (err != nil || cmp != *c.Compare):
				t.Errorf("compare gave %d, %v; python3 %d", cmp, err, *c.Compare)
			}
			diff, err := timeSub(a, b)
			switch {
			case c.SubSeconds == nil && (err == nil || err.Error() != c.SubError):
				t.Errorf("sub gave %v, %v; python3 raised %q", diff, err, c.SubError)
			case c.SubSeconds != nil && (err != nil || timeTotalSeconds(diff) != *c.SubSeconds):
				t.Errorf("sub gave %v us, %v; python3 %v s", diff, err, *c.SubSeconds)
			}
		})
	}
}

func TestTimeFromTimestamp(t *testing.T) {
	r := timeLoad(t)
	for _, c := range r.Stamps {
		t.Run(c.Name, func(t *testing.T) {
			ts, err := strconv.ParseFloat(c.TS, 64)
			if err != nil {
				t.Fatal(err)
			}
			day, err := timeDateFromTimestamp(ts)
			timeCheckResult(t, "date.fromtimestamp("+c.TS+")", day, err, c.Date, c.DateError)
			dt, err := timeFromTimestamp(ts)
			timeCheckResult(t, "datetime.fromtimestamp("+c.TS+")", timeISOFormat(dt), err, c.Datetime, c.DatetimeError)
		})
	}
}

// timeCheckResult fails t unless got and err are what python3 printed: want, or the error wantErr
// when want is nil.
func timeCheckResult(t *testing.T, call, got string, err error, want *string, wantErr string) {
	t.Helper()
	switch {
	case want == nil && (err == nil || err.Error() != wantErr):
		t.Errorf("%s = %s, %v; python3 raised %q", call, got, err, wantErr)
	case want != nil && (err != nil || got != *want):
		t.Errorf("%s = %s, %v; python3 %s", call, got, err, *want)
	}
}

// TestTimeAddDaysAndDate pins AddDays and Date to what python3 3.14.7 printed under
// TZ=America/New_York, from TZ=America/New_York python3 -c 'import datetime as d; ...' run once:
// a naive day added across the spring-forward change stays on midnight (a 23-hour day), an aware
// time keeps its offset, year 9999's last day has no day after it, and datetime.fromtimestamp's
// date is the day after date.fromtimestamp's just before local midnight.
func TestTimeAddDaysAndDate(t *testing.T) {
	timeLoad(t)
	for _, c := range []struct {
		in, iso string
		ts      float64
		err     string
	}{
		{in: "2026-03-08", iso: "2026-03-09T00:00:00", ts: 1773028800.0},
		{in: "2026-10-31T09:00:00+05:30", iso: "2026-11-01T09:00:00+05:30", ts: 1793503800.0},
		{in: "9999-12-31", err: "date value out of range"},
	} {
		d, ok := FromISO(c.in)
		if !ok {
			t.Fatalf("FromISO(%q) refused it", c.in)
		}
		got, err := AddDays(d, 1)
		if c.err != "" {
			if err == nil || err.Error() != c.err {
				t.Errorf("AddDays(%s, 1) gave %v, python3 raised %q", c.in, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("AddDays(%s, 1): %v", c.in, err)
		}
		ts, err := Timestamp(got)
		if s := timeISOFormat(got); s != c.iso || err != nil || ts != c.ts {
			t.Errorf("AddDays(%s, 1) is %s at %v (%v), python3 %s at %v", c.in, s, ts, err, c.iso, c.ts)
		}
		if day := Date(got); day != c.iso[:len(time.DateOnly)] {
			t.Errorf("Date of %s is %s, python3 %s", c.iso, day, c.iso[:len(time.DateOnly)])
		}
	}
	d, err := FromTimestamp(1793505599.9999996)
	if day := Date(d); err != nil || day != "2026-11-01" {
		t.Errorf("Date(FromTimestamp(1793505599.9999996)) is %s (%v), python3 2026-11-01", day, err)
	}
}
