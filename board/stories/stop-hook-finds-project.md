---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: ["internal/leadsession/sessiondir.go:SessionDir", "internal/leadsession/leadsession.go:Project", "cmd/swarm/lead_stop.go:leadStopProject", "cmd/swarm/user_caught.go:project", "docs/reference-lead.md:The hook looks for the lead"]
estimate_lines: 120
---

# The lead's hooks work when its session started above the project

The Stop hook and the user-caught reminder look for the project from the folder Claude Code started the session in (`CLAUDE_PROJECT_DIR`), and use the shell's folder only when there is none.
A lead started in `~/Work` that then works in `~/Work/swarm-dev` is in no project by that rule, so both hooks leave at once and log nothing.

On this board that has been so since 2026-12-15: `events.tsv` has no `lead-stop` line from a real turn after that day, and `user-caught` has next to none.
On 2027-01-01 the installed 0.56.0 hook was run by hand with the same input twice. With `CLAUDE_PROJECT_DIR` at the parent folder it logged nothing. With it at the project it logged its verdict.

When the start folder is in no swarm project, look from the hook input's `cwd` as well. Keep the start folder first when it is in one, since the shell's folder moves.
Every refusal stays for both folders: an agent's session, a linked worktree and a plugin copy.
A parent folder can hold several projects, and a second session there is not the lead. So a project found from `cwd` counts only when its lead file names this session as the lead, by the rule `swarm.sh lead` uses.

**Done when:**

1. A test starts a session above the project, with the project as the hook's `cwd` and this session as its lead. The Stop hook gives and logs a verdict, and the reminder prints. It fails on today's code, and the PR shows that.
2. The same test with another session as the lead, and with no lead file, finds both hooks silent.
3. Tests show that an agent's session, a linked worktree and a plugin copy found from `cwd` are still refused, and that a start folder inside a project still wins over `cwd`.
4. `docs/reference-lead.md` states the new order.
