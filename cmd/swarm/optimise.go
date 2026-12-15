package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/optimise"
)

// The bounds of optimise's reads: each gh call's deadline, and how many of the costlier calls it makes.
const (
	optGhSeconds  = 30  // a gh API call
	optLogSeconds = 120 // a job's log, which gh downloads whole
	optGitSeconds = 10
	optRunLimit   = 100 // the runs gh run list gives
	optLogCap     = 20  // the job logs read, slowest job first
	optRerunCap   = 10  // the reruns whose earlier attempt is read
	optHoldCap    = 40  // the held PRs whose commits are read
	optFailed     = 1   // the exit code of a run that could not do what it was asked
)

// optUsage is optimise's usage line.
const optUsage = "usage: swarm.sh optimise [--file <n>[,<n>...]]"

// optGitHub is an origin URL on github.com, and the owner/repo it names.
var optGitHub = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([^/]+/[^/]+?)(?:\.git)?/?$`)

func init() {
	register("optimise", entry{needsFrame: true, run: func(c *call) int { return optimiseCmd(c, gh.Host{}, git.Repo{}) }})
}

// optimiseCmd is swarm.sh optimise: it reads what the swarm records (events.tsv, test-runs.tsv,
// test-waits.tsv, agents.tsv and its session logs, the lead's own session logs, the settings and the
// repo's workflow files), the cap file ~/.swarm/test-cap, what gh
// says of the repo's CI and, when a tidy is overdue, what swarm.sh tidy lists, and prints each finding optimise.Findings gives, numbered, worst first,
// then a skipped: line for each read that failed. It writes nothing. With --file <n>[,<n>...] it also writes the findings of those numbers as later
// stories in one board PR, through swarm.sh board-pr; a finding with no fix cannot be filed.
// Once the arguments parse, it reads GitHub's budget through host (reportBudget) before any other
// read, and exits optFailed when a budget is under half or cannot be read.
func optimiseCmd(c *call, host iface.CodeHost, repo iface.Repo) int {
	picks, err := optPicks(c.args)
	if err != nil {
		return c.die(exitUsage, err.Error()+"\n"+optUsage)
	}
	if code, refused := reportBudget(c, host, "optimise", optFailed); refused {
		return code
	}
	now := clock.Real()
	var skipped []string
	in := optimise.Input{Now: now, Settings: map[string]string{}}
	in.Events, skipped = optRecord(c, "events.tsv", skipped)
	in.TestRuns, skipped = optRecord(c, "test-runs.tsv", skipped)
	in.TestWaits, skipped = optRecord(c, "test-waits.tsv", skipped)
	in.TestCap, skipped = optTestCap(c, skipped)
	in.Notes, skipped = scarReviewOptimise(c, skipped)
	for _, s := range c.frame.settings {
		in.Settings[s.key] = s.value
	}
	r := &optReader{host: host, skipped: skipped}
	in.CI = r.ci(c, repo)
	in.LastCommits = r.lastCommits(optimise.HoldCases(in.Events, now))
	in.RootFiles = optRootFiles(c)
	in.LeadWork, in.AgentWork = optWork(c, now.Add(-optimise.WindowDays*24*time.Hour))
	if optimise.TidyDue(in) {
		in.TidyCandidates = r.tidy(c)
	}
	found := optimise.Findings(in)
	if len(found) == 0 {
		_, _ = fmt.Fprintln(c.stdout, "no finding: the records read show nothing that slows the swarm")
	}
	for i, f := range found {
		_, _ = fmt.Fprintln(c.stdout, optimise.Line(i+1, f))
	}
	for _, s := range r.skipped {
		_, _ = fmt.Fprintln(c.stdout, "skipped: "+s)
	}
	if len(picks) == 0 {
		return 0
	}
	return optFile(c, found, picks, now)
}

// tidy counts what swarm.sh tidy would tidy, from its list form, which changes nothing, run through
// the bridge so optimise and tidy share one rule for what is safe to tidy. A run that fails is
// skipped, and counts nothing. The tidy-switch story (port-close) makes this call in-process.
func (r *optReader) tidy(c *call) int {
	var out bytes.Buffer
	if code := c.swarm(&out, "tidy"); code != 0 {
		r.skip("tidy", "swarm.sh tidy exited "+strconv.Itoa(code)+", so whether the overdue tidy has anything to tidy is unknown")
		return 0
	}
	return optimise.TidyCandidates(out.Bytes())
}

// optPicks reads optimise's arguments: none, or --file and a comma-separated list of finding numbers.
func optPicks(args []string) ([]int, error) {
	if len(args) == 0 {
		return nil, nil
	}
	if len(args) != 2 || args[0] != "--file" {
		return nil, errors.New("optimise: takes nothing, or --file and the numbers of the findings to file")
	}
	var picks []int
	for _, s := range strings.Split(args[1], ",") {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return nil, errors.New("optimise: --file takes finding numbers from 1, such as 1,3, not '" + args[1] + "'")
		}
		picks = append(picks, n)
	}
	return picks, nil
}

// optRecord reads .swarm/<name>; a missing file is no records, and one it cannot read is skipped.
func optRecord(c *call, name string, skipped []string) ([]byte, []string) {
	path := filepath.Join(c.frame.project, ".swarm", name)
	data, err := c.store.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		skipped = append(skipped, name+": "+err.Error())
	}
	return data, skipped
}

// optTestCap reads ~/.swarm/test-cap, the cap scripts/test.sh reads, and when it last changed. With no
// HOME or no file there is no cap, as test.sh finds; a file it cannot read, or one that is no regular
// file, is skipped, and said.
func optTestCap(c *call, skipped []string) (optimise.TestCap, []string) {
	home := os.Getenv(envUserHome)
	if home == "" {
		return optimise.TestCap{}, skipped
	}
	path := filepath.Join(home, ".swarm", "test-cap")
	info, err := c.store.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return optimise.TestCap{}, skipped
	}
	var data []byte
	if err == nil && !info.Mode().IsRegular() {
		// A FIFO would block the read until a writer came; test.sh refuses all but a regular file too.
		err = errors.New(path + " is no regular file, which scripts/test.sh refuses too")
	}
	if err == nil {
		data, err = c.store.ReadFile(path)
	}
	if err != nil {
		return optimise.TestCap{Unread: true}, append(skipped, "test cap: "+err.Error())
	}
	// test.sh reads the file through $(cat), which drops only the newlines at its end.
	return optimise.TestCap{Value: strings.TrimRight(string(data), "\n"), Changed: info.ModTime()}, skipped
}

// optReader reads the repo's CI through gh, noting each read that failed.
type optReader struct {
	host    iface.CodeHost
	repo    string // owner/name
	skipped []string
	more    map[string]int    // a part's failed reads after its first, which skipped notes once
	first   map[string]string // a part's first failed read, as skipped notes it
	canon   map[string]string // owner/repo to the name GitHub gives it, lower-cased
	unread  bool              // a workflow file could not be read
}

// skip notes that a read of part failed, and why. A part's later failures are counted, not repeated.
func (r *optReader) skip(part, why string) {
	if r.more == nil {
		r.more = map[string]int{}
	}
	for i, s := range r.skipped {
		if strings.HasPrefix(s, part+": ") {
			r.more[part]++
			r.skipped[i] = r.first[part] + " (and " + strconv.Itoa(r.more[part]) + " more reads like it)"
			return
		}
	}
	if r.first == nil {
		r.first = map[string]string{}
	}
	r.first[part] = part + ": " + why
	r.skipped = append(r.skipped, r.first[part])
}

// gh runs gh with args under a deadline of seconds and decodes its JSON output into v (or keeps its
// text when v is a *[]byte). A failure is noted as skipped under what, and returns false.
func (r *optReader) gh(what string, seconds int, v any, args ...string) bool {
	return r.ghOr(what, "", seconds, v, args...)
}

// ghOr is gh, but a failure whose stderr holds none is no failure: it returns false and notes nothing.
func (r *optReader) ghOr(what, none string, seconds int, v any, args ...string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	res := r.host.Run(ctx, args...)
	why := ""
	switch {
	case res.NoStart != nil:
		why = res.NoStart.Error()
	case res.CutShort:
		why = "no answer in " + strconv.Itoa(seconds) + " s"
	case res.Exit != 0 && none != "" && strings.Contains(string(res.Stderr), none):
		return false
	case res.Exit != 0:
		why = firstLine(string(res.Stderr))
	}
	if why == "" {
		if b, ok := v.(*[]byte); ok {
			*b = res.Stdout
			return true
		}
		if err := json.Unmarshal(res.Stdout, v); err == nil {
			return true
		}
		why = "gh gave JSON optimise could not read"
	}
	r.skip(what, "gh "+strings.Join(args, " ")+": "+why)
	return false
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if l == "" {
		return "gh failed and said nothing"
	}
	return l
}

// ci reads what gh says of the repo's CI. A read that fails leaves its part empty, so its findings
// print nothing, and notes why.
func (r *optReader) ci(c *call, repo iface.Repo) optimise.CI {
	ci := optimise.CI{Jobs: map[string]float64{}, Files: map[string]float64{}, Reruns: map[string]int{}}
	ci.Workflows = r.optWorkflows(c)
	ci.Unread = r.unread
	got, err := repo.Run(iface.GitCall{Dir: c.frame.project, Bound: optGitSeconds * time.Second, Args: []string{"config", "--get", "remote.origin.url"}})
	m := optGitHub.FindStringSubmatch(strings.TrimSpace(got.Stdout))
	if err != nil || got.Code != 0 || m == nil {
		r.skip("ci and the settings that need it", "the project's origin is not a GitHub repo")
		return ci
	}
	r.repo = m[1]
	var view struct {
		DefaultBranchRef struct{ Name string } `json:"defaultBranchRef"`
	}
	if r.gh("ci", optGhSeconds, &view, "repo", "view", r.repo, "--json", "defaultBranchRef") {
		r.rules(&ci, view.DefaultBranchRef.Name)
	}
	if r.runs(&ci) {
		ci.Read = true
		r.slowest(&ci)
		r.reruns(&ci)
	}
	r.reviews(&ci)
	return ci
}

// optRootFiles is the names of the files in the project's root.
func optRootFiles(c *call) []string {
	paths, _ := c.store.Glob(c.frame.project, "*")
	var out []string
	for _, p := range paths {
		if c.store.IsFile(p) {
			out = append(out, filepath.Base(p))
		}
	}
	return out
}

// optWorkflows reads the project's .github/workflows files; one it cannot read is skipped, and said.
func (r *optReader) optWorkflows(c *call) []optimise.Workflow {
	var out []optimise.Workflow
	for _, pattern := range []string{".github/workflows/*.yml", ".github/workflows/*.yaml"} {
		paths, _ := c.store.Glob(c.frame.project, pattern)
		for _, p := range paths {
			rel, _ := filepath.Rel(c.frame.project, p)
			data, err := c.store.ReadFile(p)
			if err != nil {
				r.skip("ci workflow files", rel+": "+err.Error())
				r.unread = true
				continue
			}
			out = append(out, optimise.ParseWorkflow(filepath.ToSlash(rel), data))
		}
	}
	return out
}

// optSegment is s as one URL path segment: each byte but a letter, a digit, -, ., _ and ~ as %XX, so a
// branch such as release/main stays one segment.
func optSegment(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// rules reads the default branch's required checks and whether it has a merge queue.
func (r *optReader) rules(ci *optimise.CI, branch string) {
	var rules []struct {
		Type       string
		Parameters struct {
			RequiredStatusChecks []struct{ Context string } `json:"required_status_checks"`
		}
	}
	// A ruleset read that fails still leaves classic protection's checks to read below.
	_ = r.gh("ci required checks", optGhSeconds, &rules, "api", "repos/"+r.repo+"/rules/branches/"+optSegment(branch))
	for _, rule := range rules {
		switch rule.Type {
		case "merge_queue":
			ci.Queue = true
		case "required_status_checks":
			for _, s := range rule.Parameters.RequiredStatusChecks {
				ci.Required = append(ci.Required, s.Context)
			}
		}
	}
	// Classic branch protection's required checks too, as the Python ci_gate's base_rules reads them. Only this
	// 404 means unprotected: a token that cannot read protection gets Not Found.
	var prot struct {
		RequiredStatusChecks struct {
			Contexts []string
			Checks   []struct{ Context string }
		} `json:"required_status_checks"`
	}
	if r.ghOr("ci required checks", "Branch not protected (HTTP 404)", optGhSeconds, &prot, "api", "repos/"+r.repo+"/branches/"+optSegment(branch)+"/protection") {
		ci.Required = append(ci.Required, prot.RequiredStatusChecks.Contexts...)
		for _, c := range prot.RequiredStatusChecks.Checks {
			ci.Required = append(ci.Required, c.Context)
		}
	}
	ci.Required = slices.Compact(slices.Sorted(slices.Values(ci.Required)))
	// A queue set through classic protection has no ruleset rule: GitHub's own answer covers both, as
	// the Python ci_gate's has_queue reads it.
	owner, name, _ := strings.Cut(r.repo, "/")
	var queue struct {
		Data struct {
			Repository struct {
				MergeQueue *struct{ ID string } `json:"mergeQueue"`
			}
		}
	}
	if !ci.Queue && r.gh("ci merge queue", optGhSeconds, &queue, "api", "graphql", "-f", "query="+optQueueQuery,
		"-f", "o="+owner, "-f", "n="+name, "-f", "b="+branch) {
		ci.Queue = queue.Data.Repository.MergeQueue != nil
	}
}

// optQueueQuery asks whether a branch has a merge queue, from a ruleset or classic protection.
const optQueueQuery = `query($o:String!,$n:String!,$b:String!){repository(owner:$o,name:$n){mergeQueue(branch:$b){id}}}`

// runs reads the repo's newest completed runs.
func (r *optReader) runs(ci *optimise.CI) bool {
	var runs []struct {
		DatabaseID   int64  `json:"databaseId"`
		HeadSha      string `json:"headSha"`
		WorkflowName string `json:"workflowName"`
		WorkflowID   int64  `json:"workflowDatabaseId"`
		Event        string `json:"event"`
		Status       string `json:"status"`
		Conclusion   string `json:"conclusion"`
		Attempt      int    `json:"attempt"`
		StartedAt    time.Time
		UpdatedAt    time.Time
	}
	if !r.gh("ci", optGhSeconds, &runs, "run", "list", "-R", r.repo, "--limit", strconv.Itoa(optRunLimit),
		"--json", "databaseId,headSha,workflowName,workflowDatabaseId,event,status,conclusion,attempt,startedAt,updatedAt") {
		return false
	}
	for _, x := range runs {
		if x.Status == "completed" {
			ci.Runs = append(ci.Runs, optimise.Run{ID: x.DatabaseID, Head: x.HeadSha, Workflow: x.WorkflowName, WorkflowID: x.WorkflowID, Event: x.Event,
				Conclusion: x.Conclusion, Attempt: x.Attempt, Minutes: x.UpdatedAt.Sub(x.StartedAt).Minutes()})
		}
	}
	return true
}

// optJob is one job of a run, as the jobs API gives it.
type optJob struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Conclusion  string    `json:"conclusion"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
}

