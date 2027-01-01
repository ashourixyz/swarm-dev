---
kind: lead
status: blocked
epic: waits-notified
depends_on: [notify-watch, notify-doctor]
needs: notify-watch (the notifications the quiet hours hold), notify-doctor (the test and the yes form)
touches: [board/stories/notify-confirm.md, .claude/swarm/config:quiet_hours]
estimate_lines: 0
easy: true
---

# Lead: the user sees the test notification on this Mac and sets their quiet hours

Needs notify-watch and notify-doctor in the installed version: check `swarm.sh version` against the release that holds both before you start.

- The lead runs `swarm.sh doctor` in its own pane. It posts the test.
- **You:** say whether you saw the notification. If not, allow Script Editor in System Settings > Notifications, turn off any Focus, and the lead runs doctor again.
- The lead writes your words to a file with the Write tool and runs `swarm.sh doctor --asked-file <file>`.
- **You:** give your quiet hours, such as 22:00-07:00, or say you want none.
- The lead sets `quiet_hours` in .claude/swarm/config, or leaves it out for none, and writes your answer in this file.
- Linux is not tested: there is no such machine here, and the docs say so.

**Done when:**

- `swarm.sh doctor` prints `ok: notification: you said on <date> that you saw the test`.
- `swarm.sh config quiet_hours` prints the hours the user gave, or empty with their `none` written in this file.
