package sections

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// incidentsName is the retro section's name, and its marker bin/sections/retro/incidents.
const incidentsName = "incidents"

func init() {
	Register(RetroRunner, incidentsName, Section{Run: incidents})
}

// incidentsKinds are bin/swarm.sh's INTERVENE_KINDS: the kinds `swarm.sh intervene` logs, which the
// section lists in full.
var incidentsKinds = []string{"lead-hand", "user-caught"}

// The parts of an events.tsv line the section reads.
const (
	incidentsColumns  = 5 // a line of any other width is no incident or escalate line
	incidentsKind     = "incident"
	incidentsEscalate = "escalate"
	incidentsStalled  = "stalled"         // the step-up trigger the section counts
	incidentsStepUp   = "stalled step-up" // the kind it counts such a step-up as
	incidentsNoCause  = "-"               // the cause of a line with no cause= field, and of a step-up
	incidentsCause    = "cause"
)

// incidentsLine is a lead-hand or user-caught line: when it was logged, as epoch seconds, and its row.
type incidentsLine struct {
	at                     float64
	day, kind, cause, text string
}

// incidentsCount is one kind and cause of the other incidents: how many, and the first and last day.
type incidentsCount struct {
	n           int
	first, last string
}

// incidents is retro's incidents section, which retro_incidents.py was: the times a person stepped in
// since the window's day, in full, then the other incidents counted.
//   - It reads events.tsv as open(path, errors="ignore") does: bad UTF-8 bytes dropped, then \r\n,
//     \r and \n each end a line. A line of 5 tab-separated fields whose kind is incident or escalate
//     counts; an escalate line counts only when it is a stalled step-up, ok (stalled: <from> -> <to>).
//   - A line's time is read as datetime.fromisoformat reads it, a naive time in local time, and its
//     day is its local day. A line whose time does not parse, or whose day is before the window's,
//     is left out.
//   - Every lead-hand and user-caught line prints as TSV `day kind cause text`, oldest first, the
//     kind and the text being the outcome either side of its first colon, stripped. The cause is the
//     cause= field, or - with none.
//   - After a blank line, every other kind and cause prints as one TSV row `kind cause incidents
//     first last`, in that order; a stalled step-up is kind `stalled step-up`, cause -.
//   - A part with nothing in it prints a line saying so, and a path that is not there prints one
//     line saying that. A path it cannot read prints the path and the error on stderr and exits 1.
func incidents(in Input) int {
	r, err := ReadRetro(in.Args)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, incidentsName+": "+err.Error())
		return 2
	}
	since, path := r.Value("day"), r.Value("events")
	if _, err := in.Store.Stat(path); err != nil {
		return incidentsWrite(in.Stdout, "no incidents: "+path+" does not exist\n")
	}
	data, err := in.Store.ReadFile(path)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, incidentsReadError(incidentsName, path, err))
		return 1
	}
	var steppedIn []incidentsLine
	others := map[[2]string]incidentsCount{}
	for _, line := range pytext.Lines(pytext.Text(data, pytext.DecodeIgnore)) {
		row, ok := incidentsRow(strings.Split(strings.TrimSuffix(line, "\n"), "\t"), since)
		if !ok {
			continue
		}
		if slices.Contains(incidentsKinds, row.kind) {
			steppedIn = append(steppedIn, row)
			continue
		}
		key := [2]string{row.kind, row.cause}
		c, seen := others[key]
		if !seen {
			c = incidentsCount{first: row.day, last: row.day}
		}
		others[key] = incidentsCount{n: c.n + 1, first: min(c.first, row.day), last: max(c.last, row.day)}
	}
	return incidentsWrite(in.Stdout, incidentsReport(since, steppedIn, others))
}

// incidentsRow reads one line's fields f as an incident row on or after since, and false for a line
// the section leaves out.
func incidentsRow(f []string, since string) (incidentsLine, bool) {
	if len(f) != incidentsColumns || f[1] != incidentsKind && f[1] != incidentsEscalate {
		return incidentsLine{}, false
	}
	outcome := eventsoutcome.Outcome(f)
	trigger, _, _, stepUp := report.StepUp(outcome)
	stepUp = stepUp && f[1] == incidentsEscalate
	if f[1] == incidentsEscalate && !(stepUp && trigger == incidentsStalled) {
		return incidentsLine{}, false
	}
	at, day, ok := incidentsTime(f[0])
	if !ok || day < since {
		return incidentsLine{}, false
	}
	if stepUp {
		return incidentsLine{at: at, day: day, kind: incidentsStepUp, cause: incidentsNoCause}, true
	}
	kind, text, _ := strings.Cut(outcome, ":")
	cause, has := eventsoutcome.Fields(f)[incidentsCause]
	if !has {
		cause = incidentsNoCause
	}
	return incidentsLine{at: at, day: day, kind: incidentsStrip(kind), cause: cause, text: incidentsStrip(text)}, true
}

// incidentsTime is datetime.fromisoformat(stamp.replace("Z", "+00:00")).astimezone(), as epoch
// seconds and its local day; false where Python raises ValueError. A naive time is read in local
// time.
func incidentsTime(stamp string) (float64, string, bool) {
	t, ok := pyfmt.FromISO(stamp)
	if !ok {
		return 0, "", false
	}
	at, err := pyfmt.Timestamp(t)
	if err != nil {
		return 0, "", false
	}
	local, err := pyfmt.FromTimestamp(at)
	if err != nil {
		return 0, "", false
	}
	return at, pyfmt.Date(local), true
}

// incidentsStrip is Python's str.strip(): s without the whitespace str.isspace takes at either end,
// which is Go's unicode.IsSpace and the separators \x1c to \x1f.
func incidentsStrip(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f })
}

// incidentsReport is the section's text: the stepped-in lines oldest first, a blank line, then the
// other incidents by kind and cause.
func incidentsReport(since string, steppedIn []incidentsLine, others map[[2]string]incidentsCount) string {
	var b strings.Builder
	if len(steppedIn) == 0 {
		b.WriteString("no lead-hand or user-caught lines since " + since + "\n")
	} else {
		sort.SliceStable(steppedIn, func(i, j int) bool { return steppedIn[i].at < steppedIn[j].at })
		b.WriteString("day\tkind\tcause\ttext\n")
		for _, l := range steppedIn {
			b.WriteString(strings.Join([]string{l.day, l.kind, l.cause, l.text}, "\t") + "\n")
		}
	}
	b.WriteString("\n")
	if len(others) == 0 {
		b.WriteString("no other incidents since " + since + "\n")
		return b.String()
	}
	keys := make([][2]string, 0, len(others))
	for k := range others {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	b.WriteString("kind\tcause\tincidents\tfirst\tlast\n")
	for _, k := range keys {
		c := others[k]
		b.WriteString(strings.Join([]string{k[0], k[1], strconv.Itoa(c.n), c.first, c.last}, "\t") + "\n")
	}
	return b.String()
}

// incidentsReadError is the one line a section prints on stderr when it cannot read path: its name,
// the path and the os error, without the path the error may name again.
func incidentsReadError(name, path string, err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return name + ": " + path + ": " + err.Error()
}

// incidentsWrite writes text to w: 0, or 1 when the write fails.
func incidentsWrite(w io.Writer, text string) int {
	if _, err := io.WriteString(w, text); err != nil {
		return 1
	}
	return 0
}
