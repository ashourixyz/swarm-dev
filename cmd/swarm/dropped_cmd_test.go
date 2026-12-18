package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The dropped-lines command in-process, over a bare origin at <root>/o/r.git, its clone <root>/r, which
// repos_dir (<root>) names for o/r, and a project <root>/proj whose board docs/ is in its repo. W, a work
// repo, pushes main with docs/stories/s.md; its branch own deletes that file, main then adds `fix: true`
// to it, and own's merge of main keeps the deletion: PR 7's head, own. gh is droppedCmdTestHost.
// internal/merge's dropped_cmd_test.go holds the rules; these hold what the frame hands them and what
// the command prints and exits.

// droppedCmdTestWorld is the origin's clone, the project, PR 7's head and gh's answers.
type droppedCmdTestWorld struct {
	root, clone, proj, own string
	host                   *droppedCmdTestHost
}

// droppedCmdTestHost is gh: each answer by its args joined with spaces, and a 404 for any other call.
type droppedCmdTestHost struct {
	answers map[string]iface.GhResult
	calls   []string
}

func (h *droppedCmdTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	key := strings.Join(args, " ")
	h.calls = append(h.calls, key)
	if r, ok := h.answers[key]; ok {
		return r
	}
	return iface.GhResult{Stderr: []byte("gh: Not Found (HTTP 404)\n"), Exit: 1}
}

// droppedCmdTestList is the dropped-lines command's read of PR 7's commits, as gh is called.
const droppedCmdTestList = "api --paginate repos/o/r/pulls/7/commits?per_page=100 --jq .[].sha"

// droppedCmdTestWrite writes body to name under dir, making its folder.
func droppedCmdTestWrite(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func droppedCmdTestSetup(t *testing.T) droppedCmdTestWorld {
	t.Helper()
	w := prFetchTestSetup(t) // git's environment, and an origin, a clone and a project to replace
	for _, d := range []string{w.clone, w.proj, filepath.Join(w.root, "o"), filepath.Join(w.root, "w")} {
		if err := os.RemoveAll(d); err != nil {
			t.Fatal(err)
		}
	}
	origin, work := filepath.Join(w.root, "o", "r.git"), filepath.Join(w.root, "w")
	refsGit(t, w.root, "init", "-q", "--bare", origin)
	refsGit(t, w.root, "init", "-q", "-b", "main", work)
	droppedCmdTestWrite(t, work, "f", "one\ntwo\n")
	droppedCmdTestWrite(t, work, "docs/stories/s.md", "status: ready\nx\n")
	refsGit(t, work, "add", "-A")
	refsGit(t, work, "commit", "-q", "-m", "main0")
	refsGit(t, work, "checkout", "-q", "-b", "own")
	refsGit(t, work, "rm", "-q", "docs/stories/s.md")
	refsGit(t, work, "commit", "-q", "-m", "the story is done")
	refsGit(t, work, "checkout", "-q", "main")
	droppedCmdTestWrite(t, work, "docs/stories/s.md", "status: ready\nfix: true\nx\n")
	refsGit(t, work, "commit", "-q", "-am", "fix: true")
	refsGit(t, work, "push", "-q", origin, "main")
	refsGit(t, work, "checkout", "-q", "own")
	// own deleted s.md and main changed it: the merge stops on that conflict, which the deletion resolves.
	_, _ = git.Repo{}.Run(iface.GitCall{Dir: work, Bound: refsTestBound, Args: []string{"merge", "-q", "--no-ff", "--no-commit", "main"}})
	refsGit(t, work, "rm", "-q", "docs/stories/s.md")
	refsGit(t, work, "commit", "-q", "--no-edit")
	own := refsGit(t, work, "rev-parse", "HEAD")
	refsGit(t, work, "push", "-q", origin, own+":refs/pull/7/head")
	refsGit(t, w.root, "clone", "-q", origin, w.clone)
	refsGit(t, w.root, "init", "-q", w.proj)
	refsGit(t, w.proj, "remote", "add", "origin", "https://example.invalid/o/board.git")
	list := refsGit(t, work, "rev-list", "--reverse", "main.."+own)
	host := &droppedCmdTestHost{answers: map[string]iface.GhResult{
		droppedCmdTestList: {Stdout: []byte(list + "\n")},
		"repo view https://example.invalid/o/board.git --json nameWithOwner": {Stdout: []byte(`{"nameWithOwner":"o/r"}` + "\n")},
	}}
	return droppedCmdTestWorld{root: w.root, clone: w.clone, proj: w.proj, own: own, host: host}
}

// droppedCmdTestRun runs the command in-process over w with args, the board docs/ in the project's
// repo when inRepo, and gives its exit, stdout and stderr.
func droppedCmdTestRun(t *testing.T, w droppedCmdTestWorld, inRepo bool, run func(*call, func(context.Context) iface.Repo, iface.CodeHost) int, args ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{args: args, stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: w.proj, board: filepath.Join(w.proj, "docs"), boardRel: "docs/", boardInRepo: inRepo,
			settings: []setting{{key: reposDirKey, value: w.root}}}}
	code := run(c, prFetchRepo, w.host)
	return code, out.String(), errs.String()
}

// droppedCmdTestRefs fails the test when the clone holds a ref under refs/swarm.
func droppedCmdTestRefs(t *testing.T, w droppedCmdTestWorld, name string) {
	t.Helper()
	if refs := refsGit(t, w.clone, "for-each-ref", "refs/swarm"); refs != "" {
		t.Errorf("%s: left %q", name, refs)
	}
}

