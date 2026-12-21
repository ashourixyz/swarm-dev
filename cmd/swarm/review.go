package main

// review.go is the review entry, `swarm.sh review <slug> [--head <sha>] <pr-url>...`: internal/review's
// Mark (bash's mark_review) with every rule it reaches in this process: Heads for --head's check of
// each PR's head (the moved head's merges through the _base-merges-only entry, its CI through
// ci_gate's head mode), the review-bot thread gate, the held record under .swarm/review-held/, the
// item's state, the note to its conductor (conductornote's ReviewNote) and the hand-over of its pane
// (reconcile's HandedReview). close's keep of a PR puts the story in review through reviewMarkState.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/conductornote"
	"github.com/redscaresu/swarm-dev/internal/events"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/noagent"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
	"github.com/redscaresu/swarm-dev/internal/review"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// The board folder of stories, the item file's ending and the front-matter keys the entry reads.
const (
	reviewStoriesDir = "/stories/"
	reviewItemExt    = ".md"
	reviewKeyPRs     = "prs"
	reviewKeyEpic    = "epic"
)

// reviewHeldDir is the folder of held records, under the project: one file per story slug.
const reviewHeldDir = ".swarm/review-held"

// reviewMergesArgs are what follow <owner/repo> <n> <reviewed> <head> <base> on base_merges_only's
// _base-merges-only line: DROPPED_GIT_MIN, then the fetch's and the GitHub lookup's waits, each its
// variable's value (only tests set them) or bash's default.
func reviewMergesArgs() []string {
	return []string{droppedCmdGitMin, droppedCmdEnv(droppedCmdFetchEnv, droppedCmdFetchDefault),
		droppedCmdEnv(droppedCmdMovedEnv, droppedCmdMovedDefault)}
}

// reviewCutExit is what a CI read the review's bound cut gives Heads, as within's kill gave bash: an
// exit that is neither red nor not finished, so the head reads as unread.
const reviewCutExit = 142

// errReviewSaid is a die already said on stderr inside what bash ran in $( ), so main logs no line of it
// but its exit, as bash's item_file in f="$(...)" left no die file.
var errReviewSaid = errors.New("said")

// reviewStop is a TERM, HUP or INT that came while the item's state was written: the write ran to its
// end, then the review stops as bash's did once _state-set returned.
type reviewStop struct{ code int }

func (s *reviewStop) Error() string { return "stopped by a signal (exit " + strconv.Itoa(s.code) + ")" }

func init() {
	register("review", entry{needsFrame: true, run: reviewCmd})
}

// reviewCmd is the review entry: review.Mark over reviewMarkDeps. Its die goes through the frame's die
// file, so main logs the review line as it did for bash, with round= and verdict= from the fields file.
// A die bash made inside $( ) (no slug, or a slug with no item) is said with no die line, so main logs
// failed (exit 1) for it, as before. A signal during the state's write exits 128 plus its number once
// the write is done.
func reviewCmd(c *call) int {
	if len(c.args) == 0 {
		_, _ = fmt.Fprintln(c.stderr, "swarm: 1: slug") // bash's ${1:?slug}
		return 1
	}
	err := review.Mark(reviewMarkDeps(c), c.args)
	var stop *reviewStop
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errReviewSaid):
		return 1
	case errors.As(err, &stop):
		return stop.code
	}
	c.stateCause(stateSetName, err)
	return c.die(1, err.Error())
}

