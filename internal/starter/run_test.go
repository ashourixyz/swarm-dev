// Package starter runs the real bin/swarm.sh and bin/binary.sh, under the bash on PATH. It holds tests only.
package starter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// runProbeVar makes TestMain stand in for the swarm binary: runProbePrint prints a runProbe, and
// runProbeWait prints one, then waits for a signal and exits with its code in runSignals. A script cannot
// stand in, as the kernel's #! handling drops argv[0]. swarm.sh unsets each stray SWARMDEV_ name, so it is none.
const (
	runProbeVar   = "STARTER_RUN_PROBE"
	runProbePrint = "print"
	runProbeWait  = "wait"
)

const (
	runTimeout  = 2 * time.Minute // for one run of swarm.sh, a go build included
	runWaitMax  = time.Minute     // how long a waiting stand-in lives when no signal comes
	runBinVar   = "SWARMDEV_BIN"
	runMergeURL = "https://github.com/o/r/pull/1"
)

// runProbe is what the stand-in prints of its own start.
type runProbe struct {
	Args []string
	Pid  int
	Env  []string
}

// runSignals gives the exit code of the waiting stand-in for each signal, none of them bash's 128+N.
var runSignals = map[os.Signal]int{syscall.SIGINT: 71, syscall.SIGTERM: 72, syscall.SIGHUP: 73}

// TestMain runs the stand-in when runProbeVar asks for it, else the package's tests.
func TestMain(m *testing.M) {
	mode := os.Getenv(runProbeVar)
	if mode == "" {
		os.Exit(m.Run())
	}
	got := make(chan os.Signal, 1)
	signal.Notify(got, slices.Collect(maps.Keys(runSignals))...) // before it prints, so no signal comes too early
	if err := json.NewEncoder(os.Stdout).Encode(runProbe{Args: os.Args, Pid: os.Getpid(), Env: os.Environ()}); err != nil {
		os.Exit(9)
	}
	if mode == runProbeWait {
		select {
		case sig := <-got:
			os.Exit(runSignals[sig])
		case <-time.After(runWaitMax):
			os.Exit(9)
		}
	}
	os.Exit(0)
}

func runMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// runWrite writes text to path, making its folder.
func runWrite(t *testing.T, path, text string) {
	t.Helper()
	runMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	runMust(t, os.WriteFile(path, []byte(text), 0o644))
}

// runProgram writes a program to path. The lock keeps a child forked meanwhile from holding it open, when
// Linux refuses to run it.
func runProgram(t *testing.T, path, text string) {
	t.Helper()
	runMust(t, os.MkdirAll(filepath.Dir(path), 0o755))
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(text), 0o755)
	syscall.ForkLock.RUnlock()
	runMust(t, err)
}

// runSelf is this test binary, the stand-in for the swarm binary.
func runSelf(t *testing.T) string {
	t.Helper()
	self, err := os.Executable()
	runMust(t, err)
	return self
}

// runBash is the bash on PATH, by its path, for a run whose own PATH has none.
func runBash(t *testing.T) string {
	t.Helper()
	bash, err := exec.LookPath("bash")
	runMust(t, err)
	return bash
}

// runFixture is a copy of the plugin and a folder to call it from.
type runFixture struct {
	*testing.T
	root, tree, cwd string
	stubs           string // stub programs, first on PATH
	log             string // a line "<program> <args>" for each start of a stub
}

// newRunFixture copies bin/ and .claude-plugin/ to <root>/<at>: an installed copy, as it has no source and no
// .git. Its stub gh, curl and go only log and fail.
func newRunFixture(t *testing.T, at string) runFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	runMust(t, err)
	f := runFixture{T: t, root: root, tree: filepath.Join(root, at), cwd: filepath.Join(root, "cwd"),
		stubs: filepath.Join(root, "stubs"), log: filepath.Join(root, "log")}
	for _, dir := range []string{"bin", ".claude-plugin"} {
		runMust(t, os.CopyFS(filepath.Join(f.tree, dir), os.DirFS(filepath.Join("..", "..", dir))))
	}
	runMust(t, os.Mkdir(f.cwd, 0o755))
	for _, name := range []string{"gh", "curl", "go"} {
		f.stub(name, "exit 1")
	}
	return f
}

