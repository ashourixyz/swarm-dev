package reviewagent

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RecheckBound is RECHECK_CI_SECONDS: how long --recheck's reads of the PR's base and file count, and
// of the new head's CI, may each take, unless Deps.RecheckSeconds sets it.
const RecheckBound = 60 * time.Second

// recheckCut is within's exit for a command its bound cut, which CI's gives when ctx ended.
const recheckCut = 142

// recheckUsage is --recheck's form, as its argument refusals name it.
const recheckUsage = "swarm.sh review-agent --recheck <slug> <PR URL> <old head> <file:line>..."

// The forms of --recheck's arguments: a PR URL, whose owner/repo it takes, a point, and the PR's
// base and changed file count as gh gives them.
var (
	recheckPR      = regexp.MustCompile(`^https://[^/[:space:]]+/([^/[:space:]]+/[^/[:space:]]+)/pull/[0-9]+$`)
	recheckPoint   = regexp.MustCompile(`^[^[:space:]]+:[0-9]+$`)
	recheckBase    = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	recheckChanged = regexp.MustCompile(`^[0-9]+$`)
)

// OwnPane is review_own_pane <slug>: nil when this pane is review-<slug>'s, checked as Next checks
// it: no story named review-<slug> on the board, herdr answers and lists a review-<slug>, and
// d.PaneID is its pane. Else a Refusal as review-agent --recheck.
func OwnPane(d Deps, slug string) error {
	w := WordsFor(slug, ModeRecheck)
	if d.Store.IsFile(d.Board + "/stories/review-" + slug + ".md") {
		return refuse(w.Cmd + ": the board has a story named review-" + slug + ", whose builder's agent name would be the same; " + w.Undone)
	}
	pane := d.ReviewPane(slug)
	if pane == "" {
		// The pane is empty too when herdr's list fails: that is no answer, not no review agent.
		if !d.HerdrLists() {
			return refuse(w.Cmd + ": herdr could not list its agents, so whether review-" + slug + " runs is unknown; " + w.Undone + ": " + w.Again + " once herdr answers")
		}
		return refuse(w.Cmd + ": herdr lists no review-" + slug + " this project started, so " + w.Undone + ": start one with swarm.sh review-agent " + slug + " <PR URL>")
	}
	if d.PaneID != pane {
		return refuse(w.Cmd + ": only review-" + slug + ", in its pane " + pane + ", runs its wording recheck, not pane " + nextPaneName(d.PaneID) + "; " + w.Undone)
	}
	return nil
}

// Recheck is review_recheck <slug> <PR URL> <old head> <file:line>..., review-agent --recheck: the
// wording recheck, run by review-<slug> from its own pane (OwnPane) once its builder pushed a wording
// fix. old is the head review-<slug> last reviewed, as <slug>.head records it, with that round's
// findings to fix in <slug>.round.md (d.Pass on it), and each point one its findings name (d.Named).
// With the worktree at the PR's new head (AtHead), it passes when old..head rewrites each named line
// and nothing else (d.Hunks) and the new head is green (d.CI with the PR's base and changed file
// count, each read within the bound). A pass writes the new head's findings file, carrying the round
// file's ## Handled by the review agent (d.Handled), any file there before kept as <slug>.md.prev,
// and .head, and gives its line. A Refusal writes nothing under .swarm/reviews: one on the old head,
// its findings, the diff or a red head names --next, a full round; one on CI still running or unread
// says to run --recheck again.
func Recheck(d Deps, slug, pr, old string, points []string) (string, error) {
	repo, err := recheckArgs(d, slug, pr, old, points)
	if err != nil {
		return "", err
	}
	if err := OwnPane(d, slug); err != nil {
		return "", err
	}
	h, err := AtHead(d, slug, pr, ModeRecheck)
	if err != nil {
		return "", err
	}
	head, w := h.Head, WordsFor(slug, ModeRecheck)
	full := "a full round is due: swarm.sh review-agent --next " + slug + " " + pr
	out := d.Project + nextReviews + slug + ".md"
	stem := strings.TrimSuffix(out, ".md")
	round := stem + ".round.md"
	if data, _ := d.Store.ReadFile(stem + ".head"); atheadTrim(string(data)) != old {
		return "", refuse("review-agent --recheck: " + old + " is not the head review-" + slug + " last reviewed (" + stem + ".head); nothing was written: " + full)
	}
	// .head is written as a round starts: the round on the old head must have written its findings to
	// fix, or there is no review to recheck.
	if !d.Pass(slug, old, round) {
		return "", refuse("review-agent --recheck: " + round + " holds no finished review of " + old + " (its head: line and a ## Findings section); nothing was written: " + full)
	}
	if why, ok := d.Named(round, h.Worktree, points); !ok {
		return "", refuse("review-agent --recheck: " + atheadTrim(why) + "; nothing was written: " + full)
	}
	if why, ok := d.Hunks(h.Worktree, old, head, points); !ok {
		return "", refuse("review-agent --recheck: " + old[:7] + ".." + head[:7] + " " + atheadTrim(why) + "; nothing was written: " + full)
	}
	if err := recheckGreen(d, w, repo, pr, head, full); err != nil {
		return "", err
	}
	if err := recheckWrite(d, out, old, head, round); err != nil {
		return "", err
	}
	return "wording recheck passed: " + out + " holds the findings for " + head + "\n", nil
}

