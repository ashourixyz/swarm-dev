package brief

import (
	"os"
	"testing"
)

// conductStopCase is one recorded run of a bash rule: the _rule name and arguments, and the file under
// testdata/conduct_stop holding what bash printed, or the text itself when file is empty.
type conductStopCase struct {
	name       string
	args       []string
	file, text string
}

// conductStopCases are bash's stop_rule, fix_running, base_stop and review_rule runs, recorded at
// 158a6edc by sourcing the functions from bin/lib/build.sh, with CFG_merge set to the merge argument
// and the plugin root to /plug, stdout written to the case's file. stop_rule takes one branch for an epic or
// the backlog and one for merge = agent or not, so each pair has its case.
var conductStopCases = []conductStopCase{
	{name: conductStopRuleName, args: []string{"e", "human"}, file: "stop-e-human.txt"},
	{name: conductStopRuleName, args: []string{"e", "agent"}, file: "stop-e-agent.txt"},
	{name: conductStopRuleName, args: []string{"backlog", "human"}, file: "stop-backlog-human.txt"},
	{name: conductStopRuleName, args: []string{"backlog", "agent"}, file: "stop-backlog-agent.txt"},
	{name: conductStopFixName, text: "(a fix-main story you started counts as running until its PR merges)"},
	{name: conductStopBaseName, text: "CI on the base timed out, or is red with no `fix-main:` line"},
	{name: conductStopReviewName, file: "review.txt"},
}

func TestConductStopRules(t *testing.T) {
	for _, c := range conductStopCases {
		t.Run(c.name+" "+c.file, func(t *testing.T) {
			want := c.text
			if c.file != "" {
				data, err := os.ReadFile("testdata/conduct_stop/" + c.file)
				if err != nil {
					t.Fatal(err)
				}
				want = string(data)
			}
			r, ok := Lookup(c.name)
			if !ok || len(c.args) != r.Arity {
				t.Fatalf("the table holds %s: %v, taking %d arguments; the case gives %d", c.name, ok, r.Arity, len(c.args))
			}
			out, warn := r.Text(Input{Home: "/plug"}, c.args)
			if out != want || warn != "" {
				t.Errorf("_rule %s %q:\ngot  %q\nwant %q\nwarn %q", c.name, c.args, out, want, warn)
			}
		})
	}
}
