---
kind: code
status: ready
fix: true
touches: [bin/lib/build.sh:review_brief, tests/review_handoff_gaps_test.sh:undecided input]
estimate_lines: 80
---

# Stop a review when the PR says an input it needs is undecided

Fixes https://github.com/ashourixyz/swarm-dev/issues/2092. Brought into v0.48.0 by the user on 2026-12-14. This is a change to an agent's brief, which AGENTS.md allows in place. port-review-agent's brief stories carry it: the lead adds a keep line to review-brief-fixtures once this merges.

A review passed and handed over a PR whose README said a runtime input it needs was "not decided yet". It merged, and its pods cannot start. The pass criteria in `review_brief` (bin/lib/build.sh:1892, touches and Done when at :1956-1961) say nothing about an input the PR leaves open.

Add one paragraph to `review_brief` after :1961: when the PR's body, its docs or its code comments say a value or resource it needs is undecided, left for the lead, or made by nothing yet, the agent checks that a story on the board supplies it and that the PR's story depends on that story. Otherwise it does not pass the PR: it stops with `stopped: <the input> is not supplied by any story <slug> depends on`, in the form at :2006-2012. With codex on the agent never reads the diff (:1821), so the check reads the PR body and the files the PR's description names, not the code.

**Done when:**
- A tests/review_handoff_gaps_test.sh check (its `has` form at :78-80): the brief names the undecided-input rule and its `stopped:` line. Falsified by removing the paragraph: red.
- docs/reference-building.md's review section says it in one sentence.
