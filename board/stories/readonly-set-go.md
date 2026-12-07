---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [mainfix-switch, loop-exit]
needs: mainfix-switch: the `_fix-main` entry.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/readonly.go, cmd/swarm/readonly_test.go]
estimate_lines: 150
easy: true
---

# Go that nothing runs yet: the read-only command set, checked against the binary's table

Needs mainfix-switch: the `_fix-main` entry, one of the read-only names. Every other name is an entry from this epic's blocker epics. cmd/swarm/readonly.go: readOnly, the names bin/swarm.sh's READ_ONLY_COMMANDS holds at the base, sorted, one per line, and isReadOnly(name). cmd/swarm/readonly_test.go fails a name that is not an entry of the table, or is a fixture (docs/port/tests.tsv:71's go_check). It is one list, not a flag in each register call: the flag would edit about 100 entry files that other epics' stories write, and no new command lands in this stage. Nothing reads it until frame-events-go.

**Done when:**
- (1) go test ./cmd/swarm/ passes, and the PR shows readOnly against READ_ONLY_COMMANDS at the base as an empty diff. (2) On a worktree copy without .git, the test goes red with a name added that has no entry, and with a fixture's name added; the PR quotes the FAIL lines. (3) gofmt and go vet ./... pass.
