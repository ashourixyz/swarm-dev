package merge

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// PRFetch, DropRefs and RemergeGit, each against bash's pr_fetch, dropped_refs_drop and remerge_git:
// PRFetch on a local bare origin at <root>/o/r.git, whose path ends in o/r as a GitHub URL ends in
// owner/repo, and its clone <root>/r, which RepoDir names for the repo's name.

const (
	prFetchTestWho  = "dropped-lines"
	prFetchTestRepo = "o/r"
	prFetchTestN    = "7"
	prFetchTestID   = "42"
	prFetchTestRef  = PRFetchRefs + prFetchTestN + "-" + prFetchTestID
	prFetchTestURL  = "https://github.com/o/r/pull/7"
	prFetchTestWait = 30 * time.Second
	// prFetchTestLimit is how long a fetch cut at its one-second wait may take in all.
	prFetchTestLimit = 10 * time.Second
)

// prFetchRig is the origin, its clone, PR 7's head (head, on refs/pull/7/head) and main's tip, which
// moved after the clone was made, so the clone's origin/main (cloned) is not it.
type prFetchRig struct {
	root, origin, clone string
	head, tip, cloned   string
	host                *prFetchTestHost
}

func prFetchFresh(t *testing.T) *prFetchRig {
	t.Helper()
	w := droppedNewRepo(t)
	r := &prFetchRig{root: t.TempDir(), host: &prFetchTestHost{}}
	r.origin = filepath.Join(r.root, "o", "r.git")
	r.clone = filepath.Join(r.root, "r")
	w.git("init", "-q", "--bare", r.origin)
	r.cloned = w.commit("main0")
	w.git("push", "-q", r.origin, "HEAD:refs/heads/main")
	w.git("clone", "-q", r.origin, r.clone)
	r.tip = w.commit("main1")
	w.git("push", "-q", r.origin, "HEAD:refs/heads/main")
	r.head = w.commit("pr")
	w.git("push", "-q", r.origin, "HEAD:refs/pull/7/head")
	return r
}

// deps reads through the git adapter, its group killed at the bound, and r's gh double.
func (r *prFetchRig) deps() PRFetchDeps {
	return PRFetchDeps{
		Repo: git.Repo{Group: true}, Drop: git.Repo{Group: true}, Host: r.host,
		Nap: func(float64) error { return nil },
		RepoDir: func(name string) (string, error) {
			dir := filepath.Join(r.root, name)
			if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
				return "", errors.New("no repo at " + dir)
			}
			return dir, nil
		},
	}
}

func (r *prFetchRig) args(repo, head string) PRFetchArgs {
	return PRFetchArgs{Who: prFetchTestWho, Repo: repo, N: prFetchTestN, Head: head, Base: "main", ID: prFetchTestID,
		Fetch: func() time.Duration { return prFetchTestWait }, FetchSpec: "30", Moved: 60}
}

// at gives what rev names in the clone, or "" when it names nothing.
func (r *prFetchRig) at(rev string) string {
	got, err := git.Repo{}.Run(iface.GitCall{Dir: r.clone, Bound: droppedSetupBound, Args: []string{"rev-parse", "--verify", "--quiet", rev}})
	if err != nil || got.Code != 0 {
		return ""
	}
	return strings.TrimSpace(got.Stdout)
}

// refs lists every ref under refs/swarm in the clone.
func (r *prFetchRig) refs(t *testing.T) string {
	t.Helper()
	return (&droppedRepo{t: t, dir: r.clone}).git("for-each-ref", "--format=%(refname)", "refs/swarm")
}

// prFetchTestHost is a gh double: each call's arguments in calls, and every answer out on stdout with
// exit code exit.
type prFetchTestHost struct {
	calls []string
	out   string
	exit  int
}

func (h *prFetchTestHost) Run(_ context.Context, args ...string) iface.GhResult {
	h.calls = append(h.calls, strings.Join(args, " "))
	return iface.GhResult{Stdout: []byte(h.out), Exit: h.exit}
}