// reviewMarkDeps fills Mark's deps for the run c. The note's and the hand-over's wiring is made only when
// Mark calls them, so a review that sends no note and hands nothing over reads no frame field of theirs.
func reviewMarkDeps(c *call) review.MarkDeps {
	g, money := readerGraphBoards(c, git.Repo{})
	log := events.New(c.store, c.frame.project, c.frame.home, c.stderr)
	return review.MarkDeps{
		Board: c.frame.board, Merge: c.frame.setting(mergeKey), Out: c.stdout, Err: c.stderr,
		ItemFile: func(slug string) (string, error) {
			file, msg := readerItemFilePath(c, slug)
			if msg != "" {
				_, _ = fmt.Fprintln(c.stderr, "swarm: "+msg)
				return "", errReviewSaid
			}
			return file, nil
		},
		Heads: func(file, want string, urls []string) ([]string, []review.MarkAccepted, error) {
			return reviewHeads(c, file, want, urls)
		},
		Threads:     reviewThreadsReader(c, gh.Host{}).Open,
		OpenParents: func(file string) (string, error) { return reviewOpenParents(c, g, file) },
		Set:         func(file string, pairs []frontmatter.Pair) error { return reviewSet(c, file, pairs) },
		Round:       func(slug string) int { return review.Round(c.store, c.frame.eventsLog, slug) },
		DeclineOnly: func(slug, want string) (int, error) {
			return review.DeclineOnlyRound(c.store, c.frame.eventsLog, c.frame.project, slug, want)
		},
		Hold:   func(slug, head, parents, url string) error { return reviewHold(c, slug, head, parents, url) },
		Unhold: func(slug string) error { return reviewUnhold(c, slug) },
		MoneyWalk: func(slugs string) string {
			why, err := graph.MoneyWalk(money, slugs)
			reviewSay(c, readerGraphMoneyWalk, err)
			return why
		},
		Event: func(cmd, target, outcome string, fields ...string) {
			_ = log.Append(clock.Real(), cmd, target, outcome, fields...) // record_event never fails the review
		},
		Fields:     c.eventFields,
		CostsMoney: func(file string) bool { return graph.CostsMoney(g.Reader, file) },
		Epic: func(file string) string {
			out, _, _ := g.Reader.FM(file, reviewKeyEpic)
			return strings.TrimSuffix(string(out), "\n")
		},
		Note: func(slug, epic, prs string) { reviewNote(c, slug, epic, prs) },
		Granted: func(slug string) bool {
			yes, _ := noagent.Granted(noagent.ExitDeps{ItemGrants: noAgentGrants(c)}, slug)
			return yes
		},
		HandOver: func(slug string) { reviewHandOver(c, slug, reconcileArmsCloseIdleStart) },
	}
}

// reviewMarkState is review_state <file> <kept> <urls>, Mark's state alone, which close's keep runs with
// its own set: the parents the story is held under, "" for none.
func reviewMarkState(c *call, set func(string, []frontmatter.Pair) error, file, kept string, urls []string) (string, error) {
	g, _ := readerGraphBoards(c, git.Repo{})
	d := review.MarkDeps{Board: c.frame.board, Set: set,
		OpenParents: func(file string) (string, error) { return reviewOpenParents(c, g, file) }}
	return review.MarkState(d, file, kept, urls)
}

// reviewOpenParents is open_parents <story>: its read errors are said, and its answer stands, as the
// reader form exited 0 after them.
func reviewOpenParents(c *call, g graph.Graph, file string) (string, error) {
	parents, err := g.OpenParents(file)
	reviewSay(c, readerGraphOpenParents, err)
	return parents, nil
}

// reviewSay puts each line of a read's error on stderr as `swarm: _reader <form>: <line>`, as the reader
// forms bash ran said them.
func reviewSay(c *call, form string, err error) {
	if err == nil {
		return
	}
	for _, l := range strings.Split(err.Error(), "\n") {
		_, _ = fmt.Fprintln(c.stderr, "swarm: _reader "+form+": "+l)
	}
}

// reviewSet is state_set <file> <pairs>: _state-set's write under the item's lock, with TERM, HUP and INT
// held while it runs, so none leaves the state half written or its lock held. One that came then stops
// the review once the write is done (reviewStop).
func reviewSet(c *call, file string, pairs []frontmatter.Pair) error {
	wait, waitErr := stateLockWait()
	w := frontmatter.Writer{Reader: frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		Lock: c.stateLock(waitErr), Wait: wait}
	var err error
	sig := holdStops(func() { err = w.Set(file, pairs) })
	if err != nil {
		return err
	}
	for _, s := range stops {
		if s.sig == sig {
			return &reviewStop{code: signalsExitBase + int(s.sig)}
		}
	}
	return nil
}

