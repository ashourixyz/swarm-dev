package rung

// brief.go is the handover brief: bash's handover_brief, merged_pr, handover_from and step_trigger
// (bin/lib/lifecycle.sh, v0.48.7), rule for rule. The step-up's rung (cmd/swarm/step_up.go's brief)
// and restart's fresh start (cmd/swarm/restart.go's brief) run it in process.

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/redscan"
	"github.com/redscaresu/swarm-dev/internal/stacked"
	"github.com/redscaresu/swarm-dev/internal/storytext"
)

// The bounds of the brief's reads. Bash gave them none; here a git or gh cut at its bound reads as
// one that failed. briefFetchSeconds is the fetch of an open parent's branch, which goes to origin.
const (
	briefGitSeconds   = 30
	briefFetchSeconds = 60
	briefGhSeconds    = 60
)

// briefDiffLines is HANDOVER_DIFF_LINES, how much of the diff the brief pastes, as its heading says:
// the cut is Diff's.
const briefDiffLines = 400

// gh pr checks' exits that print every check all the same: 0, and 8 while one is pending.
const (
	briefChecksOK      = 0
	briefChecksPending = 8
)

// briefFailPrefix starts each failing check's line, as the --jq below prints it.
const briefFailPrefix = "- "

// briefNoChecks is what gh says for a PR with no checks.
const briefNoChecks = "no checks reported"

// briefChecksJq picks the failing checks out of gh pr checks' JSON, one line each.
const briefChecksJq = `.[] | select(.bucket == "fail") | "- \(.name): \(.link)"`

// briefTreeRe is merge-tree --write-tree's first line on a clean merge: the tree's id.
var briefTreeRe = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// briefMergedRe is gh pr list's --jq length for a story with at least one merged PR.
var briefMergedRe = regexp.MustCompile(`^[1-9]`)

// BriefArgs is handover_brief's arguments: the story, its repo's folder, the base, the trigger
// (findings-<n>, ci-red-<n>, stalled, no-pr, restart or restart-manual), the old builder's model and
// the new one's, and the step-up's findings file ("" for none). PR is STEP_PR, the story's open PR ""
// for none, and Agent is agent_name of the slug.
type BriefArgs struct {
	Slug, Src, Base, Trigger, From, To, Findings string
	PR, Agent                                    string
}

// BriefDeps is what the brief reads. Project is PROJECT_DIR, Board the board, AgentsLog agents.tsv,
// Events events.tsv's rows (stacked.Parents reads them) and StepUpFindings step_up_findings.
type BriefDeps struct {
	Store iface.Store
	Repo  iface.Repo
	Host  iface.CodeHost
	// Story is story_brief <slug> <src> <base>, the builder's brief (brief.Story's StoryBrief).
	Story func(slug, src, base string) string
	// OpenPR is open_pr <repo-dir> <slug>: the open PR on story/<slug>, and whether there is one.
	OpenPR func(dir, slug string) (string, bool)
	// Diff is the diff from <from> in the worktree, through <tree> when it is not "" (a merged
	// parent's merge-tree), cut at its lines, and the fence it goes in.
	Diff                      func(wt, from, tree string) (text, fence string)
	Project, Board, AgentsLog string
	Events                    [][]string
	StepUpFindings            int
}

// Brief is handover_brief: the next rung's brief, or with trigger restart a fresh builder's on the
// same model, and with restart-manual one's whose last session dropped to manual mode. It is the
// builder's brief, then why the build was handed on, the models line, a stacked story's note, the
// story as the board holds it, the diff, the review file when it is of HEAD, the step-up's findings
// and the PR's failing checks. A HEAD git cannot read fails it, as set -e stopped bash's.
func (d BriefDeps) Brief(a BriefArgs) (string, error) {
	wt := boardstate.WorktreeFor(a.Src, a.Slug)
	var open, merged, prs []string
	parents := stacked.Parents(d.Events, a.Slug, stacked.ParentsNone)
	for p := range strings.FieldsSeq(strings.ReplaceAll(parents, ",", " ")) {
		if pr, ok := d.OpenPR(a.Src, p); ok {
			prs, open = append(prs, pr), append(open, p)
		} else if d.MergedPR(a.Src, p) {
			merged = append(merged, p)
		}
	}
	from, ok := d.From(wt, a.Src, a.Base, open)
	if !ok {
		from = "origin/" + a.Base
	}
	stack, tree := "", ""
	if len(prs) > 0 {
		stack = "\n\nThis story is stacked on " + strings.Join(open, " ") + ": open your PR against `" + a.Base + "` all the same, with `Merge after " + strings.Join(prs, " ") + "` in its body. The diff below starts at their branches, so their commits are not in it."
	} else if len(merged) > 0 {
		stack, tree = d.briefMerged(wt, a.Base, strings.Join(merged, " "))
		if tree != "" {
			from = "origin/" + a.Base
		}
	}
	diff, fence := d.Diff(wt, from, tree)
	if diff = strings.TrimRight(diff, "\n"); diff == "" {
		diff = "(no change yet)"
	}
	head, ok := d.briefGit(wt, "rev-parse", "HEAD")
	if !ok {
		return "", errors.New("handover brief: git cannot read HEAD in " + wt)
	}
	why, note := Why(a.Trigger, a.To, d.StepUpFindings), ""
	if a.Trigger == "restart-manual" {
		note = briefManualNote(a.Slug, a.PR, head)
	}
	text, _ := storytext.Text(d.Store, d.Repo, d.Board, a.Slug)
	var b strings.Builder
	b.WriteString(d.Story(a.Slug, a.Src, a.Base))
	b.WriteString("\n## Handover\n\nYou take this story over from a builder on " + a.From + ", " + why + ".\n" +
		"This worktree and its branch story/" + a.Slug + " are as that builder left them: carry on from them, and never\n" +
		"start again from origin/" + a.Base + ". The PR body lists every model that worked on this story on one line, the\n" +
		"models line: `Models: " + d.briefModels(a.Agent, a.To) + "`. If a PR is open, edit its body to add it (`gh pr edit --body-file`)." + stack + note + "\n\n" +
		"### The story, as the board holds it\n\n" + strings.TrimRight(string(text), "\n") + "\n\n" +
		"### The diff since " + from + ", committed or not, untracked files too (its first " + strconv.Itoa(briefDiffLines) + " lines; `git diff " + from + "` has the tracked files' all)\n\n" +
		fence + "diff\n" + diff + "\n" + fence + "\n\n" +
		"### Open findings\n\n" + d.briefFound(a.Slug, head) + "\n" + d.briefSent(a.Findings) + "\n\n" +
		"### Failing checks\n\n" + d.briefChecks(a.Slug, a.PR) + "\n")
	return b.String(), nil
}

