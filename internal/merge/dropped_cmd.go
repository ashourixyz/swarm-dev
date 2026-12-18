package merge

// dropped_cmd.go is dropped_lines and merged_parent (bin/lib/merge.sh), rule for rule: the dropped-lines
// command's reads around the check, from its arguments to its lines and exit. Nothing runs it yet: the
// dropped-switch story's dropped-lines entry runs it in place of bash's dropped_lines, and its
// _dropped-hold entry runs it for merge's hold.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// droppedCmdUsage is the command's usage stop.
const droppedCmdUsage = droppedCmdWho + ": usage: swarm.sh dropped-lines [--story <slug>] <owner/repo> <n> <40-character head SHA> <base>"

const (
	droppedCmdWho     = "dropped-lines" // what starts every stop, PRFetch's too
	droppedCmdArgc    = 4               // <owner/repo> <n> <head> <base>, after any --story <slug>
	droppedCmdStop    = 2               // every stop's exit, as swarm.sh's EXIT trap makes it
	droppedCmdNothing = "it printed nothing"
	// droppedCmdPRs is jq over commits/<sha>/pulls: the merge commit of each PR that merged.
	droppedCmdPRs = ".[] | select(.merged_at != null) | .merge_commit_sha"
)

var (
	droppedCmdSlug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	droppedCmdRepo = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)
	droppedCmdN    = regexp.MustCompile(`^[0-9]+$`)
	droppedCmdBase = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	// droppedCmdBreaks makes the check's error one line, as the _dropped-lines entry's die does.
	droppedCmdBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")
)

// DroppedCmdDeps are what DroppedCmd reads through. Fetch is PRFetch's, and its Repo, Host, Nap and Stop
// run every other git and gh read here too: the PR's commits, the merges, git's version and the PRs
// that hold a merge's second parent. Check is merge.Dropped's, run in-process. Origin is OriginRepo's,
// for the --own check. BaseMerged is base_merged for any story's PR, BaseResolved base_resolved: each
// says whether events.tsv records the merge so.
type DroppedCmdDeps struct {
	Fetch                    PRFetchDeps
	Check                    DroppedDeps
	Origin                   OriginReads
	BaseMerged, BaseResolved func(sha string) bool
}

// DroppedCmdOpts are what bash's dropped_lines read from swarm.sh's globals. Project is the project's
// folder, whose origin OriginRepo names; BoardInRepo is BOARD_IN_REPO, and BoardRel board_rel: "" for a
// board at the project's root, else its path in the project and a /. Wait is BASE_MOVED_WAIT's seconds,
// which every gh read and the origin read take; Fetch and FetchSpec are DROPPED_FETCH_WAIT's, as
// PRFetchArgs takes them; GitMin is DROPPED_GIT_MIN; ID keeps this run's refs from another's (bash's $$).
type DroppedCmdOpts struct {
	Project, BoardRel string
	BoardInRepo       bool
	Wait              int
	Fetch             func() time.Duration
	FetchSpec         string
	GitMin, ID        string
}

// DroppedCmdResult is what the command prints and its exit: Lines on stdout, and on stderr each of
// Stderr after "swarm: ", the last of them the stop. Code is 0 with nothing dropped, 1 with dropped
// lines, and 2 for the check's own stop (its one line on stdout) and every other stop.
type DroppedCmdResult struct {
	Lines, Stderr []string
	Code          int
}

// droppedCmdArgs is the command line: the --story slug ("" with none), then the four arguments.
type droppedCmdArgs struct {
	story, repo, n, head, base, url string
}

// droppedCmdStopf is the stop whose line is `dropped-lines: ` and then format with args, as die wrote it.
func droppedCmdStopf(format string, args ...any) error {
	return errors.New(droppedCmdWho + ": " + fmt.Sprintf(format, args...))
}

// DroppedCmd is dropped_lines on args, `[--story <slug>] <owner/repo> <n> <head> <base>`: the base lines
// PR <n>'s own merge commits dropped, read only. It stops unless gh lists <head> among the PR's commits
// (every page, through NetRead within Wait, gh's stdout alone read), then fetches the PR's head and
// <base> (PRFetch, as dropped-lines), whose refs it deletes on every return. The merges on <head>'s
// first-parent chain since the fetched base are scanned, but those BaseMerged names and BaseResolved
// does not; with none left it exits 0 with no scan. Else, with git at GitMin or newer, it runs the check
// in-process with --own <BoardRel>stories/<slug>.md when a story is named, the board is in the repo and
// OriginRepo names <owner/repo>, --pr <url>, each merge left and each --merged pair droppedCmdParent
// gives, and maps its exit (droppedCmdExit).
func DroppedCmd(d DroppedCmdDeps, o DroppedCmdOpts, args []string) DroppedCmdResult {
	a, ok := droppedCmdParse(args)
	if !ok {
		return droppedCmdStopped(errors.New(droppedCmdUsage))
	}
	if err := droppedCmdListed(d, o, a); err != nil {
		return droppedCmdStopped(err)
	}
	f, err := PRFetch(d.Fetch, PRFetchArgs{Who: droppedCmdWho, Repo: a.repo, N: a.n, Head: a.head, Base: a.base, ID: o.ID,
		Fetch: o.Fetch, FetchSpec: o.FetchSpec, Moved: o.Wait})
	if err != nil {
		return droppedCmdStopped(err)
	}
	defer DropRefs(d.Fetch.Drop, f.Dir, f.Ref)
	res, err := droppedCmdScan(d, o, a, f)
	if err != nil {
		return droppedCmdStopped(err)
	}
	return res
}

