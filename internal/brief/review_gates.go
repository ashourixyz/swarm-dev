package brief

import (
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/review"
)

// This file is the review brief's round line and its last gates, once bin/lib/build.sh's
// round line, codex_loop_gate, follow_moved and the bash brief's choice between the codex loop and
// the review bot, each giving what the bash printed, byte for byte, but for the round line's first
// sentence, which the bash never had, as it had no RedRunsEarly. testdata/review_gates/ holds the texts
// that review_gates_test.go compares them with. ReviewBrief (review.go) runs
// them, and _rule's round-line row (review.go) runs RoundLine for review-agent --next.

// ReviewGates is what the round line and the gates read, each as bash holds it: Codex, BuilderCodex,
// ReviewVerify and DemoteKinds are the CFG_ settings of the same names, CapRound is CAP_ROUND and
// CodexMinutes codex_minutes. Store, Board (BOARD) and Project (PROJECT_DIR) read a story's risk: line.
type ReviewGates struct {
	Store                     iface.Store
	Board, Project            string
	Codex, BuilderCodex       string
	ReviewVerify, DemoteKinds string
	CapRound, CodexMinutes    int
}

// reviewGatesFull is the review_verify value that lets round 1 run tests.
const reviewGatesFull = "full"

// reviewGatesHigh is the risk: value that a codex skip alone does not pass.
const reviewGatesHigh = "high"

// reviewGatesTrust is the round line's words for a round that trusts CI.
const reviewGatesTrust = "trust CI for the tests; run no local test suite and no mutation run."

// reviewGatesRedRuns starts the round line: the brief gives the command once (RedRunsEarly), and each
// round, review-agent --next's too, is told to run it.
const reviewGatesRedRuns = "Start this round, before its gates, with the early red-run pass your brief gives (`_red-runs --early`), unless this round has run it already.\n"

// RedRunsEarly is the review brief's early red-run pass for story slug and its PR url, with swarm the
// brief's swarm.sh and the project in front. ReviewBrief puts it ahead of the green step, so a red run
// that is done closes without waiting for the PR's own checks. It ends with a newline.
func RedRunsEarly(slug, url, swarm string) string {
	return "At the start of each round, before anything else in it, run `" + swarm + " _red-runs --early " + slug + " " + url + "`.\n" +
		"It closes each open red run of the story (a do-not-merge PR that shows a new test going red) whose checks\n" +
		"have finished with at least one failed. One it prints as `left open:` waits for a later round or the pass\n" +
		"step: it is no finding, so go on whatever it prints or exits.\n"
}

// RoundLine is `_rule round-line <round>`: the early red-run pass, the round's gates and that the agent runs no codex, whether
// it may run tests (review_verify), from CapRound the round cap, and before it the demote_kinds line.
// It ends with a newline.
func (g ReviewGates) RoundLine(round int) string {
	n := strconv.Itoa(round)
	var b strings.Builder
	b.WriteString(reviewGatesRedRuns)
	if off, _ := (Rules{Codex: g.Codex, BuilderCodex: g.BuilderCodex}).rulesCodexOff(); off != "" {
		why := "codex is off"
		if g.Codex != rulesOff {
			why += " for builders"
		}
		b.WriteString("This is review round " + n + " of the story: its gates are the green step, the dropped-lines check and the review bot's comments, and you run no codex: " + why + ".\n")
	} else {
		b.WriteString("This is review round " + n + " of the story: its gates are the green step, the dropped-lines check and the PR body's codex loop, and you run no codex: the builder ran it.\n")
	}
	switch {
	case g.ReviewVerify != reviewGatesFull:
		b.WriteString("Tests (review_verify = ci): " + reviewGatesTrust + "\n")
	case round == 1:
		b.WriteString(`Tests (review_verify = full): on this round, round 1, you may run the project's tests for the
files the PR changes, as its AGENTS.md or Makefile selects them, never its whole suite, and check the
builder's mutation proofs: each FAIL line its PR body pastes names a test the diff adds or changes, and
any proof you run again breaks the fix in a copy of this worktree, never here. Leave this worktree as
you found it: delete any file the tests wrote, so ` + "`git status --porcelain`" + ` prints nothing at the
end-of-review check. Rounds 2 and later run no tests of their own.
`)
	default:
		b.WriteString("Tests (review_verify = full, round " + n + "): from round 2 on, " + reviewGatesTrust + "\n")
	}
	if round >= g.CapRound {
		b.WriteString("Round cap (from round " + strconv.Itoa(g.CapRound) + `): of the findings that are real and inside the story,
send the builder only a regression this PR introduces or a line now false about the code; this
replaces the rule that each of them is to fix. Decline the rest as deferred: rebut them in the PR with
the other declined ones, and log each with ` + "`--declined deferred` and no `--because`" + `, since holding
it back is your call, not the builder's.
`)
	} else if g.DemoteKinds != "" {
		b.WriteString("Demoted kinds (demote_kinds = " + g.DemoteKinds + `):
of the findings that are real and inside the story, send the builder one of kinds ` + strings.ReplaceAll(g.DemoteKinds, ",", ", ") + `
only when it is a regression this PR introduces or a line now false about the code; this replaces the
rule that each of them is to fix. Decline the rest of those kinds as deferred: rebut them in the PR
with the other declined ones, and log each with ` + "`--declined deferred` and no `--because`" + `, since
holding it back is your call, not the builder's.
`)
	}
	return b.String()
}

