package watch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
)

// Each want here is what bash's watch_prs printed, said on stderr, wrote to watch-seen and events.tsv
// and slept, on the same list, rows and reads: tests/diff_fixtures_watch.sh's fixtures (finished,
// conflict, stall, queued, opened, epic_done, red_head, rest and list_failed) and
// diff_fixtures_watch_waiting.sh's project over four runs, run on the bash with a sleep that logs its
// argument (see the PR); the pauses and the budget wait are tests/gh_rate_backoff_test.sh's, and the
// merged line is what a deleted bash test pinned. The fakes stand in for gh, herdr and the bash helpers
// other stories port: the loop gets only what the bash's reads gave.

// loopTestSha is the fixtures' head, WF_H.
const loopTestSha = "1234567890abcdef1234567890abcdef12345678"

// loopTestRepo is the repo the fixtures poll.
const loopTestRepo = "o/svc"

// loopTestOff is the GraphQL read's failure where the fixtures' gh stub has no GraphQL answer.
const loopTestOff = "stub gh: GraphQL is off"

// loopTestNow is the clock the loop and its budget reads run at.
var loopTestNow = time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

// loopTestList is one answer of a list read: its rows, or its failure.
type loopTestList struct {
	rows []Row
	err  error
}

// loopTestReads answers the loop's reads: the k-th list read of a kind (of the repo, for REST's) gives
// the k-th answer, or the last one past them; no GraphQL answer fails the read as the fixtures' stub does. It logs each read.
type loopTestReads struct {
	gql       []GraphQLList
	rest      []loopTestList
	epic      []loopTestList
	runs      map[string]Runs // check runs by head; a head with none fails the read
	merge     map[int]string  // mergeable state by PR; a PR with none fails the read
	calls     []string
	onREST    func() // run on each REST list read
	onRuns    func() // run on each check-runs read
	onEpic    func() // run on each uncached list read
	onMerge   func() // run on each mergeable read
	gqlCalls  int
	epicCalls int // the uncached list reads, of every repo: their answers go in that order
}

func (f *loopTestReads) GraphQL(ctx context.Context, repo string, _ time.Duration) (GraphQLList, error) {
	f.calls = append(f.calls, "graphql "+repo)
	f.gqlCalls++
	if err := ctx.Err(); err != nil {
		return GraphQLList{}, err
	}
	if len(f.gql) == 0 {
		return GraphQLList{Why: loopTestOff}, nil
	}
	return f.gql[min(f.gqlCalls, len(f.gql))-1], nil
}

func (f *loopTestReads) REST(repo string) ([]Row, error) {
	f.calls = append(f.calls, "rest "+repo)
	if f.onREST != nil {
		f.onREST()
	}
	return loopTestAnswer(f.rest, f.count("rest "+repo))
}

func (f *loopTestReads) EpicList(repo string) ([]Row, error) {
	f.calls = append(f.calls, "epic "+repo)
	if f.onEpic != nil {
		f.onEpic()
	}
	f.epicCalls++
	return loopTestAnswer(f.epic, f.epicCalls)
}

func (f *loopTestReads) CheckRuns(repo, sha string) (Runs, error) {
	f.calls = append(f.calls, "runs "+sha)
	if f.onRuns != nil {
		f.onRuns()
	}
	r, ok := f.runs[sha]
	if !ok {
		return Runs{}, errors.New("gh: HTTP 502")
	}
	return r, nil
}

func (f *loopTestReads) Mergeable(repo string, n int) (string, bool) {
	f.calls = append(f.calls, fmt.Sprintf("mergeable %d", n))
	if f.onMerge != nil {
		f.onMerge()
	}
	m, ok := f.merge[n]
	return m, ok
}

// count is how many reads of call the log holds.
func (f *loopTestReads) count(call string) int {
	n := 0
	for _, c := range f.calls {
		if c == call {
			n++
		}
	}
	return n
}

// loopTestAnswer is the k-th answer of lists, or the last; an empty list with none.
func loopTestAnswer(lists []loopTestList, k int) ([]Row, error) {
	if len(lists) == 0 {
		return nil, nil
	}
	a := lists[min(k, len(lists))-1]
	return a.rows, a.err
}

