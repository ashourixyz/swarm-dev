package base

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// doubleRanSigner is the panic of the Repo double's other methods: Pick runs git through Run only.
const doubleRanSigner = "base: Pick ran something other than git through Run"

// testDir is the checkout every Pick test names.
const testDir = "/repos/svc"

// scriptedRepo is a Repo double: it answers each git call by its first argument from answers (a
// missing one exits 0 with no output), and logs each call's arguments, one line each, with the bound.
type scriptedRepo struct {
	answers  map[string]iface.GitResult
	startErr error // when set, every call fails to start with it
	calls    []string
	bounds   []time.Duration
	dirs     []string
}

func (r *scriptedRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	r.calls = append(r.calls, strings.Join(call.Args, " "))
	r.bounds = append(r.bounds, call.Bound)
	r.dirs = append(r.dirs, call.Dir)
	if r.startErr != nil {
		return iface.GitResult{}, r.startErr
	}
	return r.answers[call.Args[0]], nil
}
func (*scriptedRepo) RunSigner(iface.SignerCall) (iface.SignerResult, error) { panic(doubleRanSigner) }
func (*scriptedRepo) LookPath(string) (string, error)                        { panic(doubleRanSigner) }
func (*scriptedRepo) Probe(iface.Probe, time.Duration) (bool, error)         { panic(doubleRanSigner) }

// heads is ls-remote --heads output naming each branch.
func heads(branches ...string) iface.GitResult {
	var out strings.Builder
	for _, b := range branches {
		out.WriteString("0123456789abcdef0123456789abcdef01234567\trefs/heads/" + b + "\n")
	}
	return iface.GitResult{Stdout: out.String()}
}

// fetchCall is the fetch Pick runs for branch b.
func fetchCall(b string) string {
	return "fetch -q origin +refs/heads/" + b + ":refs/remotes/origin/" + b
}

// pick runs Pick on testDir with branches and repo, and gives its branch, its error's text ("" for
// none), and what it wrote to stdout and stderr.
func pick(repo *scriptedRepo, branches string) (string, string, string, string) {
	var out, errs strings.Builder
	b, err := Pick(Input{Repo: repo, Dir: testDir, Branches: branches, Stdout: &out, Stderr: &errs})
	why := ""
	if err != nil {
		why = err.Error()
	}
	return b, why, out.String(), errs.String()
}

// If Pick took a listed branch origin lacks, took them out of order, stopped splitting the list on
// tabs, matched a ref by a prefix or in the wrong field, asked the clone's cached refs instead of
// ls-remote, fell back to the next branch when a fetch failed, dropped git's stderr or the fetch's
// stdout, or changed a die text from base_for's, a row goes red. The texts are written out here, not
// taken from the code.
func TestPickListed(t *testing.T) {
	failed := iface.GitResult{Code: 1, Stderr: "error: cannot lock ref 'refs/remotes/origin/dev'\n"}
	for _, tc := range []struct {
		name, branches string
		answers        map[string]iface.GitResult
		want, why      string
		stdout, stderr string
		calls          []string
	}{
		{"the first listed branch origin has", "dev main", map[string]iface.GitResult{"ls-remote": heads("main", "dev")},
			"dev", "", "", "", []string{"ls-remote --heads origin", fetchCall("dev")}},
		{"the next one, when origin lacks the first", "dev main", map[string]iface.GitResult{"ls-remote": heads("main")},
			"main", "", "", "", []string{"ls-remote --heads origin", fetchCall("main")}},
		{"names split on a tab as on spaces", "dev\t main", map[string]iface.GitResult{"ls-remote": heads("main")},
			"main", "", "", "", []string{"ls-remote --heads origin", fetchCall("main")}},
		{"a ref that only starts with the name, or names it in the first field, is not it", "dev main",
			map[string]iface.GitResult{"ls-remote": {Stdout: "x\trefs/heads/devx\nx refs/heads/dev/y\nrefs/heads/dev\n" + heads("main").Stdout}},
			"main", "", "", "", []string{"ls-remote --heads origin", fetchCall("main")}},
		{"origin has none of them", "dev  main", map[string]iface.GitResult{"ls-remote": heads("trunk")},
			"", testDir + ": origin has none of base_branches (dev  main)", "", "", []string{"ls-remote --heads origin"}},
		{"ls-remote fails, saying why on stderr", "dev main",
			map[string]iface.GitResult{"ls-remote": {Code: 128, Stdout: heads("dev").Stdout, Stderr: "fatal: 'origin' does not appear to be a git repository\n"}},
			"", testDir + ": cannot list origin's branches", "", "fatal: 'origin' does not appear to be a git repository\n", []string{"ls-remote --heads origin"}},
		{"a listed branch that will not fetch stops it, never falling back", "dev main",
			map[string]iface.GitResult{"ls-remote": heads("dev", "main"), "fetch": failed},
			"", testDir + ": cannot fetch dev", "", failed.Stderr, []string{"ls-remote --heads origin", fetchCall("dev")}},
		{"the fetch's own stdout and stderr pass on", "main",
			map[string]iface.GitResult{"ls-remote": heads("main"), "fetch": {Stdout: "fetched\n", Stderr: "warning: w\n"}},
			"main", "", "fetched\n", "warning: w\n", []string{"ls-remote --heads origin", fetchCall("main")}},
	} {
		repo := &scriptedRepo{answers: tc.answers}
		b, why, out, errs := pick(repo, tc.branches)
		if b != tc.want || why != tc.why || out != tc.stdout || errs != tc.stderr || !slices.Equal(repo.calls, tc.calls) {
			t.Errorf("%s: got %q, error %q, stdout %q, stderr %q, calls %q\nwant %q, %q, %q, %q, %q",
				tc.name, b, why, out, errs, repo.calls, tc.want, tc.why, tc.stdout, tc.stderr, tc.calls)
		}
	}
}