// slowest picks the longest of each workflow's newest green run, reads its jobs' times, and reads the
// test files' times from the logs of its slowest optLogCap jobs.
func (r *optReader) slowest(ci *optimise.CI) {
	seen := map[int64]bool{} // by the workflow's id: two workflow files may share a name:
	for _, run := range ci.Runs {
		if run.Conclusion == "success" && !seen[run.WorkflowID] {
			seen[run.WorkflowID] = true
			if run.Minutes > ci.Slowest.Minutes {
				ci.Slowest = run
			}
		}
	}
	if ci.Slowest.ID == 0 {
		return
	}
	var jobs struct{ Jobs []optJob }
	var ok bool
	id := strconv.FormatInt(ci.Slowest.ID, 10)
	if jobs.Jobs, ok = r.allJobs("ci jobs", "repos/"+r.repo+"/actions/runs/"+id+"/jobs"); !ok {
		return
	}
	ran := jobs.Jobs[:0] // a skipped job took no time and has no log
	secs := func(j optJob) float64 { return j.CompletedAt.Sub(j.StartedAt).Seconds() }
	for _, j := range jobs.Jobs {
		if s := secs(j); j.Conclusion != "skipped" && s > 0 {
			ci.Jobs[j.Name] = max(ci.Jobs[j.Name], s) // two jobs may share a name: the longer is the one that waits
			ran = append(ran, j)
		}
	}
	jobs.Jobs = ran
	sort.SliceStable(jobs.Jobs, func(i, k int) bool { return secs(jobs.Jobs[i]) > secs(jobs.Jobs[k]) })
	for i, j := range jobs.Jobs {
		if i == optLogCap {
			break
		}
		// A gh that refuses a log with escape codes takes --allow-escape-sequences; an older one, which
		// prints them anyway, does not know the flag.
		var log []byte
		path := "repos/" + r.repo + "/actions/jobs/" + strconv.FormatInt(j.ID, 10) + "/logs"
		if r.ghOr("ci test files", "unknown flag", optLogSeconds, &log, "api", path, "--allow-escape-sequences") ||
			r.gh("ci test files", optLogSeconds, &log, "api", path) {
			optimise.FileTimes(log, ci.Files)
		}
	}
}

