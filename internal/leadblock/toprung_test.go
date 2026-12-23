package leadblock

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

// toprungBlock is bash top_rung_story's block for s1, its builder on opus, findings round 2, with
// <kept> the kept file, <close> the open PR's close, and the findings "add the missing guard".
const toprungBlock = "**Held (top-rung).** Its builder on opus, on or above the ladder's top rung, drew review findings round 2 there, so they were not sent and no step-up is left. The builder and its PR are kept, and no attempt was counted. No agent builds this story until the lead decides, then tells the user what it chose and why:\n\n" +
	"- Narrow the scope to something that fails closed, split the story, or accept the PR with the findings filed as follow-up stories. Then lift the hold: run `swarm.sh reset s1 <reason>`, which puts its kind back and leaves `attempts:` as it is (lifting a hold is not the story's one reset), and send the kept builder the findings it still needs: `swarm.sh tell s1 findings <kept>` (reset leaves that file).\n" +
	"- Or drop it. A drop leaves what this hold kept, so close that first: the builder with `swarm.sh close s1` (a held story counts nothing; with goal on, give a cause such as `stalled`), <close>and its worktree and branch with `git -C /r/proj worktree remove /r/proj-wt/s1 && git -C /r/proj branch -D story/s1`. Then run `swarm.sh drop s1 <reason>`, which takes this story off the board, and commit the change in a board PR.\n\n" +
	"The findings that were not sent (kept in <kept>):\n\nadd the missing guard\n\n"

const (
	toprungPR       = "https://github.com/o/proj/pull/5"
	toprungPRs      = `[{"url":"https://github.com/o/proj/pull/5","state":"OPEN"}]`
	toprungClose    = "its open PR with `gh pr close https://github.com/o/proj/pull/5 --delete-branch`, "
	toprungKept     = ".swarm/briefs/s1.held-findings.md"
	toprungLock     = ".swarm/locks/step-up-s1"
	toprungHeldLine = "held|s1|ok (top-rung: findings round 2 on opus)"
	toprungFinished = "review-finished|s1|ok|round=4|verdict=held"
	toprungNotHeld  = "swarm: tell: s1 was not held for the lead (see above), so its findings go as usual\n"
)

// toprungFx is one Hold's world: a project with story s1 (kind: code), findings at f, and what the
// deps saw.
type toprungFx struct {
	dir, f string
	d      TopRungDeps
	logged []string
	stderr strings.Builder
	guards int
}

// toprungSetup is a project whose s1 Story passes with build (no PR when pr is ""), its builder on opus,
// whose review round is 4 once the held line is logged (and 0 before, so a round read too soon shows).
func toprungSetup(t *testing.T, pr string) *toprungFx {
	t.Helper()
	w, dir := blockProject(t, "kind: code", nil)
	fx := &toprungFx{dir: dir, f: filepath.Join(dir, "f.md")}
	if err := os.WriteFile(fx.f, []byte("add the missing guard\n\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	prs := "[]"
	if pr != "" {
		prs = toprungPRs
	}
	fx.d = TopRungDeps{
		W: w, Pid: os.Getpid(),
		Story: func(slug string) (stepup.StoryBuild, error) {
			return stepup.StoryBuild{Src: "/r/proj", PR: pr, PRs: prs}, nil
		},
		Model: func(string) string { return "opus" },
		Same:  store.Files{}.SameFile,
		Log: func(command, target, outcome string, fields ...string) {
			fx.logged = append(fx.logged, strings.Join(append([]string{command, target, outcome}, fields...), "|"))
		},
		Round: func(slug string) int {
			if slug == "s1" && len(fx.logged) == 1 && fx.logged[0] == toprungHeldLine {
				return 4
			}
			return 0
		},
		Guard:  func(write func()) { fx.guards++; write() },
		Stderr: &fx.stderr,
	}
	return fx
}

// toprungGone fails the test when s1's step lock is still there: Hold frees it however it ends.
func toprungGone(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, toprungLock)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the step lock is still there (%v); want it freed", err)
	}
}

