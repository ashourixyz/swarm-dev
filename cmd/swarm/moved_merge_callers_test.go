package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// These tests hold who may merge what at its wiring, in movedMergeGatesNew's project: each fails once
// merge, status or review stops asking a rule that internal/merge, internal/storyprs, internal/epicguard
// and internal/graph test.

const (
	movedMergeCallersEpic = "docs/epics/e1.md"
	movedMergeCallersNT   = movedMergeGatesURL + " sets e1 active with no ticket (agreed: within the last 7 days, parent:, hld: of an agreed HLD granting epics, or lead_epics = on)"
	movedMergeCallersUK   = ", so whether " + movedMergeGatesURL + " sets e1 active with no ticket is unknown"
	movedMergeCallersMine = " is one this project started, and only a conductor with merge = agent, or review-<slug> for story <slug>'s PR, merges from one"
)

// movedMergeCallersIn is the environment of a merge run in pane.
func movedMergeCallersIn(pane string) []string {
	return []string{mergeHerdrEnv + "=1", "HERDR_PANE_ID=" + pane}
}

// movedMergeCallersAgents records the project's panes, w:c a conductor's, w:b a builder's and w:r
// reviewer's, whose role in agents.tsv is role, and has herdr list agents, `<name> <pane>` each: those
// three when none is given.
func (f *movedMergeGatesFix) movedMergeCallersAgents(reviewer, role string, agents ...string) {
	f.t.Helper()
	f.write("proj/.swarm/state/e", "w:c conduct-e\nw:b t\nw:r "+reviewer+"\n")
	f.write("proj/.swarm/agents.tsv", "2026-10-26\t"+role+"\t"+reviewer+"\tclaude\tsonnet\thigh\t-\n")
	if agents == nil {
		agents = []string{"conduct-e w:c", "t w:b", reviewer + " w:r"}
	}
	for i, a := range agents {
		name, pane, _ := strings.Cut(a, " ")
		agents[i] = fmt.Sprintf(`{"name":%q,"agent_status":"idle","pane_id":%q}`, name, pane)
	}
	writeExecutable(f.t, f.bin+"/herdr", "#!/bin/sh\n[ \"$1 $2\" != 'agent list' ] || echo '{\"result\":{\"agents\":["+strings.Join(agents, ",")+"]}}'\n")
}

// If merge stopped asking whose pane runs it, or asked it with no flag or another merge setting, a builder,
// a retired agent or a review agent of another story could merge the PR: the case named for it goes red.
func TestMovedMergeCallersPane(t *testing.T) {
	const url = movedMergeGatesURL
	agents := func(reviewer, role string, agents ...string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { f.movedMergeCallersAgents(reviewer, role, agents...) }
	}
	live, other := agents("review-s", "review"), agents("review-a", "review") // a merge of s's PR closes review-s
	granted := func(panes func(*movedMergeGatesFix)) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) { panes(f); f.granted(url) }
	}
	mine := func(pane string) []string { return []string{"pane " + pane + movedMergeCallersMine} }
	flag := func(flag string) []string { return []string{"review-s merges only story s's PR, never with " + flag} }
	c, b, r := movedMergeCallersIn("w:c"), movedMergeCallersIn("w:b"), movedMergeCallersIn("w:r")
	movedMergeGatesRunCases(t, []movedMergeGatesCase{
		{name: "the lead's own pane", setup: other, env: movedMergeCallersIn("w:lead")},
		{name: "a builder's pane", setup: live, env: b, says: mine("w:b")},
		{name: "a builder's pane, --board", setup: live, env: b, args: []string{"--board", url}, says: mine("w:b")},
		{name: "a conductor's pane", setup: other, env: c},
		{name: "a retired conductor's pane", setup: agents("review-s", "review", "conduct-e-done w:c"), env: c, says: mine("w:c")},
		{name: "a conductor's pane, merge = human", config: "merge = human", setup: granted(other), env: c, says: mine("w:c")},
		{name: "a conductor's pane, merge = agent, the same PR", setup: granted(other), env: c},
		{name: "a review agent's pane", setup: live, env: r},
		{name: "a review agent's pane, merge = human", config: "merge = human", setup: granted(live), env: r},
		{name: "a review agent's pane, another story's PR", setup: other, env: r,
			says: []string{"review-a merges only a PR on story a's prs: line, and " + url + " is not on it"}},
		{name: "a review agent's pane, --board", setup: live, env: r, args: []string{"--board", url}, says: flag("--board")},
		{name: "a review agent's pane, --release", setup: live, env: r, args: []string{"--release", url}, says: flag("--release")},
		{name: "a retired review agent's pane", setup: agents("review-s-done", "review"), env: r, says: mine("w:r")},
		{name: "a builder's pane named as a review agent", setup: agents("review-s", "code"), env: r, says: mine("w:r")},
		{name: "a review agent's pane, no role in agents.tsv", setup: agents("review-s", ""), env: r, says: mine("w:r")},
		{name: "a review agent's record, its pane empty", setup: agents("review-s", "review", "t w:b"), env: r, says: mine("w:r")},
	})
}

