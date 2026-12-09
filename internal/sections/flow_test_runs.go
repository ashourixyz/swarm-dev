package sections

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/bgtasks"
	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowTestRunsName is the flow section's name, and its marker bin/sections/flow/test_runs.
const flowTestRunsName = "test_runs"

func init() {
	Register(FlowRunner, flowTestRunsName, Section{Run: flowTestRuns})
}

// flowTestRunsLog is scripts/test.sh's log, beside events.tsv.
const flowTestRunsLog = "test-runs.tsv"

// The fields of a test-runs.tsv line, by index, and how many a line has.
const (
	flowTestRunsStart   = 0
	flowTestRunsSeconds = 2
	flowTestRunsFilter  = 4
	flowTestRunsBranch  = 5
	flowTestRunsLoad    = 6
	flowTestRunsOthers  = 8
	flowTestRunsStatus  = 9
	flowTestRunsPID     = 10
	flowTestRunsFields  = 11
)

// The rules a run is read by.
const (
	flowTestRunsInterrupted = 128       // a status this high or higher is a run cut short by a signal
	flowTestRunsFull        = "all"     // the filter of a full-suite run
	flowTestRunsBuilder     = "story/"  // starts a builder's branch
	flowTestRunsShard       = " shard " // in the filter of a SHARD run, which is no builder's run
	flowTestRunsSlowest     = 5         // how many of the slowest full runs the section lists
	flowTestRunsNone        = "-"       // a cell with no run
	flowTestRunsLoadPlaces  = 2         // the median load's decimal places
)

// The years a Python datetime holds, and the microseconds in a second, as Python holds a time.
const (
	flowTestRunsMinYear = 1
	flowTestRunsMaxYear = 9999
	flowTestRunsMicro   = 1e6
)

// The parts of an events.tsv reap line the timeouts block reads.
const (
	flowTestRunsReapFields = 5
	flowTestRunsReapKind   = "reap"
)

// flowTestRunsReapRE is scripts/test.sh's reap outcome, matched whole: codex-review's reap lines
// (`timed out after <N> min`) do not match.
var flowTestRunsReapRE = regexp.MustCompile(`^TIMEOUT after [0-9]+s$`)

// flowTestRunsBucket is one row of the at_once table: the runs whose at_once is from lo to hi.
type flowTestRunsBucket struct {
	name   string
	lo, hi int
}

var flowTestRunsBuckets = []flowTestRunsBucket{{"1", 1, 1}, {"2", 2, 2}, {"3-4", 3, 4}, {"5+", 5, math.MaxInt}}

// flowTestRunsDigitOnly are the characters Python's str.isdigit takes that are no decimal digit
// (Unicode's Numeric_Type=Digit), as python3 3.14's Unicode 16.0 lists them: superscripts,
// subscripts, circled digits and the like. int() refuses each one.
var flowTestRunsDigitOnly = &unicode.RangeTable{
	R16: []unicode.Range16{
		{Lo: 0x00b2, Hi: 0x00b3, Stride: 1}, {Lo: 0x00b9, Hi: 0x00b9, Stride: 1},
		{Lo: 0x1369, Hi: 0x1371, Stride: 1}, {Lo: 0x19da, Hi: 0x19da, Stride: 1},
		{Lo: 0x2070, Hi: 0x2070, Stride: 1}, {Lo: 0x2074, Hi: 0x2079, Stride: 1},
		{Lo: 0x2080, Hi: 0x2089, Stride: 1}, {Lo: 0x2460, Hi: 0x2468, Stride: 1},
		{Lo: 0x2474, Hi: 0x247c, Stride: 1}, {Lo: 0x2488, Hi: 0x2490, Stride: 1},
		{Lo: 0x24ea, Hi: 0x24ea, Stride: 1}, {Lo: 0x24f5, Hi: 0x24fd, Stride: 1},
		{Lo: 0x24ff, Hi: 0x24ff, Stride: 1}, {Lo: 0x2776, Hi: 0x277e, Stride: 1},
		{Lo: 0x2780, Hi: 0x2788, Stride: 1}, {Lo: 0x278a, Hi: 0x2792, Stride: 1},
	},
	R32: []unicode.Range32{
		{Lo: 0x10a40, Hi: 0x10a43, Stride: 1}, {Lo: 0x10e60, Hi: 0x10e68, Stride: 1},
		{Lo: 0x11052, Hi: 0x1105a, Stride: 1}, {Lo: 0x1f100, Hi: 0x1f10a, Stride: 1},
	},
}

// flowTestRunsRun is one full run in the window.
type flowTestRunsRun struct {
	start, branch, status string
	seconds, atOnce       int
	load                  float64
	hasLoad               bool
}

