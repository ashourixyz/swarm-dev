---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [frontmatter-compare, plugin-repo-go, grants-fixtures, graph-fixtures, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: frontmatter-compare: GetFMOrGone matches get_fm_or_gone; plugin-repo-go: the `_reader` entry; grants-fixtures, graph-fixtures: public fixtures that run pr_stories; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/storyprs/storyprs.go, internal/storyprs/storyprs_test.go, cmd/swarm/reader_storyprs.go, bin/lib/board.sh:pr_stories, bin/lib/board.sh:stories_prs, tests/nopy_list.txt:fx_reader_storyprs_body line, tests/diff_fixtures_storyprs.sh]
estimate_lines: 220
easy: false
---

# Go maps a PR to its stories, and bash's pr_stories and stories_prs run the binary

risk high and listed for the user: merge_pr's story check runs pr_stories (bin/lib/merge.sh:236), and so does merge's money hold through pr_held (bin/lib/board.sh:1981). Add internal/storyprs: pr_stories and stories_prs (:1992-2010) exactly as the bash has them: case, brackets, commas, quotes and leading zeros folded, and no old-and-new-owner matching (#1282 did not touch pr_stories). stories_prs reads prs: with frontmatter's GetFMOrGone and retries once on ErrGone, as the ITEM_GONE retry does. Forms pr-stories and stories-prs in cmd/swarm/reader_storyprs.go; bash pr_stories and stories_prs become one binary_run line each, keeping exit 1 on a story that cannot be read. One process start per call, as today's one awk. Public fixtures: grants-fixtures' story PRs and graph-fixtures' costs holds. Body fixture fx_reader_storyprs_body runs both forms on the binary directly, in config-port's pattern.

**Done when:**
- `go test ./internal/storyprs/` passes with cases for a PR URL in another case, with brackets and quotes, with /pull/007, a story listing two PRs, a story gone between list and read (retried), and a PR under the old owner's URL (not matched). pr_stories and stories_prs are one binary_run line each. tests/merge_rules_test.sh and tests/grants_test.sh pass. `tests/diff_run.sh --base origin/main HEAD` is clean for grants-fixtures', graph-fixtures' and merge-reader-fixtures' fixtures and fx_reader_storyprs_body. tests/nopy_list.txt has `fx_reader_storyprs_body python3 awk sed perl` and tests/nopy_test.sh passes. The speed job's status_board and next_board rows are within bounds. The PR body shows a FAIL from a worktree copy where leading zeros are kept.