// loopTestRig is a Loop over loopTestReads, the real store in a temp project and a sleep that logs
// each pause and ends the run's context at the stop-th.
type loopTestRig struct {
	t       *testing.T
	dir     string
	reads   *loopTestReads
	l       *Loop
	out     bytes.Buffer
	err     bytes.Buffer
	sleeps  []string
	stop    int
	red     []string
	queued  string
	workFor bool // the epic still has agent work
}

// loopTestNew is the bare watch of the fixtures' project: repo svc (o/svc), story y of epic fin, the
// sleep scale at 0.002 as the fixtures run it, and a run ended at its first pause.
func loopTestNew(t *testing.T) *loopTestRig {
	t.Helper()
	t.Setenv("SWARM_SLEEP_SCALE", "0.002")
	t.Setenv("SWARM_FORBID_PROJECT", "")
	t.Setenv("HERDR_PANE_ID", "")
	g := &loopTestRig{t: t, dir: t.TempDir(), reads: &loopTestReads{}, stop: 1}
	now := func() time.Time { return loopTestNow }
	files := store.Files{}
	g.l = &Loop{
		Repos: []string{loopTestRepo}, Names: []string{"svc"}, Poll: 60,
		Seen: filepath.Join(g.dir, ".swarm", "state", "watch-seen"),
		Rule: HeadRule{
			AgentKinds: "code docs chore", StallSecs: 600,
			Kind:       func(slug string) (string, bool) { return "code", slug == "y" },
			Reviews:    func(string) (string, string) { return "", "" },
			BaseMerged: func(string, string) bool { return false },
		},
		Red: func(repo, sha, slug string) bool {
			g.red = append(g.red, repo+" "+sha+" "+slug)
			return false
		},
		Queued:      func(string, int, string, string) string { return g.queued },
		MergedState: func(string, int) (string, bool) { return "", false },
		StoryEpic: func(slug string) string {
			if slug == "y" {
				return "fin"
			}
			return ""
		},
		WorkLeft:  func(string) bool { return g.workFor },
		EpicNames: func(string) ([]string, error) { return []string{"svc"}, nil },
		Resolve: func(name string) (string, error) {
			t.Errorf("resolved %s, which the watch had resolved", name)
			return "", errors.New("unexpected")
		},
		Reads:  g.reads,
		Rate:   &ghrate.Loop{Name: "watch", File: ghrate.File{Store: files, Path: filepath.Join(g.dir, ".swarm", "gh-rate")}, Stderr: &g.err, Now: now},
		Store:  files,
		Events: events.New(files, g.dir, "", &g.err),
		Now:    now,
		Stdout: &g.out, Stderr: &g.err,
	}
	return g
}

// epic makes it `watch --epic fin`, its heads story y's. The epic has agent work left only where a
// case sets workFor.
func (g *loopTestRig) epic() {
	g.l.Heads, g.l.Scope, g.l.Epic = []string{"-", "story/y"}, "fin", "fin"
}

// seen writes watch-seen's lines before the run.
func (g *loopTestRig) seen(lines ...string) {
	g.t.Helper()
	loopTestOK(g.t, os.MkdirAll(filepath.Dir(g.l.Seen), 0o755))
	text := strings.Join(lines, "\n")
	if len(lines) > 0 {
		text += "\n"
	}
	loopTestOK(g.t, os.WriteFile(g.l.Seen, []byte(text), 0o644))
}

// seenNow is watch-seen as the run left it, "" when it made none.
func (g *loopTestRig) seenNow() string {
	b, err := os.ReadFile(g.l.Seen)
	if !errors.Is(err, os.ErrNotExist) {
		loopTestOK(g.t, err)
	}
	return string(b)
}

// run runs the loop, ending its context at the stop-th pause, which then returns the context's error.
// A pause past it fails the test at once: the loop went on after its context ended.
func (g *loopTestRig) run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g.l.Sleep = func(ctx context.Context, arg string) error {
		if len(g.sleeps) >= g.stop {
			g.t.Fatalf("paused %s after the context ended, past %q", arg, g.sleeps)
		}
		g.sleeps = append(g.sleeps, arg)
		if len(g.sleeps) >= g.stop {
			cancel()
			return ctx.Err()
		}
		return nil
	}
	return g.l.Run(ctx)
}

