package sections

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowTellRefusalsName is the flow section's name, and its marker bin/sections/flow/tell_refusals.
const flowTellRefusalsName = "tell_refusals"

func init() {
	Register(FlowRunner, flowTellRefusalsName, Section{Run: flowTellRefusals})
}

// The parts of agents.tsv and events.tsv lines the section reads.
const (
	flowTellRefusalsNameCol   = 2 // agents.tsv's name, on a line with more than this many fields
	flowTellRefusalsEventCols = 5 // an events.tsv line with any other number of fields is skipped
	flowTellRefusalsTell      = "tell"
	flowTellRefusalsKind      = "tell:" // starts a tell:<kind> line
	flowTellRefusalsFindings  = "tell:findings"
	flowTellRefusalsDelivered = "herdr sent it the brief" // findings_told (agents.sh) counts it delivered
	flowTellRefusalsOK        = "ok"                      // a sent tell's outcome
	flowTellRefusalsStateKey  = "state"
	flowTellRefusalsAll       = "all"             // each pane's row over every state
	flowTellRefusalsNoState   = "-"               // a line with no state= field
	flowTellRefusalsUnreached = "could not reach" // starts the outcome the second block counts
	flowTellRefusalsAgent     = "agent"
	flowTellRefusalsOther     = "other"
)

// flowTellRefusalsSent are the outcome prefixes of a tell that was queued or replaced, not refused.
var flowTellRefusalsSent = []string{"queued:", "replaced:"}

// The section's headers and its lines for a block with nothing to count.
const (
	flowTellRefusalsHeader        = "pane\tstate\ttells\trefused"
	flowTellRefusalsTargetHeader  = "target\tcould_not_reach"
	flowTellRefusalsNoTell        = "no tell in the window"
	flowTellRefusalsNoUnreachable = "no could not reach refusal in the window"
)

// The errno texts Python's OSError gives for a file open() refuses, as str(e) prints them.
const (
	flowTellRefusalsIsDir  = "[Errno 21] Is a directory: "
	flowTellRefusalsDenied = "[Errno 13] Permission denied: "
)

// flowTellRefusalsOverflow is the text of the one error pyfmt.LocalDate gives where Python raises an
// OverflowError, which day() does not catch; every other is a ValueError, which it does. pyfmt's
// time tests pin the text to what python3 printed.
const flowTellRefusalsOverflow = "date value out of range"

// flowTellRefusalsKey is one row of the first block: a pane kind and a state.
type flowTellRefusalsKey struct{ pane, state string }

// flowTellRefusalsCount is a row's tells and the refused among them.
type flowTellRefusalsCount struct{ tells, refused int }

// flowTellRefusals is the tell_refusals flow section, which flow_tell_refusals.py was: how often a
// tell is refused, by where it was going and the state it read.
//   - It reads agents.tsv and events.tsv as Python's open(path, errors="ignore") reads them in text
//     mode, a missing file as an empty one. A file that is there and cannot be read fails the section
//     through Fail, with Python's text for a folder or a denied read and Go's for any other.
//   - The agent names are the third field of each agents.tsv line with more than two.
//   - It counts the events.tsv lines of 5 fields whose kind is tell or tell:<kind> and whose time's
//     local day (pyfmt.LocalDate) is in the window. A time Python cannot read, or whose local read
//     raises a ValueError, is no day; one whose day leaves years 1..9999 fails the section, as
//     Python's OverflowError does.
//   - A line is refused unless its outcome (eventsoutcome.Outcome) is ok or starts queued: or
//     replaced:, or the line is a tell or tell:findings whose outcome holds `herdr sent it the brief`.
//   - Its pane is agent when report.AgentName of the target is an agent name, else other; its state
//     is its state= field, or - with none. It counts under its pane's all row and its state's row,
//     the one row twice for a state=all line, as the Python does.
//   - It prints TSV pane state tells refused, each pane's all row first and then its states in name
//     order; a blank line; then TSV target could_not_reach, the refusals whose outcome starts
//     `could not reach`, most first, then by target. A line stands in place of a block with nothing.
//     --epic does not narrow it.
func flowTellRefusals(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowTellRefusalsName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	agents, err := flowTellRefusalsLines(in, arg["agents"])
	if err != nil {
		return in.Fail(err.Error())
	}
	names := map[string]bool{}
	for _, line := range agents {
		if cols := strings.Split(strings.TrimRight(line, "\n"), "\t"); len(cols) > flowTellRefusalsNameCol {
			names[cols[flowTellRefusalsNameCol]] = true
		}
	}
	events, err := flowTellRefusalsLines(in, arg["events"])
	if err != nil {
		return in.Fail(err.Error())
	}
	counts, unreached, err := flowTellRefusalsCounts(events, names, arg["since"], arg["until"])
	if err != nil {
		return in.Fail(err.Error())
	}
	if _, err := io.WriteString(in.Stdout, flowTellRefusalsReport(counts, unreached)); err != nil {
		return 1
	}
	return 0
}

