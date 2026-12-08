---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: []
needs: the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadstop/doc.go, internal/leadstop/started.go, internal/leadstop/started_test.go, internal/leadstop/name_test.go, internal/leadstop/testdata/started/, scripts/test-map.tsv:internal/leadstop row]
estimate_lines: 290
easy: false
---

# Go decides whether the step next names has started, as lead-stop.sh's started does, with no caller yet

Rescoped in place and moved from port-hooks into this epic: lead-stop's decision must run in Go for the Stop hooks item, and started() (hooks/lead-stop.sh:248-259) is that decision. Its scope, touches and Done when stay as board/stories/hook-stop-started-go.md has them, with one change. Name(slug) takes the cut as a function the caller passes: lead-stop-go passes agentnames.Cut (agent-name-cut-go). So this story needs nothing from close-fields-go, and its Name test passes that Cut's recorded answers in. handover-store-methods (Store.ReadDir) and agent-state-go-check have merged, so depends_on is empty: the port-hooks epic blockers and close-fields-go are dropped. Only its epic:, depends_on, needs and this sentence change.

**Done when:**
- As board/stories/hook-stop-started-go.md has it, with Name's cases run through a cut function the test passes.
