package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stackAllowProject is a project folder with x's record holding lines, or with no record when lines
// is nil. A lone "" is a record with no branch, as set writes for a build on the base.
func stackAllowProject(t *testing.T, lines ...string) string {
	t.Helper()
	dir := t.TempDir()
	if lines != nil {
		if err := os.MkdirAll(filepath.Join(dir, ".swarm", "stack"), 0o755); err != nil {
			t.Fatal(err)
		}
		body := strings.Join(lines, "\n")
		if body != "" {
			body += "\n"
		}
		if err := os.WriteFile(filepath.Join(dir, ".swarm", "stack", "x"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// If add stops writing a parent the record lacks, writes one twice, makes a record a build from before
// the guard never had, or writes anything when an argument is bad, the guard allows the wrong merges or refuses the Stacked line's, and this goes red.
func TestStackAllowAdd(t *testing.T) {
	dir := stackAllowProject(t, "")
	env := []string{"SWARMDEV_PROJECT=" + dir}
	path := filepath.Join(dir, ".swarm", "stack", "x")
	if got := runFixture(t, env, "", "_stack-allow", "add", "y", "story/p"); got.code != 0 || got.stderr != "" {
		t.Errorf("_stack-allow add y with no record: code %d, stderr %q; want 0", got.code, got.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".swarm", "stack", "y")); !os.IsNotExist(err) {
		t.Errorf("_stack-allow add y made a record for a build from before the guard: %v", err)
	}
	for _, args := range [][]string{{"story/p"}, {"story/p", "story/q"}} {
		got := runFixture(t, env, "", append([]string{"_stack-allow", "add", "x"}, args...)...)
		if got.code != 0 || got.stdout != "" || got.stderr != "" {
			t.Errorf("_stack-allow add x %q: code %d, stdout %q, stderr %q; want 0 and nothing", args, got.code, got.stdout, got.stderr)
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "story/p\nstory/q\n" {
		t.Errorf("x's record after two adds: %q, %v; want story/p then story/q, each once", data, err)
	}
	for _, args := range [][]string{{"x", "story/r", "main"}, {"x", "origin/story/r"}, {"../x", "story/r"}, {"x", "story/../r"}} {
		got := runFixture(t, env, "", append([]string{"_stack-allow", "add"}, args...)...)
		if got.code != exitUsage || got.stderr == "" {
			t.Errorf("_stack-allow add %q: code %d, stderr %q; want %d and a line", args, got.code, got.stderr, exitUsage)
		}
	}
	if data, _ := os.ReadFile(path); string(data) != "story/p\nstory/q\n" {
		t.Errorf("a refused add changed x's record: %q", data)
	}
	if got := runFixture(t, nil, "", "_stack-allow", "add", "x", "story/p"); got.code != exitUsage || !strings.Contains(got.stderr, "needs the frame") {
		t.Errorf("_stack-allow add with no frame: code %d, stderr %q; want %d, needs the frame", got.code, got.stderr, exitUsage)
	}
}

// If set keeps a branch an earlier build's record named, writes a branch twice, leaves no empty record
// when given none, or writes anything when an argument is bad, a rebuilt story's guard allows a parent its
// new Stacked line never names, and this goes red.
func TestStackAllowSet(t *testing.T) {
	dir := stackAllowProject(t, "story/old", "story/p")
	env := []string{"SWARMDEV_PROJECT=" + dir}
	path := filepath.Join(dir, ".swarm", "stack", "x")
	if got := runFixture(t, env, "", "_stack-allow", "set", "x", "story/p", "story/q", "story/p"); got.code != 0 || got.stdout != "" || got.stderr != "" {
		t.Errorf("_stack-allow set x: code %d, stdout %q, stderr %q; want 0 and nothing", got.code, got.stdout, got.stderr)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "story/p\nstory/q\n" {
		t.Errorf("x's record after set: %q, %v; want story/p then story/q alone", data, err)
	}
	if got := runFixture(t, env, "", "_stack-allow", "set", "x", "story/r", "main"); got.code != exitUsage || got.stderr == "" {
		t.Errorf("_stack-allow set x story/r main: code %d, stderr %q; want %d and a line", got.code, got.stderr, exitUsage)
	}
	if data, _ := os.ReadFile(path); string(data) != "story/p\nstory/q\n" {
		t.Errorf("a refused set changed x's record: %q", data)
	}
	if got := runFixture(t, env, "", "_stack-allow", "set", "x"); got.code != 0 || got.stderr != "" {
		t.Errorf("_stack-allow set x with no branch: code %d, stderr %q; want 0", got.code, got.stderr)
	}
	if data, err := os.ReadFile(path); err != nil || len(data) != 0 {
		t.Errorf("_stack-allow set x with no branch: the record holds %q, %v; want an empty record", data, err)
	}
	if got := runFixture(t, env, "", "_stack-allow", "set", "y", "story/p"); got.code != 0 {
		t.Errorf("_stack-allow set y with no .swarm/stack yet: code %d, stderr %q", got.code, got.stderr)
	} else if data, err := os.ReadFile(filepath.Join(dir, ".swarm", "stack", "y")); err != nil || string(data) != "story/p\n" {
		t.Errorf("y's new record: %q, %v", data, err)
	}
}

// If check stops reading the record, reads an empty one as a missing one, stops allowing the
// checkout's own branch or the base, refuses a build that has no record (one started before the
// guard), refuses with any code but stackAllowRefused, or makes a record, the hook lets an unnamed
// parent through or refuses the merges a builder's brief tells it to make, and a row goes red.
func TestStackAllowCheck(t *testing.T) {
	recorded := stackAllowProject(t, "story/p")
	bare := stackAllowProject(t, "")
	before := stackAllowProject(t)
	for _, c := range []struct {
		project, branch string
		words           []string
		code            int
	}{
		{bare, "story/x", []string{"merge", "origin/story/p"}, stackAllowRefused},
		{recorded, "story/x", []string{"merge", "origin/story/p"}, 0},
		{recorded, "story/x", []string{"merge", "origin/story/q"}, stackAllowRefused},
		{bare, "story/x", []string{"pull", "--ff-only", "origin", "story/x"}, 0},
		{bare, "story/x", []string{"merge", "origin/main"}, 0},
		{bare, "", []string{"merge", "origin/story/x"}, stackAllowRefused},
		{recorded, "story/y", []string{"merge", "origin/story/p"}, 0},
		{before, "story/x", []string{"merge", "origin/story/p"}, 0},
	} {
		got := runFixture(t, nil, "", append([]string{"_stack-allow", "check", c.project, c.branch}, c.words...)...)
		refusal := c.code == stackAllowRefused
		if got.code != c.code || (got.stdout != "") != refusal || got.stderr != "" {
			t.Errorf("check on %s %q: code %d, stdout %q, stderr %q; want %d", c.branch, c.words, got.code, got.stdout, got.stderr, c.code)
		}
		if refusal && (!strings.HasPrefix(got.stdout, "story/") || strings.Count(got.stdout, "\n") != 1) {
			t.Errorf("check on %s %q: the refusal %q is not one line naming the branch", c.branch, c.words, got.stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(before, ".swarm")); !os.IsNotExist(err) {
		t.Errorf("check made %s/.swarm: %v", before, err)
	}
}

// If the entry runs with arguments its callers never give, it must stop with exitUsage, which the
// hook reads as no verdict: refusing in its place goes red.
func TestStackAllowArguments(t *testing.T) {
	use := "swarm: " + stackAllowUsage
	for _, c := range []struct {
		args []string
		line string
	}{
		{nil, use + ", and was given no arguments\n"},
		{[]string{"add", "x"}, use + ", not 'add' with 1 more argument(s)\n"},
		{[]string{"set"}, use + ", not 'set' with 0 more argument(s)\n"},
		{[]string{"check", "/p", "story/x"}, use + ", not 'check' with 2 more argument(s)\n"},
		{[]string{"bogus", "a", "b", "c"}, use + ", not 'bogus' with 3 more argument(s)\n"},
		{[]string{"check", "rel", "story/x", "merge", "origin/story/p"}, "swarm: _stack-allow check: the project must be an absolute path, not 'rel'\n"},
	} {
		got := runFixture(t, nil, "", append([]string{"_stack-allow"}, c.args...)...)
		if got.code != exitUsage || got.stdout != "" || got.stderr != c.line {
			t.Errorf("_stack-allow %q: code %d, stdout %q, stderr %q; want %d, nothing, %q", c.args, got.code, got.stdout, got.stderr, exitUsage, c.line)
		}
	}
}
