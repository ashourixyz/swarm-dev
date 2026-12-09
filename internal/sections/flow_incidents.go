package sections

import (
	"errors"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flowIncidentsName is the flow section's name, and its marker bin/sections/flow/incidents.
const flowIncidentsName = "incidents"

func init() {
	Register(FlowRunner, flowIncidentsName, Section{Run: flowIncidents})
}

// flowIncidentsStops are the incident kinds that stop an agent, which the section counts per epic.
var flowIncidentsStops = []string{"api-error", "model-error", "auto-denied"}

// flowIncidentsInputs are a stall line's inputs, in the order its table prints them.
var flowIncidentsInputs = []string{"bg", "test", "sign"}

// The names, prefixes and values the section reads an agent's epic and a false stall by.
const (
	flowIncidentsEpicCol    = "epic"    // outcomes' row column naming its story's epic
	flowIncidentsSlugCol    = "slug"    // and the one naming the story
	flowIncidentsReview     = "review-" // a story's review agent is review-<slug>
	flowIncidentsConductor  = "conduct-"
	flowIncidentsConduct    = "conduct"   // the events.tsv command that starts a conductor
	flowIncidentsBacklog    = "--backlog" // the backlog conductor's target, which names no epic
	flowIncidentsOK         = "ok"
	flowIncidentsFalseStall = "false-stall"
	flowIncidentsNone       = "-" // no epic, and an input not measured: never 0
	flowIncidentsSet        = "1" // an input that was running at the stall
)

// retire_agent's renames of an agent name: its first flowIncidentsDoneCut characters then -done, or
// its first flowIncidentsDoneNCut then -done2 to -done9, so each fits herdr's 32.
const (
	flowIncidentsDone      = "-done"
	flowIncidentsDoneCut   = 27
	flowIncidentsDoneNCut  = 26
	flowIncidentsDoneFirst = 2
	flowIncidentsDoneLast  = 9
)

// flowIncidentsOverflow is the text of the one error pyfmt.LocalDate gives where Python raises an
// OverflowError, which flow_incidents.py did not catch; every other is a ValueError, which it did.
// pyfmt's time tests pin the text to what python3 printed.
const flowIncidentsOverflow = "date value out of range"

// flowIncidentsStall is one row of the stall table.
type flowIncidentsStall struct {
	time, agent string
	inputs      []string
	event       string
}

// flowIncidentsTally is what the section counts over the window.
type flowIncidentsTally struct {
	counts, stops, causes map[[2]string]int // (day, kind), (epic, kind) and (kind, cause)
	stalls                []flowIncidentsStall
	inputSet, falseStall  int // stalls with an input at 1, and lead-hand or user-caught cause=false-stall lines
}

// flowIncidents is flow's incidents section, which flow_incidents.py was.
//   - An agent's epic comes from outcomes' rows with an epic: the story's builder, review-<slug> and
//     conduct-<epic>; then from each ok conduct line (but the backlog's) as events.tsv reaches it,
//     for conduct-<target>. Each is filed under its agent name and retire_agent's renames of it.
//   - It reads events.tsv as open(path, errors="ignore") does; a path that is not there gives no
//     lines. A line of 5 fields counts when it is an incident, or an escalate line that is a stalled
//     step-up, ok (stalled: <from> -> <to>). Its day is its time's local day, and a line whose time
//     does not parse, or whose day is outside since..until, is left out.
//   - It prints the incidents per day and kind; after a blank line the stops per epic and kind
//     (- for an agent with none), only that epic's with --epic; then the incidents per kind and cause
//     (- for none); the stalled incidents and stalled step-ups with their bg, test and sign as
//     written (- when absent) and their event; and the false stalls line.
//
// Where the Python raises, it fails through in.Fail: a row with no epic or slug column gives
// KeyError's text, and a time whose local day leaves years 1..9999 gives OverflowError's. An
// events.tsv it cannot read gives the path and Go's os error, where Python prints its OSError as
// [Errno 21] Is a directory: '<path>'.
func flowIncidents(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = io.WriteString(in.Stderr, flowIncidentsName+": "+err.Error()+"\n")
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	epicOf := map[string]string{}
	for _, row := range f.Rows {
		e, ok := flowIncidentsCol(row, flowIncidentsEpicCol)
		if !ok {
			return in.Fail(pyfmt.Repr(flowIncidentsEpicCol))
		}
		if e == "" {
			continue
		}
		slug, ok := flowIncidentsCol(row, flowIncidentsSlugCol)
		if !ok {
			return in.Fail(pyfmt.Repr(flowIncidentsSlugCol))
		}
		for _, n := range []string{slug, flowIncidentsReview + slug, flowIncidentsConductor + e} {
			flowIncidentsOwn(epicOf, n, e)
		}
	}
	lines, err := flowIncidentsRead(in.Store, arg["events"])
	if err != nil {
		return in.Fail(err.Error())
	}
	t, err := flowIncidentsCount(lines, epicOf, arg["since"], arg["until"])
	if err != nil {
		return in.Fail(err.Error())
	}
	if _, err := io.WriteString(in.Stdout, flowIncidentsReport(t, arg["epic"])); err != nil {
		return 1
	}
	return 0
}

// flowIncidentsCol is row[key], and false where Python's r[key] raises KeyError.
func flowIncidentsCol(row []Field, key string) (string, bool) {
	for _, c := range row {
		if c.Key == key {
			return c.Value, true
		}
	}
	return "", false
}

// flowIncidentsOwn files epic e under name's agent name and each name retire_agent renames it to.
// AgentName gives only ASCII, so the byte cuts are Python's character cuts.
func flowIncidentsOwn(epicOf map[string]string, name, e string) {
	n := report.AgentName(name)
	epicOf[n] = e
	epicOf[n[:min(len(n), flowIncidentsDoneCut)]+flowIncidentsDone] = e
	for i := flowIncidentsDoneFirst; i <= flowIncidentsDoneLast; i++ {
		epicOf[n[:min(len(n), flowIncidentsDoneNCut)]+flowIncidentsDone+strconv.Itoa(i)] = e
	}
}

// flowIncidentsRead is events.tsv's lines, each split on tabs: none when path is not there, and the
// path with Go's os error when it cannot be read.
func flowIncidentsRead(store iface.Store, path string) ([][]string, error) {
	if _, err := store.Stat(path); err != nil {
		return nil, nil
	}
	data, err := store.ReadFile(path)
	if err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		return nil, errors.New(path + ": " + err.Error())
	}
	var lines [][]string
	for _, l := range pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)) {
		lines = append(lines, strings.Split(strings.TrimSuffix(l, "\n"), "\t"))
	}
	return lines, nil
}

