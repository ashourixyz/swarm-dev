---
kind: code
status: ready
depends_on: []
touches: ["cmd/swarm/status_waits.go:loginFileRows", "internal/logins/logins.go:apply and Record", "cmd/swarm/story_logins.go:the logins checked", "docs/reference-building.md:an expired login's row"]
estimate_lines: 120
easy: false
---

# A login's row leaves the list once the login works again

A failed login check writes a row to `.swarm/logins`, and only a later story start whose check passes takes it off.
So after the user logs in again, `swarm.sh waits` and `status` go on listing `login: gh, expired or missing, so no build starts`, with the very command the user just ran as its exit. With no story left to start, it stays for good.
A Claude row also stays once the session runs on Bedrock, Foundry or Vertex, since Claude is then no longer checked.

When the file has a row, the readers of the list (`waits`, `status` and the watcher's notifications) run that login's own free check again and drop the row when it passes. With no row they run no check, as today.
A row of a login that is no longer checked goes too.
A check that cannot tell, such as one made offline, keeps the row.

**Done when:**

1. A test: a gh row, and a gh stub that now answers 200. `waits` prints no login row and the file no longer holds it. It fails on today's code.
2. A test: the row stays when the stub answers 401, and when it fails as it does offline.
3. A test: a Claude row goes when the session is not on a Claude login.
4. A test: with no row, `waits` and `status` make no login check.
5. The watcher reads the list each minute: the PR says how many checks an hour a standing row costs, and a test holds at most one a minute.
