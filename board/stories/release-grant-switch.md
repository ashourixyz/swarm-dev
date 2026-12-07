---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [release-grant-go, release-grant-fixtures, release-by-hand-doc, release-reads-wiring, patch-gate-switch, plugin-repo-go, hld-go, readers-exit]
needs: release-grant-go: Grant; release-grant-fixtures: the fixtures and the file the body fixture goes in; release-by-hand-doc: the by-hand release route, in place before Go runs on merge --release; release-reads-wiring: releaseDeps and bash release_reader; patch-gate-switch: release_reader's failed-line fallback; plugin-repo-go: the _reader table; hld-go: ItemHLD and Grants; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/reader_release_grant.go, cmd/swarm/reader_release_grant_test.go, bin/lib/merge.sh:release_grant, bin/lib/merge.sh:release_done, bin/lib/merge.sh:release_story, docs/port/fields.tsv:status row (story), tests/diff_fixtures_release_grant.sh:fx_reader_release_grant_body, tests/nopy_list.txt:reader_release_grant_body line, scripts/test-map.tsv:cmd/swarm/reader_release_grant row, docs/reference-merging.md:grant lines]
estimate_lines: 230
easy: false
---

# The release's grant check runs as Go, and its bash goes

Needs release-grant-go (Grant), release-grant-fixtures (the fixtures to keep clean, and the file the body fixture goes in), release-by-hand-doc (the by-hand release route); from port-release-gates: release-reads-wiring (releaseDeps, bash release_reader), patch-gate-switch (the failed-line fallback); from port-board-readers: plugin-repo-go (the `_reader` table), hld-go (ItemHLD and Grants). Listed for the user (carve-out). Form release-grant <owner/repo> <base> <version> <tag> <RELEASE_BASE> in cmd/swarm/reader_release_grant.go, over releaseDeps, wiring ItemHLD, Grants and the view's status read (frontmatter.Reader with Board <view>/origin and the project dir, so the board state applies as get_fm's does). It prints the why line or nothing and exits 0; a failure to run gives release_reader's failed line. bash release_grant becomes one release_reader call; release_check's call (`|| why="cannot tell which HLDs ..."`, :3744) is unchanged, so a crash refuses the release. Delete release_done and release_story and the subshell body with its mktemp, git archive and tar. docs/port/fields.tsv's story status row (:33) drops bin/lib/merge.sh:release_grant and names the Go reader as its other Go entries are named. Fix each doc line now false. Body fixture fx_reader_release_grant_body in tests/diff_fixtures_release_grant.sh, gated on cmd/swarm/reader_release_grant.go in the tree, runs the form on the binary directly, a board-state-only done story among its cases. tests/nopy_list.txt: `reader_release_grant_body python3 awk sed perl curl tar mktemp`. A scripts/test-map.tsv row maps cmd/swarm/reader_release_grant*.go to tests/merge_rules_test.sh and tests/merge_rules_who_test.sh. The PR repeats release-grant-fixtures' four mutation proofs on the Go.

**Done when:**
- release_grant is one release_reader call, and release_done and release_story are gone from bin/lib/merge.sh.
- tests/merge_rules_test.sh, tests/merge_rules_who_test.sh and tests/port_fields_test.sh pass.
- `tests/diff_run.sh --base origin/main HEAD` is clean for every fixture in tests/diff_fixtures_release_grant.sh and for fx_reader_release_grant_body; tests/nopy_test.sh passes.
- On a worktree copy without .git, the four mutation proofs fail on the Go, and the PR quotes the lines.
- `go test ./cmd/swarm/ ./internal/layers/` passes.
