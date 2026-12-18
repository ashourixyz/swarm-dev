---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [start-fixtures, nopy-expect, readers-exit, port-agent-starts]
needs: start-fixtures: the herdr and claude stub functions; nopy-expect: FX_EXPECT, which the body fixture sets; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_close_idle.sh, tests/speed_list.txt:close idle line]
estimate_lines: 230
easy: false
---

# Differential fixtures for the idle pane's waiter, its session read first

Needs start-fixtures' herdr and claude stub functions and nopy-expect's FX_EXPECT; copy neither. Tests only, on the bash. New tests/diff_fixtures_close_idle.sh runs `swarm.sh _close-when-idle <name> <pane> <pid>` with a pid that has exited: fx_close_idle_review (a retired review pane closed, its close-when-idle line); fx_close_idle_moved (the record names another agent: nothing closed); fx_close_idle_uncollected (a conductor whose report was not collected, SWARM_CLOSE_IDLE_SECONDS=1: the left open line); fx_close_idle_pane_fail (herdr cannot close the pane); fx_close_idle_session_busy and fx_close_idle_session_waiting (Claude Code's list says busy, then waiting, while herdr says idle: nothing closed, and the left open line gives the session's state); fx_close_idle_session_unknown (Claude Code's list fails while herdr says idle: nothing closed); fx_close_idle_herdr (a codex agent with no session: herdr's idle is read, the pane closed). The waiter reads herdr only when the session says herdr or gone (bin/lib/lifecycle.sh:2684-2687). The body fixture fx_close_idle_body runs the binary's `_close-when-idle` directly when bin/ported/_close-when-idle is there, as fx_pane_clear_body does, and sets FX_EXPECT. A speed_list line for close_idle_review.

Re-read (2026-12-18, reread-port-close, main 158a6edc): close_idle_wait now reads a conductor that is busy with only its own swarm.sh waits live (between_turns, `_bg-running --between`) as between turns, and closes it as idle (bin/lib/lifecycle.sh:2691-2694). Add fx_close_idle_conductor_between: a collected conductor whose Claude Code session says busy while herdr says idle or done, and whose session log shows its turn ended with only a swarm.sh wait live, is closed (between_turns takes only herdr's done or idle). Done when (2) gains: the between read dropped.

**Done when:**
- (1) tests/diff_run.sh --base <main> <main> is clean on every new fixture, run twice. (2) On a worktree copy without .git, a fixture differs for each break: the waiter's retired-name check dropped (review), and herdr's state read before the session's (session_busy). The PR quotes the hunks. (3) tests/speed_run.sh finds a fixture for the new speed_list line.
