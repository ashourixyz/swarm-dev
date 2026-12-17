package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/frontmatter"
)

func init() {
	// bash's story_env and agent_env_names (bin/lib/agents.sh) run _story-env and _agent-env-names, and
	// bin/swarm.sh's check of agent_env runs _reserved-env once over all its names, only when it is set.
	register("_story-env", entry{needsFrame: true, run: func(c *call) int { return storyEnvCmd(c, os.Environ()) }})
	register("_reserved-env", entry{needsFrame: true, run: storyEnvReserved})
	register("_agent-env-names", entry{needsFrame: true, run: func(c *call) int { return storyEnvAgentNames(c, os.Environ()) }})
}

// storyEnvBare and storyEnvItem are story_env's awk: an env: line with nothing after it but blanks and
// a # comment, and a - item at any indent.
var (
	storyEnvBare = regexp.MustCompile(`^env:[ \t]*(#.*)?$`)
	storyEnvItem = regexp.MustCompile(`^[ \t]*-([ \t]|$)`)
)

// storyEnvCmd is `_story-env <story>`: story_env, agentenv's StoryEnv over the story's env: and epic:,
// read through internal/frontmatter, and environ, swarm.sh's environment. It prints the names on one
// line with no newline (nothing for none) and exits 0, or prints the refusal on stdout, where bash's
// callers take it for their die, and exits 1. A story that is gone has no names, as get_fm reads it;
// one that is there but cannot be read is refused, naming the read's error.
func storyEnvCmd(c *call, environ []string) int {
	if len(c.args) != 1 {
		return c.die(exitUsage, fmt.Sprintf("_story-env takes <story>, and was given %d argument(s)", len(c.args)))
	}
	l, err := agentenv.Load()
	if err != nil {
		return c.die(1, err.Error())
	}
	file := c.args[0]
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	value, _, err := r.GetFM(file, "env")
	if err != nil {
		_, _ = fmt.Fprintf(c.stdout, "%s: env: could not be read: %v\n", file, err)
		return 1
	}
	text, _ := c.store.ReadFile(file) // gone, or unreadable: GetFM has answered for both
	epic, _, _ := r.FM(file, "epic")
	names, err := l.StoryEnv(agentenv.Story{
		File: file, Value: strings.TrimRight(string(value), "\n"), Block: storyEnvBlock(text),
		Epic: strings.TrimRight(string(epic), "\n"), Env: environ,
	})
	if err != nil {
		_, _ = fmt.Fprintln(c.stdout, err)
		return 1
	}
	if _, err := fmt.Fprint(c.stdout, names); err != nil {
		return 1
	}
	return 0
}

// storyEnvNames is agentenv's StoryEnv over the story file's env: and epic:, read through
// internal/frontmatter, and environ: the names, space-separated, or the refusal. A story that is gone
// has no names, as get_fm reads it; one that is there but cannot be read is refused, naming the read's
// error. The agent entry (agent.go) reads it too.
func storyEnvNames(c *call, l agentenv.Lists, file string, environ []string) (string, error) {
	r := frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
	value, _, err := r.GetFM(file, "env")
	if err != nil {
		return "", fmt.Errorf("%s: env: could not be read: %w", file, err)
	}
	text, _ := c.store.ReadFile(file) // gone, or unreadable: GetFM has answered for both
	epic, _, _ := r.FM(file, "epic")
	return l.StoryEnv(agentenv.Story{
		File: file, Value: strings.TrimRight(string(value), "\n"), Block: storyEnvBlock(text),
		Epic: strings.TrimRight(string(epic), "\n"), Env: environ,
	})
}

// storyEnvBlock is story_env's awk over a story's text: inside its front matter (after the first line
// that is exactly ---, before the second), a line storyEnvBare takes with a storyEnvItem line right
// after it, a block list that get_fm reads as no value.
func storyEnvBlock(text []byte) bool {
	delims, bare := 0, false
	for _, line := range strings.Split(string(text), "\n") {
		if line == "---" {
			if delims++; delims == 2 {
				return false
			}
		}
		if delims != 1 {
			continue
		}
		if bare && storyEnvItem.MatchString(line) {
			return true
		}
		bare = storyEnvBare.MatchString(line)
	}
	return false
}

// storyEnvReserved is `_reserved-env <name>...`: bin/swarm.sh's check of agent_env's names. It prints
// the first reserved one (agentenv's Reserved) and exits 1, or prints nothing and exits 0.
func storyEnvReserved(c *call) int {
	l, err := agentenv.Load()
	if err != nil {
		return c.die(1, err.Error())
	}
	for _, n := range c.args {
		if l.Reserved(n) {
			_, _ = fmt.Fprintln(c.stdout, n)
			return 1
		}
	}
	return 0
}

// storyEnvAgentNames is `_agent-env-names`: agent_env_names, agentenv's AgentEnvNames over the frame's
// agent_env setting and environ, swarm.sh's environment. It warns on stderr of each name environ lacks,
// prints the names on one line with no newline (nothing for none) and exits 0.
func storyEnvAgentNames(c *call, environ []string) int {
	if len(c.args) != 0 {
		return c.die(exitUsage, fmt.Sprintf("_agent-env-names takes no arguments, and was given %d", len(c.args)))
	}
	names, missing := agentenv.AgentEnvNames(c.frame.setting("agent_env"), environ)
	for _, n := range missing {
		_, _ = fmt.Fprintf(c.stderr, "swarm: warning: agent_env: %s is not set here, so the agent starts without it\n", n)
	}
	if _, err := fmt.Fprint(c.stdout, strings.Join(names, " ")); err != nil {
		return 1
	}
	return 0
}
