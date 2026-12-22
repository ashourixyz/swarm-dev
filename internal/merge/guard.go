package merge

// guard.go is merge's read of a PR's files at the pinned head and its epic guard, rule for rule from
// bin/lib/merge.sh: pinned_files (GuardPinnedFiles), story_files (GuardStoryFiles), story_elsewhere
// (guardElsewhere), epic_guard (Guard), board_epics (guardBoardEpics) and unticketed_why (guardWhy).
// The binary's merge (cmd/swarm/merge.go) runs it.
//
// Each input from another package comes in as a func: the story's repo: value (internal/frontmatter),
// and epic_unticketed and stage_gate (internal/epicguard, with merge's reader behind them). A refusal
// goes back as the line merge_fail took, with no "merge: " before it, and a hold kind as a string.
// The PR's file list is held in memory for the run, so epic_guard's temp file (merge_pr's flist) and
// its refusal `cannot make a temp file for the files <url> changes` have no Go form.

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// guardFilesMode is the ci_gate mode pinned_files runs.
const guardFilesMode = "files-status"

// The setting values story_files reads.
const (
	guardMergeAgent = "agent"
	guardMergeHuman = "human"
	guardOn         = "on"
)

// guardEpicFile is a board epic's name under <board>/epics/: no subfolder, ending .md. README.md is
// not one.
var guardEpicFile = regexp.MustCompile(`^[^/]+\.md$`)

// guardEpicReadme is the one name under <board>/epics/ that is no epic.
const guardEpicReadme = "README.md"

// guardReadError is epic_unticketed's line for a file it could not read at one end of the PR.
var guardReadError = regexp.MustCompile(`(?s)^cannot read (.+) at the (base|head)$`)

// GuardPinnedCall is one pinned_files: the PR (its repo, number and changed-file count), the base and
// the pinned head the compare reads, the read's bound (BASE_MOVED_WAIT) and its words as given, which
// the cut's line names, and the seconds between reads (MERGE_READ_WAIT, as given).
type GuardPinnedCall struct {
	Repo, N         string
	Changed         int
	Base, Head      string
	Wait            time.Duration
	Limit, ReadWait string
}

// GuardPinnedFiles is pinned_files: the PR's files read as base...head at the pinned head, so a push
// after the pin cannot hide one, through files-status run in-process within c.Wait (gate's Context,
// when set, stops it sooner). On a read, ok and one "<status> <path>" a line, a renamed or removed
// file's old path too. On a failure, not ok and why: ci_gate's error line with its "error " off, or "the
// compare took over <limit>s" when the wait cut it. bash's "ci_gate exited <n> and said nothing" has no
// Go form: in-process, ci_gate prints an error line on every failure, and no binary can go missing.
func GuardPinnedFiles(c GuardPinnedCall, gate Deps) (out string, ok bool) {
	ctx, cancel := context.WithTimeout(cigateContext(gate), c.Wait)
	defer cancel()
	var buf bytes.Buffer
	gate.Stdout, gate.Context = &buf, ctx
	rc := CIGate(gate, []string{guardFilesMode, c.Repo, c.N, strconv.Itoa(c.Changed), c.Base, c.Head, c.ReadWait})
	out = originSubst(buf.String())
	if rc != 0 && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		out = "error the compare took over " + c.Limit + "s"
	}
	return strings.TrimPrefix(out, "error "), rc == 0
}

