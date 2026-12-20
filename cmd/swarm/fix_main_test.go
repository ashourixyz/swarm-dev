package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	fixMainTestRed   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	fixMainTestGreen = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	fixMainTestKey   = "o/r main"
	// fixMainTestHangEnv, set, hangs the stub gh's read of the failed run.
	fixMainTestHangEnv = "FIX_MAIN_TEST_HANG"
)

// fixMainTestGh answers each read of o/r: main's head is fixMainTestRed, whose check test failed in
// Actions run 99, and test passed on fixMainTestGreen. main requires no check.
const fixMainTestGh = `#!/bin/sh
case "$*" in
  "repo view "*" -q "*) echo o/r ;;
  "repo view "*) echo '{"nameWithOwner":"o/r"}' ;;
  "run view "*) [ -z "$` + fixMainTestHangEnv + `" ] || { sleep 30 & echo $! >> "CHILDREN"; exec sleep 30; }
    case "$*" in *--log-failed*) printf 'test\tstep\tFAIL tests/a_test.sh\n' ;; *) echo completed ;; esac ;;
  */check-runs*) c=failure; case "$*" in *` + fixMainTestGreen + `*) c=success ;; esac
    echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"'$c'","html_url":"https://github.com/o/r/actions/runs/99/job/5"}]}' ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  */actions/runs*) echo '{"total_count":0,"workflow_runs":[]}' ;;
  */rules/branches/*) echo '[]' ;;
  */protection*) echo 'gh: Branch not protected (HTTP 404)' >&2; exit 1 ;;
  */compare/*) echo '{"behind_by":0}' ;;
  "api --jq .sha "*/commits/main) echo ` + fixMainTestRed + ` ;;
  */commits/*) echo '{"files":[{"filename":"a.go"}],"parents":[]}' ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
`

// fixMainTestWorld is a project at <root>/proj with its board at docs/, a git repo whose origin is the
// bare <root>/origin.git, which the stub gh, first on PATH, names o/r. env is the frame binary_run hands over.
type fixMainTestWorld struct {
	root, proj, story, events string
	env                       []string
}

func fixMainTestSetup(t *testing.T) fixMainTestWorld {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, name := range []string{stateCallLineVar, stateLockWaitVar, fixMainLogWaitVar, fixMainPollVar} {
		t.Setenv(name, "")
	}
	root := t.TempDir()
	w := fixMainTestWorld{root: root, proj: filepath.Join(root, "proj")}
	w.story = filepath.Join(w.proj, "docs", "stories", "fix-main-"+fixMainTestRed[:7]+".md")
	w.events = filepath.Join(w.proj, ".swarm", "events.tsv")
	for _, d := range []string{filepath.Dir(w.story), filepath.Dir(w.events), filepath.Join(root, "stub")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	refsGit(t, root, "init", "-q", "--bare", "origin.git")
	refsGit(t, w.proj, "init", "-q")
	refsGit(t, w.proj, "remote", "add", "origin", filepath.Join(root, "origin.git"))
	gh := strings.Replace(fixMainTestGh, "CHILDREN", filepath.Join(root, refsChildren), 1)
	if err := os.WriteFile(filepath.Join(root, "stub", "gh"), []byte(gh), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(root, "stub")+string(os.PathListSeparator)+os.Getenv("PATH"))
	w.env = []string{envHome + "=" + root, envProject + "=" + w.proj, envBoard + "=" + w.proj + "/docs", envBoardRel + "=docs/",
		envBoardInRepo + "=1", frameEnvEventsLog + "=" + w.events, frameEnvAgentKinds + "=code docs", frameEnvBoardPaths + "=docs/stories/\ndocs/epics/"}
	return w
}

// run runs the entry args names in process, and gives its exit, stdout and stderr.
func (w fixMainTestWorld) run(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	return w.runOver(t, store.Files{}, args...)
}

// runOver is run over st.
func (w fixMainTestWorld) runOver(t *testing.T, st iface.Store, args ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{args: args[1:], stdin: strings.NewReader(""), stdout: &out, stderr: &errs, frame: readFrame(w.env), store: st}
	return entries[args[0]].run(c), out.String(), errs.String()
}

// unbuilt is drop's FixUnbuilt (dropFixUnbuilt) of the world's fix-main story, and its stderr.
func (w fixMainTestWorld) unbuilt(t *testing.T) (bool, string) {
	t.Helper()
	var errs bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &errs, stderr: &errs, frame: readFrame(w.env), store: store.Files{}}
	return dropFixUnbuilt(c, context.Background(), "fix-main-"+fixMainTestRed[:7]), errs.String()
}

// fixMainTestStore is the real store, with logged run after each line it appends.
type fixMainTestStore struct {
	store.Files
	logged func(line string)
}

func (s fixMainTestStore) AppendLine(path, line string) error {
	err := s.Files.AppendLine(path, line)
	s.logged(line)
	return err
}

