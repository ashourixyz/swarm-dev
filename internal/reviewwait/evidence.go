// Package reviewwait gives the stretches of one PR's review wait that each cause covers, read from
// events.tsv's explicit records only. It starts no process, touches no file and reads no clock: the
// caller hands it the log's bytes and the PR's merges of main. flow's review_wait section cuts the
// PR's review_wait pieces by these stretches, in the order Order gives.
package reviewwait

// evidence.go reads the causes:
//   - stacked: from the PR's `stacked <slug> ok (on <parents>)` line to the last of its parents'
//     merge lines, ok or merged elsewhere. A `; left <slug>: ...` part names a parent the build left
//     out. A stacked start that failed or was abandoned is none, and the slug's next build ends it.
//   - rounds: from a review agent's start to its round's end, a review-finished line or the
//     line that hands its findings to the builder (reviewloops.FindingsEnd, which review_loops closes
//     a round on too, or a tell:findings herdr sent, which findings_told counts as delivered). A
//     round with stop evidence and no end runs to that evidence.
//   - stopped: from explicit stop evidence to the next review agent start, round end or hand-off. The
//     evidence is a review pane's pane-closed line in an open round, or an ok tell:nudge or tell:resume
//     to the review agent at any time. The close of a retired pane (review-<slug>-done) is none: two
//     review agents of one name never run at once, so a pane closed while a new one runs is retired.
//   - merges: from each merge of main into the branch to the next review agent start or hand-off.
//     The CI a merge-in starts is inside these minutes, since TimeInState counts only the head's checks
//     as CI.
//   - quiet: a start with no end and no stop evidence before the next start or the hand-off. A silent
//     agent is no stop, so these minutes are never stopped and never rounds.
//
// The point a PR first needed the base is logged nowhere, so it is no cause.

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/outcomesjoin"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/reviewloops"
)

// Cause is what a stretch of review wait waited on.
type Cause string

// The causes, as the section names them.
const (
	Stopped Cause = "stopped"
	Rounds  Cause = "rounds"
	Stacked Cause = "stacked"
	Merges  Cause = "merges"
	Quiet   Cause = "quiet"
)

// evidenceOrder is which cause takes a minute two causes cover: the first one listed. The section's
// own remainders (not logged, merge-ins unread, other) come after quiet.
var evidenceOrder = [...]Cause{Stopped, Rounds, Stacked, Merges, Quiet}

// Order is the causes in the order the section passes to the allocator, a fresh copy each call.
func Order() []Cause { return slices.Clone(evidenceOrder[:]) }

// Stretch is one stretch of a cause. Open means no line ends it: it runs on to the end of the PR's
// review wait, where the section cuts it, and To is the zero time.
type Stretch struct {
	Cause    Cause
	From, To time.Time
	Open     bool
}

// Input is what Evidence reads: events.tsv's bytes, the story's slug and its PR's URL, the commit
// times of the PR's merges of main into its branch, and the board's story slugs. The story lines
// events.tsv logs add to Stories, so a tell to a name that some story's agent runs under is never a
// stop. Since is the end of the slug's previous build, the merge or close of its PR: the slug's lines
// at or before it are that build's and are not read. The zero time, for a slug's first build, reads
// them all.
type Input struct {
	Events   []byte
	Slug, PR string
	MergeIns []time.Time
	Stories  []string
	Since    time.Time
}

// Result is the PR's stretches, sorted by start and then by Order, and whether its stops were
// logged. Pane closes are logged from v0.30.1 (internal/sections/flow_panes.go), so before that a
// stopped agent cannot be told from a quiet one. StopsLogged is true only when every line of the
// slug that Evidence reads carries a version= of 0.30.1 or later. When it is false, the section
// shows the PR's quiet minutes as not logged, never as 0 stopped.
type Result struct {
	Stretches   []Stretch
	StopsLogged bool
}