// stub puts a program first on PATH that logs its call, then runs body.
func (f runFixture) stub(name, body string) {
	f.Helper()
	runProgram(f.T, filepath.Join(f.stubs, name), "#!/bin/sh\necho \""+name+" $*\" >> '"+f.log+"'\n"+body+"\n")
}

// calls counts the logged stub calls that start with prefix, "" for every call.
func (f runFixture) calls(prefix string) int {
	f.Helper()
	log, err := os.ReadFile(f.log)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		f.Fatal(err)
	}
	n := 0
	for line := range strings.Lines(string(log)) {
		if strings.HasPrefix(line, prefix) {
			n++
		}
	}
	return n
}

// noCalls fails the test when a run started gh, curl or go.
func (f runFixture) noCalls() {
	f.Helper()
	if n := f.calls(""); n != 0 {
		log, _ := os.ReadFile(f.log)
		f.Errorf("the runs started %d programs, want none:\n%s", n, log)
	}
}

// env is a run's whole environment: this process's HOME, TMPDIR and Go cache, the stubs first on PATH, then
// more, whose later entries win.
func (f runFixture) env(more ...string) []string {
	env := []string{"PATH=" + f.stubs + ":" + os.Getenv("PATH")}
	for _, name := range []string{"HOME", "TMPDIR", "GOCACHE"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	return append(env, more...)
}

// probed is env for a run whose binary is this test binary.
func (f runFixture) probed(more ...string) []string {
	f.Helper()
	return f.env(append([]string{runProbeVar + "=" + runProbePrint, runBinVar + "=" + runSelf(f.T)}, more...)...)
}

// runResult is one run's end.
type runResult struct {
	code           int
	stdout, stderr string
}

// runArgv runs argv in dir with env as its whole environment and stdin empty.
func runArgv(t *testing.T, dir string, env []string, argv ...string) runResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var out, errs bytes.Buffer
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, &out, &errs
	var exit *exec.ExitError
	if err := cmd.Run(); ctx.Err() != nil || err != nil && !errors.As(err, &exit) {
		t.Fatalf("%q did not run to its end: %v, %v\n%s", argv, err, ctx.Err(), errs.String())
	}
	return runResult{cmd.ProcessState.ExitCode(), out.String(), errs.String()}
}

// swarm runs the copy's swarm.sh with args.
func (f runFixture) swarm(env []string, args ...string) runResult {
	f.Helper()
	return runArgv(f.T, f.cwd, env, append([]string{runBash(f.T), f.tree + "/bin/swarm.sh"}, args...)...)
}

// runRead reads the stand-in's report out of what a run printed, past anything a terminal echoed before it.
func runRead(t *testing.T, r runResult) runProbe {
	t.Helper()
	var p runProbe
	_, text, _ := strings.Cut(r.stdout, "{")
	if err := json.NewDecoder(strings.NewReader("{" + text)).Decode(&p); err != nil || r.code != 0 {
		t.Fatalf("the stand-in did not run: %v, exit %d\nstdout %q\nstderr %q", err, r.code, r.stdout, r.stderr)
	}
	return p
}

// handed gives the SWARMDEV_ names the stand-in was handed, sorted.
func (p runProbe) handed() []string {
	return slices.Sorted(func(yield func(string) bool) {
		for _, kv := range p.Env {
			if strings.HasPrefix(kv, "SWARMDEV_") && !yield(kv) {
				return
			}
		}
	})
}

