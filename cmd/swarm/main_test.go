package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
)

// runMainEnv names the variable that makes TestMain call main() in place of the tests, so a test can
// run this test binary as the command itself.
const runMainEnv = "SWARM_TEST_RUN_MAIN"

// mainWorkflowCacheVar names the CI gate's workflow-file cache folder (internal/merge/wfcache.go).
const mainWorkflowCacheVar = "SWARM_WORKFLOW_CACHE"

// TestMain takes what a builder's pane exports out of the environment before any test runs (mainKeepOff), so
// no command a test starts reaches the lead's real project, herdr or signing key. A test that needs a value
// sets it itself. desktopOff then keeps every test off the user's desktop.
// It runs after the runMainEnv branch, so a child run as the command keeps the values its test gave.
// shardRun limits the run to the shard shardVar names; a bad shard exits 2 and runs no test.
func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		// main() must exit; reaching here means it returned.
		os.Exit(99)
	}
	for _, step := range []func() error{shardRun, mainKeepOff, desktopOff} {
		if err := step(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	os.Exit(m.Run())
}

// mainKeepOff keeps this process, and what it starts, off the user's own setup: every SWARM_, SWARMDEV_
// and HERDR_ name goes, git reads no config of the user's and finds no key or agent to sign with, and a
// swarm.sh that would act on the checkout these tests run from is refused (SWARM_FORBID_PROJECT).
// Four names are set empty, as unset is not off for them. mainGhEnv fills an unset mainWorkflowCacheVar
// with the project's folder, and an unset ghEnvSharedCache (ghEnvShared) or waitsProjectsEnv
// (waitsProjectsFile) is under the real $HOME. An empty HERDR_SOCKET_PATH names no herdr, so no command
// labels the lead's workspace (leadRename).
func mainKeepOff() error {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "SWARM_") || strings.HasPrefix(name, "SWARMDEV_") || strings.HasPrefix(name, "HERDR_") ||
			name == "GIT_CONFIG_COUNT" || name == "GIT_CONFIG_PARAMETERS" {
			if err := os.Unsetenv(name); err != nil {
				return err
			}
		}
	}
	checkout, err := mainCheckout()
	if err != nil {
		return err
	}
	for _, kv := range [][2]string{{mainWorkflowCacheVar, ""}, {ghEnvSharedCache, ""}, {waitsProjectsEnv, ""}, {"HERDR_SOCKET_PATH", ""},
		{"SWARM_FORBID_PROJECT", checkout}, {"GIT_CONFIG_GLOBAL", os.DevNull}, {"GIT_CONFIG_NOSYSTEM", "1"},
		{"GNUPGHOME", "/nonexistent/gnupg"}, {"SSH_AUTH_SOCK", "/nonexistent/agent.sock"}} {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

// mainCheckout is the main checkout of the repo these tests run from, or this tree's root when it is a copy
// with no .git.
func mainCheckout() (string, error) {
	if out, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output(); err == nil {
		return filepath.Dir(strings.TrimSpace(string(out))), nil
	}
	return filepath.Abs(filepath.Join("..", ".."))
}

// mainKeepsOffChildVar, set to 1, makes TestMainKeepsOffThePanesProject the child it runs itself as.
const mainKeepsOffChildVar = "MAIN_KEEPS_OFF_CHILD"

// TestMainKeepsOffThePanesProject runs this test binary again as a builder's pane would: SWARM_PROJECT names
// a decoy project, herdr is on, each place git reads config from says to sign, and there is a key folder, an
// agent, two caches and a list of projects to use. If TestMain left the pane's names in place, the child's
// log-finding with no project of its own would write its row into the decoy; if it named no forbidden
// checkout, the one from inside this checkout would act on it. Either goes red, as a git that still signs, or a key, agent, cache
// or list the child could still reach, does.
func TestMainKeepsOffThePanesProject(t *testing.T) {
	if os.Getenv(mainKeepsOffChildVar) == "1" {
		mainKeepsOffChild(t)
		return
	}
	root := t.TempDir()
	decoy, config := filepath.Join(root, "decoy"), filepath.Join(root, ".gitconfig") // HOME's own, too
	tellWrite(t, filepath.Join(decoy, ".claude", "swarm", "config"), "")
	tellMust(t, os.Mkdir(filepath.Join(decoy, ".swarm"), 0o755))
	tellWrite(t, config, "[commit]\n\tgpgsign = true\n")
	child := exec.Command(os.Args[0], "-test.v", "-test.run=^"+t.Name()+"$")
	child.Env = append(os.Environ(), mainKeepsOffChildVar+"=1", "SWARM_PROJECT="+decoy, "HERDR_ENV=1",
		"HERDR_SOCKET_PATH="+root+"/herdr.sock", "HOME="+root, "GIT_CONFIG_GLOBAL="+config, "GIT_CONFIG_SYSTEM="+config,
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=true", "GIT_CONFIG_PARAMETERS='commit.gpgsign'='true'",
		"GNUPGHOME="+root, "SSH_AUTH_SOCK="+config, mainWorkflowCacheVar+"="+root, ghEnvSharedCache+"="+root,
		waitsProjectsEnv+"="+root+"/projects")
	out, err := child.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()+" ") {
		t.Errorf("the child: %v; want it to pass:\n%s", err, out)
	}
	if wrote, err := os.ReadDir(filepath.Join(decoy, ".swarm")); err != nil || len(wrote) > 0 {
		t.Errorf("the decoy's .swarm holds %v (%v); want nothing", wrote, err)
	}
}

