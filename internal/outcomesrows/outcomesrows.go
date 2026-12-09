// Package outcomesrows is the reader behind swarm.sh outcomes' rows, through the binary's
// _outcomes-rows entry: one row per builder line of agents.tsv, with what events.tsv says happened to
// that build. It is bin/lib/outcomes_rows.py's rules in Go, and each name it gives a Python one
// (slug_of, pulls, of, midnight) is that function of the Python it replaced.
//
// This file holds the build record and the events pairing: which escalation steps, tells, closes and
// step-ups go to which build, and which builds are attempts. A build comes in with its slug, its start
// and its time already read, so nothing here reads a session log. Like every rules package, it reads
// no file and no clock: the caller passes the files' bytes and the local zone.
package outcomesrows

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// The agents.tsv and events.tsv columns the pairing reads.
const (
	dayCol    = 0
	roleCol   = 1
	nameCol   = 2
	modelCol  = 4 // agents.tsv's model column
	eventCols = 5 // an events.tsv line: time, event, target, pane, outcome
	whenCol   = 0
	kindCol   = 1
	targetCol = 2
)

// The events and outcomes the pairing reads.
const (
	escalateKind = "escalate"
	dialogKind   = "dialog"
	resetKind    = "reset"
	dropKind     = "drop"
	bareTell     = "tell"
	findingsTell = "tell:findings"
	tellKind     = "tell"
	closeKind    = "close"
	okOutcome    = "ok"
	okDetail     = "ok ("
	answerKey    = "answer"
	stepUpCause  = "step-up:"
)

// steps are the events of an escalation cycle; a reset, drop or escalate ends one.
var steps = []string{escalateKind, dialogKind, "escalated", resetKind, dropKind}

// answers are the dialog outcomes whose answer shows: ok (accepted) and ok (dismissed).
var answers = []string{"accepted", "dismissed"}

// maxFold is CPython's max_fold_seconds: how far back mktime looks for an earlier reading of a
// local time.
const maxFold = 24 * 60 * 60

// microsPerSecond turns a time's microseconds into seconds, as Python's timestamp() divides them.
const microsPerSecond = 1e6

// dateLen is a YYYY-MM-DD date's length.
const dateLen = len("YYYY-MM-DD")

// utcOffset is what Python's secs puts for a Z.
const utcOffset = "+00:00"

// CountKinds are the steer counts a row prints, in its column order (tells_findings, tells_nudge,
// tells_resume, closes). Each call returns a fresh slice.
func CountKinds() []string {
	return []string{findingsTell, "tell:nudge", "tell:resume", closeKind}
}

// StepKeys are the escalation steps a row prints, in its column order (escalate_at, dialog_at,
// dialog, escalated_at, reset_at, drop_at). Each call returns a fresh slice.
func StepKeys() []string {
	return []string{escalateKind, dialogKind, answerKey, "escalated", resetKind, dropKind}
}

// Build is one builder line of agents.tsv: outcomes_rows.py's build record. Fields, Slug, Started, T
// and HasT come in; Pair sets the rest.
type Build struct {
	Fields  []string // agents.tsv's seven fields: day, role, name, provider, model, effort, session
	Slug    string   // the log's slug, or the agents.tsv name
	Started string   // the log's first timestamp, or "" with no log
	T       float64  // when it started, in epoch seconds
	HasT    bool     // false when neither Started nor the day parses: no event goes to it

	Steer     map[string]int    // tells by kind and closes, by the event that counts them
	At        map[string]string // each escalation step's time, and the dialog's answer
	Times     []string          // its own tell:findings=<time> entries
	SlugTimes []string          // the tell:findings times of every build of its slug, in agents.tsv order
	Cause     string            // the last close's cause: "" for none or a bare close
	Rung      bool              // the next rung of a step-up, so the same attempt as the build it replaced
	N         int               // its attempt number for the slug
}

