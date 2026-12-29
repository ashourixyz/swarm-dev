package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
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

// If a refused tell becomes reconcile's own outcome, on stderr or as its die line, or stops the tell of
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
	if f.c.kept.die != "" {
		t.Errorf("the run kept the die line %q, want none", f.c.kept.die)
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

// reconcileArmsWaiter is the waiter's swarm.sh: it writes its arguments, stdin, folder, project and pid,
// a line on stderr, then waits for a go file beside it, writes its parent's pid, and sends itself HUP, INT
// and QUIT, with a line after each it lives through.
const reconcileArmsWaiter = `#!/usr/bin/env bash
d="$(dirname "$0")"
printf '[%s]' "$@"; echo
printf 'stdin [%s] cwd [%s] project [%s]\n' "$(cat)" "$(pwd -P)" "${SWARM_PROJECT-unset}"
echo "on stderr" >&2
echo "pid $$"
until [[ -e "$d/go" ]]; do sleep 0.05; done
echo "parent $(ps -o ppid= -p $$ | tr -d ' ')"
for s in HUP INT QUIT; do kill -$s $$; echo "lived $s"; done
`

// reconcileArmsWaiterWait bounds each wait for the detached stub's lines, on a machine other builds load.
const reconcileArmsWaiterWait = 20 * time.Second

// reconcileArmsWaiterLog is file's text once it holds mark, or as it is when the wait has passed.
func reconcileArmsWaiterLog(file, mark string) string {
	var got []byte
	for until := time.Now().Add(reconcileArmsWaiterWait); time.Now().Before(until); time.Sleep(20 * time.Millisecond) {
		if got, _ = os.ReadFile(file); strings.Contains(string(got), mark) {
			break
		}
	}
	return string(got)
}

// reconcileArmsCloseCall is a call in project proj whose frame has the close fields, over the swarm.sh
// script, and its stdout and stderr.
func reconcileArmsCloseCall(t *testing.T, proj, script string) (c *call, out, errs *bytes.Buffer) {
	t.Helper()
	out, errs = &bytes.Buffer{}, &bytes.Buffer{}
	c = bridgeCall(bridgeStub(t, script), out)
	c.stdin, c.stderr, c.store = strings.NewReader("the caller's stdin"), errs, store.Files{}
	c.frame.project = proj
	c.frame.env = map[string]string{frameEnvClosingDir: filepath.Join(proj, ".swarm", "closing"), frameEnvCloseIdleSeconds: "1200"}
	return c, out, errs
}

// If the waiter starts in this command's folder or not in the project's, reads this command's stdin, is
// given another pid, name or pane, writes anywhere but <name>.log, or leaves that log's old text; if
// <name>.pid holds a pid that is not its own; if it is this process's child or in its session, or HUP, INT
// or QUIT ends it, so what ends this command ends it too; or if its start runs python3, this goes red.
func TestReconcileArmsCloseIdleStartDetaches(t *testing.T) {
	proj, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	closing := filepath.Join(proj, ".swarm", "closing")
	if err := os.MkdirAll(closing, 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(closing, "review-a.log")
	if err := os.WriteFile(log, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	writeExecutable(t, filepath.Join(bin, "python3"), "#!/bin/sh\n: > '"+bin+"/python3-ran'\nexit 1\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	c, out, errs := reconcileArmsCloseCall(t, proj, reconcileArmsWaiter)

	code := reconcileArmsCloseIdleStart(c, "review-a", "w:1", 4321)
	const said = "review-a closes once this command has exited and its turn has ended; if that has not happened 1200s after this command exits, " +
		"it is left open, with a close-when-idle line in .swarm/events.tsv\n"
	if code != 0 || out.String() != said || errs.String() != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0, %q and nothing", code, out, errs, said)
	}
	kept, err := os.ReadFile(filepath.Join(closing, "review-a.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSuffix(string(kept), "\n"))
	if err != nil || pid <= 1 {
		t.Fatalf("the pid file holds %q; want the waiter's pid", kept)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

	want := fmt.Sprintf("[_close-when-idle][review-a][w:1][4321]\nstdin [] cwd [%s] project [%s]\non stderr\npid %d\n", proj, proj, pid)
	if got := reconcileArmsWaiterLog(log, "pid "); got != want {
		t.Errorf("the waiter's log holds %q; want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(bin, "python3-ran")); err == nil {
		t.Error("the start ran python3")
	}
	mine, err := bridgeSid(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if sid, err := bridgeSid(pid); err != nil || sid == mine {
		t.Errorf("the waiter's session is %d (%v); want one other than this process's, %d", sid, err, mine)
	}
	if err := os.WriteFile(filepath.Join(c.frame.home, "bin", "go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	rest := strings.TrimPrefix(reconcileArmsWaiterLog(log, "lived QUIT"), want)
	parent, lived, _ := strings.Cut(strings.TrimPrefix(rest, "parent "), "\n")
	if parent == strconv.Itoa(os.Getpid()) || lived != "lived HUP\nlived INT\nlived QUIT\n" {
		t.Errorf("the waiter then wrote %q; want a parent other than this process, %d, and to live through HUP, INT and QUIT", rest, os.Getpid())
	}
}

// A log that cannot be opened is said, and the start goes on, as bash's did: the line stands and the pid
// file holds the pid of a run that has ended.
func TestReconcileArmsCloseIdleStartLogUnopened(t *testing.T) {
	proj := t.TempDir()
	log := filepath.Join(proj, ".swarm", "closing", "conduct-e.log")
	if err := os.MkdirAll(log, 0o755); err != nil {
		t.Fatal(err)
	}
	c, out, errs := reconcileArmsCloseCall(t, proj, "#!/bin/sh\n: > \"$(dirname \"$0\")/ran\"\n")
	code := reconcileArmsCloseIdleStart(c, "conduct-e", "w:c", 4321)
	if code != 0 || !strings.HasPrefix(out.String(), "conduct-e closes once this command has exited, its turn has ended and the lead has collected it ") ||
		!strings.Contains(errs.String(), log) {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0, conduct-e's line and why %s could not be opened", code, out, errs, log)
	}
	kept, err := os.ReadFile(filepath.Join(proj, ".swarm", "closing", "conduct-e.pid"))
	if pid, bad := strconv.Atoi(strings.TrimSpace(string(kept))); err != nil || bad != nil || pid <= 1 {
		t.Errorf("the pid file holds %q (%v); want a pid", kept, err)
	}
	if _, err := os.Stat(filepath.Join(c.frame.home, "bin", "ran")); err == nil {
		t.Error("swarm.sh ran with no log; want nothing run")
	}
}

// If a call whose context has ended starts a waiter, one whose frame lacks a close field starts one on an
// empty path or line, or one with no plugin root says a waiter closes the pane, this goes red.
func TestReconcileArmsCloseIdleStartNothing(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name string
		set  func(c *call)
		code int
		errs string
	}{
		{"ended", func(c *call) { c.ctx = ended }, bridgeCutExit, ""},
		{"no closing dir", func(c *call) { delete(c.frame.env, frameEnvClosingDir) }, exitUsage, frameEnvClosingDir + " is unset"},
		{"no idle seconds", func(c *call) { delete(c.frame.env, frameEnvCloseIdleSeconds) }, exitUsage, frameEnvCloseIdleSeconds + " is unset"},
		{"no home", func(c *call) { c.frame.home = "" }, 1, envHome},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			c, out, errs := reconcileArmsCloseCall(t, proj, "#!/bin/sh\n")
			tc.set(c)
			code := reconcileArmsCloseIdleStart(c, "review-a", "w:1", 4321)
			if code != tc.code || out.String() != "" || !strings.Contains(errs.String(), tc.errs) || (tc.errs == "") != (errs.String() == "") {
				t.Errorf("exit %d, stdout %q, stderr %q; want %d, nothing and %q", code, out, errs, tc.code, tc.errs)
			}
			if _, err := os.Stat(filepath.Join(proj, ".swarm", "closing", "review-a.pid")); err == nil {
				t.Error("a pid file is there; want no waiter started")
			}
		})
	}
}

// reconcileArmsPushed commits files, by slug the depends_on of a ready story, to origin's main from a clone of
// its own beside proj, as a merged board PR does, and has reconcile's pull bring them in. It gives the pull's
// stdout.
func reconcileArmsPushed(t *testing.T, proj string, env []string, files map[string]string) string {
	t.Helper()
	other := filepath.Join(filepath.Dir(proj), "other")
	if _, err := os.Stat(other); err != nil {
		refsGit(t, filepath.Dir(proj), "clone", "-q", "origin.git", "other")
	}
	for slug, deps := range files {
		pullBoardWrite(t, filepath.Join(other, "docs", "stories", slug+".md"), "---\nstatus: ready\ndepends_on: ["+deps+"]\n---\n# "+slug+"\n")
	}
	refsGit(t, other, "add", "-A")
	refsGit(t, other, "commit", "-q", "-m", "board")
	refsGit(t, other, "push", "-q", "origin", "main")
	c, stdout, stderr := pullBoardCall(env)
	if code, why := reconcileArmsPull(c); code != 0 || stderr.String() != "" {
		t.Fatalf("the pull: exit %d, why %q, stderr %q; want 0 and nothing", code, why, stderr.String())
	}
	return stdout.String()
}

// If a parent the base's depends_on gains once x has started is still refused after reconcile's pull, or the
// pull lets through a story depends_on does not name, one only an uncommitted edit names, one the start left
// out for a conflict or one that is done, or gives a record to a build from before the guard, or says nothing
// or says it again, this goes red.
func TestReconcileArmsPullRecordsALateParent(t *testing.T) {
	proj, env := pullBoardSetup(t)
	events := filepath.Join(proj, ".swarm", "events.tsv")
	env = append(env, frameEnvEventsLog+"="+events)
	pullBoardWrite(t, events, "2026-12-29T00:00:00Z\tstacked\tx\t-\tok (on a; left l: conflicts with a in f.go)\n"+
		"2026-12-29T00:00:01Z\tstory\tx\t-\tok\n")
	record := filepath.Join(proj, ".swarm", "stack", "x")
	pullBoardWrite(t, record, "story/a\n")
	allowed := func(when string, want map[string]bool) {
		t.Helper()
		for p, ok := range want {
			refusal, err := stackAllowRefusal(&call{store: store.Files{}}, proj, "story/x", []string{"merge", "origin/story/" + p})
			if err != nil || (refusal == "") != ok {
				t.Errorf("%s, x's merge of story/%s: refusal %q, %v; want allowed %v", when, p, refusal, err, ok)
			}
		}
	}

	reconcileArmsPushed(t, proj, env, map[string]string{"x": "a, l", "old": "", "a": "", "l": "", "p": "", "q": "", "d": ""})
	allowed("before the edit", map[string]bool{"a": true, "l": false, "p": false, "q": false, "d": false})

	pullBoardWrite(t, filepath.Join(proj, ".swarm", "board-state", "stories", "d"), "status: done\n")
	said := reconcileArmsPushed(t, proj, env, map[string]string{"x": "a, l, p, d", "old": "p"})
	allowed("after the edit", map[string]bool{"a": true, "l": false, "p": true, "q": false, "d": false})
	if strings.Count(said, "story/p") != 1 || !strings.Contains(said, ".swarm/stack/x") || strings.Contains(said, "story/a") {
		t.Errorf("the pull said %q; want one line that names story/p and x's record", said)
	}
	if got := pullBoardRead(t, filepath.Join(proj, ".swarm", "stack", "old")); got != "gone" {
		t.Errorf("a build from before the guard has the record %q; want none", got)
	}

	pullBoardWrite(t, filepath.Join(proj, "docs", "stories", "x.md"), "---\nstatus: ready\ndepends_on: [a, l, p, d, q]\n---\n# x\n")
	if said := reconcileArmsPushed(t, proj, env, map[string]string{"z": ""}); said != "" {
		t.Errorf("a pull with no late parent said %q; want nothing", said)
	}
	allowed("with an uncommitted edit that names q", map[string]bool{"p": true, "q": false})
	if got := pullBoardRead(t, record); got != "story/a\nstory/p\n" {
		t.Errorf("x's record is %q; want story/a then story/p", got)
	}
}

// If a record that cannot be read fails the pull, which has gone in, or is not said, this goes red.
func TestReconcileArmsPullSaysALateParentItCouldNotRead(t *testing.T) {
	proj, env := pullBoardSetup(t)
	if err := os.MkdirAll(filepath.Join(proj, ".swarm", "stack", "e"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, _, stderr := pullBoardCall(env)
	if code, why := reconcileArmsPull(c); code != 0 || why != "" || !strings.HasPrefix(stderr.String(), "late parent: could not read e (") {
		t.Errorf("exit %d, why %q, stderr %q; want 0, none and a line that names e", code, why, stderr.String())
	}
}
