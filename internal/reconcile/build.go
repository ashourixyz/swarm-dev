package reconcile

// This file is the part of reconcile and review that ends a merged build, rule for rule from
// bin/lib/board.sh: whether a story's branch merged (branch_merged) and its build may go (kept_build),
// whether the main checkout is behind (has_upstream, behind_upstream), and the closes of the builder,
// the review agent and review's own pane (merged_build, merged_review, handed_review).
// cmd/swarm/reconcile.go runs it, and the review entry (cmd/swarm/review.go) runs HandedReview.

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/agentnames"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/paneagent"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// The bounds used where BuildDeps names none, and git's, which bash gave no bound.
const (
	buildReadWait  = 60 * time.Second  // RECONCILE_READ_WAIT: each gh read
	buildHerdrWait = 30 * time.Second  // HERDR_LIST_WAIT: each herdr call
	buildGitWait   = 120 * time.Second // each git run, a fetch included
)

const (
	buildBranch    = "story/"
	buildReview    = "review-"
	buildNoPRs     = "[]"
	buildHerdrWord = "herdr:"
	buildDie       = "swarm: "
	buildPage      = 100 // the most PRs GitHub's REST API lists in one page
)

// buildHead is a PR head as branch_merged takes one: a full commit SHA.
var buildHead = regexp.MustCompile(`^[0-9a-f]{40}$`)

// buildRateLimit is what gh says on stderr when a rate limit, the hourly or the secondary, refused it.
var buildRateLimit = regexp.MustCompile(`(?i)rate limit`)

// ErrBuildUnread is BranchMerged's and KeptBuild's error for a read that failed (bash's branch_merged
// exit 1 and kept_build exit 2): reconcile then leaves the story as it is and holds the pull.
var ErrBuildUnread = errors.New("the story's build or the PRs on its branch could not be read")

// RateLimitError is a gh read that GitHub's rate limit refused. It is no unread PR: every later read
// would fail too, so reconcile stops on it, unless the read has another form (Batch, branchPR). Resets is
// when the budget resets, in UTC, or "" when GitHub gave no time, as for a secondary limit.
type RateLimitError struct{ Resets string }

// Error says the read was rate-limited and when to run it again.
func (e *RateLimitError) Error() string {
	if e.Resets == "" {
		return "GitHub's rate limit refused a read of the PRs, and gave no reset time; run it again in a few minutes"
	}
	return "GitHub's rate limit refused a read of the PRs; the budget resets at " + e.Resets + ", so run it again after that"
}

// BuildDeps is what this file's rules read and act through. FM reads the board, and its Store and
// ProjectDir are used for the rest. ReposDir and BoardInRepo are bash's REPOS_DIR and BOARD_IN_REPO.
//
// ReadWait bounds each gh read and HerdrWait each herdr call, as bound_herdr bounds them; 0 gives
// RECONCILE_READ_WAIT and HERDR_LIST_WAIT. InHerdr is HERDR_ENV == 1 and PaneID is HERDR_PANE_ID.
//
// Branch is what the batched read gave for story/<slug>: its newest merged PR's URL and head, both - when
// it has none or has one open, both "" when the batch got no answer, and the <owner>/<repo> it was asked
// of, "" when it was not asked and readsNoName when gh did not name the repo in time. Herdr runs herdr
// agent list within a bound. Names is the project's agent records with Claude Code's list; its Store and
// List are set here.
//
// The rest are the closes other packages own. CloseBuilder is close_agent <slug>: kept is
// CLOSE_PANE_KEPT, and the error its die. ClearBuild is clear_build <slug> <why> <prs>. Shut is
// shut_agent, its error a die of close_panes'. Archive is archive_session. CloseWhenIdle starts
// the waiter that closes the pane (idleclose.Start) and gives the start's exit code. Out and Err are bash's stdout and stderr.
type BuildDeps struct {
	FM                  frontmatter.Reader
	ReposDir            string
	BoardInRepo         bool
	Repo                iface.Repo
	Host                iface.CodeHost
	ReadWait, HerdrWait time.Duration
	Branch              func(slug string) (url, head, nwo string)

	InHerdr bool
	PaneID  string
	Herdr   func(bound time.Duration) ([]byte, error)
	Names   agentnames.Deps

	CloseBuilder  func(slug string) (kept bool, err error)
	ClearBuild    func(slug, why, prs string) error
	Shut          func(name string) (closeagent.ShutResult, error)
	Archive       func(name string)
	CloseWhenIdle func(name, pane string) int
	Out, Err      io.Writer
}

