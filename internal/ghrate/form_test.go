package ghrate

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// formTestReset is a reset ten minutes ahead of the tests' clock.
const formTestReset = ghrateTestNow + 600

// formTestWrite makes loop's file hold rest and gql percent left of 5000 until their resets.
func formTestWrite(t *testing.T, loop *Loop, rest, gql int, restReset, gqlReset int64) {
	t.Helper()
	text := fmt.Sprintf("%d 5000 %d\ngraphql %d 5000 %d\n", rest*50, restReset, gql*50, gqlReset)
	if err := os.WriteFile(loop.File.Path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The rule: a budget under 2% is left first, GraphQL's even when both are; then rest is REST, and auto
// keeps its last form until the other share is 10 points above. With the margin at 0, or asked before the
// 2% rule, an auto row goes red.
func TestFormRule(t *testing.T) {
	line := func(points int) string { return fmt.Sprintf("%d 5000 %d", points, formTestReset) }
	const passed = "50 5000 1699999000"
	for _, c := range []struct {
		name      string
		mode      Mode
		last      Form
		rest, gql string // each budget's line, "" for none
		want      Form
	}{
		{"graphql, REST far ahead", ModeGraphQL, "", line(5000), line(100), FormGraphQL},
		{"graphql, its budget under 2%", ModeGraphQL, "", line(5000), line(99), FormREST},
		{"graphql, both under 2%", ModeGraphQL, "", line(50), line(50), FormREST},
		{"graphql, reset", ModeGraphQL, FormREST, line(5000), passed, FormGraphQL},
		{"no setting is graphql", "", FormREST, line(5000), line(100), FormGraphQL},
		{"rest, GraphQL far ahead", ModeREST, "", line(100), line(5000), FormREST},
		{"rest, its budget under 2%", ModeREST, FormREST, line(99), line(5000), FormGraphQL},
		{"rest, both under 2%", ModeREST, FormGraphQL, line(50), line(50), FormREST},
		{"rest, reset", ModeREST, FormGraphQL, passed, line(5000), FormREST},
		{"rest, no lines", ModeREST, "", "", "", FormREST},
		{"auto, no lines", ModeAuto, "", "", "", FormGraphQL},
		{"auto, a tie keeps REST", ModeAuto, FormREST, line(2500), line(2500), FormREST},
		{"auto, a tie keeps GraphQL", ModeAuto, FormGraphQL, line(2500), line(2500), FormGraphQL},
		{"auto, REST 9 points ahead", ModeAuto, FormGraphQL, line(2950), line(2500), FormGraphQL},
		{"auto, REST 10 points ahead", ModeAuto, FormGraphQL, line(3000), line(2500), FormREST},
		{"auto, REST 10 points ahead, no last", ModeAuto, "", line(3000), line(2500), FormREST},
		{"auto, GraphQL 9 points ahead", ModeAuto, FormREST, line(2500), line(2950), FormREST},
		{"auto, GraphQL 10 points ahead", ModeAuto, FormREST, line(2500), line(3000), FormGraphQL},
		{"auto, GraphQL under 2%, REST 7 points ahead", ModeAuto, FormGraphQL, line(400), line(50), FormREST},
		{"auto, REST under 2%, GraphQL 7 points ahead", ModeAuto, FormREST, line(50), line(400), FormGraphQL},
		{"auto, both under 2%", ModeAuto, FormGraphQL, line(50), line(50), FormREST},
		{"auto, REST's reset passed", ModeAuto, FormGraphQL, passed, line(4500), FormREST},
		{"auto, GraphQL's reset passed", ModeAuto, FormREST, line(4500), passed, FormGraphQL},
		{"auto, no REST line", ModeAuto, FormGraphQL, "", line(4500), FormREST},
		{"auto, no GraphQL line", ModeAuto, FormREST, line(4500), "", FormGraphQL},
		{"auto, limits apart", ModeAuto, FormGraphQL, fmt.Sprintf("9000 15000 %d", formTestReset), line(2500), FormREST},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, _ := ghrateTestFile(t, ghrateTestNone)
			text := c.rest + "\n"
			if c.rest == "" {
				text = ""
			}
			if c.gql != "" {
				text += ghrateGraphQLWord + c.gql + "\n"
			}
			if err := os.WriteFile(f.Path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := f.Form(c.mode, c.last, ghrateTestNow); got != c.want {
				t.Errorf("Form(%q, %q) = %s over %q; want %s", c.mode, c.last, got, text, c.want)
			}
		})
	}
}

// A loop in auto whose shares swing by 5 points a poll keeps one form, and says nothing of the change that
// took it there. If the loop dropped its last form, polls 2 and 4 would go back to GraphQL.
func TestFormAutoKeepsItsForm(t *testing.T) {
	loop, stderr := ghrateTestLoop(t, ghrateTestNone)
	loop.Mode = ModeAuto
	for i, gql := range []int{58, 63, 58, 63, 58} {
		formTestWrite(t, loop, 70, gql, formTestReset, formTestReset)
		if loop.GraphQLDue() {
			t.Errorf("poll %d, GraphQL at %d%% and REST at 70%%: by GraphQL; want REST throughout", i+1, gql)
		}
		if times, wait := loop.Backoff(ViaREST); times != 1 || wait != 0 {
			t.Errorf("poll %d pauses %d, %d; want 1, 0", i+1, times, wait)
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("auto said %q of a budget with room; want nothing", stderr.String())
	}
}

// rest with REST spent polls by GraphQL at the loop's own pace, whichever reads the poll made, and says so
// once with the reset. Once REST resets it polls by REST, and a new spent budget is said again. If Backoff
// judged REST's budget after such a poll, the loop would sleep to REST's reset.
func TestFormRESTSpent(t *testing.T) {
	loop, stderr := ghrateTestLoop(t, ghrateTestNone)
	loop.Mode = ModeREST
	said := fmt.Sprintf("swarm: loop: GitHub's REST budget is nearly spent (50 of 5000 calls left), so polls read by GraphQL until it resets at %s\n", UTC(formTestReset))
	spent := func(polls ...Via) {
		t.Helper()
		formTestWrite(t, loop, 1, 80, formTestReset, formTestReset)
		for _, via := range polls {
			if !loop.GraphQLDue() {
				t.Errorf("a poll with REST spent reads by REST")
			}
			if times, wait := loop.Backoff(via); times != 1 || wait != 0 {
				t.Errorf("after a poll by %s it pauses %d, %d; want 1, 0", via, times, wait)
			}
		}
	}
	// The poll that spent REST's last calls read by REST.
	formTestWrite(t, loop, 80, 80, formTestReset, formTestReset)
	if loop.GraphQLDue() {
		t.Error("rest with both budgets full reads by GraphQL")
	}
	formTestWrite(t, loop, 1, 80, formTestReset, formTestReset)
	if !loop.LeavesREST() {
		t.Error("LeavesREST = false once REST is spent; want true")
	}
	if times, wait := loop.Backoff(ViaREST); times != 1 || wait != 0 {
		t.Errorf("after the poll that spent REST it pauses %d, %d; want 1, 0", times, wait)
	}
	spent(ViaGraphQL, ViaBoth, ViaREST)
	if got := stderr.String(); got != said {
		t.Errorf("three polls said %q; want once %q", got, said)
	}
	if loop.LeavesREST() {
		t.Error("LeavesREST = true after a poll by GraphQL; want false")
	}
	formTestWrite(t, loop, 1, 80, ghrateTestNow-1, formTestReset)
	if loop.GraphQLDue() {
		t.Error("REST has reset, and the poll still reads by GraphQL")
	}
	spent(ViaGraphQL)
	if got := stderr.String(); got != said+said {
		t.Errorf("a second spent budget said %q; want the line again", got)
	}
}

// With both budgets spent rest reads by REST, as the other modes do: it does not say it reads by GraphQL,
// and it waits for whichever resets first.
func TestFormBothSpent(t *testing.T) {
	loop, stderr := ghrateTestLoop(t, "gql-sooner")
	loop.Mode = ModeREST
	if loop.GraphQLDue() || stderr.Len() != 0 {
		t.Errorf("both spent: last %s, said %q; want REST and nothing said", loop.last, stderr.String())
	}
	if _, wait := loop.Backoff(ViaREST); wait != 305 || !strings.Contains(stderr.String(), "when GraphQL's resets") {
		t.Errorf("wait %d, said %q; want 305, to GraphQL's reset", wait, stderr.String())
	}
}

// auto says a spent budget once, as the other modes do, and pauses by the budget its next poll spends. A
// poll that chose GraphQL and read by REST too slows for REST's low budget.
func TestFormAutoPauses(t *testing.T) {
	loop, stderr := ghrateTestLoop(t, ghrateTestNone)
	loop.Mode = ModeAuto
	formTestWrite(t, loop, 15, 18, formTestReset, formTestReset)
	loop.GraphQLDue()
	formTestWrite(t, loop, 5, 50, formTestReset, formTestReset)
	for via, want := range map[Via]int{ViaGraphQL: 1, ViaBoth: 4, ViaREST: 4} {
		if times, wait := loop.Backoff(via); times != want || wait != 0 {
			t.Errorf("GraphQL chosen, REST at 5%%, via %s: %d, %d; want %d, 0", via, times, wait, want)
		}
	}
	formTestWrite(t, loop, 50, 1, formTestReset, formTestReset)
	for range 3 {
		if loop.GraphQLDue() {
			t.Error("auto with GraphQL spent reads by GraphQL")
		}
	}
	if got := strings.Count(stderr.String(), "GraphQL budget is nearly spent"); got != 1 {
		t.Errorf("three polls with GraphQL spent said it %d times: %q", got, stderr.String())
	}
	// Its last form is REST; GraphQL now leads by 11 points, so the next poll is GraphQL's, at 2 pauses.
	formTestWrite(t, loop, 5, 16, formTestReset, formTestReset)
	if times, _ := loop.Backoff(ViaREST); times != 2 {
		t.Errorf("the next poll is GraphQL's at 16%%: %d intervals; want 2", times)
	}
}

// wait --lead does not sleep to REST's reset while GraphQL has room, and with both spent it waits for the
// sooner reset. Judged by REST's line alone, the first two rows would wait 605.
func TestFormLeadBackoff(t *testing.T) {
	for _, c := range []struct {
		name      string
		rest, gql int
		gqlReset  int64
		times     int
		wait      int64
	}{
		{"REST spent, GraphQL with room", 1, 80, formTestReset, 1, 0},
		{"REST spent, GraphQL reset", 1, 1, ghrateTestNow - 1, 1, 0},
		{"REST spent, GraphQL low", 1, 15, formTestReset, 2, 0},
		{"both spent, GraphQL's sooner", 1, 1, formTestReset - 300, 1, 305},
		{"both spent, REST's sooner", 1, 1, formTestReset + 300, 1, 605},
		{"REST low, GraphQL spent", 15, 1, formTestReset, 2, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			loop, _ := ghrateTestLoop(t, ghrateTestNone)
			formTestWrite(t, loop, c.rest, c.gql, formTestReset, c.gqlReset)
			if times, wait := loop.Backoff(ViaLead); times != c.times || wait != c.wait {
				t.Errorf("Backoff(ViaLead) = %d, %d; want %d, %d", times, wait, c.times, c.wait)
			}
		})
	}
}

// Until the mark's time GraphQL is spent whatever gh-rate says of it, in every mode, for a single read and
// for a loop, which names the mark's time and a budget with no line as no points. A mark that has passed, or
// is over 61 minutes ahead, is none. If the rule read gh-rate alone, this goes red.
func TestFormMark(t *testing.T) {
	const none = "no points"
	for _, c := range []struct {
		name  string
		mark  int64 // seconds from now
		line  string
		want  Form
		saidL string // what the loop says is left
	}{
		{"ahead, no line", 300, "", FormREST, none},
		{"ahead, a line with room", 300, "graphql 3247 5000 1700003000\n", FormREST, "0 of 5000 points"},
		{"an hour ahead", 3660, "", FormREST, none},
		{"over 61 minutes ahead", 3661, "", FormGraphQL, ""},
		{"passed", 0, "", FormGraphQL, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			loop, stderr := ghrateTestLoop(t, ghrateTestNone)
			for path, text := range map[string]string{loop.File.Path: c.line,
				filepath.Join(filepath.Dir(loop.File.Path), "gh-graphql-spent"): fmt.Sprintf("%d\n", ghrateTestNow+c.mark)} {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, mode := range []Mode{ModeGraphQL, ModeAuto, ""} {
				if got := loop.File.Form(mode, "", ghrateTestNow); got != c.want {
					t.Errorf("Form(%q) = %s; want %s", mode, got, c.want)
				}
			}
			said := ""
			if c.want == FormREST {
				said = fmt.Sprintf("swarm: loop: GitHub's GraphQL budget is nearly spent (%s left), so polls read by REST until it resets at %s\n",
					c.saidL, UTC(ghrateTestNow+c.mark))
			}
			if due := loop.GraphQLDue(); due != (c.want == FormGraphQL) || stderr.String() != said {
				t.Errorf("the loop reads by GraphQL %v and says %q; want %s and %q", due, stderr.String(), c.want, said)
			}
		})
	}
}