// The events.tsv columns, commands, outcomes and fields Evidence reads.
const (
	evidenceColTime         = 0
	evidenceColCmd          = 1
	evidenceColTarget       = 2
	evidenceWidth           = 5
	evidenceStart           = "review-agent"
	evidenceStartNext       = "review-agent:next"
	evidenceFinished        = "review-finished"
	evidenceFindings        = "tell:findings"
	evidenceNudge           = "tell:nudge"
	evidenceResume          = "tell:resume"
	evidencePaneClosed      = "pane-closed"
	evidenceReview          = "review"
	evidenceMerge           = "merge"
	evidenceStacked         = "stacked"
	evidenceStory           = "story"
	evidenceClose           = "close"
	evidenceReset           = "reset"
	evidenceCmdSep          = ":" // a close or reset may carry a :<suffix>
	evidenceMergedElsewhere = "merged elsewhere"
	evidenceOK              = "ok"
	evidenceOKOpen          = "ok ("
	evidenceOKClose         = ")"
	evidenceAgentPrefix     = "review-" // a review agent's full name, before its slug
	evidenceRoleReview      = "review"  // a pane-closed line's role= for a review pane
	evidenceFieldRole       = "role"
	evidenceFieldSlug       = "slug"
	evidenceFieldVer        = "version"
)

// evidenceSentBrief is in a tell:findings outcome herdr sent but did not see taken up, which
// findings_told (bin/lib/agents.sh) counts as a delivered findings round.
const evidenceSentBrief = "herdr sent it the brief"

// evidenceLoggedFrom is the first release that logs a pane-closed line for each pane it closes.
var evidenceLoggedFrom = []int{0, 30, 1}

// evidenceRound is a review agent start's outcome that carries its round.
var evidenceRound = regexp.MustCompile(`^ok \(round [0-9]+\)$`)

// A retired agent's name, as bash's retire_agent renames it: its name cut to evidenceRetireCut
// characters then -done, or from the second retirement on, cut to evidenceRetireCutN then -done<n>
// for n from evidenceRetireFirstN to evidenceRetireLastN.
const (
	evidenceRetireSuffix = "-done"
	evidenceRetireCut    = 27
	evidenceRetireCutN   = 26
	evidenceRetireFirstN = 2
	evidenceRetireLastN  = 9
)

// evidenceParents is a stacked line's outcome: the parents it stacked on, space-separated, then the
// parents it left out, after a `; `.
var evidenceParents = regexp.MustCompile(`^ok \(on ([^;()]+?)(?:; .*)?\)$`)

// evidenceKind is what a line of the slug's is to the walk.
type evidenceKind int

const (
	evidenceNone    evidenceKind = iota
	evidenceIsStart              // a review agent started a round
	evidenceIsEnd                // a round ended: review-finished or tell:findings
	evidenceIsClose              // a review pane closed
	evidenceIsTell               // a nudge or resume told the review agent
	evidenceIsHand               // the PR was handed on: its review or merge line
)

// evidenceLine is one events.tsv line of five columns whose time parses.
type evidenceLine struct {
	t                    time.Time
	cmd, target, outcome string
	fields               map[string]string
}

// Evidence gives the PR's stretches of each cause and whether its stops were logged.
func Evidence(in Input) Result {
	lines := evidenceLines(in.Events)
	stories := map[string]bool{}
	for _, s := range in.Stories {
		stories[s] = true
	}
	for _, l := range lines {
		if l.cmd == evidenceStory && l.outcome == evidenceOK {
			stories[l.target] = true
		}
	}
	names := evidenceNamesOf(in.Slug, stories)
	w := evidenceWalk{}
	var marks []evidenceMark
	logged, seen := true, false
	for _, l := range lines {
		if !evidenceAfterSince(in, l) {
			continue
		}
		k := evidenceKindOf(in, names, l)
		if k == evidenceNone && !(l.cmd == evidenceStacked && l.target == in.Slug) {
			continue
		}
		seen = true
		logged = logged && evidenceLogged(l.fields[evidenceFieldVer])
		if k != evidenceNone {
			w.step(k, l.t)
			marks = append(marks, evidenceMark{k, l.t})
		}
	}
	w.finish()
	out := append(w.out, evidenceStackedStretches(in, lines)...)
	out = append(out, evidenceMergeStretches(in.MergeIns, marks)...)
	return Result{Stretches: evidenceSorted(out), StopsLogged: seen && logged}
}

