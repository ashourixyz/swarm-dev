---
kind: code
status: ready
fix: true
depends_on: []
touches: [cmd/swarm/unblock_scan.go, cmd/swarm/unblock_scan_test.go, bin/ported/_unblock-scan, internal/unblockscan/, bin/lib/board.sh:unblock loop, tests/diff_fixtures_unblock_scan.sh, tests/speed_list.txt, docs/port/sites.tsv]
estimate_lines: 280
easy: false
risk: medium
---

# unblock reads the board in one Go pass, so a conductor's unblock --startable takes seconds, not an hour

On 2026-12-07, `swarm.sh unblock --startable <epic>` took 40 to 84 minutes per run on the lead's Mac, with 806 stories on the board, and conductors ran up to 15 copies at once (load 88). Conductors wait on it before every build, so for hours none started anything, and the lead readied 43 stories by hand (https://github.com/ashourixyz/swarm-dev/pull/1460, https://github.com/ashourixyz/swarm-dev/pull/1462). The user asked for this fix in this release.

Why it is slow: unblock (bin/lib/board.sh:3094) walks every story and, for each, runs fm, story_deps, epic_deps and open_deps (bin/lib/board.sh:2944-3016). Each is a `$( )` subshell, and fm and get_fm start sed, head or awk, so one blocked story costs tens of process starts, and open_item reads each dependency's status the same way again. About 790 blocked stories times tens of starts, on a Mac where each start costs from 10 ms to over a second under load and Defender, is the hour.

The fix, Go-first: a new binary entry `_unblock-scan` (cmd/swarm/unblock_scan.go, marker bin/ported/_unblock-scan) with its rules in a new rules package internal/unblockscan. In one process it reads every story and epic file and its board-state overlay through internal/frontmatter's Reader (the same fm and get_fm rules bash uses), and prints the slug of each `blocked` story that unblock would ready: its depends_on (with board-state's stacked_on, as story_deps reads it) and its epic's depends_on less the epic's parent (epic_deps) have no open item, by open_item's rules (a missing file is closed, `done` is closed, `split` is open while a child epic is open, an epic that is after-only is closed, and a slug that is not `[a-z0-9-]+` stays open). It prints nothing else and writes nothing.

bash's unblock then loops only over the stories `_unblock-scan` names, plus every blocked story whose depends_on has open items (the stacked_on path, which stays in bash for unblock-go), keeping each step after the scan exactly as it is: the stacked_on check, the held_by step, state_set, record_event and the `ready:` line. If the binary cannot run, unblock falls back to today's loop, so nothing is lost. unblock-go (port-board-writers) later moves the rest of unblock to Go on top of this package; name it in this PR.

**Done when:**
- A new differential fixture file tests/diff_fixtures_unblock_scan.sh runs `swarm.sh unblock` and `unblock --startable <epic>` on a board with: a story whose deps are all gone, one with an open dep, one whose epic waits on an open epic, one under a split epic with an open child and one with a closed child, one with a stacked_on overlay, and one with a non-slug dep. `tests/diff_run.sh --base <base>` is clean on it (same lines, same state writes, same events).
- go test ./internal/unblockscan/ has a case for each rule above, and one test compares `_unblock-scan`'s list with bash's own unblock decisions on the fixture board.
- On a board of 800 generated stories, `swarm.sh unblock --startable <epic>` takes under 30 s on the macos-tests runner, measured in the PR, where main takes several minutes; tests/speed_list.txt gains `unblock_scan`.
- The binary missing makes unblock fall back and print the same lines, in a test.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
