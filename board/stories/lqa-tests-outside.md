---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [foundation-exit, port-lead-queue-prs]
needs: the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [tests/events_tail_lead_test.sh:inline no_agent_events, no_review_events, review_restart_try and sign_blocked_lines checks, tests/events_tail_lead_test.sh:tell_stuck check]
estimate_lines: 230
easy: true
---

# events_tail_lead_test.sh's no-agent, no-review, restart-try, sign-blocked and stuck checks drive swarm.sh from outside

Needs no story. P2 step 1 for the inside-reaching checks this epic's deletes break. tests/events_tail_lead_test.sh sources bin/lib (:38-50) and calls no_agent_events (:139), no_review_events (:140), review_restart_try (:141-145), sign_blocked_lines (:153-158, with list_field, fm, repo_dir and worktree_for stubbed) and stuck_lines (tell_stuck, :186-194, with story_pr_rows, review_pass, session_state, bg_running and stuck_test_run stubbed). Rewrite those five checks only: in PLAIN and TAILED, build each case as a fixture project with herdr and ps stubs, run `swarm.sh wait --lead 0` (or `swarm.sh status` where a read with no record shows the line), and compare the no-agent:, no-review:, sign-blocked: and stuck: lines. Two code paths cut the event tail, so the proofs break each one apart: the four awk readers (no_agent_events, no_review_events, review_restart_try, sign_blocked_lines) cut it through EVENT_OUTCOME_AWK, and stuck_lines cuts it in its own perl (bin/lib/lifecycle.sh:3974-3979). The switches repeat both proofs on the Go. tell_resend stays (resend_pass stays bash). fixture_reads stays: prq-tests-outside and step-up-tests-outside own its parts. The file's tests.tsv row stays port-reports'.

**Done when:**
- (1) The five rewritten checks pass on bash, and the file calls none of no_agent_events, no_review_events, review_restart_try, sign_blocked_lines or stuck_lines (it names them only in comments). (2) On a worktree copy without .git where EVENT_OUTCOME_AWK's outcome keeps the tail, the no-agent, no-review, restart-try and sign-blocked checks each go red. (3) On another copy, with stuck_lines' perl keeping the tail (its `$o = substr(...)` cut removed), the tell_stuck check goes red because its expected stuck: line is missing. The PR quotes the FAIL lines of (2) and (3). (4) scripts/select-tests.sh --run passes.
