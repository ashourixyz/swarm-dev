package main

// The deadlines, poll loops and session reads of the wait commands. Each case runs a command's real
// entry in a process of its own, as bin/swarm.sh execs it, in a project of its own over stub programs.
// A stub changes what the command reads on its nth call, so no case naps to let something happen.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// movedWaitStub is every stub program: it logs its call to calls, then sources the script on/ names for
// it, "<program> <$1> <$2>", "<program> <$1>" or "<program>", with n the count of its calls so far, and
// fails with none. A script reads and writes the fixture's files under $R, and what it runs is the
// machine's own, never a stub.
const movedWaitStub = `#!/bin/sh
R="${0%/bin/*}"; p="${0##*/}"; PATH="${PATH%%"$R/bin:"*}${PATH#*"$R/bin:"}"
echo "$p $*" >> "$R/calls"
n=$(grep -c "^$p $1 $2" "$R/calls")
for f in "$R/on/$p $1 $2" "$R/on/$p $1" "$R/on/$p"; do
  if [ -f "$f" ]; then . "$f"; exit; fi
done
exit 1
`

// The scripts' common lines. movedWaitTimesOut is a herdr agent wait that runs its --timeout out.
const (
	movedWaitDone     = `echo '{"result":{"agent":{"agent_status":"done"}}}'` + "\n"
	movedWaitWorking  = `echo '{"result":{"agent":{"agent_status":"working"}}}'` + "\n"
	movedWaitTimesOut = `ms="${*##*--timeout }"; ms="${ms%% *}"
sleep "$(printf '%d.%03d' $((ms / 1000)) $((ms % 1000)))"; echo '{"error":{"code":"timeout"}}' >&2; exit 1` + "\n"
	movedWaitTurnEnd = `{"type":"assistant","message":{"content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}}` + "\n"
)

// movedWaitAtOnce is under a minute's slice or poll, so a wait that ends within it slept none out.
const movedWaitAtOnce = 45 * time.Second

// movedWaitLate is how long past its deadline a loaded machine may end a wait; a hung stub sleeps longer.
const movedWaitLate = 15 * time.Second

// movedWaitFx is one case's fixture: root holds the stubs (bin), their scripts (on) and what they read,
// and proj is the project.
type movedWaitFx struct{ root, proj string }

// movedWaitStubFile writes the stub once for a test and its cases, which link to it: macOS checks each
// new script on its first run, for seconds on a busy machine.
func movedWaitStubFile(t *testing.T) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "stub")
	writeExecutable(t, f, movedWaitStub)
	return f
}

// movedWaitSetup is a fixture with files written, each path under root; a file "-" is removed.
func movedWaitSetup(t *testing.T, stub string, files ...map[string]string) movedWaitFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	f := movedWaitFx{root: root, proj: root + "/proj"}
	for _, d := range []string{"bin", "tmp", "home", "proj/.claude/swarm", "proj/docs/stories", "proj/.swarm/state"} {
		tellMust(t, os.MkdirAll(filepath.Join(root, d), 0o755))
	}
	for _, p := range []string{"herdr", "claude", "gh"} {
		tellMust(t, os.Symlink(stub, filepath.Join(root, "bin", p)))
	}
	f.write(t, map[string]string{
		"proj/.claude/swarm/config": "",
		"on/claude --version ":      "echo '2.1.296 (Claude Code)'",
		"on/claude agents --json":   `cat "$R/claude.json"`,
		"on/herdr agent list":       `cat "$R/agents.json"`,
		"on/herdr agent read":       `cat "$R/screen" 2>/dev/null`,
		"on/herdr agent wait":       movedWaitDone,
		"on/herdr agent prompt":     movedWaitWorking,
		"agents.json":               movedWaitAgents(),
	})
	for _, m := range files {
		f.write(t, m)
	}
	return f
}

func (f movedWaitFx) write(t *testing.T, files map[string]string) {
	t.Helper()
	for p, body := range files {
		if body == "-" {
			tellMust(t, os.RemoveAll(filepath.Join(f.root, p)))
			continue
		}
		tellWrite(t, filepath.Join(f.root, p), body)
	}
}

// read is the file at p under root, "" with none.
func (f movedWaitFx) read(p string) string {
	b, _ := os.ReadFile(filepath.Join(f.root, p))
	return string(b)
}

// calls is how many of the stubs' calls start with prefix.
func (f movedWaitFx) calls(prefix string) int {
	return strings.Count("\n"+f.read("calls"), "\n"+prefix)
}

// start runs the command with args to its end. It gives its exit code, stdout and stderr, and rest,
// which drops s1's queued tells and waits for what the command left running, so nothing writes in the
// fixture once the case is over. A run still going after movedWaitAtOnce waited when it should not have.
func (f movedWaitFx) start(t *testing.T, env []string, args ...string) (code int, out, errs string, rest func()) {
	t.Helper()
	held, hold, err := os.Pipe()
	tellMust(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), movedWaitAtOnce)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.ExtraFiles = f.proj, &stdout, &stderr, []*os.File{hold}
	cmd.Env = append(watchTestEnv(watchTestFx{root: f.root}), envHome+"="+tellRepo(t), envDispatched+"=1", "HERDR_ENV=1",
		"HOME="+f.root+"/home", "TMPDIR="+f.root+"/tmp", "CLAUDE_PROJECTS_DIR="+f.root+"/projects", "GIT_CONFIG_GLOBAL=/dev/null",
		"SWARM_SLEEP_SCALE=0.01", "SWARM_STALL_POLL_MS=50", "SWARM_CONDUCTOR_POLL=1", mainWorkflowCacheVar+"=", tellWakeVar+"=1")
	cmd.Env = append(cmd.Env, env...)
	err = cmd.Run()
	_ = hold.Close()
	if exit := (*exec.ExitError)(nil); err != nil && !errors.As(err, &exit) {
		t.Fatalf("running %q: %v", args, err)
	}
	if ctx.Err() != nil {
		t.Errorf("%q still ran after %s", args, movedWaitAtOnce)
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String(), func() {
		for _, kind := range []string{"findings", "nudge", "resume"} {
			_ = os.Remove(f.proj + "/.swarm/tells/s1." + kind)
		}
		tellMust(t, held.SetReadDeadline(time.Now().Add(tellLaterBound)))
		if _, err := io.Copy(io.Discard, held); err != nil {
			t.Errorf("a process %q started still runs: %v", args, err)
		}
		_ = held.Close()
	}
}

// run is start, waited out.
func (f movedWaitFx) run(t *testing.T, env []string, args ...string) (code int, out, errs string) {
	t.Helper()
	code, out, errs, rest := f.start(t, env, args...)
	rest()
	return code, out, errs
}

// movedWaitAgents is herdr's agent list, each agent "<name> <status> <pane>".
func movedWaitAgents(agents ...string) string {
	list := []string{}
	for _, a := range agents {
		v := strings.Split(a, " ")
		list = append(list, fmt.Sprintf(`{"name":%q,"agent_status":%q,"pane_id":%q}`, v[0], v[1], v[2]))
	}
	return `{"result":{"agents":[` + strings.Join(list, ",") + `]}}`
}

// movedWaitSessions is claude agents --json, each session "<id>=<status>[:<what it waits for>]".
func movedWaitSessions(sessions ...string) string {
	list := []string{}
	for _, s := range sessions {
		id, st, _ := strings.Cut(s, "=")
		st, why, _ := strings.Cut(st, ":")
		if why != "" {
			why = `,"waitingFor":"` + why + `"`
		}
		list = append(list, `{"sessionId":"`+id+`","status":"`+st+`"`+why+`}`)
	}
	return "[" + strings.Join(list, ",") + "]"
}

// movedWaitSay is a script's line that makes claude list sessions from now on.
func movedWaitSay(sessions ...string) string {
	return `echo '` + movedWaitSessions(sessions...) + `' > "$R/claude.json"` + "\n"
}

// movedWaitCase is one run over a fixture: what it reads (files), and how it ends. want is its stdout
// and exit code, "<stdout>|<code>"; says is what stderr holds. calls counts the stubs' calls that start
// with each key, and events the lines of events.tsv that hold it. least is how long it must have held, and
// began how long before the run its wait started, read as each case runs.
type movedWaitCase struct {
	name, want    string
	files         map[string]string
	env, args     []string
	says          []string
	calls, events map[string]int
	least, began  time.Duration
}

// movedWaitCases runs each case in a fixture of its own over base.
func movedWaitCases(t *testing.T, base map[string]string, cases []movedWaitCase) {
	stub := movedWaitStubFile(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitSetup(t, stub, base, tc.files)
			began := time.Now()
			if tc.began != 0 {
				tc.env = append(tc.env, fmt.Sprintf("SWARM_WAIT_STARTED=%d", began.Add(-tc.began).Unix()))
			}
			code, out, errs := f.run(t, tc.env, tc.args...)
			if took := time.Since(began); took < tc.least {
				t.Errorf("it ended after %s, want it held for %s", took, tc.least)
			}
			f.check(t, tc, code, out, errs)
		})
	}
}

func (f movedWaitFx) check(t *testing.T, tc movedWaitCase, code int, out, errs string) {
	t.Helper()
	if got := strings.TrimSuffix(out, "\n") + "|" + strconv.Itoa(code); got != tc.want {
		t.Errorf("%q ended %q, want %q; stderr %q", tc.args, got, tc.want, errs)
	}
	for _, s := range tc.says {
		if !strings.Contains(errs, s) {
			t.Errorf("stderr %q does not hold %q", errs, s)
		}
	}
	for prefix, want := range tc.calls {
		if got := f.calls(prefix); got != want {
			t.Errorf("%d calls start %q, want %d; the calls:\n%s", got, prefix, want, f.read("calls"))
		}
	}
	for part, want := range tc.events {
		if got := strings.Count(f.read("proj/.swarm/events.tsv"), part); got != want {
			t.Errorf("events.tsv holds %q %d times, want %d", part, got, want)
		}
	}
}

const movedWaitHead = "1111111111111111111111111111111111111111"

// movedWaitGh is wait-pr's gh. The nth head read answers the state in head.<n>, else MERGEABLE, and the
// nth check read checks.<n>, else checks; either fails with <head|checks>.<n>.err as its stderr, and
// hangs with <head|checks>.hang. It answers no GraphQL, so the counts are of the REST reads.
const movedWaitGh = `case "$*" in
  "api graphql"*) echo "stub: no GraphQL" >&2; exit 1 ;;
  "pr view"*) k=head ;;
  *check-runs*) k=checks ;;
  *"/status"*) cat "$R/status" 2>/dev/null || echo '{"total_count":0,"statuses":[]}'; exit 0 ;;
  *) exit 1 ;;
esac
echo x >> "$R/reads.$k"; n=$(($(wc -l < "$R/reads.$k")))
if [ -e "$R/$k.$n.err" ]; then cat "$R/$k.$n.err" >&2; exit 1; fi
if [ -e "$R/$k.hang" ]; then trap '' ALRM; sleep 60; fi
if [ $k = head ]; then
  cat "$R/notice" >&2 2>/dev/null
  echo "` + movedWaitHead + ` $(cat "$R/head.$n" 2>/dev/null || echo MERGEABLE) main $(cat "$R/state" 2>/dev/null || echo OPEN) - $(cat "$R/ref" 2>/dev/null || echo feature)"
else cat "$R/checks.$n" 2>/dev/null || cat "$R/checks"; fi
`

