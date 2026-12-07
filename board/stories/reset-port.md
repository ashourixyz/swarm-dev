---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [state-writer-switch, state-drop-port, board-writer-fixtures, nopy-expect, readers-exit]
needs: state-writer-switch: bash's set_fm running the binary, so Set is the one copy. state-drop-port: frontmatter.EscalatedFile. board-writer-fixtures: fx_reset. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reset/reset.go, internal/reset/reset_test.go, cmd/swarm/reset.go, bin/ported/reset, bin/lib/board.sh:reset_story, bin/swarm.sh:reset dispatch arm, tests/diff_fixtures_reset.sh, tests/nopy_list.txt:reset_body line, docs/port/exit-codes.tsv:reset rows, docs/port/fields.tsv:story-attempts row, docs/port/fields.tsv:story-escalated_from row, docs/port/fields.tsv:story-held_for row, docs/port/fields.tsv:story-kind row, scripts/test-map.tsv:internal/reset row]
estimate_lines: 200
easy: false
---

# reset runs in Go

Needs state-writer-switch's `_state-set` path live (frontmatter.Set is then the one copy), state-drop-port's EscalatedFile, board-writer-fixtures' fx_reset and nopy-expect's FX_EXPECT. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. Reuses next_step's Go reset_at, which port-next adds (contradictions: the lead names the slug before this story is written). New rules package internal/reset: Reset is reset_story (bin/lib/board.sh:3155-3177): each text in its order; a held story (held_for) keeps attempts and loses held_for, and is not the one reset; a story not held is reset at most once (reset_at); kind goes back from escalated_from while kind is lead, NO_KIND_LINE meaning no kind line; escalated_from and held_for are cleared, attempts too unless held; the .swarm/escalated/<slug> block goes. It writes with four Set calls in set_fm's order, so the state file's lines keep their order. Reads go through frontmatter.Reader. NO_KIND_LINE gets a Go copy while bash's escalate_story still writes it (contradictions). Entry reset in cmd/swarm/reset.go, with marker. main's event logic stays bash (reset:held). Delete reset_story and its dispatch arm. Body fixture fx_reset_body in tests/diff_fixtures_reset.sh, FX_EXPECT `reset: `. docs/port/exit-codes.tsv's reset rows, and fields.tsv's story attempts, escalated_from, held_for and kind rows (:14, :21, :25, :27), name the Go.

**Done when:**
- (1) bin/ has no reset_story, and the PR adds no Go copy of reset_at: it calls the one port-next added. tests/escalated_block_test.sh, next_test.sh, close_test.sh, epic_reconcile_test.sh and ladder_top_rung_test.sh pass. (2) tests/diff_run.sh --base origin/main HEAD is clean for fx_reset and fx_reset_body. tests/nopy_list.txt has `reset_body python3 awk sed perl rm mkdir rmdir mktemp mv`, every program the deleted bash and its writes started, and tests/nopy_test.sh passes. (3) On a worktree copy without .git, FAIL lines with a held reset dropping attempts, and with a second reset allowed; the PR quotes them. (4) tests/port_fields_test.sh passes, and so do go test ./... and scripts/select-tests.sh --run.
