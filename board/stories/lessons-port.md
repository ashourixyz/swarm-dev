---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [moved-port, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: moved-port: cmd/swarm/moved.go's pointer function and tests/diff_fixtures_moved.sh, which lessons joins; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/moved.go:lessons entry, cmd/swarm/moved_test.go:lessons cases, bin/ported/lessons, bin/swarm.sh:lessons arm, bin/lib/reports.sh:moved, docs/port/exit-codes.tsv:lessons rows, tests/removed_test.sh:lessons exit check, tests/diff_fixtures_moved.sh:fx_moved, tests/diff_fixtures_moved.sh:fx_lessons_body, tests/nopy_list.txt:lessons_body line]
estimate_lines: 100
easy: true
---

# swarm.sh lessons runs in Go, and moved() is gone

Needs the pointer function and fx_moved from moved-port. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
lessons (bin/swarm.sh:819-820) with no argument or exactly --all prints moved's line for lessons. Anything else dies `usage: swarm.sh lessons [--all]` with exit 1. Nothing pins that exit today (docs/port/exit-codes.tsv:111 says none), so a check in tests/removed_test.sh pins it, and fx_moved gains lessons, `lessons --all` and `lessons x`. The lessons entry joins cmd/swarm/moved.go. Marker bin/ported/lessons. Delete the lessons arm and moved(), its last caller. docs/port/exit-codes.tsv's lessons rows name the Go and the new check. Body fixture fx_lessons_body in tests/diff_fixtures_moved.sh, two-tree, as dataset-switch's fx_dataset_body is (board/stories/dataset-switch.md:20), both trees running the same command: on a tree without bin/ported/lessons it runs `swarm.sh lessons`, the bash; on a tree with it, the tree's binary directly as `lessons`, with the environment bash's frame hands binary_run (the SWARMDEV_ frame, and PATH and the gh shim's variables as swarm.sh sets them), never through swarm.sh, whose frame starts awk (port-frame's). So stdout, stderr, exit, files and calls are all compared, nothing is dropped, and nopy-expect's kept stdout holds the line. A fixture that runs nothing on one tree cannot match. It sets FX_EXPECT to lessons' pointer line (nopy-expect). tests/nopy_list.txt gains `lessons_body python3 awk sed perl`, so the harness shows lessons starts none.

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> on fx_moved, fx_moved_body and fx_lessons_body shows no difference: the port plans none, so it has no allow entry. A regression is never allowed: a lost row or line, a changed figure or a changed exit is fixed, never allowed.
- (2) tests/removed_test.sh and tests/config_test.sh pass, and tests/nopy_test.sh passes with its line.
- (3) On a worktree copy without .git, the new check goes red when `lessons x` exits 0, and nopy_test.sh when the lessons entry starts `python3 -c 1`. The PR quotes the FAIL lines.
- (4) go test ./... and scripts/select-tests.sh --run pass.
