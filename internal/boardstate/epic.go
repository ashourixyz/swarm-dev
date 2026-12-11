package boardstate

// epic.go holds the epic, worktree and report reads of bin/lib/board.sh, bin/swarm.sh and
// bin/lib/build.sh that next calls: epic_stories, epic_has_stories, epic_built (with the
// epic_story_gone it reads the history through), epic_report_stale, hld_pr_open, worktree_for and
// conductor_report. Its compare test is epic_compare_test.go.

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/graph"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// epicGitBound bounds each git run. Bash ran these with no bound; a run cut at it reads as a git that
// failed.
const epicGitBound = 60 * time.Second

// The board's folders, files and words these reads read.
const (
	epicStoriesDir   = "stories"
	epicEpicsDir     = "epics"
	epicReadme       = "README.md"
	epicSuffix       = ".md"
	epicStatus       = "status"
	epicActive       = "active"
	epicKey          = "epic"
	epicKind         = "kind"
	epicAfter        = "after"
	epicHead         = "HEAD"
	epicWorktreeTail = "-wt"
	epicBoardPR      = "_board-"
	epicReportDir    = "/.swarm/conduct-" // under the project
	epicReportTail   = ".report.md"
)

// epicHashMin is the shortest commit hash epic_story_gone takes a git log line for: ^[0-9a-f]{40,}$.
const epicHashMin = 40

// Board reads one board's epics. Graph names the board and project and runs git in the board's folder.
// stories_finished is read at most once for a Board, as bash reads it once a run (FINISHED_NOW).
type Board struct {
	Graph graph.Graph

	finishedRead bool
	finished     []string
	finishedErr  error
}

// EpicStories is `epic_stories <epic>`: the story files that count in <epic>, any status (graph's
// EpicStories).
func (b *Board) EpicStories(epic string) ([]string, error) { return b.Graph.EpicStories(epic) }

// EpicHasStories is `epic_has_stories <epic> [<slug>]`: true when a story counts in <epic>. With a
// non-empty but, a story other than the one whose file is <but>.md: story_brief's test for an epic's
// last story.
func (b *Board) EpicHasStories(epic, but string) (bool, error) {
	stories, err := b.EpicStories(epic)
	for _, s := range stories {
		if strings.TrimSuffix(s[strings.LastIndexByte(s, '/')+1:], epicSuffix) != but {
			return true, err
		}
	}
	return false, err
}

// EpicBuilt is `epic_built <epic>`: true for an active epic with no story file left on the board
// (none counts in it, and no after: lead story of it) whose stories have all left it. Either a story
// of it finished (stories_finished) and a story naming it was deleted on the board's first-parent
// history since the epic's file was last added (epicStoryGone over <added>..HEAD, for a file HEAD
// has), or a story of it was deleted and the deletion is not committed (graph's EpicDeletedHere). It
// is false on a board with no history to read (not in git, or no commit yet). A front-matter read of
// the epic's status that fails reads as no status, as bash drops its error; every other read's error
// comes back beside the answer.
func (b *Board) EpicBuilt(epic string) (bool, error) {
	var errs []error
	note := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	file := b.Graph.Reader.Board + "/" + epicEpicsDir + "/" + epic + epicSuffix
	status, _, _ := b.Graph.Reader.FM(file, epicStatus)
	if strings.TrimRight(string(status), "\n") != epicActive {
		return false, nil
	}
	if _, ok := b.git("rev-parse", "-q", "--verify", epicHead); !ok {
		return false, nil
	}
	stories, err := b.EpicStories(epic)
	note(err)
	if len(stories) > 0 {
		return false, errors.Join(errs...)
	}
	after, err := b.Graph.EpicHasAfter(epic)
	note(err)
	if after {
		return false, errors.Join(errs...)
	}
	finished := b.finishedEpics()
	note(b.finishedErr)
	if slices.Contains(finished, epic) {
		if added := b.epicAdded(epic); added != "" && b.epicStoryGone(epic, added+".."+epicHead) {
			return true, errors.Join(errs...)
		}
	}
	here, err := b.Graph.EpicDeletedHere(epic)
	note(err)
	return here, errors.Join(errs...)
}

// finishedEpics is graph's FinishedEpics, read once for the Board.
func (b *Board) finishedEpics() []string {
	if !b.finishedRead {
		b.finishedRead = true
		b.finished, b.finishedErr = b.Graph.FinishedEpics()
	}
	return b.finished
}

// epicAdded is the first-parent commit on HEAD that last added the epic's file, for a file HEAD has;
// "" for one HEAD lacks (a new file not committed yet: a finished epic's slug taken again), or a git
// that fails.
func (b *Board) epicAdded(epic string) string {
	rel := epicEpicsDir + "/" + epic + epicSuffix
	if _, ok := b.git("cat-file", "-e", epicHead+":./"+rel); !ok {
		return ""
	}
	// --no-patch: --diff-merges turns the patch on, and the hash alone is wanted.
	out, ok := b.git("log", "-1", "--first-parent", "--diff-merges=first-parent", "--no-renames", "--diff-filter=A",
		"--no-patch", "--format=%H", epicHead, "--", rel)
	if !ok {
		return ""
	}
	return strings.TrimRight(out, "\n")
}