// flowTellRefusalsLines is path's lines as `for line in open(path, errors="ignore")` gives them, or
// none when os.path.exists(path) is false. The error is the text str(e) gives for the OSError open()
// raises on a folder or a denied read, and Go's for any other failed read.
func flowTellRefusalsLines(in Input, path string) ([]string, error) {
	info, err := in.Store.Stat(path)
	if err != nil {
		return nil, nil
	}
	if info.IsDir() {
		return nil, errors.New(flowTellRefusalsIsDir + pyfmt.Repr(path))
	}
	data, err := in.Store.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return nil, errors.New(flowTellRefusalsDenied + pyfmt.Repr(path))
	case err != nil:
		return nil, err
	}
	return pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)), nil
}

// flowTellRefusalsCounts counts the tell lines in the window, per pane and state, and the could not
// reach refusals per target. Its error is LocalDate's OverflowError, which Python does not catch.
func flowTellRefusalsCounts(lines []string, names map[string]bool, since, until string) (
	map[flowTellRefusalsKey]*flowTellRefusalsCount, map[string]int, error) {
	counts, unreached := map[flowTellRefusalsKey]*flowTellRefusalsCount{}, map[string]int{}
	for _, line := range lines {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != flowTellRefusalsEventCols || f[1] != flowTellRefusalsTell && !strings.HasPrefix(f[1], flowTellRefusalsKind) {
			continue
		}
		day, err := flowTellRefusalsDay(f[0])
		if err != nil {
			return nil, nil, err
		}
		if day < since || day > until {
			continue
		}
		o, pane := eventsoutcome.Outcome(f), flowTellRefusalsOther
		if names[report.AgentName(f[2])] {
			pane = flowTellRefusalsAgent
		}
		no := flowTellRefusalsRefused(f[1], o)
		state, ok := eventsoutcome.Fields(f)[flowTellRefusalsStateKey]
		if !ok {
			state = flowTellRefusalsNoState
		}
		for _, s := range []string{flowTellRefusalsAll, state} {
			k := flowTellRefusalsKey{pane, s}
			if counts[k] == nil {
				counts[k] = &flowTellRefusalsCount{}
			}
			counts[k].tells++
			if no {
				counts[k].refused++
			}
		}
		if no && strings.HasPrefix(o, flowTellRefusalsUnreached) {
			unreached[f[2]]++
		}
	}
	return counts, unreached, nil
}

// flowTellRefusalsDay is the Python's day(t): the local day of t, or "" where fromisoformat or the
// local read raises ValueError. An OverflowError is the error.
func flowTellRefusalsDay(t string) (string, error) {
	d, ok := pyfmt.FromISO(t)
	if !ok {
		return "", nil
	}
	day, err := pyfmt.LocalDate(d)
	switch {
	case err != nil && err.Error() == flowTellRefusalsOverflow:
		return "", err
	case err != nil:
		return "", nil
	}
	return day, nil
}

// flowTellRefusalsRefused is the Python's refused(cmd, o): whether a tell line with outcome o was
// refused.
func flowTellRefusalsRefused(cmd, o string) bool {
	if (cmd == flowTellRefusalsTell || cmd == flowTellRefusalsFindings) && strings.Contains(o, flowTellRefusalsDelivered) {
		return false
	}
	if o == flowTellRefusalsOK {
		return false
	}
	for _, p := range flowTellRefusalsSent {
		if strings.HasPrefix(o, p) {
			return false
		}
	}
	return true
}

// flowTellRefusalsReport is the section's text from its counts.
func flowTellRefusalsReport(counts map[flowTellRefusalsKey]*flowTellRefusalsCount, unreached map[string]int) string {
	if len(counts) == 0 {
		return flowTellRefusalsNoTell + "\n"
	}
	var b strings.Builder
	b.WriteString(flowTellRefusalsHeader + "\n")
	keys := slices.SortedFunc(maps.Keys(counts), func(x, y flowTellRefusalsKey) int {
		return cmp.Or(cmp.Compare(x.pane, y.pane), flowTellRefusalsAllFirst(x.state, y.state), cmp.Compare(x.state, y.state))
	})
	for _, k := range keys {
		c := counts[k]
		b.WriteString(k.pane + "\t" + k.state + "\t" + strconv.Itoa(c.tells) + "\t" + strconv.Itoa(c.refused) + "\n")
	}
	b.WriteString("\n")
	if len(unreached) == 0 {
		b.WriteString(flowTellRefusalsNoUnreachable + "\n")
		return b.String()
	}
	b.WriteString(flowTellRefusalsTargetHeader + "\n")
	targets := slices.SortedFunc(maps.Keys(unreached), func(x, y string) int {
		return cmp.Or(cmp.Compare(unreached[y], unreached[x]), cmp.Compare(x, y))
	})
	for _, t := range targets {
		b.WriteString(t + "\t" + strconv.Itoa(unreached[t]) + "\n")
	}
	return b.String()
}

// flowTellRefusalsAllFirst orders the all row before every other state, as the Python's sort key
// state != "all" does.
func flowTellRefusalsAllFirst(x, y string) int {
	xa, ya := x == flowTellRefusalsAll, y == flowTellRefusalsAll
	switch {
	case xa == ya:
		return 0
	case xa:
		return -1
	}
	return 1
}
