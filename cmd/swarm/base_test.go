package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// baseTestBound bounds each git run the tests' own setup makes.
const baseTestBound = 30 * time.Second

// baseGit runs git -C dir with args through the real adapter, and fails the test when it fails.
func baseGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	got, err := git.Repo{}.Run(iface.GitCall{Dir: dir, Bound: baseTestBound, Args: args})
	if err != nil || got.Code != 0 || got.TimedOut {
		t.Fatalf("git %q: %v, exit %d: %s", args, err, got.Code, got.Stderr)
	}
	return got.Stdout
}

// baseWorld is a project at <root>/proj and a repo at <root>/repos/svc, each a clone of its own
// bare origin, whose default branch is trunk and which also has dev and main. git reads no config
// of the user's.
type baseWorld struct {
	root, proj, repos, svc, svcOrigin string
}

func baseSetup(t *testing.T) baseWorld {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t",
	} {
		t.Setenv(k, v)
	}
	root := t.TempDir()
	w := baseWorld{root: root, proj: filepath.Join(root, "proj"), repos: filepath.Join(root, "repos")}
	w.svc, w.svcOrigin = filepath.Join(w.repos, "svc"), filepath.Join(root, "svc.git")
	for _, o := range []string{w.svcOrigin, filepath.Join(root, "proj.git")} {
		seed := o + ".seed"
		baseGit(t, root, "init", "-q", "-b", "trunk", seed)
		baseGit(t, seed, "commit", "-q", "--allow-empty", "-m", "first")
		baseGit(t, seed, "branch", "dev")
		baseGit(t, seed, "branch", "main")
		baseGit(t, root, "clone", "-q", "--bare", seed, o)
	}
	baseGit(t, root, "clone", "-q", w.svcOrigin, w.svc)
	baseGit(t, root, "clone", "-q", filepath.Join(root, "proj.git"), w.proj)
	return w
}

// baseRun runs the binary's table with args under w's frame, with base_branches set to branches, and
// gives the exit code, stdout and stderr.
func baseRun(w baseWorld, branches string, args ...string) (int, string, string) {
	var out, errs strings.Builder
	c := &call{stdin: strings.NewReader(""), stdout: &out, stderr: &errs, store: store.Files{},
		frame: frame{home: w.root, project: w.proj, board: w.proj + "/docs", settings: []setting{
			{key: baseBranchesKey, value: branches, source: "config:1"}, {key: reposDirKey, value: w.repos, source: "default"},
		}}}
	return run(entries, args, c), out.String(), errs.String()
}

// If base or _base stopped asking origin itself (a changed default branch, or a branch only origin
// has, would be missed), stopped fetching the branch it names, fell back to the next listed branch when
// one would not fetch, found the repo by another rule than repo_dir's, or said why on stdout where
// base_for's die said it on stderr, a row goes red. Each runs real git on local bare origins.
func TestBaseEntries(t *testing.T) {
	w := baseSetup(t)
	for _, tc := range []struct {
		name, branches string
		args           []string
		code           int
		out, errs      string
	}{
		{"origin's default branch, by name", "", []string{"base", "svc"}, 0, "trunk\n", ""},
		{"the project's own, with no name", "", []string{"base"}, 0, "trunk\n", ""},
		{"the first listed branch origin has", "dev main", []string{"base", "svc"}, 0, "dev\n", ""},
		{"the next, when origin lacks the first", "nope main", []string{"_base", w.svc}, 0, "main\n", ""},
		{"none of them", "nope other", []string{"_base", w.svc}, 1, "", "swarm: " + w.svc + ": origin has none of base_branches (nope other)\n"},
		{"a name with a /", "", []string{"base", "svc/x"}, 1, "", "swarm: bad repo 'svc/x'\n"},
		{"no such repo", "", []string{"base", "nosuch"}, 1, "", "swarm: no repo at " + w.repos + "/nosuch\n"},
	} {
		code, out, errs := baseRun(w, tc.branches, tc.args...)
		if code != tc.code || out != tc.out || errs != tc.errs {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, %q", tc.name, code, out, errs, tc.code, tc.out, tc.errs)
		}
	}
	// The pick fetched what it named: origin/dev is in the clone now.
	if got := baseGit(t, w.svc, "rev-parse", "--verify", "-q", "refs/remotes/origin/dev"); got == "" {
		t.Error("base svc under dev main did not fetch origin/dev")
	}
	// A default changed on origin is seen, not the clone's cached origin/HEAD.
	baseGit(t, w.svcOrigin, "symbolic-ref", "HEAD", "refs/heads/main")
	if code, out, errs := baseRun(w, "", "_base", w.svc); code != 0 || out != "main\n" || errs != "" {
		t.Errorf("a changed default: code %d, stdout %q, stderr %q; want 0, \"main\\n\", nothing", code, out, errs)
	}
	// A stale origin/dev/x stops dev's fetch: it stops there, never taking main, and git's own line
	// comes before the die line.
	baseGit(t, w.svc, "update-ref", "-d", "refs/remotes/origin/dev")
	baseGit(t, w.svc, "update-ref", "refs/remotes/origin/dev/x", "refs/remotes/origin/trunk")
	code, out, errs := baseRun(w, "dev main", "base", "svc")
	if want := "swarm: " + w.svc + ": cannot fetch dev\n"; code != 1 || out != "" || !strings.HasSuffix(errs, want) || errs == want {
		t.Errorf("a listed branch that will not fetch: code %d, stdout %q, stderr %q; want 1, nothing, git's line then %q", code, out, errs, want)
	}
}

