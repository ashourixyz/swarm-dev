package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// paneCheckStopped is a screen whose last turn ended on an API error, and paneCheckStoppedLine,
// paneCheckStoppedID and paneCheckStoppedSum what awk and cksum gave for it.
const (
	paneCheckStopped     = "> build it\n⏺ Running the tests.\n⏺ API Error: 529 Overloaded\n"
	paneCheckStoppedLine = "3\tapi-error\t1\tAPI Error: 529 Overloaded\n"
	paneCheckStoppedID   = "1449776068-64/1854915226-25"
	paneCheckStoppedSum  = "139648835 63"
)

// paneCheckStub is a herdr that logs each call, prints the screen beside it for agent read, after the
// seconds in the file slow, slept by a child whose pid it adds to the file children, and lists agent s in w:7 with the status in the file status.
const paneCheckStub = `#!/bin/sh
d="$(dirname "$0")"
echo "$*" >> "$d/calls"
case "$1 $2" in
  "agent read") if [ -f "$d/slow" ]; then sleep "$(cat "$d/slow")" & echo $! >> "$d/children"; wait; fi; cat "$d/screen" ;;
  "agent list") printf '{"result":{"agents":[{"name":"s","pane_id":"w:7","agent_status":"%s"}]}}\n' "$(cat "$d/status")" ;;
  *) exit 1 ;;
esac
`

// paneCheckRig is a project whose builder s runs in w:7 under paneCheckStub.
type paneCheckRig struct {
	t            *testing.T
	project, bin string
}

func paneCheckMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newPaneCheckRig(t *testing.T) paneCheckRig {
	t.Helper()
	r := paneCheckRig{t: t, project: t.TempDir(), bin: t.TempDir()}
	paneCheckMust(t, os.MkdirAll(r.project+"/.swarm/state", 0o755))
	paneCheckMust(t, os.WriteFile(r.project+"/.swarm/state/t", []byte("w:7 s\n"), 0o644))
	paneCheckMust(t, os.WriteFile(r.project+"/.swarm/agents.tsv", []byte("2026-12-01\tcode\ts\tclaude\topus\thigh\tsess-s\n"), 0o644))
	paneCheckMust(t, os.WriteFile(r.bin+"/herdr", []byte(paneCheckStub), 0o755))
	r.put("screen", paneCheckStopped)
	r.put("status", "idle")
	t.Setenv("PATH", r.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HERDR_PANE_ID", "")
	for _, name := range []string{nextArmsAgentsEnv, envReportEnd, envReportSkip, waitEnvStarted} {
		t.Setenv(name, "") // so the test's end puts the caller's back
		paneCheckMust(t, os.Unsetenv(name))
	}
	return r
}

// put writes text to the file name beside the stub.
func (r paneCheckRig) put(name, text string) {
	r.t.Helper()
	paneCheckMust(r.t, os.WriteFile(filepath.Join(r.bin, name), []byte(text), 0o644))
}

// read is the text of path, "" with no file.
func (r paneCheckRig) read(path string) string {
	r.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		r.t.Fatal(err)
	}
	return string(b)
}

// run runs args with the project's frame.
func (r paneCheckRig) run(args ...string) result {
	r.t.Helper()
	return runFixture(r.t, r.frame(), "", args...)
}

// frame is the project's frame, as binary_run hands it over.
func (r paneCheckRig) frame() []string {
	return []string{
		"SWARMDEV_HOME=" + r.project, "SWARMDEV_PROJECT=" + r.project, "SWARMDEV_BOARD=" + r.project + "/docs",
		"SWARMDEV_AGENTS_LOG=" + r.project + "/.swarm/agents.tsv", "SWARMDEV_BUILDER_ROLES=code docs",
		"SWARMDEV_AGENT_NAME_MAX=32", "SWARMDEV_STATE_DIR=" + r.project + "/.swarm/state",
		"SWARMDEV_PANE_DIR=" + r.project + "/.swarm/panes",
	}
}

// childGone fails the test unless the child of the stub's slow read ends soon after the read was cut.
func (r paneCheckRig) childGone() {
	r.t.Helper()
	pid, err := strconv.Atoi(strings.TrimSpace(r.read(r.bin + "/children")))
	paneCheckMust(r.t, err)
	for end := time.Now().Add(paneCheckBound); syscall.Kill(pid, 0) == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			r.t.Errorf("herdr's child %d still ran after the cut", pid)
			return
		}
	}
}

