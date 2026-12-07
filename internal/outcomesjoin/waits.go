package outcomesjoin

// This file holds outcomes_join.py's waits: the review times a review's ok line names, the board's
// status commits, the ok lines of events.tsv, and the held, ready_wait and green_to_review columns
// read from them. Nothing runs it yet: outcomes_join.py is the copy that runs.

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// pySpaceClass is Python's \s in a str pattern as a regexp class: str.isspace's characters.
const pySpaceClass = `\t-\r\x1c-\x1f\x{85}\p{Z}`

// The patterns the Python matches, with Python's Unicode \s and \d.
var (
	// prURLRe is the PRs a review's `ok (<PRs>)` names.
	prURLRe = regexp.MustCompile(`https://github\.com/[^/` + pySpaceClass + `]+/[^/` + pySpaceClass + `]+/pull/\p{Nd}+`)
	// statusRe is an added status line in the board log's diff.
	statusRe = regexp.MustCompile(`^\+status:[` + pySpaceClass + `]*(ready|blocked)[` + pySpaceClass + `]*$`)
	// roundRe is a review round's outcome that carries its round.
	roundRe = regexp.MustCompile(`^ok \(round \p{Nd}+\)$`)
)

// The events.tsv columns the waits read, and the width of a row they read.
const (
	timeCol   = 0
	cmdCol    = 1
	targetCol = 2
	rowWidth  = 5
)

// The outcomes the waits read, and the target names the backlog goes by.
const (
	okOutcome      = "ok"
	okOpen         = "ok ("
	backlogTarget  = "backlog"   // a report event's target for the backlog's conductor
	backlogKey     = "--backlog" // conduct's target for it, which the waits key it by
	oldBacklogName = "conduct-backlog"
	conductPrefix  = "conduct-"
	reportSuffix   = ".report.md"
	reviewPrefix   = "review="
	commitSep      = "\x01"
	newFilePrefix  = "+++ "
	newPathPrefix  = "+++ b/"
	secondsPerMin  = 60
	microsPerSec   = 1e6
	nanosPerSec    = 1e-9
	readyStatus    = "ready"
	naiveOffset    = "+00:00"
	dateOnlyLength = len("YYYY-MM-DD")
	midnight       = "T00:00:00"
)

// PRTimes is one PR of a slug as the waits read it from the meta: its URL, createdAt and closedAt
// as gh gives them (fields 0, 3 and 7 of a parsed PR). gh sets closedAt on a merged PR too.
type PRTimes struct {
	URL, Created, Closed string
}

// Waits is what outcomes_join.py reads for the held, ready_wait and green_to_review columns, keyed
// as the Python keys it. NewWaits makes one; ReadBoard and ReadOKLines fill it.
type Waits struct {
	ReadyAt     map[string][]float64 // a story's ready times: its ready status commits and ok unblocks
	BlockedAt   map[string][]float64 // a story's blocked status commits
	Conducting  map[string][]float64 // an ok conduct's target (an epic, or --backlog): the run starts
	Reported    map[string][]float64 // the same keys: the times a conductor's report logged
	Closed      map[string][]float64 // an agent name: its ok closes
	RoundStarts map[string][]float64 // a slug: its review rounds' starts
	store       iface.Store
	reportDir   string // the folder of events.tsv, where conduct-<epic>.report.md sits
	backlog     string // the backlog conductor's name today, as bash's conductor_name backlog gives it
}

// NewWaits returns empty Waits that stat the reports beside the events log at eventsPath, with
// backlog as the backlog conductor's name today (bash's conductor_name backlog, passed in).
func NewWaits(st iface.Store, eventsPath, backlog string) *Waits {
	return &Waits{
		ReadyAt: map[string][]float64{}, BlockedAt: map[string][]float64{},
		Conducting: map[string][]float64{}, Reported: map[string][]float64{},
		Closed: map[string][]float64{}, RoundStarts: map[string][]float64{},
		store: st, reportDir: filepath.Dir(eventsPath), backlog: backlog,
	}
}

// waitSecs is outcomes_join.py's secs: a time in epoch seconds, false when it does not parse. It
// reads the forms report.MergeTime reads, with every Z as +00:00. A time with no offset, or a date
// alone, is local, as Python's naive datetime is.
func waitSecs(t string) (float64, bool) {
	if at, ok := report.MergeTime(t); ok {
		return float64(at.UnixMicro()) / microsPerSec, true
	}
	naive := t
	if len(t) == dateOnlyLength {
		naive += midnight
	}
	at, ok := report.MergeTime(naive + naiveOffset)
	if !ok {
		return 0, false
	}
	local := time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), at.Second(), 0, time.Local)
	return float64(local.Unix()) + float64(at.Nanosecond()/int(time.Microsecond))/microsPerSec, true
}

// wholeMinutes is str(round(d / 60)): Python rounds half to even.
func wholeMinutes(d float64) string {
	return strconv.FormatInt(int64(math.RoundToEven(d/secondsPerMin)), 10)
}