// Why is why the build was handed on, after "a builder on <from>, ": step_trigger's text for a
// step-up's trigger, findings being step_up_findings, and restart's two texts. A trigger it does not
// know has no reason, as step_trigger printed none.
func Why(trigger, to string, findings int) string {
	switch trigger {
	case "restart":
		return "started again on " + to + " by swarm.sh restart because its pane was gone and it left no session to resume"
	case "restart-manual":
		return "started again on " + to + " by swarm.sh restart in a fresh session, out of manual mode"
	}
	return "stepped up to you on " + to + " because " + briefTrigger(trigger, findings)
}

// briefTrigger is step_trigger <trigger>.
func briefTrigger(trigger string, findings int) string {
	switch trigger {
	case "findings-" + strconv.Itoa(findings):
		return "its builder was sent review findings " + strconv.Itoa(findings) + " times"
	case "ci-red-" + strconv.Itoa(redscan.RedHeads):
		return "its PR's CI went red on " + strconv.Itoa(redscan.RedHeads) + " heads"
	case "stalled":
		return "its builder stalled"
	case "no-pr":
		return "its builder stopped with no PR"
	}
	return ""
}

// briefManualNote is restart-manual's note on why the session is fresh.
func briefManualNote(slug, pr, head string) string {
	open := "No PR is open on story/" + slug + " yet."
	if pr != "" {
		open = "Its PR is " + pr + ": carry on with it, and open no second one."
	}
	return "\n\n### Why a fresh session\n\nThat builder's Claude session dropped from auto mode to manual mode, where each command with a pipe, a subshell or a `cd` stops on a permission prompt. A resumed session comes back in manual mode, so swarm.sh restart started this new one, which has none of that session's context but this brief. " + open + " The branch story/" + slug + " is at " + head + "."
}

// briefMerged is the stack note for parents whose PRs merged, and merge-tree's tree of origin/<base>
// and HEAD when that merge is clean ("" when it conflicts or git fails).
func (d BriefDeps) briefMerged(wt, base, merged string) (note, tree string) {
	res, err := d.Repo.Run(iface.GitCall{Dir: wt, Bound: briefGitSeconds * time.Second, Args: []string{"merge-tree", "--write-tree", "origin/" + base, "HEAD"}})
	first, _, _ := strings.Cut(res.Stdout, "\n")
	if err == nil && !res.TimedOut && res.Code == 0 && briefTreeRe.MatchString(first) {
		return "\n\nThis story was stacked on " + merged + ", whose PRs have merged: merge `origin/" + base + "` into your branch before you push, so its PR shows only this story's work. The diff below is against `origin/" + base + "` as if you had.", first
	}
	return "\n\nThis story was stacked on " + merged + ", whose PRs have merged, and merging `origin/" + base + "` into your branch conflicts: merge it in and resolve that before you push. The diff below is from the merge-base with `origin/" + base + "`, so it holds their commits too.", ""
}

// briefModels is the models line: every model agents.tsv has the agent building on, in order without
// repeats, then to, joined by ", " as paste and sed joined them (a comma in a model gets its space too).
func (d BriefDeps) briefModels(agent, to string) string {
	data, _ := d.Store.ReadFile(d.AgentsLog)
	var models []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if f := strings.Split(line, "\t"); len(f) > 2 && f[2] == agent {
			models = append(models, briefField(f, 4))
		}
	}
	var out []string
	seen := map[string]bool{}
	for _, m := range append(models, to) {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	return strings.ReplaceAll(strings.Join(out, ","), ",", ", ")
}

