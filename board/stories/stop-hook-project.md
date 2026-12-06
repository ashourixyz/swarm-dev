---
kind: code
status: ready
fix: true
touches: [hooks/lead-stop.sh:project, hooks/lead-session.sh:project, tests/lead_stop_test.sh:plugin copy]
estimate_lines: 120
easy: false
---

# The lead's Stop hook reads the session's project, never the folder the shell happens to be in

hooks/lead-stop.sh works out the project from `${cwd:-${PWD}}` (hooks/lead-stop.sh:55). When the lead's shell sat in the plugin cache or the marketplace clone to read docs, the hook ran `next` there and told the lead to conduct swarm-dev's own epics and stories. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

Use the project the session started in: the hook input's session folder, or the lead's recorded project (`.swarm/lead/`), before the shell's folder. Inside a plugin copy (a path under `plugins/cache/` or `plugins/marketplaces/`) with no session project, the hook allows the stop and runs no `next`.

**Done when:**
- With the shell in a plugin copy and the session started in a project, the hook reads that project's `next`. This is in tests/lead_stop_test.sh.
- With the shell in a plugin copy and no session project, the hook allows the stop and runs nothing.
- A lead in its own project works as today.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