// The jobs API's page size, and the pages allJobs reads at most.
const (
	optJobPage  = 100
	optJobPages = 5
)

// allJobs reads a jobs listing at path, page by page until a page is not full, at most optJobPages.
func (r *optReader) allJobs(what, path string) ([]optJob, bool) {
	var all []optJob
	for page := 1; page <= optJobPages; page++ {
		var jobs struct{ Jobs []optJob }
		if !r.gh(what, optGhSeconds, &jobs, "api", path+"?per_page="+strconv.Itoa(optJobPage)+"&page="+strconv.Itoa(page)) {
			return nil, false
		}
		all = append(all, jobs.Jobs...)
		if len(jobs.Jobs) < optJobPage {
			break
		}
	}
	return all, true
}

// reruns reads, for each green run that is a rerun (up to optRerunCap), the jobs of its last attempt
// and of the one before: a job red there and green on the last was red, then green on a rerun of the
// same head. A job list cut at a page of 100 can only miss such a job, never add one.
func (r *optReader) reruns(ci *optimise.CI) {
	n := 0
	for _, run := range ci.Runs {
		if run.Attempt < 2 || run.Conclusion != "success" || n == optRerunCap {
			continue
		}
		n++
		attempt := func(a int) (map[string]string, bool) {
			path := "repos/" + r.repo + "/actions/runs/" + strconv.FormatInt(run.ID, 10) + "/attempts/" + strconv.Itoa(a) + "/jobs"
			jobs, ok := r.allJobs("ci reruns", path)
			if !ok {
				return nil, false
			}
			got := map[string]string{}
			for _, j := range jobs {
				got[j.Name] = j.Conclusion
			}
			return got, true
		}
		before, ok := attempt(run.Attempt - 1)
		if !ok {
			continue
		}
		after, ok := attempt(run.Attempt)
		if !ok {
			continue
		}
		for name, c := range before {
			if (c == "failure" || c == "timed_out") && after[name] == "success" {
				ci.Reruns[name]++
			}
		}
	}
}

