---
kind: code
status: ready
epic: prompt-hook-day
depends_on: []
touches: ["hooks/hooks.json:UserPromptSubmit", "hooks/hooks.json:UserPromptExpansion", "cmd/swarm/user_caught.go:userCaught", "cmd/swarm/prompt_log.go", "internal/hookinput/hookinput.go:Fields", "docs/reference-lead.md:the prompt log", "docs/reference-logs.md:prompt-hook"]
estimate_lines: 200
---

# The lead's hooks can log which prompts reach them

Nobody knows which prompts fire the lead's hooks, or whether the input tells the user's typing from a loop tick, a finished background task or a subagent's report.
This adds a log for one day's test. `prompt-hook-run` runs it.

While the file `.swarm/lead/prompt-log` exists in the project, and only in the lead's own session (`hookLead.project`), each `UserPromptSubmit` and `UserPromptExpansion` event appends one line to `.swarm/events.tsv`.
The line holds the event's name, the prompt's id, and the names of the input's top-level keys, sorted.
It never holds a value of any other key: not the prompt, not its length and not the session's title. An id that is not a short plain id is logged as `-`.
The Stop hook already logs its verdict, so it needs nothing.

Check Claude Code's hooks reference for the id's key and for what `UserPromptExpansion` is before you write, and say in the PR which version of the page you read.
Register the second event only if it exists. With no such file, nothing new is logged and no output changes.
The lead writes the file by hand. Add no setting and no command.

**Done when:**

1. A test gives each event an input with a marker in the prompt, the session's title and an attachment, with the file there, and finds one line with the event, the id and the key names, and the marker in no file under `.swarm/`.
2. The same test with no file finds no new line.
3. An agent's session, and a session the lead file does not name, log nothing. A test shows both.
4. A hook that cannot write the line still lets the prompt through and prints what it printed before. A test shows it.
5. `docs/reference-lead.md` says how the file turns the log on and off, and `docs/reference-logs.md` gives the line.
