---
kind: code
status: blocked
epic: store-holds-up
depends_on: [store-file-rules]
needs: "store-file-rules (internal/adapter/sqlite/sqlite.go's connect, which only a write goes through, and file.go's fileAllowed)"
touches: ["internal/adapter/sqlite/lock.go", "internal/adapter/sqlite/lock_test.go", "internal/adapter/sqlite/sqlite.go:connect", "internal/adapter/sqlite/sqlite.go:writeLocked", "docs/port/locks.tsv:the store's lock"]
estimate_lines: 200
---

# Every write holds a shared lock that a repair can take alone, and its waits have one limit

Needs from store-file-rules: connect, which only a write goes through and which this changes, and fileAllowed.
A repair will move the store's file (store-damaged-aside). No write may have it open then: a write still waiting on the moved file could play back and delete the fresh store's journal, since SQLite finds a journal by its path.
The lock is the kernel's: syscall.Flock on .swarm/store.lock, a file of its own at 0600 that nothing deletes, in a new internal/adapter/sqlite/lock.go. It has no age, and the kernel frees it when its process ends. internal/dirlock would not do: its lock goes stale with the clock, so a Mac that sleeps in a repair would wake up and move the fresh store aside.
connect asks fileAllowed, makes .swarm/ when it is missing, then takes the lock shared before it opens the store. It frees it once the connection is closed. SQLite's own locks still order the writes. A read takes no lock and makes no lock file.
The lock can also be taken alone, which only this story's tests do until store-damaged-aside. It tries without blocking until the wait is over, then gives iface.ErrRecordBusy.
All the waits of one write share one limit, Record's Wait, 5 seconds by default: for this lock, for BEGIN and for COMMIT. So writeLocked sets PRAGMA busy_timeout to what is left. Each has 5 seconds of its own today, and a repair in between would add more, where most hooks have 30.
docs/port/locks.tsv gets a row for each take site, calls of the taking function too, and its count goes up by as many.

**Done when:**

1. A second process holds the lock alone. A write waits for it, then stores its row. In a second case the write's wait ends first: it gives iface.ErrRecordBusy and stores nothing. Take the lock out of connect and it goes red.
2. Two processes hold it shared at once and both write. While one of them is in its write, the lock cannot be taken alone.
3. A process that holds the lock alone is killed with SIGKILL, and the next write goes through at once.
4. With the wait at 1 second, the lock held for most of it and a second process holding SQLite's own write lock after that, the write fails within 1.5 seconds. Give each wait its own limit and it goes red.
5. A read makes no .swarm/store.lock. With SWARM_FORBID_PROJECT naming the project, a write makes none either.
