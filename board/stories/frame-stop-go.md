---
kind: code
status: blocked
epic: port-frame
risk: high
port: true
depends_on: [codex-stop-go, panes-runner-methods, upg-signals, bridge-deadline, codex-review-go, lw-signals-starts, status-signals-go, merge-switch, loop-exit]
needs: codex-stop-go: internal/codexreview's Tree and iface Procs' Signal. panes-runner-methods: AgentRunner.Processes. upg-signals: upgradeSignals, and its docs/port/README.md stops line. bridge-deadline, codex-review-go, lw-signals-starts, status-signals-go, merge-switch: AGENTS.md's signals.go sentence as each leaves it.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/signals.go:frameStop, cmd/swarm/signals_test.go:frame stop cases, AGENTS.md:Go layers frameStop line, docs/port/README.md:frame stops line]
estimate_lines: 230
easy: false
---

# Go that nothing runs yet: a signal stops the run as main_signal does, and an entry with its own stop keeps it

Needs codex-stop-go (internal/codexreview's Tree and iface Procs' Signal), panes-runner-methods (AgentRunner.Processes, the bounded process table read) and upg-signals (upgradeSignals, beside which this goes). bridge-deadline, codex-review-go, lw-signals-starts, status-signals-go, merge-switch and upg-signals each edit AGENTS.md's Go layers signals.go lines or docs/port/README.md's stops line (:130). Each form there is a line of its own, so this adds one line to each after them and lengthens none. risk high: every command's stop runs through it once frame-events-go wires it. In cmd/swarm/signals.go, the one cmd file allowed os/signal and syscall: frameStop(name, run, line) runs run with INT and TERM caught, and HUP only when HUP was not ignored at the start (signal.Ignored), since Notify undoes an inherited ignore and bash cannot trap a signal ignored on entry. Two policies. (a) An entry with its own stop (codex-review, merge, upgrade): frameStop never ignores, resets or re-raises a signal while it runs, so upgradeSignals gets every TERM and INT. It calls line once at the first signal, waits for run and returns its code, as main_signal waits for those children (bin/swarm.sh:775-791). (b) Any other entry: later signals are ignored until exit, as stopContext does; it TERMs every process descended from the binary, read from the table before the TERM, children first, as kill_tree does (:758-762); it calls line once, resets the handler and re-raises, so the exit is 128+N. Nothing runs it until frame-events-go.

**Done when:**
- (1) cmd/swarm tests, with a stub run that starts a sleeping child. (b): a TERM leaves no process of that tree alive, calls line once and gives 143 (INT 130, HUP 129), and a second TERM during the stop changes nothing. (a): a stub that counts signals gets both of two TERMs, its child is left to it, line is called once, and its code is returned. With HUP ignored at the start, a HUP neither stops nor reaches either kind. (2) On a worktree copy without .git, a case goes red with the tree read after the TERM, with the own-stop path ignoring the second TERM, with HUP caught when ignored at the start, and with line called twice; the PR quotes the FAIL lines. (3) go test -v ./internal/layers/ passes with no rule changed; gofmt, go vet ./... and go test ./... pass.
