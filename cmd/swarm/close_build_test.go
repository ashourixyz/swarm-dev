package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/closeagent"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

// closeBuildTestSwarm is a bin/swarm.sh that logs each call to calls beside it, its arguments joined by
// |. Its _fm-gone answers as fm_gone does: the item's repo: when the file is on the board, else what the
// copy git last had names (the file gone beside it), exiting with the number in exit (0 with none).
const closeBuildTestSwarm = `#!/usr/bin/env bash
d="$(dirname "$0")"
(IFS='|'; printf '%s\n' "$*") >> "$d/calls"
if [[ "$1" == _fm-gone ]]; then
  if [[ -f "$2" ]]; then sed -n 's/^repo: //p' "$2"; else cat "$d/gone" 2>/dev/null; fi
  exit "$(cat "$d/exit" 2>/dev/null || echo 0)"
fi
exit 0
`

// closeBuildTestGit is a git that logs each call to git.log beside it and answers: story/<slug> is there
// in the repo and on origin, a worktree is at commit 1..., has one tracked file changed, origin names no
// branch for ls-remote --heads, rev-list counts 0, and origin's URL is https://github.com/o/r.
const closeBuildTestGit = `#!/usr/bin/env bash
d="$(dirname "$0")"
printf '%s\n' "$*" >> "$d/git.log"
shift 2
case "$1" in
  rev-parse) echo 1111111111111111111111111111111111111111 ;;
  status) echo ' M f' ;;
  rev-list) echo 0 ;;
  remote) echo https://github.com/o/r ;;
  ls-remote) [[ "$2" == --heads ]] || printf '2222222222222222222222222222222222222222\t%s\n' "$4" ;;
esac
exit 0
`

// closeBuildTestGh is a gh that logs each call to gh.log beside it, and lists one open PR.
const closeBuildTestGh = `#!/usr/bin/env bash
d="$(dirname "$0")"
printf '%s\n' "$*" >> "$d/gh.log"
[[ "$1 $2" != "pr list" ]] || echo '[{"number":1,"state":"OPEN","url":"https://github.com/o/r/pull/1","headRefOid":"abc"}]'
exit 0
`

// closeBuildTestHerdr is a herdr whose agent list holds s on pane w1:p1.
const closeBuildTestHerdr = `#!/usr/bin/env bash
echo '{"result":{"agents":[{"name":"s","pane_id":"w1:p1","agent_status":"idle"}]}}'
`

// closeBuildTestFx is one clear's world: a project that is a git checkout with a board, repos_dir with
// the repo alpha in it, a stub plugin root, and git, gh and herdr stubs on PATH.
type closeBuildTestFx struct {
	t                      *testing.T
	proj, repos, home, bin string
	out, err               bytes.Buffer
	c                      *call
}

// closeBuildTestSetup makes the fixture.
func closeBuildTestSetup(t *testing.T) *closeBuildTestFx {
	t.Helper()
	f := &closeBuildTestFx{t: t, proj: t.TempDir(), repos: t.TempDir(), home: t.TempDir(), bin: t.TempDir()}
	f.mkdir(f.proj+"/.git", f.repos+"/alpha/.git", f.home+"/bin", f.proj+"/docs/stories")
	writeExecutable(t, f.home+"/bin/swarm.sh", closeBuildTestSwarm)
	writeExecutable(t, f.bin+"/git", closeBuildTestGit)
	writeExecutable(t, f.bin+"/gh", closeBuildTestGh)
	writeExecutable(t, f.bin+"/herdr", closeBuildTestHerdr)
	t.Setenv("PATH", f.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	f.c = &call{stdin: strings.NewReader(""), stdout: &f.out, stderr: &f.err, store: store.Files{}, frame: frame{
		home: f.home, project: f.proj, board: f.proj + "/docs", agentNameMax: "32", agentKinds: "code docs chore",
		settings: []setting{{key: reposDirKey, value: f.repos}},
	}}
	return f
}

// mkdir makes each folder.
func (f *closeBuildTestFx) mkdir(dirs ...string) {
	f.t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			f.t.Fatal(err)
		}
	}
}

