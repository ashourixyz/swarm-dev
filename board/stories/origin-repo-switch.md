---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [config-port, readers-exit, port-wait-pr, adapter-group-kill]
needs: config-port: the body-fixture pattern.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/origin.go, internal/merge/origin_test.go, cmd/swarm/origin.go, cmd/swarm/origin_test.go, bin/ported/_origin-repo, bin/lib/merge.sh:origin_repo, bin/readonly/_origin-repo, tests/readonly/_origin-repo, tests/diff_fixtures_origin.sh, tests/nopy_list.txt:origin_repo_body line, docs/port/exit-codes.tsv:_origin-repo rows, scripts/test-map.tsv:internal/merge/origin row]
estimate_lines: 200
easy: false
---

# Which GitHub repo the project's origin is runs in Go, and bash's origin_repo runs the binary

Needs config-port's body-fixture pattern. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: merge's own-repo checks read it. P2's port PR for origin_repo (bin/lib/merge.sh:474-484), its one Go copy, which base-moved-switch's own-repo check (merge.sh:753-761) and dropped-lines-go's --own check reuse. internal/merge/origin.go: OriginRepo takes the project dir and a wait: git remote get-url origin; the name .swarm/repo-names keeps for that URL, if any (repo_name get, merge.sh:456-469); else gh repo view <origin> --json nameWithOwner inside the wait, gh's stdout read alone (gh_answer, merge.sh:241), and the name kept (repo_name put); lower-cased. The memory's read and write come in as funcs, which the entry fills from cmd/swarm/red_scan.go's redScanKept and redScanKeep (:333-365), their one copy. It gives the name, or a cause (no origin, no answer within the wait, gh failed with its last line, no name) that each caller words, and origin_repo's own words for its entry. Entry `_origin-repo <wait>` in cmd/swarm/origin.go prints the name, or the line and exit 1, as origin_repo does. Each new entry is a file bin/readonly/<name>, with an empty tests/readonly/<name> (bin/swarm.sh:770-778). bash origin_repo becomes `binary_run _origin-repo "${SWARM_BASE_MOVED_WAIT:-${BASE_MOVED_WAIT}}"`, so story_elsewhere, dropped_lines, merge_pr and fix_repo_name (merge.sh:2711-2717) keep working (P3). Body fixture origin_repo_body in tests/diff_fixtures_origin.sh. Its body fixture follows config-port's pattern: on a tree with no marker for the entry it runs nothing, and it drops the entry's output, so the differential run sees no difference and tests/nopy_test.sh sees its starts; the public-command fixtures are the parity proof. docs/port/exit-codes.tsv gains its rows. The PR body maps the deleted bash to its Go (P6). Its scripts/test-map.tsv row goes above the internal/merge/** row (scripts/test-map.tsv:270), as select_tests.py takes the first row that matches.

From the plan PR's codex pass: bash's within kills the whole process group, and the adapters kill the whole group only with Group set (internal/adapter/gh/gh.go:55-57; internal/adapter/git/git.go:59-62), so this switch sets Group: true: a timed-out fetch or lookup must leave no child running.

**Done when:**
- Go tests through a stub host and a local repo, wants recorded from the bash: a name in mixed case; no origin; gh past its wait; gh failing; an answer with no nameWithOwner.
- tests/diff_run.sh --base <base> HEAD is clean for tests/diff_fixtures_dropped.sh and the merge fixtures, and those are clean over ten runs head against head.
- tests/nopy_list.txt has `origin_repo_body python3 awk sed perl curl`, and tests/nopy_test.sh passes.
- tests/dropped_lines_test.sh, merge_test.sh and merge_rules_test.sh pass as main has them.
- Each Go test goes red on a worktree copy without .git with one rule broken (the lower-casing dropped, the timeout read as a gh failure); the PR quotes the FAIL lines.
- scripts/select-tests.sh on this branch maps internal/merge/origin.go to the new row's tests, not to the internal/merge/** row's.
- shellcheck and make check pass; gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