// recheckArgs checks --recheck's arguments and the story, and gives the PR's owner/repo.
func recheckArgs(d Deps, slug, pr, old string, points []string) (string, error) {
	if !nextSlug.MatchString(slug) {
		return "", refuse("review-agent --recheck: bad slug '" + slug + "' (" + recheckUsage + ")")
	}
	m := recheckPR.FindStringSubmatch(pr)
	if m == nil {
		return "", refuse("review-agent --recheck: '" + pr + "' is not a PR URL (" + recheckUsage + ")")
	}
	if !atheadSHA.MatchString(old) {
		return "", refuse("review-agent --recheck: '" + old + "' is not a full commit SHA (" + recheckUsage + ")")
	}
	if len(points) == 0 {
		return "", refuse("review-agent --recheck: no file:line point named (" + recheckUsage + ")")
	}
	for _, p := range points {
		if !recheckPoint.MatchString(p) {
			return "", refuse("review-agent --recheck: '" + p + "' is not a file:line point (" + recheckUsage + ")")
		}
	}
	if story := d.Board + "/stories/" + slug + ".md"; !d.Store.IsFile(story) {
		return "", refuse("no story " + story)
	}
	return m[1], nil
}

// recheckGreen is nil when head is green, by d.CI with the PR's base and changed file count, as
// wait-pr passes them: a workflow the PR's pull_request should start, with no run on the head yet, is
// not finished, so one green check alone does not pass the head. Each read is within the bound.
func recheckGreen(d Deps, w Words, repo, pr, head, full string) error {
	bound, secs := recheckSecs(d.RecheckSeconds)
	base, changed := recheckPRInfo(d, pr, bound)
	if !recheckBase.MatchString(base) || !recheckChanged.MatchString(changed) {
		return refuse("review-agent --recheck: could not read " + pr + "'s base branch and changed file count (gh pr view --json baseRefName,changedFiles) within " + secs + "s, so the workflows its pull_request runs are unknown; nothing was written: " + w.Again)
	}
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	why, rc := d.CI(ctx, repo, head, base, pr[strings.LastIndex(pr, "/")+1:], changed)
	if ctx.Err() != nil {
		rc = recheckCut
	}
	// ci_gate's "not waited on:" line joins the first.
	why = strings.ReplaceAll(atheadTrim(why), "\n", "; ")
	short := head[:7]
	switch rc {
	case 0:
		return nil
	case 1:
		return refuse("review-agent --recheck: the head " + short + " is not green: " + why + "; nothing was written: " + full)
	case 2:
		return refuse("review-agent --recheck: CI on " + short + " has not finished: " + why + "; nothing was written: wait for it (swarm.sh wait-pr " + pr + "), then " + w.Again)
	}
	if why == "" {
		why = "no answer within " + secs + "s"
	}
	return refuse("review-agent --recheck: could not read CI on " + short + ": " + why + "; nothing was written: " + w.Again)
}

// recheckSecs is the bound SWARM_RECHECK_CI_SECONDS (v) sets, RecheckBound when it is empty, and the
// seconds as the refusals name them. within takes a bound under a second, or no number, as a second.
func recheckSecs(v string) (time.Duration, string) {
	if v == "" {
		return RecheckBound, strconv.Itoa(int(RecheckBound / time.Second))
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 1 {
		f = 1
	}
	return time.Duration(f * float64(time.Second)), v
}

// recheckPRInfo is the PR's base branch and changed file count, as `read -r base changed` splits gh's
// one line, or "" for each when gh failed or ran past bound.
func recheckPRInfo(d Deps, pr string, bound time.Duration) (base, changed string) {
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	r := d.Host.Run(ctx, "pr", "view", pr, "--json", "baseRefName,changedFiles", "--jq", `.baseRefName + " " + (.changedFiles | tostring)`)
	if r.NoStart != nil || r.CutShort || r.Exit != 0 {
		return "", ""
	}
	line, _, _ := strings.Cut(string(r.Stdout), "\n")
	line = strings.TrimLeft(line, " \t")
	i := strings.IndexAny(line, " \t")
	if i < 0 {
		return line, ""
	}
	return line[:i], strings.Trim(line[i:], " \t")
}

// recheckWrite writes the pass: out, any file there before kept as out.prev, carrying the round's
// declined and out-of-scope points, which the agent logged and rebutted before its nudge, and .head.
func recheckWrite(d Deps, out, old, head, round string) error {
	handled := atheadTrim(d.Handled(round))
	if handled != "" {
		handled = "Carried from the round on " + old[:7] + ", each logged and rebutted then:\n" + handled
	} else {
		handled = "None."
	}
	if d.Store.IsFile(out) {
		if err := d.Store.Rename(out, out+".prev"); err != nil {
			return err
		}
	}
	text := strings.Join([]string{"head: " + head, "", "## Findings", "",
		"None: the wording recheck passed. " + old[:7] + ".." + head[:7] + " changes only the lines the last findings named, and the head is green.",
		"", "## Handled by the review agent", "", handled}, "\n") + "\n"
	if err := d.Store.WriteFile(out, []byte(text)); err != nil {
		return err
	}
	return d.Store.WriteFile(strings.TrimSuffix(out, ".md")+".head", []byte(head+"\n"))
}
