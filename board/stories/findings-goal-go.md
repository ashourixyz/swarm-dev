---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [goal-send-go, readers-exit, port-agent-starts]
needs: goal-send-go: internal/goal's Send, findings mode.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/goal/findings.go, internal/goal/findings_test.go, cmd/swarm/findings_goal.go, bin/ported/_findings-goal, bin/lib/build.sh:findings_goal]
estimate_lines: 120
easy: false
---

# findings_goal runs in Go

Needs goal-send-go: internal/goal's Send. findings_goal (bin/lib/build.sh:10-17): the findings goal's text, review agent's or conductor's by <from>, the reply sentence and the turn bound written to the goal file, then Send in findings mode. The reply sentence is an argument, as in goal-preflight-go. Entry `_findings-goal <slug> <since> <goal-file> <from> <reply>`; bash findings_goal becomes one binary_run line for tell_agent (agents.sh:2333).

**Done when:**
- (1) findings_goal is one binary_run line. (2) Go tests from the bash's recorded goal files for review and conductor findings. On a worktree copy without .git they go red with the two headers swapped; quoted. (3) tests/tell_*_test.sh and review_handoff_gaps_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean. (4) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