// briefField is field i of f, "" past its end, as awk reads one.
func briefField(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}

// briefFound is the review file when it is of head, or why it is not pasted.
func (d BriefDeps) briefFound(slug, head string) string {
	file := d.Project + "/.swarm/reviews/" + slug + ".md"
	if !d.Store.IsFile(file) {
		return "No review findings on file."
	}
	data, _ := d.Store.ReadFile(file)
	reviewed := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "head:"); ok {
			reviewed = strings.TrimLeft(rest, " ")
			break
		}
	}
	if reviewed == head {
		return strings.TrimRight(string(data), "\n")
	}
	if reviewed == "" {
		reviewed = "an unnamed head"
	}
	return "The last review (" + file + ") was of " + reviewed + ", not this branch's HEAD " + head + ", so its findings are not pasted here: they may be fixed already. Read it, and check each one before you act on it."
}

// briefSent is the step-up's findings file, the tell it took the place of, after its line; "" for none.
func (d BriefDeps) briefSent(findings string) string {
	if findings == "" {
		return ""
	}
	data, _ := d.Store.ReadFile(findings)
	return strings.TrimRight("\nThese findings were being sent to the last builder when it was stepped up:\n\n"+string(data), "\n")
}

// briefChecks is the PR's failing checks, one line each, or which of none failing, no checks and a gh
// that failed it was. gh's stdout and stderr are read together, as bash's 2>&1 did. A gh that did not
// start, or was cut at briefGhSeconds, failed, whatever it printed first.
func (d BriefDeps) briefChecks(slug, pr string) string {
	if pr == "" {
		return "No open PR on story/" + slug + "."
	}
	ctx, cancel := context.WithTimeout(context.Background(), briefGhSeconds*time.Second)
	defer cancel()
	res := d.Host.Run(ctx, "pr", "checks", pr, "--json", "name,bucket,link", "--jq", briefChecksJq)
	failed := "gh could not list " + pr + "'s checks: run `gh pr checks " + pr + "`."
	if res.NoStart != nil || res.CutShort {
		return failed // what a cut gh printed may be part of its answer
	}
	out := strings.TrimRight(string(res.Stdout)+string(res.Stderr), "\n")
	var fails []string
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, briefFailPrefix) {
			fails = append(fails, line)
		}
	}
	switch {
	case len(fails) > 0:
		return strings.Join(fails, "\n")
	case res.Signal == 0 && (res.Exit == briefChecksOK || res.Exit == briefChecksPending):
		return "None failing on " + pr + "."
	case strings.Contains(out, briefNoChecks):
		return "No checks reported on " + pr + "."
	}
	return failed
}

// MergedPR is merged_pr <repo-dir> <slug>: a PR on story/<slug> in the repo's origin has merged. An
// origin git cannot name, or a gh that answers no count, is none.
func (d BriefDeps) MergedPR(dir, slug string) bool {
	url, ok := d.briefGit(dir, "remote", "get-url", "origin")
	if !ok {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), briefGhSeconds*time.Second)
	defer cancel()
	res := d.Host.Run(ctx, "pr", "list", "-R", url, "--head", "story/"+slug, "--state", "merged", "--json", "number", "--jq", "length")
	return !res.CutShort && briefMergedRe.MatchString(strings.TrimRight(string(res.Stdout), "\n"))
}

// From is handover_from <wt> <src> <base> <parents>: where the handover diff starts, the merge-base of
// HEAD and origin/<base>, or for a story stacked on open parents (each fetched first) of HEAD and
// their branches, and whether git gave one.
// ponytail: with several parents git picks one merge-base, so the others' commits show; diff against
// a merge of their branches if that matters.
func (d BriefDeps) From(wt, src, base string, parents []string) (string, bool) {
	var refs []string
	for _, p := range parents {
		ref := "origin/story/" + p
		_, _ = d.Repo.Run(iface.GitCall{Dir: src, Bound: briefFetchSeconds * time.Second, Args: []string{"fetch", "-q", "origin", "+refs/heads/story/" + p + ":refs/remotes/" + ref}})
		if _, ok := d.briefGit(wt, "rev-parse", "-q", "--verify", ref); ok {
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		refs = []string{"origin/" + base}
	}
	return d.briefGit(wt, append([]string{"merge-base", "HEAD"}, refs...)...)
}

// briefGit runs git in dir under briefGitSeconds and gives its stdout as $( ) gives it, its trailing
// newlines cut, and whether it exited 0 in time.
func (d BriefDeps) briefGit(dir string, args ...string) (string, bool) {
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: briefGitSeconds * time.Second, Args: args})
	if err != nil || res.TimedOut || res.Code != 0 {
		return "", false
	}
	return strings.TrimRight(res.Stdout, "\n"), true
}
