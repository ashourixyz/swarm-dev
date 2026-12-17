package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// readerReleaseReadsHead is the release head release_reader passes outside a report.
var readerReleaseReadsHead = []string{"", releaseReadsNoDeadline, "30"}

// readerReleaseReadsProject is a project cloned from a bare origin whose main has one commit, then a
// second commit on the project's own main that origin lacks. A stub gh first on PATH prints the file
// gh.out under the root and exits with gh.rc's code (0 when there is none); git reads no config of the
// user's. It gives the project, the root, origin main's commit and the project's later commit.
func readerReleaseReadsProject(t *testing.T) (proj, root, originMain, later string) {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", envReportEnd: "",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
	root = t.TempDir()
	origin, proj, bin := filepath.Join(root, "origin.git"), filepath.Join(root, "proj"), filepath.Join(root, "bin")
	for _, d := range []string{proj, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	readerNonfixGit(t, root, "init", "-q", "--bare", "--template=", "-b", "main", origin)
	readerNonfixGit(t, proj, "init", "-q", "--template=", "-b", "main")
	readerNonfixGit(t, proj, "commit", "-q", "--allow-empty", "-m", "one")
	readerNonfixGit(t, proj, "remote", "add", "origin", origin)
	readerNonfixGit(t, proj, "push", "-q", "origin", "main")
	readerNonfixGit(t, proj, "commit", "-q", "--allow-empty", "-m", "two")
	originMain, later = readerReleaseReadsRev(t, proj, "main~1"), readerReleaseReadsRev(t, proj, "main")
	stub := "#!/bin/sh\nrc=0; [ ! -e '" + root + "/gh.rc' ] || read -r rc < '" + root + "/gh.rc'\n" +
		"[ ! -e '" + root + "/gh.out' ] || cat '" + root + "/gh.out'\nexit \"$rc\"\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return proj, root, originMain, later
}

// readerReleaseReadsRev is the commit rev names in dir.
func readerReleaseReadsRev(t *testing.T, dir, rev string) string {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: readerNonfixTestBound, Args: []string{"rev-parse", rev}})
	if err != nil || got.Code != 0 {
		t.Fatalf("git rev-parse %s: %v, exit %d: %s", rev, err, got.Code, got.Stderr)
	}
	return strings.TrimSpace(got.Stdout)
}

