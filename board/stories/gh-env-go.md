---
kind: code
status: ready
epic: port-frame
port: true
depends_on: []
touches: [internal/ghenv/ghenv.go, internal/ghenv/ghenv_test.go, cmd/swarm/main.go:gh shim env, bin/swarm.sh:gh shim block, tests/diff_fixtures_gh_env.sh, docs/port/swarm-names.tsv:SWARM_GH_LOG row, docs/port/swarm-names.tsv:SWARM_GH_VIA row, docs/port/swarm-names.tsv:SWARM_WORKFLOW_CACHE row, scripts/test-map.tsv:internal/ghenv row, tests/diff_run_test.sh:extra gh call case, tests/diff_allow_test.sh:extra gh call case, tests/diff_fixtures_agent_body.sh:gh shim variables, tests/diff_fixtures_clean_env.sh:gh shim variables, tests/env_allowlist_test.sh:own names comment, tests/nopy_list.txt:date dropped lines]
estimate_lines: 160
easy: true
---

# The binary puts the gh shim first on PATH and sets the gh log and via for its children

Needs no story. Rules package internal/ghenv, from bin/swarm.sh:308-327: given the home, the project, the command and the environment, it gives PATH with <home>/bin/gh-shim first and any other copy of it dropped, SWARM_GH_LOG=<project>/.swarm/gh-calls.tsv, and SWARM_GH_VIA kept when set, else `swarm.sh <command with every character outside a-z and - dropped>`. main.go sets the three with os.Setenv from the frame's home and project before the entry runs, so every gh, agent and nested swarm.sh it starts gets them. It sets them only when the frame has a project: bash sets them after find_project, so version, update and the hooks' direct `_` runs got none, and still get none. bash's export and PATH lines go. NESTED_CALL's line stays for lead_rename until frame-label-wire. No bash run before the exec calls gh: binary_ensure's download already drops the shim (binary_gh_path). The docs/port/swarm-names.tsv rows are a list file, so no story need come first.

Re-read (2026-12-24, reread-port-frame, main dba9f730f): the block also exports SWARM_WORKFLOW_CACHE now (#2090, bin/swarm.sh:318-321). A value already set is kept, an empty one included; otherwise it is <project>/.swarm/workflow-cache. internal/merge/wfcache.go reads it (:29) for the CI gate's workflow-file cache, and every test sets it empty (tests/test_helpers.sh). No other story moves it, and frame-go-wire deletes the frame, so ghenv gives it with the other three, set only with a project, and bash's export goes.

**Done when:**
- (1) bin/swarm.sh sets neither SWARM_GH_LOG, SWARM_GH_VIA nor PATH. (2) tests/gh_calls_test.sh and tests/env_allowlist_test.sh pass, and tests/diff_run.sh --base <base> HEAD is clean on a new fx_gh_env. It prints what a gh stub sees (PATH's first entry, SWARM_GH_LOG, SWARM_GH_VIA) for a command that calls gh, with SWARM_GH_VIA unset and set, and for a needsFrame-false entry with no project. (3) Go tests for each rule. On a worktree copy without .git, fx_gh_env differs with the shim appended to PATH rather than put first, with an inherited via replaced, and with the log set for a run with no project; the PR quotes the FAIL lines. (4) go test ./... and tests/port_swarm_names_test.sh pass.
- bin/swarm.sh exports no SWARM_WORKFLOW_CACHE. fx_gh_env also prints the SWARM_WORKFLOW_CACHE a gh stub sees, with it unset, set empty and set. On a worktree copy without .git it differs with an empty value replaced by the default; the PR quotes the diff lines.
