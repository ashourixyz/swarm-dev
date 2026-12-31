package review

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A red run is a do-not-merge PR a builder opens to show a new test going red: the break pushed to a
// branch of its own, story/<slug>-red (or story/<slug>-red2, story/<slug>-red-<word>), or a PR the
// story's PR body links on a line that says "red run". A red run has done its job once it has gone red, so
// the review agent closes each one whose checks have finished with one failed at the start of each round
// (_red-runs --early, RedRunFailed), and each one still open once the story's review passes. A red run
// it cannot close after the pass is recorded in .swarm/red-runs/<slug>, in the unreviewed record's form (Unreviewed.Line), and
// the lead's drive adds the records to the copy it keeps of the conductor's report.

// OpenPR is one open PR as `gh pr list --json number,url,headRefName` gives it.
type OpenPR struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Head   string `json:"headRefName"`
}

// storyBranch is the prefix of a story's branch, story/<slug>.
const storyBranch = "story/"

// redSuffix ends a red run's branch name after the story's slug.
const redSuffix = "-red"

// redLineRE finds a body line that names a red run: "red run", "red-run" or "red runs", in any case.
// prLinkRE finds each PR URL on such a line, and gives its owner, repo and number.
var (
	redLineRE = regexp.MustCompile(`(?i)\bred[- ]runs?\b`)
	prLinkRE  = regexp.MustCompile(`https://github\.com/([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)/pull/([0-9]+)`)
)

// RedRunBranch reports whether branch is a red run's branch for story slug: story/<slug>-red exactly,
// or that followed by digits, or by a dash and more. A branch that only starts with it, such as
// story/<slug>-reddish, is not one.
func RedRunBranch(slug, branch string) bool {
	rest, ok := strings.CutPrefix(branch, storyBranch+slug+redSuffix)
	if !ok {
		return false
	}
	if rest == "" || (strings.HasPrefix(rest, "-") && len(rest) > 1) {
		return true
	}
	_, err := strconv.ParseUint(rest, 10, 64)
	return err == nil
}

// ParseOpenPRs reads gh pr list's JSON array of open PRs.
func ParseOpenPRs(data []byte) ([]OpenPR, error) {
	var prs []OpenPR
	if err := json.Unmarshal(data, &prs); err != nil {
		return nil, errors.New("gh pr list gave no JSON array of PRs: " + err.Error())
	}
	return prs, nil
}

// PRRepo gives the owner/name and number of a GitHub PR URL, and ok false for any other text.
func PRRepo(url string) (repo string, number int, ok bool) {
	m := prRE.FindStringSubmatch(url)
	if m == nil {
		return "", 0, false
	}
	n, err := strconv.Atoi(url[strings.LastIndex(url, "/")+1:])
	if err != nil {
		return "", 0, false
	}
	return m[1] + "/" + m[2], n, true
}

// RedRuns are the open PRs among open that are red runs of story slug, whose PR is passURL and whose
// body is body: each from a red run's branch (RedRunBranch), or one body links on a line that names a
// red run, in passURL's repo. It never gives passURL itself, nor a PR from another story's branch
// (otherStory): a slug such as <slug>-red-team can be a story of its own.
func RedRuns(slug, passURL, body string, open []OpenPR, isStory func(string) bool) []OpenPR {
	repo, passNum, ok := PRRepo(passURL)
	if !ok {
		return nil
	}
	linked := map[int]bool{}
	for _, line := range strings.Split(body, "\n") {
		if !redLineRE.MatchString(line) {
			continue
		}
		for _, m := range prLinkRE.FindAllStringSubmatch(line, -1) {
			if n, err := strconv.Atoi(m[3]); err == nil && strings.EqualFold(m[1]+"/"+m[2], repo) {
				linked[n] = true
			}
		}
	}
	var out []OpenPR
	for _, pr := range open {
		if pr.Number == passNum {
			continue
		}
		if otherStory(slug, pr.Head, isStory) {
			continue
		}
		if RedRunBranch(slug, pr.Head) || linked[pr.Number] {
			out = append(out, pr)
		}
	}
	return out
}

// otherStory reports whether branch is another story's than slug's: story/<s> or a red run's branch of
// s (RedRunBranch), where isStory(s) and s is not slug. Of two stories whose red runs could both claim
// the branch, such as s1 and s1-red-team for story/s1-red-team-red, the longer slug's owns it, so a
// branch slug's own red-run rule fits is another story's only for a longer s; one the body links that
// the rule does not fit is another story's for any s.
func otherStory(slug, branch string, isStory func(string) bool) bool {
	rest, ok := strings.CutPrefix(branch, storyBranch)
	if !ok {
		return false
	}
	if rest != slug && isStory(rest) {
		return true
	}
	own := RedRunBranch(slug, branch)
	for i := 1; i < len(rest); i++ {
		s := rest[:i]
		if s == slug || (own && len(s) < len(slug)) || !strings.HasPrefix(rest[i:], redSuffix) {
			continue
		}
		if RedRunBranch(s, branch) && isStory(s) {
			return true
		}
	}
	return false
}

