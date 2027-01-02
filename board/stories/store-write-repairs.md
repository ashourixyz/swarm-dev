---
kind: code
status: blocked
epic: store-holds-up
depends_on: [store-damaged-aside]
needs: "store-damaged-aside (internal/adapter/sqlite/repair.go's Mend)"
touches: ["internal/adapter/sqlite/sqlite.go:connect", "internal/adapter/sqlite/sqlite.go:the check in write", "internal/adapter/sqlite/write_repair_test.go", "docs/port/locks.tsv:the write's repair"]
estimate_lines: 200
risk: high
---

# A write that meets a damaged store has it moved aside and stores its row in a fresh one

Needs from store-damaged-aside: Mend. store-check's check and the shared lock in connect (store-lock) are on main by then.
write runs the check with quick_check in its transaction, after stepsRun and before the caller's function. So stepsRun refuses a newer version's store before anything judges it, and a page that this write would never touch is found too: the epic says the next write moves a damaged file aside.
When the check says damaged, or any statement fails with a code that means damage, connect closes the connection, frees the lock, calls Mend and runs once more on a new connection. The run is the whole transaction, so nothing of the first try is stored. It goes again even when Mend found nothing wrong, since another process may have repaired the store in between.
It goes again once only: a second failure is returned. When Mend fails, the write fails with both reasons. A check that could not be made fails the write, never runs the caller's function and moves nothing. Mend's wait and the second run share the write's one limit.
So the caller's function can run twice. The comment on write says so, and that the function must keep nothing from a first run.
A read checks nothing and repairs nothing. No command writes to the store yet, so no user doc changes: work-requests, the first that does, documents it.

**Done when:**

1. A write to a garbage store returns nil. Its row is in a fresh store, the old file is aside with its bytes as they were, and there is one note and one line on Notices. Drop the second run and it goes red.
2. A store has an overwritten page in a table that the write never touches. The write ends the same way, with no doctor and no tidy before it. Take the check out of write and it goes red.
3. An index page is put back to an older image with the same number of entries, and a write deletes a row that it lost. The store goes aside and the write runs on a fresh one. Without the second run, or with a Mend that finds nothing, it goes red.
4. Four processes each write 25 rows, starting on one garbage store. All exit 0, each of the 100 rows is in the store once, and one file is aside: the garbage.
5. A check that could not be made, through a page that cannot be read or a stub of the check, fails the write: the caller's function never ran, nothing moved and there is no note. Go on with the write, or call Mend for it, and it goes red.
6. With .swarm/inbox a plain file, the write fails with both reasons and the store's bytes are as they were. A function that gives code 11 on each run runs twice, and its error is returned. Loop until it works and it goes red.
7. The PR gives the time of a write of one row to a healthy store of 20 MB, before and after.