// wait-pr over a stub gh and a sleep that logs its pause and returns at once: each read's retries, the
// conflict, the grace, the deadline, a hang, the settings, and what counts as transient. Each wait that
// must stop reading would read green next, so one read too many exits 0. If the entry loses a setting,
// a bound, a read's stderr or its exit code on the way to internal/waitpr, a case goes red.
func TestMovedWaitPr(t *testing.T) {
	t.Parallel()
	run := func(status, conclusion string) string {
		return `{"total_count":1,"check_runs":[{"name":"test","status":"` + status + `","conclusion":` + conclusion + `}]}`
	}
	green, red, queued, none := run("completed", `"success"`), run("completed", `"failure"`), run("queued", "null"), `{"total_count":0,"check_runs":[]}`
	const rate = "gh: API rate limit exceeded for user ID 1. (HTTP 403)\n"
	const url, noRuns, pending = "https://github.com/o/r/pull/7", "no check runs on 1111111", "still pending: test (queued)"
	type files = map[string]string
	base := files{"on/gh": movedWaitGh, "checks": green, "on/sleep": `echo "$*" >> "$R/sleeps"`}
	cases := []struct {
		name          string
		files         files
		env           []string
		args          []string // before the URL
		url           string
		code          int
		says          []string
		heads, checks int // -1 for any
		sleeps        string
	}{
		{name: "the head read rate-limited twice", files: files{"head.1.err": rate, "head.2.err": rate}, says: []string{"head " + movedWaitHead}, heads: 3, checks: 1, sleeps: "0\n0\n"},
		{name: "the head read fails", files: files{"head.1.err": "GraphQL: Could not resolve to a PullRequest with the number of 7.\n"}, code: 2, says: []string{"Could not resolve"}, heads: 1},
		{name: "a conflict", files: files{"head.1": "CONFLICTING"}, code: 2, says: []string{"conflicts with main: merge origin/main in, then push"}, heads: 1},
		{name: "unknown, then mergeable", files: files{"head.1": "UNKNOWN", "checks.1": queued}, says: []string{"head " + movedWaitHead, "pending: test (queued); mergeable state UNKNOWN"}, heads: 2, checks: 2, sleeps: "0\n"},
		{name: "unknown with a red check", files: files{"head.1": "UNKNOWN", "checks": red}, code: 1, says: []string{"red: test (failure)"}, heads: 1, checks: 1},
		{name: "unknown on a merged PR", files: files{"head.1": "UNKNOWN", "state": "MERGED"}, heads: 1, checks: 1},
		{name: "no checks past the grace", files: files{"checks.1": none}, env: []string{"SWARM_WAIT_PR_GRACE=0"}, code: 2, says: []string{noRuns}, heads: 1, checks: 1},
		{name: "checks within the grace", files: files{"checks.1": none, "checks.2": queued}, env: []string{"SWARM_WAIT_PR_GRACE=60"}, heads: 1, checks: 3, sleeps: "0\n0\n"},
		// The retry outlasts the grace, so only a grace that starts at the first empty read leaves a second one.
		{name: "no checks after a retried head read", files: files{"head.1.err": rate, "checks.1": none, "on/sleep": `[ "$1" = 0 ] || echo held >> "$R/sleeps"; exec sleep "$@"`},
			env: []string{"SWARM_WAIT_PR_GRACE=1", "SWARM_WAIT_PR_RETRY=3"}, heads: 2, checks: 2, sleeps: "held\n"},
		{name: "no checks beside a pending status", files: files{"checks.1": none, "status": `{"total_count":1,"statuses":[{"context":"external-ci","state":"pending"}]}`},
			env: []string{"SWARM_WAIT_PR_GRACE=0"}, code: 2, says: []string{noRuns}, heads: 1, checks: 1},
		{name: "pending to --timeout", files: files{"checks.1": queued}, env: []string{"SWARM_MERGE_POLL=600"}, args: []string{"--timeout", "300"}, code: 2, says: []string{pending}, heads: 1, checks: 1, sleeps: "300\n"},
		{name: "pending to the default deadline", files: files{"checks.1": queued}, env: []string{"SWARM_MERGE_POLL=600", "SWARM_MERGE_CI_SECONDS=300"}, code: 2, says: []string{pending}, heads: 1, checks: 1, sleeps: "300\n"},
		{name: "--timeout 0", args: []string{"--timeout", "0"}, code: 2, says: []string{"swarm: wait-pr: timed out after "}},
		{name: "SWARM_MERGE_CI_SECONDS=0", env: []string{"SWARM_MERGE_CI_SECONDS=0"}, code: 2, says: []string{"swarm: wait-pr: timed out after "}},
		{name: "--timeout soon", args: []string{"--timeout", "soon"}, code: 2, says: []string{"usage: swarm.sh wait-pr"}},
		{name: "SWARM_WAIT_PR_GRACE=soon", env: []string{"SWARM_WAIT_PR_GRACE=soon"}, code: 2, says: []string{"SWARM_WAIT_PR_GRACE is 'soon', not whole seconds"}},
		{name: "SWARM_MERGE_POLL=20s", env: []string{"SWARM_MERGE_POLL=20s"}, code: 2, says: []string{"SWARM_MERGE_POLL is '20s', not whole seconds"}},
		{name: "SWARM_WAIT_PR_RETRY=1m", env: []string{"SWARM_WAIT_PR_RETRY=1m"}, code: 2, says: []string{"SWARM_WAIT_PR_RETRY is '1m', not whole seconds"}},
		{name: "SWARM_MERGE_CI_SECONDS=soon", env: []string{"SWARM_MERGE_CI_SECONDS=soon"}, code: 2, says: []string{"SWARM_MERGE_CI_SECONDS is 'soon', not whole seconds"}},
		{name: "--timeout 0900", files: files{"checks.1": queued}, args: []string{"--timeout", "0900"}, heads: 1, checks: 2, sleeps: "0\n"},
		{name: "SWARM_WAIT_PR_GRACE=0900", files: files{"checks.1": none}, env: []string{"SWARM_WAIT_PR_GRACE=0900"}, heads: 1, checks: 2, sleeps: "0\n"},
		{name: "a check read retried past --timeout", files: files{"checks.1.err": rate}, env: []string{"SWARM_WAIT_PR_RETRY=600"}, args: []string{"--timeout", "300"},
			code: 2, says: []string{"s, last error: ", "rate limit"}, heads: 1, checks: 1, sleeps: "300\n"},
		{name: "a head read retried past --timeout", files: files{"head.1.err": rate}, env: []string{"SWARM_WAIT_PR_RETRY=600"}, args: []string{"--timeout", "300"},
			code: 2, says: []string{"s, last error: ", "rate limit"}, heads: 1, sleeps: "300\n"},
		{name: "no such host", files: files{"checks.1.err": "dial tcp: lookup api.github.com: no such host\n"}, heads: 1, checks: 2, sleeps: "0\n"},
		{name: "network is unreachable", files: files{"checks.1.err": "dial tcp 1.2.3.4:443: connect: network is unreachable\n"}, heads: 1, checks: 2, sleeps: "0\n"},
		{name: "INTERNAL_ERROR", files: files{"checks.1.err": "stream error: stream ID 3; INTERNAL_ERROR\n"}, heads: 1, checks: 2, sleeps: "0\n"},
		{name: "HTTP 408", files: files{"checks.1.err": "gh: HTTP 408\n"}, heads: 1, checks: 2, sleeps: "0\n"},
		{name: "bad credentials on a repo named geofabrik", files: files{"checks.1.err": "gh: Bad credentials (HTTP 401)\n"}, url: "https://github.com/o/geofabrik/pull/7", code: 2, says: []string{"Bad credentials"}, heads: 1, checks: 1},
		{name: "a connection reset beside a URL", files: files{"checks.1.err": `Get "https://api.github.com/repos/o/r/commits/` + movedWaitHead + `/check-runs": read tcp 10.0.0.1:1->10.0.0.2:443: read: connection reset by peer` + "\n"},
			heads: 1, checks: 2, sleeps: "0\n"},
		{name: "gh's notice beside the head", files: files{"notice": "A new release of gh is available: 2.80.0 → 2.81.0\n"}, says: []string{"head " + movedWaitHead}, heads: 1, checks: 1},
		{name: "a check read that hangs", files: files{"checks.hang": ""}, args: []string{"--timeout", "8"}, code: 2, says: []string{"did not return"}, heads: 1, checks: -1},
		{name: "a head read that hangs", files: files{"head.hang": ""}, args: []string{"--timeout", "2"}, code: 2, says: []string{"did not return"}, heads: -1},
		{name: "a config line it cannot read", files: files{"proj/.claude/swarm/config": "bogus = 1\n"}, code: 2, says: []string{"bogus"}},
	}
	stub := movedWaitStubFile(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitSetup(t, stub, base, tc.files)
			if !strings.HasSuffix(tc.name, "hangs") { // the hang is a real sleep
				tellMust(t, os.Symlink(stub, f.root+"/bin/sleep"))
			}
			if tc.url == "" {
				tc.url = url
			}
			env := append([]string{"SWARM_MERGE_POLL=0", "SWARM_WAIT_PR_RETRY=0"}, tc.env...)
			began := time.Now()
			code, out, errs := f.run(t, env, append(append([]string{"wait-pr"}, tc.args...), tc.url)...)
			if strings.HasSuffix(tc.name, "hangs") {
				limit, _ := time.ParseDuration(tc.args[1] + "s")
				if took := time.Since(began); took < limit-time.Second || took > limit+movedWaitLate {
					t.Errorf("it returned after %s, want it at its deadline, %s", took, limit)
				}
			}
			if code != tc.code {
				t.Errorf("exit %d, want %d; output:\n%s%s", code, tc.code, out, errs)
			}
			for _, s := range tc.says {
				if !strings.Contains(out+errs, s) {
					t.Errorf("the output does not say %q:\n%s%s", s, out, errs)
				}
			}
			for k, want := range map[string]int{"head": tc.heads, "checks": tc.checks} {
				if got := strings.Count(f.read("reads."+k), "x"); want >= 0 && got != want {
					t.Errorf("%d %s reads, want %d", got, k, want)
				}
			}
			// A pause cut at the deadline is the 300 s less what the wait has taken.
			if got := regexp.MustCompile(`(?m)^2[5-9]\d$`).ReplaceAllString(f.read("sleeps"), "300"); got != tc.sleeps {
				t.Errorf("it paused %q, want %q", got, tc.sleeps)
			}
			if ev := f.read("proj/.swarm/events.tsv"); ev != "" {
				t.Errorf("a wait on no story's branch logged %q", ev)
			}
		})
	}
}

// The first green wait on a story PR logs first-green with the slug and the head, once a PR; a red one
// logs none. With events.tsv unwritable the wait prints and exits the same, and the next logs it. If the
// entry hands the loop no head branch, another project or another log, this goes red.
func TestMovedWaitPrFirstGreen(t *testing.T) {
	t.Parallel()
	const green, red = `{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success"}]}`,
		`{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"failure"}]}`
	f := movedWaitSetup(t, movedWaitStubFile(t), map[string]string{"on/gh": movedWaitGh, "ref": "story/s1"})
	log := f.proj + "/.swarm/events.tsv"
	wait := func(name, checks, pr string, code, lines int) string {
		t.Helper()
		f.write(t, map[string]string{"checks": checks})
		got, out, errs := f.run(t, []string{"SWARM_MERGE_POLL=0"}, "wait-pr", "https://github.com/o/r/pull/"+pr)
		data, _ := os.ReadFile(log)
		n := len(regexp.MustCompile(`(?m)^\S+\tfirst-green\ts1\t\S+\tok ~~ .*\bsha=`+movedWaitHead+`\b`).FindAll(data, -1))
		if got != code || n != lines {
			t.Errorf("%s: exit %d and %d first-green lines, want %d and %d; output %q, events.tsv %q", name, got, n, code, lines, out+errs, data)
		}
		return out + errs
	}
	wait("red", red, "7", 1, 0)
	first := wait("green", green, "7", 0, 1)
	wait("green again", green, "7", 0, 1)
	tellMust(t, os.Rename(log, log+".keep"))
	tellMust(t, os.Mkdir(log, 0o755))
	if got := wait("another PR's, events.tsv unwritable", green, "8", 0, 0); got != first {
		t.Errorf("with events.tsv unwritable the wait printed %q, want %q", got, first)
	}
	tellMust(t, os.Remove(log))
	tellMust(t, os.Rename(log+".keep", log))
	wait("another PR's", green, "8", 0, 2)
}

// movedWaitServer is herdr's socket: it acks and holds every subscription, says pane w:9 holds agent a
// (someone-else once renamed says so) with status, and gives its screen. on runs at each request with the
// method and how many of it have come, under the lock.
type movedWaitServer struct {
	mu      sync.Mutex
	n       map[string]int
	renamed bool
	status  string
	screen  string
	on      func(s *movedWaitServer, method string, n int)
}

func movedWaitServe(t *testing.T, on func(*movedWaitServer, string, int)) (*movedWaitServer, string) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "mwt") // a socket's path may have 104 bytes on macOS
	tellMust(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	l, err := net.Listen("unix", dir+"/s")
	tellMust(t, err)
	t.Cleanup(func() { _ = l.Close() })
	s := &movedWaitServer{n: map[string]int{}, status: "working", screen: "working\n", on: on}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.answer(c)
		}
	}()
	return s, dir + "/s"
}

func (s *movedWaitServer) answer(c net.Conn) {
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	line, err := r.ReadBytes('\n')
	var req struct {
		ID     any    `json:"id"`
		Method string `json:"method"`
	}
	if err != nil || json.Unmarshal(line, &req) != nil {
		return
	}
	s.mu.Lock()
	s.n[req.Method]++
	s.on(s, req.Method, s.n[req.Method])
	name, status, screen := "a", s.status, s.screen
	if s.renamed {
		name = "someone-else"
	}
	s.mu.Unlock()
	type m = map[string]any
	out := m{"id": req.ID}
	switch req.Method {
	case "events.subscribe":
		out["result"] = m{"type": "subscription_started"}
	case "agent.get":
		out["result"] = m{"agent": m{"pane_id": "w:9", "name": name, "agent_status": status}}
	case "agent.read":
		out["result"] = m{"type": "agent_read", "read": m{"pane_id": "w:9", "text": screen}}
	default:
		out["error"] = m{"code": "unknown_method"}
	}
	_ = json.NewEncoder(c).Encode(out)
	_, _ = r.ReadByte() // held open until the client hangs up
}

