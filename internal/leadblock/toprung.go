package leadblock

// This file is top_rung_hold and top_rung_story (bin/lib/lifecycle.sh:869-912 at d9b1d02c2): a findings
// tell's hold of a build on or above the ladder's top rung, under the story's step lock. cmd/swarm's
// top_rung_hold.go runs it as _top-rung-hold, and tell's findings rounds call it in-process.

import (
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/dirlock"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/ladder"
	"github.com/redscaresu/swarm-dev/internal/stepup"
)

// The hold's lines, each %[1]s the slug: its three dies, the refusal it says once nothing was held, and
// the die of the findings' keep, %[2]s the kept file.
const (
	topRungBusy    = "tell: %[1]s was not told: a step-up, restart or hold of it is running; wait on it, then tell it"
	topRungAlready = "tell: %[1]s was not told: it is held for the lead already (escalated_from:); the lead decides it"
	topRungPartway = "tell: %[1]s was not told: its top-rung hold failed partway (see above), after its lead block was written, so it is kind: lead without all of its hold (held_for: top-rung, a held line); list it for the lead"
	topRungNotHeld = "tell: %[1]s was not held for the lead (see above), so its findings go as usual"
	topRungKeep    = "%[1]s: could not keep its findings in %[2]s, so the story is left as it was"
)

// The block's text: %[1]s the slug, %[2]s the builder's model, %[3]s the round, %[4]s the kept file,
// %[5]s the open PR's close (topRungPRClose, or "" with none), %[6]s the story's repo dir, %[7]s its
// worktree and %[8]s the findings.
const topRungText = "**Held (top-rung).** Its builder on %[2]s, on or above the ladder's top rung, drew review findings round %[3]s there, so they were not sent and no step-up is left. The builder and its PR are kept, and no attempt was counted. No agent builds this story until the lead decides, then tells the user what it chose and why:\n\n" +
	"- Narrow the scope to something that fails closed, split the story, or accept the PR with the findings filed as follow-up stories. Then lift the hold: run `swarm.sh reset %[1]s <reason>`, which puts its kind back and leaves `attempts:` as it is (lifting a hold is not the story's one reset), and send the kept builder the findings it still needs: `swarm.sh tell %[1]s findings %[4]s` (reset leaves that file).\n" +
	"- Or drop it. A drop leaves what this hold kept, so close that first: the builder with `swarm.sh close %[1]s` (a held story counts nothing; with goal on, give a cause such as `stalled`), %[5]sand its worktree and branch with `git -C %[6]s worktree remove %[7]s && git -C %[6]s branch -D story/%[1]s`. Then run `swarm.sh drop %[1]s <reason>`, which takes this story off the board, and commit the change in a board PR.\n\n" +
	"The findings that were not sent (kept in %[4]s):\n\n%[8]s"

// The rest of what the hold writes and says.
const (
	// topRungPRClose is the block's close of the open PR, %s its URL.
	topRungPRClose = "its open PR with `gh pr close %s --delete-branch`, "
	// topRungKept is where the findings are kept, under the project.
	topRungKept     = "/.swarm/briefs/%s.held-findings.md"
	topRungHeldFor  = "held_for"
	topRungHeldWhy  = "top-rung"
	topRungHeldLine = "ok (top-rung: findings round %s on %s)"
	topRungHeld     = "held"
	topRungFinished = "review-finished"
	topRungOK       = "ok"
	topRungRound    = "round="
	topRungVerdict  = "verdict=held"
	// topRungSay starts each line the hold says on stderr, as bash's die did, and topRungCause the
	// line before it with a failed write's own error, as the _state-set and _lead-block entries said it.
	topRungSay   = "swarm: "
	topRungCause = "swarm: _state-set: "
)

// topRungSlug is the slug the hold takes a lock for, as stepup.Story takes it: any other is refused by
// Story with no lock taken, so no lock folder lands outside .swarm/locks.
var topRungSlug = regexp.MustCompile(`^[a-z0-9-]+$`)

// TopRungDeps is what Hold reads and writes. W writes the block and held_for: (set_fm's Sets), Pid holds
// the step lock, Story is step_up_story, Model the builder's model now (builder_model), Same whether two
// paths are one file (test -ef), Log record_event (a failed append is ignored, as there), and Round
// review_round, read once the held line is written. Guard runs the block's write and the held_for: Set,
// each with TERM, HUP and INT held as the _lead-block and _state-set entries ran them in their own
// processes (nil runs them bare). Stderr takes each line the hold says.
type TopRungDeps struct {
	W      frontmatter.Writer
	Pid    int
	Story  func(slug string) (stepup.StoryBuild, error)
	Model  func(slug string) string
	Same   func(a, b string) bool
	Log    func(command, target, outcome string, fields ...string)
	Round  func(slug string) int
	Guard  func(write func())
	Stderr io.Writer
}

