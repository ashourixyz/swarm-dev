---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/hookinput/hookinput.go, internal/hookinput/hookinput_test.go, internal/hookinput/testdata/, scripts/test-map.tsv:internal/hookinput row]
estimate_lines: 200
easy: false
---

# Go reads a hook's JSON input as the three hooks read it, each caller's trim included, with no caller yet

Reused as planned and moved from port-hooks into this epic (the user's call, recorded in the epic's Decided by the lead): its scope, touches and Done when stay as board/stories/hook-input-go.md has them. It needs nothing from another story; only its epic: and its depends_on change, the port-hooks epic blockers dropped.

**Done when:**
- As board/stories/hook-input-go.md has it.
