---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [cmd/swarm/lead_cmd.go, cmd/swarm/lead_cmd_test.go, internal/leadfile/leadfile.go:EnvKind, docs/reference-lead.md:The lead file, commands/swarm.md:superseded line]
estimate_lines: 90
---

# A background copy of a session never takes the lead

**Scope:**

When the user exits the lead's session and keeps its tasks in the background, Claude Code leaves a background copy: a new session id in a process of its own. The copy's own loop timer then runs `swarm.sh lead`. A claim by any new session takes the lead, so the user's real session, resumed under its old id, is superseded, and the board stops until the user types `swarm.sh lead --take-back`. `.swarm/events.tsv` on the lead's Mac has seven of these from 2026-12-20 to 2026-12-31, each a few minutes after a restart; one held the board for six hours.

- `swarm.sh lead` in a background session claims nothing when another session is the lead. It writes no row and no event, prints one line that starts `superseded:`, and exits 0, so commands/swarm.md's first step ends that session's loop as it does now. The line says that a background session takes no lead from session <id>, and that the user can type `swarm.sh lead --take-back` there if it should lead.
- What marks one: its process has `CLAUDE_CODE_SESSION_KIND=bg` in its environment (seen on Claude Code 2.1.358; the resumed session has no such variable). Read it through leadCmdDeps.getenv.
- Check first that a command the session runs gets that variable too: look for it in Claude Code's docs or its binary. If it does not, use the command line of `CLAUDE_PID` or its parent instead (`claude bg-spare --bg-spare ...` under `claude bg-pty-host --bg-pty-host ...`), from the ps read the entry makes already, and say so in the PR.
- What stays: a background session claims when no lead is recorded; the lead that is itself in the background stays the lead, by its id or its process; `--take-back` works from one; every session that is not in the background claims as before.
- Not in scope: `next`, `merge` and the other commands in a background copy whose claim was refused. The loop stops at its first step.

**Done when:**
- Tests in cmd/swarm/lead_cmd_test.go: a background session with another session as lead is refused, with the line above, the lead file byte for byte as it was and no event; with no lead it takes it; as the lead already, by id and by process, it stays the lead; its take-back works; the same claim without the mark takes over.
- Each has a break that turns it red, listed in the PR.
- docs/reference-lead.md's lead file section says it, and commands/swarm.md's step covers the new line.
