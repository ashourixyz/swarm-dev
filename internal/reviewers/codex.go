package reviewers

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// CodexInput is what the merged-without-codex block reads: events.tsv and outcomes' rows, and no
// gh call.
type CodexInput struct {
	Events []byte              // events.tsv's bytes, nil when it does not exist
	Rows   []map[string]string // outcomes' rows the section keeps: each with a PR, and with --epic the epic's alone
	Since  string              // the window's first local day, YYYY-MM-DD
	Until  string              // its last
}

// codexHeading is the block's heading line, as flow_reviewers.py prints it.
const codexHeading = "merged_without_codex\tpr\tmerged\trounds"

// codexFields is the number of columns a 5-field events.tsv line has: time, event, agent, pane,
// outcome.
const codexFields = 5

// codexDayLayout is a local day as the window holds it.
const codexDayLayout = time.DateOnly

// codexPyError is an error whose text is Python's own.
type codexPyError string

func (e codexPyError) Error() string { return string(e) }

// codexOverflow is the OverflowError Python's astimezone() raises when a merge's local day falls
// outside years 1..9999.
const codexOverflow codexPyError = "date value out of range"

// codexDate is the regexp strptime(s, "%Y-%m-%d") matches s against from its start: Python's \d is
// any decimal digit, and its alternatives are tried in this order. What follows the match is
// "unconverted data", which strptime refuses.
var codexDate = regexp.MustCompile(`^(\p{Nd}\p{Nd}\p{Nd}\p{Nd})-(1[0-2]|0[1-9]|[1-9])-(3[01]|[12]\p{Nd}|0[1-9]|[1-9]| [1-9])`)

// codexRun is one codex-review run of a story: when its line was written and how it ended.
type codexRun struct {
	at  time.Time
	how string
}

// CodexBlock is flow_reviewers.py's merged-without-codex block, as it prints it with its blank line
// before: each story PR merged in the window (by its merge's local day) whose every codex-review run
// on its story, from the start of the PR's first build to its merge, ended without codex reviewing,
// with how each ended, sorted by day and slug; none when there is no such PR. It fails with Python's
// text where a merge's local day is outside years 1..9999.
func CodexBlock(in CodexInput) (string, error) {
	runs := codexRuns(in.Events)
	urls := map[string]string{} // the first URL each PR was written as
	merged := map[string]map[string]string{}
	var order []string // the merged PRs, by their first merged row
	for _, r := range in.Rows {
		k := report.PRKey(r["pr"])
		if _, ok := urls[k]; !ok {
			urls[k] = r["pr"]
		}
		if r["merged_at"] == "" {
			continue
		}
		if _, ok := merged[k]; !ok {
			order = append(order, k)
		}
		merged[k] = r // the last merged row of the PR, as Python's dict keeps it
	}
	var lines [][]string
	for _, k := range order {
		line, err := codexLine(in, k, merged[k], urls[k], runs)
		if err != nil {
			return "", err
		}
		if line != nil {
			lines = append(lines, line)
		}
	}
	slices.SortStableFunc(lines, func(a, b []string) int {
		if c := strings.Compare(a[2], b[2]); c != 0 {
			return c
		}
		return strings.Compare(a[0], b[0])
	})
	body := "none"
	if lines != nil {
		joined := make([]string, len(lines))
		for i, l := range lines {
			joined[i] = strings.Join(l, "\t")
		}
		body = strings.Join(joined, "\n")
	}
	return "\n" + codexHeading + "\n" + body + "\n", nil
}

// codexLine is the block's line for one merged PR, its slug, URL, merge day and how its runs ended,
// or nil when its merge is outside the window, it had no run or codex reviewed one.
func codexLine(in CodexInput, key string, r map[string]string, url string, runs map[string][]codexRun) ([]string, error) {
	at, ok := report.MergeTime(r["merged_at"])
	if !ok {
		return nil, nil
	}
	var start time.Time // the PR's first build's start, zero when none parses
	for _, x := range in.Rows {
		if report.PRKey(x["pr"]) != key {
			continue
		}
		if t, ok := codexBuildStart(x); ok && (start.IsZero() || t.Before(start)) {
			start = t
		}
	}
	var ended []string
	for _, run := range runs[r["slug"]] {
		if !run.at.After(at) && (start.IsZero() || !run.at.Before(start)) {
			ended = append(ended, run.how)
		}
	}
	local := at.In(time.Local)
	if y := local.Year(); y < 1 || y > 9999 {
		return nil, codexOverflow
	}
	day := report.LocalDay(at).Format(codexDayLayout)
	if day < in.Since || day > in.Until || ended == nil || slices.Contains(ended, "reviewed") {
		return nil, nil
	}
	return []string{r["slug"], url, day, strings.Join(ended, ",")}, nil
}