// GuardStory is one story_files, on the story route or --lead: the PR (its URL, pinned head, repo and
// changed-file count), the merge and lead_epics settings, whether the board is in the
// project's repo (BOARD_IN_REPO) and its path there (board_rel: "" at the root, else ending in /), the
// item in review's file ("" with none, as on --lead), the project's folder, and BASE_MOVED_WAIT as
// given, which the origin's no-answer line names. Its reads:
//   - Pinned is GuardPinnedFiles on the PR.
//   - Protected is protected_hold under merge = agent, given the read; a refusal stops story_files.
//   - StoryRepo is the repo: value of the item's file (fm <file> repo).
//   - Origin is OriginRepo for the project: the board's repo.
type GuardStory struct {
	URL, Head, Repo                string
	Changed                        int
	Merge, LeadEpics               string
	BoardInRepo                    bool
	BoardRel, Item, Project, Limit string
	Pinned                         func() (out string, ok bool)
	Protected                      func(ok bool, out string) (refusal, hold string)
	StoryRepo                      func(file string) string
	Origin                         func() (string, *OriginCause)
}

// GuardRead is one GuardPinnedFiles read, as the grant's protected hold takes it.
type GuardRead struct {
	OK  bool
	Out string
}

// GuardFiles is what story_files leaves: the paths Guard reads (none when it would read none), the
// read for the grant's protected hold (nil when it gets none), and a refusal with its hold kind.
type GuardFiles struct {
	Files         []string
	Grant         *GuardRead
	Refusal, Hold string
}

// GuardStoryFiles is story_files: the PR's files read once, at the pinned head, and only where a check
// reads them. Under merge = agent the protected hold reads them. The guard reads them when the board
// is in the repo, lead_epics is not on and the PR changes a file. Under merge = human the grant's
// protected hold takes the read, whatever merge_protected says: the grant lookup reads the paths as
// written, so only that hold sees Hooks/x.sh as hooks/x.sh, and with merge_protected = off it lifts
// none. A read the guard needs that failed refuses; with no path under the board's epics/, or a story
// whose PR is in another repo than the board's (guardElsewhere), the guard reads none.
func GuardStoryFiles(s GuardStory) GuardFiles {
	guard := s.BoardInRepo && s.LeadEpics != guardOn && s.Changed != 0
	grant := s.Merge == guardMergeHuman
	var r GuardFiles
	out, ok := "", true
	if s.Merge == guardMergeAgent || guard || grant {
		out, ok = s.Pinned()
	}
	if s.Merge == guardMergeAgent {
		if r.Refusal, r.Hold = s.Protected(ok, out); r.Refusal != "" {
			return r
		}
	}
	if grant {
		r.Grant = &GuardRead{OK: ok, Out: out}
	}
	switch {
	case !guard:
		return r
	case !ok:
		r.Refusal = "cannot tell whether " + s.URL + " sets an epic active with no ticket (its files at " +
			cutRunes(s.Head, shortSHA) + " could not be read: " + out + "), so it waits on the user's merge"
		return r
	}
	r.Files = guardPaths(out)
	if len(guardBoardEpics(r.Files, s.BoardRel)) == 0 {
		return r
	}
	skip, refusal := guardElsewhere(s)
	if skip || refusal != "" {
		r.Files = nil
	}
	r.Refusal = refusal
	return r
}

// guardPaths is `cut -d' ' -f2-` over pinned_files' lines: each line past its first space, a line with
// none whole.
func guardPaths(out string) []string {
	if out == "" {
		return nil
	}
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		if _, p, cut := strings.Cut(l, " "); cut {
			lines[i] = p
		}
	}
	return lines
}

// guardElsewhere is story_elsewhere: skip when the item in review names repo: another repo than the
// project's folder and the board's repo, as Origin names it, is not the PR's, matched in lower case,
// whose epics/ are then that repo's own. No item, or no such repo:, never skips, so a project whose
// origin is a fork never skips the guard. When the board's repo cannot be named, the refusal says why
// and what clears it.
func guardElsewhere(s GuardStory) (skip bool, refusal string) {
	if s.Item == "" {
		return false, ""
	}
	r := s.StoryRepo(s.Item)
	if r == "" || r == path.Base(s.Project) {
		return false, ""
	}
	own, cause := s.Origin()
	if cause == nil {
		return prHLDLower(s.Repo) != own, ""
	}
	why := cause.Words(s.Limit)
	if why != "" {
		why += "; run swarm.sh merge again"
	} else {
		why = s.Project + ", the board's repo, has no origin remote: add one (git remote add origin <its URL>) and run swarm.sh merge again, or merge it by hand"
	}
	return false, "cannot tell whether " + s.URL + ", whose story names repo " + r + ", is in the board's repo: " + why
}

