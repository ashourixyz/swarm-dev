package cihealth

// time.go holds flow_ci_health.py's secs, windowed, health, ci_time, summary and trend, and the
// lines its main block prints from the health row through the CI time table: Secs, Outcomes
// (Windowed and Before), Health and HealthLines, CITime, Summary, and Trend and TrendLines.
//
// Three errors here have no Python raise behind them, where GitHub sends neither value:
//   - Health, two or more runs of a PR where one's createdAt is not a string: Python sorts numbers
//     and fails on the rest, where the Go stops.
//   - CITime, a run whose attempt is a list or an object: Python writes its repr into the jobs
//     call and its cache name, where the Go stops.
//   - CITime, a run whose databaseId is one: reads.go's readsStr error.

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/ghcache"
	"github.com/redscaresu/swarm-dev/internal/pyfmt"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// The outcomes columns, run members and job members these read.
const (
	timePRKey       = "pr"
	timeDateKey     = "date"
	timeEpicKey     = "epic"
	timeUpdatedAt   = "updatedAt"
	timeStartedAt   = "startedAt"
	timeJobsKey     = "jobs"
	timeJobName     = "name"
	timeJobAttempt  = "run_attempt"
	timeJobStarted  = "started_at"
	timeJobComplete = "completed_at"
	timeSecsPerMin  = 60
	timeSecsPerDay  = 24 * 60 * 60
)

// timeJobKeys are the members of each job the jobs listing's cache keeps, in this order.
var timeJobKeys = [...]string{timeJobName, timeJobAttempt, timeJobStarted, timeJobComplete}

// The lines main prints.
const (
	timeHealthHeader = "prs\theads\tci_min_median\tred_runs_per_pr\tflakes"
	timeTrendHeader  = "repo\tprs\tci_min_median\tslowest_job\tslowest_job_min_median\tprev_prs\tprev_ci_min_median" +
		"\tprev_slowest_job\tprev_slowest_job_min_median\tci_min_change"
	timeDateRange = "date value out of range" // Python's OverflowError for a date outside years 1..9999
	timeISODate   = "2006-01-02"
)

// Secs is secs(t): t, a time GitHub writes, in epoch seconds; false when t is no string or does not
// parse. Every error t.timestamp() can give is a ValueError, which secs catches.
func Secs(t any) (float64, bool) {
	s, ok := t.(string)
	if !ok {
		return 0, false
	}
	d, ok := pyfmt.FromISO(s)
	if !ok {
		return 0, false
	}
	at, err := pyfmt.Timestamp(d)
	return at, err == nil
}

// Outcomes is what windowed reads: the outcomes rows, each by its column names, and --epic's slug,
// "" for every epic.
type Outcomes struct {
	Rows []map[string]string
	Epic string
}

// Windowed is windowed(start, end): the github.com PRs of the rows dated start to end (with an
// epic, its own), one per report.PRKey, the last row's URL for a key, sorted. One off github.com
// (Enterprise, or written by hand) is left out, as gh run list needs its repo. A row with no pr,
// or no date or epic where Python reads one, fails with Python's KeyError text.
func (o Outcomes) Windowed(start, end string) ([]string, error) {
	at := map[string]int{} // a PR key's place in prs
	var prs []string
	for _, r := range o.Rows {
		pr, ok := r[timePRKey]
		if !ok {
			return nil, readsKeyError(timePRKey)
		}
		if !GitHub.MatchString(pr) {
			continue
		}
		date, ok := r[timeDateKey]
		if !ok {
			return nil, readsKeyError(timeDateKey)
		}
		if start > date || date > end {
			continue
		}
		if o.Epic != "" {
			epic, ok := r[timeEpicKey]
			if !ok {
				return nil, readsKeyError(timeEpicKey)
			}
			if epic != o.Epic {
				continue
			}
		}
		k := report.PRKey(pr)
		if i, seen := at[k]; seen {
			prs[i] = pr
			continue
		}
		at[k] = len(prs)
		prs = append(prs, pr)
	}
	slices.Sort(prs)
	return prs, nil
}

