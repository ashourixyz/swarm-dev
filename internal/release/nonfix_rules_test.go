package release

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// nonfixRulesJSON holds the judge's cases: each names a range of the fixture nonfixRulesBuild makes,
// the PRs gh lists for it and the walk's rows, and its want, recorded from bin/lib/board.sh's
// non_fix_change over that range under bash 3.2. commits holds each fixture commit's SHA in the
// recording run, so a fixture that no longer builds the same commits fails before any case runs.
const nonfixRulesJSON = "testdata/nonfix_rules.json"

// nonfixRulesFixtureEnv, when set, names a folder TestJudgeChange builds the fixture in and keeps,
// with its SHAs in shas.tsv there, for the recording run: it then judges nothing.
const nonfixRulesFixtureEnv = "NONFIX_RULES_FIXTURE"

// nonfixRulesBoardRel is the fixture's board, docs/ from the repo root.
const nonfixRulesBoardRel = "docs/"

// nonfixRulesEpoch is the fixture's first commit time; each commit is a second after the last.
const nonfixRulesEpoch = 1768471200

type nonfixRulesPR struct {
	Number int    `json:"number"`
	Head   string `json:"head"`
	Commit string `json:"commit"`
	Author string `json:"author"`
}

// nonfixRulesRowSpec is one row of the walk, its commits named as the fixture names them, or "-".
// PR is the number of the case's PR it belongs to, 0 for none.
type nonfixRulesRowSpec struct {
	Change string `json:"change"`
	Base   string `json:"base"`
	Parent string `json:"parent"`
	PR     int    `json:"pr"`
}

type nonfixRulesCase struct {
	Name         string               `json:"name"`
	Repo         string               `json:"repo"`
	PluginRepo   string               `json:"plugin_repo"`
	PluginFails  bool                 `json:"plugin_fails,omitempty"`
	TouchesFails bool                 `json:"touches_fails,omitempty"`
	Shallow      bool                 `json:"shallow,omitempty"`
	From         string               `json:"from"`
	To           string               `json:"to"`
	PRs          []nonfixRulesPR      `json:"prs"`
	Rows         []nonfixRulesRowSpec `json:"rows"`
	Want         []string             `json:"want"`
	Keep         bool                 `json:"keep"`
}

type nonfixRulesData struct {
	Commits map[string]string `json:"commits"`
	Cases   []nonfixRulesCase `json:"cases"`
}

// nonfixRulesRead reads nonfixRulesJSON, failing the test when it has no cases or a case has no
// recorded want.
func nonfixRulesRead(t *testing.T) nonfixRulesData {
	t.Helper()
	b, err := os.ReadFile(nonfixRulesJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d nonfixRulesData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", nonfixRulesJSON, err)
	}
	if len(d.Cases) == 0 || len(d.Commits) == 0 {
		t.Fatalf("%s has %d cases and %d commits; want some of each", nonfixRulesJSON, len(d.Cases), len(d.Commits))
	}
	for _, c := range d.Cases {
		if c.Want == nil {
			t.Fatalf("%s: case %q has no recorded want", nonfixRulesJSON, c.Name)
		}
	}
	return d
}

// nonfixRulesRepo builds the fixture, one commit at a time, each with a fixed date, author and
// committer, so its SHAs are the same on every run.
type nonfixRulesRepo struct {
	t    *testing.T
	dir  string
	env  []string
	tick int
	shas map[string]string
	// order is the commits' names, oldest first.
	order []string
}

