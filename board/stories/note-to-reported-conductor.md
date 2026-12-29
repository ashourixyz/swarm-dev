---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/notes/notes.go:Note, internal/notes/wake.go, internal/notes/notes_test.go, cmd/swarm/tell.go:note, cmd/swarm/tell_test.go, docs/reference-lead.md:tell note]
estimate_lines: 60
easy: true
---

# A note to a conductor that has reported is refused, not lost

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/3095. The PR body has `Fixes #3095`, so the merge closes it.

`swarm.sh tell` already refuses a conductor that is gone. But one that has written its report and still has its pane gets `noted`, no prompt (internal/notes/wake.go), and the next `conduct` deletes its inbox with the note in it. Refuse such a note before it is written, exit non-zero, and name the exit: read the report, close the conductor, then `swarm.sh conduct <epic>` or `conduct --backlog`.

First check that a new conductor's start always removes the old report. If it can leave one, a report older than the running conductor must not count.

**Done when:**
- A note to a reported conductor exits non-zero, names the exit and leaves no file; a live one takes the note as before; a stale report from an earlier conductor refuses nothing. A test for each.
- `TestAReportOrAFreshUpgradeSendsNone` is changed for the report half only, and the PR says why.
