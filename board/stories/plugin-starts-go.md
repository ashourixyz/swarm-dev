---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/plugin.go, internal/adapter/herdr/plugin.go, internal/adapter/herdr/plugin_test.go]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: an interface on the herdr adapter that runs claude, a plugin copy's script and an HTTP read, and stops a child's process group on a deadline or a signal

Needs no story. No Go interface runs claude, a plugin copy's bash script or an HTTP read (internal/iface/iface.go), net/http is open only to the four adapters (internal/layers/imports_test.go:14-42) and a fifth adapter breaks the layer table (internal/layers/classes_test.go:37-44). So, as codex-run-go does for codex, a new interface in its own file goes on the herdr adapter. risk high: it adds a process-group kill, and a wrong group kills the caller. New internal/iface/plugin.go, interface Plugin: (a) Claude(ctx, StartCall) StartResult: `claude <args>` from PATH, stdin /dev/null, stdout and stderr the caller's; (b) Script(ctx, StartCall) StartResult: `bash <path> <args>` with Env added, stdin /dev/null or the caller's, output captured (stdout alone, or stdout and stderr merged) or passed through; (c) Fetch(ctx, url): a GET that follows redirects and fails on a status of 400 or more, as curl -fsSL does, and reads a file:// URL as curl does (tests/binary_version_test.sh:55 and tests/config_test.sh:490 serve plugin.json that way). Claude and Script start the child in a process group of its own. StartCall gives the stop's grace: 0 KILLs the group at once, as merge.sh's within does (bin/lib/merge.sh:3085-3098); BINARY_WITHIN_GRACE's 3 s TERMs it, waits for the whole group, then KILLs what is left, as binary_within does (bin/lib/binary.sh:142-163). The group is reaped before the call returns. StartResult tells three ends apart: a cut (the ctx's deadline passed), a stop (the ctx was cancelled, as cmd/swarm/signals.go's stopContext cancels it on TERM, HUP or INT; the cause kept) and the child's own exit code, so callers print bash's 142 lines and exit 128+N on a signal. No adapter may import another (internal/layers/imports_test.go:107), so these group-kill lines are the herdr adapter's own, as adapter-group-kill says of the gh adapter. Implemented in internal/adapter/herdr/plugin.go, whose file comment says the adapter also runs these; herdr.go's package comment is left alone (codex-run-go and panes-runner-methods edit it).

**Done when:**
- Adapter tests with stubs on PATH: Claude passes args and the exit code through with stdin closed; Script captures merged output and adds Env; a Script cut at its deadline reports a cut and leaves no process of the stub's group alive, with grace 0 for a child that ignores TERM (KILLed at once) and with grace 3 s for a child that traps TERM (it logs the TERM, then ends); a Script whose ctx is cancelled before its deadline reports a stop with the cause, not a cut, and leaves no process of the group; Fetch reads an httptest body, fails on a 404 and on a server slower than ctx, follows a redirect, reads a file:// URL and fails on a missing one.
- On a worktree copy without .git, each break fails a case and the PR quotes the FAIL lines: dropping the group start; reading a 404 as success; reporting a cancel as a cut.
- gofmt -l . prints nothing; go vet ./... and go test ./... pass, internal/layers' process-start, deadline, import and adapter-table checks among them.
