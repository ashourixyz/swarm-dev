package closeagent

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// The PR lists failed_build gives: every PR closed, two open (one with no head), none.
const (
	closeTestClosed = `[{"number":1,"state":"CLOSED","url":"https://github.com/o/r/pull/1","autoMergeRequest":null,"headRefOid":"aaa"}]`
	closeTestOpen   = `[{"number":2,"state":"OPEN","url":"https://github.com/o/r/pull/2","autoMergeRequest":null,"headRefOid":"bbb"},` +
		`{"number":3,"state":"OPEN","url":"https://github.com/o/r/pull/3","autoMergeRequest":null,"headRefOid":null}]`
	closeTestNone = `[]`
)

// The frame's step-up exits, as bin/lib/lifecycle.sh sets them.
const (
	closeTestPartway = 4
	closeTestBusy    = 5
	// closeTestLongConduct is a builder's slug past CutLen that starts with conduct-.
	closeTestLongConduct = "conduct-a-story-slug-well-past-the-agent-name-cut"
)

// closeTestLong is a 33-character name, one past the cut, whose incident needs its slug passed.
const closeTestLong = "a-story-slug-of-thirty-three-char"

// closeFake answers each rule Close calls as its fields say, and logs each call in order.
type closeFake struct {
	calls      []string
	prs        string
	found      FailedResult
	refuseWhy  string
	busyWhy    string
	role       string
	holdWhy    string
	holdErr    error
	shut       ShutResult
	shutErr    error
	ladder     int
	lost       string
	resolveErr error
}

func (f *closeFake) log(format string, a ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, a...))
}

// deps is CloseDeps over f, the story files under dir's docs board, with goal as given.
func (f *closeFake) deps(dir string, goal bool, out, errOut *bytes.Buffer) CloseDeps {
	lock := func(string, time.Duration) (func() error, error) { return func() error { return nil }, nil }
	r := frontmatter.Reader{Store: store.Files{}, Board: filepath.Join(dir, "docs"), ProjectDir: dir}
	return CloseDeps{
		Panes: Panes{Shut: func(n string) (ShutResult, error) { f.log("shut %s", n); return f.shut, f.shutErr }},
		Builds: Builds{
			Resolve: func(s string) (string, string, error) {
				f.log("resolve %s", s)
				return "/src", "/src-wt/" + s, f.resolveErr
			},
			Failed: func(s string, drop bool) (string, FailedResult) {
				f.log("failed %s drop=%t", s, drop)
				return f.prs, f.found
			},
			Impossible: func(s string) (string, bool) { f.log("refused? %s", s); return f.refuseWhy, f.refuseWhy != "" },
			Unpushed: func(src, wt, s string) (string, bool) {
				f.log("unpushed %s %s %s", src, wt, s)
				return f.lost, f.lost != ""
			},
			Clear: func(src, wt, s, why, prs string, drop bool) error {
				f.log("clear %s %s %s|%s|%s|drop=%t", src, wt, s, why, prs, drop)
				return nil
			},
		},
		Writer:        frontmatter.Writer{Reader: r, Lock: lock, CheckKeys: true},
		GoalOn:        goal,
		StepUpPartway: closeTestPartway,
		StepUpBusy:    closeTestBusy,
		Keep: func(s, cause string, urls, heads []string) error {
			f.log("keep %s|%s|%s|%s", s, cause, strings.Join(urls, " "), strings.Join(heads, " "))
			return nil
		},
		BackToReady: func(s string) error { f.log("back %s", s); return nil },
		Busy:        func(n string) (string, bool) { f.log("busy? %s", n); return f.busyWhy, f.busyWhy != "" },
		Role: func(n string) string {
			if n != agentnames.Cut(n, CutLen) {
				return "" // agents.tsv holds only cut names
			}
			return f.role
		},
		Held: func(s string) (string, bool, error) {
			f.log("hold? %s", s)
			return f.holdWhy, f.holdWhy != "", f.holdErr
		},
		ImpossibleStory: func(s, prs string, listed bool) error { f.log("impossible-story %s|%s|%t", s, prs, listed); return nil },
		HeldStory:       func(s, cause, prs string) error { f.log("held-story %s|%s|%s", s, cause, prs); return nil },
		EscalateStory:   func(s string, n int, prs string) error { f.log("escalate %s|%d|%s", s, n, prs); return nil },
		RecordIncident:  func(n, outcome, s string) error { f.log("incident %s|%s|%s", n, outcome, s); return nil },
		LadderStep:      func(s, trigger string) int { f.log("ladder %s %s", s, trigger); return f.ladder },
		Out:             out,
		Err:             errOut,
	}
}

