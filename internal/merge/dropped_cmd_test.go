package merge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// DroppedCmd against bash's dropped_lines and merged_parent: each want is what `swarm.sh dropped-lines`
// printed on the same shape, built as tests/dropped_lines_test.sh builds it (the PR names the commands
// that recorded them). The origin is a bare repo at <root>/acme/widget.git, whose path ends in
// acme/widget as a GitHub URL does, and the project is its clone <root>/widget; W, a work repo, pushes
// main and refs/pull/7/head. gh is droppedCmdHost.

const (
	droppedCmdTestRepo = "acme/widget"
	droppedCmdTestURL  = "https://github.com/acme/widget/pull/7"
	droppedCmdTestList = "api --paginate repos/acme/widget/pulls/7/commits?per_page=100 --jq .[].sha"
	droppedCmdTest404  = "gh: Not Found (HTTP 404)"
	droppedCmdTestNet  = "dial tcp: lookup api.github.com: no such host"
	// droppedCmdTestLimit is how long a read cut at its one-second wait may take in all.
	droppedCmdTestLimit = 10 * time.Second
)

// droppedCmdRig is the origin, the project and W, with W's commits: DROP, pr's merge of main that drops
// main-added, and PLAIN, a commit off main with no merge.
type droppedCmdRig struct {
	root, origin, clone string
	w                   *droppedRepo
	drop, plain         string
	host                *droppedCmdHost
	git                 *droppedCmdGit
	check               iface.Repo
	merged, resolved    map[string]bool
	naps                []float64
	opts                DroppedCmdOpts
}

func droppedCmdFresh(t *testing.T) *droppedCmdRig {
	t.Helper()
	r := &droppedCmdRig{w: droppedStart(t), root: t.TempDir(), host: &droppedCmdHost{},
		git: &droppedCmdGit{Repo: git.Repo{Group: true}}, check: git.Repo{}, merged: map[string]bool{}, resolved: map[string]bool{}}
	r.origin = filepath.Join(r.root, "acme", "widget.git")
	r.clone = filepath.Join(r.root, "widget")
	r.w.conflict()
	r.drop = r.w.resolve("main", "f", droppedF("three-pr", "three-main"))
	r.w.git("checkout", "-q", "-b", "plain", "main")
	r.plain = r.w.commit("p", "p", "p\n")
	r.w.git("init", "-q", "--bare", r.origin)
	r.push("main")
	r.w.git("clone", "-q", r.origin, r.clone)
	r.opts = DroppedCmdOpts{Project: r.clone, BoardRel: "docs/", BoardInRepo: true, Wait: 60,
		Fetch: func() time.Duration { return prFetchTestWait }, FetchSpec: "120", GitMin: "2.36", ID: "42"}
	return r
}

// push pushes W's main to the origin.
func (r *droppedCmdRig) push(rev string) {
	r.w.git("push", "-q", "-f", r.origin, rev+":refs/heads/main")
}

// pull makes the origin's refs/pull/7/head ref, and gh's list of PR 7's commits main..listed (ref when
// listed is empty), as jq prints their SHAs.
func (r *droppedCmdRig) pull(ref, listed string) {
	r.w.git("push", "-q", "-f", r.origin, ref+":refs/pull/7/head")
	if listed == "" {
		listed = ref
	}
	r.host.commits = r.w.git("rev-list", "--reverse", "main.."+listed) + "\n"
}

