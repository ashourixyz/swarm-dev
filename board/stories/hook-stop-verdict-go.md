---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadstop/verdict.go, internal/leadstop/verdict_test.go, internal/events/events.go:forbidden, internal/events/events_test.go:Forbidden case]
estimate_lines: 180
easy: false
---

# Go words lead-stop's block, logs its verdict and takes its deadline, with no caller yet

Reused as planned and moved from port-hooks into this epic (the user's call, recorded in the epic's Decided by the lead): its scope, touches and Done when stay as board/stories/hook-stop-verdict-go.md has them. It needs nothing from another story; only its epic: and its depends_on change, the port-hooks epic blockers dropped.

**Done when:**
- As board/stories/hook-stop-verdict-go.md has it.