// A fetch leaves the PR's head at <ref>/head and main's tip at <ref>/base, and gives the clone, the
// refs' stem and the tip; it writes no FETCH_HEAD and leaves origin/main where the clone had it, as the
// empty --refmap keeps it. An <owner/repo> in another case than the origin's is the origin's: gh is not
// asked.
func TestPRFetchLeavesBothRefs(t *testing.T) {
	for _, repo := range []string{prFetchTestRepo, "O/r"} {
		t.Run(repo, func(t *testing.T) {
			r := prFetchFresh(t)
			got, err := PRFetch(r.deps(), r.args(repo, r.head))
			want := PRFetched{Dir: r.clone, Ref: prFetchTestRef, Tip: r.tip}
			if err != nil || got != want {
				t.Fatalf("PRFetch gave %+v, %v; want %+v", got, err, want)
			}
			if h, b := r.at(prFetchTestRef+"/head"), r.at(prFetchTestRef+"/base"); h != r.head || b != r.tip {
				t.Errorf("the refs are at %q and %q, want the head %q and the tip %q", h, b, r.head, r.tip)
			}
			if o := r.at("refs/remotes/origin/main"); o != r.cloned {
				t.Errorf("origin/main moved to %q, want it left at %q", o, r.cloned)
			}
			if _, err := os.Stat(filepath.Join(r.clone, ".git", "FETCH_HEAD")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("FETCH_HEAD: %v, want none written", err)
			}
			if len(r.host.calls) != 0 {
				t.Errorf("gh ran %q, want no call", r.host.calls)
			}
		})
	}
}

// A clone whose origin is not <owner/repo> is refused with bash's text, unless GitHub names the
// origin's repo as the one <owner/repo> now is (its full_name, in any case): then the fetch goes on,
// its bound read only once the lookup has ended, so the lookup's time never runs past an @ deadline.
// Every refusal leaves no ref, and starts no fetch.
func TestPRFetchOrigin(t *testing.T) {
	cases := []struct {
		name, out string
		exit      int
		ok        bool
	}{
		{name: "github names the origin's repo", out: "O/R\n", ok: true},
		{name: "github names another repo", out: "other/r\n"},
		{name: "gh fails", out: "o/r\n", exit: 1},
		{name: "gh answers nothing", out: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := prFetchFresh(t)
			r.host.out, r.host.exit = tc.out, tc.exit
			a, asked := r.args("old/r", r.head), -1
			a.Fetch = func() time.Duration { asked = len(r.host.calls); return prFetchTestWait }
			got, err := PRFetch(r.deps(), a)
			if want := map[bool]int{true: 1, false: -1}[tc.ok]; asked != want {
				t.Errorf("the fetch's bound was read after %d gh calls (-1 for never), want %d", asked, want)
			}
			want := "dropped-lines: " + r.clone + "'s origin is " + r.origin + " (o/r), not old/r"
			if tc.ok {
				if err != nil || got.Tip != r.tip {
					t.Errorf("PRFetch gave %+v, %v; want the fetch", got, err)
				}
			} else if err == nil || err.Error() != want || got != (PRFetched{}) {
				t.Errorf("PRFetch gave %+v, %v; want the stop %q", got, err, want)
			}
			if calls := strings.Join(r.host.calls, "|"); calls != "api repos/old/r --jq .full_name" {
				t.Errorf("gh ran %q, want the one lookup", calls)
			}
			if !tc.ok && r.refs(t) != "" {
				t.Errorf("refs left: %q", r.refs(t))
			}
		})
	}
}

// The stops before the fetch, each bash's text: no repo for the name, and a clone with no origin.
func TestPRFetchNoClone(t *testing.T) {
	r := prFetchFresh(t)
	_, err := PRFetch(r.deps(), r.args("o/missing", r.head))
	if want := "dropped-lines: no repo at " + filepath.Join(r.root, "missing"); err == nil || err.Error() != want {
		t.Errorf("no repo: %v, want %q", err, want)
	}
	(&droppedRepo{t: t, dir: r.clone}).git("remote", "remove", "origin")
	_, err = PRFetch(r.deps(), r.args(prFetchTestRepo, r.head))
	if want := "dropped-lines: " + r.clone + " has no origin, so it is not o/r's clone"; err == nil || err.Error() != want {
		t.Errorf("no origin: %v, want %q", err, want)
	}
}

