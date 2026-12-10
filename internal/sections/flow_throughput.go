package sections

import (
	"context"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/leadqueue"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/throughput"
)

// flowThroughputName is the throughput section's name: its marker is bin/sections/flow/throughput.
const flowThroughputName = "throughput"

func init() {
	Register(FlowRunner, flowThroughputName, Section{Run: flowThroughput})
}

// flowThroughputHeader is the section's header line.
var flowThroughputHeader = []string{"epic", "builds", "builders_mean", "builders_max", "stories", "longest_chain",
	"stories_per_chain", "review_wait_min", "proxy_review_wait_min", "stacked"}

// The parts of the logs the section reads.
const (
	flowThroughputEventFields  = 5 // an events.tsv line of any other width is skipped
	flowThroughputBuilderWidth = 7 // an agents.tsv line of any other width is no builder
	flowThroughputOk           = "ok"
	flowThroughputClose        = "close"   // a close line's command, before any :<reason>
	flowThroughputStacked      = "stacked" // a stacked build's command
	flowThroughputTimestamp    = "timestamp"
	flowThroughputHTTPS        = "https://" // only such a PR's createdAt is read
	flowThroughputCreated      = "created/" // a createdAt's record in the gh cache is created/<n>
	flowThroughputAll          = "all"      // the project's row
)

// flowThroughputWaitCmds are the commands whose first line after a PR opens ends its review wait,
// and flowThroughputProxyCmds those that end its proxy wait when it has no review-agent line.
var (
	flowThroughputWaitCmds  = []string{"review-agent"}
	flowThroughputProxyCmds = []string{"tell:findings", "tell", "review"}
)

// flowThroughputMinute is the seconds in the minutes a wait is printed in.
const flowThroughputMinute = 60

// flowThroughputPerChainPlaces is the decimals stories_per_chain is printed to.
const flowThroughputPerChainPlaces = 1

// flowThroughputGHArgs are a PR's createdAt read after `gh pr view <url>`.
var flowThroughputGHArgs = []string{"--json", "createdAt", "--jq", ".createdAt"}

// flowThroughputNoGH is the text Python's FileNotFoundError gives when gh cannot start.
const flowThroughputNoGH = "[Errno 2] No such file or directory: 'gh'"

// flowThroughputEvent is one ok events.tsv line whose time parses: its time, command and name.
type flowThroughputEvent struct {
	at      float64
	cmd, to string
}

// flowThroughput is flow's throughput section, which flow_throughput.py was: the TSV header, then a
// row per epic in name order and the project's, all, or with --epic its row alone. Each row counts
// its builds (internal/throughput's Builds spans, from outcomes' rows paired in order with
// agents.tsv's builder lines, each ended by its close line or its session log's last time), the
// builders at work on average and at most at once, its stories, the longest depends_on chain among
// them and stories per chain, the mean review wait and mean proxy wait in minutes, and the window's
// stacked lines.
//   - A PR's review wait runs from its createdAt to the slug's first review-agent line; one with
//     none waits, as a proxy, to its first tell:findings, tell or review line. Each counts only
//     lines before the slug's next PR opened. A PR whose createdAt is unknown waits on neither.
//   - createdAt is read for each https:// PR of the shown builds, through the gh cache under
//     created/<n>, else `gh pr view <url> --json createdAt --jq .createdAt`, cached once it gives
//     one. A gh that fails, or takes longer than report.GHSeconds, gives none; Python waited on it
//     forever. The reads go in the PRs' name order, where Python's went in its set's order.
//   - Only ok lines count, each in the window by its local day, but a close ends its build wherever
//     it falls.
//
// Where the Python raised, it fails through in.Fail with str(e): an until that does not parse, a
// missing outcomes column (KeyError, as the column's repr), a time a day cannot be read from, a gh
// that cannot start, gh output that is not UTF-8, and a cached createdAt that is no string. A log it
// cannot read fails with Go's error text. The wrong number of arguments exits 2.
func flowThroughput(in Input) int {
	f, err := ReadFlow(in.Args, in.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, flowThroughputName+": "+err.Error())
		return 2
	}
	arg := map[string]string{}
	for _, a := range f.Args {
		arg[a.Key] = a.Value
	}
	since, until, epic := arg["since"], arg["until"], arg["epic"]
	closes, evs, err := flowThroughputEvents(in.Store, arg["events"], since, until)
	if err != nil {
		return in.Fail(err.Error())
	}
	builders, err := flowThroughputBuilders(in.Store, arg["agents"], pyFields(arg["roles"]))
	if err != nil {
		return in.Fail(err.Error())
	}
	logs := report.Logs{Store: in.Store}
	spans, err := throughput.Builds(throughput.Input{
		Rows: flowThroughputRows(f.Rows), Builders: builders, Closes: closes, Since: since, Until: until,
		LastEntry: func(b throughput.Builder) (float64, bool) {
			return flowThroughputLastEntry(logs, logs.SessionLog(arg["projects"], b.Session, arg["archive"]))
		},
	})
	if err != nil {
		return in.Fail(err.Error())
	}
	if key := flowThroughputMissing(f.Rows, len(builders), since, until); key != "" {
		return in.Fail(pyfmt.Repr(key))
	}
	shown := spans.Project
	if epic != "" {
		shown = spans.Epics[epic]
	}
	created, err := flowThroughputCreatedAll(in, shown)
	if err != nil {
		return in.Fail(err.Error())
	}
	if err := flowThroughputLine(in.Stdout, flowThroughputHeader); err != nil {
		return 1
	}
	deps := map[string][]string{}
	for _, d := range f.Deps {
		deps[d.Slug] = d.On
	}
	for _, g := range flowThroughputGroups(spans, epic) {
		cells, err := flowThroughputRow(g, deps, created, evs)
		if err != nil {
			return in.Fail(err.Error())
		}
		if err := flowThroughputLine(in.Stdout, cells); err != nil {
			return 1
		}
	}
	return 0
}