// If merge --board stopped asking the money hold, or the check of the diff's costs: lines, a board flag
// would merge a PR that spends money, or lift the hold on one.
func TestMovedMergeCallersBoardCosts(t *testing.T) {
	money := func(f *movedMergeGatesFix) { f.fresh("costs: money") }
	movedMergeGatesRunCases(t, []movedMergeGatesCase{
		{name: "a costs: money story's PR", setup: money, args: []string{"--board", movedMergeGatesURL}, says: []string{"held: s costs money"}, hold: "money"},
		{name: "its URL spelt another way", setup: money, args: []string{"--board", "https://github.com/O/R/pull/07"}, says: []string{"held: s costs money"}, hold: "money"},
		{name: "a changed costs: line", args: []string{"--board", movedMergeGatesURL}, hold: "money", setup: func(f *movedMergeGatesFix) {
			f.dropStory()
			f.set("diff", "diff --git a/docs/stories/t.md b/docs/stories/t.md\n--- a/docs/stories/t.md\n+++ b/docs/stories/t.md\n@@ -2,3 +2,3 @@\n status: review\n-costs: money\n+costs: none\n")
		}, says: []string{"held: " + movedMergeGatesURL + " changes a costs: line in docs/stories/t.md; the user merges it"}},
	})
}

// If merge stopped asking the epic guard, read the epic at one end only, or took a failed read for an
// epic that is not there, a PR could start an epic nobody agreed. If it stopped asking which repo the
// story's PR is in, or whether the board is in one, another repo's docs/epics/ would hold its PRs.
func TestMovedMergeCallersEpicTicket(t *testing.T) {
	// epic is a PR that changes e1 alone, at the base and at the head as given: "" is a 404.
	epic := func(base, head string, kv ...string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) {
			f.set("files", movedMergeGatesFiles(movedMergeCallersEpic))
			for ref, status := range map[string]string{"main": base, movedMergeGatesHead: head} {
				if status != "" {
					f.set("wf.e1.md."+ref, movedMergeGatesItem("status: "+status))
				}
			}
			f.set(kv...)
		}
	}
	const other = "https://github.com/other/repo/pull/7"
	elsewhere := func(kv ...string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) {
			f.story("s", "status: review", "prs: "+other, "repo: other")
			epic("draft", "active", kv...)(f)
		}
	}
	hld := func(status string) string { return movedMergeGatesItem("status: "+status, "grants: [epics]") }
	board, down := []string{"--board", movedMergeGatesURL}, "gh: Internal Server Error (HTTP 500)"
	movedMergeGatesRunCases(t, []movedMergeGatesCase{
		{name: "a new active epic", setup: epic("", "active"), args: board, says: []string{"--board: " + movedMergeCallersNT}},
		{name: "a draft set active", setup: epic("draft", "active"), args: board, says: []string{"--board: " + movedMergeCallersNT}},
		{name: "a draft set active, no --board", setup: epic("draft", "active"), says: []string{"merge: " + movedMergeCallersNT}},
		{name: "a draft set active, lead_epics = on", config: "lead_epics = on", setup: epic("draft", "active"), args: board},
		{name: "active at both ends", setup: epic("active", "active"), args: board},
		{name: "a 500 at the base", setup: epic("", "active", "wf.e1.md.main.fail", down), args: board,
			says: []string{"--board: gh cannot read " + movedMergeCallersEpic + " at main" + movedMergeCallersUK}},
		{name: "a 500 at the head", setup: epic("draft", "", "wf.e1.md."+movedMergeGatesHead+".fail", down), args: board,
			says: []string{"--board: gh cannot read " + movedMergeCallersEpic + " at 1111111" + movedMergeCallersUK}},
		{name: "its HLD superseded at the head", args: board, says: []string{"--board: " + movedMergeCallersNT},
			setup: epic("", "active\nhld: hx", "wf.hx.md.main", hld("agreed"), "wf.hx.md."+movedMergeGatesHead, hld("superseded"))},
		{name: "its HLD deleted at the head", args: board, says: []string{"--board: " + movedMergeCallersNT},
			setup: epic("", "active\nhld: hx", "wf.hx.md.main", hld("agreed"), "nfiles", "2",
				"files", `[{"filename":"docs/epics/e1.md","status":"added"},{"filename":"docs/hld/hx.md","status":"removed"}]`)},
		{name: "a read that hangs", env: []string{mergeMovedWaitVar + "=2"}, setup: func(f *movedMergeGatesFix) {
			epic("draft", "draft", "hang", "/contents/docs/epics/")(f)
			start := time.Now()
			f.t.Cleanup(func() {
				if took := time.Since(start); took > movedMergeGatesSoon {
					f.t.Errorf("merge over a hung read took %v, want about 2 s", took)
				}
			})
		}, says: []string{"merge: gh cannot read " + movedMergeCallersEpic + " at 1111111" + movedMergeCallersUK}},
		{name: "a story of another repo", setup: elsewhere(), args: []string{other}},
		{name: "a story of another repo, the board's not named", setup: elsewhere("origin", "{}"), args: []string{other},
			says: []string{"cannot tell whether " + other + ", whose story names repo other, is in the board's repo: "}},
		{name: "a project that is no git repo", args: []string{movedMergeGatesURL}, setup: func(f *movedMergeGatesFix) {
			epic("draft", "active")(f)
			tellMust(t, os.RemoveAll(f.proj+"/.git"))
		}},
	})
}

