---
kind: code
status: blocked
epic: port-upgrade
port: true
depends_on: [readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr]
needs: none; the epics this one waits on (readers-exit, port-step-up, port-conduct, port-review-agent, port-lead-wait, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/upgradeflags/flags.go, internal/upgradeflags/path.go, internal/upgradeflags/upgradeflags_test.go, internal/upgradeflags/testdata/flags.json, internal/upgradeflags/testdata/path.json, scripts/test-map.tsv:internal/upgradeflags row]
estimate_lines: 200
easy: true
---

# Go that nothing runs yet: a pane's claude flags and a restarted agent's PATH, in internal/upgradeflags

Needs nothing. Go that nothing runs yet; upg-one-go takes both through its Deps, and upg-path-entry's `_upgrade-path` runs Path. New rules package internal/upgradeflags, rule for rule from bin/lib/lifecycle.sh. Flags (claude_flags): from herdr pane process-info's JSON on input, the folder of the pane's claude and its arguments. A claude is argv[0] named claude, or argv[1] a claude link or a path ending /@anthropic-ai/claude-code/cli.js under node. Its arguments are kept, less --session-id and --resume with their values. The folder is `its folder` when none is given. Its results are kept apart: found; none (no claude, bash's 1); a control character in an argument or the folder (3); unreadable input (4). Path (upgrade_path): over PATH and a <home> its caller passes (the binary resolves from the running copy, never from <home>), PATH with <home>/bin first, and every entry dropped that is empty or holds an executable swarm.sh beside ../.claude-plugin/plugin.json. The two file checks are funcs, so the package touches no file. Cases recorded from the bash and claude_flags' python3 into internal/upgradeflags/testdata/flags.json and path.json, so the tests outlive them. Its test-map row maps the package to tests/upgrade_test.sh, upgrade_detached_test.sh and upgrade_backlog_test.sh. On main, claude_flags is bin/lib/lifecycle.sh:2462-2482 and upgrade_path :2486-2491, both unchanged since the plan; upgrade_flags (:2333-2337) gives 4 for a process-info read that fails.

**Done when:**
- (1) Go tests over the recorded cases, each equal to the bash's output: claude by name; node with a claude link; node with cli.js; --resume and --session-id dropped with their values; a control character in an argument, and in the folder; bad JSON and a missing result; no claude; no cwd. Path keeps a shared folder with a lone swarm.sh, drops an old root's bin and a swarm-dev-pre cache root's bin, drops empty entries, and puts <home>/bin first. (2) On a worktree copy without .git, the cli.js case goes red with its suffix test removed, and the shared-folder case with the plugin.json test removed; the PR quotes the FAIL lines. (3) go test ./internal/layers/ passes.
