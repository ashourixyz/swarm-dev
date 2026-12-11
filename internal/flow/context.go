// Package flow is swarm.sh flow's rules in Go: Report (flow.go), which the binary's flow entry runs,
// and Context, what it builds for flow's section runner (sections.RunFlow).
package flow

import (
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/sections"
)

// The environment Context gives the runner, besides the context arguments, as bash's flow_sections set it.
const (
	contextEnvGoal             = "SWARM_GOAL"
	contextEnvStallMinutes     = "SWARM_STALL_MINUTES"
	contextEnvGHState          = "SWARM_GH_STATE"
	contextEnvBoard            = "SWARM_BOARD"
	contextEnvBacklog          = "SWARM_BACKLOG_CONDUCTOR"
	contextEnvReposDir         = "SWARM_REPOS_DIR"
	contextEnvAgentKinds       = "SWARM_AGENT_KINDS"
	contextEnvNoAgentStarts    = "SWARM_NO_AGENT_STARTS"
	contextEnvAgentNameMax     = "SWARM_AGENT_NAME_MAX"
	contextEnvFindingReviewers = "SWARM_FINDING_REVIEWERS"
	contextEnvLadder           = "SWARM_LADDER"
	contextEnvRows             = "SWARM_ROWS"
	contextEnvDeps             = "SWARM_DEPS"
	contextEnvStories          = "SWARM_STORIES"
	contextEnvRepoDirs         = "SWARM_REPO_DIRS"
	contextEnvGHCache          = "SWARM_GH_CACHE"
	contextEnvGHFresh          = "SWARM_GH_FRESH"
)

// The story lines Context reads, and how it marks a repo it cannot find.
const (
	contextDependsOn     = "depends_on:"
	contextEstimateLines = "estimate_lines:"
	contextTouches       = "touches:"
	contextRepo          = "repo:"
	contextBadRepo       = "!"
)

// contextFeatures is the features file, under the project, when SWARM_FEATURES is empty.
const contextFeatures = "/docs/features.tsv"

// Given is what Context builds from: the values bash's flow_sections took from its arguments and from
// swarm.sh's settings and constants, each as bash has it.
type Given struct {
	Rows                                      string // outcomes' rows, TSV under a header line
	Since, Until, Epic, Lead                  string
	Agents, Events, Findings                  string // the three logs' paths
	Features                                  string // SWARM_FEATURES, empty for the project's docs/features.tsv
	Project, Roles, Projects, Archive, Own    string
	Board, BacklogConductor, ReposDir, Ladder string
	AgentKinds, NoAgentStarts, AgentNameMax   string
	FindingReviewers, GHCache, GHFresh        string
	Goal, StallMinutes, GHState               string
	// Text is a story's text by its slug, "" when the board has none (bash's story_text).
	Text func(slug string) string
	// RepoDir is the folder of a story's repo by its repo: name, or why there is none (repo_dir).
	RepoDir func(name string) (string, error)
}

