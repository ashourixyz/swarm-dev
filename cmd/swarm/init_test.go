package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// initMust fails the test at once on err.
func initMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// initProjectDir is a new git repo with no origin, holding sub/, with git's user and system config off
// and HOME pinned to a folder beside it. CLAUDE_CONFIG_DIR is unset.
func initProjectDir(t *testing.T) (proj, home string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	initMust(t, err)
	proj, home = filepath.Join(root, "proj"), filepath.Join(root, "home")
	initMust(t, os.MkdirAll(filepath.Join(proj, "sub"), 0o755))
	initMust(t, os.Mkdir(home, 0o755))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	t.Setenv("HOME", home)
	t.Setenv(envClaudeConfig, "")
	initMust(t, exec.Command("git", "-C", proj, "init", "-q").Run())
	return proj, home
}

// initRun runs entry name with args from dir over the real store, as the command swarm.sh dispatched, the
// frame's project proj and its board proj/docs.
func initRun(t *testing.T, dir, proj, name string, args ...string) result {
	t.Helper()
	plugin, err := filepath.Abs("../..")
	initMust(t, err)
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, store: store.Files{}, dispatched: true,
		frame: readFrame([]string{envHome + "=" + plugin, envProject + "=" + proj, envBoard + "=" + proj + "/docs",
			frameEnvEventsLog + "=" + proj + "/.swarm/events.tsv"})}
	code := run(entries, append([]string{name}, args...), c)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// With CLAUDE_CONFIG_DIR empty, the user's settings are HOME/.claude/settings.json. If the config dir
// fell back to HOME, the folder of .claude.json, the steps would name HOME/settings.json. Claude Code takes
// autoMode from no project settings file, so if init took the project's for the user's, it would leave out
// the auto mode step; and if it wrote the settings itself, HOME would not stay empty.
func TestInitSetsTheProjectUp(t *testing.T) {
	proj, home := initProjectDir(t)
	initMust(t, os.Mkdir(proj+"/.claude", 0o755))
	initMust(t, os.WriteFile(proj+"/.claude/settings.local.json", []byte(`{"autoMode": {"environment": ["Source control: github.com/o"]}}`), 0o644))
	got := initRun(t, proj, proj, "init")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("init exited %d, stderr %q; want 0 and none", got.code, got.stderr)
	}
	for _, want := range []string{"copied docs/Board.base\n", "to permissions.allow in " + home + "/.claude/settings.json.",
		"Your step: run /auto-mode-setup once in claude,",
		"Last step: run claude once in " + proj + " "} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("init's output has no %q:\n%s", want, got.stdout)
		}
	}
	if info, err := os.Stat(filepath.Join(proj, ".git/hooks/pre-commit")); err != nil || info.Mode().Perm()&0o100 == 0 {
		t.Errorf("init's hook is %v (%v), want an executable file", info, err)
	}
	if left, err := os.ReadDir(home); err != nil || len(left) != 0 {
		t.Errorf("init left %v in HOME (%v), want nothing", left, err)
	}
}

// With the merge rule and autoMode.environment both in the user's settings, init asks for neither again. If
// it printed a step anyway, a set-up user would redo it on each run; if init stopped logging its events.tsv
// line, the swarm's records would miss the run. Either way this goes red.
func TestInitWithTheRuleAndAutoModeSet(t *testing.T) {
	proj, home := initProjectDir(t)
	initMust(t, os.Mkdir(home+"/.claude", 0o755))
	initMust(t, os.WriteFile(home+"/.claude/settings.json",
		[]byte(`{"permissions": {"allow": ["Bash(swarm.sh merge *)"]}, "autoMode": {"environment": ["Source control: github.com/o"]}}`), 0o644))
	got := initRun(t, proj, proj, initEntry)
	if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, "\nLast step: run claude once in ") {
		t.Fatalf("init = %+v, want exit 0 and the trust step", got)
	}
	for _, step := range []string{"permissions.allow", "auto-mode"} {
		if strings.Contains(strings.ToLower(got.stdout), step) {
			t.Errorf("init prints a step that names %s:\n%s", step, got.stdout)
		}
	}
	if lines, want := mainLoggedLines(t, proj), []string{"init|-|ok"}; !slices.Equal(lines, want) {
		t.Errorf("init logged %q, want %q", lines, want)
	}
}

