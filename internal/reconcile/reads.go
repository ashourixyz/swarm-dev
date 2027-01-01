package reconcile

// This file is reconcile's read of the PRs it goes by, rule for rule from bin/lib/board.sh: which PRs
// and branches the board names (reconcile_reads, with pr_key and repo_nwo), the one gh api graphql call
// a repo that reads them (pr_batch, pr_batch_read and PR_BATCH_PY), and a PR's state from that answer or
// from gh pr view (pr_state). cmd/swarm/reconcile.go runs it, through ReadAll in ends.go, which adds the
// reads of the ended board and release PRs.
//
// Where it differs from the bash: each gh call has a deadline, and one GitHub's rate limit refused is a
// *RateLimitError, which ends the read, where bash took it for an unread PR. A graphql call it refused only
// ends the batch: each PR and branch left is then read on its own.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

// readsBatchMax is PR_BATCH_MAX: the most PRs and branches one graphql call asks a repo for.
const readsBatchMax = 50

// The kinds of Read: two as bash's lines name them, and ReadEnd.
const (
	ReadPR     = "pr"
	ReadBranch = "branch"
	ReadEnd    = "end" // the newest PR, in any state, of the branch Name (ends.go)
)

const (
	readsStories = "stories"
	readsEpics   = "epics"
	readsReview  = "review"
	readsBlocked = "blocked"
	readsReady   = "ready"
	readsMerged  = "MERGED"
	readsNone    = "-" // a branch's URL and head when it has no merged PR, or an open one
	readsPRAlias = "p"
	readsMergedA = "h_" // a branch's newest merged PR
	readsOpenA   = "o_" // the count of a branch's open PRs
	readsNoName  = "?"  // the <owner>/<repo> of a repo gh did not name in time
)

var (
	readsPRURL  = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)/pull/([0-9]+)$`)
	readsOrigin = regexp.MustCompile(`^(?:https://(?:[^@/]+@)?github\.com/|git@github\.com:|ssh://git@github\.com/)([A-Za-z0-9._-]+/[A-Za-z0-9._-]+)$`)
	readsNWO    = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
)

// ErrReadsUnread is PRState's error for a PR gh could not read: reconcile then leaves its item as it is
// and holds the pull. A read GitHub's rate limit refused is a *RateLimitError instead.
var ErrReadsUnread = errors.New("gh could not read the PR")

// Read is one thing Batch asks GitHub: the PR Name (its number), the branch story/<Name> or the end of the
// branch Name, by Kind, in the repo NWO, an <owner>/<repo>.
type Read struct{ NWO, Kind, Name string }

// String is the read as reconcile_reads prints it, the order Batch asks in.
func (r Read) String() string { return r.NWO + " " + r.Kind + " " + r.Name }

// ReadsDeps is what this file's rules read through. ReposDir is bash's REPOS_DIR, and WorktreeFor is
// worktree_for. ReadWait bounds each gh call; 0 gives RECONCILE_READ_WAIT. Err is bash's stderr. nwos is
// the <owner>/<repo> of each repo read so far, which ReadAll sets so that no repo is named twice.
type ReadsDeps struct {
	FM          frontmatter.Reader
	ReposDir    string
	Repo        iface.Repo
	Host        iface.CodeHost
	ReadWait    time.Duration
	WorktreeFor func(repoDir, slug string) string
	Err         io.Writer
	nwos        map[string]string
}

// PRStates is what Batch read, bash's PR_STATES and BRANCH_ASKED. The zero value is a batch that read
// nothing.
type PRStates struct {
	prs      map[string]string    // "<owner>/<repo>#<number>": the PR's state
	branches map[string][2]string // a story's slug: its newest merged PR's URL and head, or readsNone twice
	asked    map[string]string    // a story's slug: the <owner>/<repo> its branch was asked of
	ends     map[string]tidy.End  // a branch asked for its end and answered: its newest PR, with no State for none
}

// Branch is what the batch gave for story/<slug>, as BuildDeps.Branch takes it.
func (s PRStates) Branch(slug string) (url, head, nwo string) {
	b := s.branches[slug]
	return b[0], b[1], s.asked[slug]
}

