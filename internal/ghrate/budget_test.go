package ghrate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The resets the tests use: 14:05 and 14:40 UTC on 2026-12-13.
const (
	budgetTestSoon  = 1797170700
	budgetTestLater = 1797172800
)

// budgetTestHost is a stub gh that gives result to every call and records each call's args and
// whether its context had a deadline.
type budgetTestHost struct {
	result    iface.GhResult
	calls     [][]string
	deadlines []bool
}

func (h *budgetTestHost) Run(ctx context.Context, args ...string) iface.GhResult {
	_, ok := ctx.Deadline()
	h.calls = append(h.calls, slices.Clone(args))
	h.deadlines = append(h.deadlines, ok)
	return h.result
}

// budgetTestBudget is one budget's object as GitHub writes it.
func budgetTestBudget(remaining, limit, reset int) string {
	return fmt.Sprintf(`{"limit":%d,"used":%d,"remaining":%d,"reset":%d}`, limit, limit-remaining, remaining, reset)
}

// budgetTestAnswer is a rate_limit answer with the given resources members, each "" to leave it out.
func budgetTestAnswer(graphql, core string) []byte {
	var members []string
	if core != "" {
		members = append(members, `"core":`+core)
	}
	if graphql != "" {
		members = append(members, `"graphql":`+graphql)
	}
	return []byte(`{"resources":{` + strings.Join(members, ",") + `},"rate":{}}`)
}

// budgetTestOK is a gh that exited 0 with answer on stdout.
func budgetTestOK(answer []byte) iface.GhResult { return iface.GhResult{Stdout: answer} }

// budgetTestCheck runs Check once over a stub giving result, and fails unless the stub saw exactly
// one call, `api rate_limit`, under a context with a deadline. It gives Check's answer and output.
func budgetTestCheck(t *testing.T, result iface.GhResult) (bool, string) {
	t.Helper()
	host := &budgetTestHost{result: result}
	var out strings.Builder
	refused := Check(host, &out, "flow")
	if want := [][]string{{"api", "rate_limit"}}; !slices.EqualFunc(host.calls, want, slices.Equal[[]string]) {
		t.Errorf("gh calls = %q, want %q", host.calls, want)
	}
	if !slices.Equal(host.deadlines, []bool{true}) {
		t.Errorf("deadline on each call = %v, want [true]", host.deadlines)
	}
	return refused, out.String()
}

// If someone drops the half test, or changes it to a quarter, or drops a budget from it, a budget
// under half runs, and one of these goes red. If someone drops the sort, the both-low line puts the
// later reset first and goes red.
func TestCheckRefusesUnderHalf(t *testing.T) {
	full := budgetTestBudget(5000, 5000, budgetTestLater)
	cases := []struct {
		name          string
		graphql, core string
		want          string
	}{
		{"graphql", budgetTestBudget(2499, 5000, budgetTestSoon), full,
			"flow: GitHub's GraphQL budget is under half, 2499 of 5000 left, and resets at 14:05 UTC (2026-12-13T14:05:00Z). flow did not run; run it again after 14:05 UTC.\n"},
		{"rest", full, budgetTestBudget(2499, 5000, budgetTestSoon),
			"flow: GitHub's REST budget is under half, 2499 of 5000 left, and resets at 14:05 UTC (2026-12-13T14:05:00Z). flow did not run; run it again after 14:05 UTC.\n"},
		{"both, sooner first", budgetTestBudget(100, 5000, budgetTestLater), budgetTestBudget(2000, 5000, budgetTestSoon),
			"flow: GitHub's REST budget is under half, 2000 of 5000 left, and resets at 14:05 UTC (2026-12-13T14:05:00Z); " +
				"GitHub's GraphQL budget is under half, 100 of 5000 left, and resets at 14:40 UTC (2026-12-13T14:40:00Z). flow did not run; run it again after 14:40 UTC.\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			refused, out := budgetTestCheck(t, budgetTestOK(budgetTestAnswer(c.graphql, c.core)))
			if !refused {
				t.Errorf("Check = false, want true (refuse)")
			}
			if out != c.want {
				t.Errorf("Check wrote\n%q\nwant\n%q", out, c.want)
			}
		})
	}
}

// If someone makes Check refuse at exactly half, or write a line when it runs, this goes red.
func TestCheckRunsAtHalf(t *testing.T) {
	half := budgetTestBudget(2500, 5000, budgetTestSoon)
	refused, out := budgetTestCheck(t, budgetTestOK(budgetTestAnswer(half, half)))
	if refused {
		t.Errorf("Check = true, want false (run)")
	}
	if out != "" {
		t.Errorf("Check wrote %q, want nothing", out)
	}
}

