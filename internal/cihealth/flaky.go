package cihealth

// flaky.go is flow_ci_health.py's flaky tests: the project's origin (Origin), the runs that may
// hold a flake (Suspects), the tests a red attempt's log names (FailedFiles), one group's flaky
// runs (GroupFiles), and FlakyTests over them, with its rows (FlakyRows) and its last lines
// (SummaryLines). Every gh call goes through Capped, so the flaky tests make FlakyCalls at most and
// stop once gh's hourly rate limit is spent.
//
// Where the Python raises on a run it reads, the Go returns the error text Python's str(e) gives:
// the key in quotes for a run with no databaseId, headSha, workflowName, event, attempt, conclusion
// or createdAt, and "cannot use '<type>' as a dict key (...)" or "... as a set element (...)" for a
// value Python cannot hash. Two sites have no Python raise behind them:
//
//   - A run whose createdAt is not a string stops with "cihealth: a run's createdAt is not a string",
//     where Python compares or slices it. GitHub sends a string, and WindowRuns keeps only those.
//   - The tests one log names are kept in the order the log names them, where Python's set
//     gives them in its hash order, which changes from run to run. That order shows only in the rows
//     of two tests with the same count, day and attempt.
//
// Repos are lowercased with strings.ToLower, where Python's str.lower differs on İ and a final Σ:
// owner and repo names on github.com are ASCII, where the two agree.

