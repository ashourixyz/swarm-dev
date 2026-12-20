package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// runMainEnv names the variable that makes TestMain call main() in place of the tests, so a test can
// run this test binary as the command itself.
const runMainEnv = "SWARM_TEST_RUN_MAIN"

// mainWorkflowCacheVar names the CI gate's workflow-file cache folder (internal/merge/wfcache.go).
const mainWorkflowCacheVar = "SWARM_WORKFLOW_CACHE"

// TestMain sets mainWorkflowCacheVar empty, so every child a test starts with this process's
// environment keeps no workflow-file cache. A builder's pane carries the lead's value, and bin/swarm.sh
// fills an unset one with the project's folder: either way a test's _ci-gate would write its fixture
// workflows into a real project's cache. A test of the cache passes the variable in its child's env.
// It sets ghEnvSharedCache empty too, so no test's gh read makes the machine-wide poll cache under the
// real $HOME (ghEnvShared); a test of it passes its own environment.
// It runs after the runMainEnv branch, so a child run as the command keeps the value its test gave.
func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		// main() must exit; reaching here means it returned.
		os.Exit(99)
	}
	for _, name := range []string{mainWorkflowCacheVar, ghEnvSharedCache} {
		if err := os.Setenv(name, ""); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	os.Exit(m.Run())
}

// writeExecutable writes body to path as a program, holding syscall.ForkLock for reading while the
// file is open. On Linux, exec of a file some process still holds open for writing fails with "text
// file busy". A child that another test forks while the file is open inherits that write fd until
// the child itself execs, so a parallel test's quick exec of path could fail (golang/go#22315).
// Every fork takes ForkLock for writing, so none can happen while the file is open here.
func writeExecutable(t *testing.T, path, body string) {
	t.Helper()
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(body), 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
}

// runMain runs the test binary as the command with args, env added to this process's environment
// (its own SWARMDEV_ names dropped) and stdin, and returns its exit code, stdout and stderr.
func runMain(t *testing.T, env []string, stdin string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], args...)
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	cmd.Env = append(append(base, runMainEnv+"=1"), env...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return 0, stdout.String(), stderr.String()
	case errors.As(err, &exitErr):
		return exitErr.ExitCode(), stdout.String(), stderr.String()
	}
	t.Fatalf("running %s: %v", os.Args[0], err)
	return 0, "", ""
}

// If main() drops run()'s code, or writes anything on stdout for a name with no entry, this goes red.
func TestMainExitsWithRunsCode(t *testing.T) {
	code, stdout, stderr := runMain(t, nil, "", "no-such-command")
	// Written out here, not taken from main.go, so a change there goes red.
	want := "swarm: the binary has no command 'no-such-command'\n"
	if code != 2 || stdout != "" || stderr != want {
		t.Errorf("main() no-such-command: code %d, stdout %q, stderr %q; want 2, nothing, %q", code, stdout, stderr, want)
	}
}

// If main() stops reading the frame from its environment, or stops passing stdin and stdout to the
// entry, this goes red.
func TestMainHandsTheFrameToTheEntry(t *testing.T) {
	env := []string{"SWARMDEV_PROJECT=/proj", "SWARMDEV_BOARD=/proj/docs", "SWARMDEV_HOME=/plugin",
		"SWARMDEV_BOARD_REL=docs/", "SWARMDEV_BOARD_IN_REPO=1", "SWARMDEV_CFG_merge=agent", "SWARMDEV_SRC_merge=config"}
	code, stdout, stderr := runMain(t, env, "in\n", "wrapper-fixture", "a")
	// No report constant or log path is in env, so each prints empty and the backlog name unset.
	want := "project = /proj\nboard = /proj/docs\nhome = /plugin\nboard_rel = docs/\nboard_in_repo = 1\n" +
		"claude_projects = \nagents_log = \nevents_log = \nsessions_dir = \nfindings_log = \n" +
		"finding_reviewers = \nbuilder_roles = \nagent_kinds = \nno_agent_starts = \nagent_name_max = \ngh_cache = \n" +
		"backlog_conductor unset\n" +
		"arg = a\nstdin = in\nmerge = agent    (config)\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("main() wrapper-fixture: code %d, stdout %q, stderr %q; want 0, %q, nothing", code, stdout, stderr, want)
	}
}
