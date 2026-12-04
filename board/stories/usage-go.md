---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [go-report-logs, helpers-shared-base, helpers-shared-report]
needs: go-report-logs (not started, no PR): report.Prices. Store.MkdirAll is on main: go-store-files has merged (f2b2a06f, https://github.com/redscaresu/swarm-dev/pull/1209).; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/usage/usage.go, internal/usage/usage_test.go, internal/usage/compare_test.go]
estimate_lines: 280
easy: false
---

# usage_estimate.py's --warn rules run as Go, with no caller, under fixed-clock tests

New rules package internal/usage: usage_estimate.py's estimate and its --warn form (:1-169), rule for rule. It reads and writes through an interface it declares itself, a subset of iface.Store's methods with their signatures: WalkFiles (store-session-reads), ReadFile, MkdirAll (on main since go-store-files) and WriteLine. The week starts from a reading's reset, else Monday 00:00 UTC. Each message id counts once. A file older than the window is skipped by its mtime, and a line with no "usage" is not parsed. Fable's limit is fitted from its share and FABLE_WEEK_SHARE. The warned week is held through usage-warned, and the --every gap through usage-at. usage-pending is written unrounded. A malformed reading's warning goes to stderr, and only on a read. Prices come from report.Prices (go-report-logs). The time is an argument, so the tests fix it. Go tests take the fixed-clock cases usage-status-tests-outside left direct: the reset boundary at 0.250 s and 0.100 s before it and 0.100 s after it, with the pending-to-warned move done as usage_warned does (lifecycle.sh:5175-5177), and the exact fractional estimates, calibrated and uncalibrated, that the JSON form gave. A comparison test runs usage_estimate.py --now and the Go over the same logs and readings. Nothing calls the Go: the port and its wiring together pass 300 lines (docs/port/README.md:131).

**Done when:**
- (1) The Go tests pass: at 0.250 s before the reset a line holds its week once moved to usage-warned, at 0.100 s before it prints nothing, at 0.100 s after it prints the new week's line; the calibrated and uncalibrated estimates equal the JSON form's fractions. (2) The comparison test passes over those logs, a malformed reading and a message id logged twice. (3) On a worktree copy without.git, a test goes red for each rule broken in turn: usage-pending rounded (the 0.250 s case), a message id counted twice, the warned week ignored, the --every gap ignored.