// flowThroughputSecs is flow_throughput.py's secs: a time in epoch seconds, read local where it names
// no zone, and false where it does not parse.
func flowThroughputSecs(s string) (float64, bool) {
	t, ok := pyfmt.FromISO(s)
	if !ok {
		return 0, false
	}
	at, err := pyfmt.Timestamp(t)
	return at, err == nil
}

// flowThroughputRead is a log's text as open(path, errors="ignore") reads it, or "" when the path is
// not there. A path that is there and cannot be read fails.
func flowThroughputRead(st iface.Store, path string) (string, error) {
	if _, err := st.Stat(path); err != nil {
		return "", nil
	}
	b, err := st.ReadFile(path)
	if err != nil {
		return "", err
	}
	return pytext.Text(b, pytext.DecodeIgnore), nil
}

// flowThroughputEvents is events.tsv's ok lines whose time parses: its close lines, wherever they
// fall, and every line whose local day is in the window. It fails where the file cannot be read, or
// where a time's local day is past what a Python date holds.
func flowThroughputEvents(st iface.Store, path, since, until string) ([]throughput.Close, []flowThroughputEvent, error) {
	text, err := flowThroughputRead(st, path)
	if err != nil {
		return nil, nil, err
	}
	var closes []throughput.Close
	var evs []flowThroughputEvent
	for _, f := range leadqueue.ParseEvents(text) {
		if !strings.HasPrefix(f[flowThroughputEventFields-1], flowThroughputOk) { // outcome-scan: ok ParseEvents gave events.tsv's eventsoutcome.Outcome here
			continue
		}
		at, ok := flowThroughputSecs(f[0])
		if !ok {
			continue
		}
		day, err := pyfmt.DateFromTimestamp(at)
		if err != nil {
			return nil, nil, err
		}
		if cmd, _, _ := strings.Cut(f[1], ":"); cmd == flowThroughputClose {
			closes = append(closes, throughput.Close{At: at, Name: f[2]})
		}
		if since <= day && day <= until {
			evs = append(evs, flowThroughputEvent{at: at, cmd: f[1], to: f[2]})
		}
	}
	return closes, evs, nil
}

// flowThroughputBuilders is agents.tsv's builder lines, in order: 7 fields, a role of roles.
func flowThroughputBuilders(st iface.Store, path string, roles []string) ([]throughput.Builder, error) {
	text, err := flowThroughputRead(st, path)
	if err != nil {
		return nil, err
	}
	var out []throughput.Builder
	for _, l := range pytext.Lines(text) {
		f := strings.Split(strings.TrimRight(l, "\n"), "\t")
		if len(f) == flowThroughputBuilderWidth && slices.Contains(roles, f[1]) {
			out = append(out, throughput.Builder{Name: f[2], Session: f[6]})
		}
	}
	return out, nil
}

