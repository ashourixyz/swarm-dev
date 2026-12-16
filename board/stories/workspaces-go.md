---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/workspaces.go, internal/adapter/herdr/workspaces.go, internal/adapter/herdr/workspaces_test.go, internal/workspaces/workspaces.go, internal/workspaces/workspaces_test.go, cmd/swarm/workspaces.go, bin/ported/_herdr-workspaces, bin/ported/_project-label, bin/ported/_epic-workspace, bin/ported/_path-hash, bin/lib/build.sh:herdr_workspaces, bin/lib/build.sh:project_label, bin/lib/build.sh:epic_workspace, bin/lib/build.sh:path_hash, docs/port/sites.tsv:herdr_workspaces row, docs/port/swarm-names.tsv:SWARM_WS row, docs/port/swarm-names.tsv:SWARM_PANES row, tests/diff_fixtures_workspaces.sh, tests/nopy_list.txt:workspaces_body line, scripts/test-map.tsv:internal/workspaces row]
estimate_lines: 300
easy: false
---

# herdr_workspaces, project_label, epic_workspace and path_hash run in Go

No deps in this epic. They sit in bin/lib/build.sh:2746-2773 (port-conduct's range), but next_pane needs them first. New file internal/iface/workspaces.go: interface Workspaces (WorkspaceList, PaneList, WorkspaceCreate, each with a bound), implemented on herdr.Runner in internal/adapter/herdr/workspaces.go, each herdr start under context.WithTimeout. AgentRunner is not edited (start-agent-go embeds it). Rules package internal/workspaces: List (herdr_workspaces' Python: a pane in <project>-wt/<slug> is the project's, one in another -wt/ is skipped, <others>), ProjectLabel, EpicWorkspace (the four labels in order, then create) and PathHash (POSIX cksum of the path, mod 2^24, 6 hex). Entries `_herdr-workspaces`, `_project-label`, `_epic-workspace <label>`, `_path-hash` in cmd/swarm/workspaces.go, with markers; the four bash functions become one binary_run line each, so start_conductor, lead_label, conductor_name, swarms and lead_agents_lookup run the one copy (P3). The project dir and WORKSPACE_SEP come as arguments from the bash wrapper, as _require-trusted takes its paths. Delete herdr_workspaces' sites.tsv row. This story owns the SWARM_WS and SWARM_PANES rows in docs/port/swarm-names.tsv: herdr_workspaces' Python was build.sh's only use of SWARM_WS (:2746-2773, :2746-2773), so that row drops build.sh; SWARM_PANES drops build.sh only if no other build.sh line names it. Neither row is deleted, since agents.sh, board.sh and lifecycle.sh still name them (lifecycle.sh:1130, :6785). Body fixture tests/diff_fixtures_workspaces.sh; tests/nopy_list.txt gains `workspaces_body python3 awk sed perl`.

**Done when:**
- (1) Go tests match the bash's output recorded as testdata: two projects named app (hash suffix), an older bare label with another project's pane, a pane with no cwd, a placeholder-only workspace, and PathHash for three paths. (2) tests/swarms_test.sh and tests/workspace_labels_test.sh pass; tests/diff_run.sh is clean on fx_workspaces_body; tests/nopy_test.sh and tests/port_swarm_names_test.sh pass. (3) On a worktree copy without .git, the Go test goes red with the other-repo worktree skip dropped and with PathHash using crc32.ChecksumIEEE; the PR quotes the FAIL lines.
