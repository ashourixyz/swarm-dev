---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [go-flow-sections, helpers-shared-base, helpers-shared-sections, dataset-switch, oj-go-join, rows-switch]
needs: dataset-switch, oj-go-join and rows-switch (each edits the one READ_ONLY_COMMANDS and RO_EXPECTED line first, in helpers-reports); go-flow-sections (helpers-shared-sections, open PR https://github.com/ashourixyz/swarm-dev/pull/1252): the _section entry, its marker bin/ported/_section and the bin/sections/flow/<name> marker rule.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/diff_fixtures_flow_body.sh, bin/swarm.sh:READ_ONLY_COMMANDS line (_section), tests/events_test.sh:RO_EXPECTED line (_section), scripts/test-map.tsv:flow sections row]
estimate_lines: 140
easy: false
---

# A body fixture runs one flow section on each tree, Python on the base and Go on the head, and _section joins the read-only commands

Needs the _section entry and the marker rule from go-flow-sections. flow_report.py stays Python until helpers-flow-reviews, so a port shows its section starts no python3 only by running the section alone (P13).
- tests/diff_fixtures_flow_body.sh (new): flow_body <name> [<since> <until> <epic>] sets FX_CMD to run section <name> with flow_report.py's 12 context arguments over the fixture's own project and the environment FX_ENV gives (SWARM_ROWS and the rest, as flow_sections sets them). On a tree with bin/sections/flow/<name> it runs `swarm.sh _section flow <name> <args>`; on one without, `python3 bin/lib/flow_report.py <args> <name>` with its first line (`## <name>`) dropped. So a port's base runs the Python and its head the Go, and stdout, stderr, exit and files compare. A body fixture's inputs never make its section fail: a failing section's streams and exit differ by design between the two forms (a traceback, and ExitReported against 1), so a failure is compared only through `swarm.sh flow`, where both go through the runner (flowq-start-failures' fx_flow_start_failures_fails). A self fixture, fx_flow_body_self, runs it on a section this epic does not port and that makes no gh call.
- bin/swarm.sh: _section joins READ_ONLY_COMMANDS (:885), and tests/events_test.sh's RO_EXPECTED (:181), so a body fixture's head logs no events.tsv line, as the Python logs none. flow_report.py starts the binary itself, so no real run goes through swarm.sh _section. Each is one line, which helpers-reports' dataset-switch, oj-go-join and rows-switch also extend; those three wait on this story.
- scripts/test-map.tsv: one row maps internal/sections/flow_*.go, bin/sections/flow/*, internal/pyfmt/**, internal/idleslots/**, internal/leadqueue/** and internal/cihealth/** to the flow section tests (flow_holds, flow_panes, flow_start_failures, flow_tell_refusals, flow_run_times, flow_test_runs, gh_calls, incidents, intervene, ci_health, lead_queue_wait, events_tail_flow, exact_names, flow, time_in_state, features, flow_sections, start_cold_shell, nopy) and the Go row's floor (:70). It goes after the ci_gate Go row (:63), above the go.mod row, since select_tests takes the first match and sections-input-files puts its retro row just above go.mod.

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> is clean on fx_flow_body_self, whose stdout holds the section's header line and no `## ` line. (2) On a worktree copy without .git with an empty marker for that section added, the fixture goes red (the head then runs _section). (3) tests/events_test.sh passes, and goes red on a worktree copy without .git with _section taken out of READ_ONLY_COMMANDS. The PR quotes the FAIL lines. (4) scripts/select-tests.sh for a change to internal/sections/flow_x.go names the flow tests and the Go floor; the PR quotes it. (5) go test ./... and scripts/select-tests.sh --run pass.
