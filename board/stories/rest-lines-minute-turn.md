---
kind: code
fix: true
status: ready
depends_on: []
touches: [cmd/swarm/open_prs_rest_test.go:TestOpenPRsRestGivesTheSameLines]
estimate_lines: 20
easy: true
---

# The test that compares the REST and GraphQL lines passes when the minute turns between its two runs

TestOpenPRsRestGivesTheSameLines runs each read once by GraphQL and once by REST and compares the printed lines. The `queued` lines hold an age in minutes, so the test goes red when the clock minute turns between the two runs: `525853m` against `525852m`. It dropped PR 3363 from the merge queue in run 53086670228, and it can drop any PR.

- Compare the lines with the age taken out, in one place for every case of the test. Change no product code.
- Everything else in the lines stays compared: the PR, its branch, its state and its head.
- Check the file's other tests for the same compare of two runs, and fix those the same way.

**Done when:**

- With the two runs' ages a minute apart, the `queued` case passes. Put the plain compare back and it goes red.
- A REST line that loses its state or its head still turns the test red.
