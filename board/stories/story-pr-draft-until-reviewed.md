---
kind: code
status: blocked
risk: high
depends_on: [fail-lines-before-pr]
needs: fail-lines-before-pr (both edit the builder brief in bin/lib/build.sh)
touches: [bin/lib/build.sh:builder brief PR text, cmd/swarm/pr_ready.go, internal/review/ready.go, internal/review/ready_test.go, docs/reference-building.md:the PR, docs/method.md:who merges]
estimate_lines: 180
---

# Story PRs open as drafts and go ready only when their review passes

From the v0.45.0 retro (memory note swarm-scoping-and-manual-steps, and the user's rule to open a PR as a draft until its checks pass). Under `merge = human` the user merges a story PR as soon as it is green, often before its review ends: 4 of 4 PRs on 2026-11-30, and 3 of 4 trial PRs on 2026-10-05.

Change: the builder opens its story PR as a draft (`gh pr create --draft`). The review's pass marks it ready (`gh pr ready`) before `swarm.sh review` hands it on or merges it, through a new binary step, and swarm.sh merge marks a draft it may merge ready first. Board PRs are not story PRs and keep opening ready. Product code this touches under bin/ or hooks/ moves to Go in the same PR, as the user asked in the v0.45.0 retro. The only bash change is the brief's text, which holds no logic.

**Done when:**
- (1) Go tests with a gh stub: a pass of a draft PR marks it ready before the hand-off; a round with findings leaves it a draft; a ready PR is left as it is.
- (2) Breaking each rule turns its test red; the PR quotes each --- FAIL: line.
- (3) docs/reference-building.md and docs/method.md say story PRs open as drafts and when they go ready. watch, wait --lead and the queued: lines still see draft PRs; the PR names the test that shows it. go test ./... and scripts/select-tests.sh --run pass.