// GuardCall is one epic_guard, on the story route, --board or --lead: the route's flag ("" on the
// story route), the PR's URL, base and pinned head, the board's path in the repo (board_rel), the
// days an agreed: date stays a ticket (AGREED_MAX_AGE), and every path the PR changes. Its reads, each
// over merge's reader for the PR, give what the reader printed and whether it succeeded:
//   - Unticketed is epic_unticketed on one epic path: nothing, or the slug of an epic that goes active
//     with no ticket, with a tab and a clause after it when a deleted epic's agreed: refused it.
//   - Stages is stage_gate over every changed epic: nothing, or its refusal.
type GuardCall struct {
	Only, URL, Base, Head string
	BoardRel              string
	AgreedMaxAge          int
	Files                 []string
	Unticketed            func(path string, changed []string) (string, bool)
	Stages                func(paths, changed []string) (string, bool)
}

// Guard is epic_guard: merge's refusal of a PR that sets an epic active with no ticket, or one above the
// stage the base allows, or "" for none. It asks Unticketed of one changed epic at a time, so a read
// error names the epic it was checking, then Stages once over them all. A read that fails refuses,
// whether or not it said why. Each line starts with the route's flag and ": " on --board and --lead.
func Guard(c GuardCall) string {
	list := guardBoardEpics(c.Files, c.BoardRel)
	if len(list) == 0 {
		return ""
	}
	pre := ""
	if c.Only != "" {
		pre = c.Only + ": "
	}
	for _, p := range list {
		s := strings.TrimSuffix(path.Base(p), ".md")
		fix := "; commit it as status: draft first, then run /swarm-dev:epic " + s
		why, ok := c.Unticketed(p, c.Files)
		why = originSubst(why)
		if !ok {
			return pre + guardWhy(cmp.Or(why, "cannot check "+p), c) + ", so whether " + c.URL + " sets " + s + " active with no ticket is unknown" + fix
		}
		if why == "" {
			continue
		}
		_, clause, _ := strings.Cut(why, "\t")
		return pre + c.URL + " sets " + s + " active with no ticket (agreed: within the last " + strconv.Itoa(c.AgreedMaxAge) +
			" days, parent:, hld: of an agreed HLD granting epics, or lead_epics = on)" + clause + fix
	}
	why, ok := c.Stages(list, c.Files)
	why = originSubst(why)
	if !ok {
		return pre + guardWhy(cmp.Or(why, "cannot check the stages"), c) + ", so whether " + c.URL + " sets an epic active above the stage " + c.Base + " allows is unknown"
	}
	if why != "" {
		return pre + why
	}
	return ""
}

// guardBoardEpics is board_epics: each path that is a board epic, <board>/epics/<slug>.md with no
// subfolder and not README.md, in the order given.
func guardBoardEpics(paths []string, boardRel string) []string {
	var list []string
	for _, p := range paths {
		s, under := strings.CutPrefix(p, boardRel+"epics/")
		if under && guardEpicFile.MatchString(s) && s != guardEpicReadme {
			list = append(list, p)
		}
	}
	return list
}

// guardWhy is unticketed_why: a reader's failure line as merge says it, a read error at the base or the
// head naming the ref gh read there, the base branch or the head's first 7 characters; any other line
// as it is.
func guardWhy(line string, c GuardCall) string {
	m := guardReadError.FindStringSubmatch(line)
	if m == nil {
		return line
	}
	ref := c.Base
	if m[2] != "base" {
		ref = cutRunes(c.Head, shortSHA)
	}
	return "gh cannot read " + m[1] + " at " + ref
}