// A hold with an open PR and one with none: the block word for word, the state, the kept findings
// with the findings' mode, the held and review-finished lines in that order with round= the review
// round read after the held line (not the tell's round), each write guarded, the lock freed. If the
// round= came from the tell's round, or Round were read before the held line, the finished line goes
// red; if a write ran outside Guard, the guard count does.
func TestHoldHolds(t *testing.T) {
	for _, tc := range []struct{ name, pr, close, list string }{
		{"an open PR", toprungPR, toprungClose, "The attempts' PRs:\n\n- " + toprungPR + "\n"},
		{"no PR", "", "", "No PR was found on story/s1.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := toprungSetup(t, tc.pr)
			held, err := Hold(fx.d, "s1", fx.f, "2")
			if !held || err != nil {
				t.Fatalf("Hold = %v, %v; want held; stderr %q", held, err, fx.stderr.String())
			}
			kept := filepath.Join(fx.dir, toprungKept)
			want := strings.ReplaceAll(strings.ReplaceAll(toprungBlock, "<kept>", kept), "<close>", tc.close) + tc.list
			if got := blockRead(t, fx.dir, blockFile); got != want {
				t.Errorf("block =\n%q\nwant\n%q", got, want)
			}
			if got, want := blockRead(t, fx.dir, stateFile), "kind: lead\nkind@base: code\nescalated_from: code\nescalated_from@base:\nheld_for: top-rung\nheld_for@base:\n"; got != want {
				t.Errorf("state file = %q, want %q", got, want)
			}
			if got := blockRead(t, fx.dir, toprungKept); got != "add the missing guard\n\n" {
				t.Errorf("kept = %q, want the findings as they were", got)
			}
			if info, err := os.Stat(kept); err != nil || info.Mode().Perm()&^0o640 != 0 {
				t.Errorf("kept's mode = %v (%v), want no bit past the findings' 0640", info, err)
			}
			if got, want := strings.Join(fx.logged, "\n"), toprungHeldLine+"\n"+toprungFinished; got != want {
				t.Errorf("logged %q, want %q", got, want)
			}
			if fx.guards != 2 || fx.stderr.Len() != 0 {
				t.Errorf("guards %d, stderr %q; want the block and the Set guarded, nothing said", fx.guards, fx.stderr.String())
			}
			toprungGone(t, fx.dir)
		})
	}
}

// toprungSameStore is store.Files counting each WriteFilePerm, the findings' copy.
type toprungSameStore struct {
	store.Files
	copies *int
}

func (s toprungSameStore) WriteFilePerm(path string, data []byte, perm fs.FileMode) error {
	*s.copies++
	return s.Files.WriteFilePerm(path, data, perm)
}

// Findings that are the kept file itself, by its path or through a symlink, are not copied onto
// themselves, and are held as they are. If Hold copied them anyway, as cp onto itself would fail, the
// copy count goes red.
func TestHoldKeptFindingsNotCopied(t *testing.T) {
	for _, link := range []bool{false, true} {
		t.Run("symlink="+strconv.FormatBool(link), func(t *testing.T) {
			fx := toprungSetup(t, toprungPR)
			copies := 0
			fx.d.W.Store = toprungSameStore{copies: &copies}
			kept := filepath.Join(fx.dir, toprungKept)
			if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(fx.f, kept); err != nil {
				t.Fatal(err)
			}
			findings := kept
			if link {
				findings = filepath.Join(fx.dir, "link.md")
				if err := os.Symlink(kept, findings); err != nil {
					t.Fatal(err)
				}
			}
			held, err := Hold(fx.d, "s1", findings, "2")
			if !held || err != nil || copies != 0 {
				t.Fatalf("Hold = %v, %v with %d copies; want held, nothing copied; stderr %q", held, err, copies, fx.stderr.String())
			}
			if got := blockRead(t, fx.dir, toprungKept); got != "add the missing guard\n\n" {
				t.Errorf("kept = %q, want it as it was", got)
			}
		})
	}
}