// If swarm.sh passed on a SWARMDEV_ name its caller left, dropped one of the two it keeps, or gave merge
// another install or no terminal flags, this goes red.
func TestRunHandsTheBinaryItsNames(t *testing.T) {
	t.Parallel()
	f := newRunFixture(t, "tree")
	env := f.probed("SWARMDEV_HOME=/stale", "SWARMDEV_PROJECT=/stale", "SWARMDEV_CFG_merge=stale", "SWARMDEV_SRC_stray=stale",
		"SWARMDEV_STDIN_TTY=stale", "SWARMDEV_PLUGIN=stale", "SWARMDEV_DISPATCHED=stale", "SWARMDEV_REPORT_BUDGET=off")
	every := []string{runBinVar + "=" + runSelf(t), "SWARMDEV_DISPATCHED=1", "SWARMDEV_HOME=" + f.tree, "SWARMDEV_REPORT_BUDGET=off"}
	merge := slices.Sorted(slices.Values(append([]string{"SWARMDEV_MARKETPLACE=swarm-dev", "SWARMDEV_PLUGIN=swarm-dev@swarm-dev",
		"SWARMDEV_PLUGIN_CACHED=", "SWARMDEV_STDERR_TTY=", "SWARMDEV_STDIN_TTY="}, every...)))
	for _, c := range []struct {
		args, want []string
	}{
		{[]string{"config", "a", "b c", ""}, every},
		{[]string{"merge", runMergeURL}, merge},
	} {
		p := runRead(t, f.swarm(env, c.args...))
		if got := p.handed(); !slices.Equal(got, c.want) {
			t.Errorf("%q: the binary was handed %q, want %q", c.args, got, c.want)
		}
		if want := append([]string{"swarm.sh"}, c.args...); !slices.Equal(p.Args, want) {
			t.Errorf("the binary's argv is %q, want %q", p.Args, want)
		}
	}
	f.noCalls()
}

// If merge's flags stayed empty on a terminal, or a copy in the plugin cache did not name its own
// marketplace, this goes red. script gives the run its terminal, as Go's standard library opens none.
func TestRunMergeOnATerminal(t *testing.T) {
	t.Parallel()
	f := newRunFixture(t, "plugins/cache/swarm-dev-pre/swarm-dev/1.0.0")
	run := []string{runBash(t), f.tree + "/bin/swarm.sh", "merge", runMergeURL}
	argv := append([]string{"script", "-q", os.DevNull}, run...)
	if runtime.GOOS != "darwin" {
		argv = []string{"script", "-qec", "'" + strings.Join(run, "' '") + "'", os.DevNull}
	}
	got := runRead(t, runArgv(t, f.cwd, f.probed(), argv...)).handed()
	want := []string{runBinVar + "=" + runSelf(t), "SWARMDEV_DISPATCHED=1", "SWARMDEV_HOME=" + f.tree, "SWARMDEV_MARKETPLACE=swarm-dev-pre",
		"SWARMDEV_PLUGIN=swarm-dev@swarm-dev-pre", "SWARMDEV_PLUGIN_CACHED=1", "SWARMDEV_STDERR_TTY=1", "SWARMDEV_STDIN_TTY=1"}
	if !slices.Equal(got, want) {
		t.Errorf("merge on a terminal was handed %q, want %q", got, want)
	}
	f.noCalls()
}

// If swarm.sh looked a bare SWARMDEV_BIN up on PATH, not in the folder it was checked in, this goes red.
func TestRunBareNameIsTheCwdsFile(t *testing.T) {
	t.Parallel()
	f := newRunFixture(t, "tree")
	runMust(t, os.Symlink(runSelf(t), f.cwd+"/swarm"))
	f.stub("swarm", "exit 1")
	runRead(t, f.swarm(f.probed(runBinVar+"=swarm"), "config"))
	f.noCalls()
}

// If a call with no binary ran on, or wait-pr and dropped-lines exited 1, which is an answer of theirs,
// this goes red.
func TestRunNoBinary(t *testing.T) {
	t.Parallel()
	f := newRunFixture(t, "tree")
	none := f.root + "/none"
	for name, code := range map[string]int{"config": 1, "wait-pr": 2, "dropped-lines": 2} {
		got := f.swarm(f.env(runBinVar+"="+none), name)
		if got.code != code || got.stdout != "" || !runOneLine(got.stderr, none) {
			t.Errorf("%s with no binary: %+v; want exit %d and one line naming %s", name, got, code, none)
		}
	}
	f.noCalls()
}