// run is DroppedCmd over r with args, which it fails the test unless it leaves no ref under refs/swarm
// in the project.
func (r *droppedCmdRig) run(t *testing.T, args ...string) DroppedCmdResult {
	t.Helper()
	got := DroppedCmd(DroppedCmdDeps{
		Fetch: PRFetchDeps{Repo: r.git, Drop: git.Repo{Group: true}, Host: r.host,
			Nap: func(s float64) error { r.naps = append(r.naps, s); return nil },
			RepoDir: func(name string) (string, error) {
				dir := filepath.Join(r.root, name)
				if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
					return "", errors.New("no repo at " + dir)
				}
				return dir, nil
			}},
		Check:        DroppedDeps{Repo: r.check, Host: r.host, Parents: func(string, string) []string { return nil }},
		Origin:       OriginReads{Repo: git.Repo{}, Host: r.host, Kept: func(string) string { return "" }, Keep: func(string, string) {}},
		BaseMerged:   func(sha string) bool { return r.merged[sha] },
		BaseResolved: func(sha string) bool { return r.resolved[sha] },
	}, r.opts, args)
	if refs := (&droppedRepo{t: t, dir: r.clone}).git("for-each-ref", "--format=%(refname)", "refs/swarm"); refs != "" {
		t.Errorf("refs left: %q, want none", refs)
	}
	return got
}

// dl is run with dropped-lines' four arguments for PR 7 on main, after story's --story when it is set.
func (r *droppedCmdRig) dl(t *testing.T, story, head string) DroppedCmdResult {
	t.Helper()
	args := []string{droppedCmdTestRepo, "7", head, "main"}
	if story != "" {
		args = append([]string{"--story", story}, args...)
	}
	return r.run(t, args...)
}

// droppedCmdShown is a result as bash's run of dropped-lines shows it with 2>&1: each stderr line after
// "swarm: ", each stdout line, then `exit <code>`.
func droppedCmdShown(res DroppedCmdResult) string {
	var lines []string
	for _, l := range res.Stderr {
		lines = append(lines, "swarm: "+l)
	}
	return strings.Join(append(append(lines, res.Lines...), "exit "+strconv.Itoa(res.Code)), "\n")
}

