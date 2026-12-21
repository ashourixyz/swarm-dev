package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
)

// readyTellTestCall is a call in a project of its own, whose die file is the command's: die.
func readyTellTestCall(t *testing.T, args ...string) (c *call, out, errs *bytes.Buffer, die string) {
	t.Helper()
	dir := t.TempDir()
	out, errs = &bytes.Buffer{}, &bytes.Buffer{}
	die = filepath.Join(dir, "die")
	c = &call{args: args, stdout: out, stderr: errs, store: store.Files{}, frame: frame{project: dir, home: dir, board: dir + "/docs", dieFile: die}}
	return c, out, errs, die
}

// readyTellTestRead is the file's text, "" when it is not there.
func readyTellTestRead(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// A merge that handed the wrong arguments, or lost the URL, the merge commit or the board before it,
// would tell conductors of nothing, or of the wrong commit: each goes red unless it is refused with one
// line and no reconcile runs. Empty <files> and <before> are a board PR's own, so they are not refused.
func TestReadyTellRefusesOtherArguments(t *testing.T) {
	t.Setenv(reconcileWaitVar, "x") // a reconcile that ran would die on it, and say so
	for _, args := range [][]string{
		{},
		{"u", "o", "f", "b"},
		{"u", "o", "f", "b", "p", "extra"},
		{"", "o", "f", "b", "p"},
		{"u", "", "f", "b", "p"},
		{"u", "o", "f", "b", ""},
		{reconcilePidFlag, "1", "u", "o", "f", "b"},
	} {
		c, out, errs, die := readyTellTestCall(t, args...)
		exited := -1
		code := readyTellCmd(c, func(n int) { exited = n })
		if code != exitUsage || out.Len() != 0 || !strings.Contains(errs.String(), "_ready-tell takes [--pid <pid>]") ||
			strings.Contains(errs.String(), reconcileWaitVar) || exited != -1 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, exit called %d; want %d and its usage line alone", args, code, out, errs, exited, exitUsage)
		}
		if got := readyTellTestRead(die); !strings.HasPrefix(got, "_ready-tell takes ") {
			t.Errorf("%q: the command's die file holds %q; want the usage line", args, got)
		}
	}
}

// reconcile runs in _ready-tell's process with a die file of its own: if its die line reached the
// command's die file, the merge would log reconcile's failure as its own outcome, and if --pid were lost,
// a retired pane would wait on the wrong command. Each goes red here.
func TestReadyTellReconcileKeepsItsOwnDie(t *testing.T) {
	t.Setenv(reconcileWaitVar, "x")
	c, _, errs, die := readyTellTestCall(t)
	own := filepath.Join(t.TempDir(), "reconcile-die")
	if code := readyTellReconcile(c, nil, own); code != reconcileDied {
		t.Errorf("exit %d; want reconcile's %d", code, reconcileDied)
	}
	if got := readyTellTestRead(own); !strings.Contains(got, reconcileWaitVar) {
		t.Errorf("reconcile's own die file holds %q; want its line on %s", got, reconcileWaitVar)
	}
	if got := readyTellTestRead(die); got != "" {
		t.Errorf("the command's die file holds %q; want nothing", got)
	}
	if !strings.Contains(errs.String(), reconcileWaitVar) {
		t.Errorf("stderr %q; want reconcile's line", errs)
	}
	if code := readyTellReconcile(c, []string{reconcilePidFlag, "x"}, own); code != exitUsage || !strings.Contains(readyTellTestRead(own), "--pid takes a process id, not 'x'") {
		t.Errorf("a --pid of x: exit %d, die %q; want %d and reconcile's refusal of it", code, readyTellTestRead(own), exitUsage)
	}
}

// binary_run hands _ready-tell no backlog conductor's name, and reconcile's closes and conduct_ready's
// backlog checks in its process need it: if the entry did not work it out, they would fail or read an
// empty name, and this goes red.
func TestReadyTellHasTheBacklogName(t *testing.T) {
	c, _, _, _ := readyTellTestCall(t)
	readyTellCmd(c, func(int) {})
	if got, err := c.frame.backlogConductor(); err != nil || got != drive.BacklogConductor(c.frame.project) {
		t.Errorf("the backlog conductor is %q (%v); want %q", got, err, drive.BacklogConductor(c.frame.project))
	}
}
