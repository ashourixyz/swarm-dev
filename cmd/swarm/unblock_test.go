package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/unblock"
)

// unblockTestItem writes a board item file under dir with front-matter lines.
func unblockTestItem(t *testing.T, dir, slug string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := "---\n" + strings.Join(lines, "\n") + "\n---\n\n# " + slug + "\n"
	if err := os.WriteFile(filepath.Join(dir, slug+".md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// unblockTestProject is an empty project under a temp folder, symlinks resolved, with a .git folder
// so repo_dir finds it for a story with no repo:, and its board.
func unblockTestProject(t *testing.T) (string, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "proj")
	for _, d := range []string{"docs/stories", "docs/epics", ".swarm/board-state/stories", ".git"} {
		if err := os.MkdirAll(filepath.Join(p, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return p, filepath.Join(p, "docs")
}

// unblockTestRun runs the binary's table with args under a frame for project and its board, and gives
// the exit code, stdout and stderr.
func unblockTestRun(project, board string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: project, board: board}}
	return run(entries, args, c), out.String(), errs.String()
}

// TestUnblockArgs: the dispatch arm's checks. If --startable stops taking --backlog, takes a second
// word or a capital, or an unknown word runs unblock, this goes red.
func TestUnblockArgs(t *testing.T) {
	bad := "unblock: --startable takes <epic> or --backlog"
	for _, c := range []struct {
		args       []string
		want, line string
	}{
		{nil, "", ""},
		{[]string{""}, "", ""},
		{[]string{"", "x"}, "", ""},
		{[]string{"--startable", "e1"}, "e1", ""},
		{[]string{"--startable", "--backlog"}, "--backlog", ""},
		{[]string{"--startable"}, "", bad},
		{[]string{"--startable", "E1"}, "", bad},
		{[]string{"--startable", "e1", "e2"}, "", bad},
		{[]string{"now"}, "", "unblock: unknown argument 'now'"},
	} {
		want, line := unblockArgs(c.args)
		if want != c.want || line != c.line {
			t.Errorf("unblockArgs(%q) = %q, %q; want %q, %q", c.args, want, line, c.want, c.line)
		}
	}
}

// TestUnblockLast: last_event's awk. If a pane-closed line or the lead's hold (lead (<why>), released)
// stops being skipped, a conductor's hold starts being skipped, another slug's line counts, or the
// outcome keeps its key=value tail, this goes red.
func TestUnblockLast(t *testing.T) {
	data := []byte(strings.Join([]string{
		"t\treview\tro\t-\tok",
		"t\treconcile\tro\t-\tok (reopened) ~~ version=1",
		"t\tpane-closed\tro\t-\tok",
		"t\thold\tro\t-\tlead (needs the user)",
		"t\thold\tro\t-\treleased",
		"t\treconcile\tother\t-\tok",
		"t\thold\tcon\t-\tok (clashes with x)",
		"short",
		"",
	}, "\n"))
	for slug, want := range map[string]string{
		"ro":    "reconcile\tok (reopened)",
		"con":   "hold\tok (clashes with x)",
		"other": "reconcile\tok",
		"none":  "",
	} {
		if got := unblockLast(data, slug); got != want {
			t.Errorf("unblockLast(%s) = %q, want %q", slug, got, want)
		}
	}
}

// TestUnblockWorktreeFor: worktree_for's dirname and basename. If the -wt folder goes inside the repo,
// or a trailing / doubles it, this goes red.
func TestUnblockWorktreeFor(t *testing.T) {
	for dir, want := range map[string]string{"/a/repo": "/a/repo-wt/s", "/a/repo/": "/a/repo-wt/s", "/repo": "//repo-wt/s"} {
		if got := unblockWorktreeFor(dir, "s"); got != want {
			t.Errorf("unblockWorktreeFor(%q) = %q, want %q", dir, got, want)
		}
	}
}

// TestUnblockReady: board_ready over a board of each case, in board order. If a lead story, one of a
// later or gone epic, one whose worktree is there, or one not ready counts, or a story with no epic
// loses its "-", this goes red.
func TestUnblockReady(t *testing.T) {
	p, board := unblockTestProject(t)
	s, e := filepath.Join(board, "stories"), filepath.Join(board, "epics")
	unblockTestItem(t, e, "act", "status: active")
	unblockTestItem(t, e, "lat", "status: later")
	unblockTestItem(t, s, "r1", "status: ready")
	unblockTestItem(t, s, "r2", "status: ready", "kind: lead")
	unblockTestItem(t, s, "r3", "status: ready", "epic: act", "kind: docs")
	unblockTestItem(t, s, "r4", "status: ready", "epic: lat")
	unblockTestItem(t, s, "r5", "status: ready", "epic: gone")
	unblockTestItem(t, s, "r6", "status: ready")
	unblockTestItem(t, s, "r7", "status: blocked")
	if err := os.MkdirAll(unblockWorktreeFor(p, "r6"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := &call{store: store.Files{}, frame: frame{project: p, board: board}}
	got, err := c.unblockReady(frontmatter.Reader{Store: c.store, Board: board, ProjectDir: p}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := []unblock.Ready{{Slug: "r1", Epic: "-"}, {Slug: "r3", Epic: "act"}}
	if !slices.Equal(got, want) {
		t.Errorf("unblockReady = %v, want %v", got, want)
	}
}

// TestUnblockStopped: past its deadline the walk stops before the story it would ready, exits 1 with
// the stopped line naming where it was, and writes no state; on an empty board it still stops, as a
// read the deadline cut may have hidden a story. If the deadline is not read, the walk readies the
// story past it, or a walk with nothing to do passes its deadline as a success, this goes red.
func TestUnblockStopped(t *testing.T) {
	p, board := unblockTestProject(t)
	unblockTestItem(t, filepath.Join(board, "stories"), "free", "status: blocked", "depends_on: [gone-dep]")
	t.Setenv(unblockSecondsVar, "0")
	code, out, errs := unblockTestRun(p, board, "unblock")
	if want := "swarm: unblock: stopped after 0s at the board (its scan)\n"; code != unblockFailed || out != "" || errs != want {
		t.Errorf("exit %d, stdout %q, stderr %q; want %d, nothing, %q", code, out, errs, unblockFailed, want)
	}
	if _, err := os.Stat(filepath.Join(p, ".swarm/board-state/stories/free")); err == nil {
		t.Errorf("a state file was written for free past the deadline")
	}
	empty, eboard := unblockTestProject(t)
	code, _, errs = unblockTestRun(empty, eboard, "unblock")
	if want := "swarm: unblock: stopped after 0s at the board (its scan)\n"; code != unblockFailed || errs != want {
		t.Errorf("an empty board past the deadline: exit %d, stderr %q; want %d, %q", code, errs, unblockFailed, want)
	}
	t.Setenv(unblockSecondsVar, "")
	code, out, _ = unblockTestRun(p, board, "unblock")
	if code != 0 || out != "ready: free\n" {
		t.Errorf("with the deadline at its default: exit %d, stdout %q; want 0, %q", code, out, "ready: free\n")
	}
}

// TestUnblockBadSeconds: a deadline that is not a whole number is refused before the walk. If it is
// read as 0 or as the default, this goes red.
func TestUnblockBadSeconds(t *testing.T) {
	p, board := unblockTestProject(t)
	t.Setenv(unblockSecondsVar, "soon")
	code, _, errs := unblockTestRun(p, board, "unblock")
	if code != unblockFailed || !strings.Contains(errs, unblockSecondsVar+" is a whole number") {
		t.Errorf("exit %d, stderr %q; want %d and the line naming %s", code, errs, unblockFailed, unblockSecondsVar)
	}
}

// TestReaderUnblockForms: build-exists finds a worktree, and with neither a worktree nor a git repo
// says no; clash-parent says none with stack_on_clash off; each form refuses a wrong argument count. If
// build-exists stops reading the worktree, or a form takes a missing argument, this goes red.
func TestReaderUnblockForms(t *testing.T) {
	p, board := unblockTestProject(t)
	unblockTestItem(t, filepath.Join(board, "stories"), "s", "status: ready")
	if err := os.MkdirAll(unblockWorktreeFor(p, "built"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{"_reader", readerBuildExists, p, "built"}, 0, ""},
		{[]string{"_reader", readerBuildExists, p, "nobuild"}, readerUnblockNone, ""},
		{[]string{"_reader", readerClashParent, filepath.Join(board, "stories", "s.md")}, readerUnblockNone, ""},
		{[]string{"_reader", readerBuildExists, p}, exitUsage, ""},
		{[]string{"_reader", readerOpenPR, p}, exitUsage, ""},
		{[]string{"_reader", readerClashParent}, exitUsage, ""},
	} {
		code, out, errs := unblockTestRun(p, board, c.args...)
		if code != c.code || out != c.out {
			t.Errorf("%q: exit %d, stdout %q (stderr %q); want %d, %q", c.args, code, out, errs, c.code, c.out)
		}
	}
}

// unblockTestRepo records the bound of each git run it is given.
type unblockTestRepo struct {
	iface.Repo
	bounds *[]time.Duration
}

func (r unblockTestRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	*r.bounds = append(*r.bounds, call.Bound)
	return iface.GitResult{}, nil
}

// TestUnblockDeadlineRepo: the walk's git runs are cut to the deadline. If the wrapper passes the bound
// on as it is, a hung git read runs past unblock's deadline and this goes red.
func TestUnblockDeadlineRepo(t *testing.T) {
	var bounds []time.Duration
	past, cancel := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancel()
	soon, cancel2 := context.WithTimeout(context.Background(), time.Minute)
	defer cancel2()
	for _, ctx := range []context.Context{past, soon, context.Background()} {
		_, _ = unblockDeadlineRepo{Repo: unblockTestRepo{bounds: &bounds}, ctx: ctx}.Run(iface.GitCall{Bound: time.Hour})
	}
	if len(bounds) != 3 || bounds[0] != time.Nanosecond || bounds[1] > time.Minute || bounds[1] <= 0 || bounds[2] != time.Hour {
		t.Errorf("bounds %v; want 1ns past the deadline, at most a minute before it, and the hour with none", bounds)
	}
}

// holdStopsChildVar, set to 1, makes TestHoldStops the child that runs holdStops: a fresh process,
// as another test in this binary may have run ignoreStops, which leaves the stops ignored for good.
const holdStopsChildVar = "UNBLOCK_TEST_HOLD_STOPS_CHILD"

// TestHoldStops: a TERM that comes during a held write is caught, not acted on, and given back once
// the write ends; a write with none gives nil. If the signal is dropped, or not held (the child would
// die by it), this goes red.
func TestHoldStops(t *testing.T) {
	if os.Getenv(holdStopsChildVar) == "1" {
		got := holdStops(func() {
			_ = syscall.Kill(syscall.Getpid(), syscall.SIGTERM)
			time.Sleep(200 * time.Millisecond)
		})
		none := holdStops(func() {})
		fmt.Printf("held %v, then %v\n", got, none)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHoldStops$")
	cmd.Env = append(os.Environ(), holdStopsChildVar+"=1")
	out, err := cmd.CombinedOutput()
	if want := "held terminated, then <nil>"; err != nil || !strings.Contains(string(out), want) {
		t.Errorf("the child ended %v with %q; want exit 0 and %q", err, out, want)
	}
}

// unblockTestGit makes dir a git repo with one commit and gives a runner for git in it, under a git
// config of its own so no commit signs with the user's key.
func unblockTestGit(t *testing.T, dir string) func(args ...string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "unblock test")
		t.Setenv("GIT_"+who+"_EMAIL", "unblock@test.invalid")
	}
	run := func(args ...string) {
		t.Helper()
		got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: time.Minute, Args: args})
		if err != nil || got.TimedOut || got.Code != 0 {
			t.Fatalf("git %q: %v %+v", args, err, got)
		}
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	run("init", "-q", "-b", "main")
	run("commit", "-q", "--allow-empty", "-m", "one")
	return run
}

// TestUnblockStartedElsewhere: a ready story whose only build is origin/story/<slug> (another
// machine's) counts as built and is listed started elsewhere, never startable; a story with no branch
// anywhere, and one with its local branch too, stay startable, and so does a reopened one, whose PR
// closed unmerged. If BuildExists stops reading origin's ref, far is startable and this goes red.
func TestUnblockStartedElsewhere(t *testing.T) {
	p, board := unblockTestProject(t)
	g := unblockTestGit(t, p)
	for _, s := range []string{"far", "mine", "re"} {
		g("update-ref", "refs/remotes/origin/story/"+s, "HEAD")
	}
	g("branch", "story/mine")
	s := filepath.Join(board, "stories")
	for _, slug := range []string{"far", "near", "mine", "re"} {
		unblockTestItem(t, s, slug, "status: ready")
	}
	log := "t\treconcile\tre\t-\tok (reopened)\n"
	if err := os.WriteFile(filepath.Join(p, events.LogFile), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	for slug, want := range map[string]int{"far": 0, "mine": 0, "near": readerUnblockNone} {
		if code, _, errs := unblockTestRun(p, board, "_reader", readerBuildExists, p, slug); code != want {
			t.Errorf("build-exists %s: exit %d (stderr %q), want %d", slug, code, errs, want)
		}
	}
	code, out, errs := unblockTestRun(p, board, "unblock", "--startable", unblock.Backlog)
	want := "started elsewhere: origin/story/far has no worktree here\nstartable: near\nstartable: mine\nstartable: re (its PR was closed unmerged)\n"
	if code != 0 || !unblockTestSameLines(out, want) {
		t.Errorf("unblock --startable: exit %d, stdout %q (stderr %q); want 0 and the lines of %q", code, out, errs, want)
	}
}

// unblockTestSameLines is true when a and b hold the same lines in any order, as the board's order is
// its folder's.
func unblockTestSameLines(a, b string) bool {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}