// Before is main's window before start..end, two dates at midnight UTC: as many days, up to the day
// before start, its Windowed PRs less those whose report.PRKey is in now, so a PR built in both
// windows counts in this one alone. A day outside years 1..9999 fails as Python's date does.
func (o Outcomes) Before(now []string, start, end time.Time) ([]string, error) {
	days := int((end.Unix() - start.Unix()) / timeSecsPerDay) // a Duration stops at 292 years
	mid := start.AddDate(0, 0, -days)
	lo, hi := mid.AddDate(0, 0, -1), start.AddDate(0, 0, -1)
	for _, d := range [...]time.Time{mid, lo, hi} { // in the order Python works them out
		if d.Year() < 1 || d.Year() > 9999 {
			return nil, errors.New(timeDateRange)
		}
	}
	got, err := o.Windowed(lo.Format(timeISODate), hi.Format(timeISODate))
	if err != nil {
		return nil, err
	}
	keys := map[string]bool{}
	for _, u := range now {
		keys[report.PRKey(u)] = true
	}
	var before []string
	for _, u := range got {
		if !keys[report.PRKey(u)] {
			before = append(before, u)
		}
	}
	return before, nil
}

// timeSpan is one run's created and updated seconds.
type timeSpan struct{ start, end float64 }

// timeHeads is health's heads: each head's runs whose created and updated times parse, in the
// order Python's dict keeps the heads, and each head's place in that list by its key.
type timeHeads struct {
	list []timeHead
	at   map[string]int
}

// timeHead is one head's spans.
type timeHead struct{ spans []timeSpan }

// Health is health(urls): the row over the PRs gh could read (prs, heads, ci_min_median at .1f,
// red_runs_per_pr at .2f, flakes), and the PRs it could not, which are left out. A head counts once
// it has a run, its minutes once a run's created and updated times both parse: from its first run's
// start to its last run's end.
func (s *State) Health(urls []string) ([]string, []string, error) {
	heads := &timeHeads{at: map[string]int{}}
	red, flakes, read, unread := 0, 0, 0, []string{}
	for _, url := range urls {
		runs, ok, err := s.PRRuns(url)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			unread = append(unread, url)
			continue
		}
		read++
		runs, err = timeByCreated(runs)
		if err != nil {
			return nil, nil, err
		}
		seen := Seen{} // (sha, workflow, event) -> its red attempts, until a green one
		for _, r := range runs {
			if err := heads.add(r); err != nil {
				return nil, nil, err
			}
			rRed, rFlakes, err := Tally(r, seen)
			if err != nil {
				return nil, nil, err
			}
			red, flakes = red+rRed, flakes+len(rFlakes)
		}
	}
	var mins []float64
	for _, h := range heads.list {
		if len(h.spans) == 0 {
			continue
		}
		first, last := h.spans[0].start, h.spans[0].end
		for _, sp := range h.spans[1:] {
			first, last = min(first, sp.start), max(last, sp.end)
		}
		mins = append(mins, (last-first)/timeSecsPerMin)
	}
	median, ratio := "", ""
	if len(mins) > 0 {
		m, err := pyfmt.Median(mins)
		if err != nil {
			return nil, nil, err
		}
		median = pyfmt.Fixed(m, 1)
	}
	if read > 0 {
		ratio = pyfmt.Fixed(float64(red)/float64(read), 2)
	}
	return []string{strconv.Itoa(read), strconv.Itoa(len(heads.list)), median, ratio, strconv.Itoa(flakes)}, unread, nil
}

// timeByCreated is runs sorted by createdAt, stably, as Python's sorted() orders strings by code
// point. A run with no createdAt fails with Python's KeyError text; see the file comment for one
// that is no string.
func timeByCreated(runs []pyjson.Object) ([]pyjson.Object, error) {
	keys := make([]string, len(runs))
	text := true
	for i, r := range runs {
		v, ok := r.Get(readsCreatedAt)
		if !ok {
			return nil, readsKeyError(readsCreatedAt)
		}
		s, isText := v.(string)
		keys[i], text = s, text && isText
	}
	if len(runs) < 2 {
		return runs, nil
	}
	if !text {
		return nil, errors.New("cihealth: a run's createdAt is not a string")
	}
	order := make([]int, len(runs))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return strings.Compare(keys[a], keys[b]) })
	sorted := make([]pyjson.Object, len(runs))
	for i, at := range order {
		sorted[i] = runs[at]
	}
	return sorted, nil
}