// movedWaitPrograms are the programs a wait could start from PATH, beside herdr, claude and gh.
const movedWaitPrograms = "bash sh python3 python sleep date git ps mktemp cat rm awk perl find cksum tr head tail sed cut grep mv " +
	"mkdir basename dirname wc sort uniq env touch ls stat jq printf timeout kill tee xargs"

// movedWaitPollFx is a busy builder a on a quiet screen, its session file naming this process, which
// runs. Each of movedWaitPrograms, and the swarm binary bin/swarm.sh execs, is a stub that logs its
// start, then runs the real one.
func movedWaitPollFx(t *testing.T) (movedWaitFx, []string) {
	t.Helper()
	stub := movedWaitStubFile(t)
	pid := strconv.Itoa(os.Getpid())
	f := movedWaitSetup(t, stub, movedWaitBuilder, map[string]string{
		"screen":                             "working\n",
		"claude/sessions/" + pid + ".json":   `{"pid":` + pid + `,"sessionId":"sess","status":"busy","kind":"interactive"}`,
		"projects/p/sess.jsonl":              `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"role":"assistant","content":"working"}}` + "\n",
		"proj/docs/stories/a.md":             "---\nstatus: ready\nkind: code\n---\n\n# a\n",
		"on/herdr agent wait":                movedWaitTimesOut,
		"proj/.swarm/tells/keep-this-folder": "",
	})
	real := map[string]string{"swarm": os.Args[0]}
	for _, p := range strings.Fields(movedWaitPrograms) {
		if path, err := exec.LookPath(p); err == nil {
			real[p] = path
		}
	}
	for p, path := range real {
		f.write(t, map[string]string{"on/" + p: `PATH="$R/bin:$PATH"; exec '` + path + `' "$@"`})
		tellMust(t, os.Symlink(stub, f.root+"/bin/"+p))
	}
	return f, []string{"SWARM_STALL_POLL_MS=100", "SWARMDEV_BIN=" + f.root + "/bin/swarm"}
}

// A wait --stall on herdr's event stream starts no program in a quiet slice, and never herdr agent wait:
// 20 slices on, the stubs have logged no further call. The builder then turns idle, which ends it. If
// wait hands its loop another socket than HERDR_SOCKET_PATH, or a slice starts a program again, this
// goes red.
func TestMovedWaitQuietSlicesStartNothing(t *testing.T) {
	t.Parallel()
	const from, slices = 3, 20
	f, env := movedWaitPollFx(t)
	early, late := -1, -1
	s, socket := movedWaitServe(t, func(_ *movedWaitServer, method string, n int) {
		if method != "events.subscribe" {
			return
		}
		switch n {
		case from:
			early = f.calls("")
		case from + slices:
			late = f.calls("")
			_ = os.WriteFile(f.root+"/claude.json", []byte(movedWaitSessions("sess=idle")), 0o644)
			for _, p := range movedWaitGlob(f.root + "/claude/sessions/*.json") {
				_ = os.Remove(p)
			}
		}
	})
	code, out, errs := f.run(t, append(env, "HERDR_SOCKET_PATH="+socket), "wait", "--stall", "a", "40000")
	s.mu.Lock()
	defer s.mu.Unlock()
	if code != 0 || out != "idle\n" {
		t.Errorf("the wait ended %q|%d, want idle|0; stderr %q", out, code, errs)
	}
	if early < 1 || early != late {
		t.Errorf("%d programs started by slice %d and %d by slice %d, want the same:\n%s", early, from, late, from+slices, f.read("calls"))
	}
	if n := f.calls("herdr agent wait"); n != 0 {
		t.Errorf("the wait ran herdr agent wait %d times beside its event stream", n)
	}
}

func movedWaitGlob(pattern string) []string { l, _ := filepath.Glob(pattern); return l }

// Once the loop hands back, pane_check's record of when the pane last changed takes the loop's clock:
// the first read's for a pane whose record held an older screen, this wait's for a screen that changed
// and came back, and the record's own when another reader wrote a newer one meanwhile. If wait drops the
// loop's Seen or Sum on the way to pane_check, a case goes red.
func TestMovedWaitPaneClock(t *testing.T) {
	t.Parallel()
	const newer = 4102444800 // in 2100
	for _, tc := range []struct {
		name, sum string // the record's checksum, "" for the screen's own
		read      func(f movedWaitFx, s *movedWaitServer, n int)
		want      func(at, began, first, handed int64) bool
	}{
		{"an older screen on record", "0 0", nil, func(at, _, first, handed int64) bool { return at >= first-1 && at < handed }},
		{"a screen that changed and came back", "", func(_ movedWaitFx, s *movedWaitServer, n int) {
			s.screen = "working\n"
			if n == 2 || n == 3 {
				s.screen = "other\n"
			}
		}, func(at, began, _, _ int64) bool { return at >= began }},
		{"a newer record another reader wrote", "", func(f movedWaitFx, _ *movedWaitServer, n int) {
			if n == 3 {
				_ = os.WriteFile(f.proj+"/.swarm/panes/a", fmt.Appendf(nil, "%s\t%d\t\n", movedWaitSum, newer), 0o644)
			}
		}, func(at, _, _, _ int64) bool { return at == newer }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, env := movedWaitPollFx(t)
			if tc.sum == "" {
				tc.sum = movedWaitSum
			}
			began := time.Now().Unix()
			f.write(t, map[string]string{
				"proj/.swarm/panes/a": fmt.Sprintf("%s\t%d\t\n", tc.sum, began-20*60),
				// Busy still on the read after the hand-back, whose pane_check writes the record; then idle.
				"on/claude agents --json": `cat "$R/claude.json"; [ ! -e "$R/renamed" ] || ` + strings.TrimSuffix(movedWaitSay("sess=idle"), "\n"),
			})
			var first, handed int64
			s, socket := movedWaitServe(t, func(s *movedWaitServer, method string, n int) {
				if method == "agent.read" {
					if first == 0 {
						first = time.Now().Unix()
					}
					if tc.read != nil {
						tc.read(f, s, n)
					}
				}
				// Handed back once two seconds have turned since the first read, so the two times differ.
				if handed == 0 && s.n["agent.read"] > 5 && time.Now().Unix() > first+1 {
					handed, s.renamed = time.Now().Unix(), true
					_ = os.WriteFile(f.root+"/renamed", nil, 0o644)
				}
			})
			code, out, errs := f.run(t, append(env, "HERDR_SOCKET_PATH="+socket), "wait", "--stall", "a", "40000")
			s.mu.Lock()
			defer s.mu.Unlock()
			if code != 0 || out != "idle\n" {
				t.Errorf("the wait ended %q|%d, want idle|0; stderr %q", out, code, errs)
			}
			fields := strings.Split(f.read("proj/.swarm/panes/a"), "\t")
			at, err := strconv.ParseInt(slices.Concat(fields, []string{"", ""})[1], 10, 64)
			if err != nil || !tc.want(at, began, first, handed) {
				t.Errorf("the record %q says the pane changed at %d; the wait began at %d, first read it at %d and handed back at %d", fields, at, began, first, handed)
			}
		})
	}
}

// movedWaitSum is cksum's line for the screen `working`.
const movedWaitSum = "1146923452 7"

// movedWaitBuilder is a's fixture: builder a, its session sess busy, in this project's pane w:9.
var movedWaitBuilder = map[string]string{
	"proj/.swarm/state/t":    "w:9 a\n",
	"proj/.swarm/agents.tsv": "2026-10-13\tcode\ta\tclaude\topus\thigh\tsess\n",
	"agents.json":            movedWaitAgents("a done w:9"),
	"claude.json":            movedWaitSessions("sess=busy"),
}

// A wait reads a Claude agent's state from its session and herdr only wakes it; an agent with no session
// is herdr's to answer for, and another project's of the same name is never addressed. If the entry
// takes herdr's word for a session's, sleeps a slice out after an early wake, or loses a state, a case
// goes red.
func TestMovedWaitSession(t *testing.T) {
	t.Parallel()
	type files = map[string]string
	const wait, list, slow = "on/herdr agent wait", "on/claude agents --json", "SWARM_STALL_POLL_MS=60000"
	idle, gone := movedWaitSay("sess=idle"), movedWaitSay()
	const lost = `echo '{"error":{"code":"agent_not_found"}}' >&2; exit 1`
	movedWaitCases(t, movedWaitBuilder, []movedWaitCase{
		{name: "herdr done, the session busy until the third slice", files: files{wait: "[ $n -lt 3 ] || " + idle + movedWaitDone},
			args: []string{"wait", "a", "40000"}, want: "idle|0", calls: map[string]int{"herdr agent wait": 3}},
		{name: "idle in the last slice's sleep-out", files: files{"on/herdr agent read": idle},
			env: []string{"SWARM_STALL_POLL_MS=4000"}, args: []string{"wait", "a", "4000"}, want: "idle|0"},
		{name: "idle after an early wake", files: files{wait: idle + movedWaitDone}, env: []string{slow}, args: []string{"wait", "a", "120000"}, want: "idle|0"},
		{name: "gone after an early wake", files: files{wait: gone + movedWaitDone}, env: []string{slow}, args: []string{"wait", "a", "120000"}, want: "gone|0"},
		{name: "listed with no pid or status", files: files{"claude.json": `[{"sessionId":"sess","cwd":"/w","kind":"interactive","startedAt":"2026-10-13T10:00:00Z"}]`},
			args: []string{"wait", "a", "2000"}, want: "gone|0"},
		{name: "gone, and herdr's wait fails", files: files{wait: gone + lost}, env: []string{slow}, args: []string{"wait", "a", "120000"}, want: "gone|0"},
		{name: "busy, and herdr's wait fails", files: files{wait: lost}, env: []string{slow}, args: []string{"wait", "a", "120000"}, want: "busy|1"},
		{name: "a listing that is no JSON", files: files{"claude.json": "not a listing"}, args: []string{"wait", "a", "300"}, want: "unknown|1"},
		{name: "a list call that fails", files: files{list: `[ $n -lt 5 ] || { ` + idle + `cat "$R/claude.json"; exit 0; }; exit 1`}, args: []string{"wait", "a", "40000"}, want: "idle|0",
			says: []string{"swarm: a: Claude Code gives no state for its session (unknown); waiting on\n"}},
		{name: "a list call that fails to the timeout", files: files{"claude.json": "-"}, args: []string{"wait", "a", "300"}, want: "unknown|1"},
		{name: "a reused name reads the newer line", files: files{"proj/.swarm/agents.tsv": movedWaitBuilder["proj/.swarm/agents.tsv"] + "2026-10-14\tcode\ta\tclaude\topus\thigh\tsess2\n",
			"claude.json": movedWaitSessions("sess=idle", "sess2=busy")}, args: []string{"wait", "a", "300"}, want: "busy|1"},
		{name: "a codex agent", files: files{"proj/.swarm/agents.tsv": "2026-10-15\tcode\ta\tcodex\tgpt\thigh\t-\n"}, args: []string{"wait", "a", "2000"}, want: "done|0"},
		{name: "another project's agent", files: files{"proj/.swarm/state/t": "w:1 b\n"}, args: []string{"wait", "a", "2000"}, want: "|1",
			says: []string{"no agent this project started"}, calls: map[string]int{"herdr agent wait": 0, "herdr agent prompt": 0}},
	})
}