// runOneLine reports whether text is one line that holds each of parts.
func runOneLine(text string, parts ...string) bool {
	return strings.Count(text, "\n") == 1 && strings.HasSuffix(text, "\n") &&
		!slices.ContainsFunc(parts, func(p string) bool { return !strings.Contains(text, p) })
}

// If an installed copy with its binary there ran another, or fetched or built one, this goes red.
func TestRunInstalledCopy(t *testing.T) {
	t.Parallel()
	f := newRunFixture(t, "tree")
	bin := f.tree + "/swarm"
	runMust(t, os.Symlink(runSelf(t), bin))
	p := runRead(t, f.swarm(f.env(runProbeVar+"="+runProbePrint), "_name", "Some Slug!"))
	if want := []string{"swarm.sh", "_name", "Some Slug!"}; !slices.Equal(p.Args, want) {
		t.Errorf("the binary's argv is %q, want %q", p.Args, want)
	}
	if !slices.Contains(p.Env, runBinVar+"="+bin) {
		t.Errorf("the binary was handed %q, want %s=%s", p.handed(), runBinVar, bin)
	}
	f.noCalls()
}

// If swarm.sh ran the binary as a child, a signal to its pid would miss the binary and its exit code
// would be bash's; if it did not name the binary swarm.sh, no reader of ps would find the run. Either
// turns this red.
func TestRunExecsInPlace(t *testing.T) {
	t.Parallel()
	f := newRunFixture(t, "tree")
	for _, group := range []bool{false, true} {
		for sig, code := range runSignals {
			t.Run(fmt.Sprintf("%v/group=%v", sig, group), func(t *testing.T) {
				t.Parallel()
				cmd := exec.Command(runBash(t), f.tree+"/bin/swarm.sh", "wait", "exec-agent")
				cmd.Dir, cmd.Env = f.cwd, f.probed(runProbeVar+"="+runProbeWait)
				cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
				out, err := cmd.StdoutPipe()
				runMust(t, err)
				runMust(t, cmd.Start())
				pid := cmd.Process.Pid
				t.Cleanup(func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
				var p runProbe
				runMust(t, json.NewDecoder(out).Decode(&p))
				if p.Pid != pid {
					t.Errorf("the binary's pid is %d, want swarm.sh's own, %d", p.Pid, pid)
				}
				ps := runArgv(t, f.cwd, f.env(), "ps", "-p", strconv.Itoa(pid), "-ww", "-o", "command=")
				if got := strings.TrimSpace(ps.stdout); got != "swarm.sh wait exec-agent" {
					t.Errorf("ps shows %q, want %q", got, "swarm.sh wait exec-agent")
				}
				to := pid
				if group {
					to = -pid
				}
				runMust(t, syscall.Kill(to, sig.(syscall.Signal)))
				_ = cmd.Wait() // it ends on the signal, as below
				if got := cmd.ProcessState.ExitCode(); got != code {
					t.Errorf("exit %d (%s), want the binary's own %d", got, cmd.ProcessState, code)
				}
				if err := syscall.Kill(-pid, 0); !errors.Is(err, syscall.ESRCH) {
					t.Errorf("a process of the run is left: %v", err)
				}
			})
		}
	}
	t.Cleanup(f.noCalls)
}

// runOld and runNew are file times before and after any build of these tests.
var (
	runOld = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	runNew = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
)

func (f runFixture) touch(at time.Time, paths ...string) {
	f.Helper()
	for _, path := range paths {
		runMust(f.T, os.Chtimes(filepath.Join(f.tree, path), at, at))
	}
}

// runMainGo is the source of a stand-in binary that prints word.
func runMainGo(word string) string {
	return "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"" + word + "\") }\n"
}

// newRunSource is newRunFixture with a small source tree beside bin/, every file runOld, and the real go
// behind the stub that logs.
func newRunSource(t *testing.T, at string) runFixture {
	t.Helper()
	f := newRunFixture(t, at)
	goBin, err := exec.LookPath("go")
	runMust(t, err)
	f.stub("go", "exec '"+goBin+"' \"$@\"")
	mod, err := os.ReadFile("../../go.mod")
	runMust(t, err)
	for path, text := range map[string]string{"go.mod": string(mod), "cmd/swarm/main.go": runMainGo("one"), "cmd/swarm/usage.txt": "usage\n",
		"internal/stub/stub.go": "package stub\n", "docs/note.md": "note\n", ".swarm/x.log": "log\n"} {
		runWrite(t, filepath.Join(f.tree, path), text)
	}
	runMust(t, filepath.WalkDir(f.tree, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, runOld, runOld)
	}))
	return f
}

