package sections

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// flowPanesName is the flow section's name, and its marker bin/sections/flow/panes.
const flowPanesName = "panes"

func init() {
	Register(FlowRunner, flowPanesName, Section{Run: flowPanes})
}

// The events.tsv lines the section reads, and what it prints.
const (
	flowPanesColumns     = 5 // a line of any other width is skipped
	flowPanesFinished    = "review-finished"
	flowPanesReview      = "review"
	flowPanesMerge       = "merge"
	flowPanesClosed      = "pane-closed"
	flowPanesClose       = "close"
	flowPanesOK          = "ok"
	flowPanesOKURLs      = "ok ("             // a review line's outcome, before the PR URLs it names
	flowPanesElsewhere   = "merged elsewhere" // a merge line that counts as a merge
	flowPanesReviewRole  = "review"           // a pane-closed line's role= for a review pane
	flowPanesAgentPrefix = "review-"          // a review agent's name, before its slug
	flowPanesNoPane      = "-"                // the pane of a line run outside herdr
	flowPanesHandover    = "handover"         // a row whose start is its handover
	flowPanesFromMerge   = "merge"            // a row whose start is the story's merge
	flowPanesHeader      = "story\tfrom\tminutes\tpane\n"
	flowPanesUnlogged    = "unlogged"
	flowPanesOpen        = "open"
	flowPanesShut        = "closed"
	flowPanesOverMinutes = 30 // over_30 counts the rows past this many minutes
	flowPanesOverName    = "over_30"
	flowPanesVersionKey  = "version"
	flowPanesParts       = 3 // a version's parts that logged compares
)

// flowPanesLoggedFrom is the first release whose swarm.sh logs a pane-closed line for each pane it
// closes.
var flowPanesLoggedFrom = []int{0, 30, 1}

// flowPanesURLs is flow_panes.py's re.compile(r"https://\S+/pull/\d+") as Python reads it over a
// str: \S is any character but Python's whitespace (str.isspace, which counts \v and U+001C to
// U+001F as well as Unicode's spaces), and \d is any Unicode decimal digit.
var flowPanesURLs = regexp.MustCompile(`https://[^\t-\r\x1c- \x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}]+/pull/\p{Nd}+`)

// flowPanesPane is one review pane: its story and pane, where its start came from (flowPanesHandover
// or flowPanesFromMerge), the start, the version= of its newest handover line, and its end once a
// close line ended it.
type flowPanesPane struct {
	slug, pane, from string
	start            pyfmt.Datetime
	version          string
	end              *pyfmt.Datetime
}

// flowPanes is flow's panes section, which flow_panes.py was: how long a review agent's pane stays
// open once its work is done, from events.tsv alone.
//   - A handover is an ok review-finished line (target <slug>) from a pane other than -, then an ok
//     review line, `ok (<PR URLs>)`, of the same slug and pane. Each (slug, pane) is one review pane.
//     The PR URLs a handover names map to its slug.
//   - Its start is the handover. A merge line (ok or merged elsewhere) whose target is the slug, or a
//     PR URL a handover named, moves the start of every open pane of the slug that is still a
//     handover to the merge. A later handover in the pane moves the start again only while it is a
//     handover; a merge stays the start.
//   - A pane ends at a pane-closed line with role=review and its slug= and pane=, or at an ok
//     `close review-<slug>` line from before 0.30.1, which ends every open pane of the slug.
//   - Rows print as TSV `story from minutes pane`, sorted by start, the ended ones first among equal
//     starts. A row counts when its start's local day is in the window. An open row whose newest
//     handover has no version= or one before 0.30.1 reads `unlogged` with minutes -. Minutes are
//     rounded half to even, an open row's to now (clock.UTCNow).
//   - After a blank line, over_30 and the count of rows past 30 minutes, open ones too.
//
// Where flow_panes.py raises, the section fails through in.Fail with Python's message: a naive and
// an aware start in one sort, or a naive and an aware time subtracted, or a start whose local day
// Python cannot read. A line whose time does not parse is skipped, and a missing events.tsv reads as
// empty.
func flowPanes(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowPanesName+": "+err.Error())
		return 2
	}
	path := flowPanesArg(f, "events")
	var text string
	if _, err := in.Store.Stat(path); err == nil {
		data, err := in.Store.ReadFile(path)
		if err != nil {
			return in.Fail(err.Error())
		}
		text = pytext.Text(data, pytext.DecodeIgnore)
	}
	panes := flowPanesRead(text)
	t, err := clock.UTCNow()
	if err != nil {
		return in.Fail(err.Error())
	}
	return flowPanesReport(in, panes, pyfmt.FromUTC(t), flowPanesArg(f, "since"), flowPanesArg(f, "until"))
}

