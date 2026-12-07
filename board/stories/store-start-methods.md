---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [store-session-reads, readers-exit]
needs: store-session-reads: it also edits internal/iface/iface.go:Store.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/iface.go:Store, internal/adapter/store/store.go:MakeDir, internal/adapter/store/private.go, internal/adapter/store/store_test.go:make dir, internal/dirlock/dirlock.go, internal/dirlock/dirlock_test.go, scripts/test-map.tsv:internal/dirlock row]
estimate_lines: 240
easy: false
---

# The store makes a lock folder, a private folder and a private file, and one Go lock takes the perl-mkdir locks

No deps in this epic. Needs store-session-reads, which also edits internal/iface/iface.go:Store. This is the one story of this epic that edits iface.go:Store. Add four methods: MakeDir(path), mkdir(2) of one folder, failing with an error wrapping fs.ErrExist when anything is there, as `perl -e 'mkdir shift or exit 1'` does (the perl-mkdir protocol, docs/port/locks.tsv); RemoveAll(path), as rm -rf; MakePrivateDir(path), a folder at 0700 whatever the umask (mkdir, then chmod); and WritePrivate(path, data), the file removed if there, then made with O_CREAT|O_EXCL at 0600 whatever the umask, so an old file's mode never carries over. New rules package internal/dirlock: Take(store, clock, path, wait, staleAfter), the perl-mkdir lock with its waits through internal/clock, an optional stale clear (a lock older than staleAfter removed, as `find -mmin +1 -exec rmdir`), and the give-up error naming the lock; Release. next-pane-go (agents-workspace.lock: stale after a minute, 20 s) and record-agent-go (agents.tsv.lock as state_lock takes it: no stale clear, STATE_LOCK_WAIT 10 s) take their locks through it, so the protocol has one Go copy. Update every Store test double; name each in the PR.

**Done when:**
- (1) Store tests: MakeDir makes a missing folder and fails wrapping fs.ErrExist on a folder and on a file; MakePrivateDir gives 0700 and WritePrivate gives 0600 under umask 022, and WritePrivate over a 0644 file leaves 0600; RemoveAll removes a tree. (2) A test runs 8 goroutines at one lock and exactly one takes it; dirlock clears a lock older than its stale time and keeps a fresh one, and gives up after its wait with the lock's path in the error. (3) Each goes red with its rule broken on a worktree copy without .git (the chmod dropped, the O_EXCL dropped, the stale clear always on); the PR quotes the FAIL lines. (4) go vet ./... and go test ./... pass.
