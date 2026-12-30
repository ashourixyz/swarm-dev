---
kind: code
status: ready
epic: bash-tests-reports
port: true
depends_on: []
touches: [tests/config_test.sh, tests/after_key_test.sh, tests/agent_names_test.sh, internal/config/config_test.go:settings rows, internal/plugin/bash_compare_test.go:config_test comment, internal/plugin/plugin_test.go:config_test names, cmd/swarm/story_worktree_test.go, cmd/swarm/start_refusals_test.go, cmd/swarm/next_after_test.go, cmd/swarm/next_collect_test.go, cmd/swarm/names_test.go:agent_names_test comment]
estimate_lines: 265
---

# Config, the start refusals and next's epic steps are tested in Go, and their three bash tests are gone

**Scope:**

Three files, 1,014 lines. Cases go to cmd/swarm, and one to internal/config.

tests/config_test.sh (705). Covered, delete: every key's default, read and refusal (TestParseMatchesGolden, internal/config/golden_test.go:169, whose config_test-* fixtures are these cases; TestDefaultsMatchGolden :157; TestEveryKeyHasAParseCase, config_test.go:78); swarm.sh config, --table and <key> (cmd/swarm/config_test.go:51, :61, :71); policy (TestPolicyEntryReadsTheFrame, policy_test.go:17); lessons (TestLessonsMovedPointsOrRefuses, moved_test.go:29); where the project and board are (TestBuildMatchesBash, internal/frame/build_test.go:99; TestFind, internal/project/find_test.go:19); base_for (TestBaseEntries, cmd/swarm/base_test.go:73); depends_on and unblock (TestGraphNamedCases, internal/graph/graph_test.go:241; TestUnblock, internal/unblock/unblock_test.go:237); finish (TestFinishThroughBoardPR, cmd/swarm/finish_test.go:52); version (TestVersionEntry, version_test.go:35; TestVersionLookupBound :65); trust's rule (TestDecide, internal/trust/trust_test.go:100; TestRoot, root_test.go:56; TestRequireTrustedDecides, cmd/swarm/trusted_test.go:63); require_claude's rule and its versions (TestRequireClaude, internal/startcheck/startcheck_test.go:90; TestAtLeast :36; TestRequireClaudeMinAndHerdrRead :141; TestPreflightClaude, internal/goal/goal_test.go:143; TestStart, internal/conduct/start_test.go:271); bash's plugin_version in bin/swarm.sh over the same JSON (TestBashCompare, internal/plugin/bash_compare_test.go:59, cases at plugin_test.go:24-34; go-starter-tests owns the function). Gone: blocked_by, which nothing reads, and the claude stub's checks of itself. Left:
- a story's worktree starts at origin's default branch: worktreeAdd (cmd/swarm/story.go:406) over a real repo and bare origin whose main is ahead of the local one: new story_worktree_test.go. Break: add from HEAD.
- each bin/settings row's Default column equals its file's default, 'empty' for an empty one: internal/config/config_test.go. Break: change one row.
- the start refusals (config_test.sh:342, :638-643, :668), which only fakes hold today (internal/story/build_test.go:140 and :337, internal/startcheck, internal/conduct/start_test.go). One table in new cmd/swarm/start_refusals_test.go, through storyRun (story.go:82), agentCmd (agent.go:67) and conductRun (conduct.go:63; conduct_test.go:187-211 shows the call), with a stub claude that prints a version and a stub herdr that logs its calls:
  - story in a repo .claude.json does not trust: 'does not trust <repo> yet'. Break: a Trusted that returns nil (story.go:181).
  - story, agent and conduct with Claude Code 2.1.144: 'needs Claude Code 2.1.145 or later'; conduct keeps the old report. Breaks: a goal that returns no error (story.go:322), RequireClaude skipped at internal/start/start.go:187, a Claude that returns nil (conduct.go:218).
  - story with goal = 5 and 2.1.268: '2.1.269 or later'.
  Each row also checks that no worktree is made and herdr gets no tab create, pane split or workspace create.

