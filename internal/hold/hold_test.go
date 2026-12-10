package hold

import (
	"reflect"
	"testing"
)

// holdEvents is an events.tsv where a is held by the lead and a conductor's hold line comes after it,
// b was held and released, c was released and held again with a new why, d has only a conductor's
// hold line, and e's lead hold line carries a key=value tail.
const holdEvents = "2026-12-09T10:00:00Z\thold\ta\tw:1\tlead (waits for the epic)\n" +
	"2026-12-09T10:01:00Z\thold\ta\tw:2\tok (clashes with x on docs/a.md)\n" +
	"2026-12-09T10:02:00Z\thold\tb\tw:1\tlead (old)\n" +
	"2026-12-09T10:03:00Z\thold\tb\tw:1\treleased\n" +
	"2026-12-09T10:04:00Z\thold\tc\tw:1\tlead (first)\n" +
	"2026-12-09T10:05:00Z\thold\tc\tw:1\treleased\n" +
	"2026-12-09T10:06:00Z\thold\tc\tw:1\tlead (second (with brackets))\n" +
	"2026-12-09T10:07:00Z\thold\td\tw:2\tok (closed this wave)\n" +
	"2026-12-09T10:08:00Z\thold\te\tw:1\tlead (tailed) ~~ version=0.43.0\n" +
	"2026-12-09T10:09:00Z\tstory\tf\tw:1\tlead (not a hold line)\n" +
	"2026-12-09T10:10:00Z\thold\tg"

// If Leads took a conductor's ok line as a release, missed a release, kept the first why over a
// later one, read a line of another command, or kept the tail in the why, a row here goes red.
func TestLeads(t *testing.T) {
	want := []Hold{{"a", "waits for the epic"}, {"c", "second (with brackets)"}, {"e", "tailed"}}
	if got := Leads([]byte(holdEvents)); !reflect.DeepEqual(got, want) {
		t.Errorf("Leads = %v, want %v", got, want)
	}
	if got := Leads(nil); len(got) != 0 {
		t.Errorf("Leads(nil) = %v, want none", got)
	}
}

// Why answers for one slug as Leads does: a held one with its why, a released or conductor-only one not.
func TestWhy(t *testing.T) {
	for _, tc := range []struct {
		slug, why string
		held      bool
	}{
		{"a", "waits for the epic", true},
		{"b", "", false},
		{"d", "", false},
		{"zz", "", false},
	} {
		why, held := Why([]byte(holdEvents), tc.slug)
		if why != tc.why || held != tc.held {
			t.Errorf("Why(%q) = %q, %v; want %q, %v", tc.slug, why, held, tc.why, tc.held)
		}
	}
}

// The line hold --lead writes reads back as its why, so a why that holds brackets survives the round trip.
func TestLeadOutcomeRoundTrip(t *testing.T) {
	line := "t\thold\tx\t-\t" + LeadOutcome("a (b) c") + "\n"
	if why, held := Why([]byte(line), "x"); !held || why != "a (b) c" {
		t.Errorf("Why after LeadOutcome = %q, %v; want %q, true", why, held, "a (b) c")
	}
}

// next's line names the slug, the why and the release command, word for word.
func TestLine(t *testing.T) {
	want := "lead-hold: a (waits): no conductor starts it and no step-up runs; swarm.sh hold --release a lifts it"
	if got := Line(Hold{"a", "waits"}); got != want {
		t.Errorf("Line = %q, want %q", got, want)
	}
}

// A slug is lower-case letters, digits and hyphens, as bash's hold checks it.
func TestValidSlug(t *testing.T) {
	for slug, want := range map[string]bool{"lead-hold-story": true, "s1": true, "": false, "A": false, "a b": false, "../x": false} {
		if got := ValidSlug(slug); got != want {
			t.Errorf("ValidSlug(%q) = %v, want %v", slug, got, want)
		}
	}
}
