// Package dataset is bin/lib/dataset.py's rules in Go: what `swarm.sh dataset` reads for each merged
// story and the record it writes. Nothing runs it yet; dataset.py still writes .swarm/dataset.jsonl.
package dataset

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// GitSeconds bounds each git call Git makes, other than the fetch, which report.Git bounds itself.
// dataset.py's git calls have no bound; here a git still running after GitSeconds is stopped and
// answers as a failing git does.
const GitSeconds = 60

// The default branches DefaultRef chooses between.
const (
	originHead = "origin/HEAD"
	localHead  = "HEAD"
)

// The subjects DiffOf matches a PR's commit by, when gh's merge commit is not on the branch.
const (
	squashSubject = "(#%s)"                   // the end of a squash's subject
	mergeSubject  = "Merge pull request #%s " // the start of a merge commit's subject
)

// cutHeadline ends a commit headline gh cut short.
const cutHeadline = "…"

// numstatFields is the number of tab-separated fields in a line of git diff --numstat.
const numstatFields = 3

// Diff is a PR's size on its repo's default branch: the lines added and deleted, and the files.
// Known is false where dataset.py gives (None, None): git could not find the commit or diff it.
type Diff struct {
	Lines int
	Files int
	Known bool
}

// Git reads the board's and each repo's git history, as dataset.py's git, default_ref, fetch, planned
// and diff_of do. One value fetches each repo top once, as dataset.py's fetched set does for a run.
// It is not safe for concurrent use.
type Git struct {
	repo    iface.Repo
	store   iface.Store
	fetcher *report.Git
	stderr  io.Writer
	fetched map[string]bool
}

// NewGit gives a Git that runs git through repo, reads the board's files through store and writes
// its warnings to stderr.
func NewGit(repo iface.Repo, store iface.Store, stderr io.Writer) *Git {
	return &Git{repo: repo, store: store, fetcher: report.NewGit(repo), stderr: stderr, fetched: map[string]bool{}}
}

// Git is dataset.py's git: git -C dir <args>'s stdout, or "" when git fails or runs past GitSeconds.
// Its output reads as subprocess's text=True reads it (pytext.Strict), so output that is not UTF-8
// is an error, as it is a traceback in the Python. The error is also for a git that could not start.
func (g *Git) Git(dir string, args ...string) (string, error) {
	out, ok, err := g.gitRun(dir, args...)
	if err != nil || !ok {
		return "", err
	}
	return out, nil
}

// gitRun runs git -C dir <args>, bounded by GitSeconds, and gives its stdout and whether it exited 0
// in time.
func (g *Git) gitRun(dir string, args ...string) (string, bool, error) {
	got, err := g.repo.Run(iface.GitCall{Dir: dir, Bound: GitSeconds * time.Second, Args: args})
	if err != nil {
		return "", false, err
	}
	if got.TimedOut {
		return "", false, nil
	}
	out, err := pytext.Strict([]byte(got.Stdout))
	if err != nil {
		return "", false, err
	}
	if _, err := pytext.Strict([]byte(got.Stderr)); err != nil {
		return "", false, err
	}
	return out, got.Code == 0, nil
}

// DefaultRef is dataset.py's default_ref: origin/HEAD when dir's git knows it, else HEAD.
func (g *Git) DefaultRef(dir string) (string, error) {
	out, err := g.Git(dir, "rev-parse", "-q", "--verify", originHead)
	if err != nil {
		return "", err
	}
	if out != "" {
		return originHead, nil
	}
	return localHead, nil
}

// Fetch is dataset.py's fetch: git fetch origin through report.Git.GitFetch, once per repo top (dir's
// git top level, or dir when git gives none, with its symlinks resolved). A fetch that fails leaves
// the history as it was, and writes a line naming the top to stderr.
func (g *Git) Fetch(dir string) error {
	top, err := g.gitTop(dir)
	if err != nil {
		return err
	}
	if g.fetched[top] {
		return nil
	}
	g.fetched[top] = true
	failed, err := g.fetcher.GitFetch(top, "origin")
	if err != nil {
		return err
	}
	if failed != "" {
		_, _ = fmt.Fprintf(g.stderr, "dataset: git fetch origin failed in %s, so its origin/HEAD may be stale\n", top)
	}
	return nil
}

