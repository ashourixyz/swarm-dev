package idleslots

// This file holds flow_idle_slots.py's spans: the ok lines of events.tsv (:100-106), the events
// each story and conductor has (:141-160), each conductor's runs (:162-171), each build's start and
// end (:173-191), when a close sent a story back to ready (:193-198), whether a build ran since a
// time (:200-203), and the spans a story waited ready before a build (:205-222). Nothing runs it
// yet: flow_idle_slots.py is the copy that runs.

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// The events.tsv columns the spans read, and the width of a row they read.
const (
	spansTimeCol   = 0
	spansCmdCol    = 1
	spansTargetCol = 2
	spansRowWidth  = 5
)

// The commands and outcomes the spans read.
const (
	spansOK        = "ok"
	spansOKOpen    = "ok ("
	spansReopened  = "ok (reopened)"
	spansFinished  = "ok (finished"
	spansUnblock   = "unblock"
	spansReset     = "reset"
	spansResetHeld = "reset:held"
	spansReconcile = "reconcile"
	spansReview    = "review"
	spansKept      = "kept"
	spansConduct   = "conduct"
	spansClose     = "close"
	spansReport    = "report"
	spansCmdSep    = ":" // close:<how> is a close too
)

// The names the backlog's conductor goes by, and the report file beside events.tsv.
const (
	spansBacklogKey    = "--backlog"       // conduct's target for it, which the spans key it by
	spansBacklogTarget = "backlog"         // a report event's target, and its report file's name
	spansConductPrefix = "conduct-"        // an epic's conductor is conduct-<epic>
	spansOldBacklog    = "conduct-backlog" // the backlog conductor's older agent name, still read
	spansReportSuffix  = ".report.md"
)

// spansMidnight makes an agents.tsv day a naive time: 00:00 local on it.
const spansMidnight = "T00:00:00"

// spansSecsPerMin is ready_wait_min's unit, in seconds.
const spansSecsPerMin = 60

// spansNanoSecs is os.path.getmtime's nanosecond, as Python adds st_mtime's parts.
const spansNanoSecs = 1e-9

// SpansEvent is one ok line of events.tsv: its time in epoch seconds, its command and target, and
// its outcome without the key=value tail. No reader reads its time's text or its pane.
type SpansEvent struct {
	Time                 float64
	Cmd, Target, Outcome string
}

// SpansRow is one of outcomes' rows, as flow_report.py hands it over, by the columns the spans read.
type SpansRow struct {
	Slug, Started, Date, Epic, ReadyWaitMin string
}

// SpansSpan is a time span, From to To in epoch seconds, of Key: a build or a ready wait of a story
// by its full name, or a run of a conductor by its key (an epic, or --backlog).
type SpansSpan struct {
	Key      string
	From, To float64
}

// SpansInput is what SpansRead reads.
type SpansInput struct {
	Store     iface.Store         // stats the conductors' report files
	ReportDir string              // events.tsv's folder, where conduct-<epic>.report.md sits
	Events    []SpansEvent        // SpansEvents' lines
	Rows      []SpansRow          // outcomes' rows, in agents.tsv order
	Full      func(string) string // a name's full name (idle_slots' full)
	Backlog   string              // the backlog conductor's name today (bash's conductor_name backlog)
	Hi        float64             // the window's end: a build or run with no end runs to it
}

// spansOwn is a build of a story: its start, its end, and its agents.tsv day when it has no start
// of its own ("" when it has one).
type spansOwn struct {
	from, to float64
	day      string
}

// Spans is what flow_idle_slots.py reads from the ok events and outcomes' rows. The maps are keyed
// as the Python keys them: a story by its full name, a conductor's starts and reports by conduct's
// target (an epic, or --backlog). Builds, Ready and each map's lists keep the Python's order.
type Spans struct {
	Readies  map[string][]float64 // ok unblock, reset, reset:held and `reconcile ... ok (reopened)`
	Reviews  map[string][]float64 // ok review and kept
	Closes   map[string][]float64 // ok close and close:<how>
	Stops    map[string][]float64 // what ends a build: its closes and `reconcile ... ok (finished...)`
	Conducts map[string][]float64 // ok conduct, by its target
	Reports  map[string][]float64 // the time a report event names, by its conductor's key
	Builds   []SpansSpan          // each build that has a start, in agents.tsv order
	Starts   map[string][]float64 // each story's builds' starts, in agents.tsv order
	EpicOf   map[string]string    // each story's epic as outcomes' rows give it
	Ready    []SpansSpan          // the waits before each build, the first builds' first
	own      map[string][]spansOwn
	in       SpansInput
}

