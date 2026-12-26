package tidy

// origin.go is `tidy --delete-origin`: it deletes each board/* or release/v* branch on origin whose PR
// ended at the branch's tip, and holds the rule board-pr done shares, OriginStates.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// originOpen is a PR that has not ended, as GitHub names it.
const originOpen = "OPEN"

// originHeads is what a branch's full ref starts with.
const originHeads = "refs/heads/"

// originShortLen is how much of a tip a line names, as board-pr done's refusals do.
const originShortLen = 7

// originMostPRs is how many of a branch's PRs one read asks for. gh lists the newest, so a read that gives
// as many may have left out an older one that is still open.
const originMostPRs = 100

// originTo starts the line git push prints before it says why it refused.
const originTo = "To "

// originLimit is what gh says on stderr when a rate limit, the hourly or the secondary, refused it.
var originLimit = regexp.MustCompile(`(?i)rate limit|HTTP 429`)

// originURL is the whole of an https or ssh URL of a GitHub repo, or of ssh's short user@host:owner/repo.
// Its groups are the host (one or the other) and owner/repo, so what they hold is never a user or a token.
var originURL = regexp.MustCompile(`^(?:(?i:https?|ssh)://(?:[^/]*@)?([\w.-]+(?::[0-9]+)?)/+|(?:[^/@:]+@)?([\w.-]+):/?)([\w.-]+/[\w.-]+?)(?:\.git)?/*$`)

// errOriginLimit is a read GitHub's rate limit refused: every later read would fail too.
var errOriginLimit = errors.New("GitHub's rate limit refused a read")

// OriginPR is one PR of gh pr list --json state,headRefOid.
type OriginPR struct {
	State      string `json:"state"`
	HeadRefOid string `json:"headRefOid"`
}

// OriginStates is what a branch's PRs say of the branch at tip: OPEN when any of them is open, else the
// states of the PRs whose head is tip, joined by spaces (an earlier use of the name leaves its PR
// behind), and "" when none is.
func OriginStates(prs []OriginPR, tip string) string {
	var states []string
	for _, p := range prs {
		if p.State == originOpen {
			return originOpen
		}
		if p.HeadRefOid == tip {
			states = append(states, p.State)
		}
	}
	return strings.Join(states, " ")
}

// OriginDeps is what DeleteOrigin runs on: Project's git and gh, each call killed once Bound passes, the
// base_branches setting, which names branches to keep, and its stdout.
type OriginDeps struct {
	Repo     iface.Repo
	CodeHost iface.CodeHost
	Project  string
	Bases    string
	Bound    time.Duration
	Out      io.Writer
}

// originRun is one run: its Deps and origin's repo, which gh's -R takes.
type originRun struct {
	OriginDeps
	repo string
}

// originHead is one branch on origin and the commit ls-remote gave as its tip.
type originHead struct{ branch, tip string }

// DeleteOrigin deletes, on origin, each board/* and release/v* branch that keep finds no reason to keep,
// and prints a line for each branch and then the count. The delete is a lease on the tip ls-remote gave,
// so git refuses it for a branch that moved since. A read or a delete that fails keeps its branch, and
// the run goes on; GitHub's rate limit, or ctx's end, stops it there. It reports whether every branch
// was settled. The error, for an origin originRepo refuses or an ls-remote that failed, means that no gh
// call was made and nothing was deleted.
func DeleteOrigin(ctx context.Context, d OriginDeps) (bool, error) {
	r := originRun{OriginDeps: d}
	repo, err := r.originRepo()
	if err != nil {
		return false, errors.New("tidy: " + err.Error() + ", so nothing was deleted")
	}
	r.repo = repo
	out, err := r.git("ls-remote", "--heads", "origin")
	if err != nil {
		return false, errors.New("tidy: git ls-remote failed, so nothing was deleted: " + err.Error())
	}
	heads := originParse(out)
	if len(heads) == 0 {
		tidySay(d.Out, "no board/* or release/v* branch on origin\n")
		return true, nil
	}
	settled, deleted, total := true, 0, strconv.Itoa(len(heads))
	for i, h := range heads {
		states, why, err := r.keep(ctx, h)
		if ctx.Err() != nil {
			err = errors.New("a signal ended the run")
		}
		if ctx.Err() != nil || errors.Is(err, errOriginLimit) {
			tidySay(d.Out, "stopped at "+h.branch+": "+err.Error()+"; "+strconv.Itoa(len(heads)-i)+" of "+total+" branches left unread\n")
			settled = false
			break
		}
		if err == nil && why == "" {
			err = r.remove(h)
		}
		if err != nil {
			settled, why = false, err.Error()
		}
		if why != "" {
			tidySay(d.Out, "kept "+h.branch+": "+why+"\n")
			continue
		}
		deleted++
		tidySay(d.Out, "deleted "+h.branch+" (its PR "+states+" at tip "+originShort(h.tip)+")\n")
	}
	tidySay(d.Out, "deleted "+strconv.Itoa(deleted)+" of "+total+" board and release branches on origin\n")
	return settled, nil
}

