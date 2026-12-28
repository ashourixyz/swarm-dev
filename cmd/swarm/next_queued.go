package main

// next_queued.go is next's queued: lines, queued_lines for each working conductor: the open, mergeable
// story PRs its watch covers that wait for a review. The watch entry's own rules decide each PR
// (watch.go); this file gives them next's reads. Each read keeps to the report's deadline: one cut there
// is named in the skip file, and a not checked: line stands where its queued: lines would. A repo's
// origin and its PR list go through the report cache, so a second next soon after asks GitHub neither.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/base"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/merge"
	"github.com/redscaresu/swarm-dev/internal/reportcache"
)

const (
	nextQueuedName = "queued: lines" // the whole read's name, when it is cut nextLiveGrace past the deadline
	nextQueuedAge  = "ci_gate age"   // and one PR's read of how long it has been green
	nextQueuedSeen = "/watch-seen"   // the heads watch or a tell sent their conductor, under the tab records
	nextQueuedSent = "queued "       // starts a watch-seen line for one
	nextQueuedPRs  = `.[] | select((.headRefName | startswith("story/")) and .mergeable == "MERGEABLE") | "\(.number) \(.headRefOid) \(.headRefName)"`
)

// nextQueued is the reads of one run: the wire, and its call as live gives it.
type nextQueued struct {
	w *nextWire
	c *call
}

// nextQueuedLines is each conductor's lines, in the order of names. A round of reads fills the report
// cache in the background meanwhile (prefetch), and has ended when it returns.
func nextQueuedLines(w *nextWire, c *call, names []string) [][]string {
	q := nextQueued{w: w, c: c}
	scopes, whys := make([]watchScope, len(names)), make([]string, len(names))
	for i, n := range names {
		sub := *c
		sub.args = []string{watchBacklogFlag}
		if e := conductorEpic(c, n); e != nextFrontBacklog {
			sub.args = []string{watchEpicFlag, e}
		}
		scopes[i], whys[i] = watchScopeOf(&sub, false)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		q.prefetch(scopes)
	}()
	out := make([][]string, len(names))
	for i, sc := range scopes {
		if whys[i] != "" {
			w.warnNow(nextWarnHead + whys[i])
			continue
		}
		repos, lines := q.repos(sc.names)
		for _, r := range repos {
			lines = append(lines, q.prs(r, sc.heads)...)
		}
		out[i] = lines
	}
	<-done
	return out
}

// repos is names resolved to owner/name (redScanRepoSlug), each once. One that cannot be resolved is
// left out: warned of on stderr, or on a not checked: line when its read was cut.
func (q nextQueued) repos(names []string) (repos, lines []string) {
	for _, name := range names {
		h := &nextQueuedHost{q: q}
		r, ok := redScanRepoSlug(q.c, h, q.git(), name)
		switch {
		case h.cut:
			lines = append(lines, "not checked: "+name+"'s open PRs waiting for a review (gh repo view "+q.cutAt()+")")
		case !ok:
			q.w.warnNow("warning: " + r + ", so its PRs waiting for a review are unknown")
		case !slices.Contains(repos, r):
			repos = append(repos, r)
		}
	}
	return repos, lines
}

