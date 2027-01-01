---
status: active
parent: sqlite-store
depends_on: []
---

# One day shows which prompts are the user's own

The first story of goal 2 of `sqlite-store`. It needs no store, so it starts at once.

The record wants a row for each prompt the user types, and no field of the hook's input says who typed it (`.swarm/epic-sqlite-store/review.md`, finding 1).
The rule is written from what one day on the real lead's session shows.

**Done when:**

1. While a file the lead writes under `.swarm/lead/` is there, the lead's hooks log one line to `.swarm/events.tsv` for each hook event that fires: the event, the prompt's id and the time, never any text. With no such file they log nothing new. A test gives the hook a prompt with a marker in it and finds the marker in no file.
2. It is on for one day in the lead's real session, and the lead notes, outside that log, when each of these happened: a typed prompt, a loop tick, a `wait --lead` exit, a subagent's report and a slash command.
3. A dated note in the docs gives what fired for each of the five and whether typing can be told from the rest, with the counts. It names the rule `prompt-rows` uses, or says there is none.
4. If there is none, the lead tells the user that the row for each prompt is dropped, and rewrites `prompt-rows`. The rewrite keeps `doctor`'s line for a silent Stop hook and `flow`'s count of requests, and says how a request with nothing to point to is closed without a row.
5. The same day shows the lead's Stop hook giving verdicts again. It gave none from 2026-12-15 because the session had started above the project, which #3430 fixed.
6. The log's code is gone again, unless `prompt-rows` uses them.

Out of scope: storing a row, and any change to what a hook decides.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** hooks/hooks.json:UserPromptSubmit, cmd/swarm/user_caught.go:the prompt's log line, cmd/swarm/lead_stop.go:the stop's log line, internal/hookinput/hookinput.go:the prompt's id, docs/reference-lead.md:what reaches the lead's hooks

**Your part:** start the lead's session again once, so that it loads the release with the log in it. It is a `kind: lead` story with a **You:** step.
