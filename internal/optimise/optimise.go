// Package optimise holds swarm.sh optimise's rules: what in a repo slows the swarm down, read from what
// the swarm already records, each finding with its evidence and the fix it suggests, worst first. It
// starts no process and reads no file: cmd/swarm/optimise.go reads the records and gh through the
// adapters and passes them in an Input.
package optimise

import (
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The kinds of finding, in the words each line starts with.
const (
	KindCI       = "ci"
	KindClash    = "clashes"
	KindHold     = "holds"
	KindLocal    = "local tests"
	KindSettings = "settings"
	KindTestCap  = "test cap"
	KindTidy     = "tidy"
)

// WindowDays is how far back optimise reads the swarm's own records (holds and test runs), as flow's
// default window.
const WindowDays = 30

// Blocking is the cost of a finding that stops work outright, such as a required check the merge queue
// never gets: it ranks above any finding measured in minutes.
var Blocking = math.Inf(1)

// Finding is one thing that slows the swarm, with its evidence and its fix.
type Finding struct {
	Kind    string
	Cost    float64  // minutes it cost in the window, for the ranking only; Blocking stops work outright
	What    string   // the finding and the numbers behind it
	Fix     string   // what to change; "" for a row that only reports, which --file cannot file
	Title   string   // the title of the later story --file writes for it
	Touches []string // the files the fix would change, where the finding names them
}

// Input is everything the rules read: the records and gh's answers, read by cmd/swarm.
type Input struct {
	Now      time.Time
	Events   []byte // .swarm/events.tsv
	TestRuns []byte // .swarm/test-runs.tsv
	// TestWaits is .swarm/test-waits.tsv: how long each make test run waited for a slot under the cap.
	TestWaits []byte
	// TestCap is ~/.swarm/test-cap as it stands.
	TestCap  TestCap
	Settings map[string]string // the project's settings, as swarm.sh config shows them
	CI       CI
	// RootFiles is the names of the files in the project's root, which tell a bare file name in a hold
	// reason (Makefile) from a word.
	RootFiles []string
	// LastCommits is the time of the last commit of each PR HoldCases names, by URL; a PR gh could not
	// read is missing.
	LastCommits map[string]time.Time
	// TidyCandidates is how many panes and worktrees swarm.sh tidy lists to tidy (TidyCandidates), read
	// only when TidyDue says a tidy is overdue; 0 when it was not read.
	TidyCandidates int
	// Notes is the counts of the lead's notes on swarm-dev, by verdict (notesFindings).
	Notes Notes
	// LeadWork and AgentWork are what the session logs show of the lead's work and the agents' in the
	// window (SessionWork, summed): the lead's are its own sessions, the agents' those agents.tsv names.
	LeadWork, AgentWork Work
}

// Findings returns every finding the input shows, worst first: by cost, then by kind and text so the
// order is stable.
func Findings(in Input) []Finding {
	since := in.Now.Add(-WindowDays * 24 * time.Hour)
	ev := parseEvents(in.Events)
	runs := parseTestRuns(in.TestRuns, since)
	var out []Finding
	out = append(out, ciFindings(in.CI)...)
	roots := map[string]bool{}
	for _, f := range in.RootFiles {
		roots[f] = true
	}
	out = append(out, clashFindings(ev, since, roots)...)
	out = append(out, holdFindings(ev, since, in.LastCommits)...)
	out = append(out, localFindings(runs, in.CI)...)
	out = append(out, settingFindings(in.Settings, runs, in.CI)...)
	out = append(out, stackFindings(in.Settings, ev, since)...)
	out = append(out, testCapFindings(in.TestCap, in.TestWaits, in.TestRuns, in.Now)...)
	out = append(out, tidyMinutesFinding(in.Settings["tidy_minutes"], ev, in.Now)...)
	out = append(out, tidyFindings(ev, in)...)
	out = append(out, notesFindings(in.Notes)...)
	out = append(out, leadShareFindings(in.LeadWork, in.AgentWork)...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Cost != out[j].Cost {
			return out[i].Cost > out[j].Cost
		}
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].What < out[j].What
	})
	return out
}

// Line is finding f as optimise prints it, numbered n: `<n>. <kind>: <what>. Fix: <fix>.`, or
// `<n>. <kind>: <what>.` for a row with no fix, which only reports.
func Line(n int, f Finding) string {
	line := strconv.Itoa(n) + ". " + f.Kind + ": " + f.What + "."
	if f.Fix == "" {
		return line
	}
	return line + " Fix: " + f.Fix + "."
}

// slugMax is the longest slug Story makes, cut at a word.
const slugMax = 48

// Slug is the story slug for a title: lower case, each run of other characters one -, cut at a word
// to at most slugMax characters.
func Slug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.TrimRight(b.String(), "-")
	if len(s) > slugMax {
		s = s[:slugMax]
		if i := strings.LastIndexByte(s, '-'); i > 0 {
			s = s[:i]
		}
	}
	return s
}

// Story is the later story --file writes for f, found on day (YYYY-MM-DD). It is never ready: the lead
// reads it and sets it ready.
func Story(f Finding, day string) string {
	return "---\nkind: code\nstatus: later\ndepends_on: []\ntouches: [" + strings.Join(f.Touches, ", ") + "]\n---\n\n" +
		"# " + f.Title + "\n\n" +
		"`swarm.sh optimise` found this on " + day + " (" + f.Kind + "): " + f.What + ".\n\n" +
		"The fix it suggests: " + f.Fix + ".\n\n" +
		"**Done when:**\n- A test that fails without the fix covers it (proved on a worktree copy, as AGENTS.md says).\n" +
		"- The PR body gives this finding's numbers from `swarm.sh optimise` before the fix; a later run counts no new case of it after the fix merged.\n"
}

// round rounds minutes to a whole number, for the lines.
func round(f float64) string {
	return strconv.Itoa(int(math.Round(f)))
}

// count is n and the word for that many: one for 1, many for any other number.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// median is the median of xs, which it sorts; 0 for none.
func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sort.Float64s(xs)
	n := len(xs)
	if n%2 == 1 {
		return xs[n/2]
	}
	return (xs[n/2-1] + xs[n/2]) / 2
}

// p90 is the 90th percentile of xs by nearest rank, which it sorts; 0 for none.
func p90(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sort.Float64s(xs)
	return xs[int(math.Ceil(0.9*float64(len(xs))))-1]
}
