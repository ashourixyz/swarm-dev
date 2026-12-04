---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [usage-go, store-session-reads, usage-status-tests-outside, go-report-logs, helpers-shared-base, helpers-shared-report]
needs: go-report-logs (not started, no PR): report.Prices, through internal/usage. usage-go: internal/usage. store-session-reads: Store.WalkFiles. usage-status-tests-outside: tests/usage_estimate_test.sh driving wait --lead.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [cmd/swarm/usage_estimate.go, bin/ported/_usage-estimate, bin/lib/usage_estimate.py, internal/usage/compare_test.go, bin/lib/binary.sh:binary_exe, bin/lib/binary.sh:binary_run, bin/lib/lifecycle.sh:usage_line, bin/lib/lifecycle.sh:usage_warned, bin/lib/lifecycle.sh:usage reading comment, docs/port/copies.tsv:usage_estimate.py row, tests/usage_estimate_test.sh:fixed-clock block, tests/usage_estimate_test.sh:hung binary case, tests/diff_fixtures_usage.sh, tests/nopy_list.txt:fx_usage_estimate_body line, tests/speed_list.txt:usage_estimate line]
estimate_lines: 240
easy: false
---

# wait --lead's usage line runs the binary under within, and usage_estimate.py is gone

Needs internal/usage from usage-go, Store.WalkFiles from store-session-reads, and the usage test driving wait --lead from usage-status-tests-outside. Entry _usage-estimate in cmd/swarm/usage_estimate.go wires internal/usage to the store and clock.Real, and takes the --warn form's arguments as usage_line passes them. The JSON form (no --warn) had no swarm.sh caller, only the test: it is not ported, and the PR says so. usage_line keeps `within "${USAGE_WAIT}"` around the call (lifecycle.sh:5167). within execs a file: perl's exec @ARGV (merge.sh:2381-2394), so binary_run, a shell function, cannot go there. Add binary_exe to bin/lib/binary.sh: binary_run's first two lines (binary.sh:372-374), binary_path and the./ for a bare name, which binary_run then calls too, so the bare-name rule keeps one copy. usage_line runs `within "${USAGE_WAIT}" "$(binary_exe)" _usage-estimate...`. within's exec hands no frame, so the entry registers with needsFrame false (cmd/swarm/frame.go:115, main.go:41) and reads only its arguments. A binary_exe that fails gives exit 127 to usage_line's existing warning, as a missing python3 does, and no usage: line. Delete usage_estimate.py, internal/usage's comparison test, usage_estimate_test.sh's fixed-clock block (usage-go's Go tests hold those cases now) and copies.tsv's report→usage_estimate.py row. Fix the comments naming it: usage_line, usage_warned and the reading's comment (lifecycle.sh:2713,5162,5172). Marker bin/ported/_usage-estimate. _usage-estimate writes usage-at and usage-pending, so it stays out of READ_ONLY_COMMANDS, and events_test.sh logs a run of it by hand as one line.


From its codex review: the body fixture runs the same usage command on both trees, from its own temp state dir, so the usage-at and usage-pending files and the event line it writes match; a fixture where the base does nothing cannot match.

**Done when:**
- (1) usage_estimate_test.sh names no bin/lib/*.py file and passes. Its wait --lead cases go red on a worktree copy without.git with the Go counting a message id twice, and with the warned week ignored. (2) Two cases added to it: a successful estimate through wait --lead prints its usage: line; with SWARMDEV_BIN naming a wrapper whose _usage-estimate hangs and leaves a child running, the poll prints the warning with exit 142 and no usage: line within USAGE_WAIT (60 s, lifecycle.sh:2717) plus 5 s, and the child is gone after. (3) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_usage.sh that run one `wait --lead 0` poll with usage_warn_percent set: under and over the percent, a reading of this week, a malformed reading, a warned week, each time clear of the week's edge as usage-status-tests-outside places it. (4) tests/nopy_list.txt gains fx_usage_estimate_body with python3: it runs `swarm.sh _usage-estimate` on a session log over the percent and a reading, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_usage-estimate, so both trees match. tests/nopy_test.sh passes. (5) tests/events_test.sh passes.