// A file edited in the builder's worktree, or its session log, written within stall_minutes is a sign of
// life, as are findings that reached it, and wait --stall waits on; an older file, an old commit or wait's own
// resume line is none, and it exits 3, for a codex builder between two steps of herdr's wait. If wait --stall
// reads another worktree or log, counts the resume line, or never looks between the steps, a step goes red.
func TestMovedWaitStallSigns(t *testing.T) {
	t.Parallel()
	f := movedWaitSetup(t, movedWaitStubFile(t), movedWaitBuilder)
	wt, log := f.root+"/svc-wt/a", f.root+"/projects/p/sess.jsonl"
	old := time.Now().Add(-2 * time.Hour)
	f.write(t, map[string]string{"proj/.claude/swarm/config": "repos_dir = " + f.root + "\n", "proj/docs/stories/a.md": "---\nstatus: ready\nkind: code\nrepo: svc\n---\n\n# a\n", "svc-wt/a/wip.txt": "wip\n"})
	movedWaitGit(t, f, f.root, "init", "-q", "svc")
	movedWaitGit(t, f, wt, "init", "-q")
	movedWaitGit(t, f, wt, "commit", "-q", "--allow-empty", "-m", "old", "--date", old.Format(time.RFC3339))
	step := func(name string, code int) {
		t.Helper()
		got, out, errs := f.run(t, []string{fmt.Sprintf("SWARM_WAIT_STARTED=%d", old.Unix())}, "wait", "--stall", "a", "300")
		if got != code || (code == 3) != strings.HasPrefix(out, "stalled: working ") {
			t.Errorf("%s: %q, exit %d, want exit %d; stderr %q", name, out, got, code, errs)
		}
	}
	edited := func(ago time.Duration) { at := time.Now().Add(-ago); tellMust(t, os.Chtimes(wt+"/wip.txt", at, at)) }
	edited(time.Minute)
	step("a file edited a minute ago", 1)
	edited(2 * time.Hour)
	step("the file edited 2 hours ago", 3)
	tellMust(t, os.Remove(wt+"/wip.txt"))
	step("a clean worktree with an old commit", 3)
	f.write(t, map[string]string{"proj/.swarm/events.tsv": time.Now().UTC().Format(time.RFC3339) + "\tresume\ta\tw1:p1\tok\n"})
	step("a resume line a moment ago", 3)
	f.write(t, map[string]string{"proj/.swarm/events.tsv": time.Now().UTC().Format(time.RFC3339) + "\ttell:findings\ta\t-\tok\n"})
	step("findings that reached it a moment ago", 1)
	f.write(t, map[string]string{"proj/.swarm/events.tsv": ""})
	tellWrite(t, log, `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}`+"\n")
	step("its session log written just now", 1)
	f.write(t, map[string]string{"proj/.swarm/agents.tsv": "2026-10-13\tcode\ta\tcodex\tgpt\thigh\t-\n", "on/herdr agent wait": movedWaitTimesOut})
	code, out, errs := f.run(t, []string{fmt.Sprintf("SWARM_WAIT_STARTED=%d", old.Unix()), "SWARM_STALL_POLL_MS=300"}, "wait", "--stall", "a", "40000")
	if code != 3 || !strings.HasPrefix(out, "stalled: working ") || errs != "" || f.calls("herdr agent wait w:9 --timeout 300") == 0 {
		t.Errorf("a codex builder, between two steps of herdr's wait: %q, exit %d, stderr %q; want it stalled, exit 3, after a step of 300 ms", out, code, errs)
	}
}

// movedWaitGit runs git in dir, its commits dated 2 hours ago, and gives its stdout.
func movedWaitGit(t *testing.T, f movedWaitFx, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "init.defaultBranch=main"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+f.root+"/home", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_COMMITTER_DATE="+time.Now().Add(-2*time.Hour).Format(time.RFC3339))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %q: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// movedWaitAPIStop is a pane whose turn stopped on an API error.
const movedWaitAPIStop = "⏺ Waiting on the builders.\n⏺ API Error: Connection dropped (ECONNRESET)\n\n> \n"

// A turn that stopped on an API error is resumed, once a stop and three times in a row, then the wait
// says stuck; never with goal on for a builder, on an expired login, or for an error the turn went on
// from or only quotes. If wait counts, delivers or logs a resume another way, a case goes red.
func TestMovedWaitAPIStop(t *testing.T) {
	t.Parallel()
	type files = map[string]string
	const prompt, resume = "on/herdr agent prompt", "herdr agent prompt w:9 Your last turn stopped on an API error; carry on where you stopped."
	const again = `printf '> %s\n⏺ API Error: Connection dropped (%s)\n' "$4" "$n" >> "$R/screen"` + "\n"
	const idleJSON = `echo '{"result":{"agent":{"agent_status":"idle"}}}'`
	const goesOn = `printf '⏺ API Error: Connection dropped (ECONNRESET)\n⏺ Carrying on.\n' > "$R/screen"` + "\n"
	base := maps.Clone(movedWaitBuilder)
	base["screen"] = movedWaitAPIStop
	long, short := []string{"wait", "a", "40000"}, []string{"wait", "a", "1000"}
	conductor := strings.Replace(base["proj/.swarm/agents.tsv"], "code", "conduct", 1)
	movedWaitCases(t, base, []movedWaitCase{
		{name: "it comes back after each resume", files: files{prompt: again + movedWaitWorking}, args: long, want: "stuck: api error|4", calls: map[string]int{resume: 3}},
		{name: "it comes back before herdr shows the resume working", files: files{prompt: again + idleJSON}, args: long, want: "stuck: api error|4", calls: map[string]int{resume: 3}},
		{name: "the pane shows the resume only after three reads", files: files{prompt: `: > "$R/late"` + "\n" + movedWaitWorking,
			"on/herdr agent read": `if [ -e "$R/late" ]; then echo x >> "$R/late"; [ $(wc -l < "$R/late") -ne 4 ] || printf '> carry on\n⏺ Carrying on.\n' >> "$R/screen"; fi; cat "$R/screen"`},
			args: []string{"wait", "a", "2000"}, want: "busy|1", calls: map[string]int{resume: 1}},
		{name: "an idle pane the resume never changed", files: files{"claude.json": movedWaitSessions("sess=idle")}, args: long, want: "stuck: api error|4", calls: map[string]int{resume: 1}},
		{name: "the resumed turn goes on", files: files{prompt: goesOn + movedWaitWorking}, args: short, want: "busy|1", calls: map[string]int{resume: 1}},
		{name: "the resumed turn ends", files: files{prompt: goesOn + movedWaitSay("sess=idle") + movedWaitWorking}, args: long, want: "idle|0", calls: map[string]int{resume: 1},
			events: map[string]int{"\tresume\ta\t": 1, "nudge\ta\t": 0}},
		{name: "a tool's result reads API Error:", files: files{"screen": "⏺ Bash(curl -s localhost:8080/health)\n  ⎿  API Error: 500 upstream\n\n> \n"}, args: short, want: "busy|1", calls: map[string]int{"herdr agent prompt": 0}},
		{name: "goal on, a builder", files: files{"proj/.claude/swarm/config": "goal = 3\n"}, args: long, want: "stuck: api error|4", calls: map[string]int{"herdr agent prompt": 0}},
		{name: "goal on, a conductor", files: files{"proj/.claude/swarm/config": "goal = 3\n", "proj/.swarm/agents.tsv": conductor, prompt: again + movedWaitWorking},
			args: long, want: "stuck: api error|4", calls: map[string]int{resume: 3}},
		{name: "it names the model, which no resume mends", files: files{"screen": "⏺ API Error: 404 model_not_found\n\n> \n"}, args: long,
			want: "stuck: model error (API Error: 404 model_not_found)|4", calls: map[string]int{"herdr agent prompt": 0}, events: map[string]int{"\tmodel-error: API Error: 404 model_not_found": 1}},
		{name: "an expired login behind it", files: files{"projects/p/sess.jsonl": `{"type":"assistant","error":"authentication_failed","message":{"content":[{"type":"text","text":"Login expired · Please run /login"}]}}` + "\n"},
			args: long, want: "auth|0", calls: map[string]int{"herdr agent prompt": 0}},
	})
}

// A pane unchanged since a wait began 2 hours ago is stuck, unless its session's log shows a background
// task still live: a shell, an async subagent or a monitor, launched under three times stall_minutes ago.
// Each case's log goes on from the last one's. If wait does not ask the log, or loses the pane's clock, a
// case goes red.
func TestMovedWaitQuietPane(t *testing.T) {
	t.Parallel()
	const busy, stuck = "busy|1", "stuck: no output for 120m (w:9)|4"
	now := time.Now().UTC()
	at := func(ago time.Duration) string { return now.Add(-ago).Format(time.RFC3339) }
	began := func(result string, ago time.Duration) string {
		return `{"type":"user","timestamp":"` + at(ago) + `","message":{"content":[{"type":"tool_result","content":"started"}]},"toolUseResult":` + result + "}\n"
	}
	told := func(id, status string) string {
		return `{"type":"user","message":{"content":"<task-notification>\n<task-id>` + id + `</task-id>\n` + status + `</task-notification>"}}` + "\n"
	}
	call := func(tool, id, result string) string {
		return `{"type":"assistant","timestamp":"` + at(0) + `","message":{"content":[{"type":"tool_use","id":"` + id + `","name":"` + tool + `","input":{}}]}}` + "\n" +
			`{"type":"user","timestamp":"` + at(0) + `","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"ok"}]},"toolUseResult":` + result + "}\n"
	}
	const ended = `<status>completed</status>\n`
	base := maps.Clone(movedWaitBuilder)
	base["agents.json"], base["screen"] = movedWaitAgents("a working w:9"), "⏺ Waiting on CI.\n"
	log := ""
	var cases []movedWaitCase
	for _, c := range []struct{ name, log, want string }{
		{"a background shell", began(`{"backgroundTaskId":"bx-1"}`, 0), busy},
		{"a check-in on the shell", told("bx-1", ""), busy},
		{"the shell ended", told("bx-1", ended), stuck},
		{"a shell launched 3 hours ago", began(`{"backgroundTaskId":"bx-2"}`, 3*time.Hour), stuck},
		{"an async subagent", told("bx-2", ended) + began(`{"status":"async_launched","agentId":"a-7"}`, 0), busy},
		{"a task list's taskId", told("a-7", ended) + call("TaskUpdate", "tu-t", `{"success":true,"taskId":"7"}`), stuck},
		{"a monitor", call("Monitor", "tu-m", `{"taskId":"m-3"}`), busy},
	} {
		log += strings.ReplaceAll(c.log, "\n<", `\n<`)
		cases = append(cases, movedWaitCase{name: c.name, files: map[string]string{"projects/p/sess.jsonl": log}, want: c.want,
			began: 2 * time.Hour, args: []string{"wait", "a", "300"}, calls: map[string]int{"herdr agent prompt": 0}})
	}
	movedWaitCases(t, base, cases)
}

// Claude Code's usage-limit dialog is answered once with its wait option, again only when herdr failed
// the key, and logged once; a pane already waiting on the limit gets no key and is never stuck, and a
// prompt that quotes the dialog is none. If wait reads, answers or logs the limit another way, a case
// goes red.
func TestMovedWaitUsageLimit(t *testing.T) {
	t.Parallel()
	type files = map[string]string
	const dialog = "⏺ Working on it.\n\nYou've hit your usage limit · resets 3pm\n\n❯ 1. Stop and wait for limit to reset\n  2. Wait here, then continue automatically\n"
	const waiting = "⏺ Working on it.\n\n⚠ Usage limit reached · limit resets 3pm\n  Continuing shortly\n"
	const keys, sent, logged = "on/herdr pane send-keys", "herdr pane send-keys w:9 2", "\tusage-limit\ta\t"
	base := maps.Clone(movedWaitBuilder)
	base["agents.json"], base["screen"], base["waiting"], base[keys] = movedWaitAgents("a working w:9"), dialog, waiting, ":"
	n := func(k, l int) (map[string]int, map[string]int) {
		return map[string]int{"herdr pane send-keys": k, sent: k, "herdr agent prompt": 0}, map[string]int{logged: l}
	}
	one, oneLine := n(1, 1)
	none, noLine := n(0, 0)
	two, _ := n(2, 1)
	short := []string{"wait", "a", "600"}
	movedWaitCases(t, base, []movedWaitCase{
		{name: "the dialog, answered", files: files{keys: `cp "$R/waiting" "$R/screen"`}, args: short, want: "usage-limit|1", calls: one, events: oneLine},
		{name: "already waiting, for 2 hours", files: files{"screen": waiting}, began: 2 * time.Hour, args: short, want: "usage-limit|1", calls: none, events: oneLine},
		{name: "idle under the waiting line", files: files{"screen": waiting, "claude.json": movedWaitSessions("sess=idle")}, args: short, want: "idle|0", calls: none, events: noLine},
		{name: "the dialog stays up", args: short, want: "usage-limit|1", calls: one, events: oneLine},
		{name: "a prompt that quotes it", files: files{"screen": "⏺ Working on it.\n> The dialog said:\n  1. Stop and wait for limit to reset\n  2. Wait here, then continue automatically\n\n────────\n> \n────────\n"},
			args: short, want: "busy|1", calls: none, events: noLine},
		{name: "herdr fails the first key", files: files{keys: `[ $n -gt 1 ] || exit 1; echo '⏺ Done.' > "$R/screen"; ` + movedWaitSay("sess=idle")}, args: []string{"wait", "a", "40000"}, want: "idle|0", calls: two, events: oneLine},
		{name: "the dialog gone after its read, then idle", files: files{"on/herdr agent read": `cat "$R/screen"; echo '⏺ Carrying on.' > "$R/screen"; [ $n -lt 4 ] || ` + movedWaitSay("sess=idle")}, args: []string{"wait", "a", "40000"}, want: "idle|0", calls: one, events: oneLine},
	})
}

// movedWaitCommit is a script's line that commits in story <slug>'s worktree, and movedWaitPush one that
// also makes that commit the PR's head.
func movedWaitCommit(slug string) string {
	return `git -c user.name=t -c user.email=t@t -C "$R/svc-wt/` + slug + `" commit -q --allow-empty -m fix` + "\n"
}

func movedWaitPush(slug string) string {
	return movedWaitCommit(slug) + `git -C "$R/svc-wt/` + slug + `" rev-parse HEAD > "$R/head"` + "\n"
}

// movedWaitPastFx is a repo svc and builders s1 (a Claude session), s2 (none recorded: herdr answers for
// it) and conduct-x (the same, under a conductor's kind of name), each with a worktree on story/<slug>
// at the PR's head, which it gives; s3 has a story and no worktree.
func movedWaitPastFx(t *testing.T, stub string) (movedWaitFx, string) {
	t.Helper()
	f := movedWaitSetup(t, stub, map[string]string{
		"proj/.swarm/state/t":    "w:1 s1\nw:2 s2\nw:3 conduct-x\n",
		"proj/.swarm/agents.tsv": "2026-11-01\tcode\ts1\tclaude\topus\thigh\tsess\n2026-11-01\tcode\ts2\tclaude\topus\thigh\t-\n",
		"agents.json":            movedWaitAgents("s1 working w:1", "s2 working w:2", "conduct-x working w:3"),
		"claude.json":            movedWaitSessions("sess=busy"),
		"on/gh pr view":          `cat "$R/head"`,
		"svc/README":             "",
	})
	svc := f.root + "/svc"
	movedWaitGit(t, f, svc, "init", "-q")
	movedWaitGit(t, f, svc, "remote", "add", "origin", "https://github.com/o/svc")
	movedWaitGit(t, f, svc, "commit", "-q", "--allow-empty", "-m", "init")
	head := movedWaitGit(t, f, svc, "rev-parse", "HEAD")
	f.write(t, map[string]string{"head": head + "\n"})
	for _, s := range []string{"s1", "s2", "s3", "conduct-x"} {
		f.write(t, map[string]string{"proj/docs/stories/" + s + ".md": "---\nstatus: review\nkind: code\nrepo: svc\n---\n\n# " + s + "\n"})
		if s != "s3" {
			movedWaitGit(t, f, svc, "worktree", "add", "-q", "-b", "story/"+s, "../svc-wt/"+s)
		}
	}
	return f, head
}

// wait --past ends with `pushed <sha>` on the first poll at which the worktree is clean at another commit
// the PR's head names, for a Claude builder and for one herdr answers for, and asks gh only once the
// worktree has moved. If wait's two paths lose the push's read, or read it before gh has answered, a case
// goes red.
func TestMovedWaitPast(t *testing.T) {
	t.Parallel()
	stub := movedWaitStubFile(t)
	const wait, view = "on/herdr agent wait", "on/gh pr view"
	const builder = "2026-11-01\tcode\tconduct-x\tclaude\topus\thigh\t-\n2026-11-02\tconduct\tconduct-x\tclaude\topus\thigh\t-\n2026-11-03\tcode\tconduct-x\tclaude\topus\thigh\t-\n"
	then := func(n int, script, end string) map[string]string {
		return map[string]string{wait: "[ $n -ne " + strconv.Itoa(n) + " ] || { " + script + "}\n" + end}
	}
	for _, tc := range []struct {
		name, slug, before string // before is a script run first
		files              map[string]string
		flags              []string
		poll, ms           string
		want               string // a trailing HEAD is the PR's head once the wait has ended
		waits, views       int    // -1 for any
	}{
		{name: "a push in the first slice", slug: "s1", files: then(1, movedWaitPush("s1"), movedWaitDone), ms: "40000", want: "0|pushed HEAD", waits: 1, views: 1},
		{name: "a push before the wait", slug: "s1", before: movedWaitPush("s1"), ms: "40000", want: "0|pushed HEAD", views: 1},
		{name: "a commit not pushed", slug: "s1", before: movedWaitCommit("s1"), ms: "300", want: "1|busy", waits: -1, views: -1},
		{name: "a first gh read that hangs", slug: "s1", before: movedWaitPush("s1"), files: map[string]string{view: `[ $n -gt 1 ] || exec sleep 60; cat "$R/head"`}, ms: "300", want: "0|pushed HEAD", waits: -1, views: 2},
		{name: "a pushed commit, the worktree dirty", slug: "s1", before: movedWaitPush("s1") + `echo x > "$R/svc-wt/s1/dirty"`, ms: "300", want: "1|busy", waits: -1},
		{name: "an edit while gh answers", slug: "s1", before: movedWaitPush("s1"), files: map[string]string{view: `echo x > "$R/svc-wt/s1/dirty"; cat "$R/head"`}, ms: "300", want: "1|busy", waits: -1, views: 1},
		{name: "a commit while gh answers", slug: "s1", before: movedWaitPush("s1"), files: map[string]string{view: `[ $n -gt 1 ] || ` + movedWaitCommit("s1") + `cat "$R/head"`}, ms: "300", want: "1|busy", waits: -1, views: -1},
		{name: "no new commit", slug: "s1", ms: "300", want: "1|busy", waits: -1},
		{name: "no new commit, then idle", slug: "s1", files: then(1, movedWaitSay("sess=idle"), movedWaitDone), ms: "40000", want: "0|idle", waits: 1},
		{name: "herdr only, a push in the first step", slug: "s2", files: then(1, movedWaitPush("s2"), movedWaitTimesOut), ms: "40000", want: "0|pushed HEAD", waits: 1, views: 1},
		{name: "herdr only, a push before the wait", slug: "s2", before: movedWaitPush("s2"), ms: "40000", want: "0|pushed HEAD", views: 1},
		{name: "herdr only, a push in the last step", slug: "s2", files: then(1, movedWaitPush("s2"), movedWaitTimesOut), poll: "1000", ms: "1000", want: "0|pushed HEAD", waits: 1, views: 1},
		{name: "herdr only, no new commit", slug: "s2", files: map[string]string{wait: movedWaitTimesOut}, ms: "300", want: "1|", waits: -1},
		{name: "a builder whose slug starts with conduct-", slug: "conduct-x", files: map[string]string{wait: then(1, movedWaitPush("conduct-x"), movedWaitTimesOut)[wait], "proj/.swarm/agents.tsv": builder},
			ms: "40000", want: "0|pushed HEAD", waits: 1, views: 1},
		{name: "its --idle is a builder's", slug: "conduct-x", before: movedWaitPush("conduct-x"), files: map[string]string{"proj/.swarm/agents.tsv": builder}, flags: []string{"--idle"},
			ms: "40000", want: "5|pushed HEAD", views: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, old := movedWaitPastFx(t, stub)
			f.write(t, tc.files)
			before := exec.Command("sh", "-ec", tc.before)
			before.Env = append(os.Environ(), "R="+f.root, "GIT_CONFIG_GLOBAL=/dev/null")
			if out, err := before.CombinedOutput(); err != nil {
				t.Fatalf("%q: %v: %s", tc.before, err, out)
			}
			if tc.poll == "" {
				tc.poll = "50"
			}
			args := append(append([]string{"wait", "--stall"}, tc.flags...), "--past", old, tc.slug, tc.ms)
			code, out, errs := f.run(t, []string{"SWARM_STALL_POLL_MS=" + tc.poll}, args...)
			head := strings.TrimSpace(f.read("head"))
			if got, want := strconv.Itoa(code)+"|"+strings.TrimSpace(out), strings.Replace(tc.want, "HEAD", head, 1); got != want || head == old && strings.HasSuffix(tc.want, "HEAD") {
				t.Errorf("the wait past %s ended %q, want %q; stderr %q", old, got, want, errs)
			}
			for prefix, want := range map[string]int{"herdr agent wait": tc.waits, "gh pr view": tc.views} {
				if got := f.calls(prefix); want >= 0 && got != want {
					t.Errorf("%d %s calls, want %d", got, prefix, want)
				}
			}
		})
	}
}

