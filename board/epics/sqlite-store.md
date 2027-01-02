---
status: split
agreed: 2027-01-01
depends_on: []
---

# Messages and waiting work live in SQLite

## Problem

Nothing in the swarm holds a record of the work itself: what the user asked for, who has it now, when it last moved and what it waits on.
That is the main gap, and message delivery is the smaller one.

- The lead reread one person's private log of six days running a swarm, and gives these rough counts of what that person typed.
  - About 50 times they asked where a piece of work stood, or whether it was moving.
  - About 15 times they asked whether anything had stalled, been blocked or been forgotten, or said the swarm looked dead.
  - About 20 times they asked for work to be put on the lead's loop, or whether it was still on it. At least once, work they had asked for had dropped off and the lead had forgotten it.
  - One story sat ready for 35 minutes with nobody building it. One piece of work sat for hours while the lead's updates said it was moving.
  - They carried a message between panes by hand about twice.
- Only the lead and the user can read that log, so nobody else can check those counts.
- What this repo shows can be checked.
  - Something the user asks for in chat is recorded nowhere until someone writes a story. It lives in the lead's session, and a `/clear`, a restart or a new lead (`docs/reference-lead.md:114`) loses it.
  - No command lists all the work. `swarm.sh status` lists agents that need a look, and `swarm.sh waits` lists what waits on the user (`docs/running.md:91-97`). Neither says what waits on the swarm.
  - The swarm flags some quiet work, and only to the lead's session. `wait --lead` prints `idle: <slug> is ready with no build` once a story has been ready for `queue_minutes` (`docs/reference-lead.md:1806`), and a builder with no sign of life for `stall_minutes` is `stalled?`. Both are 30 by default, and this board runs 10 and 105 (`.claude/swarm/config:17`, `:23`).
    When the lead is the one that is stuck, or its updates are wrong, nothing tells the user.
  - No command shows when a piece of work last moved. Each report works out an age of its own from `.swarm/events.tsv`, which has 37,911 lines since 2026-12-14.
- Files could hold this record.
  The lead file does something like it today: rows are only appended, and the state is their replay (`docs/reference-lead.md:114`).
  The store is the better home for two reasons.
  - The questions run across all of it, such as "every open request, by owner, with the messages that wait on each". That is one query in a store.
  - Who had a request, and when, is history, and 30 days of it is wanted.
- The record has few writers: the lead and two hooks. The many writers and hand-written locks that make files costly apply to messages, where `docs/port/locks.tsv` lists 55 lock files taken with 8 protocols, and not to the record.
- That case is weak on its own.
  The record will hold tens of open items, and an appended file replayed as the lead file is would carry that.
  The store does more than such a file could only once messages are in it too, so the stop after goal 2 is where the user judges it.

Messages between agents arrive today, and this epic fixes no loss there.
For 2027-01-01, read that evening, `.swarm/events.tsv` has 160 tells: 154 were delivered, 6 were queued for a busy agent, and none was refused or lost.
What is left is the cost of keeping messages in files.

- The tell queue has 12 forms of file under `.swarm/tells/` (`internal/tells/files.go:61-96`, `internal/tellcheck/check.go:396-398`), and a conductor's inbox has 8 more under `.swarm/inbox/` (`internal/notes/notes.go:113`, `internal/conduct/start.go:37`, `internal/leadagents/tolead.go:4`, `internal/handover/copy.go:120`).
- Nine packages hold those files: `tell`, `tellqueue`, `tells`, `tellcheck`, `telldeliver`, `tellhandoff`, `tellrounds`, `notes` and `conductornote`, with 3,535 lines of Go and 4,269 lines of tests.
  Six more read the files by name (`brief`, `conduct`, `handover`, `leadagents`, `leadqueue`, `stalls`), and so does `cmd/swarm`.
  That count is an upper bound: much of it decides whether an agent is idle and types into its pane, and a store replaces none of that.
  No count here splits the two.
- The tell queue's lock is taken at 10 places in three packages, and the inbox has 6 rows of its own in `docs/port/locks.tsv`.
  Six of the rows for tells and the inbox are "no lock but" a file made with `O_EXCL` or a hard link, which stands in for a move that must not overwrite.
