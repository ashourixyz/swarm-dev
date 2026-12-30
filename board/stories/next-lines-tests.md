---
kind: code
status: ready
epic: bash-tests-lead
port: true
depends_on: []
touches: [tests/next_release_test.sh, tests/idle_epic_test.sh, tests/idle_ready_test.sh, tests/lead_blocked_test.sh, tests/idle_queue_test.sh, tests/next_watch_cache_test.sh, tests/lead_bottleneck_test.sh, internal/next/idle_test.go:epic boards table, internal/next/testdata/holds/board/stories/ag-blocked-code.md, internal/release/stage_test.go:git log count, cmd/swarm/next_lines_test.go, cmd/swarm/idle_docs_test.go, cmd/swarm/moved_watch_next_test.go:next after a watch]
estimate_lines: 325
---

# The lines next prints under its step are checked in Go, and seven bash tests are gone

**Scope:**

Delete these bash tests and put a Go test in place for each case no Go test has.

## tests/next_release_test.sh (523 lines)
Covered by Go:
- retro/release/patch choice, done retro counts only at origin/main, lowest done retro wins, board outside repo -> TestRelease (internal/next/release_test.go:395)
- commit with no PR is no fix; gh failing; non-x.y.z tag; caches; memo of another rule; hung gh cut at SWARM_NON_FIX_WAIT -> TestJudgeChange (internal/release/nonfix_rules_test.go:417), TestReleaseFixes (internal/release/fixes_test.go:254), TestReleaseStageSharedWait (internal/release/stage_test.go:507)
- own-repo patch rules: tests-only, port true listed/unlisted/rename, fix true, fix-main -> TestJudgeChange (internal/release/nonfix_rules_test.go:417)
- stages: held, malformed, deleted epic, child epic, staged story done, stage release names retro -> TestReleaseStage (internal/release/stage_test.go:327), TestStage (internal/next/stage_test.go:76)
- patch hold: group epic open, patch_batch, loop fix at once -> TestPatchHoldGroup (internal/next/patch_hold_test.go:118), TestPatchHoldBatch (internal/next/patch_hold_test.go:216), TestPatchHoldDefault (internal/next/patch_hold_test.go:245)
- unlisted: line -> the rule: TestUnlisted (internal/next/report_test.go:242); nextWire.unlisted is left, below
- lead Stop hook allows stop while patch held -> TestLeadStopSteps (cmd/swarm/lead_stop_test.go:521)
- no _reader process starts -> nothing left to check: the rules run in-process and internal/layers forbids process starts
Left, to write in Go:
- The change that names no patch alone (own_carried, added by #3166) is covered: internal/next/patch_hold_test.go, patch_kinds_test.go and patch_verdict_test.go.
- internal/release/stage_test.go, at the test that records git calls (:374-439): no `git log` when no release is due and one when one is. The survey calls this gone, but the count can still grow. If the test already goes red on a second read, say so and add nothing.
- cmd/swarm/next_lines_test.go (new): the first next with a release due and no .swarm/origin-repo writes nothing on stderr; status prints the release-held: line under Next and makes no `gh pr list --author` call.
- Same file: next with a GitHub origin and a stub gh prints one unlisted: line for the open PR no story or epic lists, and none for a story branch or a PR on a prs: line (nextWire.unlisted, cmd/swarm/next.go:1208, which no Go test runs).
- The arm check on the steps it records goes: next-steps-tests has it for every step of internal/next's table.

## tests/idle_epic_test.sh (249 lines)
Covered by Go:
- later epics, draft epic stage cases, active epic no-plan line, scope records -> TestIdle (internal/next/idle_test.go:65), TestIdlePlanLeadRunning (internal/next/idle_test.go:358)
- lead-done line and step why -> TestIdlePlanLead (internal/next/idle_test.go:343)
Left, to write in Go:
- internal/next/idle_test.go, one table over small temp boards beside TestIdle (:65): the dependency states of a later epic (cases e1 to e7); stage pinning (a later stage, a stage that is no version, a child draft, a done epic with a lower stage); what holds an active epic (e3, e4, e6, e7, e8); a scope-<epic>-2 record against scope-ex; the writing-epics marker outside a repo; a staged draft beside a draft with no hld:.
- cmd/swarm/next_lines_test.go: status passes the plan-epic step on, so the epic it names has no idle: line.
- cmd/swarm/idle_docs_test.go (new), read through tellRepo: each `idle: epic <epic> ...` quote in commands/swarm.md, and the lead-done quote in commands/swarm.md, commands/plan-epic.md and docs/reference-building.md, equals the line internal/next prints (idle_epic_test.sh:233-246).

## tests/idle_ready_test.sh (130 lines)
Covered by Go:
- ready story past queue_minutes gives the line; all hold/skip variants incl. hung git read -> TestIdle (internal/touchesrows/idle_test.go:246), TestIdleErrors (internal/touchesrows/idle_test.go:267)
- exit text of the line -> internal/touchesrows cases.json:165, unread_test.go:25
- idle line reaches next/stalls through the entry -> TestIdle (internal/next/idle_test.go:65)
Left, to write in Go:
- cmd/swarm/idle_docs_test.go, the same table: commands/swarm.md quotes the `idle: <story> is ready with no build` line as printed (idle_ready_test.sh:120-127).

## tests/lead_blocked_test.sh (125 lines)
Covered by Go:
- status blocked line suffix: by <dep>, no agent builds, kind: lead parent, operator:x -> TestGraphNamedCases (internal/graph/graph_test.go:241), TestReaderGraphForms (cmd/swarm/reader_graph_test.go:65)
- next's also: lead line for by-hand blocked kind: lead parent; none for after:, later/draft epic, escalated, agent parent -> TestHolds (internal/next/holds_test.go:76), TestStep (internal/next/step_test.go:46)
Left, to write in Go:
- internal/next/testdata/holds: add a blocked kind: code story that depends on ag-hand. TestHolds' expected rows stay as they are; they change if leadCandidate (internal/next/holds.go:358) stops checking the kind of a blocked story.

## tests/idle_queue_test.sh (97 lines)
Covered by Go:
- idle: line rule (blocked story whose dep shares no touches part) -> TestIdle (internal/touchesrows/idle_test.go:246), TestIdle (internal/next/idle_test.go:65)
- wait --lead prints it once, next poll quiet (LEAD_SEEN diff) -> internal/leadagents/queue_test.go + testdata/stuck/expected.tsv rows (queue-order; Idle producer)
- failed idle check keeps the seen idle: lines, one warning, no wake -> internal/leadagents testdata/stuck queue-idle-fail row in expected.tsv:4 (keeps 'idle: old one', warning 'the idle check failed ... the idle: lines the last poll saw stand')
- status prints idle: lines indented under Next; idle failure prints none, no blank line -> internal/status/report_test.go over testdata/report.json (idle line cases :740/:742, idle_fail :798)
- idle line gone once dep merged/readied (reconcile, unblock) -> TestIdle (internal/next/idle_test.go:65)
Left, to write in Go:
- cmd/swarm/next_lines_test.go: status prints `warning: the idle check failed` on stderr when that check fails (cmd/swarm/status.go).

## tests/next_watch_cache_test.sh (128 lines)
Covered by Go:
- the queued: line text and rules (green age, review agent, base merge, findings) -> TestMovedWatchNextQueued (cmd/swarm/moved_watch_next_test.go:927), TestNextQueuedLines (cmd/swarm/next_queued_test.go:35)
- a watch's moved head is read afresh -> TestMovedWatchNextMovedHeadIsReadAfresh (cmd/swarm/moved_watch_next_test.go:818)
- two watches share a poll's reads, cache off for a short poll -> TestMovedWatchNextTwoWatchesShareEachPollsReads (cmd/swarm/moved_watch_next_test.go:624)
Left, to write in Go:
- cmd/swarm/moved_watch_next_test.go, one test on movedWatchNextFx: a next after a watch's poll makes no check-runs or status read; with the shared cache off it makes its own; after the head moved it reads the new head.

## tests/lead_bottleneck_test.sh (104 lines)
Covered by Go:
- 1 busy past the limit + idle conductor + nothing startable gives the line -> TestBottleneck (internal/leadqueue/bottleneck_test.go:65)
- 2 builder started in window gives nothing -> TestBottleneck (internal/leadqueue/bottleneck_test.go:65)
- 3 no lead-stop line (lead_stop = off): caller pane is the lead, 28 min -> TestBottleneck (internal/leadqueue/bottleneck_test.go:65), TestLeadSession (internal/leadqueue/bottleneck_test.go:201)
- 4 release due on the wait's also: line gives nothing -> TestBottleneckLeadSteps (internal/leadqueue/bottleneck_test.go:174)
Left, to write in Go:
- cmd/swarm/next_lines_test.go: over a temp project with an events.tsv and a session log that shows the lead 30 min busy, next's bottleneck (cmd/swarm/next.go:1187) prints the line, and status prints the same.

## Also
- Keep tests/next_fixture.sh: the speed run's fixtures load it.

Rules for every case. Delete the covered cases, never rewrite them. Before you delete one, break the rule and see the Go test named here go red; one break may serve every case that test holds. A test outside cmd/swarm runs its rule over stand-ins, so also break the line of cmd/swarm that hands the rule its input and run that command's cmd/swarm tests: if they all stay green, the case is left, so add a short in-process case for that line beside them. Standard library only (go.yml keeps go.sum empty, so no testify). Extend the named test's table where it has one. Write a stub program with writeExecutable, which holds ForkLock. In cmd/swarm a test in a moved_*_test.go file starts with TestMoved and no other test does; TestMoved tests run on Linux on each PR and in the queue, and on macOS on main only; the others run on macOS in the queue too. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv as it is: test selection skips a listed test that is gone. Leave docs/port-leftovers/ and comments in other bash tests as they are.

**Done when:**
- `git ls-files -- tests/next_release_test.sh tests/idle_epic_test.sh tests/idle_ready_test.sh tests/lead_blocked_test.sh tests/idle_queue_test.sh tests/next_watch_cache_test.sh tests/lead_bottleneck_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(next_release|idle_epic|idle_ready|lead_blocked|idle_queue|next_watch_cache|lead_bottleneck)_test[.]sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv'` prints only comments in bash files that stay.
- Each case under 'Left' has its Go test at the place the scope names, and the PR has a row for each: the break in the product, the bash test's FAIL line and the Go test's FAIL line under it, made in a worktree copy without .git. The breaks: drop one hold from the idle rule; compare the stage as text; print the missing origin-repo file on stderr; hand Unlisted no prs: values; drop status's warning, its passed-on step or its bottleneck line; make next skip the poll cache or keep the old head's entry; change one quoted word in a doc.
- The PR has a table of the covered cases: each row names the Go test, a break and that test's FAIL line. One break may serve every case the test holds. For a rule whose named test is outside cmd/swarm, a row also gives the break in cmd/swarm's wiring of it and the cmd/swarm test that goes red.
- `go test` passes for each package changed, scripts/select-tests.sh --run passes, and CI is green.
- The PR gives, from CI's runs on main before and on this head after, each go-checks-shard's and go-checks-main's test step and the whole PR run, and main's latest macos-shard and merge-group times beside them. No test step on this head is over 5 min. The whole run is at most 10.3 min, or the PR names the wait for a runner that took it past.
