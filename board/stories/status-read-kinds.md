---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [next-arms, foundation-exit, port-lead-queue-agents]
needs: next-arms: the `_next-reads` arm and next_bridge_reads, with its wrapper install under SWARM_REPORT_END and SWARM_REPORT_AGENTS_FILE, which this adds kinds to (shared touches part).; the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/merge.sh:next_bridge_reads, bin/swarm.sh:_next-reads arm, cmd/swarm/status_arms.go, cmd/swarm/status_arms_test.go, docs/port/exit-codes.tsv:_next-reads rows, scripts/test-map.tsv:cmd/swarm status_arms row]
estimate_lines: 210
easy: false
---

# next-arms' batched arm answers the reads status's Go makes whose Go is stage 3's

Needs next-arms (the `_next-reads` arm and next_bridge_reads). pane_check (wait-agent-pane-wire), builder_state (bin/lib/board.sh:3624, overlap-go) and upgrade_status (bin/lib/lifecycle.sh:6241, port-upgrade) get their Go in stage 3, which waits on readers-exit and so on this epic. They join next_bridge_reads as kinds of the one `_next-reads` arm, so status needs no arm of its own and no new name in READ_ONLY_COMMANDS (codex, critic: that one-line list). Each kind runs in one bash start: pane-check <name> <pane>... (pane_check for each pair, output dropped, as status_report drops it); builder-state <slug>... (`<slug>\t<open|none|unknown>` each); upgrade-status (upgrade_status's block). Each keeps the arm's report wrappers, so each herdr, gh and claude read is cut at SWARM_REPORT_END and named in SWARM_REPORT_SKIP_FILE, and `herdr agent list` is answered from SWARM_REPORT_AGENTS_FILE. A bridged read is bounded only by that bash's own within at SWARM_REPORT_END: the bridge has no deadline or group kill until bridge-deadline (port-wait-pr), so a TERM to the Go caller does not reach it (contradictions). cmd/swarm/status_arms.go: one Go func per kind over bridge() (cmd/swarm/bridge.go), parsing the output as status_report would. docs/port/exit-codes.tsv's _next-reads rows gain the kinds. Its scripts/test-map.tsv row for cmd/swarm/status_arms*.go (critic).

**Done when:**
- (1) A cmd/swarm test runs each func on a fixture project: two pane checks writing their pane state files; a builder open, none and unknown; an upgrade under way and none; a failed bridge an error, never an empty answer. (2) With a herdr stub that counts its calls, builder-state for three slugs makes no `herdr agent list` call when the agents file is given, and a pane read that sleeps past SWARM_REPORT_END is cut and named in the skip file. (3) On a worktree copy without .git, (2) goes red when the kind reads herdr's list itself. The PR quotes the FAIL lines. (4) tests/events_test.sh, shellcheck, go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