// droppedCmdWant fails the test unless res shows as want.
func droppedCmdWant(t *testing.T, res DroppedCmdResult, want string) {
	t.Helper()
	if got := droppedCmdShown(res); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// droppedCmdHost is a gh double that logs each call. The commit list answers commits, after fails
// network failures, or with slow waits for its context to end; the PRs list answers pulls (nil a 404),
// or with slowPulls waits; repo view answers origin ("" a 404). Anything else is a 404.
type droppedCmdHost struct {
	calls           []string
	commits         string
	fails, lists    int
	slow, slowPulls bool
	pulls           *string
	origin          string
}

func (h *droppedCmdHost) Run(ctx context.Context, args ...string) iface.GhResult {
	call := strings.Join(args, " ")
	h.calls = append(h.calls, call)
	notFound := iface.GhResult{Stderr: []byte(droppedCmdTest404 + "\n"), Exit: 1}
	switch {
	case call == droppedCmdTestList:
		h.lists++
		switch {
		case h.slow:
			<-ctx.Done()
			return iface.GhResult{CutShort: true}
		case h.lists <= h.fails:
			return iface.GhResult{Stderr: []byte(droppedCmdTestNet + "\n"), Exit: 1}
		}
		return iface.GhResult{Stdout: []byte(h.commits)}
	case strings.HasPrefix(call, "repo view "):
		if h.origin == "" {
			return notFound
		}
		return iface.GhResult{Stdout: []byte(h.origin)}
	case strings.Contains(call, "/pulls?per_page=100"):
		if h.slowPulls {
			<-ctx.Done()
			return iface.GhResult{CutShort: true}
		}
		if h.pulls == nil {
			return notFound
		}
		return iface.GhResult{Stdout: []byte(*h.pulls)}
	}
	return notFound
}

// droppedCmdGit is the git adapter with git version's answer replaced by version (fail for a git that
// fails it), and its runs counted; an empty version, with fail false, runs the real git's.
type droppedCmdGit struct {
	git.Repo
	version  string
	fail     bool
	versions int
}

func (g *droppedCmdGit) RunSigner(call iface.SignerCall) (iface.SignerResult, error) {
	g.versions++
	switch {
	case g.fail:
		return iface.SignerResult{Code: 1}, nil
	case g.version != "":
		return iface.SignerResult{Stdout: g.version}, nil
	}
	return g.Repo.RunSigner(call)
}

// droppedCmdPanics is a git whose every call panics, so the check fails rather than answers.
type droppedCmdPanics struct{ git.Repo }

func (droppedCmdPanics) Run(iface.GitCall) (iface.GitResult, error) { panic("no git here") }

// Arguments that are not dropped-lines' usage stop with it, and read nothing.
func TestDroppedCmdUsage(t *testing.T) {
	r := droppedCmdFresh(t)
	sha := r.drop
	for _, args := range [][]string{
		{droppedCmdTestRepo, "7", "nothex", "main"},
		{"--story", "../s", droppedCmdTestRepo, "7", sha, "main"},
		{"--story"},
		{droppedCmdTestRepo, "7", sha},
		{droppedCmdTestRepo, "7", sha, "main", "x"},
		{"acme", "7", sha, "main"},
		{droppedCmdTestRepo, "7a", sha, "main"},
		{droppedCmdTestRepo, "7", strings.ToUpper(sha), "main"},
		{droppedCmdTestRepo, "7", sha, "ma;in"},
	} {
		droppedCmdWant(t, r.run(t, args...),
			"swarm: dropped-lines: usage: swarm.sh dropped-lines [--story <slug>] <owner/repo> <n> <40-character head SHA> <base>\nexit 2")
	}
	if len(r.host.calls) != 0 {
		t.Errorf("gh ran %q, want no call", r.host.calls)
	}
}

// A head gh does not list among the PR's commits stops before any fetch, and a fetched head that is
// not the head stops naming both (PRFetch's stop).
func TestDroppedCmdHeadMoved(t *testing.T) {
	r := droppedCmdFresh(t)
	r.pull(r.drop, r.plain)
	droppedCmdWant(t, r.dl(t, "", r.drop),
		"swarm: dropped-lines: "+r.drop+" is not among "+droppedCmdTestURL+"'s commits as gh lists them: the PR's head moved\nexit 2")
	droppedCmdWant(t, r.dl(t, "", r.plain), "swarm: dropped-lines: "+droppedCmdTestURL+"'s head on "+r.origin+" (refs/pull/7/head) is "+
		r.drop+", not "+r.plain+": the PR moved, or GitHub has not updated the ref yet; run it on the head the PR has\nexit 2")
	if r.git.versions != 0 {
		t.Errorf("git version ran %d times, want none", r.git.versions)
	}
}

// A PR with no merge exits 0 with no scan: one gh call, no git version.
func TestDroppedCmdNoMerges(t *testing.T) {
	r := droppedCmdFresh(t)
	r.pull(r.plain, "")
	droppedCmdWant(t, r.dl(t, "", r.plain), "exit 0")
	if calls := strings.Join(r.host.calls, "|"); calls != droppedCmdTestList || r.git.versions != 0 {
		t.Errorf("gh ran %q and git version %d times; want the commit list alone", calls, r.git.versions)
	}
}

// A merge of the base that drops a base line prints it, exit 1. Its second parent is on the base, so
// no PR is asked for (merged_parent's skip).
func TestDroppedCmdDrops(t *testing.T) {
	r := droppedCmdFresh(t)
	r.pull(r.drop, "")
	droppedCmdWant(t, r.dl(t, "", r.drop), droppedSeven(r.drop)+" f: main-added\nexit 1")
	if calls := strings.Join(r.host.calls, "|"); calls != droppedCmdTestList {
		t.Errorf("gh ran %q, want the commit list alone", calls)
	}
}

// A merge recorded as GitHub's merge of the base is skipped, so nothing is scanned and git's version is
// not read; one recorded as merge's own resolution too is scanned.
func TestDroppedCmdBaseMerged(t *testing.T) {
	r := droppedCmdFresh(t)
	r.pull(r.drop, "")
	r.merged[r.drop], r.git.version = true, "git version 2.35.0\n"
	droppedCmdWant(t, r.dl(t, "", r.drop), "exit 0")
	if r.git.versions != 0 {
		t.Errorf("git version ran %d times, want none", r.git.versions)
	}
	r.resolved[r.drop], r.git.version = true, ""
	droppedCmdWant(t, r.dl(t, "", r.drop), droppedSeven(r.drop)+" f: main-added\nexit 1")
}

// git older than the minimum, with no version, or failing git version, stops before the scan.
func TestDroppedCmdOldGit(t *testing.T) {
	r := droppedCmdFresh(t)
	r.pull(r.drop, "")
	tail := " is below 2.36, the first with git show --remerge-diff, which the scan of " + droppedCmdTestURL + "'s merges reads: update git\nexit 2"
	cases := []struct {
		version string
		fail    bool
		want    string
	}{
		{version: "git version 2.35.0\n", want: "2.35.0"},
		{version: "git version \n", want: RemergeUnknown},
		{fail: true, want: RemergeUnknown},
	}
	for _, tc := range cases {
		r.git.version, r.git.fail = tc.version, tc.fail
		droppedCmdWant(t, r.dl(t, "", r.drop), "swarm: dropped-lines: git "+tc.want+tail)
	}
}

// --own <board rel>stories/<slug>.md goes to the check only with a story named, the board in the repo
// and OriginRepo naming the PR's repo in any case: the head's merge of main, which added a line to
// docs/stories/s.md, deletes that file, so the line is no drop only then. No commit of the PR's own deletes
// it, since the check clears a line in a file one did.
func TestDroppedCmdOwn(t *testing.T) {
	r := droppedCmdFresh(t)
	r.w.on("main")
	r.w.commit("s", "docs/stories/s.md", "status: ready\nx\n")
	r.w.git("checkout", "-q", "-b", "own", "main")
	r.w.commit("the story's work", "work", "w\n")
	r.w.on("main")
	r.w.commit("fix", "docs/stories/s.md", "status: ready\nfix: true\nx\n")
	r.push("main")
	r.w.on("own")
	r.w.start("main")
	r.w.git("rm", "-q", "-f", "docs/stories/s.md")
	ownm := r.w.finish()
	r.pull(ownm, "")
	dropped := droppedSeven(ownm) + " docs/stories/s.md: fix: true\nexit 1"
	view := "repo view " + r.origin + " --json nameWithOwner"
	cases := []struct {
		name, story, origin, rel string
		outside                  bool
		want, viewed             string
	}{
		{name: "the PR's own story", story: "s", origin: `{"nameWithOwner":"Acme/Widget"}`, rel: "docs/", want: "exit 0", viewed: view},
		{name: "no story", origin: `{"nameWithOwner":"Acme/Widget"}`, rel: "docs/", want: dropped},
		{name: "another repo", story: "s", origin: `{"nameWithOwner":"acme/board"}`, rel: "docs/", want: dropped, viewed: view},
		{name: "OriginRepo fails", story: "s", rel: "docs/", want: dropped, viewed: view},
		{name: "a board outside the repo", story: "s", origin: `{"nameWithOwner":"Acme/Widget"}`, outside: true, want: dropped},
		{name: "a board at the project's root", story: "s", origin: `{"nameWithOwner":"Acme/Widget"}`, want: dropped, viewed: view},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r.host.calls, r.host.origin = nil, tc.origin
			r.opts.BoardRel, r.opts.BoardInRepo = tc.rel, !tc.outside
			droppedCmdWant(t, r.dl(t, tc.story, ownm), tc.want)
			want := slices.DeleteFunc([]string{droppedCmdTestList, tc.viewed}, func(s string) bool { return s == "" })
			if !slices.Equal(r.host.calls, want) {
				t.Errorf("gh ran %q, want %q", r.host.calls, want)
			}
		})
	}
}