// Each --past that names no builder's story, and --until-report on a builder, is refused with exit 1, a
// line that names the form and why, and no herdr call. If the entry reads herdr first, or loses a
// refusal, a case goes red.
func TestMovedWaitPastRefusals(t *testing.T) {
	t.Parallel()
	const form, sha = "wait [--stall] --past <sha> <slug>", movedWaitHead
	const roles = "2026-11-01\treview\treview-s1\tclaude\topus\thigh\tsess-r\n2026-11-01\tcode\tconduct-x\tclaude\topus\thigh\t-\n2026-11-02\tconduct\tconduct-x\tclaude\topus\thigh\t-\n"
	stub := movedWaitStubFile(t)
	for _, tc := range []struct {
		name, form, why, agents string
		args                    []string
	}{
		{"a short sha", form, "is a full 40-character commit sha", roles, []string{"--stall", "--past", sha[:12], "s1", "450"}},
		{"a conductor", form, "not the conductor conduct-e", roles, []string{"--past", sha, "conduct-e", "450"}},
		{"a conductor whose name is a story's slug", form, "waits on a builder, not the conductor conduct-x", roles, []string{"--stall", "--past", sha, "conduct-x", "450"}},
		{"a review agent", form, "not the review agent review-s1", roles, []string{"--past", sha, "review-s1", "450"}},
		{"a name with no story", form, "no story file", roles, []string{"--past", sha, "nosuch", "450"}},
		{"a story with no worktree", form, "s3 has no worktree", roles, []string{"--past", sha, "s3", "450"}},
		{"with --lead", form, "it takes no --lead", roles, []string{"--past", sha, "--lead", "450"}},
		{"after --lead", form, "it takes no --lead", roles, []string{"--lead", "--past", sha, "450"}},
		{"with --until-report", form, "it takes no --until-report", roles, []string{"--until-report", "--past", sha, "conduct-e"}},
		{"--until-report on a builder", "wait --until-report", "waits only on a conductor (conduct-<epic>), not s1", roles, []string{"--until-report", "s1"}},
		{"--until-report on a builder whose slug starts with conduct-", "wait --until-report", "waits only on a conductor (conduct-<epic>), not conduct-x",
			roles + "2026-11-03\tcode\tconduct-x\tclaude\topus\thigh\t-\n", []string{"--until-report", "conduct-x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, _ := movedWaitPastFx(t, stub)
			f.write(t, map[string]string{"proj/.swarm/agents.tsv": tc.agents, "proj/.swarm/conduct-x.report.md": ""})
			code, out, errs := f.run(t, nil, append([]string{"wait"}, tc.args...)...)
			told := ""
			if slices.Contains(tc.args, "--lead") {
				told = "wait-failed: exit 1, exit: swarm.sh wait --lead\n"
			}
			if code != 1 || out != told || !strings.Contains(errs, tc.form) || !strings.Contains(errs, tc.why) || f.calls("herdr") != 0 {
				t.Errorf("wait %q: exit %d, stdout %q, stderr %q, %d herdr calls; want 1, a line with %q and %q, and none", tc.args, code, out, errs, f.calls("herdr"), tc.form, tc.why)
			}
		})
	}
}

// movedWaitConductor is conductor conduct-e1, its session sess idle and no report, beside its retired
// name in a pane of its own.
func movedWaitConductor() map[string]string {
	return map[string]string{
		"proj/.swarm/state/t":              "w:1 conduct-e1\nw:2 conduct-e1-done\n",
		"proj/.swarm/briefs/conduct-e1.md": "",
		"proj/.swarm/agents.tsv":           "2026-10-13\tconduct\tconduct-e1\tclaude\topus\thigh\tsess\n",
		"agents.json":                      movedWaitAgents("conduct-e1 done w:1", "conduct-e1-done done w:2"),
		"claude.json":                      movedWaitSessions("sess=idle"),
	}
}

// movedWaitExpired is a transcript that ends on an expired login, and the same one without that entry.
func movedWaitExpired(t *testing.T) (expired, ordinary string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tellRepo(t), "tests", "fixtures", "login-expired.jsonl"))
	tellMust(t, err)
	for line := range strings.Lines(string(b)) {
		if !strings.Contains(line, "authentication_failed") {
			ordinary += line
		}
	}
	return string(b), ordinary
}

