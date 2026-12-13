package leadqueue

// waits.go is the lead queue's own items, as flow_lead_queue.py:118-186 and :324-327 count them:
// events.tsv's rows, the stop, each item's wait from the line that enters it to the line that ends
// it, the per-day table and the closing row. The board reads go through waitsBoard, which board.go's
// Board gives.

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// waitsBoard is the board reads the waits take: still_waiting, blocked_now and costs_money.
type waitsBoard interface {
	StillWaiting(slug, what string) (bool, error)
	BlockedNow(slug string, heldBy bool) (bool, error)
	CostsMoney(slug string) (BoardCosts, error)
}

var _ waitsBoard = (*Board)(nil)

// events.tsv's columns, as ParseEvents gives a row: the time, the command, its slug, the pane, and
// the outcome without its tail.
const (
	waitsColTime    = 0
	waitsColCmd     = 1
	waitsColSlug    = 2
	waitsColOutcome = 4
	waitsFields     = 5
)

// The commands and words the waits read.
const (
	waitsOK         = "ok" // an outcome that starts with it is ok, "okay" too, as Python's startswith reads it
	waitsKept       = "kept"
	waitsStory      = "story" // a build's start
	waitsClose      = "close" // a close command's word before any ":"
	waitsImpossible = "close:impossible"
	waitsUnblock    = "unblock"
	waitsReview     = "review"
	waitsFinish     = "finish"
	waitsReconcile  = "reconcile"
	waitsCmdSep     = ":"
	waitsMergeAgent = "agent" // the merge setting under which a review enters only when it costs money
	waitsCostsOn    = "on"    // the merge_costs setting under which a readable money story's review enters not
	waitsNone       = "-"     // a column with nothing to show
	waitsSecsPerMin = 60
	waitsDays       = 1 // stop is this many days after --until's midnight
)

// waitsEnter is ENTER: each command that opens an item, to the item's kind.
var waitsEnter = map[string]string{
	"held":          "held",
	"escalated":     "escalated",
	waitsImpossible: "escalated",
	waitsKept:       waitsKept,
	waitsReview:     "merge",
}

// waitsLeave is LEAVE: the commands that end the item waiting for their slug. A merge line is one
// PR's, so it is not one.
var waitsLeave = map[string]bool{waitsFinish: true, "reset": true, "reset:held": true, "drop": true, waitsReconcile: true}

// The tables' header lines, as the Python prints them.
const (
	waitsDayHeader     = "day\titems\tmedian_min\tmax_min\topen"
	waitsClosingHeader = "items\tmedian_min\tp90_min\tmax_min"
)

// ReadEvents is events.tsv's text, read once as flow_lead_queue.py opens it: in text mode with
// errors="ignore", so a byte that is not UTF-8 is dropped and \r\n or a lone \r ends a line. A path
// os.path.exists calls missing (it cannot be stat'ed) reads as no text. Any other failed read
// fails, with Go's os error text where Python prints its OSError.
func ReadEvents(st iface.Store, events string) (string, error) {
	b, err := st.ReadFile(events)
	if err != nil {
		if _, serr := st.Stat(events); serr != nil {
			return "", nil
		}
		return "", err
	}
	return pytext.Text(b, pytext.DecodeIgnore), nil
}

// ParseEvents is the rows of events.tsv's text: each line of exactly 5 tab-separated fields, its
// first 4 fields and then its outcome without the key=value tail. Any other line is skipped.
func ParseEvents(text string) [][]string {
	var rows [][]string
	for _, line := range pytext.Lines(text) {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != waitsFields {
			continue
		}
		rows = append(rows, append(f[:waitsColOutcome:waitsColOutcome], eventsoutcome.Outcome(f)))
	}
	return rows
}

// Stop is stop: the earlier of now and local midnight the day after until, in epoch seconds, now
// as time.time() gives it. An until that fromisoformat cannot read fails with a text of the Go's own,
// where Python names the field it refused; swarm.sh flow passes only a real date with a day after it.
func Stop(until string, now time.Time) (float64, error) {
	d, ok := pyfmt.FromISO(until)
	if !ok {
		return 0, fmt.Errorf("--until %s is no date fromisoformat reads", strconv.Quote(until))
	}
	next, err := pyfmt.AddDays(d, waitsDays)
	if err != nil {
		return 0, err
	}
	end, err := pyfmt.Timestamp(next)
	if err != nil {
		return 0, err
	}
	return min(waitsSeconds(now), end), nil
}

// waitsSeconds is time.time() at now: CPython's seconds from nanoseconds, exact for a whole second
// and the nanoseconds' float divided by 1e9 otherwise. Past year 2262 the nanoseconds wrap, and no
// clock gives such a now.
func waitsSeconds(now time.Time) float64 {
	ns := now.UnixNano()
	if ns%int64(time.Second) == 0 {
		return float64(ns / int64(time.Second))
	}
	return float64(ns) / float64(time.Second)
}

