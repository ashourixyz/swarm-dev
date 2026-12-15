package sections

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// flowMergesName is the merges section's name: its marker is bin/sections/flow/merges.
const flowMergesName = "merges"

func init() {
	Register(FlowRunner, flowMergesName, Section{Run: flowMerges})
}

// The parts of an events.tsv line the section reads.
const (
	flowMergesColumns    = 5 // a line of any other width is skipped
	flowMergesFinish     = "finish"
	flowMergesReconcile  = "reconcile"
	flowMergesMerge      = "merge"
	flowMergesOK         = "ok"
	flowMergesReconciled = "ok (finished" // starts a reconcile line's outcome once its PR merged
	flowMergesHeld       = "held:"        // starts a merge line's outcome when it held the merge
	flowMergesHoldKey    = "hold"         // the field that names a held merge's kind
	flowMergesUnmarked   = "unmarked"     // a held line with no known kind
)

// flowMergesKinds are the hold= kinds, in the order the held table prints them, unmarked last.
var flowMergesKinds = []string{"dropped-lines", "protected", "money", "review"}

// The section's two headers.
const (
	flowMergesFinishedHeader = "day\tfinished"
	flowMergesHeldHeader     = "day\tdropped_lines\tprotected\tmoney\treview\tunmarked"
)

// The errno texts Python's OSError gives for a file open() refuses, as str(e) prints them.
const (
	flowMergesIsDir  = "[Errno 21] Is a directory: "
	flowMergesDenied = "[Errno 13] Permission denied: "
)

// flowMergesTally is what the section counts: each finished slug's newest time, the slugs in the
// order they first finished, and the held lines per local day by kind.
type flowMergesTally struct {
	last  map[string]float64
	slugs []string
	held  map[string]map[string]int
}

// flowMerges is flow's merges section, which flow_merges.py was: the stories finished, and the merges
// held for the user, per local day.
//   - It reads events.tsv as Python's open(path, errors="ignore") reads it in text mode, a missing
//     file as an empty one. A folder or a denied read fails the section through Fail with Python's
//     OSError text, and any other failed read with Go's.
//   - Of the lines of 5 fields, a finished line is a finish line whose outcome
//     (eventsoutcome.Outcome) is ok, or a reconcile line whose outcome starts `ok (finished`. A held
//     line is a merge line whose outcome starts `held:`.
//   - Its time is read through pyfmt.FromISO and Timestamp; a time either refuses is skipped.
//   - Each slug counts once, on the local day (pyfmt.DateFromTimestamp) of its newest finished line.
//   - A held line counts on its local day under its hold= field (dropped-lines, protected, money or review),
//     else under unmarked.
//   - It prints TSV day finished, then a blank line and TSV day dropped_lines protected money
//     review unmarked, each table's days in the window in sorted order. --epic does not narrow it.
//   - A local day outside years 1..9999 fails the section through Fail with the ValueError text
//     Python raises, before it prints.
func flowMerges(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowMergesName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	lines, err := flowMergesLines(in, arg["events"])
	if err != nil {
		return in.Fail(err.Error())
	}
	tally, err := flowMergesCount(lines)
	if err != nil {
		return in.Fail(err.Error())
	}
	days := map[string]int{}
	for _, slug := range tally.slugs {
		day, err := pyfmt.DateFromTimestamp(tally.last[slug])
		if err != nil {
			return in.Fail(err.Error())
		}
		days[day]++
	}
	if _, err := io.WriteString(in.Stdout, flowMergesReport(days, tally.held, arg["since"], arg["until"])); err != nil {
		return 1
	}
	return 0
}

// flowMergesLines is path's lines as `for line in open(path, errors="ignore")` gives them, or none
// when os.path.exists(path) is false. The error is the text str(e) gives for the OSError open()
// raises on a folder or a denied read, and Go's for any other failed read.
func flowMergesLines(in Input, path string) ([]string, error) {
	info, err := in.Store.Stat(path)
	if err != nil {
		return nil, nil
	}
	if info.IsDir() {
		return nil, errors.New(flowMergesIsDir + pyfmt.Repr(path))
	}
	data, err := in.Store.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return nil, errors.New(flowMergesDenied + pyfmt.Repr(path))
	case err != nil:
		return nil, err
	}
	return pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)), nil
}

// flowMergesCount reads the finished and held lines. Its error is the ValueError Python's
// date.fromtimestamp raises on a held line whose local day leaves years 1..9999, which the Python
// does not catch.
func flowMergesCount(lines []string) (flowMergesTally, error) {
	t := flowMergesTally{last: map[string]float64{}, held: map[string]map[string]int{}}
	for _, line := range lines {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != flowMergesColumns {
			continue
		}
		o := eventsoutcome.Outcome(f)
		finished := f[1] == flowMergesFinish && o == flowMergesOK ||
			f[1] == flowMergesReconcile && strings.HasPrefix(o, flowMergesReconciled)
		hold := f[1] == flowMergesMerge && strings.HasPrefix(o, flowMergesHeld)
		if !finished && !hold {
			continue
		}
		at, ok := pyfmt.FromISO(f[0])
		if !ok {
			continue
		}
		ts, err := pyfmt.Timestamp(at)
		if err != nil {
			continue // a ValueError, which the Python skips
		}
		if finished {
			if old, seen := t.last[f[2]]; !seen {
				t.slugs, t.last[f[2]] = append(t.slugs, f[2]), ts
			} else {
				t.last[f[2]] = max(ts, old)
			}
			continue
		}
		day, err := pyfmt.DateFromTimestamp(ts)
		if err != nil {
			return t, err
		}
		kind := eventsoutcome.Fields(f)[flowMergesHoldKey]
		if !slices.Contains(flowMergesKinds, kind) {
			kind = flowMergesUnmarked
		}
		if t.held[day] == nil {
			t.held[day] = map[string]int{}
		}
		t.held[day][kind]++
	}
	return t, nil
}

// flowMergesReport is the section's text: the finished table, a blank line and the held table, each
// over the days in since..until.
func flowMergesReport(days map[string]int, held map[string]map[string]int, since, until string) string {
	var b strings.Builder
	b.WriteString(flowMergesFinishedHeader + "\n")
	for _, day := range flowMergesWindow(days, since, until) {
		b.WriteString(day + "\t" + strconv.Itoa(days[day]) + "\n")
	}
	b.WriteString("\n" + flowMergesHeldHeader + "\n")
	for _, day := range flowMergesWindow(held, since, until) {
		row := []string{day}
		for _, k := range append(slices.Clone(flowMergesKinds), flowMergesUnmarked) {
			row = append(row, strconv.Itoa(held[day][k]))
		}
		b.WriteString(strings.Join(row, "\t") + "\n")
	}
	return b.String()
}

// flowMergesWindow is m's days in since..until, sorted.
func flowMergesWindow[V any](m map[string]V, since, until string) []string {
	var out []string
	for day := range m {
		if since <= day && day <= until {
			out = append(out, day)
		}
	}
	slices.Sort(out)
	return out
}
