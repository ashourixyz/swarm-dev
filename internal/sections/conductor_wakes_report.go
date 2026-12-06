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

// replayFloors are the wake_action_floor values the section replays the window's wakes under.
var replayFloors = []int{10, 25, 50}

// mergeWaitColumn is outcomes' merge-wait phase, in minutes: from the review's hand-off to the merge,
// which holds any merge-queue time. No event marks an enqueue, so the queue alone is not measured.
const mergeWaitColumn = "merge_wait_min"

// secondsPerMinute converts the pace's seconds, and percent a share.
const (
	secondsPerMinute = 60.0
	percent          = 100
)

// conductorWakes is the conductor_wakes flow section: the conductors' wakes in the window (by the
// wake's own day, of sessions WakeSource.Wakes reaches), what each re-read and whether it acted, per reason and by session age; the repo's
// pace from events.tsv and outcomes' rows; and what Delay would have held at a few floors. With
// --epic it counts that epic's conductor alone and lists each wake. A window with no wake prints
// noWakes in place of the wake tables, then the pace.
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
	all := src.Wakes(arg["since"], arg["until"], "") // every conductor's, as the live floor counts them
	var wakes []Wake
	for _, w := range all {
		if agent == "" || w.Agent == agent {
			wakes = append(wakes, w)
		}
	}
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
	if len(wakes) > 0 {
		writeReplay(&b, wakes, Counts(all), pace.CIPace())
	}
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

// replayed is what one floor does to the window's wakes.
type replayed struct {
	held, merged int
	saved        float64            // the merged wakes' tokens read
	extra        map[string]float64 // each wake's added seconds to action, by index
}

// replay runs Delay over wakes as a conductor's watch would have, judging each reason on counts (every
// conductor's, as the live floor does, even when wakes are one epic's), spacing each
// wake from when the replay delivered its agent's last wake of the same reason: each held
// wake either folds into its agent's next wake, when that starts within the hold, which saves the
// re-read, or wakes when the hold ends. Only a watch wake ends a hold (the watch's next line), so a
// held wake folds into its agent's next watch wake within the hold, past any note or wait between;
// that wake delivers both at once, as the watch prints both lines, so it is neither held nor folded.
func replay(wakes []Wake, counts map[string]ReasonCount, floor int, pace float64) replayed {
	r := replayed{extra: map[string]float64{}}
	order := slices.Clone(wakes)
	sort.SliceStable(order, func(i, j int) bool { return order[i].At.Before(order[j].At) })
	delivered := map[int]bool{}
	last := map[string]time.Time{} // agent and reason -> when the replay delivered its last such wake
	for i, w := range order {
		key := w.Agent + " " + w.Reason
		if delivered[i] {
			last[key] = w.At
			continue
		}
		since := math.Inf(1)
		if at, ok := last[key]; ok {
			since = w.At.Sub(at).Seconds()
		}
		d := Delay(w.Reason, floor, counts, pace, since)
		if d <= 0 {
			last[key] = w.At
			continue
		}
		r.held++
		added := d
		for j := i + 1; j < len(order); j++ {
			gap := order[j].At.Sub(w.At).Seconds()
			if gap > d {
				break
			}
			if order[j].Agent == w.Agent && strings.HasPrefix(order[j].Reason, cmdWatch+":") {
				r.merged++
				r.saved += w.Tokens
				added = gap
				delivered[j] = true
				break
			}
		}
		r.extra[wakeKey(w)] = added
		last[key] = w.At.Add(time.Duration(added * float64(time.Second)))
	}
	return r
}

func wakeKey(w Wake) string { return w.Agent + " " + w.At.Format(time.RFC3339Nano) }

// worstChange is the largest rise, in seconds, of a reason's median event-to-action under r.
func worstChange(wakes []Wake, r replayed) float64 {
	worst := 0.0
	names, groups := byReason(wakes)
	for _, name := range names {
		before := toAction(groups[name])
		var after []float64
		for _, w := range groups[name] {
			if s, ok := w.ToAction(); ok {
				after = append(after, s+r.extra[wakeKey(w)])
			}
		}
		m0, ok := Rank(before, median)
		if !ok {
			continue
		}
		m1, _ := Rank(after, median)
		worst = math.Max(worst, m1-m0)
	}
	return worst
}

// writeReplay is the replay table over wakes, each floor judged on counts, every conductor's in the window.
func writeReplay(b *strings.Builder, wakes []Wake, counts map[string]ReasonCount, pace float64) {
	b.WriteString("\nreplay_floor\theld\tmerged\ttokens_saved\tworst_event_to_action_change_s\n")
	for _, floor := range replayFloors {
		r := replay(wakes, counts, floor, pace)
		fmt.Fprintf(b, "%d%%\t%d\t%d\t%.0f\t%.0f\n", floor, r.held, r.merged, r.saved, worstChange(wakes, r))
	}
}

func writeWakes(b *strings.Builder, wakes []Wake) {
	b.WriteString("\nwake\tat\treason\ttokens_read\tturn_seconds\tacted\theld_s\tevent_to_action_s\n")
	for _, w := range wakes {
		act := noSample
		if s, ok := w.ToAction(); ok {
			act = fmt.Sprintf("%.0f", s)
		}
		fmt.Fprintf(b, "%d\t%s\t%s\t%.0f\t%.0f\t%t\t%.0f\t%s\n", w.Ordinal, w.At.UTC().Format(time.RFC3339), w.Reason,
			w.Tokens, w.Seconds(), w.Acted, w.Held, act)
	}
}
