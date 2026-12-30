package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// stageJSON holds ReleaseStage's cases: each names the steps that build its fixture repo, what the
// fixes function answers, and its want, recorded from the bash release_stage (bin/lib/board.sh,
// before the binary ran it) on that repo under bash 3.2. head is the fixture's origin/main in the
// recording run, so a fixture that no longer builds the same commits fails before its case runs.
const stageJSON = "testdata/stage.json"

// stageFixtureEnv, when set, names a folder TestReleaseStage builds every case's fixture in and keeps,
// one numbered folder each, for the recording run: it then judges nothing.
const stageFixtureEnv = "STAGE_FIXTURE"

// stageTestBoard is the fixtures' board, docs/ from the repo root.
const stageTestBoard = "docs/"

// stageTestEpoch is each fixture's first commit time; each commit is a second after the last.
const stageTestEpoch = 1768471200

// stageTestTag is the tag every fixture's first commit carries, and a case's tag unless it names one.
const stageTestTag = "v1.2.0"

// stageTestUnread is a parent: or epic: value the tests' FirstSlug fails on, as the recording run's
// slug_list did: it is no bare word, so the bash first_slug handed it to slug_list.
const stageTestUnread = "[unread]"

// stageTestCase is one case. Steps run in order from the first commit: each is an op and its arguments
// (stageTestStep). Fixes are the fixes function's lines, and FixesFail, when set, its failure's why.
type stageTestCase struct {
	Name        string     `json:"name"`
	Tag         string     `json:"tag,omitempty"`
	Steps       [][]string `json:"steps"`
	Fixes       []string   `json:"fixes,omitempty"`
	FixesFail   string     `json:"fixes_fail,omitempty"`
	Head        string     `json:"head"`
	Want        []string   `json:"want"`
	FixesCalled bool       `json:"fixes_called"`
}

func (c stageTestCase) tag() string {
	if c.Tag != "" {
		return c.Tag
	}
	return stageTestTag
}

// stageTestRead reads stageJSON, failing the test when it has no cases, or when recorded is set and a
// case has no recorded want or head.
func stageTestRead(t *testing.T, recorded bool) []stageTestCase {
	t.Helper()
	b, err := os.ReadFile(stageJSON)
	if err != nil {
		t.Fatal(err)
	}
	var cases []stageTestCase
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatalf("%s: %v", stageJSON, err)
	}
	if len(cases) == 0 {
		t.Fatalf("%s has no cases", stageJSON)
	}
	for _, c := range cases {
		if recorded && (c.Want == nil || c.Head == "") {
			t.Fatalf("%s: case %q has no recorded want or head", stageJSON, c.Name)
		}
	}
	return cases
}

// stageTestRepo is one case's fixture: the repo at dir, its bare origin beside it.
type stageTestRepo struct {
	t    *testing.T
	dir  string
	env  []string
	tick int
}

