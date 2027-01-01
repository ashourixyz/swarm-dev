---
kind: lead
status: blocked
epic: outside-check
depends_on: [lead-row-resume, outside-install, outside-run, outside-project-check, outside-doctor, notify-confirm]
needs: lead-row-resume (a resumed lead is not called gone), outside-install (the command), outside-run and outside-project-check (what the job runs), outside-doctor (the line that shows it ran), notify-confirm (notifications show on this Mac)
touches: [board/stories/outside-confirm.md]
estimate_lines: 0
easy: true
---

# Lead: the user says yes to the outside check, and it is installed on this Mac

Needs every code story of this epic in the installed version: check `swarm.sh version` against the release that holds them before you start.

- The lead tells the user what it does: every 5 minutes it looks at each listed project, and its only act is a notification. It makes one job file and the folder ~/.swarm/outside-check, and `swarm.sh outside-check --remove` takes both away.
- **You:** say yes to installing it, or no.
- On a yes, the lead writes your words to a file with the Write tool and runs `swarm.sh outside-check --install --asked-file <file>` in its own pane. macOS may show a notice of its own about a background item: that is this job.
- The lead runs `swarm.sh doctor` after 5 minutes and reads when it last ran.
- Once, outside quiet hours, with no merge under way and with something on `swarm.sh waits`, without which the check rightly says nothing, the lead ends its `wait --lead` and runs nothing for 20 minutes. This is the one check of the real job, which no test starts. **You:** say whether a notification came that the lead is quiet. Then the lead starts `swarm.sh wait --lead` again.
- On a no, nothing is installed and the lead writes that here.
- Linux is not tested: there is no such machine here, and the docs say so.

**Done when:**

- `swarm.sh doctor` prints `ok: outside check: installed, last ran <N> min ago` with N at 5 or less, or this file holds the user's no.
- After a yes, .swarm/events.tsv has an `outside-check` line that names lead-quiet, and this file holds the user's words that they saw it. A no, or no answer, leaves this story open with a fix story for what hid it.
