package main

import (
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
)

// finishWant runs the binary as swarm.sh's dispatch does with args over board-pr's fixture (boardPRSetup:
// a board in the repo at its root, the story a on origin's main) and fails the test unless it gives code,
// stdout, stderr and die, each with the fixture's root written <root>. die is what its events.tsv line
// says ("gone" for ok, or failed with the exit); a run a signal ended is logged as interrupted.
func (f boardPRFx) finishWant(t *testing.T, code int, stdout, stderr, die string, args ...string) {
	t.Helper()
	log := filepath.Join(f.proj, ".swarm", "events.tsv")
	if err := os.RemoveAll(log); err != nil {
		t.Fatal(err)
	}
	gotCode, out, errs := runMain(t, f.env, "", args...)
	tag := func(s string) string { return strings.ReplaceAll(s, f.root, "<root>") }
	out, errs = tag(out), tag(errs)
	want := strings.TrimSuffix(die, "\n")
	switch {
	case code > 128:
		want = "interrupted"
	case die == "gone" && code == 0:
		want = "ok"
	case die == "gone":
		want = "failed (exit " + strconv.Itoa(code) + ")"
	}
	cols := strings.Split(strings.TrimSpace(tag(pullBoardRead(t, log))), "\t")
	got := tellVersion.ReplaceAllString(cols[len(cols)-1], "")
	if code == 0 {
		got, _, _ = strings.Cut(got, " (") // drop's ok names its reason too
	}
	if gotCode != code || out != stdout || errs != stderr || got != want {
		t.Errorf("%q: exit %d, stdout %q, stderr %q, logged %q; want %d, %q, %q, %q",
			args, gotCode, out, errs, got, code, stdout, stderr, want)
	}
}

// finish deletes the story in its board PR through board-pr's start and open, and prints the PR and the
// merge that lands it. If the entry wired no Start or Open, or dropped Open's URL, this goes red.
func TestFinishThroughBoardPR(t *testing.T) {
	f := boardPRSetup(t)
	f.finishWant(t, 0, "deleted: stories/a.md in the board PR "+boardPRTestURL+"\nland it: swarm.sh merge --board "+boardPRTestURL+"\n",
		"board-pr: finish-a is a finish PR: no codex-review\n", "gone", "finish", "a")
	if got := refsGit(t, f.proj, "ls-tree", "--name-only", "refs/remotes/origin/board/finish-a", "stories/"); got != "" {
		t.Errorf("board/finish-a on origin holds %q; want stories/a.md deleted", got)
	}
}

// finish takes a split epic whose child epics have all left off the board as it does any epic: its
// board PR deletes the epic's file. If finish refused a split epic, or left its file, this goes red.
func TestFinishSplitEpic(t *testing.T) {
	f := boardPRSetup(t)
	pullBoardWrite(t, filepath.Join(f.proj, "epics", "big.md"), "---\nstatus: split\ndepends_on: []\n---\n\n# big\n")
	refsGit(t, f.proj, "add", "-A")
	refsGit(t, f.proj, "commit", "-q", "-m", "split epic")
	refsGit(t, f.proj, "push", "-q", "origin", "main")
	f.finishWant(t, 0, "deleted: epics/big.md in the board PR "+boardPRTestURL+"\nland it: swarm.sh merge --board "+boardPRTestURL+"\n",
		"board-pr: finish-big is a finish PR: no codex-review\n", "gone", "finish", "big")
	if got := refsGit(t, f.proj, "diff", "--name-status", "origin/main", "refs/remotes/origin/board/finish-big"); got != "D\tepics/big.md" {
		t.Errorf("board/finish-big changes %q on origin; want epics/big.md deleted and nothing else", got)
	}
}

// A board-pr start that stops with no die line of its own, as its base read does when origin has none of
// base_branches, prints that read's line and then finish's die alone, as bash's board_pr left it. If
// finish printed a die line for the start's empty one, stderr would hold a bare "swarm: " line.
func TestFinishStartBare(t *testing.T) {
	f := boardPRSetup(t)
	f.env = append(f.env, envCfgPrefix+baseBranchesKey+"=nope")
	die := "finish: cannot start the board PR finish-a"
	f.finishWant(t, finishFailed, "", "swarm: <root>/proj: origin has none of base_branches (nope)\nswarm: "+die+"\n", die+"\n", "finish", "a")
}

// finish takes one slug; any other number is refused before any git runs. If it took a call of another
// shape, a row goes red.
func TestFinishUsage(t *testing.T) {
	f := boardPRSetup(t)
	for _, args := range [][]string{{"finish"}, {"finish", ""}, {"finish", "a", "b"}} {
		f.finishWant(t, finishFailed, "", "swarm: "+finishUsage+"\n", finishUsage+"\n", args...)
	}
	if _, err := os.Stat(filepath.Join(f.root, "proj-wt")); !os.IsNotExist(err) {
		t.Errorf("a refused call left %s/proj-wt (%v); want no board PR started", f.root, err)
	}
}

