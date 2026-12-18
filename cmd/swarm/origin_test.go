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

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
)

// originTestURL is the origin of the test project.
const originTestURL = "https://github.com/Acme/Widgets.git"

// originTestGhEnv picks what the stub gh does: ok, fail or hang.
const originTestGhEnv = "ORIGIN_TEST_GH"

// originTestWorld is a project at <root>/proj, a git repo with .swarm/ and, unless told not to, origin
// originTestURL; and a stub gh first on PATH that logs each call to <root>/gh.log and does as
// originTestGhEnv says. A hang starts a child sleep, its pid in <root>/children (refsChildren), and
// sleeps.
type originTestWorld struct{ root, proj, log string }

func originTestSetup(t *testing.T, origin bool) originTestWorld {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	w := originTestWorld{root: root, proj: filepath.Join(root, "proj"), log: filepath.Join(root, "gh.log")}
	for _, d := range []string{filepath.Join(w.proj, ".swarm"), filepath.Join(root, "stub")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	refsGit(t, w.proj, "init", "-q")
	if origin {
		refsGit(t, w.proj, "remote", "add", "origin", originTestURL)
	}
	script := "#!/bin/sh\necho \"$*\" >> " + strconv.Quote(w.log) + "\ncase \"$" + originTestGhEnv + "\" in\n" +
		"  ok) echo '{\"nameWithOwner\":\"Acme/Widgets\"}'; echo 'hint: a newer gh' >&2 ;;\n" +
		"  fail) echo 'gh: HTTP 502' >&2; exit 1 ;;\n" +
		"  hang) sleep 30 & echo $! >> " + strconv.Quote(filepath.Join(root, refsChildren)) + "; exec sleep 30 ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(root, "stub", "gh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(root, "stub")+string(os.PathListSeparator)+os.Getenv("PATH"))
	return w
}

// originTestEntry runs the entry in-process over w's project with args, gh doing as gh says, and gives
// its exit, stdout and stderr.
func originTestEntry(t *testing.T, w originTestWorld, gh string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv(originTestGhEnv, gh)
	var out, errs bytes.Buffer
	c := &call{args: args, stdout: &out, stderr: &errs, frame: frame{project: w.proj}, store: store.Files{}}
	code := originEntry(c, originRepo, originHost)
	return code, out.String(), errs.String()
}

// TestOriginEntryPrintsAsOriginRepo pins the entry's output, exit and memory to bash's origin_repo's:
// the name in lower case, kept as gh gave it; nothing for no origin; gh's last line when it fails; a
// name the memory keeps, with no gh call; and a memory whose last line has no newline yet, which read
// -r never reads, so gh is asked.
func TestOriginEntryPrintsAsOriginRepo(t *testing.T) {
	cases := []struct {
		name, gh, names string
		origin          bool
		wantCode        int
		wantOut         string
		wantNames       string
		wantGh          string
	}{
		{name: "a name in mixed case", gh: "ok", origin: true, wantOut: "acme/widgets\n",
			wantNames: originTestURL + " Acme/Widgets\n", wantGh: "repo view " + originTestURL + " --json nameWithOwner\n"},
		{name: "no origin", gh: "ok", wantCode: 1},
		{name: "gh failing", gh: "fail", origin: true, wantCode: 1, wantOut: "gh repo view failed (gh: HTTP 502)\n",
			wantGh: "repo view " + originTestURL + " --json nameWithOwner\n"},
		{name: "a kept name", gh: "fail", origin: true, names: originTestURL + " Acme/Kept\n", wantOut: "acme/kept\n",
			wantNames: originTestURL + " Acme/Kept\n"},
		{name: "a kept line still being written", gh: "ok", origin: true, names: originTestURL + " Acme/Kept", wantOut: "acme/widgets\n",
			wantNames: originTestURL + " Acme/Kept" + originTestURL + " Acme/Widgets\n", wantGh: "repo view " + originTestURL + " --json nameWithOwner\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := originTestSetup(t, tc.origin)
			names := filepath.Join(w.proj, ".swarm", "repo-names")
			if tc.names != "" {
				redScanTestWrite(t, names, tc.names)
			}
			code, out, errs := originTestEntry(t, w, tc.gh, "60")
			if code != tc.wantCode || out != tc.wantOut || errs != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit %d, stdout %q, no stderr", code, out, errs, tc.wantCode, tc.wantOut)
			}
			if got := refsRead(t, names); got != tc.wantNames {
				t.Errorf("repo-names %q, want %q", got, tc.wantNames)
			}
			if got := refsRead(t, w.log); got != tc.wantGh {
				t.Errorf("gh ran %q, want %q", got, tc.wantGh)
			}
		})
	}
}

// TestOriginEntryCutsGhAtTheWait pins gh past its wait: the entry prints the no-answer line naming the
// wait as given, never gh's failure, exits 1 near the wait, and kills gh's whole group, so the child a
// hung gh started is gone too, as within's kill of the group left none. A wait whose @ deadline has
// passed starts no gh.
func TestOriginEntryCutsGhAtTheWait(t *testing.T) {
	w := originTestSetup(t, true)
	start := clock.Real()
	code, out, _ := originTestEntry(t, w, "hang", "1")
	took := clock.Real().Sub(start)
	want := "gh did not say within 1s which GitHub repo " + originTestURL + " is\n"
	if code != 1 || out != want || took > refsTestLimit {
		t.Errorf("exit %d, stdout %q after %v; want exit 1, stdout %q within %v", code, out, took, want, refsTestLimit)
	}
	refsChildrenGone(t, w.root)

	w = originTestSetup(t, true)
	code, out, _ = originTestEntry(t, w, "hang", "@1")
	want = "gh did not say within @1s which GitHub repo " + originTestURL + " is\n"
	if code != 1 || out != want || refsRead(t, w.log) != "" {
		t.Errorf("a passed deadline: exit %d, stdout %q, gh ran %q; want exit 1, stdout %q, no gh", code, out, refsRead(t, w.log), want)
	}
}

// TestOriginEntryTakesOneArgument pins the usage failure: exit 1, which every caller reads as a
// failure, its line on stderr and nothing on stdout, with no git or gh run.
func TestOriginEntryTakesOneArgument(t *testing.T) {
	w := originTestSetup(t, true)
	code, out, errs := originTestEntry(t, w, "ok")
	if code != 1 || out != "" || !strings.Contains(errs, "_origin-repo takes <wait>, and was given 0 argument(s)") || refsRead(t, w.log) != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, gh ran %q; want exit 1, the usage line on stderr alone", code, out, errs, refsRead(t, w.log))
	}
}

// A TERM sent to the binary alone, while its gh hangs, ends the read at once: the binary exits 143, as
// within did, prints nothing, and gh's group, the hung gh's child in it, is killed with it. The binary
// runs as a child of the test, as bash runs it.
func TestOriginEntryStopKillsGroup(t *testing.T) {
	w := originTestSetup(t, true)
	cmd := exec.Command(os.Args[0], "_origin-repo", "60")
	var out bytes.Buffer
	cmd.Stdout = &out
	base := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "SWARMDEV_") })
	cmd.Env = append(base, runMainEnv+"=1", envProject+"="+w.proj, originTestGhEnv+"=hang")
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
	refsChildrenGone(t, w.root)
}
