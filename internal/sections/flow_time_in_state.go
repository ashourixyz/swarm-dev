package sections

import (
	"cmp"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowTimeInStateName is the flow section's name, and its marker bin/sections/flow/time_in_state.
const flowTimeInStateName = "time_in_state"

// flowTimeInStateAll is the name of the row that counts every PR and every wait in the window.
const flowTimeInStateAll = "all"

// flowTimeInStateHeld is the state after the phases: the minutes a story waited ready, held, before
// its first build.
const flowTimeInStateHeld = "held"

// flowTimeInStateHeader is the section's header line.
const flowTimeInStateHeader = "epic\tprs\thours\tlargest_first\tready_wait_median\tready_wait_p90\t" +
	"green_to_review_median\tgreen_to_review_p90\treview_wait_median\treview_wait_p90"

// outcomes' columns the section reads.
const (
	flowTimeInStatePR       = "pr"
	flowTimeInStateBuilding = "building_min"
	flowTimeInStateStarted  = "started"
	flowTimeInStateDate     = "date"
	flowTimeInStateSlug     = "slug"
	flowTimeInStateEpic     = "epic"
	flowTimeInStateHeldMin  = "held_min"
	flowTimeInStateReady    = "ready_wait_min"
	flowTimeInStateGreen    = "green_to_review_min"
	flowTimeInStateReview   = "review_wait_min"
	flowTimeInStateMin      = "_min" // a phase's column is <phase>_min
)

// flowTimeInStateMinutes is the minutes in an hour, and flowTimeInStatePercent a whole share.
const (
	flowTimeInStateMinutes = 60
	flowTimeInStatePercent = 100
)

func init() {
	Register(FlowRunner, flowTimeInStateName, Section{Run: flowTimeInState})
}

// flowTimeInState is the time_in_state flow section: one TSV row per epic, then all; with --epic, that
// epic's row alone. The five phases (report.Phases) sum over the outcomes rows whose phase minutes are
// known (a merged PR): each PR counts once, by its build that started first, as a retried PR repeats
// its phases on every build, and in the window when that build is dated in it: never by a retry's
// partial minutes. held is over the same PRs: each of their stories' held_min (on its earliest build,
// as a step-up rung keeps attempts 1 and its own held_min) once, so the six states share one
// population. A row gives its PRs, the hours in all six states, and each state as
// <state>:<hours>h/<share of those hours>%, largest first (a tie in outcomes' column order, held
// last). Then ready_wait's median and p90 (nearest rank) in minutes, over the stories whose first
// build (the slug's earliest started) is dated in the window and has a ready_wait_min, merged or not
// (empty with none); an epic with those alone still gets a row. Then green_to_review's median and p90
// over the row's merged PRs (the ones the phases count) that have a green_to_review_min, and last
// review_wait's over the same PRs (each empty with none).
//
// It reads no file and calls no gh. Where flow_time_in_state.py raised (a column outcomes' header
// lacks, an int() of a value that is no whole number), it fails through Fail with Python's message,
// after the lines the Python printed before it. It compares text byte by byte, which is Python's
// code-point order for valid UTF-8 text.
func flowTimeInState(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = io.WriteString(in.Stderr, flowTimeInStateName+": "+err.Error()+"\n")
		return 2
	}
	r := flowTimeInStateReport{out: in.Stdout, since: f.Args[0].Value, until: f.Args[1].Value}
	if err := r.run(f.Rows, f.Args[2].Value); err != nil {
		if _, ok := err.(flowTimeInStateRaise); ok {
			return in.Fail(err.Error())
		}
		return 1
	}
	return 0
}

// flowTimeInStateRaise is an exception the Python raised, by its str(): the section fails with it.
type flowTimeInStateRaise string

func (e flowTimeInStateRaise) Error() string { return string(e) }

// flowTimeInStateRow is one of outcomes' rows.
type flowTimeInStateRow []Field

// get is r[key]: a KeyError, whose str() is the key's repr, when outcomes' header has no such column.
func (r flowTimeInStateRow) get(key string) (string, error) {
	for _, f := range r {
		if f.Key == key {
			return f.Value, nil
		}
	}
	return "", flowTimeInStateRaise(pyfmt.Repr(key))
}

// opt is r.get(key) for a truth test: "" when the column is missing.
func (r flowTimeInStateRow) opt(key string) string {
	v, _ := r.get(key)
	return v
}

