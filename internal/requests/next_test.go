package requests

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// If a line lost a request's id, age or standing mark, named an ended one or told a request's words, or an error
// gave no line or more than one, this goes red.
func TestNextLines(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	all := []Request{
		{ID: 1, Line: "secret", Opened: ago(50 * time.Hour)},
		{ID: 2, Line: "secret", Opened: ago(3 * time.Hour), Standing: true},
		{ID: 3, Line: "secret", Opened: ago(time.Hour), Ended: now, End: Done},
		{ID: 4, Line: "secret", Opened: ago(time.Hour), Ended: now, End: Dropped},
		{ID: 5, Line: "secret", Opened: ago(-time.Hour)},
	}
	const exit = ", exit: carry on with it, or tell the user where it stands; swarm.sh work prints its words"
	for _, c := range []struct {
		name string
		all  []Request
		err  error
		want []string
	}{
		{"each open one", all, nil, []string{"request 1 is open (2 d)" + exit, "request 2 is open (standing, 3 h)" + exit, "request 5 is open (age not known)" + exit}},
		{"none open", all[2:4], nil, nil},
		{"an error of two lines", nil, errors.New("no read\nno close"), []string{"requests could not be read (no read; no close), exit: swarm.sh doctor"}},
	} {
		if got := NextLines(c.all, c.err, now); !slices.Equal(got, c.want) {
			t.Errorf("%s: the lines are\n%q\nwant\n%q", c.name, got, c.want)
		}
	}
}
