---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [foundation-exit, port-next]
needs: the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [tests/events_tail_lead_test.sh:fixture_reads user_merges check]
estimate_lines: 120
easy: true
---

# events_tail_lead_test.sh's user_merges check drives wait --lead from outside

Needs no story. P2 step 1 for the one inside-reaching check this epic's deletes break: tests/events_tail_lead_test.sh's fixture_reads calls user_merges with get_fm and costs_tag stubbed (:75-86). Rewrite that check only: in PLAIN and TAILED, each target in review gets a stop note past SWARM_STOP_GRACE=0 and a herdr stub with an empty list, under merge = agent; one `swarm.sh wait --lead` per project; compare the stopped: lines (a stopped: line is missing exactly when user_merges is true, bin/lib/lifecycle.sh:3561). build_started, top_rung_since, stepped_up_since and tell_stuck stay as they are (port-reports' and port-step-up's). Its tests.tsv row stays port-reports'. step-up-tests-outside (port-step-up, downstream) touches the same fixture_reads part and owes a depends_on on this story.

**Done when:**
- (1) The rewritten check passes on bash and calls no lib function for user_merges (the file names user_merges only in comments). (2) On a worktree copy without .git where user_merges' outcome cut (EVENT_OUTCOME_AWK's outcome) ignores the tail, the check goes red; the PR quotes the FAIL line. (3) scripts/select-tests.sh --run passes.
