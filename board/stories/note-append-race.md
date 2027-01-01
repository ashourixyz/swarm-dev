---
kind: code
status: ready
fix: true
depends_on: []
touches: ["internal/notes/notes.go:Note", "internal/adapter/store/store.go:AppendLine", "docs/reference-building.md:a conductor's inbox"]
estimate_lines: 130
---

# A note to a conductor is not lost when its inbox moves mid-write

`swarm.sh tell <conductor> note <file>` opens the conductor's inbox, then writes to it.
The conductor reads its inbox by renaming it to `.reading.md`, reading that and deleting it, and a starting conductor renames the old one too (#3401).
When a rename and the read both land between tell's open and its write, the note goes into a file nobody reads again, and tell still prints `noted`.
#3401's body names this gap.

The conductor's rename is a plain `mv` from its brief, so a lock in tell alone would not close it.
One way that needs no lock: after the write, compare the file just written with the one at the inbox's path (`os.SameFile`). When they differ, the inbox moved and the note may have been missed, so write it again to the inbox there now.
At worst the conductor reads a note twice, which is harmless; it never misses one. Use something simpler if you find it, and bound any repeat.

Only the note's write needs this. Leave `AppendLine`'s other callers as they are.

**Done when:**

1. A test moves, reads and deletes the inbox between the open and the write. The note is then in the new inbox. It fails on today's code, and the PR shows that.
2. A test shows a note with no move in between is written once.
3. A failed write still makes tell fail and say so; it never prints `noted`.
4. The docs say that a note may arrive twice, and that it is not lost.
