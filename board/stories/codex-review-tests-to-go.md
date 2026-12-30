---
kind: code
status: ready
epic: bash-tests-builds
port: true
depends_on: []
touches: [tests/codex_test.sh, tests/codex_off_test.sh, tests/codex_rate_limit_test.sh, tests/handover_test.sh, tests/diff_fixtures_handover.sh, internal/codexreview/refusals_test.go, internal/codexreview/output_test.go:TestOutputRecordedKinds, internal/codexreview/testdata/output/bash.tsv, internal/codexreview/testdata/output/retry-500.log, internal/adapter/herdr/codex_group_test.go, cmd/swarm/moved_codex_review_test.go, internal/handover/restore_test.go]
estimate_lines: 230
---

# The bash tests of codex-review and of a handover are Go tests

**Scope:**

### tests/codex_test.sh (578 lines)
Covered:
- codex past its limit: TestMovedCodexSlow (cmd/swarm/moved_codex_test.go:506); a codex that traps TERM, a frozen or deep tree, a reused pid: TestStopCodexTrapsTerm (internal/codexreview/stop_test.go:242), TestFrozenStopsBeforeEachRead (internal/codexreview/stop_test.go:204), TestFrozenDeeperThanPasses (internal/codexreview/stop_test.go:214), TestStopLingeringChild (internal/codexreview/stop_test.go:251), TestStopScaledGrace (internal/codexreview/stop_test.go:260)
- a child that holds codex's output: TestStartCodexHeldPipeEndsAtGrace (internal/adapter/herdr/codex_test.go:140), TestStartCodexBlockedOutEndsAtGrace (internal/adapter/herdr/codex_test.go:172)
- its log folder, stdin and exit code: TestStartCodexLogsAndCopiesMergedOutput (internal/adapter/herdr/codex_test.go:83), TestReviewRemovesItsFolder (internal/codexreview/review_test.go:99)
- its arguments and findings=N: TestReviewFindings (internal/codexreview/review_test.go:66); the story prompt: TestPromptRecorded (internal/codexreview/prompt_test.go:80)
- usage limit, rate limit, unreachable, failed, approval prompt: TestAfterTable (internal/codexreview/after_test.go:44), TestKeepTail (internal/codexreview/after_test.go:139), TestOutputMatchesBash (internal/codexreview/output_test.go:52), TestMovedCodexQuick (cmd/swarm/moved_codex_test.go:567)
- builder_codex and the bot line in briefs: TestRules (internal/brief/rules_test.go:67), TestDraftRule (internal/brief/story_test.go:258), TestReviewBriefGates (internal/brief/review_test.go:98)
- a codex pane's flags: TestArgs (internal/codexstart/args_test.go:10), TestCodexArgs (internal/agentenv/args_test.go:88); role= and slug=: TestFieldsRecorded (internal/agentnames/fields_test.go:31), TestFields (internal/framefields/fields_test.go:61)
- `no binary`, and the helper that drops SWARM_STORY: they check nothing the product still has, so they go with no Go test
Left, internal/codexreview/refusals_test.go (Review, internal/codexreview/review.go:140-240), over fake Deps whose start of codex fails the test:
1. SWARM_PR as `o/r#12`, `.../pull/12x`, `.../pull/12 x` and `https://example.com/o/r/pull/12`; a bad slug; no story file; a story with no Done when. Each dies with its message and codex never starts.
2. A temp folder that cannot be made (internal/codexreview/review.go:173) fails before codex starts.
3. SWARM_CODEX_SECONDS and SWARM_CODEX_GRACE as `2.5` or `x` are ignored (reviewSeam, internal/codexreview/review.go:199). SWARM_SLEEP_SCALE quickens the polling, never the timeout.
4. A findings log it cannot read gives the plain prompt and `swarm: cannot read ...` on stderr.
Left, internal/adapter/herdr/codex_group_test.go:
5. codex runs in the caller's process group, so a KILL of the group takes it.
Left, cmd/swarm/moved_codex_review_test.go (TestMovedCodexReview...), whole-program, on movedCodexProject (cmd/swarm/moved_codex_test.go:136):
6. TERM to a codex-review whose codex traps TERM: it exits, no process is left, and the events line says interrupted. TestMovedCodexInterrupted (cmd/swarm/moved_codex_test.go:709) holds this only for the fallback reviewer.
### tests/codex_off_test.sh (116 lines)
Covered:
- codex = on, and the brief's text with codex on and off: TestRules (internal/brief/rules_test.go:67), TestReviewBriefGates (internal/brief/review_test.go:98), TestReviewTail (internal/brief/review_tail_test.go:42), TestReviewBriefEntry (cmd/swarm/review_brief_test.go:51)
- the bot gate and its bounded wait: TestGatesNameTheirCommands (internal/review/botreview_test.go:96), TestBotWaitEndsOnABotReviewOfTheHead (internal/review/botreview_test.go:53)
Left:
7. internal/codexreview: Codex "off" prints `codex skipped: off`, exits 0, gives the field codex=off and starts no codex (internal/codexreview/review.go:157), with a story and with none.
8. cmd/swarm, in the file of case 6: `codex = off` in the config reaches that branch, and the events line has codex=off. builder_codex = off leaves a plan review running.
### tests/codex_rate_limit_test.sh (182 lines)
Covered:
- a rate limit, its incident and exit code: TestMovedCodexQuick (cmd/swarm/moved_codex_test.go:567), TestOutputMatchesBash (internal/codexreview/output_test.go:52); quoted or far-up words: the same table's limit-quoted.log
- the fallback review: TestOutputWhy (internal/codexreview/output_test.go:116), TestFallbackBriefRecorded (internal/codexreview/fallback_test.go:325), TestMovedCodexFallbackReviews (cmd/swarm/moved_codex_test.go:656); the kept tail: TestKeepTail (internal/codexreview/after_test.go:139)
- the briefs' text: TestRules (internal/brief/rules_test.go:67), TestMovedCodexBriefs (cmd/swarm/moved_codex_test.go:746)
Left, internal/codexreview:
9. codex exits 0 with a rate-limit line in its last 5 lines: no incident, no fallback (internal/codexreview/review.go:368-371).
10. A retry limit on a 500 is no rate limit: add its log and row to testdata/output, and its kind to TestOutputRecordedKinds (internal/codexreview/output_test.go:93).
### tests/handover_test.sh (321 lines)
Covered:
- what is copied, scrubbed, skipped and kept: TestWrite (internal/handover/handover_test.go:171), TestCopyTree (internal/handover/copy_test.go:428), TestKept (internal/handover/copy_test.go:235), TestScrub (internal/handover/names_test.go:170), TestCredentialNamed (internal/handover/names_test.go:152), TestLocalWhy (internal/handover/names_test.go:162), TestReadable (internal/handover/names_test.go:235)
- refused folders, whose panes: TestReport (internal/handover/report_test.go:225), TestKnownSlugs (internal/handover/slugs_test.go:247), TestOwnPanes (internal/handover/slugs_test.go:323)
- the entry: TestHandoverEntry (cmd/swarm/handover_test.go:89), TestHandoverNeedsBoardPaths (cmd/swarm/handover_test.go:147), TestHandoverCopyFailure (cmd/swarm/handover_test.go:131); RESTORE.md's text: TestNotes (internal/handover/notes_test.go:98)
Left, internal/handover/restore_test.go:
11. Run RESTORE.md's own sh blocks (internal/handover/notes.go:260-275) in a fresh clone: the board files are the same, .swarm/ is copied, the memory folder lands where it says, and modification times are kept.

