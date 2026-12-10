package sections

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// flowModelFitName is the model_fit section's name: its marker is bin/sections/flow/model_fit.
const flowModelFitName = "model_fit"

// flowModelFitMinStories is MIN_STORIES: a cell or by_risk row with fewer stories prints its count
// alone.
const flowModelFitMinStories = 5

// flowModelFitMeasureCount is how many measures follow a row's story count.
const flowModelFitMeasureCount = 7

// flowModelFitFindingsWidth is finding_rows' default width, which model_fit's read of the escaped
// rows keeps.
const flowModelFitFindingsWidth = 6

// flowModelFitReviewersVar is the variable finding_rows reads first; Python's KeyError on it names it.
const flowModelFitReviewersVar = "SWARM_FINDING_REVIEWERS"

// flowModelFitMeasures is the measures' header, after a row's key columns.
const flowModelFitMeasures = "stories\tcost_per_merged_usd\tfirst_attempt_merge_rate\tmean_attempts\tfindings_per_pr\trework\tescaped\tstart_to_merge_min"

// The lines the section prints after its tables.
const (
	flowModelFitMinLine    = "A cell or by_risk row with fewer than %d stories prints its count alone: too few to judge."
	flowModelFitReworkLine = "rework: outcomes could not list every merged PR with gh (it failed or hit its limit), so some rework is unknown and counts as none."
)

func init() {
	Register(FlowRunner, flowModelFitName, Section{Run: flowModelFit})
}

// flowModelFitEntry is one counted story: its slug, its first build and all its builds, each a row
// by column.
type flowModelFitEntry struct {
	slug  string
	first map[string]string
	rs    []map[string]string
}

// flowModelFitKey is a cell's key: model, effort, kind, risk, size and area.
type flowModelFitKey [6]string

// flowModelFitEval reads rows' columns as Python's r[key] does: a missing column is the KeyError
// Python raises there, kept as err. Only the first is kept, since Python stops at it; the code goes
// on with an empty value and checks err before it prints, so what runs after the first miss is
// never seen.
type flowModelFitEval struct {
	err error
}

// col is r[key].
func (ev *flowModelFitEval) col(r map[string]string, key string) string {
	v, ok := r[key]
	if !ok && ev.err == nil {
		ev.err = errors.New(pyfmt.Repr(key)) // str(KeyError(key)) is repr(key)
	}
	return v
}

