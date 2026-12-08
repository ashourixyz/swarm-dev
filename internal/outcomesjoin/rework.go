package outcomesjoin

// outcomes_join.py's rework column: which merged PRs it judges, the gh search over their days, the
// PRs a gh list at its limit cuts, and each row's value. Nothing runs it yet: until outcomes runs
// the binary's join, outcomes_join.py's copy decides.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// mergedState is the state gh gives a merged PR.
const mergedState = "MERGED"

// ghFailedLine is outcomes_join.py's stderr line when gh fails for rework's search.
const ghFailedLine = "rework: gh failed, so rework is left empty."

// findingsWidth is finding_rows' default width, which the rework read keeps.
const findingsWidth = 6

// escapedOutcome is the one findings.tsv outcome the rework read keeps.
const escapedOutcome = "escaped"

// lastYear is the last year a Python date holds: a search end past it raises OverflowError.
const lastYear = 9999

// The values of the rework column.
const (
	reworkedValue = "1"
	settledValue  = "0"
	unknownValue  = ""
)

// errRework starts every error Column gives: each is a point where outcomes_join.py raises.
var errRework = errors.New("outcomes_join: the rework column raises")

// Build is what the rework column reads of one outcomes row: Asked is the meta's asked (gh answered
// for the build's story), and PR, State and MergedAt are its PR's URL, state and mergedAt as pr_of
// gives them, "" for none.
type Build struct {
	Asked    bool
	PR       string
	State    string
	MergedAt string
}

// Rework reads what the rework column takes beyond the rows: gh, the gh cache MergedPRs keeps, and
// findings.tsv.
type Rework struct {
	GH       *report.GH
	Cache    ghcache.Cache
	Findings report.Findings
}

// judgedPRs is the merged PRs the column judges, by pr_key, in the order a Python dict built from
// builds holds them (a key's first place, its last mergedAt), with the key set.
type judgedPRs struct {
	keys   []string
	merged map[string]string
}

// Column is outcomes_join.py's rework column: one value per build, in builds' order, and the stderr
// lines it prints, without their newline, for the caller to print.
//
// It judges each merged build (Asked, a PR, state MERGED and a mergedAt) whose merge's local day is
// not before report.ReworkFrom(since); a mergedAt that does not parse is judged too. MergedPRs lists
// their repos' merged PRs from the first judged merge's day to ReworkDays + 1 after the last one's, in
// each mergedAt's own offset, as gh's dates are UTC. A judged PR gh did not list is kept with its
// mergedAt alone. report.ReworkOf over them and findings' escaped rows says which were reworked.
//
// A value is 1 once its PR was reworked and 0 once ReworkDays have passed with none (its local merge
// day before report.ReworkSettled). It is empty for an unmerged build, an earlier build on the same
// PR, a PR merged before since's window, a PR merged before the oldest of its repo's gh list at its
// limit, and every PR when gh fails, which prints ghFailedLine.
//
// It gives an error where outcomes_join.py raises: from MergedPRs, FindingRows or ReworkSettled, a
// search end past year 9999, or a merged build whose PR names no row's PR key.
func (r Rework) Column(builds []Build, since, findings string) ([]string, []string, error) {
	judged := judge(builds, since)
	merged, notes, err := r.search(builds, judged)
	ghFailed := merged == nil
	if err != nil {
		return nil, notes, err
	}
	if ghFailed {
		notes = append(notes, ghFailedLine)
		merged = &report.Merged{}
	}
	cut := cutPRs(judged, merged.Oldest)
	rows, err := r.Findings.FindingRows(findings, []string{escapedOutcome}, findingsWidth)
	if err != nil {
		return nil, notes, err
	}
	keys := map[string]bool{}
	for _, k := range judged.keys {
		keys[k] = true
	}
	reworked, skipped := report.ReworkOf(withJudged(merged.PRs, judged), rows, report.Judge{Keys: keys})
	if skipped != "" {
		notes = append(notes, skipped)
	}
	settled, err := report.ReworkSettled()
	if err != nil {
		return nil, notes, err
	}
	last := map[string]int{}
	for i, b := range builds {
		if b.PR != "" {
			last[report.PRKey(b.PR)] = i
		}
	}
	out := make([]string, len(builds))
	for i, b := range builds {
		mergedAt := ""
		if b.Asked && b.State == mergedState {
			mergedAt = b.MergedAt
		}
		when, ok := report.MergeTime(mergedAt)
		if !ok {
			continue
		}
		k := report.PRKey(b.PR)
		at, has := last[k]
		if !has {
			return nil, notes, fmt.Errorf("%w: KeyError: no row's PR has the key %q", errRework, k)
		}
		known := at == i && keys[k] && !cut[k] && !ghFailed
		switch {
		case known && reworked[k]:
			out[i] = reworkedValue
		case known && report.LocalDay(when).Format(time.DateOnly) < settled:
			out[i] = settledValue
		default:
			out[i] = unknownValue
		}
	}
	return out, notes, nil
}

