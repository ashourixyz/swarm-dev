// Package storytext reads a story's text as bash's story_text read it: the story file on the board or,
// once a merge deleted it, its last version in the board's git history.
//
// outcomes, dataset, flow and the step-up brief all read a story this way: outcomes and flow call Text
// in their own process, and bash's dataset and step-up brief through the binary's _story-text entry. flow_lead_queue.py's story_text is another rule (it falls back to HEAD and
// drops bad bytes), which internal/leadqueue keeps.
package storytext

import (
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// GitSeconds bounds each of the two git runs Text makes. Bash's story_text ran git with no bound.
const GitSeconds = 30

// gitBound is GitSeconds as a duration.
const gitBound = GitSeconds * time.Second

// Result says how Text ended.
type Result int

// The ways Text ends.
const (
	// Found: the text is the board file's bytes or the version before its last deletion.
	Found Result = iota + 1
	// Absent: no file on the board, and no commit in the board's history deleted it.
	Absent
	// Failed: the board file could not be read, or a git run failed, could not start or was cut at
	// GitSeconds.
	Failed
)

// Text is slug's story text, read as bash's story_text did. A regular file at <board>/stories/<slug>.md
// (its symlinks followed) gives its bytes. Otherwise Text runs, in board,
//
//	git log --diff-filter=D -1 --format=%H -- stories/<slug>.md
//
// and, when that names a commit c, git show c^:./stories/<slug>.md, whose stdout is the text, bytes
// unchanged. No commit is Absent. The text is nil unless the Result is Found.
func Text(store iface.Store, repo iface.Repo, board, slug string) ([]byte, Result) {
	path := "stories/" + slug + ".md"
	file := board + "/" + path
	if store.IsFile(file) {
		b, err := store.ReadFile(file)
		if err != nil {
			return nil, Failed
		}
		return b, Found
	}
	log, ok := gitRun(repo, board, "log", "--diff-filter=D", "-1", "--format=%H", "--", path)
	if !ok {
		return nil, Failed
	}
	// story_text took the commit through $( ), which drops every trailing newline.
	commit := strings.TrimRight(log, "\n")
	if commit == "" {
		return nil, Absent
	}
	text, ok := gitRun(repo, board, "show", commit+"^:./"+path)
	if !ok {
		return nil, Failed
	}
	return []byte(text), Found
}

// gitRun runs git -C dir with args under gitBound, and gives its stdout and whether it exited 0 in time.
func gitRun(repo iface.Repo, dir string, args ...string) (string, bool) {
	got, err := repo.Run(iface.GitCall{Dir: dir, Bound: gitBound, Args: args})
	if err != nil || got.TimedOut || got.Code != 0 {
		return "", false
	}
	return got.Stdout, true
}
