# The store's table changes

One file per change to the tables of `.swarm/store.db`.
A write runs the files the store has not had yet, in order, in the same transaction as its own rows.
SQLite's `PRAGMA user_version` holds the number of the last file a store has had.
A write that raises that number also records its release in `PRAGMA application_id`: 57000 is 0.57.0.
An older version that finds a higher number than its own files refuses to write, and names that release as the one to install.
When the recorded release is not above its own, as with a build made between two releases, it says to install the latest one.
There is no file yet, as no command stores anything.

A file is named `<NNN>-<what>.txt`, such as `001-requests.txt`:

- `<NNN>` is three digits: 001 for the first file, then the next number each time, with no gap.
- `<what>` is lower-case words and digits joined by hyphens.
- The name ends `.txt`, not `.sql`, because `bin/binary.sh` rebuilds a checkout's binary only for a newer `.go` or `.txt` file here.

It holds SQL, one statement or more, each ended by a `;`.

- Never write `BEGIN`, `COMMIT`, `ROLLBACK`, `PRAGMA user_version` or `PRAGMA application_id` in one: the write does those itself.
- Never change, rename or delete a file that has merged: a store that has had it never runs it again. Add a new file.
- When another PR merges your number first, take the next one.

`TestStepsFiles` in [write_test.go](../write_test.go) fails on a wrong name, a number used twice, a gap, and a file whose SQL does not run.
