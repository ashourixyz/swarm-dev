package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/reportwindow"
	"github.com/redscaresu/swarm-dev/internal/stacked"
)

// stackedLogEnv names the log the tests' stubs append each call to.
const stackedLogEnv = "STACKED_TEST_LOG"

// stackedLateBy is how far past the window's deadline a read may end before a test calls it unbounded:
// room for process starts and the kill on a loaded machine, and less than the fetch's own time, which a
// read handed a fresh window would run on for past the deadline.
const stackedLateBy = 1500 * time.Millisecond

// stackedGitStub answers the reads stacked.Lines makes of git -C <dir>: every story branch fetches,
// origin's default branch is main and fetches, and no ref is in any branch.
const stackedGitStub = `shift 2
case "$*" in
  "fetch -q origin +refs/heads/story/"*) exit 0 ;;
  "remote set-head origin --auto") exit 0 ;;
  "symbolic-ref -q --short refs/remotes/origin/HEAD") echo origin/main; exit 0 ;;
  "fetch -q origin +refs/heads/main:refs/remotes/origin/main") exit 0 ;;
  "merge-base --is-ancestor "*) exit 1 ;;
esac
exit 9`

// stackedGhStub answers gh pr list --head story/<p> for each parent, by its name, and logs the folder
// it ran in.
const stackedGhStub = `pwd -P >> "$` + stackedLogEnv + `"
case "$4" in
  story/p-open) echo '[{"state":"OPEN"}]' ;;
  story/p-merged*) echo '[{"state":"CLOSED"},{"state":"MERGED"}]' ;;
  story/p-closed) echo '[{"state":"CLOSED"}]' ;;
  *) exit 1 ;;
esac`

// stackedSwarmStub is bin/swarm.sh's _next-reads builder-state: c2's builder is gone and every other
// is open. It logs what it read on stdin and the deadline it was handed.
const stackedSwarmStub = `printf 'stdin=%s end=%s\n' "$(cat)" "$SWARM_REPORT_END" >> "$` + stackedLogEnv + `"
shift 2
for s; do
  st=open; [ "$s" = c2 ] && st=none
  printf 'builder\t%s\t%s\n' "$s" "$st"
done`

// stackedWorld is a project whose stories c1 and c2 build in repo svc, each stacked on parents, with
// stubs for gh, git and swarm.sh that log each call.
type stackedWorld struct {
	root, svc, log string
	c              *call
}

