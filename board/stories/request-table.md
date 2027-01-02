---
kind: code
status: ready
epic: work-requests
depends_on: []
touches: ["internal/adapter/sqlite/steps/001-requests.txt", "internal/adapter/sqlite/steps/README.md:There is no file yet", "internal/adapter/sqlite/requests.go", "internal/adapter/sqlite/requests_test.go", "internal/adapter/sqlite/sqlite_test.go:testRecord", "internal/adapter/sqlite/write_test.go:TestStepsFiles", "internal/adapter/sqlite/file_test.go:TestStoreIsPrivate", "internal/adapter/sqlite/file_test.go:TestForbiddenProjectHasNoStore", "internal/adapter/sqlite/file.go:fileUnread", "internal/adapter/sqlite/state.go:stateWords", "internal/requests/requests.go", "internal/requests/requests_test.go"]
estimate_lines: 300
risk: high
---

# The store has a table for what the user asked for, and a safe way to add, read and end a row

Needs nothing from an open story. write, read, stepsRun and releaseNewer are on main in internal/adapter/sqlite (sqlite.go:110, :139; steps.go:65; release.go:54).
A new steps/001-requests.txt makes one STRICT table, requests. Its columns are id (INTEGER PRIMARY KEY AUTOINCREMENT), line, owner, standing and opened, all NOT NULL, and points, points_to, pointed, ended and end, which may be NULL. standing is 0 or 1. points is story, epic or pr. end is done or dropped. opened, pointed and ended are INTEGER, in Unix milliseconds. CHECKs hold the words, and that points, points_to and pointed are all set or all NULL, and ended and end too. Each is written with IS NULL on both sides, since a CHECK that gives NULL passes.
The file never changes once merged, so it has every column this epic needs and none for prompt-rows, which adds 002. pointed is when the request was last pointed, which request-ends needs to tell an old finish of a reused slug from a new one. owner is always `lead` here: who led when comes from the lead file, so taking the lead writes nothing.
AUTOINCREMENT never gives an id twice, also after the newest row is deleted. A fresh store made by a repair starts at 1 again, and request-record's docs say so.
A new internal/requests/requests.go holds the type Request and the rule for its line: one line, not blank, valid UTF-8, at most 2,000 bytes, and no character of the classes Cc, Cf, Zl or Zp, since `swarm.sh work` prints it to a terminal. RequestAdd applies the rule itself. Adapters already import rules packages (internal/events, internal/leadagents), so no new interface is needed.
A new internal/adapter/sqlite/requests.go has RequestAdd, Requests, RequestEnd and one unexported helper through which every change to a request goes. request-point adds its calls through the helper, in a file of its own. request-expiry needs Requests and the table alone.
The helper takes the request as it was read, never its id alone. Its statement matches id, opened, points, points_to and pointed with IS, and ended IS NULL where the request must be open. When it did not change one row, it gives an error from inside write, so nothing is stored: `request 3 changed or is not there; nothing was stored`. So a request that another process ended, removed or pointed elsewhere in between is left alone, and so is a new request that took an old id after a repair. write can run its function twice after a repair, and the second run gives the same error.
Only RequestAdd may make the store. RequestEnd reads first, and that read decides only these: no store, no table yet, no such open request, or a newer version's store. Any other failed read goes on to write, which clears a write that was cut short, moves a damaged store aside or says that the store is locked. Without that, an end could never repair a store.
Requests gives none for no store, for an empty file, and for a store at number 0, which has no such table yet. It fails on a number below 0. A number above this binary's steps is an error that names the release to install, in words for a read. A writer's error for it still says that nothing was stored.
SQLite's text for a damaged schema can quote a row. write hides it already (connectDamage in sqlite.go). fileUnread in file.go and stateWords in state.go do not, so doctor, handover and each reader here could print the user's words. For a damaged store, give SQLite's code in their place, and keep the error one that callers can unwrap.
testRecord in sqlite_test.go gives its tests no built-in step, so the tests that pin number 0 (sqlite_test.go:101, check_test.go:147) stay as they are. TestStepsFiles then sets the steps to nil itself, or it would run none of the real file. TestStoreIsPrivate and TestForbiddenProjectHasNoStore build a Record with no release, so they need one.
No command calls any of this, so nothing writes yet and no user doc changes. steps/README.md loses `There is no file yet, as no command stores anything`.

**Done when:**

1. TestStepsFiles runs 001-requests.txt itself: break its SQL and it goes red. The table refuses a NULL in each NOT NULL column, a wrong word for points, end and standing, each half of each pair alone, and a time.Time bound to opened. Drop one CHECK and it goes red.
2. Add three, delete the newest row, add one: its id is 4. Without AUTOINCREMENT it is 3, and it goes red.
3. Requests gives back every field of a standing, a pointed, a done and a dropped request that another Record wrote. Swap two columns and it goes red.
4. Beside no store, a 0-byte file, and a store at number 0 that holds another table, Requests gives none and no error, and RequestEnd makes no file and changes no byte. Leave out the look at the number and the last case fails with `no such table`.
5. Beside a store at number 999 of release 60000, Requests fails and names 0.60.0. An empty list makes it red.
6. With another process's change made between the read and the write, RequestEnd gives the error and leaves the other row alone in each of five cases: the request was dropped, deleted, pointed elsewhere, lost to a repair, and lost to a repair after which a new request took its id. Match on the id alone and it goes red. An end after a write that was cut short works.
7. A line with a raw 0x9b byte, U+2028, U+202E, a line break, 2,001 bytes or nothing but blanks is refused by RequestAdd, and nothing is stored.
8. A marker in a broken schema row of a damaged store is in no error of Requests, RequestEnd or State. Return SQLite's text and it goes red.
9. Four processes that start with no .swarm/ and add 10 requests each leave 40 rows with 40 ids.