// flowModelFit is flow's model_fit section, as flow_model_fit.py was: cost against effectiveness, one
// row per model and effort crossed with a story class (kind, risk, size and area), over the stories
// whose first build is dated in the window (with --epic, that epic's). A story counts under the
// model and effort of its first build, the build with the fewest attempts, the first on a tie; its
// cost, attempts and findings are those of all its builds. It prints, in this order:
//   - the cell table, sorted by key;
//   - a blank line and the by_risk table: a row per model, effort, kind and risk over every size and
//     area;
//   - a blank line and the subagents table: a row per model and effort of the builds whose subagents
//     cost more than zero;
//   - a blank line and the MIN_STORIES line;
//   - the rework-unknown line, when outcomes could not judge some PR's rework.
//
// Its context comes from ReadFlow: the window, the epic, findings.tsv's path, whose project the
// touches files are read under, the rows and the stories. Where the Python raises (a column the rows
// lack, SWARM_FINDING_REVIEWERS unset, a findings.tsv that cannot be read, a pinned now that is no
// time), it fails through Fail with str() of the error, after the lines the Python had printed by
// then. The wrong number of arguments exits 2.
func flowModelFit(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowModelFitName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	findings := arg["findings"]
	projectDir := flowModelFitDirname(flowModelFitDirname(findings))
	rows := make([]map[string]string, 0, len(f.Rows))
	for _, row := range f.Rows {
		m := make(map[string]string, len(row))
		for _, c := range row {
			m[c.Key] = c.Value
		}
		rows = append(rows, m)
	}
	ev := &flowModelFitEval{}
	var out strings.Builder
	fail := func(msg string) int {
		if _, err := io.WriteString(in.Stdout, out.String()); err != nil {
			return 1
		}
		return in.Fail(msg)
	}

	counted := ev.counted(rows, arg["since"], arg["until"], arg["epic"])
	rework := map[string]bool{}
	for _, r := range rows {
		if r["rework"] == "1" {
			rework[report.PRKey(ev.col(r, "pr"))] = true
		}
	}
	if ev.err != nil {
		return fail(ev.err.Error())
	}
	escaped, err := flowModelFitEscaped(in, findings)
	if err != nil {
		return fail(err.Error())
	}
	cellKeys, cells := ev.cells(in, counted, f.Stories, projectDir)
	if ev.err != nil {
		return fail(ev.err.Error())
	}

	c := flowModelFitCell{ev: ev, rework: rework, escaped: escaped}
	out.WriteString("model\teffort\tkind\trisk\tsize\tarea\t" + flowModelFitMeasures + "\n")
	for _, key := range flowModelFitSorted(cellKeys) {
		line := c.row(key[:], cells[key])
		if ev.err != nil {
			return fail(ev.err.Error())
		}
		out.WriteString(line)
	}

	var riskKeys []flowModelFitKey
	byRisk := map[flowModelFitKey][]flowModelFitEntry{}
	for _, key := range cellKeys {
		rk := flowModelFitKey{key[0], key[1], key[2], key[3]}
		if _, held := byRisk[rk]; !held {
			riskKeys = append(riskKeys, rk)
		}
		byRisk[rk] = append(byRisk[rk], cells[key]...)
	}
	out.WriteString("\nby_risk\teffort\tkind\trisk\t" + flowModelFitMeasures + "\n")
	for _, key := range flowModelFitSorted(riskKeys) {
		line := c.row(key[:4], byRisk[key])
		if ev.err != nil {
			return fail(ev.err.Error())
		}
		out.WriteString(line)
	}

	subs := ev.subagents(counted)
	if ev.err != nil {
		return fail(ev.err.Error())
	}
	out.WriteString(subs)
	out.WriteString("\n" + fmt.Sprintf(flowModelFitMinLine, flowModelFitMinStories) + "\n")
	unknown, err := report.ReworkUnknown(rows, arg["since"])
	if err != nil {
		return fail(err.Error())
	}
	if unknown {
		out.WriteString(flowModelFitReworkLine + "\n")
	}
	if _, err := io.WriteString(in.Stdout, out.String()); err != nil {
		return 1
	}
	return 0
}

// counted is each story whose first build (the fewest attempts by num(), the first on a tie) is
// dated in [since, until] and, with an epic, is in it, in the order its slug first appears in rows.
func (ev *flowModelFitEval) counted(rows []map[string]string, since, until, epic string) []flowModelFitEntry {
	var slugs []string
	bySlug := map[string][]map[string]string{}
	for _, r := range rows {
		s := ev.col(r, "slug")
		if _, held := bySlug[s]; !held {
			slugs = append(slugs, s)
		}
		bySlug[s] = append(bySlug[s], r)
	}
	var counted []flowModelFitEntry
	for _, s := range slugs {
		rs := bySlug[s]
		first, least := rs[0], flowModelFitNum(ev.col(rs[0], "attempts"))
		for _, r := range rs[1:] {
			if n := flowModelFitNum(ev.col(r, "attempts")); n < least {
				first, least = r, n
			}
		}
		date := ev.col(first, "date")
		if since <= date && date <= until && (epic == "" || ev.col(first, "epic") == epic) {
			counted = append(counted, flowModelFitEntry{slug: s, first: first, rs: rs})
		}
	}
	return counted
}

// flowModelFitEscaped is Counter(pr_key(f[2]) for f in finding_rows(findings, ("escaped",))). An
// unset SWARM_FINDING_REVIEWERS is Python's KeyError on it.
func flowModelFitEscaped(in Input, findings string) (map[string]int, error) {
	rows, err := report.Findings{Store: in.Store}.FindingRows(findings, []string{"escaped"}, flowModelFitFindingsWidth)
	if errors.Is(err, report.ErrNoReviewers) {
		return nil, errors.New(pyfmt.Repr(flowModelFitReviewersVar))
	}
	if err != nil {
		return nil, err
	}
	escaped := map[string]int{}
	for _, f := range rows {
		escaped[report.PRKey(f[2])]++
	}
	return escaped, nil
}

