---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [agent-field-go, session-sites-binary, start-fixtures, readers-exit]
needs: agent-field-go: internal/agentnames Field and OwnPanes. session-sites-binary: SessionState. start-fixtures: the held-name fixtures.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/names.go, internal/adapter/herdr/names.go, internal/adapter/herdr/names_test.go, internal/agentnames/free.go, internal/agentnames/free_test.go, cmd/swarm/free_name.go, bin/ported/_free-agent-name, bin/ported/_retire-agent, bin/ported/_read-state, bin/lib/agents.sh:free_agent_name, bin/lib/agents.sh:read_state, bin/lib/agents.sh:retire_agent, docs/reference-logs.md:retire_agent line, tests/diff_fixtures_retire.sh, tests/nopy_list.txt:retire_body line]
estimate_lines: 300
easy: false
---

# free_agent_name, read_state and retire_agent run in Go

Uses agent-field-go's internal/agentnames Field and OwnPanes, and session-sites-binary's SessionState. New file internal/iface/names.go: interface Names (RenameAgent, bounded), on herdr.Runner in internal/adapter/herdr/names.go. internal/agentnames gains ReadState (read_state, bin/lib/agents.sh:913, with waiting_for), FreeName (free_agent_name, :2928: free, retired when finished, every refusal text as today) and Retire (retire_agent, :3148: the <name>-done suffix free in any project, the rename by pane, the tab record's name rewritten in that pane's record only, RETIRED_LOG, the pane record moved). Entries `_free-agent-name <state-dir> <pane-dir> <name>`, `_retire-agent ...` and `_read-state ...`, with markers; the bash functions become binary_run lines, so start_agent, review_agent, start_conductor, the fallback reviewer, close and board.sh's callers run the one copy. Fix docs/reference-logs.md:86 (retire_agent). Deletes retire_agent's awk (P13).

**Done when:**
- (1) tests/close_test.sh, tests/conductor_close_test.sh and tests/fallback_reviewer_test.sh pass. (2) tests/diff_run.sh is clean on start-fixtures' held-name fixtures and on a body fixture tests/diff_fixtures_retire.sh (a -done and a -done2 already taken, a codex brief in the state dir, a holder in another project); tests/nopy_test.sh passes with `retire_body python3 awk sed perl`. (3) On a worktree copy without .git, the fixture differs with the rename by name and with the brief rewritten; the PR quotes both.
