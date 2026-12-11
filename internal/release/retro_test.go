package release

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// retroJSON holds RetroDone's cases, each with its want recorded from bin/lib/board.sh's retro_done
// over the fixture retroBuild makes, under bash 3.2. commits holds each named fixture commit's SHA in
// the recording run, so a fixture that no longer builds the same commits fails before any case runs.
// A want that names the board outside the repo has retroBoardHolder in its place, which the test and
// the recording run each fill in with their own folder.
const retroJSON = "testdata/retro.json"

// retroFixtureEnv, when set, names a folder TestRetroDone builds the fixture in and keeps, with its
// named commits' SHAs in shas.tsv there, for the recording run: it then checks nothing.
const retroFixtureEnv = "RETRO_FIXTURE"

// retroBoardHolder stands for the outside board's path in a want.
const retroBoardHolder = "{board}"

// retroEpoch is the fixture's first commit time; each commit is a second after the last.
const retroEpoch = 1768471200

// The fixture's folders under its root: the repo, and a board outside it.
const (
	retroProj  = "proj"
	retroVault = "vault"
)

// retroFile is the retro file every case but the root one reads, from the repo root.
const retroFile = "board/retros/v1.3.0.md"

// retroNotes are the repo's own retro notes, copied into the fixture's last commit, which no want
// names by SHA, so an edit to them changes no recorded commit.
var retroNotes = []string{"v0.28.0.md", "v0.30.0.md"}

// retroNotesDir is where the notes are, from this package's folder.
const retroNotesDir = "../../board/retros"

// retroFixtureFile is one file a fixture commit writes: its path from the repo root, and its text.
type retroFixtureFile struct {
	path, text string
}