// cells groups the counted stories by key: their first build's model, effort, kind and risk (- for
// none), then the size and area their story gives. The keys come in the order each was first made.
func (ev *flowModelFitEval) cells(in Input, counted []flowModelFitEntry, stories []Story, projectDir string) ([]flowModelFitKey, map[flowModelFitKey][]flowModelFitEntry) {
	bySlug := map[string]Story{}
	for _, s := range stories {
		bySlug[s.Slug] = s
	}
	var keys []flowModelFitKey
	cells := map[flowModelFitKey][]flowModelFitEntry{}
	for _, e := range counted {
		story := bySlug[e.slug] // stories.get(slug, ("", ""))
		model, effort := ev.col(e.first, "model"), ev.col(e.first, "effort")
		kind, risk := flowModelFitOr(ev.col(e.first, "kind")), flowModelFitOr(ev.col(e.first, "risk"))
		key := flowModelFitKey{model, effort, kind, risk, flowModelFitSize(story.Estimate),
			flowModelFitArea(in, story.Touches, projectDir)}
		if _, held := cells[key]; !held {
			keys = append(keys, key)
		}
		cells[key] = append(cells[key], e)
	}
	return keys, cells
}

// flowModelFitCell is what cell() reads besides its stories: the reworked PRs' keys and each PR's
// escaped findings.
type flowModelFitCell struct {
	ev      *flowModelFitEval
	rework  map[string]bool
	escaped map[string]int
}

// row is one table row, ended by a newline: key, then cell(entries).
func (c flowModelFitCell) row(key []string, entries []flowModelFitEntry) string {
	return strings.Join(append(slices.Clone(key), c.cell(entries)...), "\t") + "\n"
}

