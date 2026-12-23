---
kind: code
status: blocked
epic: port-step-up
risk: high
port: true
depends_on: [lead-block-go, lead-block-fixtures, step-up-tests-outside, close-arms, close-agent-wire, close-switch, state-writer-switch, close-fixtures, nopy-expect, readers-exit, port-story, port-close]
needs: lead-block-go: Block; lead-block-fixtures: fx_lead_block_cleared and fx_held_story_body; step-up-tests-outside: lead_queue_wait_test.sh's held check off the libs; close-arms: the arm this replaces; close-agent-wire and close-switch: cmd/swarm/close.go's held fill; state-writer-switch: Set; close-fixtures: the differential cover; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadblock/held.go, internal/leadblock/held_test.go, cmd/swarm/held_story.go, bin/ported/_held-story, cmd/swarm/close.go:held fill, bin/lib/lifecycle.sh:held_story, tests/diff_fixtures_lead_block.sh:comments and lbk_body, tests/escalated_block_test.sh:comments, tests/close_arms_test.sh:_held-story case comment, bin/swarm.sh:_held-story arm, tests/nopy_list.txt:held_story_body line, tests/speed_list.txt:lead_block_cleared line, docs/port/exit-codes.tsv:_held-story rows, scripts/test-map.tsv:cmd/swarm/held_story row]
estimate_lines: 130
easy: false
---

# The held block runs in Go, and close calls it directly

Needs lead-block-go's Block, lead-block-fixtures' fx_lead_block_cleared and fx_held_story_body, and step-up-tests-outside's held check, driven from outside. From other epics: close-arms' `_held-story` arm, which this replaces, and close-agent-wire's fill of it in cmd/swarm/close.go (:271, registered by close-switch); state-writer-switch's Set; close-fixtures' fx_close_paused; nopy-expect. internal/leadblock gains held.go, every text word for word. Held (held_story, bin/lib/lifecycle.sh:900-907): the why for paused and for cleared-on-error, held_for:, and the held line. Entry `_held-story` in cmd/swarm/held_story.go, with its marker, in place of the arm; it stays read-only through bin/readonly/_held-story, where close-arms put it. close.go's held fill calls leadblock.Held. Bash held_story and the arm go. The PR maps each deleted function to its Go, file:func (P6).

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> is clean on fx_lead_block_cleared, fx_held_story_body and close-fixtures' fixtures, fx_close_paused among them. (2) tests/close_arms_test.sh, close_test.sh, escalated_block_test.sh and lead_queue_wait_test.sh pass. (3) lead-block-fixtures' break for fx_lead_block_cleared repeated on the Go, on a worktree copy without .git: held_for: not set; and the paused why written for cleared-on-error (lead_queue_wait_test.sh). The PR quotes the hunk and FAIL line. (4) tests/nopy_test.sh passes with a held_story_body line naming python3, awk, sed, perl and curl and each other program the deleted bash started; the speed job's log has a lead_block_cleared row within its bounds. (5) git grep finds no definition of held_story under bin/, and no `_held-story` arm. go test ./... (internal/layers included), gofmt -l ., shellcheck and scripts/select-tests.sh --run pass.