// A PR whose head on origin is not <head> is refused naming both, and the refs the fetch made are gone.
func TestPRFetchHeadMoved(t *testing.T) {
	r := prFetchFresh(t)
	got, err := PRFetch(r.deps(), r.args(prFetchTestRepo, r.tip))
	want := "dropped-lines: " + prFetchTestURL + "'s head on " + r.origin + " (refs/pull/7/head) is " + r.head + ", not " + r.tip +
		": the PR moved, or GitHub has not updated the ref yet; run it on the head the PR has"
	if err == nil || err.Error() != want || got != (PRFetched{}) {
		t.Errorf("PRFetch gave %+v, %v; want the stop %q", got, err, want)
	}
	if refs := r.refs(t); refs != "" {
		t.Errorf("refs left: %q, want none", refs)
	}
}

// A fetch that fails gives git's last line, and one that fails to leave a base names the base's ref.
func TestPRFetchFails(t *testing.T) {
	r := prFetchFresh(t)
	a := r.args(prFetchTestRepo, r.head)
	a.N = "8" // origin has no refs/pull/8/head
	_, err := PRFetch(r.deps(), a)
	if want := "dropped-lines: git cannot fetch https://github.com/o/r/pull/8's head and main from " + r.origin +
		": fatal: couldn't find remote ref refs/pull/8/head"; err == nil || err.Error() != want {
		t.Errorf("PRFetch gave %v, want %q", err, want)
	}
	if refs := r.refs(t); refs != "" {
		t.Errorf("refs left: %q, want none", refs)
	}
}

// A fetch past its wait stops with the wait's text near the wait, its whole group killed, so the child
// the hung upload-pack started is gone too, and leaves no ref; a wait whose deadline has passed starts
// no fetch and stops with the same text.
func TestPRFetchPastItsWait(t *testing.T) {
	r := prFetchFresh(t)
	children := filepath.Join(r.root, "children")
	hang := filepath.Join(r.root, "hang")
	script := "#!/bin/sh\n[ $# -gt 0 ] || exit 0\nsleep 30 &\necho $! >> " + strconv.Quote(children) + "\nexec sleep 30\n"
	if err := os.WriteFile(hang, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	// macOS checks a new script on its first run, for seconds on a busy machine: run it once here, with no
	// argument, so the fetch's 1 s is not spent on the check.
	if err := exec.Command(hang).Run(); err != nil {
		t.Fatal(err)
	}
	(&droppedRepo{t: t, dir: r.clone}).git("config", "remote.origin.uploadpack", hang)
	want := "dropped-lines: git did not fetch " + prFetchTestURL + "'s head and main from " + r.origin + " within 1s"
	a := r.args(prFetchTestRepo, r.head)
	a.Fetch, a.FetchSpec = func() time.Duration { return time.Second }, "1"
	start := time.Now()
	_, err := PRFetch(r.deps(), a)
	if took := time.Since(start); err == nil || err.Error() != want || took > prFetchTestLimit {
		t.Errorf("PRFetch gave %v after %v; want %q within %v", err, took, want, prFetchTestLimit)
	}
	if refs := r.refs(t); refs != "" {
		t.Errorf("refs left: %q, want none", refs)
	}
	prFetchChildGone(t, children)

	if err := os.Remove(children); err != nil {
		t.Fatal(err)
	}
	a.Fetch, a.FetchSpec = func() time.Duration { return 0 }, "@1"
	_, err = PRFetch(r.deps(), a)
	if want := strings.Replace(want, "within 1s", "within @1s", 1); err == nil || err.Error() != want {
		t.Errorf("a passed deadline: %v, want %q", err, want)
	}
	if _, err := os.Stat(children); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a passed deadline started the fetch: %v", err)
	}
}

