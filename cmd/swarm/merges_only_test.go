package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The _base-merges-only entry, in-process and, for a signal, as a child of the test, over
// prFetchTestSetup's origin and clone: main's tip, then PR 7's head, a commit of its own on it.
// internal/merge's mergesonly_test.go holds the rules; these hold what the entry prints and exits.

func mergesOnlyTestRun(c *call) int { return mergesOnlyEntry(c, prFetchRepo, prFetchHost) }

// mergesOnlyTestRefs fails the test when the clone holds a ref under refs/swarm.
func mergesOnlyTestRefs(t *testing.T, w prFetchTestWorld, name string) {
	t.Helper()
	if refs := refsGit(t, w.clone, "for-each-ref", "refs/swarm"); refs != "" {
		t.Errorf("%s: left %q", name, refs)
	}
}

// A head that is the reviewed one plus a clean merge of main prints that merge and exits 0; a commit
// of its own prints why on stdout and exits 1; a head the PR does not have is the fetch's stop, a die
// line on stderr starting `swarm: base-merges: `, exit 1. None leaves a ref.
func TestMergesOnlyEntryPrints(t *testing.T) {
	w := prFetchTestSetup(t)
	origin := filepath.Join(w.root, "o", "r.git")
	// w.head with main merged in again: its tree is w.head's, as git's own merge of the two makes it.
	m := refsGit(t, origin, "commit-tree", w.head+"^{tree}", "-p", w.head, "-p", w.tip, "-m", "merge main")
	refsGit(t, origin, "update-ref", "refs/pull/7/head", m)
	code, out, errs := prFetchTestRun(t, w, mergesOnlyTestRun, "o/r", "7", w.head, m, "main", "2.0", "60", "60")
	if code != 0 || out != m+"\n" || errs != "" {
		t.Errorf("a clean merge: exit %d, stdout %q, stderr %q; want exit 0, stdout %q", code, out, errs, m+"\n")
	}
	mergesOnlyTestRefs(t, w, "a clean merge")

	refsGit(t, origin, "update-ref", "refs/pull/7/head", w.head)
	code, out, errs = prFetchTestRun(t, w, mergesOnlyTestRun, "o/r", "7", w.tip, w.head, "main", "2.0", "60", "60")
	want := w.head[:7] + ", after " + w.tip[:7] + ", is a commit of its own, not a merge of main\n"
	if code != 1 || out != want || errs != "" {
		t.Errorf("a commit of its own: exit %d, stdout %q, stderr %q; want exit 1, stdout %q", code, out, errs, want)
	}
	mergesOnlyTestRefs(t, w, "a commit of its own")

	code, out, errs = prFetchTestRun(t, w, mergesOnlyTestRun, "o/r", "7", w.tip, m, "main", "2.0", "60", "60")
	if code != 1 || out != "" || !strings.HasPrefix(errs, "swarm: base-merges: https://github.com/o/r/pull/7's head on ") {
		t.Errorf("a head the PR does not have: exit %d, stdout %q, stderr %q; want exit 1 and the fetch's die line", code, out, errs)
	}
	mergesOnlyTestRefs(t, w, "a head the PR does not have")
}

// A wrong argument exits 1 with one line on stderr and nothing on stdout, fetching nothing.
func TestMergesOnlyEntryUsage(t *testing.T) {
	w := prFetchTestSetup(t)
	for name, args := range map[string][]string{
		"seven arguments":                   {"o/r", "7", w.tip, w.head, "main", "2.0", "60"},
		"a number that is no digits":        {"o/r", "7x", w.tip, w.head, "main", "2.0", "60", "60"},
		"a reviewed head that is no SHA":    {"o/r", "7", "--all", w.head, "main", "2.0", "60", "60"},
		"a head that is short":              {"o/r", "7", w.tip, w.head[:7], "main", "2.0", "60", "60"},
		"a moved wait that is no whole one": {"o/r", "7", w.tip, w.head, "main", "2.0", "60", "1.5"},
		"a repo with no owner":              {"r", "7", w.tip, w.head, "main", "2.0", "60", "60"},
		"a base with a colon":               {"o/r", "7", w.tip, w.head, "main:x", "2.0", "60", "60"},
	} {
		code, out, errs := prFetchTestRun(t, w, mergesOnlyTestRun, args...)
		if code != 1 || out != "" || !strings.HasPrefix(errs, "swarm: "+mergesOnlyUsage) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 1 and the usage line", name, code, out, errs)
		}
	}
	mergesOnlyTestRefs(t, w, "a wrong argument")
}

// A TERM sent to the binary alone, while its fetch hangs, ends it at once: the binary exits 143, prints
// nothing, leaves no ref, and the fetch's group, the hung upload-pack's child in it, is killed with it.
func TestMergesOnlyEntryStop(t *testing.T) {
	w := prFetchTestSetup(t)
	hang := filepath.Join(w.root, "hang")
	script := "#!/bin/sh\nsleep 30 &\necho $! >> " + strconv.Quote(filepath.Join(w.root, refsChildren)) + "\nexec sleep 30\n"
	if err := os.WriteFile(hang, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	refsGit(t, w.clone, "config", "remote.origin.uploadpack", hang)
	cmd := exec.Command(os.Args[0], "_base-merges-only", "o/r", "7", w.tip, w.head, "main", "2.0", "60", "60")
	var out bytes.Buffer
	cmd.Stdout = &out
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	cmd.Env = append(env, runMainEnv+"=1", envProject+"="+w.proj, envCfgPrefix+reposDirKey+"="+w.root)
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
	mergesOnlyTestRefs(t, w, "the stopped fetch")
	refsChildrenGone(t, w.root)
}