// loopTestRow is the fixtures' PR #2 on story/y, as the GraphQL list gives it.
func loopTestRow(mergeable string, total, unrun int) Row {
	return Row{Number: 2, Head: loopTestSha, Branch: "story/y", Mergeable: mergeable, Counted: true, Runs: total, Unrun: unrun}
}

// loopTestGQL is a GraphQL list of rows, with the fixtures' budget.
func loopTestGQL(rows ...Row) GraphQLList {
	return GraphQLList{Rows: rows, Budget: []string{"4000", "5000", "4070908800"}}
}

// One poll for each line the loop says: the poll says it, writes watch-seen as the bash did, and the
// watch returns with no pause. If the merged read stops coming ahead of the repo's rows, the opened
// and red-head cases' watch-seen go red; if a line or record goes, its case does.
func TestLoopSaysEachLineInOnePoll(t *testing.T) {
	finished := loopTestGQL(loopTestRow(Mergeable, 1, 0))
	for _, c := range []struct {
		name   string
		set    func(g *loopTestRig)
		out    string
		seen   string
		events string
	}{
		{name: "finished", set: func(g *loopTestRig) { g.reads.gql = []GraphQLList{finished} },
			out: "o/svc #2 story/y checks finished on 1234567\n", seen: "done " + loopTestSha + "\n"},
		{name: "conflict", set: func(g *loopTestRig) { g.reads.gql = []GraphQLList{loopTestGQL(loopTestRow(Conflicting, 1, 1))} },
			out: "o/svc #2 story/y CONFLICTS with its base\n", seen: "conflict " + loopTestSha + "\n"},
		{name: "stall", set: func(g *loopTestRig) {
			g.reads.gql = []GraphQLList{loopTestGQL(loopTestRow(Mergeable, 0, 0))}
			g.l.Rule.StallSecs = -1
		}, out: "o/svc #2 story/y has had no checks for 0s\n", seen: "stall " + loopTestSha + "\n"},
		{name: "queued", set: func(g *loopTestRig) {
			g.seen("done " + loopTestSha)
			g.reads.gql = []GraphQLList{finished}
			g.queued = "queued: o/svc #2 story/y green 45m with no review on 1234567"
		}, out: "queued: o/svc #2 story/y green 45m with no review on 1234567\n", seen: "done " + loopTestSha + "\nqueued 1234567\n"},
		{name: "opened", set: func(g *loopTestRig) {
			g.epic()
			g.workFor = true
			g.reads.gql = []GraphQLList{loopTestGQL(loopTestRow(Mergeable, 1, 1))}
		}, out: "o/svc #2 story/y opened\n", seen: "open o/svc#2 y fin\nopened o/svc#2\n",
			events: "pr-opened\ty\t-\tok ~~ url=https://github.com/o/svc/pull/2"},
		{name: "epic-done", set: func(g *loopTestRig) {
			g.epic()
			g.reads.gql = []GraphQLList{loopTestGQL()}
		}, out: "epic-done: fin has no agent work left\n"},
		{name: "red head, no step-up", set: func(g *loopTestRig) {
			g.epic()
			g.workFor = true
			g.seen("opened o/svc#2")
			g.l.Home = func(string) (string, bool) { return loopTestRepo, true }
			g.reads.gql = []GraphQLList{finished}
		}, out: "o/svc #2 story/y checks finished on 1234567\n", seen: "opened o/svc#2\nopen o/svc#2 y fin\ndone " + loopTestSha + "\n"},
		{name: "red head stepped up", set: func(g *loopTestRig) {
			g.epic()
			g.workFor = true
			g.seen("opened o/svc#2")
			g.l.Home = func(string) (string, bool) { return loopTestRepo, true }
			g.l.Red = func(string, string, string) bool { return true }
			g.reads.gql = []GraphQLList{finished}
		}, seen: "opened o/svc#2\nopen o/svc#2 y fin\n"},
		{name: "merged", set: func(g *loopTestRig) {
			g.epic()
			g.workFor = true
			g.seen("open o/svc#2 y fin")
			g.reads.gql = []GraphQLList{loopTestGQL()}
			g.l.MergedState = func(string, int) (string, bool) { return MergedStateMerged, true }
		}, out: "merged: y https://github.com/o/svc/pull/2\n", seen: "open o/svc#2 y fin\nmerged o/svc#2\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := loopTestNew(t)
			c.set(g)
			loopTestOK(t, g.run())
			loopTestIs(t, c.out, g.out.String())
			loopTestNone(t, g.err.String())
			loopTestIs(t, c.seen, g.seenNow())
			loopTestNone(t, g.sleeps, "a poll that said a line paused")
			ev, _ := os.ReadFile(filepath.Join(g.dir, events.LogFile))
			if c.events == "" {
				loopTestNone(t, string(ev))
				return
			}
			loopTestHas(t, string(ev), "\t"+c.events+"\n")
		})
	}
}

