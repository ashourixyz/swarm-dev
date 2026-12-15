package sections

import (
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/mergeins"
	"github.com/redscaresu/swarm-dev/internal/outcomesjoin"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/reviewwait"
)

// flowReviewWaitName is the review_wait section's name: its marker is bin/sections/flow/review_wait.
const flowReviewWaitName = "review_wait"

func init() {
	Register(FlowRunner, flowReviewWaitName, Section{Run: flowReviewWait})
}

// The section's columns past epic, prs and review_wait_min: the four parts, each a cause
// internal/reviewwait gives, then the named remainders.
const (
	flowReviewWaitStacked  = string(reviewwait.Stacked)
	flowReviewWaitMerges   = string(reviewwait.Merges)
	flowReviewWaitStopped  = string(reviewwait.Stopped)
	flowReviewWaitRounds   = string(reviewwait.Rounds)
	flowReviewWaitQuiet    = string(reviewwait.Quiet)
	flowReviewWaitNotLog   = "not_logged"       // a PR whose stops were not logged: its quiet minutes
	flowReviewWaitUnread   = "merge_ins_unread" // a PR whose merge-ins gh could not give: what merges might hold
	flowReviewWaitOther    = "other"            // minutes no cause covers, such as the wait for a first round
	flowReviewWaitHeadings = "epic\tprs\treview_wait_min"
)

// flowReviewWaitParts are the parts in the order their columns print, which also breaks a tie for
// the largest part: the first listed wins.
var flowReviewWaitParts = []string{flowReviewWaitStacked, flowReviewWaitMerges, flowReviewWaitStopped, flowReviewWaitRounds}

// flowReviewWaitRests are the named remainders in the order their columns print.
var flowReviewWaitRests = []string{flowReviewWaitQuiet, flowReviewWaitNotLog, flowReviewWaitUnread, flowReviewWaitOther}

// What a cell with no minutes says, and the words of the last line.
const (
	flowReviewWaitNoneLogged  = "none logged"  // a part no line of the row's PRs gave a minute
	flowReviewWaitNotMeasured = "not measured" // stopped, when no PR of the row is from v0.30.1 on
	flowReviewWaitNone        = "none"         // a remainder with no minutes
	flowReviewWaitLargest     = "largest part: "
	flowReviewWaitNoPart      = "largest part: none, as no part has a minute of review wait"
	flowReviewWaitUnderOne    = "<1" // a share of some minutes that rounds to 0%
)

// outcomes' columns the section reads beyond time_in_state's, and the separators of review_wait_spans.
const (
	flowReviewWaitSpans    = "review_wait_spans"
	flowReviewWaitMerged   = "merged_at"
	flowReviewWaitMainMrg  = "main_merges"
	flowReviewWaitSpanSep  = ";"
	flowReviewWaitSpanEnds = "-"
	flowReviewWaitSecs     = 60 // seconds in a minute, as review_wait_spans counts them
	flowReviewWaitPercent  = 100
	flowReviewWaitBaseRef  = "ref"
	flowReviewWaitBase     = "base"
	flowReviewWaitCommit   = "commit"
	flowReviewWaitMessage  = "message"
	flowReviewWaitCommiter = "committer"
	flowReviewWaitDate     = "date"
)

