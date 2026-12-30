---
kind: code
status: ready
epic: bash-tests-lead
port: true
depends_on: []
touches: [tests/wait_lead_agents_test.sh, tests/wait_lead_lines_test.sh, tests/wait_lead_refused_test.sh, tests/wait_lead_review_test.sh, cmd/swarm/moved_lead_queue_lines_test.go, cmd/swarm/moved_lead_queue_test.go:movedLeadQueueGh, cmd/swarm/lead_wait_test.go:signals from outside, cmd/swarm/lead_docs_wait_test.go, cmd/swarm/lead_queue_test.go:the comment on wait_lead_agents_test.sh, internal/usage/usage_test.go:uncalibrated then calibrated, internal/prqueue/testdata/heads/cases.tsv:hg-no-workflow-run, internal/prqueue/testdata/heads/gh.tsv:hg-no-workflow-run, internal/prqueue/testdata/heads/expected.tsv:hg-no-workflow-run, docs/reference-lead.md:the held: sentence that names wait_lead_refused_test.sh, cmd/swarm/review_agent_test.go:SWARM_START_TRY]
estimate_lines: 325
---

# wait --lead's polls print each kind of line in Go tests, and four bash tests are gone

**Scope:**

Delete these bash tests and put a Go test in place for each case no Go test has.

## tests/wait_lead_agents_test.sh (339 lines)
Covered by Go:
- sign-blocked line rules -> TestLinesMatchBash (internal/leadagents/lines_test.go:257), TestLeadAgentLinesSignEntry (cmd/swarm/lead_agent_lines_test.go:59)
- reported: line, count, backlog exit -> TestLeadAgentLinesReportedEntry (cmd/swarm/lead_agent_lines_test.go:39), TestLinesMatchBash (internal/leadagents/lines_test.go:257)
- to-lead note once, again when first line changes -> TestQueueToLeadOnce (internal/leadagents/queue_test.go:218), TestQueueToLeadNotes (internal/leadagents/queue_test.go:195)
- review-agent restart matrix; a poll starts try 2 with its PR and SWARM_START_TRY -> TestLinesMatchBash (internal/noagent/lines_test.go:393), TestRestart* (cmd/swarm/restart_session_test.go, cmd/swarm/restart_test.go, cmd/swarm/restart_took_test.go, internal/leadstart/restart_test.go, internal/restart/restart_test.go, internal/resumestart/resumestart_test.go, internal/upgradeone/upgradeone_test.go), TestLeadWaitReviewRestartStarts (cmd/swarm/lead_wait_test.go:614), TestMovedLeadQueueReviewRestartLock (cmd/swarm/moved_lead_queue_pid_test.go:172)
- queue read failure keeps seen, wait-failed line -> TestLeadWaitQueueFaultKeepsSeen (cmd/swarm/lead_wait_test.go:368), TestQueueFailureEndsTheRun (internal/leadwait/leadwait_test.go:148)
- timeout line; new held story wakes a running conductor -> TestLeadWaitTimeout (cmd/swarm/lead_wait_test.go:217), TestLeadWaitHeldStory (cmd/swarm/lead_wait_test.go:189)
- signal exit codes, USR1 replaced -> TestSignalCodes (internal/leadwait/leadwait_test.go:309), TestUSR1InPause (internal/leadwait/leadwait_test.go:293), TestFailedWriteKeepsCode (internal/leadwait/leadwait_test.go:359), TestLeadWaitUsr1Replaced (cmd/swarm/lead_wait_test.go:515)
Left, to write in Go:
- cmd/swarm/moved_lead_queue_lines_test.go (new), one table on movedLeadQueue (cmd/swarm/moved_lead_queue_test.go:146), a board and the poll's exact output per row: a reported: line, a sign-blocked: line and a note: line, each printed by a poll (cmd/swarm/lead_queue.go:219-221, 435-442) and quiet on the next one.
- Same table: a poll with a new held story and a running conductor makes one herdr `agent list` and no pane read, and leaves the panes' records as they are.
- Same table: a story file that cannot be read ends the poll with wait-failed: and seen as it was. TestLeadWaitQueueFaultKeepsSeen has only the board-state file.
- cmd/swarm/review_agent_test.go: the review-agent entry reads SWARM_START_TRY from its environment. reviewAgentRun with SWARM_START_TRY=4 exits 1 with "SWARM_START_TRY is '4', not a try from 1 to 3; nothing was started" and starts no program (reviewAgentWire.startTry, cmd/swarm/review_agent.go:382, which no Go test runs). TestLeadWaitReviewRestartStarts has the poll that sets it, and TestStart (internal/reviewagent/start_test.go:193, testdata/review_start/start-try-2.case) what a try of 2 logs and starts.
- cmd/swarm/lead_wait_test.go, make TestLeadWaitUsr1Replaced's run a table (whole program): INT, HUP and TERM from outside exit 130, 129 and 143 with one wait-failed: line and no pid file left; HUP and USR1 with stdout closed keep those codes.

