---
kind: code
status: ready
epic: reliability
touches: [internal/outcomesjoin/phases.go:TimeInState, internal/outcomesjoin/phases.go:piece allocator, internal/outcomesjoin/phases_test.go:spans cases, internal/outcomesjoin/join.go:headTail, internal/outcomesjoin/join.go:build.line, tests/outcomes_test.sh:last column check, tests/time_in_state_test.sh:header tail check, docs/reference-logs.md:§ Logs and outcomes phase columns paragraph, scripts/allow/stage-3/review-wait-spans.md]
estimate_lines: 170
easy: false
---

# outcomes gives each PR's review-wait pieces as one column, cut by TimeInState's own code

The split of review wait needs the stretches TimeInState gives to review_wait (internal/outcomesjoin/phases.go:156-215; precedence fixing > ci > review_wait > merge_wait). Only the join has them: outcomes' rows carry minutes alone, and a flow section cannot rebuild them, as the PR's creation, head checks and commits come from outcomes' own PR read. So add one outcomes column, review_wait_spans, after green_to_review_min. It lists each review_wait piece as `<from>-<to>`, in whole minutes after the build's start, joined by `;`, with the cut points rounded as TimeInState rounds them, so the pieces sum to review_wait_min exactly. It is empty where review_wait_min is empty. Export the piece allocator TimeInState uses (each piece between two cuts goes to the phase that covers its middle, by precedence, cut points rounded from the start) and have TimeInState call the exported form, so review-wait-section cuts review wait the same way and its parts telescope to the same sum. No other new column: the five part columns of round 1 are not needed. Appending a column breaks two pins of the last column: tests/outcomes_test.sh:97-100 and tests/time_in_state_test.sh:92; move both to name the new last column. Name the header and row changes in scripts/allow/stage-3/review-wait-spans.md for outcomes' diff fixtures. outcomes-pr-cache-widen and outcomes-merge-fields (gh-budget) touch internal/outcomes/meta.go, not this package.

**Done when:**
- A Go test in internal/outcomesjoin: on every phases test row, the review_wait_spans pieces sum to review_wait_min to the minute, and the check goes red when one piece is left out.
- Moving a review event in a test row moves review_wait_min and the spans together, since both come from one cut.
- TimeInState's output is unchanged on every existing test (go test ./internal/outcomesjoin/ and tests/time_in_state_test.sh green) now that it calls the exported allocator.
- A row with no review_wait_min has an empty review_wait_spans, and the doc says what empty means.
- tests/outcomes_test.sh's last-column check and tests/time_in_state_test.sh's header-tail check name review_wait_spans.
- docs/reference-logs.md's outcomes phase-columns paragraph names review_wait_spans, its form and what an empty value means.
