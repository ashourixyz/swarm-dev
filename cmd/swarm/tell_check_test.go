package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// tellCheckTestBound is how long one run of an entry may take before the test kills it and fails.
const tellCheckTestBound = 60 * time.Second

// tellCheckTestList is herdr's agent list with build-x idle in pane w1:p2.
const tellCheckTestList = `{"result":{"agents":[{"name":"build-x","pane_id":"w1:p2","agent_status":"idle"}]}}`

// tellCheckTestMust stops the test on err, saying what failed.
func tellCheckTestMust(t *testing.T, err error, what string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

// tellCheckTestGone fails the test when path is still there.
func tellCheckTestGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is left (%v)", path, err)
	}
}

// tellCheckTestWorld is one project with a queue, a plugin root whose bin/swarm.sh is a stub, and a
// folder of stubs (herdr, claude) put first on PATH.
type tellCheckTestWorld struct {
	project, home, queue string
	env                  []string
}

// tellCheckTestSetup makes a world whose swarm.sh is swarm, with build-x's tab record naming pane
// w1:p2, herdr listing it idle and claude answering nothing, so read_state reads herdr:idle.
func tellCheckTestSetup(t *testing.T, swarm string) tellCheckTestWorld {
	t.Helper()
	root := t.TempDir()
	w := tellCheckTestWorld{project: filepath.Join(root, "proj"), home: filepath.Join(root, "plugin")}
	w.queue = filepath.Join(w.project, ".swarm", "tells")
	stubs := filepath.Join(root, "stubs")
	for _, d := range []string{w.queue, filepath.Join(w.project, ".swarm", "state"), filepath.Join(w.home, "bin"), stubs} {
		tellCheckTestMust(t, os.MkdirAll(d, 0o755), "a folder")
	}
	tellCheckTestMust(t, os.WriteFile(filepath.Join(w.project, ".swarm", "state", "tab"), []byte("w1:p2 build-x\n"), 0o600), "the tab record")
	writeExecutable(t, filepath.Join(w.home, "bin", "swarm.sh"), swarm)
	writeExecutable(t, filepath.Join(stubs, "herdr"), "#!/bin/sh\n[ \"$1 $2\" = 'agent list' ] || exit 1\necho '"+tellCheckTestList+"'\n")
	writeExecutable(t, filepath.Join(stubs, "claude"), "#!/bin/sh\nexit 1\n")
	over := map[string]string{
		"PATH":             stubs + ":/usr/bin:/bin",
		envHome:            w.home,
		"SWARMDEV_PROJECT": w.project, "SWARMDEV_BOARD": filepath.Join(w.project, "docs"),
		"SWARMDEV_CLAUDE_PROJECTS": filepath.Join(root, "projects"),
		"SWARMDEV_AGENTS_LOG":      filepath.Join(w.project, ".swarm", "agents.tsv"),
		"SWARMDEV_EVENTS_LOG":      filepath.Join(w.project, ".swarm", "events.tsv"),
		"SWARMDEV_STATE_DIR":       filepath.Join(w.project, ".swarm", "state"),
		"SWARMDEV_PANE_DIR":        filepath.Join(w.project, ".swarm", "panes"),
		"SWARMDEV_RETIRED_LOG":     filepath.Join(w.project, ".swarm", "retired.tsv"),
	}
	for _, kv := range handoff("", "") {
		name, _, _ := strings.Cut(kv, "=")
		if v, ok := over[name]; ok {
			kv = name + "=" + v
		}
		w.env = append(w.env, kv)
	}
	w.env = append(w.env, "SWARM_NOTE_WAKE_SECS=0.05", "SWARM_TELL_QUEUED=stale")
	return w
}

// queue writes build-x's queued nudge for pane w1:p2 from lead, and the .later of a check whose token
// is tok.
func (w tellCheckTestWorld) queueNudge(t *testing.T, tok string) {
	t.Helper()
	tellCheckTestMust(t, os.WriteFile(filepath.Join(w.queue, "build-x.nudge"), []byte("x w1:p2 lead 1700000000000000000\nthe brief\n"), 0o600), "the queued tell")
	tellCheckTestMust(t, os.WriteFile(filepath.Join(w.queue, "build-x.later"), []byte("1 "+tok+" -\n"), 0o600), "the .later")
}

// run runs the binary as the command with args in w, killed past tellCheckTestBound, and gives its exit
// code, stdout and stderr.
func (w tellCheckTestWorld) run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), tellCheckTestBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], args...)
	// The session's own SWARM_ and HERDR_ names (its project, its pane) stay out of the run.
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "SWARM") || strings.HasPrefix(kv, "HERDR_")
	})
	cmd.Env = append(append(base, runMainEnv+"=1"), w.env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("the run went past %v: stderr %q", tellCheckTestBound, stderr.String())
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	tellCheckTestMust(t, err, "the run")
	return 0, stdout.String(), stderr.String()
}