// WaitsInput is what the waits read: events.tsv's rows as ParseEvents gives them, the board, the
// config's merge and merge_costs values ("" when unset), the stop, and the window's first and last
// local days.
type WaitsInput struct {
	Rows         [][]string
	Board        waitsBoard
	Merge        string
	MergeCosts   string
	Stop         float64
	Since, Until string
}

// Waits is the items that entered in the window, by the local day each entered.
type Waits struct {
	days map[string][]waitsItem
}

// waitsItem is one item in a day: the minutes it waited up to the stop, and its kind:slug when it
// was still open there ("" when it was not).
type waitsItem struct {
	mins float64
	open string
}

// waitsOpen is an item still waiting: its kind and when it entered.
type waitsOpen struct {
	kind  string
	start float64
}

// waitsDone is an item with its wait known: when it entered, when it ended (ended false where
// Python's end is None), and its kind:slug.
type waitsDone struct {
	start, end float64
	ended      bool
	name       string
}

// waitsState is the loop's state: waiting in the order Python's dict holds it (a slug goes to the
// end each time it enters), the items done, keeping (the slugs whose keeping close is still to
// come) and dropped (a kept item's slug, to the last close since that may have dropped its build).
type waitsState struct {
	in      WaitsInput
	waiting map[string]waitsOpen
	order   []string
	done    []waitsDone
	keeping map[string]bool
	dropped map[string]float64
}

// NewWaits runs the waits over in's rows and keeps the items that entered between in.Since and
// in.Until. A board read that fails, or an item's start that has no local day in years 1..9999,
// fails with that error, as the Python raises it.
func NewWaits(in WaitsInput) (*Waits, error) {
	s := &waitsState{in: in, waiting: map[string]waitsOpen{}, keeping: map[string]bool{}, dropped: map[string]float64{}}
	last := waitsLast(in.Rows)
	for n, f := range in.Rows {
		if err := s.step(n, f, last); err != nil {
			return nil, err
		}
	}
	if err := s.finish(); err != nil {
		return nil, err
	}
	w := &Waits{days: map[string][]waitsItem{}}
	for _, d := range s.done {
		dt, err := pyfmt.FromTimestamp(d.start)
		if err != nil {
			return nil, err
		}
		day := pyfmt.Date(dt)
		if day < in.Since || day > in.Until {
			continue
		}
		// Python's `end or stop`: an end of 0.0, the epoch itself, reads as none.
		set := d.ended && d.end != 0
		end, open := in.Stop, d.name
		if set {
			end = min(d.end, in.Stop)
			if d.end <= in.Stop {
				open = ""
			}
		}
		w.days[day] = append(w.days[day], waitsItem{mins: (end - d.start) / waitsSecsPerMin, open: open})
	}
	return w, nil
}

// waitsLast is last: for each (kept or story, slug), the index of the slug's last ok line of that
// command. Only a slug's last kept line after its last story line is the current build's.
func waitsLast(rows [][]string) map[[2]string]int {
	last := map[[2]string]int{}
	for n, f := range rows {
		if cmd := f[waitsColCmd]; (cmd == waitsKept || cmd == waitsStory) && strings.HasPrefix(eventsoutcome.Outcome(f), waitsOK) {
			last[[2]string{cmd, f[waitsColSlug]}] = n
		}
	}
	return last
}

// step reads row n, f, as the Python's loop body does.
func (s *waitsState) step(n int, f []string, last map[[2]string]int) error {
	cmd, slug := f[waitsColCmd], f[waitsColSlug]
	base, _, _ := strings.Cut(cmd, waitsCmdSep)
	// keep_build logs its kept line inside a close, so the slug's next close line, whatever its
	// outcome, is that keeping close's own.
	if s.keeping[slug] && base == waitsClose {
		delete(s.keeping, slug)
		return nil
	}
	if !strings.HasPrefix(eventsoutcome.Outcome(f), waitsOK) {
		return nil
	}
	d, ok := pyfmt.FromISO(f[waitsColTime])
	if !ok {
		return nil
	}
	at, err := pyfmt.Timestamp(d)
	if err != nil {
		return nil // a ValueError, which the Python's except skips
	}
	cur, waiting := s.waiting[slug]
	kept := waiting && cur.kind == waitsKept
	if cmd == waitsKept {
		return s.keptLine(n, slug, at, last)
	}
	if kept && cmd == waitsUnblock {
		s.pop(slug)
		delete(s.dropped, slug)
		return nil
	}
	if kept && base == waitsClose && cmd != waitsImpossible {
		s.dropped[slug] = at // the last close: one that drops nothing (gh down) may come before it
		return nil
	}
	dropAt, dropped := s.dropped[slug]
	_, enters := waitsEnter[cmd]
	switch {
	case kept && dropped && cmd == waitsStory:
		s.leave(slug, dropAt)
	case waiting && (waitsLeave[cmd] || (kept && enters)):
		end := at
		if waitsLeave[cmd] && dropped && cmd != waitsFinish && cmd != waitsReconcile {
			end = dropAt
		}
		s.leave(slug, end)
	}
	if _, still := s.waiting[slug]; !enters || still {
		return nil
	}
	// Under merge = agent a review waits on the user only for a story swarm.sh merge holds: one with
	// a money value, unless merge_costs = on lifts it (board.sh's costs_lifted), or one it cannot
	// read, which merge_costs never lifts.
	if cmd == waitsReview && s.in.Merge == waitsMergeAgent {
		costs, err := s.in.Board.CostsMoney(slug)
		if err != nil {
			return err
		}
		if costs == BoardCostsNone || (costs == BoardCostsMoney && s.in.MergeCosts == waitsCostsOn) {
			return nil
		}
	}
	s.put(slug, waitsEnter[cmd], at)
	return nil
}

