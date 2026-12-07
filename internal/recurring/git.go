// Package recurring holds bin/lib/recurring.py's rules as Go: the kinds of finding fixed on many
// distinct PRs in a window of days, and the check story that merged for each. Nothing runs it yet;
// recurring.py stays the copy outcomes and retro use until they switch to the binary.
package recurring

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// GitSeconds is how long each git call here may run before it is killed. recurring.py's calls have
// no bound; Repo.Run needs one. A git it cuts short counts as a git that failed.
const GitSeconds = 60

const (
	defaultRef  = "origin/HEAD" // the board's default branch, where merges land
	fallbackRef = "HEAD"        // the ref when there is no origin/HEAD, as board.sh's history_ref
	storiesDir  = "stories/"    // the board's story folder, the one path the log reads
	commitMark  = "\x01"        // what begins each commit in BoardCommits' format
	pathEnd     = "\x00"        // what ends the format and each path under git log -z
	dayLayout   = "2006-01-02"  // git's %cs, as Python's date.fromisoformat reads it
	gitBound    = GitSeconds * time.Second
)

// kindPattern is the form a kind must have to go into git's -G pattern.
var kindPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// ErrNotUTF8 is the error for git log output that is not UTF-8, where recurring.py's text-mode run
// raises UnicodeDecodeError.
var ErrNotUTF8 = errors.New("git's output is not UTF-8")

// Commit is one commit BoardCommits lists: the text its format printed, and the story paths it
// names, from the repo root.
type Commit struct {
	Format string
	Paths  []string
}

// Check is the check story CheckStory found: its slug and the day a merge deleted it.
type Check struct {
	Slug string
	Day  time.Time
}

// BoardLog is git log over board's stories on its default branch, where merges land: origin/HEAD
// when it verifies, else HEAD, so a story branch's own commits are no merge. --first-parent dates a
// commit by the merge, and --no-renames keeps a story deleted beside a similar new one a deletion.
// It gives "" when git fails or GitSeconds cuts it short, and ErrNotUTF8 for output that is not
// UTF-8. A cut origin/HEAD check counts as no origin/HEAD. The error is also the repo's, for a git
// that could not start.
func BoardLog(repo iface.Repo, board string, args ...string) (string, error) {
	ref := fallbackRef
	has, err := repo.Run(iface.GitCall{Dir: board, Bound: gitBound, Args: []string{"rev-parse", "-q", "--verify", defaultRef}})
	if err != nil {
		return "", err
	}
	if has.Code == 0 && !has.TimedOut {
		ref = defaultRef
	}
	logArgs := append([]string{"log", ref, "--first-parent", "--diff-merges=first-parent", "--no-renames"}, args...)
	got, err := repo.Run(iface.GitCall{Dir: board, Bound: gitBound, Args: append(logArgs, "--", storiesDir)})
	if err != nil || got.TimedOut {
		return "", err
	}
	if !utf8.ValidString(got.Stdout) || !utf8.ValidString(got.Stderr) {
		return "", ErrNotUTF8
	}
	if got.Code != 0 {
		return "", nil
	}
	return pyNewlines(got.Stdout), nil
}

// BoardCommits is board's commits that add or delete a story file, newest first. Each commit prints
// as "\x01<format>\0" and then its paths (from the repo root, any characters), each ending "\0".
// args gives the format and filters; its errors are BoardLog's.
func BoardCommits(repo iface.Repo, board string, args ...string) ([]Commit, error) {
	log, err := BoardLog(repo, board, append([]string{"-z", "--name-only"}, args...)...)
	if err != nil {
		return nil, err
	}
	var commits []Commit
	for _, text := range strings.Split(log, commitMark)[1:] {
		parts := strings.Split(text, pathEnd)
		commit := Commit{Format: parts[0], Paths: []string{}}
		for _, p := range parts[1:] {
			if strings.Trim(p, "\n") != "" {
				commit.Paths = append(commit.Paths, strings.TrimLeft(p, "\n"))
			}
		}
		commits = append(commits, commit)
	}
	return commits, nil
}

// CheckStory is the newest story with `checks: <kind>` that a merge deleted from board, where
// story_text finds a merged story. ok is false when git has none, or when kind is not a slug, since
// it goes into git's -G pattern. Without --pickaxe-all, -G lists only the files whose removed lines
// name the kind, so a story deleted beside it is never taken for it. The error is BoardCommits', or
// one for a day git printed that is not YYYY-MM-DD.
func CheckStory(repo iface.Repo, board, kind string) (check Check, ok bool, err error) {
	if !kindPattern.MatchString(kind) {
		return Check{}, false, nil
	}
	commits, err := BoardCommits(repo, board, "--diff-filter=D", "--format=%x01%cs", "-G", "^checks: *"+kind+" *$")
	if err != nil || len(commits) == 0 || len(commits[0].Paths) == 0 {
		return Check{}, false, err
	}
	day, err := time.Parse(dayLayout, commits[0].Format)
	if err != nil {
		return Check{}, false, err
	}
	return Check{Slug: pyStem(commits[0].Paths[0]), Day: day}, true, nil
}

// pyStem is a path's file name without its extension, as Python's
// os.path.splitext(os.path.basename(p))[0]: the extension starts at the last dot, unless only dots
// come before it, so ".md" keeps its name.
func pyStem(p string) string {
	name := p[strings.LastIndex(p, "/")+1:]
	dot := strings.LastIndex(name, ".")
	if dot > 0 && strings.TrimLeft(name[:dot], ".") != "" {
		return name[:dot]
	}
	return name
}

// pyNewlines turns CRLF and a lone CR into LF, as Python's universal newlines do.
func pyNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