// flowReviewWait is flow's review_wait section: where each PR's review wait went. Over the PRs
// time_in_state counts (each PR once, by its build that started first, dated in the window), it cuts
// each PR's review_wait_spans by the stretches internal/reviewwait reads from events.tsv, with
// outcomesjoin.Pieces in reviewwait.Order, so a minute two causes cover goes to the cause the order
// puts first. It prints one TSV row per epic with PRs, then all (with --epic, that epic's row alone):
// the PRs, their review wait minutes, then each part (stacked, merges, stopped, rounds) and each
// remainder (quiet, not_logged, merge_ins_unread, other) as <minutes>/<share of review wait>%. The
// parts and remainders of a row sum to its review_wait_min. A cell with no minutes says what that
// means: a part none logged, stopped not measured when no PR of the row is from v0.30.1 on, and a
// remainder none. The last line names the part with the most minutes of the last row printed.
//
// It reads events.tsv through the Store and the merges of main into a PR's branch only through
// ghcache's Pull and Commits, and only for a PR whose main_merges is above 0, so with the cache warm
// it makes no gh call. A PR whose merge-ins cannot be read (gh fails, or a cached record from before
// the commit date was kept) puts the minutes merges might hold in merge_ins_unread. Where
// time_in_state's read fails (a column outcomes lacks, a number int() refuses), it fails the same way.
func flowReviewWait(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = io.WriteString(in.Stderr, flowReviewWaitName+": "+err.Error()+"\n")
		return 2
	}
	pop := flowTimeInStateReport{since: flowLeadQueueArg(f, "since"), until: flowLeadQueueArg(f, "until")}
	if err := pop.read(f.Rows); err != nil {
		return in.Fail(err.Error())
	}
	var events []byte
	if path := flowLeadQueueArg(f, "events"); in.Store.IsFile(path) {
		data, err := in.Store.ReadFile(path)
		if err != nil {
			return in.Fail(err.Error())
		}
		events = []byte(pytext.Text(data, pytext.DecodeIgnore))
	}
	r := flowReviewWaitRun{
		log: flowReviewWaitIndex(events), rows: f.Rows,
		gh:    &report.GH{Host: in.Host, Store: in.Store, State: in.Getenv(envGHState)},
		cache: ghcache.Cache{Store: in.Store},
	}
	for _, s := range f.Stories {
		r.log.stories = append(r.log.stories, s.Slug)
	}
	lines, err := r.lines(pop, flowLeadQueueArg(f, "epic"))
	if err != nil {
		return in.Fail(err.Error())
	}
	if err := flowLeadQueueWrite(in.Stdout, lines); err != nil {
		return 1
	}
	return 0
}

// flowReviewWaitRun is one run of the section: events.tsv read once, every outcomes row, and the gh
// and cache it reads merge-ins through.
type flowReviewWaitRun struct {
	log   flowReviewWaitLog
	rows  [][]Field
	gh    *report.GH
	cache ghcache.Cache
}

// flowReviewWaitTally is one row's sums: its PRs, review wait minutes, each column's minutes, and
// whether any of its PRs logged its stops.
type flowReviewWaitTally struct {
	prs, total int
	mins       map[string]int
	logged     bool
}

// lines is the section's output over pop's PRs: the header, a row per epic with PRs then all (or
// epic's row alone), and the largest part of the last row.
func (r flowReviewWaitRun) lines(pop flowTimeInStateReport, epic string) ([]string, error) {
	type group struct {
		name string
		rows []flowTimeInStateRow
	}
	var gs []group
	if epic != "" {
		gs = []group{{epic, pop.groups[epic]}}
	} else {
		for _, name := range slices.Sorted(maps.Keys(pop.groups)) {
			if len(pop.groups[name]) > 0 { // an epic with ready waits alone has no review wait
				gs = append(gs, group{name, pop.groups[name]})
			}
		}
		gs = append(gs, group{flowTimeInStateAll, pop.window})
	}
	byPR := map[string]flowReviewWaitTally{}
	out := []string{flowReviewWaitHeadings + "\t" + strings.Join(flowReviewWaitParts, "\t") + "\t" +
		strings.Join(flowReviewWaitRests, "\t")}
	var last flowReviewWaitTally
	for _, g := range gs {
		row := flowReviewWaitTally{mins: map[string]int{}}
		for _, pr := range g.rows {
			key := report.PRKey(pr.opt(flowTimeInStatePR))
			one, ok := byPR[key]
			if !ok {
				var err error
				if one, err = r.one(pr); err != nil {
					return nil, err
				}
				byPR[key] = one
			}
			row.add(one)
		}
		out = append(out, row.line(g.name))
		last = row
	}
	return append(out, last.largest()), nil
}

