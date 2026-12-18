---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [start-fixtures, nopy-expect, readers-exit, port-agent-starts]
needs: start-fixtures: its herdr and claude stub functions, which the close fixtures call; nopy-expect: FX_EXPECT, which the two body fixtures set; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_close.sh, tests/speed_list.txt:close lines]
estimate_lines: 290
easy: false
---

# Differential fixtures for close, with the hold and two body fixtures

Needs start-fixtures' herdr and claude stub functions, which the fixtures call, and nopy-expect's FX_EXPECT, which the body fixtures set; copy neither. Tests only, on the bash. No fixture runs close today. New tests/diff_fixtures_close.sh, with gh answers shaped as close_test.sh's stubs give them (tests/close_test.sh:20-50). Each fixture compares stdout, stderr, the exit code, events.tsv lines, tab records, board state files and the herdr and gh call logs. Fixtures: fx_close_kept (a builder whose PR is open: kept line, story in review); fx_close_counted (a ready story, no PR, met: attempts 1, build cleared); fx_close_drop (--drop with a PR open: the dropped: lines); fx_close_flag_order (`close x --all --drop`, which bash refuses at bin/swarm.sh:668); fx_close_review (a review agent's pane in its tab record); fx_close_conductor (an idle conductor whose epic tab holds a working agent, kept, and again with --all, closed); fx_close_busy (a working conductor refused); fx_close_cut (a long name refused under its cut: the `no pane was closed` die, exit 1); fx_close_pane_fail (herdr cannot close the pane: the not closed: line); fx_close_impossible_refused; fx_close_idle_no_pr (the incident line, escalate_ladder off, for a slug of 32 or more characters, so slug= must come from the argument); fx_close_paused (paused, and again cleared-on-error, with no PR: the story held, bin/lib/lifecycle.sh:928-937). Two body fixtures, fx_close_body_review and fx_close_body_conductor, run paths that reach no bridged arm. Each runs the binary's close directly with the frame's variables when bin/ported/close is there, and nothing on a tree without it, with its output and exit dropped so both trees match, as fx_pane_clear_body does. Each sets FX_EXPECT to a line its close prints. speed_list lines for close_review and close_conductor only: they reach no bridged arm, while close_kept bridges `_review-pass` and `_review-state` and would start two bash runs bash does not.

Re-read (2026-12-18, reread-port-close, main 158a6edc): Add fx_close_shared_cut (a name that is herdr's cut of two recorded names: the close arm's die, bin/swarm.sh:669-672, from https://github.com/ashourixyz/swarm-dev/pull/1650), fx_close_lead_hold (a ready story under the lead's hold closed with no cause: back to ready, cleared, its paused: line, no attempt, bin/lib/lifecycle.sh:848-957) and fx_close_conductor_between (a conductor whose Claude Code session says busy while herdr says idle or done, and whose session log shows its turn ended with only its own swarm.sh waits live, so conductor_busy reads it between turns and lets the close go on, bin/lib/lifecycle.sh:698-736; between_turns takes only herdr's done or idle). Done when (2) gains: the lead hold's pause skipped, and between read as busy.

**Done when:**
- (1) tests/diff_run.sh --base <main> <main> is clean on every new fixture, run twice. (2) On a worktree copy without .git, a fixture differs for each break: the kept line dropped (kept), attempts not raised (counted), the live agent's tab closed (conductor), --all ignored (conductor's second run), the cut die's text changed (cut), the hold not written (paused), and slug= dropped from the incident (idle_no_pr). The PR quotes the hunks. (3) tests/speed_run.sh finds a fixture for each new speed_list line.
