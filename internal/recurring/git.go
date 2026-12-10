// This file holds recurring.py's git half: the board's log, the commits that add or delete a story,
// and the check story CheckStory finds for a kind. It also holds the board log that flow's holds section
// (internal/sections/flow_holds.go) and its idle_slots section (internal/idleslots) read with their own arguments and paths, their ref, and idle_slots' one
// warning. Git runs through iface.Repo.Run.

package recurring

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pytext"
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

// BoardLog is git log over board's stories on its default branch, where merges land: origin/HEAD
// when it verifies, else HEAD, so a story branch's own commits are no merge. --first-parent dates a
// commit by the merge, and --no-renames keeps a story deleted beside a similar new one a deletion.
// It gives "" when git fails or GitSeconds cuts it short, and ErrNotUTF8 for output that is not
// UTF-8. A cut origin/HEAD check counts as no origin/HEAD. The error is also the repo's, for a git
// that could not start. Unlike BoardRef, it reads HEAD even when HEAD does not verify, as
// recurring.py does.
func BoardLog(repo iface.Repo, board string, args ...string) (string, error) {
	ref := fallbackRef
	has, err := verifies(repo, board, defaultRef)
	if err != nil {
		return "", err
	}
	if has {
		ref = defaultRef
	}
	stdout, stderr, err := BoardLogAt(repo, board, LogQuery{Ref: ref, Args: args, Paths: []string{storiesDir}})
	var failed *GitError
	isGit := errors.As(err, &failed)
	switch {
	case err != nil && !isGit:
		return "", err
	case isGit && failed.TimedOut:
		return "", nil
	case !utf8.Valid(stdout) || !utf8.Valid(stderr):
		return "", ErrNotUTF8
	case isGit:
		return "", nil
	}
	return pyNewlines(string(stdout)), nil
}

// GitError is a git run here that failed: it exited non-zero, or GitSeconds cut it short. Args are
// git's arguments after -C <board>, so Args[0] is the subcommand. Why is idle_slots' reason: the
// first line of stderr once stripped, as UTF-8 with bad bytes replaced, else "exit <code>"; for a
// cut run, which Python never has, "timed out after <GitSeconds> s".
type GitError struct {
	Args     []string
	Code     int
	Why      string
	TimedOut bool
}

func (e *GitError) Error() string {
	return "git " + e.Args[0] + " failed (" + e.Why + ")"
}

// LogQuery is one BoardLogAt: the ref to read, the arguments that go after the fixed flags (-G,
// --diff-filter, -1, -s, --format and the like, as each caller gives them) and the paths after --.
type LogQuery struct {
	Ref   string
	Args  []string
	Paths []string
}

// BoardRef is the board's default branch as flow's holds and idle_slots sections read it:
// origin/HEAD when `git rev-parse -q --verify` passes on it, else HEAD when it passes, else "" (a
// repo with no commit, or no repo). A check cut short by GitSeconds does not pass. It first runs
// `git rev-parse --git-dir`, as idle_slots' board_ref does to warn when board is no git repo: that
// check's failure comes back as a *GitError for a Warner, beside the ref, which stands either way.
// The ref checks are idle_slots' quiet calls, so their failures come back as no ref and never as an
// error. Any other error is the repo's, for a git that could not start, and then the ref is "".
func BoardRef(repo iface.Repo, board string) (string, error) {
	gitDir := []string{"rev-parse", "--git-dir"}
	got, err := run(repo, board, gitDir)
	if err != nil {
		return "", err
	}
	var noRepo error
	if failed := failure(gitDir, got); failed != nil {
		noRepo = failed
	}
	for _, ref := range []string{defaultRef, fallbackRef} {
		has, err := verifies(repo, board, ref)
		if err != nil {
			return "", err
		}
		if has {
			return ref, noRepo
		}
	}
	return "", noRepo
}