// add sums one PR's tally into the row's.
func (t *flowReviewWaitTally) add(one flowReviewWaitTally) {
	t.prs += one.prs
	t.total += one.total
	t.logged = t.logged || one.logged
	for k, v := range one.mins {
		t.mins[k] += v
	}
}

// line is the row's TSV line under name.
func (t flowReviewWaitTally) line(name string) string {
	cells := []string{name, strconv.Itoa(t.prs), strconv.Itoa(t.total)}
	for _, p := range flowReviewWaitParts {
		zero := flowReviewWaitNoneLogged
		if p == flowReviewWaitStopped && !t.logged {
			zero = flowReviewWaitNotMeasured
		}
		cells = append(cells, t.cell(p, zero))
	}
	for _, p := range flowReviewWaitRests {
		cells = append(cells, t.cell(p, flowReviewWaitNone))
	}
	return strings.Join(cells, "\t")
}

// cell is column col's minutes and share of the row's review wait, or zero when it has none.
func (t flowReviewWaitTally) cell(col, zero string) string {
	n := t.mins[col]
	if n == 0 {
		return zero
	}
	return strconv.Itoa(n) + "/" + t.share(n) + "%"
}

// share is n's share of the row's review wait, in whole percent; "<1" for minutes that round to 0%,
// so a share with minutes never reads as none.
func (t flowReviewWaitTally) share(n int) string {
	s := pyfmt.Fixed(float64(flowReviewWaitPercent*n)/float64(t.total), 0)
	if s == "0" && n > 0 {
		return flowReviewWaitUnderOne
	}
	return s
}

// largest is the last line: the part with the most minutes, the first in flowReviewWaitParts on a
// tie, with its minutes and share; or that no part has a minute.
func (t flowReviewWaitTally) largest() string {
	best := ""
	for _, p := range flowReviewWaitParts {
		if t.mins[p] > 0 && (best == "" || t.mins[p] > t.mins[best]) {
			best = p
		}
	}
	if best == "" {
		return flowReviewWaitNoPart
	}
	return flowReviewWaitLargest + best + ", " + strconv.Itoa(t.mins[best]) + " of " + strconv.Itoa(t.total) +
		" minutes of review wait (" + t.share(t.mins[best]) + "%)"
}

// one is one PR's tally, from its first build's row: its review wait cut by reviewwait's stretches.
// A row whose review_wait_spans do not parse, or do not sum to its review_wait_min, or whose start
// does not parse, puts all its minutes in other, so the row still sums.
func (r flowReviewWaitRun) one(pr flowTimeInStateRow) (flowReviewWaitTally, error) {
	total, err := pr.num(flowTimeInStateReview)
	if err != nil {
		return flowReviewWaitTally{}, err
	}
	t := flowReviewWaitTally{prs: 1, total: total, mins: map[string]int{}}
	spans, ok := flowReviewWaitParse(pr.opt(flowReviewWaitSpans))
	start, okStart := outcomesjoin.Secs(pr.opt(flowTimeInStateStarted))
	if !ok || !okStart || flowReviewWaitSum(spans) != total {
		t.mins[flowReviewWaitOther] += total
		return t, nil
	}
	url, slug := pr.opt(flowTimeInStatePR), pr.opt(flowTimeInStateSlug)
	in := reviewwait.Input{Events: r.log.of(slug, url), Slug: slug, PR: url, Stories: r.log.stories, Since: r.since(pr)}
	unread := false
	if want, _ := pyfmt.Int(pr.opt(flowReviewWaitMainMrg)); want > 0 {
		var read bool
		in.MergeIns, read = r.mergeIns(url, want)
		unread = !read
	}
	ev := reviewwait.Evidence(in)
	t.logged = ev.StopsLogged
	stretches := map[string][]outcomesjoin.Span{}
	for _, s := range ev.Stretches {
		b := math.Inf(1)
		if !s.Open {
			b = flowReviewWaitEpoch(s.To)
		}
		stretches[string(s.Cause)] = append(stretches[string(s.Cause)], outcomesjoin.Span{A: flowReviewWaitEpoch(s.From), B: b})
	}
	var order []string
	for _, c := range reviewwait.Order() {
		order = append(order, string(c))
	}
	for _, sp := range spans {
		a, b := start+float64(sp[0]*flowReviewWaitSecs), start+float64(sp[1]*flowReviewWaitSecs)
		for _, p := range outcomesjoin.Pieces(a, b, stretches, order) {
			t.mins[flowReviewWaitColumn(p.Phase, ev.StopsLogged, unread)] += int(p.To - p.From)
		}
	}
	return t, nil
}

