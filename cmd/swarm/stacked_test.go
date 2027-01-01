package main

import (
	"fmt"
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

// stackedAgents is herdr's agent list with c1's builder open in this project's pane w1:p1, and c2's name
// in another project's.
const stackedAgents = `{"result":{"agents":[{"name":"c1","pane_id":"w1:p1"},{"name":"c2","pane_id":"w9:p9"}]}}`

// stackedWorld is a project whose stories c1 and c2 build in repo svc, each stacked on parents, with
// stubs for gh and git that log each call.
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
	writeExecutable(t, path, script)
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
	state := proj + "/.swarm/state"
	stackedWrite(t, state+"/tab", "w1:p1 c1\n")
	w.c = &call{stdin: strings.NewReader("the caller's stdin\n"), stdout: &strings.Builder{}, stderr: &strings.Builder{},
		store: store.Files{}, frame: frame{home: root + "/home", project: proj, board: board, eventsLog: root + "/events.tsv",
			agentNameMax: "32", env: map[string]string{nextEnvHerdr: nextHerdrOn, frameEnvStateDir: state},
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
// line, a parent lost), read the base once per child, called an open builder gone, took another
// project's agent for a builder, called a builder gone when herdr gave no list, started a swarm.sh, or
// ran gh outside the repo's folder, this goes red.
func TestStackedDepsLines(t *testing.T) {
	w := stackedSetup(t, stackedGitStub, stackedGhStub)
	win := stackedWindow(w.root, 60)
	got := stacked.Lines(stackedDeps(w.c, win, stackedAgents))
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
	real, err := filepath.EvalSymlinks(w.svc)
	if err != nil {
		t.Fatal(err)
	}
	if n, all := stackedCount(log, real), stackedCount(log, "gh "); n != all || all != 4 {
		t.Errorf("gh ran %d times, %d in %s; want 4, all there; calls:\n%s", all, n, real, strings.Join(log, "\n"))
	}
	for i := range want {
		want[i] = strings.TrimSuffix(want[i], " (no builder)")
	}
	if got := stacked.Lines(stackedDeps(w.c, win, "")); !slices.Equal(got, want) {
		t.Errorf("with no agent list, lines = %q\nwant no builder called gone: %q", got, want)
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
		d := stackedDeps(c, stackedWindow(t.TempDir(), 60), "")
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
		if got := stackedDeps(w.c, win, "").FetchBranch(w.svc, "story/c1"); got != stacked.RefCut {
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
		got := stackedDeps(w.c, win, "").FetchBranch(w.svc, "story/c1")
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
		if got := stackedDeps(w.c, win, "").FetchBranch(w.svc, "story/c1"); got != stacked.RefNo {
			t.Errorf("FetchBranch = %d, want %d (failed)", got, stacked.RefNo)
		}
	})
	t.Run("a gh cut at the deadline", func(t *testing.T) {
		w := stackedSetup(t, stackedGitStub, "exec sleep 30")
		win := stackedWindow(w.root, 1)
		if _, err := stackedDeps(w.c, win, "").PRList(w.svc, "p-open"); err == nil {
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
	d := stackedDeps(&call{store: store.Files{}, frame: frame{project: w.proj}}, stackedWindow(t.TempDir(), 60), "")
	if !d.HasRef(w.svc, "HEAD") {
		t.Error("HasRef(HEAD) = false, want true")
	}
	if d.HasRef(w.svc, "origin/story/none") {
		t.Error("HasRef(origin/story/none) = true, want false")
	}
}

// stackedSpentGh is the gh behind the shim for a stacked story's parents, before graphqlSpentGh at $R/spent. It
// logs each call to stacked.log. A gh pr list by a parent's branch gives $R/states/<branch> while GraphQL is not
// spent. REST's list by that branch gives $R/pulls/<slug>, through the caller's filter, and a 502 with no file.
const stackedSpentGh = `#!/bin/bash
R='%s'
echo "$*" >> "$R/stacked.log"
case "$*" in
  "pr list --head story/p-"*) (( $(date +%%s) < $(<"$R/reset") )) || exec cat "$R/states/$4" ;;
  "api repos/o/r/pulls?state=all&head=o%%3Astory%%2Fp-"*)
    slug="${2#*%%2F}"; slug="${slug%%%%&*}"
    [[ -e "$R/pulls/$slug" ]] || { printf 'HTTP/2.0 502 Bad Gateway\r\n\r\n'; echo "gh: HTTP 502" >&2; exit 1; }
    printf 'HTTP/2.0 200 OK\r\n\r\n'; exec jq -r "$4" "$R/pulls/$slug" ;;
esac
exec "$R/spent/gh" "$@"
`

// Story c is stacked on a parent whose PR is open, one merged (its story file still on the board and its branch
// gone from origin), one closed, and one with no PR. status must give the same line for the first three by REST,
// under gh_api = rest and once GitHub refuses GraphQL for its hourly limit, as by GraphQL. The merged one must
// never read as lost, and an empty or failed REST list must leave could not check, not a guess. With GraphQL to
// spend and no gh_api line, each parent's read is the one gh pr list.
func TestStackedGraphQLSpent(t *testing.T) {
	t.Parallel()
	f := graphqlSpentNew(t)
	f.resets(time.Now().Add(-time.Minute))
	for _, move := range []error{os.Mkdir(f.root+"/spent", 0o755), os.Rename(f.bin+"/gh", f.root+"/spent/gh")} {
		if move != nil {
			t.Fatal(move)
		}
	}
	writeExecutable(t, f.bin+"/gh", fmt.Sprintf(stackedSpentGh, f.root))
	parents := []string{"p-open", "p-merged", "p-closed", "p-none"}
	for _, p := range parents {
		f.story(p, "status: review", "kind: code")
	}
	f.story("c", "status: ready", "kind: code")
	f.write("proj/.swarm/events.tsv", "2026-12-31T00:00:00Z\tstacked\tc\t-\tok (on "+strings.Join(parents, " ")+")\n")
	child, parent := f.git(f.proj, "commit-tree", "HEAD^{tree}", "-m", "c"), f.git(f.proj, "commit-tree", "HEAD^{tree}", "-m", "p")
	f.git(f.proj, "worktree", "add", "-q", "-b", "story/c", f.proj+"-wt/c", child)
	f.git(f.proj, "push", "-q", "origin", "story/c", parent+":refs/heads/story/p-open", parent+":refs/heads/story/p-closed", parent+":refs/heads/story/p-none")
	for p, states := range map[string][2]string{
		"p-open":   {`[{"state":"OPEN"}]`, `[{"state":"open","merged_at":null,"head":{"ref":"story/p-open"}}]`},
		"p-merged": {`[{"state":"MERGED"}]`, `[{"state":"closed","merged_at":"2026-12-31T00:00:00Z","head":{"ref":"story/p-merged"}}]`},
		"p-closed": {`[{"state":"CLOSED"}]`, `[{"state":"closed","merged_at":null,"head":{"ref":"story/p-closed"}}]`},
		"p-none":   {`[]`, `[]`},
	} {
		f.write("states/story/"+p, states[0]+"\n")
		f.write("pulls/"+p, states[1]+"\n")
	}
	const open, closed, merged = "c: merge origin/story/p-open", "c: lost story/p-closed", "c: merge origin/main (p-merged merged)"
	graphQL := []string{open, closed, "c: merge origin/story/p-none", merged}
	config := f.read("proj/.claude/swarm/config")
	for _, c := range []struct {
		name        string
		before      func()
		want        []string
		lists, rest int // the parents' reads by gh pr list and by REST
	}{
		{"GraphQL to spend", func() {}, graphQL, 4, 0},
		{"gh_api = rest", func() { f.write("proj/.claude/swarm/config", config+"gh_api = rest\n") }, graphQL, 1, 4},
		{"GraphQL refused", func() {
			f.write("proj/.claude/swarm/config", config)
			f.resets(time.Now().Add(20 * time.Minute))
		}, []string{open, closed, "c: could not check p-none", merged}, 2, 4}, // the first refusal leaves the mark; p-none asks both
		{"REST fails too", func() { tellMust(t, os.RemoveAll(f.root+"/pulls")) },
			[]string{"c: could not check p-open", "c: could not check p-merged", "c: could not check p-closed", "c: could not check p-none"}, 4, 4},
	} {
		c.before()
		_ = os.Remove(f.root + "/stacked.log")
		code, out := f.does("status")
		var got []string
		for line := range strings.Lines(out) {
			if line = strings.TrimSpace(line); strings.HasPrefix(line, "c: ") {
				got = append(got, strings.TrimSuffix(line, " (no builder)"))
			}
		}
		if code != 0 || !slices.Equal(got, c.want) {
			t.Errorf("%s: exit %d, lines %q\nwant %q:\n%s", c.name, code, got, c.want, out)
		}
		calls := strings.Split(f.read("stacked.log"), "\n")
		if lists, rest := stackedCount(calls, "pr list --head story/p-"), stackedCount(calls, "api repos/o/r/pulls?state=all&head="); lists != c.lists || rest != c.rest {
			t.Errorf("%s: %d reads of a parent by gh pr list and %d by REST, want %d and %d:\n%s", c.name, lists, rest, c.lists, c.rest, strings.Join(calls, "\n"))
		}
	}
}
