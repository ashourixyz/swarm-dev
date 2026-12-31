// Package cihealth is what flow's ci_health section (internal/sections/flow_ci_health.go) runs, ported
// from bin/lib/flow_ci_health.py: one TSV row for the project over the PRs of the outcomes rows dated
// in the window. gh's REST API (not GraphQL, whose
// hourly limit a swarm spends first) gives each PR's branch and commits and its branch's workflow
// runs; a run counts when its head is one of the PR's commits. Then per repo, the CI time of these
// PRs and of the window's length before it, and last, the tests that failed on a head before
// it went green (the flaky tests).
//
// reads.go holds the PR reads (HeadRuns and PRRuns), each run's attempts (Conclusions and
// Attempts), Tally, the gh cap the flaky tests read under (Capped and Stop), and the one State a
// run shares. The window, time and flaky files are built beside it, so each file's unexported
// package-level names start with that file's word.
//
// Where flow_ci_health.py raises, the Go returns an error whose text is Python's str(e) of what it
// raises, as python3 3.14 words it, so the section can print `error: ci_health: <text>` as flow
// prints it for the .py. The sites:
//
//   - HeadRuns, a URL GitHub does not match: 'NoneType' object has no attribute 'groups'.
//   - HeadRuns, a PR whose head or base, or a commit whose commit, is neither empty nor an object:
//     '<type>' object has no attribute 'get'.
//   - Conclusions, a run with no attempt, conclusion, or (past its first attempt) databaseId: the
//     key in quotes, as KeyError gives it.
//   - Conclusions, an attempt that is not an int: '<type>' object cannot be interpreted as an
//     integer.
//   - Tally, a run with no headSha, workflowName, event or conclusions: the key in quotes.
//   - Tally, conclusions that are not a list: '<type>' object is not iterable.
//   - Tally and Red, a conclusion that is a list or an object: cannot use '<type>' as a set element
//     (unhashable type: '<type>'); and a head, workflow or event that is one: cannot use 'tuple' as
//     a dict key (unhashable type: '<type>').
//
// Two errors have no Python raise behind them, since Python writes the value with str() where the
// Go stops: ghcache.ErrUnkeyable for a PR whose updated_at is a list or an object, and "cihealth: a
// run's databaseId is a list or an object" for a run whose id is one. GitHub sends neither.
package cihealth

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// GHSeconds is how long one of the section's gh calls may run (GH_SECONDS).
const GHSeconds = 10

// FlakyCalls is the most gh invocations the flaky tests make (FLAKY_CALLS): listings, earlier
// attempts and logs. They are not REST requests: a listing pages up to 10, a log download is
// several, and report.GH tries a 5xx up to 3 times.
const FlakyCalls = 100

// LogSeconds is how long gh run view --log-failed may run, as it downloads the attempt's whole log
// (LOG_SECONDS).
const LogSeconds = 60

// RelistDays is how many days before the newest cached day the run listing lists again
// (RELIST_DAYS).
const RelistDays = 3

// RunDays is how many days of runs the run listing keeps, by the day each was created (RUN_DAYS).
const RunDays = 90

// RunFields are the fields gh run list is asked for (RUN_FIELDS).
const RunFields = "databaseId,headSha,workflowName,event,status,conclusion,attempt,createdAt,startedAt,updatedAt"

// readsDigit is Python's \d: any decimal digit (category Nd), where Go's \d is 0 to 9 alone.
const readsDigit = `\p{Nd}`

// readsSpaces is Python's \s inside a class: every character str.isspace is true of, where Go's \s
// leaves out \v, \x1c to \x1f and every space past ASCII.
const readsSpaces = `\t\n\v\f\r\x1c-\x1f \x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`

// readsLogPrefix is what gh run view --log-failed puts before each line: "<job>\t<step>\t<timestamp> ".
const readsLogPrefix = `(?m)^[^\t\n]*\t[^\t\n]*\t\x{feff}?` +
	readsDigit + `{4}-` + readsDigit + readsDigit + `-` + readsDigit + readsDigit + `T[` + readsDigit + `:.]+Z `