// add adds run r to its head, with its created and updated seconds when both parse, as health's
// heads.setdefault does: a run with no updatedAt or headSha fails with Python's KeyError text, and a
// headSha that is a list or an object with its TypeError text.
func (heads *timeHeads) add(r pyjson.Object) error {
	created, _ := r.Get(readsCreatedAt) // timeByCreated said it has one
	updated, ok := r.Get(timeUpdatedAt)
	if !ok {
		return readsKeyError(timeUpdatedAt)
	}
	sha, ok := r.Get(readsHeadSha)
	if !ok {
		return readsKeyError(readsHeadSha)
	}
	if name, unhashable := readsUnhashable(sha); unhashable {
		return errors.New("cannot use '" + name + "' as a dict key (unhashable type: '" + name + "')")
	}
	key := readsScalarKey(sha)
	i, seen := heads.at[key]
	if !seen {
		i = len(heads.list)
		heads.at[key] = i
		heads.list = append(heads.list, timeHead{})
	}
	a, okA := Secs(created)
	b, okB := Secs(updated)
	if okA && okB {
		heads.list[i].spans = append(heads.list[i].spans, timeSpan{a, b})
	}
	return nil
}

// HealthLines is what main prints for the PRs of now: Health's header and row, then, when gh could
// not read some, how many and a line for each with why (State.Why).
func (s *State) HealthLines(now []string) ([]string, error) {
	row, unread, err := s.Health(now)
	if err != nil {
		return nil, err
	}
	lines := []string{timeHealthHeader, strings.Join(row, "\t")}
	if len(unread) > 0 {
		lines = append(lines, "ci health: gh could not read "+strconv.Itoa(len(unread))+" of "+strconv.Itoa(len(now))+" PRs, left out")
		for _, url := range unread {
			lines = append(lines, "ci health: left out "+url+": "+s.Why[url])
		}
	}
	return lines, nil
}

// PRTime is one PR's CI time, as CITime gives it: the minutes of its longest run on its newest head,
// that run's slowest job and the job's minutes. As Summary gives it, it is the median minutes over
// PRs, the job with the highest median minutes, and that median.
type PRTime struct {
	Minutes    float64
	Job        string
	JobMinutes float64
}

// CITime is ci_time(url): the PR's CI time, the longest run on its newest head (its last commit,
// not the head of the run created last, since a rerun of an old head can come after it), timed over
// its last attempt, startedAt to updatedAt, and that run's slowest job. The jobs come from one jobs
// listing of that same attempt, all its pages, less the jobs a rerun of failed jobs carried over
// from an earlier attempt, and are cached, as a completed run's jobs have ended. It is nil with true
// when the PR has no timed run or job, and false when gh fails or answers without them, which Drop
// notes.
func (s *State) CITime(url string) (*PRTime, bool, error) {
	h, err := s.HeadRuns(url)
	if err != nil || h == nil {
		return nil, false, err
	}
	var run pyjson.Object
	var start, end float64
	for _, r := range h.Runs {
		sha, ok := r.Get(readsHeadSha)
		if !ok {
			return nil, false, readsKeyError(readsHeadSha)
		}
		if !readsEqual(sha, h.Newest) {
			continue
		}
		st, _ := r.Get(timeStartedAt)
		up, _ := r.Get(timeUpdatedAt)
		a, okA := Secs(st)
		b, okB := Secs(up)
		if okA && okB && (run == nil || b-a > end-start) { // the first longest, as max() keeps it
			run, start, end = r, a, b
		}
	}
	if run == nil {
		return nil, true, nil
	}
	job, ok, err := s.timeSlowestJob(url, run)
	if err != nil || !ok || job == nil {
		return nil, ok, err
	}
	job.Minutes = (end - start) / timeSecsPerMin
	return job, true, nil
}