// BranchMerged is branch_merged <item>: the URL of the newest merged PR on story/<slug>, when no PR on
// the branch is open and the worktree's HEAD is that PR's head or an ancestor of it, so a worktree that
// holds work the PR did not, or an earlier story's PR under the same slug, gives "". It takes the
// batch's answer, and asks gh itself only for a branch the batch asked for and did not get. A head the
// worktree's repo lacks is fetched from refs/pull/<n>/head first. The error is ErrBuildUnread when gh or
// that fetch failed, or the branch's repo is readsNoName, and a *RateLimitError when GitHub's rate limit
// refused gh by GraphQL and by REST.
func (d BuildDeps) BranchMerged(item string) (string, error) {
	slug := buildSlug(item)
	url, head, nwo := d.Branch(slug)
	if nwo == readsNoName {
		return "", ErrBuildUnread
	}
	if url == "" && nwo != "" {
		var err error
		if url, head, err = d.branchPR(nwo, buildBranch+slug); err != nil {
			return "", err
		}
	}
	if !buildHead.MatchString(head) {
		return "", nil
	}
	wt, ok := d.worktree(item)
	if !ok {
		return "", nil
	}
	if _, ok := d.git(wt, "rev-parse", "-q", "--verify", "HEAD"); !ok {
		return "", nil
	}
	if _, ok := d.git(wt, "cat-file", "-e", head+"^{commit}"); !ok {
		if _, ok := d.git(wt, "fetch", "-q", "origin", "refs/pull/"+path.Base(url)+"/head"); !ok {
			return "", ErrBuildUnread
		}
	}
	if _, ok := d.git(wt, "merge-base", "--is-ancestor", "HEAD", head); !ok {
		return "", nil
	}
	return url, nil
}

// branchPR is branch_merged's own read of branch in the repo nwo: the newest merged PR's URL and head, both
// "" when there is none or a PR on the branch is open. It asks by GraphQL, and by REST once GitHub's rate
// limit refused that.
func (d BuildDeps) branchPR(nwo, branch string) (url, head string, err error) {
	url, head, err = d.branchGraphQL(nwo, branch)
	if boardLimited(err) {
		return d.branchREST(nwo, branch)
	}
	return url, head, err
}

// branchGraphQL is branchPR's read by two gh pr list calls, which spend GraphQL's budget.
func (d BuildDeps) branchGraphQL(nwo, branch string) (url, head string, err error) {
	open, err := d.prList(nwo, branch, "open", "url", "length")
	if err != nil {
		return "", "", err
	}
	row, err := d.prList(nwo, branch, "merged", "url,headRefOid", `.[0] // empty | "\(.url) \(.headRefOid)"`)
	if err != nil || open != "0" {
		return "", "", err
	}
	url, head, _ = strings.Cut(row, " ")
	return url, head, nil
}

// branchREST is branchPR's read by REST. REST's list by head finds no fork's PR, which is right here, as a
// story's branch is the repo's own.
func (d BuildDeps) branchREST(nwo, branch string) (url, head string, err error) {
	open, err := d.pulls(nwo, branch, "open")
	if err != nil || len(open) > 0 {
		return "", "", err
	}
	closed, err := d.pulls(nwo, branch, "closed")
	if err != nil {
		return "", "", err
	}
	for _, pr := range closed { // newest first
		if pr.MergedAt != "" {
			return pr.URL, pr.Head.SHA, nil
		}
	}
	return "", "", nil
}

// buildPull is a PR as REST lists it. MergedAt is "" for one that did not merge.
type buildPull struct {
	URL      string `json:"html_url"`
	MergedAt string `json:"merged_at"`
	Head     struct {
		SHA string `json:"sha"`
	} `json:"head"`
}

// pulls is REST's list of branch's PRs in state, newest first, within ReadWait. The error is ErrBuildUnread
// for a read that failed or a full page, which may have cut the list, and a *RateLimitError when GitHub's
// rate limit refused it.
func (d BuildDeps) pulls(nwo, branch, state string) ([]buildPull, error) {
	wait := cmp.Or(d.ReadWait, buildReadWait)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	owner, _, _ := strings.Cut(nwo, "/")
	res := d.Host.Run(ctx, "api", fmt.Sprintf("repos/%s/pulls?state=%s&head=%s&per_page=%d", nwo, state, url.QueryEscape(owner+":"+branch), buildPage))
	// GraphQL refused this read first, so its reset is the one to name.
	if err := RateLimited(d.Host, res, wait, ghrate.KeyGraphQL, ghrate.KeyREST); err != nil {
		return nil, err
	}
	var prs []buildPull
	if !readsOK(res) || json.Unmarshal(res.Stdout, &prs) != nil || prs == nil || len(prs) >= buildPage {
		return nil, ErrBuildUnread
	}
	return prs, nil
}

