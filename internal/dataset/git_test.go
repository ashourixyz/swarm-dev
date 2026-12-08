package dataset

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/git"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// gitRecordFile holds what dataset.py gave for each case of gitCases, recorded once.
const gitRecordFile = "testdata/git.json"

// gitSetupBound bounds one git call that builds a fixture.
const gitSetupBound = 30 * time.Second

// gitFixtureDir, when set, makes TestGitFixtures build every case's fixture in that folder and write
// the cases' inputs to cases.json there, for dataset.py to be run over by hand. It is how
// testdata/git.json was recorded; the PR that added it shows the python3 run.
var gitFixtureDir = flag.String("dataset-fixtures", "", "build the git fixtures in this folder and write cases.json")

// gitEpoch is the date of a fixture's first commit; each later commit is a second on.
const gitEpoch = 1767225600 // 2026-01-01T00:00:00Z

// The story and epic every fixture's board plans, and a later edit of the epic.
const (
	gitStory     = "---\nkind: code\nepic: e\nestimate_lines: 40\n---\n\n# Build the parser\n"
	gitEpic      = "# The epic\n"
	gitEpicDone  = "# The epic\n\nDone.\n"
	gitSlug      = "s"
	gitEpicSlug  = "e"
	gitPR        = "https://github.com/o/r/pull/2"
	gitOffBranch = "0123456789abcdef0123456789abcdef01234567" // a merge commit no fixture holds
)

// gitFixture builds one case's repos under root, each commit with git's names and dates pinned so its
// sha is the one recorded.
type gitFixture struct {
	t    *testing.T
	root string
	tick int
}

// git runs git -C dir <args> with the pinned dates, and gives its stdout without its last newline.
func (f *gitFixture) git(dir string, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), gitSetupBound)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	date := fmt.Sprintf("@%d +0000", gitEpoch+f.tick)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		f.t.Fatalf("git %v in %s: %v\n%s", args, dir, err, stderr.String())
	}
	return strings.TrimSuffix(string(out), "\n")
}