// NewBuild is the build record of one agents.tsv line whose slug and start are read: its time is
// Started's, or 00:00 in loc on its day when it has no log.
func NewBuild(fields []string, slug, started string, loc *time.Location) *Build {
	b := &Build{Fields: fields, Slug: slug, Started: started, Steer: map[string]int{}, At: map[string]string{}}
	if started != "" {
		b.T, b.HasT = Secs(started, loc)
	} else {
		b.T, b.HasT = Midnight(fields[dayCol], loc)
	}
	return b
}

// Counts are the build's steer counts, in CountKinds' order.
func (b *Build) Counts() []string {
	var out []string
	for _, k := range CountKinds() {
		out = append(out, strconv.Itoa(b.Steer[k]))
	}
	return out
}

// Steps are the build's escalation steps, in StepKeys' order, "" for each that did not happen.
func (b *Build) Steps() []string {
	var out []string
	for _, k := range StepKeys() {
		out = append(out, b.At[k])
	}
	return out
}

// Lines are a file's lines as Python's open(path, errors="ignore") gives them: a byte that is not
// UTF-8 is dropped, \r\n and a lone \r end a line as \n does, and no line keeps its end.
func Lines(data []byte) []string {
	s := strings.ToValidUTF8(string(data), "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// Midnight is outcomes_rows.py's midnight: 00:00 in loc on an agents.tsv day, in epoch seconds, read
// as strptime's %Y-%m-%d reads it. So a one-digit month or day passes, as does a day of a space and
// a digit, and the year and the day's second digit may be any Unicode decimal digit. false when it
// does not parse or is no real day.
func Midnight(day string, loc *time.Location) (float64, bool) {
	y, m, d, ok := strptimeDate(day)
	if !ok || !realDay(y, m, d) {
		return 0, false
	}
	return float64(mktime(time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC), loc)), true
}

// Secs is outcomes_rows.py's secs: a time as events.tsv and started write it, in epoch seconds, as
// datetime.fromisoformat reads it once each Z is +00:00. A time with an offset is read by
// report.MergeTime, so in the forms every supported python3 reads alike. One with none (a date
// alone, or a date and a clock) is a wall time in loc, as Python's timestamp() reads a naive time.
func Secs(t string, loc *time.Location) (float64, bool) {
	if at, ok := report.MergeTime(t); ok {
		return float64(at.UnixMicro()) / microsPerSecond, true
	}
	s := strings.ReplaceAll(t, "Z", utcOffset)
	if len(s) == dateLen {
		s += "T00:00"
	}
	wall, ok := report.MergeTime(s + utcOffset)
	if !ok {
		return 0, false
	}
	return float64(mktime(wall.Truncate(time.Second), loc)) + float64(wall.Nanosecond()/int(time.Microsecond))/microsPerSecond, true
}

// mktime is CPython's local_to_seconds with fold 0: the epoch second at which loc's clock reads the
// wall time held in wall's UTC fields. A time loc's clock reads twice takes the earlier; one it skips
// takes the later of its two readings, as if the clock had not moved yet.
func mktime(wall time.Time, loc *time.Location) int64 {
	t := wall.Unix()
	local := func(u int64) int64 {
		w := time.Unix(u, 0).In(loc)
		return time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), 0, time.UTC).Unix()
	}
	a := local(t) - t
	u1 := t - a
	t1 := local(u1)
	var b int64
	if t1 == t {
		u2 := u1 - maxFold
		if b = local(u2) - u2; a == b {
			return u1
		}
	} else {
		b = t1 - u1
	}
	u2 := t - b
	switch {
	case local(u2) == t:
		return u2
	case t1 == t:
		return u1
	}
	return max(u1, u2)
}

