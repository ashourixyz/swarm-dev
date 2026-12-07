---
kind: code
status: blocked
epic: port-board-pr
risk: high
port: true
depends_on: [handover-report-go, store-start-methods, wait-adapters, store-session-reads, handover-store-methods, readers-exit]
needs: handover-report-go: its edit of iface.go's Store (Chmod and MkdirTemp), which this follows. store-start-methods: its edit of iface.go's Store and its doubles, which this follows. wait-adapters: its edit of iface.go's Store and its doubles, which this follows. store-session-reads: its edit of iface.go's Store and of frontmatter_test.go's failing double, which this follows. handover-store-methods: its edit of iface.go's Store (ReadDir, WriteFile and KeepMeta) and of frontmatter_test.go's failing double, which this follows.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/iface.go:Store, internal/adapter/store/store.go:package comment, internal/adapter/store/store.go:WriteFilePerm and HasMakeTarget, internal/adapter/store/store_test.go:WriteFilePerm and HasMakeTarget cases, internal/frontmatter/frontmatter_test.go:failing]
estimate_lines: 140
easy: false
---

# iface.Store gains WriteFilePerm and HasMakeTarget, for init's copies, hook and make check

Needs iface.go's Store as handover-report-go, store-start-methods, wait-adapters, store-session-reads and handover-store-methods leave it, each of which edits it before this. risk high: the store adapter starts a new program, the project's make. iface.Store gains WriteFilePerm(path, data, perm): a new file made with perm before the umask, as open(2) makes it, so a copy gets its template's mode as cp gives it and the hook gets chmod +x's; a file already there is truncated and keeps its mode. Chmod (handover-report-go's) sets an exact mode, which differs from cp's under any umask but 022, and Go wiring cannot read the umask. iface.Store also gains HasMakeTarget(dir, target, bound): make -n <target> in dir, with stdin, stdout and stderr on /dev/null, in a process group of its own that is killed whole at the bound, as within kills its group; false past the bound or on any failure. The start is an exec.CommandContext with a context.WithTimeout made in the function, its program a constant. The store adapter's package comment (internal/adapter/store/store.go:1-5) names both programs it runs. Every Store double then on main gains both, and the PR names each. No caller yet: init-switch wires both.

**Done when:**
- (1) Adapter tests: WriteFilePerm gives 0644 for 0644 and 0755 for 0777 under umask 022, and 0644 and 0775 under 002; a file already there is truncated and keeps its mode. HasMakeTarget is true for a Makefile with check and false without one; a stub make on PATH that starts a sleeping child and outlives the bound gives false within the bound plus a second, and leaves no process of its group alive. (2) On a worktree copy without .git, FAIL lines with WriteFilePerm ignoring perm (0666), and with HasMakeTarget killing make alone (the child outlives it); the PR quotes them. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers' process-start and deadline checks included) pass.