// An events.tsv that cannot be written (a folder in its place) costs an opened PR only its pr-opened
// event: if the loop ended with the append's error, a conductor would lose the PR's line or its watch.
func TestLoopSaysOpenedWithEventsUnwritable(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	g.workFor = true
	g.reads.gql = []GraphQLList{loopTestGQL(loopTestRow(Mergeable, 1, 1))}
	loopTestOK(t, os.MkdirAll(filepath.Join(g.dir, events.LogFile), 0o755))
	loopTestOK(t, g.run())
	loopTestIs(t, "o/svc #2 story/y opened\n", g.out.String())
	loopTestNone(t, g.sleeps, "a poll that said a line paused")
}

// A story built in another repo is never red-scanned on a PR of the same branch here.
func TestLoopRedScanSkipsAnotherReposPR(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	g.l.Home = func(string) (string, bool) { return "o/api", true }
	g.reads.gql = []GraphQLList{loopTestGQL(loopTestRow(Mergeable, 1, 1))}
	g.seen("opened o/svc#2")
	loopTestCanceled(t, g.run())
	loopTestNone(t, g.red, "red-scanned a PR outside the story's repo")
}

// The red scan runs on a head of the watch's own story in the story's own repo, once its homes are
// resolved at the start; never for the lead's bare watch.
func TestLoopRedScanAsksTheStoryHome(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	homes := 0
	g.l.Home = func(slug string) (string, bool) { homes++; return loopTestRepo, slug == "y" }
	g.reads.gql = []GraphQLList{loopTestGQL(loopTestRow(Mergeable, 1, 1))}
	g.seen("opened o/svc#2")
	g.stop = 2
	loopTestCanceled(t, g.run())
	loopTestIs(t, 1, homes, "the homes are resolved once a watch")
	loopTestIs(t, []string{"o/svc " + loopTestSha + " y", "o/svc " + loopTestSha + " y"}, g.red)
}

// A failed GraphQL read is said once over two polls, and the REST reads stand in for it: the list,
// then the PR's mergeable state and its check runs (fx_watch_rest). If the said-once key is not kept,
// the second poll says it again and this goes red.
func TestLoopSaysAGraphQLFailureOnce(t *testing.T) {
	g := loopTestNew(t)
	g.reads.rest = []loopTestList{{}, {rows: []Row{{Number: 2, Head: loopTestSha, Branch: "story/y"}}}}
	g.reads.merge = map[int]string{2: Mergeable}
	g.reads.runs = map[string]Runs{loopTestSha: {Total: 1}}
	g.stop = 2
	loopTestOK(t, g.run())
	loopTestIs(t, "o/svc #2 story/y checks finished on 1234567\n", g.out.String())
	loopTestIs(t, "swarm: watch: the GraphQL read of o/svc failed (stub gh: GraphQL is off), so polls read it by REST until one succeeds\n", g.err.String())
	loopTestIs(t, "done "+loopTestSha+"\n", g.seenNow())
	loopTestIs(t, []string{"0.120"}, g.sleeps)
	loopTestIs(t, []string{"graphql o/svc", "rest o/svc", "graphql o/svc", "rest o/svc", "mergeable 2", "runs " + loopTestSha}, g.reads.calls)
}

