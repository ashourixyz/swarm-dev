---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [patch-rules-go, release-reads-wiring, patch-gate-switch, plugin-repo-go, readers-exit]
needs: patch-rules-go: own; release-reads-wiring: releaseDeps and bash release_reader; patch-gate-switch: release_reader's failed-line fallback; plugin-repo-go: the _reader table; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_plugin_own.go, cmd/swarm/reader_plugin_own_test.go, bin/lib/merge.sh:plugin_own, tests/diff_fixtures_plugin_own.sh, tests/nopy_list.txt:reader_plugin_own_body line, tests/merge_rules_own_release_test.sh:plugin_own missing-binary case, scripts/test-map.tsv:cmd/swarm/reader_plugin_own row]
estimate_lines: 120
easy: false
---

# bash's plugin_own runs the binary over the release package's own-repo rule, so its bash copy goes

Needs patch-rules-go (port-release-gates): own, the own-repo rule; release-reads-wiring (port-release-gates): releaseDeps and bash release_reader; patch-gate-switch (port-release-gates): release_reader's failed-line fallback; plugin-repo-go (port-board-readers): the `_reader` table. plugin_own (bin/lib/merge.sh:3511-3514) sits in the block the epic's Done when clears, and after this epic its callers are minor_note (:627) and, until release-check-switch, release_retro (:3779): it is a bash copy of patch-rules-go's own (P3). Form plugin-own <owner/repo> in cmd/swarm/reader_plugin_own.go, over releaseDeps and release's own (the repo lower-cased, equal to PluginRepo's answer, false when PluginRepo fails): it prints `own` or `foreign` and exits 0. bash plugin_own becomes `[[ "$(release_reader plugin-own "$1")" == own ]]`, so a missing or failing binary reads as foreign, which fails closed as plugin_own does when plugin_repo cannot answer; its callers are unchanged. Body fixture fx_reader_plugin_own_body in new tests/diff_fixtures_plugin_own.sh, gated on cmd/swarm/reader_plugin_own.go in the tree, runs the form on the binary directly for an upper-case own owner, a foreign repo and a plugin.json with no repository. tests/nopy_list.txt: `reader_plugin_own_body python3 awk sed perl curl tr`. A tests/merge_rules_own_release_test.sh case: with SWARMDEV_BIN naming a missing file, a patch in the own repo gets the foreign retro-gate line. A scripts/test-map.tsv row maps cmd/swarm/reader_plugin_own*.go to tests/merge_rules_own_release_test.sh and tests/next_test.sh.

From the plan PR's codex pass: its exit-status mutation is proved with a successful `foreign` reply through the bash wrapper, which tells the two implementations apart; the missing-binary case stays covered separately.

**Done when:**
- plugin_own is one release_reader line, and tests/merge_rules_own_release_test.sh (its new missing-binary case among them), tests/merge_rules_test.sh and tests/next_test.sh pass.
- `tests/diff_run.sh --base origin/main HEAD` is clean for tests/diff_fixtures_release_gates.sh's own- and foreign-repo patch fixtures and for fx_reader_plugin_own_body; tests/nopy_test.sh passes.
- On a worktree copy without .git, the wrapper testing the exit code in place of the `own` line turns the missing-binary case red; the PR quotes the FAIL line.
- `go test ./cmd/swarm/ ./internal/layers/` passes.
