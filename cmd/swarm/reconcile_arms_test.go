package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// reconcileArmsStub is a bin/swarm.sh that records its arguments in brackets, says a line on stdout and
// two on stderr, and exits 3.
const reconcileArmsStub = `#!/usr/bin/env bash
printf '[%s]' "$@" > "$(dirname "$0")/record"
echo "said"
echo "an earlier line" >&2
echo "the last line" >&2
exit 3
`

// If the bridge func runs another arm, drops, reorders or joins an argument, changes the arm's exit code
// or loses what it prints, this goes red. The pull has no arm: pull_board_test.go tests it.
func TestReconcileArmsRunTheirArm(t *testing.T) {
	const argv, whole = "[_close-idle-start][review-a][w:1][4321]", "an earlier line\nthe last line\n"
	home := bridgeStub(t, reconcileArmsStub)
	var out, errs bytes.Buffer
	c := bridgeCall(home, &out)
	c.stderr = &errs
	if code := reconcileArmsCloseIdleStart(c, "review-a", "w:1", 4321); code != 3 || out.String() != "said\n" || errs.String() != whole {
		t.Errorf("code %d, stdout %q, stderr %q; want 3, %q, %q", code, out.String(), errs.String(), "said\n", whole)
	}
	got, err := os.ReadFile(filepath.Join(home, "bin", "record"))
	if err != nil || string(got) != argv {
		t.Errorf("the stub was given %s (%v), want %s", got, err, argv)
	}
}

const (
	reconcileArmsPR = "https://github.com/o/r/pull/"
	// reconcileArmsGh lists a PR stacked on PR 1 for each child.
	reconcileArmsGh = `  "pr list") echo '[{"url":"` + reconcileArmsPR + `2","headRefOid":"aaa","body":"Merge after ` + reconcileArmsPR + `1"}]' ;;`
	// reconcileArmsHerdr lists the builders of c and d as the file status says, and takes a prompt. The
	// call the file hold names (its first two words) says it came (held), then waits for the file go.
	// The first list is the read of c's builder, before its tell, so a hold is on a list past it.
	reconcileArmsHerdr = `#!/bin/sh
F="${0%/bin/herdr}"
echo "$1 $2" >> "$F/calls"
if [ "$1 $2" = "$(cat "$F/hold")" ] && [ "$(wc -l < "$F/calls")" -gt 1 ]; then
  : > "$F/held"; while [ ! -e "$F/go" ]; do sleep 0.05; done
fi
s="$(cat "$F/status")"
case "$1 $2" in
  "agent list") printf '{"result":{"agents":[{"name":"c","agent_status":"%s","pane_id":"w:1"},{"name":"d","agent_status":"%s","pane_id":"w:2"}]}}' "$s" "$s" ;;
  "agent get") printf '{"result":{"agent":{"agent_status":"%s"}}}' "$s" ;;
  "agent read") echo "Working on the story." ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
`
	reconcileArmsGit = `#!/bin/sh
case "$3" in
  remote) echo https://github.com/o/r ;;
  ls-remote) printf 'abc\trefs/heads/main\n' ;;
esac
`
)