// FollowMoved is how the brief follows a PR head that moved under its round, once bash's follow_moved
// <slug> <PR URL> <swarm.sh>: the green step on the new head, then review-agent --next on it, in the
// same session.
func FollowMoved(slug, url, swarm string) string {
	return "run the green step above on the new head, waiting with `" + swarm + " wait-pr --head <that head, from git rev-parse HEAD> " + url +
		"`, then run `" + swarm + " review-agent --next " + slug + " " + url + "` and do the round it prints in this session, as following a moved head says above"
}

// CodexLoopGate is the PR body's codex loop gate, once bash's codex_loop_gate <slug> <PR URL> <nudge
// file>, with swarm the brief's swarm.sh and the project in front: the PR body records the builder's
// codex loop, or a nudge asks for it once. For a story whose risk: is high a `codex skipped:` line alone
// does not pass. It ends with a newline. A story that is there but cannot be read gets the plain skip
// text, as bash's fm printed nothing, and its error comes back beside it.
func (g ReviewGates) CodexLoopGate(slug, url, nudge, swarm string) (string, error) {
	fm := frontmatter.Reader{Store: g.Store, Board: g.Board, ProjectDir: g.Project}
	risk, _, err := fm.FM(g.Board+"/stories/"+slug+".md", "risk")
	skipped := "A `codex skipped: <why>` line passes this gate too, though no codex reviewed the diff: you still do\nnot read it, and pass the line on instead, as your review's second line and in your reply, so whoever\nmerges sees it."
	if strings.TrimRight(string(risk), "\n") == reviewGatesHigh {
		skipped = "This story is risk: high, so a `codex skipped: <why>`\nline passes this gate only beside a codex run that came back clean or a `reviewed by fallback <model>: <why>`\nline. With the skip as the body's only record of the loop, no reviewer read the diff: you still do not\nread it, and stop with `stopped: no reviewer read the diff of a risk: high story (codex skipped: <why>)`,\nas above, so the merge waits until a reviewer has read it."
	}
	return `Then check the PR body, the round's last gate. The builder ran codex on the diff before it committed,
fixed or declined its findings until a run came back clean, and recorded that loop in the PR body, so
you run no codex of your own and never read the diff. Read the body with
` + "`gh pr view " + url + " --json body --jq .body`" + `. When that read fails, run it once more: a second failure
is no missing loop, so stop with ` + "`stopped: could not read the PR body: <gh's last line>`" + `, as above.
It records the loop when it names a codex run that came back clean, a ` + "`codex skipped: <why>`" + ` line or
a ` + "`reviewed by fallback <model>: <why>`" + ` line.
` + CleanRound + ` So a body whose last round raised only findings it clears that way, each named with
why, records a clean run. One whose last round raised a new P1 or P2 records none.
When it has none of them, nudge the builder, which is no round: write ` + nudge + ` as the green step says,
asking it to add its codex loop to the PR body with ` + "`gh pr edit " + url + " --body-file <file>`" + ` and to
change no code, run ` + "`" + swarm + " tell " + slug + " nudge " + nudge + "`" + `, and wait for it with
` + "`" + swarm + " wait --stall --past <HEAD before the tell> " + slug + "`" + `, as above.
When the last round raised a new P1 or P2, the nudge asks instead that the builder fix it or decline
it with a reason, run codex again, and record the round that comes back clean. On ` + "`pushed <sha>`" + `, the head
moved: ` + FollowMoved(slug, url, swarm) + `. Otherwise read the body again: with the loop there now, go
on. Send this nudge once in this session: when the body still records no loop after it, on that head
or one pushed since, stop with ` + "`stopped: the PR body records no codex loop`" + `, as above.
` + skipped + "\n", err
}

// Gate is the review brief's last gate: with codex off for builders (codex = off or builder_codex = off)
// review.BotGate on head, else CodexLoopGate, and then, either way, review.ThreadsGate, so the wiring
// makes no choice. swarm is the brief's swarm.sh with the project in front. It ends with no newline, as
// bash's $( ) left it. CodexLoopGate's error comes back beside the text.
func (g ReviewGates) Gate(slug, url, head, nudge, swarm string) (string, error) {
	var gate string
	var err error
	if off, offFor := (Rules{Codex: g.Codex, BuilderCodex: g.BuilderCodex}).rulesCodexOff(); off != "" {
		gate = review.BotGate{URL: url, Head: head, Swarm: swarm, OffFor: offFor, Off: off, Minutes: g.CodexMinutes}.Text()
	} else {
		gate, err = g.CodexLoopGate(slug, url, nudge, swarm)
		gate = strings.TrimRight(gate, "\n")
	}
	return gate + "\n" + review.ThreadsGate(url, swarm), err
}
