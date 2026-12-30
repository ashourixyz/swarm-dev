---
kind: chore
status: ready
depends_on: []
touches: [cmd/swarm/signals.go:frameStop, cmd/swarm/signals_test.go:TestFrameStopWithNoSignalLeft, internal/adapter/gh/through.go:Through, internal/adapter/gh/through_linux.go:throughStart, internal/adapter/gh/through_test.go:TestThroughWithNoSignalLeft]
estimate_lines: 60
easy: true
---

# frameStop never catches every signal, so Go's own SIGURG cannot end a test run

On 2026-12-30 the merge queue dropped #3221 on macos-shard (2): cmd/swarm's test binary ended with `exit status 144` and named no test (https://github.com/ashourixyz/swarm-dev/actions/runs/52804855711/job/163451365521). The cause is on main, so it can drop any PR:

1. TestBoardLockFailuresAndUsage runs `ignoreStops`, which leaves TERM, HUP and INT ignored for the rest of the process.
2. TestCloseCutSharedIsLogged then runs `frameStop`. Its `signal.Notify(caught, signalsNotIgnored()...)` gets an empty list, and Go takes that as every signal.
3. Go sends itself SIGURG to preempt a goroutine. `frameStop` takes it as a stop and exits 128 + 16 = 144.

#3221's builder got CI's exact output from that pair of tests by sending one SIGURG there. The comment on that line, "never none", is wrong inside a test process.

**Scope:**
- `frameStop` makes no such catch when no signal is left to catch, as the other catches in signals.go already do. Correct the comment.
- The same guard on the two `signal.Notify(caught, sigs...)` calls in internal/adapter/gh: through.go and through_linux.go. They did not cause this failure.
- Look for any other `signal.Notify` over a list with no guard, and fix it here.

**Done when:**
- A test runs `frameStop` in a process of its own with TERM, HUP and INT ignored, sends it SIGURG, and the run goes on to its own exit code. On the old code it exits 144. The PR shows both.
- A test does the same for `Through`: with the three ignored, a SIGURG is not caught.
- The existing signal tests pass, and `go test -run 'Signals|FrameStop|StopContext|IgnoreStops' -count=20 ./cmd/swarm` passes.
