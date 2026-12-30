---
kind: code
status: ready
epic: go-starter-tests
port: true
depends_on: []
touches: [hooks/lead-stop.sh:header comment, hooks/agent-state.sh:header comment, hooks/user-caught-reminder.sh:header comment, internal/leadstop/hook_test.go, internal/leadstop/name_test.go:comment, internal/leadstop/verdict_test.go:comment, internal/leadsession/hook_test.go, cmd/swarm/lead_stop_test.go:a newer story or epic, cmd/ghshim/shim/wrapper_test.go, cmd/ghshim/shim/shim_test.go:unwritable log and TestGhShimPlain, internal/sections/flow_gh_calls_test.go, internal/adapter/gh/through_test.go:watcher pipe, tests/lead_stop_test.sh, tests/user_caught_reminder_test.sh, tests/gh_calls_test.sh]
estimate_lines: 380
---

# Move the tests of the lead-stop, reminder and gh wrappers from bash to Go

**Scope:**

Deletes tests/lead_stop_test.sh (556 lines), tests/user_caught_reminder_test.sh (120) and tests/gh_calls_test.sh (383). Most of it is covered. What is left is each wrapper's gate, and one report section.
lead_stop, covered:
- the verdict for each step, critic, branches, reports: TestStarted (internal/leadstop/started_test.go:459), TestLeadStopSteps, TestLeadStopHerdrFailureAllows (cmd/swarm/lead_stop_test.go:521,:550)
- JSON and log: TestLeadStopBlockIsTheHooksJSON (lead_stop_test.go:541), TestBlock, TestLogVerdict, TestLogVerdictForbidden (internal/leadstop/verdict_test.go:26,:111,:138)
- stop_hook_active, lead_stop off, HERDR_BIN_PATH: lead_stop_test.go:296,:304,:773; deadline: lead_stop_test.go:407,:435, TestDeadline, TestDeadlineBadScale (verdict_test.go:51,:82)
- the kept step: lead_stop_test.go:313,:325, internal/leadstop/cache_test.go:75,:122,:137,:215; session and superseded: lead_stop_test.go:610-733, TestProject (internal/leadsession/leadsession_test.go:22)
- names: TestName (internal/leadstop/name_test.go:41), TestCut (internal/agentnames/cut_test.go:12); the setting: TestDefaults, TestEveryKeyHasAParseCase (internal/config/config_test.go:283,:78); a closed plan PR: internal/boardpr/done_test.go:86-98
lead_stop, left:
- to internal/leadstop/hook_test.go, the real hooks/lead-stop.sh with a stub SWARMDEV_BIN: SWARM_AGENT or SWARM_GH_CALLER runs nothing; no binary allows, with no go or gh call; a stub that exits 2 gives exit 0 and nothing on either stream; a good stub gets `_lead-stop <root> <pwd>` and its stdout comes through (l.413-417, 525-554)
- to cmd/swarm/lead_stop_test.go: a story or epic newer than the kept step makes it stale through the real boardNewer (cmd/swarm/lead_stop.go:325)
user_caught, covered: who gets the line, and from which folder: TestUserCaught (cmd/swarm/user_caught_test.go:27), TestProject.
user_caught, left to internal/leadsession/hook_test.go: no binary, or a stub that exits 2, gives exit 0, no output and no go or gh call; hooks.json's UserPromptSubmit runs agent-state.sh working, then user-caught-reminder.sh, and only the reminder's stdout reaches the prompt.
hooks/agent-state.sh has no case here. bash-tests-builds' agent-start-tests-to-go runs it from Go, in cmd/swarm/moved_agent_state_test.go: do not repeat it.
gh_calls, covered:
- pass-through: TestGhShimPlain (cmd/ghshim/shim/shim_test.go:114), TestThroughPassesFilesArgsAndCode (internal/adapter/gh/through_test.go:129)
- log line and trim: TestLogLine, TestLogLineTimesInUTC, TestTrim (internal/ghshim/log_test.go:66,:93,:103), TestGhShimWhole (shim_test.go:238)
- signals: TestThroughSignals, TestThroughGhKilledGives137, TestThroughReturnsOnceGhExits, TestThroughKilledCallerEndsGh (through_test.go:226,:150,:165,:252)
- recursion and other shims, with a binary: TestRefuse, TestRealGh (internal/ghshim/realgh_test.go:48,:28), TestGhShimRefusals, TestGhShimSelf (shim_test.go:193,:226)
- via, log path, order on PATH: internal/ghenv/ghenv_test.go:15,:36,:56, TestFixtureBuildsTheFrame (cmd/swarm/frame_test.go:111)
gh_calls, left:
- to cmd/ghshim/shim/wrapper_test.go, the real bin/gh-shim/gh (l.196-263): with no binary the real gh gets args and stdin, its exit code and stderr alone come back, the three agent variables are unset, no go or gh download runs and nothing is logged; the ghshim beside the binary runs, else `swarm _gh-shim <path> args`; a bare SWARMDEV_BIN is the cwd's file. A copy of the shim that finds itself first on PATH, with a real gh later, exits 1 naming the folder (l.253-258). With no binary, SWARM_GH_SHIM_DEPTH reaches the real gh one higher, as 3 from 2 (l.249-250), and at 4 deep the call is refused (l.262-263). starter-shrink keeps all of these.
- to shim_test.go: a log that cannot be written still runs gh, quietly (l.88-90; ghShimLog, cmd/ghshim/shim/shim.go:262). TestGhShimPlain sets only CLAUDECODE and AI_AGENT: set CLAUDE_CODE_ENTRYPOINT too.
- to internal/sections/flow_gh_calls_test.go: flow's gh_calls section, which no Go test covers (flow_gh_calls.go:84): rows by role then subcommand, (all) rows, many, shares and <0.1%, torn lines skipped, the stop day, an agent's last role, no log yet, no lines in the window (l.298-350, 369-380)
- to internal/adapter/gh/through_test.go: a watcher pipe that cannot open leaves gh running (l.278-290), skipped where sandbox-exec cannot run
hooks/lead-stop.sh, hooks/agent-state.sh and hooks/user-caught-reminder.sh: cut the header comments to what the script does, how it finds the binary and why it cannot be Go. No code line changes.
Comments that name the deleted files: internal/leadstop/name_test.go:9, internal/leadstop/verdict_test.go:79.
No test is named TestBashCompare or TestMoved*: the merge queue's macOS run skips those (.github/workflows/macos.yml:109,:120). Write each stub program under syscall.ForkLock, as writeExecutable does (cmd/swarm/main_test.go:59); cmd/swarm/exec_write_test.go checks every package.

**Done when:**
- git ls-files shows none of the three files; git grep of their names finds only board/, docs/port-leftovers/, scripts/test-map.tsv, recorded data and comments under tests/.
- The PR has a table: each left case, its break, the bash FAIL line and the Go FAIL line. At least: drop lead-stop.sh's agent gate; let its binary's exit code through; let user-caught-reminder.sh's through; swap hooks.json's two UserPromptSubmit entries; make boardNewer return false; run `swarm _gh-shim` with a ghshim there; leave CLAUDE_CODE_ENTRYPOINT set; have the shim skip itself on PATH; drop the depth count with no binary; fail the call when the log cannot be written; count a torn line in gh_calls; take an agent's first role.
- git diff main -- hooks/ changes comment lines only, and wc -l of the three hooks adds to 60 or less. bin/ has no diff against main.
- go test ./internal/leadstop/ ./internal/leadsession/ ./internal/sections/ ./internal/adapter/gh/ ./cmd/ghshim/... passes with /bin first on PATH (bash 3.2) on the builder's Mac, and in CI's go-checks on Linux.
- The PR gives the new tests' own seconds and the go-checks-shard times.
