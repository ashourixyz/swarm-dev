// Package agentenv holds the agents' environment lists: the variables every agent starts with, and
// the two zsh files in its own ZDOTDIR. The lists live once, in lists.txt, which this package embeds
// and bin/lib/agents.sh reads from disk when it is sourced. A protected package: it imports nothing of
// the module but the other protected packages, internal/iface and internal/clock.
package agentenv

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

//go:embed lists.txt
var listsTxt string

// Lists is lists.txt read: the four name lists split at spaces, and the two zsh lines as written.
type Lists struct {
	AgentEnv      []string // every agent starts with these, each with swarm.sh's value when it has one
	AgentPrefixes []string // and with every variable whose name starts with one of these
	AgentSet      []string // the ones swarm.sh sets for every agent itself
	HerdrPaneEnv  []string // herdr's variables for a pane, which the pane's own shell expands
	ZdotEnv       string   // the .zshenv in an agent's own ZDOTDIR
	ZdotProfile   string   // and its .zprofile
}

// Load reads the embedded lists.txt. It fails closed: a key missing, doubled, empty or unknown, a
// line that is not NAME=value, or a list that is not names with one space between each, is an error
// naming the file and the line, and gives no lists. An empty name in AGENT_PREFIXES (from a space too
// many) would be a prefix of every variable.
func Load() (Lists, error) {
	return agentenvParse(listsTxt)
}

// agentenvKeys are lists.txt's keys, each exactly once.
var agentenvKeys = []string{"AGENT_ENV", "AGENT_PREFIXES", "AGENT_SET", "HERDR_PANE_ENV", "ZDOT_ENV", "ZDOT_PROFILE"}

// agentenvNames is a list's value: variable names, or prefixes of them, one space between each.
var agentenvNames = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*( [A-Za-z_][A-Za-z0-9_]*)*$`)

// agentenvParse reads text as lists.txt, skipping # lines and blank lines, as bin/lib/agents.sh does.
func agentenvParse(text string) (Lists, error) {
	got := map[string]string{}
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		switch {
		case !ok || !slices.Contains(agentenvKeys, key):
			return Lists{}, fmt.Errorf("lists.txt:%d: not one of %s=<value>: %s", i+1, strings.Join(agentenvKeys, " "), line)
		case got[key] != "":
			return Lists{}, fmt.Errorf("lists.txt:%d: %s is set twice", i+1, key)
		case value == "":
			return Lists{}, fmt.Errorf("lists.txt:%d: %s is empty", i+1, key)
		case !strings.HasPrefix(key, "ZDOT_") && !agentenvNames.MatchString(value):
			return Lists{}, fmt.Errorf("lists.txt:%d: %s is not names with one space between each: %s", i+1, key, value)
		}
		got[key] = value
	}
	for _, key := range agentenvKeys {
		if got[key] == "" {
			return Lists{}, fmt.Errorf("lists.txt: %s is missing", key)
		}
	}
	return Lists{
		AgentEnv:      strings.Fields(got["AGENT_ENV"]),
		AgentPrefixes: strings.Fields(got["AGENT_PREFIXES"]),
		AgentSet:      strings.Fields(got["AGENT_SET"]),
		HerdrPaneEnv:  strings.Fields(got["HERDR_PANE_ENV"]),
		ZdotEnv:       got["ZDOT_ENV"],
		ZdotProfile:   got["ZDOT_PROFILE"],
	}, nil
}
