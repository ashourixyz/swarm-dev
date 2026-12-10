package sections

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/report"
)

// FlowRunner is flow's runner name: its markers are bin/sections/flow/<name>.
const FlowRunner = "flow"

// FlowKeys are the context a flow section gets as its arguments, in this order, as bin/lib/reports.sh's
// flow_sections passes them (the Python runner's KEYS).
var FlowKeys = strings.Fields("since until epic agents events findings features roles projects archive lead own")

// The environment a flow section reads the rest of its context from, as bin/lib/reports.sh's
// flow_sections sets it.
const (
	envRows    = "SWARM_ROWS"    // outcomes' rows, as TSV under a header line
	envDeps    = "SWARM_DEPS"    // <slug>\t<depends_on, space-separated>, a line each
	envStories = "SWARM_STORIES" // <slug>\t<estimate_lines>\t<touches>, a line each
)

// Field is one name and value of an ordered map.
type Field struct{ Key, Value string }

// Dep is one slug's depends_on.
type Dep struct {
	Slug string
	On   []string
}

// Story is one slug's estimate_lines and touches, as its story says them.
type Story struct{ Slug, Estimate, Touches string }

// Flow is a flow section's context, read as bin/lib/flow_report.py, the Python runner, read it: each
// list in the order of Python's dict, a key at its first place with its last value.
type Flow struct {
	Args    []Field   // FlowKeys with their values
	Rows    [][]Field // each row, its columns in the header's order
	Deps    []Dep
	Stories []Story
}

// ReadFlow reads a flow section's context from its arguments, the values of FlowKeys in order, and
// from getenv. It fails on any other number of arguments.
func ReadFlow(args []string, getenv func(string) string) (Flow, error) {
	if len(args) != len(FlowKeys) {
		return Flow{}, fmt.Errorf("a flow section takes the %d context arguments %s, and was given %d",
			len(FlowKeys), strings.Join(FlowKeys, " "), len(args))
	}
	var f Flow
	for i, k := range FlowKeys {
		f.Args = append(f.Args, Field{k, args[i]})
	}
	f.Rows = readRows(getenv(envRows))
	f.Deps = readDeps(getenv(envDeps))
	f.Stories = readStories(getenv(envStories))
	return f, nil
}

// readRows: [dict(zip(table[0], f)) for f in table[1:] if len(f) == len(table[0])], where table is
// each line split on tabs.
func readRows(text string) [][]Field {
	lines := splitLines(text)
	if len(lines) == 0 {
		return nil
	}
	header := strings.Split(lines[0], "\t")
	var rows [][]Field
	for _, l := range lines[1:] {
		f := strings.Split(l, "\t")
		if len(f) != len(header) {
			continue
		}
		var row []Field
		for i, k := range header {
			row = setField(row, k, f[i])
		}
		rows = append(rows, row)
	}
	return rows
}

// setField sets key in an ordered map: in place when it holds key, else at its end.
func setField(m []Field, key, value string) []Field {
	for i := range m {
		if m[i].Key == key {
			m[i].Value = value
			return m
		}
	}
	return append(m, Field{key, value})
}

// readDeps: {s: d.split() for s, _, d in (l.partition("\t") for l in text.splitlines())}.
func readDeps(text string) []Dep {
	var deps []Dep
	for _, l := range splitLines(text) {
		slug, on, _ := strings.Cut(l, "\t")
		deps = setDep(deps, Dep{slug, pyFields(on)})
	}
	return deps
}

func setDep(deps []Dep, d Dep) []Dep {
	for i := range deps {
		if deps[i].Slug == d.Slug {
			deps[i].On = d.On
			return deps
		}
	}
	return append(deps, d)
}

// readStories: {f[0]: (f[1], f[2]) for f in (l.split("\t") for l in text.splitlines()) if len(f) == 3}.
func readStories(text string) []Story {
	var stories []Story
	for _, l := range splitLines(text) {
		f := strings.Split(l, "\t")
		if len(f) != 3 {
			continue
		}
		stories = setStory(stories, Story{f[0], f[1], f[2]})
	}
	return stories
}

