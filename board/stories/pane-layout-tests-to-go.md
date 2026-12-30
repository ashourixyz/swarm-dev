---
kind: code
status: ready
epic: bash-tests-builds
port: true
depends_on: []
touches: [tests/workspace_labels_test.sh, tests/epic_layout_test.sh, tests/name_cut_test.sh, tests/conduct_backlog_test.sh, internal/nextpane/lead_agents_test.go, internal/nextpane/nextpane_test.go:testHerdr, internal/workspaces/testdata/cases.tsv, internal/workspaces/testdata/expected.tsv, internal/conduct/start_test.go:TestStartSecondWhileFirstRuns, internal/conductor/conductor_test.go:TestName, internal/brief/project_files_test.go, cmd/swarm/close_cut_test.go, cmd/swarm/moved_backlog_names_test.go, internal/closeagent/cut_test.go:TestCut comment]
estimate_lines: 295
---

# The bash tests of tabs, workspaces and cut names are Go tests

**Scope:**

### tests/workspace_labels_test.sh (578 lines)
Covered:
- each project's and backlog's own workspace, its hash, and when a bare label is reused: TestRecordedBash (internal/workspaces/workspaces_test.go:140)
- a tab record that lists a pane elsewhere: TestNextPaneStaleAndDead (internal/nextpane/nextpane_test.go:147); tidy and close find a tab by its record: TestWriteRecordedBash (internal/panes/write_test.go:58), TestCloseTabAll (internal/closepanes/tabs_test.go:348)
- the lead's own label: TestLabel (internal/leadlabel/label_test.go:80), TestLeadRenameOwn (cmd/swarm/lead_rename_test.go:104), TestLeadRenameGuards (cmd/swarm/lead_rename_test.go:260), TestMainLabelsTheLeadsWorkspace (cmd/swarm/main_test.go:122)
- a hung herdr: TestLeadRenameTabCutAtTheSetting (cmd/swarm/lead_rename_test.go:148), TestWorkspacesCutAtBound (internal/adapter/herdr/workspaces_test.go:35), TestMovedAgentsHungRead (cmd/swarm/moved_agents_test.go:282)
- the lead-agents workspace, its placeholder, its lock, a refused tab: TestNextPaneLeadStart (internal/nextpane/nextpane_test.go:175), TestNextPaneLeadOutside (internal/nextpane/nextpane_test.go:196), TestLeadStarts (internal/nextpane/nextpane_test.go:240), TestNextPaneRefused (internal/nextpane/nextpane_test.go:163), TestNextPaneLock (internal/nextpane/nextpane_test.go:207)
- an epic named lead-agents refused: TestStart (internal/conduct/start_test.go:271)
Left, internal/nextpane/lead_agents_test.go (internal/nextpane/lead_agents.go:55-130), on nextpane_test.go's testHerdr:
1. The recorded workspace is gone, or has another label: a new one is made and recorded.
2. The workspace has no pane at the project: one is made there before an agent outside the project opens.
3. herdr refuses that pane, or the workspace's first pane is outside the project: the agent opens in the lead's own workspace, and stderr says why.
4. Two first starts at once share one lead-agents workspace, and no lock is left. Use two goroutines over the real store, not two programs.
Left, internal/workspaces/testdata/cases.tsv and expected.tsv:
5. A project whose own folder is under a -wt folder (repo-wt/shop, l.207) still owns its workspace (internal/workspaces/workspaces.go:121). It is one row; write its expected output from tests/workspace_labels_test.sh's own case.
### tests/epic_layout_test.sh (336 lines)
Covered:
- how a tab fills, and a one-off's own tab: TestNextPaneLayout (internal/nextpane/nextpane_test.go:124); a pane closed by hand: TestNextPaneStaleAndDead (internal/nextpane/nextpane_test.go:147)
- a conductor's tab, placeholder, inbox and failed start: TestStart (internal/conduct/start_test.go:271); a second conduct leaves the first's brief: TestStartSecondWhileFirstRuns (internal/conduct/start_test.go:378)
- conductor brief text: TestConductBriefRecorded (internal/brief/conduct_test.go:102), TestConductRulesRecorded (internal/brief/conduct_rules_test.go:56), TestConductStopRules (internal/brief/conduct_stop_test.go:35), TestConductMergeRecorded (internal/brief/conduct_merge_test.go:55); the builder's codex-review line: TestRules (internal/brief/rules_test.go:67)
- a session id, and its agents.tsv field: TestStartClaude (internal/start/start_test.go:181), TestRecordWritesWhatBashWrote (internal/agentrecord/record_test.go:67)
- closing a story and a conductor: TestCloseCountsAndClearsAFailedBuild (cmd/swarm/close_test.go:269), TestCloseTabAll (internal/closepanes/tabs_test.go:348), TestCloseTabs (internal/closepanes/tabs_test.go:388)
Left:
6. internal/nextpane: a split herdr refuses records no pane (internal/nextpane/nextpane.go:81-84). testHerdr can refuse a tab but not a split: add that.
7. internal/conduct: in TestStartSecondWhileFirstRuns (internal/conduct/start_test.go:378), the live conductor's inbox and .reading.md are still there after the refused start.
8. internal/brief/project_files_test.go: no builder brief says "review agent", and no builder or conductor brief names plugin.json in a project that ships a plugin (an epic story, a release story, a one-off).
### tests/name_cut_test.sh (222 lines)
Covered:
- names cut to 32 characters: TestCut (internal/agentnames/cut_test.go:12), TestCutLimit (internal/agentnames/cut_test.go:34)
- close by a cut name: TestCut (internal/closeagent/cut_test.go:23), TestNames (internal/closeagent/cut_test.go:84), TestCloseRefusedCutNameDies (cmd/swarm/close_test.go:401)
- a tab kept when a cut names no one story: TestCloseTabLiveReasons (internal/closepanes/tabs_test.go:233); an epic's or backlog's cut: TestPanesRecorded (internal/closepanes/panes_test.go:282)
Left, cmd/swarm/close_cut_test.go:
9. closeCutRecords (cmd/swarm/close_cut.go:28-53): a tab record named for an epic counts, a dotted copy such as brief-x.md does not, and names come from the board's stories folder as well as .swarm/briefs. A cut that maps to one name prints its line, and a refusal logs its events line. Call the function on a temp project; start no program.
### tests/conduct_backlog_test.sh (181 lines)
Covered:
- each project's own backlog name, and one with multibyte letters: TestName (internal/conductor/conductor_test.go:16)
- a refused start keeps an uncollected report, one that starts removes the old one: TestStart (internal/conduct/start_test.go:271)
- a second conduct --backlog: TestStartSecondWhileFirstRuns (internal/conduct/start_test.go:378), TestStartThenANoteLands (internal/conduct/start_test.go:414); an epic whose conductor would take its name: TestStartBacklogCut (internal/conduct/start_test.go:292)
- a name another project's agent holds: TestFreeNameRefusals (internal/agentnames/free_test.go:127)
- its brief: TestConductBriefRecorded (internal/brief/conduct_test.go:102); next collects it: TestConduct (internal/next/conduct_test.go:82), TestLeadWaitBacklogName (cmd/swarm/lead_wait_test.go:649)
Left:
10. cmd/swarm/moved_backlog_names_test.go (TestMovedBacklogNames...), whole-program: two projects whose folders share a name, under one stub herdr. next, wait, status and close in each find only that project's backlog conductor (l.97-124), and next still collects a reported one whose brief is gone (l.107). Two projects of movedAgentsRig (cmd/swarm/moved_agents_test.go:106) can share one stub.
11. internal/conductor: one row in TestName for a project folder that ends in -done (l.155): its name does not end in -done, so it is never read as retired.

