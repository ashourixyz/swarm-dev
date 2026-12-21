package reviewagent

import (
	"regexp"
	"strconv"
	"strings"
)

// The forms of --next's and --recheck's arguments: a slug, and a PR URL.
var (
	nextSlug = regexp.MustCompile(`^[a-z0-9-]+$`)
	nextPR   = regexp.MustCompile(`^https://[^[:space:]]+/pull/[0-9]+$`)
)

// nextReviews is the folder under the project of each story's findings, round and head files.
const nextReviews = "/.swarm/reviews/"

// Moved is review_moved <slug> <PR URL>: the head .swarm/reviews/<slug>.head records when gh reads
// the PR's head as another one, else "" (the same head, or no head on record). A Refusal, as
// review-agent --next, when gh cannot read the PR's head.
func Moved(d Deps, slug, pr string) (string, error) {
	data, err := d.Store.ReadFile(d.Project + nextReviews + slug + ".head")
	if err != nil {
		return "", nil
	}
	// read -r fails on a last line with no newline, which leaves no head on record.
	was, _, ok := strings.Cut(string(data), "\n")
	if !ok || was == "" {
		return "", nil
	}
	head := atheadPRHead(d.Host, pr)
	if !atheadSHA.MatchString(head) {
		return "", refuse("review-agent --next: could not read " + pr + "'s head (gh pr view --json headRefOid), so whether it moved since this round started is unknown; no round was started: run swarm.sh review-agent --next " + slug + " <PR URL> again")
	}
	if head == was {
		return "", nil
	}
	return was, nil
}

// Next is review_next <slug> <PR URL>, review-agent --next: the next review round of review-<slug>,
// run from its own pane. Once the worktree is at the PR's head (AtHead), the last findings file goes
// aside to <slug>.md.prev, the head goes in <slug>.head, and it gives the round's three lines: what to
// review, d.RoundLine and the dropped-lines check on the new head against the story's base. A
// Refusal, touching no file under .swarm/reviews, from any other pane, when the board has a story
// named review-<slug>, when herdr lists no review-<slug> (or cannot list its agents), when the round
// would be 1, when this build has no review-agent start, or while that round has started already.
// The last two give way when the PR's head moved from the one in <slug>.head with no findings round
// since (Moved): the same round is given again, naming both heads. A follow whose head is back at
// the recorded one by AtHead's read is refused.
func Next(d Deps, slug, pr string) (string, error) {
	if err := nextChecks(d, slug, pr); err != nil {
		return "", err
	}
	round, started := d.Rounds(slug)
	// A head pushed since this build's round started, with no findings sent since, is that round's to follow.
	from := ""
	if started > 0 && round == started {
		var err error
		if from, err = Moved(d, slug, pr); err != nil {
			return "", err
		}
	}
	if from == "" {
		if err := nextRound(slug, round, started); err != nil {
			return "", err
		}
	}
	h, err := AtHead(d, slug, pr, ModeNext)
	if err != nil {
		return "", err
	}
	r := strconv.Itoa(round)
	// Moved read the head once; a push back to the recorded head since leaves nothing to follow.
	if from != "" && h.Head == from {
		return "", refuse("review-agent --next: " + pr + "'s head is back at " + from + ", the head round " + r + " of " + slug +
			" started on, since --next first read it; no round was started: run swarm.sh review-agent --next " + slug + " <PR URL> again")
	}
	base, ok := d.Base(h.Src)
	if !ok {
		return "", refuse("review-agent --next: could not tell " + slug + "'s base branch, which its dropped-lines check needs; no round was started: run swarm.sh review-agent --next " + slug + " <PR URL> again")
	}
	out := d.Project + nextReviews + slug + ".md"
	if err := nextWrite(d, out, h.Head); err != nil {
		return "", err
	}
	// The brief pins the head of the round it started: this round's head replaces it there.
	lead := "Review round " + r + " of story " + slug + ":"
	if from != "" {
		lead = "Review round " + r + " of story " + slug + " again: " + pr + "'s head moved from " + from + " to " + h.Head +
			" with no findings sent since this round started, so the round stays " + r + ";"
	}
	head := h.Head
	return lead + " review " + pr + " at its new head " + head + ", as your brief says, but with " + head +
		" in place of every head the brief names: when the review is done, check that `git rev-parse HEAD` still prints " + head +
		"; write this round's findings to fix to " + strings.TrimSuffix(out, ".md") + ".round.md, and " + out +
		" only on a pass or a stop, each afresh with `head: " + head + "` as its first line. If the worktree moved, write neither: follow the new head as your brief says, with the green step on it, then review-agent --next again.\n" +
		d.RoundLine(round) + "\n" +
		"This round's dropped-lines check: run `" + atheadTrim(d.DroppedCmd(pr, head, base)) + "` in the background and act on its exit as your brief's dropped-lines check says.\n", nil
}

