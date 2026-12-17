package merge

// merge's hold on a PR whose own merges of the base dropped base lines (#693), rule for rule from
// bin/lib/merge.sh's dropped_hold and dropped_note: what the PR's commit list, a read of its head and
// the dropped-lines check say, made into a pass, a hold, an unchecked hold or a refusal, each word for
// word, with the text the item in review records. Its three reads come in as funcs, so it starts no
// process. Nothing runs it yet: the dropped-switch story's _dropped-hold entry fills the reads, and bash's
// dropped_hold becomes glue that passes the outcome to protected_note and merge_fail.

import (
	"fmt"
	"regexp"
	"strings"
)

// droppedHoldCommitsMax is the most commits GitHub lists for one PR (pulls/<n>/commits), bash's
// PR_COMMITS_MAX: a list that long may leave merges out.
const droppedHoldCommitsMax = 250

// droppedHoldCut is the exit of a read its wait cut short, as bash's within gives it.
const droppedHoldCut = 142

const (
	droppedHoldNL        = "\n"
	droppedHoldDie       = "swarm: "                        // what starts a die line on the check's stderr
	droppedHoldWho       = "dropped-lines: "                // what starts the check's own why, dropped from it
	droppedHoldFields    = " \t"                            // what awk's default FS splits a line on
	droppedHoldBar       = "|"                              // what joins a record's entries
	droppedHoldBarStand  = "¦"                              // what stands in a record for a | of the text
	droppedHoldUncheck   = "dropped base lines unchecked: " // what starts an unchecked hold's record
	droppedHoldStoryFlag = "--story"                        // the check's flag for the story route's slug
)

var (
	// droppedHoldListLine is one line of the commit list: a commit's SHA and its count of parents.
	droppedHoldListLine = regexp.MustCompile(`^[0-9a-f]{40} [0-9]+$`)
	// droppedHoldSHA is a full head SHA, as gh pr view reads it.
	droppedHoldSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// droppedHoldFound is one of the check's dropped lines: `<sha7> <file>: <text>`.
	droppedHoldFound = regexp.MustCompile(`^[0-9a-f]{7} .+: `)
	// droppedHoldMovedRef is the check's line for a fetched refs/pull/<n>/head that is another commit.
	droppedHoldMovedRef = regexp.MustCompile(`\(refs/pull/[0-9]+/head\) is ([0-9a-f]{40}), not [0-9a-f]{40}: the PR moved`)
	// droppedHoldMovedList is the check's line for a head gh no longer lists among the PR's commits.
	droppedHoldMovedList = regexp.MustCompile(`^[0-9a-f]{40} is not among .+'s commits as gh lists them: the PR's head moved$`)
)

// DroppedHoldKind is what the hold makes of a PR. The zero value is DroppedHoldUnchecked, so an
// outcome nobody set holds the PR.
type DroppedHoldKind int

const (
	// DroppedHoldUnchecked holds the PR unchecked: its Text is the why.
	DroppedHoldUnchecked DroppedHoldKind = iota
	// DroppedHoldPass lets the merge go on.
	DroppedHoldPass
	// DroppedHoldHeld holds the PR for its dropped lines: its Text is what (their count and the first).
	DroppedHoldHeld
	// DroppedHoldRefuse refuses the PR for a new review, with no hold: its Text is the refusal.
	DroppedHoldRefuse
)

// DroppedHoldPR is the PR the hold reads, as merge_pr has it. Each field is text, put into the hold's
// words as given.
type DroppedHoldPR struct {
	Repo, N, Head, Base, URL string
	// Wait is the seconds each read may take (BASE_MOVED_WAIT), as the words name it.
	Wait string
	// Story is the slug on the story route, which the check gets with --story; "" off it.
	Story string
}

// DroppedHoldRun is what a run of the check gave: its stdout, its stderr and its exit.
type DroppedHoldRun struct {
	Stdout, Stderr string
	Exit           int
}

// DroppedHoldReads are the hold's three reads.
type DroppedHoldReads struct {
	// Commits lists the PR's commits, `<sha> <parent count>` a line, as gh_answer gives them: its stdout,
	// and on a failure its stderr after it, with the exit, droppedHoldCut when its wait cut it.
	Commits func() (string, int)
	// Head is the head gh pr view reads now, "" when that read failed.
	Head func() string
	// Check runs the dropped-lines check with args, dropped_lines' own: [--story <slug>] <owner/repo>
	// <n> <head> <base>.
	Check func(args []string) DroppedHoldRun
}