func setStory(stories []Story, s Story) []Story {
	for i := range stories {
		if stories[i].Slug == s.Slug {
			stories[i] = s
			return stories
		}
	}
	return append(stories, s)
}

// splitLines is Python's str.splitlines: a line ends at each of its line breaks, CRLF counting as one,
// and a break at the end starts no empty line.
func splitLines(s string) []string {
	var lines []string
	for s != "" {
		i := strings.IndexFunc(s, isLineBreak)
		if i < 0 {
			return append(lines, s)
		}
		lines = append(lines, s[:i])
		if strings.HasPrefix(s[i:], "\r\n") {
			s = s[i+2:]
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		s = s[i+size:]
	}
	return lines
}

// isLineBreak reports whether Python's str.splitlines ends a line at r.
func isLineBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
		return true
	}
	return false
}

// pyFields is Python's str.split() with no argument: the runs of text between whitespace, where
// whitespace is unicode.IsSpace and U+001C to U+001F, which Python counts as space and Go does not.
func pyFields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' })
}

// fixtureName is the fixture section's name. It has no marker, so no flow runs it but a test's.
const fixtureName = "fixture"

// fixtureExitPrefix: an epic named fixtureExitPrefix<n> makes the fixture exit with n.
const fixtureExitPrefix = "exit-"

// fixtureGHEpic: an epic named this makes the fixture call gh once, as fixtureGHArgs.
const fixtureGHEpic = "gh"

// fixtureGHArgs is the fixture's one gh call.
var fixtureGHArgs = []string{"api", "rate_limit"}

// envGHState names the file that hands gh's spent hourly limit between flow's sections (report.py's
// GH_STATE).
const envGHState = "SWARM_GH_STATE"

func init() {
	Register(FlowRunner, fixtureName, Section{Fixture: true, Run: flowFixture})
}

// flowFixture is the runner's test section. It prints every key of its context in order, a line each,
// as a .py section given the same context prints them:
//
//	<key> = <value>                   each of FlowKeys
//	rows = <count>
//	row = <col>=<value>\t...          each row, its columns in the header's order
//	dep <slug> = <slug> <slug>...     each dep
//	story <slug> = <estimate>\t<touches>   each story
//
// When its epic is gh, it then calls gh once, through report.GH with SWARM_GH_STATE's file, and
// prints one more line:
//
//	gh = <the answer, as text>        when gh answered
//	gh error = <GH's Error>           when it did not, or made no call
//
// Then, when its epic is exit-<n> with n from 1 to 255, it exits with n. With the wrong number of
// arguments it says so on stderr and exits 2.
func flowFixture(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, "fixture: "+err.Error())
		return 2
	}
	var b strings.Builder
	for _, a := range f.Args {
		b.WriteString(a.Key + " = " + a.Value + "\n")
	}
	b.WriteString("rows = " + strconv.Itoa(len(f.Rows)) + "\n")
	for _, row := range f.Rows {
		cols := make([]string, 0, len(row))
		for _, c := range row {
			cols = append(cols, c.Key+"="+c.Value)
		}
		b.WriteString("row = " + strings.Join(cols, "\t") + "\n")
	}
	for _, d := range f.Deps {
		b.WriteString("dep " + d.Slug + " = " + strings.Join(d.On, " ") + "\n")
	}
	for _, s := range f.Stories {
		b.WriteString("story " + s.Slug + " = " + s.Estimate + "\t" + s.Touches + "\n")
	}
	epic := f.Args[2].Value
	if epic == fixtureGHEpic {
		b.WriteString(fixtureGH(in) + "\n")
	}
	if _, err := io.WriteString(in.Stdout, b.String()); err != nil {
		return 1
	}
	if v, ok := strings.CutPrefix(epic, fixtureExitPrefix); ok {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 255 {
			return n
		}
	}
	return 0
}

// fixtureGH is the fixture's gh line: its one call's answer, or GH's Error when it gave none.
func fixtureGH(in Input) string {
	g := &report.GH{Host: in.Host, Store: in.Store, State: in.Getenv(envGHState)}
	if v, ok := g.Call(report.GHSeconds, report.Text, fixtureGHArgs...).(string); ok {
		return "gh = " + strings.TrimSuffix(v, "\n")
	}
	return "gh error = " + g.Error
}