// RedRunComment is the comment a red run of story slug is closed with, naming passURL, the story's PR
// whose review passed.
func RedRunComment(slug, passURL string) string {
	return "swarm-dev closed this red run: the review of " + slug + " passed on " + passURL +
		", so this PR, opened only to show a test going red, has done its job."
}

// RedRunSeenComment is the comment a red run of story slug is closed with before the review of url, the
// story's PR, has ended: it names the checks that failed, each as code so an @ in a name notifies nobody.
func RedRunSeenComment(slug, url string, failed []string) string {
	return "swarm-dev closed this red run of " + slug + ": its red was seen, so it need not run again. " +
		"Failed checks: `" + strings.Join(failed, "`, `") + "`. The story's PR is " + url + ", whose review is still going on."
}

// The buckets `gh pr checks --json bucket` sorts a finished check into. Its other one is pending, and
// any bucket not listed here counts as unfinished too.
const (
	bucketFail   = "fail"
	bucketPass   = "pass"
	bucketSkip   = "skipping"
	bucketCancel = "cancel"
)

// RedRunFailed reads data, what `gh pr checks <url> --json name,bucket` printed, and gives the names of
// the checks that failed, sorted and each once, when every check has finished and at least one failed.
// Otherwise it gives none, and why the red run stays open.
func RedRunFailed(data []byte) (failed []string, why string) {
	var checks []struct{ Name, Bucket string }
	if err := json.Unmarshal(data, &checks); err != nil {
		return nil, "its checks could not be read: gh pr checks gave no JSON array of checks: " + err.Error()
	}
	for _, c := range checks {
		switch c.Bucket {
		case bucketFail:
			failed = append(failed, c.Name)
		case bucketPass, bucketSkip, bucketCancel:
		default:
			return nil, "its checks have not finished"
		}
	}
	if len(failed) == 0 {
		return nil, "none of its checks failed"
	}
	slices.Sort(failed)
	return slices.Compact(failed), ""
}

// NoRedRun is a record's URL when the red runs of a story could not be looked for: the record names no
// PR, so nothing reads the story's own PR as one to close.
const NoRedRun = "-"

// RedRunsUnlisted is a record's why when the red runs of the story whose PR passURL passed could not be
// looked for.
func RedRunsUnlisted(passURL, why string) string {
	return "its review passed on " + passURL + ", but its red runs could not be looked for, so none was closed: " + why
}

// RedRunUnclosed is a record's why for a red run that could not be closed after the review of the
// story's PR passURL passed.
func RedRunUnclosed(passURL, why string) string {
	return "it is still open after the review passed on " + passURL + ": " + why
}

// RedRunsHeading starts the section RedRunsSection gives.
const RedRunsHeading = "## For the lead: red-run PRs left open"

// RedRunsSection is the section a kept report gains for the red-run records of group epic (NoEpic for
// the backlog's) made no later than to, one line for each story's PR, or "" when there is none. Like
// UnreviewedSection's, a record stays until the lead deletes its lines.
func RedRunsSection(records []Unreviewed, epic string, to time.Time) string {
	var open, unlisted []Unreviewed
	for _, r := range records {
		if r.URL == NoRedRun {
			r.URL = "its red runs were not looked for"
			unlisted = append(unlisted, r)
		} else {
			open = append(open, r)
		}
	}
	openLines, unlistedLines := recordLines(open, epic, to, "at"), recordLines(unlisted, epic, to, "at")
	if openLines == "" && unlistedLines == "" {
		return ""
	}
	b := "\n" + RedRunsHeading + "\n\nswarm.sh added this section. " +
		"Once each PR below is closed, delete its story's lines from .swarm/red-runs/<slug> (the whole file once none is left), so later reports stop naming it.\n"
	if openLines != "" {
		b += "\nEach story below passed its review, but this red run of it (a do-not-merge PR that showed a test going red) is still open. " +
			"Close it by hand with `gh pr close <url>`.\n\n" + openLines
	}
	if unlistedLines != "" {
		b += "\nEach story below passed its review, but its red runs could not be looked for, so none was closed. " +
			"Close its open PRs from story/<slug>-red branches, and those its PR's body links as red runs. Never close the story's own PR, which passed.\n\n" + unlistedLines
	}
	return b
}
