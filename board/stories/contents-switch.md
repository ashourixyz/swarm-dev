---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [pr-contents-go, plugin-repo-go, grants-tests-outside, merge-reader-fixtures, ci-gate-switch, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: pr-contents-go: Contents; plugin-repo-go: the `_reader` entry; grants-tests-outside: the grants cases of tests/pr_contents_test.sh run from outside; merge-reader-fixtures: the release fixtures; ci-gate-switch: also edits bin/lib/merge.sh:pr_contents; this lands after it; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_contents.go, cmd/swarm/reader_contents_test.go, bin/lib/merge.sh:pr_contents, tests/pr_contents_test.sh:direct pr_contents checks, tests/nopy_list.txt:fx_reader_contents_body line, tests/diff_fixtures_contents.sh]
estimate_lines: 200
easy: false
---

# Bash's pr_contents runs the Go, keeping 1 for absent and 2 for every other failure

Listed for the user: merge_read and release_check run pr_contents. Uses Contents from pr-contents-go and the `_reader` entry from plugin-repo-go. Form contents in cmd/swarm/reader_contents.go: exit 0 with the bytes, 1 on a 404, and a distinct code on any other failure. bash pr_contents becomes one binary_run line, mapping exit 1 to absent and any other non-zero exit, a binary that cannot start included, to 2: a binary_run die and a Go die both exit 1 today, which every `$(...)` caller would read as absent (release_check, merge.sh:3336,3339; merge_read, :339). Its python3 goes. Move tests/pr_contents_test.sh's direct checks (raw bytes, exit codes, stderr, escaped path and ref) from sourcing merge.sh onto `swarm.sh _reader contents` against the gh stub, keeping each assertion. Body fixture fx_reader_contents_body runs the form on the binary directly, in config-port's pattern.


From the plan's codex review: keep absence apart from a failed binary. The Go contents form returns its own absence status (3), never 1, so a binary that cannot start or exits 1 stays a failure (2). Only the bash `pr_contents` wrapper turns the absence status into today's 1, at its boundary, so `merge_read` and `release_check` never read an unavailable reader as an absent file.

**Done when:**
- pr_contents is one binary_run line. tests/pr_contents_test.sh no longer sources merge.sh and keeps every assertion it had, and tests/merge_rules_test.sh and the release tests pass. A case with SWARMDEV_BIN set to a script that exits 1 shows pr_contents returning 2, not 1. `tests/diff_run.sh --base origin/main HEAD` is clean for merge-reader-fixtures' release fixtures and fx_reader_contents_body. tests/nopy_list.txt has `reader_contents_body python3 awk sed perl` and tests/nopy_test.sh passes. The PR body repeats grants-tests-outside's pr_contents mutation proof on the Go, and shows a FAIL from a worktree copy where a binary that cannot start reads as absent.
