package review

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// What `swarm.sh review` checks its arguments against, as bash's mark_review matched them: --head's
// sha is a full 40-character one, and each PR URL a GitHub PR's.
var (
	markSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
	markURL = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+/pull/[0-9]+$`)
)

const (
	markHeadFlag = "--head"
	// markStories is the board folder whose items are stories: only a story waits for its parents,
	// has review rounds, and is noted to its conductor and handed over.
	markStories = "/stories/"
	markShort   = 7 // how many characters of a sha a line shows
	// The merge setting under which the user merges, and the head Heads carried in place of merging.
	markMergeHuman = "human"
	markCarried    = "carried"
	// The review's states and verdicts.
	markReview      = "review"
	markBlocked     = "blocked"
	markPass        = "pass"
	markHeld        = "held"
	markDeclineOnly = "decline-only"
	markCostsMoney  = " (costs money)"
	// The events.tsv commands Mark writes.
	markEvBaseAccepted = "base-accepted"
	markEvFinished     = "review-finished"
	markOK             = "ok"
	// markHeadField starts review-finished's field for the head that was reviewed.
	markHeadField = "head="
)

// MarkAccepted is one head Heads took past the reviewed one: the PR's URL, its head, its base, and the
// short shas of the clean merges of the base the head adds, or "carried" for merges that leave the PR's
// own diff as it was.
type MarkAccepted struct {
	URL, Head, Base, Merges string
}

// MarkDeps is what Mark reaches outside its own rules. The review entry (cmd/swarm/review.go) fills each.
type MarkDeps struct {
	Board string // the board folder; an item under <Board>/stories/ is a story
	Merge string // the merge setting
	// Out and Err take Mark's lines on stdout and stderr.
	Out, Err io.Writer

	// ItemFile is item_file: the slug's story or epic file, or its die.
	ItemFile func(slug string) (string, error)
	// Heads is review_heads: the URLs to put on prs: and the heads taken past want, or its die.
	Heads func(file, want string, urls []string) (named []string, accepted []MarkAccepted, err error)
	// Threads reads a PR's open review-bot threads (ThreadsReader's Open).
	Threads func(url string) (Threads, error)
	// OpenParents is open_parents: the story's open parents, space-separated, or a failed read.
	OpenParents func(file string) (string, error)
	// Set is state_set, which fails with its own die.
	Set func(file string, pairs []frontmatter.Pair) error
	// Round is review_round (Round).
	Round func(slug string) int
	// DeclineOnly is decline_only_round (DeclineOnlyRound).
	DeclineOnly func(slug, want string) (int, error)
	// Hold writes the held record (Held) for slug's one PR; Unhold removes slug's record, a record
	// that is not there being no failure. Neither fails the review: Mark says the error and goes on.
	Hold   func(slug, head, parents, url string) error
	Unhold func(slug string) error
	// MoneyWalk is money_walk: why the parents' PRs wait for the user's merge, or "".
	MoneyWalk func(slugs string) string
	// Event appends an events.tsv line, and Fields adds key=value pairs to the review's own line.
	Event  func(cmd, target, outcome string, fields ...string)
	Fields func(fields ...string)
	// CostsMoney is costs_money, and Epic the story's epic: front-matter value.
	CostsMoney func(file string) bool
	Epic       func(file string) string
	// Note is review_note <slug> <epic> <prs>; Granted is no_agent_granted; HandOver is handed_review.
	Note     func(slug, epic, prs string)
	Granted  func(slug string) bool
	HandOver func(slug string)
}

// Mark is mark_review, `swarm.sh review <slug> [--head <sha>] <pr-url>...`: the item's PRs are green
// and reviewed and wait on a merge. Its error is the review's die, without die's "swarm: ".
//
// With --head, Heads must take every PR's head (want, or one that adds to it only clean merges of the
// base), and no PR may have a review bot's thread open or threads that cannot be read; else nothing
// changes. Then the item is in review with prs: <urls> (MarkState), or, for a story with open parents,
// blocked and held: a --head review of one PR writes its held record, and the die names the parents,
// with " (costs money)" when one costs money. A pass removes the held record, writes base-accepted
// for each head Heads took and prints its line, and ends a decline-only round (DeclineOnly) when there
// is one, a failed read of it being a pass. The review's line carries round= (a story's, or the
// decline-only round's) and verdict=; a --head pass writes review-finished with them and head=, the sha
// --head gave. A story is then noted to its conductor under merge = human or when it costs money, and
// handed over under merge = human with no merge grant.
func Mark(d MarkDeps, args []string) error {
	if len(args) == 0 {
		return errors.New("1: slug") // bash's ${1:?slug}
	}
	f, err := d.ItemFile(args[0])
	if err != nil {
		return err
	}
	want, urls, err := markArgs(args[1:])
	if err != nil {
		return err
	}
	slug := markSlug(f)
	var accepted []MarkAccepted
	if want != "" {
		if urls, accepted, err = d.Heads(f, want, urls); err != nil {
			return err
		}
		if err := markThreads(d, slug, urls); err != nil {
			return err
		}
	}
	held, err := MarkState(d, f, "", urls)
	if err != nil {
		return err
	}
	story := markIsStory(d, f)
	round := ""
	if story {
		round = strconv.Itoa(d.Round(slug))
	}
	if held != "" {
		return markHeldDie(d, slug, want, held, round, urls)
	}
	markSay(d, d.Unhold(slug))
	markAccepted(d, slug, want, accepted)
	verdict := markPass
	if want != "" {
		if n, err := d.DeclineOnly(slug, want); err == nil && n != 0 {
			round, verdict = strconv.Itoa(n), markDeclineOnly
			d.Event(markDeclineOnly, slug, "ok (round "+round+")", "round="+round, "verdict="+verdict)
		}
	}
	fields := markFields(round, verdict)
	d.Fields(fields...)
	if want != "" {
		d.Event(markEvFinished, slug, markOK, append(slices.Clip(fields), markHeadField+want)...)
	}
	prs := strings.Join(urls, " ")
	_, _ = fmt.Fprintln(d.Out, "review: "+slug+" "+prs)
	markAfter(d, f, slug, prs, story)
	return nil
}

// MarkState is review_state <file> <kept> <pr-url>...: the item in review with prs: <urls>, or, for a
// story whose depends_on parents are still open, blocked with held_by: <parents> and that prs: line;
// either way with kept: <kept>, which review passes empty and a close that keeps the PR fills. It gives
// the parents ("" when none hold it). A story whose depends_on cannot be read stops it, the item
// unchanged; so does a Set that fails.
func MarkState(d MarkDeps, file, kept string, urls []string) (string, error) {
	held := ""
	if markIsStory(d, file) {
		var err error
		if held, err = d.OpenParents(file); err != nil {
			return "", errors.New("review: the depends_on of " + markSlug(file) +
				" could not be read, so whether it waits for a parent is not known; it is unchanged")
		}
	}
	status := markReview
	if held != "" {
		status = markBlocked
	}
	return held, d.Set(file, []frontmatter.Pair{{Key: "status", Value: status}, {Key: "prs", Value: strings.Join(urls, " ")},
		{Key: "held_by", Value: held}, {Key: "kept", Value: kept}})
}

// markArgs reads what follows the slug: [--head <sha>] <pr-url>..., as bash's dies word a bad one.
func markArgs(args []string) (string, []string, error) {
	want := ""
	if len(args) > 0 && args[0] == markHeadFlag {
		if len(args) > 1 {
			want = args[1]
			args = args[2:]
		} else {
			args = nil
		}
		if !markSHA.MatchString(want) {
			return "", nil, errors.New("review: --head takes a full 40-character SHA, not '" + want + "'")
		}
	}
	if len(args) == 0 {
		return "", nil, errors.New("review: name the PR URLs")
	}
	for _, u := range args {
		if !markURL.MatchString(u) {
			return "", nil, errors.New("review: not a PR URL: " + u)
		}
	}
	return want, args, nil
}

// markThreads is review_threads_hold: each PR's open review-bot threads, read in turn, refuse the
// review, naming each thread as _review-threads' lines do; so does a read of them that fails.
func markThreads(d MarkDeps, slug string, urls []string) error {
	for _, u := range urls {
		got, err := d.Threads(u)
		if err != nil {
			return errors.New("review: " + slug + " is unchanged, as the review threads of " + u + " cannot be read (could not read the review threads of " +
				u + ": " + err.Error() + "), so whether a review bot's thread is open is unknown; run swarm.sh review again")
		}
		if len(got.Open) == 0 {
			continue
		}
		lines := make([]string, len(got.Open))
		for i, t := range got.Open {
			// ponytail: _review-threads' line (cmd/swarm/review_threads.go) again; review-switch can share it.
			lines[i] = "open review-bot thread: " + t.Name() + " (" + t.Opener + ", thread " + t.ID + ")"
		}
		return errors.New("review: " + slug + " is unchanged, as " + u + " has a review bot's thread open: " + strings.Join(lines, "; ") +
			"; send it to the builder as a round, as the review agent's last gate does, then review the new head")
	}
	return nil
}

// markHeldDie ends a review a parent's merge holds: a --head review of one PR writes its held record,
// a parent that costs money waits on the user's merge, and the review's line says verdict=held.
func markHeldDie(d MarkDeps, slug, want, held, round string, urls []string) error {
	if want != "" && len(urls) == 1 {
		markSay(d, d.Hold(slug, want, held, urls[0]))
	}
	if d.MoneyWalk(held) != "" {
		held += markCostsMoney
	}
	d.Fields(markFields(round, markHeld)...)
	return errors.New("held: " + slug + " waits for " + held + " to merge; once it has, act on the Stacked line swarm.sh status prints for it, then review it again")
}

// markAccepted writes base-accepted for each head Heads took past want, and prints its line.
func markAccepted(d MarkDeps, slug, want string, accepted []MarkAccepted) {
	for _, a := range accepted {
		d.Event(markEvBaseAccepted, slug, a.Head+" from "+want)
		if a.Merges == markCarried {
			_, _ = fmt.Fprintln(d.Out, "review carried: "+want[:markShort]+" -> "+a.Head[:markShort]+" (base merged only)")
			continue
		}
		_, _ = fmt.Fprintln(d.Out, "accepted: "+a.URL+"'s head "+a.Head[:markShort]+" adds only clean merges of "+a.Base+" ("+a.Merges+") to "+
			want[:markShort]+", the reviewed head; its pass counts for "+a.Head[:markShort])
	}
}

// markAfter notes a story to its conductor under merge = human or when it costs money, and hands it
// over under merge = human when no HLD grants its merge.
func markAfter(d MarkDeps, f, slug, prs string, story bool) {
	if !story {
		return
	}
	human := d.Merge == markMergeHuman
	if human || d.CostsMoney(f) {
		d.Note(slug, d.Epic(f), prs)
	}
	if human && !d.Granted(slug) {
		d.HandOver(slug)
	}
}

// markFields is the review line's fields: round= when there is one, then verdict=.
func markFields(round, verdict string) []string {
	if round == "" {
		return []string{"verdict=" + verdict}
	}
	return []string{"round=" + round, "verdict=" + verdict}
}

// markSay puts a held record's failed write or removal on stderr after "swarm: ", as a die line; the
// review goes on.
func markSay(d MarkDeps, err error) {
	if err != nil {
		_, _ = fmt.Fprintln(d.Err, "swarm: "+err.Error())
	}
}

// markIsStory reports whether file is one of the board's stories.
func markIsStory(d MarkDeps, file string) bool { return strings.HasPrefix(file, d.Board+markStories) }

// markSlug is the item's slug: its file's name without .md, as basename <file> .md gives it.
func markSlug(file string) string {
	return strings.TrimSuffix(file[strings.LastIndex(file, "/")+1:], ".md")
}
