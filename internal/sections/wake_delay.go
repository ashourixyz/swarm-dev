package sections

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// delayable are the reasons Delay may hold: watch lines whose conductor rule asks for no action at
// once. Every other reason needs action and is never held: an opened PR, a queued head and a finished
// check, each of which the brief's review rule answers with a review agent at once (and watch prints
// a finished check alike for a red head and a green one), a red head's step-up, a conflict, an epic
// with no work left, an agent waiting on a dialog, every wait and wait-pr line (a builder's or review
// agent's end, a stall, an expired login, an API error, a held or escalated story), a note from the
// lead and any other prompt.
var delayable = map[string]bool{
	cmdWatch + ":no-checks":    true,
	cmdWatch + ":" + otherKind: true,
}

// NeedsAction reports whether a wake for reason is never held.
func NeedsAction(reason string) bool { return !delayable[reason] }

// MinWakeSample is how many wakes a reason needs in the window before Delay trusts its share.
const MinWakeSample = 10

// WakeWindowDays is the window _wake-delay counts wakes and pace over: the days up to today.
const WakeWindowDays = 7

// ReasonCount is how often one reason woke a conductor, and how often that wake acted.
type ReasonCount struct{ Wakes, Acted int }

// Counts is each reason's ReasonCount over wakes.
func Counts(wakes []Wake) map[string]ReasonCount {
	out := map[string]ReasonCount{}
	for _, w := range wakes {
		c := out[w.Reason]
		c.Wakes++
		if w.Acted {
			c.Acted++
		}
		out[w.Reason] = c
	}
	return out
}

// Delay is how many seconds a conductor's watch holds a line of reason before it wakes the
// conductor, given wake_action_floor (a percent; 0 is off), each reason's counts over the window, the
// repo's pace in seconds (the median CI time) and the seconds since this conductor last woke for the
// same reason (+Inf for never). It is 0, so the wake is as it was, unless the floor is on, the reason
// is delayable, it woke at least MinWakeSample times and acted in under floor percent of them, and the
// pace is known. Then it is what is left of the pace since that last wake, so such wakes come at most
// once a pace.
func Delay(reason string, floor int, counts map[string]ReasonCount, pace, sinceLast float64) float64 {
	c := counts[reason]
	if floor <= 0 || NeedsAction(reason) || pace <= 0 || c.Wakes < MinWakeSample || c.Acted*100 >= floor*c.Wakes {
		return 0
	}
	return math.Max(0, pace-sinceLast)
}

// SinceLast is the seconds from agent's last wake for reason, among wakes, to now; +Inf for none.
func SinceLast(wakes []Wake, agent, reason string, now time.Time) float64 {
	last := time.Time{}
	for _, w := range wakes {
		if w.Agent == agent && w.Reason == reason && w.At.After(last) {
			last = w.At
		}
	}
	if last.IsZero() {
		return math.Inf(1)
	}
	return now.Sub(last).Seconds()
}

// conductRole is a conductor's role in agents.tsv.
const conductRole = "conduct"

// agentsColumns is how many tab-separated columns an agents.tsv line has: day, role, name, kind,
// model, effort, session.
const agentsColumns = 7

// WakeSource is where wakes are read from: agents.tsv, events.tsv, Claude Code's projects folder and
// close's session copies.
type WakeSource struct {
	Store                             iface.Store
	Agents, Events, Projects, Archive string
}

// Wakes is every wake whose local day is from since to until (YYYY-MM-DD, inclusive) of the conductors
// agents.tsv lists with a day up to until, and only agent's when agent is not "", each with the seconds
// a wake-held event says its watch held it. A session's log last changed before since holds no wake in
// the window, so it is not read: a long-lived conductor (the backlog's) counts, and an old one costs a
// stat.
func (s WakeSource) Wakes(since, until, agent string) []Wake {
	logs := report.Logs{Store: s.Store}
	var wakes []Wake
	done := map[string]bool{}
	for _, f := range tsvLines(s.Store, s.Agents) {
		if len(f) != agentsColumns || f[1] != conductRole || f[0] > until || done[f[6]] {
			continue
		}
		if agent != "" && f[2] != agent {
			continue
		}
		done[f[6]] = true
		path := logs.SessionLog(s.Projects, f[6], s.Archive)
		if path == "" {
			continue
		}
		if info, err := s.Store.Stat(path); err == nil && report.LocalDay(info.ModTime()).Format(time.DateOnly) < since {
			continue
		}
		for _, w := range ParseWakes(f[2], logs.LogLines(path)) {
			if d := report.LocalDay(w.At).Format(time.DateOnly); d >= since && d <= until {
				wakes = append(wakes, w)
			}
		}
	}
	addHeld(wakes, s.EventRows(since, until))
	return wakes
}

// heldEvent is the event a conductor's watch logs when it held a line: target the conductor, with
// seconds= in its tail.
const heldEvent = "wake-held"

// heldMatch is how soon after its wake-held line a wake must start to be the one the line held: the
// watch prints its line right after the event, and the task's end wakes the session at once.
const heldMatch = 2 * time.Minute