// mainKeepsOffChild is what the child checks. The call from inside the checkout gives a kind log-finding
// refuses, so that it writes no row there even with the guard broken.
func mainKeepsOffChild(t *testing.T) {
	inside, err := os.Getwd()
	tellMust(t, err)
	for _, c := range []struct{ name, dir, kind string }{{"outside any project", t.TempDir(), "k"}, {"inside the checkout", inside, "No Kind"}} {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(c.dir)
			code, stdout, stderr := runMain(t, []string{envHome + "=/plugin"}, "", "log-finding", c.kind, "o/r#1", "t")
			if code == 0 || !strings.Contains(stderr, "not in a swarm project") && !strings.Contains(stderr, "SWARM_FORBID_PROJECT: ") {
				t.Errorf("log-finding: exit %d, %q, %q; want it stopped for want of a project, or as forbidden", code, stdout, stderr)
			}
		})
	}
	// Outside the checkout, whose own config is not TestMain's to hide.
	if signs, _ := exec.Command("git", "-C", t.TempDir(), "config", "commit.gpgsign").Output(); len(signs) > 0 || os.Getenv("HERDR_ENV") != "" {
		t.Errorf("git's commit.gpgsign is %q and HERDR_ENV %q; want neither", signs, os.Getenv("HERDR_ENV"))
	}
	for _, name := range []string{"GNUPGHOME", "SSH_AUTH_SOCK"} {
		path := os.Getenv(name)
		if _, err := os.Stat(path); path == "" || !os.IsNotExist(err) {
			t.Errorf("%s is %q (%v); want a path that is not there", name, path, err)
		}
	}
	for _, name := range []string{mainWorkflowCacheVar, ghEnvSharedCache, waitsProjectsEnv} {
		if dir, set := os.LookupEnv(name); !set || dir != "" {
			t.Errorf("%s is %q (set: %t); want it set and empty, as unset is not off", name, dir, set)
		}
	}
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

// mainLogProject is a project with a .swarm folder and the frame's names for it, as swarm.sh hands them
// over with a command it dispatches.
func mainLogProject(t *testing.T) (project string, env []string) {
	t.Helper()
	project = t.TempDir()
	if err := os.Mkdir(filepath.Join(project, ".swarm"), 0o755); err != nil {
		t.Fatal(err)
	}
	return project, []string{envDispatched + "=1", envHome + "=" + t.TempDir(), envProject + "=" + project,
		envBoard + "=" + project + "/docs", frameEnvEventsLog + "=" + project + "/.swarm/events.tsv"}
}

