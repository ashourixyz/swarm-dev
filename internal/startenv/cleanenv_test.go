package startenv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// cleanEnvFake is herdr for CleanEnv: each pane run takes the next of runs (exit 0 once they are
// spent), the wait gives wait, and a pane close fails with closeErr. It logs each call, and for each
// pane run the mode and text of the wrapper the line names.
type cleanEnvFake struct {
	iface.Panes // nil: CleanEnv calls PaneClose alone
	runs        []iface.HerdrCall
	wait        iface.HerdrCall
	closeErr    error
	log         []string
	wrappers    []string // "<mode> <text>" of each wrapper at its run
	naps        []float64
}

func (f *cleanEnvFake) PaneRun(pane, line string) iface.HerdrCall {
	f.log = append(f.log, "run "+pane+" "+line)
	file := line[strings.LastIndexByte(line, ' ')+1:]
	if st, err := os.Stat(file); err == nil {
		text, _ := os.ReadFile(file)
		f.wrappers = append(f.wrappers, st.Mode().Perm().String()+" "+string(text))
	}
	if len(f.runs) == 0 {
		return iface.HerdrCall{}
	}
	call := f.runs[0]
	f.runs = f.runs[1:]
	return call
}

func (f *cleanEnvFake) PaneWaitOutput(pane, match string, timeout time.Duration) iface.HerdrCall {
	f.log = append(f.log, fmt.Sprintf("wait %s %s %s", pane, match, timeout))
	return f.wait
}

func (f *cleanEnvFake) PaneClose(pane string, bound time.Duration) (string, string, error) {
	f.log = append(f.log, fmt.Sprintf("close %s %s", pane, bound))
	return "", "", f.closeErr
}

// cleanEnvRefused is a pane run herdr refused, as the start fixtures' stub refuses one.
var cleanEnvRefused = iface.HerdrCall{Stderr: `{"error":{"code":"pane_not_ready"}}` + "\n", Exit: 1, Err: errors.New("exit status 1")}

// cleanEnvTestRun runs CleanEnv for agent s-1 in pane w:1 of a project under a new temp folder, whose
// .swarm does not exist yet, and gives the project.
func cleanEnvTestRun(t *testing.T, f *cleanEnvFake, mode string) (string, string, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "proj")
	d := Deps{Store: store.Files{}, Shells: f, Panes: f, Nap: func(s float64) { f.naps = append(f.naps, s) }}
	s := Start{Pid: "42", Pane: "w:1", Name: "s-1", Names: "FX_TOKEN", Mode: mode, Project: p, Shell: "/bin/sh -f",
		Env: []string{"PATH=/usr/bin:/bin", "FX_TOKEN=fx", "SWARM_X=1"}}
	reason, err := CleanEnv(d, s)
	return p, reason, err
}

// TestCleanEnvTyped: a first run herdr takes and a marker seen give no reason and no error. The
// ZDOTDIR, and .swarm and .swarm/zdotdir it had to make, are 0700 and hold only the two files, each
// 0600 with its lists.txt line; the wrapper was 0600 with LaunchText's text when the line was typed,
// and is gone after; the wait is for try 1's marker, for EnvReadyWait; nothing naps or closes.
func TestCleanEnvTyped(t *testing.T) {
	f := &cleanEnvFake{}
	p, reason, err := cleanEnvTestRun(t, f, Close)
	if err != nil || reason != "" {
		t.Fatalf("CleanEnv: reason %q, error %v; want neither", reason, err)
	}
	lists, err := agentenv.Load()
	if err != nil {
		t.Fatal(err)
	}
	zdot, base := filepath.Join(p, ".swarm/zdotdir/s-1"), filepath.Join(p, ".swarm/launch/s-1")
	for _, dir := range []string{filepath.Join(p, ".swarm"), filepath.Join(p, ".swarm/zdotdir"), zdot} {
		if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v, want a folder at 0700", dir, cleanEnvMode(st, err))
		}
	}
	cleanEnvOnly(t, zdot, map[string]string{".zshenv": lists.ZdotEnv + "\n", ".zprofile": lists.ZdotProfile + "\n"})
	text := lists.LaunchText(agentenv.Launch{File: base + ".1", Env: []string{"PATH=/usr/bin:/bin", "FX_TOKEN=fx", "SWARM_X=1"},
		Names: "FX_TOKEN", Project: p, Shell: "/bin/sh -f", Zdotdir: zdot, Marker: EnvReady + " 42.1"})
	if want := []string{"-rw------- " + text}; !slices.Equal(f.wrappers, want) {
		t.Errorf("the wrappers at their runs:\n%q\nwant\n%q", f.wrappers, want)
	}
	want := []string{"run w:1 " + lists.LaunchLine(base+".1"), "wait w:1 " + EnvReady + " 42.1 1m0s"}
	if !slices.Equal(f.log, want) || len(f.naps) != 0 {
		t.Errorf("herdr calls %q and naps %v, want %q and none", f.log, f.naps, want)
	}
	cleanEnvOnly(t, filepath.Dir(base), map[string]string{})
}

