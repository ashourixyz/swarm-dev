// Package throughput holds the rules of flow's throughput section that work over values alone:
// each build's span, how many builders ran at once, and the longest depends_on chain. The section
// reads the files and hands their values in, so nothing here touches a file, a process or the clock.
package throughput

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
)

// buildsMeanPlaces is the decimals builders_mean is printed to.
const buildsMeanPlaces = 2

// buildsMidnight is the clock a log-less build's start takes on its outcomes date.
const buildsMidnight = "T00:00:00"

// Row is the part of one outcomes row Builds reads.
type Row struct {
	Slug, PR, Started, Date, Epic string
}

// Builder is one builder line of agents.tsv (seven fields, a builder role): its agent name, the
// third field, and its session, the seventh.
type Builder struct {
	Name, Session string
}

// Close is one ok close line (close or close:<x>) of events.tsv: its time in epoch seconds and the
// slug or agent name it names.
type Close struct {
	At   float64
	Name string
}

// Build is one build dated in the window. End is false where the build never closed and its
// session log gave no time.
type Build struct {
	Slug, PR string
	Start    float64
	End      float64
	Ended    bool
}

// Input is what Builds reads. Rows and Builders pair up in order, as Python's zip does, so the
// shorter one sets how many builds there are. Closes keep events.tsv's order. LastEntry gives a
// builder's session log's last time, false where it has none.
type Input struct {
	Rows      []Row
	Builders  []Builder
	Closes    []Close
	Since     string
	Until     string
	LastEntry func(Builder) (float64, bool)
}

// Spans is every build dated in the window, and those with an epic by epic. An epic named all is
// still an epic: the project's builds are apart from the map.
type Spans struct {
	Project []Build
	Epics   map[string][]Build
}

// buildsSecs is flow_throughput.py's secs: a time in epoch seconds, read local where it names no
// zone, and false where it does not parse.
func buildsSecs(s string) (float64, bool) {
	t, ok := pyfmt.FromISO(s)
	if !ok {
		return 0, false
	}
	at, err := pyfmt.Timestamp(t)
	return at, err == nil
}

// buildsTruthy is a Python float that may be None, tested for truth: None and 0.0 are false.
func buildsTruthy(v float64, ok bool) bool { return ok && v != 0 }

// buildsStop is the local midnight after until, where every build's end is cut. It fails with the
// text Python raises when until does not parse or leaves the years it can hold.
func buildsStop(until string) (float64, error) {
	t, ok := pyfmt.FromISO(until)
	if !ok {
		return 0, buildsError("Invalid isoformat string: " + pyfmt.Repr(until))
	}
	next, err := pyfmt.AddDays(t, 1)
	if err != nil {
		return 0, err
	}
	return pyfmt.Timestamp(next)
}

// buildsError is an error with the text Python's str(e) gives.
type buildsError string

func (e buildsError) Error() string { return string(e) }

// buildsStarted is one build whose start parses: its row, its builder and that start.
type buildsStarted struct {
	row     Row
	builder Builder
	start   float64
}

// buildsKnown pairs each row with its builder and keeps those whose start parses: started, else
// the outcomes date's local midnight. A damaged date with no started is left out.
func buildsKnown(in Input) []buildsStarted {
	var out []buildsStarted
	for i := 0; i < len(in.Rows) && i < len(in.Builders); i++ {
		r := in.Rows[i]
		at := r.Started
		if at == "" {
			at = r.Date + buildsMidnight
		}
		if t, ok := buildsSecs(at); ok {
			out = append(out, buildsStarted{row: r, builder: in.Builders[i], start: t})
		}
	}
	return out
}

// buildsBound is when the slug's next build with a known start begins, after build i: a close at or
// past it is that build's, so a build never closed does not take its retry's. A log-less retry
// bounds nothing, as its start is known only once this build's end is.
func buildsBound(built []buildsStarted, i int) float64 {
	for _, o := range built[i+1:] {
		if o.row.Slug == built[i].row.Slug && o.row.Started != "" {
			return o.start
		}
	}
	return math.Inf(1)
}

// buildsClose is the first close at or after start and before upto that names the slug or the
// agent and that no earlier build took: the earliest, and of those at one time the first in
// events.tsv. It is -1 where there is none.
func buildsClose(in Input, b buildsStarted, start, upto float64, taken map[int]bool) int {
	got := -1
	for k, c := range in.Closes {
		if c.Name != b.row.Slug && c.Name != b.builder.Name {
			continue
		}
		if start <= c.At && c.At < upto && !taken[k] && (got < 0 || c.At < in.Closes[got].At) {
			got = k
		}
	}
	return got
}