// SpansEvents is events.tsv's ok lines as flow_idle_slots.py reads them: the file decoded with
// errors="ignore" and read in text mode, each line split at tabs, and a line kept when it has five
// columns, its outcome is ok or starts "ok (", and its time parses. A missing file (a failed stat,
// as os.path.exists reads one) has no lines; a file there that cannot be read is an error, where
// Python stops.
func SpansEvents(st iface.Store, path string) ([]SpansEvent, error) {
	if _, err := st.Stat(path); err != nil {
		return nil, nil
	}
	b, err := st.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var evs []SpansEvent
	for _, line := range pytext.Lines(pytext.Text(b, pytext.DecodeIgnore)) {
		e := strings.Split(strings.TrimRight(line, "\n"), "\t")
		o := eventsoutcome.Outcome(e)
		if len(e) != spansRowWidth || (o != spansOK && !strings.HasPrefix(o, spansOKOpen)) {
			continue
		}
		if t, ok := spansSecs(e[spansTimeCol]); ok {
			evs = append(evs, SpansEvent{Time: t, Cmd: e[spansCmdCol], Target: e[spansTargetCol], Outcome: o})
		}
	}
	return evs, nil
}

// spansSecs is secs: a time in epoch seconds, a naive one read in time.Local; false where Python's
// fromisoformat or timestamp raises ValueError.
func spansSecs(s string) (float64, bool) {
	d, ok := pyfmt.FromISO(s)
	if !ok {
		return 0, false
	}
	t, err := pyfmt.Timestamp(d)
	return t, err == nil
}

// spansReportTime is e[4][len("ok ("):-1] read by secs: the time inside a report's `ok (<time>)`.
func spansReportTime(o string) (float64, bool) {
	inner, ok := strings.CutPrefix(o, spansOKOpen)
	if !ok {
		return 0, false // "ok"[4:-1] is "", which does not parse
	}
	_, last := utf8.DecodeLastRuneInString(inner)
	return spansSecs(inner[:len(inner)-last])
}

// SpansRead reads the events and rows in as flow_idle_slots.py does (:141-222). It fails, as
// int(w) raises, when a story's first build has a ready_wait_min that int() does not read, with
// pyfmt.Int's error.
func SpansRead(in SpansInput) (*Spans, error) {
	s := &Spans{
		Readies: map[string][]float64{}, Reviews: map[string][]float64{}, Closes: map[string][]float64{},
		Stops: map[string][]float64{}, Conducts: map[string][]float64{}, Reports: map[string][]float64{},
		Starts: map[string][]float64{}, EpicOf: map[string]string{}, own: map[string][]spansOwn{}, in: in,
	}
	s.readEvents()
	starts := s.readBuilds()
	if err := s.readWaits(starts); err != nil {
		return nil, err
	}
	return s, nil
}

// readEvents files each event under its full name (:143-160), a conduct under its target alone.
func (s *Spans) readEvents() {
	full := s.in.Full
	for _, e := range s.in.Events {
		switch {
		case e.Cmd == spansUnblock || e.Cmd == spansReset || e.Cmd == spansResetHeld ||
			e.Cmd == spansReconcile && e.Outcome == spansReopened:
			k := full(e.Target)
			s.Readies[k] = append(s.Readies[k], e.Time)
		case e.Cmd == spansReview || e.Cmd == spansKept:
			k := full(e.Target)
			s.Reviews[k] = append(s.Reviews[k], e.Time)
		case e.Cmd == spansConduct:
			s.Conducts[e.Target] = append(s.Conducts[e.Target], e.Time)
		case strings.Split(e.Cmd, spansCmdSep)[0] == spansClose:
			k := full(e.Target)
			s.Closes[k] = append(s.Closes[k], e.Time)
			s.Stops[k] = append(s.Stops[k], e.Time)
		case e.Cmd == spansReconcile && strings.HasPrefix(e.Outcome, spansFinished):
			k := full(e.Target)
			s.Stops[k] = append(s.Stops[k], e.Time)
		case e.Cmd == spansReport:
			t, ok := spansReportTime(e.Outcome)
			if !ok {
				continue
			}
			k := e.Target
			if k == spansBacklogTarget {
				k = spansBacklogKey
			}
			s.Reports[k] = append(s.Reports[k], t)
		}
	}
}