// flowThroughputLastEntry is flow_throughput.py's last_entry: the last time a session log's lines
// give, each a JSON object with a timestamp string that parses and is not 0, or false for none. A
// path of "" is no log.
func flowThroughputLastEntry(logs report.Logs, path string) (float64, bool) {
	last, found := 0.0, false
	if path == "" {
		return last, found
	}
	for _, line := range logs.LogLines(path) {
		v, err := pyjson.Decode([]byte(line))
		if err != nil {
			continue
		}
		o, ok := v.(pyjson.Object)
		if !ok {
			continue // Python's AttributeError on .get, which it skips
		}
		ts, _ := o.Get(flowThroughputTimestamp)
		s, ok := ts.(string)
		if !ok {
			continue
		}
		if at, ok := flowThroughputSecs(s); ok && at != 0 {
			last, found = at, true
		}
	}
	return last, found
}

// flowThroughputField is an outcomes row's column, or "" where its header has none.
func flowThroughputField(row []Field, key string) (string, bool) {
	for _, c := range row {
		if c.Key == key {
			return c.Value, true
		}
	}
	return "", false
}

// flowThroughputRows is the outcomes rows as Builds reads them, a missing column as "":
// flowThroughputMissing fails the section on one the Python reads.
func flowThroughputRows(rows [][]Field) []throughput.Row {
	out := make([]throughput.Row, 0, len(rows))
	for _, r := range rows {
		var t throughput.Row
		t.Slug, _ = flowThroughputField(r, "slug")
		t.PR, _ = flowThroughputField(r, "pr")
		t.Started, _ = flowThroughputField(r, "started")
		t.Date, _ = flowThroughputField(r, "date")
		t.Epic, _ = flowThroughputField(r, "epic")
		out = append(out, t)
	}
	return out
}

// flowThroughputMissing is the first column the Python reads that the rows lack, in the order it
// reads them, or "" for none. Every row has the header's columns, so the first row it reads names
// the column. It reads started for each row paired with a builder, and date where started is
// empty. Then for the first such row whose start parses it reads slug and date, and for the first
// of those dated in the window pr and epic.
func flowThroughputMissing(rows [][]Field, builders int, since, until string) string {
	pairs := rows[:min(len(rows), builders)]
	for _, r := range pairs {
		started, ok := flowThroughputField(r, "started")
		if !ok {
			return "started"
		}
		if _, ok := flowThroughputField(r, "date"); started == "" && !ok {
			return "date"
		}
	}
	inWindow, built := false, false
	for _, r := range pairs {
		started, _ := flowThroughputField(r, "started")
		date, _ := flowThroughputField(r, "date")
		at := started
		if at == "" {
			at = date + "T00:00:00"
		}
		if _, ok := flowThroughputSecs(at); ok {
			built = true
			inWindow = inWindow || since <= date && date <= until
		}
	}
	if !built {
		return ""
	}
	for _, key := range []string{"slug", "date"} {
		if _, ok := flowThroughputField(pairs[0], key); !ok {
			return key
		}
	}
	if !inWindow {
		return ""
	}
	for _, key := range []string{"pr", "epic"} {
		if _, ok := flowThroughputField(pairs[0], key); !ok {
			return key
		}
	}
	return ""
}

// flowThroughputCreatedAll is the createdAt of each https:// PR of bs, as the gh cache or gh gives
// it, read in name order.
func flowThroughputCreatedAll(in Input, bs []throughput.Build) (map[string]any, error) {
	urls := map[string]bool{}
	for _, b := range bs {
		if strings.HasPrefix(b.PR, flowThroughputHTTPS) {
			urls[b.PR] = true
		}
	}
	created := map[string]any{}
	for _, u := range slices.Sorted(maps.Keys(urls)) {
		v, err := flowThroughputCreatedAt(in, u)
		if err != nil {
			return nil, err
		}
		created[u] = v
	}
	return created, nil
}

// flowThroughputCreatedAt is created_at: url's createdAt from the gh cache's created/<n> record of
// its repo when that holds one Python reads as true, else from gh, cached when gh gives one. A url
// with no #<n> in its key is read from gh and not cached. A cached record is given as the cache
// holds it, which may be no string.
func flowThroughputCreatedAt(in Input, url string) (any, error) {
	var stop error
	read := func() any {
		s, err := flowThroughputGH(in, url)
		if err != nil && stop == nil {
			stop = err
		}
		return s
	}
	repo, n, _ := strings.Cut(report.PRKey(url), "#")
	if n == "" {
		v := read()
		return v, stop
	}
	cache := ghcache.Cache{Store: in.Store}
	got, err := cache.Cached(ghcache.Key{Repo: repo, Name: flowThroughputCreated + n}, read, flowThroughputTruthy, nil)
	if stop != nil {
		return nil, stop
	}
	return got, err
}

