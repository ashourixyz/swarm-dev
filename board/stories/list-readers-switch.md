---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [board-lists-go, plugin-repo-go, graph-fixtures, sleep-scale-tests-outside, graph-tests-outside, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-lists-go: SlugList, FMList, StoryDeps; plugin-repo-go: the `_reader` entry; graph-fixtures: the populated-board fixtures and speed rows; sleep-scale-tests-outside: `board stories` no longer runs in a sourced shell with no frame; graph-tests-outside: report_snapshot no longer sources board.sh; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_lists.go, cmd/swarm/reader_lists_test.go, bin/lib/board.sh:slug_list, bin/lib/board.sh:fm_list, bin/lib/board.sh:story_deps, bin/lib/board.sh:story_deps loop callers, bin/lib/build.sh:fm_list loop caller, tests/nopy_list.txt:fx_reader_lists_body line, tests/diff_fixtures_lists.sh]
estimate_lines: 280
easy: false
---

# Bash's slug_list, fm_list and story_deps run the binary, batched where they loop

risk high: about 50 bash call sites, merge's story_deps (bin/lib/merge.sh:2090-2091) among them, and next and status loop over them. Uses SlugList, FMList and StoryDeps from board-lists-go and the `_reader` entry from plugin-repo-go. Forms slug-list, fm-list (one key over many files) and story-deps (many files) in cmd/swarm/reader_lists.go. bash slug_list, fm_list and story_deps become one binary_run line each, so the rule has one copy. Where a caller loops over stories or epics (`board stories` loops in hld_resumable's leftovers, story_deps at :945, :1196-1218, :1303, :1383, :2963, :2999, fm_list at :941, :1382, :1420; build.sh:2469), it calls the batched form once. Name each caller changed. A call outside a loop stays one start, which replaces today's get_fm-plus-slug_list pair. Body fixture fx_reader_lists_body runs the three forms on the binary directly, in config-port's pattern.

**Done when:**
- slug_list, fm_list and story_deps are one binary_run line each. tests/next_test.sh, tests/status_states_test.sh, tests/sleep_scale_test.sh, tests/merge_rules_test.sh and tests/build_test.sh pass. `tests/diff_run.sh --base origin/main HEAD` is clean for graph-fixtures', epic-guard-tests-outside's and fx_reader_lists_body. tests/nopy_list.txt has `fx_reader_lists_body python3 awk sed perl` and tests/nopy_test.sh passes. The speed job's status_board and next_board rows are within bounds. A test counts the binary starts for `swarm.sh next` on graph-fixtures' board and it does not grow with the story count; the PR body shows it FAIL from a worktree copy with one loop's batch replaced by a call per story.
