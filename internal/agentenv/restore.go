package agentenv

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// Restore is what one Claude session's restore data is built from (Lists.RestoreData): the data its
// resume command reads when herdr restores the agent's pane after a restart.
type Restore struct {
	// Names are the story's and agent_env's variable names, space-separated, which story_env and
	// agent_env_names have checked.
	Names string
	// Project is swarm.sh's PROJECT_DIR: SwarmProject's value.
	Project string
	// Resume is the session's resume command, <session>.argv: SwarmResume's value.
	Resume string
	// Shell is AGENT_SHELL; its first word is the agent's SHELL.
	Shell string
	// Zdotdir is the session's own ZDOTDIR, <session>.zdotdir, which the restore makes afresh.
	Zdotdir string
	// Name is the agent's name: SwarmGhCaller's value.
	Name string
	// GhLog is swarm.sh's SwarmGhLog, empty when it has none.
	GhLog string
	// GhShim is gh-shim's folder, which the restore puts first on PATH.
	GhShim string
}

// restoreHerdrEnv is herdr's mark that a shell runs in one of its panes, which LaunchLine sets too.
const restoreHerdrEnv = "HERDR_ENV"

// Keep is what a restore keeps of the restored pane's environment: the names (HERDR_ENV, each
// HERDR_PANE_ENV, AGENT_ENV and names name), sorted with each once, and the AGENT_PREFIXES prefixes.
func (l Lists) Keep(names string) (keep, prefixes []string) {
	keep = slices.Concat([]string{restoreHerdrEnv}, l.HerdrPaneEnv, l.AgentEnv, strings.Fields(names))
	slices.Sort(keep)
	return slices.Compact(keep), l.AgentPrefixes
}

// herdr's limits on a resume command: its arguments, and its bytes joined with a space between each.
const (
	ResumeArgsMax  = 64
	ResumeBytesMax = 8 << 10
)

// ResumeRefusal is why herdr would refuse args as a resume command, or "" when it would take it:
// more than ResumeArgsMax arguments, more than ResumeBytesMax bytes joined, a first word that is a path
// and no plain command name, or an argument with an apostrophe or a control character (Unicode's Cc: C0,
// DEL and C1), named by the last --option at or before it, else by the first argument. The first
// argument that breaks a rule is the one named.
func ResumeRefusal(args []string) string {
	if len(args) > ResumeArgsMax {
		return strconv.Itoa(len(args)) + " arguments, more than " + strconv.Itoa(ResumeArgsMax)
	}
	if n := len(strings.Join(args, " ")); n > ResumeBytesMax {
		return strconv.Itoa(n) + " bytes, more than 8 KiB"
	}
	if len(args) > 0 && strings.Contains(args[0], "/") {
		return args[0] + " is a path, and the first word must be a plain command name"
	}
	opt := ""
	for _, a := range args {
		if strings.HasPrefix(a, "--") {
			opt = a
		}
		by := cmp.Or(opt, args[0])
		switch {
		case strings.Contains(a, "'"):
			return by + " " + a + " has an apostrophe"
		case strings.ContainsFunc(a, unicode.IsControl):
			return by + " has a control character"
		}
	}
	return ""
}