// mainLoggedLines is each events.tsv line of project as `<command>|<target>|<outcome and fields>`, its version
// field cut.
func mainLoggedLines(t *testing.T, project string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(project, ".swarm", "events.tsv"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	var lines []string
	for l := range strings.Lines(string(data)) {
		cols := strings.Split(strings.TrimSuffix(l, "\n"), "\t")
		if len(cols) != 5 {
			t.Fatalf("events.tsv has the line %q; want five columns", l)
		}
		lines = append(lines, cols[1]+"|"+cols[2]+"|"+tellVersion.ReplaceAllString(cols[4], ""))
	}
	return lines
}

// TestMainLogsTheDispatchedCommand: main() logs the one command swarm.sh dispatched, with ok, the first line
// it died with or its exit, and then its fields. It logs nothing for a helper bash runs (envDispatched
// empty) or a name bin/readonly/ alone holds, and hands envDispatched on to nothing it starts. If the line
// took the die's second line, or the prefix, or lost a field, or any other run logged, a case goes red.
func TestMainLogsTheDispatchedCommand(t *testing.T) {
	for _, c := range []struct {
		name, dispatched string
		readOnly         bool
		args             []string
		code             int
		want             []string
	}{
		{name: "ok", dispatched: "1", args: []string{"t1"}, want: []string{"wrapper-fixture|t1|ok"}},
		{name: "a die's first line, then the fields", dispatched: "1", code: 3,
			args: []string{"t2", "--field", "k=v", "--field", "two=a b", "--field", "none=", "--fail", "3", "--line", "it broke here\nsecond line"},
			want: []string{"wrapper-fixture|t2|it broke here ~~ k=v two=a_b none=-"}},
		{name: "a failure with no line", dispatched: "1", code: 3, args: []string{"t3", "--fail", "3"},
			want: []string{"wrapper-fixture|t3|failed (exit 3)"}},
		{name: "a helper", code: 3, args: []string{"t4", "--fail", "3", "--line", "L"}},
		{name: "read-only by its file alone", dispatched: "1", readOnly: true, code: 3, args: []string{"t5", "--fail", "3", "--line", "L"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			project, env := mainLogProject(t)
			home := t.TempDir()
			if c.readOnly {
				pullBoardWrite(t, filepath.Join(home, "bin", "readonly", "wrapper-fixture"), "wrapper-fixture writes nothing\n")
			}
			env = append(env, envHome+"="+home, envDispatched+"="+c.dispatched)
			code, _, stderr := runMain(t, env, "", append([]string{"wrapper-fixture"}, c.args...)...)
			if got := mainLoggedLines(t, project); code != c.code || !slices.Equal(got, c.want) {
				t.Errorf("code %d, logged %q, stderr %q; want %d, %q", code, got, stderr, c.code, c.want)
			}
		})
	}
}

// mainStopEntry is a fixture a signal stops: it starts a sh that says envDispatched, as the sh got it, and
// its pid, then sleeps, and waits for it.
const mainStopEntry = "main-stop"

// mainPipeEntry is a fixture that starts a sh which sends itself a SIGPIPE, and dies of how it ended.
const mainPipeEntry = "main-pipe"

func init() {
	register(mainStopEntry, entry{fixture: true, needsFrame: true, run: func(c *call) int {
		sh := exec.Command("sh", "-c", `echo "${`+envDispatched+`-unset} $$"; exec sleep 300`)
		sh.Stdout = c.stdout
		if err := sh.Run(); err != nil {
			return c.die(1, "the child ended: "+err.Error())
		}
		return 0
	}})
	register(mainPipeEntry, entry{fixture: true, needsFrame: true, run: func(c *call) int {
		if err := exec.Command("sh", "-c", "kill -PIPE $$").Run(); err != nil {
			return c.die(1, "the child ended: "+err.Error())
		}
		return 0
	}})
}

// TestMainLogsASignalInTheLabel: a TERM while herdr hangs on the lead's label, before the command's own work,
// ends a logged command with its interrupted line, records no label, leaves no herdr running and never runs the
// entry. If the label ran outside the log, the command would end with no line: this goes red.
func TestMainLogsASignalInTheLabel(t *testing.T) {
	root := leadRenameTestRoot(t)
	project, child := root+"/app", filepath.Join(t.TempDir(), "child")
	cmd := exec.Command(os.Args[0], "wrapper-fixture", "t1")
	cmd.Env = append(os.Environ(), runMainEnv+"=1", envDispatched+"=1", "SWARM_GH_VIA=", envHome+"="+root+"/plugin", envProject+"="+project,
		envBoard+"="+project+"/docs", "SWARMDEV_LEAD_DIR="+project+"/.swarm/lead", frameEnvEventsLog+"="+project+"/.swarm/events.tsv")
	for k, v := range leadRenameTestEnv(t, root, "app", filepath.Join(t.TempDir(), "log")) {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Env = append(cmd.Env, leadRenameWaitEnv+"=60", "LR_HANG="+child)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if data, err := os.ReadFile(child); err == nil && len(data) > 0 {
			break // the stub writes the file once its rename hangs
		}
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // it ends on the TERM, as below
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !st.Signaled() || st.Signal() != syscall.SIGTERM || out.Len()+errs.Len() != 0 {
		t.Errorf("the command ended %s, stdout %q, stderr %q; want a TERM's end and nothing said", cmd.ProcessState, out.String(), errs.String())
	}
	if got, want := mainLoggedLines(t, project), []string{"wrapper-fixture|t1|interrupted"}; !slices.Equal(got, want) {
		t.Errorf("logged %q; want %q", got, want)
	}
	if rec, err := os.ReadFile(project + "/.swarm/lead/workspace"); err == nil {
		t.Errorf("the label was recorded as %q; want no record", rec)
	}
	leadRenameTestGone(t, child)
}

// TestMainStartsNoEntryOnceTheRunEnds: a label cut by the stop returns, and the command it ran before does not
// start then. The label holds the lock frameStopEnd holds between its TERMs and the run's end, so that gap
// lasts. If the entry ran in it, a stopped command would begin its work: this goes red.
func TestMainStartsNoEntryOnceTheRunEnds(t *testing.T) {
	project := t.TempDir()
	ran, ended := make(chan struct{}, 1), make(chan struct{})
	table := map[string]entry{"e": {run: func(*call) int { ran <- struct{}{}; return 0 }}}
	c := &call{stdout: io.Discard, stderr: io.Discard, store: store.Files{}, dispatched: true, label: func() { frameStopHolds.Lock() },
		frame: frame{home: t.TempDir(), project: project, board: project + "/docs", eventsLog: project + "/.swarm/events.tsv"}}
	go func() { defer close(ended); run(table, []string{"e"}, c) }()
	select {
	case <-ran:
		t.Error("the command started once the run was ending")
		ran <- struct{}{}
	case <-time.After(2 * settle):
	}
	frameStopHolds.Unlock()
	<-ran
	<-ended
}

// TestMainLogsASignal: a TERM to a logged command ends it at once as the signal does, 143 to a shell, with
// one interrupted line, no temp file, and nothing it started left running. If the entry's own end were
// logged too, or its child outlived it, this goes red.
func TestMainLogsASignal(t *testing.T) {
	project, env := mainLogProject(t)
	tmp := t.TempDir()
	cmd := exec.Command(os.Args[0], mainStopEntry, "t1")
	cmd.Env = append(append(os.Environ(), runMainEnv+"=1", nextEnvTmp+"="+tmp), env...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var said string
	var pid int
	if _, err := fmt.Fscan(out, &said, &pid); err != nil || said != "unset" {
		t.Errorf("the child said %q, pid %d (%v); want %s unset for what a command starts", said, pid, err, envDispatched)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // it ends on the TERM, as below
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); !ok || !st.Signaled() || st.Signal() != syscall.SIGTERM {
		t.Errorf("the command ended %s; want a TERM's end", cmd.ProcessState)
	}
	if got, want := mainLoggedLines(t, project), []string{mainStopEntry + "|t1|interrupted"}; !slices.Equal(got, want) {
		t.Errorf("logged %q; want %q", got, want)
	}
	if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
		t.Errorf("it left %v in TMPDIR (%v); want nothing", left, err)
	}
	if pid > 0 {
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		frameStopGone(t, "the child", pid)
	}
}

// TestMainLogsPastAClosedPipe: a logged command whose stdout or stderr has no reader left runs to its end
// and logs it, and what it starts still ends on a SIGPIPE. If the write ended the process, as Go's default
// does, no line would be logged; if the signal were ignored, the child would live through its own.
func TestMainLogsPastAClosedPipe(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{name: "stdout", args: []string{"wrapper-fixture", "t1"}, want: "wrapper-fixture|t1|ok"},
		{name: "stderr", args: []string{"wrapper-fixture", "t2", "--fail", "3", "--line", "it broke"}, code: 3, want: "wrapper-fixture|t2|it broke"},
		{name: "a child", args: []string{mainPipeEntry, "t3"}, code: 1, want: mainPipeEntry + "|t3|the child ended: signal: broken pipe"},
	} {
		t.Run(c.name, func(t *testing.T) {
			project, env := mainLogProject(t)
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			_ = r.Close() // no reader is left
			defer func() { _ = w.Close() }()
			cmd := exec.Command(os.Args[0], c.args...)
			cmd.Env = append(append(os.Environ(), runMainEnv+"=1"), env...)
			cmd.Stdout, cmd.Stderr = w, w
			_ = cmd.Run() // its exit is read below
			if got := mainLoggedLines(t, project); cmd.ProcessState.ExitCode() != c.code || !slices.Equal(got, []string{c.want}) {
				t.Errorf("%s, logged %q; want exit %d, %q", cmd.ProcessState, got, c.code, c.want)
			}
		})
	}
}

// TestRunClosesTheRecordedName: a close by herdr's cut of a recorded name runs, and logs, under the full
// name, and says so. If the entry got the cut, or the line named it, this goes red.
func TestRunClosesTheRecordedName(t *testing.T) {
	project, _ := mainLogProject(t)
	name := strings.Repeat("b", closeagent.CutLen) + "-long"
	cut := name[:closeagent.CutLen]
	pullBoardWrite(t, filepath.Join(project, closeCutState, "t"), "w:1 "+name+"\n")
	var got []string
	table := map[string]entry{closeCommand: {run: func(c *call) int { got = c.args; return 0 }}}
	var errs bytes.Buffer
	c := &call{stderr: &errs, store: store.Files{}, dispatched: true,
		frame: frame{project: project, board: project + "/docs", eventsLog: project + "/.swarm/events.tsv"}}
	code := run(table, []string{closeCommand, cut, "met"}, c)
	if want := []string{name, "met"}; code != 0 || !slices.Equal(got, want) {
		t.Errorf("exit %d, the close ran with %q; want 0, %q", code, got, want)
	}
	if got, want := mainLoggedLines(t, project), []string{"close:met|" + name + "|ok"}; !slices.Equal(got, want) {
		t.Errorf("logged %q; want %q", got, want)
	}
	if want := fmt.Sprintf(closeCutMapped, cut, name, name); errs.String() != want {
		t.Errorf("stderr %q; want %q", errs.String(), want)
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
		"repo/.claude/swarm/config":  "board_dir = board\nmerge = agent\nrepos_dir = ..\ngh_api = rest\n",
		"repo/board/stories/a.md":    "---\nstatus: ready\n---\n",
		"plain/.claude/swarm/config": "board_dir = ../boards\n",
		"bad/.claude/swarm/config":   mainTestRemoved() + " = story\nmerge = maybe\n",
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

// mainPlugin is a plugin folder whose swarm.sh is this tree's, over this tree's bin/ and no binary.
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
	if err := os.Mkdir(plugin+"/bin", 0o755); err != nil {
		t.Fatal(err)
	}
	des, err := os.ReadDir(bin)
	if err != nil {
		t.Fatal(err)
	}
	for _, de := range des {
		if err := os.Symlink(bin+"/"+de.Name(), plugin+"/bin/"+de.Name()); err != nil {
			t.Fatal(err)
		}
	}
	return plugin
}

// A direct run of wrapper-fixture prints the frame `swarm.sh wrapper-fixture` prints in the same folder,
// every form of it, from a parent's leftovers too. If swarm.sh passed on a
// SWARMDEV_ name it was given, or set no SWARMDEV_HOME, a case goes red.
func TestMainBuildsTheFrameUnderSwarmSh(t *testing.T) {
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
// rest; an entry that needs no frame gets none, but the name swarm.sh was given always does, one with no
// entry too. If Refuse were skipped on a handed frame, the gate read the name's _ and not needsFrame, a
// dispatched name went by needsFrame, or one of the two exited 1, a case goes red.
func TestMainFrameStops(t *testing.T) {
	root := mainFixture(t)
	const noProject = "swarm: not in a swarm project: no .claude/swarm/config above here and not in a git repo\n"
	const scale = "swarm: SWARM_SLEEP_SCALE: 'fast' is not a number of at least 0.001\n"
	forbidden := func(dir string) string {
		return "swarm: SWARM_FORBID_PROJECT: " + dir + " is the checkout the tests run from, or a worktree of it; a test cd's into a project of its own, or names one in SWARM_PROJECT\n"
	}
	home, forbid, dispatched := "SWARMDEV_HOME=/plugin", "SWARM_FORBID_PROJECT="+root+"/repo", envDispatched+"=1"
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
		{"no project, a _ entry that needs none", "none", []string{home}, []string{"_agent-idle"}, "swarm: _agent-idle takes <state> <resume file> <pane>, and was given 0 argument(s)\nexit 2\n"},
		{"no project, version", "none", nil, []string{"version", "/plugin", "swarm-dev", "file://" + root + "/gone"}, "exit 0\n"},
		{"no project, no such entry", "none", nil, []string{"no-such-command"}, usageText + "exit 2\n"},
		{"no project, dispatched, no such entry", "none", []string{home, dispatched}, []string{"no-such-command"}, noProject + "exit 1\n"},
		{"no project, dispatched, no name", "none", []string{home, dispatched}, nil, noProject + "exit 1\n"},
		{"no project, dispatched, an entry that needs none", "none", []string{home, dispatched}, []string{"_agent-idle"}, noProject + "exit 1\n"},
		{"no plugin root", "repo", nil, []string{"config"}, "swarm: SWARMDEV_HOME is not set, so the plugin's folder is not known: run config through bin/swarm.sh\nexit 1\n"},
		{"a bad config, after its warning", "bad", []string{home}, []string{"config"},
			"swarm: warning: " + badConfig + ":1: " + mainTestRemoved() + " was removed and is ignored; delete the line\nswarm: " + badConfig + ":2: merge must be human or agent, not 'maybe'\nexit 1\n"},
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

// mainTestRemoved is a key an older swarm-dev read, which a config may still set and gets a warning
// for: the first of internal/config's golden removed-keys file, which that package holds equal to its list.
func mainTestRemoved() string {
	data, err := os.ReadFile("../../internal/config/testdata/golden/removed-keys")
	if err != nil {
		panic(err)
	}
	return strings.Fields(string(data))[0]
}