// originRepo is origin's repo for gh, as originName names it. It refuses an origin that pushes anywhere
// but to the repo it fetches from (a pushurl of a fork): the branches and PRs are read from the one, and
// the delete goes to the other. No refusal quotes a URL, which may hold a token. It runs before any call
// that reaches origin, as git's own errors quote a URL's query, and originURL takes none.
func (r originRun) originRepo() (string, error) {
	fetch, err := r.git("remote", "get-url", "origin")
	if err != nil {
		return "", errors.New("origin's URL could not be read: " + err.Error())
	}
	pushes, err := r.git("remote", "get-url", "--push", "--all", "origin")
	if err != nil {
		return "", errors.New("origin's push URL could not be read: " + err.Error())
	}
	repo := originName(strings.TrimSpace(fetch))
	if repo == "" {
		return "", errors.New("origin's URL names no GitHub repo")
	}
	for _, push := range tidyLines(pushes) {
		if originName(push) != repo {
			return "", errors.New("origin pushes to another repo than it fetches from (git remote get-url --push --all origin)")
		}
	}
	return repo, nil
}

// originName is the repo a URL names, one name for all its forms: <host>/<owner>/<repo> in lower case, as
// GitHub reads neither's case, or a path on this machine as it is. It is "" for any other URL. gh's -R
// takes it, on a command line others can read.
func originName(url string) string {
	if strings.HasPrefix(url, "/") {
		return url
	}
	m := originURL.FindStringSubmatch(url)
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1] + m[2] + "/" + m[3])
}

// originParse is the board/* and release/v* branches in ls-remote's lines, "<tip><TAB>refs/heads/<branch>".
func originParse(out string) []originHead {
	var heads []originHead
	for _, line := range tidyLines(out) {
		tip, ref, _ := strings.Cut(line, "\t")
		if b, ok := strings.CutPrefix(ref, originHeads); ok && endBranch.MatchString(b) {
			heads = append(heads, originHead{branch: b, tip: tip})
		}
	}
	return heads
}

// keep is why h stays, "" for a branch to delete, with the states of the PRs on its tip. It stays unless
// a PR on its tip merged or closed, no PR of its own is open and no open PR is stacked on it. A branch
// base_branches names stays too, whatever its PRs say: stories start from it. The error is a read that
// failed, which says nothing of the branch, or errOriginLimit.
func (r originRun) keep(ctx context.Context, h originHead) (states, why string, err error) {
	if slices.Contains(strings.Fields(r.Bases), h.branch) {
		return "", "base_branches names it", nil
	}
	prs, err := originList[OriginPR](ctx, r, "--head", h.branch, "--state", "all", "--json", "state,headRefOid", "--limit", strconv.Itoa(originMostPRs))
	if err == nil && len(prs) >= originMostPRs {
		err = errors.New("its --head read gave " + strconv.Itoa(len(prs)) + " PRs, the most it asks for, so an open one may be missing")
	}
	if err != nil {
		return "", "", err
	}
	states = OriginStates(prs, h.tip)
	if states == originOpen {
		return states, "it has an open PR", nil
	}
	if !strings.Contains(states, EndMerged) && !strings.Contains(states, EndClosed) {
		return states, "no PR has its tip " + originShort(h.tip), nil
	}
	stacked, err := originList[json.RawMessage](ctx, r, "--base", h.branch, "--state", "open", "--json", "number")
	if err == nil && len(stacked) > 0 {
		why = "an open PR is stacked on it"
	}
	return states, why, err
}

// originList is gh pr list for the PRs whose flag, --head or --base, is b. The error is errOriginLimit,
// or names the read that failed or gave no JSON list.
func originList[T any](ctx context.Context, r originRun, flag, b string, rest ...string) ([]T, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Bound)
	defer cancel()
	got := r.CodeHost.Run(ctx, append([]string{"pr", "list", "-R", r.repo, flag, b}, rest...)...)
	what := "its " + flag + " read "
	var prs *[]T
	switch {
	case got.CutShort:
		return nil, errors.New(what + "did not end within " + r.Bound.String())
	case got.Exit != 0 && originLimit.Match(got.Stderr):
		return nil, errOriginLimit
	case got.Exit != 0:
		return nil, errors.New(what + "failed: " + originWhy(string(got.Stderr)))
	case json.Unmarshal(got.Stdout, &prs) != nil || prs == nil:
		return nil, errors.New(what + "gave no JSON list")
	}
	return *prs, nil
}

// remove deletes h on origin under a lease on its tip. It names the full ref: given the short name of a
// branch that is gone, git deletes a tag of that name, which the lease does not cover.
func (r originRun) remove(h originHead) error {
	ref := originHeads + h.branch
	if _, err := r.git("push", "-q", "--force-with-lease="+ref+":"+h.tip, "origin", "--delete", ref); err != nil {
		return errors.New("its delete failed: " + err.Error())
	}
	return nil
}

// git is one git run in Project, and its stdout. The error says why it failed, in git's words if any.
func (r originRun) git(args ...string) (string, error) {
	got, err := r.Repo.Run(iface.GitCall{Dir: r.Project, Bound: r.Bound, Args: args})
	switch {
	case err != nil:
		return "", err
	case got.TimedOut:
		return "", errors.New("git did not end within " + r.Bound.String() + ", so what it did is not known")
	case got.Code != 0:
		return "", errors.New(originWhy(got.Stderr))
	}
	return got.Stdout, nil
}

// originWhy is the first line of stderr that says why a run failed: past git push's "To <url>".
func originWhy(stderr string) string {
	for _, line := range tidyLines(stderr) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, originTo) {
			return line
		}
	}
	return "it gave no reason"
}

// originShort is commit's first originShortLen characters.
func originShort(commit string) string { return commit[:min(len(commit), originShortLen)] }
