---
kind: code
status: blocked
epic: login-check
depends_on: [login-before-build, notify-watch]
needs: login-before-build (.swarm/logins and its reader), notify-watch (the step in cmd/swarm/lead_notify.go that makes the items)
touches: [cmd/swarm/status_waits.go:loginRows, "cmd/swarm/status_waits_test.go:the logins", cmd/swarm/waits.go:waitsLogins, "cmd/swarm/waits_test.go:the logins", "cmd/swarm/lead_notify.go:the login items", "cmd/swarm/lead_notify_test.go:the login items", "docs/reference-building.md:swarm.sh waits, the logins"]
estimate_lines: 150
easy: false
---

# A login that stopped a build from starting is on the list and notifies at once

Needs from login-before-build: `.swarm/logins` and its reader. From notify-watch: the step in cmd/swarm/lead_notify.go that makes the items.

- status's Waiting on you section and `swarm.sh waits` give one row for each line of `.swarm/logins`: `login: <gh|Claude>, expired or missing, so no build starts, exit: <gh auth login|/login>, waiting <age>`. It comes beside the rows of agents that stopped on a login, and has no pane, so the command to run stands for the link.
- The list runs no check of its own. The row goes when a build's check passes, which a waiting conductor tries every 5 minutes.
- The watcher sends it as the item kind a login already has (notify.Login, at once). Its key is the login's name and the line's time, so two refusals of one expired login notify once.
- A file that cannot be read says so in the row's place, and its kind counts as not read, so no notified row is dropped.
- Add the test the epic's item 4 asks for. The row for an agent that stopped is there since waits-missing-rows, so this is a test and no new rule.
- Docs: docs/reference-building.md.

**Done when:**

- A test: with a gh line in `.swarm/logins`, status and `swarm.sh waits` print the same row with its age and `gh auth login`, and neither starts gh or claude. Leave the file out of one of them and it goes red.
- A test through the watcher's step: that line gives one post in the first poll and none in the second, and a new line after the first went gives one more. Key it by the login's name alone and it goes red.
- A test: a builder of a ready story whose session log ends on an expired login is on both lists with its pane. Leave builders out of loginRows and it goes red.
- A test: a file that cannot be read gives the not-read row and keeps the notified row. Take it as empty and it goes red.
