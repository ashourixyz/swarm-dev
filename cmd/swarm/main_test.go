package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// runMainEnv names the variable that makes TestMain call main() in place of the tests, so a test can
// run this test binary as the command itself.
const runMainEnv = "SWARM_TEST_RUN_MAIN"

// mainWorkflowCacheVar names the CI gate's workflow-file cache folder (internal/merge/wfcache.go).
const mainWorkflowCacheVar = "SWARM_WORKFLOW_CACHE"

// TestMain sets mainWorkflowCacheVar empty, so every child a test starts with this process's
// environment keeps no workflow-file cache. A builder's pane carries the lead's value, and mainGhEnv
// fills an unset one with the project's folder: either way a test's _ci-gate would write its fixture
// workflows into a real project's cache. A test of the cache passes the variable in its child's env.
// It sets HERDR_SOCKET_PATH empty too, so no command a test starts from the lead's own pane labels the
// lead's real workspace (leadRename); a test of the label sets its own.
// It sets ghEnvSharedCache empty too, so no test's gh read makes the machine-wide poll cache under the
// real $HOME (ghEnvShared); a test of it passes its own environment.
// It runs after the runMainEnv branch, so a child run as the command keeps the value its test gave.
func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		// main() must exit; reaching here means it returned.
		os.Exit(99)
	}
	for _, name := range []string{mainWorkflowCacheVar, ghEnvSharedCache, "HERDR_SOCKET_PATH"} {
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

// If main() drops run()'s code, or the usage of a name with no entry misses stdout, this goes red.
func TestMainExitsWithRunsCode(t *testing.T) {
	code, stdout, stderr := runMain(t, nil, "", "no-such-command")
	if code != 2 || stdout != usageText || stderr != "" {
		t.Errorf("main() no-such-command: code %d, stdout %.80q, stderr %q; want 2, the usage, nothing", code, stdout, stderr)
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

// TestMainLabelsTheLeadsWorkspace: main() labels the lead's workspace before a command, and leaves its
// output and exit code alone. If main() read SWARM_GH_VIA after mainGhEnv sets it, every run would count
// as one another swarm.sh runs and none would label; if it did not read it, a release's merge would label
// this workspace for each project it upgrades. If it labelled with stderr on /dev/null, a refused rename
// said on one of the Stop hook's calls would be lost.
func TestMainLabelsTheLeadsWorkspace(t *testing.T) {
	for _, c := range []struct {
		name, entry, via, want string
		dropped                bool
	}{
		{name: "a command", entry: "wrapper-fixture", want: leadRenameTestLabelled},
		{name: "one another swarm.sh runs", entry: "wrapper-fixture", via: "swarm.sh merge"},
		{name: "a _ entry", entry: "_wrapper-fixture"},
		{name: "a command with stderr on /dev/null", entry: "wrapper-fixture", dropped: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := leadRenameTestRoot(t)
			log := filepath.Join(t.TempDir(), "log")
			env := []string{"SWARM_GH_VIA=" + c.via, "SWARMDEV_HOME=" + root + "/plugin", "SWARMDEV_PROJECT=" + root + "/app",
				"SWARMDEV_BOARD=" + root + "/app/docs", "SWARMDEV_LEAD_DIR=" + root + "/app/.swarm/lead"}
			for k, v := range leadRenameTestEnv(t, root, "app", log) {
				env = append(env, k+"="+v)
			}
			args := []string{c.entry, "--fail", "3"}
			if c.dropped {
				cmd := exec.Command(os.Args[0], args...)
				cmd.Env = append(append(os.Environ(), runMainEnv+"=1"), env...)
				_ = cmd.Run() // it exits 3, as below; with no Stderr, Go opens /dev/null for it
				if renames, _ := os.ReadFile(log); cmd.ProcessState.ExitCode() != 3 || len(renames) != 0 {
					t.Errorf("code %d, renames %q; want 3, none", cmd.ProcessState.ExitCode(), renames)
				}
				return
			}
			code, stdout, stderr := runMain(t, env, "", args...)
			renames, _ := os.ReadFile(log)
			if code != 3 || !strings.HasPrefix(stdout, "project = "+root+"/app\n") || stderr != "" || string(renames) != c.want {
				t.Errorf("code %d, stdout %.60q, stderr %q, renames %q; want 3, the frame, nothing, %q", code, stdout, stderr, renames, c.want)
			}
		})
	}
}

// TestRunLogsRunTimes: run logs a row for a timed entry over the real store, under the entry's own name, and
// none for an entry that is not timed or one under a timed run. The entry sees the mark a nested run
// reads. If run stopped timing, timed every entry, or left the mark unset, a case goes red.
func TestRunLogsRunTimes(t *testing.T) {
	const mark = "SWARM_RUN_TIMED"
	for _, c := range []struct {
		name, marked string
		timed        bool
		row          string // the row's shape, or "" for no log
		inside       string // the mark the entry sees
	}{
		{"timed", "", true, `^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\ta\t\d+\.\d{3}\t(\d+\.\d\d|-)\n$`, "1"},
		{"not timed", "", false, "", ""},
		{"nested", "1", true, "", "1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(mark, c.marked)
			project := t.TempDir()
			if err := os.Mkdir(filepath.Join(project, ".swarm"), 0o755); err != nil {
				t.Fatal(err)
			}
			inside := "the entry never ran"
			table := map[string]entry{"a": {timed: c.timed, run: func(*call) int { inside = os.Getenv(mark); return 0 }}}
			if code := run(table, []string{"a"}, &call{frame: frame{project: project}, store: store.Files{}}); code != 0 {
				t.Errorf("run = %d; want 0", code)
			}
			if inside != c.inside {
				t.Errorf("the entry saw %s=%q; want %q", mark, inside, c.inside)
			}
			data, err := os.ReadFile(filepath.Join(project, ".swarm", "run-times.tsv"))
			if c.row == "" {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("the log holds %q (%v); want none", data, err)
				}
				return
			}
			if err != nil || !regexp.MustCompile(c.row).Match(data) {
				t.Errorf("the log holds %q (%v); want one row like %s", data, err, c.row)
			}
		})
	}
}

// TestTimedEntries: next and status are the timed entries, and no other: _step reads the board as next
// does and logs nothing. If a register call lost or gained the flag, this goes red.
func TestTimedEntries(t *testing.T) {
	var timed []string
	for name, e := range entries {
		if e.timed {
			timed = append(timed, name)
		}
	}
	slices.Sort(timed)
	if want := []string{"next", "status"}; !slices.Equal(timed, want) {
		t.Errorf("the timed entries are %q; want %q", timed, want)
	}
}