## tests/wait_lead_lines_test.sh (341 lines)
Covered by Go:
- a merged-ok event runs a heads pass at next poll, other polls none -> TestHeadsPassCadence (internal/leadwait/leadwait_test.go:205), TestHeadsPassEvery (internal/leadwait/leadwait_test.go:226)
- merge events (slug or URL, exact slug, one of two PRs, elsewhere) drop a story lines -> TestMergedRecorded (internal/prqueue/events_test.go:208), TestLinesFold (internal/leadlines/lines_test.go:166)
- PR gone / MERGED read drops conflict: or merge: line -> TestMovedLeadQueueGonePRsDropTheirLines (cmd/swarm/moved_lead_queue_prs_test.go:428), TestMovedLeadQueuePRLinesOverPolls (cmd/swarm/moved_lead_queue_prs_test.go:231)
- second herdr read before no-agent/no-review/idle line -> TestLinesHolds (internal/leadlines/lines_test.go:145)
- usage: line once per week past usage_warn_percent -> the rule: TestWarnLine (internal/usage/usage_test.go:229), TestWarnHolds (internal/usage/usage_test.go:251), TestWarnAtTheReset (internal/usage/usage_test.go:208), TestStraysAndUsageGates (internal/leadwait/leadwait_test.go:479)
- plan-stalled: line -> TestPlanLinesAsBash (internal/prqueue/plans_test.go:211)
- unpushed: line -> TestUnpushedMatchesBash (internal/leadagents/unpushed_test.go:186), TestUnpushed (internal/unpushed/unpushed_test.go:127)
Left, to write in Go:
- moved_lead_queue_lines_test.go, the same table: with usage_warn_percent set and a session log and reading past it, a poll prints the usage: line, and the next poll, SWARM_USAGE_EVERY=0, prints none (leadWaitWire.usage's arguments, cmd/swarm/lead_wait.go:561). If cmd/swarm/lead_wait_usage_test.go is on main, status-go-tests has put this there: name it and add only what it lacks.
- internal/usage/usage_test.go: a usage: line printed uncalibrated holds the week after a reading moves the week's start; one printed in an earlier week does not.
- cmd/swarm/lead_docs_wait_test.go (new), read through tellRepo: commands/swarm.md's `wait <agent>` arm names `swarm.sh wait --lead` and says to do the escalated step for a held: or escalated: line without waiting for next (wait_lead_lines_test.sh:332-341).

## tests/wait_lead_refused_test.sh (113 lines)
Covered by Go:
- stopped: line after the grace; told note; merge = human gets none -> TestStopsToldNote (internal/prqueue/stops_test.go:300), TestStopsAgainstBash (internal/prqueue/stops_test.go:181)
- merge: line for held refusals; costs money bare line -> TestReviewUnitsAgainstBash (internal/prqueue/review_test.go:269), TestHoldMoney (internal/merge/holds_test.go:46)
- refusal text for head not green / moved / base red / conflict / not ready -> internal/brief review_green and handoff goldens
Left, to write in Go:
- The same table in moved_lead_queue_lines_test.go, under merge = agent with conduct-e running: a stop note past its grace prints its stopped: line alone; a PR held for money, a protected path, unread files or dropped base lines prints its merge: line alone; under merge = human a stop note adds no line. Two or three rows are enough: internal/prqueue holds each text.

## tests/wait_lead_review_test.sh (204 lines)
Covered by Go:
- merge=human green wakes, red not; verdict per head -> TestReviewPassesAgainstBash (internal/prqueue/review_test.go:327)
- merge=agent drops plain review item; costs: money wakes -> TestReviewUnitsAgainstBash (internal/prqueue/review_test.go:269), TestReviewPassesAgainstBash (internal/prqueue/review_test.go:327)
- merge=agent timeout line -> TestLeadWaitTimeout (cmd/swarm/lead_wait_test.go:217), TestTimeoutLine (internal/leadwait/leadwait_test.go:272)
- first-read unread wakes once -> TestReviewLinesUnreadOnAFirstFailedRead (internal/prqueue/review_test.go:618), TestReviewLinesUnreadKeepsASeenMergeLine (internal/prqueue/review_test.go:645)
- hung workflow read is unread, never red -> TestHeadsLateGateIsUnread (internal/prqueue/heads_test.go:271), TestHeadsGateLockWaitEnds (internal/prqueue/heads_test.go:320)
- cached green re-read; re-run red dropped -> review_test.go rows heads-cached-*
- verdict dropped when item leaves review; held story+epic once -> review_test.go rows queue-no-verdicts-file, queue-stale-hold, heads-held-*, queue-held-*
- heads pass cadence -> TestHeadsPassCadence (internal/leadwait/leadwait_test.go:205), TestHeadsPassEvery (internal/leadwait/leadwait_test.go:226)
- two review items green both print; kept: line -> TestReviewLinesOverlap (internal/prqueue/review_test.go:565)
- HLD grants merge: no-review line -> TestGranted (internal/noagent/exit_test.go:269)
Left, to write in Go:
- Same table, over two polls: a review story whose head is red prints nothing, then green prints merge: and logs lead-woken once; ci_gate reads a green head once however many polls run, reads a new head, and keeps the green one after a poll whose `gh pr view` failed.
- Same table: `swarm.sh review` clears kept:, and the next poll offers merge:.
- internal/prqueue/testdata/heads (cases.tsv, gh.tsv, expected.tsv), case hg-no-workflow-run: a green check run on a head with a pull_request workflow and no run of it is not green, since the pass hands ci_gate the PR's base, number and file count.

## Also
- movedLeadQueueGh answers `gh pr view` with one fixed head: let a file under the root name it.
- docs/reference-lead.md:945 says wait_lead_refused_test.sh holds each: name the Go test. Comments that name these files: cmd/swarm/lead_queue_test.go:6.
- Leave the comment at cmd/swarm/no_agent_test.go:7, which names wait_lead_lines_test.sh too: no-agent-tests rewrites it.
- Keep tests/wait_lead_fixture.sh: four other tests load it.

Rules for every case. Delete the covered cases, never rewrite them. Before you delete one, break the rule and see the Go test named here go red; one break may serve every case that test holds. A test outside cmd/swarm runs its rule over stand-ins, so also break the line of cmd/swarm that hands the rule its input and run that command's cmd/swarm tests: if they all stay green, the case is left, so add a short in-process case for that line beside them. Standard library only (go.yml keeps go.sum empty, so no testify). Extend the named test's table where it has one. Write a stub program with writeExecutable, which holds ForkLock. In cmd/swarm a test in a moved_*_test.go file starts with TestMoved and no other test does; TestMoved tests run on Linux on each PR and in the queue, and on macOS on main only; the others run on macOS in the queue too. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv as it is: test selection skips a listed test that is gone. Leave docs/port-leftovers/ and comments in other bash tests as they are.

**Done when:**
- `git ls-files -- tests/wait_lead_agents_test.sh tests/wait_lead_lines_test.sh tests/wait_lead_refused_test.sh tests/wait_lead_review_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(wait_lead_agents|wait_lead_lines|wait_lead_refused|wait_lead_review)_test[.]sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv'` prints only comments in bash files that stay and cmd/swarm/no_agent_test.go:7.
- Each case under 'Left' has its Go test at the place the scope names, and the PR has a row for each: the break in the product, the bash test's FAIL line and the Go test's FAIL line under it, made in a worktree copy without .git. The breaks: unhook reported, sign or toLead in leadQueueRun; make startTry always give 1; hand the usage estimate an empty reading path; list herdr twice; drop a signal from leadSignals; forget the green heads between polls; pass ci_gate no file count; read usage-warned against the new week; print stopped: under merge = human.
- The PR has a table of the covered cases: each row names the Go test, a break and that test's FAIL line. One break may serve every case the test holds. For a rule whose named test is outside cmd/swarm, a row also gives the break in cmd/swarm's wiring of it and the cmd/swarm test that goes red.
- `go test` passes for each package changed, scripts/select-tests.sh --run passes, and CI is green.
- The PR gives, from CI's runs on main before and on this head after, each go-checks-shard's and go-checks-main's test step and the whole PR run, and main's latest macos-shard and merge-group times beside them. No test step on this head is over 5 min. The whole run is at most 10.3 min, or the PR names the wait for a runner that took it past.