// prFetchChildGone fails the test unless the process whose pid the file holds is gone within the limit.
func prFetchChildGone(t *testing.T, file string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(prFetchTestLimit); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Errorf("the hung fetch's child %d still runs", pid)
}

// DropRefs deletes both refs where they are, and is no error where one or both are not.
func TestDropRefs(t *testing.T) {
	r := prFetchFresh(t)
	c := &droppedRepo{t: t, dir: r.clone}
	c.git("update-ref", prFetchTestRef+"/head", r.cloned)
	c.git("update-ref", prFetchTestRef+"/base", r.cloned)
	c.git("update-ref", PRFetchRefs+"7-43/head", r.cloned) // another run's
	DropRefs(git.Repo{}, r.clone, prFetchTestRef)
	if refs := r.refs(t); refs != PRFetchRefs+"7-43/head" {
		t.Errorf("refs left: %q, want only the other run's", refs)
	}
	DropRefs(git.Repo{}, r.clone, PRFetchRefs+"7-43") // its base is not there
	DropRefs(git.Repo{}, r.clone, prFetchTestRef)     // neither is
	if refs := r.refs(t); refs != "" {
		t.Errorf("refs left: %q, want none", refs)
	}
}

// prFetchVersionRepo is a git double that answers git version, run as bash ran it, with its out, or
// fails. Any other call fails the test.
type prFetchVersionRepo struct {
	out   string
	fail  bool
	calls []iface.SignerCall
}

func (g *prFetchVersionRepo) RunSigner(call iface.SignerCall) (iface.SignerResult, error) {
	g.calls = append(g.calls, call)
	if g.fail {
		return iface.SignerResult{Code: 1, Stdout: "git version 9.9.9\n"}, nil
	}
	return iface.SignerResult{Stdout: g.out}, nil
}

// prFetchVersionOnly is the panic of a call the version double does not answer.
const prFetchVersionOnly = "RemergeGit ran something other than git version"

func (*prFetchVersionRepo) Run(iface.GitCall) (iface.GitResult, error)     { panic(prFetchVersionOnly) }
func (*prFetchVersionRepo) LookPath(string) (string, error)                { panic(prFetchVersionOnly) }
func (*prFetchVersionRepo) Probe(iface.Probe, time.Duration) (bool, error) { panic(prFetchVersionOnly) }

// RemergeGit against 2.38: its version cut at the first space, a minor below refused and an equal or
// newer one passed, and a git version that fails is of unknown version, refused.
func TestRemergeGit(t *testing.T) {
	cases := []struct {
		out     string
		fail    bool
		wantVer string
		wantOK  bool
	}{
		{out: "git version 2.37.9\n", wantVer: "2.37.9"},
		{out: "git version 2.38.0\n", wantVer: "2.38.0", wantOK: true},
		{out: "git version 2.45.1\n", wantVer: "2.45.1", wantOK: true},
		{out: "git version 2.39.5 (Apple Git-154)\n", wantVer: "2.39.5", wantOK: true},
		{out: "git version 1.99.0\n", wantVer: "1.99.0"},
		{out: "git version 3.0\n", wantVer: "3.0", wantOK: true},
		{fail: true, wantVer: RemergeUnknown},
	}
	for _, tc := range cases {
		g := &prFetchVersionRepo{out: tc.out, fail: tc.fail}
		ver, ok := RemergeGit(g, "2.38")
		if ver != tc.wantVer || ok != tc.wantOK {
			t.Errorf("git answering %q (failing %v): %q, %v; want %q, %v", tc.out, tc.fail, ver, ok, tc.wantVer, tc.wantOK)
		}
		if len(g.calls) != 1 || strings.Join(g.calls[0].Argv, " ") != "git version" || g.calls[0].Bound <= 0 || g.calls[0].Dir != "" {
			t.Errorf("git ran %+v, want one bounded git version, with no -C, in this folder", g.calls)
		}
	}
	if ver, ok := RemergeGit(git.Repo{}, "2.0"); !ok || ver == RemergeUnknown {
		t.Errorf("this machine's git: %q, %v; want its version, 2.0 or newer", ver, ok)
	}
}
