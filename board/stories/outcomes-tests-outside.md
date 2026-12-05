---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing: tests only, against the bash.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/subagent_cost_test.sh:wrong-width check, tests/dataset_test.sh:badpy python3 stub case]
estimate_lines: 90
easy: true
---

# Tests-only: subagent_cost_test.sh and dataset_test.sh drive swarm.sh from outside, not outcomes_join.py and outcomes_rows.py by name

Tests only (P2's first PR), for docs/port/tests.tsv:46 and :145. No file under bin/ changes.
- tests/subagent_cost_test.sh:63-70 runs bin/lib/outcomes_join.py by its path with a hand-made SWARM_ROWS. Drive the same rule through `swarm.sh outcomes`: give one builder a session log whose cwd is <x>-wt/<a name with a tab>, so its row comes out one column too wide. That is the damaged log outcomes_join.py:128-131 guards.
- tests/dataset_test.sh:191-194 and :262 put a python3 stub first on PATH that fails outcomes_rows.py. Make outcomes fail from outside instead, for example with an agents.tsv the run cannot read (mode 000; skip the case under root and say so). Keep the check: dataset dies naming outcomes and leaves dataset.jsonl as it was.

**Done when:**
- (1) Neither file names outcomes_join.py or outcomes_rows.py outside a comment, and dataset_test.sh writes no python3 stub. (2) make test TESTS='tests/subagent_cost_test.sh tests/dataset_test.sh' passes on the bash. (3) On a worktree copy without .git, the wrong-width check goes red when outcomes_join.py's width check (:128) is removed, and the dataset check goes red when dataset_report stops dying on a failed outcomes run (bin/lib/reports.sh:263). The PR quotes the FAIL lines. (4) scripts/select-tests.sh --run passes.
