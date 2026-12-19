---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [deliver-prompt-go, lib-tests-frame, start-caller-fixtures, readers-exit, port-agent-starts]
needs: deliver-prompt-go: the sent_note words Unclear matches. lib-tests-frame: the harness frame pattern. start-caller-fixtures: the review-agent fixtures.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/startretry/unclear.go, internal/startretry/unclear_test.go, cmd/swarm/start_unclear.go, bin/ported/_start-unclear, bin/lib/build.sh:start_unclear, tests/escalate_ladder_test.sh:start_unclear harness, scripts/test-map.tsv:internal/startretry row]
estimate_lines: 110
easy: false
---

# start_unclear runs in Go

No deps in this epic. Uses deliver-prompt-go's sent_note words and lib-tests-frame's harness pattern. start_unclear (bin/lib/build.sh:1071-1076) sits in port-review-agent's range, but build_story's retry needs it first. Rules package internal/startretry: Unclear, the three phrases deliver_prompt prints. Entry `_start-unclear <err>`, exit 0 or 1 as now; bash start_unclear becomes one binary_run line for start_retryable and review_start_failed (:1328). tests/escalate_ladder_test.sh:445-456 sources build.sh and calls start_unclear: its harness gets binary_run's frame, as lib-tests-frame did, and the PR names it.

**Done when:**
- (1) start_unclear is one binary_run line. (2) Go tests from the bash's recorded answers for each phrase and for text with none. On a worktree copy without .git they go red with one phrase dropped; quoted. (3) tests/review_agent_test.sh, escalate_ladder_test.sh and flow_start_failures_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean on start-caller-fixtures' review-agent fixtures. (4) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