// flowPanesArg is the value of the context key key.
func flowPanesArg(f Flow, key string) string {
	for _, a := range f.Args {
		if a.Key == key {
			return a.Value
		}
	}
	return ""
}

// flowPanesState is the read so far: the handovers' first lines waiting for their review line, the
// story each PR URL names, the open panes in the order Python's dict holds them, and the ended ones
// in the order they ended.
type flowPanesState struct {
	finished map[[2]string]bool
	slugOf   map[string]string
	pending  []flowPanesPane
	done     []flowPanesPane
}

// flowPanesRead reads events.tsv's text into its panes: the ended ones, then the open ones, as
// flow_panes.py's done + pending lists them.
func flowPanesRead(text string) []flowPanesPane {
	s := &flowPanesState{finished: map[[2]string]bool{}, slugOf: map[string]string{}}
	for _, line := range pytext.Lines(text) {
		f := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(f) != flowPanesColumns {
			continue
		}
		t, ok := pyfmt.FromISO(f[0])
		if !ok {
			continue
		}
		s.line(f, t)
	}
	return append(s.done, s.pending...)
}

// line reads one events.tsv line f, logged at t.
func (s *flowPanesState) line(f []string, t pyfmt.Datetime) {
	cmd, _, _ := strings.Cut(f[1], ":")
	target, pane, o, kv := f[2], f[3], eventsoutcome.Outcome(f), eventsoutcome.Fields(f)
	switch {
	case f[1] == flowPanesFinished && o == flowPanesOK && pane != flowPanesNoPane:
		s.finished[[2]string{target, pane}] = true
	case f[1] == flowPanesReview && strings.HasPrefix(o, flowPanesOKURLs) && s.finished[[2]string{target, pane}]:
		delete(s.finished, [2]string{target, pane})
		for _, u := range flowPanesURLs.FindAllString(o, -1) {
			s.slugOf[u] = target
		}
		i := s.find(target, pane)
		switch {
		case i < 0:
			s.pending = append(s.pending, flowPanesPane{slug: target, pane: pane, from: flowPanesHandover, start: t, version: kv[flowPanesVersionKey]})
		case s.pending[i].from == flowPanesHandover:
			s.pending[i].start, s.pending[i].version = t, kv[flowPanesVersionKey]
		}
	case f[1] == flowPanesMerge && (o == flowPanesOK || o == flowPanesElsewhere):
		slug, named := s.slugOf[target]
		if !named {
			slug = target
		}
		for i := range s.pending {
			if s.pending[i].slug == slug && s.pending[i].from == flowPanesHandover {
				s.pending[i].from, s.pending[i].start = flowPanesFromMerge, t // the handover's version stays
			}
		}
	case f[1] == flowPanesClosed && kv["role"] == flowPanesReviewRole:
		slug, hasSlug := kv["slug"]
		closed, hasPane := kv["pane"]
		if i := s.find(slug, closed); hasSlug && hasPane && i >= 0 {
			s.close(i, t)
		}
	case cmd == flowPanesClose && o == flowPanesOK && strings.HasPrefix(target, flowPanesAgentPrefix) && !flowPanesLogged(kv[flowPanesVersionKey]):
		slug := strings.TrimPrefix(target, flowPanesAgentPrefix)
		for i := 0; i < len(s.pending); {
			if s.pending[i].slug == slug {
				s.close(i, t)
				continue
			}
			i++
		}
	}
}