// flowThroughputGH is gh's createdAt for url, stripped, or "" when gh fails, is killed or runs past
// report.GHSeconds. It fails where gh cannot start, or writes stdout or stderr that is not UTF-8, as
// subprocess.run raises there.
func flowThroughputGH(in Input, url string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), report.GHSeconds*time.Second)
	defer cancel()
	got := in.Host.Run(ctx, append([]string{"pr", "view", url}, flowThroughputGHArgs...)...)
	if got.NoStart != nil {
		return "", flowThroughputError(flowThroughputNoGH)
	}
	if got.CutShort {
		return "", nil
	}
	out, err := pytext.Strict(got.Stdout)
	if err != nil {
		return "", err
	}
	if _, err := pytext.Strict(got.Stderr); err != nil {
		return "", err
	}
	if got.Signal != 0 || got.Exit != 0 {
		return "", nil
	}
	return strings.TrimFunc(out, flowThroughputSpace), nil
}

// flowThroughputError is an error with the text Python's str(e) gives.
type flowThroughputError string

func (e flowThroughputError) Error() string { return string(e) }

// flowThroughputSpace is a rune Python's str.strip() strips: unicode.IsSpace, and U+001C to U+001F.
func flowThroughputSpace(r rune) bool { return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f' }

// flowThroughputTruthy is Python's bool() of a value pyjson decodes.
func flowThroughputTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case int64:
		return x != 0
	case float64:
		return x != 0 // NaN is true, as in Python
	case []any:
		return len(x) > 0
	case pyjson.Object:
		return len(x) > 0
	}
	return true // a BigInt, which is never 0
}

// flowThroughputCreatedSecs is secs(created.get(pr, "")): the PR's createdAt in epoch seconds, false
// where it has none or it does not parse. A cached createdAt that is no string fails with the
// AttributeError Python's replace raises on it.
func flowThroughputCreatedSecs(created map[string]any, pr string) (float64, bool, error) {
	v, ok := created[pr]
	if !ok {
		v = ""
	}
	s, ok := v.(string)
	if !ok {
		return 0, false, flowThroughputError("'" + flowThroughputType(v) + "' object has no attribute 'replace'")
	}
	at, ok := flowThroughputSecs(s)
	return at, ok, nil
}

// flowThroughputType is the name of the Python type of a value pyjson decodes, other than a string.
func flowThroughputType(v any) string {
	switch v.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case float64:
		return "float"
	case []any:
		return "list"
	case pyjson.Object:
		return "dict"
	}
	return "int"
}

// flowThroughputGroup is one row's builds: an epic's, or the project's under flowThroughputAll.
type flowThroughputGroup struct {
	name    string
	project bool
	builds  []throughput.Build
}

// flowThroughputGroups is the rows' groups: with an epic, its own alone; else each epic in name order,
// then the project's.
func flowThroughputGroups(spans throughput.Spans, epic string) []flowThroughputGroup {
	if epic != "" {
		return []flowThroughputGroup{{name: epic, builds: spans.Epics[epic]}}
	}
	var out []flowThroughputGroup
	for _, e := range slices.Sorted(maps.Keys(spans.Epics)) {
		out = append(out, flowThroughputGroup{name: e, builds: spans.Epics[e]})
	}
	return append(out, flowThroughputGroup{name: flowThroughputAll, project: true, builds: spans.Project})
}

// flowThroughputRow is one group's cells, in the header's order.
func flowThroughputRow(g flowThroughputGroup, deps map[string][]string, created map[string]any,
	evs []flowThroughputEvent) ([]string, error) {
	slugs := map[string]bool{}
	for _, b := range g.builds {
		slugs[b.Slug] = true
	}
	names := slices.Sorted(maps.Keys(slugs))
	n := throughput.Chain(names, deps)
	perChain := ""
	if n != 0 {
		perChain = pyfmt.Fixed(float64(len(names))/float64(n), flowThroughputPerChainPlaces)
	}
	stacked := 0
	for _, e := range evs {
		if e.cmd == flowThroughputStacked && (g.project || slugs[e.to]) {
			stacked++
		}
	}
	mean, most := throughput.Running(g.builds)
	wait, proxy, err := flowThroughputWaits(g.builds, created, evs)
	if err != nil {
		return nil, err
	}
	return []string{g.name, strconv.Itoa(len(g.builds)), mean, most, strconv.Itoa(len(names)), strconv.Itoa(n),
		perChain, wait, proxy, strconv.Itoa(stacked)}, nil
}