// If Pick took the clone's cached origin/HEAD without asking origin (set-head --auto), went on to
// symbolic-ref after set-head failed, passed set-head's own output on where base_for dropped it, kept
// origin/ or a newline on the branch, or changed the die text, a row goes red.
func TestPickDefault(t *testing.T) {
	setHead := "remote set-head origin --auto"
	symRef := "symbolic-ref -q --short refs/remotes/origin/HEAD"
	noisy := iface.GitResult{Stdout: "origin/HEAD set to trunk\n", Stderr: "set-head said\n"}
	for _, tc := range []struct {
		name, branches string
		answers        map[string]iface.GitResult
		want, why      string
		stderr         string
		calls          []string
	}{
		{"origin's default branch", "", map[string]iface.GitResult{"remote": noisy, "symbolic-ref": {Stdout: "origin/trunk\n\n"}},
			"trunk", "", "", []string{setHead, symRef, fetchCall("trunk")}},
		{"a list of spaces only is no list", "   ", map[string]iface.GitResult{"symbolic-ref": {Stdout: "origin/main\n"}},
			"main", "", "", []string{setHead, symRef, fetchCall("main")}},
		{"set-head fails", "", map[string]iface.GitResult{"remote": {Code: 128, Stderr: "fatal: no origin\n"}},
			"", testDir + ": cannot tell origin's default branch", "", []string{setHead}},
		{"symbolic-ref fails", "", map[string]iface.GitResult{"symbolic-ref": {Code: 1, Stderr: "fatal: ref\n"}},
			"", testDir + ": cannot tell origin's default branch", "fatal: ref\n", []string{setHead, symRef}},
		{"the default will not fetch", "", map[string]iface.GitResult{"symbolic-ref": {Stdout: "origin/main\n"}, "fetch": {Code: 1}},
			"", testDir + ": cannot fetch main", "", []string{setHead, symRef, fetchCall("main")}},
	} {
		repo := &scriptedRepo{answers: tc.answers}
		b, why, out, errs := pick(repo, tc.branches)
		if b != tc.want || why != tc.why || out != "" || errs != tc.stderr || !slices.Equal(repo.calls, tc.calls) {
			t.Errorf("%s: got %q, error %q, stdout %q, stderr %q, calls %q\nwant %q, %q, nothing, %q, %q",
				tc.name, b, why, out, errs, repo.calls, tc.want, tc.why, tc.stderr, tc.calls)
		}
	}
}

