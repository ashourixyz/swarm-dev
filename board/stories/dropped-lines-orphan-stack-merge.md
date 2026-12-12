---
kind: code
status: ready
fix: true
risk: high
touches: [internal/merge/dropped_reads.go:merged parent, internal/merge/dropped_reads_test.go:orphan stack merge case, docs/reference-merging.md:dropped lines]
estimate_lines: 140
---

# dropped-lines can check a merge of a parent branch that no merged PR holds

Filed from https://github.com/ashourixyz/swarm-dev/issues/1935. A merge of a merged parent's branch is checked against the parent's squash (https://github.com/ashourixyz/swarm-dev/pull/1150, internal/merge/dropped_reads.go lines 166 to 184). When no merged PR lists the merge's second parent, as after a parent branch was rewritten, the check stops (near line 187) on every review, and only a force-push clears it.

Change: the stop line names the second parent and the PRs gh listed for it. When the story's merged parent's squash commit holds the tree that merge brought in, the merge counts as checked. Otherwise the stop stays. Any bash or Python this touches moves to Go in the same PR, as the user asked in the v0.45.0 retro.

**Done when:**
- (1) Go tests: an orphan merge whose tree the parent's squash holds passes; one whose tree differs still stops, naming the commit and the PRs listed.
- (2) Breaking each rule turns its test red; the PR quotes each `--- FAIL:` line.
- (3) docs/reference-merging.md says it. go test ./... and scripts/select-tests.sh --run pass.
