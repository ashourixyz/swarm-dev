package reviewloops

// lines.go is the lines review_loops reads before it builds a loop, as flow_review_loops.py:10-52
// and :144-151 read them: outcomes' rows, events.tsv's lines, agents.tsv's builder lines, each
// line's step-up and the lines by slug.

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// linesNotSpace is Python's \S in a str pattern: anything str.isspace() does not take, which is Go's
// unicode.IsSpace and ASCII's \x1c to \x1f.
const linesNotSpace = `[^\t\n\v\f\r \x1c-\x1f\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]`

// linesTime is the regular expression Python 3.14's strptime builds for "%Y-%m-%dT%H:%M:%SZ",
// anchored at both ends as strptime requires. Its \d is any Unicode decimal digit, and it ignores case,
// so a t or a z passes.
var linesTime = regexp.MustCompile(`(?i)^(\p{Nd}{4})-(1[0-2]|0[1-9]|[1-9])-(3[01]|[12]\p{Nd}|0[1-9]|[1-9]| [1-9])` +
	`T(2[0-3]|[01]\p{Nd}|\p{Nd}| \p{Nd}):([0-5]\p{Nd}|\p{Nd}):(6[01]|[0-5]\p{Nd}|\p{Nd})Z$`)

// linesReviewURL is review_url's ok \((\S+/pull/\d+)\), as fullmatch reads it.
var linesReviewURL = regexp.MustCompile(`^ok \((` + linesNotSpace + `+/pull/\p{Nd}+)\)$`)

// linesHandedURL is handed's [^\s()]+/pull/\d+: each PR a review line hands over.
var linesHandedURL = regexp.MustCompile(`[^\t\n\v\f\r \x1c-\x1f\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}()]+/pull/\p{Nd}+`)

// linesClosedBut is step_up's 's (\S+) builder is closed, but (?:the (\S+) builder)?, as re.search
// finds it: a step-up that failed after it closed its builder.
var linesClosedBut = regexp.MustCompile(`'s (` + linesNotSpace + `+) builder is closed, but (?:the (` + linesNotSpace + `+) builder)?`)

// The commands and words the lines read.
const (
	linesReview      = "review"
	linesFinished    = "review-finished"
	linesFindings    = "tell:findings"
	linesEscalate    = "escalate"
	linesAgent       = "agent"
	linesVerdict     = "verdict"
	linesHandedStart = "ok ("
	linesPullPart    = "/pull/"
	linesPartway     = "step-up failed partway"
	linesFindingsWhy = "findings" // the trigger of a findings tell's failed step-up
	linesUnknown     = "?"        // a step-up's part the line does not name
	linesOK          = "ok"
	linesFailed      = "failed"
	linesMergedState = "MERGED"
)

// events.tsv's columns: the time, the command, its target, the pane and the outcome.
const (
	linesColTime   = 0
	linesColCmd    = 1
	linesColTarget = 2
	linesEvFields  = 5
)

// agents.tsv's columns, as outcomes reads a line of exactly linesAgFields: the role, the agent and the model.
const (
	linesColRole  = 1
	linesColName  = 2
	linesColModel = 4
	linesAgFields = 7
)

// linesStartCmds are the commands whose targets name a story's agent, for an agent line's cut name.
var linesStartCmds = []string{"story", "review-agent", linesFindings}

// linesLoopCmds is loop_cmds: the commands a loop reads, of which the first three put a loop in the window.
var linesLoopCmds = []string{"review-agent", linesFindings, linesEscalate, "escalated", linesReview, "merge", "story", linesAgent, "decline-only", linesFinished}

// linesWindowCmds is loop_cmds[:3].
var linesWindowCmds = linesLoopCmds[:3]

// Step is a step-up as step_up gives it: its trigger, the model it left, the model it went to, and ok or
// failed. A part the line does not name is "?".
type Step struct {
	Trigger, From, To, Result string
}

// OK is whether the step-up went through, which moves the build to its To model.
func (s Step) OK() bool { return s.Result == linesOK }

// Line is one of a slug's lines: its time in UTC, its command and its outcome.
type Line struct {
	T        time.Time
	Cmd, Out string
}

