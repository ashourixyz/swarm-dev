package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// readerNonfixTestBound bounds each git the tests' own setup runs.
const readerNonfixTestBound = 30 * time.Second

// readerNonfixSleep is how long the stub gh sleeps, in seconds: far past every cut the cases make.
const readerNonfixSleep = "20"

// readerNonfixCutBy is how soon a cut case must end: well before the stub gh would answer.
const readerNonfixCutBy = 15 * time.Second

// readerNonfixWaited is how long a case whose gh starts must at least take: its cut comes a second
// after the call starts, so a case that ends sooner was never bounded by that second.
const readerNonfixWaited = 500 * time.Millisecond

// readerNonfixLine is the failed line of a gh pr list cut at a report's 1 s deadline.
const readerNonfixLine = "failed: non_fix_change: gh pr list --repo o/r --state merged was cut at the report's 1 s deadline"

// readerNonfixGit runs git -C dir with args through the real adapter, and fails the test when it fails.
func readerNonfixGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: readerNonfixTestBound, Args: args})
	if err != nil || got.Code != 0 || got.TimedOut {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
}

// readerNonfixProject is a git project with its board in docs/, tagged v1.2.0, then one commit that
// changes bin/x outside the board, so the gate has a change and asks gh. A stub gh first on PATH
// marks that it started, then sleeps readerNonfixSleep seconds; git reads no config of the user's.
// It gives the project, the gh cache's folder (SWARM_GH_CACHE, empty) and the stub's mark.
func readerNonfixProject(t *testing.T) (proj, cache, ran string) {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
	root := t.TempDir()
	proj, cache, ran = filepath.Join(root, "proj"), filepath.Join(root, "gh-cache"), filepath.Join(root, "gh.ran")
	bin := filepath.Join(root, "bin")
	for _, d := range []string{filepath.Join(proj, "docs", "stories"), filepath.Join(proj, "bin"), bin, cache} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(proj, "docs", "stories", "README.md"), "# Stories\n", 0o644)
	readerNonfixGit(t, proj, "init", "-q", "--template=", "-b", "main")
	readerNonfixGit(t, proj, "add", "-A")
	readerNonfixGit(t, proj, "commit", "-q", "-m", "init")
	readerNonfixGit(t, proj, "tag", "v1.2.0")
	write(filepath.Join(proj, "bin", "x"), "x\n", 0o644)
	readerNonfixGit(t, proj, "add", "-A")
	readerNonfixGit(t, proj, "commit", "-q", "-m", "Merge story/s9")
	// exec, so the process the gh adapter kills is the one that sleeps, and none is left behind.
	writeExecutable(t, filepath.Join(bin, "gh"), "#!/bin/sh\n: > '"+ran+"'\nexec sleep "+readerNonfixSleep+"\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SWARM_GH_CACHE", cache)
	t.Setenv("SWARM_GH_FRESH", "")
	return proj, cache, ran
}

// readerNonfixRun runs `_reader <args>` through the _reader entry, in proj's frame with its board in
// docs/, and gives the exit code, stdout, stderr and how long the run took.
func readerNonfixRun(proj string, args ...string) (code int, stdout, stderr string, took time.Duration) {
	var out, errs strings.Builder
	c := &call{
		args: args, stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: proj, board: filepath.Join(proj, "docs"), boardRel: "docs/", boardInRepo: true},
	}
	start := time.Now()
	code = reader(c)
	return code, out.String(), errs.String(), time.Since(start)
}

