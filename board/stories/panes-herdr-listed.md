---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/panes/records.go:herdrState, internal/panes/listed.go, internal/panes/listed_test.go, scripts/test-map.tsv:internal/panes listed row]
estimate_lines: 120
easy: false
---

# internal/panes tells whether herdr lists an agent with a known status, through its one agent_status reader, with no caller yet

Reused as planned and moved from port-hooks into this epic (the user's call, recorded in the epic's Decided by the lead): its scope, touches and Done when stay as board/stories/panes-herdr-listed.md has them. Its story dependencies panes-records-go and agent-state-go-check have merged, so only its epic: and depends_on change, the port-hooks epic blockers dropped. lead-stop-go passes Listed to hook-stop-started-go's live walk.

**Done when:**
- As board/stories/panes-herdr-listed.md has it.
