package noagent

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// eventsDir holds one folder per case, expected.tsv and starts, which record.sh wrote from the bash:
// one row a case, <function> TAB <case> TAB <stdout>, the stdout Go-quoted without its quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/noagent/testdata/events/record.sh
const eventsDir = "testdata/events"

// The functions a row names, each the bash function its Go replaces.
const (
	eventsFnAgent   = "no_agent_events"
	eventsFnReview  = "no_review_events"
	eventsFnRestart = "review_restart_try"
)

// eventsCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var eventsCases = []string{
	"noagent-closed", "noagent-reopen", "noagent-upgrade-all", "noagent-upgrade-backlog",
	"noagent-upgrade-epic", "noagent-upgrade-reopen", "noagent-failed-start", "noagent-line",
	"noagent-cleared", "noagent-review", "noagent-never", "noagent-no-log", "noagent-tailed",
	"noreview-before-reopen", "noreview-failed-pr", "noreview-mktemp", "noreview-refusal",
	"noreview-pass", "noreview-at-work", "noreview-next", "noreview-closed", "noreview-no-log",
	"noreview-tailed",
	"restart-begun", "restart-line", "restart-interrupted", "restart-reopen", "restart-spent",
	"restart-ended", "restart-no-log", "restart-tailed",
}

// eventsRow is one recorded case.
type eventsRow struct{ fn, name, stdout string }

func eventsLoad(t *testing.T) []eventsRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(eventsDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []eventsRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 3 {
			t.Fatalf("expected.tsv row %q has %d fields, want 3", l, len(f))
		}
		v, err := strconv.Unquote(`"` + f[2] + `"`)
		if err != nil {
			t.Fatalf("expected.tsv row %q: %v", l, err)
		}
		rows = append(rows, eventsRow{fn: f[0], name: f[1], stdout: v})
	}
	return rows
}

// eventsArgs is a case's args file: the words its bash function took.
func eventsArgs(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(eventsDir, name, "args"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(b))
}

// eventsLines is each line and a newline, as the bash prints them.
func eventsLines(lines []string) string {
	var out strings.Builder
	for _, l := range lines {
		out.WriteString(l + "\n")
	}
	return out.String()
}

// eventsRun is the Go's answer for one recorded case, printed as its bash function prints it.
func eventsRun(t *testing.T, r eventsRow, starts []string) string {
	t.Helper()
	st := store.Files{}
	log := filepath.Join(eventsDir, r.name, "events.tsv")
	w := eventsArgs(t, r.name)
	var lines []string
	switch r.fn {
	case eventsFnAgent:
		var stories []Story
		for i := 0; i+3 < len(w); i += 4 {
			stories = append(stories, Story{Slug: w[i], Name: w[i+1], ReviewName: w[i+2], Epic: w[i+3]})
		}
		got, err := Events(st, log, starts, stories)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range got {
			lines = append(lines, eventsAgentLine(a))
		}
	case eventsFnReview:
		var reviewers []Reviewer
		for i := 0; i+1 < len(w); i += 2 {
			reviewers = append(reviewers, Reviewer{Slug: w[i], ReviewName: w[i+1]})
		}
		got, err := ReviewEvents(st, log, reviewers)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range got {
			lines = append(lines, eventsReviewLine(x))
		}
	case eventsFnRestart:
		per, err := strconv.Atoi(w[1])
		if err != nil {
			t.Fatal(err)
		}
		got, err := RestartTry(st, log, w[0], per)
		if err != nil {
			t.Fatal(err)
		}
		if l := got.Line(); l != "" {
			lines = append(lines, l)
		}
	default:
		t.Fatalf("expected.tsv names %q, no function this test runs", r.fn)
	}
	return eventsLines(lines)
}

// TestEventsMatchBash checks each fold against the bash's recorded output, case by case: if a rule
// of no_agent_events, no_review_events or review_restart_try is ported wrong, its case goes red.
func TestEventsMatchBash(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(eventsDir, "starts"))
	if err != nil {
		t.Fatal(err)
	}
	starts := strings.Fields(string(b))
	rows := eventsLoad(t)
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.name] = true
		t.Run(r.name, func(t *testing.T) {
			if got := eventsRun(t, r, starts); got != r.stdout {
				t.Errorf("%s over %s:\n got %q\nwant %q", r.fn, r.name, got, r.stdout)
			}
		})
	}
	for _, c := range eventsCases {
		if !seen[c] {
			t.Errorf("expected.tsv has no row for case %s", c)
		}
	}
}

// eventsFailStore is the real store with every read failing, for a log the read fails on.
type eventsFailStore struct{ store.Files }

var errEventsRead = errors.New("read failed")

func (eventsFailStore) ReadFile(string) ([]byte, error) { return nil, errEventsRead }

// TestEventsReadFails checks that a log the read fails on is an error, never no rows: if someone
// reads a failed read as an empty log, every story would read as never started, and this goes red.
func TestEventsReadFails(t *testing.T) {
	st := eventsFailStore{}
	log := filepath.Join(eventsDir, "noagent-closed", "events.tsv")
	if _, err := Events(st, log, nil, []Story{{Slug: "s1"}}); !errors.Is(err, errEventsRead) {
		t.Errorf("Events: got %v, want the read's error", err)
	}
	if _, err := ReviewEvents(st, log, []Reviewer{{Slug: "s1"}}); !errors.Is(err, errEventsRead) {
		t.Errorf("ReviewEvents: got %v, want the read's error", err)
	}
	if _, err := RestartTry(st, log, "s1", 3); !errors.Is(err, errEventsRead) {
		t.Errorf("RestartTry: got %v, want the read's error", err)
	}
}

// TestEventsLogNotAFile checks that a log path that is a folder reads as no rows, as the bash's
// `[[ -f <log> ]]` reads it: if someone drops that check, the read's error comes back and this goes red.
func TestEventsLogNotAFile(t *testing.T) {
	got, err := Events(store.Files{}, t.TempDir(), nil, []Story{{Slug: "s1", Name: "s1", ReviewName: "review-s1"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || eventsAgentLine(got[0]) != "s1 - - s1 review-s1" {
		t.Errorf("got %v, want one never-started line", got)
	}
}

// eventsAgentLine is the agent as no_agent_events printed it: "<slug> <build> <event> <name> <review-name>",
// build 1, 0 or - (never started) and event - for none.
func eventsAgentLine(a Agent) string {
	build := eventsAll
	if a.Started {
		build = "0"
		if a.Running {
			build = "1"
		}
	}
	event := a.Event
	if event == "" {
		event = eventsAll
	}
	return strings.Join([]string{a.Slug, build, event, a.Name, a.ReviewName}, " ")
}

// eventsReviewLine is the review as no_review_events printed it: "<slug> <ok> <url> <under> <wrote>",
// each flag 1 or 0 and url - for none.
func eventsReviewLine(r Review) string {
	url := r.URL
	if url == "" {
		url = eventsAll
	}
	return strings.Join([]string{r.Slug, eventsFlag(r.OK), url, eventsFlag(r.Under), eventsFlag(r.Wrote)}, " ")
}

// eventsFlag is awk's 1 or 0 for a flag.
func eventsFlag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