Also in this PR: tests/handover_test.sh:284 is the last test that sources tests/diff_fixtures_handover.sh. If tests/speed_run.sh is gone from main, delete the fixture file here. If it is still there, keep the file, which the speed run sources by glob, and reword its comment at :3; the speed-run-out epic deletes it later. Leave the comments in tests/config_test.sh:681 and tests/test_helpers.sh:145, which other epics delete, and the test data in internal/touchesrows/files_test.go:33.

For every file above:
- Delete the bash file in this PR, with its Go tests in place. A helper under tests/ stays: others may source it.
- Leave its name in scripts/test-map.tsv and tests/select_tests_test.sh: the selector skips a test that is gone (#3173), and that test makes a stand-in for each name the map lists.
- Leave the names too in docs/port-leftovers/, board/, testdata/, tests/fixtures/ and tests/dropped_holds_cases*: they are records.
- Fold cases into tables. Write a stub program with writeExecutable, which holds ForkLock. A case that needs herdr sets HERDR_ENV=1 itself. Write no new SWARM_ name in a comment.
- macOS: a TestMoved test, in a moved_*_test.go file, runs on Linux on each PR and in the queue, and on macOS on main only. The other new tests run on macOS in the queue too, so keep them quick.

**Done when:**
- The bash files are gone: tests/codex_test.sh, tests/codex_off_test.sh, tests/codex_rate_limit_test.sh, tests/handover_test.sh. `git grep` finds their names only in the records and files the scope leaves.
- The PR has a table with a row for each numbered case: its Go test, a break in the product, and the FAIL line of both the bash test and the Go test under that break, taken in a copy of the worktree before the bash file went.
- The PR names, for each Covered line, the Go test on main that holds it; no break is asked. A line whose Go test is gone, or does not check it, becomes a case.
- With the `in.Codex == reviewOff` branch (internal/codexreview/review.go:157) removed, tests/codex_off_test.sh and the new internal/codexreview test both fail; the PR shows both.
- With `-p` taken out of the cp in RESTORE.md's block, tests/handover_test.sh and the new internal/handover test both fail; the PR shows both.
- `go vet ./...`, the packages this PR changes under `go test`, and `scripts/select-tests.sh --run` all pass.
- The PR gives the seconds its new tests take by themselves, and the four go-checks-shard times on its head beside main's last run. No shard passes 5 min (they took 155-193 s on 2026-12-30).
