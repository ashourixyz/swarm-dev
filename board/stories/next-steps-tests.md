---
kind: code
status: ready
epic: bash-tests-lead
port: true
depends_on: []
touches: [tests/next_test.sh, cmd/swarm/next_test.go:step boards and plan-unasked, cmd/swarm/next_board_test.go:TestNextBoardStep, cmd/swarm/next_front_test.go:front lines before the list, cmd/swarm/next_docs_test.go, internal/boardstate/epic_test.go:TestEpicReads, internal/hld/plan_test.go:TestPlanDue, internal/next/waiting_test.go:TestWaitingOnUser, internal/next/release_test.go:TestRelease, cmd/swarm/names_test.go:the comment on TestNameSlugEntry]
estimate_lines: 335
---

# next's step cases live in Go, and tests/next_test.sh is gone

**Scope:**

Delete these bash tests and put a Go test in place for each case no Go test has.

## tests/next_test.sh (1247 lines)
Covered by Go:
- empty board names /epic <title>; step arms plan-epic, plan-hld, hld, stage, gate, conduct, story, resume, escalated (reset or drop, impossible, one reset), collect, wait (auth, stuck, model, between), release, fix-main, no-agent, done; read failure stops next with a non-zero exit -> TestStep (internal/next/step_test.go:46)
- conductor with a report is collected; idle conductor waits; API error, model error, 529 and a later reply -> TestMovedWaitNextConductor (cmd/swarm/moved_wait_test.go:1055), TestMovedWaitAPIStop (cmd/swarm/moved_wait_test.go:716)
- also: lead lines, lead story holds epics c p x, finish front line, plannable epic before a working conductor's wait -> TestHolds (internal/next/holds_test.go:76), TestWorkLeft* (internal/next/holds_test.go), TestFront (internal/next/front_test.go:88)
- conductors started for other ready work while one works; the no-agent step runs conduct_ready -> TestMovedWaitNextStartsConductors (cmd/swarm/moved_wait_test.go:1122), TestConduct (internal/next/conduct_test.go:82), TestConductReady* (internal/next/conduct_test.go)
- built epic is conducted while its report is missing or stale and gets no step once the report is fresh; a finished epic's slug taken again by a committed new file is planned -> TestEpicReads (internal/boardstate/epic_test.go:288)
- draft epic rows: the lead sets it active (parent active or split, HLD grants epics, lead_epics = on), plain draft keeps /epic, staged draft, gate lists lead story beside draft -> TestTicketRecorded (internal/epicguard/ticket_test.go:278), TestWaitingOnUser (internal/next/waiting_test.go:63)
- draft HLD and README rows; HLD named with _ or . gets the rename row; ## Epics must be last, with the gate row; plan PR and finish PR awaiting merge rows -> TestWaitingOnUser (internal/next/waiting_test.go:63), TestPlanEpicsLast (internal/hld/plan_test.go:144)
- agreed HLD with no planned: is planned; with an epic carrying its hld: it is not planned again; outside the repo the writing-epics marker resumes it unless work started, an epic was finished or split, or a story names it -> TestPlanDue (internal/hld/plan_test.go:67), TestPlanResuming (internal/hld/plan_test.go:118)
- planned: with an empty value, quotes or only a comment is not planned; planned HLD with no epics left is finished -> TestRecorded (internal/graph/lists_test.go:128), TestNamedCases (internal/graph/lists_test.go:175), TestPlanDue (internal/hld/plan_test.go:67)
- epic dependency rules: open dependency, deleted, done, all stories in review, ready lead or blocked story holds, depends_on a story, later epic planned before the gate -> TestReady (internal/next/ready_test.go:71)
- plan-unasked: later epic planned unasked with and without stories, declined, refuses an epic that is not later, flag after the slug, second slug refused -> the rule: TestPlanUnasked (internal/planunasked/planunasked_test.go:51), TestWaitingOnUser (internal/next/waiting_test.go:63); the entry is left, below
- started one-off resumes; blocked, unknown-kind, operator, lead, verify stories are gates; one-off and active-epic ordering -> TestStep (internal/next/step_test.go:46), TestReady (internal/next/ready_test.go:71)
- close paused or cleared-on-error holds the story, next prints held line then escalated with the cause (not Fable), reset lifts it, a counted close clears the worktree so next offers story -> TestMovedCloseCauses (cmd/swarm/moved_close_test.go:982), TestMovedCloseBuild (cmd/swarm/moved_close_test.go:686), TestReset (internal/reset/reset_test.go:65), TestResetHeldKeepsAttempts (internal/reset/reset_test.go:108), TestFront (internal/next/front_test.go:88)
- status lists a plain lead story under Waiting on you, never an escalated or impossible one; impossible story's why -> TestWaitingOnUser (internal/next/waiting_test.go:63), TestImpossible (internal/leadblock/impossible_test.go:25)
- idle dependency lines: disjoint touches named; shared part, shared file other part, needs:, held by review, lead story, dependency in review are not -> TestIdle (internal/touchesrows/idle_test.go:246)
- idle project line: one out-of-scope finding deduped, deferred finding, filed rows dropped, board not in git, no later story offered, no idle beside a planning step, failed idle check warns and next exits 0 -> TestIdle (internal/next/idle_test.go:65), TestOpenAsBashRecorded (internal/findingsopen/open_test.go:227), TestRecord (internal/logfinding/logfinding_test.go:71)
- next into a closed pipe exits 0 with no warning -> TestNextFormReaderGone (cmd/swarm/next_forms_test.go:77)
- release arm: a fix: true change is a patch, a minor wants a retro and prints retro v1.3.0, release v1.3.0 quotes the retro covers line, a working conductor's wait still names the release -> TestRelease (internal/next/release_test.go:395), TestStepReleaseBehindWait (internal/next/step_test.go:241)
- stage arm: staged drafts of v1.3.0 with v1.2.0 tagged, later stage not named, tag not yet cut, v2.0.0, HLD without the epics grant, board outside the repo, open stage PR falls through to the gate, a merged stage PR's worktree row -> TestStage (internal/next/stage_test.go:76), TestWaitingOnUser (internal/next/waiting_test.go:63)
- recorded red main comes first; main-green of the same repo and base clears it, of another base does not; fix-main escalated goes to the lead; fix started is resumed; fix in review not named; check names stripped of control characters -> TestNextBoardStep (cmd/swarm/next_board_test.go:26)
- no-agent line: named before a working conductor's wait, named once via next-seen, wait --lead's seen file does not hide it, a fix-main or a failed ps keeps the named line, an unwritable next-seen still prints the step, a line that leaves and returns is named again -> TestSeen (internal/next/report_test.go:208), TestReport (internal/next/report_test.go:48), TestLinesMatchBash (internal/noagent/lines_test.go:393), TestNextBoardStep (cmd/swarm/next_board_test.go:26)
- status prints No agent first with the exit, step-up failed label, pane list failed, agent list failed, ps failed, outside herdr, ps read once and shared with Next -> TestStatusDepsInsideHerdr (cmd/swarm/status_test.go:230), TestStatusDepsOutsideHerdr (cmd/swarm/status_test.go:285)
- no-wait: line for a lost loop, none after a recent event from the caller's pane, none while a wait --lead process runs -> TestNoWaitLine (internal/next/nowait_test.go:137), TestNextNowaitAfterTheStep (cmd/swarm/next_nowait_test.go:32)
- took-over: line after the front lines and before the step, gone once the old lead stops -> TestNextTookOverLine (cmd/swarm/next_took_over_test.go:95), TestNextTookOverInNext (cmd/swarm/next_took_over_test.go:198)
- superseded session's next prints only the superseded: line; the lead's next prints its step -> TestNextLeadSuperseded (cmd/swarm/next_lead_test.go:90)
- the idle front line, held front line and conduct front line text and order -> TestFront (internal/next/front_test.go:88), TestFrontReportOutstanding (internal/next/front_test.go:428), TestFrontUncollected (internal/next/front_test.go:460), TestNextFrontReports (cmd/swarm/next_front_test.go:20)
Left, to write in Go:
- cmd/swarm/next_test.go, one table beside TestNextStepLeadHold (:191), over newNextWire, stepDeps and next.Step on temp boards: about 15 boards, one for each kind of step, so the readers stepDeps wires in are the real ones. Take in an unreadable .swarm/board-state file (the step fails, saying 'cannot read').
- cmd/swarm/next_test.go: planUnaskedRun (cmd/swarm/planunasked.go:32), which no Go test runs. On a temp board it writes `unasked_plan: declined <today>` for a later epic with --declined and prints its line; for an epic that is not later it exits 1 with the refusal and writes nothing.
- internal/boardstate/epic_test.go TestEpicReads: an epic file not yet committed whose slug a finished epic had is planned.
- internal/hld/plan_test.go TestPlanDue: an epic with `hld: h-2` does not make HLD h planned.
- internal/next/waiting_test.go TestWaitingOnUser: a ready story of kind verify, operator, Lead or two words is listed under Waiting on you.
- internal/next/release_test.go TestRelease: a board at the repo root, where a retros/*.md change is no release and retros/x.sh is one; board-only commits; no plugin.json; the tag missing; the tag not on origin/main. TestMergeReadsExcludes (cmd/swarm/merge_reads_test.go) has the exclude list itself.
- cmd/swarm/next_board_test.go TestNextBoardStep: a recorded red main is named with no gh call; next writes no .swarm/panes and logs no incident.
- cmd/swarm/next_front_test.go: the front lines reach stdout while herdr's agent list still hangs.
- cmd/swarm/next_docs_test.go (new), one table of {file, first line of the arm, phrases}, read through tellRepo (as TestMovedWaitStepInSwarmMd does): the phrases tests/next_test.sh pins in commands/swarm.md and commands/plan-epic.md at lines 253-260, 451-509, 685-697, 1115-1123 (docs/reference-lead.md too), 1181-1184 and 1201-1212. Add: every step word in internal/next/testdata/step/expected.tsv has an arm in commands/swarm.md (lines 1214-1227). The checks of the arm check itself (1229-1244) go.

## Also
- cmd/swarm/names_test.go:10 says 'next_test-style runs': reword it to name tests/agent_names_test.sh alone.
- Keep tests/next_fixture.sh: next_release_test.sh, tests/diff_fixtures_next.sh and tests/diff_fixtures_release_gates.sh load it for the speed run.

Rules for every case. Delete the covered cases, never rewrite them. Before you delete one, break the rule and see the Go test named here go red; one break may serve every case that test holds. A test outside cmd/swarm runs its rule over stand-ins, so also break the line of cmd/swarm that hands the rule its input and run that command's cmd/swarm tests: if they all stay green, the case is left, so add a short in-process case for that line beside them. Standard library only (go.yml keeps go.sum empty, so no testify). Extend the named test's table where it has one. Write a stub program with writeExecutable, which holds ForkLock. In cmd/swarm a test in a moved_*_test.go file starts with TestMoved and no other test does; TestMoved tests run on Linux on each PR and in the queue, and on macOS on main only; the others run on macOS in the queue too. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv as it is: test selection skips a listed test that is gone. Leave docs/port-leftovers/ and comments in other bash tests as they are.

**Done when:**
- `git ls-files -- tests/next_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(next)_test[.]sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv'` prints only comments in bash files that stay.
- Each case under 'Left' has its Go test at the place the scope names, and the PR has a row for each: the break in the product, the bash test's FAIL line and the Go test's FAIL line under it, made in a worktree copy without .git. The breaks: swap one reader in stepDeps; hand PlanUnasked a day in another layout; match hld: by prefix; drop an exclude; make a gh call for a recorded red; print the front lines after the list; delete an arm or a pinned phrase from commands/swarm.md.
- The PR has a table of the covered cases: each row names the Go test, a break and that test's FAIL line. One break may serve every case the test holds. For a rule whose named test is outside cmd/swarm, a row also gives the break in cmd/swarm's wiring of it and the cmd/swarm test that goes red.
- `go test` passes for each package changed, scripts/select-tests.sh --run passes, and CI is green.
- The PR gives, from CI's runs on main before and on this head after, each go-checks-shard's and go-checks-main's test step and the whole PR run, and main's latest macos-shard and merge-group times beside them. No test step on this head is over 5 min. The whole run is at most 10.3 min, or the PR names the wait for a runner that took it past.
