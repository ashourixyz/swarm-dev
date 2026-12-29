---
kind: code
status: ready
depends_on: []
touches: [internal/stall/stalled.go:stalledBackground, internal/waitagent/settle.go, cmd/swarm/wait.go:turnStopped, internal/bgtasks/bgtasks.go, docs/reference-building.md:wait --stall and stuck rules]
estimate_lines: 100
easy: false
---

# wait --stall returns for a builder that stopped on a question with a shell still running

On 2026-12-29 the builder of retired-bin-lib-gone ended its turn on two questions at 02:04Z while a background shell of its own still ran. Its conductor's `swarm.sh wait --stall` did not return, and nobody saw the questions until the lead read the pane (the bash-retired report, "What went wrong"). The wait holds a builder with a background task as busy, which is right while it waits on that task and wrong once it has asked something. The conductor had also chained two waits in one command, so confirm the cause on the base first.

**Done when:**
- A Go test gives an idle builder whose last message asks a question and whose background shell still runs, and the wait returns and names it. One whose last message says it waits on that shell still holds the wait.
- The PR says which signal tells the two apart, and why it does not wake a conductor for a builder that is only waiting.