// optPR is a pull request URL, and the owner/repo and number it names.
var optPR = regexp.MustCompile(`^https://github\.com/([^/]+/[^/]+)/pull/([0-9]+)$`)

// optCommitPage is the most commits one page gives: a PR with that many may have more, so its last
// commit is unknown.
const optCommitPage = 100

// lastCommits reads the latest commit date of each case's PR, trying at most optHoldCap PRs. A
// PR whose read failed, or whose commits fill a page, is left out: its hold is not counted false.
func (r *optReader) lastCommits(cases []optimise.HoldCase) map[string]time.Time {
	out, tried := map[string]time.Time{}, map[string]bool{}
	for _, h := range cases {
		m := optPR.FindStringSubmatch(h.PR)
		if m == nil || tried[h.PR] {
			continue
		}
		if len(tried) == optHoldCap {
			r.skip("holds", "read the commits of only "+strconv.Itoa(optHoldCap)+" held PRs; the rest count as not false")
			break
		}
		tried[h.PR] = true
		if !r.oneRepo(h.PR, h.Aliases) {
			continue // the URLs may name two repos' PRs: which was held is unknown
		}
		var commits []struct {
			Commit struct {
				Committer struct{ Date time.Time }
			}
		}
		if r.gh("holds", optGhSeconds, &commits, "api", "repos/"+m[1]+"/pulls/"+m[2]+"/commits?per_page="+strconv.Itoa(optCommitPage)) &&
			len(commits) > 0 && len(commits) < optCommitPage {
			// The latest date, not the last commit's: a rebase can leave dates out of order.
			for _, cm := range commits {
				if d := cm.Commit.Committer.Date; d.After(out[h.PR]) {
					out[h.PR] = d
				}
			}
		}
	}
	return out
}

