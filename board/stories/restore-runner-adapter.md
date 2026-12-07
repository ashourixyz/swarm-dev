---
kind: code
status: blocked
epic: bash-retired
risk: high
port: true
depends_on: [plugin-starts-go, loop-exit, port-frame]
needs: plugin-starts-go: StartResult and the Plugin interface's place on the herdr adapter.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/restore.go, internal/adapter/herdr/restore.go, internal/adapter/herdr/restore_test.go]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: the herdr adapter runs claude on the caller's own terminal, names the tty and checks a folder's owner

Needs plugin-starts-go (port-release: StartResult, which tells a child's exit code from the signal that ended it, and the Plugin interface's place on the herdr adapter). No Go interface runs a child on the caller's own terminal. plugin-starts-go's Claude closes stdin and starts a process group of its own, and a background group that reads the terminal is stopped (SIGTTIN). syscall.Exec fails the process-start check in every package (internal/layers/starts_test.go:19-20), so the restore cannot replace its own process as the .py's os.execvpe does. New internal/iface/restore.go, interface Restorer, implemented on herdr.Runner in new internal/adapter/herdr/restore.go, as plugin-starts-go puts Plugin there (a fifth adapter breaks the layer table). (a) RunAttached(args, env): claude, the module's constant, looked up on env's PATH as execvpe looks it up, with env in place of the process's own, stdin, stdout and stderr the caller's, in the caller's process group. TERM, HUP and INT that reach the parent while the child runs are passed to it. The result is plugin-starts-go's StartResult with the child's code or its signal, so the caller exits 128+N; no second result type. The start's line ends `// no-timeout: <reason>` if the deadline check asks for one: an attached agent runs until its user ends it. (b) TTYName(): stdin's terminal as ttyname(3) names it, or none when stdin is no terminal. (c) OwnDir(path): true only for a folder, not a symlink, owned by this user (lstat), the .py's uid check. Adapter only: restore-entry-wire calls it. herdr.go's package comment is left alone.

**Done when:**
- (1) Adapter tests with a stub claude: RunAttached passes args, stdin and the exit code through; the child sees only the env given; claude is found on the given env's PATH and not on the parent's; a TERM sent to the parent reaches the stub, which logs it, and the result names the signal; a stub that KILLs itself gives the signal, not -1. (2) TTYName gives none with stdin a file. OwnDir is false for a symlink to a folder, for a file and for a missing path, and true for a folder the test made. (3) On a worktree copy without .git each break fails a case, the PR quoting the FAIL lines: the parent's env passed in place of the given one; the TERM not passed on; a signal death reported as code -1. (4) gofmt -l . prints nothing; go vet ./... and go test ./... pass, internal/layers' process-start, deadline, import and adapter-table checks among them.
