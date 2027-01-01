package ghrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// noticeTestGh answers each ask for GraphQL's reset with answer, and counts them.
type noticeTestGh struct {
	answer string
	asks   int
}

func (h *noticeTestGh) Run(context.Context, ...string) iface.GhResult {
	h.asks++
	return iface.GhResult{Stdout: []byte(h.answer)}
}

// noticeTestReset is gh's answer with no points left until at.
func noticeTestReset(at int64) string {
	return fmt.Sprintf(`{"data":{"rateLimit":{"remaining":0,"resetAt":%q}}}`, UTC(at))
}

// noticeTest is a project's .swarm/ over a clock the test moves.
type noticeTest struct {
	t   *testing.T
	dir string
	now int64
	gh  noticeTestGh
}

func noticeTestNew(t *testing.T) *noticeTest {
	return &noticeTest{t: t, dir: t.TempDir(), now: ghrateTestNow}
}

// write puts text in the file name, and removes the file when text is empty.
func (n *noticeTest) write(name, text string) {
	n.t.Helper()
	path := filepath.Join(n.dir, name)
	if err := os.RemoveAll(path); err != nil {
		n.t.Fatal(err)
	}
	if text == "" {
		return
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		n.t.Fatal(err)
	}
}

// line is what a command that ends now says under mode.
func (n *noticeTest) line(mode Mode) string {
	s := store.Files{}
	return Notice{Budgets: File{Store: s, Path: filepath.Join(n.dir, "gh-rate")}, Mode: mode, Said: filepath.Join(n.dir, "gh-switched"),
		Mark: SpentMark{Store: s, Path: filepath.Join(n.dir, "gh-graphql-spent"), Now: func() time.Time { return time.Unix(n.now, 0) }},
	}.Line(context.Background(), &n.gh)
}

// noticeTestLine is the line for a budget spent until at.
func noticeTestLine(from string, at int64, to string) string {
	return "GitHub's " + from + " budget is spent until " + UTC(at) + ", so reads go by " + to + " until then"
}

// Each spent budget that reads have left names its own reset and the form they take, and nothing else is
// said. If the mark or the budget file were not read, or the setting ignored, a row goes red.
func TestNoticeNamesTheSpentBudget(t *testing.T) {
	const mark, gql, rest, passed = ghrateTestNow + 1800, ghrateTestNow + 2400, ghrateTestNow + 3000, ghrateTestNow - 1
	rate := func(restLeft int, restReset int64, gqlLeft int, gqlReset int64) string {
		return fmt.Sprintf("%d 5000 %d\ngraphql %d 5000 %d\n", restLeft, restReset, gqlLeft, gqlReset)
	}
	full, noREST, noGraphQL := rate(5000, rest, 5000, gql), rate(99, rest, 5000, gql), rate(5000, rest, 99, gql)
	both := rate(99, rest, 99, gql)
	byREST, byGraphQL := noticeTestLine("GraphQL", gql, "REST"), noticeTestLine("REST", rest, "GraphQL")
	for _, c := range []struct {
		name string
		mode Mode
		rate string
		mark int64 // 0 for none
		want string
	}{
		{"graphql, spent by the mark", ModeGraphQL, full, mark, noticeTestLine("GraphQL", mark, "REST")},
		{"graphql, spent by the mark, no budget file", ModeGraphQL, "", mark, noticeTestLine("GraphQL", mark, "REST")},
		{"graphql, spent by gh-rate", ModeGraphQL, noGraphQL, 0, byREST},
		{"graphql, spent by both: the later", ModeGraphQL, noGraphQL, mark, byREST},
		{"graphql, both budgets spent", ModeGraphQL, both, 0, byREST},
		{"no setting is graphql", "", noGraphQL, 0, byREST},
		{"rest, REST spent", ModeREST, noREST, 0, byGraphQL},
		{"auto, GraphQL spent", ModeAuto, noGraphQL, 0, byREST},
		{"auto, REST spent", ModeAuto, noREST, 0, byGraphQL},
		{"auto, both spent", ModeAuto, both, 0, byREST},
		{"auto, REST has more room", ModeAuto, rate(5000, rest, 100, gql), 0, ""},
		{"auto, GraphQL has more room", ModeAuto, rate(100, rest, 5000, gql), 0, ""},
		{"graphql, REST spent", ModeGraphQL, noREST, 0, ""},
		{"rest, GraphQL spent", ModeREST, noGraphQL, mark, ""},
		{"rest, both spent", ModeREST, both, 0, ""},
		{"rest, both spent, GraphQL by the mark", ModeREST, noREST, mark, ""},
		{"both full", ModeGraphQL, full, 0, ""},
		{"nothing kept", ModeAuto, "", 0, ""},
		{"resets that have passed", ModeAuto, rate(0, passed, 0, passed), passed, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := noticeTestNew(t)
			n.write("gh-rate", c.rate)
			if c.mark != 0 {
				n.write("gh-graphql-spent", fmt.Sprintln(c.mark))
			}
			if got := n.line(c.mode); got != c.want {
				t.Errorf("line %q; want %q", got, c.want)
			}
			if _, err := os.Stat(filepath.Join(n.dir, "gh-switched")); (err == nil) != (c.want != "") {
				t.Errorf("gh-switched: %v; want it written only with a line", err)
			}
			if n.gh.asks != 0 {
				t.Errorf("gh was asked %d times; want none for a reset that is known", n.gh.asks)
			}
		})
	}
}

