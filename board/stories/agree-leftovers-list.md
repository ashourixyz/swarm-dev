---
kind: lead
status: blocked
epic: port-leftovers
depends_on: [survey-bash-tests, survey-port-tools, read-leaning-tests-1, read-leaning-tests-2, read-leaning-tests-3, read-leaning-tests-4]
needs: survey-bash-tests (docs/port-leftovers/bash-tests.tsv and its page), survey-port-tools (docs/port-leftovers/tools.tsv and its page), read-leaning-tests-1 (docs/port-leftovers/read-1.tsv), read-leaning-tests-2 (docs/port-leftovers/read-2.tsv), read-leaning-tests-3 (docs/port-leftovers/read-3.tsv), read-leaning-tests-4 (docs/port-leftovers/read-4.tsv)
touches: [board/epics/port-leftovers.md]
estimate_lines: 0
easy: true
---

# Lead: the user agrees what goes before anything is deleted

Needs the two surveys' lists in docs/port-leftovers/, and the four readings of the rows the bash survey guessed at (read-1.tsv to read-4.tsv there), which win over its rows.

The list of port tools (tools.tsv) is put to the user on its own, first. Once they agree it, the lead records their dated yes in the epic and plans its deletions at once, without waiting for the readings.

1. Lead: give the user a short summary of both lists: what goes, what stays, what moves to Go, the CI time and lines saved, and each `guess` that matters.
2. **You:** agree the list, or name the rows to change.
3. Lead: record the user's dated answer in the epic, then plan the deletion stories from it with /swarm-dev:plan-epic. No PR over 300 files, and each deletion shows that something else still fails for the same break.

**Done when:** the epic quotes the user's dated yes, and the deletion stories are on the board.
