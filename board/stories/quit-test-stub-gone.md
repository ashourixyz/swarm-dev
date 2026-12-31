---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/adapter/gh/through_test.go]
estimate_lines: 30
easy: true
---

# The QUIT test waits until its stub gh is gone, however many TERMs it gets

**Scope:**

`TestThroughWithNoSignalLeft` (internal/adapter/gh/through_test.go) still flakes after #3300. It failed a merge queue run of #3301 on Linux: https://github.com/ashourixyz/swarm-dev/actions/runs/52899474990. The stub's log held `got TERM` twice, and `throughWaitTerm` accepts it once only.

- The stub's `run` mode goes on after a TERM, so a second one writes to the log again, perhaps while the temp folder is being deleted. That leaves #3300's first failure possible too, and makes `throughWaitTerm`'s comment wrong for `run`.
- Likely source of the second TERM, not proven: `through_linux.go` starts gh with `Pdeathsig: SIGTERM`, which Linux can send again as each thread of the dying parent ends.
- Fix the test: wait, with a bound, until the stub process itself has gone, or use a stub that ends on its first TERM. No sleep, and no cleanup that ignores its error. Check the other tests that call `throughWaitTerm` for the same fault, and correct the comment.
- Say in the PR whether a real gh that gets TERM twice comes to harm. If it does, stop and tell the lead: that is product code and a story of its own.

**Done when:**
- The PR shows the failure made to happen on the base, by sending the stub a second TERM, and the same run passing with the fix.
- `go test -run TestThrough -count=50 -timeout 15m ./internal/adapter/gh` passes here, and CI's Linux job passes.
- The diff changes only `through_test.go`.
