---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [config-bash-moves, frame-go-wire]
needs: config-bash-moves: bin/lib/config.sh and the compare test's die prelude. frame-go-wire: bin/swarm.sh no longer sources config.sh.
touches: [bin/lib/config.sh, internal/config/bash_compare_test.go, internal/config/golden_test.go, internal/config/testdata/golden/, docs/port/sites.tsv:load_config rows, docs/port/exit-codes.tsv:load_config rows, docs/port/tests.tsv:internal/config row, cmd/swarm/settings_load.go, cmd/swarm/settings_load_test.go, internal/config/keys.go:settingsLines, internal/framefields/fields_test.go:_settings-load case, docs/port/exit-codes.tsv:_settings-load rows, tests/config_test.sh:load_config arms check, tests/removed_test.sh:config.sh REMOVED_KEYS line, tests/doc_check_test.sh:config.sh comment]
estimate_lines: 160
easy: false
---

# bash's load_config goes, and the config compare test checks the Go against recorded answers

Needs config-bash-moves (port-frame: load_settings and load_config in bin/lib/config.sh, and its compare test's own die prelude) and frame-go-wire (port-frame: bin/swarm.sh no longer sources config.sh). On the base, git grep -n 'config.sh' over bin/, hooks/, scripts/ and tests/ shows no source of bin/lib/config.sh; one stops the story for the lead. Record what bash load_config gives for each fixture in internal/config/testdata (warnings, die text and exit, each key's value and source, as compareScript renders them) into testdata/golden/, by the test's bash side run once at the base. git mv bash_compare_test.go golden_test.go; the test then compares the Go with those files. Delete bin/lib/config.sh, a whole file nothing else reads, and the bash runner (cut, loadConfigText, compareScript, runBash, bashEnv). bin/settings/ stays: internal/config embeds it. docs/port rows that name bash's load_config or load_settings (config-bash-moves' sites.tsv and exit-codes.tsv rows) name the Go.

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): lines only. load_settings runs the binary's `_settings-load` now (#1733), so the compare test's bash side stubs that binary: checkoutHome, diskSettings and writeSettingsStub (internal/config/bash_compare_test.go:179-238) are part of the bash runner and go with it, beside cut :149, loadConfigText :163, compareScript :171, bashEnv :243 and runBash :256. TestLoadConfigMatchesBash (:309) and TestKeyListsMatchBash (:393) both become golden tests. No scripts/test-map.tsv row names internal/config, at the plan or on main (the catch-all :1235 maps it), so that touch is gone.

Added 2026-12-28, by the lead: once frame-go-wire lands, only bin/lib/config.sh runs the binary's `_settings-load`, so the entry goes with it: cmd/swarm/settings_load.go, its test, internal/config's settingsLines if nothing else calls it, and its docs/port rows. On the base, git grep -n '_settings-load' shows any other caller; a live one stops the story for the lead. Comments in tests/ that name it as an example may stay.

**Done when:**
- The binary has no `_settings-load` entry, and internal/config's tests still cover each rule its test held (a bad check, a key's folder, the printed order), the PR naming the case for each.
- (1) bin/lib/config.sh and internal/config/bash_compare_test.go are gone, and internal/config's tests run no bash. (2) go test ./internal/config/ passes over every fixture the compare test ran on the base, the count in the PR. (3) On a worktree copy without .git, one die text changed in the Go, and one setting's default changed, each turn the golden test red; the PR quotes the FAIL lines. (4) tests/config_test.sh and tests/port_names_test.sh pass; gofmt -l . prints nothing; go vet ./..., shellcheck over bin/lib/*.sh and scripts/select-tests.sh --run pass.