// closeStory writes story slug under dir's docs board with the front-matter lines given; none writes
// no story file.
func closeStory(t *testing.T, dir, slug string, fm []string) {
	t.Helper()
	if fm == nil {
		return
	}
	path := filepath.Join(dir, "docs", "stories", slug+".md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\n"+strings.Join(append(fm, ""), "\n")+"---\n\n# "+slug+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The rules' calls a whole close of s1 makes, by path. Each is bash's call with its arguments.
const (
	closeShut      = "shut s1"
	closeResolve   = "resolve s1"
	closeUnpushed  = "unpushed /src /src-wt/s1 s1"
	closeBack      = "back s1"
	closeFailedOff = "failed s1 drop=false"
	closeFailedOn  = "failed s1 drop=true"
	closeIncident  = "incident s1|idle-no-pr: closed (%s) with no open or merged PR on story/s1|s1"
	closeLadder    = "ladder s1 no-pr"
	closeAttempt   = "clear /src /src-wt/s1 s1|attempt %d at s1 failed|%s|drop=%t"
	closeEscalate  = "escalate s1|%d|%s"
	closeHeldClear = "clear /src /src-wt/s1 s1|the build of s1 stopped (%s), which is not an attempt|%s|drop=%t"
)

const closeReadyStory = "status: ready"

type closeCase struct {
	name, slug, cause string
	drop, goal        bool
	fm                []string
	fake              closeFake
	err, out, errOut  string
	calls             []string
	attempts          string
}

// run is one close of tc over a fresh project: its error, output, calls and attempts: after. <dir> in
// errOut stands for the project's temp dir.
func (tc closeCase) run(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	slug := tc.slug
	if slug == "" {
		slug = "s1"
	}
	closeStory(t, dir, slug, tc.fm)
	var out, errOut bytes.Buffer
	d := tc.fake.deps(dir, tc.goal, &out, &errOut)
	err := Close(d, slug, tc.cause, tc.drop)
	if got := fmt.Sprint(err); (tc.err == "" && err != nil) || (tc.err != "" && got != tc.err) {
		t.Errorf("error:\n got %s\nwant %s", got, tc.err)
	}
	closeWant(t, "stdout", out.String(), tc.out)
	closeWant(t, "stderr", errOut.String(), strings.ReplaceAll(tc.errOut, "<dir>", dir))
	if !slices.Equal(tc.fake.calls, tc.calls) {
		t.Errorf("calls:\n got %q\nwant %q", tc.fake.calls, tc.calls)
	}
	if tc.fm != nil {
		got, _, rerr := d.Writer.GetFM(d.Writer.Board+"/stories/"+slug+".md", closeKeyAttempts)
		if rerr != nil {
			t.Fatal(rerr)
		}
		closeWant(t, "attempts:", strings.TrimRight(string(got), "\n"), tc.attempts)
	}
}

// closeWant fails t when got is not want, naming what.
func closeWant(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// Each word close takes is a cause and nothing else is, and CLOSE_CAUSES' prose is bash's. If a word
// were dropped or another let in, a check goes red.
func TestIsCause(t *testing.T) {
	words := []string{"met", "impossible", "stalled", "bound", "paused", "cleared-on-error"}
	for _, w := range words {
		if !IsCause(w) {
			t.Errorf("IsCause(%q) is false", w)
		}
	}
	for _, w := range []string{"", "done", "met ", " met", "met impossible", "cleared", "MET", "paused-x"} {
		if IsCause(w) {
			t.Errorf("IsCause(%q) is true", w)
		}
	}
	if !slices.Equal(closeCauseWords, words) {
		t.Errorf("closeCauseWords: got %q, want %q", closeCauseWords, words)
	}
	closeWant(t, "Causes", Causes(), "met, impossible, stalled, bound, paused or cleared-on-error")
}

// The refusals before a build is decided, each with bash's die text and nothing closed. If the cause,
// busy, goal or impossible check were dropped or moved after Failed, a case goes red on its error or
// its calls.
func TestCloseRefusals(t *testing.T) {
	for _, tc := range []closeCase{
		{name: "an unknown cause", cause: "done", fm: []string{closeReadyStory},
			err: "close: the cause must be met, impossible, stalled, bound, paused or cleared-on-error (swarm.sh close <name> [cause])"},
		{name: "a busy conductor", slug: "conduct-e1", fake: closeFake{busyWhy: "is working"},
			err:   "close: conduct-e1 is working, so nothing was closed: close it again once it is idle and no Finish PR of its is open. A swarm.sh merge --board that lands its Finish PR closes conduct-e1 itself, once that merge has exited and conduct-e1 is idle, as this close was tried",
			calls: []string{"busy? conduct-e1"}},
		{name: "a builder whose slug starts conduct- is never asked busy", slug: "conduct-e1", fm: []string{"status: done"},
			calls: []string{"failed conduct-e1 drop=false", "shut conduct-e1"}},
		{name: "a conductor recorded as conduct with its Finish PR open", slug: "conduct-e1",
			fake:  closeFake{role: "conduct", busyWhy: "has its Finish PR https://github.com/o/r/pull/9 open, and the swarm.sh merge --board that lands it may be running in its pane"},
			err:   "close: conduct-e1 has its Finish PR https://github.com/o/r/pull/9 open, and the swarm.sh merge --board that lands it may be running in its pane, so nothing was closed: close it again once it is idle and no Finish PR of its is open. A swarm.sh merge --board that lands its Finish PR closes conduct-e1 itself, once that merge has exited and conduct-e1 is idle, as this close was tried",
			calls: []string{"busy? conduct-e1"}},
		{name: "a builder recorded as code, its story merged and gone, closes with no Finish PR check", slug: "conduct-e1",
			fake:  closeFake{role: "code-risky", busyWhy: "is working"},
			calls: []string{"failed conduct-e1 drop=false", "shut conduct-e1"}},
		{name: "a builder with a long slug, recorded under its cut, closes with no Finish PR check", slug: closeTestLongConduct,
			fake:  closeFake{role: "code", busyWhy: "is working"},
			calls: []string{"failed " + closeTestLongConduct + " drop=false", "shut " + closeTestLongConduct}},
		{name: "goal on with no cause", goal: true, fm: []string{closeReadyStory},
			err:   "close: with goal on, s1's story is still ready, so say why its builder stopped: swarm.sh close s1 <cause>, the cause one of met, impossible, stalled, bound, paused or cleared-on-error",
			calls: []string{"hold? s1"}},
		{name: "goal on with no cause, under the lead's hold", goal: true, fm: []string{closeReadyStory},
			fake: closeFake{holdWhy: "the lead"}, calls: []string{"hold? s1", closeFailedOff, closeShut}},
		{name: "goal on with no cause, the hold not read", goal: true, fm: []string{closeReadyStory},
			fake:  closeFake{holdErr: errors.New("close: the lead's holds in /p/.swarm/events.tsv could not be read (exit 2), so whether s1 is held is not known; nothing was done")},
			err:   "close: the lead's holds in /p/.swarm/events.tsv could not be read (exit 2), so whether s1 is held is not known; nothing was done",
			calls: []string{"hold? s1"}},
		{name: "goal on with no cause, a story in review", goal: true, fm: []string{"status: review"},
			calls: []string{closeFailedOff, closeShut}},
		{name: "goal on with a cause", goal: true, cause: "met", fm: []string{closeReadyStory},
			calls: []string{closeFailedOff, closeShut}},
		{name: "impossible refused", cause: "impossible", fm: []string{"status: review"},
			fake:  closeFake{refuseWhy: "its story is review, not ready"},
			err:   "close: s1 cannot be closed impossible, because its story is review, not ready; nothing was closed",
			calls: []string{"refused? s1"}},
		{name: "impossible while a PR is merging", cause: "impossible", fm: []string{closeReadyStory},
			fake:  closeFake{found: FailedMerging},
			err:   "close: a PR on story/s1 merged or is merging (auto-merge set), so s1 cannot be closed impossible: clearing its build would delete the branch under that PR; nothing was closed",
			calls: []string{"refused? s1", closeFailedOff}},
		{name: "impossible with the PRs not listed", cause: "impossible", fm: []string{closeReadyStory},
			err:   "close: s1's PRs were not listed (no builder open, or gh could not list them), so a PR may be open: swarm.sh close s1 impossible --drop clears its build anyway; nothing was closed",
			calls: []string{"refused? s1", closeFailedOff}},
		{name: "a PR list that does not parse", fm: []string{closeReadyStory}, fake: closeFake{found: FailedBuild, prs: "not json"},
			err: "close: s1's PR list could not be read, so nothing was closed or counted", calls: []string{closeFailedOff}},
	} {
		t.Run(tc.name, tc.run)
	}
}

// Each cause on a failed build with an open PR: a counted cause keeps it (Keep, with the open URLs
// and heads, - for none), and a cause that hands the story on is refused. If the refusal went or Keep
// got a closed PR or no -, a case goes red.
func TestCloseOpenPR(t *testing.T) {
	open := closeFake{found: FailedBuild, prs: closeTestOpen}
	for _, cause := range []string{"", "met", "stalled", "bound"} {
		closeCase{cause: cause, fm: []string{closeReadyStory}, fake: open,
			calls: []string{closeFailedOff, "keep s1|" + cause + "|https://github.com/o/r/pull/2 https://github.com/o/r/pull/3|bbb -"}}.
			runNamed(t, "kept: "+cause)
	}
	for _, cause := range []string{"impossible", "paused", "cleared-on-error"} {
		var calls []string
		if cause == "impossible" {
			calls = append(calls, "refused? s1")
		}
		closeCase{cause: cause, fm: []string{closeReadyStory}, fake: open,
			err:   "close: s1's PR https://github.com/o/r/pull/2 https://github.com/o/r/pull/3 is open, and a " + cause + " close hands the story to the lead and clears its build, closing that PR: run swarm.sh close s1 " + cause + " --drop for that, or close it with no cause (met, stalled or bound with goal on) to keep the PR in review; nothing was closed",
			calls: append(calls, closeFailedOff)}.runNamed(t, "refused: "+cause)
	}
}

// runNamed runs tc as subtest name.
func (tc closeCase) runNamed(t *testing.T, name string) { t.Run(name, tc.run) }

// Each cause on a failed build with no open PR, with and without drop, with every PR closed (no open
// or merged PR, so an idle-no-pr for a builder that stopped of itself) and with an open PR under drop
// (no incident). If the unpushed check were skipped, attempts raised for a cause that counts none, a
// hold or hand-on left out, or drop not passed on, a case goes red.
func TestCloseCauses(t *testing.T) {
	closed := closeFake{found: FailedBuild, prs: closeTestClosed, ladder: 1}
	openDrop := closeFake{found: FailedBuild, prs: closeTestOpen, ladder: 1}
	counted := func(failed string, prs string, drop bool, pre ...string) []string {
		calls := append([]string{failed, "hold? s1"}, pre...)
		return append(calls, closeShut, closeResolve, closeUnpushed, closeBack,
			fmt.Sprintf(closeAttempt, 1, prs, drop), fmt.Sprintf(closeEscalate, 1, prs))
	}
	idle := func(cause string) []string { return []string{fmt.Sprintf(closeIncident, cause), closeLadder} }
	held := func(failed, cause, prs string, drop bool) []string {
		return []string{failed, closeShut, closeResolve, closeUnpushed, "held-story s1|" + cause + "|" + prs, closeBack,
			fmt.Sprintf(closeHeldClear, cause, prs, drop)}
	}
	impossible := func(prs string, drop bool) []string {
		return []string{"refused? s1", map[bool]string{false: closeFailedOff, true: closeFailedOn}[drop], closeShut, closeResolve, closeUnpushed,
			"impossible-story s1|" + prs + "|true",
			fmt.Sprintf("clear /src /src-wt/s1 s1|the build of s1 stopped (impossible), which is not an attempt|%s|drop=%t", prs, drop)}
	}
	for _, tc := range []closeCase{
		{name: "no cause", fake: closed, calls: counted(closeFailedOff, closeTestClosed, false, idle("no cause")...), attempts: "1"},
		{name: "met", cause: "met", fake: closed, calls: counted(closeFailedOff, closeTestClosed, false, idle("met")...), attempts: "1"},
		{name: "bound", cause: "bound", fake: closed, calls: counted(closeFailedOff, closeTestClosed, false, idle("bound")...), attempts: "1"},
		{name: "stalled", cause: "stalled", fake: closed, calls: counted(closeFailedOff, closeTestClosed, false), attempts: "1"},
		{name: "impossible", cause: "impossible", fake: closed, calls: impossible(closeTestClosed, false)},
		{name: "paused", cause: "paused", fake: closed, calls: held(closeFailedOff, "paused", closeTestClosed, false)},
		{name: "cleared-on-error", cause: "cleared-on-error", fake: closed, calls: held(closeFailedOff, "cleared-on-error", closeTestClosed, false)},
		{name: "no cause, drop", drop: true, fake: openDrop, calls: counted(closeFailedOn, closeTestOpen, true), attempts: "1"},
		{name: "met, drop", cause: "met", drop: true, fake: openDrop, calls: counted(closeFailedOn, closeTestOpen, true), attempts: "1"},
		{name: "stalled, drop", cause: "stalled", drop: true, fake: openDrop, calls: counted(closeFailedOn, closeTestOpen, true), attempts: "1"},
		{name: "impossible, drop", cause: "impossible", drop: true, fake: openDrop, calls: impossible(closeTestOpen, true)},
		{name: "paused, drop", cause: "paused", drop: true, fake: openDrop, calls: held(closeFailedOn, "paused", closeTestOpen, true)},
		{name: "cleared-on-error, drop", cause: "cleared-on-error", drop: true, fake: openDrop,
			calls: held(closeFailedOn, "cleared-on-error", closeTestOpen, true)},
	} {
		tc.fm = []string{closeReadyStory}
		t.Run(tc.name, tc.run)
	}
}

// A close that ends no build: nothing counted or cleared; with drop it says not dropped:, an
// impossible --drop is handed on and cleared with no list ([]), with its unpushed check, and paused
// or cleared-on-error says not held: for a story an agent builds. If the unpushed check were skipped
// for impossible, a case goes red on its stderr and its calls.
func TestCloseNoBuild(t *testing.T) {
	const notDropped = "not dropped: s1 has no build this close can drop (it is neither ready nor in review or held with a PR open, its builder is closed with no PR open, a PR merged or is merging, or gh could not list its PRs)\n"
	for _, tc := range []closeCase{
		{name: "bare", fm: []string{closeReadyStory}, calls: []string{closeFailedOff, closeShut}},
		{name: "drop", drop: true, fm: []string{closeReadyStory}, out: notDropped, calls: []string{closeFailedOn, closeShut}},
		{name: "drop with no story file", drop: true, calls: []string{closeFailedOn, closeShut}},
		{name: "impossible, drop", cause: "impossible", drop: true, fm: []string{closeReadyStory},
			calls: []string{"refused? s1", closeFailedOn, closeShut, closeResolve, closeUnpushed, "impossible-story s1||false",
				"clear /src /src-wt/s1 s1|the build of s1 stopped (impossible), which is not an attempt|[]|drop=true"}},
		{name: "impossible, drop, unpushed work", cause: "impossible", drop: true, fm: []string{closeReadyStory},
			fake:   closeFake{lost: "1 commit(s) origin does not have, 0 tracked file(s) changed and not committed, 0 new file(s) not added"},
			errOut: "swarm: s1: kept its worktree /src-wt/s1 and branch story/s1 in /src: 1 commit(s) origin does not have, 0 tracked file(s) changed and not committed, 0 new file(s) not added. So this close closed its pane only, and nothing was counted, held, handed on or cleared. Push the work, and swarm.sh restart s1 starts its builder there again, or remove the worktree and branch by hand once the work is not wanted\n",
			calls:  []string{"refused? s1", closeFailedOn, closeShut, closeResolve, closeUnpushed}},
		{name: "paused, an agent's ready story", cause: "paused", fm: []string{closeReadyStory},
			out:   "not held: s1 (paused) ended no build here (no builder open, a PR merged or merging, or gh could not list its PRs), so its story is as it was: list it for the lead and do not start it again\n",
			calls: []string{closeFailedOff, closeShut, "refused? s1"}},
		{name: "cleared-on-error, a story no agent builds", cause: "cleared-on-error", fm: []string{"status: done"},
			fake: closeFake{refuseWhy: "its story is done, not ready"}, calls: []string{closeFailedOff, closeShut, "refused? s1"}},
	} {
		t.Run(tc.name, tc.run)
	}
}

// The idle-no-pr incident and the ladder: off (the close goes on), stepped up (it ends there),
// partway and busy (each dies). The incident carries the slug, so a 33-character name keeps its
// slug=. If the slug were dropped from the incident call, or a step-up's exit read wrong, a case goes red.
func TestCloseIdleNoPR(t *testing.T) {
	closed := func(ladder int) closeFake { return closeFake{found: FailedBuild, prs: closeTestNone, ladder: ladder} }
	long := "incident " + closeTestLong + "|idle-no-pr: closed (no cause) with no open or merged PR on story/" + closeTestLong + "|" + closeTestLong
	for _, tc := range []closeCase{
		{name: "the ladder off, a 33-character name", slug: closeTestLong, fake: closed(1), attempts: "1",
			calls: []string{"failed " + closeTestLong + " drop=false", "hold? " + closeTestLong, long, "ladder " + closeTestLong + " no-pr",
				"shut " + closeTestLong, "resolve " + closeTestLong, "unpushed /src /src-wt/" + closeTestLong + " " + closeTestLong, "back " + closeTestLong,
				"clear /src /src-wt/" + closeTestLong + " " + closeTestLong + "|attempt 1 at " + closeTestLong + " failed|[]|drop=false",
				"escalate " + closeTestLong + "|1|[]"}},
		{name: "stepped up", fake: closed(0),
			calls: []string{closeFailedOff, "hold? s1", fmt.Sprintf(closeIncident, "no cause"), closeLadder}},
		{name: "partway", fake: closed(closeTestPartway),
			err:   "close: s1's step-up failed partway, after its builder was closed, so nothing more was closed or counted; wait --lead tells the lead, so leave s1 alone",
			calls: []string{closeFailedOff, "hold? s1", fmt.Sprintf(closeIncident, "no cause"), closeLadder}},
		{name: "busy", fake: closed(closeTestBusy),
			err:   "close: another step-up or a restart of s1 is running and may be starting its next builder, so nothing was closed or counted: wait on s1, then close it if it still needs closing",
			calls: []string{closeFailedOff, "hold? s1", fmt.Sprintf(closeIncident, "no cause"), closeLadder}},
	} {
		tc.fm = []string{closeReadyStory}
		t.Run(tc.name, tc.run)
	}
}

// The lead's hold on a counted close: a pause, with no incident, step-up or attempt, and a hold that
// cannot be read dies before the pane closes. A cause that counts nothing never reads it. If the hold
// were skipped, or the pause counted an attempt, a case goes red.
func TestCloseLeadHold(t *testing.T) {
	under := closeFake{found: FailedBuild, prs: closeTestClosed, holdWhy: "re-scoping"}
	for _, tc := range []closeCase{
		{name: "paused under the hold", fake: under,
			out: "paused: s1 is held by the lead (re-scoping), so this close counted no attempt and started no step-up; swarm.sh hold --release s1 lets a conductor start it again\n",
			calls: []string{closeFailedOff, "hold? s1", closeShut, closeResolve, closeUnpushed, closeBack,
				"clear /src /src-wt/s1 s1|the build of s1 stopped under the lead's hold (re-scoping), which is not an attempt|" + closeTestClosed + "|drop=false"}},
		{name: "a hold that cannot be read", fake: closeFake{found: FailedBuild, prs: closeTestClosed, holdErr: errors.New("close: the lead's holds could not be read")},
			err: "close: the lead's holds could not be read", calls: []string{closeFailedOff, "hold? s1"}},
		{name: "paused never reads the hold", cause: "paused", fake: under,
			calls: []string{closeFailedOff, closeShut, closeResolve, closeUnpushed, "held-story s1|paused|" + closeTestClosed, closeBack,
				fmt.Sprintf(closeHeldClear, "paused", closeTestClosed, false)}},
	} {
		tc.fm = []string{closeReadyStory}
		t.Run(tc.name, tc.run)
	}
}

// After the build is decided: a pane kept says not closed, a refused one says nothing more (it said
// why), and a die in Shut ends the close; unpushed work keeps the worktree and branch, telling a ready
// story with no hold to restart; a repo Resolve cannot find clears nothing; and a bad attempts: value
// counts and clears nothing. If a kept pane went on, the restart line went to a held child, or a bad
// value were counted, a case goes red.
func TestCloseAfterShut(t *testing.T) {
	build := func(f closeFake) closeFake { f.found, f.prs, f.ladder = FailedBuild, closeTestOpen, 1; return f }
	const lost = "0 commit(s) origin does not have, 2 tracked file(s) changed and not committed, 1 new file(s) not added"
	for _, tc := range []closeCase{
		{name: "the pane kept", drop: true, fm: []string{closeReadyStory}, fake: build(closeFake{shut: ShutKept}),
			out:   "not closed: s1's pane is still open, so nothing was counted or cleared; close it again once herdr answers\n",
			calls: []string{closeFailedOn, "hold? s1", closeShut}},
		{name: "the pane refused", drop: true, fm: []string{closeReadyStory}, fake: build(closeFake{shut: ShutRefused}),
			calls: []string{closeFailedOn, "hold? s1", closeShut}},
		{name: "Shut dies", drop: true, fm: []string{closeReadyStory}, fake: build(closeFake{shutErr: errors.New("close: s1's pane p1 could not be closed, so it is still open")}),
			err: "close: s1's pane p1 could not be closed, so it is still open", calls: []string{closeFailedOn, "hold? s1", closeShut}},
		{name: "unpushed work, a held child", drop: true, fm: []string{"status: blocked", "held_by: p1"}, fake: build(closeFake{lost: lost}),
			errOut: "swarm: s1: kept its worktree /src-wt/s1 and branch story/s1 in /src: " + lost + ". So this close closed its pane only, and nothing was counted, held, handed on or cleared. Push the work, or remove the worktree and branch by hand once the work is not wanted\n",
			calls:  []string{closeFailedOn, "hold? s1", closeShut, closeResolve, closeUnpushed}},
		{name: "unpushed work, a ready story", drop: true, fm: []string{closeReadyStory}, fake: build(closeFake{lost: lost}),
			errOut: "swarm: s1: kept its worktree /src-wt/s1 and branch story/s1 in /src: " + lost + ". So this close closed its pane only, and nothing was counted, held, handed on or cleared. Push the work, and swarm.sh restart s1 starts its builder there again, or remove the worktree and branch by hand once the work is not wanted\n",
			calls:  []string{closeFailedOn, "hold? s1", closeShut, closeResolve, closeUnpushed}},
		{name: "no repo found", drop: true, fm: []string{closeReadyStory}, attempts: "1",
			fake:   build(closeFake{resolveErr: errors.New("repo r2 is not in repos")}),
			errOut: "swarm: s1: repo r2 is not in repos; nothing cleared\n",
			calls:  []string{closeFailedOn, "hold? s1", closeShut, closeResolve, closeBack, fmt.Sprintf(closeEscalate, 1, closeTestOpen)}},
		{name: "a bad attempts value", drop: true, fm: []string{closeReadyStory, "attempts: x"}, fake: build(closeFake{}), attempts: "x",
			calls: []string{closeFailedOn, "hold? s1", closeShut, closeResolve, closeUnpushed}},
		{name: "a leading zero", drop: true, fm: []string{closeReadyStory, "attempts: 01"}, fake: build(closeFake{}), attempts: "01",
			calls: []string{closeFailedOn, "hold? s1", closeShut, closeResolve, closeUnpushed}},
		{name: "the escalate call on the third attempt", drop: true, fm: []string{closeReadyStory, "attempts: 2"}, fake: build(closeFake{}), attempts: "3",
			calls: []string{closeFailedOn, "hold? s1", closeShut, closeResolve, closeUnpushed, closeBack,
				fmt.Sprintf(closeAttempt, 3, closeTestOpen, true), fmt.Sprintf(closeEscalate, 3, closeTestOpen)}},
	} {
		if strings.Contains(tc.name, "attempts value") || tc.name == "a leading zero" {
			v := strings.TrimPrefix(tc.fm[1], "attempts: ")
			tc.errOut = "swarm: <dir>/docs/stories/s1.md: attempts must be a non-negative whole number, not '" + v + "'; this failed build is not counted or cleared\n"
		}
		t.Run(tc.name, tc.run)
	}
}