// droppedCmdStack is the stacked shape on r: par replaces s3, kid (stacked on par) adds k, par
// replaces s5, kid merges par (pm), par squash-merges into main (sq), and kid merges main (kid). other
// is main's commit before par.
type droppedCmdStack struct{ par, pm, sq, kid, other string }

func droppedCmdStacked(r *droppedCmdRig) droppedCmdStack {
	var s droppedCmdStack
	r.w.on("main")
	s.other = r.w.commit("s", "s", "s1\ns2\ns3\ns4\ns5\ns6\n")
	r.w.git("checkout", "-q", "-b", "par", "main")
	r.w.commit("s", "s", "s1\ns2\ns3-par\ns4\ns5\ns6\n")
	r.w.git("checkout", "-q", "-b", "kid", "par")
	r.w.commit("k", "k", "k1\n")
	r.w.on("par")
	s.par = r.w.commit("s", "s", "s1\ns2\ns3-par\ns4\ns5-par\ns6\n")
	r.w.on("kid")
	s.pm = r.w.merge("par")
	s.sq = r.w.squash("par")
	r.push("main")
	r.w.on("kid")
	s.kid = r.w.merge("main")
	r.pull(s.kid, "")
	return s
}

// A stacked build's merge of a parent's branch goes to the check with one --merged <second
// parent>:<squash> per merged PR whose merge commit is on the base: gh lists two (sq and other), one
// merged off the base (par) and a word that is no SHA. kid's merge of main asks gh nothing.
func TestDroppedCmdStacked(t *testing.T) {
	r := droppedCmdFresh(t)
	s := droppedCmdStacked(r)
	pulls := s.sq + "\n" + s.other + "\n" + s.par + "\nnothex\n"
	r.host.pulls = &pulls
	rec := &droppedRecorder{}
	r.check = rec
	droppedCmdWant(t, r.dl(t, "", s.kid), "exit 0")
	want := []string{droppedCmdTestList, "api repos/acme/widget/commits/" + s.par + "/pulls?per_page=100 --jq " + droppedCmdPRs}
	if !slices.Equal(r.host.calls, want) {
		t.Errorf("gh ran %q, want %q", r.host.calls, want)
	}
	// Only a --merged pair names other: the check asks whether each squash it is given is on the base.
	if !slices.ContainsFunc(rec.calls, func(c iface.GitCall) bool {
		return slices.Contains(c.Args, "--is-ancestor") && c.Args[len(c.Args)-2] == s.other
	}) {
		t.Errorf("the check never asked whether %s is on the base: it was not given as a squash", s.other)
	}
	if got, _ := droppedCmdParent(DroppedCmdDeps{Fetch: PRFetchDeps{Host: r.host}}, r.opts, droppedGit{repo: git.Repo{}, dir: r.w.dir},
		droppedCmdTestRepo, s.sq, s.pm); !slices.Equal(got, []string{s.par + ":" + s.sq, s.par + ":" + s.other}) {
		t.Errorf("merged_parent gave %q, want par's two merged squashes", got)
	}
}