// flowTestRuns is flow's test_runs section, which flow_test_runs.py was. It reads scripts/test.sh's
// log, test-runs.tsv beside events.tsv:
//   - A line is read only when it ends in a newline (a torn one does not), has 11 fields and digits in
//     its 9th, the other runs going. A start line has no status; each end line pairs with its run's
//     start line, the same start and PID, the last such start line when there are two.
//   - It counts the end lines whose start's local day is in the window, less the interrupted ones (a
//     status of 128 or more) and those with no seconds, status or PID.
//   - A full run (filter all) takes its start line's load (its end's when the start line is missing)
//     and an at_once of the larger of the two lines' other runs, plus one. The baseline: at_once runs
//     median_s p90_s median_load, a row for each of 1, 2, 3-4 and 5+, the median as format(x, "g"),
//     the p90 by nearest rank and the median load to 2 places, - with no run. Then, after a blank
//     line, start seconds branch at_once status: the 5 slowest, slowest first, in log order on a tie.
//     With no full run in the window a line says so in place of the baseline.
//   - A builder's run (branch story/*, of any filter but a shard's) counts in builder_runs median_s
//     p90_s, after a blank line.
//   - With no log (a project with no scripts/test.sh) it prints none of these. Last, after a blank
//     line when the log has a line it reads, timeouts and its count: events.tsv's reap lines with
//     scripts/test.sh's outcome, `TIMEOUT after <n>s`, whose time reads through report.MergeTime and
//     whose local day is in the window. --epic does not narrow it.
//
// Where the Python raises it fails through in.Fail with Python's message: an int() of a field
// isdigit takes and int() refuses (a superscript digit), an astimezone() past year 9999, and a file
// it cannot open. A load is read as bgtasks.ParseFloat reads it, which refuses a digit past ASCII
// where Python's float() reads it.
func flowTestRuns(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowTestRunsName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	since, until, events := arg["since"], arg["until"], arg["events"]
	data, ok, msg := flowTestRunsRead(in.Store, flowTestRunsJoin(flowTestRunsDir(events), flowTestRunsLog))
	if msg != "" {
		return in.Fail(msg)
	}
	var lines [][]string
	if ok {
		lines = flowTestRunsLines(data)
	}
	runs, builders, msg := flowTestRunsCount(lines, since, until)
	if msg != "" {
		return in.Fail(msg)
	}
	var b strings.Builder
	switch {
	case len(lines) > 0 && len(runs) == 0:
		b.WriteString("no full test runs logged in the window (" + since + " to " + until + ")\n")
	case len(runs) > 0:
		if msg := flowTestRunsBaseline(&b, runs); msg != "" {
			return in.Fail(msg)
		}
	}
	if len(lines) > 0 {
		cells, msg := flowTestRunsMedianP90(builders)
		if msg != "" {
			return flowTestRunsFailAfter(in, b.String(), msg)
		}
		b.WriteString("\nbuilder_runs\tmedian_s\tp90_s\n")
		b.WriteString(strconv.Itoa(len(builders)) + "\t" + cells + "\n")
	}
	timeouts, msg := flowTestRunsTimeouts(in.Store, events, since, until)
	if msg != "" {
		return flowTestRunsFailAfter(in, b.String(), msg)
	}
	if len(lines) > 0 {
		b.WriteString("\n")
	}
	b.WriteString("timeouts\n" + strconv.Itoa(timeouts) + "\n")
	if _, err := io.WriteString(in.Stdout, b.String()); err != nil {
		return 1
	}
	return 0
}

// flowTestRunsFailAfter writes what the section printed before it failed, as the Python's prints
// stay above its error line, then fails with msg.
func flowTestRunsFailAfter(in Input, printed, msg string) int {
	if _, err := io.WriteString(in.Stdout, printed); err != nil {
		return 1
	}
	return in.Fail(msg)
}

// flowTestRunsDir is os.path.dirname(p): p up to its last slash, with the slashes it ends in cut
// unless it is slashes alone.
func flowTestRunsDir(p string) string {
	head := p[:strings.LastIndexByte(p, '/')+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}

// flowTestRunsJoin is os.path.join(dir, name) for a name with no leading slash.
func flowTestRunsJoin(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// flowTestRunsRead is open(path, errors="ignore").read() behind an os.path.exists(path) check: the
// file's bytes and true, false for a path that does not exist (a broken link among them), or the
// message of the OSError open raises.
func flowTestRunsRead(store iface.Store, path string) ([]byte, bool, string) {
	st, err := store.Stat(path)
	if err != nil {
		return nil, false, ""
	}
	if st.IsDir() {
		return nil, false, "[Errno 21] Is a directory: " + pyfmt.Repr(path)
	}
	data, err := store.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return nil, false, "[Errno 13] Permission denied: " + pyfmt.Repr(path)
	case err != nil:
		return nil, false, err.Error()
	}
	return data, true, ""
}

// flowTestRunsLines are the log's lines the section reads, each split at its tabs: those that end in
// a newline, with 11 fields and digits in the 9th.
func flowTestRunsLines(data []byte) [][]string {
	var out [][]string
	for _, l := range pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)) {
		if !strings.HasSuffix(l, "\n") {
			continue // torn: test.sh ends each line it writes with one
		}
		f := strings.Split(strings.TrimSuffix(l, "\n"), "\t")
		if len(f) == flowTestRunsFields && flowTestRunsIsDigit(f[flowTestRunsOthers]) {
			out = append(out, f)
		}
	}
	return out
}

