package stall

import (
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// These tests read the committed events.tsv fixture, plain and with a key=value tail on every row's
// outcome, as `swarm.sh wait --stall` reads it through LastSeen and Age. The fixture is a redacted
// sample of the swarm-dev project's own events.tsv, cut at the v0.29.1 tag: every row before it whose
// outcome holds `=`, the first row of each (command, first word of outcome) pair and three whole story
// lifecycles, 400 rows at most.
// Each case is its own test, so a new case adds a function and edits nothing shared.

// tailFixture is the events.tsv fixture, from this package's folder.
var tailFixture = filepath.Join("..", "..", "tests", "fixtures", "events", "v0.29.1-sample.tsv")

// outcomeTail is the tail the tailed copy gains on every row, so on column 5.
const outcomeTail = " ~~ k=v"

// tailNow is the time the tail cases are read at, after the fixture's newest row.
var tailNow = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

// The minutes before tailNow that the synthetic rows are logged at, and that the wait began. A
// builder with no sign of life since the wait began is stalled for waitAgo minutes.
const (
	olderTellAgo = 90
	newerTellAgo = 40
	waitAgo      = 120
)

// The synthetic builders: okBuilder's only rows are two ok tells, the newer one tailed in both
// copies; failedBuilder's only row is a tell that failed.
const (
	okBuilder     = "zzrep"
	failedBuilder = "zznotok"
)

// tailISO is the time minutes before tailNow, as events.tsv writes it.
func tailISO(minutes int) string {
	return tailNow.Add(-time.Duration(minutes) * time.Minute).Format("2006-01-02T15:04:05Z")
}

// tailEvents is the fixture with the synthetic rows after it, each line ending in tail.
func tailEvents(t *testing.T, tail string) []byte {
	t.Helper()
	b, err := os.ReadFile(tailFixture)
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.TrimSuffix(string(b), "\n") + "\n" +
		tailISO(olderTellAgo) + "\ttell\t" + okBuilder + "\twa:pa\tok\n" +
		tailISO(newerTellAgo) + "\ttell\t" + okBuilder + "\twa:pa\tok ~~ n=2\n" +
		tailISO(newerTellAgo) + "\ttell\t" + failedBuilder + "\twa:pa\t" + failedBuilder + " is still working\n"
	var out strings.Builder
	for _, l := range strings.Split(strings.TrimSuffix(rows, "\n"), "\n") {
		out.WriteString(l + tail + "\n")
	}
	return []byte(out.String())
}

// tailSeen is LastSeen over tailEvents(tail).
func tailSeen(t *testing.T, tail string) map[string]float64 {
	t.Helper()
	const path = "/events.tsv"
	return LastSeen(fileStore{path: path, data: tailEvents(t, tail)}, path)
}

// tailAge is the minutes wait --stall reports builder stalled for: Age over seen, with the time the
// wait began as its one other sign, in epoch seconds as bash passes it.
func tailAge(t *testing.T, seen map[string]float64, builder string) string {
	t.Helper()
	began := strconv.FormatInt(tailNow.Add(-waitAgo*time.Minute).Unix(), 10)
	age, ok, err := Age(seen, builder, builder, []string{began}, tailNow)
	if err != nil || !ok {
		t.Fatalf("Age(%s) = %q, %v, %v; want minutes", builder, age, ok, err)
	}
	return age
}

// If the stall rule reads a tell's outcome with its tail, the ok tells the tailed copy holds stop
// counting, and its newest signs of life and stall ages differ from the plain copy's.
func TestTailedEventsSameStallAges(t *testing.T) {
	plain, tailed := tailSeen(t, ""), tailSeen(t, outcomeTail)
	// More targets than the synthetic builders, so the fixture's own rows are compared too.
	if synthetic := len([]string{okBuilder, failedBuilder}); len(plain) <= synthetic {
		t.Fatalf("LastSeen of the plain copy has %d targets, want the fixture's as well as the two synthetic ones", len(plain))
	}
	if !maps.Equal(plain, tailed) {
		for k, v := range plain {
			if w, ok := tailed[k]; !ok || w != v {
				t.Errorf("target %q: plain %v, tailed %v (present %v)", k, v, w, ok)
			}
		}
		for k := range tailed {
			if _, ok := plain[k]; !ok {
				t.Errorf("target %q: only in the tailed copy", k)
			}
		}
		t.Fatalf("LastSeen differs with a tail: %d targets plain, %d tailed", len(plain), len(tailed))
	}
	for _, b := range []string{okBuilder, failedBuilder} {
		if p, q := tailAge(t, plain, b), tailAge(t, tailed, b); p != q {
			t.Errorf("%s's stall age: %s plain, %s tailed; want the same", b, p, q)
		}
	}
}

// If an ok tell with a tail stops counting as a sign of life, okBuilder's age falls back to its older
// tell's, or to the wait's start.
func TestTailedOkTellIsSignOfLife(t *testing.T) {
	if got, want := tailAge(t, tailSeen(t, ""), okBuilder), strconv.Itoa(newerTellAgo); got != want {
		t.Errorf("%s's stall age: %s minutes, want %s, its newest tell's (tailed ok)", okBuilder, got, want)
	}
}

// If a tell that failed counts as a sign of life, failedBuilder's age drops from the wait's start to
// that tell's.
func TestFailedTellIsNoSignOfLife(t *testing.T) {
	if got, want := tailAge(t, tailSeen(t, ""), failedBuilder), strconv.Itoa(waitAgo); got != want {
		t.Errorf("%s's stall age: %s minutes, want %s, the wait's start: its one tell failed", failedBuilder, got, want)
	}
}