// gh failing on the list of the PRs that hold a stacked merge's second parent, or cut by its wait,
// stops naming that parent and the merge.
func TestDroppedCmdStackedFails(t *testing.T) {
	r := droppedCmdFresh(t)
	s := droppedCmdStacked(r)
	which := "the PRs that hold " + droppedSeven(s.par) + ", merge " + droppedSeven(s.pm) + "'s second parent"
	droppedCmdWant(t, r.dl(t, "", s.kid), "swarm: dropped-lines: gh cannot list "+which+": "+droppedCmdTest404+"\nexit 2")
	r.host.slowPulls, r.opts.Wait = true, 1
	start := time.Now()
	droppedCmdWant(t, r.dl(t, "", s.kid), "swarm: dropped-lines: gh did not list "+which+", within 1s\nexit 2")
	if took := time.Since(start); took > droppedCmdTestLimit {
		t.Errorf("the cut read took %v, want under %v", took, droppedCmdTestLimit)
	}
}

// A commit list that fails on the network is read again after NetRead's scaled nap: once, and then it lists
// the head; or every try, which stops saying so.
func TestDroppedCmdListRetried(t *testing.T) {
	r := droppedCmdFresh(t)
	r.pull(r.plain, "")
	r.host.fails = 1
	droppedCmdWant(t, r.dl(t, "", r.plain), "exit 0")
	if r.host.lists != 2 || !slices.Equal(r.naps, []float64{2}) {
		t.Errorf("gh listed the commits %d times after naps %v; want 2 after one of 2", r.host.lists, r.naps)
	}
	r.host.fails, r.host.lists, r.naps = 9, 0, nil
	droppedCmdWant(t, r.dl(t, "", r.plain), "swarm: dropped-lines: gh cannot list "+droppedCmdTestURL+
		"'s commits: the read failed on the network after 3 tries: "+droppedCmdTestNet+"\nexit 2")
	if r.host.lists != 3 || !slices.Equal(r.naps, []float64{2, 5}) {
		t.Errorf("gh listed the commits %d times after naps %v; want 3 after naps of 2 and 5", r.host.lists, r.naps)
	}
}