// git runs git in the fixture with its environment and the current tick's date, failing the test
// when git fails.
func (f *stageTestRepo) git(args ...string) string {
	f.t.Helper()
	date := fmt.Sprintf("%d +0000", stageTestEpoch+f.tick)
	cmd := exec.Command("git", append([]string{"-C", f.dir}, args...)...)
	cmd.Env = append(slices.Clone(f.env), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *stageTestRepo) write(path, text string) {
	f.t.Helper()
	p := filepath.Join(f.dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// item writes docs/<kind>/<slug>.md with lines as its front matter, as next_fixture.sh's item does.
func (f *stageTestRepo) item(kind, slug string, lines []string) {
	front := append(append([]string{"---"}, lines...), "---", "", "# "+slug, "")
	f.write(stageTestBoard+kind+"/"+slug+".md", strings.Join(front, "\n"))
}

func (f *stageTestRepo) commit() {
	f.t.Helper()
	f.tick++
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", fmt.Sprintf("change %d", f.tick))
}

// stageTestStep runs one step:
//
//	epic <slug> <line>...   write the epic with those front-matter lines
//	story <slug> <line>...  write the story the same way
//	write <path> <text>     write a file
//	rm <path>...            git rm the files
//	commit                  commit the whole tree
//	tag                     move the tag to HEAD
//	annotate                move the tag to HEAD as an annotated tag
//	push                    push HEAD to origin's main and every tag to origin, fetch, and point
//	                        origin/HEAD at it; the steps after it are this checkout's own, not pushed
//	pushmain                push as push does, but no tag: origin has none
//	pushtags                force every tag to origin, moving origin's to where this clone has it
//	unreachable             point origin at a folder that is no repo, so git cannot read it
func (f *stageTestRepo) step(s []string) {
	f.t.Helper()
	switch s[0] {
	case "epic":
		f.item("epics", s[1], s[2:])
	case "story":
		f.item("stories", s[1], s[2:])
	case "write":
		f.write(s[1], s[2]+"\n")
	case "rm":
		f.git(append([]string{"rm", "-q"}, s[1:]...)...)
	case "commit":
		f.commit()
	case "tag":
		f.git("tag", "-f", stageTestTag)
	case "annotate":
		f.git("tag", "-f", "-a", "-m", stageTestTag, stageTestTag)
	case "push", "pushmain":
		args := []string{"push", "-q", "origin", "HEAD:main"}
		if s[0] == "push" {
			args = append(args, "--tags")
		}
		f.git(args...)
		f.git("fetch", "-q", "origin")
		f.git("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	case "pushtags":
		f.git("push", "-q", "-f", "origin", "refs/tags/*:refs/tags/*")
	case "unreachable":
		f.git("remote", "set-url", "origin", filepath.Join(f.dir, "no-such-origin"))
	default:
		f.t.Fatalf("unknown step %q", s)
	}
}

// stageTestBuild makes c's fixture under root: the repo at root/proj, its origin at root/origin.git,
// a first commit with the board's READMEs and the tag, then c's steps. It gives the repo's folder.
func stageTestBuild(t *testing.T, root string, c stageTestCase) string {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[tag]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &stageTestRepo{t: t, dir: filepath.Join(root, "proj"), env: nonfixRulesEnv(cfg)}
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("init", "-q")
	f.git("init", "-q", "--bare", filepath.Join(root, "origin.git"))
	f.git("remote", "add", "origin", filepath.Join(root, "origin.git"))
	f.write(stageTestBoard+"stories/README.md", "# Stories")
	f.write(stageTestBoard+"epics/README.md", "# Epics")
	f.write("bin/a", "a")
	f.commit()
	f.git("tag", stageTestTag)
	for _, s := range c.Steps {
		f.step(s)
	}
	return f.dir
}

// stageTestReads is the Reads ReleaseStage takes over a fixture with no state files and no report:
// get_fm's front-matter read for FM (frontmatter's GetFMText), the board's folder sorted for Files,
// and the bash first_slug's read over graph's SlugList for FirstSlug, failing on stageTestUnread.
// FM fails for any file in fmFail, and Files for any kind in filesFail.
type stageTestReads struct {
	board     string
	fmFail    string
	filesFail string
}

func (stageTestReads) FMText(text, key string) string {
	out, _, _ := frontmatter.Reader{}.GetFMText([]byte(text), key)
	return strings.TrimRight(string(out), "\n")
}

func (r stageTestReads) FM(file, key string) (string, error) {
	if r.fmFail != "" && filepath.Base(file) == r.fmFail {
		return "", errors.New("the state file cannot be read")
	}
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return r.FMText(string(b), key), nil
}

func (r stageTestReads) Files(kind string) ([]string, error) {
	if kind == r.filesFail {
		return nil, errors.New("the board cannot be listed")
	}
	entries, err := os.ReadDir(filepath.Join(r.board, kind))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if n := e.Name(); strings.HasSuffix(n, ".md") && n != stageReadme {
			out = append(out, filepath.Join(r.board, kind, n))
		}
	}
	return out, nil
}

// stageTestBare is board.sh's bare_word: a value slug_list would give back as it is.
var stageTestBare = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func (stageTestReads) FirstSlug(v string) (string, error) {
	switch {
	case stageTestBare.MatchString(v):
		return v, nil
	case v == "":
		return "-", nil
	case v == stageTestUnread:
		return "", errors.New("slug_list failed")
	}
	if w := stageWords(graph.SlugList(v)); len(w) > 0 {
		return w[0], nil
	}
	return "-", nil
}

func (stageTestReads) PluginVersion([]byte) (string, bool) {
	panic("the stage reads no plugin version")
}
func (stageTestReads) PluginRepo() (string, bool) { panic("the stage reads no plugin repo") }
func (stageTestReads) Touches(string) ([]TouchesFile, error) {
	panic("the stage reads no touches")
}
func (stageTestReads) NonFixGet(NonFixKey) (string, bool) { panic("the stage reads no cache") }
func (stageTestReads) NonFixPut(NonFixKey, string)        { panic("the stage writes no cache") }

// stageTestDeps is the Deps a case runs with, on the fixture at dir with the real git.
func stageTestDeps(dir string) Deps {
	return Deps{
		Repo: git.Repo{}, ProjectDir: dir, Board: filepath.Join(dir, stageTestBoard), BoardRel: stageTestBoard,
		BoardInRepo: true, Reads: stageTestReads{board: filepath.Join(dir, stageTestBoard)},
	}
}

// stageTestFixes is c's fixes function, which notes in called that it ran.
func stageTestFixes(c stageTestCase, called *bool) StageFixes {
	return func() ([]string, error) {
		*called = true
		if c.FixesFail != "" {
			return c.Fixes, errors.New(c.FixesFail)
		}
		return c.Fixes, nil
	}
}

// stageTestRecord builds every case's fixture under root, case i in root/<i>, and keeps them for the
// recording run.
func stageTestRecord(t *testing.T, root string, cases []stageTestCase) {
	t.Helper()
	for i, c := range cases {
		dir := filepath.Join(root, fmt.Sprint(i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		stageTestBuild(t, dir, c)
	}
}

// TestReleaseStage runs ReleaseStage over every recorded case, each want as bash's release_stage gave
// it on the same repo, and checks the fixes function ran exactly where bash's release_fixes did. It
// goes red when a rule stops answering as the bash did: the patch offered at the stage's own version,
// a deleted epic's malformed stage holding the release, fixes asked for when staged work merged, a
// malformed stage named twice or not in board order, the base's copy of an epic edited here not read,
// a chain followed past 8 or round a cycle forever, a done story counted that was done at the tag, or a
// parent: that cannot be read not holding the release.
//
// Each case builds its own fixture and checks its origin/main is the recorded head first, so a
// fixture that drifted from the wants goes red before any want is compared. With stageFixtureEnv set,
// it only builds the fixtures for the recording run.
func TestReleaseStage(t *testing.T) {
	nonfixRulesUnsetGit(t)
	if root := os.Getenv(stageFixtureEnv); root != "" {
		stageTestRecord(t, root, stageTestRead(t, false))
		return
	}
	cases := stageTestRead(t, true)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			dir := stageTestBuild(t, t.TempDir(), c)
			head := (&stageTestRepo{t: t, dir: dir, env: nonfixRulesEnv(os.DevNull)}).git("rev-parse", "origin/main")
			if head != c.Head {
				t.Fatalf("the fixture's origin/main is %s, recorded as %s: it no longer builds what the want was recorded on", head, c.Head)
			}
			called := false
			got, err := stageTestDeps(dir).ReleaseStage(stageTestOriginTag(t, dir, c), "main", stageTestFixes(c, &called))
			if err != nil {
				t.Fatal(err)
			}
			if got == nil {
				got = []string{}
			}
			if !slices.Equal(got, c.Want) || called != c.FixesCalled {
				t.Errorf("got %q, fixes called %v; want %q, fixes called %v", got, called, c.Want, c.FixesCalled)
			}
		})
	}
	t.Run("go only", func(t *testing.T) { stageTestGoOnly(t, cases) })
}

// stageTestOriginTag is c's tag as ReleaseDue hands it on: its name and the commit origin has for it,
// which every case's push leaves where this clone's tag is. A tag that is not v<x.y.z>, which
// ReleaseStage walks nothing for, has no commit.
func stageTestOriginTag(t *testing.T, dir string, c stageTestCase) OriginTag {
	t.Helper()
	if _, ok := TagVersion(c.tag()); !ok {
		return OriginTag{Name: c.tag()}
	}
	sha := (&stageTestRepo{t: t, dir: dir, env: nonfixRulesEnv(os.DevNull)}).git("rev-parse", c.tag()+"^{commit}")
	return OriginTag{Name: c.tag(), Commit: sha}
}

// stageTestCutRepo is the real git, but a call whose first argument is cut, as a git that ran past
// gitBound is. It keeps each call it was given.
type stageTestCutRepo struct {
	git.Repo
	cut   string
	calls *[]iface.GitCall
}

func (r stageTestCutRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	*r.calls = append(*r.calls, call)
	if len(call.Args) > 0 && call.Args[0] == r.cut {
		return iface.GitResult{Code: -9, TimedOut: true}, nil
	}
	return r.Repo.Run(call)
}

// stageTestGoOnly checks what no bash want can show. A board outside the repo gives nothing and runs no
// git, as bash returns before its first. A board read that fails (Files or FM) is an error, never an
// answer, where bash read it as an empty value. A git call cut at gitBound reads as that call failing:
// a cut git log as no deletions, a cut git diff as no base copies, and a cut git show of the tag's
// story as no status, so the story counts as merged since it. Every call runs in the project dir within
// gitBound, with no stdin. It goes red when any of those changes.
func stageTestGoOnly(t *testing.T, cases []stageTestCase) {
	byName := map[string]stageTestCase{}
	for _, c := range cases {
		byName[c.Name] = c
	}
	pick := func(name string) stageTestCase {
		c, ok := byName[name]
		if !ok {
			t.Fatalf("no recorded case %q", name)
		}
		return c
	}
	held := "release-held: v1.3.0, open epics: e1, patches only"
	for _, tc := range []struct {
		name, cut  string
		outside    bool
		fmFail     string
		filesFail  string
		want       []string
		wantErr    bool
		wantCalled bool
	}{
		{name: "an open stage epic, every change a fix", outside: true, want: nil},
		{name: "an open stage epic, every change a fix", fmFail: "e1.md", wantErr: true},
		{name: "a staged story kept done since the tag", fmFail: "s0.md", wantErr: true},
		{name: "an open stage epic, every change a fix", filesFail: "epics", wantErr: true},
		{name: "a staged story kept done since the tag", filesFail: "stories", wantErr: true},
		{name: "a story of the stage epic deleted since the tag", cut: "log",
			want: []string{"patch 1.2.1", held}, wantCalled: true},
		{name: "a stage: removed here, not committed, still on the base", cut: "diff", want: nil},
		{name: "a staged story done at the tag already", cut: "show", want: []string{stageHeld, held}},
	} {
		c := pick(tc.name)
		dir := stageTestBuild(t, t.TempDir(), c)
		var calls []iface.GitCall
		d := stageTestDeps(dir)
		d.Repo = stageTestCutRepo{cut: tc.cut, calls: &calls}
		d.BoardInRepo = !tc.outside
		d.Reads = stageTestReads{board: d.Board, fmFail: tc.fmFail, filesFail: tc.filesFail}
		called := false
		got, err := d.ReleaseStage(stageTestOriginTag(t, dir, c), "main", stageTestFixes(c, &called))
		if (err != nil) != tc.wantErr || !slices.Equal(got, tc.want) || called != tc.wantCalled {
			t.Errorf("case %s (cut %q, outside %v, fm fails %q, files fail %q): got %q err %v, fixes called %v; want %q, an error %v, fixes called %v",
				tc.name, tc.cut, tc.outside, tc.fmFail, tc.filesFail, got, err, called, tc.want, tc.wantErr, tc.wantCalled)
		}
		if tc.outside && len(calls) > 0 {
			t.Errorf("a board outside the repo ran git %q", calls[0].Args)
		}
		for _, call := range calls {
			if call.Bound != gitBound || call.Dir != dir || call.Stdin != "" {
				t.Errorf("git %q ran in %q within %v with stdin %q; want %q within %v, no stdin",
					call.Args, call.Dir, call.Bound, call.Stdin, dir, gitBound)
			}
		}
	}
}

// TestReleaseStageOneLog runs ReleaseDue and hands its answer to ReleaseStage, as next's release arm does,
// on a held stage: next, status and the lead's Stop hook all run it, so its walks of the history count. It
// goes red when a run with no release due makes a git log call, or one with a release due makes more
// than one.
func TestReleaseStageOneLog(t *testing.T) {
	nonfixRulesUnsetGit(t)
	stage := [][]string{dueTestPlugin("1.2.0"), {"commit"}, {"tag"},
		{"epic", "e1", "status: active", "stage: v1.3.0"}, {"story", "s1", "status: review", "kind: code", "epic: e1"}}
	for _, tc := range []struct {
		name  string
		steps [][]string
		due   bool
		logs  int
	}{
		{name: "a board-only change", steps: [][]string{{"commit"}, {"push"}}},
		{name: "a change outside the board", steps: [][]string{{"write", "bin/x", "x"}, {"commit"}, {"push"}}, due: true, logs: 1},
	} {
		dir := stageTestBuild(t, t.TempDir(), stageTestCase{Name: tc.name, Steps: slices.Concat(stage, tc.steps)})
		var calls []iface.GitCall
		d := stageTestDeps(dir)
		d.Repo, d.Store, d.Clock = stageTestCutRepo{calls: &calls}, store.Files{}, time.Now
		d.Reads, d.Excludes = dueTestReads{d.Reads.(stageTestReads)}, dueTestExcludes
		due := d.ReleaseDue()
		lines, err := d.ReleaseStage(due.Tag, due.Base, func() ([]string, error) { return nil, nil })
		if err != nil || (due.Count != "") != tc.due || (len(lines) > 0) != tc.due {
			t.Fatalf("%s: due %q (held %q), stage lines %q, %v; want a release due: %v", tc.name, due.Line(), due.Held, lines, err, tc.due)
		}
		logs := 0
		for _, c := range calls {
			if c.Args[0] == "log" {
				logs++
			}
		}
		if logs != tc.logs {
			t.Errorf("%s: %d git log calls; want %d", tc.name, logs, tc.logs)
		}
	}
}

// stageTestShareCase is the fixture the shared-wait cases run on: a held stage whose one change since
// the tag sends ReleaseStage to fixes, and so to the origin read and then the gate's gh pr list.
const stageTestShareCase = "an open stage epic, every change a fix"

// stageTestOriginTakes is how long the slow gh's repo view takes before it answers.
const stageTestOriginTakes = 20 * time.Second

// stageTestSlack is how far real time spent in git may move the fake clock past a want.
const stageTestSlack = 5 * time.Second

// stageTestClock is a fake clock that jumps: the real time plus offset, so a context's deadline,
// made on real time, is offset on from it on the fake clock.
type stageTestClock struct{ offset time.Duration }

func (c *stageTestClock) now() time.Time { return time.Now().Add(c.offset) }

// stageTestGhCall is one call of the slow gh: its first two words, when it started and when its
// context ends, both on the fake clock.
type stageTestGhCall struct {
	what    string
	at, end time.Time
}

// stageTestSlowHost is a gh on the fake clock: repo view answers o/r after stageTestOriginTakes, and
// pr list runs until its context ends. A call whose context ends first is cut there. Any other call
// fails at once.
type stageTestSlowHost struct {
	clock *stageTestClock
	calls *[]stageTestGhCall
}

func (h stageTestSlowHost) Run(ctx context.Context, args ...string) iface.GhResult {
	dl, _ := ctx.Deadline()
	c := stageTestGhCall{what: strings.Join(args[:min(2, len(args))], " "), at: h.clock.now(), end: dl.Add(h.clock.offset)}
	*h.calls = append(*h.calls, c)
	takes := map[string]time.Duration{"repo view": stageTestOriginTakes, "pr list": c.end.Sub(c.at)}
	t, ok := takes[c.what]
	if !ok {
		return iface.GhResult{Exit: 1}
	}
	if t >= c.end.Sub(c.at) {
		h.clock.offset += c.end.Sub(c.at)
		return iface.GhResult{Exit: -1, CutShort: true}
	}
	h.clock.offset += t
	return iface.GhResult{Stdout: []byte(`{"nameWithOwner": "o/r"}`)}
}

// stageTestShareReads is the stage's reads with an empty gate cache, so the gate asks gh.
type stageTestShareReads struct{ stageTestReads }

func (stageTestShareReads) NonFixGet(NonFixKey) (string, bool) { return "", false }
func (stageTestShareReads) NonFixPut(NonFixKey, string)        {}

// TestReleaseStageSharedWait runs ReleaseStage with fixes as next's release arm makes them
// (ReleaseFixes over NonFixChange), no origin-repo cache, and the slow gh. With no report and
// NonFixEnd set, as `swarm.sh _step` runs it, both gh calls run, the first takes the 30 s wait, the
// second gets only the 10 s left of it, and the whole ends by 30 s, inside the lead's Stop hook's 45.
// Under a report both calls end at its deadline. It goes red when the gh pr list gets a fresh wait.
func TestReleaseStageSharedWait(t *testing.T) {
	nonfixRulesUnsetGit(t)
	cases := stageTestRead(t, true)
	i := slices.IndexFunc(cases, func(c stageTestCase) bool { return c.Name == stageTestShareCase })
	if i < 0 {
		t.Fatalf("no recorded case %q", stageTestShareCase)
	}
	c := cases[i]
	held := "release-held: v1.3.0, open epics: e1, patches only; no patch: non_fix_change cannot tell the fixes (non_fix_change: gh pr list --repo o/r --state merged "
	for _, tc := range []struct {
		name     string
		reportIn time.Duration // the report's deadline after the start, none when 0
		want     string
	}{
		{name: "no report", want: held + "gave no answer within 30 s)"},
		{name: "a report", reportIn: 25 * time.Second, want: held + "was cut at the report's 25 s deadline)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := stageTestBuild(t, t.TempDir(), c)
			clk := &stageTestClock{}
			var calls []stageTestGhCall
			d := stageTestDeps(dir)
			d.Reads = stageTestShareReads{d.Reads.(stageTestReads)}
			d.Host, d.Store, d.Clock = stageTestSlowHost{clock: clk, calls: &calls}, store.Files{}, clk.now
			d.NonFixEnd = new(time.Time)
			start := clk.now()
			if tc.reportIn > 0 {
				d.ReportEnd, d.ReportSeconds = start.Add(tc.reportIn), "25"
			}
			fixes := func() ([]string, error) {
				lines, ok := d.ReleaseFixes(d.NonFixChange, stageTestOriginTag(t, dir, c), "main")
				if ok {
					return lines, nil
				}
				return lines[:len(lines)-1], errors.New(strings.TrimPrefix(lines[len(lines)-1], fixesFailed))
			}
			got, err := d.ReleaseStage(stageTestOriginTag(t, dir, c), "main", fixes)
			took := clk.now().Sub(start)
			if err != nil || !slices.Equal(got, []string{stageHeld, tc.want}) {
				t.Errorf("got %q, %v; want %q", got, err, []string{stageHeld, tc.want})
			}
			if len(calls) != 2 || calls[0].what != "repo view" || calls[1].what != "pr list" {
				t.Fatalf("gh calls %+v; want repo view, then pr list", calls)
			}
			want := [2]time.Duration{nonfixWaitDefault * time.Second, nonfixWaitDefault*time.Second - stageTestOriginTakes}
			total := nonfixWaitDefault * time.Second
			if tc.reportIn > 0 {
				want = [2]time.Duration{d.ReportEnd.Sub(calls[0].at), d.ReportEnd.Sub(calls[1].at)}
				total = tc.reportIn
			}
			for i, call := range calls {
				if left := call.end.Sub(call.at); left > want[i]+stageTestSlack || left < want[i]-stageTestSlack {
					t.Errorf("gh %s ran with %v left; want %v", call.what, left, want[i])
				}
			}
			if took > total+stageTestSlack {
				t.Errorf("the stage took %v on the fake clock; want it done by %v", took, total)
			}
		})
	}
}

// TestNonFixWaitLeft checks the shared wait's own rules: with no NonFixEnd each call gets the whole
// wait; the first call sets the end NonFixWait seconds on, and a later one gets what is left; under
// nonfixFloor left, or no clock, cuts the call so gh never starts. It goes red when a call past the
// first restarts the wait or a spent one still starts gh.
func TestNonFixWaitLeft(t *testing.T) {
	now := time.Unix(stageTestEpoch, 0)
	at := func(d time.Duration) *time.Time { e := now.Add(d); return &e }
	for _, tc := range []struct {
		name     string
		end      *time.Time
		clock    func() time.Time
		wantLeft time.Duration
		wantCut  bool
		wantEnd  time.Time
	}{
		{name: "no shared end", clock: func() time.Time { return now }, wantLeft: 7 * time.Second},
		{name: "the first call", end: new(time.Time), clock: func() time.Time { return now }, wantLeft: 7 * time.Second, wantEnd: now.Add(7 * time.Second)},
		{name: "a later call", end: at(3 * time.Second), clock: func() time.Time { return now }, wantLeft: 3 * time.Second, wantEnd: now.Add(3 * time.Second)},
		{name: "under the floor left", end: at(nonfixFloor / 2), clock: func() time.Time { return now }, wantLeft: nonfixFloor / 2, wantCut: true, wantEnd: now.Add(nonfixFloor / 2)},
		{name: "spent", end: at(-time.Second), clock: func() time.Time { return now }, wantLeft: -time.Second, wantCut: true, wantEnd: now.Add(-time.Second)},
		{name: "no clock", end: new(time.Time), wantCut: true},
	} {
		d := Deps{NonFixWait: "7", NonFixEnd: tc.end, Clock: tc.clock}
		left, cut := d.nonfixWaitLeft()
		if left != tc.wantLeft || cut != tc.wantCut || tc.end != nil && !tc.end.Equal(tc.wantEnd) {
			end := "none"
			if tc.end != nil {
				end = tc.end.String()
			}
			t.Errorf("%s: got %v left, cut %v, end %s; want %v, %v, %v", tc.name, left, cut, end, tc.wantLeft, tc.wantCut, tc.wantEnd)
		}
	}
}