// A conductor that is idle has not settled until its report lands; waiting on a prompt, gone or on an
// expired login it has, at once. --idle ends on its ended turn, --until-report has no deadline, and none
// of them prompts it. If the entry loses the report's path, the poll, the slice or --idle's read, a case
// goes red.
func TestMovedWaitConductor(t *testing.T) {
	t.Parallel()
	type files = map[string]string
	const claude, slow, log = "on/claude agents --json", "SWARM_CONDUCTOR_POLL=60", "projects/p/sess.jsonl"
	// From the sixth read of its session on: past the first pass, which reads it at most three times.
	const later = "[ $n -lt 6 ] || { " + `echo report > "$R/proj/.swarm/conduct-e1.report.md"; `
	list := `cat "$R/claude.json"`
	reports := files{claude: later + "}; " + list}
	expired, ordinary := movedWaitExpired(t)
	live := `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"make test","run_in_background":true}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Command running in background with ID: b1"}]},"toolUseResult":{"backgroundTaskId":"b1"}}
` + movedWaitTurnEnd
	busy, prompted := movedWaitSessions("sess=busy"), movedWaitSessions("sess=waiting:permission prompt")
	wait := func(args ...string) []string { return append([]string{"wait"}, args...) }
	cases := []movedWaitCase{
		{name: "idle until its report", files: reports, args: wait("conduct-e1", "40000"), want: "idle|0"},
		{name: "waiting on a prompt", files: files{"claude.json": prompted}, env: []string{slow}, args: wait("conduct-e1", "120000"), want: "waiting: permission prompt|0"},
		{name: "gone", files: files{"claude.json": "[]"}, env: []string{slow}, args: wait("conduct-e1", "120000"), want: "gone|0"},
		{name: "an expired login", files: files{log: expired}, env: []string{slow}, args: wait("conduct-e1", "120000"), want: "auth|0", says: []string{"conduct-e1: its login expired"}},
		{name: "it never reports", args: wait("conduct-e1", "2000"), want: "idle|0", least: 1900 * time.Millisecond},
		{name: "a reply after an API error", files: files{"screen": "⏺ API Error: overloaded\n⏺ Carrying on.\n"}, args: wait("conduct-e1", "2000"), want: "idle|0", least: 1900 * time.Millisecond},
		{name: "--idle, its turn over", files: files{log: movedWaitTurnEnd}, env: []string{slow}, args: wait("--idle", "conduct-e1", "120000"), want: "idle|0"},
		{name: "--idle, its turn over and its session busy", files: files{log: movedWaitTurnEnd, "claude.json": busy}, env: []string{slow}, args: wait("--idle", "conduct-e1", "120000"), want: "done|0"},
		{name: "--idle, its turn over and its session unread", files: files{log: movedWaitTurnEnd, "claude.json": "-"}, env: []string{slow}, args: wait("--idle", "conduct-e1", "120000"), want: "done|0"},
		{name: "a plain wait, its turn over", files: files{log: movedWaitTurnEnd}, args: wait("conduct-e1", "2000"), want: "idle|0", least: 1900 * time.Millisecond},
		{name: "--idle, a background task live", files: files{log: live}, args: wait("--idle", "conduct-e1", "2000"), want: "idle|0", least: 1900 * time.Millisecond},
		{name: "--idle, a background task live and its session busy", files: files{log: live, "claude.json": busy}, args: wait("--idle", "conduct-e1", "2000"), want: "busy|1", least: 1900 * time.Millisecond},
		{name: "--until-report, idle", files: files{claude: reports[claude], "screen": "⏺ API Error: overloaded\n⏺ Carrying on.\n"}, args: wait("--until-report", "conduct-e1"), want: "idle|0"},
		{name: "--until-report, busy over its slices", files: files{claude: later + movedWaitSay("sess=idle") + "}; " + list, "claude.json": busy}, env: []string{"SWARM_CONDUCTOR_SLICE_MS=60"},
			args: wait("--until-report", "conduct-e1"), want: "idle|0"},
		{name: "--until-report, unread over its slices", files: files{claude: later + movedWaitSay("sess=idle") + "}; " + list, "claude.json": "-"}, env: []string{"SWARM_CONDUCTOR_SLICE_MS=60"},
			args: wait("--until-report", "conduct-e1"), want: "idle|0"},
		{name: "--until-report, herdr's wait fails", files: files{"claude.json": busy, "on/herdr agent wait": `echo '{"error":"socket closed"}' >&2; exit 1`}, env: []string{"SWARM_CONDUCTOR_SLICE_MS=120000"},
			args: wait("--until-report", "conduct-e1"), want: "busy|1"},
		{name: "--until-report, waiting on a prompt", files: files{"claude.json": prompted}, args: wait("--until-report", "conduct-e1"), want: "waiting: permission prompt|0"},
		{name: "--until-report, an expired login", files: files{log: expired}, args: wait("--until-report", "conduct-e1"), want: "auth|0"},
		{name: "another project's of the same name", files: files{"proj/.swarm/state/t": "w:9 other\n"}, args: wait("conduct-e1", "3000"), want: "|1", says: []string{"no agent this project started"}},
		{name: "a retired one", env: []string{slow}, args: wait("conduct-e1-done", "120000"), want: "done|0"},
	}
	for i := range cases {
		cases[i].calls = map[string]int{"herdr agent prompt": 0}
		cases[i].events = map[string]int{"nudge": 0, "\tresume\t": 0}
	}
	base := movedWaitConductor()
	base[log] = ordinary
	movedWaitCases(t, base, cases)
}

// movedWaitNext runs next, and fails the test on an exit but 0 or a step commands/swarm.md has no arm
// for. It gives what next printed.
func movedWaitNext(t *testing.T, f movedWaitFx, env ...string) string {
	t.Helper()
	code, out, errs := f.run(t, env, "next")
	md, err := os.ReadFile(filepath.Join(tellRepo(t), "commands", "swarm.md"))
	tellMust(t, err)
	step, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if word := strings.Split(step, " ")[0]; code != 0 || !regexp.MustCompile("(?m)^   - `"+regexp.QuoteMeta(word)+"[ `]").Match(md) {
		t.Errorf("next exited %d on step %q, want 0 and a step commands/swarm.md has an arm for; stderr %q", code, step, errs)
	}
	return out
}

// next waits on this project's working conductor, naming auth and /login when its login expired behind
// an idle session or an API stop, and on no retired or other project's one. If next loses the session's
// state or its log, or takes a name for an agent of its own, a case goes red.
func TestMovedWaitNextConductor(t *testing.T) {
	t.Parallel()
	const auth = "wait conduct-e1\nauth: the conductor conduct-e1 stopped on an expired login; run /login"
	const working = "wait conduct-e1\nthe conductor conduct-e1 is still working"
	const log = "projects/p/sess.jsonl"
	expired, ordinary := movedWaitExpired(t)
	base := movedWaitConductor()
	base[log] = expired
	stub := movedWaitStubFile(t)
	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"an expired login":                    {nil, auth},
		"an expired login behind an API stop": {map[string]string{"claude.json": movedWaitSessions("sess=busy"), "screen": "⏺ API Error: overloaded\n"}, auth},
		"an expired login, the session gone":  {map[string]string{"claude.json": "[]"}, working},
		"an ordinary last turn":               {map[string]string{log: ordinary}, working},
		"a retired one":                       {map[string]string{"agents.json": movedWaitAgents("conduct-e1-done idle w:2")}, "done"},
		"another project's":                   {map[string]string{"agents.json": movedWaitAgents("conduct-e1 working w:9")}, "done"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitSetup(t, stub, base, tc.files)
			movedWaitGit(t, f, f.proj, "init", "-q")
			if out := movedWaitNext(t, f); !strings.HasPrefix(out, tc.want) {
				t.Errorf("next printed %q, want it to start %q", out, tc.want)
			}
		})
	}
}

// commands/swarm.md's wait step runs the wait with no deadline, with each also: lead story done while it
// runs. If the step names an hour again, or loses either, this goes red.
func TestMovedWaitStepInSwarmMd(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(tellRepo(t), "commands", "swarm.md"))
	tellMust(t, err)
	_, step, _ := strings.Cut(string(b), "\n   - `wait <agent>`:")
	step, _, ok := strings.Cut(step, "\n     If any `wait` here")
	step = strings.Join(strings.Fields(step), " ")
	for _, want := range []string{"swarm.sh wait --until-report <agent>", "also: lead", "while the wait runs"} {
		ok = ok && strings.Contains(step, want)
	}
	if !ok || strings.Contains(step, "an hour") {
		t.Errorf("commands/swarm.md's wait step is %q", step)
	}
}

// movedWaitStarts is a herdr that opens tabs and panes and lists each agent it started, working in pane
// w:8, from the lines of agents ("<name> <pane> [<status>]").
var movedWaitStarts = map[string]string{
	"on/herdr --version ":       "echo 'herdr 0.9.5'",
	"on/herdr workspace list":   `echo '{"result":{"workspaces":[]}}'`,
	"on/herdr workspace create": `echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}'`,
	"on/herdr tab create":       `echo '{"result":{"root_pane":{"pane_id":"w:8"}}}'`,
	"on/herdr agent start":      `echo "$3 w:8" >> "$R/agents"`,
	"on/herdr agent list": `awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
  { printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, ($3 == "" ? "working" : $3), $2 }
  END { print "]}}" }' "$R/agents"`,
	"on/herdr agent read": `cat "$R/screen.$3" 2>/dev/null`,
	"on/herdr":            ":",
}

// next, while epic e1's conductor works, starts the backlog's and each epic's conductor for ready work,
// and says why it starts none: a report no story or epic changed after, a build that died, another
// conductor stopped on an API error, a report nobody collected, a name another project's agent holds.
// Each start is logged as conduct logs it, and one that fails keeps the others' lines. If next loses a
// hold, a start or its log line, a step goes red.
func TestMovedWaitNextStartsConductors(t *testing.T) {
	t.Parallel()
	f := movedWaitSetup(t, movedWaitStubFile(t), movedWaitStarts, map[string]string{"claude.json": "[]", "agents": "conduct-e1 w:7\n", "proj/.swarm/state/tab": "w:7 conduct-e1\n",
		"proj/.swarm/conduct-backlog.report.md": "report\n"})
	movedWaitGit(t, f, f.proj, "init", "-q")
	epic := func(e, more string) {
		f.write(t, map[string]string{"proj/docs/epics/" + e + ".md": "---\nstatus: active\n" + more + "---\n\n# " + e + "\n"})
	}
	story := func(s, status, more string) {
		f.write(t, map[string]string{"proj/docs/stories/" + s + ".md": "---\nstatus: " + status + "\nkind: code\n" + more + "---\n\n# " + s + "\n"})
	}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	settle := func() { // the board is older than every report
		for _, p := range append(movedWaitGlob(f.proj+"/docs/*/*"), f.proj+"/docs/stories", f.proj+"/docs/epics") {
			tellMust(t, os.Chtimes(p, old, old))
		}
	}
	collected := func(conductor string) {
		f.write(t, map[string]string{"proj/.swarm/events.tsv": f.read("proj/.swarm/events.tsv") + time.Now().UTC().Format(time.RFC3339) + "\tclose\t" + conductor + "\t-\tok\n"})
	}
	forget := func() { // the backlog conductor's tab: the stub opens only new ones
		for _, p := range movedWaitGlob(f.proj + "/.swarm/state/conduct-backlog-*") {
			tellMust(t, os.Remove(p))
		}
	}
	const backlog = "conduct-backlog-"
	next := func(name string, starts []string, says []string, not ...string) {
		t.Helper()
		f.write(t, map[string]string{"calls": "-"})
		out := movedWaitNext(t, f)
		if !strings.HasPrefix(out, "wait conduct-e1\n") && !strings.Contains(out, "\nwait conduct-e1\n") {
			t.Errorf("%s: next does not wait on conduct-e1: %q", name, out)
		}
		for _, s := range says {
			if !strings.Contains(out, s) {
				t.Errorf("%s: next does not say %q: %q", name, s, out)
			}
		}
		for _, s := range not {
			if strings.Contains(out, s) {
				t.Errorf("%s: next says %q: %q", name, s, out)
			}
		}
		for _, s := range starts {
			if f.calls("herdr agent start "+s) != 1 {
				t.Errorf("%s: next did not start %s", name, s)
			}
		}
		if n := f.calls("herdr agent start"); n != len(starts) {
			t.Errorf("%s: next started %d agents, want %q:\n%s", name, n, starts, out)
		}
	}
	const unchanged = "no backlog conductor started: no story or epic changed after"
	epic("e1", "")
	story("s1", "review", "epic: e1\n")
	story("b1", "ready", "")
	settle()
	_, name, _ := f.run(t, nil, "_conductor", "backlog")
	collected(strings.TrimSpace(name))
	next("the backlog's report newer than the board", nil, []string{unchanged})
	f.write(t, map[string]string{"proj/.swarm/board-state/stories/s1": "status: review\n"})
	next("another epic's state written", nil, []string{unchanged})
	f.write(t, map[string]string{"proj/.swarm/conduct-backlog.report.md": "-"})
	next("a ready story with no epic", []string{backlog}, []string{"started: " + backlog, "(swarm.sh conduct --backlog)"})
	next("the backlog's conductor runs", nil, nil, "conduct --backlog")

	f.write(t, map[string]string{"agents": "conduct-e1 w:7\n", "proj-wt/b1/x": "", "proj/.swarm/conduct-backlog.report.md": "not started: b1 (build died)\n"})
	tellMust(t, os.Chtimes(f.proj+"/.swarm/conduct-backlog.report.md", old, old))
	story("b1", "ready", "")
	next("b1's build died", nil, []string{"no backlog conductor started: ", " lists b1 under not started: and its worktree is still there"})

	f.write(t, map[string]string{"proj-wt": "-", "proj/.swarm/conduct-backlog.report.md": "-", "proj/.swarm/state/tab": "w:7 conduct-e1\nw:9 conduct-e3\n",
		"agents": "conduct-e1 w:7\nconduct-e3 w:9 idle\n", "screen.w:9": "⏺ API Error: Connection dropped (ECONNRESET)\n"})
	next("another conductor stopped on an API error", nil, []string{"no conductor started: conduct-e3 stopped on an API error"})

	f.write(t, map[string]string{"screen.w:9": "-", "agents": "conduct-e1 w:7\n", "proj/.swarm/conduct-e2.report.md": "report\n"})
	forget()
	epic("e2", "")
	story("s2", "ready", "epic: e2\n")
	story("s6", "blocked", "epic: e2\ndepends_on: [gone]\n")
	settle()
	next("e2's report uncollected, its pane gone", []string{backlog}, []string{"no conductor started: conduct-e2 is gone, and nobody collected ", "/.swarm/conduct-e2.report.md; read it, then delete it"})
	f.write(t, map[string]string{"agents": "conduct-e1 w:7\n"})
	forget()
	collected("conduct-e2")
	next("e2's report newer than the board", []string{backlog}, []string{"no conductor for epic e2 started: no story or epic changed after"})

	// The state file's time and the report's are compared in whole seconds: the report is a minute old.
	at := time.Now().Add(-time.Minute)
	tellMust(t, os.Chtimes(f.proj+"/.swarm/conduct-e2.report.md", at, at))
	if code, _, errs := f.run(t, nil, "unblock"); code != 0 {
		t.Fatalf("unblock exited %d: %s", code, errs)
	}
	next("unblock readied e2's story after its report", []string{"conduct-e2"}, nil, "no conductor for epic e2 started")

	f.write(t, map[string]string{"proj/.swarm/conduct-e2.report.md": "report\n", "agents": "conduct-e1 w:7\nconduct-e2 w:10 working\nconduct-e5 w:99\n",
		"proj/.swarm/state/tab": "w:7 conduct-e1\nw:10 conduct-e2\n", "proj/.swarm/events.tsv": "-"})
	forget()
	epic("e4", "parent: Not_A_Slug\n")
	story("s4", "ready", "epic: e4\n")
	epic("e5", "")
	story("s5", "ready", "epic: e5\n")
	next("e2 reported in its pane, e5's name taken, e4's start failing", []string{backlog}, []string{
		"no conductor started: conduct-e2 has reported; read ", "/.swarm/conduct-e2.report.md and relay it, then swarm.sh close conduct-e2",
		"no conductor started: another project's agent holds the name conduct-e5", "started: " + backlog, "warning: starting conductors for ready work failed", "warning: swarm.sh conduct e4 failed"})
	if f.read("proj/.swarm/conduct-e2.report.md") == "" {
		t.Error("next removed conduct-e2's report")
	}
	for _, line := range []string{`--backlog\t\S+\tok`, `e4\t\S+\te4: bad parent 'Not_A_Slug'`} {
		if ev := f.read("proj/.swarm/events.tsv"); !regexp.MustCompile(`(?m)\tconduct\t` + line + `( |$)`).MatchString(ev) {
			t.Errorf("events.tsv holds no conduct line %q: %q", line, ev)
		}
	}
	if out := movedWaitNext(t, f, "SWARM_AGENT=conduct-e1"); !regexp.MustCompile(`warning: swarm\.sh conduct e4 failed \(.*\); the lead's swarm\.sh next starts it`).MatchString(out) ||
		strings.Contains(out, "run it yourself") {
		t.Errorf("next run by an agent, e4's start failing, printed %q", out)
	}
}

