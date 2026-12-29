package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// refsTestBound bounds each git run the tests' own setup makes.
const refsTestBound = 30 * time.Second

// refsTestLimit is how long an entry may take where its reads are bound to 1 s, or to refsTestDeadline:
// two such reads and wide slack for process starts on a loaded machine, far under the 30 s a read left
// unbound sleeps.
const refsTestLimit = 10 * time.Second

// refsTestDeadline is how far off TestRefsFetchBranchReportCut puts the report's deadline: room for a
// loaded machine to start the stub git and have it log the fetch before the cut.
const refsTestDeadline = 3 * time.Second

// refsGit runs git -C dir with args through the real adapter, and fails the test when it fails.
func refsGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: refsTestBound, Args: args})
	if err != nil || got.Code != 0 || got.TimedOut {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
	return strings.TrimSpace(got.Stdout)
}

// refsWorld is a clone at <root>/proj of a bare origin at <root>/origin.git, whose main has commits A
// then B, and whose story/p has P, a child of A that B does not hold. The clone has fetched main only,
// so story/p is origin's alone. git reads no config of the user's, and the report and bound variables
// are unset.
type refsWorld struct {
	root, proj, a, b, p string
}

func refsSetup(t *testing.T) refsWorld {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
		envReportEnd: "", envReportSkip: "", refsWaitEnv: "", "GIT_TERMINAL_PROMPT": "",
	} {
		t.Setenv(k, v)
	}
	root := t.TempDir()
	w := refsWorld{root: root, proj: filepath.Join(root, "proj")}
	seed, origin := filepath.Join(root, "seed"), filepath.Join(root, "origin.git")
	refsGit(t, root, "init", "-q", "-b", "main", seed)
	refsGit(t, seed, "commit", "-q", "--allow-empty", "-m", "a")
	w.a = refsGit(t, seed, "rev-parse", "HEAD")
	refsGit(t, seed, "checkout", "-q", "-b", "story/p")
	refsGit(t, seed, "commit", "-q", "--allow-empty", "-m", "p")
	w.p = refsGit(t, seed, "rev-parse", "HEAD")
	refsGit(t, seed, "checkout", "-q", "main")
	refsGit(t, seed, "commit", "-q", "--allow-empty", "-m", "b")
	w.b = refsGit(t, seed, "rev-parse", "HEAD")
	refsGit(t, root, "clone", "-q", "--bare", seed, origin)
	refsGit(t, root, "clone", "-q", "--no-local", "--single-branch", "--branch", "main", origin, w.proj)
	return w
}

// refsRun runs the binary's table with args, with no frame (neither entry needs one), and gives the exit
// code, stdout, stderr and how long it took.
func refsRun(args ...string) (int, string, string, time.Duration) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{}}
	start := clock.Real()
	code := run(entries, args, c)
	return code, out.String(), errs.String(), clock.Real().Sub(start)
}

// If _fetch-branch gave 1 for a branch origin lacks (stacked_parent would print could-not-check where
// the parent's branch is lost, and stacked_child would check origin's copy of a child that has none),
// gave 2 for an origin it cannot reach, left origin/<branch> unfetched, printed git's output, or gave 2
// for a usage error, a row goes red. Each runs real git against a local bare origin.
func TestRefsFetchBranchExits(t *testing.T) {
	w := refsSetup(t)
	notRepo := filepath.Join(w.root, "loose")
	if err := os.MkdirAll(notRepo, 0o700); err != nil {
		t.Fatal(err)
	}
	lost := filepath.Join(w.root, "lost")
	refsGit(t, w.root, "clone", "-q", w.proj, lost)
	refsGit(t, lost, "remote", "set-url", "origin", filepath.Join(w.root, "nowhere.git"))
	for _, tc := range []struct {
		name string
		args []string
		code int
		errs string
	}{
		{"a branch origin has, which the clone lacks", []string{w.proj, "story/p"}, 0, ""},
		{"a branch origin has, which the clone already holds", []string{w.proj, "main"}, 0, ""},
		{"a branch origin lacks", []string{w.proj, "story/gone"}, 2, ""},
		{"an origin that cannot be reached", []string{lost, "main"}, 1, ""},
		{"a dir that is no git repo", []string{notRepo, "main"}, 1, ""},
		{"no branch", []string{w.proj}, 1, "swarm: _fetch-branch takes <dir> <branch>, the dir not empty, and was given 1 argument(s): \"" + w.proj + "\"\n"},
		{"an empty dir", []string{"", "main"}, 1, "swarm: _fetch-branch takes <dir> <branch>, the dir not empty, and was given 2 argument(s): \"\" \"main\"\n"},
		{"a third argument", []string{w.proj, "main", "x"}, 1, "swarm: _fetch-branch takes <dir> <branch>, the dir not empty, and was given 3 argument(s): \"" + w.proj + "\" \"main\" \"x\"\n"},
	} {
		code, out, errs, _ := refsRun(append([]string{"_fetch-branch"}, tc.args...)...)
		if code != tc.code || out != "" || errs != tc.errs {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, code, out, errs, tc.code, tc.errs)
		}
	}
	if got := refsGit(t, w.proj, "rev-parse", "refs/remotes/origin/story/p"); got != w.p {
		t.Errorf("after the fetch, origin/story/p is %q, want origin's %q", got, w.p)
	}
}

