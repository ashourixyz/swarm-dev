package main

// These tests hold the board's state files, .swarm/board-state/<stories|epics>/<slug>, at the commands that
// write and read them, and that finish and drop leave the main checkout alone. Each runs this test binary
// as the real command. The rules have their own tests in internal/frontmatter, internal/touchesrows,
// internal/story and internal/boarditem; a case here is one that goes red when a command stops asking a rule.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The project's config when the user merges, and its board-state folder, both under the root.
const (
	movedBoardStateHuman  = "merge = human\n"
	movedBoardStateFolder = "proj/.swarm/board-state/"
)

// movedBoardStateNew is movedMergeGatesNew's project under merge = human, inside herdr, with no story on its board.
func movedBoardStateNew(t *testing.T) *movedMergeGatesFix {
	t.Helper()
	f := movedMergeGatesNew(t)
	f.dropStory()
	f.write("proj/.claude/swarm/config", movedBoardStateHuman)
	f.extra = []string{agentHerdrEnv + "=1"}
	return f
}

// movedBoardStateSays runs a command, fails unless it exits code, and unless it says each of words, or for
// a word after "!", does not say it.
func movedBoardStateSays(f *movedMergeGatesFix, code int, args []string, words ...string) {
	f.t.Helper()
	got, out := f.run(args...)
	if got != code {
		f.t.Errorf("%q: exit %d, want %d:\n%s", args, got, code, out)
	}
	for _, w := range words {
		word, lacks := strings.CutPrefix(w, "!")
		if strings.Contains(out, word) == lacks {
			f.t.Errorf("%q says %q: %v, want %v:\n%s", args, word, lacks, !lacks, out)
		}
	}
}

// If status, next or story's touches check read a story's front matter with no state file over it, a story
// in review would read as ready: the user would not hear of its PR, and a story that touches the same file
// would start beside it. If any of them kept to the state file once a commit moved the value it was written
// over, or when that value was the file's but for a trailing space, the board's own edit would be lost. If
// story dropped the state file's own read error, or read kind: from the file, a story the lead was handed
// would start. If wait --lead read held_for: or escalated_from: from the file, the lead would not hear of a
// story that is held or was handed to it: red here.
func TestMovedBoardStateReaders(t *testing.T) {
	t.Parallel()
	f := movedBoardStateNew(t)
	const (
		merge   = "awaiting your merge: a " + movedMergeGatesURL
		refusal = "b: a (epic e1) is open and touches bin/x.sh; start b after it merges"
		past    = "origin's default branch" // the step after the touches check, as this origin has no commit
	)
	state := movedBoardStateFolder + "stories/a"
	strict := []string{"story", "--strict", "b"}
	f.story("a", "status: ready", "kind: code", "epic: e1", "touches: [bin/x.sh]")
	f.story("b", "status: ready", "kind: code", "epic: e2", "touches: [bin/x.sh]")
	for _, e := range []string{"e1", "e2"} {
		f.write("proj/docs/epics/"+e+".md", movedMergeGatesItem("status: active"))
	}
	movedBoardStateSays(f, 0, []string{"status"}, "a is ready in the active epic e1", "!"+merge)
	movedBoardStateSays(f, 1, strict, past, "!"+refusal)

	f.write(state, "status: review\nstatus@base: ready\nprs: "+movedMergeGatesURL+"\nprs@base:\n")
	movedBoardStateSays(f, 0, []string{"status"}, merge)
	movedBoardStateSays(f, 1, strict, refusal)
	f.story("b", "status: blocked", "kind: code", "epic: e2", "depends_on: [a]") // next lists what waits once nothing can start
	movedBoardStateSays(f, 0, []string{"next"}, merge)
	f.story("b", "status: ready", "kind: code", "epic: e2", "touches: [bin/x.sh]")

	// The state was written over "ready " and the file now says "ready".
	f.write(state, "status: review\nstatus@base: ready \nprs: "+movedMergeGatesURL+"\nprs@base:\n")
	movedBoardStateSays(f, 0, []string{"status"}, "a is ready in the active epic e1", "!"+merge)
	movedBoardStateSays(f, 1, strict, past, "!"+refusal)

	f.write(state, "status: review\nstatus@base: ready\nprs: "+movedMergeGatesURL+"\nprs@base:\n")
	f.story("a", "status: blocked", "kind: code", "epic: e1", "touches: [bin/x.sh]")
	movedBoardStateSays(f, 0, []string{"status", "--all"}, "blocked: a", "!"+merge)
	movedBoardStateSays(f, 1, strict, past, "!"+refusal)

	f.story("c", "status: ready", "kind: code")
	f.write(movedBoardStateFolder+"stories/c", "kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\n")
	movedBoardStateSays(f, 1, []string{"story", "c"}, "c is kind: lead")
	f.story("d", "status: ready", "kind: code")
	f.write(movedBoardStateFolder+"stories/d", "held_for: paused\nheld_for@base:\n")
	f.write("proj/.swarm/lead/seen", "") // a lead that has read its queue: it prints what is new
	movedBoardStateSays(f, 0, []string{"wait", "--lead", "0"}, "escalated: c\n", "held: d (paused)\n")
	if os.Geteuid() == 0 {
		return // root reads a file of any mode
	}
	unread := filepath.Join(f.root, movedBoardStateFolder, "stories/c")
	if err := os.Chmod(unread, 0); err != nil {
		t.Fatal(err)
	}
	movedBoardStateSays(f, 1, []string{"story", "c"}, "board state: cannot read "+unread, "c is not status: ready")
}

