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

// protected-holds is bash's protected_holds, which the lead's queue reads in process (leadReadsHolds).
const (
	nextReadsRowsHoldsForm = "protected-holds"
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

// nextReadsRowsMerge is merge_rows for each item file in review: the lines of next.MergeRows' rows, joined
// by newlines, "" for none. holds is next.ProtectedHolds' text as the caller read it, nil to read it here;
// a read that fails says why on stderr and gives the lines before it. Each item's tag is costs_tag's
// (nextReadsRowsTags). The swarm merges a one-PR story's PR under merge = agent, or when the agreed HLD
// over it grants merge (nextReadsRowsSelf). A story's rows name its slug, an epic's `epic <slug>`.
func nextReadsRowsMerge(c *call, files []string, holds *string) []string {
	if len(files) == 0 {
		return nil
	}
	if holds == nil {
		h, err := next.ProtectedHolds(nextReadsRowsDeps(c), false)
		if err != nil {
			readerStoryPRsSay(c, err)
		}
		h = strings.TrimRight(h, "\n")
		holds = &h
	}
	r := nextReadsRowsReader(c)
	prs, tags := nextReadsRowsTags(c, r, files)
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = strings.Join(next.MergeRows(prs[i], nextReadsRowsName(c, f), *holds, tags[i], nextReadsRowsSelf(c, r, f)), "\n")
	}
	return out
}

// nextReadsRowsReader reads front matter on the frame's board.
func nextReadsRowsReader(c *call) frontmatter.Reader {
	return frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
}

// nextReadsRowsTags is each item file's prs: value and its costs_tag: " (costs money)" when a PR it lists
// waits for the user's merge, with the one read of the board nextReadsRowsWhys makes for them all.
func nextReadsRowsTags(c *call, r frontmatter.Reader, files []string) (prs, tags []string) {
	prs, tags = make([]string, len(files)), make([]string, len(files))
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
	for i := range files {
		tags[i] = nextReadsRowsTag(prs[i], whys)
	}
	return prs, tags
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
	// Under a context each program has a group of its own, so the context's end kills what it started too.
	repo := git.Repo{Group: c.ctx != nil, Stop: c.readCtx()}
	_, m := readerGraphBoards(c, repo)
	same := storyprsRepo(c, watchHost{host: gh.Host{Group: c.ctx != nil}, ctx: c.readCtx()}, repo)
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
