---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [start-fixtures, nopy-expect, tell-arms, watch-arms, readers-exit, port-story, port-close]
needs: start-fixtures: the stub functions; nopy-expect: FX_EXPECT; tell-arms: the `_top-rung`, `_top-rung-since` and `_top-rung-hold` arms the fixtures run; watch-arms: the `_ladder-step` arm; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_ladder.sh]
estimate_lines: 230
easy: false
---

# Differential fixtures for _ladder-step, the top-rung hold's refusals and the ladder reads

Needs start-fixtures' stubs, nopy-expect's FX_EXPECT, tell-arms' `_top-rung`, `_top-rung-since` and `_top-rung-hold` arms, and watch-arms' `_ladder-step` arm; min_model is on main since https://github.com/ashourixyz/swarm-dev/pull/1394. Tests only, on the bash. tell-ladder-fixtures covers the top-rung hold through tell. New tests/diff_fixtures_ladder.sh, each fixture with FX_CALLS where its case makes a call: fx_top_rung_hold_refused (`swarm.sh _top-rung-hold` with escalated_from: set, with the step lock held, and on a story step_up_story refuses); fx_ladder_step (`swarm.sh _ladder-step` with the ladder empty, a .step-up marker, the lock held (5), the build at the top rung, and a build started since); fx_ladder_reads (`_top-rung` and `_top-rung-since` below, at and above the top rung, min_model skipping a rung, a reset after the build started). Body fixtures fx_ladder_step_body (a `_ladder-step` with nothing due), fx_top_rung_hold_body (a refused hold), fx_top_rung_body, fx_top_rung_since_body and fx_stepped_up_since_body, each run through the binary when its marker is there and nothing without, FX_EXPECT set where the command prints.

**Done when:**
- (1) tests/diff_run.sh --base <main> <main> is clean on every new fixture, run twice. (2) Every fixture, and each of its runs, has its own break on a worktree copy without .git that makes it differ. The PR lists each with its hunk: among them escalated_from: ignored (top_rung_hold_refused), 5 read as 1 and the lock taken with the ladder empty (ladder_step), min_model ignored and the reset ignored by top_rung_since (ladder_reads). (3) Each fixture whose case makes a call names it in FX_CALLS. (4) Each body fixture runs nothing on a tree without its marker, shown in the PR.