// With --story s, the board in the repo and gh naming the project's origin o/r, the story's own file is
// the frame's docs/stories/s.md, which the head deletes: exit 0, nothing printed. With no --story, with
// the board outside the repo, or with gh naming another repo for the project, the line the head's merge
// drops from it is a drop: exit 1, its line on stdout. None leaves a ref.
func TestDroppedCmdEntryOwnStory(t *testing.T) {
	w := droppedCmdTestSetup(t)
	code, out, errs := droppedCmdTestRun(t, w, true, droppedCmdEntry, "--story", "s", "o/r", "7", w.own, "main")
	if code != 0 || out != "" || errs != "" {
		t.Errorf("the story's own file: exit %d, stdout %q, stderr %q; want exit 0 and nothing printed", code, out, errs)
	}
	droppedCmdTestRefs(t, w, "the story's own file")

	want := w.own[:7] + " docs/stories/s.md: fix: true\n"
	code, out, errs = droppedCmdTestRun(t, w, true, droppedCmdEntry, "o/r", "7", w.own, "main")
	if code != 1 || out != want || errs != "" {
		t.Errorf("no --story: exit %d, stdout %q, stderr %q; want exit 1, stdout %q", code, out, errs, want)
	}
	code, out, _ = droppedCmdTestRun(t, w, false, droppedCmdEntry, "--story", "s", "o/r", "7", w.own, "main")
	if code != 1 || out != want {
		t.Errorf("the board outside the repo: exit %d, stdout %q; want exit 1, stdout %q", code, out, want)
	}
	w.host.answers["repo view https://example.invalid/o/board.git --json nameWithOwner"] = iface.GhResult{Stdout: []byte(`{"nameWithOwner":"o/board"}` + "\n")}
	code, out, _ = droppedCmdTestRun(t, w, true, droppedCmdEntry, "--story", "s", "o/r", "7", w.own, "main")
	if code != 1 || out != want {
		t.Errorf("gh naming another repo for the project: exit %d, stdout %q; want exit 1, stdout %q", code, out, want)
	}
	droppedCmdTestRefs(t, w, "a drop")
}

// Every stop exits 2, never 1, with its line on stderr after "swarm: ": a usage stop, a head gh does
// not list, and a SWARM_BASE_MOVED_WAIT that is no whole number, which reads nothing.
func TestDroppedCmdEntryStops(t *testing.T) {
	w := droppedCmdTestSetup(t)
	code, out, errs := droppedCmdTestRun(t, w, true, droppedCmdEntry, "o/r", "7", "nothex", "main")
	if want := "swarm: dropped-lines: usage: swarm.sh dropped-lines [--story <slug>] <owner/repo> <n> <40-character head SHA> <base>\n"; code != droppedCmdStop || out != "" || errs != want {
		t.Errorf("a head that is no SHA: exit %d, stdout %q, stderr %q; want exit 2, stderr %q", code, out, errs, want)
	}
	w.host.answers[droppedCmdTestList] = iface.GhResult{Stdout: []byte(strings.Repeat("0", 40) + "\n")}
	code, _, errs = droppedCmdTestRun(t, w, true, droppedCmdEntry, "o/r", "7", w.own, "main")
	if code != droppedCmdStop || !strings.HasSuffix(errs, "commits as gh lists them: the PR's head moved\n") {
		t.Errorf("a head gh does not list: exit %d, stderr %q; want exit 2 and the moved line", code, errs)
	}
	t.Setenv(droppedCmdMovedEnv, "1.5")
	calls := len(w.host.calls)
	code, _, errs = droppedCmdTestRun(t, w, true, droppedCmdEntry, "o/r", "7", w.own, "main")
	if code != droppedCmdStop || errs != "swarm: dropped-lines: "+droppedCmdMovedEnv+" must be a whole number of seconds\n" || len(w.host.calls) != calls {
		t.Errorf("a wait that is no whole number: exit %d, stderr %q, %d gh calls; want exit 2, its line and no call", code, errs, len(w.host.calls)-calls)
	}
	droppedCmdTestRefs(t, w, "a stop")
}

// droppedCmdTestHang is a gh that answers only once its context ends, cut short.
type droppedCmdTestHang struct{}

func (droppedCmdTestHang) Run(ctx context.Context, _ ...string) iface.GhResult {
	<-ctx.Done()
	return iface.GhResult{Exit: -1, CutShort: true}
}

// The check's gh reads (a stacked parent's lookup) bound themselves from no context of the caller's, and
// gh runs in a group of its own, so only the stop can end one early: a stop that ends ends the read.
func TestDroppedCmdDepsCheckStops(t *testing.T) {
	stop, cancel := context.WithCancel(context.Background())
	d := droppedCmdDeps(&call{store: store.Files{}}, prFetchRepo, droppedCmdTestHang{}, stop)
	done := make(chan iface.GhResult, 1)
	go func() { done <- d.Check.Host.Run(context.Background(), "api", "repos/o/r/commits/x/pulls") }()
	cancel()
	select {
	case r := <-done:
		if !r.CutShort {
			t.Errorf("the read ended with %+v, want it cut short", r)
		}
	case <-time.After(refsTestLimit):
		t.Fatalf("the check's gh read did not end within %v of the stop", refsTestLimit)
	}
}
