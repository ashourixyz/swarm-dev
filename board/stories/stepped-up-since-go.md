---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [lead-block-fixtures, ladder-fixtures, step-up-tests-outside, red-scan-reads-go, lib-tests-frame, nopy-expect, readers-exit, port-story, port-close]
needs: lead-block-fixtures: fx_close_stepped_up; ladder-fixtures: fx_stepped_up_since_body; step-up-tests-outside: the events_tail_lead_test.sh row as it leaves it; red-scan-reads-go: internal/eventreads; lib-tests-frame: the harness frame pattern; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/eventreads/steppedup.go, internal/eventreads/steppedup_test.go, cmd/swarm/stepped_up_since.go, bin/ported/_stepped-up-since, bin/lib/lifecycle.sh:stepped_up_since, tests/events_tail_lead_test.sh:with_lib frame, docs/port/tests.tsv:tests/events_tail_lead_test.sh row, tests/nopy_list.txt:stepped_up_since_body line, tests/speed_list.txt:stepped_up_since_body line, docs/port/exit-codes.tsv:_stepped-up-since rows, scripts/test-map.tsv:cmd/swarm/stepped_up_since row]
estimate_lines: 150
easy: false
---

# stepped_up_since is Go, and bash's runs the binary for main's close

Needs lead-block-fixtures' fx_close_stepped_up, ladder-fixtures' fx_stepped_up_since_body, and step-up-tests-outside's events_tail_lead_test.sh row. From other epics: red-scan-reads-go's internal/eventreads, lib-tests-frame's harness frame pattern, and nopy-expect. internal/eventreads gains steppedup.go: SteppedUpSince (stepped_up_since, bin/lib/lifecycle.sh:718-721: an ok escalate line of the slug at or after <time>, its outcome read without its tail). Entry `_stepped-up-since <slug> <time>` in cmd/swarm/stepped_up_since.go, with its marker (exit 0 or 1). Bash stepped_up_since becomes one binary_run line for main's close epilogue (bin/swarm.sh:1397; P3). Only that line runs it, so it stays out of READ_ONLY_COMMANDS. tests/events_tail_lead_test.sh's with_lib already gives binary_run its frame (:39-60, for `_build-started`), so step_status and fixture_reads' stepped_up_since read reach the Go through the wrapper; the PR adds there only what `_stepped-up-since` needs that with_lib lacks. No swarm.sh form runs stepped_up_since on the bash, so this test edit is in the port PR (contradictions). Its docs/port/tests.tsv row then names the epic that deletes what it still reaches. fx_stepped_up_since_body's nopy line names python3, awk, sed, perl and curl, and its name goes on tests/speed_list.txt.

**Done when:**
- (1) go test ./internal/eventreads/ passes with cases recorded from the bash: an escalate line before, at and after the time, a failed one, a tailed one. (2) tests/events_tail_lead_test.sh and close_test.sh pass; tests/diff_run.sh --base <base> <head> is clean on fx_close_stepped_up and fx_stepped_up_since_body; tests/nopy_test.sh passes with the new line; the speed job's log has its row within its bounds. (3) On a worktree copy without .git each goes red: a line before the time taken (fx_close_stepped_up), a failed escalate taken (events_tail_lead_test.sh). The PR quotes the hunk and FAIL line. (4) stepped_up_since is one binary_run line. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included), tests/port_tests_list_test.sh, shellcheck and scripts/select-tests.sh --run pass.
