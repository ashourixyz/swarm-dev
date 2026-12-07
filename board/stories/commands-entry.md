---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [version-switch, update-switch, loop-exit]
needs: version-switch: the version entry. update-switch: the update entry.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/commands.go, cmd/swarm/commands_test.go, bin/ported/_commands, tests/swarm_commands.sh, tests/doc_check_test.sh:header comment, tests/skill_test.sh:header comment, tests/port_names_test.sh:header comment, docs/port/tests.tsv:doc_check_test.sh, port_names_test.sh and skill_test.sh rows, docs/port/exit-codes.tsv:_commands row, scripts/test-map.tsv:cmd/swarm/commands row]
estimate_lines: 130
easy: true
---

# The command list the doc tests read comes from the binary's table

Needs version-switch and update-switch: the version and update entries, so the list keeps both. Entry `_commands` in cmd/swarm/commands.go, needsFrame false, marker bin/ported/_commands: it prints every entry's name but fixtures', sorted, one per line. The tests run the binary directly, so it logs nothing there. Through swarm.sh it is logged like any `_` helper outside READ_ONLY_COMMANDS, so this edits neither that list nor RO_EXPECTED, whose block frame-tests-outside rewrites. tests/swarm_commands.sh's swarm_commands <root> runs the tree's binary (SWARMDEV_BIN, which make test sets; else it fails naming it) as `_commands`. It never reads dispatch's arms, the early case or bin/ported/, and fails when the list is empty. tests/doc_check_test.sh (:32), port_names_test.sh (:56), skill_test.sh (:26) and events_test.sh read through it. Fix the header comments that say where the names come from (doc_check_test.sh:4-5, skill_test.sh:3-4, port_names_test.sh:3-4, swarm_commands.sh:1-11). The go_check rows for doc_check, port_names and skill_test (docs/port/tests.tsv:51,131,156) say the markers stand in for the Go table until port-frame: this is that move.

**Done when:**
- (1) tests/doc_check_test.sh, tests/port_names_test.sh, tests/skill_test.sh and tests/events_test.sh pass, each reading the list through `_commands`. (2) The PR shows that on its base the list equals the old union (dispatch arms, the early case and the markers) minus fixtures, as an empty diff. (3) On a worktree copy without .git, `_commands` printing nothing turns all four red, and an entry left out of its output turns doc_check or skill_test red; the PR quotes the FAIL lines. (4) go test ./cmd/swarm/ has a case that the list holds every non-fixture entry.
