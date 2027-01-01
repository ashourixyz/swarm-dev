---
kind: code
status: blocked
epic: waits-notified
depends_on: [desktop-adapter, notify-settings, notify-rules, waits-command, waits-ready]
needs: desktop-adapter (Desktop), notify-settings (notify_minutes, quiet_hours, quiethours), notify-rules (Send, Item), waits-command (waitsRow, waitsRows), waits-ready (waitsReadyRows' check)
touches: [internal/leadwait/loop.go:Deps, internal/leadwait/poll.go:poll, "internal/leadwait/leadwait_test.go:the notification", "internal/questionwaits/questions.go:the reader of .swarm/lead/stuck", internal/questionwaits/questions_test.go, cmd/swarm/lead_notify.go, cmd/swarm/lead_notify_test.go, cmd/swarm/moved_lead_notify_test.go, cmd/swarm/lead_wait.go:deps, "cmd/swarm/waits.go:waitsRow, waitsRows and waitsQuestions", "cmd/swarm/waits_ready.go:the answers", "cmd/swarm/readonly.go:the wait comment", "docs/reference-lead.md:swarm.sh wait --lead, the notification", docs/running.md:Notifications]
estimate_lines: 300
easy: false
---

# wait --lead notifies the user of what newly waits on them

Needs from desktop-adapter: Desktop and its adapter. From notify-settings: the two settings and quiethours. From notify-rules: Send and Item. From waits-command: waitsRow and waitsRows. From waits-ready: waitsReadyRows' check, which drops a merged PR, reads 5 at once and finds a branch's PR. Copy none of it.

- leadwait.Deps gets Notify. poll runs it after wake, also when the poll printed a line or its queue read failed, since that run then ends. A signal still skips it. Its result changes no line, no exit and no later poll. A failed post is one warning on stderr.
- New cmd/swarm/lead_notify.go fills it: the rows waitsRows builds, less their ages. Split the ages off waitsRows, and give waitsRow the item's Kind and Slug. So a poll runs no git log of the board, no claude and no second herdr list.
- Questions and logins come from the record the poll has just written (.swarm/lead/stuck), through questionwaits, which gives each as data: agent, pane, kind and since when. Take a question at once (Minutes 0), not after question_minutes: the epic says within a minute of the watcher finding it. status and waits keep their rows. Each source says whether it was read: no agent list, an unreadable stuck file (questionwaits gives an empty list for one today) and a board read that failed each mark their kinds as not read, so no row is dropped for them.
- Check asks about the PRs the user has to merge and are about to be sent, and no other; a kept PR is never asked about. Ready: send it. Merged, closed or not ready: hold it back, as it does not wait on the user yet. A read that failed or was cut: send it as not checked. Never say a PR is ready unless the check did.
- GitHub reads this adds: none on a poll with nothing new. 3 GraphQL calls once for each new PR, and 3 more every 5 minutes while it is not ready: 36 an hour for such a PR, 360 with 10 of them, as `waits` run every 5 minutes costs. A row with only a branch adds one `gh pr view` a check. State these in docs/reference-lead.md.
- One deadline of 20 s covers the step's reads, less when the wait's own timeout is nearer, and the post has the adapter's 5 s. A signal ends both at once and the wait exits as it does now. So a poll that sends may come up to 25 s late, and one with nothing new is not slowed. Time one step read-only on a copy of this board, never by running `wait --lead` on it, which would stop the lead's own watcher. Put the time in the PR, and over 1 s say which read costs it.
- Docs: a Notifications section in docs/running.md (what notifies at once, what is grouped, both settings, Script Editor as the sender's name on a Mac, and that Linux is untested), wait --lead in docs/reference-lead.md, and wait's line in readonly.go's comment.

**Done when:**

- The miss this epic fixes, through the real wait --lead with a stub gh and a stub for each of osascript and notify-send (CI runs this on Linux: set DISPLAY, clear the SSH names and SWARM_NOTIFY, and count either): four reviewed PRs held for the user and nobody reading the wait's output give one start that names 4. A second run gives none. Send for each item and it goes red.
- leadwait tests: Notify runs once a poll, after the fold, also in a poll that prints a line and in one whose queue read fails. Put it behind either and it goes red. One that fails or is slow leaves the lines and the exit as without it.
- A test: a question the poll finds is in that poll's notification with its pane, while `swarm.sh waits` does not list it before question_minutes. Pass question_minutes and it goes red. An expired login is too.
- A test: a PR with an open review thread posts nothing, and posts once after the thread is closed and 5 minutes have passed. One whose read fails is sent as not checked. Send without the check and it goes red.
- TestNotifyReads, through the stub gh: 10 new ready PRs make 30 GraphQL calls in the first poll and none in the next; one that is not ready makes none until 5 minutes, then 3. The numbers match docs/reference-lead.md. Ask on each poll and it goes red.
- A test: a poll with nothing new starts no claude, no `git log` and no second `herdr agent list`. Call waitsRows whole and it goes red.
- A test: with SWARM_NOTIFY=off neither stub starts and no notified.tsv is made, and the same run without it starts one.
- A test: a stuck file that cannot be read in one poll and can in the next sends its question once in all. Treat the failed read as an empty one and it goes red.
- A test with a fake clock: a slow read and a post that hangs leave the lines and the exit code as without them, a short wait still ends within its timeout plus the post's 5 s, and a signal during either ends the run at once with nothing left running.
