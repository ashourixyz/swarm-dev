---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [protected-paths-go, plugin-repo-go, grants-fixtures, merge-reader-fixtures, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: protected-paths-go: Protected, OwnRepo, OwnDir, CodeDir; plugin-repo-go: plugin.Repo and the `_reader` entry; grants-fixtures, merge-reader-fixtures: the public fixtures this must keep clean; board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_protected.go, cmd/swarm/reader_protected_test.go, bin/lib/board.sh:OWN_PROTECTED, bin/lib/board.sh:OWN_CODE, bin/lib/board.sh:own_repo, bin/lib/board.sh:protected_paths, bin/lib/board.sh:pr_hld protected_paths call, bin/lib/merge.sh:protected_hold, bin/lib/merge.sh:own_unknown, internal/merge/protected_bash_test.go, tests/doc_check_test.sh:OWN_PROTECTED read, tests/nopy_list.txt:fx_reader_protected_body line, tests/diff_fixtures_protected.sh]
estimate_lines: 260
easy: false
---

# Bash's protected-path checks run the Go list, fail closed, and the bash lists go

Listed for the user: protected_hold is merge_pr's. Uses Protected, OwnRepo, OwnDir and CodeDir from protected-paths-go, plugin.Repo and the `_reader` entry from plugin-repo-go. Forms protected (paths on stdin, the repo, any-case or not), own-repo (exit 0, 1, 2 as own_repo) and own-code (the code filter) in cmd/swarm/reader_protected.go. bash protected_paths and own_repo become one binary_run line each. protected_hold's OWN_CODE grep (bin/lib/merge.sh:505) and own_unknown's OWN_PROTECTED grep (:524) ask the Go forms. Delete OWN_PROTECTED and OWN_CODE from board.sh, and delete protected-paths-go's comparison test. tests/doc_check_test.sh:49 reads OWN_PROTECTED out of board.sh's text; move it onto the Go list (a `_reader protected --list` form, or the Go source's list) so it still finds every own dir. Fail closed: bash protected_paths could not fail (`|| true`, board.sh:2576), and its callers never check its exit. Now protected_hold holds the PR on a non-zero exit, saying the protected check could not run, and pr_hld returns under no HLD. Land before protected-hold-grant (status later, no epic), which changes protected_hold: when that story is scheduled it gets depends_on protected-switch. Body fixture fx_reader_protected_body runs the three forms on the binary directly, in config-port's pattern.

**Done when:**
- bin/lib/board.sh has no OWN_PROTECTED or OWN_CODE; protected_paths and own_repo are one binary_run line each. tests/merge_protected_hold_test.sh (own repo unknown, :168-179), tests/merge_rules_test.sh, tests/grants_test.sh and tests/doc_check_test.sh pass. `tests/diff_run.sh --base origin/main HEAD` is clean for grants-fixtures' and merge-reader-fixtures' fixtures and fx_reader_protected_body. A case with SWARMDEV_BIN set to a script that exits 1 shows protected_hold holding the PR and grants printing none. tests/nopy_list.txt has `fx_reader_protected_body python3 awk sed perl` and tests/nopy_test.sh passes. The PR body has FAIL lines from a worktree copy where protected_hold merges when the binary fails, and where own_unknown loses its note.