// If review wrote status: or prs: to the tracked story file, every review would leave the main checkout
// dirty and need a commit; if it wrote another state file, or passed a write that failed, the story would
// not be in review though review said so; if merge read prs: from the file alone, a PR that costs money
// would merge unheld: red here.
func TestMovedBoardStateReview(t *testing.T) {
	t.Parallel()
	const url = movedMergeGatesURL
	f := movedMergeGatesNew(t)
	f.dropStory()
	f.story("r", "status: ready", "kind: code", "costs: money")
	f.story("w", "status: ready", "kind: code")
	f.commitFiles("proj", ".gitignore", ".swarm/\n")
	before := f.read("proj/docs/stories/r.md")
	movedBoardStateSays(f, 0, []string{"review", "r", url})
	if got := f.read("proj/docs/stories/r.md"); got != before {
		t.Errorf("review changed the tracked story file:\n%s\nwant\n%s", got, before)
	}
	if got := f.git(f.proj, "status", "--porcelain"); got != "" {
		t.Errorf("after review git status is not clean:\n%s", got)
	}
	want := "status: review\nstatus@base: ready\nprs: " + url + "\nprs@base:\n"
	if got := f.read(movedBoardStateFolder + "stories/r"); got != want {
		t.Errorf("r's state file is %q, want %q", got, want)
	}
	if got := movedBoardStateFiles(t, f); !slices.Equal(got, []string{"stories/r"}) {
		t.Errorf("review left the state files %q, want r's alone", got)
	}
	_ = os.Remove(f.proj + "/.swarm/events.tsv") // the merge's own lines alone
	f.refused([]string{url}, "held: r costs money")

	if os.Geteuid() == 0 {
		return // root writes a folder of any mode
	}
	dir := filepath.Join(f.root, movedBoardStateFolder, "stories")
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	movedBoardStateSays(f, 1, []string{"review", "w", "https://github.com/o/r/pull/8"}, "board state: cannot write "+dir+"/w")
	if got := movedBoardStateFiles(t, f); !slices.Equal(got, []string{"stories/r"}) {
		t.Errorf("a review whose state write failed left the state files %q, want r's alone", got)
	}
}

// movedBoardStateFiles is every file under the project's board-state folder, by its path there.
func movedBoardStateFiles(t *testing.T, f *movedMergeGatesFix) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(f.root, movedBoardStateFolder, "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range files {
		files[i] = strings.TrimPrefix(p, filepath.Join(f.root, movedBoardStateFolder)+"/")
	}
	return files
}

// If an epic's state and a story's were kept by slug alone, reconcile sending the epic same back to active
// would take the story same out of review, and its PR would wait on nobody: red here.
func TestMovedBoardStateSharedSlug(t *testing.T) {
	t.Parallel()
	const storyPR, epicPR = "https://github.com/o/r/pull/31", "https://github.com/o/r/pull/30"
	f := movedBoardStateNew(t)
	f.write("proj/docs/epics/same.md", movedMergeGatesItem("status: review", "prs: "+epicPR))
	f.story("same", "status: ready", "kind: code")
	f.set("state.30", "CLOSED")
	movedBoardStateSays(f, 0, []string{"review", "same", storyPR})
	movedBoardStateSays(f, 0, []string{"reconcile"}, "back to active: same")
	for path, want := range map[string]string{"stories/same": "status: review\n", "epics/same": "status: active\n"} {
		if got := f.read(movedBoardStateFolder + path); !strings.HasPrefix(got, want) {
			t.Errorf("the state file %s is %q, want it to start %q", path, got, want)
		}
	}
	movedBoardStateSays(f, 0, []string{"status"}, "awaiting your merge: same "+storyPR, "!awaiting your merge: epic same")
}

