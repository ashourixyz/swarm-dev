package main

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// tidyOriginSetup is tidyCmdSetup's world with board/a on origin, a gh stub that logs its call and says
// board/a's PR merged at its tip with none stacked on it, and a git stub that logs before the real git.
func tidyOriginSetup(t *testing.T) tidyCmdWorld {
	t.Helper()
	w := tidyCmdSetup(t)
	baseGit(t, w.proj, "push", "-q", "origin", "HEAD:refs/heads/board/a")
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	tip := tidyOriginHeads(t, w)[:40]
	tidyCmdWrite(t, filepath.Join(w.bin, "gh"), "#!/bin/sh\necho \"gh $*\" >> "+w.log+"\ncase \"$*\" in\n"+
		"*' --head board/a '*) echo '[{\"state\":\"MERGED\",\"headRefOid\":\""+tip+"\"}]' ;;\n*) echo '[]' ;;\nesac\n", 0o700)
	tidyCmdWrite(t, filepath.Join(w.bin, "git"), "#!/bin/sh\necho \"git $*\" >> "+w.log+"\nexec "+strconv.Quote(real)+" \"$@\"\n", 0o700)
	return w
}

// tidyOriginHeads is ls-remote's lines for origin's board branches.
func tidyOriginHeads(t *testing.T, w tidyCmdWorld) string {
	t.Helper()
	return strings.TrimSpace(baseGit(t, w.proj, "ls-remote", "--heads", "origin", "refs/heads/board/*"))
}

// Each refused call exits 1 with its line before any git, gh or herdr call. They run inside herdr, so a
// call that fell through to tidy --yes would close w:2 and remove the worktree.
func TestTidyOriginRefuses(t *testing.T) {
	w := tidyOriginSetup(t)
	for _, c := range []struct {
		name string
		env  []string
		args []string
		die  string
	}{
		{"an agent's session", []string{leadCmdEnvAgent + "=build-x"}, []string{tidyOriginFlag}, tidyOriginDieAgent},
		{"a gh caller's session", []string{leadCmdEnvGhCaller + "=build-x"}, []string{tidyOriginFlag}, tidyOriginDieAgent},
		{"a word after the flag", nil, []string{tidyOriginFlag, "x"}, tidyOriginDieArgs},
		{"the flag after --yes", nil, []string{"--yes", tidyOriginFlag}, tidyOriginDieArgs},
		{"the flag after --board", nil, []string{"--board", tidyOriginFlag}, tidyOriginDieArgs},
		{"the flag after a word", nil, []string{"x", tidyOriginFlag}, tidyOriginDieArgs},
	} {
		f := &tidyCmdCloses{}
		got := tidyCmdRun(tidyCmdFrame(w, append(c.env, "HERDR_ENV=1", "HERDR_PANE_ID=w:1")...), &tidyCmdStore{}, f, c.args...)
		if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+c.die+"\n" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 1, nothing, %q", c.name, got.code, got.stdout, got.stderr, c.die)
		}
		if calls := tidyCmdCalls(t, w); calls != "" {
			t.Errorf("%s: it ran %q; want no git, gh or herdr call", c.name, calls)
		}
		tidyStopLeft(t, c.name, w, f)
	}
}

// With HERDR_ENV unset the form deletes board/a through the git and gh adapters, makes no herdr call and
// leaves the removable worktree. If it fell into the default path, it would die with require_herdr's line.
// Named as a base branch, board/a stays: if the form dropped base_branches, that run would delete it.
func TestTidyOriginWithoutHerdr(t *testing.T) {
	w := tidyOriginSetup(t)
	for _, c := range []struct{ name, bases, line, left string }{
		{"a base branch", "main board/a", "kept board/a: base_branches names it\ndeleted 0 of 1 ", "refs/heads/board/a"},
		{"an ended one", "main", "deleted board/a (its PR MERGED at tip ", ""},
	} {
		f := &tidyCmdCloses{}
		got := tidyCmdRun(tidyCmdFrame(w, "SWARMDEV_CFG_base_branches="+c.bases), &tidyCmdStore{}, f, tidyOriginFlag)
		if got.code != 0 || got.stderr != "" || !strings.HasPrefix(got.stdout, c.line) {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want 0, %q first, nothing", c.name, got.code, got.stdout, got.stderr, c.line)
		}
		if left := tidyOriginHeads(t, w); !strings.HasSuffix(left, c.left) || (left == "") != (c.left == "") {
			t.Errorf("%s: origin has %q; want %q", c.name, left, c.left)
		}
		tidyStopLeft(t, c.name, w, f)
	}
	if calls := tidyCmdCalls(t, w); strings.Contains(calls, "herdr ") {
		t.Errorf("it ran %q; want no herdr call", calls)
	}
}

// With a pushurl of another repo that has the same branch at the same commit, the form exits 1 with no gh
// call and both repos keep the branch. If the check read git's push URL wrong, that repo would lose it.
func TestTidyOriginPushURL(t *testing.T) {
	w := tidyOriginSetup(t)
	fork := filepath.Join(filepath.Dir(w.proj), "fork.git")
	baseGit(t, w.proj, "clone", "-q", "--bare", filepath.Join(filepath.Dir(w.proj), "origin.git"), fork)
	baseGit(t, w.proj, "config", "remote.origin.pushurl", fork)
	got := tidyCmdRun(tidyCmdFrame(w), &tidyCmdStore{}, &tidyCmdCloses{}, tidyOriginFlag)
	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "swarm: tidy: origin pushes to another repo") {
		t.Errorf("code %d, stdout %q, stderr %q; want 1, nothing, its line", got.code, got.stdout, got.stderr)
	}
	if calls := tidyCmdCalls(t, w); strings.Contains(calls, "gh ") || strings.Contains(calls, " push ") {
		t.Errorf("it ran %q; want no gh call and no push", calls)
	}
	if left := tidyOriginHeads(t, w); left == "" || baseGit(t, fork, "for-each-ref", "refs/heads/board/a") == "" {
		t.Errorf("origin has %q; want board/a there and in the fork", left)
	}
}
