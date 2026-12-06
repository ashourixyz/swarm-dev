---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_watch.sh, docs/port/exit-codes.tsv:watch signal rows]
estimate_lines: 290
easy: false
---

# watch's lines, its red scan and its signals have differential fixtures

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. Tests only, on the bash. Add tests/diff_fixtures_watch.sh. Each fixture is one poll that returns, with the gh, herdr and claude stubs and SWARM_SLEEP_SCALE set so a second poll never waits a minute, and records stdout, stderr, the exit code and .swarm/state/watch-seen. Bare `watch`: a PR whose checks finished, one that conflicts, one with no checks past WATCH_STALL_SECS, a queued: line (green past queue_minutes with no review). `watch --epic`: a PR first seen (the opened line and its pr-opened events.tsv line); no open PR with no agent work left (epic-done:); a red head under escalate_ladder with fewer red heads than STEP_UP_RED_HEADS (its red-heads.tsv lines). The GraphQL list, and its REST fallback with the once-said stderr line. A repo whose list fails (said once). The dies: `watch: no epic <file>` and `watch: no repo to watch` (exit 1). Signals: TERM, HUP and INT during the nap, each to swarm.sh's pid alone and to its group (six). Each records the exit code and that watch-seen is not written after the signal. Measure the six codes on macOS bash 3.2 and CI's Linux bash 5 and add them as watch's signal rows in docs/port/exit-codes.tsv. The waiting-agents lines are watch-prs-binary's (tests/diff_fixtures_watch_waiting.sh): none here.

**Done when:**
- tests/diff_run.sh --base <base> HEAD is clean for every fixture in tests/diff_fixtures_watch.sh.
- The PR lists each fixture with the line and exit code it records; docs/port/exit-codes.tsv's watch signal rows quote the bash 3.2 and bash 5 runs.
- For every fixture, a worktree copy without .git with the behaviour that fixture observes broken makes tests/diff_run.sh against the unbroken tree go red on it. The PR lists each break (the stall line dropped, the opened events line dropped, epic-done printed with a list failure, the REST stderr line said twice, TERM trapped and ignored, and so on) and quotes each red line.
- From the PR's diff-run job log, no fixture takes more than 5 s.
