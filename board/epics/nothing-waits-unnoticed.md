---
status: split
agreed: 2027-01-01
depends_on: []
---

# Nothing waits unnoticed

## Problem

Work and messages in the swarm mostly arrive, but an item can then sit with nobody noticing.
The person running the swarm ends up asking whether it is alive, reporting their own merges and carrying messages between panes.

- A person's log of six days of running one swarm on another project (2026-12-26 to 2026-12-31, private, read by the lead) lists 22 misses.
  The person noticed more than half of them before the swarm did.
  On one evening 12 PRs waited on them after the loop's wake-up had lapsed, the watcher had stopped and a conductor had gone.
  In that log the lead also called a PR ready or passed five times while a review thread was open or a fix was under way.
- Only the lead and the user can read that log, so nobody else can check those numbers.
  This repo's own `.swarm/events.tsv` has no `user-caught` line for those six days, so nothing here records who noticed a problem first.
- What waits on the user is shown when they ask: `swarm.sh status` works out a Waiting on you section on each run (`docs/running.md:94`, `docs/reference-building.md:1415`).
  `wait --lead` prints a green PR that waits on them (`docs/reference-lead.md:1943`), but to the lead's session.
  Nothing pushes it to the user.
- `wait --lead` and the drive it runs on each poll live under the lead's session (`docs/reference-lead.md:346`).
  `swarm.sh next` says `no-wait:` after 15 minutes with no `wait --lead` (`docs/reference-lead.md:222`), but only when a live session runs `next`.
  When the session or its loop stops, nothing outside it notices.
- In this repo's `.swarm/events.tsv`, read on 2027-01-01, 3,197 tells have run since 2026-12-14.
  2,687 were delivered, and 360 were queued for a busy agent and delivered later (`internal/tell/tell.go:225-229`).
  150 were neither, and one loop accounts for 109 of those.
  On 2026-12-31 the lead's pane nudged the co-author of this epic 109 times in 54 minutes, from a shell loop the lead wrote by hand that ran `swarm.sh tell` again every 30 seconds.
  34 were refused because a question was open in that pane (`internal/tell/tell.go:253`), and 75 because Claude Code gave no state for its session (`internal/tell/tell.go:235`).
  Neither case goes to the queue, so none was kept.
  The loop was the lead's mistake. The swarm's own gap in it is that `tell` refuses in those two cases where it could queue.
  Of the other 41, about 26 went to an agent that had gone, 10 were the sender's own mistake, 3 were undelivered, 1 was interrupted and 1 may or may not have arrived.
- A tell to an agent that has gone is refused as final (`internal/tell/gone.go:39`), and a note to a conductor that has gone is refused too (`internal/notes/notes.go:104-105`).
  A new conductor deletes the old inbox when it starts (`internal/conduct/start.go:287-303`).
  A conductor's unread note gives an `unread-note:` line only after 60 minutes (`docs/reference-lead.md:1717`).