// oneRepo reports whether pr and each alias name one repo, as GitHub resolves each owner/repo (a
// moved repo answers under its new name). A read that fails says no.
func (r *optReader) oneRepo(pr string, aliases []string) bool {
	if len(aliases) == 0 {
		return true
	}
	if r.canon == nil {
		r.canon = map[string]string{}
	}
	name := func(u string) string {
		m := optPR.FindStringSubmatch(u)
		if m == nil {
			return ""
		}
		if got, read := r.canon[m[1]]; read {
			return got
		}
		var repo struct {
			FullName string `json:"full_name"`
		}
		if !r.gh("holds", optGhSeconds, &repo, "api", "repos/"+m[1]) {
			repo.FullName = ""
		}
		r.canon[m[1]] = strings.ToLower(repo.FullName)
		return r.canon[m[1]]
	}
	want := name(pr)
	for _, a := range aliases {
		if want == "" || name(a) != want {
			return false
		}
	}
	return true
}

// optReviewQuery reads the newest merged PRs and the kind of each review's author.
const optReviewQuery = `query($o:String!,$n:String!){repository(owner:$o,name:$n){pullRequests(states:MERGED,last:` +
	`20){nodes{reviews(first:50){nodes{author{__typename}}}}}}}`

// reviews counts the newest merged PRs, and those a bot reviewed (an author GitHub types Bot).
func (r *optReader) reviews(ci *optimise.CI) {
	owner, name, _ := strings.Cut(r.repo, "/")
	var got struct {
		Data struct {
			Repository struct {
				PullRequests struct {
					Nodes []struct {
						Reviews struct {
							Nodes []struct {
								Author struct {
									Typename string `json:"__typename"`
								}
							}
						}
					}
				} `json:"pullRequests"`
			}
		}
	}
	if !r.gh("settings (codex)", optGhSeconds, &got, "api", "graphql", "-f", "query="+optReviewQuery, "-f", "o="+owner, "-f", "n="+name) {
		return
	}
	for _, pr := range got.Data.Repository.PullRequests.Nodes {
		ci.PRsRead++
		for _, rv := range pr.Reviews.Nodes {
			if rv.Author.Typename == "Bot" {
				ci.BotPRs++
				break
			}
		}
	}
}