// BoardLogAt is `git log <ref> --first-parent --diff-merges=first-parent --no-renames <args> --
// <paths>` in board: git's stdout and stderr as bytes, unchanged, for the caller to decode as its
// Python does (holds as text=True, through pytext.Strict; idle_slots with bad bytes replaced,
// through pytext.Text and pytext.DecodeReplace). A git that fails, or that GitSeconds cuts short,
// gives a *GitError beside what it printed. Any other error is the repo's, for a git that could not
// start. It runs git for any ref, "" too, so a caller whose BoardRef is none must not call it: both
// Pythons run no git then.
func BoardLogAt(repo iface.Repo, board string, q LogQuery) (stdout, stderr []byte, err error) {
	args := append([]string{"log", q.Ref, "--first-parent", "--diff-merges=first-parent", "--no-renames"}, q.Args...)
	args = append(append(args, "--"), q.Paths...)
	got, err := run(repo, board, args)
	if err != nil {
		return nil, nil, err
	}
	if failed := failure(args, got); failed != nil {
		return []byte(got.Stdout), []byte(got.Stderr), failed
	}
	return []byte(got.Stdout), []byte(got.Stderr), nil
}

// Warner is flow's idle_slots section's one warning on stderr. The first *GitError handed to Warn writes
// "warning: idle_slots: git <subcommand> in <Board> failed (<why>): what it reads is left out" to
// Out; every later one writes nothing. A nil error, and any error that is not a *GitError (a git
// that could not start, which the caller fails on), write nothing and use up no warning. Failures of
// idle_slots' quiet calls, BoardRef's ref checks, never reach it. A failed write to Out is dropped.
type Warner struct {
	Out    io.Writer
	Board  string
	warned bool
}

// Warn writes the warning for err when it is the first *GitError handed to w.
func (w *Warner) Warn(err error) {
	var failed *GitError
	if w.warned || !errors.As(err, &failed) || failed == nil {
		return
	}
	w.warned = true
	_, _ = fmt.Fprintf(w.Out, "warning: idle_slots: git %s in %s failed (%s): what it reads is left out\n", failed.Args[0], w.Board, failed.Why)
}

// run runs git with args in board, bounded by GitSeconds. The error is the repo's.
func run(repo iface.Repo, board string, args []string) (iface.GitResult, error) {
	return repo.Run(iface.GitCall{Dir: board, Bound: gitBound, Args: args})
}

// verifies reports whether `git rev-parse -q --verify <ref>` passes in board within GitSeconds.
func verifies(repo iface.Repo, board, ref string) (bool, error) {
	args := []string{"rev-parse", "-q", "--verify", ref}
	got, err := run(repo, board, args)
	return err == nil && failure(args, got) == nil, err
}

// failure is the *GitError for a run that exited non-zero or was cut short, else nil.
func failure(args []string, got iface.GitResult) *GitError {
	switch {
	case got.TimedOut:
		return &GitError{Args: args, Code: got.Code, Why: fmt.Sprintf("timed out after %d s", GitSeconds), TimedOut: true}
	case got.Code != 0:
		return &GitError{Args: args, Code: got.Code, Why: gitWhy(got.Code, got.Stderr)}
	}
	return nil
}

// gitWhy is idle_slots' reason for a failed git: (stderr.strip().splitlines() or ["exit N"])[0],
// with stderr read as UTF-8 with bad bytes replaced and newlines as text mode reads them.
func gitWhy(code int, stderr string) string {
	text := strings.TrimFunc(pytext.Text([]byte(stderr), pytext.DecodeReplace), isPySpace)
	if i := strings.IndexFunc(text, isPyLineBreak); i >= 0 {
		text = text[:i]
	}
	if text == "" {
		return fmt.Sprintf("exit %d", code)
	}
	return text
}

// isPySpace reports whether Python's str.isspace takes r as whitespace: Go's unicode.IsSpace and
// the four separators 0x1c to 0x1f.
func isPySpace(r rune) bool {
	return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f
}

// isPyLineBreak reports whether Python's str.splitlines ends a line at r. Text mode has already
// made each \r a \n.
func isPyLineBreak(r rune) bool {
	return strings.ContainsRune("\n\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029", r)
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
	day, err := time.Parse(time.DateOnly, commits[0].Format)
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