// cell is cell(): the story count alone under MIN_STORIES, else with cost per merged story (naming
// the builds with no cost), the first-attempt merge rate over the stories whose outcome is known,
// mean attempts, findings per PR, reworked stories, escaped findings and mean start-to-merge minutes.
func (c flowModelFitCell) cell(entries []flowModelFitEntry) []string {
	// slices.ContainsFunc is any(): it stops at the first row it holds for, so a column a later row
	// would be read for is not read, as in Python.
	ev := c.ev
	out := []string{strconv.Itoa(len(entries))}
	if len(entries) < flowModelFitMinStories {
		for range flowModelFitMeasureCount {
			out = append(out, "-")
		}
		return out
	}
	keys := map[string]bool{}
	for _, e := range entries {
		for _, r := range e.rs {
			if pr := ev.col(r, "pr"); pr != "" {
				keys[report.PRKey(pr)] = true
			}
		}
	}
	var done []flowModelFitEntry
	for _, e := range entries {
		if slices.ContainsFunc(e.rs, func(r map[string]string) bool { return ev.col(r, "story_merged") == "true" }) {
			done = append(done, e)
		}
	}
	// story_merged is empty when outcomes could not ask gh, and a story with no merge and an open PR
	// is still in flight: either is left out of the rate.
	known := 0
	for _, e := range entries {
		if slices.ContainsFunc(e.rs, func(r map[string]string) bool { return ev.col(r, "story_merged") != "" }) &&
			(slices.ContainsFunc(e.rs, func(r map[string]string) bool { return ev.col(r, "story_merged") == "true" }) ||
				!slices.ContainsFunc(e.rs, func(r map[string]string) bool { return ev.col(r, "pr_state") == "OPEN" })) {
			known++
		}
	}
	var costs []float64
	for _, e := range entries {
		for _, r := range e.rs {
			costs = append(costs, flowModelFitNum(ev.col(r, "cost_usd"))+flowModelFitNum(ev.col(r, "subagent_cost_usd")))
		}
	}
	cost := flowModelFitSum(costs)
	// A story can have merged on a PR no build of it named, so with no merged_at: it adds no wait.
	var waits []float64
	for _, e := range done {
		if !slices.ContainsFunc(e.rs, func(r map[string]string) bool { return ev.col(r, "merged_at") != "" }) {
			continue
		}
		start, end := ev.col(e.first, "started"), ""
		for _, r := range e.rs {
			if m := ev.col(r, "merged_at"); m != "" && (end == "" || m < end) {
				end = m
			}
		}
		if start == "" {
			continue
		}
		if m, ok := flowModelFitMinutes(start, end); ok {
			waits = append(waits, m)
		}
	}
	reworked := 0
	for _, e := range entries {
		if slices.ContainsFunc(e.rs, func(r map[string]string) bool {
			return ev.col(r, "pr") != "" && c.rework[report.PRKey(ev.col(r, "pr"))]
		}) {
			reworked++
		}
	}
	// As epic_totals: a build with no cost (no session log, a codex agent) is named, never counted as
	// free.
	missing, builds, firstAttempt := 0, 0, 0
	for _, e := range entries {
		for _, r := range e.rs {
			if ev.col(r, "cost_usd") == "" {
				missing++
			}
		}
		builds += len(e.rs)
	}
	for _, e := range done {
		if len(e.rs) == 1 {
			firstAttempt++
		}
	}
	perMerged, rate, perPR, wait := "-", "-", "-", "-"
	if len(done) > 0 {
		perMerged = pyfmt.Fixed(cost/float64(len(done)), 2)
		if missing > 0 {
			perMerged += " (" + strconv.Itoa(missing) + " not in the logs)"
		}
	}
	if known > 0 {
		rate = pyfmt.Fixed(float64(100*firstAttempt)/float64(known), 0) + "%"
	}
	mean := pyfmt.Fixed(float64(builds)/float64(len(entries)), 1)
	if len(keys) > 0 {
		var fixed []float64
		for _, e := range entries {
			for _, r := range e.rs {
				fixed = append(fixed, flowModelFitNum(ev.col(r, "findings_fixed")))
			}
		}
		perPR = pyfmt.Fixed(flowModelFitSum(fixed)/float64(len(keys)), 1)
	}
	escaped := 0
	for k := range keys {
		escaped += c.escaped[k]
	}
	if len(waits) > 0 {
		wait = pyfmt.Fixed(flowModelFitSum(waits)/float64(len(waits)), 0)
	}
	return append(out, perMerged, rate, mean, perPR, strconv.Itoa(reworked), strconv.Itoa(escaped), wait)
}

