---
kind: code
status: blocked
epic: port-reconcile
risk: high
port: true
depends_on: [nopy-expect, readers-exit, port-tell, costs-diff-rule]
needs: nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/costs_diff.go, bin/ported/_costs-diff, bin/lib/board.sh:costs_diff, tests/diff_fixtures_costs_diff.sh, tests/nopy_list.txt:costs_diff_body line, docs/port/exit-codes.tsv:_costs-diff rows, docs/port/fields.tsv:story costs row]
estimate_lines: 150
easy: false
---

# costs_diff runs in Go, and bash's costs_diff runs the binary

Needs nopy-expect's FX_EXPECT; nothing from this epic. risk high: merge_pr's money hold reads it (bin/lib/merge.sh:1323), as pr-stories-go is high for the same hold. P2's port PR for costs_diff (bin/lib/board.sh:2436-2445), whose only caller is merge_pr's money hold (bin/lib/merge.sh:1323, for --board and --lead PRs). New package internal/costsdiff: Path(diff) gives the first file whose added or removed lines hold a costs: line or a block-list line under one, the key read as the awk reads it (diff/---/+++ headers, the hunk's @@ context, blank and comment lines skipped, lower-cased). Entry `_costs-diff` reads the diff on stdin, with its marker, reached only by binary_run, as `_review-carry` is. Bash costs_diff becomes one binary_run line, so merge.sh does not change. New body fixture fx_costs_diff_body in tests/diff_fixtures_costs_diff.sh runs the binary on recorded diffs; The fixture sets FX_EXPECT (nopy-expect); tests/nopy_list.txt gains `costs_diff_body python3 awk sed perl`.

Re-read note (hold-reasons): costs-diff-rule writes internal/costsdiff (Path) and its Go tests first. This story reuses costsdiff.Path and keeps only the `_costs-diff` entry, bash's binary_run line and its differential fixture fx_costs_diff_body.

**Done when:**
- (1) docs/port/fields.tsv's story costs row names the Go in read_by. costs_diff is one binary_run line, and merge_pr's line is unchanged. (2) Go tests cover a costs: line added, one removed, a block-list item under costs:, a key past the hunk's context taken from the @@ line, a comment line skipped, /dev/null sides and no match; each goes red on a worktree copy without .git with its rule broken, and the PR quotes the FAIL lines. (3) The differential run is clean for fx_costs_diff_body and fx_merge_money_hold; tests/merge_costs_setting_test.sh and merge_test.sh pass; tests/nopy_test.sh passes, its FX_EXPECT met. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included. shellcheck and make check pass; scripts/select-tests.sh --run passes.
