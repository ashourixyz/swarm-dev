---
kind: code
status: blocked
epic: helpers-reports
risk: high
port: true
depends_on: [handover-store-methods, handover-names-go, handover-keep-list, helpers-shared-base, helpers-shared-sections]
needs: handover-store-methods: Store.ReadDir, WriteFile and KeepMeta. handover-names-go: CredentialNamed, LocalWhy, Scrub and the name constants. handover-keep-list: KEEP, KEEP_MEMORY and copy_tree's last check in handover.py, which this ports. Store's Lstat, Stat, ReadFile and MkdirAll are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/handover/copy.go, internal/handover/copy_test.go, internal/handover/testdata/copy]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: handover.py's copy of .swarm/ and the memory folder, with its allowlist

Needs ReadDir, WriteFile and KeepMeta from handover-store-methods, the name rules from handover-names-go, and handover-keep-list's allowlist. Go that nothing runs yet (P10; handover-switch switches it). internal/handover gains Readable (:127-133), Keep (KEEP and KEEP_MEMORY and their check) and CopyTree (:136-184), rule for rule:
- CopyTree walks as os.walk does top-down: a folder's subfolders and files each in name order, its folder skips before its file skips, then each kept subfolder in turn. A sessions folder's files at every depth are counted, never read. A symlink is never followed.
- A folder it cannot list is one skipped line with Python's strerror text, such as 'Permission denied' (:144). Go has no strerror(3), and os.ReadDir's error reads 'open <path>: permission denied'. So internal/handover holds a table from each errno a listing can give (EACCES, ENOENT, ENOTDIR, ELOOP, EMFILE, ENAMETOOLONG, EIO) to Python's text.
- agents.tsv is scrubbed only at the top of swarm/: label swarm, rel . and name agents.tsv (:176). A nested agents.tsv keeps its column.
- memory/ is copied with machine off (:289), so the LOCAL, lock and pid skips do not apply there.
- A destination folder is made only when a file is copied into it (:173-174), so a kept folder whose files are all skipped is not made.
- A file that cannot be read fails the copy with an error, as the Python's traceback does (:175). It is never skipped.
- Each copied file is written with WriteFile and given its source's mode and times with KeepMeta.
The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/handover/testdata/copy/, recorded once from building each tree and calling copy_tree, and the PR shows that python3 run. The trees set fixed mtimes, so the recording holds. The test compares the copied tree (paths, bytes, modes and mtimes), the skipped list and the counts. Trees: the epic's one of each (a session log at the top and one under sessions/, an agents.tsv session id, a UUID in events.tsv, a file and a folder named like a credential, a credential file type); state/, launch/, locks/, a .lock and a pid file at depth; a symlink to a file and to a folder; a folder with no read permission (left out under root); a known slug holding key; a nested agents.tsv; a memory/ holding state/ and a .lock; a folder whose files are all skipped; an unknown file at the top and in a kept folder; a file that cannot be read.
A recording store wraps the store adapter in the test. It fails the test on any read of a session log, a credential-named file or a file no KEEP entry matches, and on any listing inside a credential-named folder.

From handover-slugs-go's review: Readable comes from handover-names-go, not this story.

**Done when:**
- (1) The Go test passes over those trees. (2) On a worktree copy without .git it goes red when CopyTree follows a symlinked folder, when a sessions folder's files are copied, when an unreadable folder is dropped with no skipped line, when a credential-named folder is let through, when agents.tsv's session column is left, when Keep matches every path, and when a read is moved before its name check (the recording store). The PR quotes the FAIL lines. (3) go test ./internal/layers/ passes. (4) go test ./... and scripts/select-tests.sh --run pass.
