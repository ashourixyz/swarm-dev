package sections

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// flowRunTimesName is the flow section's name, and its marker bin/sections/flow/run_times.
const flowRunTimesName = "run_times"

func init() {
	Register(FlowRunner, flowRunTimesName, Section{Run: flowRunTimes})
}

// flowRunTimesLog is the log's file name, beside events.tsv. bin/swarm.sh's timed appends one row
// to it per status or next run: its start (UTC), command, seconds and 1-minute load average.
const flowRunTimesLog = "run-times.tsv"

// flowRunTimesFields is how many tab-separated fields a row has.
const flowRunTimesFields = 4

// flowRunTimesSlow is the seconds past which a run counts in over_60s.
const flowRunTimesSlow = 60

// flowRunTimesPercent turns the share over flowRunTimesSlow into a percentage.
const flowRunTimesPercent = 100

// The load bands: a 1-minute load under flowRunTimesLow is the first band, one from it up to under
// flowRunTimesHigh the second, and one at or over flowRunTimesHigh the third. flowRunTimesNoLoad is a
// load of - or one that is not a number.
const (
	flowRunTimesLow    = 10
	flowRunTimesHigh   = 20
	flowRunTimesNoLoad = "-"
)

// flowRunTimesBands are the bands in the order the by-load block prints them.
var flowRunTimesBands = []string{
	"<" + strconv.Itoa(flowRunTimesLow),
	strconv.Itoa(flowRunTimesLow) + "-" + strconv.Itoa(flowRunTimesHigh),
	strconv.Itoa(flowRunTimesHigh) + "+",
	flowRunTimesNoLoad,
}

// flowRunTimesCommands are the commands whose rows count.
var flowRunTimesCommands = []string{"next", "status"}

// flowRunTimesSeconds is a number as a row writes one: digits, then an optional fraction.
var flowRunTimesSeconds = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

// flowRunTimesKey is one row of the by-load block: a command and its band's index in
// flowRunTimesBands.
type flowRunTimesKey struct {
	cmd  string
	band int
}

// flowRunTimes is the run_times flow section, as flow_run_times.py was. It reads run-times.tsv
// beside events.tsv, and over the rows whose local day is in the window prints TSV
// `command runs median_s p90_s over_60s`: per command, in name order, its runs, the median and p90
// (nearest rank) seconds and the share of runs over 60 s. Then, after a blank line, the by-load block,
// TSV `command load runs median_s`: per command and load band (flowRunTimesBands), in command-name
// order then band order, its runs and median seconds. A band edge goes to the band above it.
// A row is skipped when it has no newline (a torn last line), its fields are not 4, its command is
// not one of flowRunTimesCommands, its seconds are not flowRunTimesSeconds or its time does not parse.
// With no log it prints one line saying so, and with no row in the window another. --epic does not
// narrow it.
//
// Where the Python raised, it fails through in.Fail: a time astimezone() cannot move to the local zone
// with pyfmt.ErrOutOfRange's text, and a log it cannot read with Go's error text, where Python printed
// its OSError as [Errno 13] Permission denied: '<path>'.
func flowRunTimes(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowRunTimesName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	since, until := arg["since"], arg["until"]
	log := flowRunTimesJoin(flowRunTimesDirname(arg["events"]), flowRunTimesLog)
	if _, err := in.Store.Stat(log); err != nil {
		return flowRunTimesWrite(in.Stdout, "no run times logged: no "+log+" yet (status and next write it)\n")
	}
	data, err := in.Store.ReadFile(log)
	if err != nil {
		return in.Fail(err.Error())
	}
	runs := map[string][]float64{}
	byLoad := map[flowRunTimesKey][]float64{}
	for _, l := range pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)) {
		row, ok := strings.CutSuffix(l, "\n")
		if !ok {
			continue // torn: the writer had not finished it
		}
		cmd, secs, band, day, err := flowRunTimesRow(strings.Split(row, "\t"))
		if err != nil {
			return in.Fail(err.Error())
		}
		if day == "" || day < since || day > until {
			continue
		}
		runs[cmd] = append(runs[cmd], secs)
		k := flowRunTimesKey{cmd, band}
		byLoad[k] = append(byLoad[k], secs)
	}
	if len(runs) == 0 {
		return flowRunTimesWrite(in.Stdout, "no run times logged in the window ("+since+" to "+until+")\n")
	}
	text, err := flowRunTimesReport(runs, byLoad)
	if err != nil {
		return in.Fail(err.Error())
	}
	return flowRunTimesWrite(in.Stdout, text)
}