// Builds is flow_throughput.py's build spans: each build's start and end, in agents.tsv's order.
// A log-less retry starts no earlier than its slug's last build ended. A build ends at its close
// (see buildsClose), else at its session log's last time, and never past the local midnight after
// Until. Only the builds whose outcomes date is in the window are kept. It fails only where Until
// does not parse, with Python's text.
func Builds(in Input) (Spans, error) {
	stop, err := buildsStop(in.Until)
	if err != nil {
		return Spans{}, err
	}
	built := buildsKnown(in)
	spans := Spans{Epics: map[string][]Build{}}
	ended := map[string]float64{} // slug -> when its last build so far ended
	taken := map[int]bool{}       // the closes a build took
	for i, b := range built {
		start := b.start
		if last, ok := ended[b.row.Slug]; b.row.Started == "" && buildsTruthy(last, ok) {
			start = max(start, last)
		}
		end, hasEnd := 0.0, false
		if k := buildsClose(in, b, start, buildsBound(built, i), taken); k >= 0 {
			taken[k] = true
			end, hasEnd = in.Closes[k].At, true
		} else {
			end, hasEnd = in.LastEntry(b.builder)
		}
		if buildsTruthy(end, hasEnd) {
			ended[b.row.Slug] = end
		}
		if b.row.Date < in.Since || b.row.Date > in.Until {
			continue
		}
		one := Build{Slug: b.row.Slug, PR: b.row.PR, Start: start}
		if buildsTruthy(end, hasEnd) {
			one.End, one.Ended = min(end, stop), true
		}
		spans.Project = append(spans.Project, one)
		if b.row.Epic != "" {
			spans.Epics[b.row.Epic] = append(spans.Epics[b.row.Epic], one)
		}
	}
	return spans, nil
}

// buildsEdge is a span's start (+1) or end (-1) at a time.
type buildsEdge struct {
	at    float64
	delta int
}

// Running is builders_mean, the builders at work on average from the first start to the last end
// at two decimals, and builders_max, the most at once, over the builds that ended after they
// started. An end and a start at one time do not overlap. Both are "" with no such build.
func Running(bs []Build) (mean, most string) {
	var edges []buildsEdge
	var busy buildsSum
	first, last := math.Inf(1), math.Inf(-1)
	for _, b := range bs {
		if !buildsTruthy(b.End, b.Ended) || b.End <= b.Start {
			continue
		}
		edges = append(edges, buildsEdge{b.Start, 1}, buildsEdge{b.End, -1})
		first, last = min(first, b.Start), max(last, b.End)
		busy.add(b.End - b.Start)
	}
	if len(edges) == 0 {
		return "", ""
	}
	slices.SortFunc(edges, func(a, b buildsEdge) int {
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.delta, b.delta))
	})
	now, top := 0, 0
	for _, e := range edges {
		now += e.delta
		top = max(top, now)
	}
	return pyfmt.Fixed(busy.total()/(last-first), buildsMeanPlaces), strconv.Itoa(top)
}

// buildsSum is Python 3.12's sum() of floats: Neumaier's compensated sum, its compensation added
// at the end unless it is 0 or not finite.
type buildsSum struct{ f, c float64 }

func (s *buildsSum) add(x float64) {
	t := s.f + x
	if math.Abs(s.f) >= math.Abs(x) {
		s.c += (s.f - t) + x
	} else {
		s.c += (x - t) + s.f
	}
	s.f = t
}

func (s buildsSum) total() float64 {
	if s.c != 0 && !math.IsInf(s.c, 0) && !math.IsNaN(s.c) {
		return s.f + s.c
	}
	return s.f
}

// Chain is the longest depends_on chain among slugs, counted in stories, a slug seen once on each
// path; 0 with no slugs. A dep outside slugs does not count. As in Python, a dep is skipped when
// the path before its slug holds it, so a slug that depends on itself counts twice, and each
// slug's depth is kept from the first path that reaches it. Python starts from its set's order,
// which its hash seed sets; the Go starts in name order. The two agree wherever a cycle does not
// make a depth hang on that order.
func Chain(slugs []string, deps map[string][]string) int {
	in := map[string]bool{}
	for _, s := range slugs {
		in[s] = true
	}
	memo := map[string]int{}
	var depth func(s string, seen map[string]bool) int
	depth = func(s string, seen map[string]bool) int {
		if d, ok := memo[s]; ok {
			return d
		}
		path := maps.Clone(seen)
		path[s] = true
		deepest := 0
		for _, d := range deps[s] {
			if in[d] && !seen[d] {
				deepest = max(deepest, depth(d, path))
			}
		}
		memo[s] = 1 + deepest
		return memo[s]
	}
	longest := 0
	for _, s := range slices.Sorted(maps.Keys(in)) {
		longest = max(longest, depth(s, map[string]bool{}))
	}
	return longest
}
