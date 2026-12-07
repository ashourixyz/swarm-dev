---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [next-switch, status-switch, loop-exit]
needs: next-switch: the next entry and its run-time dispatch line. status-switch: the status entry and its run-time dispatch line.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/main.go:timed rows around the entry, cmd/swarm/main_test.go:run times cases, cmd/swarm/next.go:register call, cmd/swarm/status_cmd.go:register call, internal/runtimes/runtimes.go, internal/runtimes/runtimes_test.go, internal/iface/store.go:load average method, internal/adapter/store/load.go, internal/adapter/store/load_test.go, bin/swarm.sh:timed, bin/swarm.sh:run_time_start, bin/swarm.sh:run_time_end, bin/swarm.sh:dispatch ported path keeps next's run time, bin/swarm.sh:dispatch ported path keeps status's run time, docs/reference-logs.md:run-times log, tests/diff_fixtures_run_times.sh, tests/nopy_list.txt:run_times_body line, docs/port/swarm-names.tsv:SWARM_RUN_TIMED row, scripts/test-map.tsv:internal/runtimes row]
estimate_lines: 210
easy: false
---

# next and status write their run-times row in Go

Needs next-switch and status-switch: the next and status entries, and the dispatch lines that keep their run time in bash, which this replaces. The next and status entries get a timed flag in their register calls. run() in cmd/swarm/main.go, for a timed entry with SWARM_RUN_TIMED unset: set it in the process's environment (so a nested next under status is not timed), note the UTC start through internal/clock and the 1-minute load, run the entry, and on exit 0 append `<start>\t<command>\t<s>.<ms>\t<load or ->` to <project>/.swarm/run-times.tsv when .swarm/ exists. A clock or write failure is skipped and never fails the run (bin/swarm.sh:961-991). The row text and its skips go in a rules package, internal/runtimes; its row case pins the load's format as uptime prints it, since the fixture masks the load. The load comes from a new store method with no process start: /proc/loadavg on Linux, sysctl vm.loadavg on macOS. Delete timed, run_time_start, run_time_end, RUN_TIMES_LOG, RUN_TIME and the two dispatch lines. Check that the Go agent start drops SWARM_RUN_TIMED, as launch_file does (agentenv-go's lists). Correct docs/reference-logs.md's run-times line that names uptime (:205). New tests/diff_fixtures_run_times.sh: fx_run_times runs next, status, a next with SWARM_RUN_TIMED set and a project with no .swarm/, printing each row's command column and the row count, with time, seconds and load masked. Body fixture fx_run_times_body runs the binary directly with the fixture's SWARMDEV_ frame.

**Done when:**
- (1) bin/swarm.sh has no timed or run_time_ function. (2) tests/diff_run.sh --base <base> HEAD is clean on fx_run_times and fx_run_times_body; tests/nopy_list.txt has `run_times_body python3 awk sed perl curl uptime date` and tests/nopy_test.sh passes. (3) Go tests: the row text with the load's format, the nested skip, the missing .swarm/ skip and the failed-run skip. On a worktree copy without .git each goes red with its rule removed, and the fixture differs with the nested skip removed; the PR quotes the FAIL lines. (4) The flow run_times tests, tests/port_swarm_names_test.sh and scripts/select-tests.sh --run pass, and the speed job is within bounds.
