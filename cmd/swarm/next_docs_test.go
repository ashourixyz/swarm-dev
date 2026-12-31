package main

// These tests hold the words the lead acts on for next's lines: the arms of commands/swarm.md, and the
// rules of commands/plan-epic.md and docs/reference-lead.md that name a line of next's.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	nextDocsSwarm    = "commands/swarm.md"
	nextDocsPlanEpic = "commands/plan-epic.md"
	nextDocsLead     = "docs/reference-lead.md"
	// nextDocsArm starts an arm of commands/swarm.md, before the step it names.
	nextDocsArm = "   - `"
	// nextDocsIdle is the front line for a report the lead has not collected, as both docs head its item.
	nextDocsIdle = "- `idle: conductor <name> has reported (<time>), exit: read <report> and relay it, then swarm.sh close <name>`: "
	// nextDocsLines is the field of the step and release wants that holds what next printed.
	nextDocsLines = 2
	// nextDocsHead is why each wait-pr names its head.
	nextDocsHead = "Without `--head`, wait-pr waits on the head GitHub reports first, which right after your push can still be the old one"
)

// nextDocsItem starts an arm, a top-level item or a step, which ends the item before it.
var nextDocsItem = regexp.MustCompile(`^(   - |- |[0-9]+\. )`)

// nextDocsArmText is the item of file whose first line starts with head, to the next item, its whitespace
// runs one space each; the whole file for no head, and false when no line starts with head.
func nextDocsArmText(t *testing.T, file, head string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tellRepo(t), file))
	tellMust(t, err)
	lines := strings.Split(string(b), "\n")
	if head != "" {
		at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, head) })
		if at < 0 {
			return "", false
		}
		end := at + 1
		for end < len(lines) && !nextDocsItem.MatchString(lines[end]) {
			end++
		}
		lines = lines[at:end]
	}
	return strings.Join(strings.Fields(strings.Join(lines, "\n")), " "), true
}