// judge is the builds the column judges: merged ones, from report.ReworkFrom(since) on.
func judge(builds []Build, since string) judgedPRs {
	lo, bounded := report.ReworkFrom(since)
	j := judgedPRs{merged: map[string]string{}}
	for _, b := range builds {
		if !b.Asked || b.PR == "" || b.State != mergedState || b.MergedAt == "" {
			continue
		}
		if t, ok := report.MergeTime(b.MergedAt); bounded && ok && report.LocalDay(t).Before(lo) {
			continue
		}
		k := report.PRKey(b.PR)
		if _, seen := j.merged[k]; !seen {
			j.keys = append(j.keys, k)
		}
		j.merged[k] = b.MergedAt
	}
	return j
}

// search is MergedPRs over every build's PR whose key is judged, from the first judged merge's day to
// ReworkDays + 1 after the last's, with the notes it prints. It gives a nil Merged when gh fails, and
// an empty one with no call when no judged mergedAt parses.
func (r Rework) search(builds []Build, judged judgedPRs) (*report.Merged, []string, error) {
	var days []string
	for _, k := range judged.keys {
		if t, ok := report.MergeTime(judged.merged[k]); ok {
			days = append(days, t.Format(time.DateOnly))
		}
	}
	if len(days) == 0 {
		return &report.Merged{}, nil, nil
	}
	slices.Sort(days) // a day of years 1 to 9999 sorts as its text
	last, err := time.Parse(time.DateOnly, days[len(days)-1])
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", errRework, err)
	}
	end := last.AddDate(0, 0, report.ReworkDays+1)
	if end.Year() > lastYear {
		return nil, nil, fmt.Errorf("%w: OverflowError: %s plus %d days is past a date's range", errRework, days[len(days)-1], report.ReworkDays+1)
	}
	var urls []string
	for _, b := range builds {
		if _, ok := judged.merged[report.PRKey(b.PR)]; ok {
			urls = append(urls, b.PR)
		}
	}
	m, ok, err := r.GH.MergedPRs(r.Cache, urls, report.Window{Start: days[0], End: end.Format(time.DateOnly)})
	if err != nil {
		return nil, m.Notes, err
	}
	if !ok {
		return nil, m.Notes, nil
	}
	return &m, m.Notes, nil
}

// cutPRs is the judged PRs merged before the oldest mergedAt of their repo's gh list at its limit,
// whose fix the list may have missed. A list with no mergedAt that parsed cuts none.
func cutPRs(judged judgedPRs, oldest map[string]report.Cutoff) map[string]bool {
	cut := map[string]bool{}
	for _, k := range judged.keys {
		repo, _, _ := strings.Cut(k, "#")
		t, ok := report.MergeTime(judged.merged[k])
		if c := oldest[repo]; ok && c.Known && t.Before(c.At) {
			cut[k] = true
		}
	}
	return cut
}

// withJudged is the merged PRs gh listed, then each judged PR it did not list, with its mergedAt and
// no text or paths, as merged_by.setdefault adds them.
func withJudged(listed []report.MergedPR, judged judgedPRs) []report.MergedPR {
	have := map[string]bool{}
	out := slices.Clone(listed)
	for _, pr := range listed {
		have[pr.Key] = true
	}
	for _, k := range judged.keys {
		if !have[k] {
			out = append(out, report.MergedPR{Key: k, MergedAt: judged.merged[k]})
		}
	}
	return out
}
