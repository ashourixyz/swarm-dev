---
kind: code
status: ready
epic: bash-tests-delete
port: true
risk: high
depends_on: []
touches: [tests/step_up_signal_test.sh, tests/ladder_top_rung_test.sh, tests/tell_arms_test.sh, cmd/swarm/moved_step_up_test.go, cmd/swarm/top_rung_since.go:init comment]
estimate_lines: 210
---

# The bash tests of step-ups and the top rung are gone

**Scope:**

- Delete the three bash tests named below (572 lines). tell_arms_test.sh goes as it is. The other two have cases under **Write** that no Go test catches through the command. Names and line numbers are of main with #3162 and #3172 in it (3be885115). If a line moved, find the test by its name. Make every break in a copy of the worktree without `.git`.
- **Write** in a new cmd/swarm/moved_step_up_test.go, each test named TestMovedStepUp… (a moved_ file takes no other name):
- (1) From step_up_signal_test.sh: a table of `step-up s <why>`, `_step-up s <why>`, `step-up --resume s` and `restart s`, each stopped by TERM, INT and HUP while herdr's `agent start` hangs. step-up, --resume and restart exit 143, 130 and 129; _step-up exits 4 and says so. The three step-ups log one `step-up:failed s ok (exit N)` line, keep the marker closed and tell the listed conductor once; the resume tells no one; restart logs no failed line and leaves no marker. The resume and the restart free .swarm/locks/step-up-s.
- In (1), send the signal to a process group: start the test binary as the command with Setpgid, as movedCodexFx.start (cmd/swarm/moved_codex_test.go) does, over movedAgentsNew (cmd/swarm/moved_agents_test.go:124)'s project and stubs. Break: stopContext (cmd/swarm/step_up.go:122) and signalsKeptStopContext (cmd/swarm/restart.go:86) become context.WithCancel, one at a time.
- (2) From step_up_signal_test.sh, in every case of (1) and (3), checked before any cleanup of the test kills a child or removes a folder: the process group is empty within 60 s, and the run's own TMPDIR, an empty folder no other file goes in, is empty again. Break for the folder: the note's Remove (internal/stepup/note.go:85) is left out. Break for the group: the stop path starts a `sleep 90` it never ends.
- (3) From step_up_signal_test.sh: a TERM while herdr is still closing the old builder's pane: exit 143, one failed line, the marker kept and not closed, no `agent start`. TestStepUpStopLandsAfterTheClose (cmd/swarm/step_up_test.go:377) stops only after a close that failed. Break: as (1), for step-up.
- (4) From ladder_top_rung_test.sh:184-187: with `top_rung_rounds = 3`, the 2nd findings tell to a build on the top rung is sent and the 3rd is held. movedTellLadder (cmd/swarm/moved_tell_test.go) writes the ladder and the earlier rounds. Every other test of the command leaves the setting at 2. Break: the read at cmd/swarm/tell.go:541 becomes 2.
- **Go has it.** One row for each rule, with the Go test that holds it:
- step_up_signal_test.sh: what a stopped step-up leaves, with the stop made in process: TestStepUpStopMidStart (cmd/swarm/step_up_test.go:320), TestFailedTermStop (internal/stepup/failed_test.go:137), TestFailedPaneKept (internal/stepup/failed_test.go:122). A stopped resume: TestResumeStopped (internal/stepup/resume_test.go:151).
- step_up_signal_test.sh: a stopped restart frees its lock: TestRestartStopFreesTheLock (internal/restart/restart_test.go:83), TestStopMidStart (internal/restart/start_test.go:299).
- step_up_signal_test.sh: each signal's number, with (1): TestFailedStatus (internal/stepup/failed_test.go:155), TestStopContextCatchesEachSignal (cmd/swarm/signals_test.go:345).
- step_up_signal_test.sh: the note to a listed conductor: TestNoteListed (internal/stepup/note_test.go:92), TestStepUpNoteTellsAListedConductor (cmd/swarm/step_up_note_test.go:107).
- ladder_top_rung_test.sh: the second findings tell on the top rung holds the story, and what the hold writes: TestHoldHolds (internal/leadblock/toprung_test.go:93), TestGatesTopRung (internal/tellrounds/rounds_test.go:199), TestMovedTellQueuedTellEnds (cmd/swarm/moved_tell_test.go:629) (a top-rung hold takes them).
- ladder_top_rung_test.sh: a retry, a reset, a kept findings file: TestHoldRefusals (internal/leadblock/toprung_test.go:177), TestHoldKeptFindingsNotCopied (internal/leadblock/toprung_test.go:143), TestResetHeldKeepsAttempts (internal/reset/reset_test.go:108).
- ladder_top_rung_test.sh: which tells count: TestTopRungSinceRecorded (internal/eventreads/toprung_test.go:19), TestTopRung (internal/ladder/toprung_test.go:8), TestGatesTopRungBelow (internal/tellrounds/rounds_test.go:235).
- ladder_top_rung_test.sh: a story not held, and a hold that fails partway: TestHoldNotHeld (internal/leadblock/toprung_test.go:216), TestHoldPartway (internal/leadblock/toprung_test.go:262).
- ladder_top_rung_test.sh: a build below the top steps up: TestGatesStepUp (internal/tellrounds/rounds_test.go:246), TestGatesStepUpBelow (internal/tellrounds/rounds_test.go:267), TestTellLadderArmsOnlyWithALadder (cmd/swarm/tell_test.go:508).
- ladder_top_rung_test.sh: how next names the held story: TestFront (internal/next/front_test.go:88).
- tell_arms_test.sh, one row an entry. _review-round: TestReviewRoundsEntries (cmd/swarm/review_rounds_test.go:48).
- tell_arms_test.sh, _top-rung: TestTopRungEntry (cmd/swarm/top_rung_test.go:17). _top-rung-hold: TestTopRungHoldEntry (cmd/swarm/top_rung_hold_test.go:26).
- tell_arms_test.sh, _restart-session: TestRestartSessionPrintsTheID (cmd/swarm/restart_session_test.go:14). _stall-reads: TestStallReadsReads (cmd/swarm/stall_reads_test.go:142).
- tell_arms_test.sh, _findings-goal: TestFindingsGoalReply (cmd/swarm/findings_goal_test.go:35), TestMovedAgentsTriggers (cmd/swarm/moved_agents_test.go:668). _ladder-step: TestLadderStepRunsTheStepUpAsASwarmShOfItsOwn (cmd/swarm/ladder_step_test.go:81).
- tell_arms_test.sh, _top-rung-since and _conduct-epic: TestTopRungSinceRecorded, TestEpic (internal/conductor/conductor_test.go:57). No product code calls either entry, so the rule's test is enough; both entries stay, and a later story deletes them.
- **Also:** the comment at cmd/swarm/top_rung_since.go:12 names events_tail_lead_test.sh, which lead-wait-tests-delete deletes: name no test there.

