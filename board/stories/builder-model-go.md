---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [frame-report-fields, nopy-expect, tell-ladder-fixtures, restart-took-binary, readers-exit, port-story, port-close]
needs: frame-report-fields: AGENTS_LOG; nopy-expect: FX_EXPECT; tell-ladder-fixtures and restart-took-binary: the differential cover; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/ladder/builder.go, internal/ladder/builder_test.go, cmd/swarm/builder_model.go, bin/ported/_builder-model, bin/lib/lifecycle.sh:builder_model, tests/diff_fixtures_builder_model.sh, tests/nopy_list.txt:builder_model_body line, tests/speed_list.txt:builder_model_body line, docs/port/exit-codes.tsv:_builder-model rows, scripts/test-map.tsv:cmd/swarm/builder_model row]
estimate_lines: 150
easy: true
---

# The build's model is Go, and bash's builder_model runs the binary

Needs frame-report-fields' AGENTS_LOG in the frame, nopy-expect, and tell-ladder-fixtures and restart-took-binary's tests/diff_fixtures_restart.sh for the differential run. internal/ladder gains builder.go: BuilderModel (builder_model, bin/lib/lifecycle.sh:647-649): the model on the last agents.tsv line whose name is report.AgentName(slug) (internal/report/text.go:269), or nothing. Entry `_builder-model <slug>` in cmd/swarm/builder_model.go, with its marker. Bash builder_model becomes one binary_run line for restart_resume, step_due, top_rung, top_rung_story and lead_bridge_reads' builder-model read (bin/lib/lifecycle.sh:1611-1612), which the Go no-agent exit reads through `_lead-reads` (cmd/swarm/lead_reads.go:331); no_agent_exit has left bash (internal/noagent/exit.go:50) (P3). Only that line runs it, so it stays out of READ_ONLY_COMMANDS. Body fixture fx_builder_model_body in a new tests/diff_fixtures_builder_model.sh, run through the binary when its marker is there and nothing without. Its nopy line names python3, awk, sed, perl and curl and each other program the deleted bash started, and its name goes on tests/speed_list.txt.

**Done when:**
- (1) go test ./internal/ladder/ passes with BuilderModel's cases recorded from the bash: several lines for the name (the last wins), another agent's line after them, a slug whose agent name is cut at 32 characters, and none. (2) tests/no_agent_test.sh, ladder_top_rung_test.sh, restart_test.sh and escalate_ladder_test.sh pass; tests/diff_run.sh --base <base> <head> is clean on tell-ladder-fixtures' fixtures, tests/diff_fixtures_restart.sh and fx_builder_model_body; tests/nopy_test.sh passes with the new line; the speed job's log has a builder_model_body row within its bounds. (3) On a worktree copy without .git each goes red: the first line taken, the agent name not cut. The PR quotes the FAIL lines. (4) builder_model is one binary_run line. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