// A waiting agent is said once; a poll that finds it waiting still says nothing; one that finds it no
// longer waiting forgets it; and its next wait is said again. watch-seen's waiting records follow,
// after its other records (diff_fixtures_watch_waiting.sh's project over four runs, WATCH_UNTIL past).
func TestLoopSaysAWaitingAgentOnceAndAgain(t *testing.T) {
	g := loopTestNew(t)
	past := loopTestNow.Unix() - 1
	g.l.Until = &past
	g.seen("opened o/svc#9")
	g.reads.gql = []GraphQLList{{Why: "stub gh: unexpected api graphql"}}
	for _, c := range []struct {
		name, waits, out, seen string
	}{
		{name: "a waits", waits: "a (Proceed?)", out: "agent(s) waiting: a (Proceed?)\n", seen: "opened o/svc#9\nwaiting a (Proceed?)\n"},
		{name: "a still waits", waits: "a (Proceed?)", seen: "opened o/svc#9\nwaiting a (Proceed?)\n"},
		{name: "a stopped", seen: "opened o/svc#9\n"},
		{name: "a waits again", waits: "a (Proceed?)", out: "agent(s) waiting: a (Proceed?)\n", seen: "opened o/svc#9\nwaiting a (Proceed?)\n"},
	} {
		g.out.Reset()
		var now []string
		if c.waits != "" {
			now = []string{c.waits}
		}
		g.l.Waiting = func(context.Context) ([]string, bool) { return now, true }
		loopTestOK(t, g.run(), c.name)
		loopTestIs(t, c.out, g.out.String(), c.name)
		loopTestIs(t, c.seen, g.seenNow(), c.name)
	}
	loopTestNone(t, g.sleeps, "WATCH_UNTIL past ends each run after its poll")
}

// A waiting read that fails changes nothing, and two agents waiting are said on one line.
func TestLoopWaitingReadFailedAndTwoAgents(t *testing.T) {
	g := loopTestNew(t)
	past := loopTestNow.Unix() - 1
	g.l.Until = &past
	g.seen("waiting a (Proceed?)")
	g.reads.gql = []GraphQLList{loopTestGQL()}
	g.l.Waiting = func(context.Context) ([]string, bool) { return nil, false }
	loopTestOK(t, g.run())
	loopTestNone(t, g.out.String())
	loopTestIs(t, "waiting a (Proceed?)\n", g.seenNow())
	g.l.Waiting = func(context.Context) ([]string, bool) { return []string{"a (Proceed?)", "c"}, true }
	loopTestOK(t, g.run())
	loopTestIs(t, "agent(s) waiting: a (Proceed?), c\n", g.out.String())
	loopTestIs(t, "waiting a (Proceed?)\nwaiting c\n", g.seenNow())
}

// The pause is the 60 s poll, scaled by 0.01, times the back-off's intervals, written as scaled writes
// it: 0.600, then 1.200 under 20% of REST's budget and 2.400 under 10%. Under 2% the watch waits until
// 5 s past the reset, unscaled, said on stderr. If the scaled pause loses its form, or the wait is
// scaled, this goes red.
func TestLoopPausesByTheBudget(t *testing.T) {
	reset := loopTestNow.Unix() + 3600
	soon := loopTestNow.Unix() + 120
	for _, c := range []struct {
		name, rate, sleep, said string
	}{
		{name: "no budget file", sleep: "0.600"},
		{name: "15% of the limit", rate: fmt.Sprintf("750 5000 %d\n", reset), sleep: "1.200"},
		{name: "5% of the limit", rate: fmt.Sprintf("250 5000 %d\n", reset), sleep: "2.400"},
		{name: "1% of the limit", rate: fmt.Sprintf("50 5000 %d\n", soon), sleep: "125",
			said: "swarm: watch: waiting for GitHub's API budget until " + ghrate.UTC(soon) + ", when it resets (50 of 5000 REST calls left)\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := loopTestNew(t)
			t.Setenv("SWARM_SLEEP_SCALE", "0.01")
			if c.rate != "" {
				loopTestOK(t, os.MkdirAll(filepath.Dir(g.l.Rate.File.Path), 0o755))
				loopTestOK(t, os.WriteFile(g.l.Rate.File.Path, []byte(c.rate), 0o644))
			}
			loopTestCanceled(t, g.run())
			loopTestIs(t, []string{c.sleep}, g.sleeps)
			if c.said != "" {
				loopTestHas(t, g.err.String(), c.said)
			}
		})
	}
}