// The lock held by a live pid: the busy die, nothing written, and the lock left to its holder. A story
// held already (escalated_from:, even in review): the already die, nothing written, and the lock freed.
// If Hold kept the lock after that refusal, or wrote first, a case goes red.
func TestHoldRefusals(t *testing.T) {
	fx := toprungSetup(t, toprungPR)
	lock := filepath.Join(fx.dir, toprungLock)
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lock, "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	held, err := Hold(fx.d, "s1", fx.f, "2")
	if want := "tell: s1 was not told: a step-up, restart or hold of it is running; wait on it, then tell it"; held || err == nil || err.Error() != want {
		t.Errorf("Hold under a held lock = %v, %v; want %q", held, err, want)
	}
	if _, err := os.Stat(filepath.Join(lock, "pid")); err != nil {
		t.Errorf("the holder's lock is gone (%v); want it left", err)
	}
	if got := blockRead(t, fx.dir, stateFile); got != "(none)" || len(fx.logged) != 0 {
		t.Errorf("state %q, logged %q; want nothing written", got, fx.logged)
	}

	fx = toprungSetup(t, toprungPR)
	story := filepath.Join(fx.dir, "docs/stories/s1.md")
	if err := os.WriteFile(story, []byte("---\nstatus: review\nkind: lead\nescalated_from: code\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	held, err = Hold(fx.d, "s1", fx.f, "2")
	if want := "tell: s1 was not told: it is held for the lead already (escalated_from:); the lead decides it"; held || err == nil || err.Error() != want {
		t.Errorf("Hold of a held story = %v, %v; want %q", held, err, want)
	}
	if got := blockRead(t, fx.dir, blockFile); got != "(none)" || len(fx.logged) != 0 || fx.guards != 0 {
		t.Errorf("block %q, logged %q, guards %d; want nothing written", got, fx.logged, fx.guards)
	}
	toprungGone(t, fx.dir)
}

// Nothing held: Story's refusal, findings that cannot be kept, and a slug no story can have (refused
// with no lock made, so none lands outside .swarm/locks). Each says why, then the not-held line, gives
// false with no die, writes nothing, and frees the lock. If a refusal died, or the not-held line went
// unsaid, a case goes red.
func TestHoldNotHeld(t *testing.T) {
	for _, tc := range []struct {
		name, slug, findings string
		story                error
		said                 string
	}{
		{name: "Story refuses", slug: "s1", story: errors.New("step-up: a PR on story/s1 has merged or is set to auto-merge, so its build is done, not stuck; nothing was closed"),
			said: "swarm: step-up: a PR on story/s1 has merged or is set to auto-merge, so its build is done, not stuck; nothing was closed\n"},
		{name: "findings gone", slug: "s1", findings: "gone.md",
			said: "open <dir>/gone.md: no such file or directory\nswarm: s1: could not keep its findings in <dir>/" + toprungKept + ", so the story is left as it was\n"},
		{name: "a slug with a path in it", slug: "../s1", story: errors.New("step-up: no story <dir>/docs/stories/../s1.md"),
			said: "swarm: step-up: no story <dir>/docs/stories/../s1.md\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := toprungSetup(t, toprungPR)
			if tc.story != nil {
				fx.d.Story = func(string) (stepup.StoryBuild, error) {
					return stepup.StoryBuild{}, errors.New(strings.ReplaceAll(tc.story.Error(), "<dir>", fx.dir))
				}
			}
			f := fx.f
			if tc.findings != "" {
				f = filepath.Join(fx.dir, tc.findings)
			}
			held, err := Hold(fx.d, tc.slug, f, "2")
			if held || err != nil {
				t.Fatalf("Hold = %v, %v; want nothing held, no die", held, err)
			}
			want := strings.ReplaceAll(tc.said, "<dir>", fx.dir) + strings.ReplaceAll(toprungNotHeld, "s1", tc.slug)
			if got := fx.stderr.String(); got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
			if got := blockRead(t, fx.dir, blockFile); got != "(none)" || len(fx.logged) != 0 {
				t.Errorf("block %q, logged %q; want nothing written", got, fx.logged)
			}
			if _, err := os.Stat(filepath.Join(fx.dir, ".swarm/locks")); tc.slug != "s1" && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("a lock folder was made for %q (%v); want none", tc.slug, err)
			}
			toprungGone(t, fx.dir)
		})
	}
}

// The held_for: Set failing after the block was written: its error said, then the partway die, no held
// line, and the lock freed. If Hold took that failure for one before the block, saying the findings go
// as usual, this goes red.
func TestHoldPartway(t *testing.T) {
	fx := toprungSetup(t, toprungPR)
	sets := 0
	fx.d.W.Lock = func(string, time.Duration) (func() error, error) {
		if sets++; sets == 3 {
			return nil, errors.New("the third Set")
		}
		return func() error { return nil }, nil
	}
	held, err := Hold(fx.d, "s1", fx.f, "2")
	want := "tell: s1 was not told: its top-rung hold failed partway (see above), after its lead block was written, so it is kind: lead without all of its hold (held_for: top-rung, a held line); list it for the lead"
	if held || err == nil || err.Error() != want {
		t.Fatalf("Hold = %v, %v; want %q", held, err, want)
	}
	if got := fx.stderr.String(); !strings.Contains(got, "swarm: board state: cannot take ") || strings.Contains(got, "go as usual") {
		t.Errorf("stderr = %q, want the Set's error and no not-held line", got)
	}
	if len(fx.logged) != 0 {
		t.Errorf("logged %q, want no line", fx.logged)
	}
	toprungGone(t, fx.dir)
}
