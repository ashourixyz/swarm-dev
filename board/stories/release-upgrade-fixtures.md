---
kind: code
status: blocked
epic: port-release
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_release_upgrade.sh]
estimate_lines: 290
easy: false
---

# The differential run covers the release's plugin update and its move of the running agents, on the bash

Needs no story. Tests only, on the bash. New tests/diff_fixtures_release_upgrade.sh, each fixture the same `swarm.sh merge --release [--upgrade] <url>` on both trees, in the own repo, on a release the stubs confirm at once (tag on the merge commit, a published release with every file, prerelease at the tag), with a claude stub and an FX_HERDR stub. Every fixture that can reach a claude call first checks that `command -v claude` names the fixture's stub, and fails closed (exits non-zero before swarm.sh runs) when it does not, so a stub left off PATH never runs a real claude plugin update. release_upgrade (bin/lib/merge.sh:3409-3472): the tree is a checkout, so plugin_installed reads CLAUDE_CONFIG_DIR's installed_plugins.json: no install recorded (the unnamed warning), two recorded; claude's marketplace update failing (no agent moved); the plugin update leaving no new copy; a new copy, a stub bin/swarm.sh under plugins/cache/<marketplace>/swarm-dev/<version>/ that logs its PATH and SWARM_PROJECT and prints a line; no --upgrade with stdin not a terminal (`upgrade not run:` with the shell-quoted commands, a project path with a space among them); --upgrade over projects whose upgrade ends 0, exits 3 (failed), sleeps past SWARM_UPGRADE_START_WAIT (the 142 line) and prints `already runs here`; the restart line naming the other projects. agent_projects (:3616-3647): herdr's list naming an agent whose resume wrapper sets SWARM_PROJECT in single quotes with an escaped quote, one in double quotes with a backslash, one with an \x escape cut short between two good agents (the read stops there: the earlier projects count, the later agents do not), one by cwd in a project's subdir, one by cwd in no project, a duplicate, and a session id with a dot; herdr's list failing (the warning, this project alone). release_path (:3489-3496): the PATH the new copy sees has its bin first and no plugin bin/ or gh-shim dir.

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` runs every new fixture and is clean, on the bash.
- On a worktree copy without .git, each break shows a difference, and the PR quotes the lines: agent_projects keeping a double-quoted value's escapes raw; release_path keeping a gh-shim dir; release_upgrade reading the 142 exit as a failure.
- With claude's stub taken off PATH, a fixture exits non-zero before swarm.sh runs; the PR quotes it. scripts/select-tests.sh --run passes.
