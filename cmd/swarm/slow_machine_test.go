package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/slowmachine"
)

// slowMachineStubs puts a stub git and a stub docker, alone, on PATH. Each appends its arguments to a
// log of its own; git then sleeps gitSleep seconds (none when empty), and docker exits dockerExit. It
// gives the two logs' paths.
func slowMachineStubs(t *testing.T, gitSleep, dockerExit string) (gitLog, dockerLog string) {
	t.Helper()
	dir := t.TempDir()
	gitLog, dockerLog = filepath.Join(dir, "git.log"), filepath.Join(dir, "docker.log")
	sleep := ""
	if gitSleep != "" {
		sleep = "/bin/sleep " + gitSleep + "\n"
	}
	stubs := map[string]string{
		"git":    "#!/bin/sh\necho \"$*\" >> '" + gitLog + "'\n" + sleep,
		"docker": "#!/bin/sh\necho \"$*\" >> '" + dockerLog + "'\nexit " + dockerExit + "\n",
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return gitLog, dockerLog
}

// slowMachineLog is the lines a stub logged, none for a stub that never ran.
func slowMachineLog(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// slowMachineTook reports whether line is the slow line with a start of at least slowmachine.SlowStart,
// however much longer a loaded machine took over the stub's sleep.
func slowMachineTook(line string) bool {
	rest, ok := strings.CutPrefix(line, "slow machine: a process start takes ")
	if !ok {
		return false
	}
	rest, ok = strings.CutSuffix(rest, " s")
	took, err := strconv.ParseFloat(rest, 64)
	return ok && err == nil && took >= slowmachine.SlowStart.Seconds()
}

// If the entry timed fewer or more than three starts, called a git that starts at once slow, ran
// docker info on a fast machine, or needed the frame bin/swarm.sh sets up (scripts/test.sh runs it
// with none), this goes red.
func TestSlowMachineFast(t *testing.T) {
	gitLog, dockerLog := slowMachineStubs(t, "", "0")
	got := runFixture(t, nil, "", "_slow-machine", "tests/a_test.sh")
	if got.code != 0 || got.stdout != "fast\n" {
		t.Errorf("_slow-machine: code %d, stdout %q, stderr %q; want 0 and fast", got.code, got.stdout, got.stderr)
	}
	if calls := slowMachineLog(t, gitLog); strings.Join(calls, ",") != "--version,--version,--version" {
		t.Errorf("git ran %q, want --version three times", calls)
	}
	if calls := slowMachineLog(t, dockerLog); calls != nil {
		t.Errorf("docker ran %q on a fast machine, want no run", calls)
	}
}

// If the entry stopped timing the starts, stopped asking docker on a slow machine, read docker's
// answer wrong, or dropped --timeout or the files on their way to the advice, this goes red. Each run
// times three starts of a git that sleeps 0.6 s.
func TestSlowMachineSlow(t *testing.T) {
	for _, c := range []struct {
		dockerExit string
		want       []string // the lines past the slow line
		verdict    string
	}{
		{"0", []string{"run make test-docker in place of make test"}, "docker"},
		{"1", []string{"run make test with TEST_FILE_TIMEOUT=2700, 3 times 900", "let CI gate: tests/a_test.sh tests/b_test.sh"}, "timeout 2700"},
	} {
		gitLog, dockerLog := slowMachineStubs(t, "0.6", c.dockerExit)
		got := runFixture(t, handoff("", ""), "", "_slow-machine", "--timeout", "900", "tests/a_test.sh", "tests/b_test.sh")
		lines := strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n")
		if got.code != 0 || len(lines) < 2 || lines[0] != c.verdict ||
			!slowMachineTook(lines[1]) || strings.Join(lines[2:], "\n") != strings.Join(c.want, "\n") {
			t.Errorf("docker exit %s: code %d, stdout %q, stderr %q; want 0, %s, the slow line and %q",
				c.dockerExit, got.code, got.stdout, got.stderr, c.verdict, c.want)
		}
		if calls := slowMachineLog(t, gitLog); strings.Join(calls, ",") != "--version,--version,--version" {
			t.Errorf("docker exit %s: git ran %q, want --version three times", c.dockerExit, calls)
		}
		if calls := slowMachineLog(t, dockerLog); strings.Join(calls, ",") != "info" {
			t.Errorf("docker exit %s: docker ran %q, want info once", c.dockerExit, calls)
		}
	}
}

// If the entry read a mistyped flag or a bad timeout as a file or a number, or timed a start before
// it checked its arguments, this goes red.
func TestSlowMachineArguments(t *testing.T) {
	gitLog, _ := slowMachineStubs(t, "", "0")
	for _, args := range [][]string{{"--timeout"}, {"--timeout", "0"}, {"--timeout", "ten"}, {"--timout", "60"}, {"tests/a_test.sh", "--timeout", "60"}} {
		got := runFixture(t, handoff("", ""), "", append([]string{"_slow-machine"}, args...)...)
		if got.code != exitUsage || got.stdout != "" || !strings.Contains(got.stderr, slowMachineUsage) {
			t.Errorf("_slow-machine %q: code %d, stdout %q, stderr %q; want %d and the usage", args, got.code, got.stdout, got.stderr, exitUsage)
		}
	}
	if calls := slowMachineLog(t, gitLog); calls != nil {
		t.Errorf("git ran %q on a refused call, want no run", calls)
	}
}
