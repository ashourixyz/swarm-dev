package guard

import (
	"errors"
	"slices"
	"testing"
)

// askedLine is the rule's refusal, written out here, so a change to the rule's goes red.
const askedLine = "merge-guard: --asked merges past the user's holds, and only the lead runs it; to write the word, " +
	"put it in a file (the Write tool, git commit -F, gh --body-file)"

// askedForms are commands that hold the word, plain, quoted, nested and only mentioned.
// tests/merge_guard_test.sh runs all but the last, a line continuation in the word, through the hook.
var askedForms = []string{
	`swarm.sh merge --asked-file f https://github.com/o/r/pull/7`,
	`HERDR_ENV= swarm.sh merge --asked-file f https://github.com/o/r/pull/7`,
	`env -u HERDR_ENV swarm.sh merge --asked-file f https://github.com/o/r/pull/7`,
	`bash -c 'swarm.sh merge --asked-file f https://github.com/o/r/pull/7'`,
	`bash -c "swarm.sh merge --as''ked-file f https://github.com/o/r/pull/7"`,
	`eval 'swarm.sh merge --as\ked-file f https://github.com/o/r/pull/7'`,
	`"$SWARMDEV_BIN" merge --asked-file f https://github.com/o/r/pull/7`,
	`echo $(swarm.sh merge --as''ked-file f https://github.com/o/r/pull/7)`,
	`grep -rn -- --asked docs/`,
	"swarm.sh merge --as\\\nked-file f https://github.com/o/r/pull/7",
}

// If the rule read only a command that runs swarm.sh, or the words Parse gives rather than the text, or
// lost its message, its kind or its form, a form goes red.
func TestAskedRefusesAnAgent(t *testing.T) {
	for _, code := range askedForms {
		err := askedCheck(Call{Code: code, Agent: true})
		var b *Blocked
		if !errors.As(err, &b) {
			t.Errorf("an agent's %q gave %v, want a Blocked", code, err)
			continue
		}
		if b.Error() != askedLine || b.Kind() != "merge-blocked" || b.Form() != "--asked" {
			t.Errorf("an agent's %q gave %q (%s: %s), want %q (merge-blocked: --asked)", code, b.Error(), b.Kind(), b.Form(), askedLine)
		}
	}
}

// If the rule refused the lead, or an agent's command without the word, a case goes red.
func TestAskedAbstains(t *testing.T) {
	for _, code := range askedForms {
		if err := askedCheck(Call{Code: code}); err != nil {
			t.Errorf("the lead's %q gave %v, want a pass", code, err)
		}
	}
	for _, code := range []string{
		"swarm.sh merge https://github.com/o/r/pull/7", "grep -rn asked docs/", "git commit -F asked.txt", "x --ask ed", "",
	} {
		if err := askedCheck(Call{Code: code, Agent: true}); err != nil {
			t.Errorf("an agent's %q gave %v, want a pass", code, err)
		}
	}
}

// If the rule failed open, or did not run on an agent's call outside every swarm project, or the merge
// rule did, this goes red.
func TestAskedRegistered(t *testing.T) {
	rules := Rules()
	for _, want := range []struct {
		name        string
		storiesOnly bool
	}{{askedRule, true}, {RulesMerge, false}} {
		i := slices.IndexFunc(rules, func(r Rule) bool { return r.Name == want.name })
		if i < 0 {
			t.Fatalf("Rules() lists no %s rule", want.name)
		}
		if r := rules[i]; !r.FailClosed || r.StoriesOnly != want.storiesOnly {
			t.Errorf("the %s rule: FailClosed %t, StoriesOnly %t; want true and %t", want.name, r.FailClosed, r.StoriesOnly, want.storiesOnly)
		}
	}
}
