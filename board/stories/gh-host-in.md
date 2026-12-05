---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: nothing: the gh adapter is on main; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/adapter/gh/gh.go:Host, internal/adapter/gh/gh_test.go:Dir cases]
estimate_lines: 60
easy: true
---

# The gh adapter can run gh in a given folder

Needs nothing. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
outcomes and dataset run `(cd <repo> && gh pr list ...)` (bin/lib/reports.sh:210,282), so gh reads that repo's remotes. iface.CodeHost.Run takes no folder. Adding one to the interface would break every CodeHost test double, three of them in internal/merge, a protected package this epic does not touch. So internal/adapter/gh's Host gains a Dir field: Run starts gh in Dir when it is set, and the zero Host runs in the process's folder as today. A Dir that does not exist gives NoStart, as the failed cd gives no gh run. The ports take a func(dir string) iface.CodeHost from the wiring, so no rules package imports the adapter. No interface or test double changes.

**Done when:**
- (1) An adapter test runs a stub gh that prints its folder: with Dir it prints Dir, without it the test's folder, and a missing Dir gives NoStart.
- (2) On a worktree copy without .git, it goes red when Run ignores Dir. The PR quotes the FAIL line.
- (3) internal/layers' checks, go test ./... and scripts/select-tests.sh --run pass.
