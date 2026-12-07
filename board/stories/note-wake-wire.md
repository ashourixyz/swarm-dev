---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [note-path-go, tells-files-go, tell-arms, bridge-starts, agent-field-go, readers-exit, port-agent-starts]
needs: note-path-go: internal/notes' Run and Now. tells-files-go: Lock. tell-arms: the `_upgrade-state` and `_conduct-epic` arms. bridge-starts: the extra-variables and bounded forms. agent-field-go: Field.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/note_wake.go, cmd/swarm/note_wake_test.go, scripts/test-map.tsv:cmd/swarm/note_wake row]
estimate_lines: 140
easy: false
---

# Go that nothing runs yet: the note's later wake entry, wired

Needs internal/notes' Run and Now (note-path-go), tells-files-go's Lock, tell-arms' `_upgrade-state` and `_conduct-epic` arms, bridge-starts' extra-variables and bounded forms, and agent-field-go's Field. cmd/swarm/note_wake.go adds `_note-wake [--herdr-wait <secs>] <name> <base> <token>`, with no marker yet. It runs what note_wake_later's background subshell runs (agents.sh:2137-2142), through notes' Run: sleep Left, once more if no wake is due, find the pane that holds <name> then, run Now on it, and remove <base>.later only while it holds <token>. Its sleeps go through internal/clock. With --herdr-wait, `_upgrade-state` gets the list the Go read under that bound as UPGRADE_HERDR and runs under the bounded form at it, as in tell-wire. It writes no outcome: the detached start drops its output.

**Done when:**
- (1) cmd/swarm Go tests over the real store adapter in a temp dir, SWARM_NOTE_WAKE_SECS=1 and a stub herdr: the wake goes to the pane that holds the name at the end, not the one at the start; none goes once the inbox is read; .later is kept when it holds another token and removed when it holds this one; with --herdr-wait 1, a hung list cuts it at 1 s. (2) On a worktree copy without .git, they go red with the first pane used and with .later removed whatever its token; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/select-tests.sh --run passes; scripts/test-map.tsv maps cmd/swarm/note_wake.go.
