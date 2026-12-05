---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing unmerged: eventsoutcome.Outcome, report.AgentName and Store.Stat are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/outcomesjoin/waits.go, internal/outcomesjoin/waits_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: outcomes_join.py's review times and its held, ready-wait and green-to-review minutes

Go that nothing runs yet (P10; oj-switch switches it). internal/outcomesjoin gains the readers behind the review times, held_min, ready_wait_min and green_to_review_min, rule for rule:
- OpenAt and the named reviews (:141-161): an `ok (<PRs>)` review names its PRs; a bare ok goes to the slug's one open PR, else to none;
- the board log's status parse, given the log's text (:186-193): +status: ready or blocked per story path, at the commit's time. oj-go-join hands it recurring-go-git's BoardLog output;
- the ok-line readers (:194-209): unblock, conduct, report with its time, close by agent name, review-agent and review-agent:next with ok or `ok (round <n>)`;
- RunEnds (:211-217): the backlog's two names, with SWARM_BACKLOG_CONDUCTOR passed in, and the report file's mtime through Store.Stat;
- ReadyTime, Held and ReadyWait (:219-245), and GreenToReview (:106-116).
Lines are read as Python's text mode reads them: errors='ignore', and \r\n and \r end a line too. outcomes_join.py runs its whole report at import, so its functions cannot be called alone. A Go table pins each case to the value the Python body gives over the same inputs, so the test starts no python3 and outlives the .py; the PR shows how it ran the Python. Cases: a ready then a block before the start, a build after its run ended, a run ended by a close and by a report file, the backlog's old and new conductor names, a bare-ok review with one and with two open PRs, a round start before green, a status line outside stories/.

**Done when:**
- (1) The Go test passes over those cases, each expected value as the Python gave it; the PR quotes the run. (2) On a worktree copy without .git it goes red when Held ignores a block between ready and start, when RunEnds drops the report file's mtime, and when a bare-ok review with two open PRs goes to one of them. The PR quotes the FAIL lines. (3) go test ./... and scripts/select-tests.sh --run pass.