// A commit list its wait cuts stops naming the wait, near the wait.
func TestDroppedCmdListCut(t *testing.T) {
	r := droppedCmdFresh(t)
	r.pull(r.plain, "")
	r.host.slow, r.opts.Wait = true, 1
	start := time.Now()
	droppedCmdWant(t, r.dl(t, "", r.plain), "swarm: dropped-lines: gh did not list "+droppedCmdTestURL+"'s commits within 1s\nexit 2")
	if took := time.Since(start); took > droppedCmdTestLimit {
		t.Errorf("the cut read took %v, want under %v", took, droppedCmdTestLimit)
	}
}

// A check that fails rather than answers (here a panic) is _dropped-lines' exit 1 with nothing
// printed: a stop, exit 2, its refs dropped all the same.
func TestDroppedCmdCheckFails(t *testing.T) {
	r := droppedCmdFresh(t)
	r.pull(r.drop, "")
	r.check = droppedCmdPanics{}
	droppedCmdWant(t, r.dl(t, "", r.drop), "swarm: _dropped-lines: the check panicked: no git here\n"+
		"swarm: dropped-lines: _dropped-lines exited 1 with no dropped line: it printed nothing\nexit 2")
}

// The check's exit as dropped_lines maps it: 0 and 2 pass its lines on, 1 only with a dropped line,
// and an error or any other exit is a stop.
func TestDroppedCmdExit(t *testing.T) {
	cases := []struct {
		name string
		res  DroppedResult
		err  error
		want string
	}{
		{name: "nothing dropped", want: "exit 0"},
		{name: "a dropped line", res: DroppedResult{Lines: []string{"abcdef0 f: x"}, Code: 1}, want: "abcdef0 f: x\nexit 1"},
		{name: "the check's stop", res: DroppedResult{Lines: []string{"the check's stop"}, Code: 2}, want: "the check's stop\nexit 2"},
		{name: "an error", err: errors.New("boom\nagain"),
			want: "swarm: _dropped-lines: boom again\nswarm: dropped-lines: _dropped-lines exited 1 with no dropped line: it printed nothing\nexit 2"},
		{name: "exit 1 with no dropped line", res: DroppedResult{Lines: []string{"not a dropped line"}, Code: 1},
			want: "swarm: dropped-lines: _dropped-lines exited 1 with no dropped line: not a dropped line\nexit 2"},
		{name: "exit 3", res: DroppedResult{Code: 3}, want: "swarm: dropped-lines: _dropped-lines exited 3: it printed nothing\nexit 2"},
	}
	for _, tc := range cases {
		if got := droppedCmdShown(droppedCmdExit(tc.res, tc.err)); got != tc.want {
			t.Errorf("%s: got:\n%s\nwant:\n%s", tc.name, got, tc.want)
		}
	}
}