// prs is the lines of repo's open, mergeable story PRs whose branch is in heads, less those whose head
// watch-seen says their conductor was told of. A list gh cannot give is a warning on stderr, and one cut
// a not checked: line.
func (q nextQueued) prs(repo string, heads []string) []string {
	rows, code, cut := q.gh(nextQueuedList(repo), q.c.stderr)
	if cut {
		return []string{"not checked: " + repo + "'s open PRs waiting for a review (gh pr list " + q.cutAt() + ")"}
	}
	if code != 0 {
		q.w.warnNow("warning: gh cannot list " + repo + "'s open PRs, so which of them wait for a review is unknown")
		return nil
	}
	data, _ := q.c.store.ReadFile(q.c.frame.project + nextTabRecords + nextQueuedSeen) // none there: none sent
	seen := nextLines(string(data))
	var out []string
	for _, row := range nextLines(rows) {
		f := strings.Fields(row) // <number> <head> <branch>
		if len(f) != 3 || !slices.Contains(heads, f[2]) ||
			slices.Contains(seen, nextQueuedSent+f[1][:min(len(f[1]), watchShortSha)]) {
			continue
		}
		n, err := strconv.Atoi(f[0])
		if err != nil {
			continue
		}
		if line := q.line(repo, n, f[1], f[2]); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// line is the watch entry's queued: line for the PR, or a not checked: line when its ci_gate age was cut.
func (q nextQueued) line(repo string, n int, sha, branch string) string {
	cut := false
	line := (&watchWire{c: q.c}).queued(repo, n, sha, branch, func() string {
		age := ""
		age, cut = q.age(repo, sha)
		return age
	})
	if cut {
		return "not checked: whether " + repo + " #" + strconv.Itoa(n) + " " + branch + " waits for a review (" + nextQueuedAge + " " + q.cutAt() + ")"
	}
	return line
}

// age is `ci_gate age <repo> <sha>` through the poll cache concurrent watches share, "" when it fails or
// the deadline cut it.
func (q nextQueued) age(repo, sha string) (string, bool) {
	ctx, cancel, ok := q.within(nextQueuedAge)
	if !ok {
		return "", true
	}
	defer cancel()
	d := ciGateDeps(q.c)
	var out bytes.Buffer
	d.Host = gh.Host{Group: true, Env: []string{ghEnvEtag + "="}}
	d.Stdout, d.Stderr, d.Context = &out, io.Discard, ctx
	d.Getenv = ghEnvPollGetenv(os.Getenv, q.c.frame.project, watchShare(watchPoll(q.c)), "")
	code := merge.CIGate(d, []string{"age", repo, sha})
	if ctx.Err() != nil {
		return "", q.cut(ctx, nextQueuedAge)
	}
	if code != 0 {
		return "", false
	}
	return out.String(), false
}

// gh is a read through the report cache: a kept answer even past the deadline, as it costs no read, else
// gh's within the time left. With the cache off, or for a read of no origin, it is gh's alone. What gh
// said on stderr goes to errs.
func (q nextQueued) gh(args []string, errs io.Writer) (out string, code int, cut bool) {
	host := iface.CodeHost(gh.Host{Group: true})
	if dir, age, on := q.w.reportCache(); on && args[2] != "" {
		if kept, ok := q.w.kept(dir, age, args); ok {
			return string(kept), 0, false
		}
		host = nextCachedHost{c: q.c, dir: dir, age: age}
	}
	name := nextGhProgram + " " + args[0] + " " + args[1]
	ctx, cancel, ok := q.within(name)
	if !ok {
		return "", 0, true
	}
	defer cancel()
	got := host.Run(ctx, args...)
	if ctx.Err() != nil {
		return "", 1, q.cut(ctx, name)
	}
	_, _ = errs.Write(got.Stderr)
	if got.NoStart != nil || got.Signal != 0 || got.CutShort {
		return "", 1, false
	}
	return string(got.Stdout), got.Exit, false
}

// within is a context for a read named name that ends at the report's deadline. With no time left it is
// false, and the read is named in the skip file.
func (q nextQueued) within(name string) (context.Context, context.CancelFunc, bool) {
	left, ok := q.w.window.Left(clock.Real())
	if !ok {
		q.w.cut(name)
		return nil, nil, false
	}
	ctx, cancel := context.WithTimeout(q.c.readCtx(), left)
	return ctx, cancel, true
}

// cut says whether the deadline ended ctx, and names the read when it did. A signal that ended it cuts
// nothing: the run is about to exit.
func (q nextQueued) cut(ctx context.Context, name string) bool {
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return false
	}
	q.w.cut(name)
	return true
}

// cutAt ends a not checked: line's why.
func (q nextQueued) cutAt() string { return "cut at " + strconv.Itoa(q.w.window.Seconds) + " s" }

// git is git, ended with the run's context.
func (q nextQueued) git() iface.Repo { return refsRepo(q.c.readCtx()) }

// prefetch makes the reads the scopes' lines are about to ask for, all at once, through the report cache
// (the _report-reads entry), so a board of many repos waits about its slowest read, not their sum. It ends
// at the report's deadline, so a slow list costs its own repo's lines alone. Each repo has its PR list,
// after its origin's read in one chain when no name is kept for that origin. A repo with no folder or
// origin is left to repos, which says so. With the cache off it reads nothing.
func (q nextQueued) prefetch(scopes []watchScope) {
	dir, age, on := q.w.reportCache()
	if !on {
		return
	}
	var reads strings.Builder
	seen := map[string]bool{}
	for _, sc := range scopes {
		for _, name := range sc.names {
			if seen[name] {
				continue
			}
			seen[name] = true
			if read := q.prefetchRead(name); read != nil {
				reads.WriteString(strings.Join(read, "\t") + "\n")
			}
		}
	}
	left, ok := q.w.window.Left(clock.Real())
	if !ok {
		return
	}
	c := *q.c
	c.stderr = io.Discard
	ctx, cancel := context.WithTimeout(c.readCtx(), left)
	defer cancel()
	c.ctx = ctx
	nextEntry(&c, reportReads, reads.String(), dir, age)
}

// prefetchRead is one repo's reads as _report-reads takes them, nil for a repo with no folder or origin.
func (q nextQueued) prefetchRead(name string) []string {
	src, err := base.RepoDir(q.c.store, q.c.frame.project, q.c.frame.setting(reposDirKey), name)
	if err != nil {
		return nil
	}
	origin := redScanOrigin(q.git(), src)
	if origin == "" {
		return nil
	}
	if own := redScanKept(q.c, origin); own != "" {
		return append([]string{nextGhProgram}, nextQueuedList(own)...)
	}
	read := append([]string{nextGhProgram}, redScanView(origin)...)
	return append(append(read, reportcache.Then, nextGhProgram), nextQueuedList(reportcache.Answer)...)
}

// nextQueuedList is gh's arguments for repo's open, mergeable story PRs, `<number> <head> <branch>` each.
func nextQueuedList(repo string) []string {
	return []string{"pr", "list", "-R", repo, "--state", "open", "--json", "number,headRefOid,headRefName,mergeable", "-q", nextQueuedPRs}
}

// nextQueuedHost is gh for redScanRepoSlug through nextQueued's gh, which bounds each read by the
// report's deadline in place of the caller's own bound. cut says a read was cut there.
type nextQueuedHost struct {
	q   nextQueued
	cut bool
}

// Run is gh args, an exit of 1 for a read that was cut.
func (h *nextQueuedHost) Run(_ context.Context, args ...string) iface.GhResult {
	out, code, cut := h.q.gh(args, io.Discard)
	if cut {
		h.cut, code = true, 1
	}
	return iface.GhResult{Exit: code, Stdout: []byte(out)}
}
