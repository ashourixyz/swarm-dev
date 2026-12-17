---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [start-fixtures, screen-sites-binary, readers-exit, port-agent-starts]
needs: start-fixtures: FX_HERDR's stub functions. screen-sites-binary: tests/diff_fixtures_screen.sh's screens.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_tell.sh, tests/diff_run.sh:masks]
estimate_lines: 290
easy: false
---

# Differential fixtures for tell, its queued-tell check and a note's wake

Needs start-fixtures' FX_HERDR stub functions and screen-sites-binary's pane screens (tests/diff_fixtures_screen.sh); copy neither. Tests only, on the bash. No fixture runs tell today: tests/diff_fixtures_resend.sh:132-141 only seeds tell lines. New tests/diff_fixtures_tell.sh, with herdr and claude stubs that log every call. Public fixtures, the same command on both trees: findings, nudge and resume to an idle builder; findings with goal on; a busy builder queued (`queued:`); a second tell of its kind replacing the first (`replaced:`); the check's delivery once the builder reads idle (SWARM_NOTE_WAKE_SECS=1); a refusal per state (none, gone, unknown, herdr:unknown, waiting over a pane that is not clear, herdr:blocked, an odd herdr status); herdr unable to list; an agent in another project's pane; herdr refusing as blocked over a clear pane (the stale-blocked incident and the second try); a note that wakes a conductor, one mid-turn, one after its report, and the later wake; a queued tell for a pane that no longer holds the name (undelivered, and wait --lead's line); a check that stopped (wait --lead hands its tell on). tests/diff_run.sh masks today only ISO times, pids, mktemp suffixes, herdr's --seq and UUIDs (its mask comment :154-171, normalize :403-430). Add masks to its masks part, each of a fixed shape and named in its mask comment: the queue line's born (19 digits after `<slug> <pane> <from> `), a .sent file's born, the check token `<pid>.<digits>` in .later and in the .sending. and .claimed. names, and the epoch seconds in .woke and .later.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD is clean on every fixture in tests/diff_fixtures_tell.sh, and five head-against-head runs are clean. (2) On a worktree copy without .git, each fixture below differs with its rule broken in the head tree, and the PR quotes each diff: tell_newer_sent always false (the replaced fixture); tell_queue_pass sending to any pane (the moved-pane fixture); note_wake_due always true (the two-notes fixture); pane_clear's exit ignored (the waiting fixture). (3) Each new mask changes only its own shape: a 19-digit number elsewhere in a fixture's file is kept, shown in the PR.
