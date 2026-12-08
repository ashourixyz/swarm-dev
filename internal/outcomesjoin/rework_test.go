package outcomesjoin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// The variables the stub gh, the gh cache, the findings read and the clock take.
const (
	stubDirVar   = "GH_STUB_DIR"
	cacheVar     = "SWARM_GH_CACHE"
	freshVar     = "SWARM_GH_FRESH"
	reviewersVar = "SWARM_FINDING_REVIEWERS"
	nowVar       = "SWARM_DASH_NOW"
)

// reworkNow pins the clock to 2026-12-04T12:00:00Z, so ReworkSettled is 2026-11-27 in any zone within
// eleven hours of UTC. Every merge below is at noon UTC, so its local day is its UTC day there too.
const reworkNow = "1796385600"

// stubGh answers its nth call in $GH_STUB_DIR with the script rN, or the last one once n passes max,
// after it logs the call's arguments, each in brackets, as one line of calls.
const stubGh = `#!/bin/sh
d=$` + stubDirVar + `
for a in "$@"; do printf '[%s]' "$a"; done >> "$d/calls"
echo >> "$d/calls"
n=$(cat "$d/count" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "$d/count"
max=$(cat "$d/max")
[ "$n" -le "$max" ] || n=$max
exec /bin/sh "$d/r$n"
`

// search is the gh call MergedPRs makes for repo's merged PRs from lo to hi, as the stub logs it.
func search(repo, lo, hi string) string {
	return "[pr][list][-R][" + repo + "][--state][merged][--limit][1000][--json][url,mergedAt,title,body,files]" +
		"[--search][merged:" + lo + ".." + hi + "]\n"
}

// noon is day at 12:00 UTC, as gh gives a mergedAt.
func noon(day string) string { return day + "T12:00:00Z" }

// url is the URL of repo's PR n.
func url(repo string, n int) string { return fmt.Sprintf("https://github.com/%s/pull/%d", repo, n) }

// listed is one PR as gh pr list --json url,mergedAt,title,body,files gives it.
type listed struct {
	URL      string           `json:"url"`
	MergedAt string           `json:"mergedAt"`
	Title    string           `json:"title"`
	Body     string           `json:"body"`
	Files    []map[string]any `json:"files"`
}

// pr is repo's PR n, merged at at, with title.
func pr(repo string, n int, at, title string) listed {
	return listed{URL: url(repo, n), MergedAt: at, Title: title, Body: "b" + strconv.Itoa(n), Files: []map[string]any{{"path": "f"}}}
}

// answer is a stub script that prints prs as gh's JSON, from a file under dir.
func answer(t *testing.T, dir string, prs ...listed) string {
	t.Helper()
	if prs == nil {
		prs = []listed{}
	}
	b, err := json.Marshal(prs)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(dir, "answer-*.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return "cat '" + f.Name() + "'"
}

// fullList is report.GHLimit PRs of c/d: #1 merged 2026-11-10, the oldest, the rest on the 11th to 18th.
func fullList() []listed {
	prs := make([]listed, report.GHLimit)
	for i := range prs {
		n, day := i+1, "2026-11-10"
		if n > 1 {
			day = fmt.Sprintf("2026-11-%d", 11+n%8)
		}
		prs[i] = pr("c/d", n, noon(day), "PR "+strconv.Itoa(n))
	}
	return prs
}

// reworkCase is one run of the column: its builds, since and findings.tsv, the stub gh's answers, and
// what outcomes_join.py printed over the same rows: the rework value of each, its rework: lines on
// stderr and the gh calls the stub logged.
type reworkCase struct {
	name     string
	since    string
	builds   []Build
	findings string
	answers  []string
	want     []string
	stderr   []string
	calls    string
}

// merged is a build whose story gh answered for, its PR merged at at.
func merged(pr, at string) Build { return Build{Asked: true, PR: pr, State: "MERGED", MergedAt: at} }

// reworkCases are the cases, each want as outcomes_join.py gave it over the same rows, stub and clock.
func reworkCases(t *testing.T, dir string) []reworkCase {
	return []reworkCase{
		{name: "a window from --since, two repos, two builds on one PR",
			since: "2026-11-10",
			builds: []Build{
				merged(url("o/r", 1), noon("2026-11-05")), // reworked: #2's title fixes it
				merged(url("o/r", 2), noon("2026-11-08")), // settled, with no fix
				merged(url("o/r", 3), noon("2026-11-01")), // before the window, 2026-11-03 on
				merged(url("o/r", 4), noon("2026-12-01")), // inside its REWORK_DAYS
				merged(url("o/r", 5), noon("2026-11-12")), // an earlier build on #5
				merged(url("o/r", 5), noon("2026-11-12")), // the latest build on #5, which an escaped finding reworked
				{Asked: true, PR: url("o/r", 6), State: "OPEN"},
				{PR: url("o/r", 7), State: "MERGED", MergedAt: noon("2026-11-09")}, // gh did not answer for its story
				merged(url("a/b", 9), noon("2026-11-20")),                          // a judged PR gh did not list
			},
			findings: "2026-11-14\tbug\thttps://github.com/o/r/pull/5\tmissed\tescaped\tcodex\n",
			answers: []string{answer(t, dir), answer(t, dir,
				pr("o/r", 1, noon("2026-11-05"), "first"), pr("o/r", 2, noon("2026-11-08"), "Fix #1"),
				pr("o/r", 4, noon("2026-12-01"), "late"), pr("o/r", 5, noon("2026-11-12"), "fifth"))},
			want:  []string{"1", "0", "", "", "", "1", "", "", "0"},
			calls: search("a/b", "2026-11-05", "2026-12-09") + search("o/r", "2026-11-05", "2026-12-09")},
		{name: "a gh list at its limit cuts the PRs merged before its oldest",
			builds: []Build{
				merged(url("c/d", 5000), noon("2026-11-05")),
				merged(url("c/d", 1), noon("2026-11-10")),
			},
			answers: []string{answer(t, dir, fullList()...)},
			want:    []string{"", "0"},
			stderr: []string{"rework: gh listed 1000 merged PRs of c/d, its limit, so rework is unknown for its PRs" +
				" merged before 2026-11-10 12:00:00+00:00."},
			calls: search("c/d", "2026-11-05", "2026-11-18")},
		{name: "gh down",
			builds:  []Build{merged(url("o/r", 1), noon("2026-11-05"))},
			answers: []string{`printf 'HTTP 404: Not Found\n' >&2; exit 1`},
			want:    []string{""},
			stderr:  []string{"rework: gh failed, so rework is left empty."},
			calls:   search("o/r", "2026-11-05", "2026-11-13")},
		{name: "no judged mergedAt parses, so gh is not asked",
			builds: []Build{
				{Asked: true, PR: url("o/r", 1), State: "OPEN"},
				merged(url("o/r", 2), "no time"),
			},
			answers: []string{answer(t, dir)},
			want:    []string{"", ""},
			stderr:  []string{"rework: skipped 1 merged PRs whose mergedAt does not parse, as o/r#2"}},
	}
}

// stubPath writes stubGh into a new folder and gives PATH with that folder first.
func stubPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(stubGh), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir + string(os.PathListSeparator) + os.Getenv("PATH")
}

