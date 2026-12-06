---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [touches-rows-go, overlap-fixtures, workspaces-go, agent-field-go, lead-session-go, costs-go, graph-switch, readers-exit, port-agent-starts]
needs: touches-rows-go: Rows. overlap-fixtures: the overlap fixtures. workspaces-go: it edits swarm-names.tsv's SWARM_PANES row first. agent-field-go: agentnames.OwnPanes. lead-session-go: AgentRunner.ListAgents. costs-go and graph-switch: the Go money walk. internal/report.AgentName is on main.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentnames/builder.go, internal/agentnames/builder_test.go, internal/touchesrows/overlap.go, internal/touchesrows/overlap_test.go, cmd/swarm/builder_state.go, bin/ported/_builder-state, bin/lib/board.sh:builder_state, docs/port/swarm-names.tsv:SWARM_PANES row, tests/diff_fixtures_builder_state.sh, tests/nopy_list.txt:builder_state_body line]
estimate_lines: 270
easy: false
---

# builder_state runs in Go, and the overlap check is a Go library

Needs touches-rows-go (internal/touchesrows' Rows) and overlap-fixtures (the overlap fixtures). Also uses agent-field-go's OwnPanes, lead-session-go's ListAgents, the money walk from costs-go and graph-switch, and starts from the SWARM_PANES row workspaces-go leaves. builder_state (bin/lib/board.sh:3582) in internal/agentnames: open, none or unknown from one bounded agent list, this project's panes and the builder's name; none outside herdr, with no herdr call. Entry `_builder-state <slug>`; bash builder_state becomes one binary_run line for touches_overlap, merged_build, reconcile_board, restack_children and merge's stacked_child, with no line of merge.sh changed. internal/touchesrows/overlap.go: Overlap, touches_overlap's rule (bin/lib/build.sh:2038-2071): open for review and held, the builder's state for ready, `(costs money)` from the money walk, unknown, a refusal with strict and a warning without, and the case where the touches cannot be read. Overlap has no caller yet: story-port wires it and deletes bash touches_overlap.

**Done when:**
- (1) builder_state is one binary_run line. (2) Go tests from the bash's recorded answers: BuilderState open, none and unknown and outside herdr; Overlap for held, review, a ready story with its builder open, unknown, costs money, unreadable touches, strict and not. On a worktree copy without .git they go red with unknown read as none under strict and with outside-herdr calling herdr; quoted. (3) tests/epic_overlap_test.sh, stacked_restack_test.sh and merge_test.sh pass, and tests/diff_run.sh --base <base> <head> is clean on overlap-fixtures' fixtures and on fx_builder_state_body, which runs the binary directly with the fixture's frame. (4) tests/nopy_list.txt has `builder_state_body python3 awk`; tests/nopy_test.sh, port_swarm_names_test.sh, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
