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
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/config"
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
// said on one of the Stop hook's calls would be lost. If it labelled before mainFrame, a run that builds its
// own frame would have no project yet, and label nothing.
func TestMainLabelsTheLeadsWorkspace(t *testing.T) {
	for _, c := range []struct {
		name, entry, via, want string
		dropped, built         bool
	}{
		{name: "a command", entry: "wrapper-fixture", want: leadRenameTestLabelled},
		{name: "a command that builds its own frame", entry: "wrapper-fixture", want: leadRenameTestLabelled, built: true},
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
			if c.built {
				env = append(env, "SWARMDEV_PROJECT=", "SWARM_PROJECT="+root+"/app")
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

// mainFixture makes a swarm project in git at {root}/repo, with settings and a board of its own, and gives
// root, its symlinks resolved. Beside it are repo-wt/a, a worktree of it; plain, a project outside git
// whose board is outside it; bad, one whose config warns and then stops; and none, which is in no project.
func mainFixture(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range map[string]string{
		"repo/.claude/swarm/config":  "board_dir = board\nmerge = agent\nrepos_dir = ..\n",
		"repo/board/stories/a.md":    "---\nstatus: ready\n---\n",
		"plain/.claude/swarm/config": "board_dir = ../boards\n",
		"bad/.claude/swarm/config":   config.RemovedKeys()[0] + " = story\nmerge = maybe\n",
		"boards/x":                   "",
		"none/x":                     "",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q"}, {"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one"},
		{"worktree", "add", "-q", root + "/repo-wt/a"},
	} {
		cmd := exec.Command("git", append([]string{"-C", root + "/repo"}, args...)...)
		cmd.Env = mainEnv(root)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, out)
		}
	}
	return root
}

// mainEnv is the whole environment of a run in mainFixture's root, env added: nothing of this process's
// but its PATH, and no git config of the user's. The run is the command itself (TestMain).
func mainEnv(root string, env ...string) []string {
	return append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "TMPDIR=" + root, runMainEnv + "=1",
		"GIT_CEILING_DIRECTORIES=" + root, "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1"}, env...)
}

// mainRunIn runs argv in dir with env as its whole environment, and gives its stdout, its stderr and its
// exit code as one text.
func mainRunIn(t *testing.T, dir string, env []string, argv ...string) string {
	t.Helper()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = dir, env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatalf("running %q: %v", argv, err)
	}
	return fmt.Sprintf("%s%sexit %d\n", stdout.String(), stderr.String(), cmd.ProcessState.ExitCode())
}

