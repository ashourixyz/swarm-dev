---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_wait_pr.sh, docs/port/exit-codes.tsv:wait-pr signal rows]
estimate_lines: 290
easy: false
---

# wait-pr's exits, its red scan and its signals have differential fixtures

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. Tests only, on the bash; nothing under bin/ changes. Add tests/diff_fixtures_wait_pr.sh on tests/merge_fixture.sh's project and gh stub, with SWARM_MERGE_POLL=1 so no fixture pauses past a second. Each fixture records stdout, stderr, the exit code and the files it writes. Fixtures: green (the `head` line and the indented checks); a story PR's first green (events.tsv's first-green line and the .swarm/first-green marker); red with escalate_ladder off; red in a review-<slug> pane under escalate_ladder with fewer red heads than STEP_UP_RED_HEADS (the scan notes and judges heads in .swarm/red-heads.tsv and steps nothing up); and each exit-2 form: a gh error, a conflict, no check runs past SWARM_WAIT_PR_GRACE, an expected workflow with no run, a head that is not --head past the grace, the deadline, a spent budget past --timeout, a usage error, a setting that is not whole seconds, and a frame die (a bad config line). Signals: TERM, HUP and INT sent during a pause, each once to swarm.sh's pid alone and once to its process group (six fixtures). Each records the exit code and that no gh call starts after the signal (the gh stub logs each start). Measure the six codes on macOS bash 3.2 (the builder's machine) and on Linux bash 5 (CI's test-shard), and add them as wait-pr's signal rows in docs/port/exit-codes.tsv, quoting both runs. tests/diff_fixtures_ci_gate.sh's fx_ci_gate_wait_pr_green and fx_ci_gate_wait_pr_pending stay; add no copy of them. The nopy and speed lines come with wait-pr-switch.

**Done when:**
- tests/diff_run.sh --base <base> HEAD is clean for every fixture in tests/diff_fixtures_wait_pr.sh.
- The PR lists each fixture with the exit code it records; docs/port/exit-codes.tsv's wait-pr rows match them, and its signal rows quote the bash 3.2 and bash 5 runs.
- For every fixture, a worktree copy without .git with the behaviour that fixture observes broken makes tests/diff_run.sh against the unbroken tree go red on it. The PR lists each break (the first-green line dropped, the conflict exit made 1, the trap's exit 2 made 1, the --head grace ignored, a red head not noted in red-heads.tsv, TERM trapped and ignored, and so on) and quotes each red line.
- From the PR's diff-run job log, no fixture takes more than 5 s.