// movedBoardStateFinish is dropSetup's project, its .swarm/ ignored, with hld/ among the board's paths.
func movedBoardStateFinish(t *testing.T) boardPRFx {
	t.Helper()
	f := dropSetup(t)
	pullBoardWrite(t, filepath.Join(f.proj, ".git", "info", "exclude"), ".swarm/\n")
	f.env = append(f.env, frameEnvBoardPaths+"=stories/\nepics/\nhld/")
	return f
}

// If finish or drop deleted the story in the main checkout beside its board PR, the lead's checkout would
// be dirty until that PR merged, and the pull of the merge would stop on it: red here.
func TestMovedBoardStateMainStaysClean(t *testing.T) {
	f := movedBoardStateFinish(t)
	for file, args := range map[string][]string{"stories/a.md": {"finish", "a"}, "stories/esc.md": {"drop", "esc", "no longer needed"}} {
		if code, out, errs := runMain(t, f.env, "", args...); code != 0 {
			t.Errorf("%q: exit %d, want 0:\n%s%s", args, code, out, errs)
		}
		if got := refsGit(t, f.proj, "status", "--porcelain"); got != "" {
			t.Errorf("after %q the main checkout's git status is not clean:\n%s", args, got)
		}
		if _, err := os.Stat(filepath.Join(f.proj, file)); err != nil {
			t.Errorf("after %q the story left the main checkout: %v", args, err)
		}
	}
}

// If finish read an empty planned: list as a plan, or passed an HLD that origin has with no planned:, a
// board PR would delete an HLD nobody planned; if it failed on a board whose last epic took epics/ with
// it, a built HLD would never leave the board: red here.
func TestMovedBoardStateFinishHLD(t *testing.T) {
	f := movedBoardStateFinish(t)
	hld := func(slug string, lines ...string) {
		pullBoardWrite(t, filepath.Join(f.proj, "hld", slug+".md"), movedMergeGatesItem(append([]string{"status: agreed"}, lines...)...))
	}
	hld("empty", "planned: []")
	hld("here")
	hld("built", "planned: 2026-10-24")
	refsGit(t, f.proj, "add", "-A")
	refsGit(t, f.proj, "commit", "-q", "-m", "hlds")
	refsGit(t, f.proj, "push", "-q", "origin", "main")
	hld("here", "planned: 2026-10-24") // in the main checkout alone
	if _, err := os.Stat(filepath.Join(f.proj, "epics")); !os.IsNotExist(err) {
		t.Fatalf("the board has an epics folder (%v), and built needs none", err)
	}
	for _, c := range []struct {
		slug, says string
		code       int
	}{
		{"empty", "finish: the HLD empty has no planned:", 1},
		{"here", "finish: on origin/main, the HLD here has no planned:", 1},
		{"built", "deleted: hld/built.md in the board PR " + boardPRTestURL, 0},
	} {
		code, out, errs := runMain(t, f.env, "", "finish", c.slug)
		if code != c.code || !strings.Contains(out+errs, c.says) {
			t.Errorf("finish %s: exit %d, want %d and %q:\n%s%s", c.slug, code, c.code, c.says, out, errs)
		}
		_, err := os.Stat(filepath.Join(f.root, "proj-wt", "_board-finish-"+c.slug))
		if left := err == nil; left != (c.code == 0) {
			t.Errorf("finish %s: its board PR's worktree is there: %v, want %v", c.slug, left, !left)
		}
	}
}

// If story started a story whose file in the main checkout has an edit origin lacks, its builder would work
// from origin's copy and miss the edit: red here, for a story with no repo: and one whose repo: is the
// project's own.
func TestMovedBoardStateStoryNeedsThePush(t *testing.T) {
	t.Parallel()
	f := movedBoardStateNew(t)
	f.story("one", "status: ready", "kind: code")
	f.story("own", "status: ready", "kind: code", "repo: proj")
	f.commitFiles("proj", ".gitignore", ".swarm/\n")
	f.git(f.proj, "push", "-q", "origin", "main")
	for _, slug := range []string{"one", "own"} {
		file := "proj/docs/stories/" + slug + ".md"
		f.write(file, f.read(file)+"- a review item\n")
		movedBoardStateSays(f, 1, []string{"story", slug},
			filepath.Join(f.root, file)+" in the main checkout has an edit origin/main lacks", "swarm.sh board-pr")
		if got := f.git(f.proj, "branch", "--list", "story/*"); got != "" {
			t.Errorf("the refused start of %s made a branch: %q", slug, got)
		}
		if _, err := os.Stat(f.proj + "-wt/" + slug); !os.IsNotExist(err) {
			t.Errorf("the refused start of %s left a worktree (%v)", slug, err)
		}
	}
}
