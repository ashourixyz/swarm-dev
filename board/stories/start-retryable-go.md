---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [start-unclear-go, start-caller-fixtures, readers-exit, port-agent-starts]
needs: start-unclear-go: Unclear. start-caller-fixtures: the story and review-agent fixtures.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/startretry/retryable.go, internal/startretry/retryable_test.go, cmd/swarm/start_retryable.go, bin/ported/_start-retryable, bin/lib/build.sh:start_retryable]
estimate_lines: 140
easy: false
---

# start_retryable runs in Go

Needs start-unclear-go: internal/startretry's Unclear. start_retryable (bin/lib/build.sh:1086-1109): herdr's pane_not_found, `pane <id> not found`, the shell that did not take the agent's environment, and agent_not_found, read line by line, each printing its class; an unclear start only with a state of none, gone or herdr:, and never with no state. Entry `_start-retryable <err> [state]`, the class on stdout and exit 0 or 1 as now; bash start_retryable becomes one binary_run line for build_story and review_start_failed (:1361).

**Done when:**
- (1) start_retryable is one binary_run line. (2) Go tests from the bash's recorded answers: each herdr text, a warning on one line and a failure on another, an unclear start with each state and with none. On a worktree copy without .git they go red with the line-by-line read dropped and with no state read as none; quoted. (3) tests/review_agent_test.sh, step_up_slow_start_test.sh and flow_start_failures_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean on start-caller-fixtures' story and review-agent fixtures. (4) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
