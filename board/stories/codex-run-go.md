---
kind: code
status: blocked
epic: port-conduct
port: true
depends_on: [panes-runner-methods, readers-exit, port-story, port-merge]
needs: panes-runner-methods: the herdr adapter's package comment, which this extends.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/codex.go, internal/adapter/herdr/codex.go, internal/adapter/herdr/codex_test.go, internal/adapter/herdr/herdr.go:package comment]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: start codex with its output logged, and know when it has exited

Uses panes-runner-methods' herdr adapter (its package comment, which this extends). No interface starts codex, and a fifth adapter would break the layer table (internal/layers/classes_test.go:37-44), so it goes on herdr.Runner. New file internal/iface/codex.go: interface Codex with Start (codex from PATH with the args given, stdin from /dev/null, stdout and stderr merged into a log file in a mode-700 directory and copied to the caller's stdout, in the caller's process group; the copy gets a grace after codex exits, since a child can hold the pipe, as tee does, through exec.Cmd.WaitDelay) returning a CodexRun with Pid, Wait and Exited. A goroutine runs the process's Wait at once, so codex is reaped when it exits and Exited is true from then on, before any caller's Wait: a Go child is a zombie until waited, and kill -0 and STOP both succeed on a zombie. AgentRunner is not edited, as workspaces-go left it. Implemented in internal/adapter/herdr/codex.go; the package comment says the adapter also runs codex. Nothing calls it until codex-review-go; codex-exec-check pins who may.

**Done when:**
- (1) Adapter tests with stubs: Start logs a stub's merged output and copies it to stdout; a stub whose child keeps the pipe open ends the copy at the grace; Exited is false while a stub runs and true once it has exited, before the test calls Wait; Wait gives the stub's exit code. (2) On a worktree copy without .git, a test goes red with the Wait goroutine removed (Exited stays false) and with WaitDelay removed (the copy hangs past the grace); the PR quotes the FAIL lines. (3) The layer checks (process start, deadline, imports, adapter table), go vet ./... and go test ./... pass.