// A TERM while one of finish's git calls runs ends that call at once, with whatever it started, and
// finish exits 143 with its die line: the board PR's git rm, and the fetch of origin's base that an
// HLD's check runs after the board PR's start fetched it once. If the entry left either call on no
// stop, the call, in a group of its own the signal never reaches, would sleep on past the binary or
// hold it to its bound. The stub sends the TERM to the binary, its parent.
func TestFinishStops(t *testing.T) {
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, slug, hang, die string }{
		{"git rm", "a", `*" rm -q "*) n=1`, "finish: git rm stories/a.md failed in <root>/proj-wt/_board-finish-a"},
		{"the base read's fetch", "h", `*" fetch "*) n=$(($(cat "$(dirname "$0")/fetches" 2>/dev/null || echo 0) + 1)); echo "$n" > "$(dirname "$0")/fetches"; [ "$n" = 2 ] || n=`,
			// base.Pick names a fetch killed early as one cut at its bound.
			"<root>/proj: cannot fetch main (git ran past 300 s)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := boardPRSetup(t)
			f.env = append(f.env, frameEnvBoardPaths+"=stories/\nepics/\nhld/")
			pullBoardWrite(t, filepath.Join(f.proj, "hld", "h.md"), "---\nstatus: agreed\nplanned: [e]\n---\n# h\n")
			refsGit(t, f.proj, "add", "-A")
			refsGit(t, f.proj, "commit", "-q", "-m", "hld")
			refsGit(t, f.proj, "push", "-q", "origin", "main")
			bin := filepath.Join(f.root, "bin")
			writeExecutable(t, filepath.Join(bin, "git"), `#!/bin/sh
n=
case " $* " in `+tc.hang+` ;; esac
[ -z "$n" ] || { echo $$ > "$(dirname "$0")/hung"; kill -TERM $PPID; exec sleep 60; }
exec `+strconv.Quote(real)+` "$@"
`)
			start := time.Now()
			f.finishWant(t, 128+int(syscall.SIGTERM), "", "swarm: "+tc.die+"\n", tc.die+"\n", "finish", tc.slug)
			if took := time.Since(start); took > 30*time.Second {
				t.Errorf("finish ended %v after its start; want it stopped at the TERM", took)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(pullBoardRead(t, filepath.Join(bin, "hung"))))
			if err != nil {
				t.Fatalf("the hung git never ran: %v", err)
			}
			if err := syscall.Kill(pid, 0); err == nil {
				_ = syscall.Kill(pid, syscall.SIGKILL)
				t.Errorf("the hung git, pid %d, outlived finish", pid)
			}
		})
	}
}

// The stories of origin's base that count in the epic, past the board's own: each *.md of the folder
// whose epic: is e, but the README, a dot name, a folder, a story of another epic, an after: lead story
// that waits on e, and one the board's list names already. If any of those were counted, or a story
// that counts were missed, this goes red.
func TestFinishBaseStories(t *testing.T) {
	root := t.TempDir()
	board, dir := filepath.Join(root, "board"), filepath.Join(root, "wt", "board", "stories")
	for name, fm := range map[string]string{
		"README.md": "epic: e", ".hidden.md": "epic: e", "other.md": "epic: f", "after.md": "epic: e\nkind: lead\nafter: [e]",
		"listed.md": "epic: e", "counts.md": "epic: e", "also.md": "epic: e\nkind: lead\nafter: [f]",
	} {
		pullBoardWrite(t, filepath.Join(dir, name), "---\n"+fm+"\n---\n")
	}
	if err := os.Mkdir(filepath.Join(dir, "dir.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := &call{store: store.Files{}, frame: frame{board: board}}
	got := finishBaseStories(c, []string{board + "/stories/listed.md"}, "e", dir)
	want := []string{dir + "/also.md", dir + "/counts.md"}
	if !slices.Equal(got, want) {
		t.Errorf("finishBaseStories = %q; want %q", got, want)
	}
	if got := finishBaseStories(c, nil, "e", ""); got != nil {
		t.Errorf("finishBaseStories with no folder = %q; want none", got)
	}
}

// A superseded lead's finish refuses with the superseded: line and starts no board PR, whatever the frame
// lacks. An unfinished HLD's finish, which removes an earlier run's worktree and branch, leaves both. If
// only board-pr's own entry made the check, or finish made it once its work began, this goes red.
func TestFinishSuperseded(t *testing.T) {
	f, calls := boardPRSetup(t).boardPRSupersededBy(t, "sess-a", "999")
	for _, fx := range []boardPRFx{f, f.boardPRSupersededNoPaths()} {
		fx.finishWant(t, finishFailed, "", "swarm: "+nextLeadTestLine+"\n", nextLeadTestLine+"\n", "finish", "a")
	}
	f.boardPRSupersededNone(t, calls)

	pullBoardWrite(t, filepath.Join(f.proj, "hld", "h.md"), "---\nstatus: draft\n---\n# h\n")
	wt := filepath.Join(f.root, "proj-wt", "_board-finish-h")
	refsGit(t, f.proj, "worktree", "add", "-q", "-b", "board/finish-h", wt)
	f.finishWant(t, finishFailed, "", "swarm: "+nextLeadTestLine+"\n", nextLeadTestLine+"\n", "finish", "h")
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("a superseded lead's finish removed an earlier run's worktree: %v", err)
	}
	refsGit(t, f.proj, "rev-parse", "--verify", "board/finish-h")
}
