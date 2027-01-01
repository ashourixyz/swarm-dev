---
kind: code
status: blocked
epic: outside-check
depends_on: [outside-lead-state, notify-watch, waits-ready]
needs: outside-lead-state (the lead's state and its items), notify-watch (lead_notify.go's items and Check), waits-ready (the number of GitHub reads for a PR)
touches: [cmd/swarm/outside_check.go, cmd/swarm/outside_check_test.go, cmd/swarm/moved_outside_check_test.go, "cmd/swarm/lead_notify.go:the step both senders run", bin/readonly/_outside-check, "docs/running.md:What the outside check sends", "docs/reference-lead.md:the outside check's reads", "docs/reference-logs.md:the line of a run that posted"]
estimate_lines: 250
easy: false
---

# The check of one project tells the user that its lead has stopped, and what waits on them

Needs from outside-lead-state: the lead's state, its items and the hold of the first run. From notify-watch: the step in cmd/swarm/lead_notify.go that makes the items, and its Check. From waits-ready: what one ready check reads. Copy none of it. It builds beside outside-run, which starts it as `swarm.sh _outside-check` in a project.

- `_outside-check` checks one project. notified.lock keeps it and the watcher apart. On a machine that shows no notification it stops at once. With a watcher running and the lead there, it calls Send with the lead kinds alone and reads no list, no herdr, no git and no gh. Otherwise it makes the list's items by lead_notify.go's step. With no watcher it calls Send with them, the lead's item and the kinds it read. With a watcher and the lead gone, the list only says whether anything waits, and Send gets the lead's item alone. On a first gone run it sends nothing.
- It starts no session, watcher or agent, and never merges, answers or stops anything.
- herdr answers outside a pane and starts no server. A login comes from waits' own read (waitsLogins), and a question from the record the last watcher left (.swarm/lead/stuck), for an agent herdr still shows stopped. A source that could not be read is not read, and its rows stay. A question that began after the watcher stopped is in no record, so what reaches the user is that the lead has stopped.
- GitHub reads, for each project with no watcher: none when nothing is new, 3 GraphQL calls once for each new PR, and 3 a run for a PR that is not ready: 36 an hour, 360 with 10 of them. With a watcher running, none. These count GraphQL for a PR with one page of threads. waits-ready also reads some things by REST: count those too, in a line of their own, and each further page of threads. They are what the fixture measures and no cap. State them in docs/reference-lead.md beside the watcher's.
- When Send posted, add one `outside-check` line to events.tsv: what it named (lead-gone, lead-quiet or waits) and how many. Do not use lead-woken, which next and flow read. A run that posts nothing adds no line, so add bin/readonly/_outside-check.
- Docs, a part What the outside check sends in docs/running.md: what it sends and when, and what it cannot see: a question that came after the watcher stopped, a lead resumed but not yet told to run /swarm-dev:swarm (it reads as gone), and that a PR is sent as not checked when gh's login is only a token in a shell.

**Done when:**

- The miss this epic fixes, through `_outside-check` with a stub gh, osascript and notify-send (CI is Linux: set DISPLAY, clear SWARM_NOTIFY and the SSH names, count either): 12 PRs held for the user and no watcher. With a live lead 20 minutes quiet, the first run posts once and names the quiet lead and 12. With a dead one, the first run posts nothing and the second posts once and names both. A third run posts nothing. Send the list in the first gone run and it goes red.
- TestOutsideReads, 12 runs 5 minutes apart through the stub gh: 10 new ready PRs make 30 GraphQL calls in the first run and none after, 10 that are not ready make 360 in all, and with a live watcher none. Its REST calls are counted apart, with a PR of two thread pages and a board branch with no PR among the fixtures. The numbers match docs/reference-lead.md. Ask for known PRs again and it goes red.
- A test: with the lead alive and a watcher running, a run starts no gh, git, herdr, osascript or notify-send and leaves every file of the project as it was. Build the list before the watcher check and it goes red.
- A test: a run that posts adds exactly one outside-check line, and one that posts nothing adds none. Drop the bin/readonly file and it goes red.
- A test: with no watcher, an expired login and a question the last watcher recorded but did not send are each in the run's post, and a stuck file that cannot be read keeps its rows. Leave the two kinds out and it goes red.
