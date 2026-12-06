---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [workspaces-go, store-start-methods, lead-project-go, runner-calls-go, start-fixtures, readers-exit]
needs: workspaces-go: internal/workspaces and iface Workspaces. store-start-methods: internal/dirlock and Store.MakeDir. lead-project-go: internal/leadsession for lead_starts_pane. runner-calls-go: iface Panes. start-fixtures: the fifth-pane and lead-agents fixtures.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/nextpane/nextpane.go, internal/nextpane/lead_agents.go, internal/nextpane/nextpane_test.go, cmd/swarm/next_pane.go, bin/ported/_next-pane, bin/lib/agents.sh:next_pane, bin/lib/agents.sh:prune_dead_panes, bin/lib/agents.sh:lead_starts_pane, bin/lib/agents.sh:lead_agents_lock, bin/lib/agents.sh:lead_agents_workspace, bin/lib/agents.sh:lead_agents_lookup, bin/lib/agents.sh:workspace_dir, bin/lib/agents.sh:project_pane, docs/port/locks.tsv:agents-workspace rows, tests/diff_fixtures_next_pane.sh, tests/nopy_list.txt:next_pane_body line, tests/speed_list.txt:next_pane_body line, scripts/test-map.tsv:internal/nextpane row]
estimate_lines: 290
easy: false
---

# next_pane and the lead-agents workspace run in Go

Uses internal/workspaces (List, EpicWorkspace) and the Workspaces interface from workspaces-go, internal/dirlock and Store.MakeDir from store-start-methods, internal/leadsession from lead-project-go (lead_starts_pane is lead_caller in herdr), and the Panes interface from runner-calls-go. Rules package internal/nextpane: NextPane (bin/lib/agents.sh:317-376: PANE_WORKSPACE, else the lead-agents workspace for a lead start, else HERDR_WORKSPACE_ID; the tab with room, 2x2 split order, a tab recorded in another workspace has no room, the placeholder's close, rename or keep, every stderr line), PruneDeadPanes, and the lead-agents workspace (lead_agents_workspace, _lookup, workspace_dir, project_pane) under .swarm/lead/agents-workspace.lock, taken with dirlock (stale after a minute, given up after LEAD_AGENTS_LOCK_WAIT, 20 s). Entry `_next-pane <tab> <cwd> [name]` with PANE_WORKSPACE, the paths and PANES_PER_TAB passed as arguments by the bash wrapper, as _require-trusted takes its paths, so this story does not wait for frame-start-fields. Bash next_pane becomes one binary_run line, so start_agent, restart_resume and the `_pane` hook (bin/swarm.sh:925) run the one copy. lead_agents_lock's only caller is lead_agents_workspace (:259), and both move here, so no bash takes that lock after this PR: replace the bash take-site rows for agents-workspace.lock in docs/port/locks.tsv with the Go one, and test the Go lock alone (no both-ways test).

**Done when:**
- (1) tests/workspace_labels_test.sh passes. (2) tests/diff_run.sh is clean on start-fixtures' fifth-pane and lead-agents fixtures and on a body fixture tests/diff_fixtures_next_pane.sh (a stale record in another workspace, a dead pane pruned, a lead start outside the project with its placeholder kept, a lock held past a minute cleared); tests/nopy_test.sh passes with `next_pane_body python3 awk sed perl`, and tests/speed_list.txt names next_pane_body. (3) On a worktree copy without .git, the fixture differs with the 3rd pane splitting the second pane, and with the stale lock not cleared; the PR quotes both.
