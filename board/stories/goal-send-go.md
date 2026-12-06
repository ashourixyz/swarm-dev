---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [session-sites-binary, session-mtime-binary, deliver-prompt-go, goal-entry-binary, free-name-go, frame-start-fields, frame-report-fields, readers-exit, port-agent-starts]
needs: session-sites-binary: SessionState. session-mtime-binary: the session mtime. deliver-prompt-go: prompt.Deliver, once mode. goal-entry-binary: internal/goalentry and tests/diff_fixtures_goal.sh. free-name-go: the waiting_for text. frame-start-fields: PROMPT_TIMEOUT_MS. frame-report-fields: AGENTS_LOG and CLAUDE_PROJECTS.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/goal/send.go, internal/goal/send_test.go, cmd/swarm/send_goal.go, bin/ported/_send-goal, bin/lib/build.sh:send_goal, scripts/test-map.tsv:internal/goal row]
estimate_lines: 250
easy: false
---

# send_goal runs in Go

No deps in this epic. Uses session-sites-binary's SessionState, session-mtime-binary's session mtime, deliver-prompt-go's Deliver (once mode), goal-entry-binary's internal/goalentry, free-name-go's waiting_for text, frame-start-fields' PROMPT_TIMEOUT_MS and frame-report-fields' AGENTS_LOG and CLAUDE_PROJECTS. Rules package internal/goal: Send (send_goal, bin/lib/build.sh:533-558): the wait up to PROMPT_TIMEOUT_MS for busy, or idle with own work since <since> for the brief; waiting fails with nothing sent; the once delivery; the goal-entry poll, a pasted entry waiting out the deadline; every die text, word for word; time through internal/clock. Entry `_send-goal <slug> <goal-file> <brief|findings> <since> <message>`: bash send_goal becomes one binary_run line that passes `$(goal_message ...)`, so goal_message keeps its one bash copy until goal-preflight-go moves it and drops the argument. Callers: build_story, findings_goal, step_up, step_up_resume, restart_fresh and start_rung.

**Done when:**
- (1) send_goal is one binary_run line. tests/epic_goal_test.sh, epic_reconcile_test.sh, escalate_triggers_test.sh, escalate_ladder_test.sh and restart_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean on tests/diff_fixtures_goal.sh. (2) Go tests from the bash's recorded outcomes: busy, idle with work, idle with none, waiting, a refusal, a pasted entry, no entry. On a worktree copy without .git they go red when Send takes waiting as taken up and when a pasted entry ends the poll early; quoted. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
