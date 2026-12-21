---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/stacked/lines.go:could not check line, internal/stacked/lines_test.go:fetch cut cases, cmd/swarm/stacked.go:fetchBranch, cmd/swarm/stacked_test.go:fetch cut case]
estimate_lines: 120
easy: true
---

# A stacked child whose fetch ran out of status's time still gets its merge line

`swarm.sh status` prints `<child>: could not check story/<child> on origin` for most stacked stories on a loaded machine, so conductors get no `merge <ref>` line for a child whose parent moved or merged.
conduct-port-wait-agent saw it on 2026-12-19 for 12 of the board's 13 stacked stories, off and on. Each branch was on origin, a fetch by hand took about 0.4 s, and the GitHub budget was not spent.

The line comes from internal/stacked/lines.go:154, when FetchBranch returns neither RefYes nor RefOther.
cmd/swarm/stacked.go:249-253 (fetchBranch) gives each fetch only the time status's window has left. On a loaded machine a slow status leaves none, and a cut fetch reads the same as a missing branch.

Tell a fetch cut by the window from a branch that is not there:
- When the fetch was cut or never started for lack of time, and the repo already has `origin/story/<child>` from an earlier fetch, check against that ref. The line says the ref may be stale, for example `(origin/story/<child> as last fetched)`.
- With no such ref, the line names the time limit, `could not fetch story/<child> in status's time`, never `could not check`.
- A branch that is really not on origin keeps today's line.

**Done when:**
- internal/stacked/lines_test.go has three cases: a cut fetch with a local origin ref gives the merge line with the stale note; a cut fetch with no local ref gives the time-limit line; a branch origin does not have gives today's line. Each fails with the change reverted, and the PR quotes the FAIL lines.
- cmd/swarm/stacked_test.go holds a window with no time left handing the cut through as cut, not as a missing branch.
- gofmt -l . prints nothing; go vet ./..., errcheck and go test ./... pass; scripts/select-tests.sh --run passes.
