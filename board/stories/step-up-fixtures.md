---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [start-fixtures, nopy-expect, readers-exit, port-story, port-close]
needs: start-fixtures: the herdr and claude stub functions the fixtures call; nopy-expect: FX_EXPECT for the body fixture; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_step_up.sh]
estimate_lines: 300
easy: false
---

# Differential fixtures for step-up by hand, _step-up and step-up --resume

Needs start-fixtures' herdr and claude stub functions and nopy-expect's FX_EXPECT; copy neither. Tests only, on the bash. One fixture runs `swarm.sh step-up` today, tests/diff_fixtures_start_callers.sh's fx_start_step_up (:117, #2275), and it checks only the rung's start; tell-ladder-fixtures steps up through tell, and name-clash-all-starts covers only the clash. New tests/diff_fixtures_step_up.sh. Each fixture compares stdout, stderr, the exit code, events.tsv lines, agents.tsv, the .swarm/briefs/<slug>.step-up marker and brief, and the herdr and gh call logs. Each sets FX_CALLS to the call only its case makes (tests/diff_run.sh:53-56), so a fixture that stops at an earlier refusal is red. With escalate_ladder = sonnet,opus,fable: fx_step_up_findings (findings-3 with a findings file, pasted into the rung's brief); fx_step_up_ci_red (ci-red-2); fx_step_up_no_pr; fx_step_up_stalled_auto (`_step-up` with SWARM_STALL_READS=`bg=1 test=0 sign=0`: the escalate line's tail); fx_step_up_stalled_hand (by hand with SWARM_STALL_READS set: ignored, read fresh through stall_reads); fx_step_up_refused (one run each: a bad trigger, the ladder empty, a build at the top rung, a newest agents.tsv line that is no build, not ready, kind: lead, held_by:, under the lead's hold, no worktree, a merged PR, gh failing); fx_step_up_pane_kept (herdr cannot close the old pane: refused, marker gone); fx_step_up_partway (the rung's start fails: exit 1, the step-up:failed line, the marker kept with `closed`); fx_step_up_auto_partway (the same through `_step-up`: exit 4, and the note to a listed conductor through tell); fx_step_up_resume (step-up --resume starts the marker's rung, drops the marker, logs escalate); fx_step_up_resume_none (no marker, an empty marker, the lock held). One body fixture, fx_step_up_body: a findings step-up run through the binary's `_step-up` directly with the frame's variables when bin/ported/_step-up is there, and nothing on a tree without it, its output and exit dropped so both trees match, FX_EXPECT `stepped up: `.

Re-read (2026-12-22, reread-port-step-up, main 8c4f22409): step_up_story refuses a story under the lead's hold (hold --lead, #1776) since the plan: `step-up: <slug> is held by the lead (<why>), so no step-up runs until swarm.sh hold --release <slug>; nothing was closed` (bin/lib/lifecycle.sh:183), read through `_hold --why` (bin/swarm.sh:611-621). fx_step_up_refused gains that run.

**Done when:**
- (1) tests/diff_run.sh --base <main> <main> is clean on every new fixture, run twice. (2) Every fixture, and every refusal run of fx_step_up_refused and fx_step_up_resume_none, has its own break on a worktree copy without .git that makes it differ. The PR lists each break beside its fixture with its hunk: among them the findings file not pasted, the reads tail dropped, SWARM_STALL_READS taken by hand, the pane-kept refusal leaving its marker, the marker removed on a partway failure, 4 read as 1, the resume leaving its marker, and each refusal's check skipped in turn. (3) Each fixture whose case makes a call names it in FX_CALLS, and the PR names it. (4) fx_step_up_body runs nothing on a tree with no bin/ported/_step-up, shown in the PR.
- fx_step_up_refused has a run for a story under the lead's hold (a lead hold line in events.tsv), refused with step-up's held-by-the-lead text and nothing closed; it differs on a worktree copy without .git with the hold's check skipped. The PR quotes the hunk.
