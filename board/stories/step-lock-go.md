---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [store-start-methods, readers-exit, port-story, port-close]
needs: store-start-methods: internal/dirlock, Store.MakeDir and Store.RemoveAll; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/dirlock/pidlock.go, internal/dirlock/pidlock_test.go, docs/port/locks.tsv:TakePid row]
estimate_lines: 130
easy: true
---

# Go that nothing runs yet: the step lock, a mkdir lock with a pid

Needs store-start-methods' internal/dirlock and Store.MakeDir and RemoveAll; Store.Alive is on main. internal/dirlock gains pidlock.go: TakePid (step_lock, bin/lib/lifecycle.sh:1441-1450). Make the parent; make the lock folder, else read its pid file: empty (a holder still writing) or alive fails, gone is taken over by removing the folder and making it again, which fails if another took it meanwhile; then write the pid given. Release removes the folder. Same files, same way as bash (P4), so a bash taker and a Go taker keep each other out. The lock is tried once and never waited on (docs/port/locks.tsv:43). docs/port/locks.tsv gains the row for TakePid's own take, as step_lock has one (:53). Tests over the real store adapter in a temp dir.

**Done when:**
- (1) go test ./internal/dirlock/ passes: a free lock; a live pid (the test's own) refused; a dead pid taken over; an empty pid file refused; a folder made between the removal and the remake refused; the pid file holding the pid given. (2) On a worktree copy without .git each goes red: an empty pid file taken over, a live pid taken over. The PR quotes the FAIL lines. (3) tests/port_locks_test.sh passes; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
