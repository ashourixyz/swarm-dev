---
kind: code
status: blocked
epic: port-upgrade
risk: high
port: true
depends_on: [lw-signals-starts, readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: lw-signals-starts: leadSignals' channel pattern and bridge.go's detached start.; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/signals.go:upgradeSignals and workerStartSignals, cmd/swarm/signals_test.go:upgrade stop cases, cmd/swarm/upgrade_start.go, cmd/swarm/upgrade_start_test.go, AGENTS.md:stops line under Go layers, docs/port/README.md:stops line, scripts/test-map.tsv:cmd/swarm/upgrade_start row]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: upgrade's stops reach it every time, and its worker starts as nohup starts it

Needs lw-signals-starts (leadSignals, the channel pattern this follows beside it, and bridge.go's detached start with the session attribute, extra variables and an appended output file). risk: high: it widens signals.go's leave. Today stopContext ignores every stop after the first (cmd/swarm/signals.go:58), and the bash run needs the second: it cuts the unwind short (bin/lib/lifecycle.sh:6128). stopContext and ignoreStops stay as they are, for ci_gate. (1) signals.go: upgradeSignals sends every TERM and INT on a channel, as which one, until its stop func; it catches HUP only when HUP was not ignored at its start (signal.Ignored), since signal.Notify undoes an inherited ignore: the detached worker runs on through a HUP, as under nohup today. (2) signals.go: workerStartSignals(f): around f, HUP ignored and INT caught, so the child f starts inherits HUP ignored and INT at its default (a caught signal resets on exec; an ignored one stays ignored), as the python3 start does (lifecycle.sh:6186); then the caller's handling is put back. (3) cmd/swarm/upgrade_start.go: startUpgradeWorker(home, epic, log): inside workerStartSignals, lw-signals-starts' detached start of `bash <home>/bin/swarm.sh upgrade [<epic>]` with SWARM_UPGRADE_WORKER=1, the session attribute, stdin /dev/null and its output appended to <log>; it gives the pid. upg-wire passes it to upg-detach-go's Detach. AGENTS.md's Go layers paragraph and docs/port/README.md each gain one line saying signals.go also holds upgrade's stops and its worker's start.

**Done when:**
- (1) cmd/swarm tests: two TERMs to the test process arrive as two sends; an INT arrives; with HUP ignored at the start, a HUP is not caught and the process lives; with HUP not ignored, it arrives. (2) A started stub `swarm.sh` sends itself HUP and lives, then sends itself INT and dies, from a parent that had INT ignored; its session id equals its pid, and its output is appended to the log. (3) On a worktree copy without .git, the second-TERM case goes red with upgradeSignals stopping after the first, the HUP case with the Ignored check dropped, and the INT case with workerStartSignals not catching INT; the PR quotes the FAIL lines. (4) go test ./internal/layers/ passes.
