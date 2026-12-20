---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/release/nonfix_rules.go:port tests touches rule, internal/release/nonfix_rules_test.go, docs/reference-merging.md:the retro gate, docs/lead-by-hand.md:patch gate refusal]
estimate_lines: 120
easy: false
---

# The lead can take a patch past a missed tests/ touches line, with the reason on record

`swarm.sh merge --release` refuses a patch when a `port: true` PR changed a tests/ file its story's touches did not list at the base (internal/release/nonfix_rules.go, `unlisted`).
The story file is deleted when its PR merges, so the gap cannot be fixed afterwards, and the gate has no way through.
It refused v0.48.2 over #2256 (tests/test_cap_test.sh) and v0.48.3 over #2387 (tests/review_agent_test.sh), each a test change with no effect on behaviour.
Both times the user landed the release PR with `gh pr merge` by hand, outside the swarm's checks.
The user chose this way through on 2026-12-19, the first of the two options this story first offered.

The lead records the missed path in a board PR, as a trailer of its commit:

    Patch-touches: #<n> <path>

The gate lets `<path>` through for PR #<n> alone when that trailer is on a first-parent commit of the base between the tag and the release, whose PR came from a `board/` branch.
A commit may carry several such trailers.
A path with no trailer is still refused, and a change that is neither `port: true` nor a fix is never let through.
`merge --release` prints each trailer it used, so the reason is on record next to the release.
If `swarm.sh board-pr open` will not open a PR with no file change, say so in the PR and add the smallest record file it takes.

**Done when:**
- Go tests cover: a refused path let through by its trailer; a second path in the same PR, with no trailer, still refused; a trailer naming another PR not counted; a trailer on a commit from no `board/` branch not counted; a trailer from before the tag not counted. Each goes red with its rule broken, in a worktree copy without .git, and the PR quotes the FAIL lines.
- `merge --release` prints `accepted: #<n> <path> (Patch-touches in <commit>)` for each trailer it used, and a test shows it.
- docs/reference-merging.md's retro gate section and docs/lead-by-hand.md's patch-gate section say how to use it.
- gofmt -l . prints nothing; go vet ./..., go test ./..., the layer checks and scripts/select-tests.sh --run pass.
