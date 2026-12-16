---
kind: code
status: blocked
epic: port-wait-agent
risk: high
fix: true
loop: true
depends_on: [test-running-binary, longest-child-binary, stall-binary, herdr-events-binary, readers-exit]
needs: test-running-binary and longest-child-binary: test_running's and longest_child's bash as they leave it, whose process-info read this bounds. stall-binary: agent_stalled as it leaves it. herdr-events-binary: herdr_step as it leaves it.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/agents.sh:pane_text, bin/lib/agents.sh:herdr_step, bin/lib/agents.sh:settle, bin/lib/agents.sh:wait_agent, bin/lib/agents.sh:test_running, bin/lib/agents.sh:longest_child, bin/lib/agents.sh:nudge_reason, bin/lib/agents.sh:agent_stalled, bin/lib/agents.sh:story_work_time, bin/lib/agents.sh:past_pushed, bin/lib/agents.sh:WAIT_HERDR_SECONDS constants, tests/wait_bounds_test.sh, scripts/test-map.tsv:tests/wait_bounds_test.sh row, scripts/allow/stage-3/wait-agent-call-bounds.md]
estimate_lines: 170
easy: false
---

# Each herdr, gh and git call on wait's path gets a time bound

Needs nothing. fix: true, its own story: it changes behaviour on purpose (contradictions, user). Bash only, small and in place; the Go stories carry the bounds over as this leaves them. These calls on wait's path have no bound today: pane_text's `herdr agent read` (bin/lib/agents.sh:1279), `herdr agent wait` in herdr_step and settle (only its own --timeout), wait_agent's `herdr pane send-keys` (:2143), `herdr pane process-info` in test_running and longest_child (:1515, :1626; test_running now hands the read to `binary_run _test-running`, longest_child to `_longest-child`), nudge_reason's `gh pr list` (:1268), agent_stalled's `gh pr view --json updatedAt` (:1654), story_work_time's `git log` and `git status` (:1564-1565) and past_pushed's two `git status` reads (:1886, :1896). Run each through within (bin/lib/merge.sh), as past_pushed's gh call already is. New constants beside API_RESUMES: WAIT_HERDR_SECONDS (10) for each herdr read or send, and for herdr agent wait on top of its --timeout; WAIT_GH_SECONDS (30, PAST_GH_WAIT's value) for each gh call; WAIT_GIT_SECONDS (10) for each git read. A cut call reads as the failure its caller already handles: an empty pane read, a gh failure (a PR counts as there), an empty updatedAt, no work time, not pushed. pane_text's bound also reaches stop_kind's callers (next, tell, close, upgrade). The PR names wait-agent-runner, wait-agent-pane-wire, wait-agent-stall-wire and wait-agent-switch as the stories that carry the bounds into Go. New tests/wait_bounds_test.sh. Re-read 2026-12-16: kept as a loop exception (fix: true, loop: true, bash in place), since a wait command is the swarm's own loop (AGENTS.md:106-108) and an unbounded call there hangs a conductor or review agent; its allow entry is scripts/allow/stage-3/wait-agent-call-bounds.md (P14).

**Done when:**
- (1) tests/wait_bounds_test.sh: with each call's stub hanging (sleep 600), `swarm.sh wait <agent>` (the pane read, the agent wait, send-keys and the nudge's gh), `wait --stall <agent>` (process-info, updatedAt and git) and `wait --past` (git status) end within the bound plus 5 s, with the line their caller gives for that call failing today. (2) On a worktree copy without .git, a case goes red with each within dropped in turn (the run reaches the test's own 60 s alarm); the PR quotes the FAIL lines. (3) tests/epic_wait_test.sh, epic_wait_session_test.sh, wait_past_test.sh, wait_stall_test.sh and nudge_idle_test.sh pass; shellcheck, make check and scripts/select-tests.sh --run pass.
