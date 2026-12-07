---
kind: code
status: blocked
epic: port-release
port: true
depends_on: [plugin-repo-go, readers-exit]
needs: plugin-repo-go: internal/plugin with plugin.Repo and the testdata/ layout this extends; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/plugin/install.go, internal/plugin/install_test.go, internal/plugin/testdata/install.json, internal/plugin/paths.go, internal/plugin/paths_test.go, scripts/test-map.tsv:internal/plugin install row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: which install the plugin is, where its new copy is, which ref version reads, and the PATH a release's upgrade runs with

Needs plugin-repo-go (port-board-readers): internal/plugin with plugin.Repo and its testdata/ layout, which this extends beside plugin.Version. internal/plugin is an ordinary rules package; internal/release may not import it (internal/layers/protected_test.go:12-36), so the wiring passes its answers in. Ports rule for rule, each line as the bash and Python print it: (1) Installed(file, name, cached): plugin_installed (bin/swarm.sh:155-186): a cached copy reads nothing; else the one `<name>@<marketplace>` ID with a user entry, or PLUGIN_WHY's line for none or no file, more than one, or an unreadable file. (2) InstallPath(file, id): installed_path (:297-318) with its four why lines, the ID matched exactly. (3) LatestURL(marketplace, override): LATEST_REF and LATEST_URL (:192-194): prerelease for swarm-dev-pre, stable for any other, the override (SWARM_LATEST_URL's raw value, which the caller passes, so no Go file names it) when set. (4) ReleasePath(upgradePath, newBin): release_path (bin/lib/merge.sh:3489-3496) over upgrade_path's answer, which the caller passes: upgrade_path (bin/lib/lifecycle.sh:7027) stays bash, port-upgrade's, and its answer's first entry is always SWARM_HOME/bin with a filter that does not depend on SWARM_HOME, so newBin replaces that entry and every entry that is a plugin's gh-shim dir (an executable gh with ../../.claude-plugin/plugin.json) is dropped, checked through iface.Store. Files through iface.Store; JSON read as Python's json.load reads these files. plugin_id (bin/swarm.sh:140-150) stays bash, as every call runs it: callers pass PLUGIN, MARKETPLACE and PLUGIN_CACHED in. Testdata recorded from the bash and Python into internal/plugin/testdata/install.json, so the tests outlive them: each why line, an ID whose plugin part differs, a project-scope entry, a missing file, bad JSON, a non-list value, a non-string installPath, each marketplace's URL (the ref checks tests/version_ref_test.sh makes through its curl stub today), upgrade_path answers with empty entries, another plugin's bin and a gh-shim dir. Add a scripts/test-map.tsv row mapping internal/plugin/install*.go and paths*.go to tests/update_test.sh, tests/version_ref_test.sh and tests/merge_rules_own_release_test.sh.

**Done when:**
- `go test ./internal/plugin/` passes with a case per recorded want.
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: Installed counting a project-scope entry; InstallPath matching the ID by prefix; LatestURL giving prerelease for swarm-dev; ReleasePath keeping a gh-shim dir.
- `go test ./internal/layers/` passes, and scripts/select-tests.sh selects tests/update_test.sh for a change to internal/plugin/install.go.