// If status dropped the tag from an epic's row, or review from a story held under a parent that costs money
// or cannot be read, the user would not see that the PR is theirs to merge.
func TestMovedMergeCallersMoneyWords(t *testing.T) {
	t.Parallel()
	f := movedMergeGatesNew(t)
	says := func(want string, args ...string) {
		t.Helper()
		if _, out := f.run(args...); !strings.Contains(out, want) {
			t.Errorf("swarm.sh %q does not say %q:\n%s", args, want, out)
		}
	}
	f.story("s", "status: done", "prs: "+movedMergeGatesURL, "costs: money")
	f.write("proj/docs/epics/e.md", movedMergeGatesItem("status: review", "prs: "+movedMergeGatesURL))
	says("awaiting your merge (costs money): epic e "+movedMergeGatesURL+", age not known (ready: not checked)\n", "status")
	tellMust(t, os.Remove(f.proj+"/docs/epics/e.md"))

	const held = "held: s waits for p (costs money) to merge"
	f.story("s", "status: blocked", "depends_on: [p]")
	f.story("p", "status: ready", "costs: money")
	says(held, "review", "s", movedMergeGatesURL)
	if os.Geteuid() == 0 {
		t.Skip("root reads a file of mode 000")
	}
	f.story("s", "status: blocked", "depends_on: [p]")
	f.story("p", "status: ready")
	tellMust(t, os.Chmod(f.proj+"/docs/stories/p.md", 0))
	says(held, "review", "s", movedMergeGatesURL)
}

// If merge --board took any path of the repo for the board's where the board is the project's root, a PR
// could change code unread.
func TestMovedMergeCallersBoardAtTheRoot(t *testing.T) {
	changes := func(paths ...string) func(*movedMergeGatesFix) {
		return func(f *movedMergeGatesFix) {
			f.set("files", movedMergeGatesFiles(paths...), "nfiles", fmt.Sprint(len(paths)), "wf.e.md", movedMergeGatesItem("status: draft"))
		}
	}
	args := []string{"--board", movedMergeGatesURL}
	movedMergeGatesRunCases(t, []movedMergeGatesCase{
		{name: "stories/ and epics/", config: "board_dir = .", setup: changes("stories/s.md", "epics/e.md"), args: args},
		{name: "a script too", config: "board_dir = .", setup: changes("stories/s.md", "bin/swarm.sh"), args: args,
			says: []string{"changes bin/swarm.sh, outside the board's paths (stories/, epics/, hld/, Board.base, .obsidian/, retros/*.md)"}},
	})
}