// stackedScript writes an executable sh script at path that logs `<name> <args>` and then runs body.
func stackedScript(t *testing.T, path, name, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nprintf '" + name + " %s\\n' \"$*\" >> \"$" + stackedLogEnv + "\"\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// stackedWrite writes text at path, making its folder.
func stackedWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stackedSetup makes the world, with git and gh stubbed by gitBody and ghBody, first on PATH.
func stackedSetup(t *testing.T, gitBody, ghBody string) stackedWorld {
	t.Helper()
	root := t.TempDir()
	w := stackedWorld{root: root, svc: filepath.Join(root, "repos", "svc"), log: filepath.Join(root, "calls.log")}
	proj, board := filepath.Join(root, "proj"), filepath.Join(root, "proj", "docs")
	stubs := filepath.Join(root, "stubs")
	stackedScript(t, filepath.Join(stubs, "git"), "git", gitBody)
	stackedScript(t, filepath.Join(stubs, "gh"), "gh", ghBody)
	stackedScript(t, filepath.Join(root, "home", "bin", "swarm.sh"), "swarm", stackedSwarmStub)
	t.Setenv("PATH", stubs+":"+os.Getenv("PATH"))
	t.Setenv(stackedLogEnv, w.log)
	t.Setenv(nextEnvHerdr, nextHerdrOn)
	for _, d := range []string{proj + "/.git", w.svc + "/.git", w.svc + "-wt/c1", w.svc + "-wt/c2"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for slug, status := range map[string]string{"c1": "ready", "c2": "blocked", "c3": "done"} {
		stackedWrite(t, board+"/stories/"+slug+".md", "---\nstatus: "+status+"\nrepo: svc\n---\n")
	}
	events := ""
	for _, r := range [][2]string{{"c1", "p-open p-merged"}, {"c2", "p-closed p-merged2"}, {"c3", "p-open"}} {
		events += "2026-12-12T00:00:00Z\tstacked\t" + r[0] + "\t-\tok (on " + r[1] + ")\n"
	}
	stackedWrite(t, root+"/events.tsv", events)
	w.c = &call{stdin: strings.NewReader("the caller's stdin\n"), stdout: &strings.Builder{}, stderr: &strings.Builder{},
		store: store.Files{}, frame: frame{home: root + "/home", project: proj, board: board, eventsLog: root + "/events.tsv",
			settings: []setting{{key: reposDirKey, value: root + "/repos", source: "default"}}}}
	return w
}

// stackedWindow is a report window of secs seconds from now, its skip file in dir.
func stackedWindow(dir string, secs int) reportwindow.Window {
	return reportwindow.Start(reportwindow.Env{Seconds: strconv.Itoa(secs), TmpDir: dir, PID: 1}, clock.Real())
}

// stackedLog is the stubs' log, one call a line, none when no stub got as far as its log line: a
// machine under load can start a stub so late that the deadline kills it first.
func stackedLog(t *testing.T, w stackedWorld) []string {
	t.Helper()
	b, err := os.ReadFile(w.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// stackedCount is how many of lines start with prefix.
func stackedCount(lines []string, prefix string) int {
	n := 0
	for _, l := range lines {
		if strings.HasPrefix(l, prefix) {
			n++
		}
	}
	return n
}

// stackedSkipped is the window's skip file, "" when it has none.
func stackedSkipped(t *testing.T, win reportwindow.Window) string {
	t.Helper()
	b, err := os.ReadFile(win.SkipFile)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// If the wiring stopped giving stacked_lines' lines (a parent to merge, a parent merged into the base
// line, a parent lost), read the base once per child, ran the builder-state bridge per child or
// outside its one run, handed the bridge the caller's stdin, or ran gh outside the repo's folder, this
// goes red.
func TestStackedDepsLines(t *testing.T) {
	w := stackedSetup(t, stackedGitStub, stackedGhStub)
	win := stackedWindow(w.root, 60)
	got := stacked.Lines(stackedDeps(w.c, win, ""))
	want := []string{
		"c1: merge origin/story/p-open",
		"c1: merge origin/main (p-merged merged)",
		"c2: lost story/p-closed (no builder)",
		"c2: merge origin/main (p-merged2 merged) (no builder)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines = %q\nwant %q", got, want)
	}
	log := stackedLog(t, w)
	if n := stackedCount(log, "git -C "+w.svc+" symbolic-ref"); n != 1 {
		t.Errorf("the base was read %d times for two children in one repo, want once; calls:\n%s", n, strings.Join(log, "\n"))
	}
	if n := stackedCount(log, "swarm _next-reads builder-state c1 c2"); n != 1 || stackedCount(log, "swarm ") != 1 {
		t.Errorf("the builder-state bridge ran %d times for c1 c2, and the bridge %d times; want once each; calls:\n%s",
			n, stackedCount(log, "swarm "), strings.Join(log, "\n"))
	}
	if n := stackedCount(log, "stdin= end="+win.End); n != 1 {
		t.Errorf("the bridge read stdin or missed the deadline %s; calls:\n%s", win.End, strings.Join(log, "\n"))
	}
	real, err := filepath.EvalSymlinks(w.svc)
	if err != nil {
		t.Fatal(err)
	}
	if n, all := stackedCount(log, real), stackedCount(log, "gh "); n != all || all != 4 {
		t.Errorf("gh ran %d times, %d in %s; want 4, all there; calls:\n%s", all, n, real, strings.Join(log, "\n"))
	}
}

// If the fetch lost ssh's BatchMode or GIT_TERMINAL_PROMPT=0, from the default ssh or the user's own
// GIT_SSH_COMMAND, a fetch that wants a passphrase would hang status, and this goes red. A fake ssh
// serves a local bare origin over an ssh-form URL and logs its argv and env.
func TestStackedDepsFetchNeverPrompts(t *testing.T) {
	w := baseSetup(t)
	fake := t.TempDir()
	log := filepath.Join(fake, "ssh.log")
	stackedScript(t, filepath.Join(fake, "ssh"), "argv",
		`printf 'prompt %s\n' "${GIT_TERMINAL_PROMPT-unset}" >> "$`+stackedLogEnv+`"
for a; do last=$a; done
exec sh -c "git ${last#git-}"`)
	t.Setenv(stackedLogEnv, log)
	t.Setenv("GIT_TERMINAL_PROMPT", "1")
	baseGit(t, w.svc, "push", "-q", "origin", "HEAD:refs/heads/story/c")
	baseGit(t, w.svc, "remote", "set-url", "origin", "fakehost:"+w.svcOrigin)
	path := os.Getenv("PATH")
	for _, tc := range []struct{ name, ssh, path string }{
		{"the default ssh", "", fake + ":" + path},
		{"GIT_SSH_COMMAND", filepath.Join(fake, "ssh"), path},
	} {
		t.Setenv(stackedSSHEnv, tc.ssh)
		t.Setenv("PATH", tc.path)
		if err := os.Remove(log); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		c := &call{store: store.Files{}, frame: frame{project: w.proj}}
		d := stackedDepsWith(c, stackedWindow(t.TempDir(), 60), nil)
		if got := d.FetchBranch(w.svc, "story/c"); got != stacked.RefYes {
			t.Errorf("%s: FetchBranch = %d, want %d (fetched)", tc.name, got, stacked.RefYes)
		}
		b, err := os.ReadFile(log)
		if err != nil {
			t.Fatalf("%s: the fake ssh never ran: %v", tc.name, err)
		}
		if s := string(b); !strings.Contains(s, " -o BatchMode=yes ") || !strings.Contains(s, "\nprompt 0\n") {
			t.Errorf("%s: ssh ran as\n%s\nwant -o BatchMode=yes in its argv and GIT_TERMINAL_PROMPT=0", tc.name, s)
		}
	}
}

// If a fetch that used up the window still started ls-remote, or left either read out of the skip
// file, or if ls-remote after a fetch that failed early got a fresh window in place of the time left,
// or a gh cut at the deadline went unnamed, this goes red.
func TestStackedDepsDeadline(t *testing.T) {
	t.Run("a fetch that uses up the window", func(t *testing.T) {
		w := stackedSetup(t, `shift 2; case "$1" in fetch) exec sleep 30 ;; esac; exit 2`, "")
		win := stackedWindow(w.root, 1)
		if got := stackedDepsWith(w.c, win, nil).FetchBranch(w.svc, "story/c1"); got != stacked.RefCut {
			t.Errorf("FetchBranch = %d, want %d (cut)", got, stacked.RefCut)
		}
		if got := stackedSkipped(t, win); got != "git fetch\ngit ls-remote\n" {
			t.Errorf("skip file = %q, want git fetch then git ls-remote", got)
		}
		if log := stackedLog(t, w); stackedCount(log, "git -C "+w.svc+" ls-remote") != 0 {
			t.Errorf("ls-remote started past the deadline; calls:\n%s", strings.Join(log, "\n"))
		}
	})
	t.Run("ls-remote after a fetch that fails early", func(t *testing.T) {
		const secs, fetchSecs = 4, 2
		w := stackedSetup(t, `shift 2; case "$1" in fetch) sleep `+strconv.Itoa(fetchSecs)+`; exit 1 ;; ls-remote) exec sleep 30 ;; esac; exit 9`, "")
		win := stackedWindow(w.root, secs)
		start := clock.Real()
		got := stackedDepsWith(w.c, win, nil).FetchBranch(w.svc, "story/c1")
		if took := clock.Real().Sub(start); took > secs*time.Second+stackedLateBy {
			t.Errorf("FetchBranch took %s in a %d s window; ls-remote got more than the time left", took, secs)
		}
		if got != stacked.RefCut {
			t.Errorf("FetchBranch = %d, want %d (cut)", got, stacked.RefCut)
		}
		if got := stackedSkipped(t, win); got != "git ls-remote\n" {
			t.Errorf("skip file = %q, want git ls-remote alone", got)
		}
	})
	t.Run("a fetch that fails with time left is a failure, not a cut", func(t *testing.T) {
		w := stackedSetup(t, `shift 2; exit 1`, "")
		win := stackedWindow(w.root, 30)
		if got := stackedDepsWith(w.c, win, nil).FetchBranch(w.svc, "story/c1"); got != stacked.RefNo {
			t.Errorf("FetchBranch = %d, want %d (failed)", got, stacked.RefNo)
		}
	})
	t.Run("a gh cut at the deadline", func(t *testing.T) {
		w := stackedSetup(t, stackedGitStub, "exec sleep 30")
		win := stackedWindow(w.root, 1)
		if _, err := stackedDepsWith(w.c, win, nil).PRList(w.svc, "p-open"); err == nil {
			t.Error("PRList past the deadline gave no error")
		}
		if got := stackedSkipped(t, win); got != "gh pr list\n" {
			t.Errorf("skip file = %q, want gh pr list, as report_wrappers names it", got)
		}
	})
}

// If hasRef read a missing ref as present, or a present one as missing, a cut fetch would give a merge
// line from nothing, or the time-limit line over a ref the repo has, and this goes red.
func TestStackedDepsHasRef(t *testing.T) {
	w := baseSetup(t)
	d := stackedDepsWith(&call{store: store.Files{}, frame: frame{project: w.proj}}, stackedWindow(t.TempDir(), 60), nil)
	if !d.HasRef(w.svc, "HEAD") {
		t.Error("HasRef(HEAD) = false, want true")
	}
	if d.HasRef(w.svc, "origin/story/none") {
		t.Error("HasRef(origin/story/none) = true, want false")
	}
}
