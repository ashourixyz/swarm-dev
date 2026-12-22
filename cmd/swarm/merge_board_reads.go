package main

import (
	"errors"
	"io"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/epicguard"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/hld"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/next"
)

// merge_board_reads.go is the board reads merge's Go takes from other packages, one copy each, built
// over those packages' Go: the epic guard's (merge-guard-go), the grant's (merge-protected-go), the
// story lookup's (merge-route-go) and the rounds' (merge-rounds-go). Each method's signature holds
// only strings, []string, bools and error, so internal/merge takes it as a func and imports none of
// the packages behind it. Nothing runs it yet: no entry and no marker. merge-switch assigns each
// method to merge's Go, or wraps it in one closure.

// The board folders bash's merge_pr lists for the story lookup, `board stories; board epics`, in that
// order.
const (
	mergeBoardReadsStories = "stories"
	mergeBoardReadsEpics   = "epics"
)

// mergeBoardReadsName names the reads in a line that says why one cannot run, and mergeBoardReadsWarn
// starts each line of a read error said on stderr, as bash's die and the readers say one.
const (
	mergeBoardReadsName = "merge"
	mergeBoardReadsWarn = "swarm: "
)

// mergeBoardReads is the board reads of one merge run, over the call c and the PR it merges. pr is
// the epic guard's reader of that PR (bash's merge_read), used through this one pointer for the whole
// run, so the PR's file list is read from gh at most once and held in memory, where bash kept it in
// merge_pr's flist file.
type mergeBoardReads struct {
	c    *call
	host iface.CodeHost
	repo iface.Repo
	pr   *epicguard.MergeReader
}

// newMergeBoardReads is the reads of one merge run of the PR pr names, as merge_pr's locals hold it:
// GHRepo (repo), PR (n), BaseBranch (base), HeadSHA (head), Board (only set, --board or --lead), and
// the waits Wait (BASE_MOVED_WAIT) and ReadWait (MERGE_READ_WAIT). host and repo run gh and git, git
// in the frame's project, which the guard's reader fetches the base into. pr's Kept is left as given:
// nil holds the file list for this run alone.
func newMergeBoardReads(c *call, host iface.CodeHost, repo iface.Repo, pr epicguard.MergeReader) *mergeBoardReads {
	pr.Host, pr.Repo, pr.ProjectDir = host, repo, c.frame.project
	return &mergeBoardReads{c: c, host: host, repo: repo, pr: &pr}
}

// Unticketed is `epic_unticketed merge ... <path> <changed>`, which epic_guard runs on one epic at a
// time: epicguard's Ticket.Unticketed over the run's reader, with hld's grants, the frame's board path
// in the repo and its lead_epics, as `_reader epic-unticketed` builds it. changed is every path the PR
// changes, path alone when empty. It gives the line the form prints, the epic's slug and, for an
// agreed: a deleted epic had, a tab and the clause naming it, or "" for an epic with a ticket. A read
// that fails gives the error whose text is the line the form prints, for the caller to refuse with.
func (r *mergeBoardReads) Unticketed(path string, changed []string) (string, error) {
	t := epicguard.Ticket{Reader: r.pr, Grants: readerEpicguardGrants, BoardRel: r.c.frame.boardRel, LeadEpics: readerEpicguardLead(r.c)}
	lines, err := t.Unticketed([]string{path}, changed)
	return strings.Join(lines, "\n"), err
}

// Stage is `stage_gate merge ... <paths> <changed>`, which epic_guard runs once over every changed
// epic: epicguard's StageGate.Check over the run's reader, git in the frame's project and the frame's
// board path in the repo, as `_reader stage-gate` builds it, whatever lead_epics says. It gives the
// line that refuses the first epic set active above the stage the base allows, or "". A read that
// fails gives the error whose text is the line the form prints.
func (r *mergeBoardReads) Stage(paths, changed []string) (string, error) {
	g := epicguard.StageGate{
		Reader: r.pr, Repo: r.repo, ProjectDir: r.c.frame.project, BoardRel: r.c.frame.boardRel,
		HLDTicket: func(path string) (bool, error) { return epicguard.HLDTicket(r.pr, readerEpicguardGrants, path) },
	}
	return g.Check(strings.Join(paths, "\n"), strings.Join(changed, "\n"))
}