// file is the tree's file at path as it stands, for same.
func (f runFixture) file(path string) os.FileInfo {
	f.Helper()
	info, err := os.Stat(filepath.Join(f.tree, path))
	runMust(f.T, err)
	return info
}

// same reports whether the tree's file at path still has was's inode and mtime.
func (f runFixture) same(path string, was os.FileInfo) bool {
	f.Helper()
	now := f.file(path)
	return os.SameFile(was, now) && was.ModTime().Equal(now.ModTime())
}

// builtOnly fails the test when a build left its own file in the tree.
func (f runFixture) builtOnly() {
	f.Helper()
	if left, err := filepath.Glob(f.tree + "/*.build-*"); err != nil || len(left) != 0 {
		f.Errorf("the build left %q (%v), want none", left, err)
	}
}

// prints runs swarm.sh config and wants it to run the built binary, which prints word, after builds go builds.
func (f runFixture) prints(what, word string, builds int) {
	f.Helper()
	was := f.calls("go build")
	if got := f.swarm(f.env(), "config"); got != (runResult{0, word + "\n", ""}) {
		f.Errorf("%s: %+v; want exit 0 and %s alone", what, got, word)
	}
	if n := f.calls("go build") - was; n != builds {
		f.Errorf("%s: %d go builds, want %d", what, n, builds)
	}
	f.builtOnly()
}

// If a source tree did not build on its first call, did not see one of the files the binary is built from
// change, or built again for another file, this goes red. The tree has no .git; TestRunTwoBuildsAtOnce has one.
func TestRunBuildsAStaleTree(t *testing.T) {
	t.Parallel()
	f := newRunSource(t, "tree")
	f.prints("the first call", "one", 1)
	runWrite(t, f.tree+"/cmd/swarm/main.go", runMainGo("two"))
	f.touch(runNew, "cmd/swarm/main.go")
	f.prints("main.go rewritten", "two", 1)
	f.touch(runOld, "cmd/swarm/main.go")
	for _, path := range []string{"internal/stub/stub.go", "cmd/swarm/usage.txt", "bin/settings/010-board_dir", "go.mod"} {
		f.touch(runNew, path)
		f.prints("a newer "+path, "two", 1)
		f.touch(runOld, path)
	}
	was := f.file("swarm")
	f.prints("nothing newer", "two", 0)
	f.touch(runNew, ".swarm/x.log", "docs/note.md")
	f.prints("newer files the binary is not built from", "two", 0)
	if !f.same("swarm", was) {
		t.Error("a call with nothing to build changed the binary")
	}
	if n := f.calls("gh") + f.calls("curl"); n != 0 {
		t.Errorf("a source tree made %d gh or curl calls, want none", n)
	}
}

// If a source that does not compile ran the old binary, hid Go's error or touched the old binary, this goes red.
func TestRunCompileError(t *testing.T) {
	t.Parallel()
	f := newRunSource(t, "tree")
	f.prints("the first call", "one", 1)
	f.touch(runOld.Add(-time.Hour), "swarm")
	was := f.file("swarm")
	runWrite(t, f.tree+"/cmd/swarm/main.go", "package main\n\nfunc main() { fmt.Println(\"three\" }\n")
	got := f.swarm(f.env(), "config")
	if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "swarm: ") || !strings.Contains(got.stderr, "cmd/swarm/main.go:3:") {
		t.Errorf("%+v; want exit 1, swarm.sh's own line and Go's error at main.go:3", got)
	}
	if !f.same("swarm", was) {
		t.Error("the failed build changed the old binary")
	}
	f.builtOnly()
}