// Each budget's reset is said once, whatever is said of the other between. If the file kept one reset for
// both, auto would say GraphQL's again after REST's; if it compared no reset, the next hour's would go unsaid.
func TestNoticeSaysEachResetOnce(t *testing.T) {
	n := noticeTestNew(t)
	const first, other, next = ghrateTestNow + 1800, ghrateTestNow + 2400, ghrateTestNow + 5400
	spentGraphQL := func(at int64) string { return fmt.Sprintf("graphql 0 5000 %d\n", at) }
	for i, step := range []struct{ rate, want string }{
		{spentGraphQL(first), noticeTestLine("GraphQL", first, "REST")},
		{spentGraphQL(first), ""},
		{fmt.Sprintf("0 5000 %d\n", other), noticeTestLine("REST", other, "GraphQL")},
		{spentGraphQL(first), ""},
		{fmt.Sprintf("0 5000 %d\n", other), ""},
		{spentGraphQL(next), noticeTestLine("GraphQL", next, "REST")},
	} {
		n.write("gh-rate", step.rate)
		if got := n.line(ModeAuto); got != step.want {
			t.Errorf("step %d: %q; want %q", i, got, step.want)
		}
	}
}

// A mark that may be SpentHold's guess is asked about once: the line names the reset GraphQL gives, or the
// guess when it gives none, and the next command asks nothing. If the guess were said as it stands, the
// reader would be told 5 minutes for a budget spent for 40.
func TestNoticeFindsTheResetOfAHeldMark(t *testing.T) {
	const held, real = ghrateTestNow + 300, ghrateTestNow + 2400
	for _, c := range []struct {
		name, answer string
		want         int64
		asks         int
	}{
		{"GraphQL names it", noticeTestReset(real), real, 1},
		{"GraphQL names none", "", held, limitedAsks},
	} {
		t.Run(c.name, func(t *testing.T) {
			n := noticeTestNew(t)
			n.gh.answer = c.answer
			n.write("gh-graphql-spent", fmt.Sprintln(held))
			first, second := n.line(ModeGraphQL), n.line(ModeGraphQL)
			if want := noticeTestLine("GraphQL", c.want, "REST"); first != want || second != "" || n.gh.asks != c.asks {
				t.Errorf("lines %q and %q after %d asks; want %q, none and %d", first, second, n.gh.asks, want, c.asks)
			}
		})
	}
}

// If the line were given when gh-switched cannot be written, every command of the hour would end with it.
func TestNoticeUnwritableSaysNothing(t *testing.T) {
	n := noticeTestNew(t)
	n.write("gh-rate", fmt.Sprintf("graphql 0 5000 %d\n", ghrateTestNow+1800))
	if err := os.Mkdir(filepath.Join(n.dir, "gh-switched"), 0o700); err != nil { // no file renames over a folder
		t.Fatal(err)
	}
	if got := n.line(ModeGraphQL); got != "" {
		t.Errorf("line %q; want none", got)
	}
}