// strptimeDate reads day as _strptime's regex for %Y-%m-%d does, then the end it requires: Y is
// \d\d\d\d, m is 1[0-2]|0[1-9]|[1-9], d is 3[0-1]|[1-2]\d|0[1-9]|[1-9]| [1-9], each the first
// alternative the rest of the pattern takes.
func strptimeDate(day string) (y, m, d int, ok bool) {
	rs := []rune(day)
	if len(rs) < len("YYYY-") {
		return 0, 0, 0, false
	}
	for _, r := range rs[:4] {
		if !unicode.IsDigit(r) {
			return 0, 0, 0, false
		}
		y = y*10 + digitValue(r)
	}
	if rs[4] != '-' { // outcome-scan: ok an agents.tsv day's fifth character, not an events.tsv column
		return 0, 0, 0, false
	}
	rest := rs[5:]
	m, n := month(rest)
	if n == 0 {
		return 0, 0, 0, false
	}
	d, k := dayOfMonth(rest[n+1:])
	return y, m, d, k > 0 && n+1+k == len(rest)
}

// month is the first of %m's alternatives that a - follows: its value and its length, 0 for none.
func month(rs []rune) (int, int) {
	followed := func(n int) bool { return len(rs) > n && rs[n] == '-' }
	switch {
	case len(rs) > 1 && rs[0] == '1' && rs[1] >= '0' && rs[1] <= '2' && followed(2):
		return 10 + int(rs[1]-'0'), 2
	case len(rs) > 1 && rs[0] == '0' && rs[1] >= '1' && rs[1] <= '9' && followed(2):
		return int(rs[1] - '0'), 2
	case len(rs) > 0 && rs[0] >= '1' && rs[0] <= '9' && followed(1):
		return int(rs[0] - '0'), 1
	}
	return 0, 0
}

// dayOfMonth is the first of %d's alternatives that matches: its value and its length, 0 for none.
// The match ends there, so what is left after it fails the date.
func dayOfMonth(rs []rune) (int, int) {
	in := func(r rune, lo, hi rune) bool { return r >= lo && r <= hi }
	switch {
	case len(rs) > 1 && rs[0] == '3' && in(rs[1], '0', '1'):
		return 30 + int(rs[1]-'0'), 2
	case len(rs) > 1 && in(rs[0], '1', '2') && unicode.IsDigit(rs[1]):
		return 10*int(rs[0]-'0') + digitValue(rs[1]), 2
	case len(rs) > 1 && rs[0] == '0' && in(rs[1], '1', '9'):
		return int(rs[1] - '0'), 2
	case len(rs) > 0 && in(rs[0], '1', '9'):
		return int(rs[0] - '0'), 1
	case len(rs) > 1 && rs[0] == ' ' && in(rs[1], '1', '9'):
		return int(rs[1] - '0'), 2
	}
	return 0, 0
}

// digitValue is the value int() gives a decimal digit (category Nd). Unicode puts each script's
// digits 0 to 9 in a row, so it is how many digits come just before r, mod 10.
func digitValue(r rune) int {
	n := 0
	for unicode.IsDigit(r - rune(n) - 1) {
		n++
	}
	return n % 10
}

// realDay reports whether datetime takes the date: year 1 to 9999 and a day its month has.
func realDay(y, m, d int) bool {
	return y >= 1 && y <= 9999 && time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC).Day() == d
}

// Of is outcomes_rows.py's of: the builds with a time that an events.tsv target names, by slug or
// agents.tsv name, and a build whose slug is unknown (so it is the name) by the name agents.tsv keeps
// for the target, which cuts a slug over report.AgentNameMax. A build whose log names another slug
// with the same cut is not one of them.
func Of(builds []*Build, target string) []*Build {
	cut := report.AgentName(target)
	var out []*Build
	for _, b := range builds {
		name := b.Fields[nameCol]
		if b.HasT && (target == b.Slug || target == name || b.Slug == name && name == cut) {
			out = append(out, b)
		}
	}
	return out
}

// event is one ok line of events.tsv that goes to a build: its time and its fields, the outcome
// without its key=value tail.
type event struct {
	t                  float64
	when, kind, target string
	outcome            string
}

