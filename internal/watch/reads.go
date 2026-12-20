package watch

// One repo's reads for a watch poll, as bin/lib/merge.sh's pr_poll_graphql open, watch_rows, watch_gh,
// the check-runs read in watch_prs and watch_mergeable make them. Each returns what it found; the poll
// loop says it and decides what to do.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
)

// readsGraphQL is WATCH_GRAPHQL: the open-PR list, the newest-updated 100 (WATCH_GRAPHQL_PAGE, one
// page), each with its head, its mergeable state and its last commit's first 100 checks, and the
// budget.
const readsGraphQL = "query($o: String!, $r: String!) { rateLimit { remaining limit resetAt } repository(owner: $o, name: $r) {" +
	" pullRequests(states: OPEN, first: 100, orderBy: {field: UPDATED_AT, direction: DESC}) { totalCount nodes {" +
	" number headRefOid headRefName updatedAt mergeable commits(last: 1) { nodes { commit { oid" +
	" statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { status } } } } } } } } } } }"

// The REST reads' paths and gh's filters on them, as watch_rows, watch_prs and watch_mergeable give
// them. The list and the check runs go through the poll cache, which keys each entry by its argv, so
// both stay as the bash wrote them.
const (
	readsListPath  = "repos/%s/pulls?state=open&per_page=100&sort=updated&direction=desc"
	readsListJQ    = `.[]|select(.head.ref|startswith("story/"))|"\(.number) \(.head.sha) \(.head.ref) \(.updated_at|fromdateiso8601|floor)"`
	readsRunsPath  = "repos/%s/commits/%s/check-runs?per_page=100"
	readsRunsJQ    = `"\(.check_runs|length) \([.check_runs[]|select(.status!="completed")]|length)"`
	readsPullPath  = "repos/%s/pulls/%d"
	readsPullJQ    = `if .mergeable == null then "UNKNOWN" elif .mergeable then "MERGEABLE" else "CONFLICTING" end`
	readsStoryHead = "story/"
)

// The mergeable states a read gives, as GitHub's GraphQL names them: UNKNOWN while GitHub still
// computes it.
const (
	Mergeable   = "MERGEABLE"
	Conflicting = "CONFLICTING"
	Unknown     = "UNKNOWN"
)

// readsNull is jq's tostring of null, which a GraphQL row's mergeable state reads as when it has none.
const readsNull = "null"

// readsCheckRun is the __typename of a check run among a commit's contexts; a status context is not one.
const readsCheckRun = "CheckRun"

// readsCompleted is a GraphQL check run's status once it has finished.
const readsCompleted = "COMPLETED"

// WhyChars is POLL_WHY_CHARS: the most of a failed GraphQL read's reason GraphQL gives.
const WhyChars = 200

// The reasons a GraphQL list gives for a failure of its own, as pr_poll_graphql's are.
const (
	readsUnreadable = "an unreadable GraphQL answer"
	readsPastPage   = "error: %d open PRs, past one page" // as gh's jq says error("<n> open PRs, past one page")
	readsCut        = "no answer within %ss"
	readsExited     = "gh exited %d"
	readsNoStart    = "gh cannot start: %v"
)

// readsSignalExit plus n is how bash's $? gives a gh that signal n killed.
const readsSignalExit = 128

// readsBudgetMax bounds a budget's numbers, as rate_parse's twelve digits do.
const readsBudgetMax = 1_000_000_000_000

// readsRunsRE is a check-runs read's whole answer: the runs on the head's first page, and how many of
// them have not completed.
var readsRunsRE = regexp.MustCompile(`^([0-9]+) ([0-9]+)$`)

// readsMessageRE is the message field of a failed read's JSON body, as watch_prs' sed finds it.
var readsMessageRE = regexp.MustCompile(`"message": *"([^"]*)"`)

// Row is one open story/* PR of a watch poll's list: its number, its head sha and branch, and the
// seconds since GitHub last updated it, at least 0. A GraphQL row also has the PR's mergeable state
// and, when Counted, its head's check runs and how many have not completed: Counted is false where the
// last commit is not the head or has more checks than one page. A REST row has none of those, and
// Mergeable "".
type Row struct {
	Number       int
	Head, Branch string
	Age          int64
	Mergeable    string
	Counted      bool
	Runs, Unrun  int
}

// String is r as watch_prs' rows hold it: `<n> <head> <branch> <age>`, and for a GraphQL row
// `<mergeable> <runs> <not completed>` after, the counts `- -` when not Counted.
func (r Row) String() string {
	s := fmt.Sprintf("%d %s %s %d", r.Number, r.Head, r.Branch, r.Age)
	if r.Mergeable == "" {
		return s
	}
	if !r.Counted {
		return s + " " + r.Mergeable + " - -"
	}
	return fmt.Sprintf("%s %s %d %d", s, r.Mergeable, r.Runs, r.Unrun)
}