// mainPlugin is a plugin folder whose swarm.sh is this tree's, with a marker for wrapper-fixture alone.
func mainPlugin(t *testing.T) string {
	t.Helper()
	plugin, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin, err := filepath.Abs("../../bin")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(plugin+"/bin/ported", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin+"/bin/ported/wrapper-fixture", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	des, err := os.ReadDir(bin)
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range des {
		if de.Name() == "ported" {
			continue
		}
		if err := os.Symlink(bin+"/"+de.Name(), plugin+"/bin/"+de.Name()); err != nil {
			t.Fatal(err)
		}
	}
	return plugin
}

// A direct run of wrapper-fixture prints the frame `swarm.sh wrapper-fixture` prints in the same folder,
// every form of it, from a parent's leftovers too. If the built frame lost a value, or one differed from
// what bash hands over, its case goes red.
func TestMainBuildsBashsFrame(t *testing.T) {
	root, plugin := mainFixture(t), mainPlugin(t)
	bash := mainEnv(root, "SWARMDEV_BIN="+os.Args[0])
	direct := mainEnv(root, "SWARMDEV_HOME="+plugin, "SWARMDEV_BOARD=/stale", "SWARMDEV_CFG_stale=x",
		"SWARMDEV_BACKLOG_CONDUCTOR=stale", "SWARMDEV_STATE_DIR=/stale")
	for _, dir := range []string{"repo/board", "repo-wt/a", "plain"} {
		for _, form := range []string{"arg", fixtureStartForm, fixtureWriterForm, fixtureStoryForm, fixtureCloseForm, fixtureMergeForm, fixtureRestartForm} {
			t.Run(dir+" "+form, func(t *testing.T) {
				want := mainRunIn(t, root+"/"+dir, bash, "bash", plugin+"/bin/swarm.sh", "wrapper-fixture", form)
				if !strings.HasSuffix(want, "exit 0\n") {
					t.Fatalf("swarm.sh wrapper-fixture %s:\n%s", form, want)
				}
				if got := mainRunIn(t, root+"/"+dir, direct, os.Args[0], "wrapper-fixture", form); got != want {
					t.Errorf("the binary alone:\n%s\nswarm.sh:\n%s", got, want)
				}
			})
		}
	}
}

// What main does before the entry: a frame that cannot be built, or one handed over that names the
// checkout the tests run from, stops with bash's line, exit 2 for wait-pr and dropped-lines and 1 for the
// rest; an entry that needs no frame gets none. If Refuse were skipped on a handed frame, the gate read
// the name's _ and not needsFrame, or one of the two exited 1, a case goes red.
func TestMainFrameStops(t *testing.T) {
	root := mainFixture(t)
	const noProject = "swarm: not in a swarm project: no .claude/swarm/config above here and not in a git repo\n"
	const scale = "swarm: SWARM_SLEEP_SCALE: 'fast' is not a number of at least 0.001\n"
	forbidden := func(dir string) string {
		return "swarm: SWARM_FORBID_PROJECT: " + dir + " is the checkout the tests run from, or a worktree of it; a test cd's into a project of its own, or names one in SWARM_PROJECT\n"
	}
	home, forbid := "SWARMDEV_HOME=/plugin", "SWARM_FORBID_PROJECT="+root+"/repo"
	badConfig := root + "/bad/.claude/swarm/config"
	for _, c := range []struct {
		name, dir string
		env, args []string
		want      string
	}{
		{"no project", "none", []string{home}, []string{"config"}, noProject + "exit 1\n"},
		{"no project, wait-pr", "none", []string{home}, []string{"wait-pr", "u"}, noProject + "exit 2\n"},
		{"no project, dropped-lines", "none", []string{home}, []string{"dropped-lines", "u"}, noProject + "exit 2\n"},
		{"no project, a _ entry that needs the frame", "none", []string{home}, []string{"_wrapper-fixture"}, noProject + "exit 1\n"},
		{"no project, a _ entry that needs none", "none", []string{home}, []string{"_name-slug"}, "swarm: _name-slug takes <name> <prefix>, and was given 0 argument(s)\nexit 2\n"},
		{"no project, version", "none", nil, []string{"version", "/plugin", "swarm-dev", "file://" + root + "/gone"}, "exit 0\n"},
		{"no project, no such entry", "none", nil, []string{"no-such-command"}, usageText + "exit 2\n"},
		{"no plugin root", "repo", nil, []string{"config"}, "swarm: SWARMDEV_HOME is not set, so the plugin's folder is not known: run config through bin/swarm.sh\nexit 1\n"},
		{"a bad config, after its warning", "bad", []string{home}, []string{"config"},
			"swarm: warning: " + badConfig + ":1: " + config.RemovedKeys()[0] + " was removed and is ignored; delete the line\nswarm: " + badConfig + ":2: merge must be human or agent, not 'maybe'\nexit 1\n"},
		{"the forbidden checkout, built", "repo", []string{home, forbid}, []string{"config"}, forbidden(root+"/repo") + "exit 1\n"},
		{"the forbidden checkout, handed over", "none", []string{home, forbid, "SWARMDEV_PROJECT=" + root + "/repo"}, []string{"wrapper-fixture"}, forbidden(root+"/repo") + "exit 1\n"},
		{"a worktree of it, handed over", "none", []string{home, forbid, "SWARMDEV_PROJECT=" + root + "/repo-wt/a"}, []string{"wrapper-fixture"}, forbidden(root+"/repo-wt/a") + "exit 1\n"},
		{"a worktree of it, handed to wait-pr", "none", []string{home, forbid, "SWARMDEV_PROJECT=" + root + "/repo-wt/a"}, []string{"wait-pr", "u"}, forbidden(root+"/repo-wt/a") + "exit 2\n"},
		{"a bad sleep scale, handed over", "none", []string{home, "SWARM_SLEEP_SCALE=fast", "SWARMDEV_PROJECT=" + root + "/repo"}, []string{"wrapper-fixture"}, scale + "exit 1\n"},
		{"another project, handed over", "none", []string{home, forbid, "SWARMDEV_PROJECT=" + root + "/plain"}, []string{"wrapper-fixture", fixtureStoryForm},
			"project_brief unset\nstarts_per_review unset\ncap_round unset\nexit 0\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := mainRunIn(t, root+"/"+c.dir, mainEnv(root, c.env...), append([]string{os.Args[0]}, c.args...)...); got != c.want {
				t.Errorf("%q:\n%s\nwant:\n%s", c.args, got, c.want)
			}
		})
	}
}

// A run whose cwd is gone, as an agent's worktree can be, still has the project the environment names by
// its full path; a relative name is refused, never taken from another folder. If a missing cwd stopped
// the run, or a relative name resolved, this goes red.
func TestMainFrameWithoutACwd(t *testing.T) {
	root := mainFixture(t)
	gone := root + "/gone"
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SWARM_SLEEP_SCALE", "")
	for named, want := range map[string]string{
		root + "/repo": "",
		"repo":         "swarm: SWARM_PROJECT repo is not a directory\n",
	} {
		var stderr bytes.Buffer
		c := &call{stderr: &stderr, store: store.Files{}, frame: readFrame([]string{"HOME=" + root, "SWARMDEV_HOME=/plugin", "SWARM_PROJECT=" + named})}
		code := mainFrame(entries, []string{"config"}, c)
		if stderr.String() != want || (code == 0) != (want == "") || (code == 0 && c.frame.project != named) {
			t.Errorf("SWARM_PROJECT %q: code %d, project %q, stderr %q; want stderr %q", named, code, c.frame.project, stderr.String(), want)
		}
	}
}
