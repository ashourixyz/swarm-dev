---
kind: code
status: ready
epic: store-holds-up
depends_on: []
touches: ["internal/adapter/sqlite/check.go", "internal/adapter/sqlite/check_test.go"]
estimate_lines: 170
risk: high
---

# One check says whether the store is fine, damaged or could not be checked

Needs nothing from an open story. It is a function in a new internal/adapter/sqlite/check.go that takes an open connection and which of SQLite's two checks to run. store-damaged-aside, store-write-repairs and store-doctor-line call it. Nothing does yet.
It answers fine, damaged or could not check, the last two with SQLite's words. A wrong `damaged` moves a good store aside, so whatever is not surely damage is `could not check`.
Damaged is code 11 or 26 (by their primary code) from any statement, or a first row of the check that is not `ok`. An overwritten page gives no error code: only the row shows it.
A page that could not be read is a row too, with no error: `Tree 2 page 50: unable to get the page. error code=266`, or `failed to get page 50` from the check of the free list. 266 is a failed read, and the same file is fine on the next try. A row with either phrase is `could not check`. So is `CHECK constraint failed in <table>`: a row broke a rule, and every page is sound.
Every other error, such as a busy lock, a full disk, a failed read or a file it may not open, is `could not check`.
A second function says whether an error that a write got means damage, by the same two codes.
PRAGMA quick_check(1) is for a write, which pays it each time, and for doctor. It does not compare an index with its table. PRAGMA integrity_check(1) does, and is for a repair. On 20 MB they took about 13 and 39 ms when the plan was reviewed.

**Done when:**

1. Four damaged stores each give `damaged`: garbage bytes, a zeroed header, a file cut in half, and one page in the middle overwritten. The test first shows that the fourth answers PRAGMA user_version and takes a write with no error. Judge by error codes alone and it goes red.
2. A healthy store whose file system fails one read of a page in the middle gives `could not check`, and `fine` on the next try. The driver's vfs package takes a Go file system that can do this. If it cannot be used for that, a table test on the rows above stands in, and the PR says so. Call every row but `ok` damage and it goes red.
3. A store another process holds locked, and one at mode 0, give `could not check`. Take every failure as damage and it goes red.
4. An index page put back to an older image with the same number of entries gives `fine` from quick_check and `damaged` from integrity_check. A broken CHECK gives `could not check`.
5. A store of 0 bytes and a healthy one with rows give `fine`.
6. The PR gives both checks' times on a healthy store of 20 MB, in five runs. With quick_check over 100 ms, the builder stops and tells its conductor, since each write will pay it.
