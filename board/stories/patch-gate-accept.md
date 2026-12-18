---
kind: code
status: later
fix: false
depends_on: []
touches: [internal/release/nonfix_rules.go:port tests touches rule, internal/release/nonfix_rules_test.go, docs/lead-by-hand.md:patch gate refusal]
estimate_lines: 120
easy: false
---

# The lead can take a patch past a non-fix refusal it has checked, with the reason on record

`swarm.sh merge --release` refuses a patch when any change since the tag is not a fix. For a `port: true` PR, that includes a change to a tests/ file its story's touches didn't list at the base (internal/release/nonfix_rules.go:198-206). The gate has no override. On 2026-12-18 it refused v0.48.2 because #2256 (plugin-starts-go) changed 4 GOCACHE lines in tests/test_cap_test.sh that its touches didn't name. The change had no effect on behaviour and had already merged, so the story can't be fixed now. The user had to land release PR #2377 with `gh pr merge` by hand, outside the swarm's checks.

Give the lead a way through that leaves a record, so a hand merge isn't the only way out. There are two options, and the user picks one before the build:
1. A story's later touches count when the commit that added the file to them names the merged PR. The lead adds the file to touches in a board PR, and the gate reads that.
2. An entry in a recorded list (one file per PR under board/, read like the allow entries) names the PR, the refused path and the reason. The gate lets that path through for that PR only, and the release body prints the entry.

Either way the gate still refuses every path that has no entry, and a non-port, non-fix change is never waved through. Option 2 adds a registry, so it is new behaviour and needs a minor. Option 1 may count as a fix.

**Done when:**
- Go tests cover the refused path let through by its record, a second unlisted path in the same PR still refused, and a record naming another PR not counted. Each goes red with its rule broken in a worktree copy without .git, and the PR quotes the FAIL lines.
- docs/lead-by-hand.md's patch-gate section says how to use it.
- gofmt -l . prints nothing; go vet ./..., go test ./..., the layer checks and scripts/select-tests.sh --run pass.