// FM is `$(fm <file> <key>)`: internal/frontmatter's FM over the frame's board, its trailing LFs gone
// as $( ) drops them. story_elsewhere reads a story's repo: with it, and the story lookup an item's
// prs:, status: and epic:. A file that is gone has no value; one that is there but cannot be read gives
// the read's error, where fm printed nothing and sed's error went to stderr.
func (r *mergeBoardReads) FM(file, key string) (string, error) {
	out, _, err := readerHLDReader(r.c).FM(file, key)
	return strings.TrimRight(string(out), "\n"), err
}

// HLD is merge_grant's `_reader pr-hld <url> <head> <base>`: the one agreed HLD over the PR at url with
// its head pinned at head and its base at base (readerPRHLDFind), or "" for none, and then Find's
// reason why it is under none: the text `swarm.sh grants <url>` prints after `held: `, which the form
// drops. A PR whose head or base is not the pin's gives a *merge.PRHLDMoved, the PR's head and base
// now. Any other error is the line the form dies with, a frame with no board or home's included.
func (r *mergeBoardReads) HLD(url, head, base string) (string, string, error) {
	if msg := readerPRHLDFrame(r.c, mergeBoardReadsName); msg != "" {
		return "", "", errors.New(msg)
	}
	h, held, _, err := readerPRHLDFind(r.c, r.host, r.repo, url, head, base)
	return h, held.String(), err
}

// Grants is `hld_grants <hld file>`: hld's Grants over the file, in their order, none for no grants:
// line. A grants: it dies on gives its *hld.DieError, whose text is the file, line and reason, and no
// grants, as every caller of the bash dropped them. A file it cannot read is no grants, as hld_grants
// gave, with the read's error on stderr after "swarm: ", as `_reader hld-grants` says it.
func (r *mergeBoardReads) Grants(file string) ([]string, error) {
	g, err := hld.Grants(readerHLDReader(r.c), file)
	var die *hld.DieError
	switch {
	case errors.As(err, &die):
		return nil, err
	case err != nil:
		for _, l := range strings.Split(err.Error(), "\n") {
			_, _ = io.WriteString(r.c.stderr, mergeBoardReadsWarn+l+"\n") // a stderr that fails to take it cannot change the answer
		}
		return nil, nil
	}
	return g, nil
}

// Items is `board stories; board epics`, the story lookup's walk: each *.md file in the board's
// stories/, then each in its epics/, README.md left out, as graph.BoardFiles lists them. The error is
// a folder's that cannot be listed.
func (r *mergeBoardReads) Items() ([]string, error) {
	var out []string
	for _, dir := range []string{mergeBoardReadsStories, mergeBoardReadsEpics} {
		files, err := graph.BoardFiles(r.c.store, r.c.frame.board, dir)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

// Ready is `board_ready --review`, what is ready before a --board PR merges: next's ReadyDeps.BoardReady
// with ReadyReview over the board as it is, through next's wiring, as `_next-form board-ready --review`
// reads it. Its lines are "<slug> <epic>", - for no epic. A read it took as no value goes on stderr
// after "swarm: " and the lines stand, as the form says it. The error is a wiring that cannot start.
func (r *mergeBoardReads) Ready() ([]string, error) {
	w, err := newNextWire(r.c, nextMode{})
	if err != nil {
		return nil, err
	}
	defer w.close(false)
	lines, err := w.ready().BoardReady(next.ReadyReview)
	w.warn(err)
	w.flush()
	return lines, nil
}

// BoardRel is board_rel: the board's path from the project root with a trailing /, "" for a board at
// the root, the full path for one outside the repo.
func (r *mergeBoardReads) BoardRel() string { return r.c.frame.boardRel }

// BaseMerged is `base_merged <slug> <sha>`: whether the frame's events.tsv records sha as a head an
// earlier merge run made by merging the base into slug's PR (any story's, for an empty slug).
func (r *mergeBoardReads) BaseMerged(slug, sha string) bool {
	return eventreads.BaseMerged(r.c.store, r.c.frame.eventsLog, slug, sha)
}

// BaseMergedFrom is `base_merged_from <slug> <sha>`: the head events.tsv records sha as made from by
// merging the base into slug's PR, or "" for none.
func (r *mergeBoardReads) BaseMergedFrom(slug, sha string) string {
	return eventreads.BaseMergedFrom(r.c.store, r.c.frame.eventsLog, slug, sha)
}