// subagents is the subagents table, from its blank line and header on: a row per model and effort,
// in key order, of the counted builds whose subagents cost more than zero, with their subagent cost,
// their build cost (own and subagents') and the subagents' share of it.
func (ev *flowModelFitEval) subagents(counted []flowModelFitEntry) string {
	type sums struct{ sub, total float64 }
	var keys [][2]string
	subs := map[[2]string]*sums{}
	for _, e := range counted {
		for _, r := range e.rs {
			if !(flowModelFitNum(ev.col(r, "subagent_cost_usd")) > 0) { // outcomes writes 0.00 for every build with a session log
				continue
			}
			k := [2]string{ev.col(r, "model"), ev.col(r, "effort")}
			s, held := subs[k]
			if !held {
				s = &sums{}
				subs[k] = s
				keys = append(keys, k)
			}
			s.sub += flowModelFitNum(ev.col(r, "subagent_cost_usd"))
			s.total += flowModelFitNum(ev.col(r, "subagent_cost_usd")) + flowModelFitNum(ev.col(r, "cost_usd"))
		}
	}
	slices.SortFunc(keys, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	var b strings.Builder
	b.WriteString("\nsubagents\teffort\tsubagent_cost_usd\tbuild_cost_usd\tsubagent_share\n")
	for _, k := range keys {
		s := subs[k]
		share := "-"
		if s.total != 0 {
			share = pyfmt.Fixed(100*s.sub/s.total, 0) + "%"
		}
		b.WriteString(strings.Join([]string{k[0], k[1], pyfmt.Fixed(s.sub, 2), pyfmt.Fixed(s.total, 2), share}, "\t") + "\n")
	}
	return b.String()
}

// flowModelFitSorted is keys in Python's sorted() order of tuples of str, in a new slice.
func flowModelFitSorted(keys []flowModelFitKey) []flowModelFitKey {
	s := slices.Clone(keys)
	slices.SortFunc(s, func(a, b flowModelFitKey) int { return slices.Compare(a[:], b[:]) })
	return s
}

// flowModelFitNum is num(): float(x), or 0.0 where float() raises ValueError.
func flowModelFitNum(x string) float64 {
	if v, ok := pyfmt.Float(x); ok {
		return v
	}
	return 0
}

// flowModelFitOr is Python's `x or "-"`.
func flowModelFitOr(x string) string {
	if x == "" {
		return "-"
	}
	return x
}

// flowModelFitSize is size(): <=100, <=300 or >300 by int() of lines, or none where int() raises.
// pyfmt.Int fails on a number past Go's int, which Python reads as a big int; no story plans that
// many lines.
func flowModelFitSize(lines string) string {
	n, err := pyfmt.Int(lines)
	switch {
	case err != nil:
		return "none"
	case n <= 100:
		return "<=100"
	case n <= 300:
		return "<=300"
	}
	return ">300"
}

// flowModelFitArea is area(): the top-level folder most of touches' files are in (bin/, src/, ...;
// root for a file at the project's root), the first named on a tie; none for no touches. The files
// are touchesrows.Entries', so a bare name after a file (g in `bin/x.sh:f, g`) is a function unless
// the project has a file by that name (Makefile). A file in another repo is read under no repos
// folder, as a function. Each file counts once, however many of its functions follow it.
func flowModelFitArea(in Input, touches, projectDir string) string {
	seen := map[string]bool{}
	counts := map[string]int{}
	var tops []string
	for _, e := range touchesrows.Entries(in.Store, map[string]string{"touches": touches}, projectDir, "") {
		if seen[e.File] {
			continue
		}
		seen[e.File] = true
		top := "root"
		if head, _, cut := strings.Cut(e.File, "/"); cut {
			top = head + "/"
		}
		if counts[top] == 0 {
			tops = append(tops, top)
		}
		counts[top]++
	}
	best, most := "none", 0
	for _, t := range tops {
		if counts[t] > most {
			best, most = t, counts[t]
		}
	}
	return best
}

// flowModelFitMinutes is minutes(): end less start in minutes, each read by datetime.fromisoformat
// with a Z as +00:00 and taken as a timestamp, end first; false where either raises ValueError.
func flowModelFitMinutes(start, end string) (float64, bool) {
	e, ok := flowModelFitStamp(end)
	if !ok {
		return 0, false
	}
	s, ok := flowModelFitStamp(start)
	if !ok {
		return 0, false
	}
	return (e - s) / 60, true
}

// flowModelFitStamp is datetime.fromisoformat(s.replace("Z", "+00:00")).timestamp(); false where
// Python raises ValueError.
func flowModelFitStamp(s string) (float64, bool) {
	t, ok := pyfmt.FromISO(s)
	if !ok {
		return 0, false
	}
	ts, err := pyfmt.Timestamp(t)
	return ts, err == nil
}

// flowModelFitSum is Python 3.12 and later's sum() of floats from a start of 0: the first added
// plainly, then Neumaier's compensated sum.
func flowModelFitSum(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	sum, comp := 0+xs[0], 0.0 // Python's int 0 plus the first: -0.0 gives 0.0
	for _, x := range xs[1:] {
		t := sum + x
		if math.Abs(sum) >= math.Abs(x) {
			comp += (sum - t) + x
		} else {
			comp += (x - t) + sum
		}
		sum = t
	}
	if comp != 0 && !math.IsInf(comp, 0) && !math.IsNaN(comp) {
		sum += comp
	}
	return sum
}

// flowModelFitDirname is Python's os.path.dirname: p up to its last /, with the slashes it ends in
// cut unless it is all slashes.
func flowModelFitDirname(p string) string {
	head := p[:strings.LastIndex(p, "/")+1]
	if head != "" && strings.Trim(head, "/") != "" {
		head = strings.TrimRight(head, "/")
	}
	return head
}