// Failed matches go test's line for a package whose tests failed or ran out of time
// (FAIL\t<package>\t<n>s), whole and right after readsLogPrefix, so a test's own output that quotes,
// indents or diffs one does not count, and neither does a package that did not build or set up
// (FAIL\t<package> [build failed]), which is no flake. Group 1 is the package's import path.
var Failed = regexp.MustCompile(readsLogPrefix +
	`FAIL\t([^` + readsSpaces + `]+)\t[0-9.]+s[` + readsSpaces + `]*$`)

// readsFailedTest matches go test's line for a top-level test that failed (--- FAIL: <test> (<n>s)),
// whole and right after readsLogPrefix: a subtest's is indented, so it does not count. Group 1 is the
// test.
var readsFailedTest = regexp.MustCompile(readsLogPrefix +
	`--- FAIL: ([^` + readsSpaces + `]+) \([0-9.]+s\)[` + readsSpaces + `]*$`)

// GitHub matches a github.com PR URL from its start: group 1 is its repo (owner/name), group 2 its
// number (GITHUB).
var GitHub = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/pull/(` + readsDigit + `+)`)

// readsRed are the conclusions that count as red: never cancelled or skipped (RED).
var readsRed = map[string]bool{"failure": true, "timed_out": true, "startup_failure": true}

// The run and attempt members the reads use.
const (
	readsHeadSha     = "headSha"
	readsWorkflow    = "workflowName"
	readsEvent       = "event"
	readsStatus      = "status"
	readsCompleted   = "completed"
	readsConclusion  = "conclusion"
	readsConclusions = "conclusions"
	readsAttemptKey  = "attempt"
	readsIDKey       = "databaseId"
	readsCreatedAt   = "createdAt"
	readsSuccess     = "success"
)

// Red reports whether conclusion c counts as red (c in RED), failing as Python's set lookup does for
// a list or an object.
func Red(c any) (bool, error) {
	if s, ok := c.(string); ok {
		return readsRed[s], nil
	}
	if name, unhashable := readsUnhashable(c); unhashable {
		return false, errors.New("cannot use '" + name + "' as a set element (unhashable type: '" + name + "')")
	}
	return false, nil
}

// Reader runs gh with args under GHSeconds and gives its JSON, nil when gh fails: health's gh
// (State.Gh), or the flaky tests' capped one (State.CappedGh), which can fail with a Stop.
type Reader func(args ...string) (any, error)

// State is what one ci_health run shares, as flow_ci_health.py's module keeps it: the gh every
// call goes through, the gh cache, WHY, the flaky tests' gh invocations so far (FLAKY_SPENT), and
// what HeadRuns and PRRuns read of each PR.
type State struct {
	// GH runs every gh call, holding its last error and the spent hourly limit.
	GH *report.GH
	// Cache keeps the finished records.
	Cache ghcache.Cache
	// Why is WHY: for each PR gh could not read, the error that dropped it.
	Why   map[string]string
	spent int
	heads map[string]*Head
	prs   map[string]readsPRs
}

// readsPRs is what PRRuns read of one PR: its runs, and false where Python's pr_runs gives None.
type readsPRs struct {
	runs []pyjson.Object
	ok   bool
}

// NewState is a run's State over gh and store, with nothing read yet.
func NewState(gh *report.GH, store iface.Store) *State {
	return &State{GH: gh, Cache: ghcache.Cache{Store: store}, Why: map[string]string{},
		heads: map[string]*Head{}, prs: map[string]readsPRs{}}
}

// Gh is the section's gh as a Reader: gh with GHSeconds, its answer read as JSON. It never fails.
func (s *State) Gh(args ...string) (any, error) {
	return s.GH.Call(GHSeconds, report.JSON, args...), nil
}

// Stop is a gh call the flaky tests may not make: they spent FlakyCalls, or gh's hourly rate limit
// is spent. Its text says which.
type Stop struct {
	Why string
}

func (e Stop) Error() string { return e.Why }

// Capped is gh for the flaky tests, under seconds and read as parse says: at most FlakyCalls
// invocations, and none once gh's hourly rate limit is spent. It gives a Stop in place of a call
// past either, and in place of the answer of the call that spent the limit.
func (s *State) Capped(seconds int, parse report.Parse, args ...string) (any, error) {
	if s.GH.Limit == "" && s.spent < FlakyCalls {
		s.spent++
		got := s.GH.Call(seconds, parse, args...)
		if s.GH.Limit == "" {
			return got, nil
		}
	}
	if s.GH.Limit != "" {
		return nil, Stop{"gh's rate limit (" + report.Control.ReplaceAllString(s.GH.Limit, "") + ")"}
	}
	return nil, Stop{"its cap of " + strconv.Itoa(FlakyCalls) + " gh invocations"}
}

// CappedGh is Capped as a Reader: under GHSeconds, read as JSON.
func (s *State) CappedGh(args ...string) (any, error) {
	return s.Capped(GHSeconds, report.JSON, args...)
}

// Drop notes in Why why gh could not read url's PR: why, or with why "" the gh call that just
// failed, its control characters dropped.
func (s *State) Drop(url, why string) {
	if why == "" {
		why = s.GH.Error
	}
	s.Why[url] = report.Control.ReplaceAllString(why, "")
}

// Head is one PR's newest commit (the last of its commits, as gh gave its sha) and its completed
// runs on its own commits, as gh listed them.
type Head struct {
	Newest any
	Runs   []pyjson.Object
}

// HeadRuns is the PR's Head, or nil when gh cannot read it or answers without a branch or commits,
// which Drop notes. It reads each PR once per State; a read that fails with an error is read again.
func (s *State) HeadRuns(url string) (*Head, error) {
	if h, ok := s.heads[url]; ok {
		return h, nil
	}
	h, err := s.readsHead(url)
	if err == nil {
		s.heads[url] = h
	}
	return h, err
}

func (s *State) readsHead(url string) (*Head, error) {
	m := GitHub.FindStringSubmatch(url)
	if m == nil {
		return nil, errors.New("'NoneType' object has no attribute 'groups'")
	}
	repo, n := m[1], m[2]
	var answer any // gh's last answer, for the error a record's keep step fails with
	gh := func(args ...string) any {
		answer = s.GH.Call(GHSeconds, report.JSON, args...)
		return answer
	}
	pr, err := s.Cache.Pull(repo, n, gh)
	if err != nil {
		return nil, readsKeepError(err, readsPullObjects(answer), "head", "base")
	}
	branch, err := readsGetOr(pr, "head", "ref")
	if err != nil {
		return nil, err
	}
	if b, ok := branch.(string); !ok || b == "" {
		s.Drop(url, readsUnless(pr == nil, "gh api repos/"+repo+"/pulls/"+n+": no branch"))
		return nil, nil
	}
	pages, err := s.Cache.Commits(repo, n, pr, gh)
	if err != nil {
		return nil, readsKeepError(err, readsCommitObjects(answer), "commit")
	}
	shas := readsShas(pages)
	if len(shas) == 0 {
		s.Drop(url, readsUnless(pages == nil, "gh api repos/"+repo+"/pulls/"+n+"/commits: no commits"))
		return nil, nil
	}
	runs, err := s.readsRuns(repo, n, branch.(string), pr, shas)
	if err != nil {
		return nil, err
	}
	list, ok := runs.([]any)
	if !ok {
		s.Drop(url, "")
		return nil, nil
	}
	h := &Head{Newest: shas[len(shas)-1], Runs: []pyjson.Object{}}
	for _, r := range readsMine(list, shas) {
		if readsIsCompleted(r) {
			h.Runs = append(h.Runs, r)
		}
	}
	return h, nil
}

// readsRuns is the runs gh lists on the PR's branch, as the cache holds them under the PR's key: kept
// (those on its own commits) once the PR is closed, gh lists some on its commits and none of them is
// still running, since none listed may be runs not registered yet, or cut by --limit. It then
// forgets the runs kept under the PR's older keys. A rerun of a closed PR's run after that is not
// seen; flow --no-cache reads it.
func (s *State) readsRuns(repo, n, branch string, pr any, shas []any) (any, error) {
	at, err := ghcache.AsOf(n, pr)
	if err != nil {
		return nil, err
	}
	fetch := func() any {
		return s.GH.Call(GHSeconds, report.JSON, "run", "list", "-R", repo, "--branch", branch, "--limit", "200", "--json", RunFields)
	}
	done := func(v any) bool {
		list, ok := v.([]any)
		if !ghcache.Closed(pr) || !ok {
			return false
		}
		mine := readsMine(list, shas)
		for _, r := range mine {
			if !readsIsCompleted(r) {
				return false
			}
		}
		return len(mine) > 0
	}
	keep := func(v any) (any, error) {
		kept := []any{}
		for _, r := range readsMine(v.([]any), shas) { // done said it is a list
			kept = append(kept, r)
		}
		return kept, nil
	}
	runs, err := s.Cache.Cached(ghcache.Key{Repo: repo, Name: "runs/" + at}, fetch, done, keep)
	if err != nil {
		return nil, err
	}
	s.Cache.Forget(repo, "runs", n, pr)
	return runs, nil
}

// PRRuns is HeadRuns' runs, each with its conclusions (Attempts, through Gh), and false when gh
// cannot read them, which Drop notes. It reads each PR once per State; a read that fails with an
// error is read again.
func (s *State) PRRuns(url string) ([]pyjson.Object, bool, error) {
	if got, ok := s.prs[url]; ok {
		return got.runs, got.ok, nil
	}
	runs, ok, err := s.readsPRRuns(url)
	if err == nil {
		s.prs[url] = readsPRs{runs, ok}
	}
	return runs, ok, err
}

func (s *State) readsPRRuns(url string) ([]pyjson.Object, bool, error) {
	h, err := s.HeadRuns(url)
	if err != nil || h == nil {
		return nil, false, err
	}
	ok, err := s.Attempts(GitHub.FindStringSubmatch(url)[1], h.Runs) // HeadRuns matched it
	if err != nil {
		return nil, false, err
	}
	if !ok {
		s.Drop(url, "")
		return nil, false, nil
	}
	return h.Runs, true, nil
}

// Conclusions is run r's conclusions, first attempt first, read through read, or nil when gh cannot
// read one. gh lists a rerun's last attempt alone, so the earlier ones come from
// /attempts/<n>; an earlier attempt has ended, so its conclusion is cached once gh gives one. A Stop
// from read comes back as it is, never as an attempt gh could not read.
func (s *State) Conclusions(repo string, r pyjson.Object, read Reader) ([]any, error) {
	attempts, err := readsAttemptCount(r)
	if err != nil {
		return nil, err
	}
	var earlier []any
	for n := int64(1); n < attempts; n++ {
		id, ok := r.Get(readsIDKey)
		if !ok {
			return nil, readsKeyError(readsIDKey)
		}
		idText, err := readsStr(id)
		if err != nil {
			return nil, err
		}
		got, err := s.readsAttempt(repo, idText, strconv.FormatInt(n, 10), read)
		if err != nil || got == nil {
			return nil, err
		}
		earlier = append(earlier, got)
	}
	last, ok := r.Get(readsConclusion)
	if !ok {
		return nil, readsKeyError(readsConclusion)
	}
	out := make([]any, 0, len(earlier)+1)
	for _, a := range earlier {
		o, _ := a.(pyjson.Object)
		c, _ := o.Get(readsConclusion) // nil for an answer that is no object
		out = append(out, c)
	}
	return append(out, last), nil
}

// readsAttempt is attempt n of run id, as the cache holds it once it has a conclusion, else as read
// answers it, or read's error.
func (s *State) readsAttempt(repo, id, n string, read Reader) (any, error) {
	var stop error
	fetch := func() any {
		got, err := read("api", "repos/"+repo+"/actions/runs/"+id+"/attempts/"+n)
		stop = err
		return got
	}
	done := func(a any) bool {
		o, ok := a.(pyjson.Object)
		c, _ := o.Get(readsConclusion)
		return ok && c != nil
	}
	keep := func(a any) (any, error) {
		c, _ := a.(pyjson.Object).Get(readsConclusion) // done said it has one
		return pyjson.Object{{Key: readsConclusion, Value: c}}, nil
	}
	got, err := s.Cache.Cached(ghcache.Key{Repo: repo, Name: "attempts/" + id + "-" + n}, fetch, done, keep)
	if stop != nil {
		return nil, stop
	}
	return got, err
}

// Attempts sets each run's conclusions (Conclusions, through Gh) in place, in order, and reports
// false once gh cannot read one, which then holds nil and the runs after it none.
func (s *State) Attempts(repo string, runs []pyjson.Object) (bool, error) {
	for i := range runs {
		c, err := s.Conclusions(repo, runs[i], s.Gh)
		if err != nil {
			return false, err
		}
		var v any // None, unless gh read them all
		if c != nil {
			v = c
		}
		runs[i] = readsWith(runs[i], readsConclusions, v)
		if c == nil {
			return false, nil
		}
	}
	return true, nil
}

// Attempt is one red attempt: its run, and its number, the first 1.
type Attempt struct {
	Run pyjson.Object
	N   int
}

// Seen is Tally's red attempts no green one has followed yet, per (sha, workflow, event).
type Seen map[string][]Attempt

// Tally is run r's red attempts, and its flakes: each the red attempts of its sha, workflow and
// event that a green attempt of r followed, in this run or in one tallied before it into seen.
func Tally(r pyjson.Object, seen Seen) (int, [][]Attempt, error) {
	var key [3]any
	for i, k := range [...]string{readsHeadSha, readsWorkflow, readsEvent} {
		v, ok := r.Get(k)
		if !ok {
			return 0, nil, readsKeyError(k)
		}
		key[i] = v
	}
	cs, err := readsIter(r)
	if err != nil {
		return 0, nil, err
	}
	red, flakes := 0, [][]Attempt(nil)
	for i, c := range cs {
		if c == readsSuccess {
			k, err := readsDictKey(key[:])
			if err != nil {
				return 0, nil, err
			}
			if got, ok := seen[k]; ok {
				flakes = append(flakes, got)
				delete(seen, k)
				continue
			}
		}
		isRed, err := Red(c)
		if err != nil {
			return 0, nil, err
		}
		if isRed {
			k, err := readsDictKey(key[:])
			if err != nil {
				return 0, nil, err
			}
			seen[k] = append(seen[k], Attempt{Run: r, N: i + 1})
			red++
		}
	}
	return red, flakes, nil
}

// CachedRun reports whether a cached run has what the run listing gives each run; a listing's cache
// with one that has not is rebuilt.
func CachedRun(r any) bool {
	o, ok := r.(pyjson.Object)
	if !ok {
		return false
	}
	for _, k := range [...]string{readsHeadSha, readsWorkflow, readsEvent, readsConclusion} {
		if _, has := o.Get(k); !has {
			return false
		}
	}
	created, _ := o.Get(readsCreatedAt)
	id, _ := o.Get(readsIDKey)
	attempt, _ := o.Get(readsAttemptKey)
	_, isText := created.(string)
	return isText && readsIsInt(id) && readsIsInt(attempt)
}

// readsUnless is why, or "" when failed says the gh call that just failed is why.
func readsUnless(failed bool, why string) string {
	if failed {
		return ""
	}
	return why
}

// readsMine is the runs in list that are objects whose headSha is one of shas.
func readsMine(list []any, shas []any) []pyjson.Object {
	var mine []pyjson.Object
	for _, v := range list {
		r, ok := v.(pyjson.Object)
		if !ok {
			continue
		}
		sha, _ := r.Get(readsHeadSha)
		for _, s := range shas {
			if readsEqual(sha, s) {
				mine = append(mine, r)
				break
			}
		}
	}
	return mine
}

func readsIsCompleted(r pyjson.Object) bool {
	st, _ := r.Get(readsStatus)
	return st == readsCompleted
}

// readsShas is the sha of each commit that is an object, on each page that is a list, as gh slurps
// them; none when pages is no list. A commit with no sha gives nil.
func readsShas(pages any) []any {
	list, _ := pages.([]any)
	var shas []any
	for _, page := range list {
		commits, _ := page.([]any)
		for _, c := range commits {
			if o, ok := c.(pyjson.Object); ok {
				sha, _ := o.Get("sha")
				shas = append(shas, sha)
			}
		}
	}
	return shas
}

// readsGetOr is Python's (v.get(member) or {}).get(key) for an object v, nil for anything else: an
// error when member is neither empty nor an object.
func readsGetOr(v any, member, key string) (any, error) {
	o, ok := v.(pyjson.Object)
	if !ok {
		return nil, nil
	}
	inner, _ := o.Get(member)
	if !readsTruthy(inner) {
		return nil, nil
	}
	io, ok := inner.(pyjson.Object)
	if !ok {
		return nil, readsNoGet(inner)
	}
	got, _ := io.Get(key)
	return got, nil
}

// readsNoGet is the AttributeError Python raises for v.get on a v that is no dict.
func readsNoGet(v any) error {
	return errors.New("'" + readsTypeName(v) + "' object has no attribute 'get'")
}

// readsKeepError is err with Python's text when it is ghcache.ErrNotObject: the first member named
// in members, in the objects keep went through in order, that is neither empty nor an object.
func readsKeepError(err error, objects []pyjson.Object, members ...string) error {
	if !errors.Is(err, ghcache.ErrNotObject) {
		return err
	}
	for _, o := range objects {
		for _, m := range members {
			if v, _ := o.Get(m); readsTruthy(v) {
				if _, ok := v.(pyjson.Object); !ok {
					return readsNoGet(v)
				}
			}
		}
	}
	return err
}

// readsPullObjects is the PR gh answered, when it is an object.
func readsPullObjects(answer any) []pyjson.Object {
	if o, ok := answer.(pyjson.Object); ok {
		return []pyjson.Object{o}
	}
	return nil
}

// readsCommitObjects is each commit that is an object, on each page that is a list, in order.
func readsCommitObjects(answer any) []pyjson.Object {
	var out []pyjson.Object
	pages, _ := answer.([]any)
	for _, page := range pages {
		commits, _ := page.([]any)
		for _, c := range commits {
			if o, ok := c.(pyjson.Object); ok {
				out = append(out, o)
			}
		}
	}
	return out
}

// readsKeyError is the text of Python's KeyError for a missing key: the key in quotes.
func readsKeyError(key string) error {
	return errors.New("'" + key + "'")
}

// readsAttemptCount is r's attempt as Python's range reads it: a bool as 0 or 1, and an int past
// int64 at the edge of int64, which no loop reaches; an error for a missing attempt or one that is
// not an int.
func readsAttemptCount(r pyjson.Object) (int64, error) {
	v, ok := r.Get(readsAttemptKey)
	if !ok {
		return 0, readsKeyError(readsAttemptKey)
	}
	switch x := v.(type) {
	case int64:
		return x, nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case pyjson.BigInt:
		if strings.HasPrefix(string(x), "-") {
			return math.MinInt64, nil
		}
		return math.MaxInt64, nil
	}
	return 0, errors.New("'" + readsTypeName(v) + "' object cannot be interpreted as an integer")
}

// readsIter is r's conclusions as Python's enumerate goes through them: a list's items, a str's
// characters, an object's keys; an error for none, or for a value Python cannot iterate.
func readsIter(r pyjson.Object) ([]any, error) {
	v, ok := r.Get(readsConclusions)
	if !ok {
		return nil, readsKeyError(readsConclusions)
	}
	switch x := v.(type) {
	case []any:
		return x, nil
	case string:
		var out []any
		for _, c := range x {
			out = append(out, string(c))
		}
		return out, nil
	case pyjson.Object:
		var out []any
		for _, m := range x {
			out = append(out, m.Key)
		}
		return out, nil
	}
	return nil, errors.New("'" + readsTypeName(v) + "' object is not iterable")
}

// readsDictKey is the (sha, workflow, event) tuple as a Go map key: equal for values Python takes as
// equal (1, 1.0 and True; every NaN, as json.loads gives one NaN object), and an error where
// Python's hash of the tuple fails, at its first list or object.
func readsDictKey(vals []any) (string, error) {
	var b strings.Builder
	for _, v := range vals {
		if name, unhashable := readsUnhashable(v); unhashable {
			return "", errors.New("cannot use 'tuple' as a dict key (unhashable type: '" + name + "')")
		}
		b.WriteString(readsScalarKey(v))
		b.WriteByte(',')
	}
	return b.String(), nil
}

// readsScalarKey is a scalar's key: one per value Python's == takes as one.
func readsScalarKey(v any) string {
	if s, ok := v.(string); ok {
		return "s" + strconv.Quote(s)
	}
	if n, ok := readsNumber(v); ok {
		return "n" + n
	}
	return "none"
}

// readsNumber is a number's exact value as text, equal for an int, a float and a bool that Python
// takes as equal; false for a value that is no number. A whole float is its exact digits, as
// strconv writes a float exactly once it is given a precision.
func readsNumber(v any) (string, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return "1", true
		}
		return "0", true
	case int64:
		return strconv.FormatInt(x, 10), true
	case pyjson.BigInt:
		return string(x), true
	case float64:
		switch {
		case math.IsNaN(x):
			return "nan", true
		case x == 0:
			return "0", true // -0.0 too
		case x == math.Trunc(x) && !math.IsInf(x, 0):
			return strconv.FormatFloat(x, 'f', 0, 64), true // its exact digits, as an int's
		}
		return "f" + strconv.FormatFloat(x, 'g', -1, 64), true // equal to no int
	}
	return "", false
}

// readsEqual is Python's a == b over values pyjson decodes, every NaN equal to itself, as json.loads
// gives one NaN object and == takes an object as equal to itself.
func readsEqual(a, b any) bool {
	if na, ok := readsNumber(a); ok {
		nb, isNum := readsNumber(b)
		return isNum && na == nb
	}
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !readsEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	case pyjson.Object:
		y, ok := b.(pyjson.Object)
		if !ok || len(x) != len(y) {
			return false
		}
		for _, m := range x {
			if w, has := y.Get(m.Key); !has || !readsEqual(m.Value, w) {
				return false
			}
		}
		return true
	}
	return false
}

// readsUnhashable is the name of v's type when Python cannot hash it: a list or a dict.
func readsUnhashable(v any) (string, bool) {
	switch v.(type) {
	case []any, pyjson.Object:
		return readsTypeName(v), true
	}
	return "", false
}

// readsTypeName is the name Python's errors give the type of v, a value pyjson decodes.
func readsTypeName(v any) string {
	switch v.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case int64, pyjson.BigInt:
		return "int"
	case float64:
		return "float"
	case string:
		return "str"
	case []any:
		return "list"
	case pyjson.Object:
		return "dict"
	}
	return "object"
}

// readsTruthy is Python's bool() of a value pyjson decodes.
func readsTruthy(v any) bool {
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
	return true // a BigInt, past int64, is never zero
}

// readsIsInt is Python's isinstance(v, int): an int of any size, or a bool.
func readsIsInt(v any) bool {
	switch v.(type) {
	case int64, pyjson.BigInt, bool:
		return true
	}
	return false
}

// readsStr is Python's str() of a run id in an f-string, and an error for a list or an object, which
// Python writes into the attempt's call and cache name as its repr; GitHub's ids are ints.
func readsStr(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case pyjson.BigInt:
		return string(x), nil
	case bool:
		if x {
			return "True", nil
		}
		return "False", nil
	case nil:
		return "None", nil
	case float64:
		return readsFloat(x), nil
	}
	return "", errors.New("cihealth: a run's databaseId is a list or an object")
}

// The decimal exponents between which Python's repr of a float writes no exponent.
const (
	readsMinPlainExp = -4
	readsMaxPlainExp = 16
)

// readsFloat is Python's repr of f: its shortest digits, with an exponent of at least two digits
// when that exponent is below -4 or 16 or more, else plainly with at least one decimal.
func readsFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	sci := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(sci[strings.LastIndexByte(sci, 'e')+1:])
	if exp < readsMinPlainExp || exp >= readsMaxPlainExp {
		return sci
	}
	plain := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(plain, ".") {
		plain += ".0"
	}
	return plain
}

// readsWith is o with key's value v: in key's place when o has it, else last, as Python's
// r[key] = v sets it. o itself is left as it was.
func readsWith(o pyjson.Object, key string, v any) pyjson.Object {
	out := make(pyjson.Object, len(o), len(o)+1)
	copy(out, o)
	for i := range out {
		if out[i].Key == key {
			out[i].Value = v
			return out
		}
	}
	return append(out, pyjson.Member{Key: key, Value: v})
}
