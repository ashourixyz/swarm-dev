package hold_test

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hold"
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
	want := []hold.Hold{{"a", "waits for the epic"}, {"c", "second (with brackets)"}, {"e", "tailed"}}
	if got := hold.Leads([]byte(holdEvents)); !reflect.DeepEqual(got, want) {
		t.Errorf("Leads = %v, want %v", got, want)
	}
	if got := hold.Leads(nil); len(got) != 0 {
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
		why, held := hold.Why([]byte(holdEvents), tc.slug)
		if why != tc.why || held != tc.held {
			t.Errorf("Why(%q) = %q, %v; want %q, %v", tc.slug, why, held, tc.why, tc.held)
		}
	}
}

// The line hold --lead writes reads back as its why, so a why that holds brackets survives the round trip.
func TestLeadOutcomeRoundTrip(t *testing.T) {
	line := "t\thold\tx\t-\t" + hold.LeadOutcome("a (b) c") + "\n"
	if why, held := hold.Why([]byte(line), "x"); !held || why != "a (b) c" {
		t.Errorf("Why after LeadOutcome = %q, %v; want %q, true", why, held, "a (b) c")
	}
}

// next's line names the slug, the why and the release command, word for word.
func TestLine(t *testing.T) {
	want := "lead-hold: a (waits): no conductor starts it and no step-up runs; swarm.sh hold --release a lifts it"
	if got := hold.Line(hold.Hold{"a", "waits"}); got != want {
		t.Errorf("Line = %q, want %q", got, want)
	}
}

// A slug is lower-case letters, digits and hyphens, as bash's hold checks it.
func TestValidSlug(t *testing.T) {
	for slug, want := range map[string]bool{"lead-hold-story": true, "s1": true, "": false, "A": false, "a b": false, "../x": false} {
		if got := hold.ValidSlug(slug); got != want {
			t.Errorf("ValidSlug(%q) = %v, want %v", slug, got, want)
		}
	}
}

// holdBoard is a board under a temp folder with a ready story r, a blocked story b, a ready story c
// whose last event is reconcile's reopen, a ready story d whose reopen a lead hold line follows, and
// a folder stories/f.md. It gives a Conductor over it, whose Append records each line it is given and
// fails when fail is set, and the lines.
func holdBoard(t *testing.T, fail bool) (hold.Conductor, *[]string) {
	t.Helper()
	dir := t.TempDir()
	stories := dir + "/docs/stories/"
	if err := os.MkdirAll(stories+"f.md", 0o755); err != nil {
		t.Fatal(err)
	}
	for slug, status := range map[string]string{"r": "ready", "b": "blocked", "c": "ready", "d": "ready"} {
		body := "---\nkind: code\nstatus: " + status + "\n---\n\n# " + slug + "\n"
		if err := os.WriteFile(stories+slug+".md", []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	log := dir + "/events.tsv"
	ev := "2026-12-01T10:00:00Z\treconcile\tc\t-\tok (reopened)\n" +
		"2026-12-01T10:00:00Z\treconcile\td\t-\tok (reopened)\n" +
		"2026-12-01T10:01:00Z\thold\td\t-\tlead (waits)\n"
	if err := os.WriteFile(log, []byte(ev), 0o644); err != nil {
		t.Fatal(err)
	}
	var lines []string
	files := store.Files{}
	return hold.Conductor{
		Reader:    frontmatter.Reader{Store: files, Board: dir + "/docs", ProjectDir: dir},
		EventsLog: log,
		LastEvent: func(slug string) (string, error) { return boardstate.LastEvent(files, log, slug) },
		Append: func(target, outcome string) error {
			if fail {
				return errors.New("read-only file system")
			}
			lines = append(lines, target+"\t"+outcome)
			return nil
		},
	}, &lines
}

// Hold logs one ok (<why>) line for a ready story and prints what it logged. A bad slug, a story not
// on the board, a blocked one, a folder, one whose last event is reconcile's reopen, a blank why and a
// write that fails each refuse with their own line and log nothing. A reopen that only a lead hold line
// follows still refuses, as last_event passes over that line.
func TestConductorHold(t *testing.T) {
	for _, tc := range []struct {
		name, slug, why string
		fail            bool
		want, err       string
	}{
		{name: "ready", slug: "r", why: "touches docs/x.md with #432", want: "logged: hold r: touches docs/x.md with #432"},
		{name: "bad slug", slug: "R", why: "w", err: "hold: bad slug 'R': swarm.sh hold <slug> <why>"},
		{name: "no story", slug: "gone", why: "w", err: "hold: gone is not a ready story on the board"},
		{name: "blocked", slug: "b", why: "w", err: "hold: b is not a ready story on the board"},
		{name: "folder", slug: "f", why: "w", err: "hold: f is not a ready story on the board"},
		{name: "reopened", slug: "c", why: "w", err: "hold: c's PR was closed unmerged; it is the lead's: list it in your report"},
		{name: "reopened, then a lead hold", slug: "d", why: "w", err: "hold: d's PR was closed unmerged; it is the lead's: list it in your report"},
		{name: "blank why", slug: "r", why: " \t\n", err: "hold: say why: swarm.sh hold r '<why>'"},
		{name: "write fails", slug: "r", why: "w", fail: true, err: "hold: could not write <log>; nothing was logged"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, lines := holdBoard(t, tc.fail)
			got, err := c.Hold(tc.slug, tc.why)
			if tc.err != "" {
				if err == nil || strings.ReplaceAll(err.Error(), c.EventsLog, "<log>") != tc.err || got != "" || len(*lines) != 0 {
					t.Errorf("Hold(%q) = %q, %v, logged %q; want error %q and nothing logged", tc.slug, got, err, *lines, tc.err)
				}
				return
			}
			if err != nil || got != tc.want || !reflect.DeepEqual(*lines, []string{tc.slug + "\tok (" + tc.why + ")"}) {
				t.Errorf("Hold(%q) = %q, %v, logged %q; want %q and one ok line", tc.slug, got, err, *lines, tc.want)
			}
		})
	}
}

// An events.tsv that cannot be read refuses the hold, as whether the story was reopened is not known.
func TestConductorHoldUnreadableLog(t *testing.T) {
	c, lines := holdBoard(t, false)
	c.LastEvent = func(string) (string, error) { return "", errors.New("is a directory") }
	if got, err := c.Hold("r", "w"); err == nil || !strings.Contains(err.Error(), "is not known; nothing was logged") || got != "" || len(*lines) != 0 {
		t.Errorf("Hold over an unreadable log = %q, %v, logged %q; want a refusal", got, err, *lines)
	}
}

// next's line for an epic says that no plan starts, and never that no conductor does.
func TestEpicLine(t *testing.T) {
	want := "lead-hold: a (waits): no plan of this epic starts; swarm.sh hold --release a lifts it"
	if got := hold.EpicLine(hold.Hold{Slug: "a", Why: "waits"}); got != want {
		t.Errorf("EpicLine = %q, want %q", got, want)
	}
}
