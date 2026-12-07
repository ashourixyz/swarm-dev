package stalls

// The rules for swarm.sh stalls --ready: the open story PRs whose review passed on their current head
// and that wait only on a merge, one line each, in the form
//
//	ready: <slug> <PR URL> head <sha>, merges: <who>
//
// where <who> is "the swarm (<why>)" or "the user (<why>)".

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// The words the who-merges rules read.
const (
	statusAgreed = "agreed"
	grantMerge   = "merge"
	settingOn    = "on"
	costsNone    = "none"
	costsMoney   = "money"
)

// hldName is an epic's hld: value that names a file in the board's hld folder, as item_hld takes it.
var hldName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// epicName is an epic: or parent: value item_hld follows; an empty one ends the walk at no file.
var epicName = regexp.MustCompile(`^[a-z0-9-]*$`)

// grantValues are the values an HLD's grants: may hold, as board.sh's GRANTS lists them.
var grantValues = []string{"epics", "stories", "merge", "release"}

// baseMergedLinks is how many base-merged or base-accepted heads a pass is followed back through, as
// build.sh's BASE_MERGED_LINKS.
const baseMergedLinks = 10

// alnumHead is a from-head base_merged_from and base_accepted_from give.
var alnumHead = regexp.MustCompile(`^[[:alnum:]]+$`)

// ReadyLines is every open story PR that is no draft and does not conflict with its base, whose head's
// checks are green and whose findings file is a pass on that head (passesOn) and lists no finding
// (findingsOpen), for a story in review or ready, an agent's kind, not kept, with no held_by: and no
// open parent (a stacked story waits on a new review once its parents merge), by slug, with who merges it (Merger). Unlike the unmerged: stall it does not wait
// queue_minutes: a pass is listed at once.
func ReadyLines(b Board) []string {
	slugs := make([]string, 0, len(b.Stories))
	for s := range b.Stories {
		slugs = append(slugs, s)
	}
	sort.Strings(slugs)
	var out []string
	for _, s := range slugs {
		st := b.Stories[s]
		status := st.FM["status"]
		if status != statusReady && status != statusReview || !agentBuilt(st.FM) || st.FM["kept"] != "" || st.FM["held_by"] != "" || len(b.openParents(s)) > 0 ||
			st.PR == nil || st.PR.Draft || st.PR.Conflicting || !st.PR.Green || st.Review == nil || !b.passesOn(s) || findingsOpen(st.Review.Text) {
			continue
		}
		out = append(out, fmt.Sprintf("ready: %s %s head %s, merges: %s", s, st.PR.URL, st.PR.Head, b.Merger(s)))
	}
	return out
}

// Merger is who merges slug's open PR, as swarm.sh merge would decide on what the board says, in this
// order: a protected: hold swarm.sh merge recorded on the PR's current head holds it for the user,
// unless merge_protected = on lifts it (liftedHold); under merge = agent the swarm merges, unless a
// costs: hold applies; under merge = human the swarm merges only where the agreed HLD over the story
// grants merge, and then the costs: hold applies too, whatever merge_costs says. The costs: walk
// starts from slug and every story whose prs: lists the PR, as pr_held's does. It reads no PR's
// files, so a protected path that no swarm.sh merge has held yet is not seen.
func (b Board) Merger(slug string) string {
	st := b.Stories[slug]
	if what := b.protectedAt(st.PR.URL, st.PR.Head); what != "" && !b.liftedHold(what) {
		return "the user (held by swarm.sh merge: " + what + ")"
	}
	roots := append([]string{slug}, b.prStories(st.PR.URL)...)
	if b.Merge == mergeAgent {
		if why := b.moneyWhy(roots); why != "" && b.MergeCosts != settingOn {
			return "the user (held: " + why + ")"
		}
		return "the swarm (merge = agent)"
	}
	hld := b.oneHLD(roots)
	if hld == "" || !slices.Contains(grants(b.HLDs[hld]["grants"]), grantMerge) {
		return "the user (merge = human, and no HLD grants merge for it)"
	}
	if why := b.moneyWhy(roots); why != "" {
		return "the user (held: " + why + ")"
	}
	// pr_hld also reads the PR's files, which this does not: a PR that changes a protected path or
	// another HLD's board files is under none, so the line names the command that reads them.
	return "the swarm (HLD " + hld + " grants merge to its stories; swarm.sh grants " + st.PR.URL + " checks its files)"
}

// unliftedHolds start the protected: entries merge_protected never lifts: a file list swarm.sh merge
// could not read, and the dropped-lines hold (dropped_lines_what).
var unliftedHolds = []string{"unreadable: ", "dropped base lines: ", "dropped base lines unchecked: "}

