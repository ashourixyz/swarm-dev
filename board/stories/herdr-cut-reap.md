---
kind: code
status: ready
epic: flakes
fix: true
touches: [internal/adapter/herdr/procs.go:run, internal/adapter/herdr/lists_test.go:group cut cases, scripts/test-map.tsv:internal/adapter/herdr lists row]
estimate_lines: 100
easy: false
---

# Reap herdr's process group before a cut list read returns, so fx_swarms_cut leaves no stub running

Cause (the plan's survey, strong but not yet proven): `run()` returns the moment its context ends (internal/adapter/herdr/procs.go:49-50).
The group SIGKILL is sent by exec's own goroutine (internal/adapter/herdr/herdr.go:61-66), and `swarms` prints its error and exits at once (cmd/swarm/swarms.go:65-80).
So the kill can be lost, and the herdr stub and its `sleep 60` run on: `STUCK swarms_cut (a)` in run 49105428690, job 151052846825 (tests/diff_fixtures_swarms.sh:245-251, tests/diff_run.sh:903).

Fix in `run()`: after the context ends, wait for `cmd.Wait`, bounded by a named constant, before returning `ctx.Err()`.
`run()` serves every list read (Panes, Workspaces, Tabs) and Processes, so an unbounded wait would hang every cut read past `next`'s 30 s limit: the bound is part of the fix.
The existing TestListsGroupKillsChildAtCut polls for the child to end (lists_test.go:71-89), so it cannot see the race.
The new test asserts what `run`'s return must guarantee (herdr reaped, for example `cmd.ProcessState` set), not that the child is gone: `kill(pid, 0)` succeeds on a zombie.
The fixture stays as it is.
Add `internal/adapter/herdr/procs*.go` to scripts/test-map.tsv's lists*.go row (:565), so select-tests runs the tests that make cut list reads.
No port story touches these files.

**Done when:**
- A new Go test in internal/adapter/herdr cuts a Group list (or `run`) on a stub herdr that hangs with a child in its group. Right after the call returns, with no wait or poll, it asserts herdr was reaped.
- A second new test: on a stub that ignores the kill (`cmd.Cancel` a no-op), `run` returns within the named bound.
- On a worktree copy without .git, with `run()` back to returning at `ctx.Done()` before `cmd.Wait`, the first test goes red; run it with `go test -count=20 -run <TestX>` and quote how many of the 20 failed. With the bound removed, the second test goes red. The PR quotes each `--- FAIL: TestX` line, and `swarm.sh fail-lines` passes on the body.
- `go test ./...`, `gofmt -l .` (prints nothing), `go vet ./...` and `errcheck ./...` pass, TestListsGroupKillsChildAtCut and TestListsCutAtBound included.
- The PR names the cause above and links run 49105428690 job 151052846825.
- Repeat runs: the builder reruns its own PR's diff-run shard job that runs fx_swarms_cut 10 times with `gh run rerun --job`, and links each attempt, naming the head each ran on. No attempt prints `STUCK swarms_cut (b)`, the fixed side. A `STUCK swarms_cut (a)` is the base's unfixed race: the PR names it and says these reruns show no regression, not that a rare race is gone. main's record after the merge is flakes-record's to read.
