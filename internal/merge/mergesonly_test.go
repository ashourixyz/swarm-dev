package merge

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// MergesOnly against bash's base_merges_only, rule for rule: a work repo w pushes main and each case's
// PR head (refs/pull/7/head) to a bare origin at <root>/o/r.git, whose clone <root>/r the read fetches
// into, as review_head_test.sh builds them.

// mergesOnlyRig is the prFetchRig of the origin and its clone, and the work repo that builds each head.
type mergesOnlyRig struct {
	*prFetchRig
	w *droppedRepo
}

func mergesOnlyFresh(t *testing.T) *mergesOnlyRig {
	t.Helper()
	w := droppedNewRepo(t)
	r := &prFetchRig{root: t.TempDir(), host: &prFetchTestHost{}}
	r.origin = filepath.Join(r.root, "o", "r.git")
	r.clone = filepath.Join(r.root, "r")
	w.git("init", "-q", "--bare", r.origin)
	w.commit("main0", "f", "one\ntwo\nthree\n", "d1/a", "a\n")
	w.git("push", "-q", r.origin, "HEAD:refs/heads/main")
	w.git("clone", "-q", r.origin, r.clone)
	return &mergesOnlyRig{prFetchRig: r, w: w}
}

// land commits files on main and pushes main.
func (m *mergesOnlyRig) land(files ...string) {
	m.w.on("main")
	m.w.commit("land", files...)
	m.w.git("push", "-q", m.origin, "main")
}

// branch checks out a new branch at start.
func (m *mergesOnlyRig) branch(name, start string) { m.w.git("checkout", "-q", "-b", name, start) }

// read runs MergesOnly on head, pushed as PR 7's head, against the reviewed head want; the clone is
// left with no ref under refs/swarm, whatever the outcome.
func (m *mergesOnlyRig) read(t *testing.T, want, head string) (MergesOnlyResult, error) {
	t.Helper()
	m.w.git("push", "-q", "-f", m.origin, head+":refs/pull/7/head")
	got, err := MergesOnly(m.deps(), MergesOnlyArgs{Fetch: m.args(prFetchTestRepo, head), Reviewed: want, GitMin: "2.0"})
	if refs := m.refs(t); refs != "" {
		t.Errorf("the read left %q", refs)
	}
	return got, err
}

// refused checks that the read refused with why.
func (m *mergesOnlyRig) refused(t *testing.T, want, head, why string) {
	t.Helper()
	got, err := m.read(t, want, head)
	if err != nil || got.Why != why || got.Carried || got.Merges != nil {
		t.Errorf("got %+v, %v; want the refusal %q", got, err, why)
	}
}

// A head past the reviewed one by git's own clean merges of main gives those merges, oldest first.
func TestMergesOnlyTakesCleanMerges(t *testing.T) {
	m := mergesOnlyFresh(t)
	m.branch("a", "main")
	rev := m.w.commit("a", "a.txt", "a1\n")
	m.land("g", "g1\n")
	m.w.on("a")
	a1 := m.w.merge("main")
	if got, err := m.read(t, rev, a1); err != nil || got.Why != "" || got.Carried || strings.Join(got.Merges, " ") != a1 {
		t.Errorf("one clean merge: got %+v, %v; want Merges [%s]", got, err, a1)
	}
	m.land("g", "g2\n")
	m.w.on("a")
	a2 := m.w.merge("main")
	if got, err := m.read(t, rev, a2); err != nil || strings.Join(got.Merges, " ") != a1+" "+a2 {
		t.Errorf("two clean merges: got %+v, %v; want Merges [%s %s], oldest first", got, err, a1, a2)
	}
}

