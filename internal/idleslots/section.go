package idleslots

// section.go runs flow's idle_slots section whole, as flow_idle_slots.py ran it (:39-42, :96-97,
// :205-257, :279-285): it reads the window, the ok events, the recorded names, the builds and
// waits (spans.go), the stories ready on the board now (sweep.go's sweepReady, each dated by the
// last commit to its status line), each story's touches and depends_on, and the conductor runs, then
// sweeps the window into its rows. internal/sections/flow_idle_slots.go is its caller.

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/recurring"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// The files and folders beside events.tsv that the section reads.
const (
	sectionBoardState = "board-state" // swarm.sh's state files, the stories' and the epics'
	sectionBriefs     = "briefs"      // the builders' briefs, each a recorded name
)

// sectionStatusArgs are the status commit query's flags after BoardLogAt's fixed ones: the time of
// the default branch's last commit that changed a line starting status:.
var sectionStatusArgs = []string{"-1", "-s", "--format=%ct", "-G^status:"}

// SectionInput is what Section reads. The strings from Board to Backlog are the environment's, which
// the caller reads; Since to Findings are flow's context arguments.
type SectionInput struct {
	Store    iface.Store
	Repo     iface.Repo
	Warner   *recurring.Warner // idle_slots' one git warning; must not be nil
	Board    string            // the board folder ("" for none)
	ReposDir string            // where a story's other repos are checked out
	Kinds    string            // the story kinds an agent builds, space-separated
	Backlog  string            // the backlog conductor's agent name today
	Since    string            // --since, or its 0000-00-00 placeholder for no lower bound
	Until    string            // --until, a YYYY-MM-DD day
	Epic     string            // --epic, "" for every epic
	Events   string            // events.tsv's path
	Findings string            // findings.tsv's path, two folders under the project
	Rows     []SpansRow        // outcomes' rows, in agents.tsv order
	Now      time.Time         // the real time now, which the window ends at when --until is later
}

// Section is the lines flow's idle_slots section prints: the line that says no story was ready, or
// the header and a row per epic, then the all row (with --epic, its row alone). Where the Python
// raised, it fails with the text str(e) gave there.
func Section(in SectionInput) ([]string, error) {
	lo := math.Inf(-1)
	if t, ok := spansSecs(in.Since); ok && t != 0 { // secs(since) or -inf: 0.0 is false too
		lo = t
	}
	hi, err := sectionHi(in.Until, in.Now)
	if err != nil {
		return nil, err
	}
	events, err := SpansEvents(in.Store, in.Events)
	if err != nil {
		return nil, err
	}
	dir := sectionDirname(in.Events)
	b := &Board{Store: in.Store, Repo: in.Repo, Dir: in.Board, State: boardJoin(dir, sectionBoardState), Warner: in.Warner}
	records, err := b.Recorded(boardJoin(dir, sectionBriefs), sectionBoardRows(in.Rows), sectionBoardEvents(events))
	if err != nil {
		return nil, err
	}
	spans, err := SpansRead(SpansInput{Store: in.Store, ReportDir: dir, Events: events, Rows: in.Rows, Full: records.Full, Backlog: in.Backlog, Hi: hi})
	if err != nil {
		return nil, err
	}
	waits, epics, err := sectionBoardWaits(in, b, spans, hi)
	if err != nil {
		return nil, err
	}
	under := map[string]map[string]bool{}
	for n, rs := range records.Under {
		under[n] = map[string]bool{}
		for _, r := range rs {
			under[n][r] = true
		}
	}
	project := sectionDirname(sectionDirname(in.Findings))
	clash := &sweepClash{
		Read: func(slug string) ([]touchesrows.Entry, map[string]bool, error) {
			fm, err := b.Story(slug)
			if err != nil {
				return nil, nil, err
			}
			return touchesrows.Entries(in.Store, fm, project, in.ReposDir), touchesrows.Deps(fm), nil
		},
		Shared: sweepShared(sectionSweepRows(in.Rows), under),
		Under:  under,
	}
	return sweepLines(sweepIn{
		Ready:   append(sectionSpans(spans.Ready), waits...),
		Builds:  sectionSpans(spans.Builds),
		Epics:   epics,
		Runs:    func(key string) []sweepRun { return sectionRuns(spans.ConductorRuns(key)) },
		Clashes: clash.clashes,
		Lo:      lo,
		Hi:      hi,
		Epic:    in.Epic,
	})
}

