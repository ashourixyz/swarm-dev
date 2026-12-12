package leadagents

// unsent.go is wait --lead's unsent brief: line, from unsent_lines in bin/lib/lifecycle.sh. When
// resend_pass's Enter did not send an agent's brief, unsent_marker writes .swarm/briefs/<stem>.unsent,
// its first line `<agent> <pane> <role>`. cmd/swarm/no_agent.go runs it, as the binary's _unsent-lines.

import (
	"path/filepath"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The roles a marker names, and the stems and suffix the rule reads.
const (
	unsentBuilder   = "builder"
	unsentReview    = "review"
	unsentConductor = "conductor"
	unsentSuffix    = ".unsent"
	unsentReviewOf  = "review-"
	unsentConduct   = "conduct-"
	// unsentBacklog is the backlog's conductor's stem, which names no epic.
	unsentBacklog = "conduct-backlog"
	unsentReady   = "ready"
)

// UnsentDeps is what UnsentLines reads.
type UnsentDeps struct {
	Store      iface.Store
	ProjectDir string
	Board      string // the board folder; a story is <Board>/stories/<slug>.md
	AgentsOK   bool   // LEAD_AGENTS_OK: the poll read herdr's agent list
	// Status is "$(fm <story> status)": the story's status, "" when it cannot be read.
	Status func(story string) string
	// NoAgentExit is "$(no_agent_exit <slug>)": the exit a no-agent: line gives a ready story.
	NoAgentExit func(slug string) string
	// StoryPRs is story_prs: the story's prs: URLs, space-separated.
	StoryPRs func(story string) string
}

// UnsentLines gives one line for each marker, in the markers' order, only while the poll has herdr's
// list:
//
//	unsent brief: <stem>, exit: <exit>
//
// The exit starts the agent again, or keeps a builder whose story is not ready. A ready story's
// builder has its pane closed with herdr, since swarm.sh close would count a failed build and clear
// the worktree restart needs, then no_agent_exit's exit. A builder whose story file is gone has its
// pane closed alone. Any other builder (a story in review, its findings left in the box) is told a
// nudge once a wait on it returns. A review agent gets swarm.sh close, then review-agent for each of
// its story's PRs. A conductor gets swarm.sh close, then conduct; the backlog's conductor is closed
// by its agent name, since conduct-backlog names no epic. A marker whose first line has no newline,
// or that cannot be read, or that names another role, gives nothing.
func UnsentLines(d UnsentDeps) []string {
	if !d.AgentsOK {
		return nil
	}
	markers, _ := d.Store.Glob(d.ProjectDir+"/.swarm/briefs", "*"+unsentSuffix) // the only error is a bad pattern
	var lines []string
	for _, m := range markers {
		if !d.Store.IsFile(m) {
			continue
		}
		data, err := d.Store.ReadFile(m)
		if err != nil {
			continue
		}
		first, _, ok := strings.Cut(string(data), "\n")
		if !ok {
			continue
		}
		v := restackFields(first, 3)
		stem := strings.TrimSuffix(filepath.Base(m), unsentSuffix)
		out, ok := unsentExit(d, stem, v[0], v[1], v[2])
		if ok {
			lines = append(lines, "unsent brief: "+stem+", exit: "+out)
		}
	}
	return lines
}

// unsentExit is the exit for one marker's role, and false for a role the rule does not know.
func unsentExit(d UnsentDeps, stem, agent, pane, role string) (string, bool) {
	switch role {
	case unsentBuilder:
		story := d.Board + "/stories/" + stem + ".md"
		switch {
		case !d.Store.IsFile(story):
			return "herdr pane close " + pane, true
		case d.Status(story) == unsentReady:
			return "herdr pane close " + pane + " then " + d.NoAgentExit(stem), true
		}
		return "swarm.sh wait --idle " + stem + " && swarm.sh tell " + stem +
			" nudge <a file asking it to act on the brief in its input box>", true
	case unsentReview:
		slug := strings.TrimPrefix(stem, unsentReviewOf)
		story := d.Board + "/stories/" + slug + ".md"
		var starts []string
		if d.Store.IsFile(story) {
			for _, u := range strings.FieldsFunc(d.StoryPRs(story), unsentSpace) {
				starts = append(starts, "swarm.sh review-agent "+slug+" "+u)
			}
		}
		if len(starts) == 0 {
			starts = []string{"swarm.sh review-agent " + slug + " <PR URL>"}
		}
		return "swarm.sh close " + stem + " then " + strings.Join(starts, ", then "), true
	case unsentConductor:
		if stem == unsentBacklog {
			return "swarm.sh close " + agent + " then swarm.sh conduct --backlog", true
		}
		return "swarm.sh close " + stem + " then swarm.sh conduct " + strings.TrimPrefix(stem, unsentConduct), true
	}
	return "", false
}

// unsentSpace is the default IFS's word splitting of an unquoted $( ): a space, a tab or a newline.
func unsentSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }
