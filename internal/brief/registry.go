// Package brief holds the rules the agents' briefs are made of, each as the text bash printed. The
// binary's _rule entry (cmd/swarm/rule.go) prints one by name from the table here, which each rules
// file fills from its own init, so a rule adds a file and edits no shared line.
package brief

import (
	"slices"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Input is what a rule reads: the store, the plugin's root (bash's SWARM_HOME) and the project's
// (PROJECT_DIR), as the frame gives them. CapRound is the review round from which the round cap holds
// findings back (bash's CAP_ROUND) and FindingsLog the findings log's path, as the frame gives them too.
type Input struct {
	Store         iface.Store
	Home, Project string
	CapRound      int
	FindingsLog   string
}

// Rule is one name in _rule's table. Args names its arguments for a usage line, and Arity is how many
// it takes. Text gives what it prints on stdout and what it says on stderr, empty for nothing.
type Rule struct {
	Args  string
	Arity int
	Text  func(in Input, args []string) (out, warn string)
}

// registryRules is _rule's table, by name. registryAdd fills it.
var registryRules = map[string]Rule{}

// registryAdd adds r to the table as name. It panics when the table already holds name, as cmd/swarm's
// register does for an entry, so the binary refuses to start.
func registryAdd(name string, r Rule) {
	if _, held := registryRules[name]; held {
		panic("brief: two rules register the name " + name)
	}
	registryRules[name] = r
}

// Lookup returns the rule the table holds as name, and whether it holds one.
func Lookup(name string) (Rule, bool) {
	r, ok := registryRules[name]
	return r, ok
}

// Names is the table's names, sorted.
func Names() []string {
	names := make([]string, 0, len(registryRules))
	for n := range registryRules {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}
