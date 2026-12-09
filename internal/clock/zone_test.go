package clock

import (
	"testing"
	"time"
)

// The instants each TZRule case reads.
var (
	ruleWinter = time.Date(2026, 2, 9, 20, 0, 0, 0, time.UTC)
	ruleSummer = time.Date(2026, 7, 1, 3, 0, 0, 0, time.UTC)
)

// If TZRule read a rule as UTC, dropped its daylight saving part or took its offset's sign the
// ISO 8601 way round, a case here goes red. Each want is what python3 3.14.7 printed for
// datetime.astimezone() of the same instant under the same TZ, on macOS, 2026-12-08:
//
//	TZ=JST-9 python3 -c 'import datetime as d; print(d.datetime(2026,2,9,20,tzinfo=d.timezone.utc).astimezone().isoformat())'
func TestTZRuleAgainstPython(t *testing.T) {
	for _, c := range []struct {
		tz             string
		winter, summer string
	}{
		{"JST-9", "2026-02-10T05:00:00+09:00", "2026-07-01T12:00:00+09:00"},
		{"EST+5", "2026-02-09T15:00:00-05:00", "2026-06-30T22:00:00-05:00"},
		{"EST5EDT", "2026-02-09T15:00:00-05:00", "2026-06-30T23:00:00-04:00"},
		{"EST5EDT,M3.2.0,M11.1.0", "2026-02-09T15:00:00-05:00", "2026-06-30T23:00:00-04:00"},
		{"<+0530>-5:30", "2026-02-10T01:30:00+05:30", "2026-07-01T08:30:00+05:30"},
		{"garbage", "2026-02-09T20:00:00+00:00", "2026-07-01T03:00:00+00:00"},
	} {
		loc, ok := TZRule(c.tz)
		if !ok {
			t.Errorf("TZRule(%q): no zone, want one", c.tz)
			continue
		}
		for _, at := range []struct {
			when time.Time
			want string
		}{{ruleWinter, c.winter}, {ruleSummer, c.summer}} {
			if got := at.when.In(loc).Format("2006-01-02T15:04:05-07:00"); got != at.want {
				t.Errorf("TZ=%s: %v reads as %s, want %s", c.tz, at.when, got, at.want)
			}
		}
	}
	for _, tz := range []string{"", ":JST-9"} {
		if _, ok := TZRule(tz); ok {
			t.Errorf("TZRule(%q) gave a zone, want none: it names no rule", tz)
		}
	}
}

// If UseTZRule stopped setting time.Local where Go fell back to UTC, or replaced a zone Go loaded,
// a local day under TZ=JST-9 would read as UTC's, or a machine's own zone would be lost: this goes red.
func TestUseTZRule(t *testing.T) {
	t.Setenv(tzVar, "JST-9")
	withLocal(t, time.UTC) // Go's fallback is named UTC
	UseTZRule()
	if _, off := ruleWinter.In(time.Local).Zone(); off != 9*60*60 {
		t.Errorf("after a fallback to UTC, TZ=JST-9 gives offset %d, want %d", off, 9*60*60)
	}
	loaded := time.FixedZone("Local", -3*60*60) // a zone Go loaded is named Local
	withLocal(t, loaded)
	UseTZRule()
	if time.Local != loaded {
		t.Errorf("UseTZRule replaced a zone Go loaded with %v", time.Local)
	}
	t.Setenv(tzVar, "")
	withLocal(t, time.UTC)
	UseTZRule()
	if time.Local != time.UTC {
		t.Errorf("with TZ empty, UseTZRule set time.Local to %v, want UTC left as it was", time.Local)
	}
}