// gitTop is os.path.realpath(git(dir, "rev-parse", "--show-toplevel").strip() or dir).
func (g *Git) gitTop(dir string) (string, error) {
	out, err := g.Git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	top := strings.TrimFunc(out, gitPySpace)
	if top == "" {
		top = dir
	}
	return g.gitRealPath(top), nil
}

// gitRealPath is path with its symlinks resolved, as os.path.realpath gives it for a folder that
// exists. For a path the store cannot resolve (one that is missing, say) it is the path cleaned,
// where os.path.realpath would resolve the part that exists.
func (g *Git) gitRealPath(path string) string {
	if real, err := g.store.RealPath(path); err == nil {
		return real
	}
	return filepath.Clean(path)
}

// Planned is dataset.py's planned: the story <board>/stories/<slug>.md as the board PR merged it.
// That is the file as the oldest commit on the board's default branch that added it holds it, after
// a fetch, counting first parents only, so a merged PR counts as its merge. With no such commit it is
// the board's file now, read as open(errors="replace") reads it, or "" when there is none.
func (g *Git) Planned(board, slug string) (string, error) {
	if err := g.Fetch(board); err != nil {
		return "", err
	}
	ref, err := g.DefaultRef(board)
	if err != nil {
		return "", err
	}
	story := "stories/" + slug + ".md"
	out, err := g.Git(board, "log", ref, "--first-parent", "--diff-merges=first-parent", "--diff-filter=A",
		"--no-patch", "--format=%H", "--", story)
	if err != nil {
		return "", err
	}
	if added := strings.FieldsFunc(out, gitPySpace); len(added) > 0 {
		return g.Git(board, "show", added[len(added)-1]+":./"+story)
	}
	path := gitPyJoin(board, story)
	if _, err := g.store.Stat(path); err != nil {
		return "", nil
	}
	data, err := g.store.ReadFile(path)
	if err != nil {
		return "", err
	}
	return pytext.Text(data, pytext.DecodeReplace), nil
}

// gitPyJoin is os.path.join(dir, rel) for a rel that is not absolute.
func gitPyJoin(dir, rel string) string {
	if dir == "" || strings.HasSuffix(dir, "/") {
		return dir + rel
	}
	return dir + "/" + rel
}

// gitCommit is one line of DiffOf's log: a commit's sha, subject and parents.
type gitCommit struct {
	sha, subject, parents string
}

// DiffOf is dataset.py's diff_of: the size of PR pr of the story slug in repo, on repo's default
// branch after a fetch. The commit is gh's merge commit mergeSHA. When that is not on the branch, it
// is the newest commit whose subject ends with a squash's `(#N)` or starts with `Merge pull request
// #N `. A rebase, a commit with one parent whose last len(heads) first-parent commits have the PR's
// commit headlines as their first lines, in order, is diffed against the commit before them. gh cuts
// a long headline and ends it with …, which matches any first line it starts. Any other commit, a
// squash or a merge, is diffed against its first parent. The board's own files the PR changes, the
// story and its epic (when epic is not ""), are not counted. Diff.Known is false when git cannot find
// the commit or diff it, in a shallow clone say.
func (g *Git) DiffOf(repo, board, slug, epic, pr, mergeSHA string, heads []string) (Diff, error) {
	if err := g.Fetch(repo); err != nil {
		return Diff{}, err
	}
	hit, found, err := g.gitFind(repo, pr, mergeSHA)
	if err != nil || !found {
		return Diff{}, err
	}
	rebased, err := g.gitRebased(repo, hit, mergeSHA, heads)
	if err != nil {
		return Diff{}, err
	}
	own, err := g.gitOwn(repo, board, slug, epic)
	if err != nil {
		return Diff{}, err
	}
	base := hit.sha + "^"
	if rebased {
		base = hit.sha + "~" + strconv.Itoa(len(heads))
	}
	out, ok, err := g.gitRun(repo, "diff", "--numstat", "--no-renames", base, hit.sha)
	if err != nil || !ok {
		return Diff{}, err
	}
	return gitNumstat(out, own), nil
}