// addHeld sets each wake's Held from the first wake-held line for its agent and reason it starts within
// heldMatch of, each line counted once. A wake whose reason is another's, such as a conflict that ended
// a hold, waited for none of it.
func addHeld(wakes []Wake, rows [][]string) {
	type held struct {
		at            time.Time
		agent, reason string
		secs          float64
	}
	var holds []held // the wake-held lines, read once
	for _, r := range rows {
		at, ok := eventTime(r)
		if !ok || r[1] != heldEvent {
			continue
		}
		f := eventsoutcome.Fields(r)
		if secs, err := strconv.ParseFloat(f["seconds"], 64); err == nil {
			holds = append(holds, held{at, r[2], f["reason"], secs})
		}
	}
	used := map[int]bool{}
	for i := range wakes {
		for j, h := range holds {
			if used[j] || h.agent != wakes[i].Agent || h.reason != wakes[i].Reason ||
				wakes[i].At.Before(h.at) || wakes[i].At.Sub(h.at) > heldMatch {
				continue
			}
			wakes[i].Held, used[j] = h.secs, true
			break
		}
	}
}

// eventsColumns is how many columns an events.tsv line has at least: time, command, target, pane and
// outcome.
const eventsColumns = 5

// EventRows is events.tsv's lines whose local day is from since to until.
func (s WakeSource) EventRows(since, until string) [][]string {
	var rows [][]string
	for _, f := range tsvLines(s.Store, s.Events) {
		at, ok := eventTime(f)
		if !ok {
			continue
		}
		if d := report.LocalDay(at).Format(time.DateOnly); d >= since && d <= until {
			rows = append(rows, f)
		}
	}
	return rows
}

// eventTime is an events.tsv line's time, and false for a line too short or with a time that is no
// UTC instant.
func eventTime(f []string) (time.Time, bool) {
	if len(f) < eventsColumns {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339, f[0])
	return at, err == nil
}

// tsvLines is path's lines split on tabs; none for a file that cannot be read.
func tsvLines(store iface.Store, path string) [][]string {
	data, err := store.ReadFile(path)
	if err != nil {
		return nil
	}
	var out [][]string
	for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if l != "" {
			out = append(out, strings.Split(l, "\t"))
		}
	}
	return out
}

// Pace is the repo's own pace, from events.tsv: each sample in seconds.
type Pace struct {
	CI     []float64 // per PR: its first pr-opened line to the slug's next first-green line
	Review []float64 // per review round: its start to the slug's next tell:findings or review-finished
	Opened int       // PRs opened: pr-opened lines, each url= once
	Days   int       // the local days with any line
}

// roundStart is whether an events.tsv line starts a review round, as flow's review_loops reads one: an
// ok review-agent line, or a review-agent:next line, a round in the same session.
func roundStart(r []string) bool {
	o := eventsoutcome.Outcome(r)
	return r[1] == "review-agent" && o == "ok" || r[1] == "review-agent:next" && strings.HasPrefix(o, "ok")
}

// roundEnd is whether an events.tsv line ends a review round: findings sent back, or the review handed on.
func roundEnd(r []string) bool {
	return r[1] == "tell:findings" && eventsoutcome.Outcome(r) == "ok" || r[1] == "review-finished"
}

// PaceOf reads the pace from events.tsv's rows.
func PaceOf(rows [][]string) Pace {
	var p Pace
	opened, urls, roundFrom, days := map[string]time.Time{}, map[string]bool{}, map[string]time.Time{}, map[string]bool{}
	for _, r := range rows {
		at, _ := eventTime(r)
		days[report.LocalDay(at).Format(time.DateOnly)] = true
		slug := r[2]
		switch {
		case r[1] == "pr-opened":
			url := eventsoutcome.Fields(r)["url"]
			if url != "" && urls[url] { // two watches can report one PR opened
				continue
			}
			urls[url] = true
			p.Opened++
			opened[slug] = at
		case r[1] == "first-green":
			if from, ok := opened[slug]; ok {
				p.CI = append(p.CI, at.Sub(from).Seconds())
				delete(opened, slug)
			}
		case roundStart(r):
			roundFrom[slug] = at
		case roundEnd(r):
			if from, ok := roundFrom[slug]; ok {
				p.Review = append(p.Review, at.Sub(from).Seconds())
				delete(roundFrom, slug)
			}
		}
	}
	p.Days = len(days)
	return p
}

// Rank is the p-th quantile of xs by nearest rank (p from 0 to 1), and false for no xs.
func Rank(xs []float64, p float64) (float64, bool) {
	if len(xs) == 0 {
		return 0, false
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	i := int(math.Ceil(p*float64(len(s)))) - 1
	return s[max(i, 0)], true
}

// median and p90 are the quantiles the section prints.
const (
	median = 0.5
	p90    = 0.9
)

// CIPace is the median CI seconds Delay spaces to, 0 when none is known.
func (p Pace) CIPace() float64 {
	v, _ := Rank(p.CI, median)
	return v
}
