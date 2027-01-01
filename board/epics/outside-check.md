---
status: active
parent: nothing-waits-unnoticed
depends_on: [waits-notified]
---

# A check outside any Claude session notices that the lead has stopped, and tells the user

One goal of `nothing-waits-unnoticed`, whose Problem section gives the evidence.

**Done when:**

1. The operating system's scheduler runs it every 5 minutes, once for the machine, over the projects in the file `waits-list` keeps.
2. It starts nothing. Its only output is a notification, a line in `.swarm/events.tsv` and the file of what was notified.
   Outside the projects it keeps one small file that says when it last ran, which item 8 reads.
3. With no watcher running, it sends the list's new items under `waits-notified`'s rules (at once or grouped, quiet hours, each once) and records them in the same file. The epic states the GitHub reads an hour this adds, and a test holds that number.
   With no watcher: none when nothing is new, 3 GraphQL calls once for each new PR, and 36 an hour for each PR that is not ready, so 360 with 10 of them. With a watcher running, none.
   A question that began after the watcher stopped is in no record, so what reaches the user is that the lead has stopped.
4. When the lead's session has gone (the process `.swarm/lead/leads.tsv` records is not running) on two checks in a row, it notifies the user, so within 10 minutes.
5. When the session is alive but no watcher has run and the lead has logged nothing for 15 minutes, the quiet that `no-wait:` counts, it notifies that the lead has been quiet that long, and names `swarm.sh wait --lead` as the fix.
   It says quiet, since from outside a long turn and a stopped loop look the same.
6. It notifies once for each stop, and says nothing for a project with no agent running and nothing on the list.
7. It is installed only on the user's yes, through a `kind: lead` story with a **You:** step, and removed by one command.
8. `swarm.sh doctor` says whether it is installed, when it last ran, and whether the job still points at the installed version.
9. `doctor` also says when it will not run: while the machine sleeps, after logout on Linux without lingering, and for a project in a folder macOS protects.
10. A test covers each case: session gone, lead quiet, and all alive, where it does nothing.
11. A test for the miss this epic fixes: the lead's loop has lapsed, no watcher runs and 12 PRs wait on the user. One notification goes out within two runs of the check, and it names both.

Out of scope: starting a watcher or a Claude session, and any action but a notification and its two records.

**Constraints:** the parent's Constraints and Non-goals hold here.

**Areas:** internal/iface/desktop.go:the scheduler methods, internal/adapter/desktop:the scheduler's job, cmd/swarm:the outside-check command and its install and remove, internal/doctor/doctor.go:the outside check, docs/running.md:the outside check

**Your part:** say yes to installing the check on this machine.
