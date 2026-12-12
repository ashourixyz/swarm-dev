package main

// These tests run the _next-form entry on fixture boards, as bash's one-line callers run it.

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// nextFormsRun runs `_next-form <args>` on the board under root and gives its exit code, stdout and
// stderr. The frame is the one binary_run hands over, the backlog conductor's name included.
func nextFormsRun(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv(nextEnvHerdr, "")
	t.Setenv(envReportEnd, "")
	var out, errs bytes.Buffer
	c := &call{
		args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: root, board: filepath.Join(root, "docs"), agentKinds: "code docs chore",
			backlog: "conduct-backlog-proj-abcdef", backlogSet: true, eventsLog: filepath.Join(root, ".swarm", "events.tsv")},
	}
	return nextForm(c), out.String(), errs.String()
}

// If the entry ran a form it does not know, or one with the wrong arguments, a caller's typo would read
// as the form's no (an exit 1 a bash test takes for false): this goes red.
func TestNextFormUsage(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{nil, {"no-such-form"}, {nextFormBuildable}, {nextFormBuildable, "a", "b"}, {nextFormPlannable, "x"}} {
		code, out, errs := nextFormsRun(t, root, args...)
		if code != exitUsage || out != "" || !strings.Contains(errs, "_next-form takes a form") {
			t.Errorf("_next-form %q: exit %d, stdout %q, stderr %q; want exit %d and the usage line", args, code, out, errs, exitUsage)
		}
	}
}

// If a yes-or-no form answered by its output and not its exit, or a form named the backlog's conductor
// by the epic's rule, bash's one-line callers (`buildable_story "$f" || continue`, group_conductor -)
// would read every story as buildable, or note a conductor that does not exist: this goes red.
func TestNextFormAnswers(t *testing.T) {
	root := t.TempDir()
	ready := filepath.Join(root, "docs", "stories", "a.md")
	draft := filepath.Join(root, "docs", "stories", "b.md")
	nextTestWrite(t, ready, "---\nstatus: ready\nkind: code\n---\n")
	nextTestWrite(t, draft, "---\nstatus: blocked\nkind: code\n---\n")
	for _, c := range []struct {
		args []string
		code int
		out  string
	}{
		{[]string{nextFormBuildable, ready}, 0, ""},
		{[]string{nextFormBuildable, draft}, nextFormNo, ""},
		{[]string{nextFormGroup, "-"}, 0, "conduct-backlog-proj-abcdef\n"},
		{[]string{nextFormGroup, "e1"}, 0, "conduct-e1\n"},
		{[]string{nextFormBoardReady}, 0, "a -\n"},
		{[]string{nextFormNoteGroup, "a"}, 0, "-\n"},
	} {
		code, out, errs := nextFormsRun(t, root, c.args...)
		if code != c.code || out != c.out {
			t.Errorf("_next-form %q: exit %d, stdout %q (stderr %q); want exit %d, stdout %q", c.args, code, out, errs, c.code, c.out)
		}
	}
}

// nextFormsClosed is a stdout whose reader has gone: every write fails.
type nextFormsClosed struct{}

func (nextFormsClosed) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

// If a form's write to a reader that stopped early (`| head -1`) turned its answer into a failure, a
// caller under pipefail would read a listing that worked as one that failed: this goes red.
func TestNextFormReaderGone(t *testing.T) {
	w := &nextWire{c: &call{stdout: nextFormsClosed{}}}
	if code := w.nextFormPrint([]string{"a -", "b -"}, 0); code != 0 {
		t.Errorf("a listing whose reader is gone exits %d; want 0", code)
	}
	if code := w.nextFormPrint([]string{"a"}, nextFormNo); code != nextFormNo {
		t.Errorf("a no whose reader is gone exits %d; want %d", code, nextFormNo)
	}
}