tests/after_key_test.sh (209). Covered, delete: an after: lead story does not hold its epic open, an after-only epic is not done, no history reads as planned (TestGraphNamedCases, internal/graph/graph_test.go:241, rows :264-271); after:'s forms (TestSlugList, internal/unblockscan/unblockscan_test.go:193); unblock (TestScanRules :52; TestScanHistory :150); the lead: story and the epics it holds (TestFront, internal/next/front_test.go:88). Left, new cmd/swarm/next_after_test.go, in process on nextArmsSetup (next_arms_test.go:55), with one commit in the project, as a board with no history reads as planned:
- next gives 'plan-epic beta' when alpha's code story is done and its only open story is its after: lead story, and 'gate' when that story has no after:. Break: count the after: story as open.
- the same story with kind: code in its file and kind: lead in .swarm/board-state/stories/<slug> still gives 'plan-epic beta'. Break: read kind from the file alone (afterStory, internal/graph/graph.go:339).
- an epic whose only story ever is an after: one: next gives 'plan-epic gamma', and unblock (unblockTestRun, cmd/swarm/unblock_test.go:54) leaves a story that depends on gamma blocked; once gamma has a done code story, unblock readies it. Break: a Planned that answers true (internal/unblock/unblock.go:164).

tests/agent_names_test.sh (100). Covered, delete: a cut conductor name maps to its long epic, a short one is no prefix (TestNameSlug, internal/review/names_test.go:8; TestEpic, internal/conductor/conductor_test.go:57; TestNameSlugEntry, cmd/swarm/names_test.go:11); the report path, a reported conductor collected, a running one not started twice (TestConduct, internal/next/conduct_test.go:82). Left: for a long epic with no brief, next's front line and its `collect <cut name>` step, and status's `  collect <cut name>` line, over nextArmsReportFx's kind of fixture (next_arms_test.go:177) less the brief: new next_collect_test.go. Break: look the report up under the cut name.

How. Bash files are deleted only in this PR, with their Go tests in place. Standard library only: go.mod has no testify. Prefer the in-process test named here to one that starts the program. Start each helper's name in a new test file with the file's subject, as other PRs add files to the same package. A stub program is written with writeExecutable (cmd/swarm/main_test.go:59), under ForkLock. A cmd/swarm test that starts the whole program or waits over 1 s goes in a new moved_<subject>_test.go and is named TestMoved<Subject>..., so the merge queue's macOS run skips it; no other test has that prefix (AGENTS.md:553). Breaks are made on a worktree copy with no .git. A bug a move turns up is filed on its own, not fixed here. Leave scripts/test-map.tsv and tests/select_tests_test.sh alone: the selector skips a listed test that is gone (#3173). Line numbers are those of main with #3162 and #3172 in.

Text that names a deleted file: change it outside tests/ to name the Go test, in the lines given. Leave comments in tests/ helpers and fixtures: bash-tools-out and speed-run-out delete those files. The lines: cmd/swarm/names_test.go:10, internal/plugin/bash_compare_test.go:18, internal/plugin/plugin_test.go:16 and :24-34 (say 'plugin_version: <name>').

**Done when:**
- git ls-files tests/config_test.sh tests/after_key_test.sh tests/agent_names_test.sh prints nothing.
- git grep -nE '(^|[^a-z_])(config|after_key|agent_names)_test\.sh' -- ':!board' ':!docs/port-leftovers' ':!scripts/test-map.tsv' ':!tests' ':!*testdata*' prints nothing.
- go test -count=1 -v -run 'StoryWorktree|StartRefusals|SettingsRow|NextAfter|NextCollect' ./internal/config ./cmd/swarm passes and lists each new test.
- The PR body has one row for each moved case and each wiring test (the breaks above, one for each bullet at least): the break in the product code, and the FAIL lines of the bash test and of the Go test under that same break.
- The PR body lists each covered case of each bash file, one row a case, with the Go test that holds it (name and file:line), and each case with nothing left to check, with the grep that shows it.
- The PR body gives each new test's own seconds (go test -v), and the times of the go-checks-shard and go-checks-main jobs on this PR's head beside main's last run. No package's tests pass 5 min in one of them.
