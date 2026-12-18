package merge

// prfetch.go is pr_fetch, remerge_git and dropped_refs_drop (bin/lib/merge.sh): the fetch of a PR's
// head and base that merge's reads of its commits run on (dropped_lines, base_union, base_merges_only),
// git's version against the oldest git those reads need, and the drop of the refs the fetch made. The
// binary's _pr-fetch, _remerge-git and _refs-drop entries (cmd/swarm/pr_fetch.go) run them for bash.

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// PRFetchRefs starts every ref PRFetch makes: <PRFetchRefs><n>-<id>/head and /base.
const PRFetchRefs = "refs/swarm/dropped-lines/"

// RemergeUnknown is RemergeGit's version when git cannot say it: the words its callers put in its place.
const RemergeUnknown = "of unknown version"

// The two refs under each PRFetch ref, and the git version's own words before the number.
const (
	prFetchHead    = "/head"
	prFetchBase    = "/base"
	prFetchVersion = "git version "
)

// prFetchNoStart is NetTry's code for a gh that did not start, as within's exec failing exits 127.
const prFetchNoStart = 127

// prFetchSignalBase is NetTry's code for a gh a signal killed, plus the signal's number, as within exits.
const prFetchSignalBase = 128

// prFetchNumber is the leading number awk's +0 takes from one part of a version: blanks skipped, an
// optional sign, digits and an optional exponent (a part split at its dots holds no fraction).
var prFetchNumber = regexp.MustCompile(`^[ \t\n]*([+-]?[0-9]+(?:[eE][+-]?[0-9]+)?)`)

// PRFetchDeps are what PRFetch reads through. Repo runs its git, and Drop deletes the refs on a stop:
// each should kill git's whole group at its bound, and no stop should end Drop, so a fetch a signal
// cut still leaves no ref. Host asks GitHub which repo a PR URL's name is now (gh api, through NetRead,
// whose naps Nap takes). RepoDir is repo_dir for a repo's name (base.RepoDir over the frame). Stop,
// when set, ends gh's read early too (a signal the entry caught); nil for none.
type PRFetchDeps struct {
	Repo, Drop iface.Repo
	Host       iface.CodeHost
	RepoDir    func(name string) (string, error)
	Nap        func(seconds float64) error
	Stop       context.Context
}

// PRFetchArgs are pr_fetch's: Who starts each stop's line, Repo is <owner/repo>, N the PR's number,
// Head the head the PR must have and Base the branch fetched beside it; ID keeps this run's refs from
// another's (bash's $$). Fetch gives the fetch's bound as the fetch starts, after the reads before it
// (within's, from reportwindow.Bound at that moment: 0 for a deadline already passed, which starts no
// fetch), and FetchSpec is that wait as given, which the stop past it names. Moved is the seconds the
// GitHub lookup's tries have (BASE_MOVED_WAIT).
type PRFetchArgs struct {
	Who, Repo, N, Head, Base, ID string
	Fetch                        func() time.Duration
	FetchSpec                    string
	Moved                        int
}

// PRFetched is what a fetch left: Dir the clone, Ref the refs' stem (its /head and /base), Tip the
// fetched base commit.
type PRFetched struct{ Dir, Ref, Tip string }