// codexRuns reads events.tsv's 5-field lines, as open(errors="ignore") reads them, into the codex-review
// runs of each story. A codex-review line that says codex= is its slug='s run, ended as codex= says.
// A line from before it did is the run of the slug a codex-<story> line left pending on the same pane
// (a reap "timed out after", an incident "codex-limit:" or "codex-unreachable", each with slug=),
// ended in the fallback when the line is ok, else skipped. Either way the line clears its pane's
// pending slug, and a run with no slug or no time that parses names no story.
func codexRuns(events []byte) map[string][]codexRun {
	runs := map[string][]codexRun{}
	pending := map[string]string{} // pane -> slug
	for _, line := range pytext.Lines(pytext.Text(events, pytext.DecodeIgnore)) {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != codexFields {
			continue
		}
		what, kv := eventsoutcome.Outcome(f), eventsoutcome.Fields(f)
		switch {
		case strings.HasPrefix(f[2], "codex-") && kv["slug"] != "" && codexPends(f[1], what):
			pending[f[3]] = kv["slug"]
		case f[1] == "codex-review":
			slug := kv["slug"]
			how, said := kv["codex"]
			if !said {
				slug, how = pending[f[3]], "skipped"
				if what == "ok" {
					how = "fallback"
				}
			}
			delete(pending, f[3])
			if at, ok := report.MergeTime(f[0]); ok && slug != "" {
				runs[slug] = append(runs[slug], codexRun{at, how})
			}
		}
	}
	return runs
}

// codexPends reports whether a codex-<story> line of this event and outcome leaves its slug pending
// on its pane, for the codex-review line after it.
func codexPends(event, what string) bool {
	switch event {
	case "reap":
		return strings.HasPrefix(what, "timed out after")
	case "incident":
		return strings.HasPrefix(what, "codex-limit:") || what == "codex-unreachable"
	}
	return false
}

// codexBuildStart is when a build began, as outcomes places it: its started time, else its date's
// local midnight (strptime(date, "%Y-%m-%d").astimezone()); false when neither reads. A midnight that
// astimezone() cannot place fails there with a ValueError, which Python reads as no start: its probes
// a day to either side meet years 0 and 10000 before the instant can, so its OverflowError never comes.
func codexBuildStart(r map[string]string) (time.Time, bool) {
	if t, ok := report.MergeTime(r["started"]); ok {
		return t, true
	}
	d := r["date"]
	m := codexDate.FindStringSubmatch(d)
	if m == nil || len(m[0]) != len(d) {
		return time.Time{}, false
	}
	iso := fmt.Sprintf("%04d-%02d-%02d", codexNumber(m[1]), codexNumber(m[2]), codexNumber(m[3]))
	naive, ok := pyfmt.FromISO(iso)
	if !ok {
		return time.Time{}, false
	}
	at, err := pyfmt.Astimezone(naive)
	if err != nil {
		return time.Time{}, false
	}
	return at, true
}

// codexNumber is int() of a run of decimal digits, of any script, with an optional leading space.
func codexNumber(s string) int {
	n := 0
	for _, r := range strings.TrimLeft(s, " ") {
		n = n*10 + codexDigit(r)
	}
	return n
}

// codexDigit is a decimal digit's value. Unicode places each script's digits 0 to 9 in a row, so a
// digit's value is its distance from the first digit of its range, modulo 10.
func codexDigit(r rune) int {
	for _, rg := range unicode.Nd.R16 {
		if lo, hi := rune(rg.Lo), rune(rg.Hi); r >= lo && r <= hi {
			return int(r-lo) % 10
		}
	}
	for _, rg := range unicode.Nd.R32 {
		if lo, hi := rune(rg.Lo), rune(rg.Hi); r >= lo && r <= hi {
			return int(r-lo) % 10
		}
	}
	return 0
}
