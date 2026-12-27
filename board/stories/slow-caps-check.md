---
kind: lead
status: later
depends_on: []
touches: [board/stories/slow-caps-check.md]
estimate_lines: 0
easy: true
---

# Lead: a week of builder runs hits no cap on the four split test files

slow-test-caps (https://github.com/ashourixyz/swarm-dev/pull/2982) merged on 2026-12-27. On or after 2027-01-03, read `.swarm/test-runs.tsv` for reaps of review_agent_test.sh, diff_run_test.sh, nopy_test.sh and select_tests_test.sh, and of the parts split from them, since that merge while the machine was awake.

**Done when:** this file records the count for each. Any reap is filed as a fix: true story.