- A note is appended to the inbox with no lock, and both races fixed on 2027-01-01 were there.
  #3401: a note told while a conductor started was deleted with the old inbox.
  #3418: a note told while the conductor moved its inbox went into a deleted file, and `tell` still said `noted`.
  The fix for #3418 reads the note back and writes it again, up to 5 times (`internal/notes/notes.go:48-49`, `:165-178`).
  It leaves two things: a conductor may read one note twice (`docs/reference-review-before-closing.md:401`), and after 5 tries `tell` exits 1.
- Delivery of a queued message hangs on a process the sender leaves behind (`internal/tellcheck/check.go:1-3`).
  #3079 (2026-12-29) fixed a note's check that died with its sender, and #3353 (2027-01-01) hands a queued tell to the lead after 30 looks that cannot send it.
  So four fixes in two weeks went to a message that could be dropped or stuck: #3079, #3353, #3401 and #3418.
  Each was found and fixed, and none is open as a known loss.
- Two questions about messages have no answer today.
  - Which are unread, and since when?
    `wait --lead` prints `unread-note:` for a running conductor once a note is 60 minutes old (`docs/reference-lead.md:1829`, `internal/touchesrows/unread.go:16`), and for nobody else.
    `.swarm/inbox/` holds seven note files from 15 to 25 December for conductors that have finished, and nothing says whether anyone read them.
  - What was said last week?
    `events.tsv` has a line for each tell since 2026-12-14 (2,841 ended `ok`, 366 `queued`), with no text (`docs/reference-logs.md:188`).
    A sent tell leaves a 20-byte time mark: 671 of the 674 files in `.swarm/tells/` are such marks, and nothing removes them.
    A conductor deletes a note once it has read it.
- The evidence for those two questions is weak.
  Nothing in this repo's records shows a time when one of these answers was needed and missing, and in the private log a message carried by hand shows up about twice.

The earlier review of a store (`.swarm/epic-nothing-waits-unnoticed/review.md`) made six points about SQLite, and each has an answer here:

- "The costly part with the least evidence" (finding 2): the file fixes it asked for landed in v0.54.0 and v0.55.0, and nothing is being lost.
  The store starts with the work record, which has the stronger evidence, and messages move only after the stop.