// TestCleanEnvAfresh: a second start of the same name, with a stray file and folder in its ZDOTDIR
// and the folder at 0755, leaves that folder 0700 with only its two files.
func TestCleanEnvAfresh(t *testing.T) {
	p := filepath.Join(t.TempDir(), "proj")
	zdot := filepath.Join(p, ".swarm/zdotdir/s-1")
	if err := os.MkdirAll(filepath.Join(zdot, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"stray", "sub/x", ".zshenv"} {
		if err := os.WriteFile(filepath.Join(zdot, f), []byte("export PLANTED=1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := &cleanEnvFake{}
	d := Deps{Store: store.Files{}, Shells: f, Panes: f, Nap: func(float64) {}}
	if _, err := CleanEnv(d, Start{Pid: "1", Pane: "w:1", Name: "s-1", Project: p, Shell: DefaultShell}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(zdot); err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("%s: %v, want a folder at 0700", zdot, cleanEnvMode(st, err))
	}
	lists, _ := agentenv.Load()
	cleanEnvOnly(t, zdot, map[string]string{".zshenv": lists.ZdotEnv + "\n", ".zprofile": lists.ZdotProfile + "\n"})
}

// TestCleanEnvFails: each way the pane's shell does not take the environment, by mode: the reason or
// error names herdr's last output (or why herdr gave none), a run refused once naps 3 and types try
// 2's line, whose marker is the one waited on, and only Close mode closes the pane. No wrapper is left.
func TestCleanEnvFails(t *testing.T) {
	const why = "s-1: the pane's shell did not take the agent's environment: "
	noMark := iface.HerdrCall{Stderr: "no match\n\n", Exit: 1, Err: errors.New("exit status 1")}
	cut := iface.HerdrCall{Exit: -1, Err: errors.New("herdr pane run cut at its 5s bound")}
	for _, c := range []struct {
		name, mode   string
		f            *cleanEnvFake
		reason, err  string
		calls        []string // the log, each run's line cut to its wrapper's name
		naps, closes int
	}{
		{"both runs refused, try", Try, &cleanEnvFake{runs: []iface.HerdrCall{cleanEnvRefused, cleanEnvRefused}},
			why + `{"error":{"code":"pane_not_ready"}}`, "", []string{"run s-1.1", "run s-1.2"}, 1, 0},
		{"refused once, then no marker, keep", Keep, &cleanEnvFake{runs: []iface.HerdrCall{cleanEnvRefused}, wait: noMark},
			"", why + "no match", []string{"run s-1.1", "run s-1.2", "wait w:1 " + EnvReady + " 42.2 1m0s"}, 1, 0},
		{"no marker, close", Close, &cleanEnvFake{wait: noMark},
			"", why + "no match", []string{"run s-1.1", "wait w:1 " + EnvReady + " 42.1 1m0s", "close w:1 10s"}, 0, 1},
		{"no marker, a close that fails", Close, &cleanEnvFake{wait: noMark, closeErr: errors.New("exit status 1")},
			"", why + "no match (and pane w:1 could not be closed: close it by hand)",
			[]string{"run s-1.1", "wait w:1 " + EnvReady + " 42.1 1m0s", "close w:1 10s"}, 0, 1},
		{"two runs cut, close", Close, &cleanEnvFake{runs: []iface.HerdrCall{cut, cut}},
			"", why + cut.Err.Error(), []string{"run s-1.1", "run s-1.2", "close w:1 10s"}, 1, 1},
	} {
		p, reason, err := cleanEnvTestRun(t, c.f, c.mode)
		if gotErr := fmt.Sprint(err); reason != c.reason || (c.err == "" && err != nil) || (c.err != "" && gotErr != c.err) {
			t.Errorf("%s: reason %q, error %v; want %q and %q", c.name, reason, err, c.reason, c.err)
		}
		var calls []string
		for _, l := range c.f.log {
			if strings.HasPrefix(l, "run ") {
				l = "run " + filepath.Base(l)
			}
			calls = append(calls, l)
		}
		if !slices.Equal(calls, c.calls) || len(c.f.naps) != c.naps || (c.naps == 1 && c.f.naps[0] != runNap) {
			t.Errorf("%s: herdr calls %q and naps %v, want %q and %d of %d", c.name, calls, c.f.naps, c.calls, c.naps, runNap)
		}
		cleanEnvOnly(t, filepath.Join(p, ".swarm/launch"), map[string]string{})
	}
}

// TestCleanEnvFileFails: a ZDOTDIR CleanEnv cannot make, as its parent is a file, is an error that
// names the agent, and nothing is typed.
func TestCleanEnvFileFails(t *testing.T) {
	p := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(p, ".swarm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, ".swarm/zdotdir"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f := &cleanEnvFake{}
	d := Deps{Store: store.Files{}, Shells: f, Panes: f, Nap: func(float64) {}}
	_, err := CleanEnv(d, Start{Pid: "1", Pane: "w:1", Name: "s-1", Mode: Try, Project: p, Shell: DefaultShell})
	if err == nil || !strings.HasPrefix(err.Error(), "s-1: could not set up the agent's environment files: ") || len(f.log) != 0 {
		t.Errorf("error %v and calls %q, want the files error and no call", err, f.log)
	}
}

// cleanEnvOnly fails unless dir holds exactly want's files, each with its text and at 0600.
func cleanEnvOnly(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
		text, err := os.ReadFile(filepath.Join(dir, e.Name()))
		st, _ := os.Stat(filepath.Join(dir, e.Name()))
		switch w, ok := want[e.Name()]; {
		case !ok:
			t.Errorf("%s holds %s, which it should not", dir, e.Name())
		case err != nil || string(text) != w || st.Mode().Perm() != 0o600:
			t.Errorf("%s/%s: %q at %v, want %q at 0600", dir, e.Name(), text, cleanEnvMode(st, err), w)
		}
	}
	if len(names) != len(want) {
		t.Errorf("%s holds %q, want %d file(s)", dir, names, len(want))
	}
}

// cleanEnvMode is st's mode, or err.
func cleanEnvMode(st os.FileInfo, err error) any {
	if err != nil {
		return err
	}
	return st.Mode()
}