// keptLine reads an ok kept line, row n: it ends whatever item waits for slug and opens a kept one,
// except for the current build's kept line of a child held by an open parent, which opens and ends
// nothing.
func (s *waitsState) keptLine(n int, slug string, at float64, last map[[2]string]int) error {
	s.keeping[slug] = true
	story, ok := last[[2]string{waitsStory, slug}]
	if !ok {
		story = -1
	}
	if n == last[[2]string{waitsKept, slug}] && n > story {
		held, err := s.in.Board.BlockedNow(slug, true)
		if err != nil || held {
			return err
		}
	}
	if _, waiting := s.waiting[slug]; waiting {
		s.leave(slug, at)
	}
	s.put(slug, waitsKept, at)
	return nil
}

// finish closes the items still waiting after the last line: open while the board shows them still
// waiting; a kept item whose last close dropped its build ends at that close unless its story is
// blocked now; any other is dropped, its end unknown.
func (s *waitsState) finish() error {
	for _, slug := range s.order {
		o := s.waiting[slug]
		name := o.kind + waitsCmdSep + slug
		still, err := s.in.Board.StillWaiting(slug, o.kind)
		if err != nil {
			return err
		}
		if still {
			s.done = append(s.done, waitsDone{start: o.start, name: name})
			continue
		}
		at, dropped := s.dropped[slug]
		if !dropped {
			continue
		}
		blocked, err := s.in.Board.BlockedNow(slug, false)
		if err != nil {
			return err
		}
		if !blocked {
			s.done = append(s.done, waitsDone{start: o.start, end: at, ended: true, name: name})
		}
	}
	return nil
}

// put opens an item for slug, at the end of waiting's order.
func (s *waitsState) put(slug, kind string, at float64) {
	s.waiting[slug] = waitsOpen{kind: kind, start: at}
	s.order = append(s.order, slug)
}

// pop takes slug's item out of waiting and gives it.
func (s *waitsState) pop(slug string) waitsOpen {
	o := s.waiting[slug]
	delete(s.waiting, slug)
	s.order = slices.DeleteFunc(s.order, func(x string) bool { return x == slug })
	return o
}

// leave ends slug's item at end.
func (s *waitsState) leave(slug string, end float64) {
	o := s.pop(slug)
	delete(s.dropped, slug)
	s.done = append(s.done, waitsDone{start: o.start, end: end, ended: true, name: o.kind + waitsCmdSep + slug})
}

// DayTable is the per-day table as the Python prints it: its header, then per local day in order
// the items, the median and maximum minutes at .0f, and the kind:slug of each item open at the stop
// in sorted order (- for none).
func (w *Waits) DayTable() ([]string, error) {
	lines := []string{waitsDayHeader}
	for _, day := range slices.Sorted(maps.Keys(w.days)) {
		items := w.days[day]
		mins := make([]float64, 0, len(items))
		var open []string
		for _, it := range items {
			mins = append(mins, it.mins)
			if it.open != "" {
				open = append(open, it.open)
			}
		}
		med, err := pyfmt.Median(mins)
		if err != nil {
			return nil, err
		}
		still := waitsNone
		if len(open) > 0 {
			slices.Sort(open)
			still = strings.Join(open, ",")
		}
		lines = append(lines, strings.Join([]string{day, strconv.Itoa(len(items)),
			pyfmt.Fixed(med, 0), pyfmt.Fixed(slices.Max(mins), 0), still}, "\t"))
	}
	return lines, nil
}

// ClosingRow is the closing row as the Python prints it: a blank line, its header, then the items,
// median, nearest-rank p90 and maximum minutes at .0f over every item of the day table, or - in
// each column with none.
func (w *Waits) ClosingRow() ([]string, error) {
	var waits []float64
	for _, items := range w.days {
		for _, it := range items {
			waits = append(waits, it.mins)
		}
	}
	row := []string{waitsNone, waitsNone, waitsNone, waitsNone}
	if len(waits) > 0 {
		med, err := pyfmt.Median(waits)
		if err != nil {
			return nil, err
		}
		p90, err := pyfmt.P90(waits)
		if err != nil {
			return nil, err
		}
		row = []string{strconv.Itoa(len(waits)), pyfmt.Fixed(med, 0), pyfmt.Fixed(p90, 0), pyfmt.Fixed(slices.Max(waits), 0)}
	}
	return []string{"", waitsClosingHeader, strings.Join(row, "\t")}, nil
}
