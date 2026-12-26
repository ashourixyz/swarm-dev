package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// dropTestEscalated is a story lead_block handed on: ready, kind: lead, with escalated_from:.
const dropTestEscalated = "---\nstatus: ready\nkind: lead\nescalated_from: code\n---\n# esc\n"

// dropSetup is board-pr's fixture (boardPRSetup) with the escalated story esc beside the plain story a,
// both on origin's main.
func dropSetup(t *testing.T) boardPRFx {
	t.Helper()
	f := boardPRSetup(t)
	pullBoardWrite(t, filepath.Join(f.proj, "stories", "esc.md"), dropTestEscalated)
	refsGit(t, f.proj, "add", "-A")
	refsGit(t, f.proj, "commit", "-q", "-m", "esc")
	refsGit(t, f.proj, "push", "-q", "origin", "main")
	return f
}

// drop deletes the escalated story in its board PR, titled with every argument after the slug as its
// reason, and prints the PR, the merge that lands it and dropped:. If the entry wired no Start or Open,
// or took only the first word of the reason, this goes red.
func TestDropThroughBoardPR(t *testing.T) {
	f := dropSetup(t)
	f.finishWant(t, 0, "deleted: stories/esc.md in the board PR "+boardPRTestURL+"\nland it: swarm.sh merge --board "+boardPRTestURL+
		"\ndropped: esc\n", "board-pr: drop-esc is a finish PR: no codex-review\n", "gone", "drop", "esc", "too", "big")
	if got := refsGit(t, f.proj, "ls-tree", "--name-only", "refs/remotes/origin/board/drop-esc", "stories/"); got != "stories/a.md" {
		t.Errorf("board/drop-esc on origin holds %q; want stories/esc.md deleted and a.md kept", got)
	}
	if got := refsGit(t, f.proj, "log", "-1", "--format=%s", "refs/remotes/origin/board/drop-esc"); got != "Drop esc: too big" {
		t.Errorf("board/drop-esc's commit is %q; want the reason whole in its title", got)
	}
}

// Each refusal dies with its line before any board PR starts: no slug, no reason or a blank one, a bad
// slug, a story the board lacks, and a plain story (neither escalated nor a fix-main story). If any
// were let through, or refused with another line, a row goes red.
func TestDropRefusals(t *testing.T) {
	f := dropSetup(t)
	for _, tc := range []struct {
		args []string
		die  string
	}{
		{nil, "drop: <slug> is missing: swarm.sh drop <slug> <reason>"},
		{[]string{"esc"}, "drop: <reason> is missing: swarm.sh drop esc <reason>"},
		{[]string{"esc", " \t"}, "drop: <reason> is missing: swarm.sh drop esc <reason>"},
		{[]string{"Bad_Slug", "why"}, "drop: bad slug 'Bad_Slug'"},
		{[]string{"nope", "why"}, "drop: no story <root>/proj/stories/nope.md"},
		{[]string{"a", "why"}, "drop: a is not an escalated story (ready, kind: lead, with escalated_from:), nor a fix-main story no build has started, so it is not dropped"},
	} {
		f.finishWant(t, finishFailed, "", "swarm: "+tc.die+"\n", tc.die+"\n", append([]string{"drop"}, tc.args...)...)
	}
	if _, err := os.Stat(filepath.Join(f.root, "proj-wt")); !os.IsNotExist(err) {
		t.Errorf("a refused drop left %s/proj-wt (%v); want no board PR started", f.root, err)
	}
}

// A TERM while the board PR's git rm runs ends that call at once, with whatever it started, and drop
// exits 143 with its die line. If the entry left its git calls on no stop, the call, in a group of its
// own the signal never reaches, would sleep on past the binary. The stub sends the TERM to the binary,
// its parent.
func TestDropStops(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	f := dropSetup(t)
	bin := filepath.Join(f.root, "bin")
	writeExecutable(t, filepath.Join(bin, "git"), `#!/bin/sh
case " $* " in *" rm -q "*) echo $$ > "$(dirname "$0")/hung"; kill -TERM $PPID; exec sleep 60 ;; esac
exec `+strconv.Quote(real)+` "$@"
`)
	die := "drop: git rm stories/esc.md failed in <root>/proj-wt/_board-drop-esc"
	start := time.Now()
	f.finishWant(t, 128+int(syscall.SIGTERM), "", "swarm: "+die+"\n", die+"\n", "drop", "esc", "why")
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("drop ended %v after its start; want it stopped at the TERM", took)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(pullBoardRead(t, filepath.Join(bin, "hung"))))
	if err != nil {
		t.Fatalf("the hung git never ran: %v", err)
	}
	if err := syscall.Kill(pid, 0); err == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Errorf("the hung git, pid %d, outlived drop", pid)
	}
}

// A superseded lead's drop refuses with the superseded: line and starts no board PR. If drop made no
// check of its own, this goes red.
func TestDropSuperseded(t *testing.T) {
	f, calls := dropSetup(t).boardPRSupersededBy(t, "sess-a", "999")
	f.finishWant(t, finishFailed, "", "swarm: "+nextLeadTestLine+"\n", nextLeadTestLine+"\n", "drop", "esc", "why")
	f.boardPRSupersededNone(t, calls)
}
