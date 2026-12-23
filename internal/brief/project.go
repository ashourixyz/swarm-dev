package brief

import (
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// projectRulesName is ProjectRules' name in _rule's table. bash's project_rules (bin/lib/build.sh)
// runs `_rule project-rules <brief path>` for story_brief and the codex fallback's brief;
// ReviewBrief and ConductBrief call ProjectRules in process.
const projectRulesName = "project-rules"

// projectLesson matches a line the project tags for every builder's brief, as project_rules' grep -E read
// it: an HTML comment `<!-- lesson: <kind> -->` anywhere in the line.
var projectLesson = regexp.MustCompile(`<!--[[:space:]]*lesson:[[:space:]]*[a-z0-9-]+[[:space:]]*-->`)

// projectLessonFiles are the project's files whose lesson lines a brief carries, in the order it reads
// them: the files the removed lessons_file could name.
var projectLessonFiles = []string{"AGENTS.md", "CLAUDE.md", ".claude/CLAUDE.md"}

func init() {
	registryAdd(projectRulesName, Rule{Args: "<brief path>", Arity: 1, Text: func(in Input, args []string) (string, string) {
		return ProjectRules(in.Store, in.Home, in.Project, args[0])
	}})
}

// ProjectRules is what a brief carries of the rules, as bash's project_rules printed it: swarm-dev's own
// rules.md at the plugin's root <home>, then the project's brief at <briefPath>, each with a newline
// after it, as a brief may lack its final one, then each line of the project's AGENTS.md, CLAUDE.md and
// .claude/CLAUDE.md that holds a lesson tag (projectLesson), each once, in the order first read, as
// when CLAUDE.md links to AGENTS.md. A builder in another repo's worktree never reads those files.
// A rules.md that is no regular file leaves its text out, and warn says so; a brief that is none, and
// a lesson file that cannot be read, are left out as they are. A file that is there but cannot be read
// keeps its newline, and warn names it, as cat said so.
func ProjectRules(store iface.Store, home, project, briefPath string) (text, warn string) {
	var b, w strings.Builder
	rules := home + "/rules.md"
	if store.IsFile(rules) {
		projectCat(store, rules, &b, &w)
	} else {
		w.WriteString("swarm: " + rules + " is missing, so this brief carries none of swarm-dev's rules\n")
	}
	if store.IsFile(briefPath) {
		projectCat(store, briefPath, &b, &w)
	}
	seen := map[string]bool{}
	for _, f := range projectLessonFiles {
		data, err := store.ReadFile(project + "/" + f)
		if err != nil || len(data) == 0 {
			continue
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(string(data), "\n"), "\n") {
			if seen[line] || !projectLesson.MatchString(line) {
				continue
			}
			seen[line] = true
			b.WriteString(line + "\n")
		}
	}
	return b.String(), w.String()
}

// projectCat writes path's bytes and a newline to b, as `cat <path>; echo` did, and on a failed read
// the newline alone, with a line naming the error to w.
func projectCat(store iface.Store, path string, b, w *strings.Builder) {
	data, err := store.ReadFile(path)
	if err != nil {
		w.WriteString("swarm: could not read " + path + ": " + err.Error() + "\n")
	}
	b.Write(data)
	b.WriteByte('\n')
}