// Reads is what a watch poll's reads go through. GraphQL reads by Plain, whose replies leave the REST
// budget in .swarm/gh-rate; the REST reads by Conditional, whose reads are conditional on
// .swarm/gh-etag too. The list and check-runs reads go through the poll cache's command form at
// PollCache, taking an entry up to Share seconds old, with Store, Pid and Pause as merge.PollCmd
// takes them; a Share of 0 is off. Shared, when set, gives the machine-wide folder for this gh host
// and login, or "" for none: the list read goes through the poll cache there in place of PollCache,
// so watches from two boards under one login share it. It is called on each list read, so a login
// switched between polls reads in the new login's folder. The GraphQL list goes through merge.Share
// in Shared's folder alone, never PollCache, whose key holds no login. Now is the local clock in epoch
// seconds, read once a list is in; ShareNow is the clock a kept GraphQL list's age runs on, the real
// one when nil.
type Reads struct {
	Plain, Conditional iface.CodeHost
	Store              iface.Store
	Pid                int
	Pause              func(time.Duration)
	PollCache          string
	Share              int
	Shared             func() string
	Now                func() int64
	ShareNow           func() time.Time
}

// GraphQLList is what one GraphQL read of a repo's list found. Why is "" when it was read, and the
// reason it was not otherwise, cut to WhyChars. Budget is the reply's remaining, limit and reset epoch,
// in that order, or nil when no reply was read; a failed read can have one (past one page), which
// spent points all the same.
type GraphQLList struct {
	Rows   []Row
	Budget []string
	Why    string
}

// ListArgv is gh's argv for the GraphQL open-PR list of owner/name. GraphQL runs it and keys its kept
// reply by it, so the key and the call cannot drift.
func ListArgv(owner, name string) []string {
	return []string{"api", "graphql", "-f", "query=" + readsGraphQL, "-f", "o=" + owner, "-f", "r=" + name}
}

// readsFailed is a GraphQL run that gave no answer, and why: merge.Share keeps no reply a fetch fails.
type readsFailed struct{ why string }

func (e readsFailed) Error() string { return e.why }

// GraphQL reads repo's open-PR list by one GraphQL query, cut at bound, through merge.Share in Shared's
// folder while Share is on, so watches under one login take one reply up to Share seconds old. A reply
// gh exited 0 on is kept whole, budget and all, even one past one page or unreadable; any other run is
// not. With no Shared folder (a GH_TOKEN, no hosts.yml) it reads uncached. A gh that fails gives the
// last line of its stderr that is not empty as the reason, else its exit; a read cut at bound, or a
// wait on another reader's lock cut there, gives "no answer within <bound>s". An answer with no budget
// is unreadable, as is one that does not decode; one with more open PRs than one page fails with its
// budget kept. The error is the context's when ctx ended first; the read then found nothing.
func (r Reads) GraphQL(ctx context.Context, repo string, bound time.Duration) (GraphQLList, error) {
	cut, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	owner, name, _ := strings.Cut(repo, "/")
	argv := ListArgv(owner, name)
	out, err := r.graphQLShare().Read(cut, argv, func() (string, error) {
		run := r.Plain.Run(cut, argv...)
		if why := readsRunWhy(run, bound); why != "" {
			return "", readsFailed{why}
		}
		return string(run.Stdout), nil
	})
	if err := ctx.Err(); err != nil {
		return GraphQLList{}, err
	}
	var failed readsFailed
	switch {
	case errors.As(err, &failed):
		return GraphQLList{Why: readsCutWhy(failed.why)}, nil
	case err != nil: // only the bound ends a Read but a fetch's failure
		return GraphQLList{Why: readsCutAt(bound)}, nil
	}
	list := readsDecode([]byte(out), r.Now)
	list.Why = readsCutWhy(list.Why)
	return list, nil
}

// graphQLShare is the GraphQL list's share: Shared's folder while Share is on, else off. Shared is not
// called while Share is 0, as it makes its folder.
func (r Reads) graphQLShare() merge.Share {
	if r.Share == 0 || r.Shared == nil {
		return merge.Share{}
	}
	return merge.Share{Store: r.Store, Dir: r.Shared(), Age: r.Share, Pid: r.Pid, Pause: r.Pause, Now: r.ShareNow}
}

// readsCutAt is the reason a read cut at bound gives.
func readsCutAt(bound time.Duration) string {
	return fmt.Sprintf(readsCut, strconv.FormatFloat(bound.Seconds(), 'f', -1, 64))
}