// readerNonfixFiles is how many files there are under dir.
func readerNonfixFiles(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			n++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// readerNonfixDeadline is a report's deadline d from now, as release_reader passes REPORT_END: epoch
// seconds with three decimals.
func readerNonfixDeadline(d time.Duration) string {
	ms := time.Now().Add(d).UnixMilli()
	return strconv.FormatInt(ms/1000, 10) + "." + strconv.FormatInt(1000+ms%1000, 10)[1:]
}

// A gh that hangs is cut: at the report's deadline under a report, as next and status run the gate,
// else after the gate's own wait (60 s; 1 s here). If the gate's gh call ran with no bound of its
// own (a context.Background in place of its context.WithTimeout), the first two cases wait out the
// stub's 20 s and read its empty answer as no list: they go red on the time and the line. If a cut
// call were cached, or read as an answer, each case goes red on its exit, line or cache file. A
// deadline already past starts no gh at all.
func TestReaderNonfixSleepingGh(t *testing.T) {
	cases := []struct {
		name, wait string
		report     bool          // under a report, with its deadline ahead of the case's start
		ahead      time.Duration // how far ahead the deadline is; below zero, it is already past
		seconds    string        // the report's seconds, which the cut line names
		line       string
		ghStarts   bool
	}{
		{"a report deadline 1 s ahead", "", true, time.Second, "1", readerNonfixLine, true},
		{"SWARM_NON_FIX_WAIT=1 with no report", "1", false, 0, "30",
			"failed: non_fix_change: gh pr list --repo o/r --state merged gave no answer within 1 s", true},
		{"a report deadline already past", "", true, -time.Second, "1", readerNonfixLine, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			proj, cache, ran := readerNonfixProject(t)
			deadline := releaseReadsNoDeadline
			if tc.report {
				deadline = readerNonfixDeadline(tc.ahead)
			}
			code, out, errs, took := readerNonfixRun(proj, readerNonfixChange, tc.wait, deadline, tc.seconds,
				"o/r", "v1.2.0", "HEAD", "--", ":(exclude)docs/")
			if code != readerNonfixExitFailed || out != tc.line+"\n" || errs != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit %d, stdout %q and nothing on stderr", code, out, errs, readerNonfixExitFailed, tc.line+"\n")
			}
			if took >= readerNonfixCutBy {
				t.Errorf("the run took %v; want under %v, well before the stub gh's %s s sleep ends", took, readerNonfixCutBy, readerNonfixSleep)
			}
			if tc.ghStarts && took < readerNonfixWaited {
				t.Errorf("the run took %v; want at least %v, since its gh is cut a second after it starts", took, readerNonfixWaited)
			}
			if n := readerNonfixFiles(t, cache); n != 0 {
				t.Errorf("the gh cache holds %d file(s); want none, since a cut call is no answer", n)
			}
			if _, err := os.Stat(ran); !tc.ghStarts && err == nil {
				t.Errorf("gh started; want none for a deadline already past")
			}
		})
	}
}

// If a form ran on with arguments it cannot take, release_reader would print what it made of them as
// the gate's answer. Each refusal exits exitUsage with nothing on stdout and its one line on stderr,
// so release_reader adds its failed: line and next and merge --release read no fix.
func TestReaderNonfixRefuses(t *testing.T) {
	proj := t.TempDir()
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"non-fix-change with two arguments", []string{readerNonfixChange, "", "-", "30", "o/r", "v1.2.0", "--"}},
		{"release-fixes with three arguments", []string{readerNonfixFixes, "", "-", "30", "v1.2.0", "main", "x", "--"}},
		{"port-unlisted with four arguments", []string{readerNonfixPort, "", "-", "30", "o/r", "7", "h", "main", "--"}},
		{"port-unlisted with a PR that is no number", []string{readerNonfixPort, "", "-", "30", "o/r", "x", "h", "main", "story/s", "--"}},
		{"non-fix-change with no --", []string{readerNonfixChange, "", "-", "30", "o/r", "v1.2.0", "HEAD"}},
		{"release-fixes with a deadline that does not read", []string{readerNonfixFixes, "", "soon", "30", "v1.2.0", "main", "--"}},
	} {
		code, out, errs, _ := readerNonfixRun(proj, tc.args...)
		if prefix := "swarm: _reader " + tc.args[0]; code != exitUsage || out != "" || !strings.HasPrefix(errs, prefix) || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, no stdout and one line starting %q", tc.name, code, out, errs, exitUsage, prefix)
		}
	}
}
