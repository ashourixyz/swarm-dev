package main

import (
	"bytes"
	"context"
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
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// The _pr-fetch, _remerge-git and _refs-drop entries, in-process and, for a signal, as a child of the
// test, over a bare origin at <root>/o/r.git and its clone <root>/r, which repos_dir (<root>) names for
// o/r. internal/merge's prfetch_test.go holds the rules; these hold what each entry prints and exits.

// prFetchTestRef is the refs' stem _pr-fetch makes for PR 7 with id 1.
const prFetchTestRef = merge.PRFetchRefs + "7-1"

// prFetchTestWorld is the origin, the clone, the project and PR 7's head, and main's tip.
type prFetchTestWorld struct{ root, clone, proj, head, tip string }

func prFetchTestSetup(t *testing.T) prFetchTestWorld {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@t.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@t.invalid")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := prFetchTestWorld{root: root, clone: filepath.Join(root, "r"), proj: filepath.Join(root, "proj")}
	origin, work := filepath.Join(root, "o", "r.git"), filepath.Join(root, "w")
	for _, d := range []string{origin, work, w.proj} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	refsGit(t, origin, "init", "-q", "--bare")
	refsGit(t, work, "init", "-q")
	refsGit(t, w.proj, "init", "-q")
	refsGit(t, work, "commit", "-q", "--allow-empty", "-m", "main")
	w.tip = refsGit(t, work, "rev-parse", "HEAD")
	refsGit(t, work, "push", "-q", origin, "HEAD:refs/heads/main")
	refsGit(t, work, "commit", "-q", "--allow-empty", "-m", "pr")
	w.head = refsGit(t, work, "rev-parse", "HEAD")
	refsGit(t, work, "push", "-q", origin, "HEAD:refs/pull/7/head")
	refsGit(t, root, "clone", "-q", origin, w.clone)
	return w
}

// prFetchTestRun runs one entry in-process over w's project, repos_dir w.root, and gives its exit,
// stdout and stderr.
func prFetchTestRun(t *testing.T, w prFetchTestWorld, run func(c *call) int, args ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	c := &call{args: args, stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{project: w.proj, settings: []setting{{key: reposDirKey, value: w.root}}}}
	code := run(c)
	return code, out.String(), errs.String()
}

func prFetchTestFetch(c *call) int   { return prFetchEntry(c, prFetchRepo, prFetchHost) }
func prFetchTestRemerge(c *call) int { return prFetchRemerge(c, prFetchRepo(context.Background())) }
func prFetchTestDrop(c *call) int    { return prFetchRefsDrop(c, prFetchRepo(context.Background())) }

// _pr-fetch prints the refs' stem, the fetched base and the clone, on three lines, and exits 0; a stop
// prints its line on stdout alone, exits 1 and leaves no ref.
func TestPRFetchEntryPrints(t *testing.T) {
	w := prFetchTestSetup(t)
	code, out, errs := prFetchTestRun(t, w, prFetchTestFetch, "dropped-lines", "o/r", "7", w.head, "main", "1", "60", "60")
	if want := prFetchTestRef + "\n" + w.tip + "\n" + w.clone + "\n"; code != 0 || out != want || errs != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want exit 0, stdout %q", code, out, errs, want)
	}
	if refs := refsGit(t, w.clone, "for-each-ref", "--format=%(refname)", "refs/swarm"); refs != prFetchTestRef+"/base\n"+prFetchTestRef+"/head" {
		t.Errorf("refs %q, want the fetch's two", refs)
	}

	code, out, errs = prFetchTestRun(t, w, prFetchTestFetch, "base-union", "o/r", "7", w.tip, "main", "2", "60", "60")
	want := "base-union: https://github.com/o/r/pull/7's head on " + filepath.Join(w.root, "o", "r.git") + " (refs/pull/7/head) is " +
		w.head + ", not " + w.tip + ": the PR moved, or GitHub has not updated the ref yet; run it on the head the PR has\n"
	if code != 1 || out != want || errs != "" {
		t.Errorf("a moved head: exit %d, stdout %q, stderr %q; want exit 1, stdout %q", code, out, errs, want)
	}
	if refs := refsGit(t, w.clone, "for-each-ref", "--format=%(refname)", merge.PRFetchRefs+"7-2"); refs != "" {
		t.Errorf("a moved head left refs %q", refs)
	}
}

