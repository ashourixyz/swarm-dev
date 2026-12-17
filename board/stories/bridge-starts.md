---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [bridge-deadline, readers-exit, port-agent-starts]
needs: bridge-deadline: bridge.go's bounded form and its process-group functions.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/bridge.go:extra variables form, cmd/swarm/bridge.go:detached start, cmd/swarm/bridge.go:child run, cmd/swarm/bridge_test.go:tell forms, cmd/swarm/frame.go:outcome line, cmd/swarm/frame_test.go:outcome line]
estimate_lines: 230
easy: false
---

# The bridge runs a bash form with extra variables and keeps its die line, starts one detached, and runs a swarm.sh command as a child

Needs bridge-deadline's bounded form and process-group functions, which reshape cmd/swarm/bridge.go. Go in cmd/swarm that only its tests call until the wiring stories do. bridge.go stays the one cmd file that imports os/exec (internal/layers/imports_test.go:43). Add three forms. (a) A bridge run with extra variables (TELL_PANE, UPGRADE_HERDR) and some removed (SWARM_TELL_QUEUED, which tell keeps from every start it makes, agents.sh:1712), plain or under bridge-deadline's bounded form. Its stderr still passes through, and its last `swarm: ` line comes back to the caller. A bridged rule's die then becomes the Go command's own die-file line, since the nested swarm.sh writes no die file of the Go run (bridge.go:46-58, and bridgeExit at :153-164). (b) A detached start of `bash <home>/bin/swarm.sh _<name> <args>` with stdio on /dev/null and SWARM_PROJECT set. It is not waited on and gives its pid, as tell_queue_later's `&` does (agents.sh:1997). (c) A child run of `bash <home>/bin/swarm.sh <command> <args>` with variables set and stdout and stderr in one file. The caller polls it for life and waits on it, as tell_queue_send does (agents.sh:2186-2191). Each start is an exec.Command of a string-literal program, as bridge() is. frame.go gains two writes. One is the outcome line, as tell_outcome writes it (agents.sh:1896): the bare line on stdout and in the die file, or in a file the caller names, exit 0. The other is a die-file line with nothing on stderr, for a die the bridged bash already printed. On main, (a) can build on the call's bridgeEnv (frame.go:201-203, bridge.go:144-150); bridgeDetached (bridge.go:165-216) waits and starts the binary itself, so it is not (b).

**Done when:**
- (1) cmd/swarm tests with a stub swarm.sh: (a) passes the extra variables and drops the removed one, passes stderr through, returns the last `swarm: ` line and the exit code, and under the bounded form is cut at its bound; (b) returns before a stub that sleeps 5 s ends, and the stub still writes its file after; (c) gives the child's exit and its output in the file, and reads it as alive while it runs; the outcome write leaves the bare line in the die file, or in the named file, and nothing on stderr. (2) Each goes red on a worktree copy without .git with its rule broken: stderr swallowed, the detached start waited on, the removed variable kept, the named file ignored. The PR quotes the FAIL lines. (3) go test -v ./internal/layers/ passes with no fixture or rule changed; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
