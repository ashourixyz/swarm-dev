---
kind: code
status: ready
epic: helpers-shared-base
port: true
depends_on: []
touches: [tests/merge_guard_test.sh:last, docs/port/copies.tsv:events_outcome tests/merge_guard_test.sh row, docs/port/tests.tsv:tests/merge_guard_test.sh row]
estimate_lines: 30
easy: true
---

# Tests-only: merge_guard_test.sh reads its events.tsv lines as text, not through bin/lib/events_outcome.py

Needs no story. Tests only (P2 step 1, the `py` mark of docs/port/tests.tsv's tests/merge_guard_test.sh row). tests/merge_guard_test.sh's last() imports bin/lib/events_outcome.py through python3. readers-exit ends with no .py under bin/lib, and no story on the board rewrites this importer (docs/port/copies.tsv), so it lands before readers-exit. Rewrite last() to read the log's last line as text: column 5 up to the first ` ~~ ` (EVENT_SEP) is the outcome, and the text after it, split on spaces and sorted, is the fields, as tell-tests-outside reads its own. Every check's want string stays as it is. Delete copies.tsv's events_outcome tests/merge_guard_test.sh row, unless the story that deletes events_outcome.py did it first, and drop `py` from tests.tsv's tests/merge_guard_test.sh row, keeping python3-stub, which port-guard's pg-nopy-refusals and pg-switch change. The python3 that reads plugin.json's version into VERSION reaches no bin/lib code and stays. Break points: the outcome keeping the ` ~~ ` tail; the fields left in the order the line holds them.

**Done when:**
- (1) tests/merge_guard_test.sh, tests/port_copies_test.sh and tests/port_tests_list_test.sh pass through make test TESTS=, and no line of merge_guard_test.sh names events_outcome. (2) On a worktree copy without .git with bin/lib/events_outcome.py deleted, merge_guard_test.sh still passes. (3) On that copy, the outcome keeping its tail turns the `its outcome() is merge-blocked: gh pr merge` check red, and unsorted fields turn `an agent's blocked merge logs slug=, role= and version=` red; the PR quotes the FAIL lines.