// flowRunTimesRow reads one row's fields: its command, seconds, band index and local day. The day is
// "" for a row the section skips. The error is astimezone()'s OverflowError, which the Python did not
// catch.
func flowRunTimesRow(f []string) (cmd string, secs float64, band int, day string, err error) {
	if len(f) != flowRunTimesFields || !slices.Contains(flowRunTimesCommands, f[1]) || !flowRunTimesSeconds.MatchString(f[2]) {
		return "", 0, 0, "", nil
	}
	t, ok := pyfmt.FromISO(f[0])
	if !ok {
		return "", 0, 0, "", nil
	}
	day, err = pyfmt.LocalDate(t)
	if errors.Is(err, pyfmt.ErrOutOfRange) {
		return "", 0, 0, "", err
	}
	if err != nil {
		return "", 0, 0, "", nil // Python's ValueError, which the section skips
	}
	// Digits always parse; a number past a float's range is +Inf, as float() gives it.
	secs, _ = strconv.ParseFloat(f[2], 64)
	return f[1], secs, flowRunTimesBand(f[3]), day, nil
}

// flowRunTimesBand is the index in flowRunTimesBands of a row's load field.
func flowRunTimesBand(load string) int {
	if !flowRunTimesSeconds.MatchString(load) {
		return len(flowRunTimesBands) - 1
	}
	x, _ := strconv.ParseFloat(load, 64)
	switch {
	case x < flowRunTimesLow:
		return 0
	case x < flowRunTimesHigh:
		return 1
	}
	return 2
}

// flowRunTimesReport is the two tables, each row's numbers as the Python formatted them.
func flowRunTimesReport(runs map[string][]float64, byLoad map[flowRunTimesKey][]float64) (string, error) {
	var b strings.Builder
	b.WriteString("command\truns\tmedian_s\tp90_s\tover_60s\n")
	cmds := make([]string, 0, len(runs))
	for c := range runs {
		cmds = append(cmds, c)
	}
	slices.Sort(cmds)
	for _, c := range cmds {
		s := runs[c]
		med, err := pyfmt.Median(s)
		if err != nil {
			return "", err
		}
		p90, err := pyfmt.P90(s)
		if err != nil {
			return "", err
		}
		over := 0
		for _, x := range s {
			if x > flowRunTimesSlow {
				over++
			}
		}
		share := float64(over) / float64(len(s))
		fmt.Fprintf(&b, "%s\t%d\t%s\t%s\t%s%%\n", c, len(s), pyfmt.Fixed(med, 2), pyfmt.Fixed(p90, 2),
			pyfmt.Fixed(flowRunTimesPercent*share, 0))
	}
	b.WriteString("\ncommand\tload\truns\tmedian_s\n")
	keys := make([]flowRunTimesKey, 0, len(byLoad))
	for k := range byLoad {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b flowRunTimesKey) int {
		if c := strings.Compare(a.cmd, b.cmd); c != 0 {
			return c
		}
		return a.band - b.band
	})
	for _, k := range keys {
		med, err := pyfmt.Median(byLoad[k])
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "%s\t%s\t%d\t%s\n", k.cmd, flowRunTimesBands[k.band], len(byLoad[k]), pyfmt.Fixed(med, 2))
	}
	return b.String(), nil
}

// flowRunTimesDirname is os.path.dirname(p): p up to its last slash, with the slashes it ends with
// dropped unless it is all slashes.
func flowRunTimesDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if head != "" && strings.Trim(head, "/") != "" {
		head = strings.TrimRight(head, "/")
	}
	return head
}

// flowRunTimesJoin is os.path.join(dir, name) for a name with no leading slash.
func flowRunTimesJoin(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// flowRunTimesWrite writes text to w: 0, or 1 when the write fails.
func flowRunTimesWrite(w io.Writer, text string) int {
	if _, err := io.WriteString(w, text); err != nil {
		return 1
	}
	return 0
}