// reviewHeads is review_heads <file> <want> <urls>: review.Heads over gh, each read in a process group of
// its own that its bound kills whole, as within's did.
func reviewHeads(c *call, file, want string, urls []string) ([]string, []review.MarkAccepted, error) {
	prs, _, _ := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}.FM(file, reviewKeyPRs)
	it := review.HeadsItem{Slug: strings.TrimSuffix(filepath.Base(file), reviewItemExt),
		Story: strings.HasPrefix(file, c.frame.board+reviewStoriesDir), PRs: strings.TrimSuffix(string(prs), "\n")}
	d := review.HeadsDeps{Host: gh.Host{Group: true}, Stderr: c.stderr, Words: storyprs.Words,
		MergesOnly: func(repo, n, reviewed, head, base string) (merge.MergesOnlyResult, error) {
			return reviewMergesOnly(c, repo, n, reviewed, head, base)
		},
		CIHead: func(ctx context.Context, repo, head, base, n string, changed int) (int, string) {
			return reviewCIHead(c, ctx, repo, head, base, n, changed)
		}}
	res, err := review.Heads(d, it, want, urls)
	if err != nil {
		return nil, nil, err
	}
	accepted := make([]review.MarkAccepted, len(res.Accepted))
	for i, a := range res.Accepted {
		accepted[i] = review.MarkAccepted{URL: a.URL, Head: a.Head, Base: a.Base, Merges: a.Merges}
	}
	return res.Named, accepted, nil
}

// reviewMergesOnly is base_merges_only <repo> <n> <reviewed> <head> <base>, the _base-merges-only entry in
// this process with its stdout and stderr as one, as bash read them through 2>&1: its line on a pass is
// the merges or carried, and on a fail its last line says why, a die's after its swarm: (an error, as
// Heads reads a die). Its die writes no die file, as it ran inside $( ).
func reviewMergesOnly(c *call, repo, n, reviewed, head, base string) (merge.MergesOnlyResult, error) {
	var out bytes.Buffer
	m := *c
	m.args = append([]string{repo, n, reviewed, head, base}, reviewMergesArgs()...)
	m.stdin, m.stdout, m.stderr, m.frame.dieFile, m.frame.fieldsFile = nil, &out, &out, "", ""
	code := mergesOnlyEntry(&m, prFetchRepo, prFetchHost)
	text := strings.TrimRight(out.String(), "\n")
	last := text[strings.LastIndex(text, "\n")+1:]
	switch {
	case code != 0 && strings.HasPrefix(last, "swarm: "):
		return merge.MergesOnlyResult{}, errors.New(strings.TrimPrefix(last, "swarm: "))
	case code != 0 && last == "":
		return merge.MergesOnlyResult{}, errors.New("") // nothing said: Heads says the read said nothing
	case code != 0:
		return merge.MergesOnlyResult{Why: last}, nil
	case last == mergesOnlyCarried:
		return merge.MergesOnlyResult{Carried: true}, nil
	}
	return merge.MergesOnlyResult{Merges: strings.Fields(last)}, nil
}

// reviewCIHead is `_ci-gate head <repo> <head> <base> <n> <changed>` in this process, under ctx, its stdout
// and stderr as one, each gh in a process group of its own that ctx's end kills whole, as within's KILL
// of its group did: its exit and what it printed, or reviewCutExit and nothing once ctx ended first,
// as within's kill left bash no line.
func reviewCIHead(c *call, ctx context.Context, repo, head, base, n string, changed int) (int, string) {
	var out bytes.Buffer
	d := ciGateDeps(c)
	d.Host, d.Stdout, d.Stderr, d.Context = gh.Host{Group: true}, &out, &out, ctx
	code := merge.CIGate(d, []string{"head", repo, head, base, n, strconv.Itoa(changed)})
	if ctx.Err() != nil {
		return reviewCutExit, ""
	}
	return code, out.String()
}

