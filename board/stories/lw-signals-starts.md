---
kind: code
status: blocked
epic: port-lead-wait
risk: high
port: true
depends_on: [bridge-starts, bridge-deadline, codex-review-go, readers-exit, port-wait-agent, port-reconcile]
needs: bridge-starts: the detached start this extends. bridge-deadline: signals.go's group functions, the pattern the session attribute follows, and the AGENTS.md sentence it also edits. codex-review-go: it edits the same AGENTS.md sentence.; the epics this one waits on (readers-exit, port-wait-agent, port-reconcile): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/signals.go:lead signal functions, cmd/swarm/signals.go:session attribute, cmd/swarm/signals_test.go:lead signal cases, cmd/swarm/bridge.go:detached start, cmd/swarm/bridge_test.go:detached session cases, AGENTS.md:Go layers signals.go sentence, docs/port/README.md:signals.go sentence]
estimate_lines: 230
easy: false
---

# signals.go catches the lead's four signals and starts a session; the bridge's detached start takes a session, variables and an output file

Needs bridge-starts' detached start (cmd/swarm/bridge.go), which this extends, and bridge-deadline's process-group functions in cmd/swarm/signals.go, beside which the new ones go. Both, and codex-review-go, edit AGENTS.md's Go layers sentence on signals.go. Go in cmd/swarm that only its tests call until lw-wire. risk: high: it widens signals.go's syscall leave, as bridge-deadline does. (1) cmd/swarm/signals.go is the one cmd file that may import os/signal and syscall (internal/layers/imports_test.go:44). leadSignals catches USR1, TERM, INT and HUP, from before any argument check, and sends each, as which signal it was, on a channel the loop reads. It prints nothing and picks no exit: lw-loop-go's internal/leadwait maps each signal to its line and code, so those have one copy. leadQuiet ignores all four from then on, for a run that said why it ends and for its exit path (lead_exit, bin/lib/lifecycle.sh:1673-1675). stopContext and ignoreStops are unchanged. (2) A session attribute (setsid), returned for bridge.go to assign as bridge-deadline's group functions are, so bridge.go imports no syscall. (3) bridge-starts' detached start, bridgeStart (cmd/swarm/bridge.go:227), starts `bash <home>/bin/swarm.sh _<name>` with stdin, stdout and stderr on /dev/null and gives its pid; bridgeWith (:169) already gives a run extra variables (bridgeVars). bridgeStart takes any swarm.sh command word (`review-agent` too), the variables through bridgeWith, an output file opened for append or truncated, and the session attribute. That is what main_red_fix's and review_restart's `nohup python3 -I -c 'os.setsid(); os.execvp'` starts do (:730-732, :1156-1157). Stdin stays /dev/null. AGENTS.md's Go layers sentence, and docs/port/README.md's copy of it, name USR1, the lead loop and the session start. After bash-retired the start still runs a swarm.sh command, which is no bash form, so when bridge.go goes with the last bash form this start moves to an adapter (contradictions, lead). reconcile-arms' `_close-idle-start` may reuse (3) (contradictions).

**Done when:**
- (1) cmd/swarm tests: each of USR1, TERM, INT and HUP sent to the test process arrives on the channel as that signal; after leadQuiet all four are ignored and the process lives; a detached start with the session attribute runs a stub `swarm.sh review-agent s u` whose session id equals its pid, with the extra variables set and its output appended to (or replacing) the file, and the caller does not wait on it. (2) On a worktree copy without .git, the session case goes red with the attribute left off, and the quiet case with leadQuiet doing nothing; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes, with bridge.go still importing no syscall.
