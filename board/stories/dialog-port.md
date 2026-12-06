---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [board-writer-fixtures, nopy-expect, readers-exit]
needs: board-writer-fixtures: fx_dialog. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/dialog/dialog.go, internal/dialog/dialog_test.go, cmd/swarm/dialog.go, bin/ported/dialog, bin/lib/board.sh:dialog_answered, bin/swarm.sh:dialog dispatch arm, tests/diff_fixtures_dialog.sh, tests/nopy_list.txt:dialog_body line, docs/port/exit-codes.tsv:dialog rows, scripts/test-map.tsv:internal/dialog row]
estimate_lines: 110
easy: true
---

# dialog runs in Go

Needs board-writer-fixtures' fx_dialog and nopy-expect's FX_EXPECT. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. dialog writes nothing, so it waits on no writer. New rules package internal/dialog: Answered is dialog_answered (bin/lib/board.sh:3195), each check and text in its order, the story read through the Store. Entry dialog in cmd/swarm/dialog.go, with marker bin/ported/dialog. main's event logic stays bash: it logs `dialog <slug>` with `ok (<result>)`. Delete dialog_answered and its dispatch arm. Body fixture fx_dialog_body in tests/diff_fixtures_dialog.sh, FX_EXPECT `logged: dialog`. docs/port/exit-codes.tsv's dialog rows name the Go.

**Done when:**
- (1) bin/ has no dialog_answered. tests/events_test.sh (its dialog line) passes. (2) tests/diff_run.sh --base origin/main HEAD is clean for fx_dialog and fx_dialog_body. tests/nopy_list.txt has `dialog_body python3 awk sed perl`, and tests/nopy_test.sh passes. (3) On a worktree copy without .git, fx_dialog goes red with a result other than accepted or dismissed allowed; the PR quotes it. (4) go test ./... and scripts/select-tests.sh --run pass.
