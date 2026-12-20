package boardpr

// The Go runs each checks case over a fixture of its own: a project cloned from a local bare origin,
// a board PR worktree on board/<name> made from origin/main, and what the case changes there. Its
// change list, its refusal (stderr and die line) or pass, and the split folder it hands on are checked
// against testdata/checks/recorded.json, which TestChecksRecord wrote from bash's board_changes and
// board_pr open over the same fixtures, in the frame main gives it. It reaches inside the bash, so
// docs/port/tests.tsv lists it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/boardstate"
	"github.com/redscaresu/swarm-dev/internal/hld"
)

// checksRecordFile holds what bash did in each checks case, recorded with -boardpr-checks-record.
const checksRecordFile = "testdata/checks/recorded.json"

// checksRecordFrom, when set, names the repo root of a tree whose bin/swarm.sh still has board_pr
// open's checks: TestChecksRecord then runs it over each case's fixture and writes checksRecordFile.
var checksRecordFrom = flag.String("boardpr-checks-record", "", "record "+checksRecordFile+" from this repo root's bin/swarm.sh")

const (
	checksTestName  = "fix-docs"
	checksTestSplit = "scope-big"
	checksTestBoard = "board"
	// checksTestGit is the mtime every case gives the worktree's .git, so the critic cases' times
	// stand against a fixed one: 2025-01-01 00:00:00.1 UTC.
	checksTestGitSec  = 1735689600
	checksTestGitNsec = 100000000
)

// checksGhDie is the die open reaches once every check passes: the gh stub fails its PR list.
func checksGhDie(pr string) string { return "board-pr: gh cannot list the PRs on " + branchOf(pr) }

// checksCase is one run of open's checks: the board PR's name (checksTestName when empty), the board's
// folder (checksTestBoard when empty, . for the root), more config lines, the files the base commits
// beside the stories README, the body file's text, and what the case does in the worktree.
type checksCase struct {
	name   string
	pr     string
	dir    string
	config string
	base   map[string]string
	body   string
	setup  func(t *testing.T, f checksFx)
}

// checksFx is one case's fixture.
type checksFx struct {
	root, project, origin, wt, rel string
}

// write writes text to the worktree's path p, from the repo root.
func (f checksFx) write(t *testing.T, p, text string) { startWrite(t, f.wt+"/"+p, text) }

