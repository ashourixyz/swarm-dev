package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// tidyCmdFreedKB is the size tidyCmdStore's DiskKB gives the worktree, which --yes must print as freed.
const tidyCmdFreedKB = 2048

// tidyCmdStore is the real store with DiskKB fixed: the size --yes frees comes from DiskUsage alone.
type tidyCmdStore struct {
	recordingStore
	asked []string
}

func (s *tidyCmdStore) DiskKB(path string) (int64, error) {
	s.asked = append(s.asked, path)
	return tidyCmdFreedKB, nil
}

// tidyCmdWorld is a project cloned from a bare origin, one worktree <repo>-wt/old on story/old pushed
// to origin and not on the board, a tab record naming pane w:2, and bin/ with herdr and gh stubs that
// log each call to log. git reads no config of the user's.
type tidyCmdWorld struct {
	proj, tree, state, bin, log string
}

func tidyCmdSetup(t *testing.T) tidyCmdWorld {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := tidyCmdWorld{proj: filepath.Join(root, "proj"), state: filepath.Join(root, "state"),
		bin: filepath.Join(root, "bin"), log: filepath.Join(root, "calls.log")}
	origin := filepath.Join(root, "origin.git")
	baseGit(t, root, "init", "-q", "--bare", "-b", "main", origin)
	baseGit(t, root, "clone", "-q", origin, w.proj)
	baseGit(t, w.proj, "commit", "-q", "--allow-empty", "-m", "one")
	baseGit(t, w.proj, "push", "-q", "origin", "HEAD:main")
	w.tree = boardstate.WorktreeFor(w.proj, "old")
	baseGit(t, w.proj, "worktree", "add", "-q", "-b", "story/old", w.tree)
	baseGit(t, w.tree, "push", "-q", "origin", "story/old")
	for _, d := range []string{filepath.Join(w.proj, "docs", "stories"), w.state, w.bin} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	tidyCmdWrite(t, filepath.Join(w.state, "ta"), "w:2 tb\n", 0o600)
	herdr := "#!/bin/sh\necho \"herdr $*\" >> " + w.log + "\ncase \"$1 $2\" in\n" +
		"'agent list') echo '{\"result\":{\"agents\":[]}}' ;;\n" +
		"'pane list') echo '{\"result\":{\"panes\":[{\"pane_id\":\"w:1\",\"cwd\":\"/elsewhere\"},{\"pane_id\":\"w:2\",\"cwd\":\"/elsewhere\"}]}}' ;;\n" +
		"esac\n"
	tidyCmdWrite(t, filepath.Join(w.bin, "herdr"), herdr, 0o700)
	tidyCmdWrite(t, filepath.Join(w.bin, "gh"), "#!/bin/sh\necho \"gh $*\" >> "+w.log+"\nexit 1\n", 0o700)
	t.Setenv("PATH", w.bin+":"+os.Getenv("PATH"))
	return w
}

