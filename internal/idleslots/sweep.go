package idleslots

// sweep.go is flow_idle_slots.py:205-285 less the ready spans before each build (spans.go's): the
// stories ready on the board now, when a waiting story clashes with a running build, the sweep over
// the window's pieces and the rows it prints. What the board, the events and the builds give comes in
// as values and funcs, so this file reads no file and runs no git.

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

const (
	sweepReadme     = "README"    // the board's stories/README.md, which is no story
	sweepNoDay      = "~"         // the day after every day: only a build with a start can be since
	sweepBacklog    = "--backlog" // the conductor key of the stories with no epic
	sweepAll        = "all"       // the project row's name
	sweepHeldBy     = "held_by"   // the front matter key that holds a story back
	sweepEpicKey    = "epic"      // the front matter key that names a story's epic
	sweepSecsPerMin = 60.0
	sweepHeader     = "epic\tidle_min\tno_conductor_min\tmost_ready"
)

// sweepSpan is a time one story key waited, or one build of it ran, from Start up to End, in epoch
// seconds.
type sweepSpan struct {
	Key        string
	Start, End float64
}

// sweepRun is one run of a conductor, from Start up to End.
type sweepRun struct {
	Start, End float64
}

// sweepBoard is what sweepReady reads the board's stories through.
type sweepBoard struct {
	Names        []string                                      // each stories/*.md file's name less .md, in any order
	Epics        map[string]string                             // key -> its epic, as the rows give it (:205-210)
	Hi           float64                                       // the window's end
	Front        func(name string) (map[string]string, error)  // a story's front matter, under the board state
	Buildable    func(fm map[string]string) (bool, error)      // board.sh's buildable_story
	StatusCommit func(name string) string                      // %ct of the default branch's last commit to its status line, "" with none
	Readied      func(slug string) []float64                   // the times an event or a close readied it
	Closes       func(slug string) []float64                   // the times a close named it
	BuiltSince   func(slug string, t float64, day string) bool // a build of it past t
	Day          func(t float64) (string, error)               // datetime.date.fromtimestamp(t).isoformat()
}

// sweepReady is flow_idle_slots.py:223-236: each story on the board next would build (README is
// none, and glob's *.md lists no name that starts with a dot), not held, readied by an event, a close
// or the last commit to its status line, and with no build since, waits from the latest of those to
// the window's end. It gives those waits in sorted path order, and the epics with each such story's
// own epic over the rows' (the board's own word on it).
func sweepReady(b sweepBoard) ([]sweepSpan, map[string]string, error) {
	epics := maps.Clone(b.Epics)
	if epics == nil {
		epics = map[string]string{}
	}
	var waits []sweepSpan
	for _, name := range sweepSorted(b.Names) {
		fm := map[string]string{}
		if name != sweepReadme {
			var err error
			if fm, err = b.Front(name); err != nil {
				return nil, nil, err
			}
		}
		ok, err := b.Buildable(fm)
		if err != nil {
			return nil, nil, err
		}
		if !ok || fm[sweepHeldBy] != "" {
			continue
		}
		t, ready, err := sweepReadyAt(b, name)
		if err != nil {
			return nil, nil, err
		}
		if !ready {
			continue
		}
		day := sweepNoDay
		if !slices.Contains(b.Closes(name), t) {
			if day, err = b.Day(t); err != nil {
				return nil, nil, err
			}
		}
		if !b.BuiltSince(name, t, day) {
			if fm[sweepEpicKey] != "" || epics[name] == "" {
				epics[name] = fm[sweepEpicKey]
			}
			waits = append(waits, sweepSpan{name, t, b.Hi})
		}
	}
	return waits, epics, nil
}

