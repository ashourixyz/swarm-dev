---
kind: code
status: ready
depends_on: []
touches: [internal/reviewagent/start.go:checks, cmd/swarm/review_agent.go:startDeps, internal/merge/gh.go:compareFiles, internal/merge/files.go:filesCompare, docs/reference-merging.md:hold from a passing error, docs/reference-building.md:swarm.sh review-agent command]
estimate_lines: 120
easy: false
---

# A PR over the 300-file limit is named when it is opened, not at the merge

`swarm.sh merge` cannot merge a PR that changes more than 300 files, not even on the user's yes. #3051 changed 397, passed CI and review, and then waited about 3 hours on 2026-12-28 for a yes that could not help (retro v0.50.0). Find the one place every story PR passes before its review starts, such as `review-agent`, and refuse there with the count and the words "split it", using the limit merge already holds.

**Done when:**
- A Go test gives a PR of 301 changed files and sees the refusal name the count, and one of 300 pass. The limit is one constant, shared with merge.
- docs/reference-merging.md says where the refusal comes.
