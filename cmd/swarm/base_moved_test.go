package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// baseMovedTestHead is the head every case compares.
const baseMovedTestHead = "1111111111111111111111111111111111111111"

// baseMovedTestCompareEnv holds the compare's answer the stub gh prints; "hang" hangs it.
const baseMovedTestCompareEnv = "BASE_MOVED_TEST_COMPARE"

// baseMovedTestWorld is a project at <root>/proj, a git repo whose origin is originTestURL, and a stub gh
// first on PATH that logs each call to <root>/gh.log, answers the compare as baseMovedTestCompareEnv
// says and names the origin Acme/Widgets. A hang starts a child sleep, its pid in <root>/children
// (refsChildren), and sleeps.
type baseMovedTestWorld struct{ root, proj, log string }

func baseMovedTestSetup(t *testing.T) baseMovedTestWorld {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	w := baseMovedTestWorld{root: root, proj: filepath.Join(root, "proj"), log: filepath.Join(root, "gh.log")}
	for _, d := range []string{w.proj, filepath.Join(root, "stub")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	refsGit(t, w.proj, "init", "-q")
	refsGit(t, w.proj, "remote", "add", "origin", originTestURL)
	script := "#!/bin/sh\necho \"$*\" >> " + strconv.Quote(w.log) + "\ncase \"$1\" in\n" +
		"  repo) echo '{\"nameWithOwner\":\"Acme/Widgets\"}' ;;\n" +
		"  api) [ \"$" + baseMovedTestCompareEnv + "\" != hang ] || { sleep 30 & echo $! >> " +
		strconv.Quote(filepath.Join(root, refsChildren)) + "; exec sleep 30; }\n" +
		"       echo \"$" + baseMovedTestCompareEnv + "\" ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(root, "stub", "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(root, "stub")+string(os.PathListSeparator)+os.Getenv("PATH"))
	return w
}

// baseMovedTestEntry runs the entry in-process over w's project with args, the compare answering
// compare, and gives its exit, stdout and stderr.
func baseMovedTestEntry(t *testing.T, w baseMovedTestWorld, compare string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv(baseMovedTestCompareEnv, compare)
	var out, errs bytes.Buffer
	c := &call{args: args, stdout: &out, stderr: &errs, frame: frame{project: w.proj}, store: store.Files{}}
	code := baseMovedEntry(c, originRepo, baseMovedHost)
	return code, out.String(), errs.String()
}

// baseMovedTestArgs is the entry's arguments for repo's PR, waits wait, with merged as <merged>.
func baseMovedTestArgs(repo, wait, merged string) []string {
	return []string{repo, baseMovedTestHead, "main", "7", "docs/stories/\ndocs/epics/", wait, "0", merged}
}

// TestBaseMovedEntryExits pins the entry's exits and lines to what bash's base_moved reads: 0 with
// nothing to merge in, 3 with the count, 1 with the refusal, and a non-empty <merged> that adds
// pull_first's tail. A board-only gain in the board's own repo, named in another case by gh, merges as
// it is; the same gain in another repo is code.
func TestBaseMovedEntryExits(t *testing.T) {
	why := "cannot tell whether main moved past 1111111's CI: gh api repos/o/r/compare/" + baseMovedTestHead + "...main: exit 1"
	board := `{"ahead_by":1,"files":[{"filename":"docs/stories/t.md"}]}`
	cases := []struct {
		name, repo, compare, merged string
		wantCode                    int
		wantOut                     string
	}{
		{name: "up to date", repo: "o/r", compare: `{"ahead_by":0,"files":[]}`},
		{name: "code gained", repo: "o/r", compare: `{"ahead_by":2,"files":[{"filename":"bin/x.sh"}]}`, wantCode: baseMovedBehind, wantOut: "2\n"},
		{name: "board only, the own repo", repo: "acme/WIDGETS", compare: board},
		{name: "board only, another repo", repo: "o/r", compare: board, wantCode: baseMovedBehind, wantOut: "1\n"},
		{name: "a compare that fails", repo: "o/r", compare: "not json", wantCode: 1,
			wantOut: "cannot tell whether main moved past 1111111's CI: repos/o/r/compare/" + baseMovedTestHead + "...main: "},
		{name: "a compare that fails, on GitHub's merge", repo: "o/r", compare: "", merged: "1", wantCode: 1, wantOut: why + "; " + merge.PullFirst + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := baseMovedTestSetup(t)
			if tc.compare == "" {
				// An empty answer is gh exiting 1 with nothing said.
				if err := os.WriteFile(filepath.Join(w.root, "stub", "gh"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			code, out, errs := baseMovedTestEntry(t, w, tc.compare, baseMovedTestArgs(tc.repo, "60", tc.merged)...)
			if code != tc.wantCode || !strings.HasPrefix(out, tc.wantOut) || (tc.wantOut == "") != (out == "") || errs != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit %d, stdout from %q, no stderr", code, out, errs, tc.wantCode, tc.wantOut)
			}
		})
	}
}

// TestBaseMovedEntryCutsTheCompareAtTheWait pins a compare past its wait: the refusal names the wait as
// given, the entry exits 1 near it, and gh's whole group is killed, so the child a hung gh started is
// gone too, as within's kill of the group left none.
func TestBaseMovedEntryCutsTheCompareAtTheWait(t *testing.T) {
	w := baseMovedTestSetup(t)
	start := clock.Real()
	code, out, _ := baseMovedTestEntry(t, w, "hang", baseMovedTestArgs("o/r", "1", "")...)
	took := clock.Real().Sub(start)
	want := "cannot tell whether main moved past 1111111's CI: the compare took over 1s\n"
	if code != 1 || out != want || took > refsTestLimit {
		t.Errorf("exit %d, stdout %q after %v; want exit 1, stdout %q within %v", code, out, took, want, refsTestLimit)
	}
	refsChildrenGone(t, w.root)
}

// TestBaseMovedEntryTakesItsArguments pins the usage failure: exit 1, which bash reads as a refusal,
// its line on stderr and nothing on stdout, with no gh run; and _pull-first's sentence, and its own
// usage failure.
func TestBaseMovedEntryTakesItsArguments(t *testing.T) {
	w := baseMovedTestSetup(t)
	code, out, errs := baseMovedTestEntry(t, w, "", "o/r")
	if code != 1 || out != "" || !strings.Contains(errs, "and was given 1 argument(s)") || refsRead(t, w.log) != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, gh ran %q; want exit 1, the usage line on stderr alone", code, out, errs, refsRead(t, w.log))
	}
	for _, args := range [][]string{nil, {"x"}} {
		var o, e bytes.Buffer
		code := baseMovedPullFirst(&call{args: args, stdout: &o, stderr: &e})
		want, wantCode := merge.PullFirst+"\n", 0
		if args != nil {
			want, wantCode = "", 1
		}
		if code != wantCode || o.String() != want {
			t.Errorf("_pull-first %q: exit %d, stdout %q; want exit %d, stdout %q", args, code, o.String(), wantCode, want)
		}
	}
}