// optFile writes the picked findings as later stories in one board PR, optimise-<day>: board-pr start
// makes its worktree, each story goes in its board's stories/, and board-pr open opens the PR.
func optFile(c *call, found []optimise.Finding, picks []int, now time.Time) int {
	for _, n := range picks {
		if n > len(found) {
			return c.die(exitUsage, "optimise: there is no finding "+strconv.Itoa(n)+": it printed "+strconv.Itoa(len(found)))
		}
		if found[n-1].Fix == "" {
			return c.die(exitUsage, "optimise: finding "+strconv.Itoa(n)+" has no fix to file: it only reports")
		}
	}
	rel, err := filepath.Rel(c.frame.project, c.frame.board)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return c.die(optFailed, "optimise: --file writes through swarm.sh board-pr, which needs the board in the repo, not "+c.frame.board)
	}
	day := now.UTC().Format("2006-01-02")
	name := "optimise-" + now.UTC().Format("20060102-150405") // a second run gets its own PR
	var out bytes.Buffer
	if code := c.swarm(&out, "board-pr", "start", name); code != 0 {
		return code
	}
	wt := strings.TrimSpace(out.String())
	if i := strings.LastIndexByte(wt, '\n'); i >= 0 {
		wt = wt[i+1:]
	}
	body := []string{"Stories `swarm.sh optimise` found on " + day + ", each `later` until the lead sets it ready:", ""}
	taken := map[string]bool{}
	for _, n := range picks {
		f := found[n-1]
		// Two findings can share a title's first words: the second gets -2, and so on.
		slug := optimise.Slug(f.Title)
		for i := 2; taken[slug] || c.store.IsFile(filepath.Join(c.frame.board, "stories", slug+".md")) ||
			c.store.IsFile(filepath.Join(wt, rel, "stories", slug+".md")); i++ {
			slug = optimise.Slug(f.Title) + "-" + strconv.Itoa(i)
		}
		taken[slug] = true
		path := filepath.Join(wt, rel, "stories", slug+".md")
		if err := c.store.MkdirAll(filepath.Dir(path)); err != nil {
			return c.die(optFailed, "optimise: cannot make "+filepath.Dir(path)+": "+err.Error())
		}
		if err := c.store.WriteFile(path, []byte(optimise.Story(f, day))); err != nil { // the loop above found the slug free
			return c.die(optFailed, "optimise: cannot write "+path+": "+err.Error())
		}
		body = append(body, "- "+slug+": "+optimise.Line(n, f))
		_, _ = fmt.Fprintln(c.stdout, "filed: "+slug+" (later)")
	}
	bodyFile := filepath.Join(c.frame.project, ".swarm", "optimise", name+".md")
	if err := c.store.MkdirAll(filepath.Dir(bodyFile)); err != nil {
		return c.die(optFailed, "optimise: cannot make "+filepath.Dir(bodyFile)+": "+err.Error())
	}
	if err := c.store.WriteFile(bodyFile, []byte(strings.Join(body, "\n")+"\n")); err != nil {
		return c.die(optFailed, "optimise: cannot write "+bodyFile+": "+err.Error())
	}
	title := "Add " + strconv.Itoa(len(picks)) + " later stories from swarm.sh optimise"
	return c.swarm(c.stdout, "board-pr", "open", name, title, bodyFile)
}