// flowTestRunsIsDigit is Python's str.isdigit: s is not empty, and each of its characters is a
// decimal digit or one of flowTestRunsDigitOnly.
func flowTestRunsIsDigit(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.Is(unicode.Nd, r) && !unicode.Is(flowTestRunsDigitOnly, r) {
			return false
		}
	}
	return true
}

// flowTestRunsInt is int(s) of a field isdigit took, and Python's message where int() refuses it.
func flowTestRunsInt(s string) (int, string) {
	n, err := pyfmt.Int(s)
	if err != nil {
		return 0, err.Error()
	}
	return n, ""
}

// flowTestRunsCount is the full runs and the builders' seconds among lines, in log order, of the end
// lines whose start's local day is from since to until; or the message of the first raise.
func flowTestRunsCount(lines [][]string, since, until string) ([]flowTestRunsRun, []int, string) {
	starts := map[[2]string][]string{}
	for _, f := range lines {
		if f[flowTestRunsStatus] == "" {
			starts[[2]string{f[flowTestRunsStart], f[flowTestRunsPID]}] = f
		}
	}
	var runs []flowTestRunsRun
	var builders []int
	for _, f := range lines {
		if !flowTestRunsIsDigit(f[flowTestRunsSeconds]) || !flowTestRunsIsDigit(f[flowTestRunsStatus]) {
			continue // a start line, or a torn one
		}
		status, msg := flowTestRunsInt(f[flowTestRunsStatus])
		if msg != "" {
			return nil, nil, msg
		}
		if status >= flowTestRunsInterrupted || !flowTestRunsIsDigit(f[flowTestRunsPID]) {
			continue // an interrupted run, or a torn one
		}
		t, ok := pyfmt.FromISO(f[flowTestRunsStart])
		if !ok {
			continue
		}
		day, err := flowTestRunsLocalDate(t)
		if errors.Is(err, pyfmt.ErrDateRange) {
			return nil, nil, err.Error() // an OverflowError, which the Python does not catch
		}
		if err != nil || day < since || day > until {
			continue // a ValueError, which it does
		}
		filter := f[flowTestRunsFilter] // outcome-scan: ok test-runs.tsv's filter, not events.tsv's outcome
		if strings.HasPrefix(f[flowTestRunsBranch], flowTestRunsBuilder) && !strings.Contains(filter, flowTestRunsShard) {
			secs, msg := flowTestRunsInt(f[flowTestRunsSeconds])
			if msg != "" {
				return nil, nil, msg
			}
			builders = append(builders, secs)
		}
		if filter != flowTestRunsFull {
			continue
		}
		r, msg := flowTestRunsFullRun(f, starts)
		if msg != "" {
			return nil, nil, msg
		}
		runs = append(runs, r)
	}
	return runs, builders, ""
}

// flowTestRunsFullRun is the full run end line f records, with its start line's load and other
// runs from starts (f's own when its start line is missing).
func flowTestRunsFullRun(f []string, starts map[[2]string][]string) (flowTestRunsRun, string) {
	st, ok := starts[[2]string{f[flowTestRunsStart], f[flowTestRunsPID]}]
	if !ok {
		st = f
	}
	secs, msg := flowTestRunsInt(f[flowTestRunsSeconds])
	if msg != "" {
		return flowTestRunsRun{}, msg
	}
	load, err := bgtasks.ParseFloat(st[flowTestRunsLoad])
	before, msg := flowTestRunsInt(st[flowTestRunsOthers])
	if msg != "" {
		return flowTestRunsRun{}, msg
	}
	after, msg := flowTestRunsInt(f[flowTestRunsOthers])
	if msg != "" {
		return flowTestRunsRun{}, msg
	}
	return flowTestRunsRun{start: f[flowTestRunsStart], seconds: secs, branch: f[flowTestRunsBranch], load: load,
		hasLoad: err == nil, atOnce: max(before, after) + 1, status: f[flowTestRunsStatus]}, ""
}

