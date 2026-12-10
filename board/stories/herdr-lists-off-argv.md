---
kind: code
status: ready
fix: true
depends_on: []
touches: [bin/lib/lifecycle.sh:tidy_panes, cmd/swarm/tidy_panes.go, bin/lib/merge.sh:status agents, cmd/swarm/status_agents.go, bin/lib/build.sh:herdr_workspaces, bin/lib/agents.sh:swarms]
estimate_lines: 200
easy: false
---

# herdr's lists reach the binary and python on stdin or a file, never as one argument or variable

A user on 0.42.0 (32-core Linux, 54 conductors) reported that once herdr's pane list passed 131,072 bytes (197,000 on their board), every command that carries it died with "Argument list too long", tidy included, the one that would shrink it. Linux caps one argument or environment string at 131,072 bytes (MAX_ARG_STRLEN). On main these sites pass a whole herdr list as one string:
- bin/lib/lifecycle.sh:2265, tidy passes the agent and pane JSON as arguments, read by cmd/swarm/tidy_panes.go:84;
- bin/lib/merge.sh:4968-4969, status passes them as arguments, and SWARM_WORKSPACES, SWARM_TABS and SWARM_SESSIONS as variables;
- bin/lib/agents.sh:3168, swarms passes SWARM_WS, SWARM_PANES and SWARM_AGENTS as variables to python3;
- bin/lib/build.sh:2675, herdr_workspaces passes SWARM_WS and SWARM_PANES, and it runs on every non-`_` command (lead_rename, bin/lib/lifecycle.sh:3076), conduct and agent starts.

Pass each list on stdin or as a path to a temp file under the run's TMPDIR, and have the Go entries and python read it from there. The SWARM_PANES sites that carry only pane ids stay as they are.

**Done when:**
- With a stubbed herdr whose pane list is 300,000 bytes, `tidy`, `status`, `swarms` and a command that runs lead_rename all finish, on Linux.
- No site above passes a herdr list as an argument or variable (each reads stdin or a file).
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
