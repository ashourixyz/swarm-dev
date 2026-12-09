package sections

import (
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
)

// flowStartFailuresName is the start_failures section's name: its marker is
// bin/sections/flow/start_failures.
const flowStartFailuresName = "start_failures"

// flowStartFailuresRestartSeconds is how soon after a failed start an ok start of the same slug must
// come for the failure to count as restarted.
const flowStartFailuresRestartSeconds = 10 * 60

// The events.tsv kinds the section reads.
const (
	flowStartFailuresReviewKind = "review-agent"
	flowStartFailuresRetryKind  = "start-retry"
)

// flowStartFailuresColumns is how many columns an events.tsv row has.
const flowStartFailuresColumns = 5

// flowStartFailuresEndings follow `review-agent: review-<slug>` in a failed start's outcome, as
// bin/lib/build.sh's review_start_failed writes them and bin/lib/lifecycle.sh's no_review_events
// matches them: it did not start, its start was unclear, or it took its brief and stopped on an
// expired login.
var flowStartFailuresEndings = []string{" did not start", "'s start was unclear", " took its brief"}

// flowStartFailuresStart is one review-agent line, in log order.
type flowStartFailuresStart struct {
	slug string
	at   pyfmt.Datetime
	raw  string // the line's time as the log holds it
	ok   bool
}

// flowStartFailuresDay counts one local day's lines: failed starts and those restarted, or retries
// and those saved.
type flowStartFailuresDay struct{ n, hit int }

func init() {
	Register(FlowRunner, flowStartFailuresName, Section{Run: flowStartFailures})
}

// flowStartFailures is flow's start_failures section: starts that ran nothing, and whether a start
// followed. It reads events.tsv's review-agent and start-retry lines whose time parses.
//
// A failed start is a review-agent line whose outcome starts `review-agent: review-<slug>` and then one
// of flowStartFailuresEndings. It is restarted when a later ok review-agent line of the slug, in log
// order, comes 0 to flowStartFailuresRestartSeconds after it. It prints, per local day of the failed
// starts in the window, TSV day failed restarted_10m not_restarted; then, after a blank line, TSV slug
// failed_at (the line's raw time) for each one not restarted. A line in place of both with no failed
// start in the window.
//
// Then, after a blank line, start_agent's one retry in a fresh pane (bin/lib/agents.sh): its
// start-retry lines whose local day is in the window, as TSV day retried saved, saved counting the ok
// ones. A line in place of it with none in the window. --epic narrows neither.
//
// A naive and an aware time subtracted, or a time with no local day, fail the section through Fail with
// Python's text, as flow_start_failures.py's raise did. An events.tsv that is there and cannot be read
// fails through Fail too, with Go's os error text where Python printed its OSError ([Errno 21] Is a
// directory: '<path>'). The wrong number of arguments exits 2.
func flowStartFailures(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowStartFailuresName+": "+err.Error())
		return 2
	}
	since, until := flowStartFailuresArg(f, "since"), flowStartFailuresArg(f, "until")
	data, err := in.Store.ReadFile(flowStartFailuresArg(f, "events"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return in.Fail(err.Error())
	}
	starts, retries, err := flowStartFailuresRead(pytext.Text(data, pytext.DecodeIgnore), since, until)
	if err != nil {
		return in.Fail(err.Error())
	}
	days, missed, err := flowStartFailuresCount(starts, since, until)
	if err != nil {
		return in.Fail(err.Error())
	}
	var b strings.Builder
	if len(days) > 0 {
		b.WriteString("day\tfailed\trestarted_10m\tnot_restarted\n")
		flowStartFailuresRows(&b, days, true)
		if len(missed) > 0 {
			b.WriteString("\nslug\tfailed_at\n" + strings.Join(missed, "\n") + "\n")
		}
	} else {
		b.WriteString("no failed review-agent start in the window\n")
	}
	b.WriteString("\n")
	if len(retries) > 0 {
		b.WriteString("day\tretried\tsaved\n")
		flowStartFailuresRows(&b, retries, false)
	} else {
		b.WriteString("no start retried in a fresh pane in the window\n")
	}
	if _, err := io.WriteString(in.Stdout, b.String()); err != nil {
		return 1
	}
	return 0
}

// flowStartFailuresArg is the value of the context argument key, one of FlowKeys.
func flowStartFailuresArg(f Flow, key string) string {
	for _, a := range f.Args {
		if a.Key == key {
			return a.Value
		}
	}
	return ""
}

