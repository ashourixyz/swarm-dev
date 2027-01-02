// Package work holds the rules of swarm.sh work, the list of where each story and epic stands.
package work

// prs.go reads what GitHub knows of each story's PR: whether it is a draft, in the merge queue, waiting
// on checks or red, and when it last moved. One GraphQL query a page reads a repo's open PRs, and one
// more for each prsEndedMax reads the PRs the board names that are no longer open.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
)

// PRsBound bounds each gh read.
const PRsBound = 30 * time.Second

const (
	prsPages    = 10 // the most pages one repo's read takes: past it is an error, never a list cut short
	prsPage     = 50 // how many PRs a page gives, prsOpenQuery's first:
	prsEndedMax = 50 // the most PRs one query of ended PRs asks for
	prsStory    = "story/"
	prsAlias    = "p"         // an ended PR's alias is this and its number
	prsDone     = "COMPLETED" // the status of a check run, or a check suite, that has finished
)

// The states of a PR, as GitHub names them.
const (
	PRsOpen   = "OPEN"
	PRsMerged = "MERGED"
	PRsClosed = "CLOSED"
)

// prsOpenQuery reads one page of a repo's open PRs. It never asks for updatedAt, which a comment or a
// label moves. It is one line, so a gh log keeps each call on one line.
const prsOpenQuery = `query($o: String!, $r: String!, $after: String) { repository(owner: $o, name: $r) { nameWithOwner pullRequests(states: OPEN, first: 50, after: $after) { pageInfo { hasNextPage endCursor } nodes { url headRefName headRefOid isCrossRepository isDraft isInMergeQueue createdAt author { login } commits(last: 1) { nodes { commit { oid committedDate statusCheckRollup { contexts(first: 100) { totalCount nodes { __typename ... on CheckRun { databaseId name status conclusion completedAt checkSuite { status workflowRun { databaseId event workflow { databaseId } } } } ... on StatusContext { context state createdAt } } } } } } } reviews(last: 100) { totalCount nodes { submittedAt author { login } } } } } } }`

// PRsFacts is what GitHub says of one PR of the board's. A time is zero when GitHub has none, such as
// Reviewed for a PR nobody reviewed.
type PRsFacts struct {
	URL   string   // as GitHub gives it, or as the board names it for a PR that is not open
	Slugs []string // the stories it is the PR of, sorted: a combined PR has several
	State string   // PRsOpen, PRsMerged or PRsClosed
	// Merged is when a PRsMerged PR merged. The fields after it are an open PR's alone.
	Merged time.Time

	Head   string
	Draft  bool
	Queued bool // in the merge queue

	Checks       int      // how many checks the head has: with 0, no pending and no red is not green
	Pending, Red []string // the names of the checks still to finish, and of those that failed
	MoreChecks   bool     // the head has more checks than the query gives, so the four facts on checks may be short
	MoreReviews  bool     // the PR has more reviews than the query gives, so Reviewed may miss an older one

	Opened    time.Time
	Committed time.Time // the head commit's committer date
	Checked   time.Time // when the newest finished check ended
	Reviewed  time.Time // the newest review by anyone but the PR's author

	// Err is why this PR was not read, or not in full: the facts it has are right, and a missing one is
	// not known. Nil says all of them were read.
	Err error
}

// prsUser is who wrote a PR or a review: nil for a deleted account.
type prsUser struct {
	Login string `json:"login"`
}

