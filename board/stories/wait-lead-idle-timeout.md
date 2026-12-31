---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [internal/leadwait/loop.go:run, cmd/swarm/lead_wait.go, docs/reference-lead.md:the timeout line]
estimate_lines: 120
easy: true
---

# wait --lead does not end on its timeout while no agent runs

**Scope:**

`wait --lead` ends each hour with `timeout: nothing new in 60 min` and the lead starts it again. With no agent running that is a paid turn an hour for nothing, so the lead leaves it off and then hears of nothing.

- At the timeout, when the last read of herdr's agent list worked and shows no agent of this project other than the lead, start another period in the same run and print nothing. Each poll goes on as before, the drive's tick and the queue included.
- When an agent runs, or the list could not be read, it ends as now. A timeout given on the command line always ends it.
- Say so in docs/reference-lead.md, in the timeout line's own item.

**Done when:**
- A test with a fake clock: no agents gives no line past two periods, and a queue item then still ends the run with its line; one agent gives the timeout line; a failed list gives it too; an explicit timeout ends it.
- Break the agent check and the test goes red.