// retroLinesOf is the lines, each ended by a LF, as the bash test's printf '%s\n' wrote them.
func retroLinesOf(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// retroGood is a done retro covering v1.2.0..v1.3.0.
var retroGood = retroLinesOf("---", "covers: v1.2.0..v1.3.0", "done: 2026-11-20", "---")

// retroCommits are the fixture's named commits, oldest first. Every one but base writes retroFile,
// or the root board's retro file, and the last leaves retroFile done in the checkout.
var retroCommits = []struct {
	name string
	file retroFixtureFile
}{
	{"base", retroFixtureFile{"README.md", "# fixture\n"}},
	{"good", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.0..v1.3.0", "done: 2026-11-20", "---", "", "# Retro: v1.3.0")}},
	{"ends-early", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.0..v1.2.5", "done: 2026-11-20", "---")}},
	{"starts-late", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.6..v1.3.0", "done: 2026-11-20", "---")}},
	{"no-done", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.0..v1.3.0", "---")}},
	{"done-soon", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.0..v1.3.0", "done: soon", "---")}},
	{"body-covers", retroFixtureFile{retroFile, retroLinesOf("---", "done: 2026-11-20", "---", "", "covers: v1.2.0..v1.3.0")}},
	{"trailing-word", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.0..v1.3.0 later", "done: 2026-11-20", "---")}},
	{"unclosed", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.0..v1.3.0", "done: 2026-11-20")}},
	{"below-line-1", retroFixtureFile{retroFile, retroLinesOf("# Retro: v1.3.0", "---", "covers: v1.2.0..v1.3.0", "done: 2026-11-20", "---")}},
	{"no-fence", retroFixtureFile{retroFile, retroLinesOf("# Retro: v1.3.0", "covers: v1.2.0..v1.3.0", "done: 2026-11-20", "---", "", "notes")}},
	{"tab", retroFixtureFile{retroFile, retroLinesOf("---", "covers:\tv1.2.0..v1.3.0", "done:\t2026-11-20", "---")}},
	{"trailing-space", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.0..v1.3.0", "done: 2026-11-20 ", "---")}},
	{"crlf", retroFixtureFile{retroFile, "---\r\ncovers: v1.2.0..v1.3.0\r\ndone: 2026-11-20\r\n---\r\n"}},
	{"repeated", retroFixtureFile{retroFile, retroLinesOf("---", "covers: v1.2.0..v1.3.0", "done: 2026-11-20", "covers: v1.2.0..v1.2.5", "done: soon", "---")}},
	{"second-block", retroFixtureFile{retroFile, retroLinesOf("---", "title: notes", "---", "---", "covers: v1.2.0..v1.3.0", "done: 2026-11-20", "---")}},
	{"root", retroFixtureFile{"retros/v1.3.0.md", retroGood}},
	{"head-good", retroFixtureFile{retroFile, retroGood}},
}

// retroCase is one recorded call: retro_done <ref> <version> <tag>, its ref the SHA of the fixture
// commit Commit names, or Ref as given when Commit is empty, on the board Board names: repo (board/
// in the repo, the default), root (the repo root) or outside (the vault folder beside the repo, which
// holds a done retro file on disk). Want is the line bash printed and Done whether it passed.
type retroCase struct {
	Name    string `json:"name"`
	Commit  string `json:"commit,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Version string `json:"version"`
	Tag     string `json:"tag"`
	Board   string `json:"board,omitempty"`
	Want    string `json:"want"`
	Done    bool   `json:"done"`
}

type retroData struct {
	Commits map[string]string `json:"commits"`
	Cases   []retroCase       `json:"cases"`
}

// retroRead reads retroJSON, failing the test when it has no cases or commits, or a case has no
// recorded want.
func retroRead(t *testing.T) retroData {
	t.Helper()
	b, err := os.ReadFile(retroJSON)
	if err != nil {
		t.Fatal(err)
	}
	var d retroData
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatalf("%s: %v", retroJSON, err)
	}
	if len(d.Cases) == 0 || len(d.Commits) == 0 {
		t.Fatalf("%s has %d cases and %d commits; want some of each", retroJSON, len(d.Cases), len(d.Commits))
	}
	for _, c := range d.Cases {
		if c.Want == "" {
			t.Fatalf("%s: case %q has no recorded want", retroJSON, c.Name)
		}
	}
	return d
}

// retroFixture is the built fixture: the repo, the board outside it, and each named commit's SHA.
type retroFixture struct {
	t           *testing.T
	proj, vault string
	env         []string
	tick        int
	shas        map[string]string
}

// git runs git in the repo with the fixture's environment and the next commit time, failing the test
// when git fails.
func (f *retroFixture) git(args ...string) string {
	f.t.Helper()
	date := fmt.Sprintf("%d +0000", retroEpoch+f.tick)
	cmd := exec.Command("git", append([]string{"-C", f.proj}, args...)...)
	cmd.Env = append(slices.Clone(f.env), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// write writes text to path under dir, making its folders.
func (f *retroFixture) write(dir, path, text string) {
	f.t.Helper()
	p := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// commit commits the whole tree as name, a second after the last commit, and gives its SHA.
func (f *retroFixture) commit(name string) string {
	f.t.Helper()
	f.tick++
	f.git("add", "-A")
	f.git("commit", "-q", "--no-verify", "-m", name)
	return f.git("rev-parse", "HEAD")
}

// retroEnv is the process's environment with every GIT_ variable left out, so a hook's GIT_DIR
// cannot point the fixture's git elsewhere, and git reads no config but cfg.
func retroEnv(cfg string) []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL="+cfg, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
}

// retroBuild makes the fixture under root: the repo at root/proj with each of retroCommits, then a
// last commit of the repo's own retro notes; and root/vault, a board outside the repo whose
// retros/v1.3.0.md on disk is a done retro. git keeps a CRLF as it is (core.autocrlf false).
func retroBuild(t *testing.T, root string) *retroFixture {
	t.Helper()
	cfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(cfg, []byte("[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &retroFixture{t: t, proj: filepath.Join(root, retroProj), vault: filepath.Join(root, retroVault), env: retroEnv(cfg), shas: map[string]string{}}
	if err := os.MkdirAll(f.proj, 0o755); err != nil {
		t.Fatal(err)
	}
	f.git("init", "-q")
	for _, c := range retroCommits {
		f.write(f.proj, c.file.path, c.file.text)
		f.shas[c.name] = f.commit(c.name)
	}
	for _, n := range retroNotes {
		b, err := os.ReadFile(filepath.Join(retroNotesDir, n))
		if err != nil {
			t.Fatal(err)
		}
		f.write(f.proj, "board/retros/"+n, string(b))
	}
	f.commit("notes")
	f.write(f.vault, "retros/v1.3.0.md", retroGood)
	return f
}

// retroRecordFixture builds the fixture in root and keeps it, for the recording run, with shas.tsv:
// each named commit's name and SHA, a tab between, oldest first.
func retroRecordFixture(t *testing.T, root string) {
	t.Helper()
	f := retroBuild(t, root)
	var b strings.Builder
	for _, c := range retroCommits {
		b.WriteString(c.name + "\t" + f.shas[c.name] + "\n")
	}
	if err := os.WriteFile(filepath.Join(root, "shas.tsv"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// retroUnsetGit unsets every GIT_ variable for the rest of t, and sets each back after it. RetroDone
// runs the real git adapter, which passes the process's environment on, so a GIT_DIR a hook set would
// point its show at the caller's repo in place of the fixture.
func retroUnsetGit(t *testing.T) {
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

// retroCallRepo is a Repo that keeps each call it is given, then answers it with next, or with the
// real git when next is nil.
type retroCallRepo struct {
	git.Repo
	calls *[]iface.GitCall
	next  func(iface.GitCall) (iface.GitResult, error)
}

func (r retroCallRepo) Run(call iface.GitCall) (iface.GitResult, error) {
	*r.calls = append(*r.calls, call)
	if r.next != nil {
		return r.next(call)
	}
	return r.Repo.Run(call)
}

// retroDeps is the Deps a case runs with, on the fixture f: only the fields RetroDone reads, so a
// read of any other (Reads among them, which is nil) fails the test.
func retroDeps(f *retroFixture, board string, repo iface.Repo) Deps {
	d := Deps{Repo: repo, ProjectDir: f.proj, Board: filepath.Join(f.proj, "board"), BoardRel: "board/", BoardInRepo: true}
	switch board {
	case "root":
		d.Board, d.BoardRel = f.proj, ""
	case "outside":
		d.Board, d.BoardRel, d.BoardInRepo = f.vault, f.vault+"/", false
	}
	return d
}

// TestRetroDone runs RetroDone over every recorded case, each want as bash's retro_done gave it on the
// same fixture: each check of the bash test it replaces (tests/retro_done_test.sh) and the cases it
// lacked. It goes red when a rule stops answering as the bash did: a covers: that starts after the tag
// passing, a covers: or done: read from below the first front-matter block or from a block that does
// not start on line 1, a repeated key read from its last line, a tab after the colon kept, a trailing
// blank or a CR dropped, the checkout read in place of the ref, a board outside the repo read, or a
// ref, version or tag let through that bash refuses.
//
// Every call runs through a Repo that keeps its git calls, which must be one show of the case's file
// at its ref, in the project dir within gitBound with no stdin, or none for a case bash refuses before
// its show. It builds the fixture once, checks it makes the recorded commits (so a fixture that
// drifted from the wants goes red first), then runs retroCutCases as a subtest. With retroFixtureEnv
// set, it only builds the fixture for the recording run.
func TestRetroDone(t *testing.T) {
	retroUnsetGit(t)
	if root := os.Getenv(retroFixtureEnv); root != "" {
		retroRecordFixture(t, root)
		return
	}
	data := retroRead(t)
	f := retroBuild(t, t.TempDir())
	for name, want := range data.Commits {
		if got := f.shas[name]; got != want {
			t.Fatalf("fixture commit %q is %s, recorded as %s: the fixture no longer builds what the wants were recorded on", name, got, want)
		}
	}
	if len(f.shas) != len(data.Commits) {
		t.Fatalf("the fixture makes %d named commits, %d recorded", len(f.shas), len(data.Commits))
	}
	t.Run("cut", func(t *testing.T) { retroCutCases(t, f) })
	for _, c := range data.Cases {
		ref := c.Ref
		if c.Commit != "" {
			var ok bool
			if ref, ok = f.shas[c.Commit]; !ok {
				t.Fatalf("case %q names no fixture commit %q", c.Name, c.Commit)
			}
		}
		var calls []iface.GitCall
		d := retroDeps(f, c.Board, retroCallRepo{calls: &calls})
		got, done := d.RetroDone(ref, c.Version, c.Tag)
		if want := strings.ReplaceAll(c.Want, retroBoardHolder, f.vault); got != want || done != c.Done {
			t.Errorf("case %s: got %q done %v, want %q done %v", c.Name, got, done, want, c.Done)
		}
		retroCheckCalls(t, c.Name, calls, f.proj, ref, d.BoardRel+"retros/v"+c.Version+".md", retroShows(c.Want))
	}
}

// retroShows is whether bash's retro_done reached its git show for a case that gave want: every line
// but the argument checks' and the outside board's comes after it.
func retroShows(want string) bool {
	return !strings.HasPrefix(want, "retro_done: ") && !strings.HasPrefix(want, "no retro file can be read at ")
}

// retroCheckCalls fails the test unless calls is one git show <ref>:<path>, in dir within gitBound
// with no stdin and no extra environment, when shows is true, and no call when it is false.
func retroCheckCalls(t *testing.T, name string, calls []iface.GitCall, dir, ref, path string, shows bool) {
	t.Helper()
	if !shows {
		if len(calls) != 0 {
			t.Errorf("case %s ran git %v; want no git", name, calls)
		}
		return
	}
	want := iface.GitCall{Dir: dir, Bound: gitBound, Args: []string{"show", ref + ":" + path}}
	if len(calls) != 1 || calls[0].Dir != want.Dir || calls[0].Bound != want.Bound || calls[0].Stdin != "" ||
		calls[0].Env != nil || !slices.Equal(calls[0].Args, want.Args) {
		t.Errorf("case %s ran git %+v; want one call %+v", name, calls, want)
	}
}

// retroCutCases checks a show that gives no answer, which no recorded case can: one cut at gitBound
// gives the cut line, not "no <path> at <ref>", even when it left a done retro's text on its stdout,
// and one whose git could not start fails as a failed show. It goes red when a cut show reads as the
// file missing, or its partial output is read.
func retroCutCases(t *testing.T, f *retroFixture) {
	const ref = "HEAD"
	for _, tc := range []struct {
		name   string
		result iface.GitResult
		err    error
		want   string
	}{
		{"cut at gitBound", iface.GitResult{Code: -9, Stdout: retroGood, TimedOut: true}, nil,
			"git show HEAD:board/retros/v1.3.0.md gave no answer within 30 s"},
		{"git could not start", iface.GitResult{}, errors.New("exec: git: not found"),
			"no board/retros/v1.3.0.md at HEAD"},
	} {
		var calls []iface.GitCall
		d := retroDeps(f, "", retroCallRepo{calls: &calls, next: func(iface.GitCall) (iface.GitResult, error) { return tc.result, tc.err }})
		got, done := d.RetroDone(ref, "1.3.0", "1.2.0")
		if got != tc.want || done {
			t.Errorf("%s: got %q done %v, want %q done false", tc.name, got, done, tc.want)
		}
		retroCheckCalls(t, tc.name, calls, f.proj, ref, retroFile, true)
	}
}