// sectionHi is the window's end: the earlier of the local midnight after until and now. An until
// fromisoformat does not read fails with ValueError's text for a string that is no ISO time; flow
// passes only a YYYY-MM-DD day, so the texts Python gives a day out of range are not kept.
func sectionHi(until string, now time.Time) (float64, error) {
	d, ok := pyfmt.FromISO(until)
	if !ok {
		return 0, errors.New("Invalid isoformat string: " + pyfmt.Repr(until))
	}
	next, err := pyfmt.AddDays(d, 1)
	if err != nil {
		return 0, err
	}
	t, err := pyfmt.Timestamp(next)
	if err != nil {
		return 0, err
	}
	return math.Min(t, float64(now.UnixNano())*spansNanoSecs), nil
}

// sectionBoardWaits is the stories on the board next would build that wait now (sweepReady), and
// the epics with each one's own. The last commit to a story's status line readies it too, read
// through BoardLogAt on the board's default branch; a git that fails is the Warner's, and one that
// cannot start fails the section before any later story is read, as Python raises there.
func sectionBoardWaits(in SectionInput, b *Board, spans *Spans, hi float64) ([]sweepSpan, map[string]string, error) {
	var names []string
	if in.Board != "" {
		paths, err := in.Store.Glob(boardJoin(in.Board, boardStories), "*"+boardExt)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range paths {
			names = append(names, boardStem(p))
		}
	}
	var stop error // the first git that could not start
	status := func(name string) string {
		if stop != nil {
			return ""
		}
		ref, err := b.Ref()
		if err != nil || ref == "" {
			stop = err
			return ""
		}
		q := recurring.LogQuery{Ref: ref, Args: sectionStatusArgs, Paths: []string{boardStories + "/" + name + boardExt}}
		out, _, err := recurring.BoardLogAt(in.Repo, in.Board, q)
		var failed *recurring.GitError
		switch {
		case errors.As(err, &failed):
			in.Warner.Warn(err)
			return ""
		case err != nil:
			stop = err
			return ""
		}
		return pytext.Text(out, pytext.DecodeReplace)
	}
	waits, epics, err := sweepReady(sweepBoard{
		Names: names,
		Epics: spans.EpicOf,
		Hi:    hi,
		Front: func(name string) (map[string]string, error) {
			if stop != nil {
				return nil, stop
			}
			return touchesrows.Front(in.Store, boardJoin(boardJoin(in.Board, boardStories), name+boardExt), boardJoin(b.State, boardStories))
		},
		Buildable:    func(fm map[string]string) (bool, error) { return b.Buildable(fm, in.Kinds) },
		StatusCommit: status,
		Readied:      spans.Readied,
		Closes:       func(slug string) []float64 { return spans.Closes[slug] },
		BuiltSince:   spans.BuiltSince,
		Day: func(t float64) (string, error) {
			if stop != nil {
				return "", stop
			}
			return pyfmt.DateFromTimestamp(t)
		},
	})
	if err == nil {
		err = stop
	}
	return waits, epics, err
}

// sectionDirname is os.path.dirname(p): p up to its last /, with the /s that end it dropped unless
// they are all it has.
func sectionDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if trimmed := strings.TrimRight(head, "/"); trimmed != "" {
		return trimmed
	}
	return head
}

// sectionBoardRows is the rows as Recorded reads them.
func sectionBoardRows(rows []SpansRow) []BoardRow {
	out := make([]BoardRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, BoardRow{Slug: r.Slug, Started: r.Started})
	}
	return out
}

// sectionSweepRows is the rows as sweepShared reads them.
func sectionSweepRows(rows []SpansRow) []sweepRow {
	out := make([]sweepRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, sweepRow{Slug: r.Slug, Started: r.Started})
	}
	return out
}

// sectionBoardEvents is the ok events as Recorded reads them.
func sectionBoardEvents(events []SpansEvent) []BoardEvent {
	out := make([]BoardEvent, 0, len(events))
	for _, e := range events {
		out = append(out, BoardEvent{Command: e.Cmd, Target: e.Target})
	}
	return out
}

// sectionSpans is spans as the sweep reads them, in their order.
func sectionSpans(spans []SpansSpan) []sweepSpan {
	out := make([]sweepSpan, 0, len(spans))
	for _, s := range spans {
		out = append(out, sweepSpan{Key: s.Key, Start: s.From, End: s.To})
	}
	return out
}

// sectionRuns is a conductor's runs as the sweep reads them.
func sectionRuns(spans []SpansSpan) []sweepRun {
	out := make([]sweepRun, 0, len(spans))
	for _, s := range spans {
		out = append(out, sweepRun{Start: s.From, End: s.To})
	}
	return out
}
