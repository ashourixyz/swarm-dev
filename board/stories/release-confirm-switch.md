---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [release-confirm-go, release-confirm-fixtures, plugin-starts-go, release-by-hand-doc, release-reads-wiring, patch-gate-switch, plugin-repo-go, readers-exit]
needs: release-confirm-go: Confirmed, Files and the unmet kinds; release-confirm-fixtures: the confirmation fixtures, and the file the body fixture goes in; plugin-starts-go: Script; release-by-hand-doc: the by-hand release route, in place before Go runs on merge --release; release-reads-wiring: releaseDeps and bash release_reader; patch-gate-switch: release_reader's failed-line fallback; plugin-repo-go: the _reader table; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_release_confirm.go, cmd/swarm/reader_release_confirm_test.go, bin/lib/merge.sh:release_confirmed, bin/lib/merge.sh:release_files to release_compare, bin/lib/merge.sh:RELEASE_WAIT constant, bin/lib/merge.sh:RELEASE_READ_FLOOR constant, tests/diff_fixtures_release_confirm.sh:fx_reader_release_confirm_body, tests/nopy_list.txt:reader_release_confirm_body line, tests/merge_release_queue_test.sh:exact-tag pair, scripts/test-map.tsv:cmd/swarm/reader_release_confirm row]
estimate_lines: 250
easy: false
---

# The release's confirmation runs as Go, and its bash goes

Needs release-confirm-go (Confirmed, Files, the unmet kinds), release-confirm-fixtures (the confirmation fixtures, and the file the body fixture goes in), plugin-starts-go (Script, for build.sh --list), release-by-hand-doc (the by-hand release route); from port-release-gates: release-reads-wiring (releaseDeps, bash release_reader), patch-gate-switch (the failed-line fallback); from port-board-readers: plugin-repo-go (the `_reader` table). Listed for the user (carve-out). Form release-confirmed <owner/repo> <merge commit> <version> <base> <exact> <wait> <poll> in cmd/swarm/reader_release_confirm.go: Files through Script (`bash <SWARM_HOME>/scripts/build.sh --list`, stdout alone, stderr dropped, no deadline as bash had none), Confirmed with internal/clock's Nap as Sleep, its context from stopContext (cmd/swarm/signals.go:50) so a TERM, HUP or INT stops build.sh's group. It exits 0 when confirmed, else gives `failed: <kind> <fields>`. bash release_confirmed becomes one release_reader call that passes "${RELEASE_EXACT:-}" explicitly, "${SWARM_RELEASE_WAIT:-}" raw and "${SWARM_MERGE_POLL:-$(scaled "${MERGE_POLL}")}", as ci_gate gets its poll (:1821); it sets RELEASE_UNMET from the failed line when that names one of the five kinds, else sets it to tag and prints the line on stderr, so a crashed or missing binary leaves the plugin un-updated (fail closed). release_upgrade's call (:3431) is unchanged. Delete release_files, release_left, release_on_base, release_compare, RELEASE_WAIT (:31) and RELEASE_READ_FLOOR (:36); RELEASE_BRANCH stays for release_upgrade's warning. No Go file names SWARM_RELEASE_WAIT or SWARM_MERGE_POLL: the wrapper passes their values, so docs/port/swarm-names.tsv's rows stay as they are. Body fixture fx_reader_release_confirm_body in tests/diff_fixtures_release_confirm.sh, gated on cmd/swarm/reader_release_confirm.go in the tree. tests/nopy_list.txt: `reader_release_confirm_body python3 awk sed perl curl`. tests/merge_release_queue_test.sh gains the exact-tag pair through the switched path: the same later tag passes on the direct path and gives the `other` warning with no claude call on the queue path; its check at :154 stays. A scripts/test-map.tsv row maps cmd/swarm/reader_release_confirm*.go to tests/merge_release_queue_test.sh and tests/merge_rules_own_release_test.sh. The PR repeats release-confirm-fixtures' three confirmation mutation proofs on the Go.

**Done when:**
- release_confirmed is one release_reader call, and release_files, release_left, release_on_base, release_compare, RELEASE_WAIT and RELEASE_READ_FLOOR are gone.
- tests/merge_release_queue_test.sh (the exact-tag pair among it), tests/merge_rules_own_release_test.sh and tests/port_swarm_names_test.sh pass.
- `tests/diff_run.sh --base origin/main HEAD` is clean for tests/diff_fixtures_release_confirm.sh's confirmation fixtures and fx_reader_release_confirm_body; tests/nopy_test.sh passes.
- On a worktree copy without .git, the three confirmation mutation proofs fail on the Go, and the wrapper dropping RELEASE_EXACT turns the exact-tag pair red; the PR quotes the lines.
- `go test ./cmd/swarm/ ./internal/layers/` passes.
