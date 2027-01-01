---
kind: code
status: blocked
epic: waits-notified
depends_on: [desktop-adapter, notify-settings, notify-rules]
needs: desktop-adapter (Notify, Hidden), notify-settings (quiet_hours, quiethours), notify-rules (the named rows of notified.tsv)
touches: ["internal/doctor/doctor.go:Status, Checks and the notification", "internal/doctor/doctor_test.go:the notification", cmd/swarm/doctor.go:doctorCmd, cmd/swarm/doctor_notify.go, cmd/swarm/doctor_notify_test.go, "cmd/swarm/readonly.go:the doctor comment", "cmd/swarm/usage.txt:swarm.sh doctor", internal/guard/asked_test.go:doctor, docs/running.md:doctor, "docs/reference-logs.md:doctor confirmed", "commands/swarm.md:the doctor run", "README.md:swarm.sh doctor", "cmd/swarm/doctor_machine_test.go:the exact lines", "cmd/swarm/doctor_test.go:the arguments"]
estimate_lines: 190
easy: false
---

# swarm.sh doctor posts a test notification and records that the user saw it

Needs from desktop-adapter: Notify and Hidden. From notify-rules: the read and write of one named row of .swarm/notified.tsv. From notify-settings: quiet_hours. It builds beside notify-watch.

- doctor gets one last line, for the notification, from a check function of its own in internal/doctor, as checkGoCache is, so outside-check and login-check can each add theirs.
- With no yes recorded it posts one test on each run, records when, and prints `not confirmed: notification: ...` with what the lead does next: ask the user, and record their yes. A post that failed prints `not confirmed:` with why. An exit of 0 is no proof that it showed: a Mac is widely reported to give it with notifications off.
- On a machine that shows none the line is `ok: notification: this machine shows none (<Hidden's reason>), so you get only the list: swarm.sh waits`. For an agent's session, codex's sandbox or SWARM_NOTIFY=off it says not checked. Neither posts.
- With a yes: `ok: notification: you said on <date> that you saw the test`, and no post.
- No form of this line fails doctor: the new status counts as not missing.
- `swarm.sh doctor --asked-file <file>` records the yes, by the flag and the cleaning merge uses (merge.AskedWords, AskedField, AskedUnread). It logs one `doctor` line, outcome `confirmed`, with the words in `asked=`, writes the row, and prints that it did. It refuses when no test was posted here.
- Only the lead records it. The guard already refuses an agent's command that holds the flag (internal/guard/asked.go:10), so reuse that name. The command itself refuses an agent's session by its environment, as `swarm.sh lead` does. Every agent the swarm starts has that, so it needs no read of the panes.
- A plain doctor run still logs no event. Correct `writes no file` in doctorCmd's comment and docs/running.md, and readonly.go's comment.
- Docs: docs/running.md § doctor, usage.txt, docs/reference-logs.md's asked= line, and the step in commands/swarm.md: when doctor prints `not confirmed:`, ask the user, write their words with the Write tool, then run the form. The line names System Settings > Notifications > Script Editor and a Focus as what hides it on a Mac.
- In quiet hours it posts nothing and says `not confirmed: notification: quiet hours until <time>, so no test was sent`.

**Done when:**

- A doctor test with a fake desktop: no yes gives one post and `not confirmed:`, and exit 0 when nothing is missing. Print ok after a post that exited 0 and it goes red.
- A table test over SSH, no notify-send and no desktop: each line says the user gets only the list and why, with no post and exit 0. Make one a `missing:` and it goes red.
- A test: after the yes form, doctor prints ok with the date and posts nothing, and events.tsv has one `doctor` line with the words in asked=. Keep the row and drop the line, or the reverse, and it goes red.
- A test: the yes form with SWARM_AGENT or SWARM_GH_CALLER set is refused and writes nothing. Drop the check and it goes red.
- A test: the form with an empty file, a missing one and no test posted yet each refuses and writes nothing.
- The guard's own test has a case for an agent's `swarm.sh doctor` with the flag, refused.
- TestDocsTextNamesWhatExists and the usage test pass with the new form.
- A test: in quiet hours doctor posts nothing, says until when, records no test and exits as it would without the line. Skip the gate and it goes red.