// readerReleaseReadsServe makes the stub gh print out and exit rc.
func readerReleaseReadsServe(t *testing.T, root, out, rc string) {
	t.Helper()
	for name, body := range map[string]string{"gh.out": out, "gh.rc": rc + "\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// readerReleaseReadsCheck runs `_reader <form> <release head> <args> --` in proj's frame, and fails the
// test unless it exits code with stdout out.
func readerReleaseReadsCheck(t *testing.T, proj string, code int, out, form string, args ...string) {
	t.Helper()
	all := append(append(append([]string{form}, readerReleaseReadsHead...), args...), releaseReadsSeparator)
	gotCode, gotOut, errs, _ := readerNonfixRun(proj, all...)
	if gotCode != code || gotOut != out {
		t.Errorf("_reader %s %q: exit %d, stdout %q (stderr %q); want exit %d, stdout %q", form, args, gotCode, gotOut, errs, code, out)
	}
}

// release-base prints origin's base, fetched now: origin's main moves to the project's later commit
// after the clone last fetched, so a form that skipped the fetch would print the stale origin/main and
// go red. A base origin lacks is a failed: line and exit 1.
func TestReaderReleaseReadsBase(t *testing.T) {
	proj, root, _, later := readerReleaseReadsProject(t)
	readerNonfixGit(t, proj, "push", "-q", "origin", "main:refs/heads/later")
	readerNonfixGit(t, filepath.Join(root, "origin.git"), "update-ref", "refs/heads/main", later)
	readerReleaseReadsCheck(t, proj, 0, later+"\n", readerReleaseReadsBase, "main")
	readerReleaseReadsCheck(t, proj, readerNonfixExitFailed, "failed: cannot fetch origin/nope or read its commit\n", readerReleaseReadsBase, "nope")
}

// release-parent passes a merge commit whose first parent is the checked base with no output; another
// parent is a failed: line naming the commits it ships; a gh that fails is the unreadable line.
func TestReaderReleaseReadsParent(t *testing.T) {
	proj, root, originMain, later := readerReleaseReadsProject(t)
	merge := strings.Repeat("a", 40)
	parent := func(sha string) string { return `{"parents":[{"sha":"` + sha + `"}]}` }
	for _, tc := range []struct {
		name, out, rc string
		code          int
		line          string
	}{
		{"the checked base", parent(originMain), "0", 0, ""},
		{"a later commit", parent(later), "0", readerNonfixExitFailed,
			"failed: aaaaaaa's first parent is " + later[:7] + ", not " + originMain[:7] +
				", the base the release check read, so it ships " + later[:7] + " unchecked\n"},
		{"a gh that fails", "", "1", readerNonfixExitFailed,
			"failed: gh cannot read the first parent of aaaaaaa, so whether it ships commits the release check never read is unknown\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			readerReleaseReadsServe(t, root, tc.out, tc.rc)
			readerReleaseReadsCheck(t, proj, tc.code, tc.line, readerReleaseReadsParent, "o/r", merge, "main", originMain)
		})
	}
}

// release-queue-empty passes a queue that holds only the release; another PR, or a read that fails,
// is the refusal merge_fail prints, as a failed: line.
func TestReaderReleaseReadsQueue(t *testing.T) {
	proj, root, _, _ := readerReleaseReadsProject(t)
	entries := func(tail string) string {
		return `{"data":{"repository":{"mergeQueue":{"entries":{"totalCount":` + tail + `}}}}}`
	}
	cmd := "swarm.sh merge --release u"
	for _, tc := range []struct {
		name, out, rc string
		code          int
		line          string
	}{
		{"only the release", entries(`1,"nodes":[{"pullRequest":{"number":7}}]`), "0", 0, ""},
		{"#12 beside it", entries(`2,"nodes":[{"pullRequest":{"number":7}},{"pullRequest":{"number":12}}]`), "0", readerNonfixExitFailed,
			"failed: --release: the merge queue on main holds #12, so #7 was not enqueued: a PR queued with the release " +
				"could land in its push and take its tag; run " + cmd + " again once they have landed\n"},
		{"a read that fails", "gh: HTTP 502\n", "1", readerNonfixExitFailed,
			"failed: --release: cannot read the merge queue on main (gh: HTTP 502), so #7 was not enqueued: run " + cmd + " again\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			readerReleaseReadsServe(t, root, tc.out, tc.rc)
			readerReleaseReadsCheck(t, proj, tc.code, tc.line, readerReleaseReadsQueue, "o/r", "main", "7", cmd)
		})
	}
}

// If a form ran on with arguments it cannot take, release_reader would hand its wrapper a line made of
// them. Each refusal exits exitUsage with nothing on stdout and one line on stderr, so release_base
// fails, release_queue_empty refuses and release_parent warns that the binary exited.
func TestReaderReleaseReadsRefuses(t *testing.T) {
	proj := t.TempDir()
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"release-base with two arguments", []string{readerReleaseReadsBase, "", "-", "30", "main", "x", "--"}},
		{"release-queue-empty with three arguments", []string{readerReleaseReadsQueue, "", "-", "30", "o/r", "main", "7", "--"}},
		{"release-parent with three arguments", []string{readerReleaseReadsParent, "", "-", "30", "o/r", "aaa", "main", "--"}},
		{"release-parent with no --", []string{readerReleaseReadsParent, "", "-", "30", "o/r", "aaa", "main", "bbb"}},
	} {
		code, out, errs, _ := readerNonfixRun(proj, tc.args...)
		if prefix := "swarm: _reader " + tc.args[0]; code != exitUsage || out != "" || !strings.HasPrefix(errs, prefix) || strings.Count(errs, "\n") != 1 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit %d, no stdout and one line starting %q", tc.name, code, out, errs, exitUsage, prefix)
		}
	}
}