// conduct sets a later epic active in its state file, never the epic's own, and says so; an active epic
// it leaves alone. When it cannot write the state it says why, leaves the epic later, which status still
// lists, and starts the conductor all the same. If conduct writes the epic's file, dies on the write or
// says nothing, a case goes red.
func TestMovedWaitConductLaterEpic(t *testing.T) {
	t.Parallel()
	const state = "proj/.swarm/board-state/epics"
	const moved, failed = "epic e: status later -> active (in .swarm/board-state)\n", "epic e: could not write its state in "
	stub := movedWaitStubFile(t)
	for _, tc := range []struct {
		name, status, says, want string // want is the state's status after it
		setup                    func(t *testing.T, f movedWaitFx) (undo func())
	}{
		{"later", "later", moved, "status: active\n", nil},
		{"active", "active", "", "", nil},
		{"a state folder it cannot write", "later", "/.swarm/board-state/epics, so it is still later", "", func(t *testing.T, f movedWaitFx) func() {
			return movedWaitReadOnly(t, filepath.Join(f.root, state))
		}},
		{"a state folder it cannot make", "later", ", so it is still later", "", func(t *testing.T, f movedWaitFx) func() {
			return movedWaitReadOnly(t, filepath.Dir(filepath.Join(f.root, state)))
		}},
		{"its lock held", "later", ", so it is still later; set status: active by hand, with agreed: <today> in the same edit (board state: ", "", func(t *testing.T, f movedWaitFx) func() {
			f.write(t, map[string]string{state + "/e.lock/holder": strconv.Itoa(os.Getpid()) + " 2026-12-08T09:08:00Z\n"})
			return func() {}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			epic := "---\nstatus: " + tc.status + "\n---\n\n# e\n"
			f := movedWaitSetup(t, stub, movedWaitStarts, map[string]string{"claude.json": "[]", "agents": "", "proj/docs/epics/e.md": epic,
				"proj/docs/stories/s.md": "---\nstatus: ready\nkind: code\nepic: e\n---\n\n# s\n"})
			movedWaitGit(t, f, f.proj, "init", "-q")
			undo := func() {}
			if tc.setup != nil {
				undo = tc.setup(t, f)
			}
			code, out, errs := f.run(t, []string{"SWARM_LOCK_WAIT=1"}, "conduct", "e")
			undo()
			said := out + errs
			if code != 0 || f.calls("herdr agent start conduct-e ") != 1 || !strings.Contains(said, tc.says) ||
				strings.Contains(said, failed) != (tc.setup != nil) || strings.Contains(said, moved) != (tc.says == moved) {
				t.Errorf("conduct exited %d and said %q; want 0, conduct-e started and %q", code, said, tc.says)
			}
			got := ""
			for line := range strings.Lines(f.read(state + "/e")) {
				if strings.HasPrefix(line, "status: ") {
					got = line
				}
			}
			if got != tc.want || f.read("proj/docs/epics/e.md") != epic {
				t.Errorf("the epic's state is %q, want %q; its file is now %q", got, tc.want, f.read("proj/docs/epics/e.md"))
			}
			if _, out, errs = f.run(t, []string{"HERDR_ENV="}, "status"); strings.Contains(out, "later epic: e") != (tc.setup != nil) {
				t.Errorf("status lists e as a later epic: %v, want %v: %q, stderr %q", tc.setup == nil, tc.setup != nil, out, errs)
			}
		})
	}
}

// movedWaitReadOnly makes dir and takes its write permission away, until undo.
func movedWaitReadOnly(t *testing.T, dir string) (undo func()) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root writes to a folder of any mode")
	}
	tellMust(t, os.MkdirAll(dir, 0o755))
	tellMust(t, os.Chmod(dir, 0o555))
	undo = func() { _ = os.Chmod(dir, 0o755) }
	t.Cleanup(undo)
	return undo
}

// movedWaitTold is builder s1 (session sess) in pane w:1 and conductor conduct-e (session sess-c, busy)
// in w:2, and a findings file.
var movedWaitTold = map[string]string{
	"proj/.swarm/state/t":    "w:1 s1\nw:2 conduct-e\n",
	"proj/.swarm/agents.tsv": "2026-10-13\tcode\ts1\tclaude\topus\thigh\tsess\n2026-10-13\tconduct\tconduct-e\tclaude\topus\thigh\tsess-c\n",
	"agents.json":            movedWaitAgents("s1 idle w:1", "conduct-e working w:2"),
	"claude.json":            movedWaitSessions("sess=idle", "sess-c=busy"),
	"findings.md":            "- a finding\n",
}

// tell reads a Claude builder's state from its session and never herdr's: it sends an idle one the file,
// queues for a busy one, one waiting on a prompt or one unread, and refuses one gone or of another project's. herdr
// answers for a builder with no session. A turn that stopped on an API error takes the tell while its
// session reads busy. If tell takes one's word for the other's, or types into a builder it should not, a
// case goes red.
func TestMovedWaitTell(t *testing.T) {
	t.Parallel()
	type files = map[string]string
	agents := func(status string) string { return movedWaitAgents("s1 "+status+" w:1", "conduct-e working w:2") }
	const tsv = "proj/.swarm/agents.tsv"
	row := func(sid string) string { return "2026-10-14\tcode\ts1\tclaude\topus\thigh\t" + sid + "\n" }
	busy := movedWaitSessions("sess=busy")
	codex := func(status string) files {
		return files{tsv: row("sess") + "2026-10-15\tcode\ts1\tcodex\tgpt\thigh\t-\n", "claude.json": busy, "agents.json": agents(status)}
	}
	screen := func(s string) files { return files{"claude.json": busy, "screen": s} }
	const told, queued = "told s1", "queued: s1 (busy); delivered when its turn ends, so do not tell it again"
	const waits, none = "queued: s1 (waiting on ", "queued: s1 (no state); "
	const kinds = "findings, nudge or resume, not "
	stub := movedWaitStubFile(t)
	for _, tc := range []struct {
		name, want string // told, queued, the start of another queued: line, or a part of the refusal
		files      files
		args       []string // after s1, FILE the findings; findings FILE by default
	}{
		{"idle, herdr working", told, files{"agents.json": agents("working")}, nil},
		{"busy, herdr done", queued, files{"claude.json": busy, "agents.json": agents("done")}, nil},
		{"waiting", waits + "permission prompt); ", files{"claude.json": movedWaitSessions("sess=waiting:permission prompt")}, nil},
		{"gone", "gone", files{"claude.json": "[]"}, nil},
		{"a state it does not know", none + "Claude Code gives no state for its session (unknown)", files{"claude.json": movedWaitSessions("sess=compacting")}, nil},
		{"a listing that fails", none + "Claude Code gives no state for its session (unknown)", files{"claude.json": "-"}, nil},
		{"a nudge", told, nil, []string{"nudge", "FILE"}},
		{"a resume", told, nil, []string{"resume", "FILE"}},
		{"no kind", kinds + "''", nil, []string{}},
		{"no kind but a file", kinds + "'findings.md'", nil, []string{"findings.md"}},
		{"an unknown kind", kinds + "'review'", nil, []string{"review", "FILE"}},
		{"no file", "no such file ''", nil, []string{"findings"}},
		{"another project's", "not one this project started", files{"agents.json": movedWaitAgents("s1 idle w:77")}, nil},
		{"a reused name, the newer line idle", told, files{tsv: row("old") + row("sess"), "claude.json": movedWaitSessions("sess=idle", "old=busy")}, nil},
		{"a reused name, the newer line busy", queued, files{tsv: row("old") + row("sess"), "claude.json": movedWaitSessions("sess=busy", "old=idle")}, nil},
		{"no session, herdr idle", told, codex("idle"), nil},
		{"no session, herdr done", told, codex("done"), nil},
		{"no session, herdr working", queued, codex("working"), nil},
		{"no session, herdr blocked", waits + "a prompt); ", codex("blocked"), nil},
		{"no session, no herdr status", none + "herdr gives no state for it (unknown)", codex(""), nil},
		{"an API stop", told, screen(movedWaitAPIStop), nil},
		{"no API stop", queued, screen("⏺ Waiting on the builders.\n\n> \n"), nil},
		{"a reply that quotes an API error", queued, screen("⏺ The log said:\n  API Error: Connection dropped (ECONNRESET)\n\n> \n"), nil},
		{"a prompt after the API error", queued, screen("⏺ API Error: Connection dropped (ECONNRESET)\n\n> carry on\n\n────────\n> \n────────\n"), nil},
		{"a suggestion under the API error", told, screen("⏺ API Error: Connection dropped (ECONNRESET)\n\n────────\n> Try \"carry on where you stopped\"\n────────\n  ? for shortcuts\n"), nil},
		{"a banner above the API error", told, screen("╭────────╮\n│ Welcome │\n╰────────╯\n⏺ API Error: Connection dropped (ECONNRESET)\n\n────────\n> \n────────\n"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitSetup(t, stub, movedWaitTold, tc.files)
			f.write(t, map[string]string{"on/herdr agent prompt": `printf '%s' "$4" > "$R/sent"; ` + movedWaitWorking})
			if tc.args == nil {
				tc.args = []string{"findings", "FILE"}
			}
			args := []string{"tell", "s1"}
			for _, a := range tc.args {
				args = append(args, strings.Replace(a, "FILE", f.root+"/findings.md", 1))
			}
			code, out, errs := f.run(t, nil, args...)
			sent := f.read("sent")
			switch tc.want {
			case told:
				if code != 0 || out != told+"\n" || !strings.HasPrefix(sent, "From the conductor:") || !strings.Contains(sent, "- a finding") {
					t.Errorf("exit %d, %q, sent %q; want the findings sent; stderr %q", code, out, sent, errs)
				}
			case queued:
				if code != 0 || out != queued+"\n" || sent != "" {
					t.Errorf("exit %d, %q, sent %q; want them queued; stderr %q", code, out, sent, errs)
				}
			default:
				if strings.HasPrefix(tc.want, "queued: ") {
					if code != 0 || !strings.HasPrefix(out, tc.want) || sent != "" {
						t.Errorf("exit %d, %q, sent %q; want them queued with %q; stderr %q", code, out, sent, tc.want, errs)
					}
				} else if code != 1 || !strings.Contains(errs, tc.want) || sent != "" {
					t.Errorf("exit %d, stderr %q, sent %q; want it refused with %q", code, errs, sent, tc.want)
				}
			}
			if left := movedWaitGlob(f.root + "/tmp/*"); len(left) != 0 {
				t.Errorf("the tell left %q", left)
			}
		})
	}
}