// If the gh shim's binary were not built with swarm's, or a shim that does not compile left a new swarm
// beside an old shim, this goes red.
func TestRunBuildsTheShimToo(t *testing.T) {
	t.Parallel()
	f := newRunSource(t, "tree")
	runWrite(t, f.tree+"/cmd/ghshim/main.go", "package main\n\nfunc main() {}\n")
	f.touch(runOld, "cmd/ghshim/main.go")
	f.prints("the first call", "one", 2)
	first := f.file("ghshim")
	runMust(t, os.Remove(f.tree+"/ghshim"))
	f.prints("no shim beside a fresh swarm", "one", 2)
	f.touch(runOld.Add(-time.Hour), "ghshim")
	f.prints("a shim older than its source", "one", 2)
	if f.same("ghshim", first) {
		t.Error("the shim is still the first one")
	}

	f.touch(runOld.Add(-time.Hour), "swarm", "ghshim")
	swarm, shim := f.file("swarm"), f.file("ghshim")
	runWrite(t, f.tree+"/cmd/ghshim/main.go", "package main\n\nfunc main() { x }\n")
	got := f.swarm(f.env(), "config")
	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "cmd/ghshim/main.go:3:") {
		t.Errorf("a shim that does not compile: %+v; want exit 1 and Go's error", got)
	}
	if !f.same("swarm", swarm) || !f.same("ghshim", shim) {
		t.Error("a shim that does not compile changed a binary")
	}
	f.builtOnly()
}

// If a source tree with no go to build with said nothing, or more than its one line, this goes red.
func TestRunNoGo(t *testing.T) {
	t.Parallel()
	f := newRunSource(t, "tree")
	got := f.swarm(f.env("PATH="+t.TempDir()), "config")
	if got.code != 1 || got.stdout != "" || !runOneLine(got.stderr, "go is not on PATH") {
		t.Errorf("%+v; want exit 1 and one line saying go is not on PATH", got)
	}
	if _, err := os.Stat(f.tree + "/swarm"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a binary is there with no go: %v", err)
	}
}

// If an installed copy built from the source it holds before it asked gh, or after a download that failed
// its check, this goes red. The stub gh downloads nothing, and says it did.
func TestRunInstalledCopyAsksGhFirst(t *testing.T) {
	t.Parallel()
	list, err := os.ReadFile("../../scripts/build.sh")
	runMust(t, err)
	for _, c := range []struct{ name, at, drop string }{
		{"no go.mod", "tree", "go.mod"},
		{"in the plugin cache", "plugins/cache/swarm-dev/swarm-dev/9.9.9", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := newRunSource(t, c.at)
			runWrite(t, f.tree+"/scripts/build.sh", string(list))
			if c.drop != "" {
				runMust(t, os.Remove(filepath.Join(f.tree, c.drop)))
			}
			f.stub("gh", `[ "$1" != --version ] || echo "gh version 2.99.0 (2026-01-01)"`)
			got := f.swarm(f.env(), "config")
			if got.code != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "binary: ") {
				t.Errorf("%+v; want exit 1 and binary.sh's line", got)
			}
			if gh, goes := f.calls("gh release download"), f.calls("go"); gh != 1 || goes != 0 {
				t.Errorf("%d downloads and %d go calls, want 1 and 0", gh, goes)
			}
		})
	}
}

