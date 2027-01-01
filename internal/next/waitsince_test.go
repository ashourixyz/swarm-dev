package next

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

const waitsinceTestPR = "https://github.com/o/r/pull/"

// waitsinceTestAt is the time the events below are read since.
var waitsinceTestAt = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// waitsinceTestLog is events.tsv's text for rows, each "<minutes from waitsinceTestAt> <command> <target> <outcome>".
func waitsinceTestLog(t *testing.T, rows ...string) []byte {
	t.Helper()
	var b strings.Builder
	for _, r := range rows {
		f := strings.SplitN(r, " ", 4)
		after, err := time.ParseDuration(f[0] + "m")
		if err != nil || len(f) < 4 {
			t.Fatalf("row %q: %v", r, err)
		}
		b.WriteString(waitsinceTestAt.Add(after).Format(time.RFC3339) + "\t" + f[1] + "\t" + f[2] + "\tw:p\t" + f[3] + " ~~ version=0.53.0\n")
	}
	return []byte(b.String())
}

// Each kind of line, from the time on and before it. If a refused or held merge counted, or only merge lines
// did, if a conductor's hold lifted the lead's, if a story since reset or an escalation that failed were read
// wrongly, or a line before the time were listed, this goes red.
func TestWaitSinceEvents(t *testing.T) {
	lead := "escalated %s ok (attempts 4, 3 PRs)"
	for _, c := range []struct {
		name         string
		rows         []string
		merged, held string // rows, a | between two
		pacing       string
	}{
		{"an ok merge", []string{"-9 review a ok (" + waitsinceTestPR + "1)", "0 merge a ok"}, "  a " + waitsinceTestPR + "1", "", ""},
		{"a merge no review line names", []string{"1 merge a ok", "2 merge " + waitsinceTestPR + "2 ok"}, "  a|  " + waitsinceTestPR + "2", "", ""},
		{"a merge the user made", []string{"-9 review a ok (" + waitsinceTestPR + "1)", "1 reconcile a ok (finished by its PR)"}, "  a " + waitsinceTestPR + "1", "", ""},
		{"a merge and its reconcile line", []string{"1 merge a ok", "9 reconcile a ok (finished by its PR)"}, "  a", "", ""},
		{"an item whose two PRs merged", []string{"1 merge a ok", "2 merge a ok", "9 reconcile a ok (finished by its PR)"}, "  a", "", ""},
		{"a merge before the time, reconciled after it", []string{"-1 merge a ok", "1 reconcile a ok (finished by its PR)"}, "", "", ""},
		{"a merge the user made after an older one", []string{"-9 merge a ok", "-8 reconcile a ok (finished by its PR)", "1 reconcile a ok (finished by its PR)"}, "  a", "", ""},
		{"a later PR in review is not the merged one", []string{"1 review a ok (" + waitsinceTestPR + "1)", "2 merge a ok", "3 review a ok (" + waitsinceTestPR + "2)"}, "  a " + waitsinceTestPR + "1", "", ""},
		{"no merge", []string{"1 merge a main is red", "2 merge b held: b costs money", "3 merge c unconfirmed (timeout)", "4 merge d merged elsewhere",
			"5 reconcile e ok (finished)", "6 reconcile f ok (reopened)", "7 merge g okay"}, "", "", ""},
		{"a lead hold", []string{"1 hold a lead (waits for #7)"}, "", "  lead hold: a (waits for #7)", ""},
		{"a lead hold released since", []string{"1 hold a lead (waits for #7)", "2 hold a released"}, "", "  lead hold released: a", ""},
		{"an older lead hold released since", []string{"-5 hold a lead (waits for #7)", "2 hold a released"}, "", "  lead hold released: a", ""},
		{"a lead hold, then a conductor's", []string{"1 hold a lead (waits for #7)", "2 hold a ok (load)", "3 hold b ok (load)"}, "", "  lead hold: a (waits for #7)",
			"  holds by conductors to pace their builds: 2 (they lift no lead hold)"},
		{"a step up", []string{"1 escalate a ok (ci-red-2: opus -> fable)"}, "", "  stepped up to a stronger model: a (ci-red-2: opus -> fable)", ""},
		{"handed to the lead", []string{"1 " + strings.ReplaceAll(lead, "%s", "a")}, "", "  handed to the lead, to reset or drop: a (attempts 4, 3 PRs)", ""},
		{"handed to the lead, then reset", []string{"1 " + strings.ReplaceAll(lead, "%s", "a"), "2 reset a ok"}, "", "  handed to the lead, to reset or drop: a (attempts 4, 3 PRs)", ""},
		{"failed", []string{"1 escalated a failed (exit 1)", "2 escalate b failed (exit 1)"}, "", "", ""},
		{"all before the time", []string{"-9 merge a ok", "-8 reconcile b ok (finished by its PR)", "-7 hold c lead (x)", "-6 hold d ok (load)",
			"-5 escalate e ok (stalled: opus -> fable)", "-4 " + strings.ReplaceAll(lead, "%s", "f")}, "", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			merged, held, pacing := WaitSinceEvents(waitsinceTestLog(t, c.rows...), waitsinceTestAt)
			if m, h := strings.Join(merged, "|"), strings.Join(held, "|"); m != c.merged || h != c.held || pacing != c.pacing {
				t.Errorf("got merged %q, held %q and pacing %q\nwant %q, %q and %q", m, h, pacing, c.merged, c.held, c.pacing)
			}
		})
	}
}

