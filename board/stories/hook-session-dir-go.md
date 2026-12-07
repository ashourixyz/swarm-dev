---
kind: code
status: blocked
epic: port-hooks
risk: high
port: true
depends_on: [lead-project-go, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: lead-project-go: internal/leadsession, which this adds sessiondir.go to, and hooks/lead-session.sh as its wrapper form (it touches the whole file).; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadsession/sessiondir.go, internal/leadsession/sessiondir_test.go, cmd/swarm/session_dir.go, bin/ported/_session-dir, hooks/lead-session.sh:session_dir, scripts/test-map.tsv:cmd/swarm/session_dir row]
estimate_lines: 180
easy: false
---

# session_dir runs in Go, and hooks/lead-session.sh runs the binary for it

Needs lead-project-go: internal/leadsession, which this adds a file to, and its wrapper form of hooks/lead-session.sh, the same file. risk high, as lead-project-go is (critic): hooks/ is protected and the user merges this PR, and a wrong folder makes lead-stop and the reminder miss the lead. lead-project-go ports lead_project but not session_dir (hooks/lead-session.sh:31-39), which both hooks call first. Its fallback folder is the hook input's cwd, which only the Go reads once the hooks switch, so a wrapper cannot call bash session_dir before the binary. Port it to internal/leadsession/sessiondir.go over iface.Store (RealPath): CLAUDE_PROJECT_DIR when it names a folder, else the cwd given; its physical path; refused under <config dir>/plugins/cache/ or plugins/marketplaces/, the config dir CLAUDE_CONFIG_DIR else <home>/.claude, compared physically. Entry `_session-dir <cwd> <project-dir> <config-dir> <home>` in cmd/swarm/session_dir.go with no frame (needsFrame false), marker bin/ported/_session-dir. bash session_dir becomes a wrapper that finds the binary with binary_find (never a fetch or build) and passes the values, so the Go names none of those variables. With no binary it fails, so lead-stop allows the stop and the reminder prints nothing, as lead_project already does then. This keeps one copy (P3) while either hook is still bash. hook-reminder-switch and hook-stop-switch call SessionDir in-process, and hook-session-dir-drop deletes this wrapper and entry once neither hook calls them.

**Done when:**
- (1) tests/lead_stop_test.sh and tests/user_caught_reminder_test.sh pass, and tests/diff_run.sh --base <base> HEAD is clean on fx_hook_caught_lead, fx_hook_caught_agent, fx_hook_stop_step and fx_hook_stop_none. (2) Go tests, each want as the bash gave it: CLAUDE_PROJECT_DIR set and a folder, set and missing, unset; a session folder under plugins/cache and under plugins/marketplaces, and one reached through a symlink; CLAUDE_CONFIG_DIR set and unset. (3) On a worktree copy without .git, the Go test goes red with the marketplaces refusal dropped and with the folder compared without resolving it; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