// A poll by GraphQL pauses by GraphQL's budget, and one past one page counts its points too.
func TestLoopPausesByTheBudgetThePollSpent(t *testing.T) {
	reset := loopTestNow.Unix() + 3600
	g := loopTestNew(t)
	t.Setenv("SWARM_SLEEP_SCALE", "0.01")
	g.reads.gql = []GraphQLList{{Budget: []string{"750", "5000", fmt.Sprint(reset)}}}
	loopTestCanceled(t, g.run())
	loopTestIs(t, []string{"1.200"}, g.sleeps, "a GraphQL poll at 15% of its budget pauses twice its interval")
	gql, err := os.ReadFile(g.l.Rate.File.Path)
	loopTestOK(t, err)
	loopTestIs(t, fmt.Sprintf("graphql 750 5000 %d\n", reset), string(gql), "the poll's budget is kept")
}

// Each way a poll reads the list or a row's check runs is paused for by the budget it spent, and a
// nearly spent GraphQL budget sends each poll to REST, said once. If a reply past one page, or a REST
// read of a row the list gave no counts for, stopped counting, or REST's budget slowed a GraphQL poll,
// its case goes red.
func TestLoopPausesByEachReadsBudget(t *testing.T) {
	reset := loopTestNow.Unix() + 3600
	at := func(left int) []string { return []string{fmt.Sprint(left), "5000", fmt.Sprint(reset)} }
	line := func(left int) string { return fmt.Sprintf("%d 5000 %d\n", left, reset) }
	uncounted := Row{Number: 2, Head: loopTestSha, Branch: "story/y", Mergeable: Mergeable}
	for _, c := range []struct {
		name, rate, sleep string
		list              GraphQLList
		calls             map[string]int
		said              int
	}{
		{name: "past one page, GraphQL at 5%", list: GraphQLList{Why: "101 open PRs, past one page", Budget: at(250)}, sleep: "2.400", calls: map[string]int{"rest o/svc": 2}},
		{name: "GraphQL, REST at 1%", rate: line(50), list: GraphQLList{Budget: at(4000)}, sleep: "0.600", calls: map[string]int{"rest o/svc": 0}},
		{name: "a row with no counts, REST at 15%", rate: line(750), list: GraphQLList{Rows: []Row{uncounted}, Budget: at(4000)}, sleep: "1.200", calls: map[string]int{"runs " + loopTestSha: 2}},
		{name: "a row with no counts, GraphQL at 5%", rate: line(4000), list: GraphQLList{Rows: []Row{uncounted}, Budget: at(250)}, sleep: "2.400", calls: map[string]int{"runs " + loopTestSha: 2}},
		{name: "GraphQL at 1%", rate: "graphql " + line(50), sleep: "0.600", calls: map[string]int{"graphql o/svc": 0, "rest o/svc": 2}, said: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := loopTestNew(t)
			t.Setenv("SWARM_SLEEP_SCALE", "0.01")
			loopTestOK(t, os.MkdirAll(filepath.Dir(g.l.Rate.File.Path), 0o755))
			loopTestOK(t, os.WriteFile(g.l.Rate.File.Path, []byte(c.rate), 0o644))
			g.stop = 2
			g.reads.gql = []GraphQLList{c.list}
			g.reads.runs = map[string]Runs{loopTestSha: {Total: 1, Unrun: 1}}
			loopTestCanceled(t, g.run())
			loopTestIs(t, []string{c.sleep, c.sleep}, g.sleeps)
			for call, want := range c.calls {
				loopTestIs(t, want, g.reads.count(call), call)
			}
			loopTestIs(t, c.said, strings.Count(g.err.String(), "GraphQL budget is nearly spent"))
		})
	}
}