// evidenceAfterSince is whether l is the PR's build's: after Since, or any line when Since is zero.
// The previous build's own last line, at Since, is that build's.
func evidenceAfterSince(in Input, l evidenceLine) bool {
	return in.Since.IsZero() || l.t.After(in.Since)
}

// evidenceLines is events.tsv's lines of five columns whose time parses, sorted by time, log order
// kept among equal times.
func evidenceLines(b []byte) []evidenceLine {
	var lines []evidenceLine
	for _, row := range outcomesjoin.EventRows(b) {
		if len(row) != evidenceWidth {
			continue
		}
		t, err := time.Parse(time.RFC3339, row[evidenceColTime])
		if err != nil {
			continue
		}
		lines = append(lines, evidenceLine{t, row[evidenceColCmd], row[evidenceColTarget],
			eventsoutcome.Outcome(row), eventsoutcome.Fields(row)})
	}
	slices.SortStableFunc(lines, func(a, b evidenceLine) int { return a.t.Compare(b.t) })
	return lines
}

// evidenceNames is the exact names of the slug's review agent that its lines match: the names a tell
// may give it, and the names its pane has once retired.
type evidenceNames struct {
	tell, retired map[string]bool
}

// evidenceNamesOf is the slug's review agent's names. A tell may name it in full, review-<slug>, or
// by the name it runs under, that cut to 32 characters (report.AgentName), as wait --lead resumes it.
// tell_agent cuts either to the name it runs under, so neither counts when another story's agent runs
// under that name: some story's builder (report.AgentName of its slug) or another story's review
// agent. The retired names come from the name it runs under, and never include it: a 25-character
// slug ending in -done runs under a name that its own retired form, cut, would equal.
func evidenceNamesOf(slug string, stories map[string]bool) evidenceNames {
	full := evidenceAgentPrefix + slug
	live := report.AgentName(full)
	shared := false
	for s := range stories {
		shared = shared || report.AgentName(s) == live || s != slug && report.AgentName(evidenceAgentPrefix+s) == live
	}
	n := evidenceNames{tell: map[string]bool{full: !shared, live: !shared}, retired: map[string]bool{}}
	n.retired[live[:min(len(live), evidenceRetireCut)]+evidenceRetireSuffix] = true
	for i := evidenceRetireFirstN; i <= evidenceRetireLastN; i++ {
		n.retired[live[:min(len(live), evidenceRetireCutN)]+evidenceRetireSuffix+strconv.Itoa(i)] = true
	}
	delete(n.retired, live)
	return n
}

// evidenceKindOf is what l is to the PR's walk. A review agent's lines match by their exact slug, a
// pane by its slug= and role= fields, unless its name is a retired one, and a tell by one of the
// agent's exact names (evidenceNamesOf).
func evidenceKindOf(in Input, names evidenceNames, l evidenceLine) evidenceKind {
	ok := l.outcome == evidenceOK
	switch {
	case (l.cmd == evidenceStart || l.cmd == evidenceStartNext) && l.target == in.Slug &&
		(ok || evidenceRound.MatchString(l.outcome)):
		return evidenceIsStart
	case l.target == in.Slug && (l.cmd == evidenceFinished && ok || reviewloops.FindingsEnd(l.cmd, l.outcome) ||
		l.cmd == evidenceFindings && strings.Contains(l.outcome, evidenceSentBrief)):
		return evidenceIsEnd
	case l.cmd == evidencePaneClosed && ok && l.fields[evidenceFieldRole] == evidenceRoleReview &&
		l.fields[evidenceFieldSlug] == in.Slug && !names.retired[l.target]:
		return evidenceIsClose
	case (l.cmd == evidenceNudge || l.cmd == evidenceResume) && ok && names.tell[l.target]:
		return evidenceIsTell
	case l.cmd == evidenceReview && l.target == in.Slug && evidenceNamesPR(l.outcome, in.PR):
		return evidenceIsHand
	case l.cmd == evidenceMerge && ok && (l.target == in.Slug || report.PRKey(l.target) == report.PRKey(in.PR)):
		return evidenceIsHand
	}
	return evidenceNone
}

