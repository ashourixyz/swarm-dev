package review

import (
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The events.tsv commands and outcomes Rounds reads, as bash's review_rounds awk named them.
const (
	roundsKept      = "kept"
	roundsClose     = "close"
	roundsClosePre  = "close:"
	roundsReset     = "reset"
	roundsDrop      = "drop"
	roundsReconcile = "reconcile"
	roundsReopened  = "ok (reopened)"
	roundsStory     = "story"
	roundsTell      = "tell"
	roundsTellFind  = "tell:findings"
	roundsEscalate  = "escalate"
	roundsRecheck   = "review-agent:recheck"
	roundsAgent     = "review-agent"
	roundsAgentNext = "review-agent:next"
	roundsOK        = "ok"
	roundsHerdrSent = "herdr sent it the brief"
	roundsFullDue   = "a full round is due"
)

// roundsStepUp is a findings step-up's outcome: escalate's `ok (findings-N: ...)`.
var roundsStepUp = regexp.MustCompile(`^ok \(findings-[0-9]+:`)

// The files beside a story's review under the project: the head its round started on, and the round's
// findings to fix, whose head: line names the head those findings were on.
const (
	roundsReviews  = ".swarm/reviews"
	roundsHeadExt  = ".head"
	roundsRoundExt = ".round.md"
	roundsHeadLine = "head: "
)

// Rounds is review_rounds <slug> (bin/lib/build.sh): the review round slug's PR is on, and the round
// the newest review start since the story's last build start began (0 with none), from events.
// The round is one more than the findings rounds since the story's last build start (its ok `story`
// line): an ok tell or findings tell, or one herdr sent the brief to; a findings step-up (escalate's
// `ok (findings-N: ...)`); and a review-agent:recheck refused with a full round due, once per round
// started (none counted since that start). An ok review-agent or review-agent:next line starts a
// review on the round it is then. A story start after a kept close (an ok kept line, then that
// close's own line) keeps both counts, until a later ok close, reset or drop line of the slug, or a
// reconcile that reopened it (its PR closed unmerged). Each outcome is read without its key=value
// tail. An events file that cannot be read gives 1 and 0.
func Rounds(st iface.Store, events, slug string) (round, started int) {
	data, err := st.ReadFile(events)
	if err != nil {
		return 1, 0
	}
	n, at, kept := 0, 0, 0 // kept: 2 after a kept line whose close line is still to come, 1 after it
	for l := range strings.SplitSeq(string(data), "\n") {
		row := strings.Split(l, "\t")
		if roundsCol(row, 2) != slug {
			continue
		}
		cmd, o := roundsCol(row, 1), eventsoutcome.Outcome(row)
		ok := strings.HasPrefix(o, roundsOK)
		closed := cmd == roundsClose || strings.HasPrefix(cmd, roundsClosePre)
		switch {
		case cmd == roundsKept && ok:
			kept = 2
			continue
		case closed && kept == 2:
			kept = 1
			continue
		case (closed || cmd == roundsReset || cmd == roundsDrop) && ok, cmd == roundsReconcile && o == roundsReopened:
			kept = 0
		case cmd == roundsStory && ok && kept == 0:
			n, at = 0, 0
		case roundsTold(cmd, o),
			cmd == roundsRecheck && strings.Contains(o, roundsFullDue) && at == n+1:
			n++
		case (cmd == roundsAgent || cmd == roundsAgentNext) && ok:
			at = n + 1
		}
	}
	return n + 1, at
}

// roundsTold reports whether an events.tsv line, its command cmd and its outcome o without the key=value
// tail, gave findings to a story's builder: an ok tell or findings tell, one herdr sent the brief to, or
// a findings step-up, whose new builder has them in its handover brief.
func roundsTold(cmd, o string) bool {
	return (cmd == roundsTell || cmd == roundsTellFind) && (o == roundsOK || strings.Contains(o, roundsHerdrSent)) ||
		cmd == roundsEscalate && roundsStepUp.MatchString(o)
}

// roundsCol is row's column i, "" past its end, as awk's $(i+1) is.
func roundsCol(row []string, i int) string {
	if i < len(row) {
		return row[i]
	}
	return ""
}

// Round is review_round <slug>: Rounds' round.
func Round(st iface.Store, events, slug string) int {
	round, _ := Rounds(st, events, slug)
	return round
}

// DeclineOnlyRound is decline_only_round <slug> <sha>: the round a decline-only reply ended, for
// mark_review's decline-only line. It is Rounds' started when a review started (started > 0), a
// findings round came after it (round > started) and the head that round started on is still sha, so
// the builder pushed nothing in reply to the findings: .swarm/reviews/<slug>.head under project holds
// sha, and so does the head: line of <slug>.round.md, the round's findings to fix, when that file has
// one (a wording recheck that passed moved .head to the fixed head and left .round.md at the head the
// findings were on). It is 0 otherwise, a .head that is not there and a .round.md that cannot be read
// included. It fails when .head is there and cannot be read.
func DeclineOnlyRound(st iface.Store, events, project, slug, sha string) (int, error) {
	round, started := Rounds(st, events, slug)
	base := project + "/" + roundsReviews + "/" + slug // bash's path, uncleaned
	if started <= 0 || round <= started {
		return 0, nil
	}
	if _, err := st.Stat(base + roundsHeadExt); err != nil {
		return 0, nil // bash's -e: no head file to compare
	}
	data, err := st.ReadFile(base + roundsHeadExt)
	if err != nil {
		return 0, err
	}
	if strings.TrimRight(string(data), "\n") != sha || !roundsFileOn(st, base+roundsRoundExt, sha) {
		return 0, nil
	}
	return started, nil
}

// roundsFileOn reports whether the round file at path is on sha: it has no head: line, or one that is
// `head: <sha>` whole. A file that cannot be read has no head: line.
func roundsFileOn(st iface.Store, path, sha string) bool {
	data, err := st.ReadFile(path)
	if err != nil {
		return true
	}
	headed := false
	for l := range strings.SplitSeq(string(data), "\n") {
		if l == roundsHeadLine+sha {
			return true
		}
		headed = headed || strings.HasPrefix(l, roundsHeadLine)
	}
	return !headed
}
