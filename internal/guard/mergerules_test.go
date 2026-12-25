package guard

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// mergeRulesCase is one case of testdata/mergerules.json: a call's code and check's outcome as
// hooks/merge-guard.sh's Python gave it, "passes", "blocked: <form>" or "raises: <class>". The PR that
// added the file carries the script that records it; a case name says the rule it holds, or names the
// case of tests/merge_guard_test.sh it is.
type mergeRulesCase struct {
	Name string `json:"name"`
	Code string `json:"code"`
	Want string `json:"want"`
}

// mergeRulesLoad reads testdata/mergerules.json, failing on a key the record does not know and on a
// file with no case, so a file the script no longer writes cannot pass as an empty one.
func mergeRulesLoad(t *testing.T) []mergeRulesCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/mergerules.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var cases []mergeRulesCase
	if err := dec.Decode(&cases); err != nil {
		t.Fatalf("testdata/mergerules.json: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("testdata/mergerules.json holds no case")
	}
	return cases
}

// mergeRulesOutcome is err as the corpus writes check's outcome.
func mergeRulesOutcome(err error) string {
	var b *Blocked
	var py interface{ PyClass() string }
	switch {
	case err == nil:
		return "passes"
	case errors.As(err, &b):
		return "blocked: " + b.Form()
	case errors.As(err, &py):
		return "raises: " + py.PyClass()
	}
	return "error: " + err.Error()
}

func TestMergeRules(t *testing.T) {
	for _, c := range mergeRulesLoad(t) {
		t.Run(c.Name, func(t *testing.T) {
			if got := mergeRulesOutcome(mergeRulesCheck(Call{Code: c.Code})); got != c.Want {
				t.Errorf("check(%q) = %q, want %q", c.Code, got, c.Want)
			}
		})
	}
}

// If the rule were registered failing open, an error of its own would pass a call that says merge.
func TestMergeRulesRegistered(t *testing.T) {
	rules := Rules()
	i := slices.IndexFunc(rules, func(r Rule) bool { return r.Name == RulesMerge })
	if i < 0 {
		t.Fatalf("Rules() lists no %s rule", RulesMerge)
	}
	if !rules[i].FailClosed {
		t.Errorf("the %s rule fails open", RulesMerge)
	}
	if got := mergeRulesOutcome(rules[i].Check(Call{Code: "gh pr merge 1"})); got != "blocked: gh pr merge" {
		t.Errorf("the registered rule gave %q for gh pr merge 1", got)
	}
}

// maxCheckDepth evals still answer; one more, or a Parse past its own limit inside a nested check,
// gives ErrTooDeep, where the Python answers until its frames run out at 332.
func TestMergeRulesTooDeep(t *testing.T) {
	evals := func(n int) string { return strings.Repeat("eval ", n) + "gh pr merge 1" }
	if got := mergeRulesOutcome(mergeRulesCheck(Call{Code: evals(maxCheckDepth)})); got != "blocked: gh pr merge via eval" {
		t.Errorf("%d evals gave %q", maxCheckDepth, got)
	}
	for name, code := range map[string]string{
		"one eval past maxCheckDepth": evals(maxCheckDepth + 1),
		"1000 evals":                  evals(1000),
		"Parse too deep in bash -c":   "bash -c '" + strings.Repeat("$(", maxShellDepth+1) + "gh pr merge 1'",
	} {
		if err := mergeRulesCheck(Call{Code: code}); !errors.Is(err, ErrTooDeep) {
			t.Errorf("%s gave %v, want ErrTooDeep", name, err)
		}
	}
}

// Each eval in a word list checks the rest of the list again, so the Python's walk doubles with each
// one: 40 of them would take it 2^40 checks. The rule must answer at once.
func TestMergeRulesEvalsStayCheap(t *testing.T) {
	done := make(chan error, 1)
	go func() { done <- mergeRulesCheck(Call{Code: strings.Repeat("eval ", 40) + "echo hi"}) }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("40 evals of a mention gave %v, want a pass", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("40 evals of a mention took over 10 seconds")
	}
}