// Context is the runner's context, as bash's flow_sections built it: its twelve arguments, in sections.FlowKeys'
// order, and the environment it sets, in the order bash sets it. SWARM_DEPS, SWARM_STORIES and
// SWARM_REPO_DIRS hold a line for each slug of the rows after the header whose date (the first
// column) is within [Since, Until], read from that slug's text. The slugs are sorted by byte, as
// LC_ALL=C sort -u does, and a slug that is not slug-shaped is left out. Bash's sort follows the
// locale, so its order can differ (en_GB.UTF-8 puts a_b before a-b); the sections read these lists
// by slug, so no section's output depends on their order.
func Context(g Given) ([]string, []sections.Field) {
	features := g.Features
	if features == "" {
		features = g.Project + contextFeatures
	}
	args := []string{g.Since, g.Until, g.Epic, g.Agents, g.Events, g.Findings, features, g.Roles,
		g.Projects, g.Archive, g.Lead, g.Own}
	var deps, stories, repos strings.Builder
	for _, slug := range contextSlugs(g.Rows, g.Since, g.Until) {
		text := g.Text(slug)
		deps.WriteString(slug + "\t" + contextDeps(text) + "\n") // its depends_on
		touches := strings.ReplaceAll(contextBracket(text, contextTouches), "\t", " ")
		stories.WriteString(slug + "\t" + contextValue(text, contextEstimateLines) + "\t" + touches + "\n") // estimate_lines, touches
		repos.WriteString(slug + "\t" + contextRepoDir(g.RepoDir, contextValue(text, contextRepo)) + "\n")  // its repo's folder
	}
	env := []sections.Field{
		{Key: contextEnvGoal, Value: g.Goal},
		{Key: contextEnvStallMinutes, Value: g.StallMinutes},
		{Key: contextEnvGHState, Value: g.GHState},
		{Key: contextEnvBoard, Value: g.Board},
		{Key: contextEnvBacklog, Value: g.BacklogConductor},
		{Key: contextEnvReposDir, Value: g.ReposDir},
		{Key: contextEnvAgentKinds, Value: g.AgentKinds},
		{Key: contextEnvNoAgentStarts, Value: g.NoAgentStarts},
		{Key: contextEnvAgentNameMax, Value: g.AgentNameMax},
		{Key: contextEnvFindingReviewers, Value: g.FindingReviewers},
		{Key: contextEnvLadder, Value: g.Ladder},
		{Key: contextEnvRows, Value: g.Rows},
		{Key: contextEnvDeps, Value: deps.String()},
		{Key: contextEnvStories, Value: stories.String()},
		{Key: contextEnvRepoDirs, Value: repos.String()},
		{Key: contextEnvGHCache, Value: g.GHCache},
		{Key: contextEnvGHFresh, Value: g.GHFresh},
	}
	return args, env
}

// contextSlugs is awk's `NR > 1 && $1 >= s && $1 <= u { print $2 }` over rows split on tabs, then
// LC_ALL=C sort -u, keeping each slug-shaped one. The dates compare as strings, as awk compares them
// when the bound does not look like a number, which a date never does.
func contextSlugs(rows, since, until string) []string {
	seen := map[string]bool{}
	var slugs []string
	for _, line := range strings.Split(rows, "\n")[1:] {
		f := strings.Split(line, "\t")
		if f[0] < since || f[0] > until || len(f) < 2 || !contextSlugShaped(f[1]) || seen[f[1]] {
			continue
		}
		seen[f[1]] = true
		slugs = append(slugs, f[1])
	}
	sort.Strings(slugs)
	return slugs
}

// contextSlugShaped reports whether s matches ^[a-z0-9][a-z0-9_-]*$, in ASCII.
func contextSlugShaped(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		lowerOrDigit := c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
		if !lowerOrDigit && (i == 0 || c != '_' && c != '-') {
			return false
		}
	}
	return s != ""
}

// contextDeps is depends_on as bash's flow_sections read it: the first `depends_on: [..]` line's list,
// commas as spaces and quotes dropped.
func contextDeps(text string) string {
	on := strings.ReplaceAll(contextBracket(text, contextDependsOn), ",", " ")
	return strings.NewReplacer(`"`, "", "'", "").Replace(on)
}

// contextBracket is sed's `s/^<key> *\[\(.*\)\]$/\1/p` on text, first match: what lies between the [
// after key and its spaces and a ] that ends the line, so a space after that ] matches nothing. ""
// when no line matches.
func contextBracket(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		rest, ok := strings.CutPrefix(line, key)
		rest = strings.TrimLeft(rest, " ")
		if ok && len(rest) >= len("[]") && rest[0] == '[' && rest[len(rest)-1] == ']' {
			return rest[1 : len(rest)-1]
		}
	}
	return ""
}

// contextValue is sed's `s/^<key> *//p` on text, first match: the first line that starts with key,
// past key and its spaces; "" when none does.
func contextValue(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, key); ok {
			return strings.TrimLeft(rest, " ")
		}
	}
	return ""
}

// contextRepoDir is a story's SWARM_REPO_DIRS value: its repo's folder, or ! and why RepoDir found
// none, as bash's $( ) captures it (trailing newlines dropped), each tab and newline as a space.
func contextRepoDir(repoDir func(string) (string, error), name string) string {
	dir, err := repoDir(name)
	if err != nil {
		dir = contextBadRepo + strings.TrimRight(err.Error(), "\n")
	} else {
		dir = strings.TrimRight(dir, "\n")
	}
	return strings.NewReplacer("\t", " ", "\n", " ").Replace(dir)
}
