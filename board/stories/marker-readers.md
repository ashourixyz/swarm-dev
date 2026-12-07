---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [commands-entry, loop-exit]
needs: commands-entry: the `_commands` entry.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_run.sh:tree_runs, tests/diff_fixtures_touches_rows.sh:body gate, tests/diff_fixtures_config.sh:body gate, tests/diff_fixtures_base_reads.sh:body gate]
estimate_lines: 170
easy: false
---

# Nothing in the tests reads bin/ported/ but the marker-table check, so the markers can go

Needs commands-entry: `_commands`, which says what a tree's binary runs. On the base, list every reader of bin/ported/ in tests/, scripts/ and cmd/ (today: tests/diff_fixtures_touches_rows.sh:49, the body gates that config-port and base-reads-switch add, tests/select_tests_test.sh:265, the binary_* tests' planted markers, and cmd/swarm/frame_test.go). Move each diff fixture's marker gate to a helper in tests/diff_run.sh, tree_runs <tree> <name>: true when the tree's binary lists the name in `_commands`, else when the tree has the marker, so a pre-port base still gates the same way. The binary_* tests plant bin/ported/config so dispatch runs the binary: they keep passing once the wrapper runs the binary for every name, so they stay as they are, and bash-retired, which owns those files, drops the plants. TestTableMatchesMarkers, the marker case in select_tests_test.sh and test-map's bin/ported/* row go with the markers, in frame-go-wire.

**Done when:**
- (1) No file under tests/ or scripts/ but tests/diff_run.sh tests for a file under bin/ported/ to pick what runs, and the PR lists each gate it moved. (2) tests/diff_run.sh --base <base> HEAD is clean on every gated fixture. (3) On a worktree copy without .git with bin/ported/ deleted, every gated body fixture still runs and prints what it prints with the markers (non-vacuity); on another copy, tree_runs answering false turns those fixtures' runs different; the PR quotes the lines. (4) scripts/select-tests.sh --run passes.
