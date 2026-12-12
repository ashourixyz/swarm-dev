---
kind: code
status: ready
touches: [internal/faillines/unchecked.go:recorder tests, internal/faillines/unchecked_test.go:recorder case, cmd/swarm/fail_lines.go, bin/ported/fail-lines, bin/lib/build.sh:builder brief FAIL line text, docs/reference-building.md:mutation proofs, docs/reference.md:commands, AGENTS.md:Commands]
estimate_lines: 160
---

# Builders check their FAIL lines before the PR opens

Found in the v0.45.0 retro. `rules-unchecked` was the top recurring finding: 23 PRs in v0.45.0's window and 28 in v0.44.0's. Almost every one is a new test with no FAIL line in the PR body, which `swarm.sh findings` (internal/faillines' Unchecked) finds only once the PR is open and its review runs. Each costs a review round. Five more were declined as wrong or nits. Two of them (https://github.com/ashourixyz/swarm-dev/pull/1916's TestPRsRecord and https://github.com/ashourixyz/swarm-dev/pull/1925's TestMainRedRecord) are flag-gated recorders that skip unless a -...-record flag is set, so they guard no rule.

Change:
- A new binary command `swarm.sh fail-lines <body-file>`, run in the builder's worktree. It runs Unchecked on the diff from the merge base with origin's base to the working tree, with the stacked parents' diffs as findings reads them, and on the body file's text. It prints the same `rules-unchecked:` lines, one per test, and exits 1 when there are any, 0 when none. It changes nothing.
- Unchecked skips a Go test whose body starts by skipping unless a flag is set (a recorder): it needs no FAIL line.
- The builder brief's FAIL-line paragraph says to run `swarm.sh fail-lines <body-file>` before `gh pr create` and before each push that adds a test, and to fix every line it prints. That paragraph is text in bin/lib/build.sh. Changing its text is the only bash change, as it holds no logic.

New logic goes in Go, as AGENTS.md says. Any bash or Python logic this touches moves to Go in the same PR.

**Done when:**
- (1) Go tests: a worktree diff adding TestX with a body lacking `--- FAIL: TestX` prints its line and exits 1; with the line it prints nothing and exits 0; a flag-gated recorder test needs no line; a stacked parent's test needs none.
- (2) Breaking each rule turns its test red; the PR quotes each `--- FAIL:` line. This PR's own body passes `swarm.sh fail-lines`.
- (3) docs/reference-building.md and docs/reference.md name the command. AGENTS.md's Commands list gains its line.
- (4) scripts/select-tests.sh --run, go test ./..., go vet and the diff-run job pass.
