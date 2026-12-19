---
kind: code
status: ready
fix: true
depends_on: []
touches: [cmd/swarm/tell_test.go:tellRunGo, cmd/swarm/tell_test.go:tellSetup, internal/adapter/store/store_test.go:TestHasMakeTargetIsTrueOnlyForAMakefileWithTheTarget]
estimate_lines: 40
easy: false
---

# The tell and HasMakeTarget Go tests pass on a loaded runner

Two Go tests go red with no fault in the code under test, and each red drops a good PR from the merge queue.
Read from CI's logs on 2026-12-19:

- `TestTellHerdrWaitCutsTheNote`, in three of its cases, with `TempDir RemoveAll cleanup: unlinkat ...: directory not empty`.
  It failed four merge queue runs (#2428, #2438 twice, #2459) and PR runs of builder-rules-go, tidy-switch, wait-agent-pane-wire and init-switch.
  `TestTellPastAHungTask` failed #2457's queue run the same way.
- `TestHasMakeTargetIsTrueOnlyForAMakefileWithTheTarget` on macos-tests, with `HasMakeTarget for a Makefile with check = false, want true`.
  It failed on main at 9c69fbf and in #2442's queue run.

The likely cause of the first: `tell` starts a detached `_note-wake` or `_tell-queue-check`, and the stub swarm.sh those run writes `arms` in the test's temp folder.
The test ends without waiting for it, so the folder gains a file while `t.TempDir`'s cleanup removes it.
Confirm this before fixing it. Make the tests wait for the detached start to finish before they end, in the shared helper, so every case that starts one is covered.
Do not retry or ignore the cleanup's error.

The cause of the second: the case that wants true runs the real make under `storeTestMakeBound`, 2 s, which a loaded macOS runner can pass.
Give the rows that run the real make a longer bound, and leave the stub-make tests on theirs.

Change tests only. If the cause turns out to be in `tell` itself, say so in the PR and fix it there.

**Done when:**
- With the stub's detached arm made to sleep 1 s before it writes, the tell tests pass. With the wait taken out, the same run goes red with `directory not empty`, and the PR quotes the FAIL line.
- `go test ./cmd/swarm -run 'TestTell' -count=20` and `go test ./internal/adapter/store -run TestHasMakeTarget -count=20` pass, and the PR quotes both.
- gofmt -l . prints nothing; go vet ./... and go test ./... pass.
