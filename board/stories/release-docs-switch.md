---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [release-docs-go, release-docs-fixtures, release-check-fixtures, release-by-hand-doc, release-reads-wiring, patch-gate-switch, plugin-repo-go, readers-exit]
needs: release-docs-go: Docs and Tag; release-docs-fixtures: the fixtures and the file the body fixture goes in; release-check-fixtures: the tag fixtures; release-by-hand-doc: the by-hand release route, in place before Go runs on merge --release; release-reads-wiring: releaseDeps and bash release_reader; patch-gate-switch: release_reader's failed-line fallback; plugin-repo-go: the _reader table; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_release_docs.go, cmd/swarm/reader_release_docs_test.go, bin/lib/merge.sh:release_docs, bin/lib/merge.sh:release_tag, bin/lib/merge.sh:RELEASE_GO_CODE to docs_none, tests/diff_fixtures_release_docs.sh:fx_reader_release_docs_body, tests/nopy_list.txt:reader_release_docs_body line, scripts/test-map.tsv:cmd/swarm/reader_release_docs row, docs/reference-merging.md:docs gate lines]
estimate_lines: 230
easy: false
---

# The release's docs gate and its read of origin's tag run as Go, and their bash goes

Needs release-docs-go (Docs, Tag), release-docs-fixtures (the fixtures to keep clean, and the file the body fixture goes in), release-check-fixtures (its tag fixtures: release_tag runs inside every check), release-by-hand-doc (the by-hand route the epic requires before Go goes live on merge --release); from port-release-gates: release-reads-wiring (releaseDeps, bash release_reader), patch-gate-switch (release_reader's failed-line fallback); from port-board-readers: plugin-repo-go (the `_reader` table). Listed for the user (carve-out). Forms release-docs and release-tag in cmd/swarm/reader_release_docs.go, over releaseDeps, run through release_reader. The form follows release_reader's failed-line protocol (patch-gate-switch): a refusal is a last `failed: <text>` line and exit 1, so a crashed or missing binary arrives as `failed: the swarm binary exited <n>` and the wrapper refuses with it: it fails closed, and the merge does not happen. bash release_docs becomes one release_reader call with owner/repo, base, version, the tag as given, RELEASE_BASE and board_paths' lines as arguments and the body on stdin; it prints nothing on a pass and merge_fails the refusal. bash release_tag becomes one release_reader call: the tag's commit on a pass, else its why (the `failed: ` cut) and return 1, so release_check's and release_retro's calls (:3743,:3773) are unchanged (P3). Delete docs_none, DOCS_NONE_FORMS and RELEASE_GO_CODE (:3917-3932) and the json, awk, tr and grep uses the two bodies held. Fix each doc line now false (the PR greps docs/, README.md and AGENTS.md for the deleted names). Body fixture fx_reader_release_docs_body in tests/diff_fixtures_release_docs.sh, gated on cmd/swarm/reader_release_docs.go in the tree, runs both forms on the binary directly. tests/nopy_list.txt: `reader_release_docs_body python3 awk sed perl curl tr grep`. cmd/swarm tests drive the wrappers' contract: an ordinary refusal, a crashed binary and a missing binary each give their exact line and no merge. A scripts/test-map.tsv row maps cmd/swarm/reader_release_docs*.go to tests/merge_rules_test.sh and tests/merge_rules_own_release_test.sh. The PR repeats release-docs-fixtures' four mutation proofs on the Go.

**Done when:**
- release_docs and release_tag are one release_reader call each, and docs_none, DOCS_NONE_FORMS and RELEASE_GO_CODE are gone from bin/lib/merge.sh.
- tests/merge_rules_test.sh and tests/merge_rules_own_release_test.sh pass.
- `tests/diff_run.sh --base origin/main HEAD` is clean for every fixture in tests/diff_fixtures_release_docs.sh, tests/diff_fixtures_release_check.sh and tests/diff_fixtures_release_gates.sh, and for fx_reader_release_docs_body; tests/nopy_test.sh passes.
- On a worktree copy without .git, the four mutation proofs fail on the Go, and the PR quotes the lines.
- `go test ./cmd/swarm/ ./internal/layers/` passes, the refusal, crash and missing-binary cases among them.
