package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/stacktext"
)

// reviewHandoffDir holds bash's recorded runs. They were recorded at 6fe4206a by sourcing
// bin/lib/{agents,reports,build,board,merge,lifecycle,binary}.sh, as tests/review_handoff_gaps_test.sh's
// lib does, with story_conductor stubbed to print conduct-e, MERGE_BASE_ROUNDS 3, CFG_merge and
// MERGE_CI_SECONDS as each case names them, and the binary built from the same commit for
// `_stack-text push` and `_stacked-parents`. Each run's stdout went to <case>.txt:
//
//	review_handoff s1 https://github.com/o/svc/pull/7 <findings> 0123…4567 <swarm.sh>  plain-agent-1800, odd-<merge>-<ci>
//	follow_moved s1 https://github.com/o/svc/pull/7 <swarm.sh>                          follow-plain, follow-odd
//	review_stack_note s1 main, review_stack_note s2 main                                stack-two, stack-none
//
// events.tsv held an ok `stacked` row of s1 on pa and pb and an ok story row after it, and none of s2.
const reviewHandoffDir = "testdata/review_handoff"

// reviewHandoffURL and reviewHandoffHead are the PR and the reviewed head every recorded run names.
const (
	reviewHandoffURL  = "https://github.com/o/svc/pull/7"
	reviewHandoffHead = "0123456789abcdef0123456789abcdef01234567"
)

// reviewHandoffPath is one project the runs were recorded under: its findings file, the brief's swarm.sh
// call as review_brief quotes it, and the follow_moved file recorded for that call. odd's project path
// holds a space and an apostrophe, so the quoting of the pass's move aside shows.
type reviewHandoffPath struct{ findings, swarm, follow string }

var (
	reviewHandoffPlain = reviewHandoffPath{"/p/proj/.swarm/reviews/s1.md", "SWARM_PROJECT=/p/proj /plug/bin/swarm.sh", "follow-plain"}
	reviewHandoffOdd   = reviewHandoffPath{"/p r/it's proj/.swarm/reviews/s1.md",
		`SWARM_PROJECT=/p\ r/it\'s\ proj /plug\ in/bin/swarm.sh`, "follow-odd"}
)

// reviewHandoffRead is the recorded file <name>.txt.
func reviewHandoffRead(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(reviewHandoffDir, name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// reviewHandoffCases are the recorded review_handoff runs: the file, the project, merge and
// MERGE_CI_SECONDS.
var reviewHandoffCases = []struct {
	file  string
	path  reviewHandoffPath
	merge string
	ci    int
}{
	{"plain-agent-1800", reviewHandoffPlain, "agent", 1800},
	{"odd-agent-1800", reviewHandoffOdd, "agent", 1800},
	{"odd-agent-600", reviewHandoffOdd, "agent", 600},
	{"odd-human-1800", reviewHandoffOdd, "human", 1800},
	{"odd-human-600", reviewHandoffOdd, "human", 600},
}

// reviewHandoffArgs is the HandoffArgs one recorded run had.
func reviewHandoffArgs(t *testing.T, path reviewHandoffPath, merge string, ci int) HandoffArgs {
	return HandoffArgs{
		Slug: "s1", PR: reviewHandoffURL, Findings: path.findings, Head: reviewHandoffHead, Swarm: path.swarm,
		Conductor: "conduct-e", Follow: reviewHandoffRead(t, path.follow), Merge: merge,
		CIMinutes: ci / 60, BaseRounds: 3,
	}
}

// TestHandoffRecorded wants bash's bytes from each recorded run: a dropped grants line, a findings path
// left unquoted in the move aside, or any other sentence that drifts from review_handoff goes red.
func TestHandoffRecorded(t *testing.T) {
	for _, c := range reviewHandoffCases {
		t.Run(c.file, func(t *testing.T) {
			want := reviewHandoffRead(t, c.file)
			if got := Handoff(reviewHandoffArgs(t, c.path, c.merge, c.ci)); got != want {
				t.Errorf("Handoff for %s:\ngot  %q\nwant %q", c.file, got, want)
			}
		})
	}
}

// TestHandoffRecordedHoldsAdditions checks the recordings themselves hold each addition the story's
// re-read lists, under merge = agent and human, so a recording made from a bash that lacked one
// cannot pass for the text. Each phrase is written out here, not taken from review_handoff.go.
func TestHandoffRecordedHoldsAdditions(t *testing.T) {
	sw := reviewHandoffOdd.swarm
	phrases := []string{
		"run `" + sw + " _red-runs s1 " + reviewHandoffURL + "`",
		"prints as `not closed:`: put that line in your reply",
		"first run `" + sw + " _pr-ready s1 " + reviewHandoffURL + "`",
		"When it exits 5 (`not marked ready:`",
		"hand nothing on: send the conductor the stop note",
		"(exit 3), run it once more",
		"first run `" + sw + " wait-pr --head <that head> " + reviewHandoffURL + "` in the background",
		"When merge refuses with `base merge unchecked:`",
		"run `" + sw + " review-agent --next s1 " + reviewHandoffURL + "` at once, with no nudge first",
		"the base named in place of <base>: " + stacktext.BaseMergePush("<base>"),
		"When merge refuses with `the head <sha> is not green`",
		"When it refuses with `marked ready for review:`",
		"When merge refuses with `held:`, the user merges the PR",
		"so write no stop note",
		"`review-s1 passed on " + reviewHandoffHead + ": <that held: line>`",
		"run `" + sw + " tell conduct-e note /p r/it's proj/.swarm/reviews/s1.held.md`",
	}
	// grants' held: reason is passed on only where grants runs: under merge = human.
	human := append(phrases[:len(phrases):len(phrases)], "When it prints a `held:` line, put that line in your reply")
	for file, want := range map[string][]string{"odd-agent-1800": phrases, "odd-human-1800": human} {
		text := strings.Join(strings.Fields(reviewHandoffRead(t, file)), " ")
		for _, p := range want {
			if !strings.Contains(text, p) {
				t.Errorf("%s lacks %q", file, p)
			}
		}
	}
}

// TestStackNoteRecorded wants bash's bytes for a story stacked on two parents, and nothing for one
// stacked on none: a note printed with no parents goes red.
func TestStackNoteRecorded(t *testing.T) {
	for _, c := range []struct{ file, parents string }{{"stack-two", "pa pb"}, {"stack-none", ""}} {
		if got, want := StackNote(c.parents, "main"), reviewHandoffRead(t, c.file); got != want {
			t.Errorf("StackNote(%q, main):\ngot  %q\nwant %q", c.parents, got, want)
		}
	}
}