// sweepSorted is the names that glob's *.md gives, in the order sorted() puts their paths: by the
// name with .md on, so a-b comes before a.
func sweepSorted(names []string) []string {
	var out []string
	for _, n := range names {
		if !strings.HasPrefix(n, ".") {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(x, y string) int { return strings.Compare(x+".md", y+".md") })
	return out
}

// sweepReadyAt is the last time something readied the story: an event, a close that sent it back or
// its status commit. false when nothing did.
func sweepReadyAt(b sweepBoard, name string) (float64, bool, error) {
	times := slices.Clone(b.Readied(name))
	if commit := strings.TrimSpace(b.StatusCommit(name)); commit != "" {
		t, err := strconv.ParseFloat(commit, 64)
		if err != nil {
			return 0, false, fmt.Errorf("could not convert string to float: '%s'", commit)
		}
		times = append(times, t)
	}
	if len(times) == 0 {
		return 0, false, nil
	}
	return slices.Max(times), true, nil
}

// sweepRow is the two columns of one outcomes row that sweepShared reads.
type sweepRow struct {
	Slug, Started string
}

// sweepShared is flow_idle_slots.py:247: the keys of the builds with no session log whose agents.tsv
// name two or more records are (under), as such a build may be any of their stories'.
func sweepShared(rows []sweepRow, under map[string]map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, r := range rows {
		if r.Started == "" && len(under[r.Slug]) > 1 {
			out[r.Slug] = true
		}
	}
	return out
}

// sweepClash is flow_idle_slots.py:237-256: whether a waiting story clashes with a running build,
// each story's touches entries and depends_on read once, when first needed, through Read.
type sweepClash struct {
	Read   func(slug string) ([]touchesrows.Entry, map[string]bool, error) // its touches' entries and depends_on
	Shared map[string]bool                                                 // sweepShared's keys
	Under  map[string]map[string]bool                                      // agent name -> the records it is
	files  map[string][]touchesrows.Entry
	needs  map[string]map[string]bool
	seen   map[[2]string]bool
}

// known is a story's touches entries, read on first use with its depends_on less the empty slug.
func (c *sweepClash) known(s string) ([]touchesrows.Entry, error) {
	if xs, ok := c.files[s]; ok {
		return xs, nil
	}
	xs, deps, err := c.Read(s)
	if err != nil {
		return nil, err
	}
	if c.files == nil {
		c.files, c.needs = map[string][]touchesrows.Entry{}, map[string]map[string]bool{}
	}
	c.files[s], c.needs[s] = xs, map[string]bool{}
	for d := range deps {
		if d != "" {
			c.needs[s][d] = true
		}
	}
	return xs, nil
}

// clashes reports whether waiting story a clashes with running build b: a touches entry of a
// overlaps one of b's (touchesrows.Overlap), and neither depends on the other. A shared build may be
// a's own, when a is one of its stories, and clashes with what any of the others touches; no
// depends_on spares it. Each answer is kept, as lru_cache does.
func (c *sweepClash) clashes(a, b string) (bool, error) {
	key := [2]string{a, b}
	if hit, ok := c.seen[key]; ok {
		return hit, nil
	}
	hit, err := c.judge(a, b)
	if err != nil {
		return false, err
	}
	if c.seen == nil {
		c.seen = map[[2]string]bool{}
	}
	c.seen[key] = hit
	return hit, nil
}

// judge is clashes without its cache.
func (c *sweepClash) judge(a, b string) (bool, error) {
	xs, err := c.known(a)
	if err != nil || a == b {
		return false, err
	}
	if c.Shared[b] {
		if c.Under[b][a] {
			return true, nil
		}
		others := slices.Sorted(maps.Keys(c.Under[b]))
		return c.overlaps(xs, slices.DeleteFunc(others, func(n string) bool { return n == a }))
	}
	hit, err := c.overlaps(xs, []string{b})
	if err != nil || !hit {
		return false, err
	}
	return !c.needs[b][a] && !c.needs[a][b], nil
}

// overlaps reports whether an entry of xs overlaps one of a story of names, reading each story only
// once an entry of xs is there to compare.
func (c *sweepClash) overlaps(xs []touchesrows.Entry, names []string) (bool, error) {
	for _, x := range xs {
		for _, n := range names {
			ys, err := c.known(n)
			if err != nil {
				return false, err
			}
			for _, y := range ys {
				if touchesrows.Overlap(x, y) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// sweepIn is what the sweep reads.
type sweepIn struct {
	Ready   []sweepSpan                     // every wait: before each build and on the board now
	Builds  []sweepSpan                     // every build, in agents.tsv order
	Epics   map[string]string               // key -> its epic, "" for none
	Runs    func(key string) []sweepRun     // an epic's conductor runs, sweepBacklog for no epic
	Clashes func(a, b string) (bool, error) // sweepClash's clashes
	Lo, Hi  float64                         // the window, Lo -Inf with no --since
	Epic    string                          // --epic, "" for every epic
}

// sweepTally is the sweep's sums: seconds idle and with no conductor, and the most stories waiting
// at once, by epic and for the project. The project's are apart, so an epic named all stays an epic.
type sweepTally struct {
	idle, none       map[string]float64
	most             map[string]int
	allIdle, allNone float64
	allMost          int
	measured         map[string]bool // the epics a story waited in, for some minutes
}

// sweepLines is flow_idle_slots.py:258-286: the rows the section prints.
func sweepLines(in sweepIn) ([]string, error) {
	tally, err := sweepSweep(in)
	if err != nil {
		return nil, err
	}
	return sweepRows(tally, in.Epic)
}

// sweepSweep cuts the window at every span's ends, clamped to it, and judges each piece at its
// midpoint. A story waits once in a piece, however many of its spans cover it, and not while its own
// build runs. An epic is idle in a piece when one of its waiting stories clashes with no running
// build and its conductor runs, and has no conductor when no run of it does.
func sweepSweep(in sweepIn) (sweepTally, error) {
	runs := map[string][]sweepRun{}
	for _, s := range in.Ready {
		k := sweepRunKey(in.Epics[s.Key])
		if _, ok := runs[k]; !ok {
			runs[k] = in.Runs(k)
		}
	}
	t := sweepTally{idle: map[string]float64{}, none: map[string]float64{}, most: map[string]int{}, measured: map[string]bool{}}
	points := sweepPoints(in, runs)
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		mid := (a + b) / 2
		running, waiting := sweepAt(in, mid)
		hit := map[string]bool{} // epic -> whether its conductor ran
		for _, s := range waiting {
			blocked, err := sweepBlocked(in, s, running)
			if err != nil {
				return t, err
			}
			if !blocked {
				g := in.Epics[s]
				hit[g] = slices.ContainsFunc(runs[sweepRunKey(g)], func(r sweepRun) bool { return r.Start <= mid && mid < r.End })
			}
		}
		t.add(hit, b-a)
		count := map[string]int{}
		for _, s := range waiting {
			t.measured[in.Epics[s]] = true
			count[in.Epics[s]]++
		}
		for g, n := range count {
			t.most[g] = max(t.most[g], n)
		}
		t.allMost = max(t.allMost, len(waiting))
	}
	return t, nil
}

// sweepRunKey is the conductor key of an epic: the epic, or sweepBacklog for none.
func sweepRunKey(epic string) string {
	if epic == "" {
		return sweepBacklog
	}
	return epic
}

// sweepPoints is every end of a wait, a build and a conductor run, clamped to the window, sorted with
// no repeats.
func sweepPoints(in sweepIn, runs map[string][]sweepRun) []float64 {
	set := map[float64]bool{}
	clamp := func(x float64) { set[min(max(x, in.Lo), in.Hi)] = true }
	for _, s := range slices.Concat(in.Ready, in.Builds) {
		clamp(s.Start)
		clamp(s.End)
	}
	for _, rs := range runs {
		for _, r := range rs {
			clamp(r.Start)
			clamp(r.End)
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// sweepAt is the builds running at mid, and the stories waiting then whose own build is not one,
// each once and sorted.
func sweepAt(in sweepIn, mid float64) (running, waiting []string) {
	for _, b := range in.Builds {
		if b.Start <= mid && mid < b.End {
			running = append(running, b.Key)
		}
	}
	set := map[string]bool{}
	for _, s := range in.Ready {
		if s.Start <= mid && mid < s.End && !slices.Contains(running, s.Key) {
			set[s.Key] = true
		}
	}
	return running, slices.Sorted(maps.Keys(set))
}

// sweepBlocked reports whether waiting story s clashes with any running build.
func sweepBlocked(in sweepIn, s string, running []string) (bool, error) {
	for _, o := range running {
		hit, err := in.Clashes(s, o)
		if err != nil || hit {
			return hit, err
		}
	}
	return false, nil
}

// add counts a piece of secs seconds: idle for each epic hit with its conductor running, no
// conductor for each hit without, and for the project when any epic was.
func (t *sweepTally) add(hit map[string]bool, secs float64) {
	for g, ran := range hit {
		if ran {
			t.idle[g] += secs
		} else {
			t.none[g] += secs
		}
	}
	anyIdle, anyNone := false, false
	for _, ran := range hit {
		anyIdle, anyNone = anyIdle || ran, anyNone || !ran
	}
	if anyIdle {
		t.allIdle += secs
	}
	if anyNone {
		t.allNone += secs
	}
}

// sweepRows is the section's lines: with no story waiting (of --epic's epic, with one), the line
// that says so; else the header, then each epic's row in name order and the all row, or --epic's
// row alone. Minutes are rounded half to even.
func sweepRows(t sweepTally, epic string) ([]string, error) {
	if epic != "" && !t.measured[epic] || len(t.measured) == 0 {
		of := ""
		if epic != "" {
			of = " of epic " + epic
		}
		return []string{"no story" + of + " was ready in the window"}, nil
	}
	lines := []string{sweepHeader}
	add := func(name string, idle, none float64, most int) error {
		i, err := pyfmt.Round(idle / sweepSecsPerMin)
		if err != nil {
			return err
		}
		n, err := pyfmt.Round(none / sweepSecsPerMin)
		if err != nil {
			return err
		}
		lines = append(lines, strings.Join([]string{name, strconv.Itoa(i), strconv.Itoa(n), strconv.Itoa(most)}, "\t"))
		return nil
	}
	if epic != "" {
		return lines, add(epic, t.idle[epic], t.none[epic], t.most[epic])
	}
	for _, g := range slices.Sorted(maps.Keys(t.measured)) {
		if g == "" {
			continue
		}
		if err := add(g, t.idle[g], t.none[g], t.most[g]); err != nil {
			return nil, err
		}
	}
	return lines, add(sweepAll, t.allIdle, t.allNone, t.allMost)
}
