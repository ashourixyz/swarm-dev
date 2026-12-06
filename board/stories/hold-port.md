---
kind: code
status: blocked
epic: port-board-writers
port: true
depends_on: [unblock-go, nopy-expect, readers-exit]
needs: unblock-go: docs/port/fields.tsv's story status row, which it edits too. nopy-expect: FX_EXPECT.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/hold/hold.go, internal/hold/hold_test.go, cmd/swarm/hold.go, bin/ported/hold, bin/swarm.sh:hold, bin/swarm.sh:hold dispatch arm, tests/diff_fixtures_hold.sh, tests/nopy_list.txt:hold_body line, tests/speed_list.txt:hold line, docs/port/exit-codes.tsv:hold rows, docs/port/fields.tsv:story-status row, scripts/test-map.tsv:internal/hold row]
estimate_lines: 150
easy: true
---

# hold runs in Go

Needs docs/port/fields.tsv's story status row as unblock-go leaves it, and nopy-expect's FX_EXPECT. Planned ahead of its dependency epics (2026-12-06): it waits on readers-exit and the epics before it. Reuses internal/events' Appender (on main) and next_step's Go last_event, which port-next adds (contradictions: the lead names the slug before this story is written). New rules package internal/hold: Hold is hold (bin/swarm.sh:811): the slug check, a ready story read through frontmatter.Reader, the reopen refusal through last_event, the why check, the hold line through the Appender, then `logged: hold <slug>: <why>`. main's target stays !. Entry hold in cmd/swarm/hold.go, with marker. Delete hold and its dispatch arm. Public fixture fx_hold in tests/diff_fixtures_hold.sh compares events.tsv: a ready story, one not ready, a reopened one, no why, an events file that cannot be written. Body fixture fx_hold_body, FX_EXPECT `logged: hold `; tests/speed_list.txt gains a hold line. docs/port/exit-codes.tsv's hold rows, and fields.tsv's story status row (:33, bin/swarm.sh:hold), name the Go.

**Done when:**
- (1) bin/ has no hold function, and the PR adds no Go copy of last_event: it calls the one port-next added. tests/hold_test.sh and flow_holds_test.sh pass. (2) tests/diff_run.sh --base origin/main HEAD is clean for fx_hold and fx_hold_body. tests/nopy_list.txt has `hold_body python3 awk sed perl mkdir`, and tests/nopy_test.sh passes. (3) On a worktree copy without .git, hold_test.sh goes red with the reopen refusal dropped; the PR quotes it. (4) tests/port_fields_test.sh passes, and so do go test ./... and scripts/select-tests.sh --run.
