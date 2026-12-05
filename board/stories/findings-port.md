---
kind: code
status: blocked
epic: port-reports
port: true
depends_on: [faillines-go-names, faillines-go-match, findings-diff-fixtures, base-port, nopy-expect, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: faillines-go-names: Split, Kind and Named; faillines-go-match: NamePat, FilePat and Covered; findings-diff-fixtures: fx_findings and its siblings, the oracle; base-port: internal/base.RepoDir; nopy-expect: FX_EXPECT; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/faillines/unchecked.go, internal/faillines/unchecked_test.go, internal/findings/findings.go, internal/findings/findings_test.go, cmd/swarm/findings.go, cmd/swarm/findings_test.go, bin/ported/findings, bin/lib/reports.sh:findings, bin/lib/reports.sh:fail_lines, bin/swarm.sh:findings arm, docs/port/exit-codes.tsv:findings rows, tests/diff_fixtures_findings.sh:fx_findings_body, tests/nopy_list.txt:findings_body line, scripts/allow/stage-2/findings-port.md, scripts/test-map.tsv:internal/findings row]
estimate_lines: 290
easy: false
---

# swarm.sh findings runs in Go, and findings and fail_lines are gone from reports.sh

Needs Split, Kind and Named from faillines-go-names, NamePat, FilePat and Covered from faillines-go-match, the fixtures from findings-diff-fixtures, RepoDir from base-port and FX_EXPECT from nopy-expect. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
- internal/faillines/unchecked.go: Unchecked(diff, body, url), the need rule (bin/lib/reports.sh:704-723): the base set, a new tests/*_test.sh as one test, and the rules-unchecked lines. port-review-agent's fail-line check can then reuse one function (P3).
- New rules package internal/findings: RepoDir or die `findings: <why>`, the PR number check, `git -C <src> remote get-url origin` through Repo, `gh repo view <url> --json nameWithOwner`, `gh api repos/<full>/pulls/<n>` for the head sha, then the `<full>#<n> at <sha7>` line.
- The check-runs with annotations_count, each annotation as `  check <name> (<conclusion>): <level> <path>:<line> <first message line>`, each value as Python's str() gives it (None for null). The open code-scanning alerts, or `  code scanning: not available on <full>`. Then Unchecked over gh pr view's body and gh pr diff, with the not-checked line when the diff is refused.
- Every gh call through CodeHost under context.WithTimeout, FINDINGS_GH_SECONDS 60 s (none has a bound today). JSON is decoded in Go, so python3 and json start no more.
Entry `findings <repo> <pr>` in cmd/swarm/findings.go. A missing argument exits as today, but bash's `${1:?repo}` line names a line of bin/swarm.sh: the Go prints `usage: swarm.sh findings <repo> <pr>`, named in scripts/allow/stage-2/findings-port.md (P14). Delete findings() and fail_lines() and the dispatch arm. Marker bin/ported/findings. Body fixture fx_findings_body, two-tree, as dataset-switch's fx_dataset_body is (board/stories/dataset-switch.md:20), both trees running the same command: on a tree without bin/ported/findings it runs `swarm.sh findings <repo> <pr>`, the bash; on a tree with it, the tree's binary directly as `findings <repo> <pr>`, with the environment bash's frame hands binary_run (the SWARMDEV_ frame, and PATH and the gh shim's variables as swarm.sh sets them), never through swarm.sh, whose frame starts awk (port-frame's). So stdout, stderr, exit, files and calls are all compared, nothing is dropped, and nopy-expect's kept stdout holds the line. A fixture that runs nothing on one tree cannot match. It sets FX_EXPECT to the `<full>#<n> at <sha7>` line (nopy-expect). tests/nopy_list.txt gains `findings_body python3 awk sed perl`. docs/port/exit-codes.tsv's findings rows name the Go, and :88's none names fx_findings_bad.

**Done when:**
- (1) tests/diff_run.sh --base <base> <head> on fx_findings, fx_findings_no_scan, fx_findings_diff_refused, fx_findings_bad and fx_findings_body shows no difference, except the missing-argument lines scripts/allow/stage-2/findings-port.md names, each with its reason. A regression is never allowed: a lost row or line, a changed figure or a changed exit is fixed, never allowed.
- (2) tests/nopy_test.sh passes with its line, and goes red on a worktree copy without .git when the entry starts `python3 -c 1`.
- (3) tests/fail_lines_test.sh passes. Its mutation proofs, repeated on the Go on a worktree copy without .git: red when TestMain counts as a test, when a removed test line no longer exempts it, and when a FAIL line with a new file's bare name no longer covers it. The PR quotes the FAIL lines.
- (4) go test ./... and scripts/select-tests.sh --run pass.