// PRKey is pr_key <url>: the <owner>/<repo> and number of a GitHub PR's URL; false for any other.
func PRKey(url string) (nwo, number string, ok bool) {
	m := readsPRURL.FindStringSubmatch(url)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// RepoNWO is repo_nwo <repo-dir>: the repo's <owner>/<repo>, from its origin URL when that is a
// github.com one, else asked of gh. It is "" when neither gives one, and readsNoName when gh was cut at
// its deadline, so whether the repo is on GitHub is not known. The error is a *RateLimitError.
func (d ReadsDeps) RepoNWO(dir string) (string, error) {
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: buildGitWait, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || res.TimedOut || res.Code != 0 {
		return "", nil
	}
	url, nwo := strings.TrimRight(res.Stdout, "\n"), ""
	if m := readsOrigin.FindStringSubmatch(url); m != nil {
		nwo = strings.TrimSuffix(m[1], ".git")
	} else {
		got, err := d.gh("repo", "view", url, "--json", "nameWithOwner", "-q", ".nameWithOwner")
		if err != nil {
			return "", err
		}
		if got.CutShort {
			return readsNoName, nil
		}
		if !readsOK(got) {
			return "", nil
		}
		nwo = strings.TrimRight(string(got.Stdout), "\n")
	}
	if !readsNWO.MatchString(nwo) {
		return "", nil
	}
	return nwo, nil
}

// Reads is reconcile_reads: each PR on the prs: line of an item in review, or of a story ready or held
// (blocked), and the branch of each story whose worktree is there, but one in review with a prs: line or
// held with none. Each repo's origin is read once. A story whose repo cannot be found, or is not on
// GitHub, asks for no branch. One whose repo gh did not name in time asks for its branch in the repo
// readsNoName, which BranchMerged fails as unread. The error is RepoNWO's.
func (d ReadsDeps) Reads() ([]Read, error) {
	var reads []Read
	if d.nwos == nil {
		d.nwos = map[string]string{}
	}
	for _, dir := range []string{readsStories, readsEpics} {
		files, err := graph.BoardFiles(d.FM.Store, d.FM.Board, dir)
		if err != nil {
			d.warn(err)
		}
		for _, f := range files {
			prs, branch := d.item(f, dir == readsStories)
			reads = append(reads, prs...)
			if !branch {
				continue
			}
			nwo, err := d.branchRepo(f)
			if err != nil {
				return nil, err
			}
			if nwo != "" {
				reads = append(reads, Read{nwo, ReadBranch, buildSlug(f)})
			}
		}
	}
	return reads, nil
}

// branchRepo is the <owner>/<repo> to ask for the story file's branch, or "" when its repo cannot be
// found, its worktree is not there, or the repo is not on GitHub.
func (d ReadsDeps) branchRepo(file string) (string, error) {
	src, err := base.RepoDir(d.FM.Store, d.FM.ProjectDir, d.ReposDir, d.fm(file, "repo"))
	if err != nil {
		return "", nil
	}
	if _, err := d.FM.Store.Stat(d.WorktreeFor(src, buildSlug(file))); err != nil {
		return "", nil
	}
	return d.nwo(src)
}

// nwo is RepoNWO, asked once for each repo: nwos keeps the answer.
func (d ReadsDeps) nwo(dir string) (string, error) {
	if nwo, seen := d.nwos[dir]; seen {
		return nwo, nil
	}
	nwo, err := d.RepoNWO(dir)
	d.nwos[dir] = nwo
	return nwo, err
}

// item is what the item's own file asks for: the PRs on its prs: line, and whether its branch is read
// too when its build is in place.
func (d ReadsDeps) item(file string, story bool) (prs []Read, branch bool) {
	status := d.fm(file, "status")
	if status != readsReview && (!story || status != readsBlocked && status != readsReady) {
		return nil, false
	}
	line := d.fm(file, "prs")
	for url := range strings.FieldsSeq(line) {
		if nwo, number, ok := PRKey(url); ok {
			prs = append(prs, Read{nwo, ReadPR, number})
		}
	}
	if line == "" {
		return nil, story && status != readsBlocked
	}
	// A held or readied story's branch too: KeptBuild checks that a merged PR holds its worktree.
	return prs, status != readsReview
}

// Batch is pr_batch <reads>: one gh api graphql call for each repo, or each readsBatchMax of its reads.
// A repo with one PR to read is left to PRState, as gh pr view costs the same one call. A call that
// fails, or leaves out a PR or branch, adds nothing for it: PRState then reads that PR on its own, and
// BranchMerged that branch. A call GitHub's rate limit refused adds nothing either, and is the last one made,
// as the limit would refuse the next too. A branch of the repo readsNoName is noted as asked and not read.
// A repo with an end to ask is always read.
func (d ReadsDeps) Batch(reads []Read) PRStates {
	s := PRStates{prs: map[string]string{}, branches: map[string][2]string{}, asked: map[string]string{}, ends: map[string]tidy.End{}}
	count, always := map[string]int{}, map[string]bool{}
	for _, r := range reads {
		count[r.NWO]++
		if r.Kind != ReadPR {
			always[r.NWO] = true
		}
		if r.Kind == ReadBranch {
			s.asked[r.Name] = r.NWO
		}
	}
	// Sorted as sort -u sorts the lines, which keeps a repo's reads together.
	sorted := slices.SortedFunc(slices.Values(reads), func(a, b Read) int { return cmp.Compare(a.String(), b.String()) })
	sorted = slices.DeleteFunc(slices.Compact(sorted), func(r Read) bool {
		return r.NWO == readsNoName || count[r.NWO] == 1 && !always[r.NWO]
	})
	for len(sorted) > 0 {
		nwo, n := sorted[0].NWO, 1
		for n < len(sorted) && n < readsBatchMax && sorted[n].NWO == nwo {
			n++
		}
		if d.batchRead(s, nwo, sorted[:n]) != nil {
			break
		}
		sorted = sorted[n:]
	}
	return s
}

// readsFields is the graphql fields for reads, one alias a PR (p<number>) and two a branch, the slug's
// - written _: its newest merged PR, and a count of its open ones, which no window of merged ones hides.
// An end has one, e<its place among the ends>, as its branch holds characters an alias may not.
func readsFields(reads []Read) string {
	var q strings.Builder
	for i, branch := range endsAsked(reads) {
		q.WriteString(endsField(i, branch))
	}
	for _, r := range reads {
		if r.Kind == ReadEnd {
			continue
		}
		if r.Kind == ReadPR {
			fmt.Fprintf(&q, " %s%s: pullRequest(number: %s) { state }", readsPRAlias, r.Name, r.Name)
			continue
		}
		alias, branch := strings.ReplaceAll(r.Name, "-", "_"), buildBranch+r.Name
		fmt.Fprintf(&q, ` %s%s: pullRequests(headRefName: "%s", states: MERGED, first: 1, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { url headRefOid } }`, readsMergedA, alias, branch)
		fmt.Fprintf(&q, ` %s%s: pullRequests(headRefName: "%s", states: OPEN) { totalCount }`, readsOpenA, alias, branch)
	}
	return q.String()
}

// batchRead is pr_batch_read: one graphql read of reads, all in nwo, added to s. GitHub answers a moved
// repo under its old name too. gh exits non-zero when it could not resolve a field, with the rest in its
// answer, so that answer is still read, but for its ends; one cut short is not. The error is a
// *RateLimitError, and s then holds nothing of the answer.
func (d ReadsDeps) batchRead(s PRStates, nwo string, reads []Read) error {
	owner, name, _ := strings.Cut(nwo, "/")
	res, err := d.gh("api", "graphql", "-f", fmt.Sprintf(`query=query { repository(owner: "%s", name: "%s") {%s } }`, owner, name, readsFields(reads)))
	if err != nil {
		return err
	}
	var ends []string
	if readsOK(res) {
		ends = endsAsked(reads)
	}
	if !res.CutShort {
		s.add(nwo, ends, res.Stdout)
	}
	return nil
}

// readsAlias is one alias of the answer, whichever kind it is.
type readsAlias struct {
	State      string `json:"state"`
	TotalCount int    `json:"totalCount"`
	Nodes      []struct {
		URL   string `json:"url"`
		State string `json:"state"`
		Head  string `json:"headRefOid"`
	} `json:"nodes"`
}

// add is PR_BATCH_PY over nwo's answer. A null alias, one gh could not resolve, adds nothing, and nor
// does an answer that is not graphql's JSON. A merged PR is kept under the repo its own URL names too,
// which is the repo's name now when it has moved. ends is the branches whose ends are read from it, in the
// order of their aliases; each goes to s.ends alone, never to the PRs or the story branches.
func (s PRStates) add(nwo string, ends []string, answer []byte) {
	var got struct {
		Data struct {
			Repository map[string]*readsAlias `json:"repository"`
		} `json:"data"`
	}
	if json.Unmarshal(answer, &got) != nil {
		return
	}
	aliases := got.Data.Repository
	for i, branch := range ends {
		if e, ok := endsRow(branch, aliases[endsAlias(i)]); ok {
			s.ends[branch] = e
		}
	}
	for _, alias := range slices.Sorted(maps.Keys(aliases)) {
		a := aliases[alias]
		if a == nil {
			continue
		}
		if key, ok := strings.CutPrefix(alias, readsMergedA); ok {
			s.addBranch(strings.ReplaceAll(key, "_", "-"), a, aliases[readsOpenA+key])
		} else if number, ok := strings.CutPrefix(alias, readsPRAlias); ok && a.State != "" {
			s.prs[nwo+"#"+number] = a.State
		}
	}
}

// addBranch adds story/<slug>'s newest merged PR, or none when it has none or has one open. With no
// count of its open ones (a null alias) the branch stays unread.
func (s PRStates) addBranch(slug string, merged, open *readsAlias) {
	switch {
	case open == nil:
	case open.TotalCount > 0 || len(merged.Nodes) == 0:
		s.branches[slug] = [2]string{readsNone, readsNone}
	default:
		pr := merged.Nodes[0]
		s.branches[slug] = [2]string{pr.URL, pr.Head}
		if nwo, number, ok := PRKey(pr.URL); ok {
			s.prs[nwo+"#"+number] = readsMerged
		}
	}
}

// PRState is pr_state <url>: the PR's state as gh gives it (OPEN, CLOSED or MERGED), from the batch with
// no call, else from gh pr view, whose stderr goes to Err. The error is ErrReadsUnread when gh cannot
// read it or is cut at its deadline, and a *RateLimitError when GitHub's rate limit refused it.
func (d ReadsDeps) PRState(s PRStates, url string) (string, error) {
	if nwo, number, ok := PRKey(url); ok && s.prs[nwo+"#"+number] != "" {
		return s.prs[nwo+"#"+number], nil
	}
	res, err := d.gh("pr", "view", url, "--json", "state")
	if err != nil {
		return "", err
	}
	_, _ = d.Err.Write(res.Stderr)
	var pr readsAlias
	if !readsOK(res) || json.Unmarshal(res.Stdout, &pr) != nil || pr.State == "" {
		return "", ErrReadsUnread
	}
	return pr.State, nil
}

// gh is one gh call within ReadWait. The error is only a *RateLimitError, for a call that failed on
// GitHub's rate limit; the caller judges any other failure. The reset it names is the GraphQL budget's,
// which these calls spend, else REST's, each when it is spent.
func (d ReadsDeps) gh(args ...string) (iface.GhResult, error) {
	wait := cmp.Or(d.ReadWait, buildReadWait)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	res := d.Host.Run(ctx, args...)
	return res, RateLimited(d.Host, res, wait, ghrate.KeyGraphQL, ghrate.KeyREST)
}

// readsOK reports whether gh ran to its end and exited 0.
func readsOK(res iface.GhResult) bool {
	return res.NoStart == nil && !res.CutShort && res.Signal == 0 && res.Exit == 0
}

// fm is $(fm <file> <key>): a value that cannot be read is said on Err and reads as none.
func (d ReadsDeps) fm(file, key string) string {
	v, _, err := d.FM.FM(file, key)
	if err != nil {
		d.warn(err)
	}
	return strings.TrimRight(string(v), "\n")
}

// warn writes err as a line to Err. A write that fails is dropped: no line fails a merge.
func (d ReadsDeps) warn(err error) { _, _ = fmt.Fprintln(d.Err, buildDie+err.Error()) }