// liftedHold reports whether merge_protected = on, under merge = agent, lifts a recorded hold on
// what: swarm.sh merge merges a PR on any protected path then. A hold recorded under code names only
// its first held path, so whether code lifts the rest is unknown, and the hold stands.
func (b Board) liftedHold(what string) bool {
	return b.Merge == mergeAgent && b.MergeProtected == settingOn &&
		!slices.ContainsFunc(unliftedHolds, func(p string) bool { return strings.HasPrefix(what, p) })
}

// prURL is a PR URL in the one spelling pr_stories matches any spelling of: lower case, the number
// without leading zeros.
var prURL = regexp.MustCompile(`^(https://github\.com/[^/]+/[^/]+/pull/)0*([0-9]+)$`)

// samePR is url lower-cased, less brackets and quotes, with prURL's leading zeros dropped, as
// pr_stories' canon spells it.
func samePR(url string) string {
	url = strings.NewReplacer("[", "", "]", "", `"`, "", "'", "").Replace(strings.ToLower(url))
	return prURL.ReplaceAllString(url, "${1}${2}")
}

// oneHLD is the one agreed HLD over every story of slugs, or "" when one has none or they differ, as
// one_hld reads pr_hld's list.
func (b Board) oneHLD(slugs []string) string {
	h := b.storyHLD(slugs[0])
	for _, s := range slugs[1:] {
		if b.storyHLD(s) != h {
			return ""
		}
	}
	return h
}

