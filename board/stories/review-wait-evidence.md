---
kind: code
status: ready
epic: reliability
touches: [internal/reviewwait/evidence.go, internal/reviewwait/evidence_test.go, scripts/test-map.tsv:internal/reviewwait row, internal/reviewloops/loops.go:round ends]
estimate_lines: 190
easy: false
---

# A rules package gives each PR's review-wait causes as stretches, from explicit records only

A new rules package, internal/reviewwait: no process start, no file, no clock (AGENTS.md Go layers). It takes events.tsv's bytes, a story's slug and PR URL, and the PR's merges of main with their commit times, and gives the stretches of each cause. Stacked: from the PR's `stacked` event (`ok (on <parent>)`) to the parent's `merge <parent> ok`. Rounds: from a `review-agent <slug> ok` start to that round's `review-finished`. Stopped, from explicit stop evidence only: a review agent's `pane-closed` (role=review and slug=<slug>) with no review-finished for its round, or a `tell:nudge` or `tell:resume` to that review agent; it runs to the next review-agent start or review-finished. A silent agent is not a stop: a start with no finish and no stop evidence before the next start or the hand-off is `quiet`, a named remainder, never stopped and never rounds. Merges: from each merge of main into the branch to the next review-agent start or the hand-off. A merge-in's CI on an earlier head is inside those minutes, since TimeInState counts only the head's checks as CI; the head's own CI stays in ci_min. The point a PR first needed the base is recorded nowhere, so it is not a cause. Pane closes are logged from v0.30.1 (internal/sections/flow_panes.go:50-52), so before that a close cannot be told from a quiet agent: give that coverage per PR, so the section shows those minutes as not logged, never as 0 stopped. Match exact records: a review agent's events by their slug and role fields, or by its full name review-<slug>; a tell to a name that is also some story's slug is no evidence. Give the causes' order for overlaps as one constant the section passes to the allocator: stopped, rounds, stacked, merges, then quiet and the other remainders. Read the event kinds as internal/outcomesjoin/waits.go and the flow sections already parse events.tsv.

Codex on the plan PR: a round that returns findings ends at its `tell:findings` line (internal/reviewloops/loops.go), while `review-finished` comes only on a passing `review --head` hand-off (bin/lib/board.sh mark_review). So a start, then a findings delivery, then the next round is two rounds of review work, never a quiet agent: count a `tell:findings` line as a round's end.

**Done when:**
- Go tests in internal/reviewwait, one per cause: a stacked PR's stretch runs to its parent's merge; a round runs from its start to its finish; a pane close with no finish starts a stopped stretch that ends at the next start; a merge of main runs to the next review-agent start.
- A review agent quiet for 40 minutes that then writes review-finished gives one rounds stretch and no stopped minutes.
- A start with no finish and no stop evidence gives a quiet stretch, never stopped.
- A PR from before v0.30.1 is marked not logged for stops, and a PR after it is not, in one mixed test.
- A nudge to a name that is also a story's slug gives no stopped stretch.
- Each test goes red when its rule is broken: the quiet rule counted as stopped, the slug match loosened to a prefix, or the coverage mark dropped, proved on a worktree copy.
- go test ./internal/layers/ passes with the new package.
- A case with two rounds, the first ending on a `tell:findings` line and the second on `review-finished`, counts both in the rounds part and none as quiet; with the `tell:findings` end removed, it goes red.