// flowReviewWaitColumn is the column a piece of cause goes to. A PR whose merge-ins were not read
// shows as merge_ins_unread the minutes a merge-in could have taken: its quiet ones and those no cause
// covers, whether or not its stops were logged, so a read that failed is never hidden. Otherwise a PR
// whose stops were not logged shows its quiet minutes as not_logged, since a stopped agent then looks
// quiet.
func flowReviewWaitColumn(cause string, logged, unread bool) string {
	switch {
	case (cause == flowReviewWaitQuiet || cause == "") && unread:
		return flowReviewWaitUnread
	case cause == flowReviewWaitQuiet && !logged:
		return flowReviewWaitNotLog
	case cause == "":
		return flowReviewWaitOther
	}
	return cause
}

// flowReviewWaitEpoch is t in epoch seconds, as outcomesjoin.Secs gives a time.
func flowReviewWaitEpoch(t time.Time) float64 {
	return float64(t.UnixNano()) / float64(time.Second)
}

// flowReviewWaitParse is review_wait_spans' pieces as [from, to] minutes, or false when one does not
// read as two whole numbers with to past from. An empty column is no pieces.
func flowReviewWaitParse(col string) ([][2]int, bool) {
	var out [][2]int
	if col == "" {
		return nil, true
	}
	for _, piece := range strings.Split(col, flowReviewWaitSpanSep) {
		a, b, ok := strings.Cut(piece, flowReviewWaitSpanEnds)
		from, errA := strconv.Atoi(a)
		to, errB := strconv.Atoi(b)
		if !ok || errA != nil || errB != nil || to <= from {
			return nil, false
		}
		out = append(out, [2]int{from, to})
	}
	return out, true
}

// flowReviewWaitSum is the minutes the pieces hold.
func flowReviewWaitSum(spans [][2]int) int {
	n := 0
	for _, s := range spans {
		n += s[1] - s[0]
	}
	return n
}

// since is the end of the slug's build before pr's, which reviewwait.Input's Since takes: the later
// of the latest merged_at of the slug's rows on another PR that merged before pr's build started, and
// the second before the build's own first line (flowReviewWaitLog.buildStart). So an earlier build's
// lines, of a PR merged or closed unmerged, never reach this PR's stretches: an open stop of that
// build's review would otherwise run on into this PR's wait. The zero time, for a slug's first build
// whose start the log does not show, reads every line.
func (r flowReviewWaitRun) since(pr flowTimeInStateRow) time.Time {
	slug, key := pr.opt(flowTimeInStateSlug), report.PRKey(pr.opt(flowTimeInStatePR))
	start, ok := report.MergeTime(pr.opt(flowTimeInStateStarted))
	var since time.Time
	if !ok {
		return since
	}
	for _, row := range r.rows {
		o := flowTimeInStateRow(row)
		if o.opt(flowTimeInStateSlug) != slug || report.PRKey(o.opt(flowTimeInStatePR)) == key {
			continue
		}
		at, ok := report.MergeTime(o.opt(flowReviewWaitMerged))
		if ok && at.Before(start) && at.After(since) {
			since = at
		}
	}
	if first := r.log.buildStart(slug, start); !first.IsZero() && first.Add(-time.Second).After(since) {
		since = first.Add(-time.Second)
	}
	return since
}