// Each walk rule refuses, naming the commit that broke it: the reviewed head off the head's history,
// or reached only through a merge's second parent; a commit of the PR's own, the newest named first;
// a merge of more than two parents; a merge whose second parent is not on main.
func TestMergesOnlyWalkRefuses(t *testing.T) {
	m := mergesOnlyFresh(t)
	m.branch("n", "main")
	revN := m.w.commit("n1", "n.txt", "n1\n")
	n2 := m.w.commit("n2", "n.txt", "n2\n")
	m.refused(t, revN, n2, droppedShort(n2)+", after "+droppedShort(revN)+", is a commit of its own, not a merge of main")

	m.branch("y", revN)
	y2 := m.w.commit("y2", "y.txt", "y2\n")
	m.land("g", "g3\n")
	m.w.on("y")
	y := m.w.merge("main")
	m.refused(t, revN, y, droppedShort(y2)+", after "+droppedShort(revN)+", is a commit of its own, not a merge of main")

	m.branch("x", "main")
	x1 := m.w.commit("x1", "x.txt", "x1\n")
	revX := m.w.commit("x2", "x.txt", "x2\n")
	m.w.git("push", "-q", m.origin, revX+":refs/heads/x")
	(&droppedRepo{t: t, dir: m.clone}).git("fetch", "-q", "origin", "x")
	m.branch("xr", x1)
	xr := m.w.merge("main")
	m.refused(t, revX, xr, droppedShort(revX)+" is not in its history")

	m.branch("q", "main")
	revQ := m.w.commit("q1", "q.txt", "q1\n")
	m.w.on("main")
	m.w.merge("q")
	m.w.git("push", "-q", m.origin, "main")
	m.branch("qr", revQ+"~1")
	qr := m.w.merge("main")
	m.refused(t, revQ, qr, droppedShort(revQ)+" is not on its first-parent chain")

	m.branch("side", "main")
	side := m.w.commit("side", "side.txt", "s1\n")
	m.branch("s", "main")
	revS := m.w.commit("s", "s.txt", "s1\n")
	sm := m.w.merge("side")
	m.refused(t, revS, sm, "merge "+droppedShort(sm)+"'s second parent "+droppedShort(side)+" is not on main")

	m.branch("o1", "main")
	m.w.commit("o1", "o1.txt", "o1\n")
	m.branch("o2", "main")
	m.w.commit("o2", "o2.txt", "o2\n")
	m.branch("oct", "main")
	revO := m.w.commit("oct", "oct.txt", "oct\n")
	oct := m.w.merge("o1", "o2")
	m.refused(t, revO, oct, droppedShort(oct)+", after "+droppedShort(revO)+", merges more than two parents")
}

// mergesOnlyConflict leaves the merge of main into branch in progress, conflicts and all, after main
// renamed d1 to d2 and branch added d1/<file>, then commits it as fix leaves the work tree; it gives
// the merge, whose remerge-diff is not empty.
func (m *mergesOnlyRig) mergesOnlyConflict(t *testing.T, branch string, fix func()) string {
	t.Helper()
	m.w.on(branch)
	// git stops on the rename's conflict, as the shell test's merge does, so its exit is not read.
	if _, err := (git.Repo{}).Run(iface.GitCall{Dir: m.w.dir, Bound: droppedSetupBound, Args: []string{"merge", "-q", "--no-ff", "--no-commit", "main"}}); err != nil {
		t.Fatal(err)
	}
	fix()
	m.w.git("add", "-A")
	m.w.git("commit", "-q", "--no-edit")
	return m.w.git("rev-parse", "HEAD")
}

