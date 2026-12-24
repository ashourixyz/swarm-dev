---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [lead-project-go, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: lead-project-go: lead_project's wrapper form of hooks/lead-session.sh, which runs the binary, so the test's plugin copy needs bin/lib/binary.sh and SWARMDEV_BIN.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/lead_stop_test.sh:read_events, tests/live_logs_test.sh:hooks case positive control, docs/port/copies.tsv:events_outcome tests/lead_stop_test.sh row, docs/port/tests.tsv:tests/lead_stop_test.sh row kinds]
estimate_lines: 80
easy: false
---

# lead_stop_test reads events.tsv without bin/lib, and live_logs' hooks case gets its positive control

Needs lead-project-go (merged, #2273): lead_project's wrapper form of hooks/lead-session.sh, so the test's plugin copy carries bin/lib/binary.sh and the run sets SWARMDEV_BIN, as tests/lead_stop_test.sh:27-28 and :54 already do. Tests only, on the bash (P2 step 1): no file under bin/ or hooks/ changes. (1) read_events imports bin/lib/events_outcome.py (tests/lead_stop_test.sh:76-83; docs/port/copies.tsv:32). If that file is still on main when this builds, read the outcome and fields from the line itself in the test and drop the copies.tsv row; if it is gone, the story that deleted it already did this. (2) tests/live_logs_test.sh's hooks case (:97-113) also passes when the hook does nothing at all. Add its positive control: the same run with SWARM_FORBID_PROJECT unset writes its lead-stop line. (3) Update docs/port/tests.tsv's tests/lead_stop_test.sh row (docs/port/tests.tsv:111) only as tests/port_tests_list_test.sh requires once the test reads no bin/lib file; its go_check column stays for hook-stop-switch.

Re-read (2026-12-24, reread-port-hooks, main dba9f730f): the plan's first part is done. lead-stop-switch (#1601) took the hook's name() into Go (internal/leadstop, with internal/leadstop/name_test.go over names the bash recorded, testdata/started/names.tsv) and replaced the sed and eval of it with cases run from outside: each slug's builder runs under the name `swarm.sh _name` gives it (tests/lead_stop_test.sh:435-444). So this story keeps only the events read and the positive control, and its name() mutations go.

**Done when:**
- (1) tests/lead_stop_test.sh passes on the bash and imports no bin/lib file: no python3 path into bin/lib, and no sed, eval or source of hooks/lead-stop.sh. (2) tests/live_logs_test.sh passes with the positive control. (3) On a worktree copy without .git, with hooks/lead-stop.sh exiting 0 before it runs the binary, so no lead-stop line is written, the positive control goes red while the forbidden case still passes. The PR quotes the FAIL lines. (4) tests/port_copies_test.sh, tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
