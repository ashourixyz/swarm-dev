---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [retro-reads-go, oosf-go, oosf-tests-outside, retro-cmd-fixtures, frame-report-fields, retro-runner-go, oj-switch, retro-go-sections, nopy-expect, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: retro-reads-go: DefaultTag, CheckTag, WindowDay, Writer and MemoryDir; oosf-go: findingsopen.Open and the _out-of-scope-findings entry; oosf-tests-outside: the two checks rewritten from outside, so the bash function can go; retro-cmd-fixtures: the tag, stop, writer and memory fixtures; frame-report-fields: CLAUDE_PROJECTS, EVENTS_LOG, the findings log, FINDING_REVIEWERS and its SWARM_FINDING_REVIEWERS row; retro-runner-go: sections.Run over the retro sections; oj-switch and retro-go-sections: retro_report as they leave it, on _retro-sections; nopy-expect: FX_EXPECT; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/retro/retro.go, internal/retro/retro_test.go, cmd/swarm/retro.go, cmd/swarm/retro_test.go, bin/ported/retro, bin/lib/reports.sh:retro_report, bin/lib/reports.sh:out_of_scope_findings and its comment, bin/lib/board.sh:idle_lines, bin/swarm.sh:retro arm, docs/port/exit-codes.tsv:retro rows, tests/diff_fixtures_retro_cmd.sh:fx_retro_body, tests/nopy_list.txt:retro_body line, scripts/allow/stage-2/retro-port.md, tests/retro_findings_test.sh:TMPDIR check]
estimate_lines: 250
easy: false
---

# swarm.sh retro runs in Go, and retro_report and out_of_scope_findings are gone

Needs the reads from retro-reads-go, Open and _out-of-scope-findings from oosf-go, oosf-tests-outside's rewrite, the fixtures from retro-cmd-fixtures, the frame fields, sections.Run from retro-runner-go, and retro_report as oj-switch and retro-go-sections leave it. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
Entry `retro [--since <tag>] [--memory <dir>]` in cmd/swarm/retro.go with internal/retro/retro.go, as retro_report:
- the flags and their usage die;
- MemoryDir when --memory is not given; DefaultTag when --since is not given; then CheckTag, WindowDay and Writer, with their dies;
- the two head lines and a blank line;
- findingsopen.Open from the window's day, written to a temp file under TMPDIR (Store.CreateExclusive, named by the wiring from the pid), as mktemp's file is. It dies `retro: cannot make a temp file` when that fails, and is removed after the run, also on failure;
- sections.Run over the retro sections in-process, with the context `_retro-sections` builds from its 8 arguments, exiting 1 when a section fails.
Marker bin/ported/retro. Delete retro_report and the retro arm. Delete out_of_scope_findings, IDLE_FINDING_DAYS and its comment, whose last bash caller goes here: idle_lines (bin/lib/board.sh:1017; the epic cites :973-987) runs `binary_run _out-of-scope-findings "${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME}"` through the same sed cut (P3). Keep `_retro-sections`. Body fixture fx_retro_body in tests/diff_fixtures_retro_cmd.sh, over retro_scene with --since and --memory, two-tree, as dataset-switch's fx_dataset_body is (board/stories/dataset-switch.md:20), both trees running the same command: on a tree without bin/ported/retro it runs `swarm.sh retro`, the bash; on a tree with it, the tree's binary directly as `retro`, with the environment bash's frame hands binary_run (the SWARMDEV_ frame, and PATH and the gh shim's variables as swarm.sh sets them), never through swarm.sh, whose frame starts awk (port-frame's). So stdout, stderr, exit, files and calls are all compared, nothing is dropped, and nopy-expect's kept stdout holds the line. A fixture that runs nothing on one tree cannot match. It sets FX_EXPECT to the `retro since <tag>:` line (nopy-expect); tests/nopy_list.txt gains `retro_body python3 awk sed perl`. docs/port: the SWARM_FINDING_REVIEWERS row is frame-report-fields' and does not change: the Go reads the list from the frame. A new check in tests/retro_findings_test.sh runs `swarm.sh retro` with TMPDIR an empty folder, once clean and once exiting 1, and finds the folder empty after each. It passes on the bash, which removes mktemp's file (bin/lib/reports.sh:580-585). exit-codes.tsv:132-133 name the Go.

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> on fx_retro_sections, fx_retro_lists, fx_retro_lists_empty, fx_retro_lists_fail, fx_retro_default_tag, fx_retro_dies, fx_retro_writer, fx_retro_memory_worktree, fx_oosf_next, fx_oosf_retro and fx_retro_body shows no difference, except the exact lines scripts/allow/stage-2/retro-port.md names, each with its reason. The port plans none. A regression is never allowed: a lost row or line, a changed figure or a changed exit is fixed, never allowed.
- (2) tests/nopy_test.sh passes with its line.
- (3) tests/retro_test.sh, retro_findings_test.sh, retro_incidents_test.sh, retro_reaped_test.sh, retro_recurring_test.sh, retro_done_test.sh and log_finding_test.sh pass, and next's idle lines come from the binary.
- (4) Mutation proofs on the Go, on a worktree copy without .git: retro_test.sh goes red when the tags compare as text, and retro_findings_test.sh when a later fixed row no longer closes a decline and, at its new TMPDIR check, when the temp file is left. The PR quotes the FAIL lines.
- (5) tests/port_swarm_names_test.sh, go test ./... and scripts/select-tests.sh --run pass.