// If an arm the lead follows for a line of next's goes, or loses a command, a stop or a condition the row
// names, the lead's loop does the wrong thing on that line: this goes red, naming the arm and the phrase.
func TestNextDocsArms(t *testing.T) {
	for _, tc := range []struct {
		file, arm string
		phrases   []string
	}{
		{nextDocsSwarm, nextDocsArm + "plan-epic <epic>`:", []string{
			"its why says a `later` epic's dependencies are done",
			"unasked: planning is read-only. First run `swarm.sh plan-unasked <epic>`",
			"run `swarm.sh plan-unasked --declined <epic>`",
		}},
		{nextDocsPlanEpic, "", []string{
			"`status: later` when $1 is `later`",
			"a `depends_on` story that shares no `touches` part with it",
		}},
		{nextDocsSwarm, nextDocsArm + "resume <slug>`:", []string{
			"swarm.sh conduct --backlog", "not started:", "name its worktree",
			"has commits worth keeping (`git log origin/<base>..story/<slug>`",
			"`git worktree remove --force ../<repo>-wt/<slug>`", "`git worktree prune`", "`git branch -D story/<slug>`",
			"`git push origin --delete story/<slug>` if it was pushed", "then delete `.swarm/conduct-backlog.report.md`",
		}},
		{nextDocsSwarm, nextDocsArm + "story <slug>`:", []string{
			"swarm.sh conduct --backlog", "not started:", "whatever the report says: start no",
			"`find <board>/stories <board>/epics \\( -name '*.md' -o -type d \\) -newer .swarm/conduct-backlog.report.md`",
			"deleting `.swarm/conduct-backlog.report.md` once the cause is fixed",
		}},
		{nextDocsSwarm, nextDocsArm + "stage v<S>`:", []string{
			"`swarm.sh board-pr start <name>`", "`status: active`",
			"Run `swarm.sh wait-pr --head \"$(git -C <worktree> rev-parse HEAD)\" <url>` in the background, with `<worktree>` the path `board-pr start` printed",
			nextDocsHead,
			"`swarm.sh merge --board <url>` when `swarm.sh config merge` prints `agent` or `swarm.sh grants <url>` lists `merge`",
			"Otherwise hand the PR to the user: the `epics` grant lets you set the epics active, not merge the PR",
			"If merge refuses, stop and tell the user", "On that line, finish the edit first", "Then run the `board-pr open` line once more",
			"When it says the PR on the branch has merged or closed, or that the worktree changes nothing, run `swarm.sh board-pr done <name>`",
			"On any other failure, stop and tell the user what it printed", "whether its epics are still drafts or the merge has made them active",
			"the user says not yet by leaving the PR unmerged: `next` names no new stage PR while it is open",
			"An epic leaves the stage when its `stage:` or `hld:` is dropped",
			"With a URL, under `merge = agent` or a `merge` grant, run `swarm.sh wait-pr --head \"$(git -C ../<repo>-wt/_board-<name> rev-parse HEAD)\" <url>` in the background, with `../<repo>-wt/_board-<name>` the worktree `board-pr start` made, wait for it, and land it with `swarm.sh merge --board <url>` when it exits 0",
		}},
		{nextDocsSwarm, nextDocsArm + "release`:", []string{
			"Run `swarm.sh wait-pr --head <head> <PR URL>` in the background and wait for it, with `<head>` the `git rev-parse HEAD` of the release worktree you pushed from, or, for a `release/v<new>` PR that was already open, the head it reports (`gh pr view <PR URL> --json headRefOid -q .headRefOid`)",
			nextDocsHead,
			"they never finished, or the PR's head is not the one you named: tell the user what it printed and stop",
		}},
		{nextDocsSwarm, nextDocsArm + "escalated <slug>`:", []string{
			"swarm.sh reset <slug> <reason>", "swarm.sh drop <slug> <reason>", "not a stop", "tell the user",
			"swarm.sh reset <slug> <reason> && git pull --ff-only", "Waiting on you", "(its block starts **Impossible.**)",
			"its block starts **Held (<cause>).**", "Lifting a hold is not the story's one reset",
		}},
		{nextDocsSwarm, nextDocsArm + "idle: <story> waits on <dep> but shares no touches part with it and needs nothing from it`", []string{
			"set the story's `status: ready` in the same edit",
		}},
		{nextDocsSwarm, nextDocsArm + "idle: \"<project>\"`", []string{"swarm.sh log-finding --filed --reviewer lead <kind> <PR>"}},
		{nextDocsSwarm, "   " + nextDocsIdle, nil},
		{nextDocsLead, nextDocsIdle, nil},
		{nextDocsSwarm, "1. Run `swarm.sh reconcile`", []string{
			"After the front lines may come a `took-over: this session took the lead at <time> from the session with pid <pid>, which is still open; it no longer leads, and closing it is yours when you like` line, once for each takeover: tell the user the old session is still open and that closing it is theirs, and run nothing for it.",
			"A `superseded: another lead took over at <time>, exit: end this session` line in place of ",
			"end this session's loop (ScheduleWakeup with `stop`, or CronDelete its job), start no agent and no `swarm.sh wait --lead`, run nothing else and end the turn.",
		}},
	} {
		text, ok := nextDocsArmText(t, tc.file, tc.arm)
		if !ok {
			t.Errorf("%s has no item %q", tc.file, tc.arm)
			continue
		}
		for _, p := range tc.phrases {
			if !strings.Contains(text, p) {
				t.Errorf("%s's item %q lacks %q", tc.file, tc.arm, p)
			}
		}
	}
}

// If next can print a step that commands/swarm.md has no arm for, the lead's loop cannot act on it: this
// goes red, naming the step. The steps are the first word of each want of next's step and release tests,
// which between them print every one.
func TestNextDocsEveryStepHasAnArm(t *testing.T) {
	steps := map[string]bool{}
	for _, file := range []string{"step", "release"} {
		path := filepath.Join("internal", "next", "testdata", file, "expected.tsv")
		b, err := os.ReadFile(filepath.Join(tellRepo(t), path))
		tellMust(t, err)
		for _, row := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
			f := strings.Split(row, "\t")
			if len(f) <= nextDocsLines {
				t.Fatalf("%s: %q has no field %d", path, row, nextDocsLines+1)
			}
			lines, err := strconv.Unquote(`"` + f[nextDocsLines] + `"`)
			tellMust(t, err)
			step, _, _ := strings.Cut(lines, "\n")
			step, _, _ = strings.Cut(step, " ")
			if step != "" {
				steps[step] = true
			}
		}
	}
	for _, want := range []string{"fix-main", "no-agent", "wait", "collect", "conduct", "resume", "story", "stage",
		"plan-epic", "plan-hld", "hld", "escalated", "release", "retro", "gate", "done"} {
		if !steps[want] {
			t.Errorf("no want of next's tests prints the step %s", want)
		}
	}
	for step := range steps {
		_, bare := nextDocsArmText(t, nextDocsSwarm, nextDocsArm+step+"`")
		_, named := nextDocsArmText(t, nextDocsSwarm, nextDocsArm+step+" ")
		if !bare && !named {
			t.Errorf("%s has no arm for the step %s", nextDocsSwarm, step)
		}
	}
}
