package main

// swarm.sh waits --projects (waits_projects.go), over waits_test.go's fixture with real runs, and over a stub
// swarm.sh whose run each project's name picks.

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// waitsProjectsTestStub is the swarm.sh of a plugin whose waits prints the project it was given and the
// variables it must not get, fails as die does for bad and with no word for mute, and hangs for slow, its pid
// in $WAITS_PROJECTS_PID.
const waitsProjectsTestStub = `#!/bin/bash
[ "$*" = waits ] || exit 9
case "${SWARM_PROJECT##*/}" in
  bad) echo "swarm: a warning" >&2; echo "swarm: no board there" >&2; exit 1 ;;
  mute) exit 7 ;;
  slow) echo $$ > "${WAITS_PROJECTS_PID}"; exec sleep 120 ;;
esac
echo "Waiting on you"
echo "  ${SWARM_PROJECT##*/} log=${SWARM_GH_LOG-unset} cache=${SWARM_WORKFLOW_CACHE-unset} via=${SWARM_GH_VIA-unset}"
`

// waitsProjectsTestList makes a project of each name under a new root, lists them in that order, and gives the
// root. The list is $root/projects.
func waitsProjectsTestList(t *testing.T, names ...string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	tellMust(t, err)
	list := ""
	for _, n := range names {
		tellWrite(t, filepath.Join(root, n, ".claude", "swarm", "config"), "")
		list += filepath.Join(root, n) + "\n"
	}
	tellWrite(t, filepath.Join(root, "projects"), list)
	t.Setenv(waitsProjectsEnv, filepath.Join(root, "projects"))
	return root
}

// waitsProjectsTestHome is a plugin with the stub swarm.sh, and names the stub's pid file.
func waitsProjectsTestHome(t *testing.T) (home, pid string) {
	t.Helper()
	home = t.TempDir()
	tellMust(t, os.Mkdir(filepath.Join(home, "bin"), 0o755))
	writeExecutable(t, filepath.Join(home, "bin", "swarm.sh"), waitsProjectsTestStub)
	pid = filepath.Join(home, "pid")
	t.Setenv("WAITS_PROJECTS_PID", pid)
	return home, pid
}

// waitsProjectsTestCall is a waits --projects call of home's from the project /p, and its two streams.
func waitsProjectsTestCall(home string, args ...string) (c *call, out, errs *bytes.Buffer) {
	out, errs = &bytes.Buffer{}, &bytes.Buffer{}
	return &call{args: append([]string{waitsProjectsFlag}, args...), stdin: strings.NewReader(""), stdout: out, stderr: errs,
		store: store.Files{}, frame: frame{home: home, project: "/p"}}, out, errs
}

// waitsProjectsTestAlive says whether process pid, read from file, still runs.
func waitsProjectsTestAlive(t *testing.T, file string) bool {
	t.Helper()
	data, err := os.ReadFile(file)
	tellMust(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	tellMust(t, err)
	return store.Files{}.Alive(pid)
}

// waitsProjectsTestRun runs swarm.sh waits --projects as a process of its own, with real runs, over fx's project,
// a folder that has gone and a project with the one lead story ask, and gives what it printed. Each run's
// deadline is seconds. The one PR is fx.proj's, so its run alone calls gh: with logged, the log of that call in
// its own project must be the one file the run leaves, and without, no file is.
func waitsProjectsTestRun(t *testing.T, fx statusTestFx, seconds string, logged bool) (got, gone, last string) {
	t.Helper()
	// In the list's order, proj, gone-b and a, no two are sorted.
	last, gone = filepath.Join(fx.root, "a"), filepath.Join(fx.root, "gone-b")
	tellWrite(t, last+"/.claude/swarm/config", "")
	tellWrite(t, last+"/docs/stories/ask.md", "---\nstatus: ready\nkind: lead\n---\n\n# ask\n")
	list := filepath.Join(fx.root, "projects")
	text := fx.proj + "\n" + gone + "\n" + last + "\n"
	tellWrite(t, list, text)
	before := waitsTestFiles(t, fx.proj) + waitsTestFiles(t, last)
	cmd := exec.Command("bash", fx.swarm, "waits", "--projects")
	cmd.Dir, cmd.Env = last, nextArmsEnv(fx.nextArmsFx, "SWARMDEV_BIN="+os.Args[0], runMainEnv+"=1", "HERDR_ENV=1",
		waitsProjectsEnv+"="+list, "GIT_CEILING_DIRECTORIES="+fx.root, nextEnvSeconds+"="+seconds)
	said, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("waits --projects: %v\n%s", err, said)
	}
	diff := waitsTestDiff(before, waitsTestFiles(t, fx.proj)+waitsTestFiles(t, last))
	if log := strings.HasPrefix(diff, "+ "+fx.proj+"/.swarm/gh-calls.tsv ") && strings.Count(diff, "\n") == 1; log != logged || !logged && diff != "" {
		t.Errorf("waits --projects changed the projects' files:\n%swant the log of %s's gh calls alone: %t", diff, fx.proj, logged)
	}
	if data, err := os.ReadFile(list); err != nil || string(data) != text {
		t.Errorf("waits --projects left the list as %q (%v); want %q", data, err, text)
	}
	return string(said), gone, last
}