// If an argument init does not know ran init, or --auto-mode-done did, a typo would write a board.
func TestInitArguments(t *testing.T) {
	proj, _ := initProjectDir(t)
	got := initRun(t, proj, proj, "init", "--auto-mode")
	if got.code != initFailed || got.stdout != "" || got.stderr != "swarm: "+initUsage+"\n" {
		t.Errorf("init --auto-mode = %+v, want exit %d and the usage line", got, initFailed)
	}
	got = initRun(t, proj, proj, "init", initAutoModeDone)
	if got.code != 0 || !strings.HasPrefix(got.stdout, "recorded that auto mode's setup ran, in .swarm/auto-mode-done;") {
		t.Errorf("init --auto-mode-done = %+v, want exit 0 and the recorded line", got)
	}
	if _, err := os.Stat(filepath.Join(proj, "docs")); err == nil {
		t.Error("init --auto-mode-done, or an unknown argument, made the board")
	}
}

// If main let init run from a subdirectory, or for another project, it would log the run and init would
// write there: a refused init leaves .swarm as it was.
func TestInitCheck(t *testing.T) {
	proj, home := initProjectDir(t)
	for _, tc := range []struct{ name, dir, project, want string }{
		{"a subdirectory", proj + "/sub", proj, "swarm: init: run it from the root of the git repo, " + proj + "\n"},
		{"another project", proj, home, "swarm: init: the project is " + home + "; run init there\n"},
		{"outside git", home, home, "swarm: init: not in a git repo; run it from your project's root\n"},
	} {
		t.Chdir(tc.dir)
		code, stdout, stderr := runMain(t, []string{envDispatched + "=1", envProject + "=" + tc.project, envBoard + "=" + tc.project + "/docs"}, "", initEntry)
		if code != initFailed || stdout != "" || stderr != tc.want {
			t.Errorf("%s: init: code %d, stdout %q, stderr %q; want %d, nothing and %q", tc.name, code, stdout, stderr, initFailed, tc.want)
		}
		if _, err := os.Stat(filepath.Join(tc.project, ".swarm")); err == nil {
			t.Errorf("%s: a refused init left %s/.swarm", tc.name, tc.project)
		}
	}
}

// The bound on init's local reads as bash set it: a whole number above 0, any other value ignored. If
// init took boundEnv's reading of the rest, a typo would cut each read at 1 s.
func TestInitLocalBound(t *testing.T) {
	for secs, want := range map[string]time.Duration{
		"": initWait, "1": time.Second, "90": 90 * time.Second,
		"0": initWait, "-5": initWait, "abc": initWait, "1.5": initWait, "07": initWait, "5s": initWait, "5\n": initWait,
	} {
		t.Setenv(initWaitEnv, secs)
		if got := initLocalBound(); got != want {
			t.Errorf("with %s=%q the bound is %v, want %v", initWaitEnv, secs, got, want)
		}
	}
}

// The bound on origin's ls-remote as the Python read it: float(), then a poll whose timeout is a C int
// of milliseconds. If a value the Python raised on gave a bound, init would ask where it wrote no CI;
// if a fraction were dropped, 0.5 would ask nothing.
func TestInitAskBound(t *testing.T) {
	for secs, want := range map[string]time.Duration{
		"": 15 * time.Second, "2": 2 * time.Second, " 0.5 ": 500 * time.Millisecond, "1_0": 10 * time.Second, "2147483": 2147483 * time.Second,
		"0": 0, "-1": 0, "15s": 0, "nan": 0, "inf": 0, "2147484": 0, "1e300": 0,
	} {
		if got := initAskBound(secs); got != want {
			t.Errorf("initAskBound(%q) = %v, want %v", secs, got, want)
		}
	}
}
