package next

// waitboardpr.go is status's and swarm.sh waits' board PR rows under Waiting on you: an open board or release PR the user
// merges. next's gate and the lead queue read WaitingOnUser, which does not have these rows.
//
// Who merges a PR decides its row. Under merge = human it is the user, unless an HLD's grants make it the
// swarm's (Granted). A PR that is the swarm's becomes the user's once merge held it, which its last merge
// line in events.tsv says. Nothing here asks gh, so an open PR is a branch board-pr or a release pushed
// and still has a worktree for.

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/eventsoutcome"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
	"github.com/redscaresu/swarm-dev/internal/tidy"
)

const (
	waitBoardPRRow       = "  board PR open: "
	waitBoardPRUnchecked = "  board PRs: not checked: "
	waitBoardPRNoLink    = "no link, as origin names no GitHub repo"
	waitBoardPRGitHub    = "https://github.com/"
	waitBoardPRSearch    = "/pulls?q=is:open+head:"

	waitBoardPRLocal  = "refs/heads/"
	waitBoardPROrigin = "refs/remotes/origin/"
	// waitBoardPRFormat is a line a ref: its name, its commit and the worktree it is checked out in.
	waitBoardPRFormat = "%(refname)%09%(objectname)%09%(worktreepath)"
	waitBoardPRFields = 3

	waitBoardPRHeld = "held:"
	// waitBoardPRFreeze starts the one hold that waits on the lead: it lifts a release freeze itself.
	waitBoardPRFreeze = "held: release freeze"

	// waitBoardPRBound bounds each git read, all local.
	waitBoardPRBound = 10 * time.Second
)

// waitBoardPRBranch is a branch of a board PR or a release, which lives in the project's own repo.
var waitBoardPRBranch = regexp.MustCompile(`^(?:board/|release/v).`)

// WaitBoardPRRef is a pushed branch with a worktree: its name, and the commit origin had it at when this
// clone last pushed or fetched it.
type WaitBoardPRRef struct{ Branch, Tip string }

// WaitBoardPRs is what Rows reads. Base is this clone's ref of the branch the board's PRs go into. Listed is WaitingOnUser's rows: a PR one of them names gets no second
// row. Human is merge = human. Granted says an HLD's grants make the branch's PR the swarm's to merge;
// Rows asks it only under Human, and a check that fails is false, as a PR the user may have to merge is
// never left out.
type WaitBoardPRs struct {
	Repo    iface.Repo
	Store   iface.Store
	Project string
	Base    string
	Listed  []string
	Human   bool
	Granted func(WaitBoardPRRef) bool
	// History, when it is there, makes Rows read no git log, for a caller that lists often and checks a PR before it
	// tells the user of it. It says that only history can tell whose merge the PR is, so Rows gives the user's row
	// and a held one's both, and a held PR keeps its row though the base may have it.
	History func(WaitBoardPRRef) bool
}

// Rows is a row for each open board or release PR that waits on the user's merge, in the branches' order:
//
//	board PR open: <branch>, <GitHub's search for that branch's open PR>
//
// then one for each PR the swarm was to merge and merge held, as its merge line gives it:
//
//	board PR open: <PR URL>
//
// That line names no branch, so a held PR the lead merged with --lead has a row here too. A project in no
// git repo has none. When git cannot list the branches the one row says so, and every read that failed is
// in the error.
func (d WaitBoardPRs) Rows() ([]string, error) {
	if _, err := d.Store.Stat(d.Project + "/.git"); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	refs, err := d.pushed()
	if err != nil {
		return []string{waitBoardPRUnchecked + err.Error()}, err
	}
	ends, err := tidy.ReadEnds(d.Store, d.Project) // an unread file ends no PR, so each keeps its row
	listed := strings.Join(d.Listed, "\n") + "\n"
	var mine []string
	swarms := false
	for _, r := range refs {
		// An end at another commit is an earlier PR's, whose branch name this one has again.
		if ends[r.Branch].Head == r.Tip || waitBoardPRListed(listed, r.Branch) {
			continue
		}
		unsure := d.History != nil && d.History(r)
		if d.Human && (unsure || !d.Granted(r)) {
			mine = append(mine, r.Branch)
			if !unsure {
				continue
			}
		}
		swarms = true
	}
	if len(mine) == 0 && !swarms {
		return nil, err
	}
	origin, oerr := d.git("remote", "get-url", "origin")
	repo := storyprs.OriginRepo(origin)
	rows := make([]string, 0, len(mine))
	for _, b := range mine {
		rows = append(rows, waitBoardPRRow+b+", "+WaitBoardPRLink(repo, b))
	}
	if !swarms || repo == "" {
		return rows, errors.Join(err, oerr)
	}
	held, herr := d.held(repo, ends)
	for _, u := range held {
		rows = append(rows, waitBoardPRRow+u)
	}
	return rows, errors.Join(err, oerr, herr)
}

// WaitBoardPRLink is GitHub's search for the open PR of repo (owner/name) whose head is branch, or why there
// is no link when repo is "".
func WaitBoardPRLink(repo, branch string) string {
	if repo == "" {
		return waitBoardPRNoLink
	}
	return waitBoardPRGitHub + repo + waitBoardPRSearch + strings.ReplaceAll(url.QueryEscape(branch), "%2F", "/")
}