// ConductorRuns is conductor_runs: each run of key's conductor (key --backlog for the backlog's),
// from an ok conduct to the first after it of its next conduct, an ok close of its agent, a report
// event for it and its report file's mtime, capped at the window's end. The backlog's agent is
// conduct-backlog or the backlog conductor's name today.
func (s *Spans) ConductorRuns(key string) []SpansSpan {
	var ends []float64
	file := key
	if key == spansBacklogKey {
		file = spansBacklogTarget
		ends = append(ends, s.Closes[spansOldBacklog]...)
		if s.in.Backlog != "" && s.in.Backlog != spansOldBacklog {
			ends = append(ends, s.Closes[s.in.Backlog]...)
		}
	} else {
		ends = append(ends, s.Closes[spansConductPrefix+key]...)
	}
	ends = append(ends, s.Reports[key]...)
	report := filepath.Join(s.in.ReportDir, spansConductPrefix+file+spansReportSuffix)
	if info, err := s.in.Store.Stat(report); err == nil {
		m := info.ModTime()
		ends = append(ends, float64(m.Unix())+float64(m.Nanosecond())*spansNanoSecs)
	}
	starts := slices.Clone(s.Conducts[key])
	slices.Sort(starts)
	runs := make([]SpansSpan, 0, len(starts))
	for i, from := range starts {
		to := s.in.Hi
		for _, t := range slices.Concat(ends, starts[i+1:]) {
			if t > from && t < to {
				to = t
			}
		}
		runs = append(runs, SpansSpan{Key: key, From: from, To: to})
	}
	return runs
}

// readBuilds reads each build in agents.tsv order (:173-191) and returns the stories that have a
// start, in the order the Python's starts dict holds them. A build runs from its started, or with
// none from 00:00 local on its agents.tsv day and no earlier than its story's build before it ended,
// to its first stop no earlier build of its story took, up to the story's next known start (a stop
// at that start is this build's: the retry started once it closed), else to that start, else to the
// window's end. Stops are taken by index, so two in one second end two builds.
func (s *Spans) readBuilds() []string {
	var keys []string
	bySlug := map[string][]SpansRow{}
	for _, r := range s.in.Rows {
		k := s.in.Full(r.Slug)
		if _, ok := bySlug[k]; !ok {
			keys = append(keys, k)
		}
		bySlug[k] = append(bySlug[k], r)
	}
	var started []string
	for _, slug := range keys {
		rs := bySlug[slug]
		known := make([]*float64, len(rs))
		for i, r := range rs {
			if t, ok := spansSecs(r.Started); ok {
				known[i] = &t
			}
		}
		taken := map[int]bool{}
		var ended *float64
		for i, r := range rs {
			from, day, ok := spansBuildStart(known[i], r.Date, ended)
			if !ok {
				continue
			}
			upto := s.in.Hi
			for _, k := range known[i+1:] {
				if k != nil {
					upto = *k
					break
				}
			}
			to, at := upto, -1
			for k, t := range s.Stops[slug] {
				if from <= t && t <= upto && !taken[k] && (at < 0 || t < to) {
					to, at = t, k
				}
			}
			taken[at] = true // as taken.add(None): a build with no stop marks no stop
			ended = &to
			s.Builds = append(s.Builds, SpansSpan{Key: slug, From: from, To: to})
			if _, ok := s.Starts[slug]; !ok {
				started = append(started, slug)
			}
			s.Starts[slug] = append(s.Starts[slug], from)
			s.own[slug] = append(s.own[slug], spansOwn{from: from, to: to, day: day})
		}
	}
	return started
}

// spansBuildStart is a build's start: its known start, else 00:00 local on its agents.tsv day and
// no earlier than ended, the end of its story's build before it. day is the agents.tsv day of a
// build with no known start, and "" for one with; ok is false when neither parses.
func spansBuildStart(known *float64, date string, ended *float64) (from float64, day string, ok bool) {
	if known != nil {
		return *known, "", true
	}
	from, ok = spansSecs(date + spansMidnight)
	if !ok {
		return 0, "", false
	}
	if ended != nil {
		from = math.Max(from, *ended)
	}
	return from, date, true
}

