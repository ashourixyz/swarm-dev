---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [loop-exit]
needs: the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_frame.sh, tests/speed_list.txt:frame line]
estimate_lines: 160
easy: true
---

# Tests-only: differential fixtures for the frame's own stops, run through swarm.sh on the bash

Needs no story. Tests only, on the bash (P2 step 1): fixtures frame-build-wire and frame-go-wire are checked against. New tests/diff_fixtures_frame.sh, each fixture running swarm.sh from outside and printing stdout, stderr and the exit code: SWARM_FORBID_PROJECT named directly and through a worktree; SWARM_SLEEP_SCALE refused; not in a project; SWARM_PROJECT not a directory; a bad config line; an unknown command outside a project; wait-pr and dropped-lines on a frame die (each exits 2, from their EXIT traps); version and update run from a folder that is no project and from a project whose config is bad (reuse version-update-fixtures' stubs, so nothing reaches the network); SWARMDEV_PROJECT, SWARMDEV_BOARD and a wrong SWARMDEV_HOME exported into swarm.sh, which must change nothing. Add `frame` to tests/speed_list.txt, one fixture timed. The nopy line waits for the Go, in frame-go-wire.

**Done when:**
- (1) tests/diff_run.sh --base <base> HEAD is clean on tests/diff_fixtures_frame.sh, and the speed job is green with the frame line. (2) On a worktree copy without .git, a fixture differs with each of: bash's worktree forbid form dropped, wait-pr's trap removed, and binary_run keeping an inherited SWARMDEV_HOME; the PR quotes the diff lines. (3) scripts/select-tests.sh --run passes.