// reconcileArmsRestacked runs the board's Restack for s, whose PR 1 merged, over stories c and d, each
// stacked on it with its builder open, as herdr lists it with status. A signal comes while the herdr call
// hold names is in flight, none with "". It gives the fixture, and whether the signal ended the run.
func reconcileArmsRestacked(t *testing.T, status, hold string) (f *reconcileTestFx, stopped bool) {
	t.Helper()
	f = reconcileTestSetup(t, reconcileArmsGh)
	root := f.c.frame.home
	writeExecutable(t, root+"/bin/herdr", reconcileArmsHerdr)
	writeExecutable(t, root+"/bin/git", reconcileArmsGit)
	writeExecutable(t, root+"/bin/swarm.sh", reconcileArmsStub)
	tellWrite(t, root+"/status", status)
	tellWrite(t, root+"/hold", hold)
	tellWrite(t, f.proj+"/.git/HEAD", "ref: refs/heads/main\n")
	for slug, pane := range map[string]string{"c": "w:1", "d": "w:2"} {
		tellWrite(t, f.proj+"/docs/stories/"+slug+".md", "---\nstatus: blocked\nkind: code\ndepends_on: [s]\n---\n# "+slug+"\n")
		tellWrite(t, f.proj+"/.swarm/state/"+slug, pane+" "+slug+"\n")
		tellWrite(t, f.proj+"/.swarm/stack/"+slug, "")
	}
	f.c.frame.env["HERDR_ENV"] = "1"
	f.c.frame.env[frameEnvPromptTimeoutMs], f.c.frame.env[frameEnvSettleReads] = "5000", "1"
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	r := &reconcileRun{call: f.c, closes: f.c, ctx: ctx, readWait: time.Minute}
	board, err := r.board()
	tellMust(t, err)
	if hold != "" {
		go func() {
			for range 600 {
				if _, err := os.Stat(root + "/held"); err == nil {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
			stop()
			_ = os.WriteFile(root+"/go", nil, 0o644)
		}()
	}
	defer func() {
		p := recover()
		if p != nil && p != any(errReconcileStopped) {
			panic(p)
		}
		stopped = p != nil
	}()
	if code := board.Restack("s", []string{reconcileArmsPR + "1"}); code != 0 {
		t.Errorf("the restack gave %d, want 0", code)
	}
	return f, false
}

// reconcileArmsRead is a file's text under the project, "" for none.
func reconcileArmsRead(f *reconcileTestFx, path string) string {
	b, _ := os.ReadFile(f.proj + "/" + path)
	return string(b)
}

// If a refused tell becomes reconcile's own outcome, on stderr or in the die file, or stops the tell of
// the next child, or the guard's record is left without the parent's branch, or bash is started, this
// goes red.
func TestReconcileArmsRestackRefusedTell(t *testing.T) {
	f, stopped := reconcileArmsRestacked(t, "exited", "")
	var want string
	for _, slug := range []string{"c", "d"} {
		want += "restack: " + slug + " " + reconcileArmsPR + "2 (parent s merged) has a builder, but it was not told (swarm: "
		if got := reconcileArmsRead(f, ".swarm/restack/"+slug); !strings.Contains(got, " aaa lead ") {
			t.Errorf("%s's record is %q, want a lead line", slug, got)
		}
		if got := reconcileArmsRead(f, ".swarm/stack/"+slug); got != "story/s\n" {
			t.Errorf("%s's .swarm/stack record is %q, want story/s", slug, got)
		}
	}
	var got string
	for _, l := range strings.SplitAfter(f.out.String(), "\n") {
		if head, _, ok := strings.Cut(l, "(swarm: "); ok {
			got += head + "(swarm: "
		} else {
			got += l
		}
	}
	if got != want || f.err.Len() != 0 || stopped {
		t.Errorf("stdout %q, stderr %q, stopped %v; want a line each for c and d, none and false", f.out.String(), f.err.String(), stopped)
	}
	if b, err := os.ReadFile(f.dieFile); err == nil {
		t.Errorf("the die file holds %q, want none", b)
	}
	if b, err := os.ReadFile(filepath.Join(f.c.frame.home, "bin", "record")); err == nil {
		t.Errorf("the restack ran swarm.sh %s", b)
	}
}

// If a tell the signal came during is recorded though it failed, no later reconcile tells the child. If
// one that went is not recorded, the next reconcile tells it again. Either way this goes red, as it does
// when the run goes on to d after the signal.
func TestReconcileArmsRestackSignal(t *testing.T) {
	for _, tc := range []struct{ name, status, hold, record string }{
		{"the tell failed", "exited", "agent list", ""},
		{"the tell went", "idle", "agent prompt", " aaa told "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, stopped := reconcileArmsRestacked(t, tc.status, tc.hold)
			got := reconcileArmsRead(f, ".swarm/restack/c")
			if !stopped || !strings.Contains(got, tc.record) || tc.record == "" && got != "" {
				t.Errorf("stopped %v, c's record %q; want true and one that holds %q; stdout %q, stderr %q", stopped, got, tc.record, f.out.String(), f.err.String())
			}
			if d := reconcileArmsRead(f, ".swarm/restack/d"); d != "" {
				t.Errorf("d was handled after the signal: %q", d)
			}
		})
	}
}
