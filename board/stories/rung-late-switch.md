---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [rung-late-go, step-up-tests-outside, deliver-prompt-go, start-fixtures, tell-ladder-fixtures, nopy-expect, prompt-reads-go, readers-exit, port-story, port-close]
needs: rung-late-go: Late; step-up-tests-outside: the unclear check driven from outside; deliver-prompt-go: bash prompt_settle with rung_late its last caller; start-fixtures: the stubs; tell-ladder-fixtures: the differential cover; nopy-expect: FX_EXPECT; prompt-reads-go: bash prompt_settle as it leaves it; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/rung_late.go, bin/ported/_rung-late, bin/lib/lifecycle.sh:rung_late, bin/lib/agents.sh:prompt_settle, tests/diff_fixtures_rung_late.sh, tests/nopy_list.txt:rung_late_body line, tests/speed_list.txt:rung_late_body line, docs/port/exit-codes.tsv:_rung-late rows, scripts/test-map.tsv:internal/rung late and cmd/swarm/rung_late rows]
estimate_lines: 130
easy: false
---

# rung_late runs the binary, and bash's prompt_settle goes

Needs rung-late-go's Late, and step-up-tests-outside's unclear check, which no longer stubs rung_late in bash. From other epics: prompt-reads-go's edit of bash prompt_settle; deliver-prompt-go, which leaves rung_late as bash prompt_settle's last caller; start-fixtures' stubs; tell-ladder-fixtures for the differential run; nopy-expect. Entry `_rung-late <slug> <model> <err> [who]` in cmd/swarm/rung_late.go, with its marker. Bash rung_late becomes one binary_run line for start_rung and restart_settle (P3). Bash prompt_settle goes with its last caller; prompt-reads-go's `_prompt-settle` entry and its fixtures stay as port-story left them. Body fixture fx_rung_late_body in a new tests/diff_fixtures_rung_late.sh, a stub pane read giving taken. Its nopy line names python3, awk, sed, perl and curl and each other program the deleted bash started, and its name goes on tests/speed_list.txt.

**Done when:**
- (1) tests/step_up_slow_start_test.sh (taken, idle and unsure, from outside), escalate_ladder_test.sh and restart_test.sh pass; tests/diff_run.sh --base <base> <head> is clean on tell-ladder-fixtures' fixtures and fx_rung_late_body; tests/nopy_test.sh passes with the new line; the speed job's log has a rung_late_body row within its bounds. (2) On a worktree copy without .git each goes red: unsure read as taken (step_up_slow_start_test.sh), one of the three texts read the other way (escalate_ladder_test.sh's unclear check). The PR quotes the FAIL lines. (3) rung_late is one binary_run line, and git grep finds no definition of prompt_settle under bin/. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
