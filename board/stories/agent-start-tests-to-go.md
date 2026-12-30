---
kind: code
status: ready
epic: bash-tests-builds
port: true
depends_on: []
touches: [tests/agent_start_retry_test.sh, tests/start_cold_shell_test.sh, tests/resume_report_test.sh, tests/split_critic_test.sh, tests/plan_names_test.sh, internal/start/start_pane_test.go, internal/sections/start_retries_test.go, cmd/swarm/moved_agent_start_test.go, cmd/swarm/moved_agent_state_test.go, internal/prqueue/plans_test.go:plan_names comment]
estimate_lines: 290
---

# The bash tests of starting an agent and of its state hook are Go tests

**Scope:**

### tests/agent_start_retry_test.sh (120 lines)
Covered:
- herdr refuses agent start, pane not found 3 times: TestStartNotFound (internal/start/start_test.go:368); pane busy twice: TestStartBusyTwice (internal/start/start_test.go:381)
- the brief refused agent_not_found, its naps and lines: TestDeliverPaths (internal/prompt/deliver_test.go:48)
Left, internal/start:
1. Start passes notFoundRetries to that delivery (internal/start/start.go:487): a prompt refused agent_not_found twice, then taken, gives 3 prompts, one agent start and exit 0; refused three times, it dies. startFake.AgentPrompt always succeeds today, so give the new test a fake that wraps it.
### tests/start_cold_shell_test.sh (164 lines)
Covered:
- the 60 s marker wait: TestCleanEnvFails (internal/startenv/cleanenv_test.go:132); no marker in the first pane: TestStartFreshPane (internal/start/start_test.go:314); in neither: TestStartFreshPaneFails (internal/start/start_test.go:332)
- a story start keeps its own retry: TestStartLoop (internal/story/startloop_test.go:25), TestStartOuterRetry (internal/start/start_test.go:345)
Left, internal/start (openPane, internal/start/start.go:262-300):
2. The fresh pane herdr will not open (l.139-144): dies with `the start was tried once more, but herdr could not open a fresh pane (see above)`, and logs the failure.
3. The first pane that cannot be closed (l.132-136): no second try, and `(and pane w:N could not be closed: close it by hand)`.
Left, internal/sections:
4. start_failures counts a start retried and one saved by the retry (l.158-161). No Go test names that section today. Put it in start_retries_test.go: bash-tests-reports moves tests/flow_start_failures_test.sh in a file of its own.
### tests/resume_report_test.sh (573 lines)
Covered:
- report-agent goes out after the start and before the brief: TestStartClaude (internal/start/start_test.go:181); a refused report closes the pane: TestStartReportRefused (internal/start/start_test.go:391), TestRestartFailsTwiceClosesPane (internal/resumestart/resumestart_test.go:97), TestRestartRefusedReportClosesPane (internal/resumestart/resumestart_test.go:108)
- claude's flags and settings: TestClaudeFlagsDenyList (internal/agentenv/args_test.go:13), TestClaudeFlagsSubagentModel (internal/agentenv/args_test.go:34), TestArgsSettingsMatchesBash (internal/agentenv/args_test.go:55)
- the .argv and .restore files: TestWriteResume (internal/start/start_test.go:225), TestRestoreProjectReadsBack (internal/agentenv/restore_project_test.go:47)
- a restored session's environment and ZDOTDIR: TestRestoreRunOtherUser (cmd/swarm/restore_run_test.go:103), TestRestoreEnvIsTheWrappers (internal/agentenv/restore_env_test.go:55), TestZdotFilesAreTheWrappers (internal/agentenv/restore_env_test.go:82)
- version checks: TestStartUnknownRole (internal/start/start_test.go:424), TestAtLeast (internal/startcheck/startcheck_test.go:36), TestRequireHerdrVersion (internal/startcheck/startcheck_test.go:66)
- a resume command herdr would refuse: TestResumeRefusal (internal/agentenv/restore_test.go:23); upgrade sends it no key: TestOneResumeRefused (internal/upgradeone/upgradeone_test.go:374)
- which state a hook event means: TestDecideAsTheHookDid (internal/agentstate/decide_test.go:56), TestAgentIdlePrints (cmd/swarm/agent_idle_test.go:59), TestAgentIdleSeqBeforeStdin (cmd/swarm/agent_idle_test.go:129), TestAgentIdleFails (cmd/swarm/agent_idle_test.go:149)
Left, internal/start:
5. An old herdr, a claude --version led by a warning, and a resume command herdr would refuse each stop the start with no pane opened and no resume file written (claudeArgs, internal/start/start.go:198-222). A busy name leaves the live agent's resume files as they were. startTestWith (internal/start/start_test.go:119) sets HerdrChecked and ClaudeChecked, so build the Request without them.
Left, cmd/swarm/moved_agent_state_test.go (TestMovedAgentState...). It runs hooks/agent-state.sh as hooks/hooks.json names it (l.400-573), the only test that does:
6. A table of event and state: UserPromptSubmit and PostToolUse working; Stop and StopFailure idle; SessionStart clear and resume idle, startup nothing; a permission Notification blocked, idle_prompt nothing; SessionEnd logout or prompt_input_exit release, any other reason nothing; a nested session nothing.
7. It reports nothing, prints nothing and exits 0 with no SWARM_AGENT, HERDR_PANE_ID, SWARM_RESUME or session id; with no binary; with SWARMDEV_BIN naming no file; with a stale binary that exits 2 without reading a 70 KB stdin; and with an older binary that prints `sh`.
8. A herdr that fails does not fail the hook, and one that hangs holds it under 2 s. A slow working report still has a lower seq than a later blocked one.
9. Each agent-state.sh hook in hooks.json has a timeout from 1 to 30.
Keep these tests when go-starter-tests changes hooks/agent-state.sh: they hold what the hook does, not how.
### tests/split_critic_test.sh (95 lines)
Covered: board-pr open and the split critic's file, missing, malformed, old or not needed: TestChecks (internal/boardpr/checks_test.go:401)
Left: `swarm.sh agent <tab> split-critic ...` records role critic: case 10. Also, in the same file, its two pins of commands/plan-epic.md's large-epic paragraph, on a child's **Areas:** line (l.87-95).
### tests/plan_names_test.sh (143 lines)
Covered:
- planned: lines of two plans, old bare names, plan-missing: TestPlanLinesAsBash (internal/prqueue/plans_test.go:211), TestPlanLinesStartGrace (internal/prqueue/plans_test.go:236), TestPlanWord (internal/panes/plan_word_test.go:11)
- a name that shares its first 32 characters: TestStartClash (internal/start/start_test.go:470)
Left, cmd/swarm/moved_agent_start_test.go (TestMovedAgentStart...), whole-program, on movedAgentsRig (cmd/swarm/moved_agents_test.go:106). No Go test runs a successful `swarm.sh agent` today:
10. Take the `swarm.sh agent scope-$1 ...` line from commands/plan-epic.md and the `plan-$1` line from commands/plan-hld.md, fill in $1, and run each with role critic. The calls go open, start, report, prompt; the agent gets its own brief; agents.tsv gets a critic row. A second `swarm.sh agent` whose name shares a live one's first 32 characters is refused and starts nothing.
11. commands/swarm.md starts a plan only while fewer run than `swarm.sh config plan_parallel` prints.