// want fails the test unless got exited code with stdout and nothing on stderr.
func (r paneCheckRig) want(what string, got result, code int, stdout string) {
	r.t.Helper()
	if got.code != code || got.stdout != stdout || got.stderr != "" {
		r.t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q and nothing", what, got.code, got.stdout, got.stderr, code, stdout)
	}
}

// If _pane-check printed its three fields in another order, lost an empty one, dropped
// SWARM_WAIT_STARTED, <sum>, <seen> or <seen sum>, or wired the record, the incident or its fields
// elsewhere than pane_check put them, a step here goes red.
func TestPaneCheckEntry(t *testing.T) {
	r := newPaneCheckRig(t)
	record, log := r.project+"/.swarm/panes/s", r.project+"/.swarm/events.tsv"
	t.Setenv(waitEnvStarted, "1000")
	r.want("a stop on the pane wait resumed from", r.run("_pane-check", "s", "w:7", paneCheckStoppedSum), 0, "\t1000\t\n")
	if got := r.read(log); got != "" {
		t.Errorf("the resumed pane logged %q, want nothing", got)
	}
	r.want("a new stop", r.run("_pane-check", "s", "w:7"), 0, "api-error\t1000\tAPI Error: 529 Overloaded\n")
	if got, want := r.read(record), paneCheckStoppedSum+"\t1000\t"+paneCheckStoppedID+"\n"; got != want {
		t.Errorf("the record is %q, want %q", got, want)
	}
	_, line, _ := strings.Cut(r.read(log), "\t")
	if want := "incident\ts\t-\tapi-error: API Error: 529 Overloaded ~~ slug=s role=code\n"; line != want {
		t.Errorf("the incident is %q, want %q after its time", line, want)
	}
	r.want("the poll loop's clock", r.run("_pane-check", "s", "w:7", "", "2000", paneCheckStoppedSum), 0,
		"api-error\t2000\tAPI Error: 529 Overloaded\n")
	if n := strings.Count(r.read(log), "\n"); n != 1 {
		t.Errorf("the same stop logged %d incidents, want 1", n)
	}
	r.put("screen", "")
	r.want("an empty read", r.run("_pane-check", "s", "w:7"), 0, "\t\t\n")
}

// If _stop-kind printed an auto-denied stop, one of an agent herdr reads working, or gave exit 0 with
// no stop, or logged or recorded the stop it reads, this goes red.
func TestPaneCheckStopKindEntry(t *testing.T) {
	r := newPaneCheckRig(t)
	for _, c := range []struct{ name, screen, status, stdout string }{
		{"an API error", paneCheckStopped, "done", "api-error\n"},
		{"a model error", "⏺ API Error: 404 model_not_found\n", "idle", "model-error\n"},
		{"a working agent", paneCheckStopped, "working", ""},
		{"a denial", "  ⎿  Error: Permission for this action was denied by the Claude Code auto mode classifier.\n", "idle", ""},
		{"no stop", "⏺ Done.\n", "idle", ""},
	} {
		r.put("screen", c.screen)
		r.put("status", c.status)
		code := 0
		if c.stdout == "" {
			code = paneCheckNone
		}
		r.want(c.name, r.run("_stop-kind", "s", "w:7"), code, c.stdout)
	}
	for _, f := range []string{"events.tsv", "panes"} {
		if _, err := os.Stat(r.project + "/.swarm/" + f); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("_stop-kind left .swarm/%s (%v)", f, err)
		}
	}
}