// flowThroughputPRs is waits' prs: one build per PR key, in the order each key first comes, holding
// the last build with that key, as a dict comprehension keeps it. A build with no PR is left out.
func flowThroughputPRs(bs []throughput.Build) []throughput.Build {
	at := map[string]int{}
	var prs []throughput.Build
	for _, b := range bs {
		if b.PR == "" {
			continue
		}
		k := report.PRKey(b.PR)
		if i, ok := at[k]; ok {
			prs[i] = b
			continue
		}
		at[k] = len(prs)
		prs = append(prs, b)
	}
	return prs
}

// flowThroughputWaits is waits: the mean review wait and the mean proxy wait of bs's PRs, in whole
// minutes, each "" with no PR to count.
func flowThroughputWaits(bs []throughput.Build, created map[string]any, evs []flowThroughputEvent) (string, string, error) {
	var wait, proxy []float64
	prs := flowThroughputPRs(bs)
	for _, b := range prs {
		t0, known, err := flowThroughputCreatedSecs(created, b.PR)
		if err != nil {
			return "", "", err
		}
		// A retry's PR takes the slug's events from its own createdAt on, so an older PR keeps only
		// its own.
		t1 := math.Inf(1)
		for _, o := range prs {
			if o.Slug != b.Slug {
				continue
			}
			t, ok, err := flowThroughputCreatedSecs(created, o.PR)
			if err != nil {
				return "", "", err
			}
			if ok && known && t > t0 {
				t1 = min(t1, t)
			}
		}
		if !known {
			continue
		}
		if t, ok := flowThroughputFirst(evs, flowThroughputWaitCmds, b.Slug, t0, t1); ok {
			wait = append(wait, t-t0)
		} else if p, ok := flowThroughputFirst(evs, flowThroughputProxyCmds, b.Slug, t0, t1); ok {
			proxy = append(proxy, p-t0)
		}
	}
	w, err := flowThroughputMean(wait)
	if err != nil {
		return "", "", err
	}
	p, err := flowThroughputMean(proxy)
	return w, p, err
}

// flowThroughputFirst is the time of the slug's first event of cmds at or after t0 and before t1.
func flowThroughputFirst(evs []flowThroughputEvent, cmds []string, slug string, t0, t1 float64) (float64, bool) {
	first, found := math.Inf(1), false
	for _, e := range evs {
		if slices.Contains(cmds, e.cmd) && e.to == slug && t0 <= e.at && e.at < t1 && e.at < first {
			first, found = e.at, true
		}
	}
	return first, found
}

// flowThroughputMean is str(round(sum(xs) / len(xs) / 60)), or "" for no xs.
func flowThroughputMean(xs []float64) (string, error) {
	if len(xs) == 0 {
		return "", nil
	}
	var s flowThroughputSum
	for _, x := range xs {
		s.add(x)
	}
	r, err := pyfmt.Round(s.total() / float64(len(xs)) / flowThroughputMinute)
	if err != nil {
		return "", err
	}
	return strconv.Itoa(r), nil
}

// flowThroughputSum is Python 3.12's sum() of floats: Neumaier's compensated sum, its compensation
// added at the end unless it is 0 or not finite.
type flowThroughputSum struct{ f, c float64 }

func (s *flowThroughputSum) add(x float64) {
	t := s.f + x
	if math.Abs(s.f) >= math.Abs(x) {
		s.c += (s.f - t) + x
	} else {
		s.c += (x - t) + s.f
	}
	s.f = t
}

func (s flowThroughputSum) total() float64 {
	if s.c != 0 && !math.IsInf(s.c, 0) && !math.IsNaN(s.c) {
		return s.f + s.c
	}
	return s.f
}

// flowThroughputLine writes cells to w as one tab-separated line, as print writes it.
func flowThroughputLine(w io.Writer, cells []string) error {
	_, err := io.WriteString(w, strings.Join(cells, "\t")+"\n")
	return err
}