- `swarm.sh ready` (#3328, merged 2026-12-31) says whether a PR may be called ready, and only that command runs the check (`cmd/swarm/ready.go:55`).
- An expired login is found only after an agent has started and stopped on it (`internal/screen/screen.go:85`).
  After one conductor stops that way, no other is started (`internal/next/conduct.go:599-609`), but no build checks a login before it starts.

## Goals

This is a parent epic.
`/plan-epic` splits it into the six child epics below, and each child's **Done when** is its list here.

**Done when:**

1. `misses-measured`: the misses are on the board, and the swarm records who noticed each new one.
   - The lead writes a table of the private log's misses onto the board, one row for each kind: its count, who noticed first, and the child that fixes it or the reason none does.
     The user has checked that it holds no private detail.
   - Each row that names a child has a test in that child, or a reason it cannot have one.
   - The code that detects a waiting item or a stop records that the swarm noticed it, and `swarm.sh intervene user-caught` stays the record of what the user noticed first.
   - `swarm.sh flow` prints both counts for its window, and prints `not measured` in place of 0 where nothing was recorded.
     It is a measure only, and this epic sets no target for it.
2. `waits-list`: one list holds everything that waits on the user.
   - `swarm.sh status`'s Waiting on you section holds every merge, approval, decision and login that waits on the user, each with its link and age, and one command prints that section alone.
   - The list is worked out from the board and GitHub on each run, as it is today, so an item leaves it once GitHub or the board shows it done.
   - A PR is on the list as ready to merge only when the check behind `swarm.sh ready` says so. Otherwise the list gives that check's reasons.
   - The child states how many GitHub reads an hour the list costs with 10 PRs in review, and a test holds that number.
   - The same command lists every project on this machine.
     It knows them from one file in the user's config folder, which `swarm.sh lead` adds a project to, and it names a project whose folder has gone.
   - Before leaving, the user can print every open decision in one go, each with what it holds up.
     The list is for reading: the lead still asks one question at a time.
   - Given a time, the command sums up what has merged, which stories were held or escalated, and what has come to wait on the user since then.
3. `waits-notified`: a new item on the list reaches the user as a desktop notification.
   - It is a Mac notification, and `notify-send` on Linux.
   - While the lead's watcher (`swarm.sh wait --lead`) runs, the watcher sends it. The outside check of child 4 sends what the watcher cannot.
   - An item that stops a build, a merge or a story's start until the user acts notifies within a minute of the watcher finding it.
   - The rest are grouped into one notification, at most once in an interval the user can set, 30 minutes by default.
   - During quiet hours the user sets, nothing notifies. The first sender to run after they end sends one notification that names what waits.
   - An item notifies once. What was notified, and when, is kept in one small file in `.swarm/`.
   - `swarm.sh doctor` posts a test notification and records the user's yes. Until then it prints `not confirmed`.
   - On a machine that cannot show a notification (over SSH, with no desktop, or with no `notify-send`), `doctor` says that the user gets only the list.
4. `outside-check`: a check outside any Claude session notices that the lead has stopped, and tells the user.
   - The operating system's scheduler runs it every 5 minutes, once for the machine, over the projects in the file child 2 keeps.
   - It starts nothing. Its only output is a notification, a line in `.swarm/events.tsv` and the file of what was notified.
   - With no watcher running, it sends the list's new items under child 3's rules.
   - When the lead's session has gone (the process `.swarm/lead/leads.tsv` records is not running) on two checks in a row, it notifies the user, so within 10 minutes.
   - When the session is alive but no watcher has run and the lead has logged nothing for 15 minutes, the quiet that `no-wait:` counts, it notifies that the lead has been quiet that long, and names `swarm.sh wait --lead` as the fix.
     It says quiet, since from outside a long turn and a stopped loop look the same.
   - It notifies once for each stop, and says nothing for a project with no agent running and nothing on the list.
   - It is installed only on the user's yes, through a `kind: lead` story with a **You:** step, and removed by one command.
   - `swarm.sh doctor` says whether it is installed, when it last ran, and whether the job still points at the installed version.
   - `doctor` also says when it will not run: while the machine sleeps, after logout on Linux without lingering, and for a project in a folder macOS protects.
   - A test covers each case: session gone, lead quiet, and all alive, where it does nothing.
5. `tells-kept`: no tell ends with its text lost.
   - A tell to an agent that is waiting on a question, or whose session gives no state, goes to the queue a busy agent's tells already use, and the sender is told it is queued.
   - A test replays the 109 refused nudges of 2026-12-31 and finds one kept message.
   - The queue's rules still hold for it (`docs/reference-building.md:973-995`): it is delivered only to the pane it was queued for, through `tell`'s own checks, and handed to the lead when it cannot be.
   - A note for a conductor that has gone, and a note still unread when a new conductor starts, is handed to the lead with its text.
     It is not given to the new conductor, since the lead decides whether it still applies.
   - Every branch of `tell` that refuses has a test: the text is delivered, queued, handed to the lead, or still with a sender who was told why.
6. `login-check`: an expired login is found before a build starts.
   - The child first names, for each login (gh, the Claude subscription, the Bedrock token, the Foundry token), one command that exits non-zero when the login has expired and reads no secret, tried on a real machine.
     gh has one, `gh auth status`.
   - Before each build starts, each login that has such a command is checked. When one has expired, no build starts and a login item goes on the list, which notifies at once.
   - A login with no such command is not checked, and `doctor` and the docs say so.
   - An agent that stops on an expired login during its build puts the same item on the list.

## Non-goals

- The SQLite store, and moving messages into it. It is a later epic of its own, started only if the miss table still shows misses once these children have landed.
  It starts with the user agreeing a change to the Go rewrite HLD, which says "Standard library only. `go.sum` stays empty" (`board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:341`).
- No third-party Go module, and no change to the format of a file that `.swarm/` has today.
- The check for committed `.swarm/` files. The lead files it as one backlog story: the pre-commit hook refuses it, and a CI check fails a PR that adds a path under `.swarm/`.
- No new ready command: `swarm.sh ready` stays the one check.
- The outside check starts no watcher and no Claude session.
- No Slack or email. Someone who runs a swarm over SSH or on a machine with no desktop gets the list only.
- No support for several machines, and no web page. `swarm.sh handover` carries neither the notification file nor the list of projects, since both belong to one machine.
- Epics, stories and designs stay Markdown files in git, and GitHub stays the truth for PRs, checks and reviews.

## Constraints

- Order: child 1 comes first, and no other child is planned until its table is on the board.
  Then children 2, 3 and 4 in that order, since each needs the one before.
  Child 5 needs none of them and can be built beside them. Child 6 comes last and needs child 2.
- The layer rules change. A notification and a scheduler job each start a program (`osascript`, `notify-send`, `launchctl`, `systemctl`), and today any package under `internal/adapter/` beyond the four is an error (`internal/layers/doc.go:11-12`).
  This epic adds one interface and one adapter for them, and the PR that adds them changes the layer check and `AGENTS.md` with it.
  Every other layer rule holds, and each of those program starts has a deadline.
- The outside check never merges, answers a prompt, starts a watcher or a Claude session, or stops a process.
- The scheduler's job points at a path that an update of the plugin does not remove, since Claude Code deletes an old version's folder after an update (`docs/reference-merging.md:1391`).
- A command that only reads makes no file: the list writes nothing when a codex reviewer or a test under `SWARM_FORBID_PROJECT` runs it.
- The notification file and the list of projects hold no password, key or token. A login item names the login that is needed, never its value.
- Notifications use what the machine already has. Nothing is installed for them, and no account is kept.
- This repo is public: nothing from the private log (names, repos, organisations, quotes) goes into the epic, its children, stories, tests or PRs.

**Your part:** agree the epic. Check that the miss table holds no private detail. Say yes to installing the outside check on your machine, and confirm `doctor`'s test notification. Set your quiet hours, or say you want none.