// Under WATCH_UNTIL, a pause longer than what is left sleeps only that, unscaled, and the first poll
// past it ends the watch with no line.
func TestLoopPauseStopsAtUntil(t *testing.T) {
	g := loopTestNew(t)
	until := loopTestNow.Unix() + 30
	g.l.Until = &until
	g.reads.gql = []GraphQLList{loopTestGQL()}
	g.l.Poll = 600
	g.stop = 2
	at := loopTestNow
	g.l.Now = func() time.Time { return at }
	sleep := func(ctx context.Context, arg string) error {
		g.sleeps = append(g.sleeps, arg)
		at = at.Add(31 * time.Second)
		return nil
	}
	g.l.Sleep = sleep
	loopTestOK(t, g.l.Run(context.Background()))
	loopTestIs(t, []string{"30"}, g.sleeps)
	loopTestNone(t, g.out.String())
}

// A context that ends during the pause ends the watch with its error, before the next poll, which
// would have said a line and written watch-seen (wf_sig's run: the first poll lists no PR, the second
// a finished one). If the loop ignores the context, the second poll runs and this goes red.
func TestLoopContextEndedMidPause(t *testing.T) {
	g := loopTestNew(t)
	g.seen()
	g.reads.gql = []GraphQLList{loopTestGQL(), loopTestGQL(loopTestRow(Mergeable, 1, 0))}
	loopTestCanceled(t, g.run())
	loopTestIs(t, []string{"0.120"}, g.sleeps)
	loopTestNone(t, g.out.String())
	loopTestNone(t, g.seenNow(), "a watch-seen line was written after the context ended")
	loopTestIs(t, 1, g.reads.gqlCalls)
}

// A context that ends between reads ends the watch before the next: a scoped watch records nothing of
// the list it ended during, no row of it is judged, and no other repo is read.
func TestLoopContextEndedBetweenReads(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	g.seen()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g.l.Repos = []string{loopTestRepo, "o/api"}
	g.reads.rest = []loopTestList{{rows: []Row{{Number: 2, Head: loopTestSha, Branch: "story/y"}}}}
	g.reads.onREST = cancel
	g.l.Sleep = func(context.Context, string) error { t.Error("paused after the context ended"); return nil }
	loopTestCanceled(t, g.l.Run(ctx))
	loopTestNone(t, g.out.String())
	loopTestNone(t, g.seenNow())
	if slices.Contains(g.reads.calls, "graphql o/api") {
		t.Error("read another repo after the context ended")
	}
}

// A context that ends during a row's read ends the watch with its error: the row's finished checks are
// neither said nor recorded.
func TestLoopContextEndedDuringARowsRead(t *testing.T) {
	g := loopTestNew(t)
	g.seen()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g.reads.gql = []GraphQLList{loopTestGQL(Row{Number: 2, Head: loopTestSha, Branch: "story/y", Mergeable: Mergeable})}
	g.reads.runs = map[string]Runs{loopTestSha: {Total: 1}}
	g.reads.onRuns = cancel
	g.l.Sleep = func(context.Context, string) error { t.Error("paused after the context ended"); return nil }
	loopTestCanceled(t, g.l.Run(ctx))
	loopTestNone(t, g.out.String())
	loopTestNone(t, g.seenNow())
}

// A context that ends during a row's mergeable read stops the row there: no red scan, which could step
// a story up, and no check-runs read.
func TestLoopContextEndedMidRowStopsItsReads(t *testing.T) {
	g := loopTestNew(t)
	g.epic()
	g.seen("opened o/svc#2")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g.l.Home = func(string) (string, bool) { return loopTestRepo, true }
	g.reads.gql = []GraphQLList{loopTestGQL(Row{Number: 2, Head: loopTestSha, Branch: "story/y"})}
	g.reads.merge = map[int]string{2: Mergeable}
	g.reads.runs = map[string]Runs{loopTestSha: {Total: 1}}
	g.reads.onMerge = cancel
	g.l.Sleep = func(context.Context, string) error { t.Error("paused after the context ended"); return nil }
	loopTestCanceled(t, g.l.Run(ctx))
	loopTestNone(t, g.red, "red-scanned after the context ended")
	loopTestIs(t, 0, g.reads.count("runs "+loopTestSha), "check runs read after the context ended")
	loopTestIs(t, "opened o/svc#2\nopen o/svc#2 y fin\n", g.seenNow())
}