// PRFetch is pr_fetch: it fetches PR N's head and Base into Ref's /head and /base in the clone RepoDir
// names for the repo's name, whose origin URL's last two parts must be Repo in any case, or name the
// repo GitHub's repos/<Repo> answers with (its full_name, read once within Moved: a repo that moved
// keeps its old name as a redirect). The fetch writes no FETCH_HEAD and, with an empty --refmap, no
// origin/<base>, so two runs share neither. The fetched head must be Head. Every stop is an error whose
// line starts `<Who>: `, and every stop once the fetch has started deletes both refs (DropRefs, through
// Drop), as bash's EXIT trap did when it knew them.
func PRFetch(d PRFetchDeps, a PRFetchArgs) (PRFetched, error) {
	url := "https://github.com/" + a.Repo + "/pull/" + a.N
	_, name, found := strings.Cut(a.Repo, "/")
	if !found {
		name = a.Repo // ${repo#*/} leaves a name with no / whole
	}
	src, err := d.RepoDir(name)
	if err != nil {
		return PRFetched{}, prFetchStop(a.Who, err.Error())
	}
	g := droppedGit{repo: d.Repo, dir: src}
	r := g.run("remote", "get-url", "origin")
	if r.code != 0 {
		return PRFetched{}, prFetchStop(a.Who, src+" has no origin, so it is not "+a.Repo+"'s clone")
	}
	origin := prFetchSubst(string(r.stdout))
	own := prFetchOwner(origin)
	if prHLDLower(own) != prHLDLower(a.Repo) && !prFetchMoved(d, a, own) {
		return PRFetched{}, prFetchStop(a.Who, src+"'s origin is "+origin+" ("+own+"), not "+a.Repo)
	}
	f := PRFetched{Dir: src, Ref: PRFetchRefs + a.N + "-" + a.ID}
	f.Tip, err = prFetchRun(g, a, f.Ref, url, origin)
	if err != nil {
		DropRefs(d.Drop, src, f.Ref)
		return PRFetched{}, err
	}
	return f, nil
}

// prFetchRun fetches into ref's head and base in g's clone and gives the base's commit, or the stop
// saying why not: the fetch past its wait, the fetch failing (its output's last line), a ref left with
// no commit, or a head that is not a.Head.
func prFetchRun(g droppedGit, a PRFetchArgs, ref, url, origin string) (string, error) {
	past := prFetchStop(a.Who, "git did not fetch "+url+"'s head and "+a.Base+" from "+origin+" within "+a.FetchSpec+"s")
	bound := a.Fetch()
	if bound <= 0 {
		return "", past
	}
	got, err := g.repo.Run(iface.GitCall{Dir: g.dir, Bound: bound, Args: []string{
		"fetch", "--quiet", "--no-tags", "--no-write-fetch-head", "--refmap=", "origin",
		"+refs/pull/" + a.N + "/head:" + ref + prFetchHead, "+refs/heads/" + a.Base + ":" + ref + prFetchBase}})
	switch {
	case err != nil:
		return "", prFetchStop(a.Who, "git cannot fetch "+url+"'s head and "+a.Base+" from "+origin+": "+err.Error())
	case got.TimedOut:
		return "", past
	case got.Code != 0:
		out := prFetchSubst(got.Stdout + got.Stderr) // 2>&1: git fetch --quiet writes its failure on stderr
		return "", prFetchStop(a.Who, "git cannot fetch "+url+"'s head and "+a.Base+" from "+origin+": "+out[strings.LastIndexByte(out, '\n')+1:])
	}
	head := g.run("rev-parse", "--verify", "--quiet", ref+prFetchHead+"^{commit}")
	if head.code != 0 {
		return "", prFetchStop(a.Who, "the fetch of "+url+"'s head left no commit at "+ref+prFetchHead)
	}
	base := g.run("rev-parse", "--verify", "--quiet", ref+prFetchBase+"^{commit}")
	if base.code != 0 {
		return "", prFetchStop(a.Who, "the fetch of "+a.Base+" left no commit at "+ref+prFetchBase)
	}
	if h := prFetchSubst(string(head.stdout)); h != a.Head {
		return "", prFetchStop(a.Who, url+"'s head on "+origin+" (refs/pull/"+a.N+"/head) is "+h+", not "+a.Head+
			": the PR moved, or GitHub has not updated the ref yet; run it on the head the PR has")
	}
	return prFetchSubst(string(base.stdout)), nil
}

// prFetchMoved reports whether GitHub names own as the repo a.Repo now is: gh api repos/<Repo> --jq
// .full_name, its tries within a.Moved (merge_gh), its stdout alone read (gh_answer), equal to own in
// any case and not empty. A lookup that fails, by any route, says no.
func prFetchMoved(d PRFetchDeps, a PRFetchArgs, own string) bool {
	ctx := d.Stop
	if ctx == nil {
		ctx = context.Background()
	}
	got, err := NetRead(ctx, NetReadOpts{Seconds: a.Moved, AnyCode: true, Nap: d.Nap}, func(ctx context.Context) NetTry {
		return prFetchTry(d.Host.Run(ctx, "api", "repos/"+a.Repo, "--jq", ".full_name"))
	})
	if err != nil || got.Code != 0 {
		return false
	}
	moved := prFetchSubst(got.Stdout)
	return moved != "" && prHLDLower(moved) == prHLDLower(own)
}

