package quiethours

import (
	"testing"
	"time"
	_ "time/tzdata"
)

var zone = time.FixedZone("test", 2*3600)

func at(day, hour, min int) time.Time { return time.Date(2027, 1, day, hour, min, 0, 0, zone) }

// If At compares start and end without the midnight case (start <= m < end only), 22:00, 00:00 and
// 06:59 of 22:00-07:00 come out outside and this goes red. If the end counted as inside, 07:00 does.
func TestAt(t *testing.T) {
	cases := []struct {
		name, value string
		now         time.Time
		inside      bool
		ended       time.Time
	}{
		{"before start", "22:00-07:00", at(5, 21, 59), false, at(5, 7, 0)},
		{"start is inside", "22:00-07:00", at(5, 22, 0), true, at(5, 7, 0)},
		{"midnight", "22:00-07:00", at(6, 0, 0), true, at(5, 7, 0)},
		{"last minute", "22:00-07:00", at(6, 6, 59), true, at(5, 7, 0)},
		{"end is outside", "22:00-07:00", at(6, 7, 0), false, at(6, 7, 0)},
		{"after the end", "22:00-07:00", at(6, 7, 30), false, at(6, 7, 0)},
		{"one day, inside", "09:00-17:00", at(6, 12, 0), true, at(5, 17, 0)},
		{"one day, after", "09:00-17:00", at(6, 17, 0), false, at(6, 17, 0)},
		{"one day, before", "09:00-17:00", at(6, 8, 59), false, at(5, 17, 0)},
		{"none", "", at(6, 12, 0), false, time.Time{}},
	}
	for _, c := range cases {
		h, err := Parse(c.value)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		inside, ended := h.At(c.now)
		if inside != c.inside || !ended.Equal(c.ended) {
			t.Errorf("%s: At = %v, %v; want %v, %v", c.name, inside, ended, c.inside, c.ended)
		}
	}
}

// If Parse takes a value that is not two-digit HH:MM-HH:MM, or equal ends, this goes red.
func TestParseRefuses(t *testing.T) {
	for _, v := range []string{"22:00", "25:00-07:00", "7:00-8:00", "07:00-07:00", "off", "22:60-07:00", " 22:00-07:00"} {
		if _, err := Parse(v); err == nil {
			t.Errorf("%q loaded; want it refused", v)
		}
	}
}

// If At takes time.Date's first 01:30 of a fall-back night as the last end, it gives 01:30 EDT at
// 02:00 EST, an hour too early, and this goes red. At 01:45 EDT the second 01:30 has not come yet.
func TestAtFallBack(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := Parse("22:00-01:30")
	edt := time.Date(2027, 11, 7, 1, 45, 0, 0, ny) // the first 01:45
	est := edt.Add(time.Hour)                      // the second 01:45, after the second 01:30
	for _, c := range []struct{ now, want time.Time }{
		{edt, edt.Add(-15 * time.Minute)},
		{est, est.Add(-15 * time.Minute)},
		{time.Date(2027, 11, 7, 2, 0, 0, 0, ny), est.Add(-15 * time.Minute)},
	} {
		if _, ended := h.At(c.now); !ended.Equal(c.want) {
			t.Errorf("At(%v) ended %v; want %v", c.now, ended, c.want)
		}
	}
}

// If At's last end misses the first 02:30 of a Berlin fall-back night when time.Date picks the
// second, it gives yesterday's end and this goes red.
func TestAtFallBackBerlin(t *testing.T) {
	be, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := Parse("22:00-02:30")
	cest := time.Date(2027, 10, 31, 0, 30, 0, 0, be).Add(2 * time.Hour) // 02:30 CEST, the first
	if cest.Hour() != 2 || cest.Minute() != 30 {
		t.Fatalf("setup: %v", cest)
	}
	for _, c := range []struct{ now, want time.Time }{
		{cest.Add(15 * time.Minute), cest},                          // 02:45 CEST
		{cest.Add(time.Hour + 15*time.Minute), cest.Add(time.Hour)}, // 02:45 CET
		{cest.Add(2 * time.Hour), cest.Add(time.Hour)},
	} {
		if _, ended := h.At(c.now); !ended.Equal(c.want) {
			t.Errorf("At(%v) ended %v; want %v", c.now, ended, c.want)
		}
	}
}

// If At's last end for an end inside a spring-forward gap is time.Date's moved 03:30 in place of the
// gap's far edge 03:00, At reads outside the hours at 03:15 with yesterday's end, and this goes red.
func TestAtSpringForwardGap(t *testing.T) {
	be, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := Parse("22:00-02:30")
	edge := time.Date(2027, 3, 28, 3, 0, 0, 0, be) // the first instant after the gap
	for _, c := range []struct {
		now    time.Time
		inside bool
		want   time.Time
	}{
		{edge.Add(-time.Minute), true, time.Date(2027, 3, 27, 2, 30, 0, 0, be)},
		{edge.Add(15 * time.Minute), false, edge},
		{edge.Add(30 * time.Minute), false, edge},
	} {
		if inside, ended := h.At(c.now); inside != c.inside || !ended.Equal(c.want) {
			t.Errorf("At(%v) = %v, %v; want %v, %v", c.now, inside, ended, c.inside, c.want)
		}
	}
}

// If a gap end that time.Date moves back before the transition (New York's 02:30, which it makes
// 01:30 EST) takes the zone period's start for the transition, At gives November's and this goes red.
func TestAtSpringForwardGapNewYork(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := Parse("22:00-02:30")
	edge := time.Date(2027, 3, 14, 3, 0, 0, 0, ny)
	for _, now := range []time.Time{edge, edge.Add(15 * time.Minute), edge.Add(30 * time.Minute)} {
		if inside, ended := h.At(now); inside || !ended.Equal(edge) {
			t.Errorf("At(%v) = %v, %v; want false, %v", now, inside, ended, edge)
		}
	}
}

// If At shifts a repeated end by an hour only, Lord Howe's half hour fall-back leaves 01:45 of 22:00-01:45
// at 01:50 with yesterday's end, and this goes red.
func TestAtFallBackLordHowe(t *testing.T) {
	lh, err := time.LoadLocation("Australia/Lord_Howe")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := Parse("22:00-01:45")
	// The hour 01:30-02:00 happens twice: +11:00, then +10:30.
	firstEnd := time.Date(2027, 4, 3, 14, 45, 0, 0, time.UTC).In(lh) // 01:45 +11:00
	secondEnd := firstEnd.Add(30 * time.Minute)                      // 01:45 +10:30
	for _, c := range []struct{ now, want time.Time }{
		{firstEnd.Add(5 * time.Minute), firstEnd},
		{secondEnd.Add(5 * time.Minute), secondEnd},
	} {
		if _, ended := h.At(c.now); !ended.Equal(c.want) {
			t.Errorf("At(%v) ended %v; want %v", c.now, ended, c.want)
		}
	}
}