// A check an earlier tell left, looking again once herdr gives its builder no state, sends nothing and
// keeps the tell queued. If the check takes no state for idle, this goes red.
func TestMovedWaitTellCheckReadsNoState(t *testing.T) {
	t.Parallel()
	f := movedWaitSetup(t, movedWaitStubFile(t), movedWaitTold, map[string]string{"claude.json": movedWaitSessions("sess=busy")})
	code, out, errs, rest := f.start(t, nil, "tell", "s1", "findings", f.root+"/findings.md")
	if code != 0 || !strings.HasPrefix(out, "queued: s1 (busy)") {
		t.Fatalf("exit %d, %q, stderr %q; want the tell queued", code, out, errs)
	}
	f.write(t, map[string]string{"proj/.swarm/agents.tsv": "2026-10-15\tcode\ts1\tcodex\tgpt\thigh\t-\n", "agents.json": movedWaitAgents("s1  w:1")})
	if code, out, errs, _ := f.start(t, nil, "tell", "s1", "nudge", f.root+"/findings.md"); code != 0 || !strings.HasPrefix(out, "queued: s1 (no state); ") {
		t.Errorf("the tell with no state exited %d, %q, stderr %q; want it queued", code, out, errs)
	}
	// Two more looks: the one under way may have read the state before it went.
	for looks, last, until := 0, f.read("proj/.swarm/tells/s1.later"), time.Now().Add(movedWaitAtOnce); looks < 2; time.Sleep(20 * time.Millisecond) {
		if now := f.read("proj/.swarm/tells/s1.later"); now != last && now != "" {
			looks, last = looks+1, now
		}
		if time.Now().After(until) {
			t.Fatal("the check looks no more")
		}
	}
	if f.read("proj/.swarm/tells/s1.findings") == "" || f.calls("herdr agent prompt") != 0 {
		t.Errorf("the tell is no longer queued, or was sent: %s", f.read("calls"))
	}
	rest()
}

// movedWaitGoal is s1's prompts with goal on: a prompt that is no /goal makes its session what after
// holds; a /goal is kept in goal with the session's state then, and puts set's goal in its log.
const movedWaitGoal = `case "$4" in
  "/goal "*) printf '%s' "$4" > "$R/goal"; cp "$R/claude.json" "$R/goal.state"; . "$R/set" ;;
  *) echo "$4" > "$R/sent"; cp "$R/after" "$R/claude.json" ;;
esac
`

// With goal on, a findings tell sends the findings, then the /goal into the turn they started, and ends
// once the session's log shows it set since. A session that waits on a prompt or never reads busy gets no
// /goal, and an older entry or the goal on the pane alone is no goal set: each fails the tell, which says
// the findings were delivered. Each counts one round. A nudge, a resume, or goal off sends no /goal. If
// tell loses the goal's state read, its log or its kind, a case goes red.
func TestMovedWaitTellGoal(t *testing.T) {
	t.Parallel()
	const reply = "When CI is green, reply with the PR URL, what changed in three lines, and the codex findings and the mutation, then stay open: the conductor may send review findings to fix on the same PR."
	entry := func(at string) string {
		return `c=$(printf '%s' "${4#/goal }" | sed 's/\\/\\\\/g; s/"/\\"/g')
printf '{"type":"attachment","timestamp":"%s","attachment":{"type":"goal_status","met":false,"sentinel":true,"condition":"%s"}}\n' ` + at + ` "$c" >> "$R/projects/p/sess.jsonl"`
	}
	set, stale, pane := entry("2099-01-01T00:00:00.000Z"), entry("2020-01-01T00:00:00.000Z"), `printf 'Goal set: %s\n' "${4#/goal }" > "$R/screen"`
	busy, idle, waiting := movedWaitSessions("sess=busy"), movedWaitSessions("sess=idle"), movedWaitSessions("sess=waiting:permission prompt")
	const noGoal, notBusy = "the findings were delivered, but its session log shows no goal set", "the findings were delivered, but its session did not read busy"
	const working = `{"type":"assistant","timestamp":"2099-01-01T00:00:00.000Z","message":{"model":"m","content":[]}}` + "\n"
	stub := movedWaitStubFile(t)
	for _, tc := range []struct {
		name, kind, config, after, set, log, ms string
		fails                                   string // "" for a tell that ends 0
		goal                                    bool   // a /goal is sent
	}{
		{"set", "findings", "goal = 4\n", busy, set, "", "40000", "", true},
		{"only an older entry", "findings", "goal = 4\n", busy, stale, "", "1000", noGoal, true},
		{"only on the pane", "findings", "goal = 4\n", busy, pane, "", "1000", noGoal, true},
		{"waiting on a prompt", "findings", "goal = 4\n", waiting, set, "", "120000", "the findings were delivered, but its builder is waiting on permission prompt, so no /goal was sent", false},
		{"still idle", "findings", "goal = 4\n", idle, set, "", "1000", notBusy, false},
		{"idle with work since", "findings", "goal = 4\n", idle, set, working, "1000", notBusy, false},
		{"a nudge", "nudge", "goal = 4\n", busy, set, "", "40000", "", false},
		{"a resume", "resume", "goal = 4\n", busy, set, "", "40000", "", false},
		{"goal off", "findings", "", busy, set, "", "40000", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := movedWaitSetup(t, stub, movedWaitTold, map[string]string{"proj/.claude/swarm/config": tc.config, "after": tc.after, "set": tc.set,
				"projects/p/sess.jsonl": tc.log, "on/herdr agent prompt": movedWaitGoal + movedWaitWorking})
			code, _, errs := f.run(t, []string{"SWARM_PROMPT_TIMEOUT_MS=" + tc.ms}, "tell", "s1", tc.kind, f.root+"/findings.md")
			if (code == 0) != (tc.fails == "") || tc.fails != "" && (!strings.Contains(errs, "s1: "+tc.fails) || !strings.Contains(errs, "do not send them again")) {
				t.Errorf("exit %d, stderr %q; want %q", code, errs, tc.fails)
			}
			goal := f.read("goal")
			if !strings.HasPrefix(f.read("sent"), "From the conductor:") || (goal != "") != tc.goal {
				t.Errorf("it sent %q, then the goal %q; want a goal: %v", f.read("sent"), goal, tc.goal)
			}
			for _, want := range []string{"the conductor's review findings, sent to you just before this goal, are addressed (each fixed, or declined with a reason in your reply) and you have replied", reply, "or stop after 4 more turns"} {
				if tc.goal && !strings.Contains(goal, want) {
					t.Errorf("the goal %q does not say %q", goal, want)
				}
			}
			if tc.goal && f.read("goal.state") != busy {
				t.Errorf("the /goal went to a session that reads %q", f.read("goal.state"))
			}
			if tc.kind != "findings" || tc.config == "" {
				return
			}
			var events []string
			for line := range strings.Lines(f.read("proj/.swarm/events.tsv")) {
				v := strings.Split(strings.TrimSpace(line), "\t")
				events = append(events, v[1]+" "+v[2]+" "+tellVersion.ReplaceAllString(v[4], ""))
			}
			want := []string{"tell:findings s1 ok ~~ round=1 verdict=findings"}
			if tc.fails != "" {
				want = append(want, "tell:findings s1 s1: "+tc.fails)
			}
			if !slices.EqualFunc(events, want, strings.HasPrefix) || strings.Contains(slices.Concat(events, []string{""})[len(want)-1], "~~") != (tc.fails == "") {
				t.Errorf("events.tsv holds %q, want each to start as %q, the round on the first alone", events, want)
			}
		})
	}
	// A second tell sent at once: the first one's entry, moments old, is not the second one's goal set.
	t.Run("the goal the tell before it set", func(t *testing.T) {
		t.Parallel()
		now := entry(`"$(perl -MTime::HiRes=time -MPOSIX=strftime -e '$t = time; printf "%s.%03dZ", strftime("%Y-%m-%dT%H:%M:%S", gmtime $t), ($t - int $t) * 1000')"`)
		f := movedWaitSetup(t, stub, movedWaitTold, map[string]string{"proj/.claude/swarm/config": "goal = 4\n", "after": busy, "set": now,
			"projects/p/sess.jsonl": "", "on/herdr agent prompt": movedWaitGoal + movedWaitWorking})
		tell := func(ms string) (int, string) {
			code, _, errs := f.run(t, []string{"SWARM_PROMPT_TIMEOUT_MS=" + ms}, "tell", "s1", "findings", f.root+"/findings.md")
			return code, errs
		}
		if code, errs := tell("40000"); code != 0 {
			t.Fatalf("the first tell: exit %d, stderr %q", code, errs)
		}
		f.write(t, map[string]string{"claude.json": idle, "set": pane})
		if code, errs := tell("1000"); code == 0 || !strings.Contains(errs, "s1: "+noGoal) {
			t.Errorf("the second tell: exit %d, stderr %q; want %q", code, errs, noGoal)
		}
	})
}

// tell note appends to a busy conductor's inbox, prompts nothing and logs tell:note; it refuses a
// builder, a conductor this project never started and an unknown kind, and writes no inbox; the note to that
// conductor goes to the lead instead. If the note
// goes to the pane or another file, or a refusal writes one, this goes red.
func TestMovedWaitTellNote(t *testing.T) {
	t.Parallel()
	f := movedWaitSetup(t, movedWaitStubFile(t), movedWaitTold, map[string]string{"n1": "first note\n", "n2": "second note\n"})
	const inbox = "proj/.swarm/inbox/conduct-e.md"
	for _, note := range []string{"n1", "n2"} {
		if code, out, errs := f.run(t, nil, "tell", "conduct-e", "note", f.root+"/"+note); code != 0 || !strings.Contains(out, "noted conduct-e") {
			t.Errorf("the note %s exited %d, %q, stderr %q", note, code, out, errs)
		}
	}
	var notes []string
	for line := range strings.Lines(f.read(inbox)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "From the lead") {
			notes = append(notes, line)
		}
	}
	if want := []string{"first note", "second note"}; !slices.Equal(notes, want) || f.calls("herdr agent prompt") != 0 {
		t.Errorf("the inbox holds %q, want %q and no prompt:\n%s", notes, want, f.read("calls"))
	}
	ok := regexp.MustCompile(`(?m)\ttell:note\tconduct-e\t\S+\tok( |$)`)
	if n := len(ok.FindAllString(f.read("proj/.swarm/events.tsv"), -1)); n != 2 {
		t.Errorf("events.tsv holds %d ok tell:note lines, want 2", n)
	}
	f.write(t, map[string]string{"proj/.swarm/inbox": "-", "proj/.swarm/events.tsv": "-"})
	for _, c := range [][3]string{{"s1", "note", "a note goes only to a conductor"}, {"conduct-zz", "note", "could not reach conduct-zz"},
		{"conduct-e", "bogus", "findings, nudge or resume, not 'bogus' (or note, to a conductor)"}} {
		code, _, errs := f.run(t, nil, "tell", c[0], c[1], f.root+"/n1")
		if left := movedWaitGlob(f.proj + "/.swarm/inbox/conduct-*"); code != 1 || !strings.Contains(errs, c[2]) || len(left) != 0 {
			t.Errorf("tell %s %s: exit %d, stderr %q, inboxes %q; want 1, %q and none", c[0], c[1], code, errs, left, c[2])
		}
	}
	if lead := movedWaitGlob(f.proj + "/.swarm/inbox/to-lead-*"); len(lead) != 1 || !strings.Contains(lead[0], "/to-lead-conduct-zz-") {
		t.Errorf("the lead has %q, want the note to conduct-zz alone", lead)
	}
	if ev := f.read("proj/.swarm/events.tsv"); regexp.MustCompile(`\tok( |\n)`).MatchString(ev) {
		t.Errorf("a refused tell logged ok: %q", ev)
	}
}
