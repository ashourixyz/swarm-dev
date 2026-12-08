package leadqueue

// noagent.go is flow_lead_queue.py:188-322, the no-agent table: how long a started story waits for
// the lead with no agent on it, from the events that explain the missing agent to the lead-woken
// line that names its kind. Its board reads go through NoAgentBoard, which *Board satisfies.

import (
	"fmt"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// NoAgentBoard is the board reads the no-agent table makes: whether a story's alert still waits
// (ready, not held, of a kind in kinds or of no kind), a story's epic ("" for none or no story) and
// the board's story slugs.
type NoAgentBoard interface {
	AlertWaiting(slug string, kinds []string) (bool, error)
	StoryEpic(slug string) (string, error)
	Stories() ([]string, error)
}

// NoAgentInput is what NoAgent reads. Each row is an events.tsv line of five fields, its outcome
// (row[4]) without its key=value tail, as the waits table reads them. Stop is the waits table's stop,
// a Unix time. Name is agent_name with its limit, report.AgentNameCut.
type NoAgentInput struct {
	Rows         [][]string
	Starts       []string // the commands whose ok line starts an agent (bash's NO_AGENT_STARTS)
	NameMax      string   // the agent name limit's raw value from the environment, "" when unset
	Kinds        []string // the story kinds an agent builds (bash's AGENT_KINDS)
	Since, Until string   // the window's local days, YYYY-MM-DD
	Stop         float64
	Board        NoAgentBoard
	Name         func(slug string, limit int) string
}

// The outcomes of a lead-woken line that wake the lead for a no-agent item, and the item's kind.
var noAgentWoken = map[string]string{
	"ok (no-agent)":       "no-agent",
	"ok (step-up failed)": "step-up-failed",
	"ok (no-review)":      "no-review",
}

// The commands whose slug may be a story's that no board file names any more.
var noAgentSlugCmds = map[string]bool{"lead-woken": true, "no-agent": true, "step-up:failed": true, "review-agent": true}

// noAgentHeader is the table's header line.
const noAgentHeader = "no_agent_day\titems\tmedian_min\tmax_min\twoken_while_working\topen"

// noAgentNone is what a column with nothing in it prints.
const noAgentNone = "-"

// noAgentMinute is the seconds in a minute, which the table's waits are counted in.
const noAgentMinute = 60

// NoAgent is the no-agent table's lines as Python prints them: a header and one line per local day,
// or none when the window has no item and no wake. A NameMax that int() refuses fails first with
// Python's ValueError text, for the section to print below the waits table, which Python has printed
// by then. A board read or a time Python cannot turn into a day fails too.
func NoAgent(in NoAgentInput) ([]string, error) {
	limit := report.AgentNameMax
	if in.NameMax != "" {
		n, err := pyfmt.Int(in.NameMax)
		if err != nil {
			return nil, err
		}
		limit = n
	}
	own, err := noAgentOwners(in, limit)
	if err != nil {
		return nil, err
	}
	s := noAgentScan{own: own, starts: noAgentSet(in.Starts), builder: map[string]bool{},
		built: map[string]bool{}, reopened: map[string]bool{}, board: in.Board}
	for _, f := range in.Rows {
		if err := s.row(f); err != nil {
			return nil, err
		}
	}
	for _, slug := range s.pending.keys {
		p := s.pending.at[slug]
		if p.kind == "" || !s.built[slug] {
			continue
		}
		waiting, err := in.Board.AlertWaiting(slug, in.Kinds)
		if err != nil {
			return nil, err
		}
		if waiting {
			s.alerts = append(s.alerts, noAgentAlert{start: p.start, name: p.kind + ":" + slug})
		}
	}
	return noAgentTable(s.alerts, s.working, in)
}

// noAgentOwner is the story an agent name belongs to, and whether it is that story's review agent.
type noAgentOwner struct {
	slug   string
	review bool
}

// noAgentOwners maps each agent name a line may give to its story: every slug is its own story's
// first, so a story named review-<x> is never taken for x's review agent; then, in slug order, each
// slug's agent name, review-<slug> and review-<slug>'s agent name, each kept where no earlier entry
// has it.
func noAgentOwners(in NoAgentInput, limit int) (map[string]noAgentOwner, error) {
	slugs := map[string]bool{}
	for _, f := range in.Rows {
		if noAgentSlugCmds[f[1]] {
			slugs[f[2]] = true
		}
	}
	stories, err := in.Board.Stories()
	if err != nil {
		return nil, err
	}
	for _, s := range stories {
		slugs[s] = true
	}
	own := map[string]noAgentOwner{}
	sorted := make([]string, 0, len(slugs))
	for s := range slugs {
		own[s] = noAgentOwner{slug: s}
		sorted = append(sorted, s)
	}
	sort.Strings(sorted) // byte order of UTF-8 is code point order, as Python sorts
	for _, s := range sorted {
		for _, n := range []noAgentOwner{{in.Name(s, limit), false}, {"review-" + s, true}, {in.Name("review-"+s, limit), true}} {
			if _, ok := own[n.slug]; !ok {
				own[n.slug] = noAgentOwner{slug: s, review: n.review}
			}
		}
	}
	return own, nil
}

// noAgentPending is an item the scan has started the clock on: when, and its kind once a no-agent,
// step-up:failed or failed start line came ("" until then, Python's None).
type noAgentPending struct {
	start float64
	kind  string
}

// noAgentQueue is the pending items in the order Python's dict holds them: a new slug goes last, a
// slug set again keeps its place, and one removed and set again goes last.
type noAgentQueue struct {
	keys []string
	at   map[string]noAgentPending
}

func (q *noAgentQueue) get(slug string) (noAgentPending, bool) {
	p, ok := q.at[slug]
	return p, ok
}

func (q *noAgentQueue) set(slug string, p noAgentPending) {
	if q.at == nil {
		q.at = map[string]noAgentPending{}
	}
	if _, ok := q.at[slug]; !ok {
		q.keys = append(q.keys, slug)
	}
	q.at[slug] = p
}

func (q *noAgentQueue) pop(slug string) (noAgentPending, bool) {
	p, ok := q.at[slug]
	if ok {
		delete(q.at, slug)
		for i, k := range q.keys {
			if k == slug {
				q.keys = append(q.keys[:i], q.keys[i+1:]...)
				break
			}
		}
	}
	return p, ok
}

// noAgentAlert is an item measured or left open: its start, its end (0 for none, as Python's
// `end or stop` reads a zero end as none too) and its kind:slug.
type noAgentAlert struct {
	start, end float64
	name       string
}

// noAgentScan is the loop's state over the rows, as Python names it.
type noAgentScan struct {
	own                      map[string]noAgentOwner
	starts                   map[string]bool
	pending                  noAgentQueue
	builder, built, reopened map[string]bool
	alerts                   []noAgentAlert
	working                  []float64
	board                    NoAgentBoard
}

// row reads one events row into the scan.
func (s *noAgentScan) row(f []string) error {
	cmd, name, outcome := f[1], f[2], f[4] // outcome-scan: ok events.tsv's rows as the waits table parses them, the outcome's tail already cut
	ok := strings.HasPrefix(outcome, "ok")
	if cmd == "upgrade" && ok {
		return s.upgrade(name)
	}
	owner, known := s.own[name]
	if !known {
		return nil
	}
	t, parsed := pyfmt.FromISO(f[0])
	if !parsed {
		return nil
	}
	at, err := pyfmt.Timestamp(t)
	if err != nil {
		return nil // Python's ValueError, which the loop skips the line on
	}
	slug, base := owner.slug, strings.SplitN(cmd, ":", 2)[0]
	switch {
	case cmd == "lead-woken":
		kind := noAgentWoken[outcome]
		if kind == "no-agent" && s.builder[slug] {
			s.working = append(s.working, at)
		}
		if p, waits := s.pending.get(slug); kind != "" && waits {
			s.pending.pop(slug)
			s.alerts = append(s.alerts, noAgentAlert{start: p.start, end: at, name: kind + ":" + slug})
		}
	case (base == "step-up" || base == "_step-up") && !ok && cmd != "step-up:failed":
	case cmd == "reconcile" && outcome == "ok (reopened)":
		s.pending.pop(slug)
		s.reopened[slug] = true
	case cmd == "no-agent" || cmd == "step-up:failed" || s.starts[base] && !ok:
		s.missing(cmd, owner, at)
	case s.starts[base]:
		s.pending.pop(slug)
		delete(s.reopened, slug)
		if !owner.review && cmd != "review-agent" {
			s.builder[slug] = true
			s.built[slug] = true
		}
	case base == "close" && ok:
		if !s.reopened[slug] {
			s.pending.set(slug, noAgentPending{start: at})
		}
		if !owner.review {
			s.builder[slug] = false
		}
	case (cmd == "review" || cmd == "kept") && ok:
		if _, waits := s.pending.get(slug); waits {
			s.pending.set(slug, noAgentPending{start: at})
		}
	case base == "tell" && ok || cmd == "hold":
		s.pending.pop(slug)
	}
	return nil
}

// upgrade ends, unmeasured, each pending item but a failed step-up whose story's epic is epic, or
// whose story has none when epic is backlog, or every one when epic is -.
func (s *noAgentScan) upgrade(epic string) error {
	var gone []string
	for _, slug := range s.pending.keys {
		if s.pending.at[slug].kind == "step-up-failed" {
			continue
		}
		e, err := s.board.StoryEpic(slug) // Python reads it even for -, as it builds the pair first
		if err != nil {
			return err
		}
		if e == "" {
			e = "backlog"
		}
		if epic == "-" || epic == e {
			gone = append(gone, slug)
		}
	}
	for _, slug := range gone {
		s.pending.pop(slug)
	}
	return nil
}

// missing reads a no-agent line, a step-up:failed line or a failed start, each a sign no agent works
// on the story.
func (s *noAgentScan) missing(cmd string, owner noAgentOwner, at float64) {
	slug := owner.slug
	marker := cmd == "no-agent" || cmd == "step-up:failed"
	if cmd == "step-up:failed" {
		s.builder[slug] = false
	}
	if s.reopened[slug] {
		return
	}
	if !marker && s.builder[slug] {
		// The builder runs, so the poll stays quiet: start the clock only when nothing waits.
		if _, waits := s.pending.get(slug); !waits {
			s.pending.set(slug, noAgentPending{start: at})
		}
		return
	}
	kind := "no-agent"
	switch {
	case cmd == "step-up:failed":
		kind = "step-up-failed"
	case owner.review || cmd == "review-agent":
		kind = "no-review"
	}
	p, waits := s.pending.get(slug)
	if !waits {
		p = noAgentPending{start: at}
	}
	if kind != "no-agent" && p.kind != kind {
		p = noAgentPending{start: at, kind: kind}
	}
	if p.kind == "" {
		p.kind = kind
	}
	s.pending.set(slug, p)
}

// noAgentDay is one local day's items (minutes waited, and the kind:slug of an open one, "" for
// one that ended) and its no-agent wakes while a builder worked.
type noAgentDay struct {
	mins  []float64
	open  []string
	woken int
}

// noAgentTable is the per-day lines: each item by the local day it entered, each working wake by
// the local day of the wake, only those days within since and until.
func noAgentTable(alerts []noAgentAlert, working []float64, in NoAgentInput) ([]string, error) {
	days := map[string]*noAgentDay{}
	dayOf := func(at float64) (*noAgentDay, error) {
		t, err := pyfmt.FromTimestamp(at)
		if err != nil {
			return nil, err
		}
		day := pyfmt.Date(t)
		if day < in.Since || day > in.Until {
			return nil, nil
		}
		if days[day] == nil {
			days[day] = &noAgentDay{}
		}
		return days[day], nil
	}
	for _, a := range alerts {
		d, err := dayOf(a.start)
		if err != nil {
			return nil, err
		}
		if d == nil {
			continue
		}
		end := a.end
		if end == 0 || in.Stop < end {
			end = in.Stop
		}
		d.mins = append(d.mins, (end-a.start)/noAgentMinute)
		if a.end == 0 || a.end > in.Stop {
			d.open = append(d.open, a.name)
		}
	}
	for _, at := range working {
		d, err := dayOf(at)
		if err != nil {
			return nil, err
		}
		if d == nil {
			continue
		}
		d.woken++
	}
	return noAgentLines(days)
}

// noAgentLines prints the days in order under the header, or nothing for no day.
func noAgentLines(days map[string]*noAgentDay) ([]string, error) {
	if len(days) == 0 {
		return nil, nil
	}
	order := make([]string, 0, len(days))
	for day := range days {
		order = append(order, day)
	}
	sort.Strings(order)
	lines := []string{noAgentHeader}
	for _, day := range order {
		d := days[day]
		med, top := noAgentNone, noAgentNone
		if len(d.mins) > 0 {
			m, err := pyfmt.Median(d.mins)
			if err != nil {
				return nil, err
			}
			most := d.mins[0]
			for _, x := range d.mins[1:] {
				if x > most {
					most = x
				}
			}
			med, top = pyfmt.Fixed(m, 0), pyfmt.Fixed(most, 0)
		}
		open := noAgentNone
		if len(d.open) > 0 {
			sort.Strings(d.open)
			open = strings.Join(d.open, ",")
		}
		lines = append(lines, fmt.Sprintf("%s\t%d\t%s\t%s\t%d\t%s", day, len(d.mins), med, top, d.woken, open))
	}
	return lines, nil
}

// noAgentSet is words as a set.
func noAgentSet(words []string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, w := range words {
		set[w] = true
	}
	return set
}
