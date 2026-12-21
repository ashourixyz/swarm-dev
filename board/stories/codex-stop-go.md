---
kind: code
status: blocked
epic: port-conduct
risk: high
port: true
depends_on: [panes-runner-methods, readers-exit, port-story, port-merge]
needs: panes-runner-methods: AgentRunner.Processes.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/procs.go, internal/adapter/herdr/signal.go, internal/adapter/herdr/signal_test.go, internal/codexreview/stop.go, internal/codexreview/stop_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: stop codex's process tree

Uses panes-runner-methods' AgentRunner.Processes (ps -A -o <columns>, bounded; internal/adapter/herdr/procs.go:96). New file internal/iface/procs.go: interface Procs with Alive (false for a gone pid and for a zombie, read from the process table's state, since kill -0 succeeds on a zombie) and Signal (one pid: TERM, STOP or KILL), on herdr.Runner in internal/adapter/herdr/signal.go (not procs.go, which panes-runner-methods holds). Rules in internal/codexreview/stop.go: Tree (tree_pids, bin/swarm.sh:825, children first), Frozen (frozen, :835-844: up to FREEZE_PASSES passes, each stopping the pids it found and then reading the table once) and Stop (stop_codex, :850-860: the tree read before the TERM; the grace polled, as poll_while counts it today, ceil(grace/step) polls of a scaled one-second step, and it lasts while codex has not exited or any other pid of the tree is Alive, as `kill -0 ${pids}` succeeds while any one lives; then KILL of Frozen's pids; then Wait). Codex's own state comes from a func the caller passes (CodexRun.Exited, from codex-run-go), so this story imports none of codex-run-go's types; Stop sends nothing to codex's pid once it has exited. It signals only codex's pid and the processes descended from it: the tree read before the TERM, plus the children Frozen finds under it, such as a TERM trap's chain (tests/codex_test.sh:172-178); never a sibling or an unrelated pid. Nothing calls it until codex-review-go. risk high: it sends KILL. Its files add no package comment (codex-prompt-go's prompt.go holds it) and prefix their test doubles with the file's name, so the six internal/codexreview stories merge in any order.

**Done when:**
- (1) Adapter tests: Alive is true for a running child, false for one that has exited but has not been waited and for a gone pid; Signal reaches only the pid given. (2) Rules tests over a fake table: Tree's order; Frozen on a tree that forks a child after its parent is stopped, and on one deeper than FREEZE_PASSES; Stop on a codex that exits on TERM (no KILL sent), on one that traps TERM (KILLed after the grace), on a codex that exits on TERM while its child traps TERM (the grace waited, then only the child KILLed, nothing sent to codex's pid), and with a sibling of codex under the same parent and an unrelated pid in the table (neither signalled). (3) On a worktree copy without .git, a test goes red with the tree read after the TERM, with Frozen reading the table before the STOPs, and with the grace polling codex's pid alone (the lingering-child case); the PR quotes the FAIL lines. (4) The layer checks, go vet ./... and go test ./... pass.