// If Pick ran a git with no bound or in another folder, or said nothing of a git that ran past its
// bound or never started, a row goes red: bash's base_for gave git no bound, so a hung origin held a
// build start for good.
func TestPickBound(t *testing.T) {
	repo := &scriptedRepo{answers: map[string]iface.GitResult{"ls-remote": heads("dev"), "fetch": {Code: -9, TimedOut: true}}}
	if _, why, _, _ := pick(repo, "dev"); why != testDir+": cannot fetch dev (git ran past 300 s)" {
		t.Errorf("a fetch past the bound: error %q", why)
	}
	for i, b := range repo.bounds {
		if b != 5*time.Minute || repo.dirs[i] != testDir {
			t.Errorf("call %q: bound %v in %q, want 5m0s in %q", repo.calls[i], b, repo.dirs[i], testDir)
		}
	}
	repo = &scriptedRepo{answers: map[string]iface.GitResult{"remote": {Code: -9, TimedOut: true}}}
	if _, why, _, _ := pick(repo, ""); why != testDir+": cannot tell origin's default branch (git ran past 300 s)" {
		t.Errorf("a set-head past the bound: error %q", why)
	}
	repo = &scriptedRepo{startErr: errors.New("exec: \"git\": executable file not found in $PATH")}
	if _, why, _, _ := pick(repo, "dev"); why != testDir+": cannot list origin's branches (git did not start: exec: \"git\": executable file not found in $PATH)" {
		t.Errorf("a git that does not start: error %q", why)
	}
}

// reportAt is a Report whose deadline is left away, which logs each cut read into cuts.
func reportAt(left time.Duration, cuts *[]string) *Report {
	return &Report{Left: func() time.Duration { return left }, Cut: func(read string) { *cuts = append(*cuts, read) }}
}

// If a report's deadline stopped bounding ls-remote or fetch, bounded set-head or symbolic-ref (status
// leaves set-head unbounded, as a kill mid-write leaves a stale ref lock), started a read with under a
// millisecond left, named a cut read otherwise than status's git wrapper does, or named one GitBound
// cut, a row goes red.
func TestPickReport(t *testing.T) {
	var cuts []string
	repo := &scriptedRepo{answers: map[string]iface.GitResult{"ls-remote": heads("dev")}}
	var errs strings.Builder
	b, err := Pick(Input{Repo: repo, Dir: testDir, Branches: "dev", Stdout: &errs, Stderr: &errs, Report: reportAt(10*time.Second, &cuts)})
	if b != "dev" || err != nil || !slices.Equal(repo.bounds, []time.Duration{10 * time.Second, 10 * time.Second}) || len(cuts) != 0 {
		t.Errorf("10 s left: %q, %v, bounds %v, cuts %q; want dev, both reads bound to 10s, none cut", b, err, repo.bounds, cuts)
	}

	cuts, repo = nil, &scriptedRepo{answers: map[string]iface.GitResult{"symbolic-ref": {Stdout: "origin/main\n"}}}
	b, err = Pick(Input{Repo: repo, Dir: testDir, Stdout: &errs, Stderr: &errs, Report: reportAt(10*time.Second, &cuts)})
	if want := []time.Duration{GitBound, GitBound, 10 * time.Second}; b != "main" || err != nil || !slices.Equal(repo.bounds, want) {
		t.Errorf("the default under a report: %q, %v, bounds %v; want main, set-head and symbolic-ref on GitBound, the fetch on 10s", b, err, repo.bounds)
	}

	for _, tc := range []struct {
		name, branches string
		left           time.Duration
		answers        map[string]iface.GitResult
		why            string
		calls, cuts    []string
	}{
		{"under a millisecond left: ls-remote never starts", "dev", MinLeft - 1, nil,
			testDir + ": cannot list origin's branches (cut at the report's deadline)", nil, []string{"git ls-remote"}},
		{"the fetch cut at the deadline", "dev", time.Second,
			map[string]iface.GitResult{"ls-remote": heads("dev"), "fetch": {Code: -9, TimedOut: true}},
			testDir + ": cannot fetch dev (cut at the report's deadline)", []string{"ls-remote --heads origin", fetchCall("dev")}, []string{"git fetch"}},
		{"a deadline past GitBound: GitBound's cut, named to no report", "dev", time.Hour,
			map[string]iface.GitResult{"ls-remote": {Code: -9, TimedOut: true}},
			testDir + ": cannot list origin's branches (git ran past 300 s)", []string{"ls-remote --heads origin"}, nil},
	} {
		cuts, repo = nil, &scriptedRepo{answers: tc.answers}
		_, err := Pick(Input{Repo: repo, Dir: testDir, Branches: tc.branches, Stdout: &errs, Stderr: &errs, Report: reportAt(tc.left, &cuts)})
		why := ""
		if err != nil {
			why = err.Error()
		}
		if why != tc.why || !slices.Equal(repo.calls, tc.calls) || !slices.Equal(cuts, tc.cuts) {
			t.Errorf("%s: error %q, calls %q, cuts %q; want %q, %q, %q", tc.name, why, repo.calls, cuts, tc.why, tc.calls, tc.cuts)
		}
	}
}

