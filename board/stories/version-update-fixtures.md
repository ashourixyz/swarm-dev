---
kind: code
status: blocked
epic: port-release
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/version_ref_test.sh:served-version checks, tests/diff_fixtures_plugin_cmds.sh, tests/speed_list.txt:version_newer and update_checkout lines]
estimate_lines: 270
easy: false
---

# The version checks stop needing a curl stub, and the differential run covers version and update from outside any project, on the bash

Needs no story. Tests only, on the bash. (1) tests/version_ref_test.sh: the served-version checks (99.0.0 gives the WARNING and the `  swarm.sh update` line; the copy's own version gives neither) and a new failed lookup (a missing file: the version line alone, exit 0) run with SWARM_LATEST_URL set to a file:// URL of a served plugin.json, never through the curl stub, so they hold once curl is gone. The checks of which ref each copy reads (prerelease for swarm-dev-pre, stable for swarm-dev and the checkout, the override) stay on the curl stub here: no outside check can see the default https URL offline, so plugin-install-go records that rule from the bash as Go testdata and version-switch drops these checks. (2) New tests/diff_fixtures_plugin_cmds.sh, each fixture run with FX_CWD in a folder that is no project and SWARM_PROJECT unset: fx_version_newer, fx_version_same, fx_version_offline, fx_version_four_fields (served `<the copy's version>.1`: the WARNING, as Python's tuple compare counts a fourth field, bin/swarm.sh:280) and fx_version_short (served `<major>.<minor>` of the copy's version: no WARNING), all on file:// URLs; update from the tree under test, a checkout, so plugin_installed reads CLAUDE_CONFIG_DIR's installed_plugins.json, with a claude stub that logs its calls and whose plugin update writes an installed_plugins.json naming a stub new copy: fx_update_checkout (one swarm-dev@swarm-dev-pre user install; the new copy's swarm.sh logs `version` and prints a line), fx_update_none, fx_update_two, fx_update_project_scope (the new record holds one user and one project entry for the ID), fx_update_no_copy (no bin/swarm.sh at installPath), fx_update_copy_fails (the new copy exits 3), fx_update_claude_fails (the marketplace update exits 4: update ends 4, as set -e has it). Every fixture that can reach a claude call first checks that `command -v claude` names the fixture's stub, and fails closed (exits non-zero before swarm.sh runs) when it does not, so a stub left off PATH never runs a real claude plugin update. (3) tests/speed_list.txt gains version_newer and update_checkout, so version-switch and update-switch are timed against the bash.

**Done when:**
- tests/version_ref_test.sh passes on the bash, and the curl stub logs no call for its served-version and failed-lookup checks.
- `tests/diff_run.sh --base origin/main HEAD` runs every new fixture and is clean, on the bash.
- On a worktree copy without .git, each break shows, and the PR quotes the lines: show_version's compare inverted (fx_version_newer differs); the compare cut to three fields (fx_version_four_fields differs); installed_path counting a project-scope entry (fx_update_project_scope differs); show_version's WARNING dropping its update line (version_ref_test.sh goes red).
- With claude's stub taken off PATH, an update fixture exits non-zero before swarm.sh runs; the PR quotes it. tests/speed_list.txt's two lines name their fixtures, and scripts/select-tests.sh --run passes.