// If _reader repo-dir said why on stderr, where repo_dir's callers read it from stdout, gave exit 0
// for no repo, or took a number of arguments but one, a row goes red.
func TestBaseReaderRepoDir(t *testing.T) {
	w := baseSetup(t)
	for _, tc := range []struct {
		name      string
		args      []string
		code      int
		out, errs string
	}{
		{"a repo", []string{"_reader", "repo-dir", "svc"}, 0, w.svc + "\n", ""},
		{"an empty name is the project", []string{"_reader", "repo-dir", ""}, 0, w.proj + "\n", ""},
		{"no such repo, said on stdout", []string{"_reader", "repo-dir", "nosuch"}, 1, "no repo at " + w.repos + "/nosuch\n", ""},
		{"a bad name, said on stdout", []string{"_reader", "repo-dir", "svc/x"}, 1, "bad repo 'svc/x'\n", ""},
		{"no name", []string{"_reader", "repo-dir"}, exitUsage, "", "swarm: _reader repo-dir takes one repo name, empty for the project, and was given 0\n"},
		{"two names", []string{"_reader", "repo-dir", "a", "b"}, exitUsage, "", "swarm: _reader repo-dir takes one repo name, empty for the project, and was given 2\n"},
	} {
		code, out, errs := baseRun(w, "", tc.args...)
		if code != tc.code || out != tc.out || errs != tc.errs {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, %q, %q", tc.name, code, out, errs, tc.code, tc.out, tc.errs)
		}
	}
}

// If _base under a report's deadline started a read past it, did not name the cut read in the skip
// file (status's report_skipped line would leave it out), or did not take a deadline ahead, a row goes
// red. Each runs real git on a local bare origin.
func TestBaseReport(t *testing.T) {
	w := baseSetup(t)
	skip := filepath.Join(w.root, "skip")
	code, out, errs := baseRun(w, "dev main", "_base", w.svc, "1767225600.000", skip)
	if want := "swarm: " + w.svc + ": cannot list origin's branches (cut at the report's deadline)\n"; code != 1 || out != "" || errs != want {
		t.Errorf("a deadline gone: code %d, stdout %q, stderr %q; want 1, nothing, %q", code, out, errs, want)
	}
	if got, err := (store.Files{}).ReadFile(skip); err != nil || string(got) != "git ls-remote\n" {
		t.Errorf("a deadline gone: skip file %q, %v; want \"git ls-remote\\n\"", got, err)
	}
	if code, out, errs := baseRun(w, "dev main", "_base", w.svc, "4102444800.500", ""); code != 0 || out != "dev\n" || errs != "" {
		t.Errorf("a deadline ahead: code %d, stdout %q, stderr %q; want 0, \"dev\\n\", nothing", code, out, errs)
	}
}

// If base took more than one name, or _base ran git -C on no folder or an empty one (git would then
// read the cwd's repo), took two arguments or a deadline that is no number, a row goes red: each must
// stop in one line with exitUsage and run nothing.
func TestBaseRefusals(t *testing.T) {
	w := baseWorld{root: t.TempDir()}
	w.proj = w.root
	usage := "swarm: _base takes one repo dir, not empty, then optionally a report's deadline and skip file, and was given "
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"base with two names", []string{"base", "a", "b"}, "swarm: base takes one repo name or none (swarm.sh base [<repo>]), and was given 2\n"},
		{"_base with no dir", []string{"_base"}, usage + "0 argument(s)\n"},
		{"_base with an empty dir", []string{"_base", ""}, usage + "1 argument(s)\n"},
		{"_base with two arguments", []string{"_base", "a", "b"}, usage + "2 argument(s)\n"},
		{"_base with four", []string{"_base", "a", "1", "s", "x"}, usage + "4 argument(s)\n"},
		{"_base with a deadline that is no number", []string{"_base", "a", "soon", "s"}, "swarm: _base: 'soon' is not a deadline in epoch seconds\n"},
		{"_base with no deadline", []string{"_base", "a", "", "s"}, "swarm: _base: '' is not a deadline in epoch seconds\n"},
	} {
		code, out, errs := baseRun(w, "", tc.args...)
		if code != exitUsage || out != "" || errs != tc.want {
			t.Errorf("%s: code %d, stdout %q, stderr %q; want %d, nothing, %q", tc.name, code, out, errs, exitUsage, tc.want)
		}
	}
}
