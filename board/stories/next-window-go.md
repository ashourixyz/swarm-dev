---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reportwindow/window.go, internal/reportwindow/window_test.go, internal/reportwindow/testdata/, internal/reportwindow/bash_compare_test.go, docs/port/tests.tsv:reportwindow bash_compare row, scripts/test-map.tsv:internal/reportwindow row]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: the report's deadline, its cut reads and its skipped line

Needs nothing from a story. New rules package internal/reportwindow, the one Go copy, which status's port reuses. Rule for rule from bin/lib/merge.sh:2745-2850: the deadline (SWARM_REPORT_SECONDS, 30 by default, a non-positive or non-integer value falling back to 30; SWARM_REPORT_END when set; the end from internal/clock); within's bound for a call (`@<end>` or seconds, and a call cut when no time is left); the cut reads (report_cuts); the skip file, which a bridged bash read appends to and the Go reads back, each read named once; and the skipped line as report_skipped words it. The package takes the SWARM_REPORT_* values as arguments: the wiring reads the environment, never this package. report_due stays status's. The board snapshot is next-snapshot-go's, not this package's. The bash copy stays for status until port-status (contradictions, user), so internal/reportwindow/bash_compare_test.go runs report_start, report_cuts and report_skipped beside the Go, in internal/release/bash_compare_test.go's pattern, with its docs/port/tests.tsv row. Go testdata records the bash's outputs, and each compare case skips once its bash function is gone, so the test outlives the bash.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: 30 by default, 0, -5, x and 2.5, SWARM_REPORT_END set, one cut read, two reads cut and named once, and the skipped line's text.
- (2) The compare test passes, and skips a case when its bash function is missing (shown by renaming one on a worktree copy without .git).
- (3) On a worktree copy without .git, the Go test goes red when a non-integer value is kept and when a read cut twice is named twice. The PR quotes the FAIL lines.
- (4) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
