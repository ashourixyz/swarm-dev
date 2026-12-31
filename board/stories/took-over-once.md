---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [cmd/swarm/next_took_over.go, docs/reference-lead.md:took-over, docs/running.md:took-over, commands/swarm.md:took-over]
estimate_lines: 90
easy: true
---

# next says once that an older session is still open

**Scope:**

`next` prints its `took-over:` line on every run while the old session's process lives. On 2026-12-31 it came at every check for 17 hours, with nothing for anyone to do.

- Print the line once for each takeover: keep the takeover's time and old pid in a file under `.swarm/lead/`, and print nothing when they match. A new takeover prints again. A file that cannot be read or written prints the line, as now.
- End the line with `; it no longer leads, and closing it is yours when you like`, in place of `it ends itself at its next /swarm-dev:swarm`.
- Update the three docs that quote it.

**Done when:**
- A test: two runs after one takeover print one line; a second takeover prints another; an unwritable file prints it each time.
- Break the match and the test goes red.