// If two calls built into one file, one could run half a binary, and this goes red: each go waits until both
// have written theirs, so the second rename would find no file. The tree is a git checkout, whose status
// stays clean.
func TestRunTwoBuildsAtOnce(t *testing.T) {
	t.Parallel()
	f := newRunSource(t, "tree")
	goBin, err := exec.LookPath("go")
	runMust(t, err)
	f.stub("go", "'"+goBin+"' \"$@\" || exit 1\ncd '"+f.root+"' && echo built >> both || exit 1\n"+
		"for i in $(seq 600); do [ $(grep -c built both) -lt 2 ] || exit 0; sleep 0.1; done; exit 1")
	ignore, err := os.ReadFile("../../.gitignore")
	runMust(t, err)
	runWrite(t, f.tree+"/.gitignore", string(ignore))
	git := func(args ...string) string {
		t.Helper()
		got := runArgv(t, f.tree, f.env("GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1"), append([]string{"git"}, args...)...)
		if got.code != 0 {
			t.Fatalf("git %q: %+v", args, got)
		}
		return got.stdout
	}
	git("init", "-q")
	git("add", "-A")
	git("-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	got := make(chan runResult, 2)
	for range cap(got) {
		go func() {
			cmd := exec.Command("bash", f.tree+"/bin/swarm.sh", "config")
			var out, errs bytes.Buffer
			cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = f.cwd, f.env(), &out, &errs
			_ = cmd.Run() // its exit code is read below
			got <- runResult{cmd.ProcessState.ExitCode(), out.String(), errs.String()}
		}()
	}
	for range cap(got) {
		if r := <-got; r != (runResult{0, "one\n", ""}) {
			t.Errorf("one of two calls at once: %+v; want exit 0 and one alone", r)
		}
	}
	f.builtOnly()
	if status := git("status", "--porcelain"); status != "" {
		t.Errorf("git status after the builds: %q, want nothing", status)
	}
	if n := f.calls("gh") + f.calls("curl"); n != 0 {
		t.Errorf("a git checkout made %d gh or curl calls, want none", n)
	}
}

// runGood is the text of a good binary a build must leave alone.
const runGood = "#!/bin/sh\necho good\n"

// newRunStale is newRunSource with runGood as its binary, older than the source, and body as its go.
func newRunStale(t *testing.T, body string) runFixture {
	t.Helper()
	f := newRunSource(t, "tree")
	runProgram(t, f.tree+"/swarm", runGood)
	f.touch(runOld.Add(-time.Hour), "swarm")
	f.stub("go", body)
	return f
}

// good fails the test unless the tree's binary is still runGood.
func (f runFixture) good() {
	f.Helper()
	if text, err := os.ReadFile(f.tree + "/swarm"); err != nil || string(text) != runGood {
		f.Errorf("the good binary holds %.40q (%v), want it as it was", text, err)
	}
}

// If a build that fails under a Go older than go.mod asks for did not name the version it needs, or left the
// half file go wrote, this goes red.
func TestRunOldGo(t *testing.T) {
	t.Parallel()
	f := newRunStale(t, `[ "$1" != env ] || { echo go1.0.0; exit 0; }
while [ $# -gt 1 ]; do [ "$1" != -o ] || printf half > "$2"; shift; done
echo "stub: build failed" >&2; exit 1`)
	runWrite(t, f.tree+"/go.mod", "module example.com/stub\n\ngo 1.98.7\n")
	got := f.swarm(f.env(), "config")
	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "1.98.7") || !strings.Contains(got.stderr, "stub: build failed") {
		t.Errorf("%+v; want exit 1, go.mod's 1.98.7 and go's error", got)
	}
	f.good()
	f.builtOnly()
}

// If go built straight over the binary, a build killed half way would leave half a file there, and this goes red.
func TestRunKilledBuild(t *testing.T) {
	t.Parallel()
	f := newRunStale(t, `while [ $# -gt 1 ]; do [ "$1" != -o ] || out=$2; shift; done
printf half > "$out" && : > "${out%/*}/wrote" && exec sleep 60`)
	cmd := exec.Command(runBash(t), f.tree+"/bin/swarm.sh", "config")
	cmd.Dir, cmd.Env, cmd.SysProcAttr = f.cwd, f.env(), &syscall.SysProcAttr{Setpgid: true}
	runMust(t, cmd.Start())
	kill := func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	t.Cleanup(kill)
	for end := time.Now().Add(runTimeout); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(f.tree + "/wrote"); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("go wrote no half file")
		}
	}
	kill()
	_ = cmd.Wait() // killed
	f.good()
}