// timeSlowestJob is run's slowest job of its own attempt, its name's control characters dropped,
// with JobMinutes alone set: nil with true for none, false when gh cannot list them.
func (s *State) timeSlowestJob(url string, run pyjson.Object) (*PRTime, bool, error) {
	id, ok := run.Get(readsIDKey)
	if !ok {
		return nil, false, readsKeyError(readsIDKey)
	}
	attempt, ok := run.Get(readsAttemptKey)
	if !ok {
		return nil, false, readsKeyError(readsAttemptKey)
	}
	idText, err := readsStr(id)
	if err != nil {
		return nil, false, err
	}
	if _, unhashable := readsUnhashable(attempt); unhashable {
		return nil, false, errors.New("cihealth: a run's attempt is a list or an object")
	}
	attemptText, _ := readsStr(attempt)       // a scalar, so readsStr cannot fail
	repo := GitHub.FindStringSubmatch(url)[1] // HeadRuns matched it
	fetch := func() any {
		return s.GH.Call(GHSeconds, report.JSON, "api", "--paginate", "--slurp",
			"repos/"+repo+"/actions/runs/"+idText+"/attempts/"+attemptText+"/jobs?per_page=100")
	}
	isList := func(v any) bool { _, ok := v.([]any); return ok }
	got, err := s.Cache.Cached(ghcache.Key{Repo: repo, Name: "jobs/" + idText + "-" + attemptText}, fetch, isList, timeKeepJobs)
	if err != nil {
		return nil, false, err
	}
	pages, ok := got.([]any)
	if !ok {
		s.Drop(url, "")
		return nil, false, nil
	}
	var best *PRTime
	var bestSecs float64
	for _, page := range pages {
		jobs, err := timePageJobs(page)
		if err != nil {
			return nil, false, err
		}
		for _, j := range jobs {
			secs, name, ok := timeJob(j, attempt)
			if !ok {
				continue
			}
			// max() of (seconds, name) tuples: the longer, then the later name, the first of a tie
			if best == nil || secs > bestSecs || secs == bestSecs && name > best.Job {
				best, bestSecs = &PRTime{Job: name, JobMinutes: secs / timeSecsPerMin}, secs
			}
		}
	}
	return best, true, nil
}

// timeJob is job j's seconds and its name without control characters, false unless j is an object
// with a name that is a string, of attempt, whose start and end parse.
func timeJob(j any, attempt any) (float64, string, bool) {
	o, ok := j.(pyjson.Object)
	if !ok {
		return 0, "", false
	}
	name, _ := o.Get(timeJobName)
	text, ok := name.(string)
	if !ok {
		return 0, "", false
	}
	if a, _ := o.Get(timeJobAttempt); !readsEqual(a, attempt) {
		return 0, "", false
	}
	started, _ := o.Get(timeJobStarted)
	completed, _ := o.Get(timeJobComplete)
	a, okA := Secs(started)
	b, okB := Secs(completed)
	if !okA || !okB {
		return 0, "", false
	}
	return b - a, report.Control.ReplaceAllString(text, ""), true
}

// timeKeepJobs is what the jobs listing's cache keeps of each page that is an object: its jobs that
// are objects, each with its name, run_attempt, started_at and completed_at alone.
func timeKeepJobs(v any) (any, error) {
	kept := []any{}
	for _, page := range v.([]any) { // the done step said it is a list
		if _, ok := page.(pyjson.Object); !ok {
			continue
		}
		jobs, err := timePageJobs(page)
		if err != nil {
			return nil, err
		}
		keptJobs := []any{}
		for _, j := range jobs {
			o, ok := j.(pyjson.Object)
			if !ok {
				continue
			}
			var job pyjson.Object
			for _, k := range timeJobKeys {
				val, _ := o.Get(k)
				job = append(job, pyjson.Member{Key: k, Value: val})
			}
			keptJobs = append(keptJobs, job)
		}
		kept = append(kept, pyjson.Object{{Key: timeJobsKey, Value: keptJobs}})
	}
	return kept, nil
}