// DroppedHoldOutcome is the hold's answer.
type DroppedHoldOutcome struct {
	Kind DroppedHoldKind
	// Text is the hold's what, the unchecked hold's why or the refusal; "" for a pass.
	Text string
	// Note says the item in review records the outcome (dropped_note), as every one does but a refusal
	// and the pass of a list that is another head's.
	Note bool
	// Record is the text it records, each | made ¦, since the record joins its entries with " | ";
	// "" drops the record.
	Record string
}

// DroppedHold is dropped_hold's decision for pr through reads. A commit list its wait cut, that failed,
// that it cannot read or that reaches droppedHoldCommitsMax holds the PR unchecked. A list without the
// pinned head passes when the head read now gives another full SHA (the merge, pinned to the head,
// refuses it later) and otherwise holds it unchecked. A list with no commit of more than one parent
// passes with no check; one with a merge, an octopus too, passes or holds as the check says
// (droppedHoldChecked).
func DroppedHold(pr DroppedHoldPR, reads DroppedHoldReads) DroppedHoldOutcome {
	out, code := reads.Commits()
	out = strings.TrimRight(out, droppedHoldNL)
	if why := droppedHoldListWhy(pr, out, code); why != "" {
		return droppedHoldUnchecked(why)
	}
	lines := strings.Split(out, droppedHoldNL)
	if !droppedHoldListed(lines, pr.Head) {
		return droppedHoldNotListed(pr, strings.TrimRight(reads.Head(), droppedHoldNL))
	}
	if !droppedHoldMerges(lines) {
		return DroppedHoldOutcome{Kind: DroppedHoldPass, Note: true}
	}
	args := []string{pr.Repo, pr.N, pr.Head, pr.Base}
	if pr.Story != "" {
		args = append([]string{droppedHoldStoryFlag, pr.Story}, args...)
	}
	return droppedHoldChecked(pr, reads.Check(args))
}

// droppedHoldListWhy is why the commit list out, which exited code, cannot vouch for the PR, or "" when
// it can be read: cut by its wait, failed (naming its last line), empty or with a line that is not a
// SHA and a count, or droppedHoldCommitsMax lines or more.
func droppedHoldListWhy(pr DroppedHoldPR, out string, code int) string {
	if code == droppedHoldCut {
		return fmt.Sprintf("gh did not list %s's commits within %ss", pr.URL, pr.Wait)
	}
	if code != 0 {
		return fmt.Sprintf("gh cannot list %s's commits: %s", pr.URL, out[strings.LastIndex(out, droppedHoldNL)+1:])
	}
	lines := strings.Split(out, droppedHoldNL)
	for _, l := range lines {
		if !droppedHoldListLine.MatchString(l) {
			return fmt.Sprintf("gh listed %s's commits in a form merge cannot read", pr.URL)
		}
	}
	if len(lines) >= droppedHoldCommitsMax {
		return fmt.Sprintf("gh lists at most %d of a PR's commits and lists that many for %s, so not every merge in it can be read",
			droppedHoldCommitsMax, pr.URL)
	}
	return ""
}

// droppedHoldListed reports whether head is the SHA of one of the list's lines.
func droppedHoldListed(lines []string, head string) bool {
	for _, l := range lines {
		if sha, _, _ := strings.Cut(l, " "); sha == head {
			return true
		}
	}
	return false
}

// droppedHoldNotListed is the outcome for a list without the pinned head, given the head the PR reads
// now: a pass, recording nothing, when now is another full SHA, as the PR moved; else an unchecked
// hold, with " yet" after the head when the read gave any answer.
func droppedHoldNotListed(pr DroppedHoldPR, now string) DroppedHoldOutcome {
	if droppedHoldSHA.MatchString(now) && now != pr.Head {
		return DroppedHoldOutcome{Kind: DroppedHoldPass}
	}
	yet := ""
	if now != "" {
		yet = " yet"
	}
	return droppedHoldUnchecked(fmt.Sprintf("gh's list of %s's commits does not hold its head %s%s", pr.URL, droppedShort(pr.Head), yet))
}

