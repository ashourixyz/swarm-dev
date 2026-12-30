---
kind: code
status: ready
epic: bash-tests-delete
port: true
risk: high
depends_on: []
touches: [tests/merge_rules_who_test.sh, tests/pr_contents_test.sh, tests/merge_board_root_test.sh, tests/upgrade_merge_hold_test.sh, cmd/swarm/moved_merge_callers_test.go, cmd/swarm/moved_upgrade_merging_test.go]
estimate_lines: 290
---

# The bash tests of who may merge, and of an upgrade during a merge, are gone

**Scope:**

- Delete the four bash tests named below (1,363 lines). Their rules have Go tests over stand-ins. The cases under **Write** are the ones where nothing shows that merge, status or upgrade asks the rule, so write them first. Names and line numbers are of main with #3162 and #3172 in it (3be885115). If a line moved, find the test by its name. Make every break in a copy of the worktree without `.git`.
- **Write** in a new cmd/swarm/moved_merge_callers_test.go, each test named TestMovedMergeCallers… (a moved_ file takes no other name). The harness is movedMergeGatesRunCases (cmd/swarm/moved_merge_gates_test.go:669), 3 to 8 lines a row. Its herdr stub lists no agent (:124): put one that lists them in front of it, in this file.
- (1) From merge_rules_who_test.sh, inside herdr (HERDR_ENV=1, HERDR_PANE_ID, the records under .swarm/state and agents.tsv), with merge = agent: merge from a builder's pane, from a retired agent's and from a pane whose record is wrong is refused with `pane <id> is one this project started`; review-a may merge story a's PR and no other. Break: caller (cmd/swarm/merge_front.go:183) accepts everyone.
- (2) From merge_rules_who_test.sh:71-74: review-a's pane with --board, and with --release, is refused with `review-a merges only story a's PR, never with <flag>`. Break: Flag fixed to "" (cmd/swarm/merge_front.go:189).
- (3) From merge_rules_who_test.sh:222: under merge = human, a conductor's pane is refused on a PR whose HLD has `grants: [merge]`; under merge = agent the same pane merges it. Break: Merge fixed to "agent" (cmd/swarm/merge_front.go:190).
- (4) From merge_rules_who_test.sh: `merge --board` holds a PR that a `costs: money` story lists, the same PR with its URL spelt /O/R/pull/07, and a board diff that changes a `costs:` line. Break: boardCosts (cmd/swarm/merge_checks.go:269) and the money hold (cmd/swarm/merge_checks.go:42) answer nothing, one at a time.
- (5) From merge_rules_who_test.sh and pr_contents_test.sh: merge refuses a PR that sets an epic active with no ticket, and `lead_epics = on` lifts that. The epic is read at the base and at the head: a 404 at the base is a new epic and is judged, and a 500 refuses the merge. Break: Unticketed (cmd/swarm/merge_checks.go:200) answers ticketed.
- (6) From merge_rules_who_test.sh: `status` tags an epic in review whose PR is held `awaiting your merge (costs money): epic <slug>`, as TestMovedMergeGatesCosts (cmd/swarm/moved_merge_gates_test.go:1332) does for a story. Break: nextReadsRowsTag (cmd/swarm/next_reads_rows.go:130) answers "" for an epic. And `review`'s held line says `(costs money)` for a parent that costs money and for one that cannot be read. Break: MoneyWalk (cmd/swarm/review.go:125) returns "".
- (7) From merge_board_root_test.sh: with `board_dir = .`, `merge --board` merges a PR that changes only stories/ and epics/, and refuses one that also changes a file outside the board, naming it. Break: add `bin/` to BoardPaths in routeDeps (cmd/swarm/merge_front.go:130).
- **Write** in a new cmd/swarm/moved_upgrade_merging_test.go, each test named TestMovedUpgradeMerging…, over upgradeEntryTestSetup (cmd/swarm/upgrade_test.go:36). A merge is a claim file under .swarm/merge-waiters/ whose first line starts with a live pid; its pane is the one whose `shell-<pane>` file names that pid or a parent of it. The herdr stub gives a shell_pid from no other file (tests/upgrade_fixture.sh:104-109), and without one the agent is held for the wrong reason, so write that file and assert the reason:
- (8) From upgrade_merge_hold_test.sh: while a conductor's pane runs a merge, upgrade sends that pane no key, and it moves the conductor once the merge has ended; a merge past the wait leaves it on `its swarm.sh merge of <URL> still ran at the end of the wait`. Break: Merging and PaneMerging (cmd/swarm/upgrade.go:756) answer "".
- (9) From upgrade_merge_hold_test.sh: a merge in another pane holds nobody, and both agents move while it runs. Break: PaneInfo (cmd/swarm/upgrade.go:692), then Procs (:697), always fails. And with no shell_pid while a merge runs, the agent is left with the `could not be read` reason. Break: PaneMerging (internal/upgradehand/merging.go:118) answers "" there.
- **Go has it.** One row for each rule, with the Go test that holds it:
- merge_rules_who_test.sh: which pane and role may merge what, with (1) to (3): TestCallerWhy (internal/merge/caller_test.go:138), TestNameIsTheExactRecord (internal/paneagent/paneagent_test.go:52).
- merge_rules_who_test.sh: stories that cannot be read: TestStoriesUnreadable (internal/storyprs/storyprs_test.go:244), TestStoriesGone (internal/storyprs/storyprs_test.go:220).
- merge_rules_who_test.sh: how `costs:` is written: TestCostsNamedCases (internal/graph/costs_test.go:183), TestStoriesSpellings (internal/storyprs/storyprs_test.go:53).
- merge_rules_who_test.sh: a stacked child of a money story: TestHoldMoney (internal/merge/holds_test.go:46), TestReaderGraphMoney (cmd/swarm/reader_graph_test.go:102).
- merge_rules_who_test.sh: a board diff that changes a costs: line, with (4): TestHoldCostsDiff (internal/merge/holds_test.go:131), TestPath (internal/costsdiff/costsdiff_test.go:102).
- merge_rules_who_test.sh: the one HLD over a PR and its grants under merge = human: TestPRHLDFindsTheOneHLDOverAPR (internal/merge/prhld_test.go:250), TestMergeBoardReadsGrant (cmd/swarm/merge_board_reads_test.go:182).
- merge_rules_who_test.sh: the grant is read at the pinned head and at the base: TestPRHLDPinnedHeadAndBase (internal/merge/prhld_test.go:416). An HLD that cannot be read: TestPRHLDDies (internal/merge/prhld_test.go:520).
- merge_rules_who_test.sh: which epic changes need a ticket (new, draft, split and done to active, agreed: dates, parent: and hld:, renames and copies), with (5): TestTicketRecorded (internal/epicguard/ticket_test.go:278), TestTicketEveryCaseRecorded (internal/epicguard/ticket_test.go:313), TestReaderCases (internal/epicguard/reader_test.go:348), TestMergeBoardReadsGuard (cmd/swarm/merge_board_reads_test.go:132).
- merge_rules_who_test.sh: the stage gate: TestStageGate (internal/epicguard/stagegate_test.go:277).
- merge_rules_who_test.sh: a story PR's guard line and its repo: TestGuardStoryFilesAsBashGaveIt (internal/merge/guard_test.go:149), TestGuardPinnedFilesAsBashGaveIt (internal/merge/guard_test.go:50), TestGuardAsBashGaveIt (internal/merge/guard_test.go:214).
- pr_contents_test.sh: the reader's exit codes and quoting: TestReaderContents (cmd/swarm/reader_contents_test.go:57).
- pr_contents_test.sh: grants at the head: TestPRHLDFindsTheOneHLDOverAPR, TestReaderPRHLDHeld (cmd/swarm/reader_prhld_test.go:59).
- pr_contents_test.sh: plugin.json at main and at the head: TestCheck (internal/release/check_test.go:442), TestReaderRelease (cmd/swarm/reader_release_test.go:141).
- merge_board_root_test.sh: which paths are the board's at a root board, with (7): TestRouteAsBash (internal/merge/route_test.go:455), TestOnBoard (internal/merge/globs_test.go:171).
- merge_board_root_test.sh: the note to a running conductor, and the line that says why none started: TestReadyRecorded (internal/conductornote/ready_test.go:52), TestConduct (internal/next/conduct_test.go:82).
- merge_board_root_test.sh: a board merge starts a conductor: TestMovedMergeAfterBoardMergeStartsWork (cmd/swarm/moved_merge_after_test.go:818).
- merge_board_root_test.sh: `next` starts one backlog conductor and no second: TestMovedWatchNextStartOutlivesTheDeadline (cmd/swarm/moved_watch_next_test.go:1331), TestStartSecondWhileFirstRuns (internal/conduct/start_test.go:378).
- upgrade_merge_hold_test.sh: the hold, the later round and the reason at the end of the wait, with (8): TestRoundRecorded (internal/upgrade/round_test.go:334) (round.json, the merge holds and pane merging cases).
- upgrade_merge_hold_test.sh: a merge in another pane, an unreadable pane, a parent's pid, with (9): TestMergingIsBashs (internal/upgradehand/merging_test.go:7).
- Leave the comments that name these files in tests/merge_test.sh and tests/merge_costs_setting_test.sh: other plans delete those files.

**Done when:**
- `git ls-files tests/merge_rules_who_test.sh tests/pr_contents_test.sh tests/merge_board_root_test.sh tests/upgrade_merge_hold_test.sh` prints nothing, and `git grep -nE '(^|[^a-z_])(merge_rules_who|pr_contents|merge_board_root|upgrade_merge_hold)_test\.sh' -- . ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests/dropped_holds_cases'` prints only lines in the files the scope says to leave (tests/merge_test.sh, tests/merge_costs_setting_test.sh) or in a bash test another story of this epic deletes.
- The PR has a table for each deleted file with one row for each rule or case it checks: the Go test and case that holds it, or the reason its subject is gone. Checks that one Go case holds share a row (a row for each `ok` line would pass GitHub's 65,536 characters). A check in no row, or one no named test holds, fails this: write it in Go, or keep the file and say so.
- Each case under **Write** has, for each break the scope gives it, two FAIL lines in the PR: the bash file's, run in the copy before the file goes, and the new Go test's. Where the scope says the bash never checked it, the Go FAIL line alone.
- Each row under **Go has it** has one break of its rule in the PR and the FAIL line it gives in a test the row names. Where the bash ran a swarm.sh command and the row's tests are all outside cmd/swarm, it also has the FAIL line of a cmd/swarm test once the command's call of that rule is cut (rows behind one call share that break; an entry the scope says nothing calls needs none). A break the bash catches and no Go test does is a case to write here. If such cases take the new Go past 300 lines, stop and tell the lead, who splits the story.
- `gofmt -l .` prints nothing, and go vet, errcheck, `make check`, go test over each changed package and `scripts/select-tests.sh --run` pass. No product code changes.
- The PR body gives each new test's own seconds (`go test -v`), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them. If the new tests would take one past it, stop and say so: the lead adds a shard to .github/workflows/go.yml.
