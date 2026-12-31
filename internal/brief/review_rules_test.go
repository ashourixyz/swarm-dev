package brief

import (
	"os"
	"strings"
	"testing"
)

// reviewRulesIn is the frame bash's runs below had: a project and a plugin root with a space in each, so
// the quoting shows, CAP_ROUND 3 and FINDINGS_LOG_NAME findings.tsv.
var reviewRulesIn = Input{Home: "/plug in", Project: "/p r/proj", CapRound: 3, FindingsLog: "/p r/proj/.swarm/findings.tsv"}

// reviewRulesCase is one recorded run of a bash rule: the _rule name and arguments, and the file under
// testdata/review_rules holding what bash printed, or the text itself when file is empty.
type reviewRulesCase struct {
	name       string
	args       []string
	file, text string
}

// reviewRulesCases are bash's finding_rule, dropped_lines_cmd and dropped_lines_rule runs, recorded at
// c616400a by sourcing the three functions from bin/lib/build.sh with PROJECT_DIR, SWARM_HOME, CAP_ROUND
// and FINDINGS_LOG_NAME as reviewRulesIn has them, stdout written to the case's file. The URL cases show
// each of the three expansions dropped_lines_cmd took the owner/repo and number with.
var reviewRulesCases = []reviewRulesCase{
	{name: reviewRulesFindingName, file: "finding.txt"},
	{name: reviewRulesDroppedCmdName, args: []string{"https://github.com/o/r/pull/7", "abc123", "main"}, file: "dropped-lines-cmd.txt"},
	{name: reviewRulesDroppedCmdName, args: []string{"https://ghe.example/a/b/pull/12", "h", "b"},
		text: `SWARM_PROJECT=/p\ r/proj /plug\ in/bin/swarm.sh dropped-lines a/b 12 h b`},
	{name: reviewRulesDroppedCmdName, args: []string{"https://github.com/o/r/pull/pull/9", "h", "b"},
		text: `SWARM_PROJECT=/p\ r/proj /plug\ in/bin/swarm.sh dropped-lines o/r/pull 9 h b`},
	{name: reviewRulesDroppedCmdName, args: []string{"https://h/o/r t/pull/3", "h", "b"},
		text: `SWARM_PROJECT=/p\ r/proj /plug\ in/bin/swarm.sh dropped-lines o/r t 3 h b`},
	{name: reviewRulesDroppedRuleName, args: []string{"https://github.com/o/r/pull/7", "abc123", "main", "/p r/proj/.swarm/reviews/s.md"},
		file: "dropped-lines.txt"},
}

func TestReviewRules(t *testing.T) {
	for _, c := range reviewRulesCases {
		t.Run(c.name+" "+strings.Join(c.args, " "), func(t *testing.T) {
			want := c.text
			if c.file != "" {
				data, err := os.ReadFile("testdata/review_rules/" + c.file)
				if err != nil {
					t.Fatal(err)
				}
				want = string(data)
			}
			r, ok := Lookup(c.name)
			if !ok || len(c.args) != r.Arity {
				t.Fatalf("the table holds %s: %v, taking %d arguments; the case gives %d", c.name, ok, r.Arity, len(c.args))
			}
			out, warn := r.Text(reviewRulesIn, c.args)
			if out != want || warn != "" {
				t.Errorf("_rule %s %q:\ngot  %q\nwant %q\nwarn %q", c.name, c.args, out, want, warn)
			}
		})
	}
}

// TestReviewRulesFindingNames checks finding_rule's text: it names each --declined reason with what
// it means and each reviewer --reviewer takes, so a reviewer reading the brief logs every finding under
// a reason and a reviewer the outer loop counts.
// Each phrase is written out here, not taken from review_rules.go, so a phrase dropped there goes red.
func TestReviewRulesFindingNames(t *testing.T) {
	text := strings.Join(strings.Fields(reviewRulesFinding(reviewRulesIn)), " ")
	for _, phrase := range []string{
		// The reasons --declined takes.
		"--declined <reason>",
		"<reason> is out-of-scope when the finding is outside the story's touches",
		"nit when it is real but not worth the change",
		"wrong when it is mistaken",
		"deferred when the round cap held it back (from review round 3)",
		"or demote_kinds did",
		// The reviewers --reviewer takes.
		"<who> is the reviewer that first raised it, whoever passed it on",
		"codex for a finding from `swarm.sh codex-review`",
		"(fallback when it printed \"reviewed by fallback\")",
		"ci for the PR review bot's or a `swarm.sh findings` note's",
		"conductor for a line the dropped-lines check printed",
		"lead only for one from the lead's own reading",
		"log it as `--reviewer escaped` against the PR that merged it",
		"A finding declined as deferred that a later round or a fix finds real, and fixes, is logged as escaped too",
		"copied exactly from the deferred row's text",
	} {
		if !strings.Contains(text, phrase) {
			t.Errorf("finding_rule's text lacks %q:\n%s", phrase, text)
		}
	}
}

// TestReviewRulesDroppedOpenParent checks the dropped-lines rule's text on a stacked PR whose parent is
// still open: the review agent waits, with no second run and no nudge, and its stop line has the form
// conductStopReview has the conductor wait on, while any other exit 2 keeps its second run and its nudge.
// Each phrase is written out here, not taken from review_rules.go, so a phrase dropped there goes red.
func TestReviewRulesDroppedOpenParent(t *testing.T) {
	text := strings.Join(strings.Fields(reviewRulesDroppedRule(reviewRulesIn, "https://github.com/o/r/pull/7", "abc123", "main", "/r/s.md")), " ")
	for _, phrase := range []string{
		"Exit 2 with a line that starts `stacked parent open: `:",
		"That is a wait, not a failure: do not run it again, and nudge no builder.",
		"/r/s.md holds `head: <the round's head>`, then `stopped: held: <slug> waits for <parents> to merge`,",
		"Any other exit 2: it could not check. Run it once more first:",
		"A second exit 2 means the round cannot pass. Nudge the builder",
	} {
		if !strings.Contains(text, phrase) {
			t.Errorf("dropped_lines_rule's text lacks %q:\n%s", phrase, text)
		}
	}
}