// If binary_find took a SWARMDEV_BIN it cannot run, fell through from one to the root's build, or missed the
// build of a checkout, a worktree or a copy, this goes red. A hook sources the file, so sourcing it must
// print nothing, change no shell option and start nothing.
func TestRunBinaryFind(t *testing.T) {
	t.Parallel()
	f := newRunFixture(t, "tree")
	at := func(path string) string { return filepath.Join(f.root, path) }
	for _, root := range []string{"checkout", "worktree", "copy"} {
		runProgram(t, at(root+"/swarm"), runGood)
	}
	runWrite(t, at("checkout/.git/HEAD"), "")
	runWrite(t, at("worktree/.git"), "gitdir: elsewhere\n")
	runWrite(t, at("empty/.git"), "")
	runWrite(t, at("plain/.git"), "")
	runWrite(t, at("plain/swarm"), runGood)
	runWrite(t, at("copy-plain/swarm"), runGood)
	runMust(t, os.MkdirAll(at("copy-dir/swarm"), 0o755))
	runMust(t, os.MkdirAll(at("copy-none"), 0o755))
	runProgram(t, at("exec"), runGood)
	runWrite(t, at("notexec"), runGood)
	const unset = "unset"
	for _, c := range []struct{ name, root, bin, want string }{
		{"SWARMDEV_BIN executable", at("checkout"), at("exec"), at("exec")},
		{"SWARMDEV_BIN executable, a copy", at("copy"), at("exec"), at("exec")},
		{"SWARMDEV_BIN missing", at("checkout"), at("gone"), ""},
		{"SWARMDEV_BIN missing, a copy", at("copy"), at("gone"), ""},
		{"SWARMDEV_BIN not executable", at("checkout"), at("notexec"), ""},
		{"SWARMDEV_BIN a folder", at("checkout"), at("copy"), ""},
		{"SWARMDEV_BIN empty", at("checkout"), "", ""},
		{"a checkout", at("checkout"), unset, at("checkout/swarm")},
		{"a root with a last slash", at("checkout") + "/", unset, at("checkout/swarm")},
		{"a worktree", at("worktree"), unset, at("worktree/swarm")},
		{"a copy", at("copy"), unset, at("copy/swarm")},
		{"a checkout with no build", at("empty"), unset, ""},
		{"a checkout whose build is not executable", at("plain"), unset, ""},
		{"a copy whose build is not executable", at("copy-plain"), unset, ""},
		{"a copy with a folder there", at("copy-dir"), unset, ""},
		{"a copy with no build", at("copy-none"), unset, ""},
		{"no root", "", unset, ""},
	} {
		env := f.env("PATH=" + f.stubs)
		cause := "no swarm binary"
		if c.bin != unset {
			env, cause = append(env, runBinVar+"="+c.bin), "'"+c.bin+"'"
		}
		got := runArgv(t, f.cwd, env, runBash(t), "-c", `source "$1" && binary_find "$2"`, "_", f.tree+"/bin/binary.sh", c.root)
		if c.want != "" && got != (runResult{0, c.want + "\n", ""}) {
			t.Errorf("%s: %+v; want %s alone", c.name, got, c.want)
		}
		if c.want == "" && (got.code != 1 || got.stdout != "" || !runOneLine(got.stderr, cause)) {
			t.Errorf("%s: %+v; want exit 1 and one line with %q", c.name, got, cause)
		}
	}
	const options = `a="$(set -o; shopt -p)"; source "$1"; b="$(set -o; shopt -p)"; [[ "$a" == "$b" ]]`
	if got := runArgv(t, f.cwd, f.env("PATH="+f.stubs), runBash(t), "-c", options, "_", f.tree+"/bin/binary.sh"); got != (runResult{}) {
		t.Errorf("sourcing binary.sh: %+v; want nothing printed and every shell option as it was", got)
	}
	f.noCalls()
}