// prList is one gh pr list of branch's PRs in state, through jq, within ReadWait: what it printed, less
// its trailing newlines.
func (d BuildDeps) prList(nwo, branch, state, fields, jq string) (string, error) {
	wait := cmp.Or(d.ReadWait, buildReadWait)
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	res := d.Host.Run(ctx, "pr", "list", "-R", nwo, "--head", branch, "--state", state, "--json", fields, "--jq", jq)
	if readsOK(res) {
		return strings.TrimRight(string(res.Stdout), "\n"), nil
	}
	// gh pr list spends GraphQL's budget.
	return "", cmp.Or(RateLimited(d.Host, res, wait, ghrate.KeyGraphQL), ErrBuildUnread)
}

// RateLimited is a *RateLimitError when res is a gh run GitHub's rate limit refused, and nil for any other,
// one that worked included. The reset it names is that of the first budget of keys (ghrate's) that is spent,
// each read through host within wait.
func RateLimited(host iface.CodeHost, res iface.GhResult, wait time.Duration, keys ...string) error {
	if readsOK(res) || !buildRateLimit.Match(res.Stderr) {
		return nil
	}
	for _, key := range keys {
		if _, at, ok := ghrate.Reset(context.Background(), host, wait, key); ok {
			return &RateLimitError{Resets: at}
		}
	}
	return &RateLimitError{}
}

// KeptBuild is kept_build <item>: why a merged story's build must stay, as "<worktree> has ...": its
// worktree has uncommitted changes, or a HEAD no merged PR on its branch holds (BranchMerged). It is ""
// when there is no worktree or no such reason. The error is BranchMerged's, or ErrBuildUnread for a git
// status cut at its bound, which must not read as a clean worktree.
func (d BuildDeps) KeptBuild(item string) (string, error) {
	wt, ok := d.worktree(item)
	if !ok {
		return "", nil
	}
	if info, err := d.FM.Store.Stat(wt); err != nil || !info.IsDir() {
		return "", nil
	}
	status, _ := d.git(wt, "status", "--porcelain")
	if status.Stdout != "" {
		return wt + " has uncommitted changes", nil
	}
	if status.TimedOut {
		return "", ErrBuildUnread
	}
	url, err := d.BranchMerged(item)
	if err != nil || url != "" {
		return "", err
	}
	return wt + " has commits that no merged PR on " + buildBranch + buildSlug(item) + " holds", nil
}

// HasUpstream is has_upstream: the board is in the project's repo and its main checkout has an upstream.
func (d BuildDeps) HasUpstream() bool {
	if !d.BoardInRepo {
		return false
	}
	_, ok := d.gitSaid("rev-parse", "-q", "--verify", "@{upstream}")
	return ok
}

// BehindUpstream is behind_upstream: the main checkout has an upstream and, once fetched, is behind it.
// A fetch that fails is false, said on Err.
func (d BuildDeps) BehindUpstream() bool {
	if !d.HasUpstream() {
		return false
	}
	if _, ok := d.gitSaid("fetch", "-q"); !ok {
		d.warn("reconcile: cannot fetch " + d.FM.ProjectDir + ", so it may be behind its upstream")
		return false
	}
	res, _ := d.gitSaid("rev-list", "-1", "HEAD..@{upstream}")
	return res.Stdout != ""
}

// MergedBuild is merged_build <slug>: it closes the builder when one is open, then the review agent
// (MergedReview), then clears the build, saying so when herdr could not tell whether a builder is open.
// kept is CLOSE_PANE_KEPT: the builder's pane could not be closed, so it may still be working in the
// worktree and the build was not cleared. The error is a die of the close or the clear.
func (d BuildDeps) MergedBuild(slug string) (kept bool, err error) {
	names := d.names()
	builder := agentnames.BuilderState(names.Store, agentnames.Builder{
		InHerdr: d.InHerdr, List: d.agents, State: names.State, Name: agentnames.Cut(slug, names.Max)})
	if builder == agentnames.BuilderOpen {
		if kept, err = d.CloseBuilder(slug); err != nil {
			return kept, err
		}
	}
	d.MergedReview(slug)
	if kept {
		return true, nil
	}
	if err := d.ClearBuild(slug, "the PR of "+slug+" merged", buildNoPRs); err != nil {
		return false, err
	}
	if builder == agentnames.BuilderUnknown {
		d.say("build cleared: " + slug + "'s builder may still be open (herdr cannot list its agents); close its pane with swarm.sh close " + slug)
	}
	return false, nil
}

