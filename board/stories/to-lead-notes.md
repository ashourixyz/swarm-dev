---
kind: code
status: ready
fix: true
touches: [internal/leadagents/queue.go:Queue, internal/leadagents/queue_test.go:to-lead, cmd/swarm/lead_queue.go:to-lead, bin/lib/build.sh:conduct_brief, tests/epic_briefs_test.sh:to-lead]
estimate_lines: 200
---

# Print a conductor's note to the lead in wait --lead

Fixes https://github.com/ashourixyz/swarm-dev/issues/2033. Brought into v0.48.0 by the user on 2026-12-14, ahead of after-ports' conductor note (board/epics/after-ports.md:22), which then only needs to keep this working.

A conductor that cannot reach the lead writes `.swarm/inbox/to-lead-<epic>-<topic>.md`. Nothing reads it: no code names `to-lead`, and `swarm.sh tell lead` is refused (bin/lib/agents.sh:2418-2419, and tell_gone at :2348). 45 such notes piled up in a week, one naming a refused build that then waited an hour.

1. Add a `ToLead` producer to `QueueDeps` and the producer list in `leadagents.Queue` (internal/leadagents/queue.go:74, :120). Wire it in cmd/swarm/lead_queue.go the way `reported()` is wired (:86, :411-416): glob `.swarm/inbox/to-lead-*.md` and give one line per file, `note: <file>: <its first non-empty line>, exit: read it, then delete it`. A file gives its line once, as every queue item does, and again only after it changed.
2. One sentence in the conductor's brief (`conduct_brief`, bin/lib/build.sh:2308-2360, near :2389): to reach the lead between reports, write `.swarm/inbox/to-lead-<epic>-<topic>.md`, which `wait --lead` prints. This is the one-sentence brief change AGENTS.md allows in place.

**Done when:**
- A queue_test.go case: two to-lead files give two `note:` lines, each with its file and first line. Falsified by removing the producer from the list: the case goes red.
- A case: a file already reported gives no second line until its content changes.
- tests/epic_briefs_test.sh checks the brief names `.swarm/inbox/to-lead-` and `wait --lead`.
- docs/reference-lead.md lists the `note:` line in its own item at its sorted place, one sentence per line.