// logged is events.tsv's lines, each `<command> <target>`.
func (w fixMainTestWorld) logged(t *testing.T) string {
	t.Helper()
	var got []string
	for _, l := range strings.Split(refsRead(t, w.events), "\n") {
		if f := strings.Split(l, "\t"); len(f) > 2 {
			got = append(got, f[1]+" "+f[2])
		}
	}
	return strings.Join(got, ", ")
}

// noLock fails the test when a fix-main lock is left.
func (w fixMainTestWorld) noLock(t *testing.T) {
	t.Helper()
	if left, _ := filepath.Glob(w.proj + "/.swarm/fix-main.*"); len(left) != 0 {
		t.Errorf("left %q in .swarm; want no lock", left)
	}
}

// If an entry is wired to another rule, drops an argument or leaves the lock behind, a red main gets no
// story, or a green one never clears it: this goes red.
func TestFixMainEntriesWriteThenClear(t *testing.T) {
	w := fixMainTestSetup(t)
	code, out, errs := w.run(t, fixMainRunName, ".", "main", fixMainTestRed)
	if code != 0 || errs != "" || !strings.HasSuffix(out, "\nstory: "+w.story+"\n") || !strings.Contains(out, "FAIL tests/a_test.sh") {
		t.Errorf("_fix-main: exit %d, stdout %q, stderr %q; want 0, the CI output and the story", code, out, errs)
	}
	if text := refsRead(t, w.story); !strings.Contains(text, "`swarm.sh wait --lead` found it on main's head") || strings.Contains(text, "\nrepo:") {
		t.Errorf("the story of a red no merge found, in the project's own repo: %q", text)
	}
	w.noLock(t)
	started := filepath.Join(w.root, "proj-wt", "fix-main-"+fixMainTestRed[:7])
	if ok, errs := w.unbuilt(t); !ok || errs != "" {
		t.Errorf("drop's FixUnbuilt of a story no build has begun: %v, stderr %q; want true", ok, errs)
	}
	if err := os.MkdirAll(started, 0o700); err != nil {
		t.Fatal(err)
	}
	if ok, _ := w.unbuilt(t); ok {
		t.Error("drop's FixUnbuilt of a story whose worktree is there: true; want false")
	}
	if err := os.Remove(started); err != nil {
		t.Fatal(err)
	}
	code, out, errs = w.run(t, fixMainClearName, fixMainTestKey, fixMainTestGreen, "CI on main is green")
	if want := "retired: fix-main-" + fixMainTestRed[:7] + " (CI on main is green)\n"; code != 0 || out != want || errs != "" {
		t.Errorf("_clear-red-main: exit %d, stdout %q, stderr %q; want 0 and %q", code, out, errs, want)
	}
	if _, err := os.Stat(w.story); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the cleared red's story: %v; want it gone", err)
	}
	if ok, _ := w.unbuilt(t); ok {
		t.Error("drop's FixUnbuilt of a story that is gone: true; want false")
	}
	want := "main-red " + fixMainTestRed + ", main-green " + fixMainTestGreen + ", fix-main fix-main-" + fixMainTestRed[:7]
	if got := w.logged(t); got != want {
		t.Errorf("events.tsv holds %q, want %q", got, want)
	}
	w.noLock(t)
}

// If merge's entry lost the merged story's name or the note, the story would blame no merge or hide why
// the rerun failed; if a bad log wait read as none, a red main would get a story with no FAIL line, its
// cause unsaid: this goes red.
func TestFixMainStoryTakesTheMergeAndNote(t *testing.T) {
	w := fixMainTestSetup(t)
	args := []string{fixMainStoryName, fixMainTargetFlag, "s1", "O/r", fixMainTestRed, "main", "test (failure) https://github.com/o/r/actions/runs/99/job/5", "the rerun failed too"}
	t.Setenv(fixMainLogWaitVar, "soon")
	code, out, errs := w.run(t, args...)
	if code != fixMainFailed || out != "" || !strings.Contains(errs, fixMainLogWaitVar+" is a whole number of seconds") || w.logged(t) != "" {
		t.Errorf("a log wait of soon: exit %d, stdout %q, stderr %q, events %q; want %d and its line alone", code, out, errs, w.logged(t), fixMainFailed)
	}
	t.Setenv(fixMainLogWaitVar, "")
	if code, _, errs := w.run(t, args...); code != 0 || errs != "" {
		t.Errorf("_fix-main-story: exit %d, stderr %q; want 0", code, errs)
	}
	text := refsRead(t, w.story)
	for _, want := range []string{"`swarm.sh merge` merged s1, and CI on main", "\nnote: the rerun failed too\nFAIL tests/a_test.sh\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("the story lacks %q: %q", want, text)
		}
	}
}