// linesEvent is an evs item: a line's time, command, target and outcome.
type linesEvent struct {
	t                time.Time
	cmd, target, out string
}

// linesWhen is when(t): strptime's %Y-%m-%dT%H:%M:%SZ as a time in UTC, false where Python raises
// ValueError: no match, year 0, a day past its month's end, or a second of 60 or 61, which
// strptime's pattern takes and datetime refuses.
func linesWhen(s string) (time.Time, bool) {
	m := linesTime.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	var f [6]int
	for i := range f {
		n, err := pyfmt.Int(m[i+1])
		if err != nil {
			return time.Time{}, false
		}
		f[i] = n
	}
	year, month, day, sec := f[0], time.Month(f[1]), f[2], f[5]
	t := time.Date(year, month, day, f[3], f[4], sec, 0, time.UTC) // outcome-scan: ok the minute of a parsed time, not a file's column
	if year == 0 || t.Day() != day || t.Second() != sec {
		return time.Time{}, false
	}
	return t, true
}

// linesReviewOf is review_url: the PR a review line's ok (<url>) names, false for any other line.
func linesReviewOf(cmd, out string) (string, bool) {
	if cmd != linesReview {
		return "", false
	}
	m := linesReviewURL.FindStringSubmatch(out)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// linesHanded is handed: a review line once per PR it hands over, each as its story's (slugOf's slug
// for the PR, else the line's own target) with ok (<url>); any other line as it is.
func linesHanded(e linesEvent, slugOf map[string]string) []linesEvent {
	if e.cmd != linesReview || !strings.HasPrefix(e.out, linesHandedStart) {
		return []linesEvent{e}
	}
	urls := linesHandedURL.FindAllString(e.out, -1)
	if len(urls) == 0 {
		return []linesEvent{e}
	}
	out := make([]linesEvent, 0, len(urls))
	for _, u := range urls {
		target, ok := slugOf[report.PRKey(u)]
		if !ok {
			target = e.target
		}
		out = append(out, linesEvent{e.t, e.cmd, target, linesHandedStart + u + ")"})
	}
	return out
}

// linesEvents is evs: each events.tsv line of 5 fields or more whose time when reads, a
// review-finished line's outcome its verdict= alone, handed out per PR. It then adds each review
// line's PR to slugOf, as the line's target, a later line winning.
func linesEvents(events []string, slugOf map[string]string) []linesEvent {
	var evs []linesEvent
	for _, l := range events {
		f := strings.Split(strings.TrimRight(l, "\n"), "\t")
		if len(f) < linesEvFields {
			continue
		}
		t, ok := linesWhen(f[linesColTime])
		if !ok {
			continue
		}
		out := eventsoutcome.Outcome(f)
		if f[linesColCmd] == linesFinished {
			out = eventsoutcome.Fields(f)[linesVerdict]
		}
		evs = append(evs, linesHanded(linesEvent{t, f[linesColCmd], f[linesColTarget], out}, slugOf)...)
	}
	for _, e := range evs {
		if u, ok := linesReviewOf(e.cmd, e.out); ok {
			slugOf[report.PRKey(u)] = e.target
		}
	}
	return evs
}

// linesSpace is Python's str.isspace(), which str.split() splits on.
func linesSpace(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }

// linesStarted is started: each builder's models, from each agents.tsv line of exactly 7 fields
// whose role is one of roles (split on whitespace), in log order.
func linesStarted(agents []string, roles string) map[string][]string {
	builders := strings.FieldsFunc(roles, linesSpace)
	started := map[string][]string{}
	for _, l := range agents {
		f := strings.Split(strings.TrimRight(l, "\n"), "\t")
		if len(f) == linesAgFields && slices.Contains(builders, f[linesColRole]) {
			started[f[linesColName]] = append(started[f[linesColName]], f[linesColModel]) // outcome-scan: ok agents.tsv's model, not events.tsv's
		}
	}
	return started
}

// linesStepUp is step_up: an escalate line's ok (<trigger>: <from> -> <to>); a line that says its
// step-up failed partway, a findings tell's with the trigger findings and any other's with ?; or a
// step-up that failed after it closed its builder, naming the builder it closed and, when the line
// says it, the one that did not start. False for any other line, a step-up refused before it changed
// anything among them.
func linesStepUp(cmd, out string) (Step, bool) {
	if cmd == linesEscalate {
		if trigger, from, to, ok := report.StepUp(out); ok {
			return Step{trigger, from, to, linesOK}, true
		}
	}
	if strings.Contains(out, linesPartway) {
		trigger := linesUnknown
		if cmd == linesFindings {
			trigger = linesFindingsWhy
		}
		return Step{trigger, linesUnknown, linesUnknown, linesFailed}, true
	}
	m := linesClosedBut.FindStringSubmatch(out)
	if m == nil {
		return Step{}, false
	}
	to := m[2]
	if to == "" {
		to = linesUnknown
	}
	return Step{linesUnknown, m[1], to, linesFailed}, true
}

// linesRowsRead is what review_loops reads from outcomes' rows.
type linesRowsRead struct {
	epicOf map[string]string   // each slug's epic, a later row winning
	slugOf map[string]string   // each PR key's slug, a later row winning
	merged map[string]bool     // the PR keys merged: MERGED, or with a merged_at
	rowPRs map[string][]string // each slug's builds' PRs, one per row
}

// linesGet is r[k], or Python's KeyError, whose text is the key's repr.
func linesGet(r map[string]string, k string) (string, error) {
	v, ok := r[k]
	if !ok {
		return "", fmt.Errorf("%s", pyfmt.Repr(k))
	}
	return v, nil
}

// linesRows reads outcomes' rows as review_loops does, in its order: epic_of, slug_of, merged and
// row_prs. A row with no slug, epic or pr column fails with the KeyError the first read of it raises
// there; pr_state and merged_at may be missing.
func linesRows(rows []map[string]string) (linesRowsRead, error) {
	rd := linesRowsRead{map[string]string{}, map[string]string{}, map[string]bool{}, map[string][]string{}}
	for _, r := range rows {
		slug, err := linesGet(r, "slug")
		if err != nil {
			return rd, err
		}
		if rd.epicOf[slug], err = linesGet(r, "epic"); err != nil {
			return rd, err
		}
	}
	for _, r := range rows {
		pr, err := linesGet(r, "pr")
		if err != nil {
			return rd, err
		}
		if pr != "" {
			rd.slugOf[report.PRKey(pr)] = r["slug"]
		}
	}
	for _, r := range rows {
		if r["pr"] != "" && (r["pr_state"] == linesMergedState || r["merged_at"] != "") {
			rd.merged[report.PRKey(r["pr"])] = true
		}
		rd.rowPRs[r["slug"]] = append(rd.rowPRs[r["slug"]], r["pr"])
	}
	return rd, nil
}

// linesBySlug is by_slug: each slug's lines in log order, the slugs in the order their first line
// came. A line whose target is a PR goes to that PR's story (none when slugOf has none), an agent
// line to the story whose agent name it is (else its target), any other to its target. Only the
// commands linesLoopCmds names, and step-up lines, are kept.
func linesBySlug(evs []linesEvent, slugOf map[string]string) ([]string, map[string][]Line) {
	byName := map[string]string{}
	for _, e := range evs {
		if slices.Contains(linesStartCmds, e.cmd) {
			byName[report.AgentName(e.target)] = e.target
		}
	}
	var order []string
	by := map[string][]Line{}
	for _, e := range evs {
		slug := e.target
		switch {
		case strings.Contains(e.target, linesPullPart):
			slug = slugOf[report.PRKey(e.target)]
		case e.cmd == linesAgent:
			if s, ok := byName[e.target]; ok {
				slug = s
			}
		}
		if _, step := linesStepUp(e.cmd, e.out); slug == "" || !slices.Contains(linesLoopCmds, e.cmd) && !step {
			continue
		}
		if _, seen := by[slug]; !seen {
			order = append(order, slug)
		}
		by[slug] = append(by[slug], Line{e.t, e.cmd, e.out})
	}
	return order, by
}
