---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [pr-fetch-switch, dropped-hold-fixtures, adapter-group-kill, config-port, readers-exit, port-wait-pr]
needs: pr-fetch-switch: PRFetch, RemergeGit and DropRefs, for the fetch, the git version check and the refs' cleanup. dropped-hold-fixtures: the accepted, carried and refused fixtures the differential run reads. adapter-group-kill: the group kill on every bounded git and gh call this switch makes live. config-port: the body-fixture pattern.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/mergesonly.go, internal/merge/mergesonly_test.go, cmd/swarm/merges_only.go, cmd/swarm/merges_only_test.go, bin/ported/_base-merges-only, bin/lib/merge.sh:base_merges_only, bin/swarm.sh:_base-merges-only read-only line, tests/events_test.sh:_base-merges-only RO_EXPECTED line, tests/diff_fixtures_merges_only.sh, tests/nopy_list.txt:merges_only_body line, docs/port/exit-codes.tsv:_base-merges-only rows, scripts/test-map.tsv:internal/merge/mergesonly row]
estimate_lines: 280
easy: false
---

# The merges-only check of review --head and merge --head runs in Go, and bash's base_merges_only runs the binary

Needs PRFetch, RemergeGit and DropRefs (pr-fetch-switch), the accepted, carried and refused fixtures (dropped-hold-fixtures), the group kill (adapter-group-kill) and config-port's body-fixture pattern. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: it lets merge --head merge a head no review read. P2's port PR for base_merges_only (bin/lib/merge.sh:1328-1363), which merge_pr and mark_review (bin/lib/board.sh) call. internal/merge/mergesonly.go, rule for rule: git at the minimum it is given (RemergeGit); PRFetch as `base-merges`; <reviewed> in <head>'s history and on its first-parent chain; every commit after it with two parents, the second on the fetched base; each one's remerge-diff (the flags as now) empty, else merge.CarryReview in-process (on main) gives `carried`, else the refusal naming why; it prints the merges oldest first. The refs go on every return. Entry `_base-merges-only <owner/repo> <n> <reviewed> <head> <base> <git min> <fetch wait>` in cmd/swarm/merges_only.go prints and exits as the subshell does. Each new entry joins READ_ONLY_COMMANDS and tests/events_test.sh's RO_EXPECTED on a line of its own (`READ_ONLY_COMMANDS+=" <names>"`), never lengthening the shared line, as _dropped-lines and _union-file are listed. bash base_merges_only becomes one binary_run line that passes `${DROPPED_GIT_MIN}` and `${SWARM_DROPPED_FETCH_WAIT:-${DROPPED_FETCH_WAIT}}`, so both callers are unchanged and each default keeps its one bash copy; `_review-carry` keeps its entry. Body fixture merges_only_body in tests/diff_fixtures_merges_only.sh. Its body fixture follows config-port's pattern: on a tree with no marker for the entry it runs nothing, and it drops the entry's output, so the differential run sees no difference and tests/nopy_test.sh sees its starts; the public-command fixtures are the parity proof. docs/port/exit-codes.tsv gains its rows. Repeat merge_base_accept_test.sh's and review_head_test.sh's mutation proofs on the Go. The PR body maps the deleted bash to its Go (P6). Its scripts/test-map.tsv row goes above the internal/merge/** row (scripts/test-map.tsv:75), as select_tests.py takes the first row that matches.

**Done when:**
- tests/merge_base_accept_test.sh, review_head_test.sh and review_agent_test.sh pass as main has them.
- tests/diff_run.sh --base <base> HEAD is clean for tests/diff_fixtures_dropped.sh and diff_fixtures_merges_only.sh, the clone path with a space included, and the merge fixtures are clean over ten runs head against head.
- tests/nopy_list.txt has `merges_only_body python3 awk sed perl curl`, and tests/nopy_test.sh passes.
- The repeated mutation proofs go red on a worktree copy without .git (the first-parent check dropped, the second-parent check dropped, carried given when the diffs differ, the refs kept on a refusal); the PR quotes the FAIL lines.
- scripts/select-tests.sh on this branch maps internal/merge/mergesonly.go to the new row's tests, not to the internal/merge/** row's.
- shellcheck and make check pass; gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
