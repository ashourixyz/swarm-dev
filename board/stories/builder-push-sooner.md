---
kind: code
status: ready
fix: true
touches: [bin/lib/build.sh:review_tests_rule, docs/reference-building.md:tests, tests/review_agent_test.sh]
estimate_lines: 100
easy: true
---

# A builder pushes once its mapped tests pass, and leaves a long local run to CI

From the v0.33.0 retro. Between v0.32.0 and v0.33.0, 513 local test-file runs were killed at their time limit, over 73 files. On a slow machine a builder's mapped run (`scripts/select-tests.sh --run`) can take hours: on 2026-12-04 the review-agent-no-codex builder waited over 2 hours on 97 files before the lead told it to push. CI's sharded run is the gate.

The builder's brief (`review_tests_rule` in bin/lib/build.sh) says: run the mapped tests in the background; once the files for what you changed have passed, or the run has gone on for `stall_minutes`, push and open the PR without waiting for the rest; say in the PR body which files had passed and that the run was still going; if a later file fails, fix it and push.

**Done when:**
- A builder's brief contains the push-once-mapped-files-pass sentence, naming `stall_minutes`, and tests/review_agent_test.sh pins it.
- The test fails when the sentence is removed.
