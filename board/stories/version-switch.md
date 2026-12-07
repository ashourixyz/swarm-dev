---
kind: code
status: blocked
epic: port-release
port: true
depends_on: [version-update-need-binary, version-update-fixtures, plugin-starts-go, plugin-install-go, py-exports-go, readers-exit]
needs: version-update-need-binary: the bash behaviour this ports, and its edits to show_version and the version arm; version-update-fixtures: the fixtures and the curl-free version checks; plugin-starts-go: Fetch; plugin-install-go: LatestURL; py-exports-go: merge.PyInt; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/version.go, cmd/swarm/version_test.go, internal/plugin/newer.go, internal/plugin/newer_test.go, internal/plugin/testdata/newer.json, bin/ported/version, bin/swarm.sh:version arm, bin/swarm.sh:show_version, bin/swarm.sh:LATEST_REF and LATEST_URL lines, tests/version_ref_test.sh:ref checks, tests/diff_fixtures_plugin_cmds.sh:fx_version_body, tests/nopy_list.txt:version_body line, docs/running.md:version lines, docs/port/exit-codes.tsv:version row, scripts/test-map.tsv:cmd/swarm/version row]
estimate_lines: 250
easy: false
---

# swarm.sh version runs in Go, with a marker, before any project

Needs version-update-need-binary (version needs the binary: the bash this ports, and its edits to show_version and the version arm), version-update-fixtures (the fixtures and the curl-free checks), plugin-starts-go (Fetch), plugin-install-go (LatestURL), py-exports-go (merge.PyInt). Entry version in cmd/swarm/version.go, needsFrame false (cmd/swarm/frame.go:114), marker bin/ported/version. A marker alone gives no route here: the arm (bin/swarm.sh:356) runs before find_project and dispatch's is_ported, and binary_run needs PROJECT_DIR, BOARD and the config. So the arm prints `swarm-dev <version>` from plugin_version (kept: binary_ensure reads it), runs binary_ensure as today, then runs the binary itself with no frame, passing SWARM_HOME, MARKETPLACE and SWARM_LATEST_URL's raw value as arguments (so docs/port/swarm-names.tsv's SWARM_LATEST_URL row stays bin/swarm.sh). The entry reads LatestURL with Fetch within 5 s (curl's --max-time), plugin.Version over the body, prints nothing on a failed lookup, and the WARNING block when plugin.Newer says the published version is newer. New internal/plugin/newer.go: Newer(have, latest), Python's `tuple(int(x) for x in s.split('.'))` compare (bin/swarm.sh:280) with each field through merge.PyInt, a field int() refuses giving no warning; not release.VersionGT, which reads 1.2.0 as not above 1.2 and ignores a fourth field (contradictions). Cases recorded from python3 into internal/plugin/testdata/newer.json: a fourth field, a short version, ' 1', '1_0', Arabic-Indic digits, 'x'. Delete show_version, LATEST_REF and LATEST_URL (:192-194) and the python3 and curl uses. tests/version_ref_test.sh: the curl-stub ref checks go, and the PR names the plugin-install-go case that carries each. Correct each doc line now false (docs/running.md's version lines). Body fixture fx_version_body in tests/diff_fixtures_plugin_cmds.sh, gated on cmd/swarm/version.go in the tree, runs the entry on the binary directly. tests/nopy_list.txt: `version_body python3 awk sed perl curl`. docs/port/exit-codes.tsv gains version's row; a scripts/test-map.tsv row maps cmd/swarm/version*.go and internal/plugin/newer*.go to tests/version_ref_test.sh and tests/binary_version_test.sh.

**Done when:**
- bin/ported/version exists, and show_version and the LATEST_REF and LATEST_URL lines are gone from bin/swarm.sh.
- tests/version_ref_test.sh, tests/binary_version_test.sh, tests/config_test.sh and tests/port_swarm_names_test.sh pass.
- `tests/diff_run.sh --base origin/main HEAD` is clean for every version fixture in tests/diff_fixtures_plugin_cmds.sh (fx_version_four_fields among them) and for fx_version_body; tests/nopy_test.sh passes; the speed job's version_newer row is within bounds.
- On a worktree copy without .git each break fails, and the PR quotes the FAIL lines: the lookup with no 5 s bound (a cmd/swarm test with a server slower than 5 s); Newer cut to three fields (fx_version_four_fields differs and a newer case fails).
- `go test ./cmd/swarm/ ./internal/plugin/ ./internal/layers/` passes.
