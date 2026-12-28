package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/drive"
)

// readyTellTestCall is a call in a project of its own.
func readyTellTestCall(t *testing.T, args ...string) (c *call, out, errs *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	out, errs = &bytes.Buffer{}, &bytes.Buffer{}
	c = &call{args: args, stdout: out, stderr: errs, store: store.Files{}, frame: frame{project: dir, home: dir, board: dir + "/docs"}, kept: &frameKept{}}
	return c, out, errs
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
		c, out, errs := readyTellTestCall(t, args...)
		exited := -1
		code := readyTellCmd(c, func(n int) { exited = n })
		if code != exitUsage || out.Len() != 0 || !strings.Contains(errs.String(), "_ready-tell takes [--pid <pid>]") ||
			strings.Contains(errs.String(), reconcileWaitVar) || exited != -1 {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, exit called %d; want %d and its usage line alone", args, code, out, errs, exited, exitUsage)
		}
		if !strings.HasPrefix(c.kept.die, "_ready-tell takes ") {
			t.Errorf("%q: the command kept %q; want the usage line", args, c.kept.die)
		}
	}
}

// reconcile runs in _ready-tell's process and keeps a die line of its own: if the command's call kept it,
// the merge would log reconcile's failure as its own outcome, and if --pid were lost,
// a retired pane would wait on the wrong command. Each goes red here.
func TestReadyTellReconcileKeepsItsOwnDie(t *testing.T) {
	t.Setenv(reconcileWaitVar, "x")
	c, _, errs := readyTellTestCall(t)
	if code, die := readyTellReconcile(c, nil); code != reconcileDied || !strings.Contains(die, reconcileWaitVar) {
		t.Errorf("exit %d, die %q; want reconcile's %d and its line on %s", code, die, reconcileDied, reconcileWaitVar)
	}
	if c.kept.die != "" {
		t.Errorf("the command kept %q; want nothing", c.kept.die)
	}
	if !strings.Contains(errs.String(), reconcileWaitVar) {
		t.Errorf("stderr %q; want reconcile's line", errs)
	}
	if code, die := readyTellReconcile(c, []string{reconcilePidFlag, "x"}); code != exitUsage || !strings.Contains(die, "--pid takes a process id, not 'x'") {
		t.Errorf("a --pid of x: exit %d, die %q; want %d and reconcile's refusal of it", code, die, exitUsage)
	}
}

// binary_run hands _ready-tell no backlog conductor's name, and reconcile's closes and conduct_ready's
// backlog checks in its process need it: if the entry did not work it out, they would fail or read an
// empty name, and this goes red.
func TestReadyTellHasTheBacklogName(t *testing.T) {
	c, _, _ := readyTellTestCall(t)
	readyTellCmd(c, func(int) {})
	if got, err := c.frame.backlogConductor(); err != nil || got != drive.BacklogConductor(c.frame.project) {
		t.Errorf("the backlog conductor is %q (%v); want %q", got, err, drive.BacklogConductor(c.frame.project))
	}
}