// mkGit makes dir/.git, as a folder, and returns dir.
func mkGit(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// If RepoDir took a name with a /, a .., a leading dot or dash, or a letter outside ASCII, gave the
// project for its own name when it is no git checkout, cleaned the path it builds, took a dangling
// .git symlink or a plain folder for a repo, or changed one of repo_dir's lines, a row goes red. The
// texts are written out here, not taken from the code.
func TestRepoDir(t *testing.T) {
	root := t.TempDir()
	proj := mkGit(t, filepath.Join(root, "proj"))
	repos := filepath.Join(root, "repos")
	mkGit(t, filepath.Join(repos, "svc"))
	mkGit(t, filepath.Join(repos, "proj"))
	mkGit(t, filepath.Join(repos, "a.b_c-1"))
	if err := os.MkdirAll(filepath.Join(repos, "plain"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repos, "dangling"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(repos, "dangling", ".git")); err != nil {
		t.Fatal(err)
	}
	mkGit(t, filepath.Join(repos, "sub", "x"))
	worktree := filepath.Join(root, "wt")
	if err := os.MkdirAll(worktree, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: /x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	notGit := filepath.Join(root, "loose")
	for _, tc := range []struct {
		name, project, repos, repo string
		want, why                  string
	}{
		{"no name is the project", proj, repos, "", proj, ""},
		{"the project's own name is the project, not repos_dir's folder of that name", proj, repos, "proj", proj, ""},
		{"a worktree's .git file makes the project a checkout", worktree, repos, "wt", worktree, ""},
		{"a repo under repos_dir", proj, repos, "svc", repos + "/svc", ""},
		{"dots, underscores, dashes and digits", proj, repos, "a.b_c-1", repos + "/a.b_c-1", ""},
		{"the path is joined, never cleaned", proj, repos + "/", "svc", repos + "//svc", ""},
		{"no name, and the project is no checkout", notGit, repos, "", "", "no repo: named, and the project " + notGit + " is not a git repo"},
		{"the own name of a project that is no checkout is looked for under repos_dir", notGit, repos, "loose", "", "no repo at " + repos + "/loose"},
		{"a name with a /", proj, repos, "sub/x", "", "bad repo 'sub/x'"},
		{"a name that climbs", proj, repos, "..", "", "bad repo '..'"},
		{"a leading dot", proj, repos, ".svc", "", "bad repo '.svc'"},
		{"a leading dash", proj, repos, "-svc", "", "bad repo '-svc'"},
		{"a letter outside ASCII", proj, repos, "své", "", "bad repo 'své'"},
		{"a newline", proj, repos, "svc\nx", "", "bad repo 'svc\nx'"},
		{"no folder", proj, repos, "nosuch", "", "no repo at " + repos + "/nosuch"},
		{"a folder with no .git", proj, repos, "plain", "", "no repo at " + repos + "/plain"},
		{"a .git that points nowhere", proj, repos, "dangling", "", "no repo at " + repos + "/dangling"},
	} {
		got, err := RepoDir(store.Files{}, tc.project, tc.repos, tc.repo)
		why := ""
		if err != nil {
			why = err.Error()
		}
		if got != tc.want || why != tc.why {
			t.Errorf("%s: got %q, error %q; want %q, %q", tc.name, got, why, tc.want, tc.why)
		}
	}
}