// find is the index of the open pane (slug, pane), or -1.
func (s *flowPanesState) find(slug, pane string) int {
	return slices.IndexFunc(s.pending, func(p flowPanesPane) bool { return p.slug == slug && p.pane == pane })
}

// close ends the open pane at i at t.
func (s *flowPanesState) close(i int, t pyfmt.Datetime) {
	p := s.pending[i]
	p.end = &t
	s.pending = slices.Delete(s.pending, i, i+1)
	s.done = append(s.done, p)
}

// flowPanesLogged is flow_panes.py's logged(version): the version's first three dot-separated parts,
// each read as int() reads it, are 0.30.1 or later, compared as Python compares tuples. A part int()
// refuses reads as not logged. A part past Go's int, which Python reads as a big int, reads as not
// logged too; swarm.sh writes no such version.
func flowPanesLogged(version string) bool {
	parts := strings.Split(version, ".")
	parts = parts[:min(len(parts), flowPanesParts)]
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := pyfmt.Int(p)
		if err != nil {
			return false
		}
		nums = append(nums, n)
	}
	return slices.Compare(nums, flowPanesLoggedFrom) >= 0
}

// flowPanesReport prints the header, then panes sorted by start, each in the window [since, until]
// as its row, then over_30. It fails through in.Fail where flow_panes.py raises, after the lines
// Python printed before it.
func flowPanesReport(in Input, panes []flowPanesPane, now pyfmt.Datetime, since, until string) int {
	var b strings.Builder
	b.WriteString(flowPanesHeader)
	fail := func(err error) int {
		_, _ = io.WriteString(in.Stdout, b.String())
		return in.Fail(err.Error())
	}
	if err := flowPanesSort(panes); err != nil {
		return fail(err)
	}
	over := 0
	for _, p := range panes {
		day, err := pyfmt.LocalDate(p.start)
		if err != nil {
			return fail(err)
		}
		if since > day || day > until {
			continue
		}
		if p.end == nil && !flowPanesLogged(p.version) {
			b.WriteString(p.slug + "\t" + p.from + "\t-\t" + flowPanesUnlogged + "\n")
			continue
		}
		end, shown := now, flowPanesOpen
		if p.end != nil {
			end, shown = *p.end, flowPanesShut
		}
		secs, err := pyfmt.SubSeconds(end, p.start)
		if err != nil {
			return fail(err)
		}
		mins, err := pyfmt.Round(secs / 60)
		if err != nil {
			return fail(err)
		}
		if mins > flowPanesOverMinutes {
			over++
		}
		b.WriteString(p.slug + "\t" + p.from + "\t" + strconv.Itoa(mins) + "\t" + shown + "\n")
	}
	b.WriteString("\n" + flowPanesOverName + "\n" + strconv.Itoa(over) + "\n")
	if _, err := io.WriteString(in.Stdout, b.String()); err != nil {
		return 1
	}
	return 0
}

// flowPanesSort sorts panes by start, keeping the order of equal starts, as Python's sorted does. A
// naive and an aware start fail with Python's compare text: any sort of both kinds compares two
// that end up side by side, so Python raises whatever their order.
func flowPanesSort(panes []flowPanesPane) error {
	for _, p := range panes {
		if _, err := pyfmt.Compare(p.start, panes[0].start); err != nil {
			return err
		}
	}
	slices.SortStableFunc(panes, func(a, b flowPanesPane) int {
		c, _ := pyfmt.Compare(a.start, b.start) // every pair is one kind, checked above
		return c
	})
	return nil
}
