package leadfile

import (
	"testing"
	"time"
)

// If StartTime took one locale's form alone, a lead whose row came from a terminal would read as gone to a
// job with no LANG: this goes red. A start it cannot read must say so, never pass as some time.
func TestStartTimeReadsEachLocalesForm(t *testing.T) {
	want := time.Date(2026, 12, 31, 13, 49, 49, 0, time.UTC)
	for _, c := range []struct {
		start string
		want  time.Time
		ok    bool
	}{
		{"Thu Dec 31 13:49:49 2026", want, true},
		{"Thu 31 Dec 13:49:49 2026", want, true},
		{" Fri Jan  1 09:05:00 2027 ", time.Date(2027, 1, 1, 9, 5, 0, 0, time.UTC), true},
		{"Do 31 Dez 13:49:49 2026", time.Time{}, false},
		{NoStart, time.Time{}, false},
		{"", time.Time{}, false},
	} {
		if got, ok := StartTime(c.start); !got.Equal(c.want) || ok != c.ok {
			t.Errorf("StartTime(%q) = %v, %v; want %v, %v", c.start, got, ok, c.want, c.ok)
		}
	}
}