// story puts story s on the board with front matter fm.
func (f *closeBuildTestFx) story(fm string) {
	f.t.Helper()
	if err := os.WriteFile(f.proj+"/docs/stories/s.md", []byte("---\n"+fm+"---\n# s\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// log is the file name beside dir's stub, "" when it was never written.
func (f *closeBuildTestFx) log(path string) string {
	f.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(b)
}

// clear runs runClearBuild on args.
func (f *closeBuildTestFx) clear(args ...string) int {
	f.c.args = args
	return runClearBuild(f.c)
}

// If the clear of a merged story skips a step clear_build takes, runs one in another repo, or loses the
// held child's hold, this goes red.
func TestClearBuildClearsAMergedStory(t *testing.T) {
	f := closeBuildTestSetup(t)
	f.story("status: blocked\nrepo: alpha\nheld_by: p\nprs: https://github.com/o/r/pull/9\n")
	src, wt := f.repos+"/alpha", f.repos+"/alpha-wt/s"
	f.mkdir(wt)
	if code := f.clear("s", "the PR of s merged", "[]"); code != 0 {
		t.Fatalf("_clear-build exited %d, stderr %q; want 0", code, f.err.String())
	}
	want := strings.Join([]string{
		"-C " + src + " worktree remove --force " + wt,
		"-C " + src + " worktree prune",
		"-C " + src + " rev-parse -q --verify refs/heads/story/s",
		"-C " + src + " branch -q -D story/s",
		"-C " + src + " ls-remote --exit-code origin refs/heads/story/s",
		"-C " + src + " push -q origin --delete story/s",
	}, "\n") + "\n"
	if got := f.log(f.bin + "/git.log"); got != want {
		t.Errorf("git calls:\n%s\nwant:\n%s", got, want)
	}
	if got := f.log(f.bin + "/gh.log"); got != "" {
		t.Errorf("gh calls %q; want none for an empty PR list", got)
	}
	if got, want := f.log(f.home+"/bin/calls"), "_fm-gone|"+f.proj+"/docs/stories/s.md|repo\n"; got != want {
		t.Errorf("swarm.sh calls %q; want %q", got, want)
	}
	if f.out.String() != "" || f.err.String() != "" {
		t.Errorf("stdout %q, stderr %q; want nothing on either", f.out.String(), f.err.String())
	}
	r := frontmatter.Reader{Store: store.Files{}, Board: f.proj + "/docs", ProjectDir: f.proj}
	for _, key := range []string{"held_by", "prs"} {
		if v, _, err := r.GetFM(f.proj+"/docs/stories/s.md", key); err != nil || strings.TrimSpace(string(v)) != "" {
			t.Errorf("%s after the clear = %q, %v; want it cleared", key, v, err)
		}
	}
}

// If Resolve reads the repo from the board file and not through _fm-gone, a story a pull took off the
// board is cleared in the project in place of the repo git's copy names: this goes red.
func TestClearBuildResolvesAGoneStoryThroughFmGone(t *testing.T) {
	f := closeBuildTestSetup(t)
	if err := os.WriteFile(f.home+"/bin/gone", []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := f.clear("s", "the PR of s closed unmerged", "[]"); code != 0 {
		t.Fatalf("_clear-build exited %d, stderr %q; want 0", code, f.err.String())
	}
	src := f.repos + "/alpha"
	got := f.log(f.bin + "/git.log")
	for _, line := range []string{"-C " + src + " worktree prune", "-C " + src + " push -q origin --delete story/s"} {
		if !strings.Contains(got, line+"\n") {
			t.Errorf("git calls:\n%s\nwant a line %q", got, line)
		}
	}
	if strings.Contains(got, "-C "+f.proj+" ") {
		t.Errorf("git calls:\n%s\nwant none in the project %s", got, f.proj)
	}
}

// If a repo that is not found still runs the clear, or loses clear_build's line, this goes red.
func TestClearBuildRepoNotFoundClearsNothing(t *testing.T) {
	f := closeBuildTestSetup(t)
	f.story("status: review\nrepo: beta\n")
	if code := f.clear("s", "the PR of s merged", "[]"); code != 0 {
		t.Fatalf("_clear-build exited %d; want 0, as clear_build returned 0", code)
	}
	if got, want := f.err.String(), "swarm: s: no repo at "+f.repos+"/beta; nothing cleared\n"; got != want {
		t.Errorf("stderr %q; want %q", got, want)
	}
	if got := f.log(f.bin+"/git.log") + f.log(f.bin+"/gh.log"); got != "" {
		t.Errorf("git and gh calls %q; want none", got)
	}
}

// If an _fm-gone that fails is read as an empty repo:, the clear runs in the project, which may not be
// the story's repo: this goes red.
func TestClearBuildFmGoneFailingClearsNothing(t *testing.T) {
	f := closeBuildTestSetup(t)
	f.story("status: review\nrepo: alpha\n")
	if err := os.WriteFile(f.home+"/bin/exit", []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := f.clear("s", "the PR of s merged", "[]"); code != 0 {
		t.Fatalf("_clear-build exited %d; want 0", code)
	}
	want := "swarm: s: the repo: of " + f.proj + "/docs/stories/s.md could not be read (_fm-gone exited 1); nothing cleared\n"
	if got := f.err.String(); got != want {
		t.Errorf("stderr %q; want %q", got, want)
	}
	if got := f.log(f.bin + "/git.log"); got != "" {
		t.Errorf("git calls %q; want none", got)
	}
}

// If _clear-build takes a number of arguments other than three, this goes red.
func TestClearBuildTakesThreeArguments(t *testing.T) {
	f := closeBuildTestSetup(t)
	if code := f.clear("s", "why"); code != exitUsage {
		t.Errorf("_clear-build s why exited %d; want %d", code, exitUsage)
	}
	if got := f.log(f.bin + "/git.log"); got != "" {
		t.Errorf("git calls %q; want none", got)
	}
}

// If Resolve's worktree is not the path worktree_for gives (beside the repo, in <repo>-wt/), or the
// project is not the repo of a story with no repo:, this goes red.
func TestCloseBuildsResolveGivesWorktreeFor(t *testing.T) {
	f := closeBuildTestSetup(t)
	b := newCloseBuilds(f.c)
	f.story("status: ready\nrepo: alpha\n")
	if src, wt, err := b.Resolve("s"); err != nil || src != f.repos+"/alpha" || wt != f.repos+"/alpha-wt/s" {
		t.Errorf("Resolve(s) = %q, %q, %v; want %q, %q, no error", src, wt, err, f.repos+"/alpha", f.repos+"/alpha-wt/s")
	}
	f.story("status: ready\n")
	want := filepath.Dir(f.proj) + "/" + filepath.Base(f.proj) + "-wt/s"
	if src, wt, err := b.Resolve("s"); err != nil || src != f.proj || wt != want {
		t.Errorf("Resolve(s) with no repo: = %q, %q, %v; want %q, %q, no error", src, wt, err, f.proj, want)
	}
}

// If Unpushed runs git anywhere but the repo and worktree Resolve gives, or loses what it found, this
// goes red.
func TestCloseBuildsUnpushedReadsTheResolvedPaths(t *testing.T) {
	f := closeBuildTestSetup(t)
	f.story("status: ready\nrepo: alpha\n")
	b := newCloseBuilds(f.c)
	src, wt, err := b.Resolve("s")
	if err != nil {
		t.Fatal(err)
	}
	f.mkdir(wt)
	lost, kept := b.Unpushed(src, wt, "s")
	if want := "0 commit(s) origin does not have, 1 tracked file(s) changed and not committed, 0 new file(s) not added"; !kept || lost != want {
		t.Errorf("Unpushed = %q, %v; want %q, true", lost, kept, want)
	}
	got := f.log(f.bin + "/git.log")
	for _, line := range []string{
		"-C " + src + " rev-parse -q --verify refs/heads/story/s",
		"-C " + wt + " rev-parse -q --verify HEAD",
		"-C " + wt + " status --porcelain --untracked-files=all",
		"-C " + src + " ls-remote --heads origin",
	} {
		if !strings.Contains(got, line+"\n") {
			t.Errorf("git calls:\n%s\nwant a line %q", got, line)
		}
	}
}

// If Failed or Impossible loses the frame's AGENT_KINDS, AGENT_NAME_MAX or the project's pane records,
// a docs story's failed build reads as none: this goes red.
func TestCloseBuildsFailedReadsTheFrame(t *testing.T) {
	f := closeBuildTestSetup(t)
	f.story("status: ready\nkind: docs\n")
	f.mkdir(f.proj + "/.swarm/state")
	if err := os.WriteFile(f.proj+"/.swarm/state/s", []byte("w1:p1 s\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b := newCloseBuilds(f.c)
	prs, found := b.Failed("s", false)
	if want := `[{"number":1,"state":"OPEN","url":"https://github.com/o/r/pull/1","headRefOid":"abc"}]`; found != closeagent.FailedBuild || prs != want {
		t.Errorf("Failed(s) = %q, %v; want %q, FailedBuild (stderr %q)", prs, found, want, f.err.String())
	}
	if why, refused := b.Impossible("s"); refused {
		t.Errorf("Impossible(s) = %q, true; want a docs story handed on", why)
	}
	f.c.frame.agentNameMax = "x"
	if _, found := newCloseBuilds(f.c).Failed("s", false); found != closeagent.FailedNone || !strings.Contains(f.err.String(), "AGENT_NAME_MAX") {
		t.Errorf("Failed(s) with AGENT_NAME_MAX x = %v, stderr %q; want FailedNone and a line naming it", found, f.err.String())
	}
}