Also in this PR: internal/closeagent/cut_test.go:22 names tests/name_cut_test.sh; drop the name.

For every file above:
- Delete the bash file in this PR, with its Go tests in place. A helper under tests/ stays: others may source it.
- Leave its name in scripts/test-map.tsv and tests/select_tests_test.sh: the selector skips a test that is gone (#3173), and that test makes a stand-in for each name the map lists.
- Leave the names too in docs/port-leftovers/, board/, testdata/, tests/fixtures/ and tests/dropped_holds_cases*: they are records.
- Fold cases into tables. Write a stub program with writeExecutable, which holds ForkLock. A case that needs herdr sets HERDR_ENV=1 itself. Write no new SWARM_ name in a comment.
- macOS: a TestMoved test, in a moved_*_test.go file, runs on Linux on each PR and in the queue, and on macOS on main only. The other new tests run on macOS in the queue too, so keep them quick.

**Done when:**
- The bash files are gone: tests/workspace_labels_test.sh, tests/epic_layout_test.sh, tests/name_cut_test.sh, tests/conduct_backlog_test.sh. `git grep` finds their names only in the records and files the scope leaves.
- The PR has a table with a row for each numbered case: its Go test, a break in the product, and the FAIL line of both the bash test and the Go test under that break, taken in a copy of the worktree before the bash file went.
- The PR names, for each Covered line, the Go test on main that holds it; no break is asked. A line whose Go test is gone, or does not check it, becomes a case.
- With internal/nextpane/nextpane.go:81-84 made to record the pane after a refused split, tests/epic_layout_test.sh and the new internal/nextpane test both fail; the PR shows both.
- With the dot check taken out of closeCutRecords, tests/name_cut_test.sh and cmd/swarm/close_cut_test.go both fail; the PR shows both.
- `go vet ./...`, the packages this PR changes under `go test`, and `scripts/select-tests.sh --run` all pass.
- The PR gives the seconds its new tests take by themselves, and the four go-checks-shard times on its head beside main's last run. No shard passes 5 min (they took 155-193 s on 2026-12-30).