// evidenceNamesPR is whether a review line's outcome hands on pr: `ok (<PR URLs>)` naming it, or a
// bare ok, logged before review lines named their PRs.
func evidenceNamesPR(outcome, pr string) bool {
	if outcome == evidenceOK {
		return true
	}
	inner, ok := strings.CutPrefix(outcome, evidenceOKOpen)
	if !ok {
		return false
	}
	inner, ok = strings.CutSuffix(inner, evidenceOKClose)
	return ok && slices.ContainsFunc(strings.Fields(inner), func(u string) bool {
		return report.PRKey(u) == report.PRKey(pr)
	})
}

// evidenceLogged is whether a line's version= is 0.30.1 or later. A missing or unreadable version
// is not logged.
func evidenceLogged(version string) bool {
	parts := strings.Split(version, ".")
	nums := make([]int, 0, len(evidenceLoggedFrom))
	for _, p := range parts[:min(len(parts), len(evidenceLoggedFrom))] {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return false
		}
		nums = append(nums, n)
	}
	return slices.Compare(nums, evidenceLoggedFrom) >= 0
}

// evidenceWalk is the walk over the slug's review lines that gives rounds, stopped and quiet.
type evidenceWalk struct {
	round, stop time.Time // the open round's start, and the open stopped stretch's
	inRound     bool
	stopped     bool
	out         []Stretch
}

// step is one line of the walk at t.
func (w *evidenceWalk) step(k evidenceKind, t time.Time) {
	switch k {
	case evidenceIsStart:
		w.closeRound(Quiet, t)
		w.closeStop(t)
		w.round, w.inRound = t, true
	case evidenceIsEnd:
		w.closeRound(Rounds, t)
		w.closeStop(t)
	case evidenceIsClose:
		if w.inRound {
			w.closeRound(Rounds, t)
			w.stop, w.stopped = t, true
		}
	case evidenceIsTell:
		w.closeRound(Rounds, t)
		if !w.stopped {
			w.stop, w.stopped = t, true
		}
	case evidenceIsHand:
		w.closeRound(Quiet, t)
		w.closeStop(t)
	}
}

// closeRound ends the open round at t as cause.
func (w *evidenceWalk) closeRound(cause Cause, t time.Time) {
	if w.inRound {
		w.out = append(w.out, Stretch{Cause: cause, From: w.round, To: t})
		w.inRound = false
	}
}

// closeStop ends the open stopped stretch at t.
func (w *evidenceWalk) closeStop(t time.Time) {
	if w.stopped {
		w.out = append(w.out, Stretch{Cause: Stopped, From: w.stop, To: t})
		w.stopped = false
	}
}

// finish leaves what is still open at the log's end open: a round as quiet, a stop as stopped.
func (w *evidenceWalk) finish() {
	if w.inRound {
		w.out = append(w.out, Stretch{Cause: Quiet, From: w.round, Open: true})
	}
	if w.stopped {
		w.out = append(w.out, Stretch{Cause: Stopped, From: w.stop, Open: true})
	}
}

// evidenceMark is a start or hand-off line's time, which ends a merges stretch.
type evidenceMark struct {
	kind evidenceKind
	t    time.Time
}

// evidenceMergeStretches is a merges stretch from each merge-in to the next review agent start or
// hand-off at or after it, open when none follows. One at the merge-in's own time gives a stretch of
// no length, which evidenceSorted drops.
func evidenceMergeStretches(mergeIns []time.Time, marks []evidenceMark) []Stretch {
	var out []Stretch
	for _, m := range mergeIns {
		s := Stretch{Cause: Merges, From: m, Open: true}
		for _, mk := range marks {
			if (mk.kind == evidenceIsStart || mk.kind == evidenceIsHand) && !mk.t.Before(m) {
				s.To, s.Open = mk.t, false
				break
			}
		}
		out = append(out, s)
	}
	return out
}