// flowIncidentsCount tallies the lines in since..until, filing an ok conduct line's epic as it
// reaches it. It fails with OverflowError's text where Python's astimezone() raises it.
func flowIncidentsCount(lines [][]string, epicOf map[string]string, since, until string) (flowIncidentsTally, error) {
	t := flowIncidentsTally{counts: map[[2]string]int{}, stops: map[[2]string]int{}, causes: map[[2]string]int{}}
	for _, f := range lines {
		if len(f) == incidentsColumns && f[1] == flowIncidentsConduct && eventsoutcome.Outcome(f) == flowIncidentsOK && f[2] != flowIncidentsBacklog {
			flowIncidentsOwn(epicOf, flowIncidentsConductor+f[2], f[2])
		}
		if len(f) != incidentsColumns || f[1] != incidentsKind && f[1] != incidentsEscalate {
			continue
		}
		outcome := eventsoutcome.Outcome(f)
		trigger, _, _, stepUp := report.StepUp(outcome)
		stepUp = stepUp && f[1] == incidentsEscalate
		if f[1] == incidentsEscalate && !(stepUp && trigger == incidentsStalled) {
			continue
		}
		at, ok := pyfmt.FromISO(f[0])
		if !ok {
			continue
		}
		day, err := pyfmt.LocalDate(at)
		if err != nil && err.Error() == flowIncidentsOverflow {
			return t, err
		}
		if err != nil || day < since || day > until {
			continue // a ValueError, which the Python skips, or a day outside the window
		}
		fields := eventsoutcome.Fields(f)
		kind := incidentsStalled
		if !stepUp {
			k, _, _ := strings.Cut(outcome, ":")
			kind = incidentsStrip(k)
			t.counts[[2]string{day, kind}]++
			if slices.Contains(flowIncidentsStops, kind) {
				e, ok := epicOf[f[2]]
				if !ok {
					e = flowIncidentsNone
				}
				t.stops[[2]string{e, kind}]++
			}
			cause, ok := fields[incidentsCause]
			if !ok {
				cause = incidentsNoCause
			}
			t.causes[[2]string{kind, cause}]++
			if slices.Contains(incidentsKinds, kind) && cause == flowIncidentsFalseStall {
				t.falseStall++
			}
		}
		if kind == incidentsStalled {
			inputs := make([]string, 0, len(flowIncidentsInputs))
			for _, k := range flowIncidentsInputs {
				v, ok := fields[k]
				if !ok {
					v = flowIncidentsNone
				}
				inputs = append(inputs, v)
			}
			t.stalls = append(t.stalls, flowIncidentsStall{time: f[0], agent: f[2], inputs: inputs, event: f[1]})
			if slices.Contains(inputs, flowIncidentsSet) {
				t.inputSet++
			}
		}
	}
	return t, nil
}

// flowIncidentsReport is the section's text; epic, when set, keeps only its own stops.
func flowIncidentsReport(t flowIncidentsTally, epic string) string {
	var b strings.Builder
	b.WriteString("day\tkind\tincidents\n")
	flowIncidentsRows(&b, t.counts, "")
	b.WriteString("\nepic\tkind\tstops\n")
	flowIncidentsRows(&b, t.stops, epic)
	b.WriteString("\nkind\tcause\tincidents\n")
	flowIncidentsRows(&b, t.causes, "")
	b.WriteString("\ntime\tagent\t" + strings.Join(flowIncidentsInputs, "\t") + "\tevent\n")
	for _, s := range t.stalls {
		b.WriteString(s.time + "\t" + s.agent + "\t" + strings.Join(s.inputs, "\t") + "\t" + s.event + "\n")
	}
	b.WriteString("\nfalse stalls: " + strconv.Itoa(t.inputSet+t.falseStall) + " (" + strconv.Itoa(t.inputSet) +
		" stalled incidents or step-ups with an input at 1, " + strconv.Itoa(t.falseStall) +
		" lead-hand or user-caught with cause=false-stall)\n")
	return b.String()
}

// flowIncidentsRows writes each key of counts and its count as a TSV row, keys in order; first, when
// set, keeps the keys whose first part it is.
func flowIncidentsRows(b *strings.Builder, counts map[[2]string]int, first string) {
	keys := make([][2]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y [2]string) int { return slices.Compare(x[:], y[:]) })
	for _, k := range keys {
		if first == "" || k[0] == first {
			b.WriteString(k[0] + "\t" + k[1] + "\t" + strconv.Itoa(counts[k]) + "\n")
		}
	}
}