// A log that cannot tell all that happened since is said to be so. If one that starts later, holds nothing or
// cannot be read ended a part on none, or one that goes back far enough did not, this goes red.
func TestWaitSinceGap(t *testing.T) {
	const none, starts = "  none since 2027-01-01T12:00", "the log starts at 2027-01-01T12:05, after the time asked for"
	for _, c := range []struct {
		name         string
		log          []byte
		err          error
		empty, found string
	}{
		{"goes back far enough", waitsinceTestLog(t, "-1 merge a ok", "5 merge b ok"), nil, none, ""},
		{"starts at the time", waitsinceTestLog(t, "0 merge a ok"), nil, none, ""},
		{"starts later", append([]byte("torn line\n"), waitsinceTestLog(t, "5 merge a ok")...), nil, "  not known: " + starts, "  there may be more: " + starts},
		{"is empty", nil, nil, "  not known: the log holds no line with a time", "  there may be more: the log holds no line with a time"},
		{"cannot be read", nil, errors.New("gone"), "  not known: the log cannot be read: gone", "  there may be more: the log cannot be read: gone"},
	} {
		t.Run(c.name, func(t *testing.T) {
			gap := WaitSinceGap(c.log, c.err, waitsinceTestAt)
			got := []string{WaitSinceNote(false, gap, waitsinceTestAt), WaitSinceNote(true, gap, waitsinceTestAt)}
			if want := []string{c.empty, c.found}; !slices.Equal(got, want) {
				t.Errorf("an empty part ends %q and one with rows %q\nwant %q and %q", got[0], got[1], want[0], want[1])
			}
		})
	}
}

// Each form of the time, in a zone 5 hours behind UTC. If a day or a minute were read as UTC, or a time in the
// future or other text were taken, this goes red.
func TestWaitSinceTime(t *testing.T) {
	zone := time.FixedZone("UTC-5", -5*60*60)
	now := time.Date(2027, 1, 1, 20, 30, 15, 0, zone) // already January 2 in UTC
	for _, c := range []struct {
		text string
		want time.Time // the zero time when text is refused
	}{
		{"8h", now.Add(-8 * time.Hour)},
		{"90m", now.Add(-90 * time.Minute)},
		{"2027-01-01", time.Date(2027, 1, 1, 0, 0, 0, 0, zone)},
		{"2026-12-30", time.Date(2026, 12, 30, 0, 0, 0, 0, zone)},
		{"2027-01-01T18:00", time.Date(2027, 1, 1, 18, 0, 0, 0, zone)},
		{"2027-01-01T20:30", time.Date(2027, 1, 1, 20, 30, 0, 0, zone)},
		{text: "2027-01-01T20:31"}, {text: "2027-01-02"}, {text: "-8h"}, {text: "0h"},
		{text: "yesterday"}, {text: ""}, {text: "8"}, {text: "2027-02-30"}, {text: "2027-01-01T18:00Z"}, {text: "2027-01-01 18:00"},
	} {
		got, ok := WaitSinceTime(c.text, now)
		if ok != !c.want.IsZero() || ok && !got.Equal(c.want) {
			t.Errorf("WaitSinceTime(%q) = %v, %v; want %v", c.text, got, ok, c.want)
		}
	}
}