// evidenceStackedStretches is a stacked stretch from each `stacked <slug> ok (on <parents>)` line at or
// after Since to the last of its parents' first merge lines after it, open while a parent has not
// merged. A start that failed or was abandoned (evidenceStackBuild) gives none, and the slug's next
// build ends the stretch. A stacked line on the same parents inside the stretch before it adds none.
func evidenceStackedStretches(in Input, lines []evidenceLine) []Stretch {
	var out []Stretch
	last := ""
	for i, l := range lines {
		m := evidenceParents.FindStringSubmatch(l.outcome)
		if l.cmd != evidenceStacked || l.target != in.Slug || m == nil || !evidenceAfterSince(in, l) {
			continue
		}
		next, hasNext, kept := evidenceStackBuild(in.Slug, lines[i+1:])
		parents := strings.Fields(m[1])
		key := strings.Join(parents, " ")
		if !kept || len(out) > 0 && last == key && (out[len(out)-1].Open || l.t.Before(out[len(out)-1].To)) {
			continue
		}
		s := evidenceStackEnd(l.t, parents, lines[:i], lines[i+1:])
		if hasNext && (s.Open || next.Before(s.To)) {
			s.To, s.Open = next, false
		}
		out, last = append(out, s), key
	}
	return out
}

// evidenceStackBuild reads the slug's lines after its stacked line as internal/stacked's Parents
// reads them. The build counts once its ok story line follows, or while none has yet. A failed story
// line, a close or a reset (each with or without a `:` suffix) before it drops the build: kept is
// false, as that start failed or was abandoned. next is the slug's next ok story line after its own,
// the start of a later build, which ends the stretch.
func evidenceStackBuild(slug string, after []evidenceLine) (next time.Time, hasNext, kept bool) {
	started := false
	for _, e := range after {
		if e.target != slug {
			continue
		}
		cmd, _, _ := strings.Cut(e.cmd, evidenceCmdSep)
		ok := strings.HasPrefix(e.outcome, evidenceOK)
		switch {
		case e.cmd == evidenceStory && started && ok:
			return e.t, true, true
		case e.cmd == evidenceStory && ok:
			started = true
		case !started && (cmd == evidenceStory || cmd == evidenceClose || cmd == evidenceReset):
			return time.Time{}, false, false
		}
	}
	return time.Time{}, false, true
}

// evidenceStackEnd is the stacked stretch from t to the last parent's first merge line in after, ok or
// merged elsewhere (the parent merged by hand while swarm.sh merge waited), open when a parent has none.
// A parent already merged by the stacked line (evidenceStackMerged over before) waits for nothing.
func evidenceStackEnd(t time.Time, parents []string, before, after []evidenceLine) Stretch {
	s := Stretch{Cause: Stacked, From: t, To: t}
	for _, p := range parents {
		if evidenceStackMerged(p, before) {
			continue
		}
		i := slices.IndexFunc(after, func(e evidenceLine) bool { return evidenceIsMergeOf(e, p) })
		if i < 0 {
			return Stretch{Cause: Stacked, From: t, Open: true}
		}
		if after[i].t.After(s.To) {
			s.To = after[i].t
		}
	}
	return s
}

// evidenceIsMergeOf is whether e is parent's merge line: ok, or merged elsewhere.
func evidenceIsMergeOf(e evidenceLine, parent string) bool {
	return e.cmd == evidenceMerge && e.target == parent && (e.outcome == evidenceOK || e.outcome == evidenceMergedElsewhere)
}

// evidenceStackMerged is whether parent had merged by the end of before, the lines before a stacked
// line: its last merge line there comes after its last ok story line there. stack_start checks the
// parents' PRs before it logs the stacked line, so a parent can merge in between. A parent rebuilt
// since an earlier merge has a later story line, and has not merged.
func evidenceStackMerged(parent string, before []evidenceLine) bool {
	for i := len(before) - 1; i >= 0; i-- {
		e := before[i]
		switch {
		case evidenceIsMergeOf(e, parent):
			return true
		case e.cmd == evidenceStory && e.target == parent && strings.HasPrefix(e.outcome, evidenceOK):
			return false
		}
	}
	return false
}

// evidenceSorted drops the stretches with no length and sorts the rest by start, then by Order.
func evidenceSorted(in []Stretch) []Stretch {
	out := slices.DeleteFunc(in, func(s Stretch) bool { return !s.Open && !s.To.After(s.From) })
	slices.SortStableFunc(out, func(a, b Stretch) int {
		if c := a.From.Compare(b.From); c != 0 {
			return c
		}
		return slices.Index(evidenceOrder[:], a.Cause) - slices.Index(evidenceOrder[:], b.Cause)
	})
	return out
}