// flowReviewWaitGrace is how far past a build's start its story line may be logged and still be its
// own: the line is logged as the builder is launched, before its session starts, so this only covers
// clocks that disagree by a little.
const flowReviewWaitGrace = time.Minute

// buildStart is the time of the build's first line in the log: its story line, the slug's last ok one
// at or before start (plus flowReviewWaitGrace), or the stacked line stack_start logs just before it,
// when one comes between that story line and the slug's story line before it. The zero time when the
// log has no such story line.
func (l flowReviewWaitLog) buildStart(slug string, start time.Time) time.Time {
	var first, stack time.Time
	for _, i := range l.byTarget[slug] {
		row := l.rows[i]
		if !flowReviewWaitDated(row) {
			continue
		}
		t, _ := time.Parse(time.RFC3339, row[flowReviewWaitColTime])
		if t.After(start.Add(flowReviewWaitGrace)) {
			continue // a later build's, or this one's own lines
		}
		out := eventsoutcome.Outcome(row)
		switch {
		case row[flowReviewWaitColCmd] == flowReviewWaitCmdStack && strings.HasPrefix(out, flowReviewWaitStackOK):
			stack = t
		case row[flowReviewWaitColCmd] == flowReviewWaitCmdStory && strings.HasPrefix(out, flowReviewWaitOK):
			first = t
			if !stack.IsZero() {
				first = stack
			}
			stack = time.Time{}
		}
	}
	return first
}

// mergeIns is the commit times of the PR's merges of its base into its branch, read through
// ghcache's Pull and Commits, as merge_ins reads them; false when they cannot be read: the URL names
// no github.com PR, gh cannot give the PR or its commits, a base merge has no committer date (a
// record cached before the date was kept), or gh lists fewer than want.
func (r flowReviewWaitRun) mergeIns(url string, want int) ([]time.Time, bool) {
	m := report.Github.FindStringSubmatch(url)
	if m == nil {
		return nil, false
	}
	key := report.PRKey(url)
	n := key[strings.LastIndex(key, "#")+1:]
	call := func(args ...string) any { return r.gh.Call(report.GHSeconds, report.JSON, args...) }
	pr, err := r.cache.Pull(m[1], n, call)
	if err != nil || pr == nil {
		return nil, false
	}
	o, _ := pr.(pyjson.Object)
	base, _ := flowMergeInsGet(o, flowReviewWaitBase).(pyjson.Object)
	ref, ok := flowMergeInsGet(base, flowReviewWaitBaseRef).(string)
	if !ok {
		return nil, false
	}
	pages, err := r.cache.Commits(m[1], n, pr, call)
	if err != nil {
		return nil, false
	}
	times, ok := flowReviewWaitTimes(pages, ref)
	return times, ok && len(times) >= want
}

// flowReviewWaitTimes is the committer dates of pages' merges of base, or false when pages are not
// pages of commit objects or a base merge has no date that parses.
func flowReviewWaitTimes(pages any, base string) ([]time.Time, bool) {
	list, ok := pages.([]any)
	if !ok {
		return nil, false
	}
	var out []time.Time
	for _, page := range list {
		commits, ok := page.([]any)
		if !ok {
			return nil, false
		}
		for _, c := range commits {
			commit, _ := c.(pyjson.Object)
			inner, _ := flowMergeInsGet(commit, flowReviewWaitCommit).(pyjson.Object)
			msg, ok := flowMergeInsGet(inner, flowReviewWaitMessage).(string)
			if !ok {
				return nil, false
			}
			headline, _, _ := strings.Cut(msg, "\n")
			if !mergeins.BaseMerge(headline, base) {
				continue
			}
			who, _ := flowMergeInsGet(inner, flowReviewWaitCommiter).(pyjson.Object)
			date, _ := flowMergeInsGet(who, flowReviewWaitDate).(string)
			at, ok := report.MergeTime(date)
			if !ok {
				return nil, false
			}
			out = append(out, at)
		}
	}
	return out, true
}