// git runs git in the fixture with its environment, failing the test when git fails.
func (f *nonfixRulesRepo) git(args ...string) string {
	f.t.Helper()
	date := fmt.Sprintf("%d +0000", nonfixRulesEpoch+f.tick)
	cmd := exec.Command("git", append([]string{"-C", f.dir}, args...)...)
	cmd.Env = append(slices.Clone(f.env), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *nonfixRulesRepo) write(path, text string) {
	f.t.Helper()
	p := filepath.Join(f.dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *nonfixRulesRepo) remove(path string) {
	f.t.Helper()
	if err := os.Remove(filepath.Join(f.dir, path)); err != nil {
		f.t.Fatal(err)
	}
}

// story writes docs/stories/<slug>.md with status and kind, then lines, in its front matter.
func (f *nonfixRulesRepo) story(slug string, lines ...string) {
	front := append([]string{"---", "status: ready", "kind: code"}, lines...)
	f.write(nonfixRulesBoardRel+"stories/"+slug+".md", strings.Join(append(front, "---", "", "# A story", ""), "\n"))
}

// commit commits the whole tree as name, a second after the last commit.
func (f *nonfixRulesRepo) commit(name string) {
	f.t.Helper()
	f.tick++
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", name)
	f.shas[name] = f.git("rev-parse", "HEAD")
	f.order = append(f.order, name)
}

// nonfixRulesEnv is the process's environment with every GIT_ variable left out, so a hook's
// GIT_DIR cannot point the fixture's git elsewhere, and git reads no config but cfg.
func nonfixRulesEnv(cfg string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL="+cfg, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
}

// nonfixRulesUnsetGit unsets every GIT_ variable for the rest of t, and sets each back after it. The
// judge's reads run the real git adapter, which passes the process's environment on, so a GIT_DIR or
// GIT_WORK_TREE a hook set would point them at the caller's repo in place of the fixture.
func nonfixRulesUnsetGit(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") {
			t.Setenv(k, "")
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// nonfixRulesBuild makes the fixture under root: the repo at root/proj, its board in docs/. The
// first commit plans every story; each later commit is one change a case judges, or a board-only
// direct push the walk does not count as a change. A port: true change also changes a file outside
// tests/, or the own repo's tests-only rule would pass it first.
func nonfixRulesBuild(t *testing.T, root string) *nonfixRulesRepo {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &nonfixRulesRepo{t: t, dir: filepath.Join(root, "proj"), env: nonfixRulesEnv(cfg), shas: map[string]string{}}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("init", "-q")
	f.write("docs/stories/README.md", "# Stories\n")
	f.write("bin/a", "a\n")
	f.write("tests/keep_test.sh", "k\n")
	f.write("tests/ren_old_test.sh", "r\n")
	f.write("go.mod", "module x\n")
	f.write(".github/workflows/ci.yml", "on: push\n")
	f.write("web/package.json", "{}\n")
	f.story("s-fix", "fix: true")
	f.story("s-fixc", "fix: true  # a fix  ")
	f.story("s-yes", "fix: yes")
	f.story("s-xport", "fix: x", "port: true")
	f.story("s-ctl", "fix: a\x01b")
	f.story("s-none")
	f.story("s-pmaybe", "port: maybe")
	f.story("s-port", "port: true", "touches: [tests/listed_test.sh, other: tests/other_test.sh, tests/ren_new_test.sh]")
	f.story("s-fixport", "fix: true", "port: true")
	f.story("s-moved", "fix: true")
	f.story("s-gone", "fix: true")
	f.story("s-unmark")
	f.story("s-back", "fix: true")
	f.story("s-portmoved", "port: true", "touches: [tests/listed_test.sh]")
	f.commit("init")
	for _, c := range [][2]string{{"fixmain", "bin/fm"}, {"decoy", "bin/fmd"}, {"fix", "bin/fix"}, {"fixc", "bin/fixc"},
		{"yes", "bin/yes"}, {"xport", "bin/x"}, {"ctl", "bin/ctl"}, {"none", "bin/none"}, {"pmaybe", "bin/pm"}} {
		f.write(c[1], c[0]+"\n")
		f.commit(c[0])
	}
	f.write("tests/listed_test.sh", "l\n")
	f.write("bin/p", "p\n")
	f.commit("plisted")
	f.write("tests/listed_test.sh", "l2\n")
	f.write("tests/unlisted_test.sh", "u\n")
	f.write("bin/pu", "pu\n")
	f.commit("punlisted")
	f.write("tests/other_test.sh", "o\n")
	f.write("bin/po", "po\n")
	f.commit("pother")
	f.remove("tests/ren_old_test.sh")
	f.write("tests/ren_new_test.sh", "r\n")
	f.write("bin/pr", "pr\n")
	f.commit("prename")
	f.write("tests/keep_test.sh", "k2\n")
	f.write("docs/stories/README.md", "# The stories\n")
	f.commit("tests")
	f.write("go.mod", "module x\n\ngo 1.27\n")
	f.write(".github/workflows/ci.yml", "on: [push]\n")
	f.write("sub/go.sum", "x v1 h1:\n")
	f.commit("dependabot")
	f.write("web/package.json", "{\"a\": 1}\n")
	f.commit("renovate")
	f.write("go.mod", "module x\n\ngo 1.28\n")
	f.write("bin/a", "a2\n")
	f.commit("botbad")
	for _, c := range [][2]string{{"nopr", "bin/np"}, {"nostory", "bin/ns"}, {"fixport", "bin/fp"}} {
		f.write(c[1], c[0]+"\n")
		f.commit(c[0])
	}
	// The story file moves between the last listed PR and the change: board-only direct pushes.
	f.story("s-moved", "fix: true", "epic: e")
	f.commit("moved-edit")
	f.write("bin/mv", "mv\n")
	f.commit("moved")
	f.remove("docs/stories/s-gone.md")
	f.commit("gone-rm")
	f.write("bin/gone", "gone\n")
	f.commit("gone")
	f.story("s-unmark", "fix: true")
	f.commit("unmark-edit")
	f.write("bin/um", "um\n")
	f.commit("unmark")
	f.remove("docs/stories/s-back.md")
	f.commit("back-rm")
	f.story("s-back", "fix: true")
	f.commit("back-add")
	f.write("bin/back", "back\n")
	f.commit("back")
	f.story("s-portmoved", "port: true", "touches: [tests/listed_test.sh, tests/keep_test.sh]")
	f.commit("portmoved-edit")
	f.write("tests/listed_test.sh", "l3\n")
	f.write("bin/pmv", "pmv\n")
	f.commit("portmoved")
	return f
}

// nonfixRulesRecordFixture builds the fixture in root and keeps it, for the recording run, with
// shas.tsv: each commit's name and SHA, a tab between, oldest first.
func nonfixRulesRecordFixture(t *testing.T, root string) {
	t.Helper()
	f := nonfixRulesBuild(t, root)
	var b strings.Builder
	for _, n := range f.order {
		b.WriteString(n + "\t" + f.shas[n] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "shas.tsv"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nonfixRulesReads is the Reads the judge takes, over the same Go the wiring runs: frontmatter's
// GetFMText for FMText, and touchesrows' front matter and entries for Touches, each value trimmed
// as port_touches.py trims it. PluginRepo answers repo, or fails; Touches fails when touchesFail is
// set. The judge calls no other read.
type nonfixRulesReads struct {
	projectDir  string
	pluginRepo  string
	pluginFails bool
	touchesFail bool
}

func (r nonfixRulesReads) FMText(text, key string) string {
	out, _, _ := frontmatter.Reader{}.GetFMText([]byte(text), key)
	return strings.TrimRight(string(out), "\n")
}

func (nonfixRulesReads) FM(string, string) (string, error) { panic("the judge reads no get_fm") }
func (nonfixRulesReads) Files(string) ([]string, error)    { panic("the judge lists no board") }
func (nonfixRulesReads) FirstSlug(string) (string, error)  { panic("the judge reads no slug") }
func (nonfixRulesReads) PluginVersion([]byte) (string, bool) {
	panic("the judge reads no plugin version")
}

func (r nonfixRulesReads) PluginRepo() (string, bool) { return r.pluginRepo, !r.pluginFails }

func (r nonfixRulesReads) Touches(text string) ([]TouchesFile, error) {
	if r.touchesFail {
		return nil, fmt.Errorf("port_touches.py failed")
	}
	fm := touchesrows.FrontText(text)
	for k, v := range fm {
		fm[k] = strings.TrimSpace(v)
	}
	var out []TouchesFile
	for _, e := range touchesrows.Entries(store.Files{}, fm, r.projectDir, "") {
		out = append(out, TouchesFile{Repo: e.Repo, File: e.File})
	}
	return out, nil
}

func (nonfixRulesReads) NonFixGet(NonFixKey) (string, bool) { panic("the judge reads no cache") }
func (nonfixRulesReads) NonFixPut(NonFixKey, string)        { panic("the judge writes no cache") }

// nonfixRulesDeps is the Deps a case judges with, on the fixture at dir with the real git.
func nonfixRulesDeps(dir string, c nonfixRulesCase) Deps {
	return Deps{
		Repo: git.Repo{}, ProjectDir: dir, BoardRel: nonfixRulesBoardRel, BoardInRepo: true,
		Excludes: []string{":(exclude)" + nonfixRulesBoardRel},
		Reads:    nonfixRulesReads{projectDir: dir, pluginRepo: c.PluginRepo, pluginFails: c.PluginFails, touchesFail: c.TouchesFails},
	}
}

// nonfixRulesRows are c's rows with each commit's SHA, and each PR's number, head and author.
func nonfixRulesRows(t *testing.T, shas map[string]string, c nonfixRulesCase) []NonFixRow {
	t.Helper()
	sha := func(name string) string {
		if name == "-" {
			return "-"
		}
		s, ok := shas[name]
		if !ok {
			t.Fatalf("case %q names no fixture commit %q", c.Name, name)
		}
		return s
	}
	var rows []NonFixRow
	for _, r := range c.Rows {
		row := NonFixRow{Change: sha(r.Change), Base: sha(r.Base), Parent: sha(r.Parent)}
		for _, p := range c.PRs {
			if p.Number == r.PR && r.PR != 0 {
				row.Number, row.Head, row.Author = strconv.Itoa(p.Number), p.Head, p.Author
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// nonfixRulesRun runs the judge over rows as non_fix_change's loop does: each row's line in order,
// and keep while every row keeps.
func nonfixRulesRun(d Deps, own bool, from string, rows []NonFixRow) (lines []string, keep bool) {
	keep = true
	lines = []string{}
	for _, r := range rows {
		line, _, k := d.JudgeChange(own, from, r, nil)
		keep = keep && k
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, keep
}

// nonfixRulesFixture builds the fixture in a temp dir and checks it made the recorded commits.
func nonfixRulesFixture(t *testing.T, data nonfixRulesData) *nonfixRulesRepo {
	t.Helper()
	f := nonfixRulesBuild(t, t.TempDir())
	for name, want := range data.Commits {
		if got := f.shas[name]; got != want {
			t.Fatalf("fixture commit %q is %s, recorded as %s: the fixture no longer builds what the wants were recorded on", name, got, want)
		}
	}
	if len(f.shas) != len(data.Commits) {
		t.Fatalf("the fixture makes %d commits, %d recorded", len(f.shas), len(data.Commits))
	}
	return f
}

// TestJudgeChange runs the judge over every recorded case, each want and keep as bash's
// non_fix_change gave them. It goes red when a rule stops answering as the bash did: a fix-main head
// read loosely, tests-only passing outside the own repo, a bot bump passing with no author check or
// the wrong prefix, fix: x passing because port: is true, own keeping the owner's case or passing when
// PluginRepo fails, an unlisted tests/ path counted through another repo's entry or one side of a
// rename, a story file that moved since its base standing, a control byte kept in a line, or an
// answer cached that bash would not cache.
//
// It builds the fixture once, checks it makes the recorded commits (so a fixture that drifted from
// the wants goes red first), then runs nonfixRulesCutCases and nonfixRulesUnreadBase on it as
// subtests. With nonfixRulesFixtureEnv set, it only builds the fixture for the recording run.
func TestJudgeChange(t *testing.T) {
	nonfixRulesUnsetGit(t)
	if root := os.Getenv(nonfixRulesFixtureEnv); root != "" {
		nonfixRulesRecordFixture(t, root)
		return
	}
	data := nonfixRulesRead(t)
	f := nonfixRulesFixture(t, data)
	t.Run("cut", func(t *testing.T) { nonfixRulesCutCases(t, data, f) })
	t.Run("unread base", func(t *testing.T) { nonfixRulesUnreadBase(t, f) })
	for _, c := range data.Cases {
		d := nonfixRulesDeps(f.dir, c)
		got, keep := nonfixRulesRun(d, d.Own(c.Repo), f.shas[c.From], nonfixRulesRows(t, f.shas, c))
		if !slices.Equal(got, c.Want) || keep != c.Keep {
			t.Errorf("case %s: got %q keep %v, want %q keep %v", c.Name, got, keep, c.Want, c.Keep)
		}
	}
}

// nonfixRulesCutRepo is the real git, but a call whose first argument and pathspec match cut, as a
// git that ran past gitBound is. It keeps each call it was given.
type nonfixRulesCutRepo struct {
	git.Repo
	cut   func(args []string) bool
	calls *[]iface.GitCall
}

func (r nonfixRulesCutRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	*r.calls = append(*r.calls, call)
	if r.cut != nil && r.cut(call.Args) {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return r.Repo.Run(call)
}

// nonfixRulesFirst is a cut for every call whose first argument is cmd and whose args hold each of
// has.
func nonfixRulesFirst(cmd string, has ...string) func([]string) bool {
	return func(args []string) bool {
		if len(args) == 0 || args[0] != cmd {
			return false
		}
		for _, h := range has {
			if !slices.Contains(args, h) {
				return false
			}
		}
		return true
	}
}

// nonfixRulesCutCases checks that a git call cut at gitBound reads as that call failing, with the line
// bash gives for its failure, and that such an answer is never cached. A story_moved check of the one
// commit that touched the file, cut, reads as the history read failing, so the cut cannot pass as a
// deletion. Every call runs in the project dir within gitBound, with no stdin. It goes red when a cut
// call reads as an answer, when a cut answer is cached, or when a call runs unbounded or elsewhere.
func nonfixRulesCutCases(t *testing.T, data nonfixRulesData, f *nonfixRulesRepo) {
	byName := map[string]nonfixRulesCase{}
	for _, c := range data.Cases {
		byName[c.Name] = c
	}
	short := func(name string) string { return f.shas[name][:7] }
	for _, tc := range []struct {
		name, from string
		cut        func([]string) bool
		want       []string
	}{
		{"tests-only own", "", nonfixRulesFirst("diff-tree"),
			[]string{short("tests") + " #2 feature/tests: not a story or fix-main branch"}},
		{"dependabot", "", nonfixRulesFirst("diff-tree"),
			[]string{short("dependabot") + " #2 dependabot/go_modules/x: not a story or fix-main branch"}},
		{"fix true", "", nonfixRulesFirst("show"),
			[]string{short("fix") + " #2 story/s-fix: no docs/stories/s-fix.md before the merge"}},
		{"fix true", "", func(a []string) bool { return nonfixRulesFirst("show")(a) || nonfixRulesFirst("rev-parse")(a) },
			[]string{short("fix") + " #2 story/s-fix: git cannot read the commit before it"}},
		{"story file deleted before the merge", "", nonfixRulesFirst("rev-parse"),
			[]string{short("gone") + " #2 story/s-gone: git cannot read docs/stories/s-gone.md's history before the merge"}},
		{"story file moved", "", nonfixRulesFirst("rev-list"),
			[]string{short("moved") + " #2 story/s-moved: git cannot read docs/stories/s-moved.md's history before the merge"}},
		{"port true listed", "", nonfixRulesFirst("diff-tree", "-z"),
			[]string{short("plisted") + " #2 story/s-port: port: true, but git cannot list the tests/ files it changes, or docs/stories/s-port.md's touches cannot be read"}},
	} {
		c, ok := byName[tc.name]
		if !ok {
			t.Fatalf("no recorded case %q", tc.name)
		}
		var calls []iface.GitCall
		d := nonfixRulesDeps(f.dir, c)
		d.Repo = nonfixRulesCutRepo{cut: tc.cut, calls: &calls}
		got, keep := nonfixRulesRun(d, d.Own(c.Repo), f.shas[c.From], nonfixRulesRows(t, f.shas, c))
		if !slices.Equal(got, tc.want) || keep {
			t.Errorf("case %s, cut: got %q keep %v, want %q keep false", tc.name, got, keep, tc.want)
		}
		for _, call := range calls {
			if call.Bound != gitBound || call.Dir != f.dir || call.Stdin != "" {
				t.Errorf("case %s: git %q ran in %q within %v with stdin %q; want %q within %v, no stdin",
					tc.name, call.Args, call.Dir, call.Bound, call.Stdin, f.dir, gitBound)
			}
		}
		if len(calls) == 0 {
			t.Errorf("case %s ran no git", tc.name)
		}
	}
}

// nonfixRulesUnreadBase checks a base git cannot read at all, which no recorded range can give
// (a walk names only commits git listed): the line bash prints for it, not cached. It goes red when
// an unreadable base reads as a missing story file, which bash caches.
func nonfixRulesUnreadBase(t *testing.T, f *nonfixRulesRepo) {
	const gone = "0123456789abcdef0123456789abcdef01234567"
	d := nonfixRulesDeps(f.dir, nonfixRulesCase{PluginRepo: "o/r"})
	row := NonFixRow{Change: f.shas["fix"], Base: gone, Parent: gone, Number: "2", Head: "story/s-fix", Author: "t"}
	line, _, keep := d.JudgeChange(false, gone, row, nil)
	if want := f.shas["fix"][:7] + " #2 story/s-fix: git cannot read the commit before it"; line != want || keep {
		t.Errorf("got %q keep %v, want %q keep false", line, keep, want)
	}
}

// TestPortUnlisted gives each recorded change that has a PR to PortUnlisted, as merge asks it before the
// merge, and to JudgeChange, as the release gate asks it after: the paths PortUnlisted names are none
// exactly when the gate has no touches line, and its first is the path that line names. PRs past the
// recorded ones pin every unlisted path named, in order, a base that moved since the PR branched, and
// that a conflict or a failed read is an error, never a path. It goes red when either side stops calling the one touches rule, when PortUnlisted judges
// a change the gate passes first (a fix-main build, fix: true), and when it reads the PR's branch in place
// of the merge. cmd/swarm's TestMovedMergeGatesUnlistedTests holds the pass for a change only under tests/.
func TestPortUnlisted(t *testing.T) {
	nonfixRulesUnsetGit(t)
	data := nonfixRulesRead(t)
	f := nonfixRulesFixture(t, data)
	d := nonfixRulesDeps(f.dir, nonfixRulesCase{PluginRepo: "o/r"})
	named := 0
	same := func(name string, r NonFixRow) []string {
		t.Helper()
		_, paths, err := d.PortUnlisted(r.Head, r.Base, r.Change, func(string) bool { return false })
		if err != nil {
			t.Errorf("%s: PortUnlisted: %v", name, err)
			return nil
		}
		line, _, _ := d.JudgeChange(true, r.Base, r, nil)
		_, gate, _ := strings.Cut(line, ": port: true, but it changes ")
		gate, _, _ = strings.Cut(gate, ", not in ")
		first := ""
		if len(paths) > 0 {
			first, named = paths[0], named+1
		}
		if first != gate {
			t.Errorf("%s: PortUnlisted's first path is %q, the release gate's %q (%q)", name, first, gate, line)
		}
		return paths
	}
	for _, c := range data.Cases {
		for _, r := range nonfixRulesRows(t, f.shas, c) {
			if r.Number != "" && r.Parent == r.Base && r.Parent != "-" && !c.TouchesFails && nonfixRulesHasStory(d, r) {
				same("case "+c.Name, r)
			}
		}
	}
	if named == 0 {
		t.Error("no recorded change names an unlisted path, so the two were never compared on one")
	}

	// The PR branches here; main then changes a file it does not, and renames a listed test it changes.
	f.story("s-sides", "port: true", "touches: [tests/renamed_test.sh, tests/speed_list.txt]")
	f.write("tests/torename_test.sh", strings.Repeat("a line\n", 20))
	f.write("tests/speed_list.txt", "one\n")
	f.commit("plan")
	f.git("checkout", "-q", "-b", "pr")
	for _, p := range []string{"tests/z_test.sh", "tests/a_test.sh", "tests/listed_test.sh", "bin/p"} {
		f.write(p, "pr\n")
	}
	f.commit("pr")
	f.git("checkout", "-q", "-b", "pr-renamed", "main")
	f.write("tests/torename_test.sh", strings.Repeat("a line\n", 20)+"pr\n")
	f.write("bin/p", "pr\n")
	f.commit("pr-renamed")
	f.git("checkout", "-q", "-b", "pr-list", "main")
	f.write("tests/speed_list.txt", "one\npr\n")
	f.write("tests/a_test.sh", "pr\n")
	f.write("bin/p", "pr\n")
	f.commit("pr-list")
	f.git("checkout", "-q", "main")
	f.git("mv", "tests/torename_test.sh", "tests/renamed_test.sh")
	f.write("tests/speed_list.txt", "one\nmain\n")
	f.write("tests/main_test.sh", "main\n")
	f.commit("moved-base")
	base, want := f.shas["moved-base"], []string{"tests/a_test.sh", "tests/z_test.sh"}
	isList := func(p string) bool { return p == "tests/speed_list.txt" }
	ask := func(slug, change string) ([]string, error) {
		_, got, err := d.PortUnlisted("story/"+slug, base, f.shas[change], isList)
		return got, err
	}
	if got, err := ask("s-port", "pr"); err != nil || !slices.Equal(got, want) {
		t.Errorf("a base that moved: got %q, %v; want %q", got, err, want)
	}
	// Merged, the same PR gives the release gate the same first path.
	f.git("merge", "-q", "--no-ff", "-m", "merged", "pr")
	f.shas["merged"] = f.git("rev-parse", "HEAD")
	r := NonFixRow{Change: f.shas["merged"], Base: base, Parent: base, Number: "9", Head: "story/s-port", Author: "t"}
	if got := same("the merged PR", r); !slices.Equal(got, want) {
		t.Errorf("the merged PR: got %q, want %q", got, want)
	}
	// The user's merge config does not change which path the PR is read to change.
	f.git("config", "merge.renames", "false")
	if got, err := ask("s-sides", "pr-renamed"); err != nil || got != nil {
		t.Errorf("a test the base renamed, with merge.renames = false: got %q, %v; want none", got, err)
	}
	// A conflict only in a list file is one merge resolves, so the other paths are known.
	if got, err := ask("s-sides", "pr-list"); err != nil || !slices.Equal(got, []string{"tests/a_test.sh"}) {
		t.Errorf("a conflict in a list file: got %q, %v; want tests/a_test.sh", got, err)
	}
	// Any other conflict is no answer: git's tree names files the merged PR may never change.
	isList = func(string) bool { return false }
	if got, err := ask("s-sides", "pr-list"); err == nil || !strings.Contains(err.Error(), "conflicts with the base in tests/speed_list.txt") || got != nil {
		t.Errorf("a conflict in no list file: got %q, %v; want an error naming it", got, err)
	}

	// The same change on a branch the gate passes first, or refuses on another rule, names no path.
	for _, slug := range []string{"fix-main-1234567", "s-fixport", "s-none"} {
		if got, err := ask(slug, "merged"); err != nil || got != nil {
			t.Errorf("story/%s: got %q, %v; want no path and no error", slug, got, err)
		}
	}
	if _, got, err := d.PortUnlisted("feature/x", base, f.shas["merged"], isList); err != nil || got != nil {
		t.Errorf("feature/x: got %q, %v; want no path and no error", got, err)
	}

	// Each read that fails is an error, never an answer, and one that only tells a tests-only change too.
	d.Reads = nonfixRulesReads{projectDir: f.dir, pluginRepo: "o/r", touchesFail: true}
	if got, err := ask("s-port", "merged"); err == nil || got != nil {
		t.Errorf("touches that cannot be read: got %q, %v; want an error", got, err)
	}
	for _, has := range []string{"show", "merge-tree", "--quiet", nonfixRulesNoTests, "-z"} {
		var calls []iface.GitCall
		d = nonfixRulesDeps(f.dir, nonfixRulesCase{PluginRepo: "o/r"})
		d.Repo = nonfixRulesCutRepo{cut: func(a []string) bool { return slices.Contains(a, has) }, calls: &calls}
		if got, err := ask("s-port", "merged"); err == nil || got != nil {
			t.Errorf("the git call with %s cut: got %q, %v; want an error", has, got, err)
		}
	}
}

// TestPortUnlistedTouches puts one PR, which changes bin/p, adds tests/new_test.sh, deletes
// tests/keep_test.sh and renames tests/ren_old_test.sh, under each form a touches list takes, and holds
// PortUnlisted to the release gate's answer on each. It goes red when a part, a repo prefix, a missing
// touches line, or one side of a rename or a delete reads otherwise before the merge than after it.
func TestPortUnlistedTouches(t *testing.T) {
	nonfixRulesUnsetGit(t)
	f := nonfixRulesBuild(t, t.TempDir())
	const added, deleted, from, to = "tests/new_test.sh", "tests/keep_test.sh", "tests/ren_to_test.sh", "tests/ren_zz_test.sh"
	f.write(from, "from\n")
	all := added + ", " + deleted + ", " + from + ", " + to
	cases := []struct {
		slug, touches string
		want          []string
	}{
		{"t-none", "", []string{deleted, added, from, to}},
		{"t-all", "touches: [" + all + "]", nil},
		{"t-part", "touches: [" + added + ":case one, case two, " + deleted + ":gone, " + from + ", " + to + "]", nil},
		{"t-own", "touches: [proj: " + added + ", " + deleted + ", " + from + ", " + to + "]", nil},
		{"t-other", "touches: [other: " + added + ", " + deleted + ", " + from + ", " + to + "]", []string{added}},
		{"t-delete", "touches: [" + added + ", " + from + ", " + to + "]", []string{deleted}},
		{"t-rename", "touches: [" + added + ", " + deleted + ", " + to + "]", []string{from}},
	}
	for _, c := range cases {
		lines := []string{"port: true"}
		if c.touches != "" {
			lines = append(lines, c.touches)
		}
		f.story(c.slug, lines...)
	}
	f.commit("plan")
	f.write("bin/p", "pr\n")
	f.write(added, "new\n")
	f.remove(deleted)
	f.git("mv", from, to)
	f.commit("pr")
	d := nonfixRulesDeps(f.dir, nonfixRulesCase{PluginRepo: "o/r"})
	for _, c := range cases {
		branch := "story/" + c.slug
		_, got, err := d.PortUnlisted(branch, f.shas["plan"], f.shas["pr"], func(string) bool { return false })
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q, %v; want %q", c.slug, got, err, c.want)
		}
		line, _, _ := d.JudgeChange(true, f.shas["plan"], NonFixRow{Change: f.shas["pr"], Base: f.shas["plan"], Parent: f.shas["plan"], Number: "9", Head: branch, Author: "t"}, nil)
		if passed := line == ""; passed != (len(c.want) == 0) || !passed && !strings.Contains(line, "it changes "+c.want[0]+",") {
			t.Errorf("%s: the release gate says %q; want it to name %q first", c.slug, line, c.want)
		}
	}
}

// nonfixRulesHasStory reports whether r's head is a story branch whose file is at r's base: PortUnlisted fails to
// read any other story, where the release gate prints its own line for it.
func nonfixRulesHasStory(d Deps, r NonFixRow) bool {
	m := nonfixRulesStory.FindStringSubmatch(r.Head)
	if m == nil {
		return true
	}
	res, ok := d.Git("show", r.Base+":"+d.BoardRel+"stories/"+m[1]+".md")
	return ok && res.Code == 0
}

// nonfixRulesAcceptReads is the judge's reads with a cache that finds nothing and counts its puts.
type nonfixRulesAcceptReads struct {
	nonfixRulesReads
	puts *int
}

func (nonfixRulesAcceptReads) NonFixGet(NonFixKey) (string, bool) { return "", false }
func (r nonfixRulesAcceptReads) NonFixPut(NonFixKey, string)      { *r.puts++ }

// nonfixRulesAcceptHost is a gh that answers every call with the same list.
type nonfixRulesAcceptHost string

func (h nonfixRulesAcceptHost) Run(context.Context, ...string) iface.GhResult {
	return iface.GhResult{Stdout: []byte(h)}
}

// nonfixRulesAcceptPRs is gh's list for number, head and commit triples.
func nonfixRulesAcceptPRs(prs ...[3]string) string {
	var items []string
	for _, p := range prs {
		items = append(items, fmt.Sprintf(`{"number":%s,"headRefName":%q,"mergeCommit":{"oid":%q},"author":{"login":"t"}}`, p[0], p[1], p[2]))
	}
	return "[" + strings.Join(items, ",") + "]"
}

// nonfixRulesAcceptCommit commits a board file's change under message, as a board PR's squash does, and
// gives its SHA.
func nonfixRulesAcceptCommit(f *nonfixRulesRepo, message string) string {
	f.t.Helper()
	f.tick++
	f.write(nonfixRulesBoardRel+"patch-touches.md", strconv.Itoa(f.tick)+"\n")
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", message)
	return f.git("rev-parse", "HEAD")
}

// nonfixRulesAcceptBoth is the message GitHub gives the squash of a board PR of two commits, each with a
// Patch-touches trailer for PR #9.
const nonfixRulesAcceptBoth = "Accept two paths (#10)\n\n* Accept one\n\nPatch-touches: #9 tests/a_test.sh\nCo-Authored-By: T <t@t>\n\n" +
	"* Accept the other\n\nPatch-touches: #9 tests/b_test.sh\n\n---------\n\nCo-authored-by: T <t@t>"

// TestPatchTouches runs the gate over a port: true PR #9 that changes tests/a_test.sh and
// tests/b_test.sh, neither in its touches, then one commit with Patch-touches trailers. The range starts
// at a board PR's commit with trailers for both, so a gate that reads one from before the tag passes
// every case. It goes red when a path with no trailer passes, when a trailer naming another PR, on a
// commit from no board/ branch or from before the range counts, when a trailer lets a change that is no
// port: true story through, and when an answer that turns on a commit gh lists no PR for yet is cached.
func TestPatchTouches(t *testing.T) {
	nonfixRulesUnsetGit(t)
	f := nonfixRulesBuild(t, t.TempDir())
	f.story("s-acc", "port: true", "touches: [tests/listed_test.sh]")
	from := nonfixRulesAcceptCommit(f, nonfixRulesAcceptBoth)
	f.write("bin/acc", "acc\n")
	f.write("tests/a_test.sh", "a\n")
	f.write("tests/b_test.sh", "b\n")
	f.commit("acc")
	port := f.shas["acc"]
	const trailerA, trailerB = "Patch-touches: #9 tests/a_test.sh", "Patch-touches: #9 tests/b_test.sh"
	refused := func(path string) []string {
		return []string{port[:7] + " #9 story/s-acc: port: true, but it changes " + path + ", not in docs/stories/s-acc.md's touches before the merge"}
	}
	for _, c := range []struct {
		name, head, message string // head is the trailer commit's PR branch, "" for no listed PR
		story               string // #9's slug, s-acc when ""
		want                []string
		accepted            []string // the paths an accepted: line names
		put                 bool
	}{
		{name: "both paths, in a squash of two commits", head: "board/accept", message: nonfixRulesAcceptBoth,
			accepted: []string{"tests/a_test.sh", "tests/b_test.sh"}, put: true},
		{name: "the second path has no trailer", head: "board/accept", message: "Accept\n\n" + trailerA,
			want: refused("tests/b_test.sh"), accepted: []string{"tests/a_test.sh"}, put: true},
		{name: "trailers from before the tag only", head: "board/accept", message: "Accept nothing",
			want: refused("tests/a_test.sh"), put: true},
		{name: "trailers naming another PR", head: "board/accept", message: "Accept\n\nPatch-touches: #8 tests/a_test.sh\nPatch-touches: #99 tests/b_test.sh",
			want: refused("tests/a_test.sh"), put: true},
		{name: "trailers on a story PR's commit", head: "story/board", message: "Accept\n\n" + trailerA + "\n" + trailerB,
			want: refused("tests/a_test.sh"), put: true},
		{name: "trailers on a commit gh lists no PR for", message: "Accept\n\n" + trailerA + "\n" + trailerB,
			want: refused("tests/a_test.sh")},
		{name: "a trailer named mid-sentence", head: "board/accept", message: "Accept\n\nSay " + trailerA + "\n" + trailerA + "x",
			want: refused("tests/a_test.sh"), put: true},
		{name: "a story that is no fix and no port", head: "board/accept", message: nonfixRulesAcceptBoth, story: "s-none",
			want: []string{port[:7] + " #9 story/s-none: docs/stories/s-none.md had no fix: true or port: true before the merge"}, put: true},
	} {
		f.git("checkout", "-q", "-B", "accept", port)
		at := nonfixRulesAcceptCommit(f, c.message)
		prs := [][3]string{{"7", "board/before", from}, {"9", "story/" + checkOr(c.story, "s-acc"), port}}
		if c.head != "" {
			prs = append(prs, [3]string{"10", c.head, at})
		}
		puts := 0
		d := nonfixRulesDeps(f.dir, nonfixRulesCase{PluginRepo: "o/r"})
		d.Reads = nonfixRulesAcceptReads{nonfixRulesReads{projectDir: f.dir, pluginRepo: "o/r"}, &puts}
		d.Host = nonfixRulesAcceptHost(nonfixRulesAcceptPRs(prs...))
		got, used, err := d.nonfixGate("o/r", from, at)
		var accepted []string
		for _, p := range c.accepted {
			accepted = append(accepted, "accepted: #9 "+p+" (Patch-touches in "+at[:7]+")")
		}
		if err != nil || !slices.Equal(got, c.want) || !slices.Equal(used, accepted) {
			t.Errorf("%s: got %q, used %q, %v; want %q, used %q", c.name, got, used, err, c.want, accepted)
		}
		if (puts == 1) != c.put {
			t.Errorf("%s: the answer was cached %d times; want cached %v", c.name, puts, c.put)
		}
	}
	// Messages git cannot give are no answer, never a range with no trailer.
	var calls []iface.GitCall
	d := nonfixRulesDeps(f.dir, nonfixRulesCase{PluginRepo: "o/r"})
	d.Reads = nonfixRulesAcceptReads{nonfixRulesReads{projectDir: f.dir, pluginRepo: "o/r"}, new(int)}
	d.Host = nonfixRulesAcceptHost("[]")
	d.Repo = nonfixRulesCutRepo{cut: nonfixRulesFirst("log"), calls: &calls}
	if got, err := d.NonFixChange("o/r", from, port); err == nil || !strings.Contains(err.Error(), "git cannot read the commit messages in") {
		t.Errorf("git log cut: got %q, %v; want an error", got, err)
	}
}

// TestCheckPrintsPatchTouches runs merge --release's check over a patch whose port: true PR #9 needs two
// Patch-touches trailers: it passes, with an accepted: line for each before the pass line. It goes red
// when the check uses a trailer and does not say so.
func TestCheckPrintsPatchTouches(t *testing.T) {
	tagSetup(t)
	fx := checkBuild(t, t.TempDir())
	f := fx.proj
	checkOn(f, "init", "patch-accept")
	f.story("s-acc", "port: true", "touches: [bin/x]")
	f.commit("plan-acc")
	for _, p := range []string{"bin/x", "README.md", "tests/a_test.sh", "tests/b_test.sh"} {
		f.write(p, "port\n")
	}
	f.commit("acc")
	at := nonfixRulesAcceptCommit(f, nonfixRulesAcceptBoth)
	f.git("push", "-q", "origin", "patch-accept")
	c := checkCase{Base: "patch-accept", Repo: checkOwnRepo, Old: `{"version":"1.2.0"}`, New: `{"version":"1.2.1"}`,
		PRs: nonfixRulesAcceptPRs([3]string{"8", "board/plan", f.shas["plan-acc"]}, [3]string{"9", "story/s-acc", f.shas["acc"]},
			[3]string{"10", "board/accept", at})}
	r := checkNew(fx, c, strings.NewReplacer())
	out, err := r.d.Check(r.in)
	in := " (Patch-touches in " + at[:7] + ")"
	want := []string{"accepted: #9 tests/a_test.sh" + in, "accepted: #9 tests/b_test.sh" + in,
		"retro gate: v1.2.1 is a patch; every change since v1.2.0 is from a fix: true or port: true story, a fix-main build, a dependency bot's version bump or a change only under tests/"}
	if err != nil || !slices.Equal(out.Lines, want) {
		t.Errorf("got lines %q, %v; want %q", out.Lines, err, want)
	}
}