// A merge that is not git's own carries the review when the PR's own diff is the same on both heads,
// and is refused, saying the diff is not the same, when the merge changes it too.
func TestMergesOnlyCarry(t *testing.T) {
	m := mergesOnlyFresh(t)
	m.branch("r", "main")
	revR := m.w.commit("r", "d1/new", "n\n")
	m.branch("k", "main")
	revK := m.w.commit("k", "d1/k", "k\n")
	m.w.on("main")
	m.w.git("mv", "d1", "d2")
	m.w.commit("d1 to d2")
	m.w.git("push", "-q", m.origin, "main")
	keep := func(file, text string, extra bool) func() {
		return func() {
			if err := os.MkdirAll(filepath.Join(m.w.dir, "d1"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(m.w.dir, "d1", file), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(m.w.dir, "d2", file)); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if extra {
				if err := os.WriteFile(filepath.Join(m.w.dir, "extra"), []byte("e\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	r := m.mergesOnlyConflict(t, "r", keep("new", "n\n", false))
	if got, err := m.read(t, revR, r); err != nil || !got.Carried || got.Why != "" || got.Merges != nil {
		t.Errorf("a merge that keeps the PR's file where it was: got %+v, %v; want Carried", got, err)
	}
	k := m.mergesOnlyConflict(t, "k", keep("k", "k\n", true))
	notOwn := " is not git's own merge of its parents: its remerge-diff is not empty (a resolved conflict, a dropped line or an edit)"
	m.refused(t, revK, k, "merge "+droppedShort(k)+notOwn+", and the PR's own diff is not the same: it now changes extra")
	mergesOnlyReadsFail(t, m, revR, r, "merge "+droppedShort(r)+notOwn+", and the PR's own diff cannot be compared: _review-carry: ")

	// A submodule pointer set by hand in the merge, in a clone whose config hides pointers from git show, then
	// one whose .gitmodules hides this one from diff-tree too.
	m.branch("p", "main")
	revP := m.w.commit("p", "p", "p\n")
	m.land("g", "g1\n")
	m.w.on("p")
	m.w.git("merge", "-q", "--no-ff", "--no-commit", "main")
	m.w.git("update-index", "--add", "--cacheinfo", "160000,"+revP+",sub")
	m.w.git("commit", "-q", "--no-edit")
	p := m.w.git("rev-parse", "HEAD")
	(&droppedRepo{t: t, dir: m.clone}).git("config", "diff.ignoreSubmodules", "all")
	sub := "merge " + droppedShort(p) + notOwn + ", and the PR's own diff is not the same: it now changes sub"
	m.refused(t, revP, p, sub)
	if err := os.WriteFile(filepath.Join(m.clone, ".gitmodules"), []byte("[submodule \"sub\"]\n\tpath = sub\n\tignore = all\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.refused(t, revP, p, sub)
}

// mergesOnlyFailing is the git adapter, but a call fail picks exits 128 with two lines on stderr, as a
// git that cannot read the clone does.
type mergesOnlyFailing struct {
	iface.Repo
	fail func(args []string) bool
}

func (f mergesOnlyFailing) Run(call iface.GitCall) (iface.GitResult, error) {
	if f.fail(call.Args) {
		return iface.GitResult{Code: 128, Stderr: "fatal: boom\nmore\n"}, nil
	}
	return f.Repo.Run(call)
}

// mergesOnlyReadsFail holds the refusals of a read that fails on merge, whose remerge-diff is not empty:
// the remerge's names the last line git wrote, and each of the carry's reads names the compare it could
// not make, in _review-carry's words after uncompared. None leaves a ref.
func mergesOnlyReadsFail(t *testing.T, m *mergesOnlyRig, want, merge, uncompared string) {
	t.Helper()
	m.w.git("push", "-q", "-f", m.origin, merge+":refs/pull/7/head")
	for name, c := range map[string]struct {
		fail func(args []string) bool
		why  string
	}{
		"the remerge": {func(a []string) bool { return slices.Contains(a, "--remerge-diff") }, "git cannot remerge " + droppedShort(merge) + ": more"},
		"the carry's merge base": {func(a []string) bool { return a[0] == "merge-base" && a[1] != "--is-ancestor" },
			uncompared + "cannot find the merge base of " + droppedShort(want) + " with the base: git exited 128: fatal: boom"},
		"the carry's diff": {func(a []string) bool { return a[0] == "diff-tree" },
			uncompared + "cannot list " + droppedShort(want) + "'s own diff: git exited 128: fatal: boom"},
	} {
		d := m.deps()
		d.Repo = mergesOnlyFailing{Repo: d.Repo, fail: c.fail}
		got, err := MergesOnly(d, MergesOnlyArgs{Fetch: m.args(prFetchTestRepo, merge), Reviewed: want, GitMin: "2.0"})
		if err != nil || got.Why != c.why {
			t.Errorf("%s failing: got %+v, %v; want the refusal %q", name, got, err, c.why)
		}
		if refs := m.refs(t); refs != "" {
			t.Errorf("%s failing: left %q", name, refs)
		}
	}
}

// git below the minimum refuses before any fetch, naming its version; a fetch that stops is the error,
// its line starting base-merges:, and leaves no ref.
func TestMergesOnlyStops(t *testing.T) {
	m := mergesOnlyFresh(t)
	m.branch("a", "main")
	rev := m.w.commit("a", "a.txt", "a1\n")
	m.w.git("push", "-q", m.origin, rev+":refs/pull/7/head")
	ver, _ := RemergeGit(m.deps().Repo, "2.0")
	got, err := MergesOnly(m.deps(), MergesOnlyArgs{Fetch: m.args(prFetchTestRepo, rev), Reviewed: rev, GitMin: "999.0"})
	if want := "git " + ver + " is below 999.0, the first with git show --remerge-diff, which reads its merges"; err != nil || got.Why != want {
		t.Errorf("git below 999.0: got %+v, %v; want the refusal %q", got, err, want)
	}

	m.land("g", "g1\n")
	m.w.on("a")
	a1 := m.w.merge("main")
	got, err = MergesOnly(m.deps(), MergesOnlyArgs{Fetch: m.args(prFetchTestRepo, a1), Reviewed: rev, GitMin: "2.0"})
	if err == nil || !strings.HasPrefix(err.Error(), mergesOnlyWho+": ") || got.Why != "" {
		t.Errorf("a head the PR does not have: got %+v, %v; want the fetch's base-merges: stop", got, err)
	}
	if refs := m.refs(t); refs != "" {
		t.Errorf("the stopped fetch left %q", refs)
	}
}

// A compare's why is kept as bash read it: its last line, with every control byte out and every other
// byte, UTF-8 or not, as it was.
func TestMergesOnlyClean(t *testing.T) {
	for in, want := range map[string]string{
		"its change to f is not the same\n": "its change to f is not the same",
		"first\nits change to a\tb":         "its change to ab",
		"x\x7fy\x00z\xff":                   "xyz\xff",
		"":                                  "",
	} {
		if got := mergesOnlyClean(in); got != want {
			t.Errorf("mergesOnlyClean(%q) = %q, want %q", in, got, want)
		}
	}
}
