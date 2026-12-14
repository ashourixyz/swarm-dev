---
kind: code
status: ready
fix: true
touches: [internal/stalls/stalls.go:unread notes, internal/stalls/stalls_test.go:unread notes, internal/touchesrows/idle.go:ready with no build]
estimate_lines: 220
---

# Flag a conductor that has not read a note for an hour, and stop offering another note

Fixes https://github.com/ashourixyz/swarm-dev/issues/2086.

A conductor that shows `working` on its own background waits reads its inbox only between turns. The lead sent one three notes over two hours asking it to start a ready story, and it read none. All that time `next` and `stalls` kept printing `idle: <slug> is ready with no build, exit: swarm.sh tell <conductor> note <file>` (internal/touchesrows/idle.go:505, internal/stalls/stalls.go:420), an exit the lead had already run.

`swarm.sh tell <conductor> note` appends to `.swarm/inbox/<conductor>.md`, and the conductor moves it to `.reading.md` when it reads it. A note still in `<conductor>.md` past an hour is unread.

1. `swarm.sh stalls` prints `unread-note: <conductor> (note <age> old, not read), exit: swarm.sh close <conductor>, then swarm.sh conduct <epic>` for each conductor whose inbox file is older than 60 minutes (a constant, not a setting). The exit is the restart the swarm command's restart rule gives a conductor, which already says to save the inbox first.
2. While that line stands, the `idle: <slug> is ready with no build` line for a story of that conductor's epic gives the same restart exit in place of another `tell ... note`.

New logic goes in Go, as AGENTS.md's port rule says. Leave the conductor's own inbox timer to a later story: this one only reports.

**Done when:**
- A stalls_test.go case: an inbox file 61 minutes old gives the `unread-note:` line with its conductor and age; one 59 minutes old gives none; a `.reading.md` with no `<conductor>.md` gives none. Falsified by removing the check: the first case goes red.
- A case for item 2: with an unread note over the hour, the story's `idle: ... is ready with no build` line ends with the restart exit, not a `tell` exit.
- docs/reference-lead.md lists the `unread-note:` line in its own item, at its sorted place, one sentence per line.
