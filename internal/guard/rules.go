package guard

import (
	"fmt"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The names of the rules a guard needs, as each rules file registers its own.
const (
	RulesMerge    = "merge"     // the Python's check: a merge any way but a lone swarm.sh merge
	RulesLoseWork = "lose-work" // the Python's guard: the commands that lose work
)

// Call is the input every rule checks: one hook call, read and looked up. The wiring fills each
// field, so no rule reads the session's environment, the agent's board or a .swarm/stack/ record
// itself.
type Call struct {
	Code         string                      // the call's command
	Cwd          string                      // the call's cwd, physical
	Project      string                      // the swarm project the call is read in, physical
	MainCheckout string                      // the project's main checkout: the project itself outside a linked worktree
	Agent        bool                        // the call is a swarm agent's: the agent's name is set in its session
	Env          func(string) (string, bool) // the session's environment, as os.LookupEnv reads it
	UserHome     func(string) (string, bool) // a user's home folder by name, the current user's for ""; false for no such user
	Repo         iface.Repo                  // git
	Store        iface.Store                 // the files

	// Board is the board that started the agent, as swarm.sh exports it to every agent, and empty
	// when it is unset.
	Board string
	// StoriesOnly is an agent's call outside every swarm project, read through its Board: only the
	// story-branch rule runs, and each fail-closed rule whose Rule sets StoriesOnly.
	StoriesOnly bool
	// StopNumbers are this system's stop signal numbers, which StopKill takes.
	StopNumbers []int
	// StackRefusal is the story-branch record's check: the refusal for git <words>, run on branch in
	// project, or "" when the record allows it.
	StackRefusal func(project, branch string, words []string) (string, error)
}

// Rule is one of the guard's rules. Check returns nil when the call passes, a refusal when it does
// not, and any other error when it cannot tell. FailClosed says what such an error does: a
// fail-closed rule's refuses a call that says merge, as main() runs check, and a fail-open rule's
// passes the call, as main() runs guard. StoriesOnly says that a fail-closed rule runs under the call's
// StoriesOnly too; a fail-open rule always does, and reads the call's StoriesOnly itself.
type Rule struct {
	Name        string
	FailClosed  bool
	StoriesOnly bool
	Check       func(Call) error
}

// rulesRegistered is every rule the rules files have registered, in register's order.
var rulesRegistered []Rule

// register adds r to the rules Rules gives. Each rules file calls it from its own init, so a rule
// lands with its file and no shared list changes.
func register(r Rule) {
	rulesRegistered = append(rulesRegistered, r)
}

// Rules is every registered rule, the fail-closed ones before the fail-open ones, each kind in
// register's order. main() runs check before guard, and the order of the inits, which follows the
// files' names, must not change that.
func Rules() []Rule {
	rules := make([]Rule, 0, len(rulesRegistered))
	for _, closed := range []bool{true, false} {
		for _, r := range rulesRegistered {
			if r.FailClosed == closed {
				rules = append(rules, r)
			}
		}
	}
	return rules
}

// Required is the names of the rules a guard needs: the merge rule and the lose-work rule.
func Required() []string {
	return []string{RulesMerge, RulesLoseWork}
}

// Ready names the first rule of Required that rules lacks, or is nil when it has them all. A binary
// built before a rule landed answers that it cannot judge, so it never passes a call that rule
// would refuse.
func Ready(rules []Rule) error {
	for _, name := range Required() {
		if !slices.ContainsFunc(rules, func(r Rule) bool { return r.Name == name }) {
			return fmt.Errorf("this binary has no %s rule", name)
		}
	}
	return nil
}
