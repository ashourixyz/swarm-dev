package requests

import (
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
)

// endsColumns is how many columns a line of events.tsv has: time, command, target, pane and outcome.
const endsColumns = 5

// Ends is what tells whether the work that a request points to has ended.
type Ends struct {
	Events   []byte                            // events.tsv
	OffBoard func(kind Kind, slug string) bool // whether the story's or epic's file is off the board or done
	Merged   func(url string) bool             // whether the PR has merged
}

// Has reports whether what the open request q points to has ended. It is false for a request that has ended,
// for a standing one and for one that points to nothing.
func (e Ends) Has(q Request) bool {
	if q.End != "" || q.Standing {
		return false
	}
	switch q.Points {
	case PR:
		return e.Merged(q.PointsTo)
	case Story, Epic:
		return e.OffBoard(q.Points, q.PointsTo) && e.finished(q)
	}
	return false
}

// finished reports whether events.tsv lets the story or epic that q points to, whose file is off the board or
// done, pass as finished. A story needs a line that says so, as a drop or a hand edit takes its file off too.
// An epic needs none, since none is written when it leaves with its last story's PR. The last line decides: a
// slug that finished, came back and was dropped is not finished. A line names a slug and not whether it is a
// story or an epic, so a drop keeps an epic's request open too: open is the safe side, as the lead can still
// end it, and a request is never pointed at a slug that both have. Only a line from the second q was pointed in,
// or later, counts. events.tsv keeps whole seconds, and a request is pointed only at work that is still open,
// so a finish in that second came after it.
func (e Ends) finished(q Request) bool {
	since, finished := q.Pointed.Truncate(time.Second), q.Points == Epic
	for line := range strings.Lines(string(e.Events)) {
		row := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(row) < endsColumns || row[2] != q.PointsTo {
			continue
		}
		if at, err := time.Parse(time.RFC3339, row[0]); err != nil || at.Before(since) {
			continue
		}
		switch outcome := eventsoutcome.Outcome(row); row[1] {
		case "finish":
			finished = finished || outcome == "ok"
		case "reconcile":
			finished = finished || strings.HasPrefix(outcome, "ok (finished")
		case "drop":
			finished = finished && !strings.HasPrefix(outcome, "ok (") // drop's ok gives its reason
		}
	}
	return finished
}
