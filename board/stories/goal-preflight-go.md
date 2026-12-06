---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [goal-send-go, story-checks-go, story-tests-outside, story-fixtures, require-checks-go, readers-exit, port-agent-starts]
needs: goal-send-go: internal/goal, and `_send-goal`'s message argument, which this story drops. story-checks-go: Path. story-tests-outside: tests/epic_goal_test.sh driven from outside. story-fixtures: its goal fixture. require-checks-go: startcheck.RequireClaude with a floor.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/goal/goal.go, internal/goal/goal_test.go, cmd/swarm/goal_preflight.go, cmd/swarm/send_goal.go:message argument, internal/goal/send.go:message, bin/ported/_goal-preflight, bin/lib/build.sh:goal_condition, bin/lib/build.sh:goal_message, bin/lib/build.sh:GOAL_SEND_MAX, bin/lib/build.sh:goal_preflight, bin/lib/build.sh:send_goal, bin/lib/agents.sh:GOAL_MIN_CLAUDE, docs/reference-building.md:GOAL_SEND_MAX line, docs/port/tests.tsv:tests/epic_goal_test.sh row, tests/diff_fixtures_goal_preflight.sh, tests/nopy_list.txt:goal_preflight_body line]
estimate_lines: 250
easy: false
---

# The builder's /goal condition, cap and preflight are Go

Needs goal-send-go (internal/goal and `_send-goal`, whose message argument this story drops), story-checks-go (Path), story-tests-outside (epic_goal driven from outside) and story-fixtures (its goal fixture). Also uses require-checks-go's RequireClaude with a floor. Rules package internal/goal: Condition (goal_condition: the Done when scan, Path, the reply sentence, the IMPOSSIBLE escape and the turn bound), Message (goal_message), SendMax = 700 (GOAL_SEND_MAX, with its comment), MinClaude (GOAL_MIN_CLAUDE, moved from bin/lib/agents.sh:140) and Preflight (goal_preflight). The reply sentence is an argument: bash passes `$(reply_sentence)` and story-port passes internal/brief's, so this story does not wait on brief-go. Entry `_goal-preflight <slug> <src> <reply>`: bash goal_preflight becomes one binary_run line that still sets PREFLIGHT_GOAL and dies in its caller's shell, for build_story, step_up, step_up_resume and start_rung. Send computes Message itself, and bash send_goal's line drops the message argument. goal_condition, goal_message and GOAL_SEND_MAX leave bash. The Go check tests.tsv names: a Go test reads the cap from SendMax.

**Done when:**
- (1) bin/lib/build.sh has no body for goal_condition, goal_message or goal_preflight and no GOAL_SEND_MAX, agents.sh no GOAL_MIN_CLAUDE, and goal_preflight is one binary_run line. (2) tests/epic_goal_test.sh, epic_briefs_test.sh, escalate_ladder_test.sh and restart_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean on tests/diff_fixtures_goal.sh, story-fixtures' goal fixture and a new fx_goal_preflight_body, which runs the binary directly with the fixture's frame. (3) go test ./internal/goal/ has the epic_goal Go check. On a worktree copy without .git it and tests/epic_goal_test.sh go red with SendMax at 701, and a Go test goes red with a bold line before any item not ending the Done when; quoted. (4) tests/nopy_list.txt has `goal_preflight_body python3 awk`; docs/reference-building.md's GOAL_SEND_MAX line names the Go; tests/nopy_test.sh, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
