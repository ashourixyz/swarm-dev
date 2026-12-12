---
kind: code
status: ready
fix: true
touches: [bin/lib/merge.sh:merge methods read, internal/merge/methods.go, internal/merge/methods_test.go]
estimate_lines: 120
---

# swarm.sh merge retries its read of the repo's merge methods

From the v0.45.0 retro (memory note swarm-dev-ci-red-handover-check-shared-timeout). swarm.sh merge gave up on "gh cannot read ... merge methods" twice with no retry, and the PR sat 8 hours. That read (bin/lib/merge.sh, near line 1864) is a plain `gh repo view`, not the net_read path that tries 3 times on a network failure.

Change: Product code this touches under bin/ or hooks/ moves to Go in the same PR, as the user asked in the v0.45.0 retro. The merge-methods read moves to internal/merge as a binary form, with 3 tries on a network failure as net_read gives, and bash's read calls it. A refusal that is not a network failure still fails at once.

**Done when:**
- (1) Go tests: a stub that fails once on the network, then answers, returns the methods; three failures fail with the read's line; a non-network error fails at once.
- (2) Breaking the retry turns its test red; the PR quotes each --- FAIL: line.
- (3) The bash read is gone and runs the binary form; its docs/port row is added. go test ./... and scripts/select-tests.sh --run pass.