**Done when:**
- `git ls-files tests/step_up_signal_test.sh tests/ladder_top_rung_test.sh tests/tell_arms_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(step_up_signal|ladder_top_rung|tell_arms)_test\.sh' -- . ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests/dropped_holds_cases'` prints nothing, but for lines in a bash test another story of this epic deletes.
- The PR has a table for each deleted file with one row for each rule or case it checks: the Go test and case that holds it, or the reason its subject is gone. Checks that one Go case holds share a row (a row for each `ok` line would pass GitHub's 65,536 characters). A check in no row, or one no named test holds, fails this: write it in Go, or keep the file and say so.
- Each case under **Write** has, for each break the scope gives it, two FAIL lines in the PR: the bash file's, run in the copy before the file goes, and the new Go test's. Where the scope says the bash never checked it, the Go FAIL line alone.
- Each row under **Go has it** has one break of its rule in the PR and the FAIL line it gives in a test the row names. Where the bash ran a swarm.sh command and the row's tests are all outside cmd/swarm, it also has the FAIL line of a cmd/swarm test once the command's call of that rule is cut (rows behind one call share that break; an entry the scope says nothing calls needs none). A break the bash catches and no Go test does is a case to write here. If such cases take the new Go past 300 lines, stop and tell the lead, who splits the story.
- `gofmt -l .` prints nothing, and go vet, errcheck, `make check`, go test over each changed package and `scripts/select-tests.sh --run` pass. No product code changes but a comment.
- The PR body gives each new test's own seconds (`go test -v`), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them. If the new tests would take one past it, stop and say so: the lead adds a shard to .github/workflows/go.yml.