// MergedReview is merged_review <slug>: it closes review-<slug>, the merged story's review agent, when
// the newest agents.tsv line for its name has role review, this project has it open, every tab record of
// its pane names it in full, and it is idle. One that is working or waiting is left open, said on Err.
// When its pane is the one running this command, it is retired instead, whatever its state, and closes
// once this command has exited. It never fails its caller: what stayed open is said.
func (d BuildDeps) MergedReview(slug string) {
	if !d.InHerdr {
		return
	}
	names, review := d.names(), buildReview+slug
	name := agentnames.Cut(review, names.Max)
	if paneagent.Role(names.Store, names.Agents, name) != paneagent.Review {
		return
	}
	if _, err := d.agents(); err != nil {
		d.say(review + " may still be open (herdr cannot list its agents); close its pane with swarm.sh close " + review)
		return
	}
	pane := buildField(names, name, agentnames.FieldPane)
	if pane == "" || !buildRecorded(names, pane, review) {
		return
	}
	code := 0
	if pane == d.PaneID {
		_, code = d.endOwn(names, review)
	} else {
		state := agentnames.ReadState(names, name)
		if state == "gone" {
			state = buildHerdrWord + buildField(names, name, agentnames.FieldStatus)
		}
		switch state {
		case "idle", buildHerdrWord + "idle", buildHerdrWord + "done":
		default:
			d.warn(review + " is " + strings.TrimPrefix(state, buildHerdrWord) + ", so it was left open; close it once it is done with swarm.sh close " + review)
			return
		}
		code = d.shut(review)
	}
	if code != 0 {
		d.say(fmt.Sprintf("%s was left open (exit %d); close it with swarm.sh close %s", review, code, review))
	}
}

// HandedReview is handed_review <slug>: review's hand-over of a PR to the user, after which
// review-<slug> merges nothing. When this command runs in that agent's own pane (paneagent's rule), the
// agent is retired and its pane closes once this command has exited and its turn has ended. From any
// other pane it does nothing, and asks herdr nothing unless the pane's records name review-<slug>. It
// never fails the review: a herdr that cannot list, a retire or a close that fails is said.
func (d BuildDeps) HandedReview(slug string) {
	if !d.InHerdr || d.PaneID == "" {
		return
	}
	names, review := d.names(), buildReview+slug
	own := paneagent.Pane{Store: names.Store, ID: d.PaneID, State: names.State, AgentsLog: names.Agents,
		Cut: func(name string) string { return agentnames.Cut(name, names.Max) }}
	if own.Recorded(paneagent.Review) != review {
		return
	}
	list, err := d.agents()
	if err != nil || !buildListed(list) {
		d.say(review + " was left open: herdr cannot list its agents; close it with swarm.sh close " + review + " once it is done")
		return
	}
	if own.Name(paneagent.Review, func() []byte { return list }) != review {
		return
	}
	retired, code := d.endOwn(names, review)
	switch {
	case !retired:
		d.say(fmt.Sprintf("%s was left open and not retired (exit %d); close it with swarm.sh close %s once it is done", review, code, review))
	case code != 0:
		d.say(fmt.Sprintf("%s was retired but left open (exit %d); close it with swarm.sh tidy --yes once it is done", review, code))
	}
}

// endOwn retires review, the agent in the pane running this command, archives its session and starts the
// waiter that closes the pane. code is the failed step's exit, 0 for none; retired is false when the
// retire failed, its refusal then said on Err as its die was, and nothing after it ran.
func (d BuildDeps) endOwn(names agentnames.Deps, review string) (retired bool, code int) {
	line, err := agentnames.Retire(names, review)
	if err != nil {
		d.warn(buildDie + err.Error())
		return false, 1
	}
	d.say(line)
	d.Archive(review)
	return true, d.CloseWhenIdle(agentnames.Cut(review, names.Max), d.PaneID)
}

