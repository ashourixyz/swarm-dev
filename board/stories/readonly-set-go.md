---
kind: code
status: ready
epic: port-frame
port: true
depends_on: [mainfix-switch]
needs: mainfix-switch: the `_fix-main` entry.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/readonly.go, cmd/swarm/readonly_test.go]
estimate_lines: 150
easy: true
---

# Go that nothing runs yet: the read-only command set, checked against the binary's table

Needs mainfix-switch: the `_fix-main` entry, one of the read-only names. Every other name is an entry from this epic's blocker epics. cmd/swarm/readonly.go: readOnly, the names bin/swarm.sh's READ_ONLY_COMMANDS holds at the base, sorted, one per line, and isReadOnly(name). cmd/swarm/readonly_test.go fails a name that is not an entry of the table, or is a fixture (docs/port/tests.tsv:91's go_check). It is one list, not a flag in each register call: the flag would edit about 100 entry files that other epics' stories write, and no new command lands in this stage. Nothing reads it until frame-events-go.

Re-read (2026-12-24, reread-port-frame, main dba9f730f): the read-only set is now READ_ONLY_COMMANDS's names (bin/swarm.sh:705) plus each file in bin/readonly/ whose name holds no dot (:706-714, readonly-folder #1633). There are 93 such files on main, and open port-upgrade stories change the folder: upg-guard adds _upgrade-guard, and upg-switch names _upgrade-path and _upgrade-status. The folder is a registry of one file per entry, which stories add to, so it stays. readOnly holds only the line's names. isReadOnly is also true for a regular file of that name in the plugin home's bin/readonly/, read through the store as bash's glob reads it, with no process started. readonly_test.go checks both halves against the table. On main, 15 read-only names are bash dispatch arms with no entry: _name, _board-rel, _target, _trusted, _pane, _mtime, _epic-planned, _api-stopped, _close-idle-start, _lead-reads, _lead-starts, _next-reads, _record-incident, _restack-children, _upgrade-state. One still a bash arm at this story's base stops the story for the lead, as frame-go-wire's bash-only arm does.


**Lead's call (2026-12-27):** 14 read-only names are still bash arms with no Go entry: _name, _board-rel, _target, _trusted, _pane, _mtime and _epic-planned (in READ_ONLY_COMMANDS), and _api-stopped, _close-idle-start, _lead-reads, _lead-starts, _next-reads, _record-incident and _restack-children (in bin/readonly/). Build it with them allowed by name: readonly_test.go lists those 14. It fails on any other read-only name with no Go entry, and it fails on a listed name once that name gains one, so the list only shrinks. frame-go-wire, which makes the frame read this set, requires the list to be empty.

**Done when:**
- (1) go test ./cmd/swarm/ passes, and the PR shows readOnly against READ_ONLY_COMMANDS at the base as an empty diff. (2) On a worktree copy without .git, the test goes red with a name added that has no entry, and with a fixture's name added; the PR quotes the FAIL lines. (3) gofmt and go vet ./... pass.
- isReadOnly is true for a name only in bin/readonly/, and false for bin/readonly/README.md and for a name in neither. The PR shows readOnly plus the folder's names against the base's READ_ONLY_COMMANDS after its glob as an empty diff. On a worktree copy without .git, the test goes red with a bin/readonly/ file whose name has no entry, and with the folder left unread; the PR quotes the FAIL lines.
