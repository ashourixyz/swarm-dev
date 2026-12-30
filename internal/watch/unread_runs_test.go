package watch

import (
	"fmt"
	"strings"
	"testing"
)

// A failed check-runs read is said once for its PR, with gh's words, while the polls go on; another PR's
// failure is said for that PR; and one that fails again after a read that succeeded is said again. If the
// loop stopped keeping which PRs it said (it would say #2 on the second poll too), kept one flag for
// them all, forgot to clear it, or ended at a failed read, this goes red.
func TestLoopSaysAnUnreadRunsReadOnce(t *testing.T) {
	const other = "2234567890abcdef1234567890abcdef12345678"
	running := Runs{Total: 1, Unrun: 1}
	polls := []map[string]Runs{ // the heads whose read succeeds, by poll
		{other: running},
		{},
		{loopTestSha: running},
		{},
	}
	g := loopTestNew(t)
	g.stop = len(polls)
	two := loopTestRow(Mergeable, 0, 0)
	two.Counted = false
	three := two
	three.Number, three.Head, three.Branch = 3, other, "story/z"
	g.reads.rest = []loopTestList{{rows: []Row{two, three}}}
	g.reads.merge = map[int]string{2: Mergeable, 3: Mergeable}
	g.reads.onREST = func() { g.reads.runs = polls[g.reads.count("rest "+loopTestRepo)-1] }
	loopTestCanceled(t, g.run())
	said := ""
	for _, n := range []int{2, 3, 2} {
		said += fmt.Sprintf("swarm: watch: gh cannot read o/svc #%d's check runs (gh: HTTP 502); counting them as unknown until a read succeeds\n", n)
	}
	_, got, _ := strings.Cut(g.err.String(), "\n") // past the line on GraphQL's own failure
	loopTestIs(t, said, got)
	loopTestNone(t, g.out.String())
	if n := g.reads.count("runs " + loopTestSha); n != len(polls) {
		t.Errorf("#2's check runs were read %d times; want one a poll, %d", n, len(polls))
	}
}
