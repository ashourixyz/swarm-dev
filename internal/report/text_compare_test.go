package report

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The zone local days are read in: UTC+14, so a time late in a UTC day falls on the next local day.
// report.py ran under localTZ, a POSIX TZ string, and the Go runs in a fixed zone.
const (
	localTZ     = "<+14>-14"
	localOffset = 14 * 60 * 60
)

// textCases are the inputs text.json holds report.py's answers for. No Python test called these
// functions alone, so the malformed cases are here.
type textCases struct {
	PRKey      []string
	AgentName  []string
	CutRecords [][]string
	Escalate   [][2]string // an escalate line and the escalate role's model
	Control    []string
	MergeTime  []string
}

// textResults is testdata/py/text.json: what report.py's text rules gave for each of cases, in their
// order. A merge time is its microseconds since the epoch, its offset in seconds and its local day;
// Python's None is null.
type textResults struct {
	AgentNameMax int                  `json:"agent_name_max"`
	Phases       []string             `json:"phases"`
	PRKey        []string             `json:"pr_key"`
	AgentName    []string             `json:"agent_name"`
	CutRecords   []map[string]*string `json:"cut_records"`
	StepUp       [][]string           `json:"step_up"`
	Escalate     []bool               `json:"escalate"`
	Control      []string             `json:"control"`
	MergeTime    []*string            `json:"merge_time"`
}

var cases = textCases{
	PRKey: []string{
		"https://github.com/Owner/Repo/pull/12",
		"https://github.com/Owner/Repo/pull/12/files",
		"see https://github.com/a/b/pull/x, then https://github.com/C/D/pull/7",
		"xgithub.com/A/B/pull/5",
		"https://github.com/O/R/pull/١٢",   // Arabic-Indic digits, which Python's \d takes
		"https://github.com/O/R/pull/12٣4", // mixed digits
		"github.com/a/b/c/pull/1",
		"github.com/A B/C/pull/1",
		"github.com/A\u00a0B/C/pull/1", // a no-break space, which \s takes
		"github.com/A/B/pull/",
		"  Owner/Repo#34  ",
		"Owner/Repo#34\x1c", // a separator Python's \s takes and Go's unicode.IsSpace does not
		"Owner/Repo#34\n",
		"Owner/Repo#٣٤",
		"Owner/Repo #34",
		"owner/repo#34/",
		"a/b#c#1",
		"#1",
		"https://example.com/x/  ",
		"https://example.com/x//",
		"x /",
		"\x1cplain\x1c",
		"\u00a0plain\u3000",
		"",
		"İSTANBUL/Repo#1",
		"ΟΔΟΣ/ΡΣ#2",     // Σ ends both words
		"ΑΣΑ/b#3",       // Σ inside a word
		"Α'Σ/b#3",       // an apostrophe is case-ignorable
		"Α'Σ'Α/b#3",     // so this Σ is inside a word
		"Σ/b#3",         // nothing cased before it
		"\u212a/R#4",    // the Kelvin sign lowers to k
		"ǅungla/Repo#5", // a titlecase letter
	},
	AgentName: []string{
		"go-report-text", "Go_Report", "café", "İnci", "\u212aelvin", "123abc", "", "-x", "_x",
		strings.Repeat("a", 40), strings.Repeat("é", 40), "ÀBC", "a.b c", "x\u0307", "🚀go",
		"ΟΔΟΣ", strings.Repeat("ab", 15) + "İx",
	},
	CutRecords: [][]string{
		{strings.Repeat("a", 32) + "x", strings.Repeat("a", 32) + "y", "short", "short"},
		{"é", "-"},      // both give s-
		{"İ", "i-"},     // both give i-
		{"\u212a", "k"}, // both give k
		{"Abc", "abc", "other"},
		{"x"},
		{},
	},
	Escalate: [][2]string{
		{"ok (attempt 2)", "opus"},
		{"ok (attempt ٣)", "opus"},
		{"ok (attempt )", "opus"},
		{"ok (attempt 2) ", "opus"},
		{"ok (attempt 2)\n", "opus"},
		{"ok (stalled: sonnet -> opus)", "opus"},
		{"ok (stalled: opus -> sonnet)", "opus"},
		{"ok (findings-3: a -> b))", "b)"},
		{"ok (Stalled: a -> b)", "b"},
		{"ok (x: a\u00a0-> b)", "b"},
		{"ok (x: a -> b\x1c)", "b\x1c"},
		{"ok (x: a -> )", ""},
		{"ok (x:  -> b)", "b"},
		{"ok (x: a -> b)\n", "b"},
		{"ok (x: a -> b c)", "b c"},
		{"ok (: a -> b)", "b"},
		{"ok (ci-red-2: é -> ü)", "ü"},
		{"failed (attempt 1)", "opus"},
	},
	Control: []string{
		"plain", "tab\there", "\x00nul\x1fus\x7fdel\u0080c1\u009fend\u00a0nbsp", "é\u200bzw", "",
	},
	MergeTime: []string{
		"2026-11-24T10:00:00Z",
		"2026-11-24T10:30:00Z", // the next local day at UTC+14
		"2026-11-24T10:00:00+05:30",
		"2026-11-24T10:00:00-11:00",
		"2026-11-24T10:00:00-00:00",
		"2026-11-24T10:00:00", // no offset
		"2026-11-24",
		"2026-11-24T10Z",
		"2026-11-24T10:00Z",
		"2026-11-24 10:00:00.123+01:00",
		"2026-11-24T10:00:00.123456-03:00",
		"2026-11-24T10:00:00+23:59:59",
		"2026-11-24T10:00:00+24:00",
		"2026-11-24T10:00:00+01:00:30",
		"2026-11-24T10-01:00",
		"2026-11-24é10:00Z",
		"2024-02-29T10:00:00Z",
		"2026-02-29T10:00:00Z",
		"0000-01-01T00:00Z",
		"2026-13-01T00:00Z",
		"2026-11-24T25:00:00Z",
		"2026-11-24T10:60:00Z",
		"2026-11-24T10:00:60Z",
		"2026-11-24T10:00:00ZZ",
		"nonsense",
		"",
		"2026-11-24T",
		"2026-11-24T1Z",
		"2026-11-2410:00Z",
		"2026-11-24T١٠:00Z",
		"2026-1-24T10:00Z",
		"2026-11-24T10:00:00+01:00 ",
		"2026-11-24T10:00:00z",
		"2026-11-24T10:00:00+-01:00",
		"2026-11-24T10:00:00+1a:00",
		"2026-11-24T10:00:00+01:0",
		"2026-11-24T10:00:00é+01:00",
		"2026-11-24T10:00:00.123x+01:00",
		"2026-11-24T10:00:00xx+01:00",
	},
}

