---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadstop/cache.go, internal/leadstop/cache_test.go, internal/iface/stamp.go, internal/adapter/store/stamp.go, internal/adapter/store/stamp_test.go]
estimate_lines: 200
easy: false
---

# Go keeps lead-stop's step between stops, with no caller yet

Reused as planned and moved from port-hooks into this epic (the user's call, recorded in the epic's Decided by the lead): its scope, touches and Done when stay as board/stories/hook-stop-cache-go.md has them. It needs nothing from another story; only its epic: and its depends_on change, the port-hooks epic blockers dropped.

**Done when:**
- As board/stories/hook-stop-cache-go.md has it.