// caseDir makes a folder holding a case's answers, r1 to rN, and N in max.
func caseDir(t *testing.T, answers []string) string {
	t.Helper()
	dir := t.TempDir()
	for i, a := range answers {
		if err := os.WriteFile(filepath.Join(dir, "r"+strconv.Itoa(i+1)), []byte(a+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "max"), []byte(strconv.Itoa(len(answers))+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// callsLog is the calls a case's stub logged, one line a call.
func callsLog(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "calls"))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// If Column drifted from outcomes_join.py's rework column, a case here would differ: for example a 0
// written inside REWORK_DAYS, the value given to every build on a PR and not the latest alone, a PR
// before --since's window, before a full list's oldest or under a gh failure judged all the same, a
// search window other than the first merge's day to REWORK_DAYS + 1 after the last's, or a judged PR
// gh did not list dropped. Each case runs against its own scripted gh and cache folder; each row's
// value, the stderr lines and the gh calls must be what outcomes_join.py gave.
func TestReworkColumnMatchesPython(t *testing.T) {
	t.Setenv("PATH", stubPath(t))
	t.Setenv(nowVar, reworkNow)
	t.Setenv(reviewersVar, "codex")
	t.Setenv(freshVar, "")
	files := store.Files{}
	for _, c := range reworkCases(t, t.TempDir()) {
		t.Run(c.name, func(t *testing.T) {
			dir := caseDir(t, c.answers)
			t.Setenv(stubDirVar, dir)
			t.Setenv(cacheVar, filepath.Join(t.TempDir(), "cache"))
			findings := filepath.Join(t.TempDir(), "findings.tsv")
			if err := os.WriteFile(findings, []byte(c.findings), 0o644); err != nil {
				t.Fatal(err)
			}
			r := Rework{GH: &report.GH{Host: gh.Host{}}, Cache: ghcache.Cache{Store: files}, Findings: report.Findings{Store: files}}
			got, notes, err := r.Column(c.builds, c.since, findings)
			if err != nil {
				t.Fatalf("Column: %v", err)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("the rework column is %q, and outcomes_join.py's %q", got, c.want)
			}
			if !slices.Equal(notes, c.stderr) {
				t.Errorf("the stderr lines are %q, and outcomes_join.py's %q", notes, c.stderr)
			}
			if calls := callsLog(t, dir); calls != c.calls {
				t.Errorf("gh was called\n%s\nand by outcomes_join.py\n%s", calls, c.calls)
			}
		})
	}
}

// If Column dropped its year check, a merge late in 9999 would search gh up to a day past a date's
// range, where outcomes_join.py raises OverflowError before any gh call.
func TestReworkColumnRaisesPastYear9999(t *testing.T) {
	t.Setenv("PATH", stubPath(t)) // should the check break, gh is the stub, never the real one
	t.Setenv(stubDirVar, caseDir(t, []string{"exit 1"}))
	t.Setenv(nowVar, reworkNow)
	t.Setenv(cacheVar, "")
	files := store.Files{}
	r := Rework{GH: &report.GH{Host: gh.Host{}}, Cache: ghcache.Cache{Store: files}, Findings: report.Findings{Store: files}}
	builds := []Build{merged(url("o/r", 1), "9999-12-30T12:00:00Z")}
	if _, _, err := r.Column(builds, "", filepath.Join(t.TempDir(), "findings.tsv")); err == nil ||
		!strings.Contains(err.Error(), "OverflowError") {
		t.Errorf("a search end past 9999 gives %v, not Python's OverflowError", err)
	}
}
