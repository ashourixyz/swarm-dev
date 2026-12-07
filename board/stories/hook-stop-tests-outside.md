---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [lead-project-go, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: lead-project-go: lead_project's wrapper form of hooks/lead-session.sh, which runs the binary, so the test's plugin copy needs bin/lib/binary.sh and SWARMDEV_BIN.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/lead_stop_test.sh:name drift check, tests/lead_stop_test.sh:read_events, tests/live_logs_test.sh:hooks case positive control, docs/port/copies.tsv:events_outcome tests/lead_stop_test.sh row, docs/port/tests.tsv:tests/lead_stop_test.sh row kinds]
estimate_lines: 150
easy: false
---

# lead_stop_test drives the stop hook from outside, and live_logs' hooks case gets its positive control

Needs lead-project-go: lead_project's wrapper form of hooks/lead-session.sh, so the test's plugin copy carries bin/lib/binary.sh and the run sets SWARMDEV_BIN. Tests only, on the bash (P2 step 1): no file under bin/ or hooks/ changes. (1) tests/lead_stop_test.sh's name drift check evals the hook's name() out of hooks/lead-stop.sh with sed and compares it with `swarm.sh _name`. Replace it with cases run from outside: for each slug there (the long one, Big_Slug, 9lives, 'fix main/sha:1.2', conduct-<long>, 'a.b,c', x), a `story <slug>` step with herdr running an agent named as `swarm.sh _name <slug>` prints is allowed, and the same with the name one character longer is blocked. (2) read_events imports bin/lib/events_outcome.py (docs/port/copies.tsv:60). If that file is still on main when this builds, read the outcome and fields from the line itself in the test and drop the copies.tsv row; if it is gone, the story that deleted it already did this. (3) tests/live_logs_test.sh's hooks case (:97-113) also passes when the hook does nothing at all. Add its positive control: the same run with SWARM_FORBID_PROJECT unset writes its lead-stop line. (4) Update docs/port/tests.tsv's tests/lead_stop_test.sh row only as tests/port_tests_list_test.sh requires once the test reads no hook text; its go_check column stays for hook-stop-switch.

**Done when:**
- (1) tests/lead_stop_test.sh passes on the bash and reads no hook file's text: no sed, eval or source of hooks/lead-stop.sh. (2) tests/live_logs_test.sh passes with the positive control. (3) On a worktree copy without .git: with the hook's name() cut at 31, and with its lowercasing dropped, a name case goes red; with the hook's log line dropped, the positive control goes red while the forbidden case still passes. The PR quotes the FAIL lines. (4) tests/port_copies_test.sh, tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