// Hold is top_rung_hold <slug> <findings> <round>: a findings tell's hold of slug's story for the lead.
// It takes the story's step lock (ladder.LockDir, dirlock.TakePid) once, and dies when it is held. A
// story held already (escalated_from:, whatever its status) dies, the lock freed. Then, under the lock,
// Story must pass, and topRungStory holds it; the lock is freed either way. true is held. A failure
// says why on Stderr: after the block was written it dies (the story is the lead's already, so its
// findings are never sent); before, it says the findings go as usual and gives false. The error is the
// die, without "swarm: ". It catches no signal, as bash's top_rung_hold set no trap.
func Hold(d TopRungDeps, slug, findings, round string) (bool, error) {
	if !topRungSlug.MatchString(slug) {
		return d.topRungEnd(slug, d.topRungStory(slug, findings, round))
	}
	lock := ladder.LockDir(d.W.ProjectDir, slug)
	if err := dirlock.TakePid(d.W.Store, lock, d.Pid); err != nil {
		return false, fmt.Errorf(topRungBusy, slug)
	}
	if d.topRungFM(slug, keyEscalatedFrom) != "" {
		_ = dirlock.ReleasePid(d.W.Store, lock)
		return false, fmt.Errorf(topRungAlready, slug)
	}
	err := d.topRungStory(slug, findings, round)
	_ = dirlock.ReleasePid(d.W.Store, lock)
	return d.topRungEnd(slug, err)
}

// topRungEnd is how Hold ends on topRungStory's err: held with none; else err said on Stderr, then the
// partway die when the block or escalated_from: is there, or the not-held line and false.
func (d TopRungDeps) topRungEnd(slug string, err error) (bool, error) {
	if err == nil {
		return true, nil
	}
	if cause := errors.Unwrap(err); cause != nil {
		_, _ = fmt.Fprintln(d.Stderr, topRungCause+cause.Error())
	}
	_, _ = fmt.Fprintln(d.Stderr, topRungSay+err.Error())
	if _, serr := d.W.Store.Stat(d.W.EscalatedFile(slug)); serr == nil || d.topRungFM(slug, keyEscalatedFrom) != "" {
		return false, fmt.Errorf(topRungPartway, slug)
	}
	_, _ = fmt.Fprintln(d.Stderr, topRungSay+fmt.Sprintf(topRungNotHeld, slug))
	return false, nil
}

// topRungStory is top_rung_story after step_up_story: Story's build, then the findings kept in
// topRungKept unless they are that file, the block (Block, the builder's model and the open PR's close
// in it), held_for: top-rung, the held line, and review-finished with round= (Round, read after the held
// line) and verdict=held. The first step that fails gives its error, and none after it runs.
func (d TopRungDeps) topRungStory(slug, findings, round string) error {
	b, err := d.Story(slug)
	if err != nil {
		return err
	}
	m := d.Model(slug)
	kept := d.W.ProjectDir + fmt.Sprintf(topRungKept, slug)
	text, err := d.topRungKeep(findings, kept)
	if err != nil {
		_, _ = fmt.Fprintln(d.Stderr, err)
		return fmt.Errorf(topRungKeep, slug, kept)
	}
	closePR := ""
	if b.PR != "" {
		closePR = fmt.Sprintf(topRungPRClose, b.PR)
	}
	in := Input{Slug: slug, PRs: b.PRs,
		Text: fmt.Sprintf(topRungText, slug, m, round, kept, closePR, b.Src, boardstate.WorktreeFor(b.Src, slug), text)}
	d.topRungGuard(func() { _, err = Block(d.W, in) })
	if err != nil {
		return err
	}
	d.topRungGuard(func() {
		err = d.W.Set(d.W.Board+storiesDir+slug+itemSuffix, []frontmatter.Pair{{Key: topRungHeldFor, Value: topRungHeldWhy}})
	})
	if err != nil {
		return err
	}
	d.Log(topRungHeld, slug, fmt.Sprintf(topRungHeldLine, round, m))
	d.Log(topRungFinished, slug, topRungOK, topRungRound+strconv.Itoa(d.Round(slug)), topRungVerdict)
	return nil
}

// topRungKeep reads findings, as the block's $(cat) did (its NULs dropped, its trailing newlines cut),
// and, unless findings is kept itself, copies them to kept as mkdir -p and cp did: a new kept gets
// findings' mode less the umask, one there keeps its own. It gives the os error of the step that failed.
func (d TopRungDeps) topRungKeep(findings, kept string) (string, error) {
	data, err := d.W.Store.ReadFile(findings)
	if err != nil {
		return "", err
	}
	if !d.Same(findings, kept) {
		info, err := d.W.Store.Stat(findings)
		if err != nil {
			return "", err
		}
		if err := d.W.Store.MkdirAll(path.Dir(kept)); err != nil {
			return "", err
		}
		if err := d.W.Store.WriteFilePerm(kept, data, info.Mode().Perm()); err != nil {
			return "", err
		}
	}
	return strings.TrimRight(strings.ReplaceAll(string(data), "\x00", ""), "\n"), nil
}

// topRungGuard runs write through Guard, or bare without one.
func (d TopRungDeps) topRungGuard(write func()) {
	if d.Guard == nil {
		write()
		return
	}
	d.Guard(write)
}

// topRungFM is get_fm <story> <key>: its value, its newline cut, or "" with the read's error said on
// Stderr, as a die inside bash's $( ) said it there and left the value empty.
func (d TopRungDeps) topRungFM(slug, key string) string {
	out, _, err := d.W.GetFM(d.W.Board+storiesDir+slug+itemSuffix, key)
	if err != nil {
		_, _ = fmt.Fprintln(d.Stderr, topRungSay+err.Error())
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}