// pushed is each board/* and release/v* branch that is checked out in a worktree and that origin has, in
// git's order. board-pr and the release arm push a branch to open its PR, and take the worktree away once
// that PR ended.
func (d WaitBoardPRs) pushed() ([]WaitBoardPRRef, error) {
	args := []string{"for-each-ref", "--format=" + waitBoardPRFormat}
	for _, side := range []string{waitBoardPRLocal, waitBoardPROrigin} {
		args = append(args, side+"board", side+"release")
	}
	out, err := d.git(args...)
	if err != nil {
		return nil, err
	}
	var trees []string
	tips := map[string]string{}
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.SplitN(line, "\t", waitBoardPRFields)
		if len(f) != waitBoardPRFields {
			continue
		}
		if b, ok := strings.CutPrefix(f[0], waitBoardPROrigin); ok {
			tips[b] = f[1]
		} else if b := strings.TrimPrefix(f[0], waitBoardPRLocal); f[2] != "" && waitBoardPRBranch.MatchString(b) {
			trees = append(trees, b)
		}
	}
	var refs []WaitBoardPRRef
	for _, b := range trees {
		if tip := tips[b]; tip != "" {
			refs = append(refs, WaitBoardPRRef{Branch: b, Tip: tip})
		}
	}
	return refs, nil
}

// waitBoardPRListed reports whether listed, WaitingOnUser's rows each ending in a newline, has the row for
// branch's PR: the plan and finish PRs of an HLD, and a stage's.
func waitBoardPRListed(listed, branch string) bool {
	row := ""
	if hld, ok := strings.CutPrefix(branch, "board/plan-"); ok {
		row = "  plan PR awaiting merge: " + hld
	} else if hld, ok := strings.CutPrefix(branch, "board/finish-"); ok {
		row = "  finish PR awaiting merge: " + hld
	} else if stage, ok := strings.CutPrefix(branch, "board/stage-v"); ok {
		row = "  stage PR awaiting merge: v" + strings.ReplaceAll(stage, "-", ".")
	}
	return row != "" && strings.Contains("\n"+listed, "\n"+row+"\n")
}

// held is the URL of each PR of repo (owner/name, lower case) whose last merge line in events.tsv holds it
// for the user, in the order merge first saw them. merge logs a URL for a PR no story lists. One that has
// ended is left out: ends has it, or the base does, as the user's own merge writes no merge line.
//
// ponytail: a held PR closed unmerged whose branch is gone keeps its row while another board PR is open.
// A branch on the merge line would end it.
func (d WaitBoardPRs) held(repo string, ends map[string]tidy.End) ([]string, error) {
	data, err := d.Store.ReadFile(d.Project + holdEventsLog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	pr := regexp.MustCompile(`^https://github\.com/` + regexp.QuoteMeta(repo) + `/pull/([0-9]+)$`)
	last := map[string]string{}
	var order []string
	for _, row := range FrontEventRows(data) {
		if len(row) <= holdColTarget || row[holdColCommand] != holdEvMerge || !pr.MatchString(strings.ToLower(row[holdColTarget])) {
			continue
		}
		u := row[holdColTarget]
		if _, seen := last[u]; !seen {
			order = append(order, u)
		}
		last[u] = eventsoutcome.Outcome(row)
	}
	ended := map[string]bool{}
	for _, e := range ends {
		ended[e.URL] = true
	}
	var urls, numbers []string
	for _, u := range order {
		if strings.HasPrefix(last[u], waitBoardPRHeld) && !strings.HasPrefix(last[u], waitBoardPRFreeze) && !ended[u] {
			urls = append(urls, u)
			numbers = append(numbers, pr.FindStringSubmatch(strings.ToLower(u))[1])
		}
	}
	if len(urls) == 0 || d.History != nil {
		return urls, nil
	}
	merged, err := d.merged(numbers)
	open := urls[:0]
	for i, u := range urls {
		if !merged[numbers[i]] {
			open = append(open, u)
		}
	}
	return open, err
}

// merged is which of the PRs numbered so have a commit on Base, as this clone last fetched it, by the subject GitHub gives a squash, "<title> (#<n>)", or a merge commit.
func (d WaitBoardPRs) merged(numbers []string) (map[string]bool, error) {
	args := []string{"log", "--fixed-strings", "--format=%s"}
	for _, n := range numbers {
		args = append(args, "--grep=(#"+n+")", "--grep=Merge pull request #"+n+" from ")
	}
	out, err := d.git(append(args, d.Base, "--")...)
	if err != nil {
		return nil, err
	}
	merged := map[string]bool{}
	for subject := range strings.SplitSeq(out, "\n") {
		for _, n := range numbers {
			if strings.HasSuffix(subject, " (#"+n+")") || strings.HasPrefix(subject, "Merge pull request #"+n+" from ") {
				merged[n] = true
			}
		}
	}
	return merged, nil
}

// git is the stdout of one git run in the project, less its newlines at the end.
func (d WaitBoardPRs) git(args ...string) (string, error) {
	what := "git " + args[0]
	got, err := d.Repo.Run(iface.GitCall{Dir: d.Project, Bound: waitBoardPRBound, Args: args})
	switch {
	case err != nil:
		return "", fmt.Errorf("%s could not start: %w", what, err)
	case got.TimedOut:
		return "", fmt.Errorf("%s ran out of time", what)
	case got.Code != 0:
		return "", fmt.Errorf("%s exited %d", what, got.Code)
	}
	return strings.TrimRight(got.Stdout, "\n"), nil
}
