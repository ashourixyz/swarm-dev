---
kind: code
status: blocked
epic: port-reconcile
risk: high
port: true
depends_on: [fix-logs-go, fix-main-fixtures, nopy-expect, readers-exit, port-tell]
needs: fix-logs-go: MainNotes and RunFailLines. fix-main-fixtures: the flaky fixtures. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/fix_notes.go, cmd/swarm/fix_notes_test.go, bin/ported/_main-notes, bin/ported/_run-fail-lines, bin/lib/merge.sh:main_notes, bin/lib/merge.sh:run_fail_lines, tests/diff_fixtures_fix_notes.sh, tests/nopy_list.txt:main_notes_body line, docs/port/exit-codes.tsv:main notes rows, docs/port/swarm-names.tsv:SWARM_MERGE_POLL row, scripts/test-map.tsv:cmd/swarm/fix_notes.go row]
estimate_lines: 200
easy: false
---

# A green base's flaky notes and the failed runs' FAIL lines run in Go, and their bash is one binary_run line each

Needs fix-logs-go's MainNotes and RunFailLines, fix-main-fixtures' fx_merge_flaky and fx_merge_board_flaky, and nopy-expect's FX_EXPECT. P2's port PR for main_notes and run_fail_lines. Entries reached by binary_run, with markers: `_main-notes <repo> <target> <ok>`, the target passed explicitly, and `_run-fail-lines <repo> <run id> <end> [attempt]`, in cmd/swarm/fix_notes.go. Bash main_notes becomes one binary_run line passing MERGE_TARGET, so merge_pr (bin/lib/merge.sh:1823) does not change; bash run_fail_lines one line for bash fix_main until fix-main-switch. docs/port/swarm-names.tsv's SWARM_MERGE_POLL row names the Go where it is read. Body fixture fx_main_notes_body in tests/diff_fixtures_fix_notes.sh with FX_EXPECT.

**Done when:**
- (1) main_notes and run_fail_lines are one binary_run line each. (2) tests/diff_run.sh --base <the tree before> <head> is clean for fx_merge_flaky, fx_merge_board_flaky, fx_merge_red_main and fx_main_notes_body; each flake event names the story's target, or the PR's under --board. (3) On a worktree copy without .git, fx_merge_flaky differs with the target argument dropped from the shim; the PR quotes the diff lines. (4) tests/merge_main_ci_test.sh and merge_test.sh pass; tests/nopy_test.sh passes with `main_notes_body python3 awk sed perl`, its FX_EXPECT met. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included. shellcheck and make check pass; scripts/select-tests.sh --run passes.
