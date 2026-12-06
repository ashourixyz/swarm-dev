---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [state-writer-switch, board-writer-fixtures, nopy-expect, unblock-go, readers-exit]
needs: state-writer-switch: bash's set_fm running the binary, so Set is the one copy. board-writer-fixtures: fx_plan_unasked. nopy-expect: FX_EXPECT. unblock-go: docs/port/fields.tsv's epic status row, which it edits too.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/planunasked/planunasked.go, internal/planunasked/planunasked_test.go, cmd/swarm/planunasked.go, bin/ported/plan-unasked, bin/lib/board.sh:plan_unasked, bin/swarm.sh:plan-unasked dispatch arm, tests/diff_fixtures_plan_unasked.sh, tests/nopy_list.txt:plan_unasked_body line, docs/port/exit-codes.tsv:plan-unasked rows, docs/port/fields.tsv:epic-status row, scripts/test-map.tsv:internal/planunasked row]
estimate_lines: 130
easy: true
---

# plan-unasked runs in Go

Needs state-writer-switch's `_state-set` path live, board-writer-fixtures' fx_plan_unasked, nopy-expect's FX_EXPECT, and docs/port/fields.tsv's epic status row as unblock-go leaves it. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. New rules package internal/planunasked: PlanUnasked is plan_unasked (bin/lib/board.sh:1396): --declined in any place, one epic only, the later-epic check, then unasked_plan set to `[declined ]<date>` through frontmatter.Set and its line. Today comes through clock.Today, as `date +%F` gives it. Entry plan-unasked in cmd/swarm/planunasked.go, with marker. Delete plan_unasked and its dispatch arm. Body fixture fx_plan_unasked_body in tests/diff_fixtures_plan_unasked.sh, FX_EXPECT `plan-unasked: `. docs/port/exit-codes.tsv's plan-unasked rows, and fields.tsv's epic status row (:43), name the Go.

**Done when:**
- (1) bin/ has no plan_unasked. tests/next_test.sh, idle_epic_test.sh and swarm_lead_rules_test.sh pass. (2) tests/diff_run.sh --base origin/main HEAD is clean for fx_plan_unasked and fx_plan_unasked_body. tests/nopy_list.txt has `plan_unasked_body python3 awk sed perl date mkdir rmdir mktemp mv`, and tests/nopy_test.sh passes. (3) On a worktree copy without .git, fx_plan_unasked goes red with an active epic allowed; the PR quotes it. (4) tests/port_fields_test.sh passes, and so do go test ./... and scripts/select-tests.sh --run.