// If _ref-in read a commit not in the branch as in it, or a ref git cannot resolve as either answer, or
// passed a word git would take as an option on to merge-base, a row goes red: fix_superseded would
// retire a fix that nothing covers, and stacked_child would skip a merge the child needs.
func TestRefsRefInExits(t *testing.T) {
	w := refsSetup(t)
	for _, tc := range []struct {
		name string
		args []string
		code int
		errs string
	}{
		{"A is in main", []string{w.proj, w.a, "main"}, 0, ""},
		{"B is in main, its own head", []string{w.proj, w.b, "main"}, 0, ""},
		{"B is not in A", []string{w.proj, w.b, w.a}, 1, ""},
		{"P, which the clone lacks, cannot be told", []string{w.proj, w.p, "main"}, 2, ""},
		{"a branch that does not resolve cannot be told", []string{w.proj, w.a, "origin/story/gone"}, 2, ""},
		{"a ref git would read as an option", []string{w.proj, "--independent", "main"}, 2,
			"swarm: _ref-in: '--independent' or 'main' starts with -, which git would read as an option\n"},
		{"a branch git would read as an option", []string{w.proj, w.a, "-q"}, 2,
			"swarm: _ref-in: '" + w.a + "' or '-q' starts with -, which git would read as an option\n"},
		{"two arguments", []string{w.proj, w.a}, 2, "swarm: _ref-in takes <dir> <ref> <branch>, the dir not empty, and was given 2 argument(s): \"" + w.proj + "\" \"" + w.a + "\"\n"},
		{"an empty dir", []string{"", w.a, "main"}, 2, "swarm: _ref-in takes <dir> <ref> <branch>, the dir not empty, and was given 3 argument(s): \"\" \"" + w.a + "\" \"main\"\n"},
	} {
		code, out, errs, _ := refsRun(append([]string{"_ref-in"}, tc.args...)...)
		if code != tc.code || out != "" || errs != tc.errs {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, code, out, errs, tc.code, tc.errs)
		}
	}
}

