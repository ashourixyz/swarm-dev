package brief

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/leadagents"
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

// conductStopBetween is the text of s between the first before and the next after, and fails the test
// when s lacks either.
func conductStopBetween(t *testing.T, s, before, after string) string {
	t.Helper()
	_, rest, ok := strings.Cut(s, before)
	text, _, end := strings.Cut(rest, after)
	if !ok || !end {
		t.Fatalf("the brief has no text between %q and %q", before, after)
	}
	return text
}

// TestConductStopMergeNote follows the brief a conductor gets: a refused merge's note, at the path the
// to-lead paragraph prints with the topic the review rule gives, is one wait --lead's note: line reads.
// It goes red if the topic is not merge-<slug>, or the path is not one ToLeadLines looks at.
func TestConductStopMergeNote(t *testing.T) {
	const epic, slug, refusal = "e", "wl-x", "merge unconfirmed (OPEN)"
	in := conductInput(t, conductCase{epic: epic})
	out, _ := ConductBrief(in, epic, conductInbox(in, epic))
	path := conductStopBetween(t, out, "To reach the lead between reports, write ", " with\n")
	topic := conductStopBetween(t, strings.ReplaceAll(out, "\n", " "), "write the lead a to-lead note (its path is below) with topic `", "`")
	note := strings.NewReplacer("<topic>", strings.ReplaceAll(topic, "<slug>", slug)).Replace(path)
	if want := in.Project + "/.swarm/inbox/to-lead-e-merge-wl-x.md"; note != want {
		t.Errorf("the brief's note for a refused merge of %s is %s; want %s", slug, note, want)
	}
	if err := os.MkdirAll(filepath.Dir(note), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note, []byte(refusal+"\nhttps://github.com/o/r/pull/1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []string{"note: " + note + ": " + refusal + ", exit: read it, then delete it"}
	if got := leadagents.ToLeadLines(in.Store, in.Project); !slices.Equal(got, want) {
		t.Errorf("ToLeadLines = %q; want %q", got, want)
	}
}

// TestConductStopTellNote follows the brief a conductor gets: a refused tell goes to the lead at once as
// a to-lead note, with topic tell-<slug>, in every variant of the brief. It goes red if the brief drops
// the sentence or names another topic.
func TestConductStopTellNote(t *testing.T) {
	const want = "A refused tell goes to the lead at once too: write a to-lead note with topic `tell-<slug>` and the refusal as its first line"
	for _, c := range conductCases {
		in := conductInput(t, c)
		out, _ := ConductBrief(in, c.epic, conductInbox(in, c.epic))
		if !strings.Contains(strings.ReplaceAll(out, "\n", " "), want) {
			t.Errorf("the brief for %s lacks %q", c.name, want)
		}
	}
}