// droppedCmdParse reads args as dropped_lines' checks do, or says they are not its usage.
func droppedCmdParse(args []string) (droppedCmdArgs, bool) {
	var a droppedCmdArgs
	if len(args) > 0 && args[0] == droppedHoldStoryFlag {
		if len(args) < 2 || !droppedCmdSlug.MatchString(args[1]) {
			return a, false
		}
		a.story, args = args[1], args[2:]
	}
	if len(args) != droppedCmdArgc || !droppedCmdRepo.MatchString(args[0]) || !droppedCmdN.MatchString(args[1]) ||
		!droppedHoldSHA.MatchString(args[2]) || !droppedCmdBase.MatchString(args[3]) {
		return a, false
	}
	a.repo, a.n, a.head, a.base = args[0], args[1], args[2], args[3]
	a.url = "https://github.com/" + a.repo + "/pull/" + a.n
	return a, true
}

// droppedCmdListed stops unless gh lists a.head among the PR's commits: a list cut by its wait, one that
// fails (naming its last line) and one without the head each stop.
func droppedCmdListed(d DroppedCmdDeps, o DroppedCmdOpts, a droppedCmdArgs) error {
	got, err := droppedCmdGh(d, o, "api", "--paginate", "repos/"+a.repo+"/pulls/"+a.n+"/commits?per_page=100", "--jq", ".[].sha")
	switch {
	case err != nil:
		return droppedCmdStopf("gh cannot list %s's commits: %v", a.url, err)
	case got.Code == NetCut:
		return droppedCmdStopf("gh did not list %s's commits within %ds", a.url, o.Wait)
	case got.Code != 0:
		return droppedCmdStopf("gh cannot list %s's commits: %s", a.url, droppedCmdLast(got))
	}
	for line := range strings.SplitSeq(got.Stdout, "\n") {
		if line == a.head {
			return nil
		}
	}
	return droppedCmdStopf("%s is not among %s's commits as gh lists them: the PR's head moved", a.head, a.url)
}

// droppedCmdScan is dropped_lines from the fetch on: the merges to scan, git's version, the --own and
// --merged arguments, and the check's run.
func droppedCmdScan(d DroppedCmdDeps, o DroppedCmdOpts, a droppedCmdArgs, f PRFetched) (DroppedCmdResult, error) {
	g := droppedGit{repo: d.Fetch.Repo, dir: f.Dir}
	r := g.run("rev-list", "--first-parent", "--merges", "--reverse", f.Tip+".."+a.head, "--")
	if r.code != 0 {
		return DroppedCmdResult{}, droppedCmdStopf("git cannot list the merges in %s (%s)..%s", a.base, droppedShort(f.Tip), droppedShort(a.head))
	}
	var keep []string
	for _, m := range strings.Fields(string(r.stdout)) {
		if !d.BaseMerged(m) || d.BaseResolved(m) {
			keep = append(keep, m)
		}
	}
	if len(keep) == 0 {
		return DroppedCmdResult{}, nil
	}
	if ver, ok := RemergeGit(d.Fetch.Repo, o.GitMin); !ok {
		if ver == "" {
			ver = RemergeUnknown
		}
		return DroppedCmdResult{}, droppedCmdStopf("git %s is below %s, the first with git show --remerge-diff, which the scan of %s's merges reads: update git",
			ver, o.GitMin, a.url)
	}
	args := []string{f.Dir, f.Tip, a.head}
	if droppedCmdOwn(d, o, a) {
		args = append(args, droppedOwnFlag, o.BoardRel+"stories/"+a.story+".md")
	}
	args = append(append(args, droppedPRFlag, a.url), keep...)
	for _, m := range keep {
		pairs, err := droppedCmdParent(d, o, g, a.repo, f.Tip, m)
		if err != nil {
			return DroppedCmdResult{}, err
		}
		for _, p := range pairs {
			args = append(args, droppedMergedFlag, p)
		}
	}
	res, err := droppedCmdCheck(d.Check, args)
	return droppedCmdExit(res, err), nil
}

// droppedCmdOwn reports whether the PR's own story file is in its repo: a story is named, the board is
// in the project's repo and OriginRepo names a.repo, in lower case. When it names none, the file counts
// as any other.
func droppedCmdOwn(d DroppedCmdDeps, o DroppedCmdOpts, a droppedCmdArgs) bool {
	if a.story == "" || !o.BoardInRepo {
		return false
	}
	own, cause := OriginRepo(d.Origin, o.Project, time.Duration(max(o.Wait, 1))*time.Second)
	return cause == nil && own == prHLDLower(a.repo)
}