// timePageJobs is page.get("jobs") or [] as Python's for goes through it, none for a page that is no
// object: a list's items, a string's characters, an object's keys; Python's TypeError text for any
// other true value.
func timePageJobs(page any) ([]any, error) {
	o, ok := page.(pyjson.Object)
	if !ok {
		return nil, nil
	}
	v, _ := o.Get(timeJobsKey)
	if !readsTruthy(v) {
		return nil, nil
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

// Summary is summary(times): the median minutes over the PRs' times, and of the jobs that were a
// PR's slowest, the one with the highest median minutes (by its own runs, the first of a tie) and
// that median; nil for no times.
func Summary(times []PRTime) (*PRTime, error) {
	if len(times) == 0 {
		return nil, nil
	}
	var jobs []string
	byJob := map[string][]float64{}
	all := make([]float64, 0, len(times))
	for _, t := range times {
		if _, seen := byJob[t.Job]; !seen {
			jobs = append(jobs, t.Job)
		}
		byJob[t.Job] = append(byJob[t.Job], t.JobMinutes)
		all = append(all, t.Minutes)
	}
	var out *PRTime
	for _, j := range jobs {
		m, err := pyfmt.Median(byJob[j])
		if err != nil {
			return nil, err
		}
		if out == nil || m > out.JobMinutes {
			out = &PRTime{Job: j, JobMinutes: m}
		}
	}
	m, err := pyfmt.Median(all)
	if err != nil {
		return nil, err
	}
	out.Minutes = m
	return out, nil
}

// timeRepo is one repo's CI times, in the window and in the one before.
type timeRepo struct {
	name        string
	now, before []PRTime
}

// Trend is trend(now, before): one row per repo (lowercased, as report.PRKey has it) of the PRs in
// now or before that have a CI time: its PRs, median CI minutes, slowest job and its median minutes
// in now, the same in before, and the change in CI minutes. With it, the PRs of each window gh could
// not read, which are left out.
func (s *State) Trend(now, before []string) ([][]string, [2][]string, error) {
	var repos []timeRepo
	unread := [2][]string{{}, {}}
	for i, urls := range [2][]string{now, before} {
		for _, url := range urls {
			t, ok, err := s.CITime(url)
			if err != nil {
				return nil, unread, err
			}
			if !ok {
				unread[i] = append(unread[i], url)
			}
			if t == nil {
				continue
			}
			name := report.Lower(GitHub.FindStringSubmatch(url)[1]) // HeadRuns matched it
			at := slices.IndexFunc(repos, func(r timeRepo) bool { return r.name == name })
			if at < 0 {
				repos, at = append(repos, timeRepo{name: name}), len(repos)
			}
			if i == 0 {
				repos[at].now = append(repos[at].now, *t)
			} else {
				repos[at].before = append(repos[at].before, *t)
			}
		}
	}
	slices.SortFunc(repos, func(a, b timeRepo) int { return strings.Compare(a.name, b.name) })
	rows := [][]string{}
	for _, r := range repos {
		sa, err := Summary(r.now)
		if err != nil {
			return nil, unread, err
		}
		sb, err := Summary(r.before)
		if err != nil {
			return nil, unread, err
		}
		row := append([]string{r.name, strconv.Itoa(len(r.now))}, timeCells(sa)...)
		row = append(append(row, strconv.Itoa(len(r.before))), timeCells(sb)...)
		change := ""
		if sa != nil && sb != nil {
			change = timeSigned(sa.Minutes - sb.Minutes)
		}
		rows = append(rows, append(row, change))
	}
	return rows, unread, nil
}

// timeCells is a Summary's three cells, empty for none.
func timeCells(t *PRTime) []string {
	if t == nil {
		return []string{"", "", ""}
	}
	return []string{pyfmt.Fixed(t.Minutes, 1), t.Job, pyfmt.Fixed(t.JobMinutes, 1)}
}

// timeSigned is f"{x:+.1f}": a minus sign where Fixed writes one, -0.0 included, else a plus sign.
func timeSigned(x float64) string {
	s := pyfmt.Fixed(x, 1)
	if strings.HasPrefix(s, "-") {
		return s
	}
	return "+" + s
}

// TrendLines is what main prints for the CI time table: a blank line, Trend's header and rows (one
// blank line for none, as print of an empty join gives), then, when gh could not read some PRs,
// how many of each window and a line for each with why (State.Why).
func (s *State) TrendLines(now, before []string) ([]string, error) {
	rows, unread, err := s.Trend(now, before)
	if err != nil {
		return nil, err
	}
	lines := []string{"", timeTrendHeader}
	if len(rows) == 0 {
		lines = append(lines, "")
	}
	for _, r := range rows {
		lines = append(lines, strings.Join(r, "\t"))
	}
	if n := len(unread[0]) + len(unread[1]); n > 0 {
		lines = append(lines, "ci time: gh could not read "+strconv.Itoa(n)+" of "+strconv.Itoa(len(now)+len(before))+
			" PRs ("+strconv.Itoa(len(unread[0]))+" of "+strconv.Itoa(len(now))+" in this window), left out")
		for _, url := range append(slices.Clone(unread[0]), unread[1]...) {
			lines = append(lines, "ci time: left out "+url+": "+s.Why[url])
		}
	}
	return lines, nil
}