// prsCheck is one check of a head: a CheckRun, or a StatusContext by Context, State and CreatedAt.
type prsCheck struct {
	Typename    string    `json:"__typename"`
	ID          int64     `json:"databaseId"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	Conclusion  string    `json:"conclusion"`
	CompletedAt time.Time `json:"completedAt"`
	Suite       struct {
		Status string    `json:"status"` // its workflow run's, which goes on while a job is still to come
		Run    *struct { // nil for another app's check
			ID       int64  `json:"databaseId"`
			Event    string `json:"event"`
			Workflow struct {
				ID int64 `json:"databaseId"`
			} `json:"workflow"`
		} `json:"workflowRun"`
	} `json:"checkSuite"`
	Context   string    `json:"context"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"createdAt"`
}

// prsNode is one open PR of the answer.
type prsNode struct {
	URL       string    `json:"url"`
	Branch    string    `json:"headRefName"`
	Head      string    `json:"headRefOid"`
	Fork      bool      `json:"isCrossRepository"`
	Draft     bool      `json:"isDraft"`
	Queued    bool      `json:"isInMergeQueue"`
	CreatedAt time.Time `json:"createdAt"`
	Author    *prsUser  `json:"author"`
	Commits   struct {
		Nodes []struct {
			Commit prsCommit `json:"commit"`
		} `json:"nodes"`
	} `json:"commits"`
	Reviews struct {
		TotalCount int `json:"totalCount"`
		Nodes      []struct {
			SubmittedAt time.Time `json:"submittedAt"`
			Author      *prsUser  `json:"author"`
		} `json:"nodes"`
	} `json:"reviews"`
}

// prsCommit is a PR's last commit. Rollup is nil when it has no check.
type prsCommit struct {
	OID           string    `json:"oid"`
	CommittedDate time.Time `json:"committedDate"`
	Rollup        *struct {
		Contexts struct {
			TotalCount int        `json:"totalCount"`
			Nodes      []prsCheck `json:"nodes"`
		} `json:"contexts"`
	} `json:"statusCheckRollup"`
}

// prsOpenRepo is the repository of one page's answer.
type prsOpenRepo struct {
	NameWithOwner string `json:"nameWithOwner"`
	PullRequests  *struct {
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []prsNode `json:"nodes"`
	} `json:"pullRequests"`
}

// prsEnded is one PR of the answer about PRs that are not open.
type prsEnded struct {
	State    string    `json:"state"`
	MergedAt time.Time `json:"mergedAt"`
	Fork     bool      `json:"isCrossRepository"`
}

// PRsRead reads the facts of each story's PR in repo, an <owner>/<repo>: each open PR on a story/<slug>
// branch, and each PR of repo's that named gives by its URL to the stories whose prs: name it, open or
// not. A named PR of another repo is left to that repo's read, and a fork's PR is no story's. The open
// PRs come first, in GitHub's order, then the rest by number.
//
// A read of the open PRs that fails, is cut, gives an answer it cannot read or passes prsPages is an
// error that names repo, and no facts. One of the PRs that are not open fails those PRs alone: each
// has its Err.
func PRsRead(ctx context.Context, host iface.CodeHost, repo string, named map[string][]string) ([]PRsFacts, error) {
	nodes, now, err := prsOpenRead(ctx, host, repo)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", repo, err)
	}
	left := prsNamed(named, repo, now)
	var out []PRsFacts
	for _, p := range nodes {
		_, number, ok := reconcile.PRKey(p.URL)
		n, err := strconv.Atoi(number)
		if !ok || err != nil {
			return nil, fmt.Errorf("%s: unreadable answer: a PR whose URL is %q", repo, p.URL)
		}
		slugs := left[n].slugs
		delete(left, n)
		if slug, ok := strings.CutPrefix(p.Branch, prsStory); ok && slug != "" {
			slugs = append(slugs, slug)
		}
		if p.Fork || len(slugs) == 0 {
			continue
		}
		slices.Sort(slugs)
		f := p.facts()
		f.Slugs = slices.Compact(slugs)
		out = append(out, f)
	}
	return append(out, prsEndedRead(ctx, host, repo, left)...), nil
}

// prsWant is a PR the board names: its URL there, and the stories that name it.
type prsWant struct {
	url   string
	slugs []string
}

// prsNamed is each PR of named that is in the repo, by its number. The repo has two names when it has
// moved: asked, and now, the one GitHub gives it.
func prsNamed(named map[string][]string, asked, now string) map[int]prsWant {
	out := map[int]prsWant{}
	for _, url := range slices.Sorted(maps.Keys(named)) {
		nwo, number, ok := reconcile.PRKey(url)
		n, err := strconv.Atoi(number)
		if !ok || err != nil || !strings.EqualFold(nwo, asked) && !strings.EqualFold(nwo, now) {
			continue
		}
		w := out[n]
		out[n] = prsWant{url: url, slugs: slices.Concat(w.slugs, named[url])}
	}
	return out
}

// prsOpenRead is every open PR of repo, a page at a time, and the repo's name as GitHub gives it.
func prsOpenRead(ctx context.Context, host iface.CodeHost, repo string) (nodes []prsNode, now string, err error) {
	after := ""
	for range prsPages {
		var vars []string
		if after != "" {
			vars = []string{"-f", "after=" + after}
		}
		page, err := prsQuery[prsOpenRepo](ctx, host, repo, prsOpenQuery, vars...)
		if err != nil {
			return nil, "", err
		}
		if page.PullRequests == nil || page.PullRequests.Nodes == nil {
			return nil, "", errors.New("unreadable answer: no list of PRs")
		}
		nodes = append(nodes, page.PullRequests.Nodes...)
		if !page.PullRequests.PageInfo.HasNextPage {
			return nodes, page.NameWithOwner, nil
		}
		after = page.PullRequests.PageInfo.EndCursor
	}
	return nil, "", fmt.Errorf("more than %d open PRs, past what one read takes", prsPages*prsPage)
}

// prsEndedRead is the facts of each PR of want, which the open list does not have.
func prsEndedRead(ctx context.Context, host iface.CodeHost, repo string, want map[int]prsWant) []PRsFacts {
	var out []PRsFacts
	for numbers := range slices.Chunk(slices.Sorted(maps.Keys(want)), prsEndedMax) {
		var q strings.Builder
		for _, n := range numbers {
			fmt.Fprintf(&q, " %s%d: pullRequest(number: %d) { state mergedAt isCrossRepository }", prsAlias, n, n)
		}
		got, err := prsQuery[map[string]*prsEnded](ctx, host, repo,
			"query($o: String!, $r: String!) { repository(owner: $o, name: $r) {"+q.String()+" } }")
		for _, n := range numbers {
			w, e := want[n], (*prsEnded)(nil)
			if got != nil {
				e = (*got)[prsAlias+strconv.Itoa(n)]
			}
			if e != nil && e.Fork {
				continue
			}
			slices.Sort(w.slugs)
			f := PRsFacts{URL: w.url, Slugs: slices.Compact(w.slugs)}
			if f.Err = e.unread(err); f.Err != nil {
				f.Err = fmt.Errorf("%s: %s: %w", repo, w.url, f.Err)
			} else {
				f.State, f.Merged = e.State, e.MergedAt
			}
			out = append(out, f)
		}
	}
	return out
}

// unread is why e does not say how its PR ended, or nil when it does. query is the error of the query
// it came from, which may have answered for its other PRs.
func (e *prsEnded) unread(query error) error {
	switch {
	case e == nil && query != nil:
		return query
	case e == nil:
		return errors.New("unreadable answer: no such PR in it")
	case e.State == PRsOpen:
		return errors.New("it is open, and was not when the open PRs were read")
	case e.State == PRsMerged && !e.MergedAt.IsZero(), e.State == PRsClosed:
		return nil
	}
	return fmt.Errorf("unreadable answer: state %q with no merge time", e.State)
}

// prsQuery makes one GraphQL read of repo and gives the answer's repository. With an error it is nil,
// unless gh failed and still answered, as it does when one field of several does not resolve.
func prsQuery[T any](ctx context.Context, host iface.CodeHost, repo, query string, vars ...string) (*T, error) {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok {
		return nil, fmt.Errorf("%q is not an <owner>/<repo>", repo)
	}
	bound, cancel := context.WithTimeout(ctx, PRsBound)
	defer cancel()
	args := slices.Concat([]string{"api", "graphql", "-f", "o=" + owner, "-f", "r=" + name}, vars, []string{"-f", "query=" + query})
	run := host.Run(bound, args...)
	switch {
	case run.NoStart != nil:
		return nil, fmt.Errorf("gh cannot start: %w", run.NoStart)
	case run.CutShort && ctx.Err() != nil:
		return nil, fmt.Errorf("gh was cut short: %w", context.Cause(ctx))
	case run.CutShort:
		return nil, fmt.Errorf("gh ran past %s", PRsBound)
	case run.Signal != 0:
		return nil, fmt.Errorf("gh was killed by signal %d", run.Signal)
	}
	var a struct {
		Data struct {
			Repository *T `json:"repository"`
		} `json:"data"`
	}
	err := json.Unmarshal(run.Stdout, &a)
	switch {
	case run.Exit != 0 && err != nil:
		return nil, fmt.Errorf("gh failed (exit %d): %s", run.Exit, strings.TrimSpace(string(run.Stderr)))
	case run.Exit != 0:
		return a.Data.Repository, fmt.Errorf("gh failed (exit %d): %s", run.Exit, strings.TrimSpace(string(run.Stderr)))
	case err != nil:
		return nil, fmt.Errorf("unreadable answer: %w", err)
	case a.Data.Repository == nil:
		return nil, errors.New("unreadable answer: no repository")
	}
	return a.Data.Repository, nil
}

// facts is p's facts but for its stories.
func (p prsNode) facts() PRsFacts {
	f := PRsFacts{URL: p.URL, State: PRsOpen, Head: p.Head, Draft: p.Draft, Queued: p.Queued, Opened: p.CreatedAt,
		MoreReviews: p.Reviews.TotalCount > len(p.Reviews.Nodes)}
	for _, r := range p.Reviews.Nodes {
		// Agents reply to review threads as the PR's author, and each reply makes a review.
		if p.Author != nil && r.Author != nil && r.Author.Login == p.Author.Login {
			continue
		}
		f.Reviewed = prsLater(f.Reviewed, r.SubmittedAt)
	}
	if len(p.Commits.Nodes) == 0 || p.Commits.Nodes[0].Commit.OID != p.Head {
		f.Err = fmt.Errorf("%s: GitHub gave another commit than its head %s, so its commit time and checks were not read", p.URL, p.Head)
		return f
	}
	c := p.Commits.Nodes[0].Commit
	f.Committed = c.CommittedDate
	if c.Rollup == nil {
		return f
	}
	all := c.Rollup.Contexts
	f.Checks, f.MoreChecks = all.TotalCount, all.TotalCount > len(all.Nodes)
	for _, k := range all.Nodes {
		name, pending, passed, at := k.result()
		if !pending {
			f.Checked = prsLater(f.Checked, at)
		}
		newer := k.newest(all.Nodes)
		switch {
		case passed || newer != nil && (newer.Suite.Status == prsDone || newer.Status != prsDone):
			// A newer check still to finish is in Pending itself.
		case pending || newer != nil:
			f.Pending = append(f.Pending, name)
		default:
			f.Red = append(f.Red, name)
		}
	}
	return f
}

// result is k's name, whether it is still to finish, whether it passed, and when it finished.
func (k prsCheck) result() (name string, pending, passed bool, at time.Time) {
	if k.Typename == "StatusContext" {
		return k.Context, k.State == "PENDING" || k.State == "EXPECTED", k.State == "SUCCESS", k.CreatedAt
	}
	done := k.Status == prsDone
	return k.Name, !done, done && slices.Contains([]string{"SUCCESS", "SKIPPED", "NEUTRAL"}, k.Conclusion), k.CompletedAt
}

// newest is the check of all in the newest run that replaced k, or nil when none did. While that run is
// still going k is not settled, though the newer check passed: more of the run may be to come.
func (k prsCheck) newest(all []prsCheck) *prsCheck {
	var by *prsCheck
	for i := range all {
		if k.replacedBy(all[i]) && (by == nil || all[i].Suite.Run.ID > by.Suite.Run.ID) {
			by = &all[i]
		}
	}
	return by
}

// replacedBy reports whether by is k's check in a newer run of k's workflow for the same event, as
// merge drops an old failed run (internal/merge/replaced.go): GitHub lists both on the head. A skipped
// check replaces none, and nor does one of another app, whose run is not known.
func (k prsCheck) replacedBy(by prsCheck) bool {
	was, now := k.Suite.Run, by.Suite.Run
	return was != nil && now != nil && k.Name == by.Name && was.Workflow == now.Workflow && was.Event == now.Event &&
		now.ID > was.ID && by.ID > k.ID && by.Conclusion != "SKIPPED"
}

// prsLater is the later of two times.
func prsLater(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
