package review

import (
	"regexp"
	"strings"
	"time"
)

// An unreviewed record is review-agent's note of a PR of a story that no review agent can review,
// because the PR is in another repo than the story's worktree: review-agent reviews a PR only in that
// worktree. The records live in .swarm/unreviewed/<slug>, one line a PR: the time, the story's epic
// ("-" for none), the PR's URL and why, by tabs. The lead's drive adds the records of a conductor's
// group to the copy of its report it keeps, so the report names each such PR even when the
// conductor's own text does not, until the lead deletes the file.

// UnreviewedTimeLayout is a record's time: UTC to the second, as events.tsv writes times.
const UnreviewedTimeLayout = "2006-01-02T15:04:05Z"

// NoEpic is a record's epic for a story with no epic:, whose conductor is the backlog's.
const NoEpic = "-"

// unreviewedCols is how many tab-separated columns a record line has.
const unreviewedCols = 4

// Unreviewed is one record: when it was made, the story's epic (NoEpic for none), the story, the PR
// and why no review agent reviews it.
type Unreviewed struct {
	At              time.Time
	Epic, Slug, URL string
	Why             string
}

// Line is the record as its file holds it, with no newline.
func (u Unreviewed) Line() string {
	return strings.Join([]string{u.At.UTC().Format(UnreviewedTimeLayout), u.Epic, u.URL, u.Why}, "\t")
}

// ParseUnreviewed reads story slug's record file text. A line that is not a record (too few
// columns, or a time that does not parse) is skipped.
func ParseUnreviewed(slug, text string) []Unreviewed {
	var out []Unreviewed
	for _, l := range strings.Split(text, "\n") {
		f := strings.SplitN(l, "\t", unreviewedCols)
		if len(f) != unreviewedCols {
			continue
		}
		at, err := time.Parse(UnreviewedTimeLayout, f[0])
		if err != nil {
			continue
		}
		out = append(out, Unreviewed{At: at, Epic: f[1], Slug: slug, URL: f[2], Why: f[3]})
	}
	return out
}

// GitHub's forms of a repo: a remote URL (https, with a user or none; ssh:// or git+ssh://, with or
// without git@ and a port; or git@host:), and a PR URL. Each gives the owner and the repo's name; a
// remote URL may end .git or /.
var (
	remoteRE = regexp.MustCompile(`^(?:https://(?:[^@/]+@)?|(?:git\+)?ssh://(?:git@)?|git@)github\.com(?::[0-9]+)?[:/]([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+?)(?:\.git)?/?$`)
	prRE     = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)/pull/[0-9]+$`)
)

// OtherRepo compares the repo of prURL with the repo origin, a worktree's remote URL, names. It gives
// each as owner/name, and other is true when they differ, compared without regard to case, so a fork
// of the same name is another repo. A repo that was renamed or moved also reads as other here: the
// caller asks GitHub for each one's current name before it refuses. When either is not a GitHub URL
// (a local path, another host), it says nothing: other is false.
func OtherRepo(origin, prURL string) (pr, own string, other bool) {
	o, p := remoteRE.FindStringSubmatch(origin), prRE.FindStringSubmatch(prURL)
	if o == nil || p == nil {
		return "", "", false
	}
	pr, own = p[1]+"/"+p[2], o[1]+"/"+o[2]
	return pr, own, !strings.EqualFold(pr, own)
}

// OtherRepoWhy is a record's why for a PR in repo pr while the story's worktree is in own.
func OtherRepoWhy(pr, own string) string {
	return "it is in " + pr + ", and its story's worktree is in " + own
}

// OtherRepoRefusal is review-agent's refusal of url, a PR of story slug in repo pr while its worktree
// is in own: undone says what the refusal left undone, and record is where the PR's record went.
func OtherRepoRefusal(slug, url, pr, own, undone, record string) string {
	return url + " is in " + pr + ", not in " + own + ", the repo of " + slug + "'s worktree; " + undone +
		": review-agent reviews a PR only in its story's worktree, so no review agent reviews this one. " +
		record + " records it, and the lead's drive adds it to the copy it keeps of the conductor's report;" +
		" review it by hand, and give each repo a story of its own"
}

// UnreviewedHeading starts the section UnreviewedSection gives.
const UnreviewedHeading = "## PRs no review agent reviewed"

// UnreviewedSection is the section a kept report gains for the records of group epic (NoEpic for the
// backlog's) made no later than to (its report's time), one line for each story's PR, at its first
// record in records' order, or "" when there is none. A record stays until the lead deletes its lines,
// which the section says to do once that PR is reviewed or merged, leaving the story's other PRs: neither a new conductor nor a story
// leaving the board shows that a report the lead read named it.
func UnreviewedSection(records []Unreviewed, epic string, to time.Time) string {
	var b strings.Builder
	seen := map[[2]string]bool{}
	for _, r := range records {
		key := [2]string{r.Slug, r.URL}
		if r.Epic != epic || r.At.After(to) || seen[key] {
			continue
		}
		seen[key] = true
		b.WriteString("- " + r.Slug + ": " + r.URL + " (" + r.Why + "; refused at " + r.At.UTC().Format(UnreviewedTimeLayout) + ")\n")
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n" + UnreviewedHeading + "\n\n" +
		"swarm.sh added this section. review-agent refused each PR below, because it is not in its story's worktree's repo, " +
		"so it went on with no review agent's review. Review it by hand before it merges. " +
		"Once it is reviewed or merged, delete its lines from .swarm/unreviewed/<slug> (the whole file once none of its PRs is left), so later reports stop naming it.\n\n" + b.String()
}

// recordLines are a section's lines for the records of group epic made no later than to, one
// "- <slug>: <url> (<why>; <when> <time>)" line for each story's PR, at its first record in records'
// order, or "" when there is none.
func recordLines(records []Unreviewed, epic string, to time.Time, when string) string {
	var b strings.Builder
	seen := map[[2]string]bool{}
	for _, r := range records {
		key := [2]string{r.Slug, r.URL}
		if r.Epic != epic || r.At.After(to) || seen[key] {
			continue
		}
		seen[key] = true
		b.WriteString("- " + r.Slug + ": " + r.URL + " (" + r.Why + "; " + when + " " + r.At.UTC().Format(UnreviewedTimeLayout) + ")\n")
	}
	return b.String()
}