import (
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// flakyOriginBound is how long git remote get-url origin may run. The Python sets no bound.
const flakyOriginBound = 30 * time.Second

// flakyOriginURL matches the project's origin on github.com, over https, git@ or ssh: group 1 is its
// repo (owner/name), with any .git and one trailing / taken off.
var flakyOriginURL = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([^/]+/[^/]+?)(?:\.git)?/?$`)

// The members and words the flaky files use.
const (
	flakyFail      = "fail"
	flakyPrefix    = "flaky tests: "
	flakyRunsURL   = "/actions/runs/"
	flakyGitHubURL = "https://github.com/"
	flakyDayLen    = 10
)

// flakyModule is go.mod's module line, whose path may be in double quotes or backquotes and have a
// comment after it: group 1 is the module's path.
var flakyModule = regexp.MustCompile(`(?m)^[ \t]*module[ \t]+["\x60]?([^\s"\x60(]+?)["\x60]?[ \t]*(?://.*)?\r?$`)

// ModulePath is the module path the go.mod in project names, and "" when it names none or there is no
// go.mod there.
func ModulePath(store iface.Store, project string) (string, error) {
	data, err := store.ReadFile(filepath.Join(project, "go.mod"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if m := flakyModule.FindSubmatch(data); m != nil {
		return string(m[1]), nil
	}
	return "", nil
}

// errFlakyCreated is a run whose createdAt is not a string.
var errFlakyCreated = errors.New("cihealth: a run's createdAt is not a string")

// WindowFunc gives the repo's completed runs created in the window (created, gh's syntax), and
// whether that is all of them; nil and false when gh cannot list them. It adds a line to lines for
// what it could not list, and fails with a Stop once the flaky tests may make no more gh calls.
// flow's ci_health section passes WindowRuns.
type WindowFunc func(repo, created string, lines *[]string) ([]pyjson.Object, bool, error)

// FlakyInput is what FlakyTests reads.
type FlakyInput struct {
	// URLs are the window's PRs.
	URLs []string
	// Created is the window as gh's created filter: >=<day> or <day>..<day>.
	Created string
	// Epic is set with --epic: the runs are its PRs' own, and no window is listed.
	Epic bool
	// Repo runs git for Origin, in Project, the project's root (the folder that holds .swarm/), whose
	// go.mod names the module the rows leave out.
	Repo    iface.Repo
	Project string
	// Window lists one repo's runs in the window.
	Window WindowFunc
}

// Origin is the project's origin repo on github.com (owner/name, lowercased) in a list, or none when
// git prints no github.com URL for it, cannot start, or runs past flakyOriginBound. As the Python
// does, it reads what git printed whatever its exit code.
func Origin(repo iface.Repo, project string) []string {
	got, err := repo.Run(iface.GitCall{Dir: project, Bound: flakyOriginBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || got.TimedOut {
		return nil
	}
	m := flakyOriginURL.FindStringSubmatch(strings.TrimFunc(got.Stdout, flakyIsSpace))
	if m == nil {
		return nil
	}
	return []string{strings.ToLower(m[1])}
}

// RepoRun is one run and the repo it ran in.
type RepoRun struct {
	Repo string
	Run  pyjson.Object
}

// FlakyGroup is one repo's runs of one sha, workflow and event, oldest first.
type FlakyGroup struct {
	Repo string
	Runs []pyjson.Object
}

// Suspects is runs by repo, sha, workflow and event, each group oldest first, keeping the groups that
// may hold a flake (a rerun, or a red run beside a green one), newest first.
func Suspects(runs []RepoRun) ([]FlakyGroup, error) {
	var order []string
	groups := map[string]*FlakyGroup{}
	for _, rr := range runs {
		key := []any{rr.Repo}
		for _, k := range [...]string{readsHeadSha, readsWorkflow, readsEvent} {
			v, ok := rr.Run.Get(k)
			if !ok {
				return nil, readsKeyError(k)
			}
			key = append(key, v)
		}
		k, err := readsDictKey(key)
		if err != nil {
			return nil, err
		}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
			groups[k] = &FlakyGroup{Repo: rr.Repo}
		}
		groups[k].Runs = append(groups[k].Runs, rr.Run)
	}
	var maybe []FlakyGroup
	for _, k := range order { // a group is kept, then sorted, as Python's comprehension does
		g := groups[k]
		keep, err := flakyMayFlake(g.Runs)
		if err != nil {
			return nil, err
		}
		if !keep {
			continue
		}
		if err := flakySortOldest(g.Runs); err != nil {
			return nil, err
		}
		maybe = append(maybe, *g)
	}
	slices.SortStableFunc(maybe, func(a, b FlakyGroup) int {
		x, _ := flakyCreated(a.Runs[len(a.Runs)-1]) // flakySortOldest read each
		y, _ := flakyCreated(b.Runs[len(b.Runs)-1])
		return strings.Compare(y, x) // newest first
	})
	return maybe, nil
}

// flakySortOldest sorts runs by createdAt, oldest first, keeping the order of runs created at once.
func flakySortOldest(runs []pyjson.Object) error {
	for _, r := range runs {
		if _, err := flakyCreated(r); err != nil {
			return err
		}
	}
	slices.SortStableFunc(runs, func(a, b pyjson.Object) int {
		x, _ := flakyCreated(a)
		y, _ := flakyCreated(b)
		return strings.Compare(x, y)
	})
	return nil
}

// flakyMayFlake reports whether a group may hold a flake: one of its runs was rerun, or its
// conclusions hold a success and a red one.
func flakyMayFlake(runs []pyjson.Object) (bool, error) {
	for _, r := range runs {
		n, err := readsAttemptCount(r)
		if err != nil {
			return false, err
		}
		if n > 1 {
			return true, nil
		}
	}
	green, red := false, false
	for _, r := range runs {
		c, ok := r.Get(readsConclusion)
		if !ok {
			return false, readsKeyError(readsConclusion)
		}
		isRed, err := Red(c)
		if err != nil {
			return false, err
		}
		green, red = green || c == readsSuccess, red || isRed
	}
	return green && red, nil
}

// flakyCreated is r's createdAt: the key's error when r has none, and errFlakyCreated for one that is
// not a string.
func flakyCreated(r pyjson.Object) (string, error) {
	v, ok := r.Get(readsCreatedAt)
	if !ok {
		return "", readsKeyError(readsCreatedAt)
	}
	s, ok := v.(string)
	if !ok {
		return "", errFlakyCreated
	}
	return s, nil
}

// FlakyFile is one failed test a flaky run's logs name (flakyNames), and the attempt whose log named it
// first.
type FlakyFile struct {
	Name string
	Link string
}

// FlakyRun is one flaky run, filled in as each of its logs is read, so a Stop keeps what was read:
// the tests its logs name, and how many of its logs gh could read.
type FlakyRun struct {
	Run   pyjson.Object
	Files []FlakyFile
	Read  int
}

// FailedFiles is attempt n of run r's URL, and the tests its failed steps' log names (flakyNames), false
// when gh cannot read the log. A red attempt has ended, so its FAIL and --- FAIL: lines are cached
// ({"fail": lines}), never the whole log, and never an empty answer (a log GitHub has not archived
// yet), which is read again next time. A log cached while the tests were bash files holds their lines
// alone, and names nothing. A Stop from Capped comes back as it is.
func (s *State) FailedFiles(repo string, r pyjson.Object, n int) (string, []string, bool, error) {
	v, ok := r.Get(readsIDKey)
	if !ok {
		return "", nil, false, readsKeyError(readsIDKey)
	}
	id, err := readsStr(v)
	if err != nil {
		return "", nil, false, err
	}
	attempt := strconv.Itoa(n)
	var stop error
	fetch := func() any {
		got, err := s.Capped(LogSeconds, report.Text, "run", "view", id, "-R", repo, "--attempt", attempt, "--log-failed")
		stop = err
		return got
	}
	keep := func(log any) (any, error) {
		text, _ := log.(string) // fetch gives a string or nil, and done takes no nil
		var kept []string
		for _, l := range strings.Split(text, "\n") {
			if Failed.MatchString(l) || readsFailedTest.MatchString(l) {
				kept = append(kept, strings.TrimRightFunc(l, flakyIsSpace))
			}
		}
		return pyjson.Object{{Key: flakyFail, Value: strings.Join(kept, "\n")}}, nil
	}
	log, err := s.Cache.Cached(ghcache.Key{Repo: repo, Name: "logs/" + id + "-" + attempt}, fetch, flakyLogDone, keep)
	if stop != nil {
		return "", nil, false, stop
	}
	if err != nil {
		return "", nil, false, err
	}
	link := flakyGitHubURL + repo + flakyRunsURL + id + "/attempts/" + attempt
	if o, isObject := log.(pyjson.Object); isObject {
		log, _ = o.Get(flakyFail)
	}
	text, isText := log.(string)
	if !isText {
		return link, nil, false, nil
	}
	return link, flakyNames(text), true, nil
}

// flakyNames is each test log says failed, once, in the log's order: "<package> <test>" for each
// readsFailedTest line that comes before its package's Failed line in the same job and step, or the
// package alone when there is none (a panic outside a test, or a timeout).
func flakyNames(log string) []string {
	var names []string
	tests := map[string][]string{} // by job and step, those whose package's line is still to come
	for _, l := range strings.Split(log, "\n") {
		job, rest, _ := strings.Cut(l, "\t")
		step, _, _ := strings.Cut(rest, "\t")
		at := job + "\t" + step
		if m := readsFailedTest.FindStringSubmatch(l); m != nil {
			tests[at] = append(tests[at], " "+m[1])
			continue
		}
		m := Failed.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		failed := tests[at]
		if len(failed) == 0 {
			failed = []string{""}
		}
		delete(tests, at)
		for _, t := range failed {
			if n := report.Control.ReplaceAllString(m[1]+t, ""); !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	return names
}

// flakyLogDone reports whether a log is finished: a cached {"fail": <text>}, or a log with more than
// spaces in it.
func flakyLogDone(log any) bool {
	if o, ok := log.(pyjson.Object); ok {
		f, _ := o.Get(flakyFail)
		_, isText := f.(string)
		return isText
	}
	text, ok := log.(string)
	return ok && strings.TrimFunc(text, flakyIsSpace) != ""
}

// GroupFiles adds to out the flaky runs of one Suspects group, as health counts them: each red
// attempt a green one on the same head, workflow and event followed, in that run or a later one. It
// first reads the conclusions of each run that has none yet, through CappedGh, setting them in
// g.Runs. A run whose attempts gh cannot read is left out, and a line names it, as one names each log
// gh cannot read. Each flaky run is in out before its logs are read, so a Stop keeps what was read.
func (s *State) GroupFiles(g FlakyGroup, lines *[]string, out *[]*FlakyRun) error {
	for i, r := range g.Runs {
		if _, has := r.Get(readsConclusions); has {
			continue
		}
		c, err := s.Conclusions(g.Repo, r, s.CappedGh)
		if err != nil {
			return err
		}
		var v any // None, unless gh read them all
		if c != nil {
			v = c
		}
		g.Runs[i] = readsWith(r, readsConclusions, v)
		if c == nil {
			id, _ := r.Get(readsIDKey) // Conclusions read it to fail
			text, _ := readsStr(id)
			*lines = append(*lines, flakyPrefix+"left out "+flakyGitHubURL+g.Repo+flakyRunsURL+text+": "+s.flakyError())
		}
	}
	red, err := flakyRedAttempts(g.Runs)
	if err != nil {
		return err
	}
	for _, ra := range red {
		fr := &FlakyRun{Run: ra.run}
		*out = append(*out, fr)
		for _, n := range ra.attempts {
			link, files, ok, err := s.FailedFiles(g.Repo, ra.run, n)
			if err != nil {
				return err
			}
			if !ok {
				*lines = append(*lines, flakyPrefix+"could not read "+link+": "+s.flakyError())
				continue
			}
			fr.Read++
			for _, f := range files {
				if !slices.ContainsFunc(fr.Files, func(had FlakyFile) bool { return had.Name == f }) {
					fr.Files = append(fr.Files, FlakyFile{Name: f, Link: link})
				}
			}
		}
	}
	return nil
}

// flakyRed is one run and its red attempts that a green one followed.
type flakyRed struct {
	run      pyjson.Object
	attempts []int
}

// flakyRedAttempts tallies the runs whose conclusions gh read, in order, and gives each run with a
// red attempt a green one followed, by its databaseId in the order Tally first names it.
func flakyRedAttempts(runs []pyjson.Object) ([]*flakyRed, error) {
	seen := Seen{}
	var order []*flakyRed
	byID := map[string]*flakyRed{}
	for _, r := range runs {
		if c, _ := r.Get(readsConclusions); c == nil {
			continue
		}
		_, flakes, err := Tally(r, seen)
		if err != nil {
			return nil, err
		}
		for _, flake := range flakes {
			for _, a := range flake {
				k, err := flakyIDKey(a.Run)
				if err != nil {
					return nil, err
				}
				if byID[k] == nil {
					byID[k] = &flakyRed{run: a.Run}
					order = append(order, byID[k])
				}
				byID[k].attempts = append(byID[k].attempts, a.N)
			}
		}
	}
	return order, nil
}

// flakyIDKey is r's databaseId as a Go map key, equal for ids Python takes as equal: the key's error
// when r has none, and Python's text for one it cannot hash.
func flakyIDKey(r pyjson.Object) (string, error) {
	id, ok := r.Get(readsIDKey)
	if !ok {
		return "", readsKeyError(readsIDKey)
	}
	if name, unhashable := readsUnhashable(id); unhashable {
		return "", errors.New("cannot use '" + name + "' as a dict key (unhashable type: '" + name + "')")
	}
	return readsScalarKey(id), nil
}

// flakyError is the gh call that just failed, its control characters dropped.
func (s *State) flakyError() string {
	return report.Control.ReplaceAllString(s.GH.Error, "")
}

// FlakyTests gives, per test go test says failed in a flaky run's red attempts (gh run view
// --log-failed), worst first: its package and name, or the package alone when the log names no test
// (flakyNames), with the project's module path taken off; its flaky runs (a run once per test), the day
// the last one was created and its attempt; and lines for what was read and what was not. A package of
// another module, or of a project whose go.mod cannot be read, keeps its whole path. The runs are those created
// in the window (Created) in the repos of the window's PRs and the project's origin (so main's and
// the lead's PRs' too), or with Epic its PRs' own runs, a run once. A run health read already keeps
// the conclusions health read. At most FlakyCalls gh invocations (Capped): a Stop ends the reads, and
// a line says what was left unread.
func (s *State) FlakyTests(in FlakyInput) ([][]string, []string, error) {
	p := &flakyPass{s: s, in: in, whole: true, runs: flakyRunSet{at: map[string]int{}}}
	err := p.read()
	var stop Stop
	switch {
	case errors.As(err, &stop):
		if err := p.stopped(stop); err != nil {
			return nil, nil, err
		}
	case err != nil:
		return nil, nil, err
	}
	for _, g := range p.groups { // no run's attempts left unread
		for _, r := range g.Runs {
			if c, _ := r.Get(readsConclusions); c == nil {
				p.whole = false
			}
		}
	}
	rows, err := FlakyRows(p.flaky)
	if err != nil {
		return nil, nil, err
	}
	if module, _ := ModulePath(s.Cache.Store, in.Project); module != "" {
		for _, r := range rows {
			r[0] = strings.TrimPrefix(r[0], module+"/")
		}
	}
	return rows, append(p.lines, SummaryLines(len(p.runs.runs), p.flaky, p.whole)...), nil
}

// flakyPass is what one FlakyTests call has read so far.
type flakyPass struct {
	s        *State
	in       FlakyInput
	lines    []string
	runs     flakyRunSet
	groups   []FlakyGroup
	flaky    []*FlakyRun
	done     int      // the groups read in full
	unlisted []string // the repos whose runs are not listed yet
	whole    bool
}

// flakyRunSet is runs by repo and databaseId, in the order each was first added, as Python's dict
// keeps them: adding one again replaces it in its place.
type flakyRunSet struct {
	runs []RepoRun
	at   map[string]int
}

func (rs *flakyRunSet) add(repo string, r pyjson.Object) error {
	id, err := flakyIDKey(r)
	if err != nil {
		return err
	}
	k := strconv.Quote(repo) + "," + id
	if i, ok := rs.at[k]; ok {
		rs.runs[i].Run = r
		return nil
	}
	rs.at[k] = len(rs.runs)
	rs.runs = append(rs.runs, RepoRun{Repo: repo, Run: r})
	return nil
}

// read lists the runs and reads the suspect groups' logs, up to the first error, a Stop included.
func (p *flakyPass) read() error {
	var read []string
	for _, u := range p.in.URLs {
		_, ok, err := p.s.PRRuns(u)
		if err != nil {
			return err
		}
		if ok {
			read = append(read, u)
		}
	}
	known, err := p.s.flakyKnown(read)
	if err != nil {
		return err
	}
	if p.in.Epic {
		err = p.epicRuns(read)
	} else {
		err = p.windowRuns(known)
	}
	if err != nil {
		return err
	}
	if p.groups, err = Suspects(p.runs.runs); err != nil {
		return err
	}
	for _, g := range p.groups {
		if err := p.s.GroupFiles(g, &p.lines, &p.flaky); err != nil {
			return err
		}
		p.done++
	}
	return nil
}

// flakyKnown is the conclusions health read of each run of the PRs in read, by databaseId, a later
// PR's run over an earlier one's.
func (s *State) flakyKnown(read []string) (map[string][]any, error) {
	known := map[string][]any{}
	for _, u := range read {
		runs, _, _ := s.PRRuns(u) // read already, so kept
		for _, r := range runs {
			k, err := flakyIDKey(r)
			if err != nil {
				return nil, err
			}
			c, _ := r.Get(readsConclusions)
			known[k], _ = c.([]any) // PRRuns read them all
		}
	}
	return known, nil
}

// epicRuns adds the runs of the epic's PRs that gh read; a PR it could not read leaves its runs
// unknown, so the read is not whole.
func (p *flakyPass) epicRuns(read []string) error {
	for _, u := range read {
		runs, _, _ := p.s.PRRuns(u)
		for _, r := range runs {
			if err := p.runs.add(GitHub.FindStringSubmatch(u)[1], r); err != nil { // PRRuns matched it
				return err
			}
		}
	}
	p.whole = len(read) == len(p.in.URLs)
	return nil
}

// windowRuns lists the window's runs in each repo of the window's PRs (a PR health could not read
// too) and the origin, then gives each run health read in full the conclusions it read.
func (p *flakyPass) windowRuns(known map[string][]any) error {
	repos := map[string]bool{}
	for _, u := range p.in.URLs {
		m := GitHub.FindStringSubmatch(u)
		if m == nil {
			return errors.New("'NoneType' object has no attribute 'group'")
		}
		repos[strings.ToLower(m[1])] = true
	}
	for _, o := range Origin(p.in.Repo, p.in.Project) {
		repos[o] = true
	}
	for repo := range repos {
		p.unlisted = append(p.unlisted, repo)
	}
	slices.Sort(p.unlisted)
	for len(p.unlisted) > 0 {
		repo := p.unlisted[0]
		got, every, err := p.in.Window(repo, p.in.Created, &p.lines)
		if err != nil {
			return err
		}
		p.whole = p.whole && every
		for _, r := range got {
			if err := p.runs.add(repo, r); err != nil {
				return err
			}
		}
		p.unlisted = p.unlisted[1:]
	}
	for i, rr := range p.runs.runs {
		k, _ := flakyIDKey(rr.Run) // add read it
		attempt, ok := rr.Run.Get(readsAttemptKey)
		if !ok {
			return readsKeyError(readsAttemptKey)
		}
		c, has := known[k]
		if !readsEqual(int64(len(c)), attempt) {
			continue
		}
		if !has { // Python's known[id] for an attempt of 0
			id, _ := rr.Run.Get(readsIDKey)
			text, _ := readsStr(id)
			return errors.New(text)
		}
		p.runs.runs[i].Run = readsWith(rr.Run, readsConclusions, c)
	}
	return nil
}

// stopped notes a Stop: the read is not whole, and a line says what was left, the repos not listed
// and the runs that may be flaky whose groups were not read in full.
func (p *flakyPass) stopped(why Stop) error {
	p.whole = false
	if len(p.groups) == 0 { // a Stop while listing: the groups of the repos listed
		groups, err := Suspects(p.runs.runs)
		if err != nil {
			return err
		}
		p.groups = groups
	}
	var said []string
	if len(p.unlisted) > 0 {
		said = append(said, "the runs of "+strings.Join(p.unlisted, ", ")+" not listed")
	}
	if len(p.groups) > 0 || len(said) == 0 {
		left, all := 0, 0
		for i, g := range p.groups {
			all += len(g.Runs)
			if i >= p.done {
				left += len(g.Runs)
			}
		}
		said = append(said, strconv.Itoa(left)+" of "+strconv.Itoa(all)+" runs that may be flaky not read in full")
	}
	p.lines = append(p.lines, flakyPrefix+"stopped at "+why.Error()+": "+strings.Join(said, "; "))
	return nil
}

// FlakyRows is FlakyTests' rows from GroupFiles' flaky runs: per failed test, its runs, the day the
// last was created and that run's attempt URL, worst first (the most runs, then the latest).
func FlakyRows(flaky []*FlakyRun) ([][]string, error) {
	type seen struct{ created, link string }
	var names []string
	files := map[string][]seen{}
	for _, fr := range flaky {
		for _, f := range fr.Files {
			created, err := flakyCreated(fr.Run)
			if err != nil {
				return nil, err
			}
			if _, ok := files[f.Name]; !ok {
				names = append(names, f.Name)
			}
			files[f.Name] = append(files[f.Name], seen{created, f.Link})
		}
	}
	latest := func(name string) seen {
		return slices.MaxFunc(files[name], func(a, b seen) int {
			if c := strings.Compare(a.created, b.created); c != 0 {
				return c
			}
			return strings.Compare(a.link, b.link)
		})
	}
	slices.SortStableFunc(names, func(a, b string) int { // worst first
		if c := len(files[b]) - len(files[a]); c != 0 {
			return c
		}
		x, y := latest(a), latest(b)
		if c := strings.Compare(y.created, x.created); c != 0 {
			return c
		}
		return strings.Compare(y.link, x.link)
	})
	rows := [][]string{}
	for _, name := range names {
		last := latest(name)
		rows = append(rows, []string{name, strconv.Itoa(len(files[name])), flakyDay(last.created), last.link})
	}
	return rows, nil
}

// flakyDay is the first flakyDayLen characters of a createdAt, as Python's [:10] takes them.
func flakyDay(created string) string {
	r := []rune(created)
	return string(r[:min(len(r), flakyDayLen)])
}

// SummaryLines is a line when none of the runs (each once) was flaky, read whole (no Stop, every
// listing read); and one counting the flaky runs whose logs were read and name no failed package.
func SummaryLines(runs int, flaky []*FlakyRun, whole bool) []string {
	var lines []string
	if whole && len(flaky) == 0 {
		lines = append(lines, flakyPrefix+"none in the "+strconv.Itoa(runs)+" runs read")
	}
	logged, unnamed := 0, 0
	for _, fr := range flaky {
		if fr.Read > 0 {
			logged++
			if len(fr.Files) == 0 {
				unnamed++
			}
		}
	}
	if unnamed > 0 {
		lines = append(lines, flakyPrefix+strconv.Itoa(unnamed)+" of the "+strconv.Itoa(logged)+
			" flaky runs whose failed logs were read have no FAIL <package> <n>s line from go test")
	}
	return lines
}

// flakyIsSpace is Python's str.isspace for one character (readsSpaces' set), where Go's
// unicode.IsSpace leaves out \x1c to \x1f.
func flakyIsSpace(r rune) bool {
	switch {
	case r >= '\t' && r <= '\r', r >= 0x1c && r <= 0x1f, r == ' ', r == 0x85, r == 0xa0, r == 0x1680,
		r >= 0x2000 && r <= 0x200a, r == 0x2028, r == 0x2029, r == 0x202f, r == 0x205f, r == 0x3000:
		return true
	}
	return false
}
