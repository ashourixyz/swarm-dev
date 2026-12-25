package guard

import (
	"slices"
	"strings"
	"testing"
)

// rulesSwap gives the test an empty registry, and puts the registered rules back when it ends.
func rulesSwap(t *testing.T) {
	t.Helper()
	saved := rulesRegistered
	rulesRegistered = nil
	t.Cleanup(func() { rulesRegistered = saved })
}

// rulesNames is each rule's name, in order.
func rulesNames(rules []Rule) []string {
	names := make([]string, len(rules))
	for i, r := range rules {
		names[i] = r.Name
	}
	return names
}

// If Rules gave register's order, a fail-open rule whose file's init ran first would run before the
// merge rule, which main() runs first: this goes red.
func TestRulesPutsFailClosedFirst(t *testing.T) {
	rulesSwap(t)
	for _, r := range []Rule{
		{Name: "open-a"}, {Name: "closed-a", FailClosed: true}, {Name: "open-b"}, {Name: "closed-b", FailClosed: true},
	} {
		register(r)
	}
	want := []string{"closed-a", "closed-b", "open-a", "open-b"}
	rules := Rules()
	if got := rulesNames(rules); !slices.Equal(got, want) {
		t.Errorf("Rules() gave %v, want %v", got, want)
	}
	rules[0] = Rule{Name: "changed"}
	if got := rulesNames(Rules()); slices.Contains(got, "changed") {
		t.Errorf("a change to what Rules() gave reached the registry: %v", got)
	}
}

// A guard needs the merge rule and the lose-work rule, and Ready names the first one a list lacks.
// If Ready passed a list with no merge rule, a binary built before that rule landed would pass every
// merge: the cases that lack it go red.
func TestReady(t *testing.T) {
	if got, want := Required(), []string{RulesMerge, RulesLoseWork}; !slices.Equal(got, want) {
		t.Errorf("Required() gave %v, want %v", got, want)
	}
	merge := Rule{Name: RulesMerge, FailClosed: true}
	loss := Rule{Name: RulesLoseWork}
	for _, c := range []struct {
		name    string
		rules   []Rule
		missing string // the rule Ready must name, "" for none
	}{
		{"no rules", nil, RulesMerge},
		{"the lose-work rule alone", []Rule{loss}, RulesMerge},
		{"a rule whose name starts with merge", []Rule{{Name: "merges", FailClosed: true}, loss}, RulesMerge},
		{"the merge rule alone", []Rule{merge}, RulesLoseWork},
		{"both, lose-work first", []Rule{loss, merge}, ""},
		{"both and another", []Rule{merge, {Name: "other"}, loss}, ""},
	} {
		err := Ready(c.rules)
		switch {
		case c.missing == "" && err != nil:
			t.Errorf("%s: Ready gave %v, want nil", c.name, err)
		case c.missing != "" && err == nil:
			t.Errorf("%s: Ready passed, want it to name %s", c.name, c.missing)
		case c.missing != "" && !strings.Contains(err.Error(), " "+c.missing+" "):
			t.Errorf("%s: Ready gave %q, which does not name %s", c.name, err, c.missing)
		}
	}
}
