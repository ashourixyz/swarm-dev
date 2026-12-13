---
kind: code
status: blocked
epic: lead-loop
fix: true
depends_on: [stopped-line-told, issues-2032-recheck]
needs: stopped-line-told: StopLines prints a note a running conductor has.; issues-2032-recheck (stage3-order): the v0.47.2 finding and the carriers it names; on the board only once stage3-order's board PR merges.
touches: [internal/prqueue/stops.go:UserMerges, internal/prqueue/stops_test.go:refused merge cases, internal/prqueue/review.go:ReviewItems, internal/prqueue/review_test.go:held refusal cases, tests/wait_lead_refused_test.sh, scripts/test-map.tsv:tests/wait_lead_refused_test.sh row, docs/reference-lead.md:§ The lead - the stop note paragraph]
estimate_lines: 220
easy: false
---

# A story PR whose merge was refused after review shows in wait --lead while its conductor runs

Needs stopped-line-told: StopLines prints a note a running conductor has. Needs issues-2032-recheck (stage3-order): its v0.47.2 finding and the carriers it names. That story is in stage3-order's plan (.swarm/stage3-order/lead-r3.json), not on main's board yet, and a slug not on the board reads as closed (internal/unblockscan/unblockscan.go:285-306). So this depends_on holds only once stage3-order's board PR has merged; until then the lead holds this story (the plan's lead steps). Issue 2032, the Go half (port-merge keeps the conductor's report, bin/lib/build.sh:155-160). On main a review agent whose merge is refused sends its conductor the stop note and stops (bin/lib/build.sh:1756-1803), which StopLines hid while that conductor ran; stopped-line-told ends that. Prove each refusal class reaches the lead within one poll, under merge = agent, with the conductor in an own pane: (a) the stop-note refusals: head not green twice, head moved, base merged red or conflict, not marked ready, each a stopped: line; (b) the held: refusals: money, protected path, a protected check unread or failed (hold=pr), dropped base lines, each a merge: line from the review rows. A class that prints nothing gets its fix here in Go: UserMerges (internal/prqueue/stops.go:100-126, this epic is its one owner) or ReviewItems (internal/prqueue/review.go:114-136). A gap in bash merge_rows (bin/lib/board.sh:1144-1157) is not fixed here: the PR names that class for merge-rows-go (port-merge), which stage3-order's order-status-rows-port writes. If issues-2032-recheck finds v0.47.2 already prints every class, the story lands only the tests, and the PR says so.

**Done when:**
- One test per class in (a) and (b), under merge = agent with the conductor listed in an own pane and no report, prints one line naming the story's slug on the first poll past the stop grace. A class whose gap is in bash merge_rows instead has the PR name it, with the line it lacks, for merge-rows-go, and gets no test here. The PR lists each class with the line it printed, or its carrier.
- A class that printed nothing on main and whose gap is in Go gets its fix, and its test goes red on a worktree copy without the fix; the PR quotes the FAIL line. If every class already printed, the PR says so and quotes issues-2032-recheck's finding.
- tests/wait_lead_refused_test.sh runs swarm.sh wait --lead 0 on a board with a running conductor and a refused merge's stop note, and checks the stopped: line. On a worktree copy with stopped-line-told's told skip restored it goes red.
- Under merge = human, a PR waiting on the user's merge still gets its merge: line and no stopped: line.
- scripts/test-map.tsv maps the new test. gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (the layer checks included) and scripts/select-tests.sh --run pass.