// num is int(r[key]).
func (r flowTimeInStateRow) num(key string) (int, error) {
	v, err := r.get(key)
	if err != nil {
		return 0, err
	}
	n, err := pyfmt.Int(v)
	if err != nil {
		return 0, flowTimeInStateRaise(err.Error())
	}
	return n, nil
}

// flowTimeInStateByKey is a Python dict of rows: its keys in the order each was first set.
type flowTimeInStateByKey struct {
	keys []string
	rows map[string]flowTimeInStateRow
}

// set keeps row as key's: in key's first place when it already has one.
func (m *flowTimeInStateByKey) set(key string, row flowTimeInStateRow) {
	if m.rows == nil {
		m.rows = map[string]flowTimeInStateRow{}
	}
	if _, ok := m.rows[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.rows[key] = row
}

// earlier is whether key has no row yet, or row started before key's row: Python's
// `k not in m or r["started"] < m[k]["started"]`.
func (m *flowTimeInStateByKey) earlier(key string, row flowTimeInStateRow) (bool, error) {
	held, ok := m.rows[key]
	if !ok {
		return true, nil
	}
	started, err := row.get(flowTimeInStateStarted)
	if err != nil {
		return false, err
	}
	return started < held.opt(flowTimeInStateStarted), nil
}

// flowTimeInStateReport is one run of the section.
type flowTimeInStateReport struct {
	out          io.Writer
	since, until string
	window       []flowTimeInStateRow // each PR's first build, dated in the window
	held         map[string]int       // each slug's held_min, on its earliest build
	waits        []flowTimeInStateRow // each slug's earliest build, dated in the window, with a ready_wait_min
	groups       map[string][]flowTimeInStateRow
}

// inWindow is `since <= r["date"] <= until`.
func (t *flowTimeInStateReport) inWindow(r flowTimeInStateRow) (bool, error) {
	d, err := r.get(flowTimeInStateDate)
	if err != nil {
		return false, err
	}
	return t.since <= d && d <= t.until, nil
}

// run prints the section over rows: the header, then each row as soon as it is whole, so a failure
// comes after the rows before it, as the Python printed them.
func (t *flowTimeInStateReport) run(rows [][]Field, epic string) error {
	if err := t.read(rows); err != nil {
		return err
	}
	if _, err := io.WriteString(t.out, flowTimeInStateHeader+"\n"); err != nil {
		return err
	}
	type group struct {
		name string
		rows []flowTimeInStateRow
		all  bool // the all row, which alone takes every wait, so an epic named all keeps its own
	}
	var gs []group
	if epic != "" {
		gs = []group{{name: epic, rows: t.groups[epic]}}
	} else {
		for _, name := range slices.Sorted(maps.Keys(t.groups)) {
			gs = append(gs, group{name: name, rows: t.groups[name]})
		}
		gs = append(gs, group{name: flowTimeInStateAll, rows: t.window, all: true})
	}
	for _, g := range gs {
		line, err := t.line(g.name, g.rows, g.all)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(t.out, line+"\n"); err != nil {
			return err
		}
	}
	return nil
}

// read finds each PR's first build in the window, each slug's held_min and the waits, and groups the
// window's builds by epic, in the order the Python took them, so the first failure is the Python's.
func (t *flowTimeInStateReport) read(in [][]Field) error {
	rows := make([]flowTimeInStateRow, len(in))
	for i, r := range in {
		rows[i] = r
	}
	var first, earliest flowTimeInStateByKey
	for _, r := range rows {
		pr, err := r.get(flowTimeInStatePR)
		if err != nil {
			return err
		}
		if pr == "" {
			continue
		}
		if b, err := r.get(flowTimeInStateBuilding); err != nil || b == "" {
			if err != nil {
				return err
			}
			continue
		}
		k := report.PRKey(pr)
		if ok, err := first.earlier(k, r); err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		first.set(k, r)
	}
	for _, k := range first.keys {
		ok, err := t.inWindow(first.rows[k])
		if err != nil {
			return err
		}
		if ok {
			t.window = append(t.window, first.rows[k])
		}
	}
	for _, r := range rows {
		s, err := r.get(flowTimeInStateStarted)
		if err != nil {
			return err
		}
		if s == "" {
			continue
		}
		slug, err := r.get(flowTimeInStateSlug)
		if err != nil {
			return err
		}
		ok, err := earliest.earlier(slug, r)
		if err != nil {
			return err
		}
		if ok {
			earliest.set(slug, r)
		}
	}
	t.held = map[string]int{}
	for _, slug := range earliest.keys {
		r := earliest.rows[slug]
		if r.opt(flowTimeInStateHeldMin) == "" {
			continue
		}
		n, err := r.num(flowTimeInStateHeldMin)
		if err != nil {
			return err
		}
		t.held[slug] = n
	}
	for _, slug := range earliest.keys {
		r := earliest.rows[slug]
		if r.opt(flowTimeInStateReady) == "" {
			continue
		}
		ok, err := t.inWindow(r)
		if err != nil {
			return err
		}
		if ok {
			t.waits = append(t.waits, r)
		}
	}
	t.groups = map[string][]flowTimeInStateRow{}
	for _, r := range t.waits {
		e, err := r.get(flowTimeInStateEpic)
		if err != nil {
			return err
		}
		if e != "" {
			t.groups[e] = nil
		}
	}
	for _, r := range t.window {
		e, err := r.get(flowTimeInStateEpic)
		if err != nil {
			return err
		}
		if e != "" {
			t.groups[e] = append(t.groups[e], r)
		}
	}
	return nil
}

// line is the row for group name over its PRs rs; all marks the all row.
func (t *flowTimeInStateReport) line(name string, rs []flowTimeInStateRow, all bool) (string, error) {
	var waits []int
	for _, r := range t.waits {
		if !all && r.opt(flowTimeInStateEpic) != name {
			continue
		}
		n, err := r.num(flowTimeInStateReady)
		if err != nil {
			return "", err
		}
		waits = append(waits, n)
	}
	states := append(report.Phases(), flowTimeInStateHeld)
	sums := map[string]int{}
	for _, p := range report.Phases() {
		for _, r := range rs {
			n, err := r.num(p + flowTimeInStateMin)
			if err != nil {
				return "", err
			}
			sums[p] += n
		}
	}
	slugs := map[string]bool{}
	for _, r := range rs {
		s, err := r.get(flowTimeInStateSlug)
		if err != nil {
			return "", err
		}
		if !slugs[s] {
			slugs[s] = true
			sums[flowTimeInStateHeld] += t.held[s]
		}
	}
	whole := 0
	for _, s := range states {
		whole += sums[s]
	}
	slices.SortStableFunc(states, func(a, b string) int { return cmp.Compare(sums[b], sums[a]) })
	parts := make([]string, len(states))
	for i, s := range states {
		share := 0.0
		if whole != 0 {
			share = float64(flowTimeInStatePercent*sums[s]) / float64(whole)
		}
		parts[i] = s + ":" + flowTimeInStateHours(sums[s]) + "h/" + pyfmt.Fixed(share, 0) + "%"
	}
	cells := []string{name, strconv.Itoa(len(rs)), flowTimeInStateHours(whole), strings.Join(parts, " ")}
	cells = append(cells, flowTimeInStateMedianP90(waits)...)
	for _, col := range []string{flowTimeInStateGreen, flowTimeInStateReview} {
		var mins []int
		for _, r := range rs {
			if r.opt(col) == "" {
				continue
			}
			n, err := r.num(col)
			if err != nil {
				return "", err
			}
			mins = append(mins, n)
		}
		cells = append(cells, flowTimeInStateMedianP90(mins)...)
	}
	return strings.Join(cells, "\t"), nil
}

// flowTimeInStateHours is minutes as hours, f"{minutes / 60:.1f}" with a ".0" cut.
func flowTimeInStateHours(minutes int) string {
	return strings.TrimSuffix(pyfmt.Fixed(float64(minutes)/flowTimeInStateMinutes, 1), ".0")
}

// flowTimeInStateMedianP90 is the median as :g and the nearest-rank p90 of mins, or two empty cells
// with none.
func flowTimeInStateMedianP90(mins []int) []string {
	if len(mins) == 0 {
		return []string{"", ""}
	}
	fs := make([]float64, len(mins))
	for i, m := range mins {
		fs[i] = float64(m)
	}
	// Neither fails: mins holds a value, and an int is never NaN.
	med, _ := pyfmt.Median(fs)
	p90, _ := pyfmt.P90(mins)
	return []string{pyfmt.G(med), strconv.Itoa(p90)}
}
