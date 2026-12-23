---
kind: code
status: blocked
epic: after-ports-lead-items
depends_on: [stage3-exit]
needs: "stage3-exit: the last stage-3 port patch cut, so this brief change merges into the minor (docs/reference-merging.md:1721), and scripts/stage-from.txt on stage 4 (its step 11) for the allow entry's folder"
touches: ["internal/brief/conduct_stop.go:conductStopReview refused-merge clauses", "internal/brief/conduct_stop_test.go:merge note name case", "internal/brief/testdata/conduct/e-human.txt:review rule", "internal/brief/testdata/conduct/e-agent.txt:review rule", "internal/brief/testdata/conduct/e-goal-sign.txt:review rule", "internal/brief/testdata/conduct/e-ladder.txt:review rule", "internal/brief/testdata/conduct/e-bare.txt:review rule", "internal/brief/testdata/conduct/e-max-load.txt:review rule", "internal/brief/testdata/conduct/backlog-human.txt:review rule", "internal/brief/testdata/conduct/backlog-agent.txt:review rule", "internal/brief/testdata/conduct_stop/review.txt:refused-merge clauses", "tests/epic_layout_test.sh:review paragraph checks", "docs/reference-lead.md:A review agent's stop note refused merge lines", "docs/reference-lead.md:A conductor's note to the lead paragraph", "commands/swarm.md:note: line rule", "scripts/allow/stage-4/conductor-merge-note.md"]
estimate_lines: 170
easy: false
---

# A conductor sends the lead a refused merge as a to-lead note, at once

Needs stage3-exit: stage 3's last port patch is cut, so this brief change merges into v0.49.0 (docs/reference-merging.md:1721).
scripts/stage-from.txt is then on stage 4 (its step 11), the folder of this story's allow entry.

No new command, the lead's decision: the to-lead note already exists.
The conductor's brief names `<project>/.swarm/inbox/to-lead-<epic>-<topic>.md` (internal/brief/conduct.go:123-125), and wait --lead prints its `note:` line on the next poll (internal/leadagents/tolead.go:33-45, tests/wait_lead_agents_test.sh:128-136).

Change conductStopReview's refused-merge clauses (internal/brief/conduct_stop.go:131-140). Each of these goes to the lead at once, as a to-lead note with topic `merge-<slug>` and the refusal as its first line, and stays in the report too:
- a refusal that ends `run merge --head <sha> <PR URL> again` (:134-135)
- an `unconfirmed` merge (:138)
- a base red or timed out after the merge (:138-139)

The other report-only items, a second stop, a story held for the lead, a refused tell and a failed step-up (:139-140), are unchanged.

Goldens: update internal/brief/testdata/conduct/*.txt and conduct_stop/review.txt, and only those.
The stacked goldens under testdata/conduct_rules/ and testdata/review_handoff/ hold none of conductStopReview's text on main: review_handoff's `run merge --head` lines are the review agent's own brief. So they stay out of touches, and the Done when fails the PR if one changes.

Update both of tests/epic_layout_test.sh's review-paragraph checks that hold the old text:
- the dequeued and merge-hold check, whose fourth `has` asserts the old sentence that an unconfirmed merge or a base red or timed out after it goes in the report for the lead (:251-252)
- the run-merge-again check (:256-257)

Docs, in this PR, each a line of its own:
- docs/reference-lead.md:910-914 says how a refused merge reaches the lead today: a review agent's stop note gives `stopped:`, a held merge gives `merge:`, and an `unconfirmed` one goes to the lead.
  A new line there says the lead may now get a conductor's `note:` line for the same PR as well.
  One is the review agent's account and the other the conductor's, and the lead acts on the refusal once.
- docs/reference-lead.md's conductor-note paragraph (:1047-1059) gains a line: a conductor sends a refused merge this way, with topic `merge-<slug>`.
- commands/swarm.md's `note:` rule (:565-567) gains a line: a `note:` line for a refused merge and a `stopped:` or `merge:` line for the same PR are one refusal, so act once and delete the note.

The prompt text differs in every conduct fixture: add scripts/allow/stage-4/conductor-merge-note.md with those hunks (scripts/allow/stage-3/to-lead-notes.md is the model).
Mutation proofs on a worktree copy without .git.

**Done when:**
- (1) go test ./internal/brief/:
  - For each of the three refused merges, the conductor's brief tells it to write the to-lead note with topic `merge-<slug>` and the refusal as its first line, and still to name it in its report.
  - The second stop, lead hold, refused tell and failed step-up sentence is unchanged.
  - Every golden under internal/brief/testdata/conduct/ and conduct_stop/ matches.
- (2) A Go test in internal/brief/conduct_stop_test.go takes the note's path as ConductBrief prints it for a sample project and epic, with topic `merge-<sample slug>`.
  It writes a note there whose first line is a refusal, and gets `note: <that path>: <the refusal>, exit: read it, then delete it` from leadagents.ToLeadLines.
- (3) tests/epic_layout_test.sh's two review-paragraph checks pass on the new text and fail on main's; tests/wait_lead_agents_test.sh's `note:` case passes unchanged.
- (4) On a worktree copy without .git, dropping the to-lead clause from conductStopReview turns a golden and an epic_layout check red, and a topic other than `merge-<slug>` turns the path test red. The PR quotes the FAIL lines.
- (5) `git diff --name-only origin/main` names no file under internal/brief/testdata/ but conduct/*.txt and conduct_stop/review.txt.
- (6) docs/reference-lead.md says a conductor sends a refused merge this way, and that the lead acts once on a `note:` line and a `stopped:` or `merge:` line for the same PR; commands/swarm.md says the same to the lead.
- (7) diff-run passes with the allow entry. gofmt -l . prints nothing. go vet ./..., errcheck, go test ./..., tests/doc_check_test.sh and scripts/select-tests.sh --run pass.
