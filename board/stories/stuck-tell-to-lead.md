---
kind: code
status: ready
epic: tells-kept
depends_on: []
touches: [internal/tellcheck/check.go:Pass, internal/tellcheck/check_test.go, internal/tells/files.go:the queue's settings, "docs/reference-building.md:The check drops a queued tell"]
estimate_lines: 130
easy: false
---

# A queued tell that cannot be delivered for 30 minutes goes to the lead

The queue's check looks once a minute and sends when the agent is idle. For an agent that stays waiting on a question, or whose session gives no state, it does nothing (internal/tellcheck/check.go:Pass), for ever: the tell sits in the queue and nobody is told. An agent that was busy when the tell was queued can get there today.

- Count the looks in a row that find the agent neither idle nor busy and send nothing, as `ListTries` counts looks with no agent list: a counter file beside `.listfail`, cleared by an idle or busy look and by a hand-off. A new check starts from none.
- At `StuckTries` (30, a constant next to ListTries) hand every tell of that agent to the lead with `Handoff`. The why names the state and says it was never sent, so the line `wait --lead` prints says what to clear.
- Count looks and not the tell's age: a newer nudge replaces the older and its time, so a sender that repeats itself would keep an age from ever passing the limit.
- A busy agent is never counted. A long turn is not stuck.
- Say it in docs/reference-building.md beside the other hand-offs.

**Done when:**

- A test runs 30 looks at an agent waiting on a question: after 29 the tell is queued, after 30 the lead has its `.undelivered` line and its whole text. The same for an agent with no state. Take out the count and it goes red.
- A newer nudge queued at look 20 does not move the limit. Use the tell's age and it goes red.
- One busy or idle look clears the count, and 100 busy looks hand nothing over.
- A check started after another ended begins from none.
