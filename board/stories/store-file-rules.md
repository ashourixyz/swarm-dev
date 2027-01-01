---
kind: code
status: blocked
epic: store-driver
depends_on: [sqlite-adapter]
needs: "sqlite-adapter (internal/adapter/sqlite/sqlite.go's open, read and write, and its File)"
touches: ["internal/adapter/sqlite/sqlite.go:open", "internal/adapter/sqlite/sqlite.go:read", "internal/adapter/sqlite/file.go", "internal/adapter/sqlite/file_test.go", "docs/port/locks.tsv:the store's file", "docs/port/swarm-names.tsv:SWARM_FORBID_PROJECT"]
estimate_lines: 320
risk: high
---

# The store's file is private, a read never makes or changes it, and what is deleted is overwritten

Needs from sqlite-adapter: open and read in internal/adapter/sqlite/sqlite.go, which this changes, write, which its tests call, and the type's project, store and writer fields. iface.ErrRecordUnread is declared there too. Nothing in cmd/swarm calls them yet.
A write that finds no store makes .swarm/ if it is missing, then the file at 0600 with O_CREATE|O_EXCL, before SQLite opens it. SQLite alone would make it 0644. Its side files take the main file's mode. Never open a file that is there: closing any descriptor on it drops SQLite's locks in this process.
O_EXCL is a take site to internal/layers/locks_test.go, so docs/port/locks.tsv gets a row for it and one for its caller, and its count goes up by one. Give the function that holds it a name nothing else in the module has. docs/port/swarm-names.tsv's row for SWARM_FORBID_PROJECT names the adapter's file.
A read opens with mode=ro. SQLite honours that only in a `file:` URI: a plain file name ignores it and makes the file (driver.go's Open comment). Only fs.ErrNotExist means there is no store, and that is no error. SQLite gives one code (14) for a missing file and for one it may not open, so never read its code as no store. A store.db of 0 bytes is no store either: a first write that was cut short leaves one, and the next writer goes on and opens it.
Any other read that fails gives iface.ErrRecordUnread, which says that the store cannot be read, with SQLite's reason and never a 0.
A half-finished write leaves a journal that SQLite must roll back. It refuses a mode=ro connection then, in a writable folder too (SQLITE_READONLY_ROLLBACK, 776), so a read gives the same answer in both. The next write rolls it back.
Rollback-journal mode is SQLite's default, so no code sets it. A test holds it.
secure_delete goes in the one connection string, so every connection has it. It is off by default. The review saw the bytes stay in WAL mode, so this test is the first evidence in rollback-journal mode.
open refuses, for a read and a write, when events.Appender.Forbidden (internal/events/events.go) says the project is the one SWARM_FORBID_PROJECT names or a worktree of it. Ask it in the adapter, so no caller can leave it out. It is the one copy of that check: write no third.
Tests that need a second process run this test binary with -test.run and a variable of their own whose name does not start with SWARM_. No TestMain, as store-write-rules does the same in this package.
For a half-finished write, ErrRecordUnread says that a write was cut short and that the next write repairs it, since SQLite's own words (`attempt to write a readonly database`) mislead a reader.
A write that finds the store with any other mode sets it to 0600 by its path, which opens no descriptor, and says so in one line.
If this runs well past 300 lines, split out the forbidden project's check, which shares only open.

**Done when:**

1. A test whose write runs in a process with umask 0 looks at .swarm/store.db and at .swarm/store.db-journal while a write is open: both are 0600. Drop the adapter's own create and it goes red. PRAGMA journal_mode gives delete; set WAL and it goes red.
2. A test reads a project with no store and finds no new file, with .swarm/ writable and read-only. Have the read open as a write does and it goes red. A 0-byte store.db, left by a first write that rolled back, reads as no store, and the next write uses it.
3. A test copies the store and its journal while a write that has spilled to disk is open. It first shows the copy is half-finished: a write on one copy rolls the rows back. A read of another copy, in a read-only folder and in a writable one, gives ErrRecordUnread and leaves both files' bytes as they were. Give 0 rows in place of the error and it goes red, and so does a plain file name in place of the URI, which rolls the write back.
4. A test deletes a 6 KB row and a short row that each hold a marker while a second process has the store open, and finds the marker in no file whose name starts store.db. It finds both before the delete. Drop secure_delete and it goes red.
5. With SWARM_FORBID_PROJECT naming the project, a read and a write from it and from a linked worktree of it each fail and name the variable, and no file is made. With it empty the same write makes the store. Drop the check and it goes red.
6. A store at mode 0, and one in a .swarm/ that may not be searched, each give ErrRecordUnread. Take every failure as no store and it goes red.
7. A store that was at 0644 is at 0600 after a write, its journal too, and the line was printed once.
