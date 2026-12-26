package guard

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// runTree is the tree Run's cases read, with no symlinks: a path is a folder, a file with its text, or
// nothing. /main is a main checkout with a .claude/swarm/, and /main-wt and /wt2 its worktrees, the first
// with a .claude/swarm/ of its own, as swarm-dev's tracked one gives each worktree. /solo is a project
// outside git, /out a folder in no project and no git, /board a board, /bare a board with no config, and
// /odd one whose config is a folder.
type runTree struct {
	iface.Store
	dirs  map[string]bool
	files map[string]string
}

// newRunTree is runTree with agents for /main/.swarm/agents.tsv.
func newRunTree(agents string) runTree {
	t := runTree{dirs: map[string]bool{}, files: map[string]string{
		"/board/.claude/swarm/config": "", "/main/.swarm/agents.tsv": agents,
	}}
	for _, d := range []string{
		"/main/.git", "/main/.claude/swarm", "/main/.swarm", "/main-wt/sub", "/main-wt/.claude/swarm", "/wt2/sub",
		"/solo/.claude/swarm", "/out", "/board/.claude/swarm", "/bare/.claude/swarm", "/odd/.claude/swarm/config",
	} {
		for ; d != "/"; d = path.Dir(d) {
			t.dirs[d] = true
		}
	}
	t.dirs["/"] = true
	return t
}

func (s runTree) Stat(p string) (fs.FileInfo, error) {
	p = path.Clean(p)
	if s.dirs[p] {
		return checkoutInfo{mode: fs.ModeDir}, nil
	}
	if _, ok := s.files[p]; ok {
		return checkoutInfo{}, nil
	}
	return nil, fs.ErrNotExist
}

func (s runTree) Lstat(p string) (fs.FileInfo, error) { return s.Stat(p) }

func (s runTree) RealPath(p string) (string, error) {
	if p = path.Clean(p); s.dirs[p] {
		return p, nil
	}
	return "", fs.ErrNotExist
}

func (s runTree) ReadFile(p string) ([]byte, error) {
	if text, ok := s.files[path.Clean(p)]; ok {
		return []byte(text), nil
	}
	return nil, fs.ErrNotExist
}

// runRepo is git for Run's cases: rev-parse in a folder under one of runTree's checkouts gives its top
// and the common git dir, and fails anywhere else. A git run in cut is cut short by gitBound.
type runRepo struct {
	iface.Repo
	cut string
}

// runCheckouts is each checkout's top, and its repo's common git dir.
var runCheckouts = map[string]string{"/main": "/main/.git", "/main-wt": "/main/.git", "/wt2": "/main/.git"}

