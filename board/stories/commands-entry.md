---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [version-switch, update-switch, loop-exit]
needs: version-switch: the version entry. update-switch: the update entry.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/commands.go, cmd/swarm/commands_test.go, bin/ported/_commands, tests/swarm_commands.sh, tests/doc_check_test.sh:header comment, tests/skill_test.sh:header comment, tests/port_names_test.sh:header comment, docs/port/tests.tsv:doc_check_test.sh, port_names_test.sh and skill_test.sh rows, docs/port/exit-codes.tsv:_commands row, scripts/test-map.tsv:cmd/swarm/commands row, tests/diff_run_skip_test.sh:stand-in trees]
estimate_lines: 130
easy: true
---

# The command list the doc tests read comes from the binary's table

Needs version-switch and update-switch: the version and update entries, so the list keeps both. Entry `_commands` in cmd/swarm/commands.go, needsFrame false, marker bin/ported/_commands: it prints every entry's name but fixtures', sorted, one per line. The tests run the binary directly, so it logs nothing there. Through swarm.sh it is logged like any `_` helper outside READ_ONLY_COMMANDS, so this edits neither that list nor RO_EXPECTED, whose block frame-tests-outside rewrites. tests/swarm_commands.sh's swarm_commands <root> runs the tree's binary (SWARMDEV_BIN, which make test sets; else it fails naming it) as `_commands`. It never reads dispatch's arms, the early case or bin/ported/, and fails when the list is empty. tests/doc_check_test.sh (:32), port_names_test.sh (:56), skill_test.sh (:26) and events_test.sh read through it. Fix the header comments that say where the names come from (doc_check_test.sh:2-5, skill_test.sh:2-4, port_names_test.sh:2-4, swarm_commands.sh:1-12). The go_check rows for doc_check, port_names and skill_test (docs/port/tests.tsv:71,154,181) say the markers stand in for the Go table until port-frame: this is that move.

Re-read (2026-12-24, reread-port-frame, main dba9f730f): tests/diff_run.sh is a fifth reader (#2146; :203-206, :238-239, :320-324). Its stage run reads both trees' commands through swarm_commands, to skip a fixture whose command tree a lacks. Tree a is a release tag, whose binary may have no `_commands`. SWARMDEV_BIN is this checkout's binary, not tree a's. So, for the tree it is given, swarm_commands runs that tree's own binary when it has a `_commands` entry, and otherwise reads the dispatch arms, the early case and the markers as today, as marker-readers' tree_runs does for a marker. tests/diff_run_skip_test.sh builds stand-in trees for it (:30, :62). The copies in tests/diff_allow_test.sh, diff_base_test.sh, diff_run_hooks_test.sh, diff_run_order_test.sh and diff_run_test.sh take swarm_commands.sh with diff_run.sh, and each passes unchanged.

**Done when:**
- (1) tests/doc_check_test.sh, tests/port_names_test.sh, tests/skill_test.sh and tests/events_test.sh pass, each reading the list through `_commands`. (2) The PR shows that on its base the list equals the old union (dispatch arms, the early case and the markers) minus fixtures, as an empty diff. (3) On a worktree copy without .git, `_commands` printing nothing turns all four red, and an entry left out of its output turns doc_check or skill_test red; the PR quotes the FAIL lines. (4) go test ./cmd/swarm/ has a case that the list holds every non-fixture entry.
- For a tree whose binary has no `_commands`, swarm_commands gives the old union, and tests/diff_run_skip_test.sh and tests/diff_run_test.sh pass. On a worktree copy without .git, the skip test goes red with the fallback dropped; the PR quotes the FAIL lines.
