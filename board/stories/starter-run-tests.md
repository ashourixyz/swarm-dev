---
kind: code
status: ready
epic: go-starter-tests
port: true
depends_on: []
touches: [internal/starter/run_test.go, cmd/swarm/report_read_argv_test.go, cmd/swarm/agent_env_test.go, internal/agentenv/launch_test.go:TestLaunchTextReadBack and the login shells, cmd/swarm/report_budget.go:the env_allowlist comment, AGENTS.md:SWARMDEV_REPORT_BUDGET line, docs/port/README.md:binary_build and binary_dispatch line, tests/binary_build_test.sh, tests/binary_source_test.sh, tests/binary_dispatch_test.sh, tests/binary_find_test.sh, tests/env_allowlist_test.sh, .github/workflows/macos.yml:SUBSET, .github/workflows/macos.yml:Check bash on PATH is 3.2]
estimate_lines: 420
---

# Move the tests of how swarm.sh finds, builds and runs its binary from bash to Go, and drop env_allowlist_test.sh

**Scope:**

Deletes tests/binary_build_test.sh (285 lines), tests/binary_source_test.sh (159), tests/binary_dispatch_test.sh (286), tests/binary_find_test.sh (140) and tests/env_allowlist_test.sh (508). bin/ and hooks/ do not change.
New file internal/starter/run_test.go, in a test-only package. starter-first-call-tests adds first_call_test.go beside it: share nothing with it, start helper names with run, and put the package's one TestMain here. Its cases run the real bin/swarm.sh. SWARMDEV_BIN is the test binary itself, under a probe variable whose name does not start SWARMDEV_: TestMain then prints os.Args, the pid and the environment as JSON, or waits for a signal. A script cannot stand in, as #! loses argv[0]. Assert exit code, stdout, files and the cause in stderr, not whole sentences: starter-shrink rewrites bin/ later.
binary_dispatch, covered:
- project, board, home, args, stdin, settings: TestFixturePrintsTheFrame (cmd/swarm/frame_test.go:90), TestMainBuildsTheFrameUnderSwarmSh (cmd/swarm/main_test.go:557)
- failure line and code: TestFixtureFailsAsDieDoes (frame_test.go:141); SWARM_FORBID_PROJECT: TestMainFrameStops (main_test.go:582); unknown name: TestUnknownNameExits2 (frame_test.go:181)
- _resend-busy finds `swarm.sh wait <agent>`: TestResendBusy (internal/noagent/procs_test.go:60), TestResendBusyExits (cmd/swarm/prompt_lines_test.go:284)
binary_dispatch, left to internal/starter:
- stale SWARMDEV_* names dropped but SWARMDEV_BIN and SWARMDEV_REPORT_BUDGET; SWARMDEV_HOME and SWARMDEV_DISPATCHED set (l.104-112)
- merge gets PLUGIN, MARKETPLACE and PLUGIN_CACHED, and both TTY flags empty off a terminal and 1 on one (l.113-125). Go's standard library opens no pty: run that case under script(1), `script -q /dev/null <cmd>` on macOS and `script -qec '<cmd>' /dev/null` on Linux. It fails, not skips, where script is missing.
- a bare SWARMDEV_BIN is the cwd's file, never PATH's (l.127-136); no binary exits 1, and 2 for wait-pr and dropped-lines (l.138-143); an installed copy runs <copy>/swarm (l.145-154)
- exec in place: same pid; TERM, INT and HUP reach it; its exit code is final (l.156-197); ps reads `swarm.sh <command> <arg>` (l.198-262); no gh or go call in any of them (l.275-283)
binary_dispatch, left to cmd/swarm/report_read_argv_test.go: the binary run with argv[0] swarm.sh, and no swarm.sh on PATH, still starts its detached _report-read (l.263-273; cmd/swarm/bridge.go:403).
binary_build and binary_source, left to internal/starter, on a tree whose cmd/swarm/main.go is a few lines, built by the real go:
- the first call builds and runs; a newer .go, .txt, bin/settings file or go.mod rebuilds; nothing newer, or a newer .swarm/ or docs/ file, keeps inode and mtime (build l.90-132)
- a compile error exits 1 with Go's error and leaves the old binary and no swarm.build-* (l.142-156); cmd/ghshim is built beside it, and again when missing or older (l.158-171)
- a cmd/ghshim that does not compile, after swarm did, exits 1; both old binaries keep inode and mtime and no *.build-* is left (l.172-178)
- no go on PATH says so in one line (l.181-202)
- a copy with no .git builds with no gh or curl call (l.204-232); a copy with no go.mod, or one in the plugin cache, asks gh first and runs no go (l.234-257); two calls at once both succeed (l.259-274)
- a build that fails under a Go older than go.mod asks for (a stub go) exits 1, its output holds go.mod's version, and the good binary is unchanged; a KILL mid-build leaves the good binary (binary_source). Do not pin the line's wording or a probe of the installed Go.
binary_find, left to internal/starter, through a bash that sources bin/binary.sh: an executable SWARMDEV_BIN prints its path; a missing, non-executable, folder or empty one returns 1 with one line; unset gives <root>/swarm for a checkout, a worktree and a copy, else 1; sourcing prints nothing, changes no shell option and starts no gh or go (l.76-137).
env_allowlist, covered:
- values, prefixes, absolute SWARM_PROJECT, SHELL, ZDOTDIR, wrapper removed: TestLaunchTextReadBack (internal/agentenv/launch_test.go:29)
- typed line, modes, ZDOTDIR files: TestLaunchLine (launch_test.go:97), TestCleanEnvTyped, TestCleanEnvAfresh (internal/startenv/cleanenv_test.go:75,:106)
- retries: TestCleanEnvFails, TestCleanEnvFileFails (cleanenv_test.go:132,:175), TestStartFreshPane, TestStartFreshPaneFails, TestStartOuterRetry (internal/start/start_test.go:314,:332,:345), TestStartLoop, TestStartLoopStacked (internal/story/startloop_test.go:25,:77), TestUnclear (internal/startretry/unclear_test.go:12)
- PATH and the gh log: TestVarsSetsAllFour, TestVarsPath (internal/ghenv/ghenv_test.go:15,:36)
- a story's and the config's names, and refusals: TestReserved, TestStoryEnv, TestAgentEnvNames (internal/agentenv/storyenv_test.go:12,:40,:103), TestStoryEnvFiles, TestStoryEnvAgentNamesEntry (cmd/swarm/story_env_test.go:31,:127), internal/story/build_test.go:333, TestEpicEnv (internal/conduct/env_test.go:101), TestListSplits (internal/config/config_test.go:265), internal/frame/build_test.go:77
- a restore: TestRestoreEnvIsTheWrappers (internal/agentenv/restore_env_test.go:55), TestRestoreRunTakenFile, TestRestoreRunEnds (cmd/swarm/restore_run_test.go:127,:142)
env_allowlist, left:
- internal/agentenv/launch_test.go: TestLaunchTextReadBack compares the whole set of names, with SWARMDEV_BIN and SWARMDEV_REPORT_BUDGET among the decoys, so one extra name fails it. A real `zsh -lc` and `bash -lic` under the wrapper's ZDOTDIR see no name that HOME's startup files export, and keep PATH's order (skipped where zsh is absent).
- cmd/swarm/agent_env_test.go, one wiring test, as the covered rows above test the rules apart: with a stub herdr that runs the typed line as a pane does, `agent` for a story with `env: [FAKE_SECRET]` starts an agent that has FAKE_SECRET and not the lead's other secret, and `conduct` of its epic does the same (l.202-213).
.github/workflows/macos.yml, and only this story edits it in wave 1: SUBSET and its comment lines lose the five files; the step `Check bash on PATH is 3.2` drops `matrix.shard == 2`, since internal/starter runs on shard 1.
Also: AGENTS.md:497 and cmd/swarm/report_budget.go:15 name TestLaunchTextReadBack in env_allowlist_test.sh's place; docs/port/README.md:81 names internal/starter.
No test is named TestBashCompare or TestMoved*: the merge queue's macOS run skips those (.github/workflows/macos.yml:109,:120). Write each stub program under syscall.ForkLock, as writeExecutable does (cmd/swarm/main_test.go:59); cmd/swarm/exec_write_test.go checks every package.

**Done when:**
- git ls-files shows none of the five files; git grep of their names finds only board/, docs/port-leftovers/, scripts/test-map.tsv, recorded data (testdata/, tests/dropped_holds_cases/) and tests/ files that name one in a comment or a fixture list.
- go test ./internal/starter/ ./internal/agentenv/ passes with /bin first on PATH (bash 3.2) on the builder's Mac, and in CI's go-checks on Linux.
- The PR has a table: each left case, its break, the bash FAIL line and the Go FAIL line. At least: drop the SWARMDEV_ scrub; drop `exec`; drop `-a swarm.sh`; leave the TTY flags empty on a terminal; exit 1 for wait-pr with no binary; look SWARMDEV_BIN up on PATH; ignore a newer go.mod; build straight to <root>/swarm; move swarm into place before ghshim compiles; use argv[0] in bridge.go; add one name to AGENT_ENV; start the agent with no story names.
- git grep finds no macos.yml line that names one of the five files, and the bash 3.2 step's `if` names no shard.
- bin/ and hooks/ have no diff against main.
- The PR gives the new tests' own seconds and the go-checks-shard times.
