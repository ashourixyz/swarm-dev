---
kind: code
status: ready
fix: true
risk: high
depends_on: [story-pr-draft-until-reviewed]
needs: story-pr-draft-until-reviewed (both change the review hand-off)
touches: [bin/lib/build.sh:bot_review_gate, internal/review/threads.go, internal/review/threads_test.go, docs/reference-building.md:review bots]
estimate_lines: 180
---

# A review pass and the merge lines wait for open review-bot threads

Filed from https://github.com/ashourixyz/swarm-dev/issues/1888. With codex on, the default, the review agent reads no bot comments (bin/lib/build.sh, near lines 1916 to 1926), and nothing in the code reads whether a PR's inline threads are resolved. So a pass, and the user's merge: line, can come with review-bot threads still open.

Change: a review pass, and the merge: and unmerged: lines, read the head's unresolved review threads (GraphQL reviewThreads, isResolved) opened by a bot account (a login ending `[bot]`, or one the board names in a setting), and hold the PR while any is open, naming each thread's path and first line, whatever the codex setting. Many repos have no review bot: there the gate reads nothing new to wait for and passes as today, and a thread a person opens never holds it. bot_review_gate's read moves to Go with it. Any bash or Python this touches moves to Go in the same PR, as the user asked in the v0.45.0 retro.

**Done when:**
- (1) Go tests with a gh stub: an unresolved bot thread holds the pass and names it; resolved threads pass; a PR with no threads passes; an unresolved thread a person opened does not hold it; a repo with no review bot passes with no wait.
- (2) Breaking the gate turns its test red; the PR quotes each `--- FAIL:` line.
- (3) docs/reference-building.md says it. go test ./... and scripts/select-tests.sh --run pass.