// sentBack is sent_back: whether the close at c sent the story back to ready. It did unless it is
// the first close after a review or kept event since the build before it started, which leaves the
// story in review; a kept event and its close share a second.
func (s *Spans) sentBack(slug string, c float64) bool {
	last := math.Inf(-1)
	for _, b := range s.Starts[slug] {
		if b <= c && b > last {
			last = b
		}
	}
	since, found := math.Inf(-1), false
	for _, r := range s.Reviews[slug] {
		if last <= r && r <= c {
			since, found = math.Max(since, r), true
		}
	}
	if !found {
		return true
	}
	for _, x := range s.Closes[slug] {
		if since <= x && x < c {
			return true
		}
	}
	return false
}

// Readied is readied: the times slug went ready, its ready events and then each close that sent it
// back.
func (s *Spans) Readied(slug string) []float64 {
	out := slices.Clone(s.Readies[slug])
	for _, c := range s.Closes[slug] {
		if s.sentBack(slug, c) {
			out = append(out, c)
		}
	}
	return out
}

// BuiltSince is built_since: whether a build of slug ran past t and started at t or later, or has
// no start of its own and an agents.tsv day of day or later. A build the readying close ended (it
// ends at t) is before it, however short.
func (s *Spans) BuiltSince(slug string, t float64, day string) bool {
	for _, b := range s.own[slug] {
		if b.to > t && (b.from >= t || b.day != "" && b.day >= day) {
			return true
		}
	}
	return false
}

// readWaits reads each story's epic and the waits before its builds (:205-222). The first wait runs
// from its first build's start less that build's ready_wait_min, or from the last time before it
// that the story was readied when that is later, to that start; each later one from the last time
// it was readied since the build before (after its start, up to and at the next start) to the next
// build's start.
func (s *Spans) readWaits(started []string) error {
	type first struct {
		at   float64
		wait string
	}
	var order []string
	earliest := map[string]first{}
	for _, r := range s.in.Rows {
		k := s.in.Full(r.Slug)
		if r.Epic != "" {
			s.EpicOf[k] = r.Epic
		} else if _, ok := s.EpicOf[k]; !ok {
			s.EpicOf[k] = ""
		}
		t, ok := spansSecs(r.Started)
		if !ok {
			continue
		}
		if e, seen := earliest[k]; !seen || t < e.at {
			if !seen {
				order = append(order, k)
			}
			earliest[k] = first{at: t, wait: r.ReadyWaitMin}
		}
	}
	for _, slug := range order {
		t, w := earliest[slug].at, earliest[slug].wait
		var cands []float64
		for _, x := range s.Readied(slug) {
			if x < t {
				cands = append(cands, x)
			}
		}
		if w != "" {
			n, err := pyfmt.Int(w)
			if err != nil {
				return err
			}
			cands = append(cands, t-spansMinutes(n))
		}
		if len(cands) > 0 {
			s.Ready = append(s.Ready, SpansSpan{Key: slug, From: slices.Max(cands), To: t})
		}
	}
	for _, slug := range started {
		bs := slices.Sorted(slices.Values(s.Starts[slug]))
		for i := 1; i < len(bs); i++ {
			prev, b0 := bs[i-1], bs[i]
			from, found := math.Inf(-1), false
			for _, x := range s.Readied(slug) {
				if prev < x && x <= b0 {
					from, found = math.Max(from, x), true
				}
			}
			if found {
				s.Ready = append(s.Ready, SpansSpan{Key: slug, From: from, To: b0})
			}
		}
	}
	return nil
}

// spansMinutes is 60 * int(w) as a float. Python converts the exact int, rounded once; so does
// this while 60 * n fits a Go int (n up to about 1.5e17 minutes). Past that it multiplies n's
// float, which can differ from Python in the last bit.
func spansMinutes(n int) float64 {
	if n > math.MaxInt/spansSecsPerMin || n < math.MinInt/spansSecsPerMin {
		return float64(n) * spansSecsPerMin
	}
	return float64(n * spansSecsPerMin)
}