// readsRunWhy is why a GraphQL run gave no answer, "" when gh exited 0.
func readsRunWhy(run iface.GhResult, bound time.Duration) string {
	switch {
	case run.NoStart != nil:
		return fmt.Sprintf(readsNoStart, run.NoStart)
	case run.CutShort:
		return readsCutAt(bound)
	case run.Signal == 0 && run.Exit == 0:
		return ""
	}
	if line := readsLastLine(string(run.Stderr)); line != "" {
		return line
	}
	if run.Signal != 0 {
		return fmt.Sprintf(readsExited, readsSignalExit+run.Signal)
	}
	return fmt.Sprintf(readsExited, run.Exit)
}

// readsCutWhy is why cut to WhyChars characters.
func readsCutWhy(why string) string {
	if c := []rune(why); len(c) > WhyChars {
		return string(c[:WhyChars])
	}
	return why
}

// readsReply is the GraphQL reply's shape, as WATCH_GRAPHQL asks for it.
type readsReply struct {
	Data struct {
		RateLimit *struct {
			Remaining, Limit *int64
			ResetAt          string
		}
		Repository *struct {
			PullRequests *struct {
				TotalCount int
				Nodes      []readsNode
			}
		}
	}
}

// readsNode is one PR of the reply.
type readsNode struct {
	Number      int
	HeadRefOid  string
	HeadRefName string
	UpdatedAt   string
	Mergeable   *string
	Commits     struct {
		Nodes []struct {
			Commit *struct {
				Oid               string
				StatusCheckRollup *struct {
					Contexts *struct {
						TotalCount int
						Nodes      []struct {
							Typename string `json:"__typename"`
							Status   string
						}
					}
				}
			}
		}
	}
}

// readsDecode is the list a GraphQL reply gives, as WATCH_GRAPHQL_ROWS and pr_poll_graphql's awk take
// it: the budget, then each story/* PR, its age from now() at least 0.
func readsDecode(out []byte, now func() int64) GraphQLList {
	var reply readsReply
	if json.Unmarshal(out, &reply) != nil {
		return GraphQLList{Why: readsUnreadable}
	}
	budget, ok := readsBudget(reply)
	if !ok {
		return GraphQLList{Why: readsUnreadable}
	}
	if reply.Data.Repository == nil || reply.Data.Repository.PullRequests == nil {
		return GraphQLList{Budget: budget, Why: readsUnreadable}
	}
	prs := reply.Data.Repository.PullRequests
	if prs.TotalCount > len(prs.Nodes) {
		return GraphQLList{Budget: budget, Why: fmt.Sprintf(readsPastPage, prs.TotalCount)}
	}
	var rows []Row
	at := now()
	for _, n := range prs.Nodes {
		if !strings.HasPrefix(n.HeadRefName, readsStoryHead) {
			continue
		}
		updated, err := time.Parse(time.RFC3339, n.UpdatedAt)
		if err != nil {
			return GraphQLList{Budget: budget, Why: readsUnreadable}
		}
		rows = append(rows, readsRow(n, max(at-updated.Unix(), 0)))
	}
	return GraphQLList{Rows: rows, Budget: budget}
}

// readsBudget is the reply's budget as three numbers' text, and false when it has none that
// rate_parse would read: each a whole number from 0 under readsBudgetMax.
func readsBudget(reply readsReply) ([]string, bool) {
	l := reply.Data.RateLimit
	if l == nil || l.Remaining == nil || l.Limit == nil {
		return nil, false
	}
	reset, err := time.Parse(time.RFC3339, l.ResetAt)
	if err != nil {
		return nil, false
	}
	nums := []int64{*l.Remaining, *l.Limit, reset.Unix()}
	var budget []string
	for _, v := range nums {
		if v < 0 || v >= readsBudgetMax {
			return nil, false
		}
		budget = append(budget, strconv.FormatInt(v, 10))
	}
	return budget, true
}

// readsRow is one PR's row: its check runs counted only when its last commit is its head and one
// page holds every check on it; a head with no checks has 0 of each.
func readsRow(n readsNode, age int64) Row {
	row := Row{Number: n.Number, Head: n.HeadRefOid, Branch: n.HeadRefName, Age: age, Mergeable: readsNull}
	if n.Mergeable != nil {
		row.Mergeable = *n.Mergeable
	}
	c := n.Commits.Nodes
	if len(c) == 0 || c[len(c)-1].Commit == nil || c[len(c)-1].Commit.Oid != n.HeadRefOid {
		return row
	}
	commit := c[len(c)-1].Commit
	if commit.StatusCheckRollup == nil || commit.StatusCheckRollup.Contexts == nil {
		row.Counted = true
		return row
	}
	ctxs := commit.StatusCheckRollup.Contexts
	if ctxs.TotalCount > len(ctxs.Nodes) {
		return row
	}
	row.Counted = true
	for _, x := range ctxs.Nodes {
		if x.Typename != readsCheckRun {
			continue
		}
		row.Runs++
		if x.Status != readsCompleted {
			row.Unrun++
		}
	}
	return row
}

