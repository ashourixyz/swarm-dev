package main

// moved_codex_review_test.go runs the whole codex-review command, as a process of its own, where codex
// reviews, is switched off or is stopped. moved_codex_test.go has the runs where codex fails, and the
// project and stubs these use.

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// movedCodexReviewArgs is a codex that writes its arguments to args, each in brackets, and reviews.
const movedCodexReviewArgs = `#!/bin/sh
printf '[%s]' "$@" > "$(dirname "$0")/../args"
echo "` + movedCodexReview + `"
`

// movedCodexReviewGone waits up to 5 s for the process group led by pid to hold no process.
func movedCodexReviewGone(pid int) bool {
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if errors.Is(syscall.Kill(-pid, 0), syscall.ESRCH) {
			return true
		}
	}
	return false
}

// TestMovedCodexReviewInterrupted: a TERM to codex-review while codex, which traps TERM, still reviews
// ends codex and its child after the grace, exits 143 and logs the run as interrupted. If the entry ended
// without stopping codex, it would review on with nobody to read it.
func TestMovedCodexReviewInterrupted(t *testing.T) {
	t.Parallel()
	fx := movedCodexProject(t, movedCodexStubs(t), "", "trap 'echo TERM ignored' TERM\necho up > ../ready\nwhile :; do sleep 120 & wait $!; done\n")
	r := fx.start(t, nil, "codex-review", "main")
	pid := r.cmd.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
	for fx.read("ready") == "" && time.Since(r.began) < movedCodexEarly {
		time.Sleep(50 * time.Millisecond)
	}
	if fx.read("ready") == "" {
		t.Fatal("codex never started")
	}
	sent := time.Now()
	if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	r.wait()
	if took := time.Since(sent); r.code != 143 || took > 20*time.Second {
		t.Errorf("exit %d after %v, want 143 within 20 s\n%s", r.code, took, r.out)
	}
	if !movedCodexReviewGone(pid) {
		t.Error("codex or its child was left running")
	}
	if got, want := fx.events(t), []string{"codex-review|main|interrupted"}; !slices.Equal(got, want) {
		t.Errorf("events %q, want %q", got, want)
	}
}

// TestMovedCodexReviewSettings: codex = off in the project's config stops codex-review before codex, for a
// story and for none, whatever builder_codex says. builder_codex = off leaves a plan's review running, its
// line carrying the role of the agent that ran it. If the entry read the wrong setting, a project with a
// review bot would pay for both reviews, or its plans would lose codex.
func TestMovedCodexReviewSettings(t *testing.T) {
	t.Parallel()
	stubs := movedCodexStubs(t)
	const off = "codex skipped: off\n"
	for _, c := range []struct {
		name, config, out, event, calls string
		env                             []string
	}{
		{name: "codex off, a story", config: "codex = off", out: off, event: "ok ~~ slug=s1 codex=off"},
		{name: "codex off, no story", config: "codex = off\nbuilder_codex = on", env: []string{"SWARM_STORY="}, out: off, event: "ok ~~ codex=off"},
		{name: "builder_codex off, a plan's review", config: "builder_codex = off", env: []string{"SWARM_STORY=", "SWARM_AGENT=conduct-e1"},
			out: movedCodexReview + "\n", event: "ok ~~ role=conduct codex=reviewed findings=0", calls: "1\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fx := movedCodexProject(t, stubs, c.config, movedCodexSays(0, movedCodexReview))
			fx.write(t, "proj/.swarm/agents.tsv", "2026-10-30\tconduct\tconduct-e1\tclaude\topus\thigh\t-\n")
			r := fx.start(t, c.env, "codex-review", "main").wait()
			if r.code != 0 || r.out != c.out || fx.read("calls") != c.calls {
				t.Errorf("exit %d, printed %q, codex's calls %q; want 0, %q and %q", r.code, r.out, fx.read("calls"), c.out, c.calls)
			}
			if got, want := fx.events(t), []string{"codex-review|main|" + c.event}; !slices.Equal(got, want) {
				t.Errorf("events %q, want %q", got, want)
			}
		})
	}
}

// TestMovedCodexReviewUnreadDeclines: with a findings log it cannot read, codex still reviews, on the prompt
// it gets with no PR named, and the output says what could not be read. If the read's failure stopped the
// review, or went unsaid, this goes red.
func TestMovedCodexReviewUnreadDeclines(t *testing.T) {
	t.Parallel()
	stubs := movedCodexStubs(t)
	writeExecutable(t, filepath.Join(stubs, "codex"), movedCodexReviewArgs)
	fx := movedCodexProject(t, stubs, "")
	fx.write(t, "proj/.swarm/findings.tsv/a-folder", "")
	plain := fx.start(t, nil, "codex-review", "main").wait()
	args := fx.read("args")
	fx.write(t, "args", "")
	r := fx.start(t, []string{"SWARM_PR=" + movedCodexPR}, "codex-review", "main").wait()
	if plain.code != 0 || r.code != 0 || !strings.Contains(args, "- it holds") || fx.read("args") != args {
		t.Errorf("exits %d and %d, codex ran with\n%s\nthen, with a PR named,\n%s\nwant 0 twice and the same prompt", plain.code, r.code, args, fx.read("args"))
	}
	if want := "swarm: cannot read " + fx.proj + "/.swarm/findings.tsv: "; !strings.Contains(r.out, want) || strings.Contains(plain.out, want) {
		t.Errorf("with a PR named it printed %q, and with none %q; want %q in the first alone", r.out, plain.out, want)
	}
}

// TestMovedCodexReviewBadSettings: a value builder_codex or codex_web does not take is refused with its
// file, line and key before codex starts. If a setting's check let it through, it would read as neither
// value, and a builder or a pane codex would run as if it were never set.
func TestMovedCodexReviewBadSettings(t *testing.T) {
	t.Parallel()
	stubs := movedCodexStubs(t)
	for key, values := range map[string]string{"builder_codex": "off or on", "codex_web": "live or off"} {
		fx := movedCodexProject(t, stubs, key+" = maybe", movedCodexSays(0, movedCodexReview))
		r := fx.start(t, nil, "codex-review", "main").wait()
		want := fx.proj + "/.claude/swarm/config:1: " + key + " must be " + values + ", not 'maybe'"
		if r.code == 0 || !strings.Contains(r.out, want) || fx.read("calls") != "" {
			t.Errorf("exit %d, printed %q, codex's calls %q; want a failure, %q and no call", r.code, r.out, fx.read("calls"), want)
		}
	}
}