// prStories is every story whose prs: lists url in any spelling, by slug, as pr_stories finds them.
func (b Board) prStories(url string) []string {
	var out []string
	for s, st := range b.Stories {
		for _, u := range strings.FieldsFunc(st.FM["prs"], func(r rune) bool { return unicode.IsSpace(r) || r == ',' }) {
			if samePR(u) == samePR(url) {
				out = append(out, s)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// grants is an HLD's grants: value's grants, or none when hld_grants would refuse it: a [ with no ]
// on its line, or a value grantValues does not hold. A block list reads as an empty value, so none.
func grants(v string) []string {
	if bare, _, _ := strings.Cut(v, "#"); strings.Contains(bare, "[") && !strings.Contains(bare, "]") {
		return nil
	}
	got := slugList(v)
	for _, g := range got {
		if !slices.Contains(grantValues, g) {
			return nil
		}
	}
	return got
}

// passesOn reports whether slug's findings file is a pass on its PR's head, or on the head it was
// made from by merging the base in, followed back baseMergedLinks heads at most, as review_pass reads
// them: such a head's only new content is the base's.
func (b Board) passesOn(slug string) bool {
	st := b.Stories[slug]
	h := st.PR.Head
	for links := 0; ; links++ {
		if passes(st.Review.Text, h) {
			return true
		}
		if links >= baseMergedLinks {
			return false
		}
		from := b.BaseMerged[slug][h]
		if !alnumHead.MatchString(from) {
			from = b.BaseAccepted[slug][h]
		}
		if !alnumHead.MatchString(from) || from == h {
			return false
		}
		h = from
	}
}

// Carried is events.tsv's record of the heads made by merging the base into a story's PR, by slug,
// then by head, each the head it was made from: the last merge line's `base-merged <sha> from <head>`
// in merged, and the last base-accepted line's `<sha> from <head>` in accepted, as base_merged_from
// and base_accepted_from read them (the outcome without its key=value tail).
func Carried(events string) (merged, accepted map[string]map[string]string) {
	merged, accepted = map[string]map[string]string{}, map[string]map[string]string{}
	for _, l := range strings.Split(events, "\n") {
		e := strings.Split(l, "\t")
		if len(e) < 3 {
			continue
		}
		o, into := eventsoutcome.Outcome(e), accepted
		if e[1] == "merge" {
			var ok bool
			if o, ok = strings.CutPrefix(o, "base-merged "); !ok {
				continue
			}
			into = merged
		} else if e[1] != "base-accepted" {
			continue
		}
		if sha, from, ok := strings.Cut(o, " from "); ok {
			if into[e[2]] == nil {
				into[e[2]] = map[string]string{}
			}
			into[e[2]][sha] = from
		}
	}
	return merged, accepted
}

// protectedAt is the <what> of a protected: entry for url recorded at head on any story or epic, as
// swarm.sh merge records it on whichever item in review lists the PR, or "" for none, the first by
// slug, stories first. Each item's entries are `<PR URL> <head> <epoch seconds> <what>`, joined by
// " | ", as protected_holds reads them. An entry at another head says nothing about the PR's current
// head.
func (b Board) protectedAt(url, head string) string {
	var vals []string
	for _, items := range []map[string]map[string]string{b.storyFMs(), b.EpicFM} {
		keys := make([]string, 0, len(items))
		for k := range items {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			vals = append(vals, items[k]["protected"])
		}
	}
	for _, v := range vals {
		for _, e := range strings.Split(v, " | ") {
			f := strings.SplitN(e, " ", 4)
			if len(f) == 4 && samePR(f[0]) == samePR(url) && f[1] == head {
				return f[3]
			}
		}
	}
	return ""
}

// storyFMs is each story's front matter, by slug.
func (b Board) storyFMs() map[string]map[string]string {
	out := make(map[string]map[string]string, len(b.Stories))
	for s, st := range b.Stories {
		out[s] = st.FM
	}
	return out
}

// moneyWhy is the first of roots and the open stories they depend on at any depth (a stacked PR
// carries its parents' commits) whose costs: holds its merge, and why, or "", as money_why walks them.
func (b Board) moneyWhy(roots []string) string {
	todo, seen := roots, map[string]bool{}
	for len(todo) > 0 {
		s := todo[0]
		todo = todo[1:]
		st, ok := b.Stories[s]
		if !ok || seen[s] {
			continue
		}
		seen[s] = true
		switch st.Costs {
		case "", costsNone:
		case costsMoney:
			return s + " costs money"
		default:
			return s + " has costs: " + st.Costs + ", not money or none"
		}
		todo = append(todo, b.openParents(s)...)
	}
	return ""
}

// openParents is slug's story_deps (its depends_on, and the stacked_on: build_story wrote when it
// stacked the story) that are stories on the board and not done, as open_parents gives them.
func (b Board) openParents(slug string) []string {
	var out []string
	st := b.Stories[slug]
	for _, p := range append(sortedDeps(st.FM), slugList(st.FM["stacked_on"])...) {
		if o, ok := b.Stories[p]; ok && plainSlug.MatchString(p) && o.FM["status"] != statusDone {
			out = append(out, p)
		}
	}
	return out
}

// storyHLD is the agreed HLD over slug, by name, or "": its epic's hld:, else its parent epic's, as
// item_hld walks them; an hld: that names no agreed HLD on the board ends the walk with none.
func (b Board) storyHLD(slug string) string {
	next, seen := strings.TrimSpace(strings.Join(slugList(b.Stories[slug].FM["epic"]), " ")), map[string]bool{}
	for epicName.MatchString(next) && !seen[next] {
		fm, ok := b.EpicFM[next]
		if !ok {
			return ""
		}
		seen[next] = true
		if h := strings.Join(slugList(fm["hld"]), " "); h != "" {
			if hldName.MatchString(h) && b.HLDs[h]["status"] == statusAgreed {
				return h
			}
			return ""
		}
		next = strings.Join(slugList(fm["parent"]), " ")
	}
	return ""
}

// slugList is a front-matter value's slugs, as slug_list gives them: a trailing # comment, one pair of
// YAML brackets and the quotes gone, split on commas and spaces.
func slugList(v string) []string {
	v, _, _ = strings.Cut(v, "#")
	v = strings.TrimSpace(v)
	v = strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
	v = strings.NewReplacer(",", " ", `"`, "", "'", "").Replace(v)
	return strings.Fields(v)
}

// costsDrop are the characters costs_value takes out of a costs: value.
const costsDrop = "[] \t\r\n\v\f\"',-"

// CostsValue is a story file's costs: as costs_value reads it: the front matter's first costs: line
// with the indented or "- " lines of a block list under it (blank and comment lines skipped), each
// line's # comment gone, then less brackets, spaces, quotes, commas and dashes, lowercased: money,
// none, empty, or a value nothing here knows.
func CostsValue(text string) string {
	var v strings.Builder
	marks, on, seen := 0, false, false
	for _, l := range strings.Split(text, "\n") {
		if l == frontMarkLine {
			if marks++; marks == 2 {
				break
			}
			continue
		}
		if marks != 1 {
			continue
		}
		bare, _, _ := strings.Cut(l, "#")
		if on && strings.TrimSpace(bare) == "" {
			continue
		}
		if on && (strings.HasPrefix(l, "-") || l != "" && strings.ContainsRune(" \t\v\f\r", rune(l[0]))) {
			v.WriteString(bare)
			continue
		}
		on = false
		if rest, ok := strings.CutPrefix(l, "costs:"); ok && !seen {
			seen, on = true, true
			rest, _, _ = strings.Cut(rest, "#")
			v.WriteString(rest)
		}
	}
	out := strings.Map(func(r rune) rune {
		if strings.ContainsRune(costsDrop, r) {
			return -1
		}
		return r
	}, v.String())
	return strings.ToLower(out)
}

// frontMarkLine opens and closes a story's front matter.
const frontMarkLine = "---"