func (r runRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	if call.Dir == r.cut {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	for top, common := range runCheckouts {
		if call.Dir == top || strings.HasPrefix(call.Dir, top+"/") {
			return iface.GitResult{Stdout: top + "\n" + common + "\n"}, nil
		}
	}
	return iface.GitResult{Code: 128}, nil
}

// runSpy is a fake list of rules: the merge rule, fail-closed, and the lose-work rule, fail-open, each
// giving its error and keeping the calls it saw.
type runSpy struct {
	closed, open       error
	closedSaw, openSaw []Call
	openFirst          bool // the lose-work rule ran before the merge rule
}

func (s *runSpy) rules() []Rule {
	return []Rule{
		{Name: RulesLoseWork, Check: func(c Call) error {
			s.openFirst = s.openFirst || len(s.closedSaw) == 0
			s.openSaw = append(s.openSaw, c)
			return s.open
		}},
		{Name: RulesMerge, FailClosed: true, Check: func(c Call) error {
			s.closedSaw = append(s.closedSaw, c)
			return s.closed
		}},
	}
}

// runDeps is the deps of an agent's call, or of the lead's for "", with board as its board.
func runDeps(agent, board string) RunDeps {
	return RunDeps{Repo: runRepo{}, Store: newRunTree(""), Agent: agent, Board: board, Version: "0.48.10"}
}

// runCall is a call of code from the worktree /main-wt.
func runCall(code string) CallRead { return CallRead{Code: code, IsCode: true, Cwd: "/main-wt/sub"} }

// runSame reports whether two verdicts are the same.
func runSame(a, b RunVerdict) bool {
	return a.Code == b.Code && a.Message == b.Message && a.Outcome == b.Outcome && a.LogDir == b.LogDir &&
		slices.Equal(a.Tail, b.Tail) && a.Version == b.Version
}

// runFailedLine is the hook's check-failed line for class, written out here, so a change to Run's goes red.
func runFailedLine(class string) string {
	return "merge-guard: the check failed (" + class + "), so a call that says merge is refused"
}

// runUnsafe is the refusal of a gh pr checks loop.
func runUnsafe(t *testing.T) *Unsafe {
	t.Helper()
	err := NewUnsafe("gh pr checks loop", "")
	u, ok := err.(*Unsafe)
	if !ok {
		t.Fatalf("NewUnsafe gave %v", err)
	}
	return u
}

// The exits are what the hook's wrapper reads, written out here: if one changed, the wrapper would
// read a refusal as a pass, or a guard that cannot judge as its refusal, and this goes red.
func TestRunExits(t *testing.T) {
	if got := []int{RunPass, RunRefused, RunCannotJudge}; !slices.Equal(got, []int{0, 2, 3}) {
		t.Errorf("a pass, a refusal and cannot judge exit %v, want 0, 2 and 3", got)
	}
}

// If a read error passed a call that says merge, refused one that does not, or ran a rule, this goes red.
func TestRunReadError(t *testing.T) {
	for _, says := range []bool{true, false} {
		spy := &runSpy{closed: NewBlocked("gh pr merge"), open: runUnsafe(t)}
		got := Run(CallRead{}, &CallError{Class: CallAttributeError}, says, spy.rules(), runDeps("pg-x", "/board"))
		want := RunVerdict{}
		if says {
			want = RunVerdict{Code: RunRefused, Message: runFailedLine(CallAttributeError)}
		}
		if !runSame(got, want) || len(spy.closedSaw)+len(spy.openSaw) != 0 {
			t.Errorf("a read error, says merge %t: %+v with %d rules run; want %+v and none", says, got, len(spy.closedSaw)+len(spy.openSaw), want)
		}
	}
}

// If a call outside every swarm project were judged, as a lead's call with a board, an agent's whose
// board has no config, one whose config is a folder or one whose board is no absolute path would be,
// or a call whose command is no string, the guard would refuse there: this goes red.
func TestRunPassesOutsideAProject(t *testing.T) {
	for _, c := range []struct {
		name, agent, board string
		read               CallRead
	}{
		{"a lead's call", "", "/board", CallRead{Code: "gh pr merge 1", IsCode: true, Cwd: "/out"}},
		{"an agent's with no board", "pg-x", "", CallRead{Code: "gh pr merge 1", IsCode: true, Cwd: "/out"}},
		{"an agent's whose board has no config", "pg-x", "/bare", CallRead{Code: "gh pr merge 1", IsCode: true, Cwd: "/out"}},
		{"an agent's whose config is a folder", "pg-x", "/odd", CallRead{Code: "gh pr merge 1", IsCode: true, Cwd: "/out"}},
		{"an agent's whose board is relative", "pg-x", "board", CallRead{Code: "gh pr merge 1", IsCode: true, Cwd: "/out"}},
		{"a command that is no string", "pg-x", "/board", CallRead{Cwd: "/main-wt/sub"}},
		{"a command that is no string, outside", "pg-x", "/board", CallRead{Cwd: "/out"}},
	} {
		spy := &runSpy{closed: NewBlocked("gh pr merge"), open: runUnsafe(t)}
		got := Run(c.read, nil, true, spy.rules(), runDeps(c.agent, c.board))
		if !runSame(got, RunVerdict{}) || len(spy.closedSaw)+len(spy.openSaw) != 0 {
			t.Errorf("%s: %+v with %d rules run; want a pass and none", c.name, got, len(spy.closedSaw)+len(spy.openSaw))
		}
	}
}

// If Run judged with a list that lacks a rule a guard needs, a binary built before that rule landed
// would pass every call the rule refuses: each case goes red.
func TestRunNeedsEveryRule(t *testing.T) {
	merge := Rule{Name: RulesMerge, FailClosed: true, Check: func(Call) error { return nil }}
	loss := Rule{Name: RulesLoseWork, Check: func(Call) error { return nil }}
	for _, c := range []struct {
		rules   []Rule
		missing string
	}{
		{nil, RulesMerge},
		{[]Rule{loss}, RulesMerge},
		{[]Rule{merge}, RulesLoseWork},
	} {
		got := Run(runCall("echo hi"), nil, false, c.rules, runDeps("", ""))
		want := RunVerdict{Code: RunCannotJudge, Message: "merge-guard: cannot judge: this binary has no " + c.missing + " rule"}
		if !runSame(got, want) {
			t.Errorf("rules %v: %+v, want %+v", rulesNames(c.rules), got, want)
		}
	}
}

// Each rule's answer, as main() reads check's and guard's. If a fail-closed rule's error passed a call
// that says merge, a fail-open rule's Unsafe were swallowed, its Blocked or other error refused, the
// fail-open rule ran after the fail-closed one ended the run or before it, or a git cut short were read
// as a pass or a refusal, a case goes red. Each refusal logs to the main checkout, /main.
func TestRunRules(t *testing.T) {
	blocked, unsafe := NewBlocked("gh pr merge"), runUnsafe(t)
	bound := fmt.Errorf("git rev-parse: %w", ErrGitBound)
	cannot := RunVerdict{Code: RunCannotJudge, Message: "merge-guard: cannot judge: git rev-parse: " + ErrGitBound.Error()}
	refusal := func(r runRefusal, kind string) RunVerdict {
		return RunVerdict{Code: RunRefused, Message: r.Error(), Outcome: kind + ": " + r.Form(), LogDir: "/main", Version: "0.48.10"}
	}
	for _, c := range []struct {
		name         string
		closed, open error
		saysMerge    bool
		want         RunVerdict
		openRuns     bool
	}{
		{"nothing refuses", nil, nil, true, RunVerdict{}, true},
		{"the merge rule's Blocked", blocked, unsafe, false, refusal(blocked, "merge-blocked"), false},
		{"the merge rule's Unsafe", unsafe, nil, false, refusal(unsafe, "guard-blocked"), false},
		{"the merge rule's error, says merge", &CallError{Class: "RecursionError"}, unsafe, true,
			RunVerdict{Code: RunRefused, Message: runFailedLine("RecursionError")}, false},
		{"the merge rule's error, says other", &CallError{Class: "RecursionError"}, unsafe, false, RunVerdict{}, false},
		{"the merge rule's error with no class, says merge", errors.New("no class"), nil, true,
			RunVerdict{Code: RunRefused, Message: runFailedLine("Exception")}, false},
		{"the lose-work rule's Unsafe", nil, unsafe, false, refusal(unsafe, "guard-blocked"), true},
		{"the lose-work rule's Blocked passes", nil, blocked, true, RunVerdict{}, true},
		{"the lose-work rule's error passes", nil, &CallError{Class: "IndexError"}, true, RunVerdict{}, true},
		{"the merge rule's git cut short", bound, unsafe, false, cannot, false},
		{"the lose-work rule's git cut short", nil, bound, true, cannot, true},
	} {
		spy := &runSpy{closed: c.closed, open: c.open}
		got := Run(runCall("git merge x"), nil, c.saysMerge, spy.rules(), runDeps("", ""))
		if !runSame(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		if len(spy.closedSaw) != 1 || spy.openFirst || (len(spy.openSaw) == 1) != c.openRuns {
			t.Errorf("%s: the merge rule ran %d times and the lose-work rule %d, first %t; want 1, then the lose-work rule %t",
				c.name, len(spy.closedSaw), len(spy.openSaw), spy.openFirst, c.openRuns)
		}
	}
}

// If a git cut short in the project lookup, or in the main checkout's, were read as no project or as
// a project with no main checkout, the call would pass, or the line go astray: each case goes red.
func TestRunLookupCut(t *testing.T) {
	for _, c := range []struct{ name, cwd, cut string }{
		{"the lookup from a worktree with no .claude/swarm/", "/wt2/sub", "/wt2/sub"},
		{"the project's main checkout", "/main-wt/sub", "/main-wt"},
	} {
		spy := &runSpy{}
		deps := runDeps("", "")
		deps.Repo = runRepo{cut: c.cut}
		got := Run(CallRead{Code: "echo hi", IsCode: true, Cwd: c.cwd}, nil, false, spy.rules(), deps)
		want := RunVerdict{Code: RunCannotJudge, Message: "merge-guard: cannot judge: " + ErrGitBound.Error()}
		if !runSame(got, want) || len(spy.closedSaw)+len(spy.openSaw) != 0 {
			t.Errorf("%s cut short: %+v with %d rules run; want %+v and none", c.name, got, len(spy.closedSaw)+len(spy.openSaw), want)
		}
	}
}

// If Run filled a field of the Call otherwise than main() reads it (the cwd physical, the project
// from the cwd and then its main checkout, the main checkout, the project itself outside git), or
// dropped a dep the wiring passes, or logged a refusal anywhere but the main checkout, a case goes red.
func TestRunFillsTheCall(t *testing.T) {
	stack := func(string, string, []string) (string, error) { return "the record", nil }
	for _, c := range []struct{ cwd, project, main string }{
		{"/main-wt/sub/../sub", "/main-wt", "/main"},
		{"/wt2/sub", "/main", "/main"},
		{"/solo", "/solo", "/solo"},
	} {
		spy := &runSpy{open: runUnsafe(t)}
		deps := runDeps("pg-x", "/board")
		deps.StopNumbers, deps.StackRefusal = []int{17, 18}, stack
		deps.Env = func(string) (string, bool) { return "env", true }
		deps.UserHome = func(string) (string, bool) { return "/home", true }
		got := Run(CallRead{Code: "git merge x", IsCode: true, Cwd: c.cwd}, nil, false, spy.rules(), deps)
		if got.LogDir != c.main {
			t.Errorf("from %s: the line goes to %q, want the main checkout %q", c.cwd, got.LogDir, c.main)
		}
		if len(spy.openSaw) != 1 {
			t.Fatalf("from %s: the lose-work rule ran %d times, want once", c.cwd, len(spy.openSaw))
		}
		saw := spy.openSaw[0]
		env, _ := saw.Env("")
		home, _ := saw.UserHome("")
		record, _ := saw.StackRefusal("", "", nil)
		if saw.Code != "git merge x" || saw.Cwd != path.Clean(c.cwd) || saw.Project != c.project || saw.MainCheckout != c.main ||
			!saw.Agent || saw.Board != "/board" || saw.StoriesOnly || !slices.Equal(saw.StopNumbers, []int{17, 18}) ||
			env != "env" || home != "/home" || record != "the record" || saw.Repo != deps.Repo {
			t.Errorf("from %s: the rule saw %+v; want the cwd physical, project %s, main checkout %s and the deps", c.cwd, saw, c.project, c.main)
		}
	}
}

// An agent's call outside every swarm project is read through its board: if the merge rule ran there,
// StoriesOnly were left unset, or the refusal logged anywhere but the board, a case goes red.
func TestRunStoriesOnly(t *testing.T) {
	unsafe := runUnsafe(t)
	for _, c := range []struct {
		name string
		open error
		want RunVerdict
	}{
		{"a refusal", unsafe, RunVerdict{Code: RunRefused, Message: unsafe.Error(), Outcome: "guard-blocked: gh pr checks loop",
			LogDir: "/board", Tail: []string{"slug=pg-x"}, Version: "0.48.10"}},
		{"a pass, though it says merge", nil, RunVerdict{}},
	} {
		spy := &runSpy{closed: NewBlocked("gh pr merge"), open: c.open}
		got := Run(CallRead{Code: "gh pr merge 1", IsCode: true, Cwd: "/out"}, nil, true, spy.rules(), runDeps("pg-x", "/board/."))
		if !runSame(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		if len(spy.closedSaw) != 0 || len(spy.openSaw) != 1 {
			t.Fatalf("%s: the merge rule ran %d times and the lose-work rule %d; want 0 and 1", c.name, len(spy.closedSaw), len(spy.openSaw))
		}
		if saw := spy.openSaw[0]; !saw.StoriesOnly || saw.Project != "/board" || saw.MainCheckout != "/board" || saw.Cwd != "/out" {
			t.Errorf("%s: the rule saw StoriesOnly %t, project %q, main checkout %q, cwd %q; want true, /board, /board, /out",
				c.name, saw.StoriesOnly, saw.Project, saw.MainCheckout, saw.Cwd)
		}
	}
}

// The registered rules on a call from outside every swarm project, read through the agent's board. If
// Run skipped the asked rule there, ran the merge rule, refused the lead or logged anywhere but the
// board, a case goes red. In a project the asked rule refuses before the merge rule does.
func TestRunAsked(t *testing.T) {
	const joined = "cd x && swarm.sh merge --asked-file f https://github.com/o/r/pull/7"
	refused := func(dir string) RunVerdict {
		return RunVerdict{Code: RunRefused, Message: askedLine, Outcome: "merge-blocked: --asked", LogDir: dir,
			Tail: []string{"slug=pg-x"}, Version: "0.48.10"}
	}
	for _, c := range []struct {
		name, agent, cwd, code string
		want                   RunVerdict
	}{
		{"an agent's --asked-file, outside", "pg-x", "/out", "swarm.sh merge --asked-file f https://github.com/o/r/pull/7", refused("/board")},
		{"the lead's --asked-file, outside", "", "/out", "swarm.sh merge --asked-file f https://github.com/o/r/pull/7", RunVerdict{}},
		{"an agent's raw merge, outside", "pg-x", "/out", "gh pr merge 1", RunVerdict{}},
		{"an agent's joined --asked-file, in a project", "pg-x", "/main-wt/sub", joined, refused("/main")},
	} {
		deps := runDeps(c.agent, "/board")
		deps.Env = func(string) (string, bool) { return "", false }
		deps.UserHome = deps.Env
		if got := Run(CallRead{Code: c.code, IsCode: true, Cwd: c.cwd}, nil, true, Rules(), deps); !runSame(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Under StoriesOnly an error from a fail-closed rule that runs there ends the run as it does in a
// project. If Run passed a call that says merge on one, or refused one that does not, a case goes red.
func TestRunStoriesOnlyError(t *testing.T) {
	for _, says := range []bool{true, false} {
		rules := append((&runSpy{}).rules(), Rule{Name: "asks", FailClosed: true, StoriesOnly: true,
			Check: func(Call) error { return &CallError{Class: "RecursionError"} }})
		got := Run(CallRead{Code: "git merge x", IsCode: true, Cwd: "/out"}, nil, says, rules, runDeps("pg-x", "/board"))
		want := RunVerdict{}
		if says {
			want = RunVerdict{Code: RunRefused, Message: runFailedLine("RecursionError")}
		}
		if !runSame(got, want) {
			t.Errorf("a rule's error, says merge %t: %+v, want %+v", says, got, want)
		}
	}
}

// The tail keeps each of slug=, role= and version= only when FIELD takes it, Python's \S read as
// PySpace reads it. If a value with a U+00A0, a U+001C (which Go's unicode.IsSpace lacks) or a LF were
// kept, an empty one kept, or a field FIELD takes dropped, a case goes red.
func TestRunTail(t *testing.T) {
	for _, c := range []struct {
		name, agent, agents, version string
		tail                         []string
		kept                         string
	}{
		{"a builder", "pg-x", "t\tcode\tpg-x\n", "0.48.10", []string{"slug=pg-x", "role=code"}, "0.48.10"},
		{"a role with a U+00A0", "pg-x", "t\tco\u00a0de\tpg-x\n", "0.48.10", nil, "0.48.10"},
		{"a role with a U+001C", "pg-x", "t\tco\x1cde\tpg-x\n", "0.48.10", nil, "0.48.10"},
		{"a name with a U+00A0", "pg\u00a0x", "", "0.48.10", nil, "0.48.10"},
		{"the lead", "", "t\tcode\tpg-x\n", "0.48.10", nil, "0.48.10"},
		{"a version with a space", "", "", "1.0 beta", nil, ""},
		{"a version with a LF", "", "", "1.0\n", nil, ""},
		{"a version with a U+00A0", "", "", "1.0\u00a0", nil, ""},
		{"no version", "", "", "", nil, ""},
		{"a version with an = and an e-acute", "", "", "1.0=\u00e9", nil, "1.0=\u00e9"},
	} {
		deps := runDeps(c.agent, "")
		deps.Store, deps.Version = newRunTree(c.agents), c.version
		got := Run(runCall("git merge x"), nil, false, (&runSpy{open: runUnsafe(t)}).rules(), deps)
		if !slices.Equal(got.Tail, c.tail) || got.Version != c.kept {
			t.Errorf("%s: tail %q and version %q, want %q and %q", c.name, got.Tail, got.Version, c.tail, c.kept)
		}
	}
	for _, f := range []string{"=x", "Key=x", "k-y=x", "k=", "k", "k= x"} {
		if runField(f) {
			t.Errorf("FIELD took %q", f)
		}
	}
}
