---
kind: code
status: blocked
epic: store-holds-up
depends_on: [store-newer-refused, store-check, store-in-handover, store-file-rules, store-reads-change-nothing]
needs: "store-newer-refused (internal/adapter/sqlite/release.go's error type), store-check (internal/adapter/sqlite/check.go's check), store-in-handover (cmd/swarm/record.go's function that makes the store's Record), store-file-rules (internal/adapter/sqlite/sqlite.go's read and file.go's fileInfo), store-reads-change-nothing (cmd/swarm/moved_store_reads_test.go, which this changes)"
touches: ["internal/adapter/sqlite/state.go", "internal/adapter/sqlite/state_test.go", "internal/doctor/store.go", "internal/doctor/store_test.go", "internal/doctor/doctor.go:the store line", "internal/doctor/doctor_test.go:the store line", "cmd/swarm/doctor.go:the store line", "cmd/swarm/doctor_test.go:the store line", "cmd/swarm/doctor_machine_test.go:the store line", "cmd/swarm/moved_store_reads_test.go:the garbage store", "docs/running.md:doctor", "cmd/swarm/usage.txt:doctor and the store", "cmd/swarm/record.go:the release"]
estimate_lines: 240
---

# swarm.sh doctor prints one line for the store

Needs from store-newer-refused: its error type with both releases, in internal/adapter/sqlite/release.go. From store-check: its check. From store-in-handover: the function in cmd/swarm/record.go that makes the store's Record. From store-file-rules: read and fileInfo. From store-reads-change-nothing: cmd/swarm/moved_store_reads_test.go, whose store is at number 1, which this binary, with no steps, would call a newer version's.
A new method State, in a new internal/adapter/sqlite/state.go, says which of five things the store is, through read alone, so it changes nothing. The line has one of these forms:
- `ok: store: not made yet (.swarm/store.db)`, with no file or one of 0 bytes.
- `ok: store: fine, <size> (.swarm/store.db)`, the size from fileInfo through tidy.KBSize.
- `missing: store: .swarm/store.db is damaged (<SQLite's words>). Fix: none by hand: the next command that writes to it moves it aside, starts a new one and tells the lead where the old one is`
- `missing: store: .swarm/store.db was written by swarm-dev <a>, and this is <b>, which does not write to it. Fix: install <a> or later: swarm.sh update`, or the error's own words for a later build.
- `missing: store: .swarm/store.db cannot be read: <why>. Fix: see that you may read it and that nothing holds it, then run swarm.sh doctor again`. For a write that was cut short (code 776) the fix is `none by hand: the next command that writes to it puts it right`. read drops SQLite's code for that one, so State takes it inside the function it gives to read.
It reads the number first, so a newer version's store is called that and never damaged. The check runs on every doctor run, and a store that could not be checked gets the line for one that cannot be read. No command writes to the store yet, so no user has a damaged one before the command that repairs it ships.
The line comes after the go cache's and before the notification's: internal/doctor/doctor_test.go reads the notification's place from the end. checkStore goes in a new internal/doctor/store.go. Found gets one field, and Checks one entry. doctor's wiring gives Record this copy's release, from plugin.Version over plugin.json under the frame's home.
The read-only commands' test gets its store at a number this binary knows, and one more run for each command, beside a garbage store. That holds the epic's rule that a command which needs nothing from the store never fails on it.
docs/running.md lists the line's forms under doctor, and cmd/swarm/usage.txt gets a line on the store's check.

**Done when:**

1. A table test of checkStore gives each line above, with exit 1 for the `missing:` ones and 0 for the others. Nothing in the line for a store that cannot be read is a size or a 0.
2. State on no store, a 0-byte file, a healthy store, store-check's four damaged ones, a newer one, one at mode 0 and a cut-short copy gives each its own answer, and leaves every file's bytes as they were. Judge by PRAGMA user_version alone and the overwritten page goes red. Take every failure as damage and mode 0 goes red.
3. swarm.sh doctor in a project with a garbage store prints the damaged line with its fix, and in one with no store prints `not made yet` and makes no file. Open the store as a write does and it goes red.
4. TestMovedStoreReadsChangeNothing passes. Beside the garbage store each command but doctor exits as it does with none, and the garbage's bytes are as they were. In a copy, have next fail on a store that it cannot read: it goes red and names next. The PR gives the test's time, and it is under 3 minutes.
