package sections

import (
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// conductorWakesName is the flow section's name, and its marker bin/sections/flow/conductor_wakes.
const conductorWakesName = "conductor_wakes"

func init() {
	Register(FlowRunner, conductorWakesName, Section{Run: conductorWakes})
}

// noWakes stands for the wake tables when the window has no wake to count.
const noWakes = "no conductor wakes: no conduct session in agents.tsv has a readable log with a wake in the window"

// noSample is what a cell says when the window has no sample for it; the section's last line says so.
const noSample = "-"

// ageBuckets are the session ages, by wake ordinal, the section groups tokens per wake by: each its
// first ordinal.
var ageBuckets = []int{1, 11, 51, 201}

// mergeWaitColumn is outcomes' merge-wait phase, in minutes: from the review's hand-off to the merge,
// which holds any merge-queue time. No event marks an enqueue, so the queue alone is not measured.
const mergeWaitColumn = "merge_wait_min"

// secondsPerMinute converts the pace's seconds, and percent a share.
const (
	secondsPerMinute = 60.0
	percent          = 100
)

// conductorWakes is the conductor_wakes flow section: the conductors' wakes in the window (by the
// wake's own day, of sessions WakeSource.Wakes reaches), what each re-read and whether it acted, per
// reason and by session age; and the repo's pace from events.tsv and outcomes' rows. With --epic it
// counts that epic's conductor alone and lists each wake. A window with no wake prints noWakes in
// place of the wake tables, then the pace. It only reads: it writes no file and calls no gh.
func conductorWakes(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, conductorWakesName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	src := WakeSource{Store: in.Store, Agents: arg["agents"], Events: arg["events"], Projects: arg["projects"], Archive: arg["archive"]}
	agent := ""
	if arg["epic"] != "" {
		agent = report.AgentName("conduct-" + arg["epic"])
	}
	wakes := src.Wakes(arg["since"], arg["until"], agent)
	pace := PaceOf(src.EventRows(arg["since"], arg["until"]))
	var b strings.Builder
	if len(wakes) == 0 {
		b.WriteString(noWakes + "\n")
	} else {
		writeTotals(&b, wakes)
		writeReasons(&b, wakes)
		writeAges(&b, wakes)
	}
	writePace(&b, pace, mergeWaits(f.Rows, arg["since"], arg["until"]))
	if agent != "" && len(wakes) > 0 {
		writeWakes(&b, wakes)
	}
	b.WriteString("\n" + noSample + " is no sample in the window, not zero.\n")
	if _, err := io.WriteString(in.Stdout, b.String()); err != nil {
		return 1
	}
	return 0
}

// quantiles is xs' median and p90 as cells, noSample for none.
func quantiles(xs []float64, scale float64, format string) (string, string) {
	m, ok := Rank(xs, median)
	if !ok {
		return noSample, noSample
	}
	p, _ := Rank(xs, p90)
	return fmt.Sprintf(format, m/scale), fmt.Sprintf(format, p/scale)
}

// share is n of all as a whole percent, noSample for none.
func share(n, all int) string {
	if all == 0 {
		return noSample
	}
	return strconv.Itoa(int(math.Round(float64(n)*percent/float64(all)))) + "%"
}

func tokens(ws []Wake) []float64 {
	var xs []float64
	for _, w := range ws {
		xs = append(xs, w.Tokens)
	}
	return xs
}

func toAction(ws []Wake) []float64 {
	var xs []float64
	for _, w := range ws {
		if s, ok := w.ToAction(); ok {
			xs = append(xs, s)
		}
	}
	return xs
}

func acted(ws []Wake) int {
	n := 0
	for _, w := range ws {
		if w.Acted {
			n++
		}
	}
	return n
}

func writeTotals(b *strings.Builder, wakes []Wake) {
	agents, secs := map[string]bool{}, []float64{}
	for _, w := range wakes {
		agents[w.Agent] = true
		secs = append(secs, w.Seconds())
	}
	tm, tp := quantiles(tokens(wakes), 1, "%.0f")
	sm, _ := quantiles(secs, 1, "%.0f")
	b.WriteString("conductors\twakes\tacted\tno_action_share\ttokens_read_median\ttokens_read_p90\tturn_seconds_median\n")
	fmt.Fprintf(b, "%d\t%d\t%d\t%s\t%s\t%s\t%s\n", len(agents), len(wakes), acted(wakes),
		share(len(wakes)-acted(wakes), len(wakes)), tm, tp, sm)
}

// byReason is wakes grouped by reason, most wakes first, then by name.
func byReason(wakes []Wake) ([]string, map[string][]Wake) {
	groups := map[string][]Wake{}
	for _, w := range wakes {
		groups[w.Reason] = append(groups[w.Reason], w)
	}
	names := slices.Collect(maps.Keys(groups))
	sort.Slice(names, func(i, j int) bool {
		if len(groups[names[i]]) != len(groups[names[j]]) {
			return len(groups[names[i]]) > len(groups[names[j]])
		}
		return names[i] < names[j]
	})
	return names, groups
}

func writeReasons(b *strings.Builder, wakes []Wake) {
	b.WriteString("\nreason\twakes\tacted\tno_action_share\ttokens_read_median\tevent_to_action_median_s\tevent_to_action_p90_s\n")
	names, groups := byReason(wakes)
	for _, r := range names {
		ws := groups[r]
		tm, _ := quantiles(tokens(ws), 1, "%.0f")
		am, ap := quantiles(toAction(ws), 1, "%.0f")
		fmt.Fprintf(b, "%s\t%d\t%d\t%s\t%s\t%s\t%s\n", r, len(ws), acted(ws), share(len(ws)-acted(ws), len(ws)), tm, am, ap)
	}
}

// writeAges is tokens read per wake by the wake's place in its session, to show whether re-reads grow
// with session age.
func writeAges(b *strings.Builder, wakes []Wake) {
	b.WriteString("\nsession_age\twakes\ttokens_read_median\n")
	for i, lo := range ageBuckets {
		label := strconv.Itoa(lo) + "+"
		if i+1 < len(ageBuckets) {
			label = fmt.Sprintf("%d-%d", lo, ageBuckets[i+1]-1)
		}
		var ws []Wake
		for _, w := range wakes {
			if w.Ordinal >= lo && (i+1 == len(ageBuckets) || w.Ordinal < ageBuckets[i+1]) {
				ws = append(ws, w)
			}
		}
		tm, _ := quantiles(tokens(ws), 1, "%.0f")
		fmt.Fprintf(b, "%s\t%d\t%s\n", label, len(ws), tm)
	}
}

// mergeWaits is outcomes' merge_wait_min, in seconds, once per PR, over the rows dated in the window
// that have it.
func mergeWaits(rows [][]Field, since, until string) []float64 {
	var xs []float64
	seen := map[string]bool{}
	for _, r := range rows {
		col := map[string]string{}
		for _, c := range r {
			col[c.Key] = c.Value
		}
		m, err := strconv.ParseFloat(col[mergeWaitColumn], 64)
		if err != nil || col["pr"] == "" || seen[col["pr"]] || col["date"] < since || col["date"] > until {
			continue
		}
		seen[col["pr"]] = true
		xs = append(xs, m*secondsPerMinute)
	}
	return xs
}

func writePace(b *strings.Builder, p Pace, merges []float64) {
	b.WriteString("\npace\tsamples\tmedian\tp90\n")
	for _, row := range []struct {
		name string
		xs   []float64
	}{{"ci_min", p.CI}, {"review_round_min", p.Review}, {"merge_wait_min", merges}} {
		m, q := quantiles(row.xs, secondsPerMinute, "%.1f")
		fmt.Fprintf(b, "%s\t%d\t%s\t%s\n", row.name, len(row.xs), m, q)
	}
	rate := noSample
	if p.Days > 0 {
		rate = fmt.Sprintf("%.1f", float64(p.Opened)/float64(p.Days))
	}
	fmt.Fprintf(b, "prs_opened_per_day\t%d\t%s\t%s\n", p.Opened, rate, noSample)
}

func writeWakes(b *strings.Builder, wakes []Wake) {
	b.WriteString("\nwake\tat\treason\ttokens_read\tturn_seconds\tacted\tevent_to_action_s\n")
	for _, w := range wakes {
		act := noSample
		if s, ok := w.ToAction(); ok {
			act = fmt.Sprintf("%.0f", s)
		}
		fmt.Fprintf(b, "%d\t%s\t%s\t%.0f\t%.0f\t%t\t%s\n", w.Ordinal, w.At.UTC().Format(time.RFC3339), w.Reason,
			w.Tokens, w.Seconds(), w.Acted, act)
	}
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
// a wake-held event says its watch held it (addHeld). A session's log last changed before since holds no wake in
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

// findingsTrigger starts the trigger of a step-up that findings set off (findings-<n>).
const findingsTrigger = "findings"

// stepUpPartway is in the outcome of a tell whose step-up failed after it closed the builder.
const stepUpPartway = "step-up failed partway"

// roundEnd is whether an events.tsv line ends a review round, as flow's review_loops reads one: findings
// sent back (an ok tell:findings, or a step-up the findings set off, which delivers them to the next
// model, even one that failed partway), the review's end (review-finished), or the PR handed on or
// merged (an ok review or merge).
func roundEnd(r []string) bool {
	o := eventsoutcome.Outcome(r)
	trigger, _, _, stepped := report.StepUp(o)
	switch r[1] {
	case "tell:findings":
		return o == "ok" || strings.Contains(o, stepUpPartway)
	case "escalate":
		return stepped && strings.HasPrefix(trigger, findingsTrigger)
	case "review", "merge":
		return strings.HasPrefix(o, "ok")
	}
	return r[1] == "review-finished"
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