// Three listed projects, the second's folder removed: the own waits of the two others, in the file's order,
// and the second named as gone, with the list and each project left as they were but for the log of the gh calls.
// The first's gh fails, so its PR is not checked. Skip the missing one, sort the list, or run a child in this
// project's place, and it goes red.
func TestWaitsProjects(t *testing.T) {
	fx := waitsTestFx(t)
	got, gone, last := waitsProjectsTestRun(t, fx, "120", true)
	if !strings.HasPrefix(got, fx.proj+"\nWaiting on you\n  lead: l, waiting 2 d, ") ||
		!strings.Contains(got, "\n  not ready: awaiting your merge: r "+waitsTestPR+", waiting 3 h (not checked: the PR: ") ||
		!strings.Contains(got, "\n\n"+gone+"\n  gone: no such folder\n\n"+last+"\nWaiting on you\n  lead: ask, ") ||
		strings.Count(got, "Waiting on you\n") != 2 {
		t.Errorf("waits --projects printed\n%s\nwant the two sections in the list's order, and %s as gone between them", got, gone)
	}
}

// A project whose gh hangs ends its PR check at its own deadline, inside the bound on its run: its section still
// has every row, and so does the next project's. If the bound cut that run first, or the check were waited out,
// this goes red: gh sleeps far past both.
func TestWaitsProjectsSlowCheck(t *testing.T) {
	fx := waitsTestFx(t)
	closeTestWrite(t, fx.root+"/bin/gh", "#!/bin/sh\nexec sleep 120\n")
	began := time.Now()
	got, _, last := waitsProjectsTestRun(t, fx, "5", false) // a gh that is killed logs no call
	if took := time.Since(began); took > 60*time.Second {
		t.Errorf("waits --projects took %v: the hung check was not cut", took)
	}
	if !strings.HasPrefix(got, fx.proj+"\nWaiting on you\n  lead: l, ") ||
		!strings.Contains(got, "\n  not ready: awaiting your merge: r "+waitsTestPR+", ") ||
		!strings.Contains(got, "\nskipped (over 5 s): ") || !strings.Contains(got, waitsReadyRead+"\n") ||
		!strings.Contains(got, "\n\n"+last+"\nWaiting on you\n  lead: ask, ") {
		t.Errorf("waits --projects printed\n%s\nwant both sections whole, the first's PR not checked", got)
	}
}

// Whatever a listed project cannot give is named with why, and the others still print. If a failed or a hung
// run were left out, printed as nothing waiting, or held the others up, or a hung one ran on, this goes red.
func TestWaitsProjectsNamed(t *testing.T) {
	home, pid := waitsProjectsTestHome(t)
	root := waitsProjectsTestList(t, "one", "bad", "slow", "mute", "two")
	tellMust(t, os.Mkdir(filepath.Join(root, "plain"), 0o755))
	c, out, errs := waitsProjectsTestCall(home)
	names := []string{"one", "bad", "slow", "mute", "plain", "projects", "two"}
	listed := []string{"relative"}
	for _, n := range names {
		listed = append(listed, filepath.Join(root, n))
	}
	const bound = 5 * time.Second // ample for the stub's other runs, which end at once
	if code := waitsProjectsRun(c, listed, bound); code != 0 {
		t.Errorf("waits --projects exited %d; want 0", code)
	}
	row := " log=unset cache= via=unset\n"
	want := strings.Join([]string{
		"relative\n  could not be read: not an absolute path\n",
		root + "/one\nWaiting on you\n  one" + row,
		root + "/bad\n  could not be read: no board there\n",
		root + "/slow\n  could not be read: it ran past 5s\n",
		root + "/mute\n  could not be read: its swarm.sh waits exited 7\n",
		root + "/plain\n  no swarm config there\n",
		root + "/projects\n  could not be read: not a folder\n",
		root + "/two\nWaiting on you\n  two" + row,
	}, "\n")
	if out.String() != want {
		t.Errorf("waits --projects printed\n%s\nwant\n%s", out, want)
	}
	if got := errs.String(); got != "swarm: a warning\nswarm: no board there\n" {
		t.Errorf("waits --projects said %q; want what the failed run said", got)
	}
	if waitsProjectsTestAlive(t, pid) {
		t.Error("the run that was cut still runs")
	}
}