func tidyCmdWrite(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// tidyCmdFrame is handoff's frame for w's project, with extra NAME=value pairs after it.
func tidyCmdFrame(w tidyCmdWorld, extra ...string) []string {
	env := append(handoff("", ""), "SWARMDEV_PROJECT="+w.proj, "SWARMDEV_BOARD="+filepath.Join(w.proj, "docs"),
		"SWARMDEV_STATE_DIR="+w.state, "SWARMDEV_CFG_base_branches=main", "SWARMDEV_SRC_base_branches=default")
	return append(env, extra...)
}

// tidyCmdCloses is a fake tidy.Closers: the open PRs it was asked for and the panes it logged.
type tidyCmdCloses struct {
	heads  []string
	closed []string
}

func (f *tidyCmdCloses) closers() tidy.Closers {
	return tidy.Closers{
		OpenHeads: func(dir string) ([]string, tidy.HeadsEnd) {
			f.heads = append(f.heads, dir)
			return nil, tidy.HeadsRead
		},
		PaneClosed: func(pane, name, recorded string) { f.closed = append(f.closed, pane+" "+name+" "+recorded) },
	}
}

// tidyCmdRun runs runTidy with args under environ, st as the store and f's closers.
func tidyCmdRun(environ []string, st *tidyCmdStore, f *tidyCmdCloses, args ...string) result {
	var stdout, stderr bytes.Buffer
	c := &call{stdin: strings.NewReader(""), stdout: &stdout, stderr: &stderr, frame: readFrame(environ), store: st}
	code := runTidy(c, args, f.closers())
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// tidyCmdCalls is what the stubs logged, "" for none.
func tidyCmdCalls(t *testing.T, w tidyCmdWorld) string {
	t.Helper()
	b, err := os.ReadFile(w.log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// tidy with no --yes lists the empty pane and the worktree and changes nothing; --yes closes the pane,
// logs it through PaneClosed, removes the worktree and prints the size DiskUsage gave as freed. If the
// list closed or removed anything, the pane-close or worktree checks go red; if the freed size came
// from anywhere but DiskUsage, the last line differs. gh is never run: the open PRs come from Closers.
func TestTidyCmdListsThenYes(t *testing.T) {
	w := tidyCmdSetup(t)
	env := tidyCmdFrame(w, "HERDR_ENV=1", "HERDR_PANE_ID=w:1")
	st := &tidyCmdStore{}
	f := &tidyCmdCloses{}
	wtdir := filepath.Dir(w.tree)
	got := tidyCmdRun(env, st, f)
	want := "  tb  empty: no agent started  [ta w:2]\n(swarm.sh tidy --yes closes them)\n" +
		"worktrees under " + wtdir + ":\n  remove  old  (story/old: nothing uncommitted, HEAD on origin)\n" +
		"(swarm.sh tidy --yes removes the 1 marked remove)\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Fatalf("tidy: code %d, stdout %q, stderr %q; want 0, %q, nothing", got.code, got.stdout, got.stderr, want)
	}
	if calls := tidyCmdCalls(t, w); strings.Contains(calls, "pane close") || strings.Contains(calls, "gh ") {
		t.Errorf("tidy with no --yes ran %q; want no pane close and no gh", calls)
	}
	if _, err := os.Stat(w.tree); err != nil || len(f.closed) != 0 || len(st.asked) != 0 {
		t.Errorf("tidy with no --yes: worktree %v, closed %v, sized %v; want it kept, none, none", err, f.closed, st.asked)
	}

	got = tidyCmdRun(env, st, f, "--yes")
	want = "  tb  empty: no agent started  [ta w:2]\nclosed 1\n" +
		"worktrees under " + wtdir + ":\n  remove  old  (story/old: nothing uncommitted, HEAD on origin)\n" +
		"removed 1 of 1 worktrees, freed 2 MB\n"
	if got.code != 0 || got.stdout != want || got.stderr != "" {
		t.Fatalf("tidy --yes: code %d, stdout %q, stderr %q; want 0, %q, nothing", got.code, got.stdout, got.stderr, want)
	}
	calls := tidyCmdCalls(t, w)
	if !strings.Contains(calls, "herdr pane close w:2\n") || strings.Contains(calls, "pane close w:1") || strings.Contains(calls, "gh ") {
		t.Errorf("tidy --yes ran %q; want herdr pane close w:2 alone closed, and no gh", calls)
	}
	if _, err := os.Stat(w.tree); !os.IsNotExist(err) {
		t.Errorf("tidy --yes left %s (%v); want it removed", w.tree, err)
	}
	if strings.Join(f.closed, ";") != "w:2 tb tb" || strings.Join(f.heads, ";") != w.proj+";"+w.proj {
		t.Errorf("closers: closed %v, heads read for %v; want [w:2 tb tb] and the project once a run", f.closed, f.heads)
	}
	if strings.Join(st.asked, ";") != w.tree {
		t.Errorf("DiskKB asked for %v; want %s alone", st.asked, w.tree)
	}
}

// tidy --yes in a pane with no HERDR_PANE_ID dies before it reads herdr, so the pane it runs in is
// never closed. If the id came from anywhere but HERDR_PANE_ID, or the check ran after a read, the
// exit, stderr or the stubs' log goes red.
func TestTidyCmdYesNeedsPaneID(t *testing.T) {
	w := tidyCmdSetup(t)
	got := tidyCmdRun(tidyCmdFrame(w, "HERDR_ENV=1", "TMUX_PANE=w:1"), &tidyCmdStore{}, &tidyCmdCloses{}, "--yes")
	want := "swarm: tidy --yes: HERDR_PANE_ID is not set, so this pane could not be kept open\n"
	if got.code != 1 || got.stdout != "" || got.stderr != want {
		t.Errorf("tidy --yes with no pane id: code %d, stdout %q, stderr %q; want 1, nothing, %q", got.code, got.stdout, got.stderr, want)
	}
	if calls := tidyCmdCalls(t, w); calls != "" {
		t.Errorf("tidy --yes with no pane id ran %q; want nothing", calls)
	}
	if _, err := os.Stat(w.tree); err != nil {
		t.Errorf("tidy --yes with no pane id: worktree %v; want it kept", err)
	}
}

// Outside herdr, tidy dies with require_herdr's line and runs nothing. If the check went, herdr's
// stub would run and the exit would be 0.
func TestTidyCmdNeedsHerdr(t *testing.T) {
	w := tidyCmdSetup(t)
	got := tidyCmdRun(tidyCmdFrame(w, "HERDR_PANE_ID=w:1"), &tidyCmdStore{}, &tidyCmdCloses{})
	if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+tellNoHerdr+"\n" || tidyCmdCalls(t, w) != "" {
		t.Errorf("tidy outside herdr: code %d, stdout %q, stderr %q, calls %q; want 1, nothing, require_herdr's line, none",
			got.code, got.stdout, got.stderr, tidyCmdCalls(t, w))
	}
}

// tidy --board takes nothing after it: anything there dies with bash's line, and no board is read.
func TestTidyCmdBoardTrailing(t *testing.T) {
	w := tidyCmdSetup(t)
	got := tidyCmdRun(tidyCmdFrame(w), &tidyCmdStore{}, &tidyCmdCloses{}, "--board", "--yes")
	if got.code != 1 || got.stdout != "" || got.stderr != "swarm: "+tidyCmdBoardDie+"\n" {
		t.Errorf("tidy --board --yes: code %d, stdout %q, stderr %q; want 1, nothing, %q", got.code, got.stdout, got.stderr, tidyCmdBoardDie)
	}
}

// tidy --board needs no herdr: with HERDR_ENV unset and no herdr on PATH it reports the board. If it
// ran require_herdr's check, it would die with that line in place of the report.
func TestTidyCmdBoardWithoutHerdr(t *testing.T) {
	w := tidyCmdSetup(t)
	if err := os.Remove(filepath.Join(w.bin, "herdr")); err != nil {
		t.Fatal(err)
	}
	tidyCmdWrite(t, filepath.Join(w.proj, "docs", "stories", "a.md"), "---\nstatus: ready\ndepends_on: [gone]\n---\n", 0o600)
	got := tidyCmdRun(tidyCmdFrame(w), &tidyCmdStore{}, &tidyCmdCloses{}, "--board")
	listed := "  story  a  its depends_on gone is neither on the board nor in its git history"
	if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, listed) {
		t.Errorf("tidy --board with no herdr: code %d, stdout %q, stderr %q; want 0, %q in it, nothing", got.code, got.stdout, got.stderr, listed)
	}
}

// Plain tidy ends with what runs under a superseded lead's process, after the worktrees' lines, and
// keeps Worktrees' exit; --yes prints no such section, and only a superseded row makes tidy read ps. If
// the section ran under --yes or before Worktrees, or a failed ps changed the exit, a case goes red.
// The cases share one project, so --yes, which removes its worktree, comes last.
func TestTidyListsSupersededLead(t *testing.T) {
	const start = "Sat Dec 26 10:00:00 2026"
	row := func(session, pid string) string {
		return "claim\t" + session + "\t" + pid + "\t" + start + "\t2026-12-26T12:00:00Z\n"
	}
	both := row("old", "100") + row("new", "900")
	ps := "echo '100 1 " + start + " claude --resume old'\necho '101 100 " + start + " swarm.sh wait --lead'\necho '900 1 " + start + " claude'\n"
	const section = "superseded leads' processes (listed only: tidy stops none):\n  session old, pid 100:\n    target  101  wait --lead\n"
	const failed = "superseded leads: ps could not be read, so none of their processes are listed\n"
	const listed = "(swarm.sh tidy --yes removes the 1 marked remove)\n"
	w := tidyCmdSetup(t)
	head := filepath.Join(w.proj, ".git", "HEAD")
	noList := "worktrees: git could not list the worktrees of " + w.proj + "\n"
	if err := os.MkdirAll(filepath.Join(w.proj, ".swarm", "lead"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, rows, ps, head string // head is .git/HEAD: broken, git cannot list the worktrees, and Worktrees exits 1
		args                 []string
		code, reads          int
		end                  string // what stdout ends with, from Worktrees' last line on
	}{
		{"plain", both, ps, "ref: refs/heads/main\n", nil, 0, 1, listed + section},
		{"plain, git failing", both, ps, "broken\n", nil, 1, 1, noList + section},
		{"plain, ps failing", both, ps + "exit 1\n", "ref: refs/heads/main\n", nil, 0, 1, listed + failed},
		{"plain, git and ps failing", both, "exit 1\n", "broken\n", nil, 1, 1, noList + failed},
		{"plain, nobody superseded", row("new", "900"), ps, "ref: refs/heads/main\n", nil, 0, 0, listed},
		{"--yes", both, ps, "ref: refs/heads/main\n", []string{"--yes"}, 0, 0, "removed 1 of 1 worktrees, freed 2 MB\n"},
	} {
		tidyCmdWrite(t, filepath.Join(w.proj, ".swarm", "lead", "leads.tsv"), c.rows, 0o600)
		tidyCmdWrite(t, filepath.Join(w.bin, "ps"), "#!/bin/sh\necho \"ps $*\" >> "+w.log+"\n"+c.ps, 0o700)
		tidyCmdWrite(t, head, c.head, 0o600)
		tidyCmdWrite(t, w.log, "", 0o600)
		got := tidyCmdRun(tidyCmdFrame(w, "HERDR_ENV=1", "HERDR_PANE_ID=w:1"), &tidyCmdStore{}, &tidyCmdCloses{}, c.args...)
		if got.code != c.code || !strings.HasSuffix(got.stdout, c.end) {
			t.Errorf("%s: code %d, stdout %q; want %d, and %q last", c.name, got.code, got.stdout, c.code, c.end)
		}
		if n := strings.Count(tidyCmdCalls(t, w), "ps -A -ww"); n != c.reads {
			t.Errorf("%s: %d ps reads, want %d", c.name, n, c.reads)
		}
	}
}