// EventRows is events.tsv's rows as outcomes_join.py reads them: the bytes decoded with
// errors="ignore", \r\n and \r ending a line as text mode reads them, and each line split at tabs.
func EventRows(b []byte) [][]string {
	text := strings.ReplaceAll(pytext.DecodeIgnore(b), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	var rows [][]string
	for _, line := range strings.Split(text, "\n") {
		rows = append(rows, strings.Split(line, "\t"))
	}
	return rows
}

// ReadEvents is EventRows over the file at path, and no rows when it does not exist (os.path.exists:
// a failed stat counts as missing). A file there that cannot be read is an error, where Python stops.
func ReadEvents(st iface.Store, path string) ([][]string, error) {
	if _, err := st.Stat(path); err != nil {
		return nil, nil
	}
	b, err := st.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return EventRows(b), nil
}

// okTime is the time of a row the waits read: a row of five columns whose outcome is ok or starts
// "ok (", and whose time parses. It returns the row's outcome too.
func okTime(e []string) (float64, string, bool) {
	o := eventsoutcome.Outcome(e)
	if len(e) != rowWidth || (o != okOutcome && !strings.HasPrefix(o, okOpen)) {
		return 0, o, false
	}
	t, ok := waitSecs(e[timeCol])
	return t, o, ok
}

// OpenAt is open_at: the URLs of the PRs in prs (one slug's) open at t, created by then and not
// closed (or merged) by then. A PR whose creation time does not parse is never open.
func OpenAt(prs []PRTimes, t float64) []string {
	var open []string
	for _, p := range prs {
		created, ok := waitSecs(p.Created)
		closed, wasClosed := waitSecs(p.Closed)
		if ok && created <= t && !(wasClosed && closed <= t) {
			open = append(open, p.URL)
		}
	}
	return open
}

// NamedReviews is named_reviews: each PR's key (report.PRKey) to the review=<time> of every ok
// review that names it. A review's `ok (<PRs>)` names the PRs in it; a bare ok, logged before reviews
// named their PRs, goes to its slug's one PR open then (prs, by slug), and to none when it had more.
func NamedReviews(rows [][]string, prs map[string][]PRTimes) map[string][]string {
	named := map[string][]string{}
	for _, e := range rows {
		t, o, ok := okTime(e)
		if !ok || e[cmdCol] != "review" {
			continue
		}
		urls := prURLRe.FindAllString(o, -1)
		if o == okOutcome {
			urls = OpenAt(prs[e[targetCol]], t)
			if len(urls) != 1 {
				urls = nil
			}
		}
		for _, u := range urls {
			named[report.PRKey(u)] = append(named[report.PRKey(u)], reviewPrefix+e[timeCol])
		}
	}
	return named
}

// storySlug is os.path.splitext(os.path.basename(path))[0]: the name without its last extension,
// where a name's leading dots start no extension.
func storySlug(path string) string {
	base := path[strings.LastIndex(path, "/")+1:]
	lead := len(base) - len(strings.TrimLeft(base, "."))
	if dot := strings.LastIndex(base, "."); dot > lead {
		return base[:dot]
	}
	return base
}

// ReadBoard adds the board log's status commits: each added `status: ready` or `status: blocked`
// line, at its commit's time, to the story its file is named for. log is git log -p over the board's
// stories with each commit as "\x01<committer time>" (recurring's BoardLog). The parse itself keeps
// a status line in any file the log shows, as Python does. A commit time that is not a number, on a
// commit with a status line, is an error, where Python stops.
func (w *Waits) ReadBoard(log string) error {
	commits := strings.Split(log, commitSep)
	for _, commit := range commits[1:] {
		lines := strings.Split(commit, "\n")
		path := ""
		for _, l := range lines[1:] {
			if strings.HasPrefix(l, newFilePrefix) {
				path = ""
				if strings.HasPrefix(l, newPathPrefix) {
					path = l[len(newPathPrefix):]
				}
				continue
			}
			m := statusRe.FindStringSubmatch(l)
			if path == "" || m == nil {
				continue
			}
			t, err := strconv.ParseFloat(strings.TrimSpace(lines[0]), 64)
			if err != nil {
				return fmt.Errorf("board log: a commit time %q: %w", lines[0], err)
			}
			to := w.BlockedAt
			if m[1] == readyStatus {
				to = w.ReadyAt
			}
			to[storySlug(path)] = append(to[storySlug(path)], t)
		}
	}
	return nil
}

// reportTime is a report event's time: the time inside its `ok (<time>)`, as Python's o[4:-1].
func reportTime(o string) (float64, bool) {
	if !strings.HasPrefix(o, okOpen) {
		return 0, false
	}
	inner := o[len(okOpen):]
	_, last := utf8.DecodeLastRuneInString(inner)
	return waitSecs(inner[:len(inner)-last])
}

// ReadOKLines adds events.tsv's ok lines: an unblock readies its story, a conduct starts a run of its
// target, a report logs its conductor's report at the time it names (backlog's under --backlog), an
// ok close (close or close:<anything>) closes the agent its target names (report.AgentName), and a
// review-agent or review-agent:next line, ok or `ok (round <n>)`, starts a review round of its slug.
func (w *Waits) ReadOKLines(rows [][]string) {
	for _, e := range rows {
		t, o, ok := okTime(e)
		if !ok {
			continue
		}
		cmd, target := e[cmdCol], e[targetCol]
		switch {
		case cmd == "unblock":
			w.ReadyAt[target] = append(w.ReadyAt[target], t)
		case cmd == "conduct":
			w.Conducting[target] = append(w.Conducting[target], t)
		case cmd == "report":
			if at, ok := reportTime(o); ok {
				if target == backlogTarget {
					target = backlogKey
				}
				w.Reported[target] = append(w.Reported[target], at)
			}
		case strings.Split(cmd, ":")[0] == "close":
			name := report.AgentName(target)
			w.Closed[name] = append(w.Closed[name], t)
		case (cmd == "review-agent" || cmd == "review-agent:next") && (o == okOutcome || roundRe.MatchString(o)):
			w.RoundStarts[target] = append(w.RoundStarts[target], t)
		}
	}
}

// RunEnds is run_ends: the times a conductor run of epic ("" for the backlog's) could have ended.
// They are its agent's ok closes, its reports' logged times and its report file's mtime while the
// file is there. The backlog's agent is conduct-backlog in older logs, and today the name
// bash's conductor_name backlog gives. Both count.
func (w *Waits) RunEnds(epic string) []float64 {
	names, key, file := []string{report.AgentName(conductPrefix + epic)}, epic, epic
	if epic == "" {
		names, key, file = []string{oldBacklogName, w.backlog}, backlogKey, backlogTarget
	}
	var ends []float64
	for _, n := range names {
		if n != "" {
			ends = append(ends, w.Closed[n]...)
		}
	}
	ends = append(ends, w.Reported[key]...)
	info, err := w.store.Stat(filepath.Join(w.reportDir, conductPrefix+file+reportSuffix))
	if err == nil {
		m := info.ModTime()
		ends = append(ends, float64(m.Unix())+float64(m.Nanosecond())*nanosPerSec)
	}
	return ends
}

// latest is the greatest of ts at or before s, false with none.
func latest(ts []float64, s float64) (float64, bool) {
	best, found := 0.0, false
	for _, t := range ts {
		if t <= s && (!found || t > best) {
			best, found = t, true
		}
	}
	return best, found
}

// anyIn reports whether a time in ts falls in (from, to].
func anyIn(ts []float64, from, to float64) bool {
	for _, t := range ts {
		if from < t && t <= to {
			return true
		}
	}
	return false
}

// ReadyTime is ready_time: the story's last ready time at or before s, false when it has none or a
// block came after that ready, by s.
func (w *Waits) ReadyTime(slug string, s float64) (float64, bool) {
	ready, ok := latest(w.ReadyAt[slug], s)
	if !ok || anyIn(w.BlockedAt[slug], ready, s) {
		return 0, false
	}
	return ready, true
}

// Held is held: the whole minutes a story's first build, started at start, waited ready under the
// conductor run it started in, from the later of the run's start and the story's ready time. It is
// empty when start or the ready time is unknown, and 0 with no run of the story's epic ("" for the
// backlog) by then, or when that run ended (RunEnds) before the start.
func (w *Waits) Held(slug, epic, start string) string {
	s, ok := waitSecs(start)
	if !ok {
		return ""
	}
	ready, ok := w.ReadyTime(slug, s)
	if !ok {
		return ""
	}
	key := epic
	if epic == "" {
		key = backlogKey
	}
	run, ok := latest(w.Conducting[key], s)
	if !ok || anyIn(w.RunEnds(epic), run, s) {
		return "0"
	}
	return wholeMinutes(s - math.Max(ready, run))
}

// ReadyWait is ready_wait: the whole minutes from the story's ready time (ReadyTime, unclipped by any
// run) to its first build's start. It is 0 when every ready signal came after the start, and empty
// when start is unknown, the story has no ready signal, or a block came after its ready.
func (w *Waits) ReadyWait(slug, start string) string {
	s, ok := waitSecs(start)
	if !ok {
		return ""
	}
	if _, before := latest(w.ReadyAt[slug], s); !before {
		if len(w.ReadyAt[slug]) > 0 {
			return "0"
		}
		return ""
	}
	ready, ok := w.ReadyTime(slug, s)
	if !ok {
		return ""
	}
	return wholeMinutes(s - ready)
}

// GreenToReview is green_to_review: the whole minutes from the later of the PR's green (green, from
// GreenAt; nil when it has none) and its creation to the first review round of slug started at or
// after that and, when the PR closed, by its close. It is empty with no green or no such round. A
// round before the head went green, or before the PR opened, is not this PR's.
func (w *Waits) GreenToReview(slug string, pr PRTimes, green *float64) string {
	if green == nil {
		return ""
	}
	since := *green
	if created, ok := waitSecs(pr.Created); ok {
		since = math.Max(since, created)
	}
	closed, wasClosed := waitSecs(pr.Closed)
	start, found := 0.0, false
	for _, t := range w.RoundStarts[slug] {
		if t >= since && (!wasClosed || t <= closed) && (!found || t < start) {
			start, found = t, true
		}
	}
	if !found {
		return ""
	}
	return wholeMinutes(start - since)
}
