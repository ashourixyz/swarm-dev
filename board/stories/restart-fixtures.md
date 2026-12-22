---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [restart-took-binary, start-fixtures, nopy-expect, readers-exit, port-story, port-close]
needs: restart-took-binary: tests/diff_fixtures_restart.sh and its fixtures, which this extends; start-fixtures: the stub functions; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_restart.sh:manual, refusal, reopen, late and goal fixtures]
estimate_lines: 280
easy: false
---

# Differential fixtures for restart's manual mode, refusals and late reads

Needs restart-took-binary's tests/diff_fixtures_restart.sh (its resumed and fresh fixtures), start-fixtures' stub functions and nopy-expect's FX_EXPECT. Tests only, on the bash. Add to tests/diff_fixtures_restart.sh, comparing what its fixtures compare plus the brief and the lead's manual mark, each with FX_CALLS set to the call only its case makes: fx_restart_manual (a manual mark naming the recorded session: a fresh start, restart-manual's note naming the open PR, the mark removed); fx_restart_manual_old (a mark naming an earlier session: the session reopens); fx_restart_refused (one run each: not ready, kind: lead, held_for:, held_by:, under the lead's hold, a .step-up marker, no worktree, an index.lock left, a worktree off story/<slug>, the builder still listed, herdr's list failing, no agents.tsv builder, a merged PR, the step lock held); fx_restart_reopen_fails (herdr's start fails twice: the pane closed, the die); fx_restart_report_refused; fx_restart_late (deliver_prompt's turn-start warning, then the late read finds it working); fx_restart_goal (goal on: the /goal sent after the restart line); fx_restart_read_wait (SWARM_RESTART_READ_WAIT=1 with herdr's list hung: the bound's refusal). One body fixture, fx_restart_body: a fresh restart through the binary's `restart` directly when bin/ported/restart is there, and nothing without it, FX_EXPECT `restarted: `.

Re-read (2026-12-22, reread-port-step-up, main 8c4f22409): restart refuses a story under the lead's hold (hold --lead, #1776) since the plan: `restart: <slug> is held by the lead (<why>): restart it only after swarm.sh hold --release <slug>; nothing was started` (bin/lib/lifecycle.sh:455-456), read through `_hold --why` (bin/swarm.sh:611-621). fx_restart_refused gains that run.

**Done when:**
- (1) tests/diff_run.sh --base <main> <main> is clean on every fixture in tests/diff_fixtures_restart.sh, run twice. (2) Every new fixture, and every refusal run of fx_restart_refused, has its own break on a worktree copy without .git that makes it differ. The PR lists each break beside its fixture with its hunk: among them the manual mark kept after the start (manual), an earlier session's mark read as manual (manual_old), the pane left open after two failed starts (reopen_fails), a refused report started anyway (report_refused), the late read skipped (late), the /goal sent before the restart line (goal), the read wait ignored (read_wait), and each refusal's check skipped in turn. (3) Each fixture whose case makes a call names it in FX_CALLS, and the PR names it. (4) fx_restart_body runs nothing on a tree with no bin/ported/restart, shown in the PR.
- fx_restart_refused has a run for a story under the lead's hold (a lead hold line in events.tsv), refused with restart's held-by-the-lead text and nothing started; it differs on a worktree copy without .git with the hold's check skipped. The PR quotes the hunk.
