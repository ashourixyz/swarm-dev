---
kind: code
status: ready
depends_on: []
touches: ["cmd/swarm/conduct.go:start", "internal/conduct/start.go:the conductor record check", "cmd/swarm/conduct_test.go:a second start within the first's brief"]
estimate_lines: 120
easy: false
fix: true
loop: true
---

# A second `swarm.sh conduct <epic>` a few seconds after the first starts no second conductor

On 2026-12-27, events.tsv logged two ok `conduct after-ports-lead-items` lines, at 01:09:08Z and 01:09:13Z, and two ok `conduct wake-floor` lines, at 01:09:13Z and 01:09:19Z. Both pairs came from the lead's pane (w1:p1). The second start renamed the first conductor to `conduct-<epic>-done` while it was still working on its brief, so two conductors drove one epic until the lead closed the extra. Each one could start the same story's build.

Find which two callers started each pair: the lead's drive, `swarm.sh next`'s own conductor start, or the lead's `conduct`. Then make a start refuse, or turn into a no-op that says so, while a conductor of that name is starting or running: its record is in .swarm/state, or its pane is in herdr's list. Today's rename of a live conductor to `-done` must never happen. A start after the old conductor has reported, or is gone, still renames and starts as today.

**Done when:**
- go test: two `conduct <epic>` starts 5 s apart start one conductor, and the second prints why it started none. A start after the first has reported starts a new one.
- The PR names the two callers that raced on 2026-12-27, from events.tsv and the lead's logs.
- On a worktree copy without .git, dropping the new check makes the test go red, and the PR quotes the FAIL line.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