// gitFind is the commit DiffOf measures, from the first-parent log of repo's default branch: the one
// whose sha is mergeSHA, else the newest whose subject is the PR's squash or merge.
func (g *Git) gitFind(repo, pr, mergeSHA string) (gitCommit, bool, error) {
	ref, err := g.DefaultRef(repo)
	if err != nil {
		return gitCommit{}, false, err
	}
	out, err := g.Git(repo, "log", ref, "--first-parent", "--format=%H%x00%s%x00%P")
	if err != nil {
		return gitCommit{}, false, err
	}
	var log []gitCommit
	for _, line := range gitPyLines(out) {
		f := append(strings.Split(line, "\x00"), "", "")
		log = append(log, gitCommit{sha: f[0], subject: f[1], parents: f[2]})
	}
	if mergeSHA != "" {
		for _, c := range log {
			if c.sha == mergeSHA {
				return c, true, nil
			}
		}
	}
	key := report.PRKey(pr)
	n := key[strings.LastIndex(key, "#")+1:]
	for _, c := range log {
		if strings.HasSuffix(c.subject, fmt.Sprintf(squashSubject, n)) || strings.HasPrefix(c.subject, fmt.Sprintf(mergeSubject, n)) {
			return c, true, nil
		}
	}
	return gitCommit{}, false, nil
}

// gitRebased reports whether hit is a rebase of the PR whose commit headlines are heads: more than one
// headline, one parent, and hit is gh's merge commit, whose last len(heads) first-parent commits have
// heads as their first lines, oldest first. A headline gh cut, ending with …, matches a first line it
// starts. Each first line is the commit message's own, as gh's headline is: %s would join a subject
// that runs over two lines, so a tab in it reads as a space, as gh's tab-separated list gives it.
func (g *Git) gitRebased(repo string, hit gitCommit, mergeSHA string, heads []string) (bool, error) {
	if hit.sha != mergeSHA {
		return false, nil
	}
	out, err := g.Git(repo, "log", "--first-parent", "-"+strconv.Itoa(len(heads)), "--format=%B%x00", hit.sha)
	if err != nil {
		return false, err
	}
	bodies := strings.Split(out, "\x00")
	bodies = bodies[:len(bodies)-1]
	if len(heads) <= 1 || len(strings.FieldsFunc(hit.parents, gitPySpace)) != 1 || len(bodies) != len(heads) {
		return false, nil
	}
	for i, h := range heads {
		first, _, _ := strings.Cut(strings.TrimLeft(bodies[len(bodies)-1-i], "\n"), "\n")
		first = strings.ReplaceAll(first, "\t", " ")
		if first != h && !(strings.HasSuffix(h, cutHeadline) && strings.HasPrefix(first, strings.TrimSuffix(h, cutHeadline))) {
			return false, nil
		}
	}
	return true, nil
}

// gitOwn is the board's own files of the story slug, by their paths from repo's top: its story, and
// its epic when epic is not "".
func (g *Git) gitOwn(repo, board, slug, epic string) (map[string]bool, error) {
	top, err := g.gitTop(repo)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(top, g.gitRealPath(board))
	if err != nil {
		return nil, err
	}
	own := map[string]bool{filepath.Join(rel, "stories", slug+".md"): true}
	if epic != "" {
		own[filepath.Join(rel, "epics", epic+".md")] = true
	}
	return own, nil
}

// gitNumstat is the size git diff --numstat gives in out, leaving out the files in own. A binary
// file, whose counts are -, counts as a file and adds no lines.
func gitNumstat(out string, own map[string]bool) Diff {
	d := Diff{Known: true}
	for _, line := range gitPyLines(out) {
		f := strings.Split(line, "\t")
		if len(f) != numstatFields || own[filepath.Clean(f[2])] {
			continue
		}
		d.Files++
		added, addErr := gitDigits(f[0])
		deleted, delErr := gitDigits(f[1])
		if addErr == nil && delErr == nil {
			d.Lines += added + deleted
		}
	}
	return d
}

// gitDigits is s as a whole number when s is ASCII digits alone, as numstat writes a count.
func gitDigits(s string) (int, error) {
	if s == "" || strings.TrimLeft(s, "0123456789") != "" {
		return 0, strconv.ErrSyntax
	}
	return strconv.Atoi(s)
}

// gitPySpace reports whether Python's str.isspace holds for r: Go's unicode.IsSpace, and the
// information separators U+001C to U+001F.
func gitPySpace(r rune) bool {
	return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f'
}

// gitPyLines is s split as Python's str.splitlines splits it, with no line ends kept. s has been
// through text mode's newline translation, so it holds no \r.
func gitPyLines(s string) []string {
	var lines []string
	start := 0
	for i, r := range s {
		switch r {
		case '\n', '\v', '\f', '\x1c', '\x1d', '\x1e', '\u0085', '\u2028', '\u2029':
			lines = append(lines, s[start:i])
			start = i + len(string(r))
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
