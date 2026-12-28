package main

import (
	"io"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// The forms: protected-holds is bash's protected_holds, which the lead's queue reads in process
// (leadReadsHolds), and merge-rows what the `_next-reads rows` arm (bin/lib/merge.sh) runs.
const (
	nextReadsRowsHoldsForm = "protected-holds"
	nextReadsRowsMergeForm = "merge-rows"
	nextReadsRowsURLs      = "urls"  // protected-holds' one argument: each hold's PR URL alone
	nextReadsRowsAgent     = "agent" // the merge setting under which the swarm merges every reviewed PR
	nextReadsRowsEpics     = "/epics/"
	nextReadsRowsStories   = "/stories/"
	nextReadsRowsEpicName  = "epic "
	nextReadsRowsPRsKey    = "prs" // the front-matter key that lists an item's PRs
	// nextReadsRowsNoAnswer is the tail of prs_held's why for a PR whose stories' money walk failed.
	nextReadsRowsNoAnswer = " (no answer came for its stories' costs, so whether it costs money is unknown)"
)

func init() {
	registerReader(nextReadsRowsHoldsForm, readerForm{run: nextReadsRowsHolds})
	registerReader(nextReadsRowsMergeForm, readerForm{run: nextReadsRowsMerge})
}

// nextReadsRowsHolds is `_reader protected-holds [urls]`: next.ProtectedHolds' lines, with the lead's
// held file (LEAD_HELD) weighing each hold. It exits 0, or 1 after the lines before a state file it
// cannot read, why on stderr. Any other argument, or a frame with no board, exits exitUsage.
func nextReadsRowsHolds(c *call) int {
	if len(c.args) > 1 || len(c.args) == 1 && c.args[0] != nextReadsRowsURLs {
		return c.die(exitUsage, "_reader protected-holds takes no argument or urls, and was given "+strings.Join(c.args, " "))
	}
	if _, ok := readerStoryPRsReader(c, nextReadsRowsHoldsForm); !ok {
		return exitUsage
	}
	out, err := next.ProtectedHolds(nextReadsRowsDeps(c), len(c.args) == 1)
	if _, werr := io.WriteString(c.stdout, out); werr != nil {
		return c.die(1, "_reader protected-holds: cannot print: "+werr.Error())
	}
	if err != nil {
		readerStoryPRsSay(c, err)
		return 1
	}
	return 0
}

// nextReadsRowsMerge is `_reader merge-rows [--holds <holds>] <file>...`: for each item file in review,
// `item <file>`, then `row <line>` for each line of next.MergeRows' rows. holds is next.ProtectedHolds'
// text as the caller read it, else read here; a read that fails says why on stderr and gives the lines
// before it, as `$(protected_holds)` did. Each item's tag is costs_tags': " (costs money)" when a PR
// it lists waits for the user's merge (nextReadsRowsWhys). The swarm merges a one-PR story's PR under
// merge = agent, or when the agreed HLD over it grants merge (nextReadsRowsSelf). A story's rows name its slug, an
// epic's `epic <slug>`. It exits 0; a frame with no board exits exitUsage.
func nextReadsRowsMerge(c *call) int {
	files, holds, given := c.args, "", false
	if len(files) > 0 && files[0] == nextArmsRowsHolds {
		given, files = true, files[1:]
		if len(files) > 0 {
			holds, files = files[0], files[1:]
		}
	}
	r, ok := readerStoryPRsReader(c, nextReadsRowsMergeForm)
	if !ok {
		return exitUsage
	}
	if len(files) == 0 {
		return 0
	}
	if !given {
		h, err := next.ProtectedHolds(nextReadsRowsDeps(c), false)
		if err != nil {
			readerStoryPRsSay(c, err)
		}
		holds = strings.TrimRight(h, "\n")
	}
	prs := make([]string, len(files))
	var urls []string
	for i, f := range files {
		v, _, err := r.FM(f, nextReadsRowsPRsKey)
		if err != nil {
			readerStoryPRsSay(c, err)
		}
		prs[i] = strings.TrimRight(string(v), "\n")
		urls = append(urls, strings.FieldsFunc(prs[i], nextReadsRowsSpace)...)
	}
	whys := nextReadsRowsWhys(c, r, urls)
	var b strings.Builder
	for i, f := range files {
		b.WriteString(nextArmsItem + "\t" + f + "\n")
		for _, row := range next.MergeRows(prs[i], nextReadsRowsName(c, f), holds, nextReadsRowsTag(prs[i], whys), nextReadsRowsSelf(c, r, f)) {
			for _, l := range strings.Split(row, "\n") {
				b.WriteString(nextArmsRow + "\t" + l + "\n")
			}
		}
	}
	if _, err := io.WriteString(c.stdout, b.String()); err != nil {
		return c.die(1, "_reader merge-rows: cannot print: "+err.Error())
	}
	return 0
}

// nextReadsRowsDeps is ProtectedHolds' reads over the frame's board and project.
func nextReadsRowsDeps(c *call) next.ProtectedHoldsDeps {
	return next.ProtectedHoldsDeps{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project,
		Held: leadHeadsPath(c, leadHeadsHeldFile)}
}

// nextReadsRowsSpace is a rune bash splits a word list at.
func nextReadsRowsSpace(c rune) bool { return c == ' ' || c == '\t' || c == '\n' }

// nextReadsRowsName is merge_rows' <name> for an item file: its slug, or `epic <slug>` for an epic.
func nextReadsRowsName(c *call, f string) string {
	slug := nextReadsRowsSlug(f)
	if strings.HasPrefix(f, c.frame.board+nextReadsRowsEpics) {
		return nextReadsRowsEpicName + slug
	}
	return slug
}

// nextReadsRowsSlug is an item file's slug: its name without .md.
func nextReadsRowsSlug(f string) string {
	return strings.TrimSuffix(f[strings.LastIndexByte(f, '/')+1:], readerItemFileExt)
}

// nextReadsRowsTag is costs_tag: " (costs money)" when a PR of prs has a why, or none, in whys.
func nextReadsRowsTag(prs string, whys map[string]string) string {
	for _, u := range strings.FieldsFunc(prs, nextReadsRowsSpace) {
		if w, ok := whys[u]; !ok || w != "" {
			return boardstate.CostsMoneyTag
		}
	}
	return ""
}

// nextReadsRowsSelf says the swarm merges the item's PRs: a story with at most one PR (StoryPRs), whose
// review agent merges it under merge = agent or when the agreed HLD over it grants merge, unless the last
// swarm.sh merge since its review handed it to the user or the lead (next's MergeRefused: a hold, an
// unconfirmed merge, a check by hand), as review_agent_owns reads it. An epic, or a story with several
// PRs, has no review agent: the lead or the user merges it, so its rows stay. A grants: that cannot be
// read grants nothing, as granted_merge reads it.
func nextReadsRowsSelf(c *call, r frontmatter.Reader, f string) bool {
	if !strings.HasPrefix(f, c.frame.board+nextReadsRowsStories) {
		return false
	}
	if prs, _ := boardstate.StoryPRs(r, f); len(prs) > 1 {
		return false
	}
	if refused, _ := (next.HoldsDeps{Graph: graph.Graph{Reader: r}}).MergeRefused(nextReadsRowsSlug(f)); refused {
		return false
	}
	if c.frame.setting(mergeKey) == nextReadsRowsAgent {
		return true
	}
	g, err := readerHLDItemGrants(c, nil, f)
	return err == nil && slices.Contains(strings.Fields(g), nextGrantMerge)
}

// nextReadsRowsWhys is prs_held over urls: for each, why its PR waits for the user's merge, or "".
// That is graph.MoneyWalk over the stories whose prs: lists it (storyprs.Stories), or, when a story
// cannot be read, a why that says so. When one walk fails, every walked PR gets a why, as prs_held's
// one money_walk for them all did. Each read that fails says why on stderr.
func nextReadsRowsWhys(c *call, r frontmatter.Reader, urls []string) map[string]string {
	_, m := readerGraphBoards(c, git.Repo{})
	same := storyprsRepo(c, gh.Host{}, git.Repo{})
	out := map[string]string{}
	var walked []string
	failed := false
	for _, u := range urls {
		slugs, err := storyprs.Stories(r, u, same)
		if err != nil {
			readerStoryPRsSay(c, err)
			out[u] = u + grantsMoneyUnknown
			continue
		}
		why, err := graph.MoneyWalk(m, strings.Join(slugs, "\n"))
		if err != nil {
			grantsSay(c, err)
			failed = true
		}
		out[u] = why
		walked = append(walked, u)
	}
	if failed {
		for _, u := range walked {
			out[u] = u + nextReadsRowsNoAnswer
		}
	}
	return out
}
