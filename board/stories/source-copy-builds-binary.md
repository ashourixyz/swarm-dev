---
kind: code
status: ready
fix: true
touches: [bin/lib/binary.sh:binary_ensure, tests/binary_test.sh:source copy case]
estimate_lines: 80
---

# A source tree with no .git builds its own binary

From the v0.45.0 retro (memory note swarm-dev-diff-run-local-gotchas). AGENTS.md tells builders to prove mutations in a copy of the worktree with no `.git`. In such a copy, bin/lib/binary.sh binary_ensure skips the build, since it builds only when `<root>/.git` exists. It runs a stale `./swarm` as it is, or with none it downloads the old release binary over a fresh build, so the proof tests old code.

Change: a root that has `go.mod` and `cmd/swarm/` builds from the tree as a checkout does, with or without `.git`, and rebuilds a `./swarm` older than the newest `.go` file under it. An installed plugin copy (no `go.mod`) keeps today's fetch. binary.sh is the bash that finds or builds the binary, so it stays bash; keep the change small.

**Done when:**
- (1) A test: in a copy with go.mod and cmd/swarm/ and no .git, the first swarm.sh call builds and makes no download (a curl stub that logs a call fails the case); a ./swarm older than a touched .go file is rebuilt; a copy with no go.mod still fetches.
- (2) Each rule broken turns its case red; the PR quotes the FAIL lines.
- (3) AGENTS.md's mutation-proof paragraph drops any step this makes needless. scripts/select-tests.sh --run passes.