- "Reverses a rule of an agreed HLD" (finding 3): the user decided on 2027-01-01 that the swarm gets the store and that the rule may be loosened for it.
  That HLD has since finished and left the board (#3417). The rule stands in `AGENTS.md:271` and `.github/workflows/go.yml:149-166`, and goal 1 changes both by name, with limits and what happens if the driver fails them.
- "Loses messages during every update" (finding 4): goal 6, first item.
- "Drops safety rules the queue has today" (finding 6): goals 3 and 4 keep each rule `tell` applies today, and say where a message goes when its agent has been replaced.
- "Store risks not named" (finding 7): goals 1 and 6, and the Constraints on layers and builds.
- "Work item is not defined" (finding 10): goal 2 says what the record holds, and that it points to the board and never copies it.

## Goals

The goals are in build order.
Goal 1 lands first and moves nothing.
Goal 2 is the work record.
Then the user decides whether messages move.
`/plan-epic` may split the goals into child epics at these numbers, and plans goals 3 and 4 only after the user's yes.
`swarm.sh work` and `swarm.sh messages` are working names; planning may change them.

**Done when:**

1. The store is there, and a new user does nothing for it.
   - The first command that must write makes one SQLite file for the project under `.swarm/`. The adapter makes it, and any side file SQLite adds, readable by its owner only, and a test looks at each. The user installs nothing and starts nothing.
   - The store runs in SQLite's rollback-journal mode. In that mode a read works from a read-only folder and leaves no file, which WAL mode cannot do.
     A reader that meets a half-finished write in a read-only folder says that the store cannot be read.
   - A newer version updates the file's tables the first time it writes, and says in one line that it did.
   - A command that only reads never makes or changes the store.
     A test runs every read-only command with `.swarm/` read-only, as codex's sandbox has it (`docs/reference-building.md:1266`), and again with it writable, and finds no new file and the same exit code as before.
   - Under `SWARM_FORBID_PROJECT` nothing opens the real project's store, and a test holds it as `TestMovedHooksForbid` holds the hooks.
   - `swarm.sh doctor` prints one line for the store: fine with its size, not made yet, damaged, or written by a newer version. The last two name their fix.
   - Whatever the store holds can be printed with no SQL.
     Where the store cannot be read, a command says so and never prints 0 (`rules.md:15`).
   - Four processes that write at once lose nothing and store nothing twice. A writer that cannot get the file within its wait exits non-zero and says that nothing was stored.
   - The driver is `modernc.org/sqlite`. The standard-library check in `go.yml` becomes a check against one file that names the 10 modules the driver links (listed under Constraints), and fails on any other module in any binary.
     `AGENTS.md:271` and the docs that state the rule change in the same PR.
   - Each of the four `swarm` release binaries grows by at most 9 MB. On a small program the driver added 7.2 to 7.6 MB, and the binaries are 27.5 to 31.1 MB today.
   - `ghshim`, `boardonly` and `releaseplan` do not link the driver, and a test fails if one does.
   - The compile steps of no CI job take more than 60 seconds longer. The first PR measures them three times before and three times after, and quotes the numbers. On this Mac a cold build took 3 seconds longer.
   - Each release carries every licence file of each module it links, the third-party notices of `modernc.org/sqlite` and `modernc.org/libc` among them.
   - If a limit above fails, the epic stops here with nothing moved, and the lead tells the user which limit and by how much.
2. The store holds a record of the work: what was asked for, who has it, when it last moved and what it waits on.
   - The first story tests the hooks. For one day on the real lead's session it logs which hook events fire for a typed prompt, a loop tick, a `wait --lead` exit, a subagent's report and a slash command, with each prompt's id and no text.
     It also finds why the lead's Stop hook has logged no verdict on this board since 2026-12-15.
     The rule for which prompts get a row is written from what that day shows. If typing cannot be told from the rest, the row for each prompt is dropped, the lead records a request when it takes one on, and the lead tells the user.
   - Every prompt the user types to the lead gets a row as it arrives, with its id and its time and never its text. The hook that already runs on each of the lead's prompts writes it (`hooks/hooks.json`, `UserPromptSubmit`), and only in the session the lead file names.
     A prompt typed into an agent's pane gets no row.
   - The lead answers each row before its turn ends, in one of three ways: a request, "answered" or "none".
     A request is one line the lead writes, with an owner. "Answered" is for a question the lead closed in that turn. Both "answered" and "none" keep one line and a kind, such as a status question or a stall question.
   - The lead's Stop hook blocks the first stop of a turn that has an unanswered row, and allows the second. `lead_stop = off` does not switch the check off, and the lines in `AGENTS.md` and `docs/` that describe that setting change in the same PR.
     It never blocks over a row that cannot be answered: a store this binary may not write, or a session the lead file does not name. A test gives the hook both stops.
   - A turn can still end with a row unanswered: the second stop, a hook that could not run, or a session that was cleared or died. That row stays unanswered.
     `swarm.sh next` names it by its id and age before any other step, in this session or the next lead's, and past 30 minutes it is raised to the user.
   - `swarm.sh work` prints the "answered" and "none" lines for a day the user names, so a wrong one can be seen.
   - The limit: no hook can tell whether a prompt held a request, so a lead that wrongly answers "none" records nothing.
     A hook that cannot write a row appends a line to `.swarm/events.tsv`, which needs no store, and `swarm.sh flow` counts those lines.
     `doctor` prints a line when the lead's Stop hook has given no verdict for a day.
   - A miss shows in two places. The request is not in `swarm.sh work` when the user looks. And `swarm.sh flow` prints, for its window, the prompts, the requests, the "answered" and "none" lines by kind, the rows left unanswered and the prompts that got no row.
   - A request stays open until it is marked done or dropped.
     An event marks it done: the story or PR it points to has merged or finished. A request with nothing to point to is closed by naming the prompt in which the user said so, by its row. A test refuses a close that names no row, and one that names a row older than the request.
   - A standing request, such as work to keep on the lead's loop, has no end. The lead marks it so when it records it, and it is listed and never raised.
   - A request outlives the lead. After a restart, a `/clear` or a new lead, `swarm.sh next` names each open request the lead owns before any other step, and the new lead is its owner. A test records a request, has another session take the lead, and finds it there.
   - `swarm.sh work` answers "where is everything". It lists each open request and each story and epic on the board that is not done, with its owner now, its last movement and how long ago, and what it waits on, longest quiet first.
     `swarm.sh status` and `swarm.sh waits` stay as they are. What `work` adds to them is the requests, the owner and the last movement.
   - The board stays the record of a story. A row points to the story, the epic or the PR and never holds its status, which is read from the board and GitHub on each run.
     The store adds only what the board lacks: a request with no story yet, and who owns a request. When a story is written for a request, the request points to it.
   - A piece of work has one owner at a time: the user, the lead, a conductor, a builder or a review agent.
     Planning names the owner for each state a story can be in, the merge queue and the gap between a builder and its review agent among them, so a hand-off never shows as no owner.
   - The last movement is read when someone asks, from `.swarm/events.tsv`, git and GitHub. No command writes it to the store, so no command but the lead's own recording fails because the store is locked or full.
   - The events that count are listed by name in the first child: a commit or a push on its branch, a PR opened or changed, a review, a check's result, a merge and a board commit that changes its file.
     A builder's tool activity counts for the story it builds, as the stall rule reads it today (`docs/reference-models.md:145`). The lead's activity moves nothing.
     Nothing an agent writes counts: a tell, a note, a report or a line in chat. A test runs every `swarm.sh` command an agent may run, and finds the age unchanged for each one that is not on the list.
   - Work is raised by what it waits on, with nobody asking.
     Work that waits on an agent or on the lead has a set time, one setting, 30 minutes by default.
     Work that waits on CI, the merge queue, the machine's load, a dependency or a clash takes that thing's own limit where the swarm has one, and is not raised where it has none.
     Work that waits on the user is on the `waits` list already. Time the machine slept does not count.
   - The rule is run over this board's `events.tsv` before it ships, and the goal fails if it would have raised more than 3 pieces of work a day that went on to merge.
     One clock of 30 minutes would have raised 30 to 50 a day here (`.swarm/epic-sqlite-store/review.md`, finding 3).
   - The lead gets a `wait --lead` line. The user gets it on the list and as a notification, through the watcher and the outside check that v0.54.0 and v0.55.0 built, so it arrives when the lead is the one that is stuck.
     It is raised once for each quiet spell. The line names the work by its id and age and says what it waits on.
   - Two tests replay the log's cases in general words: a ready story that waits on nothing but a builder is raised to the user by minute 30, and work that has not moved for hours is raised though its owner's messages say it is moving.
   - The stop: once this has run on this board for seven days, and 20 requests and 20 merged stories have gone through it, the lead files a `kind: lead` story with a **You:** step that gives the user five things.
     - The prompts, the requests, the "answered" and "none" lines by kind, the rows left unanswered and the prompts that got no row. The kinds sit beside the problem's counts of about 50 status questions and 15 stall questions in six days.
     - The work raised, and how many of those the user says were false.
     - The times a request outlived a `/clear`, a restart or a new lead.
     - The time `swarm.sh work` takes to print.
     - A sample of what it prints.
   - On a no, the epic ends: goals 3 and 4 are dropped and the record stays, unless the user asks for a revert, which is a story of its own.
3. A note to a conductor is the first message to move.
   - `swarm.sh tell conduct-<epic> note <file>` stores the note, and the wake tells the conductor to read its notes with one command.
     A note from a conductor to the lead moves with it.
   - A message stays open until it is marked done. Reading it does not close it.
     Each kind says what marks it done: a command the agent runs once it has acted, or an event that shows it acted, such as a push past the head that findings were written for.
   - A message still open past a set time is raised: to the lead, or to the user when the lead is the one it is for. The time is 60 minutes by default, as `unread-note:` has today, and the line gives the message's age from the minute it was written.
     A test leaves a note read and not marked done, and finds it raised.
   - The tests of #3401 and #3418 pass against the store, and a note is read once. The line that a note may arrive twice leaves the docs, and so does the retry in `internal/notes/notes.go`.
   - Each rule for a note today still holds and keeps its test: a note for a conductor that has gone goes to the lead with its text (#3356), a conductor that has written its report is refused (#3119), and a new conductor does not read the old one's unread notes, which go to the lead (`internal/conduct/start.go:318`).
   - `swarm.sh messages` lists each open note from the minute it was written, with who it is for, its age and whether it was read.
   - `.swarm/inbox/` and the six inbox rows of `docs/port/locks.tsv` are gone once the project has switched (goal 6).
   - Seven days after the move, the lead tells the user how many fixes to note delivery have merged since. There were three in the two weeks before it.
4. Findings, nudges and resumes move.
   - A tell for an agent that cannot take it now is kept in the store, addressed to the agent's job (its name, matched exactly), and shown as unread with its age.
   - A tell stays open until it is marked done, and one open too long is raised, by goal 3's rules.
   - Every branch of `tell` that has a test today passes against the store, and the rule that the newer of two tells of a kind wins holds without the `.sent` marks.
   - Each kind says where a message goes when the agent that holds the job has been replaced (a restart, a step-up, an upgrade): to the new holder, or to the lead with its text. Findings written for one head never reach a builder on another.
     A message delivered from the store passes the checks `tell` runs today before it types into a pane (`docs/reference-building.md:962-1007`).
   - A tell that is handed to the lead today (`tell undelivered:`) still is, with its text.
   - `swarm.sh work` shows, beside each piece of work, the open messages for its owner.
   - `.swarm/tells/` and its 14 rows of `docs/port/locks.tsv` are gone once the project has switched.
5. The store keeps 30 days, and holds no environment, no credential file and nothing the user typed.
   - A request that is done or dropped, and a message that is done, are kept for 30 days. `swarm.sh tidy --yes` then removes them and says how many it removed. An open request and an open message are never removed for their age.
   - `swarm.sh work` prints who had a request and when, over those 30 days, and `swarm.sh messages` prints what was sent to an agent between two dates, with the text.
   - No column holds a credential and no command stores its environment. A test records a request and sends each kind of message with every credential variable an agent may get set to a marker, and finds no marker in the file.
   - What is removed is gone from the file. Every connection has SQLite overwrite what it deletes, and `swarm.sh request forget <id>` removes a request's line and says so.
     A test stores a line that holds a marker, removes it each way while a second process has the store open, and finds the marker in no file of the store.
   - `tidy` removes a damaged store that was moved aside once it is 30 days old, and says so.
   - An agent's `swarm.sh work` prints no request line, and the rule against reading a session log (`rules.md:33`) gains the store's file.
   - `swarm.sh handover` writes its copy readable by its owner only, and says in one line that it holds the lead's request lines.
6. The store holds up under what happens to it.
   - Two versions at once: the record is new, so an agent on an older version writes nothing to it, and its work still shows through the events it leaves.
     A kind of message moves in a project only when no running agent is on a version older than the one that moved it, which `swarm.sh status` already knows (`docs/reference-lead.md:1418`).
     Until then the new version keeps that kind in its files, so a kind is never in two places at one time.
     At the switch, the unread files are read into the store once and removed, and the command says how many.
     The Go that reads a kind's files is deleted in the release after the one that moved it.
     A project first opened on a later version may still hold unread files. That version counts them and names the version that reads them in.
   - Going back: a binary that finds a store written by a newer version refuses to write to it and names the version to install.
     A version from before the store knows nothing of it, so open requests and unread messages do not go back with the user. The rollback steps in `docs/running.md` gain one line: print them first.
   - A damaged file: `doctor` says so. The next write moves it aside under a new name, makes a fresh store, says what it did and puts a line on the lead's list. A command that needs nothing from the store never fails on it.
   - A locked file: a writer waits up to a bound the first child states, then exits non-zero. No command exits 0 for something it did not store.
   - A full disk: the write fails, the sender is told, and the text stays with the sender, as for a refused tell today (`docs/reference-building.md:982`). Rows already stored are intact. The test has SQLite itself report the disk full.
   - `swarm.sh handover <dir>` writes a whole copy of the store that opens and passes SQLite's own check, taken while another process writes.
     On the machine that takes it, an open request belongs to whoever leads there.

## Non-goals

- No fix for lost messages: none is being lost.
- No planning tool. The record has no priority, estimate or due date, and work that needs building still becomes a story.
- No copy of the board or of GitHub. Designs, epics and stories stay Markdown in git, and GitHub stays the truth for PRs, checks and reviews.
- No queue library and no queue server.
- The marks that say someone was already told (`.swarm/lead/seen`, `notified.tsv`, `state/watch-seen` and the like) stay files, but for the two that go with a message's move: `inbox/<conductor>.woke` and the tell queue's `.sent`.
  The evidence for moving the rest is the weakest in this epic.
- `events.tsv`, `agents.tsv`, `findings.tsv`, the briefs, `.swarm/reviews/` and the caches stay files. So does every lock that guards something other than a message (merge, board, reconcile, upgrade).
- No new kind of message, and no change to who may tell whom or to what `tell` checks before it types into a pane. What is raised for quiet work is a `wait --lead` line and a notification, as today's are.
- No other outside package, and no C compiler in any build.
- No second machine, no sync between machines and no web page.

## Constraints

- The exception is for these modules by name and nothing else: `modernc.org/sqlite`, `modernc.org/libc`, `modernc.org/mathutil`, `modernc.org/memory`, `github.com/dustin/go-humanize`, `github.com/google/uuid`, `github.com/mattn/go-isatty`, `github.com/ncruces/go-strftime`, `github.com/remyoudompheng/bigfft` and `golang.org/x/sys`.
  Each one's main licence is BSD-3-Clause or MIT, and SQLite is public domain. This repo is Apache-2.0.
  `go.sum` also names 14 modules that the driver's own tools and tests use and no binary links.
- `modernc.org/sqlite` needs the exact `modernc.org/libc` its own `go.mod` names, so the two are bumped in one PR.
  `.github/dependabot.yml` covers only GitHub Actions today. The first child says who bumps the driver and how often, and groups the two modules.
- CI caches nothing, so every job downloads the driver's 45 MB from Go's module proxy, and an outage there turns required checks red. The first child says whether the module cache alone is cached.
- Nothing but the adapter opens the store's files. SQLite drops its locks when any descriptor on the file closes in the same process, so a plain read by `doctor` or `handover` could break them.
- The numbers are from 2027-01-01, on this Mac, for a small program built for the four release platforms (`.swarm/epic-sqlite-store/driver-measure.txt`).
  `modernc.org/sqlite` v1.64.0: 10 modules linked, 7.2 to 7.6 MB added, 3 seconds added to a cold build, 45 MB to download once, 141 MB if vendored.
  `github.com/ncruces/go-sqlite3` v0.39.1 (MIT): 4 modules linked, 11.4 MB added, 4 seconds added, 4 MB to download, 15 MB if vendored.
  modernc is the choice because it is at v1 and runs SQLite's own file locking, translated from C. ncruces is at v0 and has a locking layer of its own written in Go.
- No vendored tree. An installed copy fetches its binary as it does today and needs no Go.
  A checkout builds its own (`bin/binary.sh:80`), so its first build needs the network once, and later builds need none. Codex's sandbox has no network, so a worktree's binary is built before codex runs.
- The layer rules change. The driver is imported by one new adapter under `internal/adapter/`, behind one new interface in `internal/iface`, and linked only by `cmd/swarm`.
  Rules packages still touch no file, and the four protected packages import neither. The PR that adds the adapter changes `internal/layers` and `AGENTS.md` with it.
- The outside check still starts nothing. It reads the record, and its only output stays a notification, a line in `.swarm/events.tsv` and the file of what was notified.
- Only the lead records, closes or drops a request, from its own pane. An agent never does.
- No prompt's text is stored. A request is one line the lead writes, and `next`, `wait --lead` and a notification name a row or a request by its id and age.
  The store is readable by its owner only and stays under `.swarm/`, which the pre-commit hook and CI keep out of every commit.
- A hook that cannot run lets the prompt or the turn through, as every hook here does (`hooks/user-caught-reminder.sh:4-5`). The strict check is the unanswered row, which waits for the next turn.
- A new path keeps every rule the old one enforced (`rules.md:13`), a repair says what it did (`rules.md:17`), and a message is matched by its agent's exact name (`rules.md:23`).
- One file per project, and SQLite's own side files beside it.
- Tests use at most 4 CPUs, and no test puts load on this machine.
- The user has one Mac. No step and no check needs a second machine.
- This repo is public: nothing from the private log but the counts above goes into the epic, its stories, tests or PRs, and no name, project, repo or quote from it.

**Your part:** agree the epic, and the ten modules it lets in. After goal 2 has run for seven days, answer the one story that asks whether messages move too. You install nothing.