// refsStub puts a git first on PATH that appends `<subcommand> prompt=<GIT_TERMINAL_PROMPT>` to
// <root>/git.log for each call, then, for each subcommand hang names, starts a child that sleeps 30 s
// holding git's output, as an ssh a fetch starts does, adds its pid to <root>/children, and sleeps 30
// s itself. It runs the real git for the rest, and does nothing with no argument. It gives the log's path.
func refsStub(t *testing.T, root string, hang ...string) string {
	t.Helper()
	real, err := git.Repo{}.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin, log := filepath.Join(root, "stub"), filepath.Join(root, "git.log")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	// git -C <dir> <subcommand>: the subcommand is the third word.
	script := "#!/bin/sh\n[ $# -gt 0 ] || exit 0\necho \"$3 prompt=${GIT_TERMINAL_PROMPT-unset}\" >> " + strconv.Quote(log) + "\ncase \"$3\" in\n"
	for _, h := range hang {
		script += "  " + h + ") sleep 30 & echo $! >> " + strconv.Quote(filepath.Join(root, refsChildren)) + "; exec sleep 30 ;;\n"
	}
	script += "esac\nexec " + strconv.Quote(real) + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	// macOS checks a new script on its first run, for seconds on a busy machine: run it once here, with no
	// argument, so a read's bound is not spent on the check.
	if err := exec.Command(filepath.Join(bin, "git")).Run(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// refsChildren is the file under the stub's root that holds the pid of each child a hung read started.
const refsChildren = "children"

// refsChildrenGone fails the test for each child the stub's hung reads started that still runs 3 s on,
// and kills it. If the entries ran git outside a group of its own, the bound's kill would reach git
// alone, and each child, as a real ssh would, would live out its 30 s.
func refsChildrenGone(t *testing.T, root string) {
	t.Helper()
	for _, f := range strings.Fields(refsRead(t, filepath.Join(root, refsChildren))) {
		pid, err := strconv.Atoi(f)
		if err != nil {
			t.Fatal(err)
		}
		gone := false
		for end := clock.Real().Add(3 * time.Second); !gone && clock.Real().Before(end); time.Sleep(50 * time.Millisecond) {
			gone = syscall.Kill(pid, 0) == syscall.ESRCH
		}
		if !gone {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Errorf("the child %d of a hung read still runs 3 s after the entry returned; want it killed with git's group", pid)
		}
	}
}

// refsRead gives a file's text, "" when it is not there.
func refsRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// Under a report's deadline refsTestDeadline away, a fetch that hangs is cut there, the ls-remote after it never
// starts, and the skip file names both, as status's git wrapper named them. If the entry took
// RefReadWait or the seam under a report, the fetch would run its 30 s and the ls-remote would start;
// if it gave ls-remote a fresh bound, the log would hold it; if it named neither cut, or named them to
// no skip file, the report's skipped line would miss them; and if git lost the process's environment,
// stacked_lines' GIT_TERMINAL_PROMPT=0 would not reach it. Each goes red.
func TestRefsFetchBranchReportCut(t *testing.T) {
	w := refsSetup(t)
	log := refsStub(t, w.root, "fetch", "ls-remote")
	skip := filepath.Join(w.root, "skip")
	end := strconv.FormatFloat(float64(clock.Real().Add(refsTestDeadline).UnixMilli())/1000, 'f', 3, 64)
	t.Setenv(envReportEnd, end)
	t.Setenv(envReportSkip, skip)
	t.Setenv(refsWaitEnv, "30")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	code, out, errs, took := refsRun("_fetch-branch", w.proj, "story/p")
	if code != 1 || out != "" || errs != "" || took > refsTestLimit {
		t.Errorf("exit %d, stdout %q, stderr %q, took %v; want 1, nothing, nothing, under %v", code, out, errs, took, refsTestLimit)
	}
	if got := refsRead(t, log); got != "fetch prompt=0\n" {
		t.Errorf("git ran %q; want the fetch alone, with GIT_TERMINAL_PROMPT=0", got)
	}
	if got := refsRead(t, skip); got != "git fetch\ngit ls-remote\n" {
		t.Errorf("the skip file holds %q; want git fetch then git ls-remote", got)
	}
	refsChildrenGone(t, w.root)
	// A deadline already passed starts no read at all, and names both.
	if err := os.Remove(skip); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	t.Setenv(envReportEnd, "1.000")
	if code, _, _, _ := refsRun("_fetch-branch", w.proj, "story/p"); code != 1 || refsRead(t, log) != "" || refsRead(t, skip) != "git fetch\ngit ls-remote\n" {
		t.Errorf("a passed deadline: exit %d, git ran %q, skip file %q; want 1, nothing, git fetch then git ls-remote",
			code, refsRead(t, log), refsRead(t, skip))
	}
}

// With no report, SWARM_REF_READ_WAIT=1 bounds each read: the hung fetch and the ls-remote after it are
// each cut at 1 s, and the hung merge-base too, and nothing goes to a skip file. If the entries ignored
// the seam, each read would run its 30 s and the time check goes red; if _fetch-branch skipped the
// ls-remote after a cut fetch, or wrote a skip file outside a report, a check goes red too.
func TestRefsWaitBoundsEachRead(t *testing.T) {
	w := refsSetup(t)
	log := refsStub(t, w.root, "fetch", "ls-remote", "merge-base")
	skip := filepath.Join(w.root, "skip")
	t.Setenv(envReportSkip, skip)
	t.Setenv(refsWaitEnv, "1")
	code, _, _, took := refsRun("_fetch-branch", w.proj, "story/p")
	if code != 1 || took > refsTestLimit || refsRead(t, log) != "fetch prompt=\nls-remote prompt=\n" || refsRead(t, skip) != "" {
		t.Errorf("_fetch-branch: exit %d, took %v, git ran %q, skip file %q; want 1, under %v, fetch then ls-remote, none",
			code, took, refsRead(t, log), refsRead(t, skip), refsTestLimit)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	code, _, _, took = refsRun("_ref-in", w.proj, w.a, "main")
	if code != 2 || took > refsTestLimit || refsRead(t, log) != "merge-base prompt=\n" {
		t.Errorf("_ref-in: exit %d, took %v, git ran %q; want 2, under %v, merge-base", code, took, refsRead(t, log), refsTestLimit)
	}
	if n := len(strings.Fields(refsRead(t, filepath.Join(w.root, refsChildren)))); n != 3 {
		t.Errorf("the hung reads started %d children; want 3, one each for fetch, ls-remote and merge-base", n)
	}
	refsChildrenGone(t, w.root)
}

// refsWaitFor waits up to refsTestBound for path to hold want, polling, and fails the test when it does
// not.
func refsWaitFor(t *testing.T, path, want string) {
	t.Helper()
	for end := clock.Real().Add(refsTestBound); !strings.Contains(refsRead(t, path), want); time.Sleep(20 * time.Millisecond) {
		if clock.Real().After(end) {
			t.Fatalf("%s did not hold %q within %v; it holds %q", path, want, refsTestBound, refsRead(t, path))
		}
	}
}

// A TERM or an INT sent to the binary alone, while its git hangs, ends the read at once: the binary exits
// 128 plus the signal, as within did, and git's group, the hung read's child in it, is killed with it. If
// the binary died at Go's default, git and its child, in a group of their own that gets none of the
// caller's signals, would run on with no bound; if it went on to the ls-remote, or named the stopped
// fetch in the report's skip file, a check goes red too. The binary runs as a child of the test, as bash
// runs it.
func TestRefsStopKillsGroup(t *testing.T) {
	w := refsSetup(t)
	log := refsStub(t, w.root, "fetch", "ls-remote", "merge-base")
	skip := filepath.Join(w.root, "skip")
	end := strconv.FormatFloat(float64(clock.Real().Add(time.Minute).UnixMilli())/1000, 'f', 3, 64)
	for _, tc := range []struct {
		name string
		sig  syscall.Signal
		args []string
		env  []string
		read string
	}{
		{"a TERM during _fetch-branch's fetch, under a report", syscall.SIGTERM, []string{"_fetch-branch", w.proj, "story/p"},
			[]string{envReportEnd + "=" + end, envReportSkip + "=" + skip}, "fetch"},
		{"an INT during _ref-in's merge-base", syscall.SIGINT, []string{"_ref-in", w.proj, w.a, "main"}, nil, "merge-base"},
	} {
		for _, f := range []string{log, filepath.Join(w.root, refsChildren), skip} {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(os.Args[0], tc.args...)
		base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
		cmd.Env = append(append(base, runMainEnv+"=1"), tc.env...)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		exited := make(chan struct{})
		go func() {
			_ = cmd.Wait() // its exit is read from ProcessState
			close(exited)
		}()
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			<-exited
		})
		refsWaitFor(t, filepath.Join(w.root, refsChildren), "\n")
		if err := cmd.Process.Signal(tc.sig); err != nil {
			t.Fatal(err)
		}
		select {
		case <-exited:
		case <-time.After(refsTestLimit):
			t.Fatalf("%s: the binary did not end within %v of the signal", tc.name, refsTestLimit)
		}
		if code, want := cmd.ProcessState.ExitCode(), 128+int(tc.sig); code != want || refsRead(t, log) != tc.read+" prompt=\n" || refsRead(t, skip) != "" {
			t.Errorf("%s: %s, git ran %q, skip file %q; want exit %d, %s alone, none", tc.name, cmd.ProcessState, refsRead(t, log), refsRead(t, skip), want, tc.read)
		}
		refsChildrenGone(t, w.root)
	}
}