// same fails each place the Python and the Go differ, naming the part and the input.
func same[T comparable](t *testing.T, part string, inputs []string, py, goes []T) {
	t.Helper()
	if len(py) != len(goes) {
		t.Errorf("%s: python3 gave %d results and the Go %d", part, len(py), len(goes))
		return
	}
	for i := range py {
		if py[i] != goes[i] {
			t.Errorf("%s(%q): python3 gives %#v, the Go %#v", part, inputs[i], py[i], goes[i])
		}
	}
}

// goMergeTime is MergeTime's result as text.json holds merge_time's.
func goMergeTime(s string) string {
	d, ok := MergeTime(s)
	if !ok {
		return "None"
	}
	_, offset := d.Zone()
	return fmt.Sprintf("%d %d %s", d.UnixMicro(), offset, LocalDay(d).Format(time.DateOnly))
}

// If any rule here drifted from report.py, a row below would differ: for example, PRKey keeping the
// repo's case, AgentName working per byte, or MergeTime taking a time with no offset.
func TestTextMatchesPython(t *testing.T) {
	saved := time.Local
	time.Local = time.FixedZone(localTZ, localOffset)
	t.Cleanup(func() { time.Local = saved })

	var py textResults
	findingsGolden(t, "text.json", &py)
	if len(py.CutRecords) != len(cases.CutRecords) || len(py.StepUp) != len(cases.Escalate) || len(py.MergeTime) != len(cases.MergeTime) {
		t.Fatalf("text.json holds %d cut_records, %d step_up and %d merge_time answers for %d, %d and %d cases",
			len(py.CutRecords), len(py.StepUp), len(py.MergeTime), len(cases.CutRecords), len(cases.Escalate), len(cases.MergeTime))
	}

	if py.AgentNameMax != AgentNameMax {
		t.Errorf("AGENT_NAME_MAX is %d in report.py and AgentNameMax %d", py.AgentNameMax, AgentNameMax)
	}
	if !slices.Equal(py.Phases, Phases()) {
		t.Errorf("PHASES is %q in report.py and Phases() %q", py.Phases, Phases())
	}

	var prKeys, names []string
	for _, s := range cases.PRKey {
		prKeys = append(prKeys, PRKey(s))
	}
	same(t, "PRKey", cases.PRKey, py.PRKey, prKeys)
	for _, s := range cases.AgentName {
		names = append(names, AgentName(s))
	}
	same(t, "AgentName", cases.AgentName, py.AgentName, names)

	for i, in := range cases.CutRecords {
		want := map[string]string{}
		for k, v := range py.CutRecords[i] {
			want[k] = "" // None, which CutRecords holds as ""
			if v != nil {
				want[k] = *v
			}
		}
		if got := CutRecords(in); !maps.Equal(got, want) {
			t.Errorf("CutRecords(%q): python3 gives %q, the Go %q", in, want, got)
		}
	}

	var results, steps, pySteps []string
	var escalates []bool
	for i, c := range cases.Escalate {
		results = append(results, c[0])
		escalates = append(escalates, EscalateBuild(c[0], c[1]))
		step := "None"
		if trigger, from, to, ok := StepUp(c[0]); ok {
			step = strconv.Quote(trigger) + " " + strconv.Quote(from) + " " + strconv.Quote(to)
		}
		steps = append(steps, step)
		pyStep := "None"
		if g := py.StepUp[i]; g != nil {
			pyStep = strconv.Quote(g[0]) + " " + strconv.Quote(g[1]) + " " + strconv.Quote(g[2])
		}
		pySteps = append(pySteps, pyStep)
	}
	same(t, "StepUp", results, pySteps, steps)
	same(t, "EscalateBuild", results, py.Escalate, escalates)

	var controls []string
	for _, s := range cases.Control {
		controls = append(controls, Control.ReplaceAllString(s, ""))
	}
	same(t, "Control", cases.Control, py.Control, controls)

	var times, pyTimes []string
	for i, s := range cases.MergeTime {
		times = append(times, goMergeTime(s))
		pyTime := "None"
		if p := py.MergeTime[i]; p != nil {
			pyTime = *p
		}
		pyTimes = append(pyTimes, pyTime)
	}
	same(t, "MergeTime", cases.MergeTime, pyTimes, times)
}