// If the entries read herdr's list in a report that handed them one, took a failed list for herdr's,
// read a pane past the report's deadline, cut one without naming it in the skip file, or left what herdr
// started running at the cut, this goes red.
func TestPaneCheckUnderAReport(t *testing.T) {
	r := newPaneCheckRig(t)
	list, skip := r.bin+"/list", r.bin+"/skip"
	r.put("list", `{"result":{"agents":[{"name":"s","pane_id":"w:7","agent_status":"working"}]}}`)
	end := func(in time.Duration) string {
		return strconv.FormatFloat(float64(time.Now().Add(in).UnixMilli())/1000, 'f', 3, 64)
	}
	t.Setenv(envReportSkip, skip)
	t.Setenv(envReportEnd, end(time.Minute))
	t.Setenv(nextArmsAgentsEnv, list)
	r.want("the report's list says working", r.run("_stop-kind", "s", "w:7"), paneCheckNone, "")
	t.Setenv(nextArmsAgentsEnv, "")
	r.want("the report's list failed", r.run("_stop-kind", "s", "w:7"), paneCheckNone, "")
	if got := r.read(r.bin + "/calls"); strings.Contains(got, "agent list") || r.read(skip) != "" {
		t.Errorf("herdr's calls are %q and the skip file %q; want no agent list and no cut", got, r.read(skip))
	}
	r.put("slow", "30")
	t.Setenv(envReportEnd, end(time.Second))
	start := time.Now()
	r.want("a read the deadline cuts", r.run("_pane-check", "s", "w:7"), 0, "\t\t\n")
	if took := time.Since(start); took >= paneCheckBound {
		t.Errorf("the cut read took %s, want it cut at the report's deadline", took)
	}
	r.childGone()
	calls := r.read(r.bin + "/calls")
	r.want("a read due past the deadline", r.run("_pane-check", "s", "w:7"), 0, "\t\t\n")
	if got := r.read(r.bin + "/calls"); got != calls {
		t.Errorf("a read due past the deadline ran herdr: %q after %q", got, calls)
	}
	if got, want := r.read(skip), "herdr agent read\nherdr agent read\n"; got != want {
		t.Errorf("the skip file is %q, want %q", got, want)
	}
}

