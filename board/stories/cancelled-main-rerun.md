---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/fixmain/clear.go:Clear.Run, internal/leadstart/fixrun.go:fixrunGone, docs/reference-lead.md:A red base head gets its fix-main story from a run of its own]
estimate_lines: 150
easy: false
---

# A cancelled or timed-out red main gets one rerun before it gets a fix-main story

**Scope:** Fixes [#3291](https://github.com/ashourixyz/swarm-dev/issues/3291).
- In `Clear.Run`, before `Write`, when every red check of the head is `(cancelled)` or `(timed_out)` with an Actions run URL, run `gh run rerun <id> --failed --repo <nwo>` for each such run at `run_attempt` 1, and end with a log line `rerun: <urls>; no fix-main story written`.
- A run already at attempt 2 or later, or a rerun GitHub refuses, goes on to `Write`, and the story's `note:` says why.
- `fixrunGone` counts a `rerun: ` last line as none, as it does `stale: `.
- Change `docs/reference-lead.md`'s fix-main run section in the same PR, one sentence per line.

**Done when:**
- A test over `Clear.Run` with a stub host: a head red on one `(timed_out)` Actions job at attempt 1 starts `gh run rerun <id> --failed`, writes no story, and its last line starts `rerun: `. Break the rerun call and it fails.
- The same head with the run at attempt 2 writes the story. A head red on a `(failure)` check writes the story with no rerun.
- A `fixrunGone` test: a log ending `rerun: ` leaves the run count as `stale: ` does.