Also in this PR: internal/prqueue/plans_test.go:197 names plan_names_test.sh; drop the name. Leave the one in tests/swarm_lead_rules_test.sh:31: bash-tests-lead deletes that file.

For every file above:
- Delete the bash file in this PR, with its Go tests in place. A helper under tests/ stays: others may source it.
- Leave its name in scripts/test-map.tsv and tests/select_tests_test.sh: the selector skips a test that is gone (#3173), and that test makes a stand-in for each name the map lists.
- Leave the names too in docs/port-leftovers/, board/, testdata/, tests/fixtures/ and tests/dropped_holds_cases*: they are records.
- Fold cases into tables. Write a stub program with writeExecutable, which holds ForkLock. A case that needs herdr sets HERDR_ENV=1 itself. Write no new SWARM_ name in a comment.
- macOS: a TestMoved test, in a moved_*_test.go file, runs on Linux on each PR and in the queue, and on macOS on main only. The other new tests run on macOS in the queue too, so keep them quick.

**Done when:**
- The bash files are gone: tests/agent_start_retry_test.sh, tests/start_cold_shell_test.sh, tests/resume_report_test.sh, tests/split_critic_test.sh, tests/plan_names_test.sh. `git grep` finds their names only in the records and files the scope leaves.
- The PR has a table with a row for each numbered case: its Go test, a break in the product, and the FAIL line of both the bash test and the Go test under that break, taken in a copy of the worktree before the bash file went.
- The PR names, for each Covered line, the Go test on main that holds it; no break is asked. A line whose Go test is gone, or does not check it, becomes a case.
- With `Retries: notFoundRetries` taken out of internal/start/start.go:487, tests/agent_start_retry_test.sh and the new internal/start test both fail; the PR shows both.
- With the background fork taken out of a copy of hooks/agent-state.sh, tests/resume_report_test.sh and TestMovedAgentState both fail on the hanging herdr; the PR shows both.
- `go vet ./...`, the packages this PR changes under `go test`, and `scripts/select-tests.sh --run` all pass.
- The PR gives the seconds its new tests take by themselves, and the four go-checks-shard times on its head beside main's last run. No shard passes 5 min (they took 155-193 s on 2026-12-30).
