---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [close-idle-go, close-tabs-go, close-arms, close-frame-fields, tell-arms, bridge-starts, require-checks-go, readers-exit, port-agent-starts]
needs: close-idle-go: internal/idleclose and idleclose.Closers; close-tabs-go: HerdrStatus; close-arms: `_conductor-report` and `_report-collected`; close-frame-fields: the frame's fields; tell-arms: `_conduct-epic`; bridge-starts: the extra-variables form; require-checks-go: herdr's checks; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/close_idle.go, cmd/swarm/close_idle_test.go, scripts/test-map.tsv:cmd/swarm/close_idle.go row]
estimate_lines: 200
easy: false
---

# The binary's _close-when-idle form, not yet registered

Needs internal/idleclose and its Closers contract (close-idle-go), closepanes' HerdrStatus (close-tabs-go), the frame's fields (close-frame-fields), and the Go's ConductorReport and ReportCollected (internal/boardstate, internal/next), called in process. From other epics: tell-arms' `_conduct-epic`, bridge-starts' extra-variables form and require-checks-go's herdr checks. risk high: it closes panes. cmd/swarm/close_idle.go: runCloseWhenIdle(f, args, closers idleclose.Closers) is `_close-when-idle <name> <pane> <pid>` (Wait, after require_herdr's checks), `_conduct-epic` through swarm(), which takes the stdout writer (cmd/swarm/bridge.go:46), and the session read through sessions-go before herdr. The pid the waiter checks its pid file against is its parent's: binary_run runs the binary from a subshell of the swarm.sh whose pid close_when_idle wrote (bin/lib/binary.sh:445-449). It registers no entry (cmd/swarm/frame_test.go:169-191): close-idle-switch registers it beside its marker and passes close-panes-wire's newIdleClosers. Tests pass a fake Closers.

Re-read (2026-12-18, reread-port-close, main 158a6edc): bridge-starts and tell-arms have merged: bridgeWith (cmd/swarm/bridge.go:164) is the extra-variables form, and `_conduct-epic` is an arm (bin/swarm.sh:687). The between-turns read Wait now takes (close-idle-go) is `_bg-running --between`'s rule, internal/bgtasks' Between, called in process.

**Done when:**
- (1) cmd/swarm tests with herdr and gh stubs, a stub swarm.sh and a fake Closers: the waiter closing a retired pane and removing its pid file only when the file holds the parent's pid; a conductor closed only once ReportCollected says so; a busy session with herdr idle closing nothing. (2) On a worktree copy without .git, the pid file compared with the binary's own pid, and the collected read made false (the report read as missing), each go red; the PR quotes the FAIL lines. (3) go test ./... and go test ./internal/layers/ pass; gofmt -l . prints nothing.
