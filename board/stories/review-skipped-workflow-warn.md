---
kind: code
status: ready
fix: true
touches: [internal/merge/expected.go:skipped types, internal/merge/expected_test.go:skipped types case, docs/reference-merging.md:expected workflows]
estimate_lines: 100
---

# wait-pr and merge say when a PR workflow never runs on the head

Filed from https://github.com/ashourixyz/swarm-dev/issues/1939. internal/merge/expected.go (around lines 39 to 41) leaves out a pull_request workflow whose `types:` lacks `opened` or `synchronize`, so wait-pr and merge pass a later head with no run of it, and a review can pass a head the security-review workflow never checked.

Change: when such a workflow is left out, wait-pr and merge print `not run on <sha7>: <workflow> (its types skip synchronize)` once per head, and the review agent's hand-off quotes it. The wait itself is unchanged. Any bash or Python this touches moves to Go in the same PR, as the user asked in the v0.45.0 retro.

**Done when:**
- (1) A Go test: a workflow with `types: [opened]` on a later head gives the line; one with synchronize gives none. A repo with no such workflow, or no workflows at all, gets no line and no change to the wait.
- (2) Breaking the rule turns it red; the PR quotes the `--- FAIL:` line.
- (3) docs/reference-merging.md names the line. go test ./... and scripts/select-tests.sh --run pass.
