---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [tell-fixtures, readers-exit, port-agent-starts]
needs: tell-fixtures: tests/diff_fixtures_tell.sh's stub functions and tests/diff_run.sh's masks.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_tell_ladder.sh]
estimate_lines: 180
easy: false
---

# Differential fixtures for a findings tell under the ladder, and tell's two body fixtures

Needs tell-fixtures' stub functions in tests/diff_fixtures_tell.sh, which diff_run.sh loads with every fixture file, and its masks in tests/diff_run.sh. Tests only, on the bash. New tests/diff_fixtures_tell_ladder.sh, calling those stubs rather than copying them. With escalate_ladder set: a findings tell at step_up_findings - 1 told that steps the build up (ladder_step's 0); one while the step lock is held (5); one partway (4); and at the top rung, the top_rung_rounds-th findings tell held for the lead, and the one before it sent. Two body fixtures for tell-switch's nopy and speed lines: fx_tell_body (a nudge to an idle builder) and fx_tell_queue_body (a tell queued with a live check recorded, so none starts). Each runs the binary directly with the frame's variables when bin/ported/tell is there, and nothing on a tree without it, with its output and exit dropped so both trees match, as fx_pane_clear_body does.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD is clean on every fixture in tests/diff_fixtures_tell_ladder.sh, and five head-against-head runs are clean. (2) On a worktree copy without .git, the fixtures differ with their rule broken in the head tree: ladder_step's 4 read as 5 (the partway fixture), the top rung's count off by one (the hold fixture), a never-sent tell counted (the step-up fixture). The PR quotes each diff. (3) Both body fixtures run nothing on a tree with no bin/ported/tell, shown in the PR.
