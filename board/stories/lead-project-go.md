---
kind: code
status: blocked
epic: port-agent-starts
risk: high
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadsession/leadsession.go, internal/leadsession/leadsession_test.go, cmd/swarm/lead_project.go, bin/ported/_lead-project, hooks/lead-session.sh, tests/lead_stop_test.sh:no binary check, tests/user_caught_reminder_test.sh:no binary check, scripts/test-map.tsv:internal/leadsession row]
estimate_lines: 250
easy: false
---

# lead_project runs in Go, and hooks/lead-session.sh runs the binary for it

No deps in this epic. hooks/ is protected: the user merges it. Port lead_project (hooks/lead-session.sh:11-23) to a rules package internal/leadsession over iface.Repo (git rev-parse --path-format=absolute --git-dir --git-common-dir, with a bound) and iface.Store (RealPath, IsFile): no agent or gh caller set, not in a linked worktree, the project setting else the nearest folder at or above <dir> with .claude/swarm/config. Entry `_lead-project <dir> <agent> <gh-caller> <project>` in cmd/swarm/lead_project.go with no frame (entry.needsFrame false, cmd/swarm/frame.go:114-116), marker bin/ported/_lead-project. hooks/lead-session.sh's lead_project becomes a wrapper that finds the binary with binary_find (bin/lib/binary.sh:41, never a fetch or build) and passes the values of SWARM_AGENT, SWARM_GH_CALLER and SWARM_PROJECT as arguments, so the Go names none of them and their docs/port/swarm-names.tsv rows stay as they are (the hook still names them). With no binary it fails, so lead-stop allows the stop and the reminder says nothing. It works sourced from bin/lib/lifecycle.sh:2903 and from the two hooks, with and without swarm.sh's libs. lead_rename's `SWARM_PROJECT="" lead_project` reaches the entry with it empty. lead_rename runs before every command (bin/swarm.sh:831), so check the speed job's rows. port-hooks and port-frame keep the wrapper until port-frame deletes it (board/epics/port-hooks.md:23). risk high: protected hooks/, and lead-stop fails open with no binary.

**Done when:**
- (1) tests/lead_stop_test.sh and tests/user_caught_reminder_test.sh pass, and tests/diff_run.sh is clean on fx_hook_caught_lead, fx_hook_caught_agent, fx_hook_stop_step and fx_hook_stop_none. (2) A new check in tests/lead_stop_test.sh: with no binary found, the stop is allowed; and one in tests/user_caught_reminder_test.sh: with no binary found, the reminder prints nothing. (3) On a worktree copy without .git, the Go test goes red when a linked worktree counts as the lead and when the gh caller is ignored, and the hook checks go red when the wrapper fetches a binary; the PR quotes the FAIL lines. (4) tests/port_swarm_names_test.sh passes unchanged, and the speed job is within bounds.
