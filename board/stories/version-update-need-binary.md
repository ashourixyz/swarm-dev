---
kind: code
status: blocked
epic: port-release
risk: high
fix: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:show_version, bin/swarm.sh:update_plugin, bin/swarm.sh:version arm, bin/swarm.sh:update arm, tests/update_test.sh:no-binary case, tests/binary_version_test.sh:failed-fetch lookup check, docs/running.md:First run binary lines, docs/running.md:Updating lines, scripts/allow/stage-3/version-update-need-binary.md]
estimate_lines: 130
easy: true
---

# swarm.sh version and update need this copy's binary: with none they say so and do no network work of their own

Needs no story. The user's decision first (contradictions). Bash only, a change on purpose, so the Go ports of version and update can run from the binary: the epic's Done when (markers, no python3 or curl) cannot hold while either runs with no binary, and docs/running.md:196-198,252-254 says both never need it. risk high: with no binary, version drops the newer-version WARNING, the one hint a machine with a broken release binary gets, so the new line must say what to run. (1) show_version (bin/swarm.sh:274-287): when binary_ensure fails, it stops after its version line and binary_ensure's `binary:` line, exit 0, with no newer-version lookup (no curl, no python3). (2) update_plugin (:327-348): the update arm (:357) first runs binary_ensure for this copy, which fetches or builds its binary as every other call does; when that fails, after binary_ensure's line it prints one line, `warning: the plugin was not updated: this copy has no swarm binary to run the update; run claude plugin marketplace update <MARKETPLACE>, then claude plugin update <PLUGIN>`, with plugin_id's values, runs no claude and exits 0. docs/running.md's First run and Updating lines say what each now needs and prints without a binary (humanizer over them). scripts/allow/stage-3/version-update-need-binary.md names each changed line, citing this story (P14).

**Done when:**
- A new tests/update_test.sh case, in a no-.git copy with SWARMDEV_BIN unset, a gh stub whose download fails and no Go tree to build from: update prints the binary: line and the warning, exits 0, and the claude stub logs no call. It passes.
- tests/binary_version_test.sh: a failed fetch prints the version line and the binary: line, and with 99.0.0 served prints no WARNING. It passes.
- On a worktree copy without .git, removing the new binary_ensure check from the update arm turns the update case red; the PR quotes the FAIL line.
- tests/doc_check_test.sh passes, and the PR says humanizer ran over the changed lines.