// flowTestRunsBaseline writes the at_once table and the slowest runs, or gives the message of the
// first rule that fails (a NaN load, whose median pyfmt.Median refuses).
func flowTestRunsBaseline(b *strings.Builder, runs []flowTestRunsRun) string {
	b.WriteString("at_once\truns\tmedian_s\tp90_s\tmedian_load\n")
	for _, k := range flowTestRunsBuckets {
		var secs []int
		var loads []float64
		for _, r := range runs {
			if r.atOnce < k.lo || r.atOnce > k.hi {
				continue
			}
			secs = append(secs, r.seconds)
			if r.hasLoad {
				loads = append(loads, r.load)
			}
		}
		cells, msg := flowTestRunsMedianP90(secs)
		if msg != "" {
			return msg
		}
		load := flowTestRunsNone
		if len(loads) > 0 {
			m, err := pyfmt.Median(loads)
			if err != nil {
				return err.Error()
			}
			load = pyfmt.Fixed(m, flowTestRunsLoadPlaces)
		}
		b.WriteString(k.name + "\t" + strconv.Itoa(len(secs)) + "\t" + cells + "\t" + load + "\n")
	}
	b.WriteString("\nstart\tseconds\tbranch\tat_once\tstatus\n")
	slow := slices.Clone(runs)
	slices.SortStableFunc(slow, func(a, c flowTestRunsRun) int { return c.seconds - a.seconds })
	for _, r := range slow[:min(len(slow), flowTestRunsSlowest)] {
		b.WriteString(strings.Join([]string{r.start, strconv.Itoa(r.seconds), r.branch, strconv.Itoa(r.atOnce), r.status}, "\t") + "\n")
	}
	return ""
}

// flowTestRunsMedianP90 is the median (format(x, "g")) and the nearest-rank p90 of secs, joined by a
// tab, - for each with none.
func flowTestRunsMedianP90(secs []int) (string, string) {
	if len(secs) == 0 {
		return flowTestRunsNone + "\t" + flowTestRunsNone, ""
	}
	fs := make([]float64, len(secs))
	for i, s := range secs {
		fs[i] = float64(s)
	}
	m, err := pyfmt.Median(fs)
	if err != nil {
		return "", err.Error()
	}
	p, err := pyfmt.P90(secs)
	if err != nil {
		return "", err.Error()
	}
	return pyfmt.G(m) + "\t" + strconv.Itoa(p), ""
}

// flowTestRunsTimeouts counts events.tsv's reap lines with scripts/test.sh's outcome whose time reads
// through report.MergeTime and whose local day is from since to until; 0 when the file does not
// exist. It fails where astimezone() would leave years 1..9999, with Python's OverflowError text.
func flowTestRunsTimeouts(store iface.Store, events, since, until string) (int, string) {
	data, ok, msg := flowTestRunsRead(store, events)
	if !ok {
		return 0, msg
	}
	n := 0
	for _, l := range pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)) {
		f := strings.Split(strings.TrimRight(l, "\n"), "\t")
		if len(f) != flowTestRunsReapFields || f[1] != flowTestRunsReapKind || !flowTestRunsReapRE.MatchString(eventsoutcome.Outcome(f)) {
			continue
		}
		t, ok := report.MergeTime(f[0])
		if !ok {
			continue
		}
		if !flowTestRunsInYears(t) {
			return 0, pyfmt.ErrDateRange.Error()
		}
		if day := report.LocalDay(t).Format(time.DateOnly); since <= day && day <= until {
			n++
		}
	}
	return n, ""
}

// flowTestRunsLocalDate is t.astimezone().date().isoformat(): t's instant through pyfmt.Timestamp,
// which reads a naive time in time.Local and fails with a ValueError's text where Python's does, then
// its day in time.Local. An instant whose year in UTC or in time.Local leaves 1..9999 fails with
// pyfmt.ErrDateRange, Python's OverflowError, as pyfmt's timeLocalDate does. Unlike timeLocalDate it
// does not also read a naive time at its other fold, which only fails within a day of year 1 or 9999.
func flowTestRunsLocalDate(t pyfmt.Datetime) (string, error) {
	ts, err := pyfmt.Timestamp(t)
	if err != nil {
		return "", err
	}
	at := time.UnixMicro(int64(math.Round(ts * flowTestRunsMicro)))
	if !flowTestRunsInYears(at) {
		return "", pyfmt.ErrDateRange
	}
	return at.In(time.Local).Format(time.DateOnly), nil
}

// flowTestRunsInYears reports whether t, in UTC and in time.Local, falls in years 1..9999, where
// Python's astimezone() gives a time and raises no OverflowError.
func flowTestRunsInYears(t time.Time) bool {
	for _, y := range []int{t.UTC().Year(), t.In(time.Local).Year()} {
		if y < flowTestRunsMinYear || y > flowTestRunsMaxYear {
			return false
		}
	}
	return true
}