// init makes the repo name under root, on branch main, and gives its path.
func (f *gitFixture) init(name string) string {
	f.t.Helper()
	dir := filepath.Join(f.root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	f.git(dir, "init", "-q", "-b", "main")
	return dir
}

// write puts text in dir's file rel.
func (f *gitFixture) write(dir, rel, text string) {
	f.t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// remove deletes dir's file rel.
func (f *gitFixture) remove(dir, rel string) {
	f.t.Helper()
	if err := os.Remove(filepath.Join(dir, rel)); err != nil {
		f.t.Fatal(err)
	}
}

// commit commits everything in dir with message msg, a second after the last commit, and gives its sha.
func (f *gitFixture) commit(dir, msg string) string {
	f.t.Helper()
	f.tick++
	f.git(dir, "add", "-A")
	f.git(dir, "commit", "-q", "-m", msg)
	return f.git(dir, "rev-parse", "HEAD")
}

// planned makes repo name with a first commit and the board PR that plans the story, with the board
// at boardRel in it ("" for the repo's top). It gives the repo and the board.
func (f *gitFixture) planned(name, boardRel string) (repo, board string) {
	repo = f.init(name)
	board = filepath.Join(repo, boardRel)
	f.write(repo, "README.md", "# R\n")
	f.commit(repo, "Start")
	f.write(board, "stories/"+gitSlug+".md", gitStory)
	f.write(board, "epics/"+gitEpicSlug+".md", gitEpic)
	f.commit(repo, "Plan the story (#1)")
	return repo, board
}

// squash adds the PR as one commit in repo with subject subject: three lines of a.txt, the story
// deleted and the epic edited, with the board at boardRel. It gives the commit's sha.
func (f *gitFixture) squash(repo, boardRel, subject string) string {
	board := filepath.Join(repo, boardRel)
	f.write(repo, "a.txt", "one\ntwo\nthree\n")
	f.remove(board, "stories/"+gitSlug+".md")
	f.write(board, "epics/"+gitEpicSlug+".md", gitEpicDone)
	return f.commit(repo, subject)
}

// rebase adds the PR to repo as one commit per message, rebased onto main: commit i adds i+1 lines
// to its own file, and the last deletes the story too. It gives the last commit's sha.
func (f *gitFixture) rebase(repo string, messages ...string) string {
	var sha string
	for i, msg := range messages {
		f.write(repo, fmt.Sprintf("part%d.txt", i), strings.Repeat("line\n", i+1))
		if i == len(messages)-1 {
			f.remove(repo, "stories/"+gitSlug+".md")
		}
		sha = f.commit(repo, msg)
	}
	return sha
}

// gitCase is one call of Planned and DiffOf, over a fixture its build makes. build gives the board,
// the repo and gh's merge commit.
type gitCase struct {
	name  string
	heads []string
	build func(f *gitFixture) (board, repo, mergeSHA string)
}

// gitCases are the fixtures the story names, one call each.
var gitCases = []gitCase{
	{
		// A squash, fetched first: the clone's origin/HEAD reaches the squash only after the fetch,
		// and its own HEAD stays behind, so only origin/HEAD finds it.
		name:  "squash",
		heads: []string{"Build the story", "Address the review"},
		build: func(f *gitFixture) (string, string, string) {
			up, _ := f.planned("up", "")
			repo := filepath.Join(f.root, "repo")
			f.git(f.root, "clone", "-q", up, repo)
			f.git(repo, "switch", "-q", "-c", "behind", "HEAD~1")
			return repo, repo, f.squash(up, "", "Build the story (#2)")
		},
	},
	{
		// A merge commit, diffed against its first parent; a binary file counts as a file with no lines.
		name:  "merge commit",
		heads: []string{"Write the code", "Delete the story"},
		build: func(f *gitFixture) (string, string, string) {
			repo, board := f.planned("repo", "")
			f.git(repo, "switch", "-q", "-c", "story/s")
			f.write(repo, "a.go", "package a\n\nfunc A() {}\n\nvar x = 1\n")
			f.write(repo, "bin.dat", "\x00\x01\x02binary")
			f.commit(repo, "Write the code")
			f.write(repo, "a.go", "package a\n\nfunc A() {}\n\nvar x = 2\n")
			f.remove(repo, "stories/"+gitSlug+".md")
			f.commit(repo, "Delete the story")
			f.git(repo, "switch", "-q", "main")
			f.write(repo, "other.txt", "other\n")
			f.commit(repo, "Other work (#3)")
			f.tick++
			f.git(repo, "merge", "-q", "--no-ff", "-m", "Merge pull request #2 from o/story/s", "story/s")
			return board, repo, f.git(repo, "rev-parse", "HEAD")
		},
	},
	{
		// The merge commit gh names is not on the branch: its `Merge pull request #2 ` subject finds it.
		name:  "merge commit off the branch",
		heads: []string{"Write the code", "Delete the story"},
		build: func(f *gitFixture) (string, string, string) {
			repo, board := f.planned("repo", "")
			f.git(repo, "switch", "-q", "-c", "story/s")
			f.write(repo, "a.go", "package a\n")
			f.remove(repo, "stories/"+gitSlug+".md")
			f.commit(repo, "Write the code")
			f.git(repo, "switch", "-q", "main")
			f.tick++
			f.git(repo, "merge", "-q", "--no-ff", "-m", "Merge pull request #2 from o/story/s", "story/s")
			f.write(repo, "later.txt", "later\n")
			f.commit(repo, "Merge pull request #20 from o/story/t")
			return board, repo, gitOffBranch
		},
	},
	{
		// A rebase of three commits, diffed against the commit before them.
		name:  "rebase of three commits",
		heads: []string{"Add the parser", "Add the tests", "Remove the story"},
		build: func(f *gitFixture) (string, string, string) {
			repo, board := f.planned("repo", "")
			return board, repo, f.rebase(repo, "Add the parser", "Add the tests", "Remove the story")
		},
	},
	{
		// gh cut the second headline and ended it with …: it still matches its commit.
		name:  "rebase whose headline gh cut",
		heads: []string{"Add the parser", "Add the tests for every rule…", "Remove the story"},
		build: func(f *gitFixture) (string, string, string) {
			repo, board := f.planned("repo", "")
			return board, repo, f.rebase(repo, "Add the parser", "Add the tests for every rule the parser has", "Remove the story")
		},
	},
	{
		// The squash gh names is not on the branch: its `(#2)` subject finds it, and not a later
		// `(#12)`, newer on the branch.
		name:  "squash off the branch",
		heads: []string{"Build the story"},
		build: func(f *gitFixture) (string, string, string) {
			repo, board := f.planned("repo", "")
			f.squash(repo, "", "Build the story (#2)")
			f.write(repo, "later.txt", "later\n")
			f.commit(repo, "Later work (#12)")
			return board, repo, gitOffBranch
		},
	},
	{
		// A subject over two lines, and a tab in a subject: gh's headline is the first line, its tab
		// a space.
		name:  "subject over two lines",
		heads: []string{"Add the parser", "Remove the story"},
		build: func(f *gitFixture) (string, string, string) {
			repo, board := f.planned("repo", "")
			return board, repo, f.rebase(repo, "Add the parser\nand its lexer\n\nThe body.", "Remove\tthe story")
		},
	},
	{
		// The board is in docs/ of the repo: docs/stories/s.md is the story, and a stories/s.md at the
		// repo's top is not.
		name:  "board in a subfolder",
		heads: []string{"Build the story"},
		build: func(f *gitFixture) (string, string, string) {
			repo, board := f.planned("repo", "docs")
			f.write(repo, "stories/"+gitSlug+".md", "not the board's\n")
			return board, repo, f.squash(repo, "docs", "Build the story (#2)")
		},
	},
	{
		// A shallow clone: no commit on its branch added the story, so Planned reads the board's file
		// now (CRLF and a byte that is not UTF-8 in it), and the squash's parent is not there to diff.
		name:  "shallow clone",
		heads: []string{"Build the story"},
		build: func(f *gitFixture) (string, string, string) {
			up, _ := f.planned("up", "")
			sha := f.squash(up, "", "Build the story (#2)")
			repo := filepath.Join(f.root, "repo")
			f.git(f.root, "clone", "-q", "--depth", "1", "file://"+up, repo)
			f.write(repo, "stories/"+gitSlug+".md", "---\r\nkind: code\r\nepic: e\r\n---\r\n\r\n# Caf\xe9\r\n")
			return repo, repo, sha
		},
	},
}

// gitPinEnv pins what git reads beyond the fixture: no global or system config (so no signing, no
// default branch, no aliases), and fixed names.
func gitPinEnv(t *testing.T) {
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "A", "GIT_AUTHOR_EMAIL": "a@example.com",
		"GIT_COMMITTER_NAME": "C", "GIT_COMMITTER_EMAIL": "c@example.com",
	} {
		t.Setenv(k, v)
	}
}

// gitRecord is what dataset.py gave for one case: the merge commit it was given, inputs.text,
// results.diff_lines and results.diff_files, and its stderr lines with the case's folder as <root>.
type gitRecord struct {
	Name     string   `json:"name"`
	MergeSHA string   `json:"merge_sha"`
	Text     string   `json:"text"`
	Lines    *int     `json:"diff_lines"`
	Files    *int     `json:"diff_files"`
	Stderr   []string `json:"stderr"`
}

// gitInput is one case's inputs as cases.json gives them to the recording run.
type gitInput struct {
	Name     string   `json:"name"`
	Root     string   `json:"root"`
	Board    string   `json:"board"`
	Repo     string   `json:"repo"`
	Slug     string   `json:"slug"`
	PR       string   `json:"pr"`
	MergeSHA string   `json:"merge_sha"`
	Heads    []string `json:"heads"`
}

// gitCounting counts the fetches a Git runs.
type gitCounting struct {
	iface.Repo
	fetches int
}

func (c *gitCounting) Run(call iface.GitCall) (iface.GitResult, error) {
	if len(call.Args) > 0 && call.Args[0] == "fetch" {
		c.fetches++
	}
	return c.Repo.Run(call)
}

// If Planned, DiffOf or the fetch drift from dataset.py's, a case's text, diff, stderr or fetch count
// stops matching what dataset.py gave over the same fixture, and this goes red. Among them, it goes
// red when DiffOf counts the story's own file, when a rebase is diffed against its first parent only,
// when a second Fetch of the same top fetches again, and when either reads HEAD before the fetch.
func TestGitAsPythonRecorded(t *testing.T) {
	gitPinEnv(t)
	raw, err := os.ReadFile(gitRecordFile)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Cases []gitRecord `json:"cases"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) != len(gitCases) {
		t.Fatalf("%s holds %d cases, want %d", gitRecordFile, len(data.Cases), len(gitCases))
	}
	for i, c := range gitCases {
		want := data.Cases[i]
		t.Run(c.name, func(t *testing.T) {
			if want.Name != c.name {
				t.Fatalf("recorded case %d is %q, want %q", i, want.Name, c.name)
			}
			gitRunCase(t, c, want)
		})
	}
}

func gitRunCase(t *testing.T, c gitCase, want gitRecord) {
	f := &gitFixture{t: t, root: t.TempDir()}
	board, repo, mergeSHA := c.build(f)
	if mergeSHA != want.MergeSHA {
		t.Fatalf("the fixture's merge commit is %s, recorded %s: its commits are not the ones recorded", mergeSHA, want.MergeSHA)
	}
	real, err := filepath.EvalSymlinks(f.root)
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	repoRuns := &gitCounting{Repo: git.Repo{}}
	g := NewGit(repoRuns, store.Files{}, &stderr)
	text, err := g.Planned(board, gitSlug)
	if err != nil {
		t.Fatal(err)
	}
	diff, err := g.DiffOf(repo, board, gitSlug, gitEpicSlug, gitPR, mergeSHA, c.heads)
	if err != nil {
		t.Fatal(err)
	}
	if text != want.Text {
		t.Errorf("Planned gave %q, want %q", text, want.Text)
	}
	if got, w := gitDiffText(diff), gitWantText(want); got != w {
		t.Errorf("DiffOf gave %s, want %s", got, w)
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n") {
		if l != "" {
			lines = append(lines, strings.ReplaceAll(l, real, "<root>"))
		}
	}
	if strings.Join(lines, "\n") != strings.Join(want.Stderr, "\n") {
		t.Errorf("stderr %q, want %q", lines, want.Stderr)
	}
	if repoRuns.fetches != 1 {
		t.Errorf("%d fetches, want 1: the board and the repo share one top", repoRuns.fetches)
	}
}

// gitDiffText is d as dataset.py's (lines, files), with None for an unknown diff.
func gitDiffText(d Diff) string {
	if !d.Known {
		return "(None, None)"
	}
	return fmt.Sprintf("(%d, %d)", d.Lines, d.Files)
}

// gitWantText is the recorded diff as gitDiffText writes one.
func gitWantText(r gitRecord) string {
	if r.Lines == nil || r.Files == nil {
		return fmt.Sprintf("(%s, %s)", gitIntText(r.Lines), gitIntText(r.Files))
	}
	return fmt.Sprintf("(%d, %d)", *r.Lines, *r.Files)
}

func gitIntText(n *int) string {
	if n == nil {
		return "None"
	}
	return fmt.Sprint(*n)
}

// TestGitFixtures builds every case's fixture under -dataset-fixtures and writes cases.json there. It
// is skipped without the flag; it is how testdata/git.json was recorded.
func TestGitFixtures(t *testing.T) {
	if *gitFixtureDir == "" {
		t.Skip("set -dataset-fixtures <dir> to build the fixtures for a recording run")
	}
	gitPinEnv(t)
	var inputs []gitInput
	for i, c := range gitCases {
		f := &gitFixture{t: t, root: filepath.Join(*gitFixtureDir, fmt.Sprintf("case%d", i))}
		board, repo, mergeSHA := c.build(f)
		inputs = append(inputs, gitInput{Name: c.name, Root: f.root, Board: board, Repo: repo, Slug: gitSlug,
			PR: gitPR, MergeSHA: mergeSHA, Heads: c.heads})
	}
	out, err := json.MarshalIndent(inputs, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(*gitFixtureDir, "cases.json"), out, 0o644); err != nil {
		t.Fatal(err)
	}
}