// nextChecks are --next's checks before the round: the slug's and URL's forms, the story, and the
// pane, review-<slug>'s own.
func nextChecks(d Deps, slug, pr string) error {
	if !nextSlug.MatchString(slug) {
		return refuse("review-agent --next: bad slug '" + slug + "' (swarm.sh review-agent --next <slug> <PR URL>)")
	}
	if !nextPR.MatchString(pr) {
		return refuse("review-agent --next: '" + pr + "' is not a PR URL (swarm.sh review-agent --next <slug> <PR URL>)")
	}
	story := d.Board + "/stories/" + slug + ".md"
	if !d.Store.IsFile(story) {
		return refuse("no story " + story)
	}
	if d.Store.IsFile(d.Board + "/stories/review-" + slug + ".md") {
		return refuse("review-agent --next: the board has a story named review-" + slug + ", whose builder's agent name would be the same; no round was started")
	}
	pane := d.ReviewPane(slug)
	if pane == "" {
		// The pane is empty too when herdr's list fails: that is no answer, not no review agent.
		if !d.HerdrLists() {
			return refuse("review-agent --next: herdr could not list its agents, so whether review-" + slug + " runs is unknown; no round was started: run swarm.sh review-agent --next " + slug + " <PR URL> again once herdr answers, and start no new review agent")
		}
		return refuse("review-agent --next: herdr lists no review-" + slug + " this project started, so no round was started: start one with swarm.sh review-agent " + slug + " <PR URL>")
	}
	if d.PaneID != pane {
		return refuse("review-agent --next: only review-" + slug + ", in its pane " + pane + ", runs its next round, not pane " + nextPaneName(d.PaneID) + "; no round was started")
	}
	return nil
}

// nextRound is the refusal of a round that is no next one: round 1, a build with no review-agent
// start, or a round that has started already.
func nextRound(slug string, round, started int) error {
	r := strconv.Itoa(round)
	switch {
	// Round 1 is always a plain review-agent start: with no findings sent since the build started (a new
	// build's story event resets the count), there is no next round.
	case round <= 1:
		return refuse("review-agent --next: no findings went to " + slug + "'s builder since its build started, so there is no next round (round 1 is a plain review-agent start); no round was started")
	// A review-<slug> left from an earlier build has no start in this one: its next round is not this build's.
	case started <= 0:
		return refuse("review-agent --next: no review-agent start of " + slug + " is on record since its build started, so review-" + slug + " is from an earlier build; no round was started: close it, then start one with swarm.sh review-agent " + slug + " <PR URL>")
	case started >= round:
		return refuse("review-agent --next: round " + r + " of " + slug + " has started already, and no findings went to its builder since; no round was started: send this round's findings with swarm.sh tell " + slug + " findings <file> first, then run it again")
	}
	return nil
}

// nextWrite puts the findings file out aside to out.prev, so the conductor's wait ends only on this
// round's, and records head in <slug>.head.
func nextWrite(d Deps, out, head string) error {
	if d.Store.IsFile(out) {
		if err := d.Store.Rename(out, out+".prev"); err != nil {
			return err
		}
	}
	return d.Store.WriteFile(strings.TrimSuffix(out, ".md")+".head", []byte(head+"\n"))
}

// nextPaneName is HERDR_PANE_ID as a refusal names it.
func nextPaneName(id string) string {
	if id == "" {
		return "(none: HERDR_PANE_ID is not set)"
	}
	return id
}
