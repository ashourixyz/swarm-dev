---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: ["internal/conduct/start.go:oldInbox and handOver", "internal/conduct/start_test.go:the old inbox"]
estimate_lines: 60
easy: true
---

# A note told while a conductor starts is not lost

`oldInbox` in `internal/conduct/start.go` reads the inbox an earlier conductor left, gives its notes to the lead, then removes the file.
`swarm.sh tell` appends with no lock, so a note that lands between the read and the remove goes with the file. The comment on `handOver` says so.

Rename the file to a name of its own first, then read, hand over and remove that one. A note told after the rename makes a new inbox file, which the new conductor reads.
When the hand-over fails, its notes must still be found: put them back where the warning says they are, without losing a note that came meanwhile.

**Done when:**

1. A test appends a note at the moment between the read and the remove, and the note is in the new conductor's inbox. It fails on today's code.
2. A test for a hand-over that fails: the old notes and one told meanwhile are both still in the inbox, and the warning prints.
3. The comment on `handOver` no longer names the gap.
