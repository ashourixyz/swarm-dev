---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/diff_fixtures_tell.sh:fx_tell_delivered, tests/diff_run.sh:calls masking]
estimate_lines: 30
easy: false
---

# The tell_delivered fixture gives the same result on every run

#2403 added `fx_tell_delivered` (tests/diff_fixtures_tell.sh:116). Since then the differential run on main has failed on it at e1fbbc1 (#2403's own merge) and 7a25c19, both times with the same four `DIFF tell_delivered calls:` lines. The same herdr calls (`herdr agent list`, `herdr agent read w:9 --source recent-unwrapped`, `herdr agent get w:9`, `herdr agent prompt w:9 …`) land under `[bash <tree>/bin/swarm.sh tell b1 nudge <root>/msg]` on one tree and under `[/usr/bin/bash <tree>/bin/swarm.sh _tell-queue-check b1 <token>]` on the other. Which process logs a call depends on whether the background queue check runs before or after `tell` returns. That is a race in the fixture, not a change in behaviour.

diff-run is not a required check, and no fix-main story was written for it. Main stays red, so `merge` holds every PR that is not a fix (see red-base-required-only).

Make the fixture deterministic. One way is to wait for the queue check to finish before the fixture reads its calls. The other is to compare the calls without the process that logged them. Pick whichever keeps the fixture able to fail on a real change in which herdr calls are made.

**Done when:**
- tell_delivered alone, run 30 times one after another (sequential, inside the test cap), reports `same tell_delivered` every time on this machine, and the PR quotes the count. CI's diff-run covers Linux.
- The fixture still fails when a herdr call is removed from tell's delivery path in a worktree copy, and the PR quotes the DIFF line.
- The PR changes nothing outside tests/, so the patch gate takes it as a tests-only PR.
- shellcheck, make check and scripts/select-tests.sh --run pass.
