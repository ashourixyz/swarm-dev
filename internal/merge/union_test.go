package merge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Union on a local bare origin at <root>/o/r.git, whose path ends in o/r as a GitHub URL ends in
// owner/repo, and its clone <root>/r, which RepoDir names for the repo's name and which signs with
// unionCommitTestGPG. Each case leaves no ref under refs/swarm in the clone, nothing in TMPDIR and,
// unless it pushed, origin's story/s where it was.

const (
	unionTestList    = "docs/port/x.tsv"
	unionTestOther   = "bin/y.sh"
	unionTestBranch  = "story/s"
	unionTestTrailer = "Co-Authored-By: Test Bot <bot@example.com>"
	unionTestCross   = `{"isCrossRepository": false}`
	unionTestBound   = 30 * time.Second
)

// unionTestRig is the origin, the repo its commits were made in and the clone. b0 is the base the PR
// heads start from and m1 main's tip, which adds a row to the list file and a line to bin/y.sh. Each
// head adds a row to the list file too: p1 nothing else, p2 changes the base's row, p3 adds a line to
// bin/y.sh and p4 touches neither file.
type unionTestRig struct {
	t                         *testing.T
	root, origin, work, clone string
	sign, tmp, refused        string
	b0, m1, p1, p2, p3, p4    string
	host                      *prFetchTestHost
}

func unionTestStart(t *testing.T) *unionTestRig {
	t.Helper()
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	r := &unionTestRig{t: t, root: root, origin: filepath.Join(root, "o", "r.git"), work: filepath.Join(root, "w"),
		clone: filepath.Join(root, "r"), sign: filepath.Join(root, "sign"), tmp: filepath.Join(root, "tmp"),
		refused: filepath.Join(root, "refused"), host: &prFetchTestHost{}}
	for _, d := range []string{r.sign, r.tmp} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TMPDIR", r.tmp)
	r.git(root, "init", "-q", "-b", "main", r.work)
	r.b0 = r.commit("main", unionTestList, "a\n", unionTestOther, "y\n")
	r.p1 = r.commit("pr1", unionTestList, "a\np\n")
	r.p2 = r.commit("pr2", unionTestList, "b\np\n")
	r.p3 = r.commit("pr3", unionTestList, "a\np\n", unionTestOther, "y\ny-pr\n")
	r.p4 = r.commit("pr4", "bin/z.sh", "z\n")
	r.git(r.work, "checkout", "-q", "main")
	r.m1 = r.commit("main", unionTestList, "a\nm\n", unionTestOther, "y\ny-main\n")
	r.git(root, "init", "-q", "--bare", r.origin)
	r.git(r.work, "push", "-q", r.origin, "main", "refs/heads/pr*:refs/keep/pr*") // the heads' objects, for pr to point at
	r.git(root, "clone", "-q", r.origin, r.clone)
	for _, kv := range [][2]string{{"user.name", "Swarm Test"}, {"user.email", "swarm@example.com"},
		{"gpg.format", "openpgp"}, {"gpg.program", filepath.Join(r.sign, "gpg")}} {
		r.git(r.clone, "config", kv[0], kv[1])
	}
	r.write(filepath.Join(r.sign, "gpg"), strings.Replace(unionCommitTestGPG, "%s", r.sign, 1))
	r.write(filepath.Join(r.origin, "hooks", "pre-receive"),
		"#!/bin/sh\ncat > /dev/null\n[ ! -e '"+r.refused+"' ] || { echo 'story/s is protected' >&2; exit 1; }\n")
	return r
}

// git runs git -C dir with args as a plain committer, and gives its stdout with the ends trimmed; any
// failure ends the test.
func (r *unionTestRig) git(dir string, args ...string) string {
	r.t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: unionTestBound,
		Args: append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgSign=false"}, args...)})
	if err != nil || got.TimedOut || got.Code != 0 {
		r.t.Fatalf("git %q: %v %+v", args, err, got)
	}
	return strings.TrimSpace(got.Stdout)
}

