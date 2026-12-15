---
kind: code
status: ready
fix: true
touches: [internal/unblockscan/unblockscan.go, internal/unblockscan/unblockscan_test.go, tests/unblock_scan_test.sh]
estimate_lines: 120
---

# Pin issue 2138's case in a test: unblock readies a story whose depends_on all moved to stories/done/ on a board outside a git repo

Fixes https://github.com/ashourixyz/swarm-dev/issues/2138.

On one board outside its git repo, on 2026-12-14 (v0.47.2), 13 stories across 7 epics stayed `blocked` after every story in their `depends_on` had merged and moved to `stories/done/`, and the epics' own `depends_on` were done too. `unblock` printed nothing for them, and in one case it printed `ready: mon-you-waf-test` while the file still said `status: blocked`.

On main the code looks right: `openItem` (internal/unblockscan/unblockscan.go, about :310) reads a `depends_on` slug whose file has left `stories/` as closed, so such a story should ready. On a board outside a repo, live status lives in `.swarm/board-state/`, so a story file that still says `blocked` after a `ready:` line is expected (finishsafe and #2109 wrote `status: done` into the moved file since). The issue may be fixed already or a misread of that split. A test decides it.

Test first. Build the issue's case: a board outside a git repo, live status in `.swarm/board-state/`, an epic whose `depends_on` are done, and a blocked story in it whose every `depends_on` has been moved to `stories/done/` the way `swarm.sh finish` and `reconcile` move them. Run `swarm.sh unblock`. If the test passes on main, the PR adds only the test and says the issue does not reproduce on main. If it fails, the builder fixes unblock in the same PR.

**Done when:**
- A test (unblockscan_test.go, or tests/unblock_scan_test.sh if the case needs the board-state files written on disk): the case above prints `ready: <slug>`, and the story's state in `.swarm/board-state/stories/<slug>` reads `status: ready` afterwards. Falsified by making `openItem` treat a missing file as open: the story stays blocked.
- A second case: a story whose `depends_on` names one story still in `stories/` (not done) stays blocked.
- The PR body says either that #2138 does not reproduce on main (with the test that pins it) or what was fixed, and quotes the issue's second case as expected behaviour on a board outside a repo: the file keeps `blocked`, board-state holds `ready`.