// A child gets none of what mainGhEnv set for this project, so each keeps its own gh log and cache, and knows
// another swarm.sh runs it. A cache folder the user chose stays. If a name were left in place, or the user's own
// dropped, this goes red.
func TestWaitsProjectsOwnCaches(t *testing.T) {
	home, _ := waitsProjectsTestHome(t)
	root := waitsProjectsTestList(t, "one")
	for _, name := range []string{"PATH", "SWARM_GH_LOG", "SWARM_GH_VIA"} {
		t.Setenv(name, os.Getenv(name)) // mainGhEnv sets them in this process: the test's end puts them back
	}
	for cache, want := range map[string]string{"": "unset", "/mine": "/mine"} {
		t.Setenv(waitsProjectsCacheEnv, cache)
		if cache == "" {
			tellMust(t, os.Unsetenv(waitsProjectsCacheEnv))
		}
		c, out, _ := waitsProjectsTestCall(home)
		c.frame.env = map[string]string{}
		mainGhEnv([]string{waitsEntry}, c.frame)
		if os.Getenv("SWARM_GH_LOG") == "" || os.Getenv(waitsProjectsCacheEnv) == "" {
			t.Fatal("mainGhEnv set no gh log or no cache")
		}
		code := waitsCmd(c)
		if row := root + "/one\nWaiting on you\n  one log=unset cache=" + want + " via=swarm.sh waits\n"; code != 0 || out.String() != row {
			t.Errorf("with the user's cache %q waits --projects exited %d and printed\n%s\nwant\n%s", cache, code, out, row)
		}
	}
}

// What the list itself gives, before any project runs. If an empty list read as nothing waiting, a link were
// followed, a read made $HOME/.swarm, or an argument were passed over, its case goes red.
func TestWaitsProjectsList(t *testing.T) {
	home, _ := waitsProjectsTestHome(t)
	for name, tc := range map[string]struct {
		set       func(t *testing.T, dir string)
		args      []string
		code      int
		out, errs string
	}{
		"off": {set: func(t *testing.T, _ string) { t.Setenv(waitsProjectsEnv, "") }, out: waitsProjectsOff + "\n"},
		"no file": {set: func(t *testing.T, dir string) {
			t.Setenv(waitsProjectsEnv, "")
			tellMust(t, os.Unsetenv(waitsProjectsEnv))
			t.Setenv("HOME", dir)
		}, out: waitsProjectsNone + "\n"},
		"a link": {set: func(t *testing.T, dir string) {
			tellMust(t, os.Symlink(dir+"/target", dir+"/link"))
			t.Setenv(waitsProjectsEnv, dir+"/link")
		}, code: 1, errs: "swarm: waits: the list of projects could not be read: "},
		"an argument": {args: []string{"x"}, code: exitUsage, errs: "swarm: usage: swarm.sh waits ["},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.set != nil {
				tc.set(t, dir)
			}
			c, out, errs := waitsProjectsTestCall(home, tc.args...)
			if code := waitsCmd(c); code != tc.code || out.String() != tc.out || !strings.HasPrefix(errs.String(), tc.errs) || tc.errs == "" && errs.Len() > 0 {
				t.Errorf("waits --projects exited %d, printed %q and said %q; want %d, %q and %q", code, out, errs, tc.code, tc.out, tc.errs)
			}
			if _, err := os.Lstat(dir + "/.swarm"); err == nil {
				t.Error("the read made $HOME/.swarm")
			}
		})
	}
}

// A TERM ends each project's run with the command. If a run were left behind, or the command waited for it, this
// goes red.
func TestWaitsProjectsSignal(t *testing.T) {
	home, pid := waitsProjectsTestHome(t)
	root := waitsProjectsTestList(t, "slow")
	cmd := exec.Command(os.Args[0], "waits", "--projects")
	cmd.Env = append(os.Environ(), runMainEnv+"=1", "SWARMDEV_HOME="+home, "SWARMDEV_PROJECT="+root, "SWARMDEV_BOARD="+root)
	var out bytes.Buffer
	cmd.Stdout = &out
	tellMust(t, cmd.Start())
	for range 600 {
		if data, _ := os.ReadFile(pid); len(data) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	tellMust(t, cmd.Process.Signal(syscall.SIGTERM))
	_ = cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 143 || out.Len() > 0 {
		t.Errorf("on a TERM waits --projects exited %d and printed %q; want 143 and nothing", code, out.String())
	}
	if waitsProjectsTestAlive(t, pid) {
		t.Error("the project's run is still going")
	}
}

// The list names folders of this machine, so a handover leaves it out, at its own path and inside the project's
// .swarm/. If a handover copied it, this goes red.
func TestWaitsProjectsNotHandedOver(t *testing.T) {
	root, proj, environ := handoverProject(t)
	t.Setenv("HOME", root)
	for _, list := range []string{root + "/.swarm/projects", proj + "/.swarm/projects"} {
		tellWrite(t, list, "/a/listed/project\n")
	}
	out := filepath.Join(root, "h")
	if got := runFixture(t, environ, "", "handover", out); got.code != 0 {
		t.Fatalf("handover: code %d, %q", got.code, got.stderr)
	}
	tellMust(t, filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.Contains(handoverRead(t, p), "/a/listed/project") || d.Name() == "projects" {
			t.Errorf("the handover holds the list of projects, in %s", p)
		}
		return nil
	}))
}
