// Package conduct holds a conductor's start rules, moved from bin/lib/build.sh's start_conductor. EpicEnv
// is epic_env: the env: names a conductor takes for the builders it may start.
package conduct

import (
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/graph"
)

// The board's words EpicEnv reads.
const (
	envStories = "stories"
	envEpic    = "epic"
	envStatus  = "status"
	envKind    = "kind"
)

// envOpen are the statuses of a story a builder may still get: ready, blocked, and review, whose PR may
// close unmerged and send it back to ready.
var envOpen = []string{"ready", "blocked", "review"}

// EpicEnv is epic_env <epic>: the env: names of the stories on r's board (graph.BoardFiles, in its
// order) whose epic: is epic (empty: the stories with no epic), whose status: is open (envOpen) and
// whose kind: is one an agent builds: empty, which counts as code, or one of kinds (AGENT_KINDS); lead
// and any other kind stay with the lead. epic, status and kind are read as fm reads them (r's FM, the
// board state first), in that order, each only when the one before it kept the story. check gives a
// story's names or its refusal (story_env). The names are joined as bash joined them: each after a
// space, the first space cut. The first refusal is the error, and so is a read that fails, naming the
// file: a story skipped for it would leave its builder refused later with a restart that skips it again.
func EpicEnv(r frontmatter.Reader, kinds []string, epic string, check func(story string) (string, error)) (string, error) {
	stories, _ := graph.BoardFiles(r.Store, r.Board, envStories) // bash's board read a glob that failed as no stories
	var out strings.Builder
	for _, s := range stories {
		takes, err := envTakes(r, kinds, epic, s)
		if err != nil {
			return "", err
		}
		if !takes {
			continue
		}
		names, err := check(s)
		if err != nil {
			return "", err
		}
		out.WriteString(" " + names)
	}
	return strings.TrimPrefix(out.String(), " "), nil
}

// envTakes says whether EpicEnv counts story: its epic:, then its status:, then its kind:.
func envTakes(r frontmatter.Reader, kinds []string, epic, story string) (bool, error) {
	if v, err := envValue(r, story, envEpic); err != nil || v != epic {
		return false, err
	}
	if v, err := envValue(r, story, envStatus); err != nil || !slices.Contains(envOpen, v) {
		return false, err
	}
	v, err := envValue(r, story, envKind)
	return err == nil && (v == "" || slices.Contains(kinds, v)), err
}

// envValue is "$(fm <story> <key>)": FM's value, its trailing newlines cut.
func envValue(r frontmatter.Reader, story, key string) (string, error) {
	v, _, err := r.FM(story, key)
	return strings.TrimRight(string(v), "\n"), err
}
