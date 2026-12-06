---
kind: code
status: blocked
epic: port-step-up
risk: high
port: true
depends_on: [lead-block-go, lead-block-fixtures, close-arms, close-agent-wire, close-switch, state-writer-switch, close-fixtures, nopy-expect, readers-exit, port-story, port-close]
needs: lead-block-go: Block; lead-block-fixtures: fx_lead_block_impossible and fx_impossible_story_body; close-arms: the arm this replaces; close-agent-wire and close-switch: cmd/swarm/close.go's impossible fill; state-writer-switch: Set; close-fixtures: the differential cover; nopy-expect: FX_EXPECT; port-next's Go reset_at, from a story not yet planned; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadblock/impossible.go, internal/leadblock/impossible_test.go, cmd/swarm/impossible_story.go, bin/ported/_impossible-story, cmd/swarm/close.go:impossible fill, bin/lib/lifecycle.sh:impossible_story, bin/swarm.sh:_impossible-story arm, tests/nopy_list.txt:impossible_story_body line, tests/speed_list.txt:lead_block_impossible line, docs/port/exit-codes.tsv:_impossible-story rows, scripts/test-map.tsv:cmd/swarm/impossible_story row]
estimate_lines: 130
easy: false
---

# The impossible block runs in Go, and close calls it directly

Needs lead-block-go's Block, and lead-block-fixtures' fx_lead_block_impossible and fx_impossible_story_body. From other epics: close-arms' `_impossible-story` arm, which this replaces, and close-agent-wire's fill of it in cmd/swarm/close.go (registered by close-switch); state-writer-switch's Set; close-fixtures; nopy-expect; and port-next's Go reset_at. No port-next story is planned yet, so none is named; readers-exit waits on port-next, so it is on main before this builds. If it is not, stop and tell the lead: write no copy. internal/leadblock gains impossible.go, every text word for word. Impossible (impossible_story, bin/lib/lifecycle.sh:1633-1645): its choices, the reset-once text, and the none line unless listed is 1. Entry `_impossible-story` in cmd/swarm/impossible_story.go, with its marker, in place of the arm; it stays in READ_ONLY_COMMANDS, where close-arms put it. close.go's impossible fill calls leadblock.Impossible. Bash impossible_story and the arm go. The PR maps each deleted function to its Go, file:func (P6).

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> is clean on fx_lead_block_impossible, fx_impossible_story_body and close-fixtures' fixtures. (2) tests/close_arms_test.sh, close_test.sh, escalated_block_test.sh and next_test.sh pass. (3) lead-block-fixtures' breaks for fx_lead_block_impossible repeated on the Go, on a worktree copy without .git: the none line written with the PRs listed, a reset offered after one reset. The PR quotes the hunks. (4) tests/nopy_test.sh passes with an impossible_story_body line naming python3, awk, sed, perl and curl and each other program the deleted bash started; the speed job's log has a lead_block_impossible row within its bounds. (5) The PR adds no Go copy of reset_at: it calls port-next's. git grep finds no definition of impossible_story under bin/, and no `_impossible-story` arm. go test ./... (internal/layers included), gofmt -l ., shellcheck and scripts/select-tests.sh --run pass.