// stepUp is one step-up's escalate line: its time, target and STEP_UP's three groups.
type stepUp struct {
	t               float64
	target, trigger string
	from, to        string
}

// Rules are what the pairing takes besides its inputs: the escalate role's model (policy) and the
// local zone, where a time with no offset is read.
type Rules struct {
	EscalateModel string
	Loc           *time.Location
}

// Pair is outcomes_rows.py's events pairing over the lines of events.tsv: it fills each build's steer
// counts, escalation steps, tell:findings times, close cause, rung and attempt number. builds are in
// agents.tsv order.
func (r Rules) Pair(builds []*Build, events []string) {
	oks, escalates, ups := r.readEvents(events)
	pairSteps(builds, oks, escalates)
	// Every build of a slug carries all its tell:findings times, a build before since among them:
	// a retry's minutes count the first build's tells too.
	bySlug := map[string][]string{}
	for _, b := range builds {
		bySlug[b.Slug] = append(bySlug[b.Slug], b.Times...)
	}
	for _, b := range builds {
		b.SlugTimes = bySlug[b.Slug]
	}
	pairStepUps(builds, ups)
	// A rung is the same attempt as the build it replaced, so attempt counts only the others.
	tries := map[string]int{}
	for _, b := range builds {
		if !b.Rung {
			tries[b.Slug]++
		}
		b.N = max(tries[b.Slug], 1)
	}
}

// readEvents keeps the lines that count: five fields, an outcome (read without its key=value tail)
// of ok or ok (...), and a time that parses, since a refused or interrupted tell never reached the
// builder. A step-up's escalate line is a step-up whether or not it started a build; as an escalate
// it counts only when it started one (report.EscalateBuild). escalates are each target's counted
// escalate times, in event order.
func (r Rules) readEvents(lines []string) ([]event, map[string][]float64, []stepUp) {
	var oks []event
	escalates := map[string][]float64{}
	var ups []stepUp
	for _, line := range lines {
		f := strings.Split(line, "\t")
		if len(f) != eventCols {
			continue
		}
		e := event{when: f[whenCol], kind: f[kindCol], target: f[targetCol], outcome: eventsoutcome.Outcome(f)}
		if e.outcome != okOutcome && !strings.HasPrefix(e.outcome, okDetail) {
			continue
		}
		var ok bool
		if e.t, ok = Secs(e.when, r.Loc); !ok {
			continue
		}
		if e.kind == escalateKind {
			if trigger, from, to, up := report.StepUp(e.outcome); up {
				ups = append(ups, stepUp{t: e.t, target: e.target, trigger: trigger, from: from, to: to})
			}
			if !report.EscalateBuild(e.outcome, r.EscalateModel) {
				continue
			}
			escalates[e.target] = append(escalates[e.target], e.t)
		}
		oks = append(oks, e)
	}
	return oks, escalates, ups
}

// pairSteps gives each counted line to its build. A tell is logged as tell:<kind>; a bare tell, from
// logs before kinds, sent findings. An escalation step goes to its target's open cycle (escalateCycle
// opens one), and a reset or drop ends it; by event order, the last step of a kind is kept. A tell or
// close goes to the build of its target that started last at or before it. A close counts whatever
// its cause (close:<cause>), and the build's cause is its last close's.
func pairSteps(builds []*Build, oks []event, escalates map[string][]float64) {
	cycle := map[string]*Build{}
	seen := map[string]int{}
	for _, e := range oks {
		c := e.kind
		if c == bareTell {
			c = findingsTell
		}
		if slices.Contains(steps, c) {
			if c == escalateKind {
				mine, times := seen[e.target], escalates[e.target]
				own := func(b *Build) bool { return b.Started != "" && nearest(b.T, times) == mine }
				cycle[e.target] = escalateCycle(builds, e, own)
				seen[e.target]++
			}
			b := cycle[e.target]
			if c == resetKind || c == dropKind {
				delete(cycle, e.target)
			}
			if b != nil {
				b.At[c] = e.when
				if c == dialogKind {
					b.At[answerKey] = answer(e.outcome)
				}
			}
			continue
		}
		head, cause, _ := strings.Cut(c, ":")
		if head != tellKind && head != closeKind {
			continue
		}
		b := lastStarted(Of(builds, e.target), e.t)
		switch {
		case b == nil:
		case head == closeKind:
			b.Steer[closeKind]++
			b.Cause = cause
		default:
			b.Steer[c]++
			if c == findingsTell {
				b.Times = append(b.Times, c+"="+e.when)
			}
		}
	}
}

