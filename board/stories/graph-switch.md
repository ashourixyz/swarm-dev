---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [graph-go, costs-go, plugin-repo-go, graph-tests-outside, graph-fixtures, merge-reader-fixtures, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: graph-go: internal/graph's graph readers; costs-go: internal/graph's costs readers; plugin-repo-go: the `_reader` entry; graph-tests-outside: report_snapshot runs from outside; graph-fixtures: the populated-board fixtures; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_graph.go, cmd/swarm/reader_graph_test.go, bin/lib/board.sh:blocked_why, bin/lib/board.sh:open_deps, bin/lib/board.sh:open_parents, bin/lib/board.sh:open_item, bin/lib/board.sh:has_child_epics, bin/lib/board.sh:epic_after_only, bin/lib/board.sh:money_walk, bin/lib/board.sh:costs_money, bin/lib/board.sh:costs_value, bin/lib/board.sh:waiting_on_user blocked loop, bin/lib/board.sh:open_item callers, docs/port/fields.tsv:depends_on and costs rows, tests/nopy_list.txt:fx_reader_graph_body line, tests/diff_fixtures_graph.sh:fx_reader_graph_body]
estimate_lines: 300
easy: false
---

# Bash's graph and costs readers run the binary, batched where they loop

risk high and listed for the user: merge's money hold runs money_walk and costs_money. Uses internal/graph from graph-go and costs-go, and the `_reader` entry from plugin-repo-go. Forms blocked-why, open-deps, open-parents, open-item, has-child-epics, epic-after-only, money-walk, costs-money (a yes or no, status only) and costs-value in cmd/swarm/reader_graph.go. Each takes many slugs in one call and prints one line each. bash blocked_why, open_deps, open_parents, open_item, has_child_epics, epic_after_only, money_walk, costs_money and costs_value become one binary_run line each, and costs_value's awk goes. Batch the loops so a loop costs one process start: waiting_on_user's blocked_why per blocked story (board.sh:2802), open_item's callers (:1222, :1432-1433) and epic_after_only's (:1419). Name each caller changed in the PR. Body fixture fx_reader_graph_body runs every form on the binary directly, in config-port's pattern (status and next start python3 for now_ms, tests/nopy_list.txt:12, so they cannot carry the nopy line).

**Done when:**
- The nine bash functions are one binary_run line each. tests/report_snapshot_test.sh, tests/next_test.sh, tests/status_states_test.sh and tests/merge_rules_test.sh pass. `tests/diff_run.sh --base origin/main HEAD` is clean for graph-fixtures', merge-reader-fixtures' and fx_reader_graph_body. tests/nopy_list.txt has `fx_reader_graph_body python3 awk sed perl` and tests/nopy_test.sh passes. The speed job's status_board and next_board rows are within bounds. A test counts the binary starts for `swarm.sh status --all` over a board with 5 blocked stories, 2 epics and 2 costs holds, and it equals the count with one story of each; the PR body shows it FAIL from a worktree copy with the batch replaced by a call per item. The PR body repeats graph-tests-outside's mutation proofs on the Go.