// EpicReportStale is `epic_report_stale <epic>`: true when the epic's conductor report
// (<project>/.swarm/conduct-<epic>.report.md) is not a regular file, or a story of it was deleted
// (epicStoryGone) by a commit whose commit time is after the report's modification time, in whole
// seconds. The git log reads only the commits since it. A report whose time cannot be read is not
// stale, as bash's failed date returns 1.
func (b *Board) EpicReportStale(epic string) bool {
	report := b.Graph.Reader.ProjectDir + epicReportDir + epic + epicReportTail
	info, err := b.Graph.Reader.Store.Stat(report)
	if err != nil || !info.Mode().IsRegular() {
		return true
	}
	since := info.ModTime().Unix()
	return b.epicStoryGone(epic, "--since=@"+strconv.FormatInt(since+1, 10), epicHead)
}

// epicStoryGone is `epic_story_gone <epic> <git log arg>...`: true when a first-parent commit on the
// board's HEAD, among those args take in, deleted a story file right under the board's stories/ (a
// *.md, not README.md) whose front matter in the commit's parent names <epic> and is not an after:
// lead story of it. A git log that fails or passes its bound reads as no commit, and a file git cannot
// show is passed over.
func (b *Board) epicStoryGone(epic string, args ...string) bool {
	pre, ok := b.git("rev-parse", "--show-prefix")
	if !ok {
		return false
	}
	pre = strings.TrimRight(pre, "\n") + epicStoriesDir + "/"
	logArgs := append([]string{"log", "-z", "--first-parent", "--diff-merges=first-parent", "--no-renames",
		"--diff-filter=D", "--name-only", "--format=%H"}, args...)
	out, ok := b.git(append(logArgs, "--", epicStoriesDir+"/")...)
	if !ok {
		return false
	}
	// -z: paths unquoted, whatever their bytes; each commit's first path follows a newline. bash's
	// `read -d ''` drops a last part with no NUL after it.
	parts := strings.Split(out, "\x00")
	commit := ""
	for _, p := range parts[:len(parts)-1] {
		p = strings.TrimPrefix(p, "\n")
		if epicIsHash(p) {
			commit = p
			continue
		}
		s := strings.TrimPrefix(p, pre)
		if !strings.HasSuffix(s, epicSuffix) || strings.Contains(s, "/") || s == epicReadme {
			continue
		}
		text, ok := b.git("show", commit+"^:"+p)
		if !ok {
			continue
		}
		t := []byte(strings.TrimRight(text, "\n") + "\n")
		if b.epicText(t, epicKey) == epic && !graph.WaitsOnEpic(b.epicText(t, epicKind), b.epicText(t, epicAfter), epic) {
			return true
		}
	}
	return false
}

// epicText is `$(get_fm - <key> <<< "$text")`, with t the here-string's bytes.
func (b *Board) epicText(t []byte, key string) string {
	out, _, _ := b.Graph.Reader.GetFMText(t, key)
	return strings.TrimRight(string(out), "\n")
}

// epicIsHash is bash's [[ <s> =~ ^[0-9a-f]{40,}$ ]].
func epicIsHash(s string) bool {
	if len(s) < epicHashMin {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// git runs git in the board's folder and gives its stdout; ok is false for a git that could not start,
// exited non-zero or passed epicGitBound.
func (b *Board) git(args ...string) (string, bool) {
	res, err := b.Graph.Repo.Run(iface.GitCall{Dir: b.Graph.Reader.Board, Bound: epicGitBound, Args: args})
	if err != nil || res.TimedOut || res.Code != 0 {
		return "", false
	}
	return res.Stdout, true
}

// HLDPROpen is `hld_pr_open <hld> <plan|finish>`: true while the HLD's plan or finish board PR's
// worktree (WorktreeFor the project, _board-<kind>-<hld>) is there, a symlink followed: a local test,
// no gh.
func HLDPROpen(st iface.Store, project, hld, kind string) bool {
	_, err := st.Stat(WorktreeFor(project, epicBoardPR+kind+"-"+hld))
	return err == nil
}

// WorktreeFor is `worktree_for <repo-dir> <slug>`: where a story's worktree goes, beside its repo, in
// <repo>-wt/: `$(dirname <repo-dir>)/$(basename <repo-dir>)-wt/<slug>`, with dirname and basename as
// POSIX has them, so the path is never cleaned.
func WorktreeFor(repoDir, slug string) string {
	return epicDirname(repoDir) + "/" + epicBasename(repoDir) + epicWorktreeTail + "/" + slug
}

// ConductorReport is `conductor_report <agent>`: where a conductor writes its report as its last act,
// <project>/.swarm/conduct-<epic>.report.md, with conductEpic giving the epic a conductor's agent name
// is for (bash's conduct_epic).
func ConductorReport(project string, conductEpic func(agent string) string, agent string) string {
	return project + epicReportDir + conductEpic(agent) + epicReportTail
}

// epicDirname is POSIX dirname: p less its trailing slashes and then its last part and the slashes
// before it; "/" when nothing but slashes is left, "." when no slash was.
func epicDirname(p string) string {
	t := strings.TrimRight(p, "/")
	if t == "" {
		if p == "" {
			return "."
		}
		return "/"
	}
	i := strings.LastIndexByte(t, '/')
	if i < 0 {
		return "."
	}
	if d := strings.TrimRight(t[:i], "/"); d != "" {
		return d
	}
	return "/"
}

// epicBasename is POSIX basename: p's last part, its trailing slashes dropped; "/" for a p of slashes
// alone.
func epicBasename(p string) string {
	t := strings.TrimRight(p, "/")
	if t == "" {
		if p == "" {
			return ""
		}
		return "/"
	}
	return t[strings.LastIndexByte(t, '/')+1:]
}