// A context that ends during the merged read, the waiting read or epic-done's uncached list ends the
// watch with its error: the line that read would have said is neither said nor recorded, and no
// other PR is read.
func TestLoopContextEndedDuringALastRead(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(g *loopTestRig, cancel func())
		seen string
	}{
		{name: "merged", seen: "open o/svc#2 y fin\nopen o/svc#3 z fin\n", set: func(g *loopTestRig, cancel func()) {
			g.epic()
			g.workFor = true
			g.seen("open o/svc#2 y fin", "open o/svc#3 z fin")
			g.l.MergedState = func(_ string, n int) (string, bool) {
				if n != 2 {
					g.t.Errorf("read PR #%d after the context ended", n)
				}
				cancel()
				return MergedStateMerged, true
			}
		}},
		{name: "waiting", seen: "opened o/svc#9\n", set: func(g *loopTestRig, cancel func()) {
			g.seen("opened o/svc#9")
			g.l.Waiting = func(context.Context) ([]string, bool) { cancel(); return []string{"a (Proceed?)"}, true }
		}},
		{name: "epic-done", set: func(g *loopTestRig, cancel func()) {
			g.epic()
			g.reads.onEpic = cancel
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := loopTestNew(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			g.reads.gql = []GraphQLList{loopTestGQL()}
			c.set(g, cancel)
			g.l.Sleep = func(context.Context, string) error { t.Error("paused after the context ended"); return nil }
			loopTestCanceled(t, g.l.Run(ctx))
			loopTestNone(t, g.out.String())
			loopTestIs(t, c.seen, g.seenNow())
		})
	}
}

// loopTestOK fails the test at once on err.
func loopTestOK(t *testing.T, err error, what ...any) {
	t.Helper()
	if err != nil {
		t.Fatalf("%v: %v", what, err)
	}
}

// loopTestCanceled fails the test at once unless err is the context's cancel.
func loopTestCanceled(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the run ended with %v, not the context's cancel", err)
	}
}

// loopTestIs fails the test unless got is want.
func loopTestIs(t *testing.T, want, got any, what ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%v: want %q, got %q", what, want, got)
	}
}

// loopTestNone fails the test unless got is empty.
func loopTestNone(t *testing.T, got any, what ...any) {
	t.Helper()
	if v := reflect.ValueOf(got); v.IsValid() && v.Len() != 0 {
		t.Errorf("%v: want none, got %q", what, got)
	}
}

// loopTestHas fails the test unless got holds want.
func loopTestHas(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Errorf("want %q in %q", want, got)
	}
}

// A story filed after the watch started is watched from the next poll, and one removed is not: the heads
// are read again at the start of each poll. If the per-poll Rescope read goes, the first case says no
// opened line and the second still says one.
func TestLoopRescopesHeadsEachPoll(t *testing.T) {
	row := loopTestGQL(loopTestRow(Mergeable, 1, 1))
	for _, c := range []struct {
		name  string
		heads [][]string // the heads each poll's read gives, the last one for every poll after
		lists []GraphQLList
		out   string
	}{
		{name: "a story added mid-run", heads: [][]string{{"-"}, {"-", "story/y"}},
			lists: []GraphQLList{row, row}, out: "o/svc #2 story/y opened\n"},
		{name: "a story removed mid-run", heads: [][]string{{"-", "story/y"}, {"-"}},
			lists: []GraphQLList{loopTestGQL(), row}},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := loopTestNew(t)
			g.workFor = true
			g.l.Heads, g.l.Scope = []string{"-"}, "-"
			polls := 0
			g.l.Rescope = func() []string {
				polls++
				return c.heads[min(polls, len(c.heads))-1]
			}
			g.reads.gql = c.lists
			g.stop = 2
			err := g.run()
			if c.out != "" {
				loopTestOK(t, err)
				loopTestNone(t, g.sleeps[1:], "the poll that said a line paused")
			}
			loopTestIs(t, c.out, g.out.String())
			loopTestIs(t, 2, polls)
		})
	}
}