// gitAt gives the worktree's .git the fixed mtime, plus d.
func (f checksFx) gitAt(t *testing.T, p string, d time.Duration) {
	t.Helper()
	at := time.Unix(checksTestGitSec, checksTestGitNsec).Add(d)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

// critic writes the split critic's answer for epic big, at the .git time plus d.
func (f checksFx) critic(t *testing.T, text string, d time.Duration) {
	t.Helper()
	p := f.project + "/.swarm/big/split-critic.json"
	startWrite(t, p, text)
	f.gitAt(t, p, d)
}

const (
	checksStory    = "---\nkind: code\nstatus: ready\nepic: tidy\n---\n\n# A story\n"
	checksNoEpic   = "---\nkind: code\nstatus: ready\n---\n\n# A story\n"
	checksActive   = "---\nstatus: active\n---\n\n# Big\n"
	checksDraft    = "---\nstatus: draft\n---\n\n# An epic\n"
	checksSplitFM  = "---\nstatus: split\n---\n\n# Big\n"
	checksStaged   = "---\nstatus: draft\nstage: v9.0.0\n---\n\n# Staged\n"
	checksFindsNil = `{"findings": []}`
)

// checksSplitCase is a scope-big PR that sets epic big, active at the base, to split, with setup's
// critic.
func checksSplitCase(name string, setup func(t *testing.T, f checksFx)) checksCase {
	return checksCase{name: name, pr: checksTestSplit, base: map[string]string{"board/epics/big.md": checksActive},
		setup: func(t *testing.T, f checksFx) {
			f.write(t, "board/epics/big.md", checksSplitFM)
			if setup != nil {
				setup(t, f)
			}
		}}
}

// checksCases are the change lists open reads, each refusal of its checks and their ways through.
var checksCases = []checksCase{
	{name: "a commit", base: map[string]string{"board/stories/a.md": checksStory}, setup: func(t *testing.T, f checksFx) {
		f.write(t, "board/stories/a.md", checksStory+"more\n")
		startGit(t, f.wt, "commit", "-q", "-am", "edit")
	}},
	{name: "an uncommitted edit", base: map[string]string{"board/stories/a.md": checksStory}, setup: func(t *testing.T, f checksFx) {
		f.write(t, "board/stories/a.md", checksStory+"more\n")
	}},
	{name: "a new file", setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/b.md", checksStory) }},
	{name: "a file moved with mv and not added", base: map[string]string{"board/stories/a.md": checksStory}, setup: func(t *testing.T, f checksFx) {
		if err := os.Rename(f.wt+"/board/stories/a.md", f.wt+"/board/stories/c.md"); err != nil {
			t.Fatal(err)
		}
	}},
	{name: "a copy", base: map[string]string{"board/stories/a.md": checksStory}, setup: func(t *testing.T, f checksFx) {
		f.write(t, "board/stories/d.md", checksStory)
	}},
	{name: "a file force-added past .gitignore", base: map[string]string{".gitignore": "*.tmp\n"}, setup: func(t *testing.T, f checksFx) {
		f.write(t, "board/stories/x.tmp", "kept\n")
		startGit(t, f.wt, "add", "-f", "board/stories/x.tmp")
	}},
	{name: "a file rewritten to the same size within the second it was checked out",
		base: map[string]string{"board/stories/a.md": "aaaa\n"}, setup: checksSameSize},
	{name: "a quoted path", setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/a\"b.md", checksStory) }},
	{name: "an outside path before a quoted one", setup: func(t *testing.T, f checksFx) {
		f.write(t, "a.txt", "x\n")
		f.write(t, "board/stories/a\"b.md", checksStory)
	}},
	{name: "a path outside a board in docs/", dir: "docs", setup: func(t *testing.T, f checksFx) { f.write(t, "src/x.go", "package x\n") }},
	{name: "docs/notes.md under board_dir = docs", dir: "docs", setup: func(t *testing.T, f checksFx) { f.write(t, "docs/notes.md", "notes\n") }},
	{name: "a root board's Board.base.py", dir: ".", setup: func(t *testing.T, f checksFx) { f.write(t, "Board.base.py", "x = 1\n") }},
	{name: "a root board's story", dir: ".", setup: func(t *testing.T, f checksFx) { f.write(t, "stories/b.md", checksStory) }},
	{name: "nothing changed"},
	{name: "an unticketed epic", base: map[string]string{"board/epics/e.md": checksDraft}, setup: func(t *testing.T, f checksFx) {
		f.write(t, "board/epics/e.md", strings.Replace(checksDraft, "draft", "active", 1))
	}},
	{name: "a ticket read that fails", setup: checksDangling},
	{name: "a stage-gated epic", config: "lead_epics = on\n", base: map[string]string{"board/epics/e.md": checksStaged},
		setup: func(t *testing.T, f checksFx) {
			f.write(t, "board/epics/e.md", strings.Replace(checksStaged, "draft", "active", 1))
		}},
	{name: "a stage read that fails", config: "lead_epics = on\n", setup: checksDangling},
	checksSplitCase("a split with no critic file", nil),
	checksSplitCase("a findings that is not a list", func(t *testing.T, f checksFx) {
		f.critic(t, `{"findings": {}}`, time.Hour)
	}),
	checksSplitCase("an older critic file", func(t *testing.T, f checksFx) { f.critic(t, checksFindsNil, -time.Hour) }),
	checksSplitCase("a critic with .git's exact mtime", func(t *testing.T, f checksFx) { f.critic(t, checksFindsNil, 0) }),
	checksSplitCase("a critic later in the same second", func(t *testing.T, f checksFx) {
		f.critic(t, checksFindsNil, 800*time.Millisecond)
	}),
	checksSplitCase("a critic a second later", func(t *testing.T, f checksFx) { f.critic(t, checksFindsNil, time.Second) }),
	checksSplitCase("a split status with a NUL in it", func(t *testing.T, f checksFx) {
		f.write(t, "board/epics/big.md", strings.Replace(checksSplitFM, "split", "spl\x00it", 1))
	}),
	{name: "a base split status with a NUL in it", pr: checksTestSplit,
		base:  map[string]string{"board/epics/big.md": strings.Replace(checksSplitFM, "split", "spl\x00it", 1)},
		setup: func(t *testing.T, f checksFx) { f.write(t, "board/epics/big.md", checksSplitFM) }},
	{name: "an epic already split at the base", pr: checksTestSplit, base: map[string]string{"board/epics/big.md": checksSplitFM},
		setup: func(t *testing.T, f checksFx) { f.write(t, "board/epics/big.md", checksSplitFM+"more\n") }},
	{name: "a new fix-main story", setup: func(t *testing.T, f checksFx) {
		f.write(t, "board/stories/fix-main-abc1234.md", checksStory)
	}},
	{name: "a fix-main story the base has", base: map[string]string{"board/stories/fix-main-abc1234.md": checksStory, "board/stories/a.md": checksStory},
		setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/a.md", checksStory+"more\n") }},
	{name: "a story naming two repos", setup: func(t *testing.T, f checksFx) {
		f.write(t, "board/stories/s.md", "---\nkind: code\ntouches: [a.go, other: b.go]\n---\n\n# Two\n")
	}},
	{name: "a plan writing over another plan's story", pr: checksTestSplit,
		base:  map[string]string{"board/epics/big.md": checksActive, "board/stories/s.md": checksStory},
		setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/s.md", checksStory+"more\n") }},
	{name: "a plan folding in another plan's story", pr: checksTestSplit, body: "Plan.\n\nFolds in: s\n",
		base:  map[string]string{"board/epics/big.md": checksActive, "board/stories/s.md": checksStory},
		setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/s.md", checksStory+"more\n") }},
	{name: "a fold line with a comma after the slug", pr: checksTestSplit, body: "Plan.\n\nFolds in: s, on purpose\n",
		base:  map[string]string{"board/epics/big.md": checksActive, "board/stories/s.md": checksStory},
		setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/s.md", checksStory+"more\n") }},
	{name: "a plan writing over a story with no epic", pr: checksTestSplit,
		base:  map[string]string{"board/epics/big.md": checksActive, "board/stories/s.md": checksNoEpic},
		setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/s.md", checksNoEpic+"more\n") }},
	{name: "an HLD's plan writing over a story", pr: "plan-gaps",
		base:  map[string]string{"board/hld/gaps.md": "---\nstatus: agreed\n---\n\n# Gaps\n", "board/stories/s.md": checksStory},
		setup: func(t *testing.T, f checksFx) { f.write(t, "board/stories/s.md", checksStory+"more\n") }},
	{name: "a plan writing over its own epic's story", pr: checksTestSplit,
		base: map[string]string{"board/epics/big.md": checksActive, "board/stories/s.md": strings.Replace(checksStory, "tidy", "Big", 1)},
		setup: func(t *testing.T, f checksFx) {
			f.write(t, "board/stories/s.md", strings.Replace(checksStory, "tidy", "Big", 1)+"more\n")
		}},
}

// checksSameSize checks a.md out again at the start of a second and rewrites it to the same size in
// that second, its mtime kept, so only its bytes say it changed; then it waits for the next second.
// A copy of the real index made then is no longer racy against the entry, so git would trust its stat
// match and read a.md as unchanged.
func checksSameSize(t *testing.T, f checksFx) {
	t.Helper()
	p := f.wt + "/board/stories/a.md"
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	startGit(t, f.wt, "checkout", "--", "board/stories/a.md")
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("bbbb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
}

// checksDangling adds epic e as a symlink to nothing: it is in the change list, and cannot be read.
func checksDangling(t *testing.T, f checksFx) {
	t.Helper()
	startMkdir(t, f.wt+"/board/epics")
	startSymlink(t, f.root+"/missing.md", f.wt+"/board/epics/e.md")
}

// checksRun is one case's run as the recording holds it, the fixture's root written <root>: the
// change list, and whether every check passed (bash went on to gh); a refusal's stderr and die line;
// and the split folder handed on.
type checksRun struct {
	Name    string `json:"name"`
	Changes string `json:"changes"`
	Pass    bool   `json:"pass"`
	Stderr  string `json:"stderr"`
	Die     string `json:"die"`
	Split   string `json:"split"`
}

// checksRecorded is the recording: which bash made it, and each case's run.
type checksRecorded struct {
	Recorded string      `json:"recorded"`
	Runs     []checksRun `json:"runs"`
}

// checksBuild makes c's fixture: origin.git, the project with its config and board committed and
// pushed to origin's main, the board PR's worktree from origin/main with its .git at the fixed time,
// then c's setup.
func checksBuild(t *testing.T, c checksCase) checksFx {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := checksOr(c.dir, checksTestBoard)
	f := checksFx{root: root, project: root + "/project", origin: root + "/origin.git", rel: dir + "/"}
	if dir == "." {
		f.rel = ""
	}
	f.wt = boardstate.WorktreeFor(f.project, depsTreePrefix+checksOr(c.pr, checksTestName))
	startGit(t, root, "init", "-q", "--bare", f.origin)
	startGit(t, root, "init", "-q", f.project)
	startWrite(t, f.project+"/.claude/swarm/config", "board_dir = "+dir+"\n"+c.config)
	startWrite(t, f.project+"/"+f.rel+"stories/README.md", "# stories\n")
	for p, text := range c.base {
		startWrite(t, f.project+"/"+p, text)
	}
	startWrite(t, root+"/body.md", checksOr(c.body, "Plan.\n"))
	startGit(t, f.project, "add", "-A")
	startGit(t, f.project, "commit", "-q", "-m", "base")
	startGit(t, f.project, "remote", "add", "origin", f.origin)
	startGit(t, f.project, "push", "-q", "-u", "origin", startTestBase)
	startGit(t, f.project, "worktree", "add", "-q", "-b", branchOf(checksOr(c.pr, checksTestName)), f.wt, startFrom+startTestBase)
	f.gitAt(t, f.wt+"/.git", 0)
	if c.setup != nil {
		c.setup(t, f)
	}
	return f
}

// checksOr is s, or or when s is empty.
func checksOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// checksDeps is the Deps the Go runs c with over f, its stderr in errs.
func checksDeps(f checksFx, errs *bytes.Buffer) Deps {
	var paths []string
	for _, p := range []string{"stories/", "epics/", "hld/", "Board.base", ".obsidian/", "retros/*.md"} {
		paths = append(paths, f.rel+p)
	}
	return Deps{Repo: git.Repo{}, Store: store.Files{}, NetBound: startTestNet, LocalBound: startTestLocal,
		Project: f.project, BoardInRepo: true, BoardRel: f.rel, BoardPaths: paths, Stderr: errs}
}

// checksIn is what Checks reads for c over f, as the entry hands it from the frame.
func checksIn(f checksFx, c checksCase) ChecksIn {
	return ChecksIn{Name: checksOr(c.pr, checksTestName), Base: startTestBase, BodyFile: f.root + "/body.md",
		Grants:    func(_ string, data []byte) ([]string, int, error) { return hld.GrantsData(data) },
		LeadEpics: strings.Contains(c.config, "lead_epics = on"), ReposDir: f.root}
}

// checksGo runs c's Changes, then its Checks, over f, and gives the run as the recording holds it.
// Around each it checks that the real index's bytes and the object store's file count stay as they
// were, and that no throwaway index is left.
func checksGo(t *testing.T, f checksFx, c checksCase) checksRun {
	t.Helper()
	var errs bytes.Buffer
	d := checksDeps(f, &errs)
	run := checksRun{Name: c.name}
	keep := checksKept(t, f)
	changes, err := d.Changes(f.wt, startTestBase)
	if err != nil {
		t.Fatalf("%s: Changes gave %v; stderr %q", c.name, err, errs.String())
	}
	run.Changes = changes
	checksSame(t, f, keep, "Changes")
	errs.Reset()
	split, _, err := d.Checks(checksIn(f, c))
	checksSame(t, f, keep, "Checks")
	var refusal Refusal
	switch {
	case err == nil:
		run.Pass, run.Split = true, split
	case errors.As(err, &refusal):
		errs.WriteString(refusal.Stderr + startDiePrefix + refusal.Text + "\n")
		run.Die, _, _ = strings.Cut(refusal.Text, "\n")
	default:
		t.Fatalf("%s: Checks gave %v, not a Refusal", c.name, err)
	}
	run.Stderr = errs.String()
	return checksTag(f, run)
}

// checksTag writes f's root as <root> in run's text.
func checksTag(f checksFx, run checksRun) checksRun {
	tag := func(s string) string { return strings.ReplaceAll(s, f.root, startTestRootTag) }
	run.Changes, run.Stderr, run.Die, run.Split = tag(run.Changes), tag(run.Stderr), tag(run.Die), tag(run.Split)
	return run
}

// checksEmptyBlob is git's empty blob, which git add -N writes for its intent-to-add entries, and
// bash's board_changes wrote with it: the one object Changes may add.
const checksEmptyBlob = "e6/9de29bb2d1d6434b8b29ae775ad8c2e48c5391"

// checksState is what Changes must leave as it was: the worktree's real index and the files the
// object store holds, less checksEmptyBlob.
type checksState struct {
	index   []byte
	objects []string
}

func checksKept(t *testing.T, f checksFx) checksState {
	t.Helper()
	idx := strings.TrimSpace(startGit(t, f.wt, "rev-parse", "--path-format=absolute", "--git-path", "index"))
	b, err := os.ReadFile(idx)
	if err != nil {
		t.Fatal(err)
	}
	var objects []string
	err = filepath.WalkDir(f.project+"/.git/objects", func(p string, e fs.DirEntry, err error) error {
		if o := strings.TrimPrefix(p, f.project+"/.git/objects/"); err == nil && !e.IsDir() && o != checksEmptyBlob {
			objects = append(objects, o)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return checksState{index: b, objects: objects}
}

// checksSame fails the test when the real index or the object store changed since keep, or a
// throwaway index is left.
func checksSame(t *testing.T, f checksFx, keep checksState, after string) {
	t.Helper()
	now := checksKept(t, f)
	if !bytes.Equal(now.index, keep.index) {
		t.Errorf("after %s the real index changed", after)
	}
	if !slices.Equal(now.objects, keep.objects) {
		t.Errorf("after %s the object store holds %q; before, %q", after, now.objects, keep.objects)
	}
	left := strings.TrimSpace(startGit(t, f.wt, "rev-parse", "--path-format=absolute", "--git-path", checksIndex))
	if _, err := os.Lstat(left); err == nil {
		t.Errorf("after %s %s is left", after, left)
	}
}

// TestChecks runs each case through the Go and checks it against what bash did in it. It goes red
// when the Go lists other changes, refuses with other words or in another order, passes what bash
// refused or the reverse, hands on another split folder, or touches the real index or object store.
func TestChecks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	rec := checksLoad(t)
	startGitEnv(t)
	for i, c := range checksCases {
		t.Run(c.name, func(t *testing.T) {
			got, want := checksGo(t, checksBuild(t, c), c), rec.Runs[i]
			if got != want {
				g, _ := json.MarshalIndent(got, "", " ")
				w, _ := json.MarshalIndent(want, "", " ")
				t.Errorf("the Go did\n%s\nbash did\n%s", g, w)
			}
		})
	}
}

// checksLoad reads the recording, failing when it lacks a case above or holds one they no longer have.
func checksLoad(t *testing.T) checksRecorded {
	t.Helper()
	data, err := os.ReadFile(checksRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var rec checksRecorded
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, c := range checksCases {
		want = append(want, c.name)
	}
	for _, r := range rec.Runs {
		got = append(got, r.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds cases %q; want %q: record it again", checksRecordFile, got, want)
	}
	return rec
}

// If the change list kept only a line's second field, a copy's new path or a rename's new path would
// be lost; if it kept a trailing empty line, a list of nothing would read as a change.
func TestChecksFiles(t *testing.T) {
	for _, tc := range []struct{ changes, want string }{
		{"M\tb/a.md\nA\tb/c.md", "b/a.md\nb/c.md"},
		{"R100\tb/a.md\tb/c.md", "b/a.md\nb/c.md"},
		{"C075\tb/a.md\tb/d.md", "b/d.md"},
		{"", ""},
		{"D\tb/a.md\n\n", "b/a.md"},
	} {
		if got := checksFiles(tc.changes); got != tc.want {
			t.Errorf("checksFiles(%q) = %q; want %q", tc.changes, got, tc.want)
		}
	}
}

// checksStubs is the driver the recording runs each case through. It puts a gh on PATH that fails,
// sources the loader, and reads the base as the case's main, as the caller hands Checks the base it
// fetched. It records board_changes' list for the worktree, then has board_pr write its split folder
// where the checks end, before the gh call, and runs board_pr open in the frame main gives a command
// (its die file and level, set -e) in a subshell, as main's dispatch runs.
const checksStubs = `mkdir -p "${FX_BIN}" || exit 9
printf '#!/bin/bash\nexit 1\n' > "${FX_BIN}/gh" && chmod +x "${FX_BIN}/gh" || exit 9
PATH="${FX_BIN}:${PATH}"
source "$1" || exit 9
base_for() { printf '%s\n' main; }
(wt="$4"; c="$(board_changes "$(git -C "${wt}" merge-base HEAD origin/main)")" && printf '%s' "${c}" > "${FX_CHANGES}") 2>/dev/null
src="$(declare -f board_pr)"
anchor='remote="$(within'
[[ "${src}" == *"${anchor}"* ]] || exit 8
hook='printf "%s" "${split}" > "${FX_SPLIT}"; '"${anchor}"
new="${src/${anchor}/${hook}}"
eval "${new}"
(DIE_FILE="${FX_DIE}"; DIE_LEVEL="${BASH_SUBSHELL}"; set -e; board_pr open "$2" "Title" "$3")`

// TestChecksRecord records checksRecordFile from the bash at -boardpr-checks-record: each case's
// fixture, built as TestChecks builds it, with board_changes and board_pr open run over it through
// checksStubs.
func TestChecksRecord(t *testing.T) {
	if *checksRecordFrom == "" {
		t.Skip("set -boardpr-checks-record <repo root> to record " + checksRecordFile)
	}
	from, err := filepath.Abs(*checksRecordFrom)
	if err != nil {
		t.Fatal(err)
	}
	startGitEnv(t)
	tmp := t.TempDir()
	bin := startBinary(t, from, tmp)
	loader := startLoader(t, from, tmp+"/loader")
	var rec checksRecorded
	for _, c := range checksCases {
		rec.Runs = append(rec.Runs, checksBash(t, checksBuild(t, c), c, loader, bin))
	}
	version := startBashOut(t, os.Environ(), "-c", `printf '%s' "${BASH_VERSION}"`)
	rec.Recorded = "bash " + version + "'s board_changes and board_pr open from bin/swarm.sh, over TestChecksRecord's fixtures"
	out, err := json.MarshalIndent(rec, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	startWrite(t, checksRecordFile, string(out)+"\n")
}

// checksBash runs bash's board_changes and board_pr open for c over f and gives its run: a run that
// reached the gh call passed every check, and its stderr is kept without that die's line.
func checksBash(t *testing.T, f checksFx, c checksCase, loader, bin string) checksRun {
	t.Helper()
	die, changes, split := f.root+"/die", f.root+"/changes", f.root+"/split"
	ctx, cancel := context.WithTimeout(context.Background(), startTestBashWait)
	defer cancel()
	pr := checksOr(c.pr, checksTestName)
	cmd := exec.CommandContext(ctx, "bash", "-c", checksStubs, "_", loader, pr, f.root+"/body.md", f.wt)
	cmd.Dir = f.project
	cmd.Env = append(startBashEnv(), "SWARM_PROJECT="+f.project, "SWARMDEV_BIN="+bin, "FX_DIE="+die,
		"FX_CHANGES="+changes, "FX_SPLIT="+split, "FX_BIN="+f.root+"/stubs")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err == nil || !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatalf("%s: bash ended %v, not open's die; stderr %q", c.name, err, stderr.String())
	}
	run := checksRun{Name: c.name, Stderr: stderr.String()}
	b, err := os.ReadFile(changes)
	if err != nil {
		t.Fatalf("%s: board_changes failed: %v", c.name, err)
	}
	run.Changes = string(b)
	if b, err := os.ReadFile(die); err == nil {
		run.Die = strings.TrimSuffix(string(b), "\n")
	}
	if run.Die == checksGhDie(pr) {
		line := startDiePrefix + run.Die + "\n"
		if !strings.HasSuffix(run.Stderr, line) {
			t.Fatalf("%s: bash's stderr %q does not end in its die line", c.name, run.Stderr)
		}
		b, err := os.ReadFile(split)
		if err != nil {
			t.Fatalf("%s: the hook wrote no split folder: %v", c.name, err)
		}
		run.Pass, run.Die, run.Split = true, "", string(b)
		run.Stderr = strings.TrimSuffix(run.Stderr, line)
	}
	return checksTag(f, run)
}
