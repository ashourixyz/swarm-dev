---
kind: code
status: ready
fix: true
touches: [internal/herdrwait/poll_loop_test.go:TestPollLoopStaysQuiet, tests/events_test.sh:a TERM leaves no temp file, tests/codex_test.sh:the TERM-ignoring codex case]
estimate_lines: 60
---

# Three timing tests that fail on a loaded CI runner

Each of these failed once on CI and passed on a rerun of the same commit, so each is a timing assertion too tight for a busy runner, not a bug in the code it covers:

- `internal/herdrwait/poll_loop_test.go`, `TestPollLoopStaysQuiet/a_dead_process's_file_of_the_session_says_idle` (line 357): "Run ran 2 slices in 500.19ms, want a run of many slices to the deadline". It failed `macos-tests` in the merge queue for the v0.47.1 release (https://github.com/ashourixyz/swarm-dev/pull/2024, run https://github.com/ashourixyz/swarm-dev/actions/runs/49097291835), a PR that changed only the version.
- `tests/events_test.sh`, "a TERM leaves no temp file" (line 172): red on test-shard (3) on https://github.com/ashourixyz/swarm-dev/pull/2007.
- `tests/codex_test.sh`, the TERM-ignoring codex case, which stopped 9 s late on test-shard (3) on https://github.com/ashourixyz/swarm-dev/pull/1873.

For each, find what the assertion times and make it hold on a slow runner without losing what it checks.
Prefer waiting on the event itself (a file appears, a process exits, a count reaches its value), with a generous bound, over a fixed sleep or a tight wall-time limit.
Where the test counts work done within a window, lengthen the window or assert a lower count that still fails when the loop stops early.
Keep each test's name and what makes it go red.

**Done when:**
- (1) Each of the three tests still goes red when the behaviour it guards breaks: on a worktree copy without `.git`, break that behaviour and the PR quotes each test's FAIL line.
- (2) Each passes 20 runs in a row under load locally (at most 4 CPUs, `JOBS=4`), and the PR says how it was loaded.
- (3) `gofmt -l .` prints nothing; `go vet ./...`, `go test ./internal/herdrwait/` and `scripts/select-tests.sh --run` pass.
