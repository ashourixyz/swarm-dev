package agentenv

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The provider flags AgentEnvNames reads, each on only as 1 or true.
const (
	// UseFoundry is Claude Code's switch to Azure Foundry.
	UseFoundry = "CLAUDE_CODE_USE_FOUNDRY"
	// UseBedrock is Claude Code's switch to AWS Bedrock.
	UseBedrock = "CLAUDE_CODE_USE_BEDROCK"
	// BedrockToken is Bedrock's API key, which reaches an agent unasked only with UseBedrock on.
	BedrockToken = "AWS_BEARER_TOKEN_BEDROCK"
)

// storyEnvReservedNames and storyEnvReservedPrefixes are the reserved names past the lists: the lead's
// own Claude Code session's (CLAUDECODE, CLAUDE_CODE_*, CLAUDE_PID), herdr's (HERDR_*), and those that
// load code into what the agent runs (BASH_ENV, ENV, DYLD_*, LD_*).
var (
	storyEnvReservedNames    = []string{"CLAUDECODE", "CLAUDE_PID", "BASH_ENV", "ENV"}
	storyEnvReservedPrefixes = []string{"HERDR_", "CLAUDE_CODE_", "DYLD_", "LD_"}
)

// storyEnvList is a one-line env: value: [ to ], with no bracket between.
var storyEnvList = regexp.MustCompile(`^\[[^\[\]]*\]$`)

// storyEnvName is a name a story or agent_env may give: upper case, digits and _, not led by a digit.
var storyEnvName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// The names Foundry and Bedrock add unasked: Foundry's settings, and either provider's model pins.
var (
	storyEnvFoundry = regexp.MustCompile(`^ANTHROPIC_FOUNDRY_[A-Z0-9_]+$`)
	storyEnvModel   = regexp.MustCompile(`^ANTHROPIC_DEFAULT_[A-Z0-9]+_MODEL$`)
)

// storyEnvTrim is what bash's [[:space:]] matches in the C locale, which story_env trims from a value's end.
const storyEnvTrim = " \t\n\v\f\r"

// Reserved is reserved_env <name>: true for a name a story or agent_env cannot add. Every agent gets it
// already (AGENT_ENV, AGENT_SET, or an AGENT_PREFIXES prefix starts it), herdr or the lead's own Claude
// Code session sets it, or it loads code into what the agent runs.
func (l Lists) Reserved(name string) bool {
	if slices.Contains(l.AgentEnv, name) || slices.Contains(l.AgentSet, name) || slices.Contains(storyEnvReservedNames, name) {
		return true
	}
	return slices.ContainsFunc(slices.Concat(l.AgentPrefixes, storyEnvReservedPrefixes), func(p string) bool {
		return strings.HasPrefix(name, p)
	})
}

// Story is what StoryEnv reads of one story: its cmd/swarm caller reads the file through
// internal/frontmatter, which this package may not import.
type Story struct {
	// File is the story's path, as each refusal names it.
	File string
	// Value is its env: value as get_fm gives it, with no newline; empty for none.
	Value string
	// Block says its front matter has an env: line with nothing after it but a comment, and a - item
	// on the line right after: a block list, which get_fm reads as no value.
	Block bool
	// Epic is its epic: value as fm gives it, with no newline; empty for a backlog story.
	Epic string
	// Env is swarm.sh's environment, NAME=value strings as os.Environ gives them.
	Env []string
}

// StoryEnv is story_env <story>: the names a one-line env: [A, B] list holds, its quotes, commas and a
// trailing # comment gone, space-separated in the list's order. A story holds names, never values. It
// refuses, with the line bash printed: any other form (a block list, a list over several lines, a bare
// name), which would read as no names or the wrong ones; a name that is not [A-Z_][A-Z0-9_]*; a reserved
// one (Reserved); and one s.Env lacks, without which the builder would fail later and burn an attempt.
// A conductor has only the names its stories had when it started, so that refusal says how to restart
// one on s.Epic, or on the backlog. Each name is checked in turn, and the first that fails stops it.
func (l Lists) StoryEnv(s Story) (string, error) {
	v, _, _ := strings.Cut(s.Value, "#")
	v = strings.TrimRight(v, storyEnvTrim)
	if (v != "" && !storyEnvList.MatchString(v)) || (v == "" && s.Block) {
		return "", fmt.Errorf("%s: env: is not a one-line list; write it as env: [NAME, ...]", s.File)
	}
	v = strings.TrimSuffix(strings.TrimPrefix(v, "["), "]")
	v = strings.NewReplacer(",", " ", `"`, "", "'", "").Replace(v)
	env := launchEnv(s.Env)
	var out []string
	for _, n := range storyEnvWords(v) {
		if !storyEnvName.MatchString(n) {
			return "", fmt.Errorf("%s: env: '%s' is not a variable name ([A-Z_][A-Z0-9_]*)", s.File, n)
		}
		if l.Reserved(n) {
			return "", fmt.Errorf("%s: env: %s is reserved: every agent gets it already, herdr or the lead's own session sets it, or it loads code, so a story cannot name it", s.File, n)
		}
		if _, ok := env[n]; !ok {
			epic := s.Epic
			if epic == "" {
				epic = "--backlog"
			}
			return "", fmt.Errorf("%s: env: %s is not set here, so its builder would start without it. Export it in the session that runs swarm.sh, "+
				"then try again. A conductor has only the names its stories had when it started: if one runs this, the lead restarts it with "+
				"`swarm.sh conduct %s` so it picks the name up", s.File, n, epic)
		}
		out = append(out, n)
	}
	return strings.Join(out, " "), nil
}

// AgentEnvNames is agent_env_names: agentEnv's names (the agent_env setting, its names checked by
// config.Parse and Reserved) that environ has, in order, for every agent of every role, and in missing
// each it lacks, which the caller warns of: a board set up for a provider still runs from a session
// without its names. With UseFoundry on (1 or true), environ's ANTHROPIC_FOUNDRY_* and
// ANTHROPIC_DEFAULT_*_MODEL names are added unasked, in byte order, as compgen -e lists them: Foundry's
// endpoint and key live only in the environment, so without them every agent stops at its first
// request, and the session has already chosen to use them. With UseBedrock on, BedrockToken and the
// model pins are added the same way: without them an agent hangs at its first request. Neither adds a
// name names holds already. AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY and AWS_SESSION_TOKEN are never
// added: profile and SSO logins reach agents through HOME and AWS_PROFILE, and an exported secret stays
// opt-in through agent_env.
func AgentEnvNames(agentEnv string, environ []string) (names, missing []string) {
	env := launchEnv(environ)
	for _, n := range storyEnvWords(agentEnv) {
		if _, ok := env[n]; ok {
			names = append(names, n)
		} else {
			missing = append(missing, n)
		}
	}
	sorted := make([]string, 0, len(env))
	for n := range env {
		sorted = append(sorted, n)
	}
	slices.Sort(sorted)
	add := func(flag string, takes func(string) bool) {
		if f := env[flag]; f != "1" && f != "true" {
			return
		}
		for _, n := range sorted {
			if takes(n) && !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	add(UseFoundry, func(n string) bool { return storyEnvFoundry.MatchString(n) || storyEnvModel.MatchString(n) })
	add(UseBedrock, func(n string) bool { return n == BedrockToken || storyEnvModel.MatchString(n) })
	return names, missing
}

// storyEnvWords is s split as bash's read -a splits it with the default IFS: at runs of spaces, tabs
// and newlines, never at the other whitespace strings.Fields takes.
func storyEnvWords(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' })
}