// Each entry's usage failure: exit 1, its line on stderr and nothing on stdout, with nothing fetched
// or deleted.
func TestPRFetchEntriesUsage(t *testing.T) {
	w := prFetchTestSetup(t)
	refsGit(t, w.clone, "update-ref", prFetchTestRef+"/head", w.tip)
	cases := []struct {
		name string
		run  func(c *call) int
		args []string
		want string
	}{
		{"_pr-fetch with seven", prFetchTestFetch, []string{"w", "o/r", "7", w.head, "main", "1", "60"}, "_pr-fetch takes <who> <owner/repo>"},
		{"_pr-fetch with a number that is no digits", prFetchTestFetch, []string{"w", "o/r", "7/x", w.head, "main", "1", "60", "60"}, "<n> and <id> must be digits"},
		{"_pr-fetch with an id that is no digits", prFetchTestFetch, []string{"w", "o/r", "7", w.head, "main", "", "60", "60"}, "<n> and <id> must be digits"},
		{"_pr-fetch with a moved wait that is no whole number", prFetchTestFetch, []string{"w", "o/r", "7", w.head, "main", "1", "60", "1.5"}, "<moved wait> a whole number"},
		{"_remerge-git with none", prFetchTestRemerge, nil, "_remerge-git takes <min>, and was given 0 argument(s)"},
		{"_refs-drop with one", prFetchTestDrop, []string{w.clone}, "_refs-drop takes <dir> <ref>"},
		{"_refs-drop with an empty dir", prFetchTestDrop, []string{"", prFetchTestRef}, "_refs-drop takes <dir> <ref>"},
		{"_refs-drop with another ref", prFetchTestDrop, []string{w.clone, "refs/swarm/other"}, "the ref under " + merge.PRFetchRefs},
	}
	for _, tc := range cases {
		code, out, errs := prFetchTestRun(t, w, tc.run, tc.args...)
		if code != 1 || out != "" || !strings.Contains(errs, tc.want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 1, %q on stderr", tc.name, code, out, errs, tc.want)
		}
	}
	if refs := refsGit(t, w.clone, "for-each-ref", "--format=%(refname)", "refs/swarm"); refs != prFetchTestRef+"/head" {
		t.Errorf("refs %q, want the one made before, none fetched or deleted", refs)
	}
}

// _remerge-git prints this machine's git version and exits 0 at a minimum it meets, 1 at one it does
// not; _refs-drop deletes the refs and exits 0, and exits 0 again with them gone.
func TestPRFetchEntriesRemergeAndDrop(t *testing.T) {
	w := prFetchTestSetup(t)
	code, out, _ := prFetchTestRun(t, w, prFetchTestRemerge, "2.0")
	ver := strings.TrimSuffix(out, "\n")
	if code != 0 || ver == "" || strings.ContainsAny(ver, " \n") || ver == merge.RemergeUnknown {
		t.Errorf("against 2.0: exit %d, stdout %q; want exit 0 and the version alone", code, out)
	}
	if code, out, _ = prFetchTestRun(t, w, prFetchTestRemerge, "999.0"); code != 1 || out != ver+"\n" {
		t.Errorf("against 999.0: exit %d, stdout %q; want exit 1 and %q", code, out, ver)
	}

	refsGit(t, w.clone, "update-ref", prFetchTestRef+"/head", w.tip)
	refsGit(t, w.clone, "update-ref", prFetchTestRef+"/base", w.tip)
	for range 2 {
		if code, out, errs := prFetchTestRun(t, w, prFetchTestDrop, w.clone, prFetchTestRef); code != 0 || out != "" || errs != "" {
			t.Errorf("_refs-drop: exit %d, stdout %q, stderr %q; want exit 0 and nothing printed", code, out, errs)
		}
		if refs := refsGit(t, w.clone, "for-each-ref", "refs/swarm"); refs != "" {
			t.Errorf("_refs-drop left %q", refs)
		}
	}
}

// A TERM sent to the binary alone, while its fetch hangs, ends the fetch at once: the binary exits 143,
// as within did, prints nothing, leaves no ref, and the fetch's group, the hung upload-pack's child in
// it, is killed with it. The binary runs as a child of the test, as bash runs it.
func TestPRFetchEntryStopKillsGroup(t *testing.T) {
	w := prFetchTestSetup(t)
	hang := filepath.Join(w.root, "hang")
	script := "#!/bin/sh\nsleep 30 &\necho $! >> " + strconv.Quote(filepath.Join(w.root, refsChildren)) + "\nexec sleep 30\n"
	if err := os.WriteFile(hang, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	refsGit(t, w.clone, "config", "remote.origin.uploadpack", hang)
	cmd := exec.Command(os.Args[0], "_pr-fetch", "dropped-lines", "o/r", "7", w.head, "main", "1", "60", "60")
	var out bytes.Buffer
	cmd.Stdout = &out
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	cmd.Env = append(base, runMainEnv+"=1", envProject+"="+w.proj, envCfgPrefix+reposDirKey+"="+w.root)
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
		t.Fatalf("the binary did not end within %v of the TERM", refsTestLimit)
	}
	if code := cmd.ProcessState.ExitCode(); code != 128+int(syscall.SIGTERM) || out.String() != "" {
		t.Errorf("%s, stdout %q; want exit %d and no output", cmd.ProcessState, out.String(), 128+int(syscall.SIGTERM))
	}
	if refs := refsGit(t, w.clone, "for-each-ref", "refs/swarm"); refs != "" {
		t.Errorf("the stopped fetch left %q", refs)
	}
	refsChildrenGone(t, w.root)
}