// commit writes each file (path, then content) on branch, which starts at b0 unless it is main, and
// gives the commit.
func (r *unionTestRig) commit(branch string, files ...string) string {
	r.t.Helper()
	if branch != "main" {
		r.git(r.work, "checkout", "-q", "-b", branch, r.b0)
	}
	for i := 0; i+1 < len(files); i += 2 {
		path := filepath.Join(r.work, files[i])
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(files[i+1]), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git(r.work, "add", "-A")
	r.git(r.work, "commit", "-q", "-m", branch)
	return r.git(r.work, "rev-parse", "HEAD")
}

// write makes path an executable file holding data.
func (r *unionTestRig) write(path, data string) {
	r.t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

// pr sets PR 7 on origin: its branch at branch ("" for none) and refs/pull/7/head at head; gh says
// the branch is no fork's, and the signer and origin take what they are given.
func (r *unionTestRig) pr(head, branch string) {
	r.t.Helper()
	r.git(r.origin, "update-ref", "refs/pull/7/head", head)
	if branch == "" {
		r.git(r.origin, "update-ref", "-d", "refs/heads/"+unionTestBranch)
	} else {
		r.git(r.origin, "update-ref", "refs/heads/"+unionTestBranch, branch)
	}
	for _, f := range []string{filepath.Join(r.sign, "log"), filepath.Join(r.sign, "fail"), r.refused} {
		if err := os.RemoveAll(f); err != nil {
			r.t.Fatal(err)
		}
	}
	*r.host = prFetchTestHost{out: unionTestCross}
}

// args are the Union arguments for PR 7 of o/r at head, merging main into story/s.
func (r *unionTestRig) args(head string) UnionArgs {
	return UnionArgs{Repo: prFetchTestRepo, N: prFetchTestN, Head: head, Base: "main", Branch: unionTestBranch, ID: prFetchTestID,
		FetchWait: unionTestBound, FetchSpec: "30", Moved: 60, Trailers: unionTestTrailer + "\n"}
}

// run runs Union over repo (git's adapter, its group killed at each bound, for nil) and checks what
// every return leaves: no fetched ref and an empty TMPDIR.
func (r *unionTestRig) run(repo iface.Repo, a UnionArgs) (UnionResult, error) {
	r.t.Helper()
	if repo == nil {
		repo = git.Repo{Group: true}
	}
	got, err := Union(UnionDeps{Fetch: PRFetchDeps{Repo: repo, Drop: git.Repo{Group: true}, Host: r.host,
		Nap:     func(float64) error { return nil },
		RepoDir: func(name string) (string, error) { return filepath.Join(r.root, name), nil }},
		Store: store.Files{}, IsList: unionTreeTestIsList}, a)
	if refs := r.git(r.clone, "for-each-ref", "refs/swarm"); refs != "" {
		r.t.Errorf("Union left refs under refs/swarm: %q", refs)
	}
	if left, rerr := os.ReadDir(r.tmp); rerr != nil || len(left) != 0 {
		r.t.Errorf("TMPDIR after Union holds %v (%v), want nothing", left, rerr)
	}
	return got, err
}

// unionTestOldGit is git's adapter whose git version answers 2.37.9, older than UnionGitMin.
type unionTestOldGit struct{ git.Repo }

func (unionTestOldGit) RunSigner(iface.SignerCall) (iface.SignerResult, error) {
	return iface.SignerResult{Stdout: "git version 2.37.9\n"}, nil
}

// unionTestSlowLsRemote is git's adapter whose ls-remote runs past its bound.
type unionTestSlowLsRemote struct{ git.Repo }

func (g unionTestSlowLsRemote) Run(call iface.GitCall) (iface.GitResult, error) {
	if len(call.Args) > 0 && call.Args[0] == "ls-remote" {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return g.Repo.Run(call)
}

// TestUnionPushes checks a conflict only in the list file: Union asks gh about a fork once, signs a
// merge of the PR's head and main whose list file holds the base's row, the PR's, then main's, whose
// message ends with the trailer, pushes it to story/s and names the file.
func TestUnionPushes(t *testing.T) {
	r := unionTestStart(t)
	r.pr(r.p1, r.p1)
	got, err := r.run(nil, r.args(r.p1))
	if err != nil {
		t.Fatalf("Union: %v", err)
	}
	if want := []string{unionTestList}; got.Commit != r.git(r.origin, "rev-parse", unionTestBranch) || strings.Join(got.Files, " ") != want[0] {
		t.Errorf("Union gave %+v; want origin's story/s and files %v", got, want)
	}
	if calls := strings.Join(r.host.calls, "|"); calls != "pr view 7 --repo o/r --json isCrossRepository" {
		t.Errorf("gh calls %q, want the one fork read", calls)
	}
	if parents := r.git(r.origin, "rev-list", "--parents", "-n", "1", got.Commit); parents != got.Commit+" "+r.p1+" "+r.m1 {
		t.Errorf("parents %q, want the PR's head then main", parents)
	}
	if list := r.git(r.origin, "show", got.Commit+":"+unionTestList); list != "a\np\nm" {
		t.Errorf("the list file holds %q, want the base's row, the PR's, then main's", list)
	}
	if y := r.git(r.origin, "show", got.Commit+":"+unionTestOther); y != "y\ny-main" {
		t.Errorf("bin/y.sh holds %q, want main's clean change", y)
	}
	want := unionMessage("main", unionTestBranch, got.Files) + "\n\n" + unionTestTrailer
	if msg := r.git(r.origin, "log", "-1", "--format=%B", got.Commit); msg != want {
		t.Errorf("message %q, want %q", msg, want)
	}
	if obj := r.git(r.origin, "cat-file", "commit", got.Commit); !strings.Contains(obj, "\ngpgsig ") {
		t.Errorf("the merge is not signed:\n%s", obj)
	}
}

// TestUnionMessage checks the commit message base_union wrote, files joined with commas.
func TestUnionMessage(t *testing.T) {
	want := "Merge main into story/s, keeping both sides of docs/port/a.tsv, tests/speed_list.txt\n\n" +
		"GitHub could not merge main in: it conflicted only in append-only list files, where both sides only added lines. " +
		"swarm.sh merge kept both sides' lines, ours then theirs."
	if got := unionMessage("main", "story/s", []string{"docs/port/a.tsv", "tests/speed_list.txt"}); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// TestUnionRefuses checks each stop, in base_union's words, before anything is signed or pushed: a
// missing branch name, old git, a fork's PR or a gh answer that does not say, the fetch's stop, origin's
// branch gone, moved or unread in time, and UnionTree's and UnionCommit's refusals. It goes red if the
// fork check, the ls-remote check or the refs' drop is taken out.
func TestUnionRefuses(t *testing.T) {
	r := unionTestStart(t)
	s7 := func(sha string) string { return sha[:droppedShortChars] }
	cases := []struct {
		name         string
		head, branch string     // PR 7's head (refs/pull/7/head) and origin's story/s
		set          func()     // what else the case changes before Union runs
		repo         iface.Repo // the git Union runs; nil for git's adapter
		args         func(UnionArgs) UnionArgs
		want         string // the stop, or its start when prefix is set
		prefix       bool
		asked        bool // whether gh was asked about a fork
		signs        bool // whether the signer ran
	}{
		{name: "no branch name", head: r.p1, branch: r.p1, args: func(a UnionArgs) UnionArgs { a.Branch = ""; return a },
			want: "merge does not know the PR's branch"},
		{name: "old git", head: r.p1, branch: r.p1, repo: unionTestOldGit{git.Repo{Group: true}},
			want: "git 2.37.9 is below 2.38, the first with merge-tree --write-tree"},
		{name: "a fork's PR", head: r.p1, branch: r.p1, set: func() { r.host.out = `{"isCrossRepository": true}` },
			want: "the PR's branch is in a fork, not o/r, so merge does not push to it", asked: true},
		{name: "gh fails", head: r.p1, branch: r.p1, set: func() { r.host.exit = 1 },
			want: "gh cannot say whether the PR's branch is in o/r", asked: true},
		{name: "gh gives no object", head: r.p1, branch: r.p1, set: func() { r.host.out = `[]` },
			want: "gh cannot say whether the PR's branch is in o/r", asked: true},
		{name: "gh gives no isCrossRepository", head: r.p1, branch: r.p1, set: func() { r.host.out = `{}` },
			want: "gh cannot say whether the PR's branch is in o/r", asked: true},
		{name: "gh gives a number", head: r.p1, branch: r.p1, set: func() { r.host.out = `{"isCrossRepository": 0}` },
			want: "gh cannot say whether the PR's branch is in o/r", asked: true},
		{name: "the PR moved", head: r.p2, branch: r.p1, args: func(a UnionArgs) UnionArgs { a.Head = r.p1; return a },
			want: "base-union: https://github.com/o/r/pull/7's head on " + r.origin + " (refs/pull/7/head) is " + r.p2 + ", not " + r.p1, prefix: true, asked: true},
		{name: "origin has no branch", head: r.p1, want: "origin has no branch story/s", asked: true},
		{name: "a branch that moved", head: r.p1, branch: r.m1,
			want: "origin's story/s is at " + s7(r.m1) + ", not " + s7(r.p1) + ": the branch moved", asked: true},
		{name: "the ls-remote past its wait", head: r.p1, branch: r.p1, repo: unionTestSlowLsRemote{git.Repo{Group: true}},
			want: "git did not read story/s on origin within 30s", asked: true},
		{name: "no conflict", head: r.p4, branch: r.p4,
			want: "git merges main (" + s7(r.m1) + ") into " + s7(r.p4) + " with no conflict, so GitHub's refusal is no conflict merge can resolve", asked: true},
		{name: "another file conflicts", head: r.p3, branch: r.p3,
			want: "bin/y.sh conflicts too, and it is not one of the append-only list files", asked: true},
		{name: "the PR changed a base row", head: r.p2, branch: r.p2,
			want: unionTestList + `: conflict hunk 1 is not only added lines: a side changed or deleted the base line "a"`, asked: true},
		{name: "the signer fails", head: r.p1, branch: r.p1, set: func() { r.write(filepath.Join(r.sign, "fail"), "") },
			want: "git cannot make the signed merge commit: ", prefix: true, asked: true, signs: true},
		{name: "origin refuses the push", head: r.p1, branch: r.p1, set: func() { r.write(r.refused, "") },
			want: "git cannot push ", prefix: true, asked: true, signs: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r.t = t
			r.pr(tc.head, tc.branch)
			if tc.set != nil {
				tc.set()
			}
			a := r.args(tc.head)
			if tc.args != nil {
				a = tc.args(a)
			}
			got, err := r.run(tc.repo, a)
			if err == nil || tc.prefix && !strings.HasPrefix(err.Error(), tc.want) || !tc.prefix && err.Error() != tc.want {
				t.Fatalf("Union gave %+v, %v; want the stop %q", got, err, tc.want)
			}
			if asked := len(r.host.calls) > 0; asked != tc.asked {
				t.Errorf("gh asked about a fork: %v, want %v (calls %q)", asked, tc.asked, r.host.calls)
			}
			if _, err := os.Stat(filepath.Join(r.sign, "log")); (err == nil) != tc.signs {
				t.Errorf("the signer ran: %v, want %v", err == nil, tc.signs)
			}
			if tc.branch != "" {
				if at := r.git(r.origin, "rev-parse", unionTestBranch); at != tc.branch {
					t.Errorf("origin's story/s is at %s, want it left at %s", at, tc.branch)
				}
			}
		})
	}
}