// The events.tsv columns and commands the log's index reads.
const (
	flowReviewWaitColTime   = 0
	flowReviewWaitColCmd    = 1
	flowReviewWaitColTarget = 2
	flowReviewWaitWidth     = 5
	flowReviewWaitAgent     = "review-" // a review agent's name, before its slug
	flowReviewWaitCmdPane   = "pane-closed"
	flowReviewWaitCmdMerge  = "merge"
	flowReviewWaitCmdStory  = "story"
	flowReviewWaitCmdStack  = "stacked"
	flowReviewWaitFieldSlug = "slug"
	flowReviewWaitOK        = "ok"
	flowReviewWaitStackOK   = "ok (on " // a stacked line whose start went through
)

// flowReviewWaitLog is events.tsv's rows, read once, with an index of the rows reviewwait.Evidence
// can read for one PR, so each PR's read parses its own rows and not the whole log: a real log holds
// tens of thousands of lines, and each parse of it takes tens of milliseconds. stories is the board's
// slugs and every slug with an ok story line, the set Evidence builds from the whole log.
type flowReviewWaitLog struct {
	rows     [][]string
	byTarget map[string][]int // each target's rows
	panes    map[string][]int // each pane-closed row, by its slug= field
	merges   map[string][]int // each merge row, by report.PRKey of its target
	others   []int            // every merge and story row, which a stacked PR's parents need
	stories  []string
}

// flowReviewWaitIndex reads events.tsv's text into its rows and index.
func flowReviewWaitIndex(events []byte) flowReviewWaitLog {
	l := flowReviewWaitLog{rows: outcomesjoin.EventRows(events), byTarget: map[string][]int{},
		panes: map[string][]int{}, merges: map[string][]int{}}
	for i, row := range l.rows {
		if len(row) <= flowReviewWaitColTarget {
			continue
		}
		cmd, target := row[flowReviewWaitColCmd], row[flowReviewWaitColTarget]
		l.byTarget[target] = append(l.byTarget[target], i)
		switch cmd {
		case flowReviewWaitCmdPane:
			slug := eventsoutcome.Fields(row)[flowReviewWaitFieldSlug]
			l.panes[slug] = append(l.panes[slug], i)
		case flowReviewWaitCmdMerge:
			l.merges[report.PRKey(target)] = append(l.merges[report.PRKey(target)], i)
			l.others = append(l.others, i)
		case flowReviewWaitCmdStory:
			l.others = append(l.others, i)
			if flowReviewWaitDated(row) && eventsoutcome.Outcome(row) == flowReviewWaitOK {
				l.stories = append(l.stories, target)
			}
		}
	}
	return l
}

// flowReviewWaitDated is whether row is one Evidence reads: five columns and a time that parses.
func flowReviewWaitDated(row []string) bool {
	if len(row) != flowReviewWaitWidth {
		return false
	}
	_, err := time.Parse(time.RFC3339, row[flowReviewWaitColTime])
	return err == nil
}

// of is the log's rows Evidence can read for slug's PR pr, in log order, as events.tsv text: the
// rows of the slug, of its review agent's two names, of its review panes and of merges naming pr, and
// with a stacked line of the slug's, every merge and story row, as its parents' merges and rebuilds
// end its stacked stretch. Evidence reads no other row for this PR.
func (l flowReviewWaitLog) of(slug, pr string) []byte {
	full := flowReviewWaitAgent + slug
	idx := slices.Concat(l.byTarget[slug], l.byTarget[full], l.panes[slug], l.merges[report.PRKey(pr)])
	if cut := report.AgentName(full); cut != full {
		idx = append(idx, l.byTarget[cut]...)
	}
	if slices.ContainsFunc(l.byTarget[slug], func(i int) bool { return l.rows[i][flowReviewWaitColCmd] == flowReviewWaitCmdStack }) {
		idx = append(idx, l.others...)
	}
	slices.Sort(idx)
	var b strings.Builder
	for _, i := range slices.Compact(idx) {
		b.WriteString(strings.Join(l.rows[i], "\t"))
		b.WriteByte('\n')
	}
	return []byte(b.String())
}
