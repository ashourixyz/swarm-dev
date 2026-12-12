---
kind: code
status: ready
fix: true
touches: [internal/next/holds.go:workLeft, internal/next/holds_test.go:lead hold case]
estimate_lines: 90
---

# A story under hold --lead is not an agent's work left

Filed from https://github.com/ashourixyz/swarm-dev/issues/1936. internal/next/holds.go workLeft (near lines 431 to 434) counts every ready story as an agent's and never reads the hold --lead events. So an epic whose only stories are lead-held keeps printing `reported: <epic> (<n> stories still an agent's), exit: swarm.sh conduct`, and the drive restarts its conductor again and again.

Change: AgentWorkLeft and AgentWorkCount leave out a ready story under hold --lead until hold --release. Any bash or Python this touches moves to Go in the same PR, as the user asked in the v0.45.0 retro.

**Done when:**
- (1) A Go test: an epic whose only story is lead-held gives no reported: line and no restart; after hold --release it does.
- (2) Breaking the rule turns it red; the PR quotes the `--- FAIL:` line.
- (3) go test ./... and scripts/select-tests.sh --run pass.