// tellCheckTestTell is a swarm.sh whose tell records its $0, arguments, SWARM_TELL_QUEUED, SWARM_PROJECT
// and the text it was given, then claims the tell on its way as tell_claim does, from the token at the
// end of SWARM_TELL_QUEUED, and exits 0.
const tellCheckTestTell = `#!/usr/bin/env bash
[[ "$1" == tell ]] || exit 1
{
  printf '0 [%s]\n' "$0"
  for a in "$@"; do printf 'arg [%s]\n' "$a"; done
  printf 'queued [%s]\n' "${SWARM_TELL_QUEUED-unset}"
  printf 'project [%s]\n' "${SWARM_PROJECT-unset}"
  printf 'body [%s]\n' "$(cat "$4")"
} >> "$(dirname "$0")/record"
q="${SWARM_PROJECT}/.swarm/tells"
mv "$q/build-x.nudge.sending.${SWARM_TELL_QUEUED##* }" "$q/build-x.nudge.claimed.${SWARM_TELL_QUEUED##* }" || exit 9
echo told
`

// If the check never sends a queued tell to an idle agent, refuses --herdr-wait, starts the child with
// other arguments, sets SWARM_TELL_QUEUED's pane, sender and token in another order or leaves the stale
// one, or leaves the tell, its temp files or the check's .later behind, this goes red.
func TestTellCheckDeliversOnceIdle(t *testing.T) {
	w := tellCheckTestSetup(t, tellCheckTestTell)
	w.queueNudge(t, "77.1")
	if code, _, stderr := w.run(t, tellCheckEntry, tellCheckWaitFlag, "1", "build-x", "77.1"); code != 0 {
		t.Fatalf("the check exited %d: %q", code, stderr)
	}
	record, err := os.ReadFile(filepath.Join(w.home, "bin", "record"))
	tellCheckTestMust(t, err, "the tell never ran")
	lines := strings.Split(strings.TrimRight(string(record), "\n"), "\n")
	if len(lines) != 8 {
		t.Fatalf("one tell's record is 8 lines; got %q", record)
	}
	body := strings.TrimSuffix(strings.TrimPrefix(lines[4], "arg ["), "]")
	want := []string{
		"0 [" + filepath.Join(w.home, "bin", "swarm.sh") + "]", "arg [tell]", "arg [x]", "arg [nudge]", lines[4],
		lines[5], "project [" + w.project + "]", "body [the brief]",
	}
	if !slices.Equal(lines, want) || filepath.Base(body) != "body" {
		t.Errorf("the tell's record:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if !regexp.MustCompile(`^queued \[w1:p2 lead [0-9]+\.[0-9]+\]$`).MatchString(lines[5]) {
		t.Errorf("SWARM_TELL_QUEUED is %q; want <pane> <from> <token>, w1:p2 lead <pid>.<n>", lines[5])
	}
	tellCheckTestGone(t, filepath.Dir(body))
	left, err := os.ReadDir(w.queue)
	tellCheckTestMust(t, err, "the queue")
	for _, e := range left {
		t.Errorf("the queue still holds %s", e.Name())
	}
}

// If the check stops reading a busy builder whose turn ended on an API error as idle, its tell is never
// sent, and this goes red at the run's bound.
func TestTellCheckDeliversOnAnAPIStop(t *testing.T) {
	w := tellCheckTestSetup(t, tellCheckTestTell)
	stubs := filepath.Join(filepath.Dir(w.home), "stubs")
	writeExecutable(t, filepath.Join(stubs, "herdr"), "#!/bin/sh\ncase \"$1 $2\" in\n  'agent list') echo '"+tellCheckTestList+
		"' ;;\n  'agent read') echo '⏺ API Error: 529 Overloaded' ;;\n  *) exit 1 ;;\nesac\n")
	writeExecutable(t, filepath.Join(stubs, "claude"), "#!/bin/sh\necho '[{\"sessionId\":\"sess-x\",\"status\":\"busy\"}]'\n")
	tellCheckTestMust(t, os.WriteFile(filepath.Join(w.project, ".swarm", "agents.tsv"),
		[]byte("2026-10-18\tcode\tbuild-x\tclaude\topus\thigh\tsess-x\n"), 0o600), "agents.tsv")
	w.queueNudge(t, "77.1")
	if code, _, stderr := w.run(t, tellCheckEntry, "build-x", "77.1"); code != 0 {
		t.Fatalf("the check exited %d: %q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(w.home, "bin", "record")); err != nil {
		t.Errorf("the check sent no tell: %v", err)
	}
}

// tellCheckTestRefused is a swarm.sh whose tell counts its runs and fails before it claims the tell,
// with two swarm: lines on stderr.
const tellCheckTestRefused = `#!/usr/bin/env bash
[[ "$1" == tell ]] || exit 1
echo run >> "$(dirname "$0")/record"
echo "swarm: an earlier line" >&2
echo "swarm: herdr refused the prompt" >&2
echo "a plain line" >&2
exit 1
`

// If the check hands a tell on before its third failed delivery, or after it, drops the child's last
// swarm: line from the why, or writes no undelivered line, text or event, this goes red.
func TestTellCheckHandsOnAfterThreeFailures(t *testing.T) {
	w := tellCheckTestSetup(t, tellCheckTestRefused)
	w.queueNudge(t, "77.2")
	if code, _, stderr := w.run(t, tellCheckEntry, "build-x", "77.2"); code != 0 {
		t.Fatalf("the check exited %d: %q", code, stderr)
	}
	record, err := os.ReadFile(filepath.Join(w.home, "bin", "record"))
	tellCheckTestMust(t, err, "the tell never ran")
	if string(record) != "run\nrun\nrun\n" {
		t.Errorf("the tell ran %q; want three runs", record)
	}
	why := "herdr refused the prompt; its delivery failed before sending it 3 times"
	files := map[string][]string{
		"build-x.nudge.undelivered":    {"tell undelivered: x nudge at ", " (" + why + "), exit: if it still applies, swarm.sh tell x nudge "},
		"build-x.nudge.undelivered.md": {"the brief\n"},
		"../events.tsv":                {"\ttell:nudge\tx\t", "undelivered: " + why},
	}
	for name, parts := range files {
		data, err := os.ReadFile(filepath.Join(w.queue, name))
		tellCheckTestMust(t, err, name)
		for _, p := range parts {
			if !strings.Contains(string(data), p) {
				t.Errorf("%s holds %q; want %q in it", name, data, p)
			}
		}
	}
	for _, gone := range []string{"build-x.nudge", "build-x.nudge.tries", "build-x.later"} {
		tellCheckTestGone(t, filepath.Join(w.queue, gone))
	}
}

// If _tell-strays prints the undelivered lines in another order than bash's glob, changes a byte of
// them, prints before it hands a stray on, or prints anything with none, this goes red.
func TestTellCheckStraysPrintAsBash(t *testing.T) {
	w := tellCheckTestSetup(t, tellCheckTestTell)
	if code, out, stderr := w.run(t, tellCheckStrays); code != 0 || out != "" {
		t.Errorf("with nothing undelivered: exit %d, stdout %q, stderr %q; want 0 and nothing", code, out, stderr)
	}
	files := map[string]string{
		"alpha.findings.undelivered": "tell undelivered: a findings (one)\n",
		"beta.nudge.undelivered":     "tell undelivered: b nudge (two, no newline)",
		"gamma.nudge":                "g w9:p9 lead 1700000000000000000\nthe stray's brief\n",
	}
	for name, text := range files {
		tellCheckTestMust(t, os.WriteFile(filepath.Join(w.queue, name), []byte(text), 0o600), name)
	}
	code, out, stderr := w.run(t, tellCheckStrays)
	if code != 0 {
		t.Fatalf("_tell-strays exited %d: %q", code, stderr)
	}
	bash, err := exec.Command("bash", "-c", `cat "$1"/*.undelivered`, "_", w.queue).Output()
	tellCheckTestMust(t, err, "bash's cat")
	if out != string(bash) {
		t.Errorf("_tell-strays printed:\n%q\nbash's cat prints:\n%q", out, bash)
	}
	head := files["alpha.findings.undelivered"] + files["beta.nudge.undelivered"] + "tell undelivered: g nudge at "
	stray := "(its queue's check has stopped (its process ended: a closed pane, a restart or a plugin update), so it was never sent)"
	if !strings.HasPrefix(out, head) || !strings.Contains(out, stray) {
		t.Errorf("_tell-strays printed %q; want alpha's, beta's, then the stray's line", out)
	}
	tellCheckTestGone(t, filepath.Join(w.queue, "gamma.nudge"))
}

// If the check runs with a name or token missing, or a --herdr-wait that is no whole number of seconds,
// in place of dying with 1 and its usage, this goes red.
func TestTellCheckUsage(t *testing.T) {
	w := tellCheckTestSetup(t, tellCheckTestTell)
	for _, args := range [][]string{{"build-x"}, {"", "tok"}, {tellCheckWaitFlag, "0", "build-x", "tok"}, {tellCheckWaitFlag, "x", "build-x", "tok"}, {tellCheckWaitFlag}} {
		code, _, stderr := w.run(t, append([]string{tellCheckEntry}, args...)...)
		if want := "swarm: " + tellCheckUsage + "\n"; code != 1 || stderr != want {
			t.Errorf("%q: exit %d, stderr %q; want 1, %q", args, code, stderr, want)
		}
	}
}
