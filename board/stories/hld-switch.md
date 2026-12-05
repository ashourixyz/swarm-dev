---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [hld-go, hld-plan-go, plugin-repo-go, grants-fixtures, graph-fixtures, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: hld-go: ItemHLD, Grants, OneHLD; hld-plan-go: hld_due, epics_last and their helpers; plugin-repo-go: the `_reader` entry; grants-fixtures, graph-fixtures: the public fixtures this keeps clean; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_hld.go, cmd/swarm/reader_hld_test.go, bin/lib/board.sh:item_hld, bin/lib/board.sh:hld_grants, bin/lib/board.sh:hld_due, bin/lib/board.sh:hld_epics, bin/lib/board.sh:hld_planned, bin/lib/board.sh:hld_resumable, bin/lib/board.sh:hld_resuming, bin/lib/board.sh:epics_last, bin/lib/board.sh:hld_top, bin/lib/board.sh:hld_lines, bin/lib/board.sh:epic_links, bin/lib/board.sh:no_agent_granted callers, bin/lib/board.sh:staged_draft, bin/lib/lifecycle.sh:no_agent_lines, docs/port/fields.tsv:hld and grants rows, tests/nopy_list.txt:fx_reader_hld_body line, tests/diff_fixtures_hld.sh]
estimate_lines: 280
easy: false
---

# Bash's item_hld, hld_grants, hld_due and epics_last run the binary

Listed for the user: merge's no_agent_granted and the release read item_hld and hld_grants. Uses internal/hld from hld-go and hld-plan-go, and the `_reader` entry from plugin-repo-go. Forms item-hld (with the epics dir and hld dir arguments), hld-grants (its `<file>:<line>` die texts kept), hld-due and epics-last in cmd/swarm/reader_hld.go. Each takes many files per call and prints one line each. bash item_hld, hld_grants, hld_due and epics_last become one binary_run line each; hld_epics, hld_planned, hld_resumable and hld_resuming are deleted where nothing in bash calls them after that, else forwarded. hld_top, hld_lines and epic_links: grants-port deletes plan_head, their last other caller; whichever of the two merges second deletes them. Speed: no_agent_granted runs item_hld and hld_grants per story in review (board.sh:3335, :1328; lifecycle.sh:4837) and staged_draft per staged draft (board.sh:942). Make those loops call the form once with every file, and name each caller changed. docs/port/fields.tsv's hld and grants rows name the Go. Body fixture fx_reader_hld_body runs the four forms on the binary directly, in config-port's pattern.

**Done when:**
- The four bash functions are one binary_run line each. tests/merge_rules_test.sh (:897, :900, the die texts), tests/board_pr_test.sh, tests/grants_test.sh, tests/next_test.sh, tests/plan_hld_test.sh and the release tests that pass view dirs (merge.sh:3447, :3459) pass. `tests/diff_run.sh --base origin/main HEAD` is clean for grants-fixtures', graph-fixtures' and epic-guard-tests-outside's fixtures and fx_reader_hld_body. tests/nopy_list.txt has `fx_reader_hld_body python3 awk sed perl` and tests/nopy_test.sh passes. The speed job's status_board and next_board rows are within bounds. A test counts one binary start for no_agent_granted over three stories in review; the PR body shows it FAIL from a worktree copy with the batch replaced by a call per story.
