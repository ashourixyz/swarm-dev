package reportcache

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// listRead is a repo's PR list as queued_read writes it for a chain, its repo left as Answer.
var listRead = []string{"gh", "pr", "list", "-R", Answer, "--state", "open"}

// originRead is a repo's origin read as origin_read writes it.
var originRead = []string{"gh", "repo", "view", "https://github.com/o/r1", "--json", "nameWithOwner", "-q", ".nameWithOwner"}

func chainArgs() []string {
	args := append([]string{"/c", "90", Separator}, originRead...)
	return append(append(args, Then), listRead...)
}

// If Parse stopped splitting a chain at --then, the prefetch's one line for a repo would run as one
// gh call with --then in its arguments: this goes red.
func TestParseSplitsAChain(t *testing.T) {
	f, err := Parse(chainArgs())
	if err != nil {
		t.Fatal(err)
	}
	if f.Dir != "/c" || f.MaxAge != 90 || len(f.Reads) != 2 ||
		!slices.Equal(f.Reads[0], originRead) || !slices.Equal(f.Reads[1], listRead) {
		t.Errorf("Parse = %+v; want /c, 90, the origin read then the list read", f)
	}
}

// If Parse took a read that is not gh's, or a malformed age, the detached copy would run any program
// it was handed: each of these goes red.
func TestParseRefusesWhatIsNotAGhRead(t *testing.T) {
	for _, args := range [][]string{
		{"/c", "90", Separator},
		{"", "90", Separator, "gh", "pr", "list"},
		{"/c", "+9", Separator, "gh", "pr", "list"},
		{"/c", "-1", Separator, "gh", "pr", "list"},
		{"/c", "90", "gh", "pr", "list"},
		{"/c", "90", Separator, "sh", "-c", "true"},
		{"/c", "90", Separator, "gh", "pr", "list", Then},
		{"/c", "90", Separator, "gh", "pr", "list", Then, "sh", "-c", "true"},
	} {
		if _, err := Parse(args); !errors.Is(err, ErrUsage) {
			t.Errorf("Parse(%q) = %v; want ErrUsage", args, err)
		}
	}
}

// If Bound did not take the longer of the max age and the report's deadline, a read the cache could
// still keep would be cut, or, with a short max age, a read the report still waits for would be
// killed before its deadline: each case goes red.
func TestBoundIsTheLongerOfMaxAgeAndDeadline(t *testing.T) {
	for _, c := range []struct {
		age, report int
		want        time.Duration
	}{{90, 30, 90 * time.Second}, {1, 30, 30 * time.Second}} {
		if got := (Fill{MaxAge: c.age}).Bound(c.report); got != c.want {
			t.Errorf("Bound with max age %d and a %d s deadline = %s; want %s", c.age, c.report, got, c.want)
		}
	}
}

// If Run did not hand the origin's answer to the list read, a chained list would ask gh for repo {}:
// this goes red.
func TestRunGivesTheOriginsAnswerToTheList(t *testing.T) {
	f, _ := Parse(chainArgs())
	var ran [][]string
	out, code := f.Run(func(argv []string) (string, int) {
		ran = append(ran, argv)
		if argv[1] == "repo" {
			return "o/r1\n", 0
		}
		return "1 abc story/s1\n", 0
	})
	want := []string{"gh", "pr", "list", "-R", "o/r1", "--state", "open"}
	if len(ran) != 2 || !slices.Equal(ran[1], want) || out != "1 abc story/s1\n" || code != 0 {
		t.Errorf("Run ran %q and gave %q, %d; want the list of o/r1 last, and its answer", ran, out, code)
	}
}

// If Run went on past a failed origin read, or one whose answer is not one owner/name, it would ask gh
// for a list of a repo nobody named: each case goes red.
func TestRunStopsAtAFailedOrStrangeOrigin(t *testing.T) {
	for _, c := range []struct {
		out  string
		code int
	}{{"o/r1\n", 1}, {"", 0}, {"o/r1\no/r2\n", 0}, {"not a repo\n", 0}} {
		f, _ := Parse(chainArgs())
		runs := 0
		out, code := f.Run(func([]string) (string, int) { runs++; return c.out, c.code })
		if runs != 1 || out != c.out || code != c.code {
			t.Errorf("origin %q exit %d: ran %d reads, gave %q, %d; want one read, its own answer", c.out, c.code, runs, out, code)
		}
	}
}