// reviewHold writes review.Held's record to .swarm/review-held/<slug> under the project, through a temp
// file in that folder renamed over it, making the folder when it is missing. Parts Held refuses write
// nothing. Its error is said by Mark, which goes on.
func reviewHold(c *call, slug, head, parents, url string) error {
	text, err := review.Held(slug, url, head, parents)
	if err != nil {
		return errors.New("review: " + err.Error())
	}
	dir := filepath.Join(c.frame.project, reviewHeldDir)
	if err := c.store.MkdirAll(dir); err != nil {
		return errors.New("review: cannot make " + dir + ": " + err.Error())
	}
	path := filepath.Join(dir, slug)
	if err := c.store.WriteAtomic(path, []byte(text)); err != nil {
		return errors.New("review: cannot write " + path + ": " + err.Error())
	}
	return nil
}

// reviewUnhold removes slug's held record, a record that is not there being no failure.
func reviewUnhold(c *call, slug string) error {
	path := filepath.Join(c.frame.project, reviewHeldDir, slug)
	if err := c.store.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return errors.New("review: cannot remove " + path + ": " + err.Error())
	}
	return nil
}

// reviewNote is review_note <slug> <epic> <prs>: ReviewNote over _story-note's deps, its conductor's name
// as the note's own (conductorNoteName), the agent that runs the review read from nextEnvAgent, and its
// warning on stdout. Wiring that cannot be made is said, and never fails the review.
func reviewNote(c *call, slug, epic, prs string) {
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: review: no note: "+err.Error())
		return
	}
	defer w.close(false)
	d, err := newStoryNote(c, w)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: review: no note: "+err.Error())
		return
	}
	d.Conductor = func(group string) string { return conductorNoteName(c, group) }
	d.Agent = os.Getenv(nextEnvAgent)
	d.Say = func(line string) { _, _ = fmt.Fprintln(c.stdout, line) }
	conductornote.ReviewNote(d, slug, epic, prs)
	w.flush()
}

// reviewHandOver is handed_review <slug>: reconcile's HandedReview over reviewHandOverDeps. Frame fields
// it cannot read are said, and never fail the review.
func reviewHandOver(c *call, slug string, start func(c *call, name, pane string, pid int) int) {
	d, err := reviewHandOverDeps(c, start)
	if err != nil {
		_, _ = fmt.Fprintln(c.stderr, "swarm: review: review-"+slug+" was left open: "+err.Error())
		return
	}
	d.HandedReview(slug)
}

// reviewHandOverDeps is HandedReview's deps: its herdr calls bounded by the note's wait
// (conductorNoteWaitEnv), as bound_herdr bounded bash's, the session archived by _archive in this
// process, and start, close_when_idle's starter, given this process's pid, so the waiter closes the pane
// once the review has exited.
func reviewHandOverDeps(c *call, start func(c *call, name, pane string, pid int) int) (reconcile.BuildDeps, error) {
	names, err := freeNameDeps(c)
	if err != nil {
		return reconcile.BuildDeps{}, err
	}
	return reconcile.BuildDeps{
		FM:      frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project},
		InHerdr: c.frame.env[agentHerdrEnv] == "1", PaneID: c.frame.env[closePanesPaneVar],
		Herdr:     func(bound time.Duration) ([]byte, error) { return herdr.Runner{Group: true}.Agents(bound) },
		HerdrWait: boundEnv(conductorNoteWaitEnv, conductorNoteWaitDefault),
		Names:     names,
		Archive: func(name string) {
			a := *c
			a.args, a.stdin, a.frame.dieFile, a.frame.fieldsFile = []string{name}, nil, "", ""
			runArchive(&a)
		},
		CloseWhenIdle: func(name, pane string) int { return start(c, name, pane, os.Getpid()) },
		Out:           c.stdout, Err: c.stderr,
	}, nil
}
