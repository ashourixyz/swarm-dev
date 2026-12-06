---
kind: code
status: blocked
epic: port-reconcile
risk: high
port: true
depends_on: [red-log-go, fix-logs-go, base-reads-switch, nopy-expect, readers-exit, port-tell]
needs: red-log-go: KeyReds, RedMains, MainRed. fix-logs-go: MainKey, CIData, RedNamesOnly. base-reads-switch: binary.sh sourced in events_tail_merge_test.sh. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/fix_reads.go, cmd/swarm/fix_reads_test.go, bin/ported/_key-reds, bin/ported/_red-mains, bin/ported/_main-red, bin/ported/_main-key, bin/ported/_ci-data, bin/ported/_red-names-only, bin/lib/merge.sh:key_reds, bin/lib/merge.sh:red_mains, bin/lib/merge.sh:main_red, bin/lib/merge.sh:main_key, bin/lib/merge.sh:ci_data, bin/lib/merge.sh:red_names_only, tests/diff_fixtures_fix_reads.sh, tests/nopy_list.txt:fix_reads_body line, docs/port/exit-codes.tsv:red reader rows, scripts/test-map.tsv:cmd/swarm/fix_reads.go row]
estimate_lines: 260
easy: false
---

# The red-main log's readers run in Go, and their bash is one binary_run line each

Needs red-log-go's KeyReds, RedMains and MainRed, fix-logs-go's MainKey, CIData and RedNamesOnly, base-reads-switch's sourcing of bin/lib/binary.sh in tests/events_tail_merge_test.sh, and nopy-expect's FX_EXPECT. P2's port PR for the readers. Entries reached by binary_run, each with its marker: `_key-reds <key> [live]`, `_red-mains`, `_main-red`, `_main-key <repo> <base>`, `_ci-data` (stdin) and `_red-names-only <checks>`, in cmd/swarm/fix_reads.go. Bash key_reds, red_mains, main_red, main_key, ci_data and red_names_only become one binary_run line each, so every caller stays as it is: next_step (bin/lib/board.sh:538,541), lead_bases (bin/lib/lifecycle.sh:3411,3450), :4104,4120,4157, merge_pr (bin/lib/merge.sh:1836,1843,1905) and bash fix_main and clear_red_main until fix-main-switch. tests/events_tail_merge_test.sh's key_reds, red_mains and main_key checks (:131-155) run through the shims, never skipped. Body fixture fx_fix_reads_body in tests/diff_fixtures_fix_reads.sh with FX_EXPECT.

**Done when:**
- (1) The six functions are one binary_run line each. (2) tests/diff_run.sh --base <the tree before> <head> is clean for fx_merge_red_main, fx_fix_main_run, fx_fix_main_green and fx_fix_reads_body. (3) tests/events_tail_merge_test.sh, next_test.sh, wait_lead_heads_test.sh, merge_main_ci_test.sh and retire_fixes_ancestry_test.sh pass, with no check skipped. (4) On a worktree copy without .git, events_tail_merge_test.sh goes red with the Go's live rule broken, and next_test.sh with MainRed's escalated skip dropped; the PR quotes the FAIL lines. (5) tests/nopy_test.sh passes with `fix_reads_body python3 awk sed perl`, its FX_EXPECT met. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included. shellcheck and make check pass; scripts/select-tests.sh --run passes.