// flowStartFailuresRead reads the log's review-agent lines, ok and failed starts, in log order, and
// counts its start-retry lines whose local day is in the window, by that day.
func flowStartFailuresRead(text, since, until string) ([]flowStartFailuresStart, map[string]*flowStartFailuresDay, error) {
	var starts []flowStartFailuresStart
	retries := map[string]*flowStartFailuresDay{}
	for _, line := range pytext.Lines(text) {
		f := strings.Split(strings.TrimRight(line, "\n"), "\t")
		if len(f) != flowStartFailuresColumns || f[1] != flowStartFailuresReviewKind && f[1] != flowStartFailuresRetryKind {
			continue
		}
		at, ok := pyfmt.FromISO(f[0])
		if !ok {
			continue
		}
		o := eventsoutcome.Outcome(f)
		switch {
		case f[1] == flowStartFailuresRetryKind:
			day, err := pyfmt.LocalDate(at)
			if err != nil {
				return nil, nil, err
			}
			if since <= day && day <= until {
				n := flowStartFailuresAt(retries, day)
				n.n++
				if o == "ok" || strings.HasPrefix(o, "ok ") {
					n.hit++
				}
			}
		case strings.HasPrefix(o, "ok"):
			starts = append(starts, flowStartFailuresStart{f[2], at, f[0], true})
		case flowStartFailuresFailed(f[2], o):
			starts = append(starts, flowStartFailuresStart{f[2], at, f[0], false})
		}
	}
	return starts, retries, nil
}

// flowStartFailuresFailed reports whether outcome is a failed start of slug's review agent.
func flowStartFailuresFailed(slug, outcome string) bool {
	for _, end := range flowStartFailuresEndings {
		if strings.HasPrefix(outcome, "review-agent: review-"+slug+end) {
			return true
		}
	}
	return false
}

// flowStartFailuresCount counts the failed starts in the window by local day, and those restarted, and
// lists `<slug>\t<raw time>` for each one not restarted, in log order. Each start's local day is read,
// an ok one's too, as the Python reads it before it skips the ok ones.
func flowStartFailuresCount(starts []flowStartFailuresStart, since, until string) (map[string]*flowStartFailuresDay, []string, error) {
	days := map[string]*flowStartFailuresDay{}
	var missed []string
	for i, s := range starts {
		day, err := pyfmt.LocalDate(s.at)
		if err != nil {
			return nil, nil, err
		}
		if s.ok || !(since <= day && day <= until) {
			continue
		}
		back, err := flowStartFailuresRestarted(s, starts[i+1:])
		if err != nil {
			return nil, nil, err
		}
		n := flowStartFailuresAt(days, day)
		n.n++
		if back {
			n.hit++
		} else {
			missed = append(missed, s.slug+"\t"+s.raw)
		}
	}
	return days, missed, nil
}

// flowStartFailuresRestarted reports whether an ok start of failed's slug in later comes 0 to
// flowStartFailuresRestartSeconds after it. Like Python's any(), it stops at the first that does, and
// subtracts only the ok starts of the slug, so a naive and an aware time fail only where it reaches them.
func flowStartFailuresRestarted(failed flowStartFailuresStart, later []flowStartFailuresStart) (bool, error) {
	for _, s := range later {
		if s.slug != failed.slug || !s.ok {
			continue
		}
		d, err := pyfmt.SubSeconds(s.at, failed.at)
		if err != nil {
			return false, err
		}
		if d >= 0 && d <= flowStartFailuresRestartSeconds {
			return true, nil
		}
	}
	return false, nil
}

// flowStartFailuresAt is days[day], made at zero when it has none.
func flowStartFailuresAt(days map[string]*flowStartFailuresDay, day string) *flowStartFailuresDay {
	n := days[day]
	if n == nil {
		n = &flowStartFailuresDay{}
		days[day] = n
	}
	return n
}

// flowStartFailuresRows writes a row per day, in day order: day, the count and the hits, and, when
// rest, the count less the hits.
func flowStartFailuresRows(b *strings.Builder, days map[string]*flowStartFailuresDay, rest bool) {
	for _, day := range slices.Sorted(maps.Keys(days)) {
		n := days[day]
		b.WriteString(day + "\t" + strconv.Itoa(n.n) + "\t" + strconv.Itoa(n.hit))
		if rest {
			b.WriteString("\t" + strconv.Itoa(n.n-n.hit))
		}
		b.WriteString("\n")
	}
}
