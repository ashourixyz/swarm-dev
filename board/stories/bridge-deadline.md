---
kind: code
status: blocked
epic: port-wait-pr
risk: high
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/bridge.go:bridge, cmd/swarm/bridge_test.go:bounded form cases, cmd/swarm/signals.go:process group functions, cmd/swarm/signals_test.go:process group cases, AGENTS.md:Go layers signals.go sentence]
estimate_lines: 150
easy: false
---

# The bridge can run a bash form under a deadline, in a process group of its own

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. risk high: it SIGKILLs a process group, as within does (bin/lib/merge.sh:within), and widens what the one file that may import syscall does. Go that nothing runs. cmd/swarm/bridge.go gains a bounded form. bash starts in a process group of its own, and when the context ends the whole group gets SIGKILL, so a step-up the red scan starts under wait-pr's deadline dies with it, as under within today. A deadline already past runs nothing; under a second left gets a second, as within's floor gives. The group start and kill are two functions in cmd/swarm/signals.go, the one cmd file that may import syscall. bridge.go assigns the attribute they return and imports no syscall, so internal/layers' checks and fixtures stay as they are (internal/layers/imports_test.go:125 still fails bridge.go importing syscall). AGENTS.md's Go layers sentence on signals.go names the group functions.

**Done when:**
- cmd/swarm tests: a bridged stub form that starts a child and then sleeps is killed with its child at the deadline (the child's pid is gone); a past deadline starts nothing; 0.4 s left runs it for a second; the plain form behaves as before.
- Each goes red on a worktree copy without .git with the group kill or the floor removed; the PR quotes the FAIL lines.
- go test -v ./internal/layers/ passes with no fixture or rule changed, and bridge.go has no syscall import.
- gofmt -l . prints nothing; go vet ./..., go test ./... and scripts/select-tests.sh --run pass.
