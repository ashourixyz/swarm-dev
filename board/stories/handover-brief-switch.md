---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [brief-diff-go, handover-brief-go, restart-took-binary, tell-ladder-fixtures, nopy-expect, readers-exit, port-story, port-close]
needs: brief-diff-go: Diff and MaxLines; handover-brief-go: Brief; restart-took-binary and tell-ladder-fixtures: the differential cover; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/handover_brief.go, cmd/swarm/handover_brief_test.go, bin/ported/_handover-brief, bin/lib/lifecycle.sh:handover_brief, bin/lib/lifecycle.sh:merged_pr, bin/lib/lifecycle.sh:handover_from, bin/lib/lifecycle.sh:step_trigger, bin/lib/lifecycle.sh:HANDOVER_DIFF_LINES, tests/diff_fixtures_handover_brief.sh, tests/nopy_list.txt:handover_brief_body line, tests/speed_list.txt:handover_brief_body line, docs/port/exit-codes.tsv:_handover-brief rows, scripts/test-map.tsv:cmd/swarm/handover_brief row]
estimate_lines: 150
easy: false
---

# handover_brief runs the binary

Needs brief-diff-go's Diff and MaxLines, and handover-brief-go's Brief. From other epics: restart-took-binary's tests/diff_fixtures_restart.sh and tell-ladder-fixtures for the differential run, and nopy-expect. Entry `_handover-brief <slug> <src> <base> <trigger> <from> <to> <pr> [findings]` in cmd/swarm/handover_brief.go, with its marker, filling Brief's Diff with rung.Diff. Bash handover_brief becomes one binary_run line passing STEP_PR, for start_rung and restart_fresh (P3). merged_pr, handover_from, step_trigger and HANDOVER_DIFF_LINES go, as nothing else calls them. Body fixture fx_handover_brief_body in a new tests/diff_fixtures_handover_brief.sh (handover-port's tests/diff_fixtures_handover.sh is swarm.sh handover's). Its nopy line names python3, awk, sed, perl and curl and each other program the deleted bash started, head and paste among them, and its name goes on tests/speed_list.txt.

**Done when:**
- (1) tests/restart_test.sh, escalate_ladder_test.sh and step_up_slow_start_test.sh pass; tests/diff_run.sh --base <base> <head> is clean on tests/diff_fixtures_restart.sh, tell-ladder-fixtures' fixtures and fx_handover_brief_body; tests/nopy_test.sh passes with the new line; the speed job's log has a handover_brief_body row within its bounds. (2) On a worktree copy without .git a fixture differs with a model repeated in the models line (a restart fixture) and with the findings file left out of a step-up's brief (tell-ladder-fixtures). The PR quotes the hunks. (3) git grep finds no definition of merged_pr, handover_from, step_trigger or HANDOVER_DIFF_LINES under bin/, and handover_brief is one binary_run line. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