// If someone lets a read that fails, or a budget that cannot be read, run the command, one of these
// goes red: each must refuse, saying why.
func TestCheckRefusesWhenUnread(t *testing.T) {
	full := budgetTestBudget(5000, 5000, budgetTestSoon)
	again := " flow did not run; run it again once `gh api rate_limit` answers.\n"
	cases := []struct {
		name   string
		result iface.GhResult
		want   string
	}{
		{"gh exit 1", iface.GhResult{Exit: 1, Stderr: []byte("first line\nHTTP 401: Bad credentials (https://api.github.com/rate_limit)\n\n")},
			"flow: GitHub's budget could not be read (gh: HTTP 401: Bad credentials (https://api.github.com/rate_limit))." + again},
		{"cut short", iface.GhResult{Exit: -1, CutShort: true, Stdout: []byte(`{"resources":`)},
			"flow: GitHub's budget could not be read (gh api rate_limit was cut short after 30s)." + again},
		{"cannot start", iface.GhResult{Exit: -1, NoStart: errors.New(`exec: "gh": executable file not found in $PATH`)},
			"flow: GitHub's budget could not be read (gh could not start: exec: \"gh\": executable file not found in $PATH)." + again},
		{"not utf-8", budgetTestOK(append([]byte("{\"note\":\"\xff\","), budgetTestAnswer(full, full)[1:]...)),
			"flow: GitHub's budget could not be read (gh's answer is not UTF-8)." + again},
		{"not json", budgetTestOK([]byte("<html>busy</html>")),
			"flow: GitHub's budget could not be read (gh's answer is not a JSON object)." + again},
		{"no graphql", budgetTestOK(budgetTestAnswer("", full)),
			"flow: GitHub's GraphQL budget could not be read (no resources.graphql field)." + again},
		{"no core", budgetTestOK(budgetTestAnswer(full, "")),
			"flow: GitHub's REST budget could not be read (no resources.core field)." + again},
		{"graphql limit 0", budgetTestOK(budgetTestAnswer(`{"limit":0,"remaining":0,"reset":1797170700}`, full)),
			"flow: GitHub's GraphQL budget could not be read (resources.graphql.limit is 0)." + again},
		{"graphql limit a string", budgetTestOK(budgetTestAnswer(`{"limit":"5000","remaining":5000,"reset":1797170700}`, full)),
			"flow: GitHub's GraphQL budget could not be read (resources.graphql.limit is not a whole number)." + again},
		{"graphql limit with a point", budgetTestOK(budgetTestAnswer(`{"limit":5000.5,"remaining":5000,"reset":1797170700}`, full)),
			"flow: GitHub's GraphQL budget could not be read (resources.graphql.limit is not a whole number)." + again},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			refused, out := budgetTestCheck(t, c.result)
			if !refused {
				t.Errorf("Check = false, want true (refuse)")
			}
			if out != c.want {
				t.Errorf("Check wrote\n%q\nwant\n%q", out, c.want)
			}
		})
	}
}

// If someone keeps a failed read between calls, the second Check refuses too, and this goes red.
func TestCheckKeepsNothing(t *testing.T) {
	if refused, _ := budgetTestCheck(t, iface.GhResult{Exit: 1, Stderr: []byte("HTTP 502\n")}); !refused {
		t.Fatalf("first Check = false, want true (refuse)")
	}
	full := budgetTestBudget(5000, 5000, budgetTestSoon)
	refused, out := budgetTestCheck(t, budgetTestOK(budgetTestAnswer(full, full)))
	if refused || out != "" {
		t.Errorf("second Check = %v, wrote %q; want false and nothing", refused, out)
	}
}

// If someone lets one readable budget decide alone, or names only the low one, these go red: a low
// budget beside an unread one names both, and a full one beside an unread one still refuses.
func TestCheckOneLowOneUnread(t *testing.T) {
	cases := []struct {
		name    string
		graphql string
		want    string
	}{
		{"graphql low", budgetTestBudget(1000, 5000, budgetTestSoon),
			"flow: GitHub's GraphQL budget is under half, 1000 of 5000 left, and resets at 14:05 UTC (2026-12-13T14:05:00Z); " +
				"GitHub's REST budget could not be read (no resources.core field). flow did not run; run it again after 14:05 UTC.\n"},
		{"graphql full", budgetTestBudget(5000, 5000, budgetTestSoon),
			"flow: GitHub's REST budget could not be read (no resources.core field). flow did not run; run it again once `gh api rate_limit` answers.\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			refused, out := budgetTestCheck(t, budgetTestOK(budgetTestAnswer(c.graphql, "")))
			if !refused {
				t.Errorf("Check = false, want true (refuse)")
			}
			if out != c.want {
				t.Errorf("Check wrote\n%q\nwant\n%q", out, c.want)
			}
		})
	}
}

// If someone mixes up the two budgets' keys or numbers, Read gives the wrong budget and this goes red.
func TestReadParsesBoth(t *testing.T) {
	host := &budgetTestHost{result: budgetTestOK(budgetTestAnswer(
		budgetTestBudget(4000, 5000, budgetTestSoon), budgetTestBudget(60, 15000, budgetTestLater)))}
	got, err := Read(host)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := BudgetRead{GraphQL: Budget{4000, 5000, budgetTestSoon}, REST: Budget{60, 15000, budgetTestLater}}
	if got != want {
		t.Errorf("Read = %+v, want %+v", got, want)
	}
}
