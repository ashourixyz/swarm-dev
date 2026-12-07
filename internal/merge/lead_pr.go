package merge

import (
	"strings"
	"unicode"
)

// The lead route: swarm.sh merge --lead takes a PR the lead opened that no story or epic lists, such
// as a config change or the lead's own doc fix, and merges it as the lead's own. These are its rules
// for whether a PR may go that way. Once they pass, merge holds the PR for a protected path, a costs:
// line or dropped base lines, and waits for CI on the base, as it does for a story PR.

// LeadFlag is the route's flag on swarm.sh merge, which starts each refusal.
const LeadFlag = "--lead"

// leadMergeAgent is the merge setting under which the lead route may merge.
const leadMergeAgent = "agent"

// leadStoryBranch starts the branch of every builder's PR: story/<slug>.
const leadStoryBranch = "story/"

// LeadPR is what LeadRefusal judges about one PR.
type LeadPR struct {
	URL     string   // the PR's URL
	HeadRef string   // the PR's head branch, or - when gh named none
	Merge   string   // the merge setting
	Listed  []string // each board item whose prs: line names URL, as "story <slug>" or "epic <slug>"
}

// LeadRefusal is why swarm.sh merge --lead may not take p, or "" when it may. It refuses, in this
// order:
//   - under any merge setting but agent, since with merge = human the user merges, and a PR outside
//     every story is under no HLD that could grant merge;
//   - a PR a board item lists, which merges as that item's, without --lead;
//   - a PR on a story/<slug> branch, a builder's, which merges as its story's after a review.
func LeadRefusal(p LeadPR) string {
	pre := LeadFlag + ": "
	if p.Merge != leadMergeAgent {
		return pre + p.URL + " waits on the user's merge (merge = " + p.Merge + ", and a PR outside every story is under no HLD that grants merge)"
	}
	if len(p.Listed) > 0 {
		return pre + p.Listed[0] + " lists " + p.URL + " on its prs: line, so it merges as that item's: run swarm.sh merge " + p.URL + " without " + LeadFlag
	}
	if slug, ok := strings.CutPrefix(p.HeadRef, leadStoryBranch); ok && slug != "" {
		return pre + p.URL + " is on " + p.HeadRef + ", a builder's branch, not the lead's: run swarm.sh review " + slug + " " + p.URL + ", then swarm.sh merge " + p.URL
	}
	return ""
}

// LeadRecord is the line merge prints and logs, under the PR's URL, for a PR it takes as the lead's own.
func LeadRecord(url string) string {
	return "lead PR: no story or epic lists " + url + ", so it merges as the lead's own"
}

// ListsPR reports whether prs, a prs: value, names url, as bin/lib/board.sh's pr_stories matches one:
// the value split at spaces and commas, and each part and url compared in canonical form (prCanon).
func ListsPR(prs, url string) bool {
	want := prCanon(url)
	for _, w := range strings.FieldsFunc(prs, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		if c := prCanon(w); c != "" && c == want {
			return true
		}
	}
	return false
}

// prCanonDrop holds the characters pr_stories' canon drops from a URL: a YAML list's brackets and quotes.
const prCanonDrop = "[]\",'"

// prPullPath is the part of a PR URL before its number, where pr_stories' canon drops leading zeros.
const prPullPath = "/pull/"

// prCanon is pr_stories' canon: u in lower case (GitHub's owners and repos are case-insensitive), with
// every character of prCanonDrop removed and the zeros that lead the number after /pull/ dropped.
func prCanon(u string) string {
	u = strings.ToLower(u)
	u = strings.Map(func(r rune) rune {
		if strings.ContainsRune(prCanonDrop, r) {
			return -1
		}
		return r
	}, u)
	if before, num, ok := strings.Cut(u, prPullPath); ok {
		u = before + prPullPath + strings.TrimLeft(num, "0")
	}
	return u
}