// Another repo's reds have no ancestry here, so a second red takes the first's open fix into its own story.
// If the move did not read that fix again just before its delete, one whose build began while the new story
// was written would lose its story under its builder: this goes red.
func TestFixMainMoveLeavesAFixStartedMeanwhile(t *testing.T) {
	const second = "cccccccccccccccccccccccccccccccccccccccc"
	for _, starts := range []bool{false, true} {
		w := fixMainTestSetup(t)
		red := func(st iface.Store, sha string) string {
			code, out, errs := w.runOver(t, st, fixMainStoryName, "o/rx", sha, "main", "test (failure)")
			if code != 0 || errs != "" {
				t.Errorf("_fix-main-story of %s: exit %d, stderr %q; want 0", sha[:7], code, errs)
			}
			return out
		}
		red(store.Files{}, fixMainTestRed)
		out := red(fixMainTestStore{logged: func(line string) {
			if starts && strings.Contains(line, "\tmain-red\t") {
				if err := os.MkdirAll(filepath.Join(w.root, "proj-wt", "fix-main-"+fixMainTestRed[:7]), 0o700); err != nil {
					t.Error(err)
				}
			}
		}}, second)
		_, err := os.Stat(w.story)
		want := "retired: fix-main-" + fixMainTestRed[:7] + " (moved into fix-main-" + second[:7]
		if starts {
			want = "warning: fix-main-" + fixMainTestRed[:7] + " was started or held while"
		}
		if (err == nil) != starts || !strings.Contains(out, want) {
			t.Errorf("the first fix's build started %v: its story is there %v, stdout %q; want %q", starts, err == nil, out, want)
		}
	}
}

// If an entry took the wrong arguments, a typo by hand would write a story named for a sha's first
// letters, or retire a red main's fixes as another red's: this goes red.
func TestFixMainEntriesRefuseOtherArguments(t *testing.T) {
	w := fixMainTestSetup(t)
	for _, args := range [][]string{
		{fixMainRunName, ".", "main"},
		{fixMainGreenName, "o/r"},
		{fixMainStoryName, fixMainTargetFlag, "s1", "o/r", fixMainTestRed, "main"},
		{fixMainStoryName, "o/r", "../../x", "main", "test (failure)"},
		{fixMainClearName, fixMainTestKey, fixMainTestGreen, ""},
	} {
		if code, out, errs := w.run(t, args...); code != exitUsage || out != "" || !strings.Contains(errs, args[0]+" takes ") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q; want %d and its usage line", args, code, out, errs, exitUsage)
		}
	}
	if code, _, errs := w.run(t, fixMainRunName, ".", "main", "abc"); code != fixMainFailed || errs != "swarm: _fix-main: 'abc' is not a whole commit sha\n" {
		t.Errorf("a sha that is not whole: exit %d, stderr %q; want %d and bash's line", code, errs, fixMainFailed)
	}
	if got := w.logged(t); got != "" {
		t.Errorf("events.tsv holds %q; want nothing", got)
	}
}

// If a run a TERM stopped went on to the write, the story would name the cut log as one gh could not read,
// and the red would be logged, so no later run would write it whole; if gh's group outlived it, a hung
// read would run on unbound: this goes red.
func TestFixMainStoppedRunWritesNothing(t *testing.T) {
	w := fixMainTestSetup(t)
	cmd := exec.Command(os.Args[0], fixMainRunName, ".", "main", fixMainTestRed)
	var out bytes.Buffer
	cmd.Stdout = &out
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	cmd.Env = append(append(env, w.env...), runMainEnv+"=1", fixMainTestHangEnv+"=1")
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
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(refsTestLimit):
		t.Fatalf("the run did not end within %v of the TERM", refsTestLimit)
	}
	if code := cmd.ProcessState.ExitCode(); code != 128+int(syscall.SIGTERM) || out.String() != "" {
		t.Errorf("%s, stdout %q; want exit %s and no output", cmd.ProcessState, out.String(), strconv.Itoa(128+int(syscall.SIGTERM)))
	}
	if _, err := os.Stat(w.story); !errors.Is(err, fs.ErrNotExist) || w.logged(t) != "" {
		t.Errorf("a stopped run left its story (%v) and logged %q; want neither", err, w.logged(t))
	}
	w.noLock(t)
	refsChildrenGone(t, w.root)
}

// If a run a signal stopped while it waited kept the lock it then got, it would write on cut reads, and
// hold the next run back: this goes red.
func TestFixMainLockRefusesAStoppedRun(t *testing.T) {
	stop, end := context.WithCancelCause(context.Background())
	held := false
	lock := fixMainLock(stop, func(string, time.Duration) (func() error, error) {
		held = true
		return func() error { held = false; return nil }, nil
	})
	unlock, err := lock("l", 0)
	if err != nil || !held || unlock() != nil || held {
		t.Fatalf("a take with no signal: %v, held %v; want it taken, then let go", err, held)
	}
	waited := fixMainLock(stop, func(string, time.Duration) (func() error, error) {
		held = true
		end(errors.New("SIGTERM"))
		return func() error { held = false; return nil }, nil
	})
	if unlock, err := waited("l", 0); err == nil || unlock != nil || held {
		t.Errorf("a signal while it waited: err %v, held %v; want it refused and the lock let go", err, held)
	}
	if _, err := lock("l", 0); err == nil || held {
		t.Errorf("a signal before the take: err %v, held %v; want no take", err, held)
	}
}
