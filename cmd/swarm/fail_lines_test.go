package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// failLinesTestParent is the stacked parent's PR URL a body names after `Merge after`.
const failLinesTestParent = "https://github.com/o/r/pull/1"

// failLinesTestHost is gh for the tests: pr view of failLinesTestParent gives view, and every other
// call fails. It keeps each call's arguments.
type failLinesTestHost struct {
	view  string
	calls *[]string
}

func (h failLinesTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	*h.calls = append(*h.calls, strings.Join(args, " "))
	if len(args) > 2 && args[0] == "pr" && args[1] == "view" && args[2] == failLinesTestParent && h.view != "" {
		return iface.GhResult{Stdout: []byte(h.view)}
	}
	return iface.GhResult{Exit: 1}
}

// failLinesTestWorld is a bare origin whose main has one commit, and a clone of it on branch
// story/child, which is the cwd. git reads no config of the user's.
type failLinesTestWorld struct {
	origin, clone string
}

func failLinesSetup(t *testing.T) failLinesTestWorld {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
	root := t.TempDir()
	w := failLinesTestWorld{origin: filepath.Join(root, "o.git"), clone: filepath.Join(root, "c")}
	seed := filepath.Join(root, "seed")
	baseGit(t, root, "init", "-q", "-b", "main", seed)
	failLinesWrite(t, seed, "old_test.go", "package x\n\nfunc TestOld(t *testing.T) {}\n")
	baseGit(t, seed, "add", ".")
	baseGit(t, seed, "commit", "-q", "-m", "first")
	baseGit(t, root, "clone", "-q", "--bare", seed, w.origin)
	baseGit(t, root, "clone", "-q", w.origin, w.clone)
	baseGit(t, w.clone, "checkout", "-q", "-b", "story/child")
	t.Chdir(w.clone)
	return w
}

