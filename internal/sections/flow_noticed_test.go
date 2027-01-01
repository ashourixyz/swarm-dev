package sections

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/intervene"
	"github.com/redscaresu/swarm-dev/internal/leadlines"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// flowNoticedTestTable is the table's rows, tabs kept, in the section's output over an events.tsv of
// lines (flowEventsLog's form) in the window since..until: the lines after its header, without its note.
func flowNoticedTestTable(t *testing.T, since, until string, lines ...string) []string {
	t.Helper()
	got := flowEventsOut(t, flowIncidents, flowEventsRun{since: since, until: until, files: map[string]string{"events.tsv": flowEventsLog(lines...)}})
	_, table, ok := strings.Cut(got, flowNoticedHead)
	rows, noted := strings.CutSuffix(table, flowNoticedNote)
	if !ok || !noted {
		t.Fatalf("the section printed no noticed first table that ends in its note:\n%s", got)
	}
	return strings.Split(strings.TrimSuffix(rows, "\n"), "\n")
}

// Both counts over a day with several kinds. s's conflict comes back after 40 minutes, 80 after the first,
// which is the same problem still, and then 61 minutes later, which is a new one. Another story's conflict
// and s's stuck are problems of their own. The lines of the day before and the day after count nowhere, and
// a repeat just past midnight is the day before's problem. If a repeat counts, or one after the hour does
// not, or the window is not kept, this goes red.
func TestFlowNoticedCounts(t *testing.T) {
	got := flowNoticedTestTable(t, "2026-12-10", "2026-12-10",
		"2026-12-09T12:00:00Z lead-woken s ok (conflict)",
		"2026-12-09T12:00:00Z incident - user-caught: old ~~ cause=hold",
		"2026-12-09T23:50:00Z lead-woken late ok (no-review)",
		"2026-12-10T00:10:00Z lead-woken late ok (no-review)",
		"2026-12-10T09:00:00Z lead-woken s ok (conflict) ~~ version=0.53.0",
		"2026-12-10T09:40:00Z lead-woken s ok (conflict) ~~ version=0.53.0",
		"2026-12-10T09:41:00Z lead-woken other ok (conflict)",
		"2026-12-10T09:42:00Z lead-woken s ok (stuck)",
		"2026-12-10T10:20:00Z lead-woken s ok (conflict)",
		"2026-12-10T11:21:00Z lead-woken s ok (conflict)",
		"2026-12-10T12:00:00Z lead-woken - ok (no-wait)",
		"2026-12-10T12:00:00Z incident - user-caught: a ~~ cause=red-main",
		"2026-12-10T12:01:00Z incident - user-caught: b ~~ cause=red-main",
		"2026-12-10T12:02:00Z incident - user-caught: c ~~ cause=hold",
		"2026-12-10T12:03:00Z incident - lead-hand: d ~~ cause=hold",
		"2026-12-11T12:00:00Z lead-woken s ok (stuck)",
		"2026-12-11T12:00:00Z incident - user-caught: later ~~ cause=hold",
	)
	want := []string{"swarm\tall\t5", "swarm\tconflict\t3", "swarm\tno-wait\t1", "swarm\tstuck\t1", "user\tall\t3", "user\thold\t1", "user\tred-main\t2"}
	if !slices.Equal(got, want) {
		t.Errorf("noticed first = %q; want %q", got, want)
	}
}

// A side nobody logged for prints not measured, never 0, and one with two lines prints 2. A lead-hand line
// is no user-caught one, and a window with only news did log lead-woken lines, so the swarm's 0 is a count.
func TestFlowNoticedNotMeasured(t *testing.T) {
	const caught = "2026-12-10T12:00:00Z incident - user-caught: a ~~ cause=hold"
	for _, c := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"no line of either", []string{"2026-12-10T12:00:00Z incident - lead-hand: a ~~ cause=hold"}, []string{"swarm\tall\tnot measured", "user\tall\tnot measured"}},
		{"two user-caught", []string{caught, caught}, []string{"swarm\tall\tnot measured", "user\tall\t2", "user\thold\t2"}},
		{"only news", []string{"2026-12-10T12:00:00Z lead-woken s ok (merge)"}, []string{"swarm\tall\t0", "user\tall\tnot measured"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := flowNoticedTestTable(t, "", "", c.lines...); !slices.Equal(got, c.want) {
				t.Errorf("noticed first = %q; want %q", got, c.want)
			}
		})
	}
	if !slices.Contains(intervene.Kinds, flowNoticedCaught) {
		t.Errorf("intervene logs %q, and no %q, which the user's count reads", intervene.Kinds, flowNoticedCaught)
	}
}

