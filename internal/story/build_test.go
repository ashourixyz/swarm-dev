package story

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/stack"
	"github.com/redscaresu/swarm-dev/internal/start"
	"github.com/redscaresu/swarm-dev/internal/startretry"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
	"github.com/redscaresu/swarm-dev/internal/unblock"
)

// The words below are bash's: build_story (bin/lib/build.sh at 72397d14) run in a scratch root with each
// helper it calls stubbed to answer as the case's buildFake does, its stdout, stderr, the brief it wrote
// and the order it reached its helpers recorded from that run. <root> stands in for the case's root.
const buildRootMark = "<root>"

// buildSlug is the slug every case starts, and buildStoryText its story but where a case gives one.
const (
	buildSlug      = "s"
	buildStoryText = "---\nstatus: ready\nkind: code\n---\n\n# s\n"
	buildBriefText = "BRIEF\n"
)

// buildPlain is the steps a plain start reaches, in bash's order, up to its start.
var buildPlain = []string{"under_lead_hold", "clash_parent", "touches_overlap", "story_role", "story_env", "policy", "logins",
	"repo_dir", "require_trusted", "goal_preflight", "base_for", "story_unpushed", "build_exists", "open_parents", "worktree_add", "stack_allow",
	"story_brief", "start_agent"}

// buildStrictFront is what --strict adds: its fix-main- slug check first, and the load hold after the lead's.
var buildStrictFront = []string{"fix_main_wrote", "fix_main_slug_why"}

// buildTry is one start's answer: start_agent's stderr, its die line included, and its exit code.
type buildTry struct {
	stderr string
	code   int
}

// buildFake answers each of Build's steps as a case sets it, and logs each step it is asked, by the name
// of the bash function it stands in for.
type buildFake struct {
	story                 string // the story's text: buildStoryText when "", none with noStory
	noStory, strict       bool
	fixMainWrote          bool
	fixMainWhy, leadHold  string
	leadHoldErr, loadHold error
	clash                 string
	overlap               touchesrows.OverlapResult
	role                  string // code when ""
	roleErr, envErr       error
	policyErr, repoErr    error
	loginsErr             error
	trustErr              error
	goal                  string
	goalErr, baseErr      error
	unpushedErr           error
	exists, elsewhere     bool
	oldHold               string
	clearErr, stateErr    error
	parents               string
	parentsErr            error
	stacked               stack.Started
	stackErr, addErr      error
	allowErr              error
	tries                 []buildTry // each start's answer; past the last, a start that succeeds
	unlisted              bool
	agentPane, tabPane    string
	closeErr              error
	oldGoal               bool              // an earlier build's goal file is there
	others                map[string]string // the board's other stories by slug: with any, the overlap check is the real one
	building              string            // the one of others whose builder is open

	calls, events []string
	out, err      bytes.Buffer
	root          string
}

// log records a step, with its arguments where a case reads them.
func (f *buildFake) log(step string, args ...string) {
	for _, a := range args {
		step += " " + a
	}
	f.calls = append(f.calls, step)
}

