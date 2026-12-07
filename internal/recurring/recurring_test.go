package recurring

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// rulesFile holds each case's input and what recurring.py's functions or retro_recurring.py gave for
// it. It was recorded once, with python3 -I over bin/lib, today pinned and TZ=UTC; retro_recurring.py
// ran with runpy over a board folder with no git. Python 3.9.6 and 3.14.7 wrote the same bytes, and the
// PR that added this file shows the run. So the test starts no python3 and outlives the .py files.
const rulesFile = "testdata/rules.json"

// reviewersVar is the reviewer list report's findings readers need set.
const reviewersVar = "SWARM_FINDING_REVIEWERS"

// check is the lookup a case pins: check_story naming one kind, or none when it is nil.
type check struct {
	Kind, Slug, Day string
}

type rules struct {
	Reviewers string
	Today     string
	BadByte   string `json:"bad_byte"`
	Findings  map[string][]string
	Fold      []struct {
		Kind, Fold string
		Group      []string
	}
	FindingDay []struct {
		Day  string
		Want *string
	} `json:"finding_day"`
	DatedFixes []struct {
		Findings string
		Want     [][3]string
	} `json:"dated_fixes"`
	PRsBetween []struct {
		Findings, Kind, Since, Until string
		Want                         int
	} `json:"prs_between"`
	Recurring []struct {
		Findings, Since, Until string
		MinPRs                 int `json:"min_prs"`
		Want                   [][2]any
	}
	Block []struct {
		Findings string
		Check    *check
		Days     int
		MinPRs   int `json:"min_prs"`
		Want     []string
	}
	Retro []struct {
		Findings, Since string
		Check           *check
		Want            []string
	}
}

// load reads rulesFile and sets the reviewer list the Python ran with.
func load(t *testing.T) rules {
	t.Helper()
	data, err := os.ReadFile(rulesFile)
	if err != nil {
		t.Fatal(err)
	}
	var r rules
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatalf("%s: %v", rulesFile, err)
	}
	counts := []int{len(r.Fold), len(r.FindingDay), len(r.DatedFixes), len(r.PRsBetween), len(r.Recurring), len(r.Block), len(r.Retro)}
	if slices.Contains(counts, 0) || r.Today == "" || r.Reviewers == "" || r.BadByte == "" {
		t.Fatalf("%s lacks a field or a list of cases (case counts %v), so a test would pass checking nothing", rulesFile, counts)
	}
	t.Setenv(reviewersVar, r.Reviewers)
	return r
}

