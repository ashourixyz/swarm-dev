---
kind: code
status: later
depends_on: [port-agent-starts]
touches: [internal/agentenv/restore.go, hooks/agent-state.sh:SWARM_RESUME, bin/lib/merge.sh:agent_project, tests/restore_wrapper_test.sh]
estimate_lines: 220
easy: false
---

# A restored agent starts through the binary, not python3

herdr stores a restored agent's command as `python3 -I <session>.py claude --resume ...`, so a restored agent still starts python3 after port-agent-starts. That epic keeps it on purpose, as the user decided on 2026-12-06: the stored command is behaviour, and a port changes none.

Make the restore wrapper a binary entry. herdr then stores a command that runs the swarm binary, and hooks/agent-state.sh's SWARM_RESUME and bin/lib/merge.sh's agent_project read the new form. A command stored in the old form still restores. The user starts this once port-agent-starts has landed.

**Done when:**
- A restored agent's stored command runs the binary and starts no python3. This is in tests/restore_wrapper_test.sh.
- An agent stored in the old python3 form still restores, and agent-state.sh and agent_project read both forms.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