// buildRun runs Build over f in a new root, and gives its error.
func (f *buildFake) run(t *testing.T) error {
	t.Helper()
	f.root = t.TempDir()
	board := filepath.Join(f.root, "board")
	if err := os.MkdirAll(filepath.Join(board, "stories"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !f.noStory {
		text := f.story
		if text == "" {
			text = buildStoryText
		}
		buildWrite(t, filepath.Join(board, "stories", buildSlug+".md"), text)
	}
	for slug, text := range f.others {
		buildWrite(t, filepath.Join(board, "stories", slug+".md"), text)
	}
	if f.oldGoal {
		buildWrite(t, filepath.Join(f.root, "proj", ".swarm", "briefs", buildSlug+".goal.md"), "old\n")
	}
	return Build(f.deps(board), buildSlug, f.strict)
}

// deps is f as BuildDeps.
func (f *buildFake) deps(board string) BuildDeps {
	src := filepath.Join(f.root, "src")
	d := BuildDeps{
		FM:     frontmatter.Reader{Store: store.Files{}, Board: board, ProjectDir: filepath.Join(f.root, "proj")},
		Starts: 3, Out: &f.out, Err: &f.err,
		FixMainWrote: func() bool { f.log("fix_main_wrote"); return f.fixMainWrote },
		FixMainWhy:   func() string { f.log("fix_main_slug_why"); return f.fixMainWhy },
		LeadHold: func() (string, bool, error) {
			f.log("under_lead_hold")
			return f.leadHold, f.leadHold != "", f.leadHoldErr
		},
		LoadHold:    func() error { f.log("load_hold"); return f.loadHold },
		ClashParent: func() (string, error) { f.log("clash_parent"); return f.clash, buildNone(f.clash) },
		Overlap: func(s touchesrows.OverlapStart) touchesrows.OverlapResult {
			f.log("touches_overlap")
			if len(f.others) > 0 {
				return touchesrows.OverlapCheck(f.overlapDeps(board), s)
			}
			if s.Slug != buildSlug || s.Strict != f.strict || s.Skip != f.clash {
				panic("touches_overlap asked of " + s.Slug + " skipping " + s.Skip)
			}
			return f.overlap
		},
		Role:   func() (string, error) { f.log("story_role"); return cmpOr(f.role, RoleCode), f.roleErr },
		Env:    func() (string, error) { f.log("story_env"); return "", f.envErr },
		Policy: func(string) error { f.log("policy"); return f.policyErr },
		Logins: func(string) error { f.log("logins"); return f.loginsErr },
		RepoDir: func(string) (string, error) {
			f.log("repo_dir")
			return src, f.repoErr
		},
		Trusted:  func(string) error { f.log("require_trusted"); return f.trustErr },
		Goal:     func(string) (string, error) { f.log("goal_preflight"); return f.goal, f.goalErr },
		Base:     func(string) (string, error) { f.log("base_for"); return "main", f.baseErr },
		Unpushed: func(_, base string) error { f.log("story_unpushed", base); return f.unpushedErr },
		WorktreeFor: func(src string) string {
			return filepath.Join(filepath.Dir(src), filepath.Base(src)+"-wt", buildSlug)
		},
		BuildExists:      func(string) bool { f.log("build_exists"); return f.exists },
		StartedElsewhere: func(string) bool { f.log("started_elsewhere"); return f.elsewhere },
		OldBuild:         func(string, string) string { f.log("old_build_hold"); return f.oldHold },
		ClearOld: func(string) (string, error) {
			f.log("clear_old_build")
			return buildSlug + ": cleared its old build (CLEARED)", f.clearErr
		},
		SetState:    func(pairs ...string) error { f.log("state_set", pairs...); return f.stateErr },
		OpenParents: func() (string, error) { f.log("open_parents"); return f.parents, f.parentsErr },
		Stack: func(_, _ string, parents []string) (stack.Started, error) {
			f.log("stack_start", parents...)
			return f.stacked, f.stackErr
		},
		StackAllow:  func(branches []string) error { f.log("stack_allow", branches...); return f.allowErr },
		WorktreeAdd: func(_, _, base string) error { f.log("worktree_add", base); return f.addErr },
		Brief:       func(string, string) (string, string) { f.log("story_brief"); return buildBriefText, "" },
		SendGoal: func(file string, _ int64) error {
			f.log("send_goal", strings.TrimPrefix(file, f.root))
			return nil
		},
	}
	d.StartLoopDeps = f.loopDeps()
	return d
}

// overlapDeps is what the real overlap check reads: the board's rows, and building's builder alone open.
func (f *buildFake) overlapDeps(board string) touchesrows.OverlapDeps {
	return touchesrows.OverlapDeps{
		Rows: func() ([]touchesrows.Row, error) {
			return touchesrows.Rows(store.Files{}, touchesrows.Board{Stories: filepath.Join(board, "stories"), Project: f.root}, buildSlug)
		},
		Builder: func(slug string) string {
			if slug == f.building {
				return "open"
			}
			return "none"
		},
		CostsMoney: func(string) bool { return false },
	}
}

// loopDeps is f as the start loop's deps.
func (f *buildFake) loopDeps() StartLoopDeps {
	return StartLoopDeps{
		Start: func(r start.Request) (string, int) {
			if !r.OuterRetry {
				panic("start_agent run with its own retry on")
			}
			f.log("start_agent", r.Tab, r.Name, strings.TrimPrefix(r.Cwd, f.root), r.Role, strings.TrimPrefix(r.PromptFile, f.root), r.PaneName)
			a := buildTry{}
			if try := buildStarts(f.calls); try <= len(f.tries) {
				a = f.tries[try-1]
			}
			if a.code == 0 {
				_, _ = f.out.WriteString(buildSlug + " %1 claude:opus:high\n")
			}
			return a.stderr, a.code
		},
		Retryable: func(err string) (string, bool) { f.log("start_retryable"); return startretry.Retryable(err, "") },
		Listed:    func() bool { f.log("herdr_lists"); return !f.unlisted },
		AgentPane: func() string { f.log("agent_field"); return f.agentPane },
		TabPane:   func(tab string) string { f.log("tab_pane", tab); return f.tabPane },
		ClosePane: func(pane string) error { f.log("pane_close", pane); return f.closeErr },
		Event: func(command, outcome string) {
			f.log("event", command)
			f.events = append(f.events, command+" "+outcome)
		},
		Nap: func(s float64) error { f.log("nap"); return nil },
		Now: func() time.Time { return time.Unix(1700000000, 0) },
	}
}

// buildStarts is how many starts calls holds.
func buildStarts(calls []string) int {
	n := 0
	for _, c := range calls {
		if strings.HasPrefix(c, "start_agent") {
			n++
		}
	}
	return n
}

// buildNone is an error for an empty clash parent, which clash_parent fails on.
func buildNone(s string) error {
	if s == "" {
		return errors.New("no clash parent")
	}
	return nil
}

// cmpOr is s, or or when s is "".
func cmpOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// buildWrite writes text at path, making its folders.
func buildWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// buildUpTo is the plain steps up to and including last, with strict's own steps where strict puts them.
func buildUpTo(strict bool, last string) []string {
	var out []string
	if strict {
		out = append(out, buildStrictFront...)
	}
	for _, s := range buildPlain {
		out = append(out, s)
		if s == "under_lead_hold" && strict {
			out = append(out, "load_hold")
		}
		if s == last {
			return buildArgs(out)
		}
	}
	return buildArgs(out)
}

// buildArgs gives each step in steps the arguments buildFake logs it with for a plain start.
func buildArgs(steps []string) []string {
	out := slices.Clone(steps)
	for i, s := range out {
		switch s {
		case "story_unpushed", "worktree_add":
			out[i] = s + " main"
		case "start_agent":
			out[i] = s + " " + buildSlug + " " + buildSlug + " /src-wt/s code /proj/.swarm/briefs/s.md " + buildSlug
		}
	}
	return out
}

// buildCheck holds f's error, stderr, stdout and steps to want's, f's root read as <root>.
func buildCheck(t *testing.T, f *buildFake, err error, want buildWant) {
	t.Helper()
	got := ""
	if err != nil {
		got = strings.ReplaceAll(err.Error(), f.root, buildRootMark)
	}
	if got != want.err {
		t.Errorf("error:\n got %q\nwant %q", got, want.err)
	}
	if stderr := strings.ReplaceAll(f.err.String(), f.root, buildRootMark); stderr != want.stderr {
		t.Errorf("stderr:\n got %q\nwant %q", stderr, want.stderr)
	}
	if want.stdout != "" && f.out.String() != want.stdout {
		t.Errorf("stdout:\n got %q\nwant %q", f.out.String(), want.stdout)
	}
	if !slices.Equal(f.calls, want.calls) {
		t.Errorf("steps:\n got %q\nwant %q", f.calls, want.calls)
	}
}

// buildWant is what a case wants: Build's error text, stderr, stdout ("" for not checked) and steps.
type buildWant struct {
	err, stderr, stdout string
	calls               []string
}

// TestBuildRefusals holds each refusal of steps 1 to 11 to bash's words, and to the steps bash had
// reached when it refused, so no later one runs.
func TestBuildRefusals(t *testing.T) {
	exit := &Exit{Code: 1}
	oldBuild := []string{"build_exists"}
	for _, c := range []struct {
		name string
		f    buildFake
		want buildWant
	}{
		{"no story", buildFake{noStory: true}, buildWant{err: "no story <root>/board/stories/s.md"}},
		{"fix-main slug", buildFake{strict: true, fixMainWhy: "fix-main-x is a fix_main slug"},
			buildWant{err: "fix-main-x is a fix_main slug", calls: buildStrictFront}},
		{"not ready", buildFake{story: "---\nstatus: blocked\n---\n"}, buildWant{err: "s is not status: ready"}},
		{"lead hold", buildFake{leadHold: "waiting on the user"}, buildWant{
			err:   "s is held by the lead (waiting on the user): start it only after swarm.sh hold --release s; nothing was started",
			calls: buildUpTo(false, "under_lead_hold")}},
		{"lead holds unread", buildFake{leadHoldErr: errors.New("story: the lead's holds could not be read")}, buildWant{
			err: "story: the lead's holds could not be read", calls: buildUpTo(false, "under_lead_hold")}},
		{"kind lead", buildFake{story: "---\nstatus: ready\nkind: lead\n---\n"}, buildWant{
			err:   "s is kind: lead — real cloud, credentials or a human step; the lead runs it, not a swarm agent",
			calls: buildUpTo(false, "under_lead_hold")}},
		{"kind operator", buildFake{story: "---\nstatus: ready\nkind: operator\n---\n"}, buildWant{
			err:   "s is kind: operator, which is now kind: lead: change it, and mark the user's step **You:**",
			calls: buildUpTo(false, "under_lead_hold")}},
		{"kind other", buildFake{story: "---\nstatus: ready\nkind: spike\n---\n"}, buildWant{
			err: "s has kind: spike; an agent builds only code, docs or chore", calls: buildUpTo(false, "under_lead_hold")}},
		{"load hold", buildFake{strict: true, loadHold: exit}, buildWant{err: "exit 1",
			calls: append(slices.Clone(buildStrictFront), "under_lead_hold", "load_hold")}},
		{"overlap", buildFake{strict: true, overlap: touchesrows.OverlapResult{Refusal: "s: o1 (epic e) is open and touches a.go; start s after it merges"}},
			buildWant{err: "s: o1 (epic e) is open and touches a.go; start s after it merges", calls: buildUpTo(true, "touches_overlap")}},
		{"role", buildFake{roleErr: errors.New("<root>/board/stories/s.md: attempts must be a non-negative whole number, not 'x'")},
			buildWant{err: "<root>/board/stories/s.md: attempts must be a non-negative whole number, not 'x'", calls: buildUpTo(false, "story_role")}},
		{"env", buildFake{envErr: errors.New("s: env: names FOO, which is not allowed")}, buildWant{
			err: "s: env: names FOO, which is not allowed", calls: buildUpTo(false, "story_env")}},
		{"policy", buildFake{policyErr: exit}, buildWant{err: "exit 1", calls: buildUpTo(false, "policy")}},
		{"login", buildFake{loginsErr: errors.New("s was not started: the gh login has expired")}, buildWant{
			err: "s was not started: the gh login has expired", calls: buildUpTo(false, "logins")}},
		{"login, --strict", buildFake{strict: true, loginsErr: exit}, buildWant{err: "exit 1", calls: buildUpTo(true, "logins")}},
		{"repo", buildFake{repoErr: errors.New("no repo svc in /repos")}, buildWant{err: "s: no repo svc in /repos", calls: buildUpTo(false, "repo_dir")}},
		{"trust", buildFake{trustErr: exit}, buildWant{err: "exit 1", calls: buildUpTo(false, "require_trusted")}},
		{"goal", buildFake{goalErr: errors.New("s: its /goal message is over GOAL_SEND_MAX")}, buildWant{
			err: "s: its /goal message is over GOAL_SEND_MAX", calls: buildUpTo(false, "goal_preflight")}},
		{"base", buildFake{baseErr: exit}, buildWant{err: "exit 1", calls: buildUpTo(false, "base_for")}},
		{"unpushed", buildFake{unpushedErr: errors.New("s: unpushed")}, buildWant{err: "s: unpushed", calls: buildUpTo(false, "story_unpushed")}},
		{"started elsewhere", buildFake{strict: true, exists: true, elsewhere: true}, buildWant{
			err:   "s: started elsewhere: origin/story/s has no worktree here, so nothing was started: the lead re-adopts that build, or, once no open PR is on story/s, runs swarm.sh story s to build it afresh",
			calls: append(buildUpTo(true, "story_unpushed"), "build_exists", "started_elsewhere")}},
		{"held_by", buildFake{exists: true, elsewhere: true, story: "---\nstatus: ready\nheld_by: p1\n---\n"}, buildWant{
			err:   "s was held until its parents merged, and its build is kept in <root>/src-wt/s: never start it again. Act on the Stacked line swarm.sh status prints for s, then review it again and run swarm.sh review s <PR URL>",
			calls: append(buildUpTo(false, "story_unpushed"), oldBuild...)}},
		{"has a build", buildFake{exists: true, oldHold: "herdr lists its builder s"}, buildWant{
			err:   "s has a build already (story/s or <root>/src-wt/s exists in <root>/src), and herdr lists its builder s: it has started, so wait on its builder, and to build it again from scratch remove that worktree and branch first",
			calls: append(buildUpTo(false, "story_unpushed"), "build_exists", "old_build_hold")}},
		{"clear refused", buildFake{exists: true, clearErr: errors.New("s: could not remove its old worktree; nothing was started")}, buildWant{
			err: "s: could not remove its old worktree; nothing was started", calls: append(buildUpTo(false, "story_unpushed"), "build_exists", "old_build_hold", "clear_old_build")}},
		{"stacked_on unwritten", buildFake{clash: "c1", stateErr: exit}, buildWant{err: "exit 1",
			calls: append(buildUpTo(false, "build_exists"), "state_set stacked_on c1")}},
		{"parents unread", buildFake{parentsErr: errors.New("graph")}, buildWant{
			err: "s: its depends_on could not be read, so whether it starts on a parent's branch is not known; nothing was started", calls: buildUpTo(false, "open_parents")}},
		{"no-PR parent", buildFake{parents: "p1 p2", stackErr: stack.Refusal{Text: "s: p2 has no open PR on story/p2 (or git or gh cannot reach it), so s is blocked again and nothing was made", Code: 1, Blocked: true}},
			buildWant{err: "s: p2 has no open PR on story/p2 (or git or gh cannot reach it), so s is blocked again and nothing was made",
				calls: append(buildUpTo(false, "open_parents"), "stack_start p1 p2", "state_set status blocked prs ")}},
		{"unfetched parent", buildFake{parents: "p1", stackErr: stack.Refusal{Text: "s: p1's open PR https://x/pull/1 is on story/p1, which git cannot fetch from origin, so s is blocked again and nothing was made", Code: 1, Blocked: true}},
			buildWant{err: "s: p1's open PR https://x/pull/1 is on story/p1, which git cannot fetch from origin, so s is blocked again and nothing was made",
				calls: append(buildUpTo(false, "open_parents"), "stack_start p1", "state_set status blocked prs ")}},
		{"stack merge refused", buildFake{parents: "p1 p2", stackErr: stack.Refusal{Text: "s: cannot merge origin/story/p2 into origin/story/p1 (x); no worktree or branch was made", Code: 1}},
			buildWant{err: "s: cannot merge origin/story/p2 into origin/story/p1 (x); no worktree or branch was made",
				calls: append(buildUpTo(false, "open_parents"), "stack_start p1 p2")}},
		{"worktree add", buildFake{addErr: exit}, buildWant{err: "exit 1", calls: buildUpTo(false, "worktree_add")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := c.f
			err := f.run(t)
			buildCheck(t, &f, err, c.want)
			if _, statErr := os.Stat(filepath.Join(f.root, "proj", ".swarm", "briefs", "s.md")); statErr == nil {
				t.Error("a refused start wrote its brief")
			}
		})
	}
}

// TestStrictSkipsItsOwnParents: over a board where every story touches one function, story --strict starts
// a child past the parent its depends_on names and the clash parent stack_on_clash gives it, and starts a
// parent past its running child, but an unrelated story in review still refuses it. If a start waited on
// the story it stacks on, or on its own child, no stacked story would start; if the check passed over
// others too, two builds would edit one function. Each goes red.
func TestStrictSkipsItsOwnParents(t *testing.T) {
	const touches = "touches: [bin/x.sh:f]\n---\n"
	const inReview = "---\nstatus: review\nkind: code\n" + touches
	for _, c := range []struct {
		name string
		f    buildFake
		want string // the refusal, "" for a start
	}{
		{"its depends_on parent", buildFake{story: "---\nstatus: ready\ndepends_on: [p]\n" + touches, parents: "p",
			others: map[string]string{"p": inReview}}, ""},
		{"its clash parent", buildFake{story: "---\nstatus: ready\n" + touches, clash: "p", parents: "p",
			others: map[string]string{"p": inReview}}, ""},
		{"an unrelated story", buildFake{story: "---\nstatus: ready\ndepends_on: [p]\n" + touches, parents: "p",
			others: map[string]string{"p": inReview, "u": inReview}}, "s: u (epic none) is open and touches bin/x.sh:f; start s after it merges"},
		{"its running child", buildFake{story: "---\nstatus: ready\n" + touches, building: "kid",
			others: map[string]string{"kid": "---\nstatus: ready\ndepends_on: [s]\n" + touches}}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := c.f
			f.strict = true
			got := ""
			if err := f.run(t); err != nil {
				got = err.Error()
			}
			if started := buildStarts(f.calls) == 1; got != c.want || started != (c.want == "") {
				t.Errorf("story --strict said %q, started %v; want %q, %v", got, started, c.want, c.want == "")
			}
		})
	}
}

// TestBuildBriefs holds a plain, a stacked, a clash-stacked and a reused start to bash's brief, its
// lines in bash's order, and to the steps bash took.
func TestBuildBriefs(t *testing.T) {
	stacked := stack.Started{PRs: []string{"https://x/pull/1", "https://x/pull/2"}, Merged: []string{"p1", "p2"},
		Branches: []string{"story/p1", "story/p2"}}
	stackedLines := "This story is stacked: your branch starts on the branches of p1 p2, whose PRs are still open.\n" +
		"Open your PR against `main` all the same, with `Merge after https://x/pull/1 https://x/pull/2` in its body.\n"
	reusedLine := "This slug was built before, and origin may still have that build's story/s, with no open PR: if a plain push of your branch is refused as not a fast-forward, push with `git push --force-with-lease origin story/s`, which replaces it.\n"
	onClash := stack.Started{PRs: []string{"https://x/pull/c1"}, Merged: []string{"c1"}, Branches: []string{"story/c1"}}
	clashStacked := "This story is stacked: your branch starts on the branches of c1, whose PRs are still open.\n" +
		"Open your PR against `main` all the same, with `Merge after https://x/pull/c1` in its body.\n"
	clashLine := "c1 is no depends_on of this story: its touches clash with yours, and stack_on_clash = on started you on its branch in place of waiting for its merge.\n"
	afterOpen := func(arm ...string) []string {
		return append(append(buildUpTo(false, "open_parents"), arm...), buildArgs([]string{"story_brief", "start_agent"})...)
	}
	for _, c := range []struct {
		name, brief string
		f           buildFake
		want        buildWant
	}{
		{"plain", buildBriefText, buildFake{}, buildWant{stdout: "s %1 claude:opus:high\n", calls: buildUpTo(false, "start_agent")}},
		{"stacked", buildBriefText + stackedLines, buildFake{parents: "p1 p2", stacked: stacked},
			buildWant{calls: afterOpen("stack_start p1 p2", "stack_allow story/p1 story/p2")}},
		{"clash-stacked", buildBriefText + clashStacked + clashLine,
			buildFake{clash: "c1", parents: "c1", stacked: onClash, overlap: touchesrows.OverlapResult{Warnings: []string{"warning: w1"}}},
			buildWant{stderr: "warning: w1\n", calls: slices.Insert(afterOpen("stack_start c1", "stack_allow story/c1"), len(buildUpTo(false, "build_exists")), "state_set stacked_on c1")}},
		{"clash-stacked and reused", buildBriefText + clashStacked + reusedLine + clashLine,
			buildFake{clash: "c1", parents: "c1", stacked: onClash, exists: true},
			buildWant{stdout: "s: cleared its old build (CLEARED)\ns %1 claude:opus:high\n",
				calls: slices.Insert(afterOpen("stack_start c1", "stack_allow story/c1"), len(buildUpTo(false, "build_exists")), "old_build_hold", "clear_old_build", "state_set stacked_on c1")}},
		{"reused", buildBriefText + reusedLine, buildFake{strict: true, exists: true},
			buildWant{stdout: "s: cleared its old build (CLEARED)\ns %1 claude:opus:high\n",
				calls: append(append(buildUpTo(true, "story_unpushed"), "build_exists", "started_elsewhere", "old_build_hold", "clear_old_build", "open_parents"),
					buildArgs([]string{"worktree_add", "stack_allow", "story_brief", "start_agent"})...)}},
		{"stack record unwritten", buildBriefText, buildFake{allowErr: errors.New("swarm: _stack-allow: cannot write <root>/proj/.swarm/stack/s: permission denied\n")},
			buildWant{stderr: "s: could not empty .swarm/stack/s (swarm: _stack-allow: cannot write <root>/proj/.swarm/stack/s: permission denied), so the guard lets its builder merge another story's branch\n",
				calls: buildUpTo(false, "start_agent")}},
		{"stacked record unwritten", buildBriefText + stackedLines, buildFake{parents: "p1 p2", stacked: stacked, allowErr: errors.New("swarm: _stack-allow: cannot write <root>/proj/.swarm/stack/s: permission denied")},
			buildWant{stderr: "s: could not record p1 p2 in .swarm/stack/s (swarm: _stack-allow: cannot write <root>/proj/.swarm/stack/s: permission denied), so the guard refuses a merge of their branches that its Stacked line names\n",
				calls: afterOpen("stack_start p1 p2", "stack_allow story/p1 story/p2")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := c.f
			err := f.run(t)
			buildCheck(t, &f, err, c.want)
			got, rerr := os.ReadFile(filepath.Join(f.root, "proj", ".swarm", "briefs", "s.md"))
			if rerr != nil || string(got) != c.brief {
				t.Errorf("brief:\n got %q (%v)\nwant %q", got, rerr, c.brief)
			}
		})
	}
}

// TestBuildGoal holds the goal files: an earlier build's goes before the brief is written, and this
// build's goal is written beside the brief and sent once the start is made, timed from its try.
func TestBuildGoal(t *testing.T) {
	goalFile := func(root string) string { return filepath.Join(root, "proj", ".swarm", "briefs", "s.goal.md") }
	f := buildFake{oldGoal: true}
	buildCheck(t, &f, f.run(t), buildWant{calls: buildUpTo(false, "start_agent")})
	if _, err := os.Stat(goalFile(f.root)); err == nil {
		t.Error("an earlier build's goal file was kept by a build with goal off")
	}
	f = buildFake{oldGoal: true, goal: "the goal"}
	buildCheck(t, &f, f.run(t), buildWant{calls: append(buildUpTo(false, "start_agent"), "send_goal /proj/.swarm/briefs/s.goal.md")})
	if got, err := os.ReadFile(goalFile(f.root)); err != nil || string(got) != "the goal\n" {
		t.Errorf("goal file: got %q (%v), want %q", got, err, "the goal\n")
	}
}

// If a build left out the hash of its story's text, hashed the front matter in, or kept an earlier build's
// hash, review-agent would refuse a story nobody changed or pass one that was: this goes red. A second brief
// after the text changed records the new text.
func TestBuildTextHash(t *testing.T) {
	hash := func(text string) string { return fmt.Sprintf("%x\n", sha256.Sum256([]byte(text))) }
	f := &buildFake{root: t.TempDir()}
	board := filepath.Join(f.root, "board")
	b := &buildRun{d: f.deps(board), slug: buildSlug, story: filepath.Join(board, "stories", buildSlug+".md")}
	for _, c := range []struct{ name, story, body string }{
		{"the first build", "---\nstatus: ready\ntouches: [a.go]\n---\n\n# s\n", "\n# s\n"},
		{"touches longer", "---\nstatus: ready\ntouches: [a.go, b.go]\n---\n\n# s\n", "\n# s\n"},
		{"rebuilt after a change", "---\nstatus: ready\n---\n\n# s\n\n---\n\nmore\n", "\n# s\n\n---\n\nmore\n"},
		{"no front matter", "# s\n---\nmore\n", "# s\n---\nmore\n"},
		{"nothing below it", "---\nstatus: ready\n---", ""},
	} {
		buildWrite(t, b.story, c.story)
		if err := b.brief(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got, err := os.ReadFile(filepath.Join(f.root, "proj", ".swarm", "briefs", "s.story.sha"))
		if err != nil || string(got) != hash(c.body) {
			t.Errorf("%s: hash file %q (%v), want %q", c.name, got, err, hash(c.body))
		}
	}
}

// TestBuildEscalate holds an escalate build's event: its attempt one more than attempts:.
func TestBuildEscalate(t *testing.T) {
	f := buildFake{role: RoleEscalate, story: "---\nstatus: ready\nattempts: 2\n---\n"}
	err := f.run(t)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"escalate ok (attempt 3)"}; !slices.Equal(f.events, want) {
		t.Errorf("events: got %q, want %q", f.events, want)
	}
}

// If a strict start stacked on a clash makes its worktree anywhere but at its parent's branch on origin,
// this goes red: over a real repo whose origin has story/c1 one commit past main, s starts there.
func TestBuildStacksAtTheParentsHead(t *testing.T) {
	f := &buildFake{strict: true, clash: "c1", parents: "c1", root: t.TempDir()}
	board, src := filepath.Join(f.root, "board"), filepath.Join(f.root, "src")
	buildWrite(t, filepath.Join(board, "stories", buildSlug+".md"), buildStoryText)
	run := func(dir string, args ...string) string {
		t.Helper()
		full := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		res, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: time.Minute, Args: full})
		if err != nil || res.Code != 0 {
			t.Fatalf("git %q: %v, exit %d: %s", args, err, res.Code, res.Stderr)
		}
		return strings.TrimSpace(res.Stdout)
	}
	run(f.root, "init", "-q", "--bare", "-b", "main", "origin.git")
	run(f.root, "init", "-q", "-b", "main", "src")
	run(src, "remote", "add", "origin", filepath.Join(f.root, "origin.git"))
	run(src, "commit", "-q", "--allow-empty", "-m", "main")
	run(src, "commit", "-q", "--allow-empty", "-m", "c1")
	run(src, "push", "-q", "origin", "HEAD~1:refs/heads/main", "HEAD:refs/heads/story/c1")
	want := run(src, "rev-parse", "HEAD")
	run(src, "reset", "-q", "--soft", "HEAD~1")
	run(src, "update-ref", "-d", "refs/remotes/origin/story/c1") // the start fetches it

	d := f.deps(board)
	stacks := stack.Deps{Repo: git.Repo{}, Events: events.New(store.Files{}, f.root, f.root, io.Discard), Now: time.Now,
		NetBound: time.Minute, LocalBound: time.Minute,
		Parent: func(_, p string) (unblock.Parent, error) {
			return unblock.Parent{URL: "https://x/pull/c1", Branch: "story/" + p}, nil
		},
	}
	d.Stack = func(src, wt string, parents []string) (stack.Started, error) {
		return stacks.Start(buildSlug, src, wt, parents)
	}
	if err := Build(d, buildSlug, f.strict); err != nil {
		t.Fatalf("Build: %v; stderr %q", err, f.err.String())
	}
	if got := run(filepath.Join(f.root, "src-wt", buildSlug), "rev-parse", "HEAD"); got != want {
		t.Errorf("the worktree is at %s; want %s, origin/story/c1's head", got, want)
	}
}
