package main

import (
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/eventreads"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// The files review_pass and review_on_head read under the project, and the name a review agent runs as.
const (
	reviewPassReviews = "/.swarm/reviews/"
	reviewPassItemExt = ".md"
	reviewPassHeadExt = ".head"
	reviewPassState   = "/.swarm/state"
	reviewPassAgent   = "review-"
)

// The entries' exits, as bash's review_pass and review_on_head returned them.
const (
	reviewPassYes = 0
	reviewPassNo  = 1
)

func init() {
	// close's Go runs _review-pass through the bridge, and the lead's PR, stuck: and no-agent: lines run it in
	// process (leadReadsReviewPass). bash's review_on_head (bin/lib/build.sh) runs _review-on-head for queued_line.
	register("_review-pass", entry{needsFrame: true, run: reviewPassCmd})
	register("_review-on-head", entry{needsFrame: true, run: reviewPassOnHeadCmd})
}

// reviewPassCmd is `_review-pass <slug> <sha> [file]`: review.Pass over <file> (review-agent --recheck's round
// file), else, as for an empty <file>, the story's findings file, with the frame's events.tsv as its
// base reads. It prints nothing and exits 0 for a pass, 1 for none, and exitUsage with one line for
// other arguments.
func reviewPassCmd(c *call) int {
	if len(c.args) < 2 || len(c.args) > 3 {
		return c.die(exitUsage, "_review-pass takes <slug> <sha> [file], and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug, sha := c.args[0], c.args[1]
	f := reviewPassFile(c, slug, reviewPassItemExt)
	if len(c.args) == 3 && c.args[2] != "" {
		f = c.args[2]
	}
	return reviewPassExit(review.Pass(reviewPassRead(c, f), sha, reviewPassBases(c, slug)))
}

// reviewPassOnHeadCmd is `_review-on-head <slug> <sha>`: review.OnHead over the story's findings and
// .head files, the frame's events.tsv as its base reads and reviewPassOpen as its pane. It prints
// nothing and exits 0 when sha has a review, 1 when it has none, and exitUsage with one line for other
// arguments.
func reviewPassOnHeadCmd(c *call) int {
	if len(c.args) != 2 {
		return c.die(exitUsage, "_review-on-head takes <slug> <sha>, and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	slug, sha := c.args[0], c.args[1]
	r := review.OnHeadReads{
		Findings: reviewPassRead(c, reviewPassFile(c, slug, reviewPassItemExt)),
		Head:     reviewPassRead(c, reviewPassFile(c, slug, reviewPassHeadExt)),
		Bases:    reviewPassBases(c, slug),
		Open:     func() bool { return reviewPassOpen(c, slug) },
	}
	return reviewPassExit(review.OnHead(r, sha))
}

// reviewPassFile is slug's review file with extension ext, under the frame's project.
func reviewPassFile(c *call, slug, ext string) string {
	return c.frame.project + reviewPassReviews + slug + ext
}

// reviewPassRead is f's text, "" when it cannot be read, as bash's grep and cat 2>/dev/null read none.
func reviewPassRead(c *call, f string) string {
	data, err := c.store.ReadFile(f)
	if err != nil {
		return ""
	}
	return string(data)
}

// reviewPassBases is review.Bases over the frame's events.tsv for slug: eventreads' BaseMergedFrom and
// BaseAcceptedFrom, each reading the file when Pass asks, as bash's base_merged_from and
// base_accepted_from did.
func reviewPassBases(c *call, slug string) review.Bases {
	return review.Bases{
		Merged:   func(sha string) string { return eventreads.BaseMergedFrom(c.store, c.frame.eventsLog, slug, sha) },
		Accepted: func(sha string) string { return eventreads.BaseAcceptedFrom(c.store, c.frame.eventsLog, slug, sha) },
	}
}

// reviewPassOpen is review_on_head's pane check, which watch's queued line runs too: review-<slug>, cut
// as agent_name cuts it, has a pane in this project (agentnames.Field's pane_id over one read of
// herdr's list, read whatever herdr exits, as agent_field read it). It is false for a list that
// cannot be read, and, after a die line, for a frame AGENT_NAME_MAX that is no number.
func reviewPassOpen(c *call, slug string) bool {
	name, ok := redScanAgentName(c, reviewPassAgent+slug)
	if !ok {
		return false
	}
	list, _ := herdr.Runner{Ctx: c.ctx, Group: true}.Agents(redScanBound)
	pane, err := agentnames.Field(list, agentnames.OwnPanes(c.store, c.frame.project+reviewPassState),
		agentnames.Query{Name: name, Field: agentnames.FieldPane})
	return err == nil && pane != ""
}

// reviewPassExit is ok as the entries exit.
func reviewPassExit(ok bool) int {
	if ok {
		return reviewPassYes
	}
	return reviewPassNo
}