// prFetchTry is one gh run as NetRead reads it: its output, and its exit as within gives it.
func prFetchTry(run iface.GhResult) NetTry {
	t := NetTry{Stdout: string(run.Stdout), Stderr: string(run.Stderr), Code: run.Exit}
	switch {
	case run.NoStart != nil:
		t.Code = prFetchNoStart
	case run.CutShort:
		t.Code = NetCut
	case run.Signal != 0:
		t.Code = prFetchSignalBase + run.Signal
	}
	return t
}

// prFetchOwner is owner/name from an origin URL's last two parts, as pr_fetch's expansions take them
// from https://host/o/r(.git), git@host:o/r(.git) or a path: one trailing / and then .git off, the name
// after the last /, and the owner after the last / or : before it.
func prFetchOwner(origin string) string {
	own := strings.TrimSuffix(strings.TrimSuffix(origin, "/"), ".git")
	name := own[strings.LastIndexByte(own, '/')+1:]
	if i := strings.LastIndexByte(own, '/'); i >= 0 {
		own = own[:i]
	}
	return own[strings.LastIndexAny(own, "/:")+1:] + "/" + name
}

// prFetchStop is the stop whose line is who, a colon, and why, as pr_fetch's die "${who}: ..." wrote it.
func prFetchStop(who, why string) error { return errors.New(who + ": " + why) }

// prFetchSubst is s as a command substitution keeps it: NUL bytes and trailing newlines off.
func prFetchSubst(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}

// DropRefs is dropped_refs_drop: it deletes ref's /head and /base in dir, where PRFetch fetched them.
// A ref that is not there is no error, and neither is a delete git refuses: as bash's did, the drop
// says nothing, since it runs as a run ends, its own outcome already given.
func DropRefs(repo iface.Repo, dir, ref string) {
	g := droppedGit{repo: repo, dir: dir}
	for _, side := range []string{prFetchHead, prFetchBase} {
		g.run("update-ref", "-d", ref+side)
	}
}

// RemergeGit is remerge_git: git's version, cut at its first space (Apple git's `2.39.5 (Apple
// Git-154)` reads 2.39.5), and whether it is min or newer by its first two numbers, each read as awk's
// +0 reads it. A git that fails gives RemergeUnknown, compared as an empty version, as bash compared it.
// It runs `git version` as bash did, with no -C before it and stderr dropped (RunSigner, as Run puts
// -C <dir> first), so a wrapper that reads git's first word, as the tests' old git does, still sees it.
func RemergeGit(repo iface.Repo, min string) (string, bool) {
	got, err := repo.RunSigner(iface.SignerCall{Bound: droppedGitBound, Argv: []string{"git", "version"}})
	known := err == nil && !got.TimedOut && got.Code == 0
	ver := ""
	if known {
		ver, _, _ = strings.Cut(strings.TrimPrefix(prFetchSubst(got.Stdout), prFetchVersion), " ")
	}
	v, m := prFetchParts(ver), prFetchParts(min)
	ok := v[0] > m[0] || v[0] == m[0] && v[1] >= m[1]
	if !known {
		ver = RemergeUnknown
	}
	return ver, ok
}

// prFetchParts is a version's first two numbers as awk's split at "." and +0 read them: 0 for a part
// that is missing or holds no leading number.
func prFetchParts(ver string) [2]float64 {
	var n [2]float64
	for i, part := range strings.SplitN(ver, ".", 3) {
		if i == len(n) {
			break
		}
		if m := prFetchNumber.FindStringSubmatch(part); m != nil {
			n[i], _ = strconv.ParseFloat(m[1], 64) // the regexp passes only a number ParseFloat reads
		}
	}
	return n
}