// Fold logs the event for a line of each problem kind and of each news kind: each problem counts once under
// its own kind, and no news does. If Fold writes its event or its outcome another way, or a news kind joins
// the list, this goes red. next's own event, no-wait, goes through its constants.
func TestFlowNoticedReadsFoldsEvents(t *testing.T) {
	dir := t.TempDir()
	lead := filepath.Join(dir, ".swarm", "lead")
	if err := os.MkdirAll(lead, 0o755); err != nil {
		t.Fatal(err)
	}
	var queue strings.Builder
	want := map[string]int{}
	for _, k := range flowNoticedKinds {
		want[k] = 1
		if k != "no-wait" {
			queue.WriteString(k + ": s, exit: x\n")
		}
	}
	for _, k := range []string{"merge", "reported", "planned", "idle", "note", "usage"} {
		queue.WriteString(k + ": s, exit: x\n")
		delete(want, k) // news never counts, so one on the list is a miscount
	}
	var out, errOut bytes.Buffer
	log := events.New(store.Files{}, dir, "", &errOut)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	leadlines.Fold(leadlines.Deps{Store: store.Files{}, Lead: lead, Stdout: &out, Events: log, Now: func() time.Time { return now },
		Merged: func([]string) []string { return nil }}, queue.String(), false)
	if err := log.Append(now, next.NoWaitEvent, next.NoWaitTarget, next.NoWaitOutcome); err != nil {
		t.Fatal(err)
	}
	lines, err := flowIncidentsRead(store.Files{}, filepath.Join(dir, events.LogFile))
	if err != nil {
		t.Fatal(err)
	}
	if got, woken := flowNoticedSwarm(lines, "2026-12-01", "2026-12-31"); !woken || !maps.Equal(got, want) {
		t.Errorf("counts %v, woken %v; want %v", got, woken, want)
	}
}

// flowNoticedTestWriters is where each problem kind's line is written: the file, and each declaration in
// it whose text starts such a line.
var flowNoticedTestWriters = map[string]struct {
	file  string
	decls []string
}{
	"no-agent":         {"noagent/lines.go", []string{"Lines"}},
	"no-review":        {"noagent/lines.go", []string{"linesNoReviewHead", "linesNoReview"}},
	"review-idle":      {"stalls/reviewidle.go", []string{"ReviewIdleLines"}},
	"stuck":            {"leadagents/stuck.go", []string{"stuckPrefix"}},
	"stopped":          {"prqueue/stops.go", []string{"stopsPrefix"}},
	"prompt":           {"leadprompt/prompt.go", []string{"promptSeenPfx"}},
	"conflict":         {"prqueue/prs.go", []string{"prsConflict"}},
	"main-red":         {"prqueue/mainred.go", []string{"mainredLine"}},
	"queue-dropped":    {"leadqueue/queuedrop.go", []string{"QueueDropLines"}},
	"unsent brief":     {"leadagents/unsent.go", []string{"UnsentLines"}},
	"step-up failed":   {"noagent/lines.go", []string{"Lines"}},
	"plan-missing":     {"prqueue/plans.go", []string{"plansMissing"}},
	"plan-stalled":     {"prqueue/plans.go", []string{"plansStalled"}},
	"unpushed":         {"leadagents/unpushed.go", []string{"unpushedPrefix"}},
	"sign-blocked":     {"leadagents/sign.go", []string{"signBlocked"}},
	"tell undelivered": {"tellhandoff/handoff.go", []string{"plainWhat"}},
	"tell goal failed": {"tellhandoff/handoff.go", []string{"goalWhat"}},
	"held":             {"leadagents/queue.go", []string{"queueHeld"}},
	"escalated":        {"leadagents/queue.go", []string{"queueEscalated"}},
	"no-wait":          {"next/nowait.go", []string{"noWaitHead"}},
}

// The writers of wait --lead's lines are in many packages, and Fold logs whatever kind a line starts with.
// So each listed kind is read out of the declaration that writes it: rename the kind there and this goes
// red, where flow would count that problem no more and say nothing.
func TestFlowNoticedKindsAreWritten(t *testing.T) {
	if got, want := slices.Sorted(maps.Keys(flowNoticedTestWriters)), slices.Sorted(slices.Values(flowNoticedKinds)); !slices.Equal(got, want) {
		t.Fatalf("the test names the writers of %q; the list holds %q", got, want)
	}
	for kind, w := range flowNoticedTestWriters {
		texts := flowNoticedTestStrings(t, filepath.Join("..", filepath.FromSlash(w.file)))
		for _, d := range w.decls {
			if !slices.ContainsFunc(texts[d], func(s string) bool { return s == kind || strings.HasPrefix(s, kind+":") }) {
				t.Errorf("internal/%s: %s writes no %q line: flowNoticedKinds lists a kind nothing writes there", w.file, d, kind)
			}
		}
	}
}

// flowNoticedTestStrings is each top-level function's, constant's and variable's string literals in the Go
// file at path, by its name.
func flowNoticedTestStrings(t *testing.T, path string) map[string][]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	add := func(name string, n ast.Node) {
		ast.Inspect(n, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				out[name] = append(out[name], s)
			}
			return true
		})
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			add(d.Name.Name, d)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				if v, ok := s.(*ast.ValueSpec); ok {
					add(v.Names[0].Name, v)
				}
			}
		}
	}
	return out
}