// REST reads repo's open-PR list by REST, as watch_rows does: each story/* PR, newest updated first,
// paginated, through the poll cache while Share is on, in Shared's folder when it gives one, else
// PollCache. A line that does not parse is left out. When gh fails, the error is the last line of its
// output, stdout then stderr.
func (r Reads) REST(repo string) ([]Row, error) {
	out, ok := r.shared(r.listCache(), "api", "--paginate", fmt.Sprintf(readsListPath, repo), "-q", readsListJQ)
	if !ok {
		return nil, errors.New(readsLastLine(out))
	}
	at := r.Now()
	var rows []Row
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.Fields(line)
		if len(f) != 4 {
			continue
		}
		n, err1 := readsDigits(f[0])
		updated, err2 := readsDigits(f[3])
		if err1 != nil || err2 != nil {
			continue
		}
		rows = append(rows, Row{Number: int(n), Head: f[1], Branch: f[2], Age: max(at-updated, 0)})
	}
	return rows, nil
}

// readsDigits is s as a number when it is ASCII digits alone, as awk's /^[0-9]+$/ takes it.
func readsDigits(s string) (int64, error) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, strconv.ErrSyntax
	}
	return strconv.ParseInt(s, 10, 64)
}

// Runs is a head's check runs on their first page, as watch's REST read counts them, and how many of
// them have not completed.
type Runs struct {
	Total, Unrun int
}

// CheckRuns reads sha's check runs in repo through the poll cache while Share is on. An answer that is
// not two counts fails, as a failed read does, the error being the message its JSON body gives, else
// the last line of its output.
func (r Reads) CheckRuns(repo, sha string) (Runs, error) {
	out, ok := r.shared(r.PollCache, "api", fmt.Sprintf(readsRunsPath, repo, sha), "-q", readsRunsJQ)
	m := readsRunsRE.FindStringSubmatch(strings.TrimRight(out, "\n"))
	if !ok || m == nil {
		return Runs{}, errors.New(readsWhy(out))
	}
	total, err1 := strconv.Atoi(m[1])
	unrun, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return Runs{}, errors.New(readsWhy(out))
	}
	return Runs{Total: total, Unrun: unrun}, nil
}

// readsWhy is why a check-runs read failed, as watch_prs gives it: the message of the first line
// that has one (its last on that line), else the output's last line.
func readsWhy(out string) string {
	for line := range strings.SplitSeq(out, "\n") {
		if all := readsMessageRE.FindAllStringSubmatch(line, -1); all != nil {
			return all[len(all)-1][1]
		}
	}
	return readsLastLine(out)
}

// Mergeable reads PR n's mergeable state in repo by a conditional read, never through the poll cache:
// it is keyed by PR, not head, and a kept MERGEABLE would hide a new conflict. gh's filter gives the
// state, as watch_mergeable's did: a null state is Unknown, GitHub still computing it. A read that
// fails, or an answer that is none of the three, is false.
func (r Reads) Mergeable(repo string, n int) (string, bool) {
	run := r.Conditional.Run(context.Background(), "api", fmt.Sprintf(readsPullPath, repo, n), "-q", readsPullJQ)
	if run.NoStart != nil || run.CutShort || run.Signal != 0 || run.Exit != 0 {
		return "", false
	}
	m := strings.TrimRight(string(run.Stdout), "\n")
	if m != Mergeable && m != Conflicting && m != Unknown {
		return "", false
	}
	return m, true
}

// listCache is the poll cache's folder for the list read: Shared's while Share is on and it gives one,
// else PollCache. Shared is not called while Share is 0, as it makes its folder.
func (r Reads) listCache() string {
	if r.Share == 0 || r.Shared == nil {
		return r.PollCache
	}
	if dir := r.Shared(); dir != "" {
		return dir
	}
	return r.PollCache
}

// shared runs gh with args by the conditional host through the poll cache's command form at dir, which
// is off while Share is 0, and gives its output, stderr and stdout in the order the form writes them,
// as watch_gh's 2>&1 caught them, and whether gh exited 0.
func (r Reads) shared(dir string, args ...string) (string, bool) {
	var out bytes.Buffer
	cmd := merge.PollCmd{Host: r.Conditional, Store: r.Store, Pid: r.Pid, Pause: r.Pause, Stdout: &out, Stderr: &out}
	code := merge.PollCache(cmd, append([]string{dir, strconv.Itoa(r.Share), "--", "gh"}, args...))
	return out.String(), code == 0
}

// readsLastLine is the last line of s that is not empty, or "".
func readsLastLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i] != "" {
			return lines[i]
		}
	}
	return ""
}