// shut closes review's pane with Shut: 0 once it closed, 1 when it was kept or Shut died.
func (d BuildDeps) shut(review string) int {
	got, err := d.Shut(review)
	if err != nil {
		d.warn(buildDie + err.Error())
	}
	if err != nil || got != closeagent.ShutClosed {
		return 1
	}
	return 0
}

// names is Names over FM's Store, with each herdr call it makes bounded by HerdrWait.
func (d BuildDeps) names() agentnames.Deps {
	n := d.Names
	n.Store = d.FM.Store
	n.Names = buildNames{names: n.Names, wait: d.herdrWait()}
	n.List = func() []byte {
		out, _ := d.agents() // a failed list reads as no agents, as agent_field's || true did
		return out
	}
	return n
}

// agents is one read of herdr's agent list within HerdrWait.
func (d BuildDeps) agents() ([]byte, error) { return d.Herdr(d.herdrWait()) }

func (d BuildDeps) herdrWait() time.Duration { return cmp.Or(d.HerdrWait, buildHerdrWait) }

// buildNames renames herdr's agents within wait, whatever bound Retire asks for.
type buildNames struct {
	names iface.Names
	wait  time.Duration
}

func (n buildNames) RenameAgent(pane, name string, _ time.Duration) error {
	return n.names.RenameAgent(pane, name, n.wait)
}

// buildField is agent_field <name> <field>: a fresh read of herdr's list for this project's agent, ""
// for none or a list that cannot be read.
func buildField(n agentnames.Deps, name, field string) string {
	v, err := agentnames.Field(n.List(), agentnames.OwnPanes(n.Store, n.State), agentnames.Query{Name: name, Field: field})
	if err != nil {
		return ""
	}
	return v
}

// buildRecorded is merged_review's read of the tab records: at least one names pane, and each that does
// names want. Unlike paneagent's rule it takes a name that ends -done, which a story's slug may.
func buildRecorded(n agentnames.Deps, pane, want string) bool {
	files, err := n.Store.Glob(n.State, "*")
	if err != nil {
		return false
	}
	found := false
	for _, f := range files {
		data, err := n.Store.ReadFile(f)
		if err != nil {
			continue
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			w := strings.Fields(line)
			if len(w) != 2 || w[0] != pane {
				continue
			}
			if w[1] != want {
				return false
			}
			found = true
		}
	}
	return found
}

// buildListed is note_agents' check that herdr's answer is an agent list: result.agents is a list.
func buildListed(list []byte) bool {
	v, err := pyjson.Decode(list)
	if err != nil {
		return false
	}
	top, _ := v.(pyjson.Object)
	result, _ := top.Get("result")
	inner, _ := result.(pyjson.Object)
	agents, _ := inner.Get("agents")
	_, ok := agents.([]any)
	return ok
}

// buildSlug is basename <item> .md.
func buildSlug(item string) string { return strings.TrimSuffix(path.Base(item), ".md") }

// worktree is where the item's worktree goes, in the repo its repo: names; false when there is no such
// repo. A repo: that cannot be read is said on Err and reads as none, as bash's $(fm) left it empty.
func (d BuildDeps) worktree(item string) (string, bool) {
	repo, _, err := d.FM.FM(item, "repo")
	if err != nil {
		d.warn(buildDie + err.Error())
	}
	src, err := base.RepoDir(d.FM.Store, d.FM.ProjectDir, d.ReposDir, strings.TrimRight(string(repo), "\n"))
	if err != nil {
		return "", false
	}
	return boardstate.WorktreeFor(src, buildSlug(item)), true
}

// git runs git in dir, true when it exited 0 within buildGitWait.
func (d BuildDeps) git(dir string, args ...string) (iface.GitResult, bool) {
	res, err := d.Repo.Run(iface.GitCall{Dir: dir, Bound: buildGitWait, Args: args})
	return res, err == nil && !res.TimedOut && res.Code == 0
}

// gitSaid is git in the main checkout with its stderr passed to Err, as bash left it.
func (d BuildDeps) gitSaid(args ...string) (iface.GitResult, bool) {
	res, ok := d.git(d.FM.ProjectDir, args...)
	_, _ = io.WriteString(d.Err, res.Stderr)
	return res, ok
}

// say and warn write one line to Out and Err. A write that fails is dropped: no line fails a merge.
func (d BuildDeps) say(line string)  { _, _ = fmt.Fprintln(d.Out, line) }
func (d BuildDeps) warn(line string) { _, _ = fmt.Fprintln(d.Err, line) }