// droppedCmdParent is merged_parent: `<second parent>:<squash>`, one per merged PR that holds the second
// parent of merge m, whose merge commit is on tip, when m has two parents and neither is on tip (a
// stacked build's merge of a parent's branch). Nothing for any other merge. gh's commits/<sha>/pulls is
// read through NetRead within Wait; one cut or failed is the stop.
func droppedCmdParent(d DroppedCmdDeps, o DroppedCmdOpts, g droppedGit, repo, tip, m string) ([]string, error) {
	first, _, _ := strings.Cut(string(g.run("rev-list", "--parents", "-n", "1", m, "--").stdout), "\n")
	ps := strings.Fields(first)
	if len(ps) != 3 || g.run("merge-base", "--is-ancestor", ps[1], tip).code == droppedGitYes ||
		g.run("merge-base", "--is-ancestor", ps[2], tip).code == droppedGitYes {
		return nil, nil
	}
	which := "the PRs that hold " + droppedShort(ps[2]) + ", merge " + droppedShort(m) + "'s second parent"
	got, err := droppedCmdGh(d, o, "api", "repos/"+repo+"/commits/"+ps[2]+"/pulls?per_page=100", "--jq", droppedCmdPRs)
	switch {
	case err != nil:
		return nil, droppedCmdStopf("gh cannot list %s: %v", which, err)
	case got.Code == NetCut:
		return nil, droppedCmdStopf("gh did not list %s, within %ds", which, o.Wait)
	case got.Code != 0:
		return nil, droppedCmdStopf("gh cannot list %s: %s", which, droppedCmdLast(got))
	}
	var pairs []string
	for _, sha := range strings.Fields(got.Stdout) {
		if droppedHoldSHA.MatchString(sha) && g.run("merge-base", "--is-ancestor", sha, tip).code == droppedGitYes {
			pairs = append(pairs, ps[2]+droppedPairSep+sha)
		}
	}
	return pairs, nil
}

// droppedCmdGh is merge_gh: gh with args through NetRead, every try within Wait of the first, any
// failure on the network tried again.
func droppedCmdGh(d DroppedCmdDeps, o DroppedCmdOpts, args ...string) (NetTry, error) {
	ctx := d.Fetch.Stop
	if ctx == nil {
		ctx = context.Background()
	}
	return NetRead(ctx, NetReadOpts{Seconds: o.Wait, AnyCode: true, Nap: d.Fetch.Nap}, func(ctx context.Context) NetTry {
		return prFetchTry(d.Fetch.Host.Run(ctx, args...))
	})
}

// droppedCmdLast is the last line gh_answer gives a read that failed: its stdout, then its stderr.
func droppedCmdLast(t NetTry) string {
	return originLast(iface.GhResult{Stdout: []byte(t.Stdout), Stderr: []byte(t.Stderr)})
}

// droppedCmdCheck is merge.Dropped on args, a panic made its error, as the _dropped-lines entry makes one.
func droppedCmdCheck(d DroppedDeps, args []string) (res DroppedResult, err error) {
	defer func() {
		if p := recover(); p != nil {
			res, err = DroppedResult{}, fmt.Errorf("the check panicked: %v", p)
		}
	}()
	return Dropped(d, args)
}

// droppedCmdExit maps the check's end as dropped_lines maps _dropped-lines' exit: 0 and 2 pass its lines
// on; 1 does only with a `<sha7> <file>: ` line among them; an error is _dropped-lines' exit 1 with
// nothing printed and its die line on stderr; each other end is a stop.
func droppedCmdExit(res DroppedResult, err error) DroppedCmdResult {
	out := strings.Join(res.Lines, "\n")
	if out == "" {
		out = droppedCmdNothing
	}
	switch {
	case err != nil:
		return DroppedCmdResult{Code: droppedCmdStop, Stderr: []string{"_dropped-lines: " + droppedCmdBreaks.Replace(err.Error()),
			droppedCmdWho + ": _dropped-lines exited 1 with no dropped line: " + droppedCmdNothing}}
	case res.Code == droppedExitNone, res.Code == droppedExitStop:
		return DroppedCmdResult{Lines: res.Lines, Code: res.Code}
	case res.Code != droppedExitFound:
		return droppedCmdStopped(droppedCmdStopf("_dropped-lines exited %d: %s", res.Code, out))
	case len(droppedHoldLines(out)) == 0:
		return droppedCmdStopped(droppedCmdStopf("_dropped-lines exited 1 with no dropped line: %s", out))
	}
	return DroppedCmdResult{Lines: res.Lines, Code: res.Code}
}

// droppedCmdStopped is the result of a stop: its line on stderr, exit 2.
func droppedCmdStopped(err error) DroppedCmdResult {
	return DroppedCmdResult{Stderr: []string{err.Error()}, Code: droppedCmdStop}
}
