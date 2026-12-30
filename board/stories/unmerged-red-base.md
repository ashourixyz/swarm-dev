---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [cmd/swarm/lead_lines.go:unmerged, internal/prqueue:unmerged, docs/reference-lead.md:unmerged]
estimate_lines: 120
---

# Give no unmerged: line for a PR whose base is closed to merges

On 2026-12-30 `swarm.sh wait --lead` woke the lead with `unmerged: ... exit: swarm.sh merge ...` for all six waiting PRs while main was red. `swarm.sh merge` refuses each of those, so every wake was for nothing.

**Scope:** the lead queue leaves out an `unmerged:` line while `swarm.sh merge` would refuse the PR because its base is red or a fix-main story for that base is open. The line comes back once merges into the base are allowed again. `swarm.sh stalls` prints an `unmerged:` line of its own (internal/stalls): apply the rule there only if it needs no new GitHub read.

**Done when:** a test shows no line while the base is red, none while the fix-main story is open, and the line once neither holds. It goes red without the change.
