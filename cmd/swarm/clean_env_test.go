package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/startenv"
)

// cleanEnvHerdr is herdr for the entry: a pane run always typed, and a wait that gives wait.
type cleanEnvHerdr struct {
	iface.Panes
	wait  iface.HerdrCall
	calls []string
}

func (h *cleanEnvHerdr) PaneRun(pane, line string) iface.HerdrCall {
	h.calls = append(h.calls, "run "+pane)
	return iface.HerdrCall{}
}

func (h *cleanEnvHerdr) PaneWaitOutput(pane, match string, _ time.Duration) iface.HerdrCall {
	h.calls = append(h.calls, "wait "+pane+" "+match)
	return h.wait
}

// cleanEnvTestRun runs the entry with args over h, in a project under a new temp folder, and gives its
// exit code, stdout, stderr and the project.
func cleanEnvTestRun(t *testing.T, h *cleanEnvHerdr, environ []string, args ...string) (int, string, string, string) {
	t.Helper()
	p := t.TempDir()
	var out, errs strings.Builder
	c := &call{args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}, frame: frame{project: p}}
	d := startenv.Deps{Store: store.Files{}, Shells: h, Panes: h, Nap: func(float64) {}}
	return cleanEnvCmd(c, d, environ), out.String(), errs.String(), p
}

// An argument the entry cannot take stops it with exitUsage and one line, before it makes a file or
// runs herdr: a name that is not one path element would have it remove a folder outside .swarm/zdotdir.
func TestCleanEnvRefusesArguments(t *testing.T) {
	for _, args := range [][]string{
		{"1", "w:1", "s"},
		{"1", "w:1", "s", "", "try", "x"},
		{"$$", "w:1", "s", ""},
		{"1", "w:1", "../../x", ""},
		{"1", "w:1", "..", ""},
		{"1", "w:1", "", ""},
		{"1", "w:1", "s", "", "close"},
	} {
		h := &cleanEnvHerdr{}
		code, out, errs, p := cleanEnvTestRun(t, h, nil, args...)
		entries, _ := os.ReadDir(p)
		if code != exitUsage || out != "" || !strings.HasPrefix(errs, "swarm: "+cleanEnvUsage) || strings.Count(errs, "\n") != 1 ||
			len(h.calls) != 0 || len(entries) != 0 {
			t.Errorf("%q: code %d, stdout %q, stderr %q, calls %q, files %d; want %d, one usage line, no call and no file",
				args, code, out, errs, h.calls, len(entries), exitUsage)
		}
	}
}

// Try mode prints the reason and exits 0; keep mode dies with it, exit 1; a shell that took the
// environment exits 0 and prints nothing. The marker names the pid given, and the wrapper execs
// cleanEnvShellVar's shell, or startenv.DefaultShell when that is empty.
func TestCleanEnvModes(t *testing.T) {
	const why = "s: the pane's shell did not take the agent's environment: no match"
	miss := iface.HerdrCall{Stderr: "no match\n", Exit: 1, Err: os.ErrDeadlineExceeded}
	for _, tc := range []struct {
		name, mode string
		wait       iface.HerdrCall
		code       int
		out, errs  string
	}{
		{"taken", "", iface.HerdrCall{}, 0, "", ""},
		{"try", startenv.Try, miss, 0, why + "\n", ""},
		{"keep", startenv.Keep, miss, 1, "", "swarm: " + why + "\n"},
	} {
		h := &cleanEnvHerdr{wait: tc.wait}
		code, out, errs, _ := cleanEnvTestRun(t, h, nil, "77", "w:1", "s", "", tc.mode)
		if code != tc.code || out != tc.out || errs != tc.errs || strings.Join(h.calls, "|") != "run w:1|wait w:1 "+startenv.EnvReady+" 77.1" {
			t.Errorf("%s: code %d, stdout %q, stderr %q, calls %q; want %d, %q, %q", tc.name, code, out, errs, h.calls, tc.code, tc.out, tc.errs)
		}
	}
	for env, want := range map[string]string{cleanEnvShellVar + "=/bin/sh -x": "/bin/sh -x", cleanEnvShellVar + "=": startenv.DefaultShell} {
		if got := cleanEnvShell([]string{"A=1", env}); got != want {
			t.Errorf("cleanEnvShell with %q: %q, want %q", env, got, want)
		}
	}
	if got := cleanEnvShell(nil); got != startenv.DefaultShell {
		t.Errorf("cleanEnvShell with none: %q, want %q", got, startenv.DefaultShell)
	}
}