// If a TERM to the binary alone, while its pane read hangs, left herdr's child running or the pane's lock
// taken, or did not end the binary with 143, as bash's within did, this goes red.
func TestPaneCheckStoppedByATerm(t *testing.T) {
	r := newPaneCheckRig(t)
	r.put("slow", "60")
	cmd := exec.Command(os.Args[0], "_pane-check", "s", "w:7")
	cmd.Env = append(append(os.Environ(), runMainEnv+"=1"), r.frame()...)
	paneCheckMust(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	refsWaitFor(t, r.bin+"/children", "\n")
	start := time.Now()
	paneCheckMust(t, cmd.Process.Signal(syscall.SIGTERM))
	_ = cmd.Wait() // its exit is read from ProcessState
	if code, took := cmd.ProcessState.ExitCode(), time.Since(start); code != signalsExitBase+int(syscall.SIGTERM) || took >= paneCheckBound {
		t.Errorf("the binary ended %s after %s; want exit 143 before the read's own bound", cmd.ProcessState, took)
	}
	r.childGone()
	if _, err := os.Stat(r.project + "/.swarm/panes/s.lock"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stopped read left its lock (%v)", err)
	}
}

// call is a call over the project's frame, its stderr to errOut.
func (r paneCheckRig) call(errOut io.Writer) *call {
	return &call{stderr: errOut, store: store.Files{}, frame: frame{
		home: r.project, project: r.project, board: r.project + "/docs", agentsLog: r.project + "/.swarm/agents.tsv",
		builderRoles: "code docs", agentNameMax: "32",
		env: map[string]string{frameEnvStateDir: r.project + "/.swarm/state", frameEnvPaneDir: r.project + "/.swarm/panes"},
	}}
}

// If paneCheckAPIStopped took a denial, a working agent, a frame it cannot read or no pane as stopped on
// an API error, missed a model error, or read herdr with no pane, this goes red.
func TestPaneCheckAPIStopped(t *testing.T) {
	r := newPaneCheckRig(t)
	for _, c := range []struct {
		name, screen, status, pane, limit string
		want                              bool
	}{
		{"an API error", paneCheckStopped, "done", "w:7", "32", true},
		{"a model error", "⏺ API Error: 404 model_not_found\n", "idle", "w:7", "32", true},
		{"a working agent", paneCheckStopped, "working", "w:7", "32", false},
		{"a denial", "  ⎿  Error: Permission for this action was denied by the Claude Code auto mode classifier.\n", "idle", "w:7", "32", false},
		{"no stop", "⏺ Done.\n", "idle", "w:7", "32", false},
		{"a frame it cannot read", paneCheckStopped, "idle", "w:7", "", false},
		{"no pane", paneCheckStopped, "idle", "", "32", false},
	} {
		r.put("screen", c.screen)
		r.put("status", c.status)
		_ = os.Remove(r.bin + "/calls")
		var said bytes.Buffer
		run := r.call(&said)
		run.frame.agentNameMax = c.limit
		if got := paneCheckAPIStopped(run, 0, "s", c.pane); got != c.want || said.Len() != 0 {
			t.Errorf("%s: %v with stderr %q, want %v and nothing", c.name, got, said.String(), c.want)
		}
		if calls := r.read(r.bin + "/calls"); c.pane == "" && calls != "" {
			t.Errorf("%s: herdr was called: %q", c.name, calls)
		}
	}
}

// If the read ran past the bound tell gives it, or past the end of the call's own context, this goes red.
func TestPaneCheckAPIStoppedIsCut(t *testing.T) {
	r := newPaneCheckRig(t)
	r.put("slow", "60")
	start := time.Now()
	if paneCheckAPIStopped(r.call(io.Discard), time.Second, "s", "w:7") {
		t.Error("a read cut at its bound gave a stop")
	}
	if took := time.Since(start); took < time.Second || took >= paneCheckBound {
		t.Errorf("the read took %s, want it cut at 1s", took)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	run := r.call(io.Discard)
	run.ctx = ctx
	calls := r.read(r.bin + "/calls")
	if paneCheckAPIStopped(run, 0, "s", "w:7") || r.read(r.bin+"/calls") != calls {
		t.Error("a read under a context that had ended gave a stop or ran herdr")
	}
}

// If a TERM to a tell alone, while its read for an API stop hangs, left herdr's child running or did not
// end the tell with 143, this goes red.
func TestPaneCheckAPIStoppedByATerm(t *testing.T) {
	r := newPaneCheckRig(t)
	r.put("slow", "60")
	paneCheckMust(t, os.WriteFile(r.bin+"/claude", []byte("#!/bin/sh\necho '[{\"sessionId\":\"sess-s\",\"status\":\"busy\"}]'\n"), 0o755))
	r.put("msg", "carry on\n")
	cmd := exec.Command(os.Args[0], "_tell", "s", "nudge", r.bin+"/msg")
	cmd.Env = append(append(os.Environ(), runMainEnv+"=1", "SWARMDEV_RETIRED_LOG="+r.project+"/.swarm/retired.tsv",
		"SWARMDEV_CLAUDE_PROJECTS="+r.project+"/claude"), r.frame()...)
	paneCheckMust(t, cmd.Start())
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	refsWaitFor(t, r.bin+"/children", "\n")
	paneCheckMust(t, cmd.Process.Signal(syscall.SIGTERM))
	_ = cmd.Wait() // its exit is read from ProcessState
	if code := cmd.ProcessState.ExitCode(); code != signalsExitBase+int(syscall.SIGTERM) {
		t.Errorf("the tell ended %s; want exit 143", cmd.ProcessState)
	}
	r.childGone()
}

// If paneCheckIncident lost the slug= or role= agent_fields gives, dropped the slug its caller has, which a
// name of AGENT_NAME_MAX characters needs, or said nothing of a frame it cannot read, this goes red.
func TestPaneCheckIncident(t *testing.T) {
	r := newPaneCheckRig(t)
	long := strings.Repeat("b", 33)
	var said bytes.Buffer
	run := r.call(&said)
	paneCheckIncident(run, "s", "stale-blocked: x", "")
	paneCheckIncident(run, long, "idle-no-pr: y", long)
	var got []string
	for line := range strings.Lines(r.read(r.project + "/.swarm/events.tsv")) {
		_, rest, _ := strings.Cut(line, "\t")
		got = append(got, rest)
	}
	want := []string{"incident\ts\t-\tstale-blocked: x ~~ slug=s role=code\n", "incident\t" + long + "\t-\tidle-no-pr: y ~~ slug=" + long + "\n"}
	if !slices.Equal(got, want) || said.Len() != 0 {
		t.Errorf("the lines are %q with stderr %q, want %q and nothing", got, said.String(), want)
	}
	run.frame.agentNameMax = ""
	paneCheckIncident(run, "s", "stale-blocked: x", "")
	if !strings.HasPrefix(said.String(), "swarm: s's incident was not logged: ") || strings.Count(r.read(r.project+"/.swarm/events.tsv"), "\n") != 2 {
		t.Errorf("with a frame it cannot read, stderr is %q; want the incident named and no line", said.String())
	}
}

// paneCheckBounds is a runner that gives nothing and keeps the bounds it was given.
type paneCheckBounds struct {
	iface.AgentRunner
	bounds *[]time.Duration
}

func (p paneCheckBounds) ReadPane(_ string, bound time.Duration) (string, bool, error) {
	*p.bounds = append(*p.bounds, bound)
	return "", true, io.EOF
}

func (p paneCheckBounds) Agents(bound time.Duration) ([]byte, error) {
	*p.bounds = append(*p.bounds, bound)
	return nil, io.EOF
}

// If a call outside a report lost its bound, or the bound were no longer the wait's 10 s for a herdr
// call, this goes red.
func TestPaneCheckBoundOutsideAReport(t *testing.T) {
	var got []time.Duration
	h := paneCheckReport{AgentRunner: paneCheckBounds{bounds: &got}}
	_, _, _ = h.ReadPane("w:7", paneCheckBound)
	_, _ = h.Agents(paneCheckBound)
	for _, b := range got {
		if b != 10*time.Second {
			t.Errorf("a herdr call's bound is %s, want 10s", b)
		}
	}
	if len(got) != 2 {
		t.Errorf("%d calls reached herdr, want 2", len(got))
	}
}

// If _pane-stop's line or _stop-id's id were not pane_stop's and stop_id's, or either took a line the
// text does not hold, this goes red.
func TestPaneStopAndStopIDEntries(t *testing.T) {
	const line = "API Error: 529 Overloaded"
	for _, c := range []struct {
		name, stdin string
		args        []string
		code        int
		stdout      string
	}{
		{"a stop", paneCheckStopped, []string{"_pane-stop"}, 0, paneCheckStoppedLine},
		{"no stop", "⏺ Done.\n", []string{"_pane-stop"}, 0, ""},
		{"an empty screen", "", []string{"_pane-stop"}, 0, ""},
		{"the stop's id", paneCheckStopped, []string{"_stop-id", "3", "1", line}, 0, paneCheckStoppedID + "\n"},
		{"an id with no prompt", paneCheckStopped, []string{"_stop-id", "3", "0", line}, 0, "-/1854915226-25\n"},
	} {
		got := runFixture(t, nil, c.stdin, c.args...)
		if got.code != c.code || got.stdout != c.stdout || got.stderr != "" {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q and nothing", c.name, got.code, got.stdout, got.stderr, c.code, c.stdout)
		}
	}
}

// If bad arguments ran a read, exited other than exitUsage or said nothing, this goes red: a bash
// caller reads a failed entry as no stop, so only the line says why.
func TestPaneCheckRefusals(t *testing.T) {
	r := newPaneCheckRig(t)
	for _, c := range []struct {
		args    []string
		started string
		says    string
	}{
		{[]string{"_pane-check", "s"}, "", "_pane-check takes <name> <pane>"},
		{[]string{"_pane-check", "s", "w:7", "", "", "", "x"}, "", "and was given 6 argument(s)"},
		{[]string{"_pane-check", "s", "w:7", "", "soon", "1 2"}, "", `<seen> is "soon", not epoch seconds`},
		{[]string{"_pane-check", "s", "w:7"}, "-5", `SWARM_WAIT_STARTED is "-5", not epoch seconds`},
		{[]string{"_stop-kind", "s"}, "", "_stop-kind takes <name> <pane>"},
		{[]string{"_pane-stop", "x"}, "", "_pane-stop takes no argument"},
		{[]string{"_stop-id", "3", "1"}, "", "_stop-id takes <n> <prompt> <line>"},
		{[]string{"_stop-id", "2", "0", "x"}, "", "name no stop in a text of 1 line(s)"},
		{[]string{"_stop-id", "1", "1", "x"}, "", "name no stop in a text of 1 line(s)"},
		{[]string{"_stop-id", "1", "-1", "x"}, "", "name no stop in a text of 1 line(s)"},
		{[]string{"_stop-id", "one", "0", "x"}, "", "name no stop in a text of 1 line(s)"},
	} {
		t.Setenv(waitEnvStarted, c.started)
		got := r.run(c.args...)
		if got.code != exitUsage || got.stdout != "" || !strings.Contains(got.stderr, c.says) {
			t.Errorf("%q: code %d, stdout %q, stderr %q; want %d, nothing and %q", c.args, got.code, got.stdout, got.stderr, exitUsage, c.says)
		}
	}
	if got := r.read(r.bin + "/calls"); got != "" {
		t.Errorf("a refused run called herdr: %q", got)
	}
}