// day is s as a day, failing the test when it is none.
func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// fixes is DatedFixes over the named findings, written as the recorder wrote them: one line each,
// the text r.BadByte as the byte 0xff.
func (r rules) fixes(t *testing.T, name string) []Fix {
	t.Helper()
	lines, ok := r.Findings[name]
	if !ok {
		t.Fatalf("no findings named %q", name)
	}
	var b bytes.Buffer
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	path := filepath.Join(t.TempDir(), "findings.tsv")
	if err := os.WriteFile(path, bytes.ReplaceAll(b.Bytes(), []byte(r.BadByte), []byte{0xff}), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := DatedFixes(report.Findings{Store: store.Files{}}, path, day(t, r.Today))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// lookup is c as a Lookup: c's kind alone has a check story, or none has when c is nil.
func lookup(t *testing.T, c *check) Lookup {
	return func(kind string) (Check, bool) {
		if c == nil || kind != c.Kind {
			return Check{}, false
		}
		return Check{Slug: c.Slug, Day: day(t, c.Day)}, true
	}
}

// If Fold or FoldGroup drifts from FOLD (a name dropped, a group out of name order), this goes red.
func TestFoldMatchesPython(t *testing.T) {
	for _, c := range load(t).Fold {
		if got := Fold(c.Kind); got != c.Fold {
			t.Errorf("Fold(%q) = %q, want %q", c.Kind, got, c.Fold)
		}
		if got := FoldGroup(c.Kind); !slices.Equal(got, c.Group) {
			t.Errorf("FoldGroup(%q) = %q, want %q", c.Kind, got, c.Group)
		}
	}
}

// If FindingDay takes a day Python refuses (2026-02-30, year 0, a future day, a non-ASCII digit, a
// sign), or refuses one it takes, this goes red.
func TestFindingDayMatchesPython(t *testing.T) {
	r := load(t)
	today := day(t, r.Today)
	for _, c := range r.FindingDay {
		got, ok := FindingDay(c.Day, today)
		switch {
		case c.Want == nil && ok:
			t.Errorf("FindingDay(%q) = %s, want none", c.Day, got.Format(time.DateOnly))
		case c.Want != nil && (!ok || got.Format(time.DateOnly) != *c.Want):
			t.Errorf("FindingDay(%q) = %s, %v, want %s", c.Day, got.Format(time.DateOnly), ok, *c.Want)
		}
	}
}

// If DatedFixes keeps a row dated_fixes drops (a refused day, a declined row) or keys a PR
// differently, this goes red.
func TestDatedFixesMatchPython(t *testing.T) {
	r := load(t)
	for _, c := range r.DatedFixes {
		var got [][3]string
		for _, f := range r.fixes(t, c.Findings) {
			got = append(got, [3]string{f.Day.Format(time.DateOnly), f.Kind, f.PR})
		}
		if !slices.Equal(got, c.Want) {
			t.Errorf("DatedFixes(%s) = %q, want %q", c.Findings, got, c.Want)
		}
	}
}

// If PRsBetween counts a PR twice, or takes its until day, this goes red.
func TestPRsBetweenMatchesPython(t *testing.T) {
	r := load(t)
	for _, c := range r.PRsBetween {
		s := Span{Since: day(t, c.Since), Until: day(t, c.Until)}
		if got := PRsBetween(r.fixes(t, c.Findings), c.Kind, s); got != c.Want {
			t.Errorf("PRsBetween(%s, %s, %s..%s) = %d, want %d", c.Findings, c.Kind, c.Since, c.Until, got, c.Want)
		}
	}
}

// If Recurring sorts a tie in PRs any way but by kind, or keeps a kind under minPRs, this goes red.
func TestRecurringMatchesPython(t *testing.T) {
	r := load(t)
	for _, c := range r.Recurring {
		var want []Count
		for _, kn := range c.Want {
			want = append(want, Count{Kind: kn[0].(string), PRs: int(kn[1].(float64))})
		}
		s := Span{Since: day(t, c.Since), Until: day(t, c.Until)}
		if got := Recurring(r.fixes(t, c.Findings), s, c.MinPRs); !slices.Equal(got, want) {
			t.Errorf("Recurring(%s, %s..%s, %d) = %v, want %v", c.Findings, c.Since, c.Until, c.MinPRs, got, want)
		}
	}
}

// If Block drifts from block in any field (the window's days, a check's counts, the <n>/<covered>d
// form, the header), this goes red. A case's lookup names one kind, or none.
func TestBlockMatchesPython(t *testing.T) {
	r := load(t)
	for _, c := range r.Block {
		w := Window{Today: day(t, r.Today), Days: c.Days, MinPRs: c.MinPRs}
		if got := Block(r.fixes(t, c.Findings), lookup(t, c.Check), w); !slices.Equal(got, c.Want) {
			t.Errorf("Block(%s, check %+v, %d days) =\n%q\nwant\n%q", c.Findings, c.Check, c.Days, got, c.Want)
		}
	}
}

// If RetroRows skips folding, lists a kind whose group has a check, or drifts from
// retro_recurring.py's lines, this goes red. A case's lookup names one kind, or none.
func TestRetroRowsMatchPython(t *testing.T) {
	r := load(t)
	for _, c := range r.Retro {
		s := Through(day(t, c.Since), day(t, r.Today))
		if got := RetroRows(r.fixes(t, c.Findings), lookup(t, c.Check), s); !slices.Equal(got, c.Want) {
			t.Errorf("RetroRows(%s since %s, check %+v) =\n%q\nwant\n%q", c.Findings, c.Since, c.Check, got, c.Want)
		}
	}
}