// droppedHoldMerges reports whether a line's commit has more than one parent. The count is digits
// alone (droppedHoldListLine), and it is over one unless, past its leading zeros, it is none or 1.
func droppedHoldMerges(lines []string) bool {
	for _, l := range lines {
		_, count, _ := strings.Cut(l, " ")
		if c := strings.TrimLeft(count, "0"); c != "" && c != "1" {
			return true
		}
	}
	return false
}

// droppedHoldChecked is the outcome of the check's run: exit 0 passes; exit 1 with dropped lines holds,
// counting them and naming the first; a head that moved, by either of the check's two lines, is
// refused for a new review; any other end holds unchecked with its why (droppedHoldWhy).
func droppedHoldChecked(pr DroppedHoldPR, run DroppedHoldRun) DroppedHoldOutcome {
	if run.Exit == 0 {
		return DroppedHoldOutcome{Kind: DroppedHoldPass, Note: true}
	}
	if found := droppedHoldLines(run.Stdout); run.Exit == 1 && len(found) > 0 {
		_, first, _ := strings.Cut(found[0], " ")
		what := fmt.Sprintf("dropped base lines: %d, first %s", len(found), first)
		return DroppedHoldOutcome{Kind: DroppedHoldHeld, Text: what, Note: true, Record: droppedHoldBars(what)}
	}
	why := droppedHoldControls(strings.TrimPrefix(droppedHoldWhy(run), droppedHoldWho))
	if m := droppedHoldMovedRef.FindStringSubmatch(why); m != nil {
		return DroppedHoldOutcome{Kind: DroppedHoldRefuse, Text: fmt.Sprintf(
			"the head of %s on GitHub (refs/pull/%s/head) is %s, not %s, the head merge checked for dropped base lines: review the new head",
			pr.URL, pr.N, droppedShort(m[1]), droppedShort(pr.Head))}
	}
	if droppedHoldMovedList.MatchString(why) {
		return DroppedHoldOutcome{Kind: DroppedHoldRefuse, Text: fmt.Sprintf(
			"the head of %s moved off %s: gh no longer lists it among the PR's commits: review the new head", pr.URL, droppedShort(pr.Head))}
	}
	if why == "" {
		why = fmt.Sprintf("dropped-lines exited %d and said nothing", run.Exit)
	}
	if run.Exit == 1 {
		why = "dropped-lines exited 1 with no dropped line: " + why
	}
	return droppedHoldUnchecked(why)
}

// droppedHoldLines are the check's dropped lines on stdout, in order.
func droppedHoldLines(stdout string) []string {
	var found []string
	for l := range strings.SplitSeq(stdout, droppedHoldNL) {
		if droppedHoldFound.MatchString(l) {
			found = append(found, l)
		}
	}
	return found
}

// droppedHoldWhy is the check's why: what follows "swarm: " on its last die line, else its last line
// on stdout that holds more than blanks.
func droppedHoldWhy(run DroppedHoldRun) string {
	why := ""
	for l := range strings.SplitSeq(run.Stderr, droppedHoldNL) {
		if rest, ok := strings.CutPrefix(l, droppedHoldDie); ok {
			why = rest
		}
	}
	if why != "" {
		return why
	}
	for l := range strings.SplitSeq(run.Stdout, droppedHoldNL) {
		if strings.Trim(l, droppedHoldFields) != "" {
			why = l
		}
	}
	return why
}

// droppedHoldControls is s less each control byte (0x00 to 0x1f, and 0x7f), as tr -d drops them.
func droppedHoldControls(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 0x20 && c != 0x7f {
			b = append(b, c)
		}
	}
	return string(b)
}

// droppedHoldUnchecked is the unchecked hold for why, recorded with its prefix.
func droppedHoldUnchecked(why string) DroppedHoldOutcome {
	return DroppedHoldOutcome{Kind: DroppedHoldUnchecked, Text: why, Note: true, Record: droppedHoldBars(droppedHoldUncheck + why)}
}

// droppedHoldBars is s with each | made ¦, for the record (dropped_note).
func droppedHoldBars(s string) string {
	return strings.ReplaceAll(s, droppedHoldBar, droppedHoldBarStand)
}