// escalateCycle is the build an escalate line opens a cycle for: the next escalate build of its
// target with none, in agents.tsv order. build_story logs the escalate as its build starts, so a
// later free build takes the cycle instead when it is the escalate's own (it has a session log, and
// this is the escalate of its target nearest its start, a tie to the earlier) and it started nearer
// than the first: a build whose brief was never taken up logged no escalate, and must not take the
// cycle of its retry. nil when no build is free.
func escalateCycle(builds []*Build, e event, own func(*Build) bool) *Build {
	var free []*Build
	for _, b := range Of(builds, e.target) {
		if _, has := b.At[escalateKind]; b.Fields[roleCol] == escalateKind && !has {
			free = append(free, b)
		}
	}
	if len(free) == 0 {
		return nil
	}
	pick := free[0]
	for _, b := range free[1:] {
		if own(b) && math.Abs(b.T-e.t) < math.Abs(pick.T-e.t) {
			pick = b
		}
	}
	return pick
}

// nearest is the index of the time in times nearest t, the first on a tie.
func nearest(t float64, times []float64) int {
	best := 0
	for i, x := range times {
		if math.Abs(t-x) < math.Abs(t-times[best]) {
			best = i
		}
	}
	return best
}

// lastStarted is the build of mine that started last at or before t, the later in agents.tsv order
// on a tie; nil for none.
func lastStarted(mine []*Build, t float64) *Build {
	var pick *Build
	for _, b := range mine {
		if b.T <= t && (pick == nil || b.T >= pick.T) {
			pick = b
		}
	}
	return pick
}

// answer is a dialog's answer: accepted or dismissed from ok (accepted) or ok (dismissed), else "".
func answer(outcome string) string {
	for _, a := range answers {
		if outcome == okDetail+a+")" {
			return a
		}
	}
	return ""
}

// pairStepUps pairs each step-up (swarm.sh step-up) with the build it replaced and the next. The
// step-ups of a target, in event order, take its builds in agents.tsv order: each the first pair from
// where the last one ended of a build on <from> and the next on <to>; of those, the pair whose next
// build started nearest the step-up (step-up logs it as that build starts), and on a tie (no session
// logs: each build starts at midnight on its day) the first. So order keeps two step-ups off one
// pair, and the start keeps a step-up off an older pair of builds that were attempts of their own.
// Builds of one day with no session logs cannot be told apart, so an older pair of that day may be
// taken. The replaced build gets a close, cause step-up:<trigger>, and the next is a rung.
func pairStepUps(builds []*Build, ups []stepUp) {
	after := map[string]int{} // per target: the index in Of its next step-up's search starts at
	for _, s := range ups {
		mine := Of(builds, s.target)
		pick := -1
		for i := after[s.target]; i < len(mine)-1; i++ {
			if mine[i].Fields[modelCol] != s.from || mine[i+1].Fields[modelCol] != s.to { // outcome-scan: ok agents.tsv's model column, not events.tsv's outcome
				continue
			}
			if pick < 0 || math.Abs(mine[i+1].T-s.t) < math.Abs(mine[pick+1].T-s.t) {
				pick = i
			}
		}
		if pick < 0 {
			continue
		}
		after[s.target] = pick + 1
		mine[pick].Steer[closeKind]++
		mine[pick].Cause = stepUpCause + s.trigger
		mine[pick+1].Rung = true
	}
}
