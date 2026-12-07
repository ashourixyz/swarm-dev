---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [loop-exit]
needs: the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/events_test.sh:sourced agents.sh values, tests/events_test.sh:READ_ONLY_COMMANDS check, tests/events_test.sh:command loop comment, tests/events_test.sh:outcome tail cases, tests/events_test.sh:version cases, tests/events_test.sh:planted DIE_FILE check, internal/events/events_test.go:writer cases, internal/eventsoutcome/scan_test.go:reader rows, docs/port/tests.tsv:tests/events_test.sh row]
estimate_lines: 250
easy: false
---

# events_test drives swarm.sh from outside: no lib source, no lib Python, no read of bin/swarm.sh

Needs no story. Tests only, on the bash (P2 step 1), against tests/events_test.sh as loop-exit leaves it (docs/port/tests.tsv:71: lib, py, text). Rewrite every reach from outside. (a) from_agents sources bin/lib/agents.sh for EVENT_SEP and EVENT_OUTCOME_AWK (tests/events_test.sh:18-20): SEP becomes the log format's literal ` ~~ `, and the outcome is column 5 cut at it by the test's own reader. (b) The sed of READ_ONLY_COMMANDS out of bin/swarm.sh (:179-184) goes: the loop over every command (:186-213) already pins the read-only set from outside, and RO_EXPECTED stays the one written-out list. Reword the loop's comment (:186) so it no longer says where swarm_commands reads names. (c) The writer and reader block (:295-345): ev sources agents.sh's append_event (:298), read_py imports bin/lib/events_outcome.py (:324-329), and the separator and awk parity checks read both (:302, :345). Move each case to the Go copy that owns it: the writer's invalid-pair, trailing-separator and stderr cases to internal/events' TestLines and TestBadField, and the 13 reader rows (legacy, = in the outcome, herdr JSON) to internal/eventsoutcome's scan_test.go. Name the Go case for each, and add a table case where none pins it. Keep one outside check: a logged command (intervene, with cause=) whose column 5 is read back. (d) The version cases (:347-375): evv evals plugin_version out of bin/swarm.sh. Run a logged command from a plugin copy whose plugin.json says 1.2.3; the read-once rule is internal/events' TestVersionReadOnce, named in the PR. (e) The planted DIE_FILE check (:132) also plants SWARMDEV_DIE_FILE and SWARMDEV_FIELDS_FILE. Update the tests.tsv row's reach column.

**Done when:**
- (1) tests/events_test.sh passes on the bash with no source of bin/lib, no import of a bin/lib Python file, and no sed, eval or grep of bin/swarm.sh. (2) The PR lists each removed check beside the Go case or outside check that now pins it. (3) On a worktree copy without .git, events_test.sh goes red with `story` added to READ_ONLY_COMMANDS, with version= dropped from append_event's tail, and with binary_run keeping an inherited SWARMDEV_DIE_FILE. Each added Go case goes red with its rule broken (an invalid pair kept, the reader keeping the tail). The PR quotes the FAIL lines. (4) docs/port/tests.tsv's events_test.sh row names no lib or py reach; tests/port_tests_list_test.sh, go test ./internal/events/ ./internal/eventsoutcome/ and scripts/select-tests.sh --run pass.