// failLinesWrite writes text to dir/name.
func failLinesWrite(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// failLinesRunIn runs the entry over body, written to a file outside the clone, with gh as host, and
// gives the exit code, stdout and stderr.
func failLinesRunIn(t *testing.T, host failLinesTestHost, body string) (int, string, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "body.md")
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errs strings.Builder
	c := &call{args: []string{file}, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	return failLinesRun(c, host, git.Repo{}), out.String(), errs.String()
}

// failLinesLine is the line the entry prints for a test with no FAIL line.
func failLinesLine(name string) string {
	return "  rules-unchecked: " + name + " has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked <PR URL> …)\n"
}

// If fail-lines stops reading the working tree (an uncommitted or untracked test), stops reading the
// body's FAIL lines, or exits 0 with a line printed, a row goes red. Each runs real git on a local bare
// origin.
func TestFailLinesOwnDiff(t *testing.T) {
	w := failLinesSetup(t)
	failLinesWrite(t, w.clone, "x_test.go", "package x\n\nfunc TestX(t *testing.T) {}\n")
	var calls []string
	host := failLinesTestHost{calls: &calls}
	for _, tc := range []struct {
		why, body string
		code      int
		out       string
	}{
		{"an untracked test with no FAIL line in the body", "Built it.", failLinesFound, failLinesLine("TestX")},
		{"the body holds its FAIL line", "Proofs:\n    --- FAIL: TestX (0.00s)\n", 0, ""},
	} {
		code, out, errs := failLinesRunIn(t, host, tc.body)
		if code != tc.code || out != tc.out {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, stdout %q", tc.why, code, out, errs, tc.code, tc.out)
		}
	}
	// Tracked and uncommitted, then committed: the same test, read from the diff to the working tree.
	baseGit(t, w.clone, "add", "x_test.go")
	if code, out, _ := failLinesRunIn(t, host, "none"); code != failLinesFound || out != failLinesLine("TestX") {
		t.Errorf("a staged test: exit %d, stdout %q; want exit 1 and its line", code, out)
	}
	baseGit(t, w.clone, "commit", "-q", "-m", "x")
	if code, out, _ := failLinesRunIn(t, host, "none"); code != failLinesFound || out != failLinesLine("TestX") {
		t.Errorf("a committed test: exit %d, stdout %q; want exit 1 and its line", code, out)
	}
	if len(calls) != 0 {
		t.Errorf("a body with no Merge after line asked gh %q; want no call", calls)
	}
}

// If a flag-gated recorder needs a FAIL line once it reaches the entry, this goes red: a test that
// only runs with its -record flag set guards no rule.
func TestFailLinesRecorder(t *testing.T) {
	w := failLinesSetup(t)
	failLinesWrite(t, w.clone, "rec_test.go", "package x\n\nvar rec = flag.String(\"rec\", \"\", \"record\")\n\n"+
		"func TestRecord(t *testing.T) {\n\tif *rec == \"\" {\n\t\tt.Skip(\"set -rec\")\n\t}\n}\n")
	if code, out, errs := failLinesRunIn(t, failLinesTestHost{calls: new([]string)}, "none"); code != 0 || out != "" {
		t.Errorf("a recorder: exit %d, stdout %q, stderr %q; want exit 0 and nothing", code, out, errs)
	}
}

// If fail-lines stops reading a stacked parent's diff, counts a parent's test as the branch's own, or
// stops saying so when gh cannot read the parent (and counting its tests as the branch's), a row goes
// red. The parent's branch is on origin and the child starts on it, unpushed.
func TestFailLinesStackedParent(t *testing.T) {
	w := failLinesSetup(t)
	baseGit(t, w.clone, "checkout", "-q", "-b", "story/parent", "origin/main")
	failLinesWrite(t, w.clone, "p_test.go", "package x\n\nfunc TestParent(t *testing.T) {}\n")
	baseGit(t, w.clone, "add", ".")
	baseGit(t, w.clone, "commit", "-q", "-m", "parent")
	baseGit(t, w.clone, "push", "-q", "origin", "story/parent")
	oid := strings.TrimSpace(baseGit(t, w.clone, "rev-parse", "HEAD"))
	baseGit(t, w.clone, "checkout", "-q", "-B", "story/child", "story/parent")
	failLinesWrite(t, w.clone, "c_test.go", "package x\n\nfunc TestChild(t *testing.T) {}\n")
	view := `{"baseRefName":"main","headRefOid":"` + oid + `"}`
	body := "Merge after `" + failLinesTestParent + "`.\n    --- FAIL: TestChild (0.00s)\n"
	var calls []string
	if code, out, errs := failLinesRunIn(t, failLinesTestHost{view: view, calls: &calls}, body); code != 0 || out != "" {
		t.Errorf("the parent's test: exit %d, stdout %q, stderr %q; want exit 0 and nothing", code, out, errs)
	}
	if want := "pr view " + failLinesTestParent + " --json baseRefName,headRefOid"; len(calls) != 1 || calls[0] != want {
		t.Errorf("gh calls %q; want only %q", calls, want)
	}
	unread := failLinesParentHead + failLinesTestParent + " not read (gh pr view" + failLinesParentTail + "\n"
	if code, out, _ := failLinesRunIn(t, failLinesTestHost{calls: new([]string)}, body); code != failLinesFound || out != unread+failLinesLine("TestParent") {
		t.Errorf("a parent gh cannot read: exit %d, stdout %q; want exit 1, %q and TestParent's line", code, out, unread)
	}
}

// If fail-lines reads a parent's head only by its branch, this goes red: the parent moved on after
// the child took it, from another clone, and its branch is gone from origin (as GitHub deletes it after
// a merge), so the new head is only on the PR's own ref, refs/pull/1/head.
func TestFailLinesParentBranchGone(t *testing.T) {
	w := failLinesSetup(t)
	baseGit(t, w.clone, "checkout", "-q", "-b", "story/parent", "origin/main")
	failLinesWrite(t, w.clone, "p_test.go", "package x\n\nfunc TestParent(t *testing.T) {}\n")
	baseGit(t, w.clone, "add", ".")
	baseGit(t, w.clone, "commit", "-q", "-m", "parent")
	baseGit(t, w.clone, "push", "-q", "origin", "story/parent")
	baseGit(t, w.clone, "checkout", "-q", "-B", "story/child", "story/parent")
	failLinesWrite(t, w.clone, "c_test.go", "package x\n\nfunc TestChild(t *testing.T) {}\n")
	other := filepath.Join(filepath.Dir(w.clone), "other")
	baseGit(t, filepath.Dir(w.clone), "clone", "-q", "-b", "story/parent", w.origin, other)
	failLinesWrite(t, other, "later_test.go", "package x\n\nfunc TestLater(t *testing.T) {}\n")
	baseGit(t, other, "add", ".")
	baseGit(t, other, "commit", "-q", "-m", "later")
	baseGit(t, other, "push", "-q", "origin", "HEAD:refs/pull/1/head", ":story/parent")
	oid := strings.TrimSpace(baseGit(t, other, "rev-parse", "HEAD"))
	view := `{"baseRefName":"main","headRefOid":"` + oid + `"}`
	body := "Merge after " + failLinesTestParent + "\n    --- FAIL: TestChild (0.00s)\n"
	if code, out, errs := failLinesRunIn(t, failLinesTestHost{view: view, calls: new([]string)}, body); code != 0 || out != "" {
		t.Errorf("a parent whose branch is gone: exit %d, stdout %q, stderr %q; want exit 0 and nothing", code, out, errs)
	}
}

// If fail-lines stops refusing a missing or second argument, or a body file it cannot read, with exit
// 2 and one line, a row goes red: a builder's script would read the run as "every test has its line".
func TestFailLinesRefusals(t *testing.T) {
	failLinesSetup(t)
	for _, tc := range []struct {
		why  string
		args []string
		errs string
	}{
		{"no body file", nil, "swarm: " + failLinesUsage + "\n"},
		{"two arguments", []string{"a", "b"}, "swarm: " + failLinesUsage + "\n"},
		{"a body file that is not there", []string{"/nonexistent/body.md"}, "swarm: fail-lines: cannot read the body file /nonexistent/body.md: open /nonexistent/body.md: no such file or directory\n"},
	} {
		var out, errs strings.Builder
		c := &call{args: tc.args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
		if code := failLinesRun(c, failLinesTestHost{calls: new([]string)}, git.Repo{}); code != failLinesFailed || out.String() != "" || errs.String() != tc.errs {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, stderr %q", tc.why, code, out.String(), errs.String(), failLinesFailed, tc.errs)
		}
	}
}
