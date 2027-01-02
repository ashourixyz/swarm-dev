---
kind: code
status: ready
epic: store-holds-up
depends_on: []
touches: ["internal/adapter/sqlite/sqlite.go:the error write returns", "internal/adapter/sqlite/full_test.go"]
estimate_lines: 80
easy: true
---

# A write on a full disk fails in plain words, and the rows stored before it stay

Needs nothing from an open story. write in internal/adapter/sqlite/sqlite.go merged with #3446.
SQLite rolls the whole transaction back by itself when the disk is full (code 13, SQLITE_FULL), and write gives the caller that error. So the rows are safe today. The words and the test are missing.
Where write returns, and nowhere else, turn code 13 into `the disk is full, and nothing was stored: <SQLite's words>`. That one place covers a step, the caller's function and COMMIT. Leave connect alone: store-write-repairs changes it.
SQLite itself reports the full disk in the test, through PRAGMA max_page_count. That limit holds for one connection and is not kept in the file, so set it inside the write: in the caller's function, or in a test step's SQL.
No command writes to the store yet, so there is no real sender. A child process of the test stands in for one, run as write_test.go runs its children: it reads its text from a file, writes it, and on an error prints the error and exits 1.
This proves the adapter's half of the epic's item 5. The real sender's half is in the work-requests epic, whose Done when names its test.

**Done when:**

1. With 20 rows stored, the child's write hits the limit. It exits 1 and prints that the disk is full and nothing was stored. Its text file is still there, the 20 rows are there and no other, PRAGMA integrity_check gives ok, and no store.db-journal is left. Return nil for code 13 and it goes red.
2. A step that hits the limit gives the same words, and the tables' number and the rows stay as they were. Map only the caller's errors and it goes red.
3. The next write, on a connection with no limit, stores its row.
