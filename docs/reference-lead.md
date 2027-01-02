# Reference: The lead

Part of [the reference](reference.md), which lists every section and the file that holds it.

## The lead

The lead's messages to agents go through `swarm.sh tell`, which logs them as `tell:<kind>`, never a
bare `herdr agent prompt`.

When the board is in the project's repo, the lead's board edits (a re-scope, a new story, an
unblock) go through `swarm.sh board-pr`, each in its own worktree, never the main checkout. A board
outside the repo is edited where it is, and `board-pr` refuses it.

- `start <name>` makes `<repo>-wt/_board-<name>` on a new `board/<name>` branch from `origin/<base>`
  and prints its path. The `_` keeps it apart from story worktrees (`<repo>-wt/<slug>`), since a
  slug never has one. It refuses when the branch exists here or on origin (or origin cannot be
  read), when the directory exists, when the path resolves into the main checkout (through a
  symlink or `..`), and when `git worktree add` fails.
- `open <name> "<title>" <body-file>` refuses unless every changed file is under the board. Otherwise
  it commits with the brief's commit trailers, pushes, and opens the PR, printing its URL. A trailer
  is found anywhere in the brief, quoted in a sentence too: a `<Word>-by:` token, a name (with a
  letter, and no colon or quote), and an email in `<...>`. A placeholder such as `<who> <email>` is
  skipped, and the prose before a trailer never becomes part of it. Run `open` again to push
  more edits: it prints the open PR's URL and opens no second one. Once the branch's PR has merged
  or closed (squashed or not), it refuses, since the branch still holds the merged commits: run
  `done`, then `start` again. A PR counts as the branch's when its head came after the branch was
  started (the first entry in its reflog), so one from an earlier use of the name does not.
  `open scope-<epic>` also refuses when the worktree leaves `<epic>` at `status: split` (a large
  epic split into child epics, where the base has it at any other status) and `.swarm/<epic>/split-critic.json` holds no `{findings:[...]}`, or
  is not a whole second newer than the worktree (an abandoned draft's): the split critic answers before the board PR
  opens. Once it opens, `.swarm/<epic>/split-pr` records its day and URL for `flow`. A later
  `scope-<epic>` board PR on an epic the base already has split (a missed child, a split-gap fix)
  needs no critic and leaves that record alone.
  `open` also refuses, before it commits or pushes, when an epic goes `active` (new, or at the base
  with any status but `active`: `draft`, `later`, `split`, `review`, `done` or none) with no
  ticket: an `agreed:` date the base's copy did not already have, dated today or up to 7 days
  before it, a `parent:` naming another epic that is `active` or `split` on the base, and in the
  worktree too when the PR changes its file (not a draft, and not one the PR adds or takes out of
  `active` or `split`), or an `hld:`
  naming an HLD that is `agreed` and grants `epics` both at the base and in the worktree. It fetches `origin/<base>`
  first, and a failed fetch or read refuses. `lead_epics = on` skips the check. Commit the epic as `status: draft`, then run `/swarm-dev:epic <slug>`.
  A renamed epic is judged by the base's copy at its old path, when that path was an epic too: an
  `agreed:` date that copy already had is not a ticket, and its `active` carries over only while the
  epic keeps its `# ` heading, so renaming an `active` epic needs no ticket. git pairs a rename by
  content, uncommitted moves included, and pairs a deleted epic with a new one that is half alike
  too, so the heading decides: an epic moved and given another heading needs a ticket, its old
  `agreed:` still counted, and one more than half rewritten reads as new. An `agreed:` date that an
  epic the PR deletes or renames away had on the base is no ticket for any epic the PR sets
  `active`, so a new epic cannot carry that date across. The refusal names the deleted epic, and a
  failed read of it refuses too. If two epics were agreed the same day, delete the old one in one
  PR and add the new one in another, or give the new one a `parent:` or `hld:` ticket.
  Today is the day the check runs, not the PR's merge base, so `agreed:` must still be within 7
  days when `swarm.sh merge` runs (a board PR's or a story PR's), and a date after today never counts.
  To start a `later` epic on the user's go, write `agreed: <today>` in the edit that sets it `active`, as `/swarm-dev:epic` does.
  `swarm.sh merge` refuses the same change in a board PR (`--board`) or a story PR (§ Merging).
  `open` also refuses an epic set `active` before the base allows its stage (§ Writing an epic,
  Staged epics), whatever `lead_epics` says.
  `open` also refuses a plan PR (`scope-<epic>`, `plan-<hld>`) that changes or deletes a story the base has under another epic, or under no `epic:`, and names the slug and that epic.
  A `scope-<epic>` plan may change `<epic>`'s own stories; a `plan-<hld>` plan writes no story, so it may change none.
  A story the body file names on a line of its own, `Folds in: <slug>` (then a space and why, or nothing), passes: the plan folds it in on purpose.
- `done <name>` removes `board/<name>` on origin, then the worktree and the branch here, once the PR
  on the branch's tip (the local one, or origin's when there is none here) has merged or closed. A
  PR left by an earlier use of the name does not count. With no PR it removes an abandoned start:
  a branch with no commits past the base. It runs every check before it removes anything, and
  refuses while any PR on the branch is open, when origin cannot be read or its branch has moved
  past the local one, when the worktree at that path is not on `board/<name>`, has uncommitted
  changes or is locked, when `board/<name>` is checked out anywhere else (the main checkout, or
  another worktree), and when git cannot remove the worktree (giving git's reason). Origin's
  branch goes first, so when its delete fails the local state is still there for the next run.

**Retro files.** A retro's file is `<board>/retros/v<version>.md`, named for the version being released.
Its front matter holds `covers: v<from>..v<to>` and `done: YYYY-MM-DD`, each on one line with no quotes.
A file in `retros/` that lacks either field is a note, and no check reads it as a retro.
[templates/docs/retros/README.md](../templates/docs/retros/README.md) gives the format, the `retro-<version>` lead story and how the file lands, and `swarm.sh init` copies it to the board.
The Retros view in `Board.base` lists every file whose `covers:` is set.

**Board PR kinds.** `open` names the PR's kind from its name, on stderr; its stdout stays the URL
alone. Only a plan or an agreement PR gets a codex review, and only when its name names an HLD or
epic in the PR's worktree (by the file name lower-cased, each run of characters other than `a-z`
and `0-9` one `-`, trimmed). A retro file PR is named the same way, after a file in the board's
`retros/`. A story slug that starts the same way, such as `plan-hld-gaps`, is a
story-scope edit:

- plan: `plan-<hld>` (`/plan-hld`) and `scope-<epic>` (`/plan-epic`). It needs one
  `swarm.sh codex-review` pass before it merges, which those commands run before `open`.
- agreement: `agree-<hld or epic>`, the HLD or epic the user agreed (`/hld` and `/epic` step 5).
  One `swarm.sh codex-review` pass before it merges, which those commands run before `open` too.
- retro file: `retro-<x>`, when the PR's worktree has `<board>/retros/<f>.md` with `<f>` made clean
  equal to `<x>`: `retros/v0.31.0.md` makes `retro-v0-31-0` one. No codex-review. A story slug
  such as `retro-goals-step` is a story-scope edit.
- finish: `finish-<slug>` and `drop-<slug>`, which `swarm.sh finish` and `swarm.sh drop` open. No
  codex-review.
- hold: `hold-<slug>`. No codex-review. (`swarm.sh hold` itself only logs.)
- story-scope edit: any other name, such as a re-scope, `stage-v<x-y-z>` or `check-<kind>`. No
  codex-review.

The line names no way to land the PR: `merge`, the HLD's grants and `costs:` decide who runs
`swarm.sh merge --board` (§ Merging). `merge --board` runs no codex for any kind and keeps its CI
gate: a PR whose head is not green is refused.

When `done` clears a plan PR that closed unmerged, it also removes `.swarm/<hld or epic>/critic.json`
and names it. `hooks/lead-stop.sh` reads that file as a plan reported and waiting on the user, but a
closed PR leaves nothing to wait on. A file newer than the branch's last commit belongs to a new plan,
so `done` keeps it.

Each step logs one `events.tsv` line, `board-pr:start`, `board-pr:open` or `board-pr:done`, with
the name and `ok` or the refusal. The name may be a story's slug, so these lines are never a sign
of life for that story's builder.


**The lead file.**
`swarm.sh lead` records which Claude session leads the board in `.swarm/lead/leads.tsv`.
Each row has five tab-separated fields: the kind (`claim`, or `take-back` from `swarm.sh lead --take-back`), the session id, the session's pid (0 when not recorded), that pid's start as `ps -o lstart=` prints it (`-` when not recorded), and the time in UTC.
Rows are only ever appended, and the state is their replay in file order: a claim by any session but the lead, unless that session was superseded, makes it the lead and supersedes the one before.
So a superseded session's later claims, such as its `/loop` ticks, take nothing back.
A row by the lead itself changes only the lead's recorded pid and start: when it took the lead, which session it took it from and which sessions are superseded stay the same.
`swarm.sh lead` adds one after `claude --resume`, which keeps the session id in a new process, so the file names the process that runs now.
It does so only when `ps` shows that the recorded process has gone and gives the new one a start, so two live sessions with one id do not take turns adding rows.
Until that run, the file still names the old process.
A take-back by any session but the lead, superseded or not, makes it the lead and supersedes the one before.
The file covers one machine and one project, since `.swarm/` is untracked.
A session is the pair of its id (`CLAUDE_CODE_SESSION_ID`) and its process (`CLAUDE_PID` with that pid's start), and it is the session of a row when either half matches.
So a `/loop` tick after `/clear`, which has a new id in the same process, is still the same session, and so is the session after `claude --resume`, which has the same id in a new process.
A pid of 0 or a start of `-` never matches.
A background session takes no lead from another session.
When the user exits a session and keeps its tasks in the background, Claude Code leaves a copy of it: a new session id in a process of its own, whose `/loop` timer runs `swarm.sh lead`.
That claim writes no row and no event, prints `superseded: a background session takes no lead from session <id>, exit: end this session, or the user types swarm.sh lead --take-back in it if it should lead` and exits 0.
A session is in the background when its `CLAUDE_PID`'s command line, or its parent process's, starts `claude bg-spare --bg-spare` or `claude bg-pty-host --bg-pty-host`, as Claude Code 2.1.358 runs one.
A background session still claims when no lead is recorded, stays the lead when it leads already (by its id or its process), and can take the lead with `swarm.sh lead --take-back`.
With no `CLAUDE_PID` it cannot be told from any other session, so it claims as one; a `ps` read that fails does the same, with one line on stderr.
A file with a row it cannot read records no lead: `swarm.sh lead` warns on stderr naming the line, prints `lead: the lead file cannot be read, so no lead is recorded, exit: move .swarm/lead/leads.tsv aside, and the next swarm.sh lead starts it again` and exits 0, so it never blocks a restart.

**`next` names each open request of the user's above every other line.**
The project's store (`.swarm/store.db`) holds what the user asked for, and the lead owns each request, whichever session leads.
In any session but a superseded one, `swarm.sh next` reads the store before its front lines and prints one line for each open request, by id:

- `request <id> is open (<age>), exit: carry on with it, or tell the user where it stands; swarm.sh work prints its words`
- `request <id> is open (standing, <age>), exit: ...`: the same for work with no end, such as what stays on the lead's loop.
- `requests could not be read (<why>), exit: swarm.sh doctor`: the store is damaged, locked or a newer version's, so a request may be open that `next` cannot name.

`<age>` is how long ago the request was recorded, such as `12 min`, `3 h` or `2 d`.
It is `age not known` for a time that is still to come.
No line ever holds a request's words.
With no store, or no open request, `next` prints none of these.
A request that is done or dropped is not named.
Only `next` prints them, on stdout; `_step`, the lead's Stop hook and the drive never do.
They change neither `next`'s other lines nor its exit, and the read writes nothing and asks GitHub nothing.

**`next` prints its front lines first.**
Before its step, and before any read of herdr or gh, `swarm.sh next` reads the board, its board state and the tab records in `.swarm/state`, and prints these lines, so no time limit on a later read can cut them:

- `conduct <epic>`: an active epic with a ready story an agent builds, whose `depends_on`, less its `parent:`, has nothing open (as `unblock` reads it).
  A story under the lead's hold (`swarm.sh hold --lead`) does not count as that ready story.
  It has no conductor's record: no `conductor` line in its tab (named for the epic, or `<epic>-<n>` when no epic has that name), and no line naming `conduct-<epic>`.
  Nor has its conductor left a report (`.swarm/conduct-<epic>.report.md`) that the lead has not collected yet: no ok `close` of the conductor in `events.tsv` since the report was written.
  An epic whose conductor has reported still gets the line when a story of it that an agent builds turned ready after the report, and that line comes right after the report's `idle: conductor <name> has reported` line.
  Such a story has an ok `unblock`, `reset` or `reset:held` line in `events.tsv` after the report's second, and no lead hold (`swarm.sh hold --lead`).
  The conductor never saw it, as it was blocked when the conductor reported, so the lead collects the report and then starts a new conductor.
  A story that was ready before the report gives no line: its conductor saw it and reported anyway.
  Every such epic gets its own line, not only the first, and the drive's tick starts their conductors (below).
- `finish <epic>: no story left on the board`: an active epic with no story on the board whose `epic:` names it, in any status, and no child epic.
  A follow-up does not count: a `kind: lead` story whose `after:` names its own epic waits for the epic, and stays on the board as a lead story of its own once the epic is finished.
  It has an ok `conduct` line in `events.tsv`, which shows it was planned, since an epic nobody planned has no stories either.
  No conductor is at work on it: it has no conductor's record and no report the lead has not collected, as for the conduct line.
  The lead checks its **Done when** and runs `swarm.sh finish <epic>`, and the drive's tick runs it under a grant (below).
  A split epic (`status: split`) with no child epic and no story left gets `finish <epic>: no child epic left on the board`.
  It needs no `conduct` line and no conductor check, as its children had the conductors.
  On 2026-12-10 an epic stayed `active` after its last story left, and held every epic after it while `next` named only another epic's conductor (https://github.com/ashourixyz/swarm-dev/pull/1768).
- `held <slug> (<held_for>), exit: swarm.sh reset <slug> <reason>`: a story with `held_for:`, in its board state or its front matter.
- `idle: conductor <name> has reported (<time>), exit: read <report> and relay it, then swarm.sh close <name>`: a conductor's report that the lead has not collected, after the held lines.
  It is any `.swarm/conduct-<epic>.report.md`, the backlog's too, and `<time>` is the file's modification time in UTC, as `events.tsv` writes times.
  The reports are listed from `.swarm`, not the board, since an epic's last story's PR deletes the epic file before its conductor reports.
  The lead has not collected it while `events.tsv` has no ok `close` of the conductor, and no `close-when-idle` that closed it, since that time.
  The line comes while a red main's fix-main is the step too, since collecting a report starts no build.
  The drive's tick collects it once the conductor holds nothing open (below), and the line stays until then.
  When no conductor of that name runs any more, the lead reads the report, then deletes it, as the `no conductor started: <conductor> is gone` line says.
- `lead <slug> is ready and holds <epics> (<n> agent stories wait on it), exit: do its steps, then swarm.sh finish <slug>`: a ready story of a kind no agent builds, such as `kind: lead`, that holds an epic open, after the idle lines.
  The line that the most agent stories wait on comes first, then the one that names the most epics, then board order.
  `<epics>` are its own epic and every epic that waits on it, in board order.
  `<n>` counts the stories of a kind an agent builds (`code`, `docs`, `chore` or none) that wait on it, in `later` and `draft` epics too.
  It reads `(1 agent story waits on it)` for one, and the brackets are left out when there is none.
  A story that is not done waits on it when its `depends_on`, or its epic's less that epic's `parent:`, names the story, a story that waits or an epic that waits.
  So does an `after:` story whose own epic waits.
  An epic waits on it when it holds a story that waits and counts in it (not an `after:` story), when its `depends_on`, less its `parent:`, names a story or an epic that waits, or when it is split and one of its child epics waits.
  So an epic that depends on the split parent of the story's epic is named too, and so is an epic with a story blocked on it.
  It leaves out a story whose `depends_on`, or its epic's less that epic's `parent:`, still names something open, as `unblock` would not have readied it.
  It leaves out an `after:` story (one whose `after:` names its own epic) while that epic is open; once the epic counts as done, the story is the lead's to do.
  It leaves out an escalated one, a held one (its `held` line names it) and one in a `later` or `draft` epic.
  A ready lead story that holds no epic, or only `later` and `draft` ones, gets no line, since the gate lists it.
  A story whose every **You:** step has a decision is the exception: the gate leaves it out, so it gets a line whatever it holds ([§ Pre-answered decisions](#pre-answered-decisions)).
  With one other epic held, the line names the `later` and `draft` ones too.
  The line comes while a red main's fix-main is the step too, since the lead's own steps start no build.
- `took-over: this session took the lead at <time> from the session with pid <pid>, which is still open; it no longer leads, and closing it is yours when you like`: after the front lines and before the step, in a session that took the lead from one whose process still runs.
  Only `next` prints it; `_step` and the drive's reads never do.
  It comes once for each takeover: `next` keeps the last line it printed in `.swarm/lead/took-over-seen`, and prints nothing when the takeover's time and pid are the same.
  A run that cannot read that file prints the line, and while it cannot be written the line comes on every run.
  The lead file (`.swarm/lead/leads.tsv`) names the session it took over from, with its pid and that pid's start.
  The line comes only while that pid is alive and `ps` gives it the recorded start, so a reused pid gets none, and neither does a pid of 0, a start of `-` or this session's own process.
  This session is the lead when its `CLAUDE_CODE_SESSION_ID` is the lead's, or its `CLAUDE_PID` is the lead row's pid with the recorded start.
  A lead file that cannot be read, or a `ps` read that fails, gives no line and one `warning:` line on stderr.
  The lead tells the user the old session is still open and that closing it is theirs, and runs nothing for it.

While a red main's fix-main story is ready with no build (the `fix-main` step), `next` prints no conduct line: that fix comes ahead of every other build.
Nor does it print a finish line then, as a finish opens a board PR to merge, and nothing else merges while main is red.
A record left by a conductor whose pane has closed still counts, since these lines read no herdr.
After them, `next` prints what it printed before, in the same order.
A front read that fails is a `warning:` line on stderr, and `next` goes on without its front lines.
With no swarm binary to run, `next` prints no front lines and no warning, as `unblock` goes on without `_unblock-scan`.
The front lines are worked out before `next` starts conductors for ready work, so a `conduct <epic>` line can name a conductor the same run's `started:` line then starts.

In a session that the lead file (`.swarm/lead/leads.tsv`) marks superseded, `next` prints only `superseded: another lead took over at <time>, exit: end this session` and exits 0.
`<time>` is when the row that superseded it was written, in UTC.
It prints no request line, no front lines, no step and no `no-wait:` line, starts no conductor and reads nothing else.
A session is its `CLAUDE_CODE_SESSION_ID` and its `CLAUDE_PID` with that process's start: an id the file marks superseded is still the lead when its `CLAUDE_PID` and start are the current lead row's, as after a `/clear`.
`next` reads ps for that only when the id is marked, so with no id, no lead file or an id not marked it starts no process and prints what it printed before.
When that `ps` read fails or takes over 5 seconds, a session whose `CLAUDE_PID` is the lead row's pid is still the lead; `board-pr`, `finish`, `drop` and `merge` read it the same way.
A lead file that cannot be read gives one `warning:` line on stderr, and `next` goes on as before.
`next` never writes the lead file, and `swarm.sh _step` never prints the line, since its kept step is the same for every session.
Inside herdr, after any step, `next` also starts the conductor of an active epic, or of the backlog, that has a story in review a review agent has still to act on and no conductor running.
Only a conductor starts that review agent, so without the start the PR would wait with nobody to review or merge it.
A story in review counts when it has one PR and is `kept:` unreviewed, or when its review agent merges it next (`merge = agent` or an HLD `merge` grant) and it neither costs money nor waits on the user's merge.
The start prints the same `started: <conductor> (swarm.sh conduct <epic>)` line, and `swarm.sh conduct` logs its own `conduct` event.
Where it starts none for such a group, it prints the same `no conductor started:` line as for ready work, which says why.
After a `wait` step, or a `no-agent` step while a conductor works, the same groups go in with the ready work.
`swarm.sh _step` prints the step alone and starts no conductor.
The v0.31.0 retro found epics whose stories were all in review sitting with no conductor, since `next` then started one only for ready stories.
The v0.40.0 retro (2026-12-07) found an epic with every dependency done and no conductor that had sat unseen for two weeks.
In that time `next` named another epic's conductor, and its slow reads were cut at 30 seconds.
On 2026-12-07 a conductor's report waited six hours uncollected, because the herdr read that would have shown its idle conductor was cut at 30 seconds (https://github.com/ashourixyz/swarm-dev/issues/1524).

**`next` prints the `prompt:` lines `wait --lead` queued.**
After its step and its why, `swarm.sh next` prints each `prompt: <agent> (<kind>), exit: <exit>` line in `wait --lead`'s queue (`.swarm/lead/seen`), with the same text and exit, while the agent still sits at that stop.
So a lead that runs only `next`, with no `wait --lead` running (as after a session restart), still sees an agent waiting on a question.
It reads no pane: it checks `wait --lead`'s record in `.swarm/lead/stuck` against the herdr agent list `next` already reads.
A line goes once the agent has moved on: herdr shows it working or in another pane, its session log shows work since `wait --lead` read it, or that read found its pane clear.
A session log with no work found now is no sign of work since.
When `wait --lead` found no work in the log, work counts for a `prompt` line only when it came after the stop was first found.
A `manual` line stays while herdr lists the agent in that pane, working or stopped again, since only a read of its pane ends manual mode.
A `prompt` stop first found `question_minutes` or more ago reads `prompt: <agent> (prompt) waiting <N> min, exit: <exit>`, N in whole periods of `question_minutes`, as `wait --lead` words it.
With no herdr list (outside herdr, or a list that failed), every queued line stays, since none can be checked.
A stop no `wait --lead` poll has read yet gets no line: `next` finds no new stop of its own.
Handle each line by its exit, as the kinds under "An agent stuck where no agent can help" say.
`swarm.sh status` still lists the long waits first under Waiting on you, as `question:` lines.
On 2026-12-12 a builder sat on a question dialog unseen, since its lead ran only `next` and `next` printed no `prompt:` line.

**`next` says when no `wait --lead` runs and the lead has been quiet a while.**
After its other lines, `swarm.sh next` prints `no-wait: no swarm.sh wait --lead has run for <N> min, exit: swarm.sh wait --lead, in the background` when no `wait --lead` runs and the lead has been quiet for 15 minutes or more.
The lead clears it by starting `swarm.sh wait --lead` in the background.
The quiet counts from the newer of two times: the mtime of `.swarm/lead/seen`, which each good `wait --lead` poll rewrites, and the newest `.swarm/events.tsv` line from the caller's pane (`HERDR_PANE_ID`).
So a turn that ran a long `swarm.sh merge` gets no line on the tick after it, since the merge logs its last line from the lead's pane when it ends.
N is the age of the seen file in whole minutes.
With no `HERDR_PANE_ID`, the seen file alone counts.
A `wait --lead` counts as running when `.swarm/lead/pid` names a live process whose command holds `swarm.sh wait --lead`.
There is no line with no seen file, since that lead never ran `wait --lead` and `/swarm-dev:swarm` starts it anyway.
There is none either when `ps` or the events read fails; `next` then says why once on stderr.
`next` logs the line as a `lead-woken` event of kind `no-wait`, once for each time the watch stopped ([reference-logs.md](reference-logs.md#logs-and-outcomes)).
That event does not count as one from the lead's pane, so the line prints again on the next tick.
`swarm.sh _step` never prints or logs it.
A lead turn of more than 15 minutes that logs no event still gets the line; its exit is what the next tick does anyway.
On 2026-12-13 a restarted lead had no `wait --lead` running, and nothing said so.

**The lead is woken when its queue grows.** While a conductor works, `/swarm-dev:swarm` waits on it, and
`swarm.sh next` names that conductor first. A story held or escalated mid-epic would sit unseen
until the conductor reports; on 2026-10-16, three held stories waited two hours that way. So the
lead also runs `swarm.sh wait --lead` beside the conductor's wait. Every 30 seconds
(`SWARM_LEAD_POLL`) it reads the board, and it returns as soon as a new item appears: a held story
(`held_for:`), an escalated one, or a story or epic in review whose PR heads are all green and that
waits on the lead's user: every one with `merge = human`, and with `merge = agent` only a PR
`swarm.sh merge` holds for them (§ Merging). It prints one line per item and logs one `lead-woken` line for each in events.tsv,
with the line's kind in the outcome (`ok (held)`, `ok (no-agent)`).
Before it prints a new line that says an agent is missing (`no-agent:`, `no-review:`, or `idle: <story>
is ready with no build`), it reads herdr's agent list once more, at most once a poll. When that read
shows the agent in one of the project's panes (the builder or `review-<slug>` for `no-agent:`,
`review-<slug>` for `no-review:`, the builder for `idle:`), it drops the line and does not save it as
seen, so a later poll prints it if it still holds. A read that fails keeps the line, and so does a poll
whose first read failed, which makes no second one. A `no-review: ... (started N of 3)` line is never
dropped: that poll started the review agent itself, and the line is how the lead hears of it.
Every run but `wait --lead 0` (a single read, silent when nothing is new) ends on a line once it has
started. A timed run that exits with no output was stopped by a KILL (a newer run's, 5 s or more into a
slow read, or one sent by hand: exit 137, nothing on stderr) or failed before it started (not in a swarm
project, a bad config line, a project `swarm.sh` refuses: exit 1, the cause on stderr). Three of those
lines are no queue item: none goes into
`.swarm/lead/seen` or logs a `lead-woken` line.
`timeout: nothing new in <N> min, exit: swarm.sh wait --lead` comes at the timeout (an hour by default, N its minutes rounded up) and exits 1.
With no timeout argument, a timeout that comes while the last read of herdr's agent list worked and shows no agent of this project but the lead's own pane starts another period in the same run and prints nothing.
Every poll goes on as before, so a queue item still ends the run with its line.
With an agent running, or a list that could not be read, the timeout ends the run as above, and a timeout given on the command line always does.
`replaced: a newer wait --lead watches now` exits 143: a newer run stopped this one with a USR1, a
signal only that newer run sends. A run answers it at once while it sleeps between polls; one still in a
slow read after the newer run's 50 checks of the pid file, 0.1 s apart (5 s and the checks' own time), gets a
KILL and prints nothing.
Each `ps` read of whether `.swarm/lead/pid` names a live `wait --lead` is cut off after 10 seconds, and one cut off names no live run, so the newer run takes the pid file over and sends no signal.
`wait-failed: exit <rc>, exit: swarm.sh wait --lead`
comes on any other non-zero exit that printed nothing, and keeps that exit code: an invalid argument, a
lock it could not take, a failed read of the queue (such as a story's board-state file it cannot
read), or a signal from anything else: a TERM, such as a tool's timeout (exit 143), an INT from
Ctrl-C (exit 130) or a HUP from a closed terminal (exit 129). Each of those removes its pid file. Its
stderr says why. A failed read leaves `.swarm/lead/seen` as the last good read
left it.

**Each poll can send the user a desktop notification.**
Once it has read the queue, a poll of `wait --lead` sends at most one, for what newly waits on the user ([running.md § Notifications](running.md#notifications) says what is sent and when).
It does so also when the poll printed a line or its read of the queue failed, since the run then ends.
`wait --lead 0` sends none.
The list is the one `swarm.sh waits` prints, without the ages, and the questions and the stopped agents' logins are the ones the poll itself has just found.
So a question is sent at once, and `swarm.sh waits` lists it only after `question_minutes`.
A login that stopped a build's start is sent once for each line `.swarm/logins` gets for it, so a second refusal of the same expired login sends nothing.
While that file has a line, a poll runs the login's check again, as `swarm.sh waits` does, and takes the line out once it passes.
It does so at most once a minute, so a standing line costs at most 60 checks an hour for each login.
gh's check is 1 REST call that GitHub does not count, and Claude's asks no network.
`TestNotifyLoginChecks` in `cmd/swarm/lead_notify_test.go` holds the minute.
A poll in quiet hours, or where no notification can show, runs no check.
While that file cannot be read, a poll prints a `warning: wait --lead: ...` line on stderr and keeps the record of each login it sent.
A PR the user has to merge is checked as `swarm.sh ready` checks it, just before it is sent.
One that is ready is sent, and one that is not, or that merged or closed, is held back and checked again after 5 minutes.
So is a release PR that an HLD's `release` grant makes the swarm's to merge.
One whose check could not run is sent as `(not checked)`.
A poll with nothing new asks GitHub nothing but that check of gh's login.
A new PR costs 3 GraphQL calls once, and one that is not ready 3 more every 5 minutes: 36 an hour, and 360 with 10 such PRs.
A row that has only a branch adds 1 `gh pr view` to each check, to find its PR.
`TestNotifyReads` in `cmd/swarm/lead_notify_test.go` holds these numbers.
The reads have 20 seconds in all, or what is left of the run's timeout when that is less, and the notification 5 seconds more.
So a poll that sends one can end up to 25 seconds later, and a signal ends both at once.
A notification that fails changes no line and no exit code: it prints one `warning: wait --lead: ...` line on stderr, and no other is tried for 5 minutes.

**The outside check's reads.**
`swarm.sh _outside-check` is one run of the check outside any session, over one project ([running.md § What the outside check sends](running.md#what-the-outside-check-sends) says what it sends and when).
It sends through the same step as a poll and keeps its records in the same file, so what one has sent the other does not send again.
What it reads depends on whether a `wait --lead` runs:

- With one running and the lead's session alive, it reads the lead file, `ps` and the time of the last poll. It starts no herdr, git or `gh`.
- With one running and the lead's session gone, it also makes the list, to tell whether anything waits. It asks GitHub nothing.
- With none running, it makes the list and checks each new PR on GitHub.

With none running, each new PR costs 3 GraphQL calls once, and each one that is not ready up to 3 in each run: 36 an hour, and 360 with 10 such PRs.
Each check of a PR on a green head adds 3 REST calls, and the first on a merge commit 1 for the list of its workflow files and 1 for each file.
Each more page of review threads adds 1 GraphQL call to a check, and a row that has only a branch 1 `gh pr view`.
A run with nothing new asks GitHub nothing.
These numbers are for a run every 5 minutes, as `TestOutsideReads` in `cmd/swarm/outside_check_test.go` measures them. They are no limit.
The expired logins come from herdr and `claude agents`, as in `swarm.sh waits`, and the questions from `.swarm/lead/stuck`, for each agent herdr still shows stopped.
A login that stopped a build's start comes from `.swarm/logins`, as in a poll.
This run does not check it again, since the scheduler's environment is not the one a build gets.
What could not be read keeps its records, so it is not sent again once it can be.
The reads have 30 seconds in all.
A run that goes well prints nothing and exits 0.
When the lead could not be read, the reads were cut or the notification failed, it says why in one line on stderr and exits 1. What it could read is sent all the same.
A question's record that could not be read is a warning on stderr alone.

A review item's line is `merge: <slug> <PR URL>...`. The PRs of an item that `swarm.sh merge` held
because they change a protected path go on a line of their own, without the item's other PRs, with
their paths and the exit: `merge: <slug> <PR URL>... (held: changes <path>[, <path>]...; exit: the user
merges it)`. A PR whose files could not be read is held too, and its line says `its files could not be
read: <why>` in place of the path. `status` lists those PRs on their own row, `awaiting your merge
(protected path): <slug> <PR URL>...`, and the item's other PRs on its untagged row. A PR that
`swarm.sh merge` held because its own merge of the base dropped base lines gets a row of its own too,
`awaiting your merge (dropped base lines): <slug> <PR URL>...`, apart from any protected-path PR of the
item. Its line names what was dropped and who fixes it: `merge: <slug> <PR URL>... (held: dropped base
lines: <n>, first <file>: <text>; exit: the builder restores them in a commit of its own, or the user
reads the PR's answer and merges by hand)`. When the check could not run, the line gives the reason and
a different exit: `(held: dropped base lines unchecked: <why>; exit: the user checks the merge by hand
and merges it, or runs swarm.sh merge again)`.
A PR that `swarm.sh merge` held because GitHub asks for an approving review gets a row of its own too, `awaiting your merge (review required): <slug> <PR URL>...`.
Its line is `merge: <slug> <PR URL>... (held: the repo requires an approving review; exit: the user merges it)`.
A held PR that a
story and its epic both list is printed once, under the first item, and left off the other's line. A
hold names the head it was read at, and each heads pass first reads the head of every PR a hold names,
story PR or not. Once a pass made after the hold reads the PR at another head (the builder pushed), the
hold stops counting, and the PR is no longer listed as held until a `swarm.sh merge` reads it again.
Under `merge = agent`, or an agreed HLD over the story that grants `merge`, the review agent of a story with one PR merges that PR when no hold names it, so `status` gives it no untagged row and the queue gives it no `merge:` line, unless it costs money or a `swarm.sh merge` since the story's review handed it back to you; an epic's PRs, and a story's several, keep their rows.
Each heads pass also reads the review threads of each item whose heads are green, into `.swarm/lead/threads`, and, once it has listed the open story PRs, those of each reviewed, green one an `unmerged:` line may name, into `.swarm/lead/pr-threads`, with one GraphQL read a PR.
An item whose PR has a review bot's thread unresolved is held for it, whatever else holds it: `merge: <slug> <PR URL>... (held: open review-bot thread: <path>:<line>: <first line>; exit: tell its builder to fix or answer each thread swarm.sh _review-threads <PR URL> lists, then resolve it with _review-threads --resolve)`, naming each open thread.
A bot is a GitHub bot account, a login ending `[bot]`, or a login the `bot_logins` setting names, and a thread a person opened holds nothing.
A read of the threads that fails makes the item unread, as a failed read of its CI does ([reference-building.md](reference-building.md#building), § Review bots' threads).
A green item's `merge:` line that the seen file does not hold yet has its PRs' threads read again just before it prints, one GraphQL read a PR, as a bot can post after the heads pass read them.
That read holds the line for an open thread as above, and for a read that fails: `merge: <slug> <PR URL>... (held: review-bot threads not read for <PR URL>: <why>; exit: read its review-bot threads with swarm.sh _review-threads <PR URL> and have each open one fixed or answered, then resolved)`.
While that read holds the line, each poll reads the threads again, until they read clear and the plain line prints, or a heads pass's own read holds the item.
When GitHub refuses a read of the threads because its GraphQL budget is spent, in the heads pass or just before a `merge:` line prints, the PR gets no new `merge:`, `unread:` or `unmerged:` line, as the lead can do nothing until the reset.
A `merge:` or `unmerged:` line the lead has already seen for it stays as it was, so it does not wake the lead again after the reset.
`wait --lead` says on stderr, once for each reset, `not checked: <n> PRs' review threads, until GitHub's GraphQL budget resets at <time>`, and keeps the reset it last said in `.swarm/lead/threads-said`.
The reset is found as for `merge`'s `rate limited:` line ([reference-merging.md](reference-merging.md#merging), The rate limited line), and the first heads pass after it reads the threads and prints what is true.
GitHub's secondary limit spends no budget, so a read it refuses is a failed read, as above.
It also prints `next`'s `idle:` lines: for blocked stories (`idle: <story> waits on <dep> but shares
no touches part with it and needs nothing from it`) and for ready stories with no build (`idle: <story>
is ready with no build, exit: <exit>`), and the epic lines (`idle: epic <epic> can start, ...` and
`idle: epic <epic> has no plan running, ...`). Each poll works them out again from the board, its
state and events.tsv. It calls no gh, and reads herdr only for the check above. A line wakes the lead once and goes once its dependency is in
review or done, once the story's build starts, or once the epic is active with stories or its plan runs. It wakes the lead again only if it comes back. A
ready story's line names its exit, so when the story's conductor starts or stops, the line changes,
and `wait --lead` takes the changed line as new and wakes the lead again. On a run that starts with no
`.swarm/lead/seen`, the first read saves the lines it finds without waking the lead, as it does held
lines, so a line already there wakes the lead only when it leaves and comes back. A poll whose check
fails keeps the lines the last poll saw and prints one `warning: the idle check failed` line
on stderr in place of a traceback, so a check that keeps failing warns on every poll. `status` lists the same lines under its Next section, with the same
warning when the check fails.
A ready story that clashes with a story in review gets `idle: <story> is ready with no build, waits on <blocker>'s PR (<file:part>), exit: merge <blocker>'s PR, or add it to <story>'s depends_on` in place of the plain ready line, and it goes once that PR has merged ([reference-building.md](reference-building.md#building) gives its rule).
The ready stories' lines come first, then the blocked stories', then the order-only epic lines.
A blocked story's `waits on` line comes only when dropping the dependencies it names would leave the story nothing open to wait on; a story that can drop several gets one line naming them all (`idle: <story> waits on <a>, <b> but shares no touches part with them and needs nothing from them`).
The lines include the order-only epic line, `idle: epic <epic> waits on epic <dep> for order only: <n> stories share no touches part with it and need nothing from it, exit: drop <dep> from the epic's and those stories' depends_on in a board PR`, which goes once `<dep>` is done or no longer in the epic's `depends_on` ([reference-building.md](reference-building.md#building) gives its rule).
The PR heads are read with gh only on a run's first read and then at most once every 5 minutes
(`SWARM_LEAD_HEADS_EVERY`, 300 seconds). Each of those reads writes every review item's result to
`.swarm/lead/heads`, the open story PRs to `.swarm/lead/prs` and each base's CI to `.swarm/lead/bases` (both below). The polls in between read only those files and make no gh call of their own but a new green `merge:` line's threads read (above); a due tick of the drive (below) reads gh in its reconcile and stalls. A PR in review
therefore wakes the lead up to 5 minutes after its head turns green.
Green there is what `swarm.sh wait-pr` waits for: every check is green, and so is each workflow that a `pull_request` into the base runs for the PR's files, so a head where such a workflow has no run yet is not green and wakes no one.
Reading one head's CI there, with all its gh reads, is cut off after 30 seconds (`SWARM_LEAD_PRS_WAIT`), so a read that hangs cannot stall the poll; a head whose read was cut off or failed counts as unread, never red.
An unread item whose `merge:` line the lead has not seen prints `unread: <slug> <PR URL>[ <PR URL>...] (wait --lead could not read a PR's head, CI or review-bot threads: gh failed or timed out), exit: check gh auth status and that gh can see the repo, and tell the user if either fails` in its place.
It wakes the lead once, since the seen file then holds it, and the next pass that reads the item green prints its `merge:` line.
A failed read of a green item's review-bot threads makes it unread too; an item whose `merge:` line the lead has seen keeps that line.
A read of the threads refused for a spent GraphQL budget prints no `unread:` line (above).
A heads pass that cannot read the holds or the review items says why on stderr and writes no results: `.swarm/lead/heads` keeps the last pass's results, and the poll goes on.
Two heads passes can run at once, as when a newer `wait --lead` stops an older one whose pass is still going.
Each pass writes through temp files of its own, so both finish and each file holds one pass's whole result.
A pass killed in the middle of a write leaves its temp file beside the lead's files (`green.new.<random>`, or `<file>.tmp.<random>`), which nothing reads, and the file it was writing stays as the last pass left it.
A story that enters review
waits for the next read of the heads. So does one that leaves review and comes back: a poll that
finds a story out of review drops its result from that file.
After a merge the heads pass runs on the next poll: a `merge` line added to `.swarm/events.tsv` since the
last poll brings it forward. A story whose PRs have all merged since its build last started gets no line,
though its file stays on the board until reconcile. A `merge` event that ends `ok` or `merged elsewhere`
and names the PR counts as its merge, and so does one that names a story with one PR. A heads pass that
reads a PR as merged on GitHub counts too; it reads the PRs of the items awaiting a merge by you.
The lead handles each line at once and starts it again. It keeps what it last saw in
`.swarm/lead/seen`, so an item that lands between two runs wakes the next one. A new run stops
any earlier one, so only one is ever watching. It edits the board only to write the fix-main story of a red
base, through a run of its own, and to retire that story once the base reads fixed (both below).
Its tick of the drive (below) makes every other change.

**Each poll runs a tick of the drive, so the lead needs no loop of its own.**
Before it reads the queue, each poll of `wait --lead` runs the binary's `_drive tick` (`cmd/swarm/drive.go`), unless `SWARM_LEAD_DRIVE` is `off`.
A tick is due once 10 minutes have passed since the last one began, and at once when none has run; on the polls between, it prints nothing and runs nothing.
One tick runs at a time: it holds `.swarm/drive/pid`, and a tick that finds a live holder does nothing.
A newer `wait --lead` that takes over leaves the old run's tick to finish or die, and that lock covers both.
A tick runs `swarm.sh reconcile`, then `swarm.sh unblock`; `wait --lead`'s own loop runs neither.
It then does the steps a lead's `/loop` did by hand:
- `swarm.sh close <conductor>` for each conductor whose report nobody has collected, after keeping a copy of the report in `.swarm/drive/reports/`.
  It leaves a conductor open while a story of its epic has an open PR (`story/<slug>`) in the repo its `repo:` names, while its epic's finish PR (`board/finish-<epic>`) is open, and while herdr shows its pane in a turn (any status but `idle` or `done`).
  It looks for the finish PR in the project's repo, and only when the board is in it, as `finish` opens it nowhere else.
  An open PR that a story's `prs:` names counts too, on any branch, since reconcile points `prs:` at the PR a story's PR was combined into.
  The backlog conductor's stories are those with no `epic:`, and it has no finish PR.
  A gh or herdr read that fails leaves the conductor open too, with a warning on stderr, and so does a `prs:` word that is no GitHub PR URL.
  Its report is then neither kept nor closed, nothing is printed for it, and `next` keeps its `idle: conductor <name> has reported` line; the next tick checks again.
  When `review-agent` refused a PR of the conductor's epic because it is in another repo than its story's worktree, it recorded the PR in `.swarm/unreviewed/`.
  Every record of the conductor's epic is listed in a `## PRs no review agent reviewed` section at the end of the copy, with when it was refused.
  A record stays until the lead deletes its lines from `.swarm/unreviewed/<slug>`, once that PR is reviewed or merged, so a conductor's restart cannot drop it.
  The file goes once none of its PRs is left.
  A red run that a review agent could not close after its story passed review is recorded in `.swarm/red-runs/<slug>`.
  The copy lists each one for the epic under `## For the lead: red-run PRs left open`.
  Close it by hand, then delete its lines so later reports stop naming it.
- `swarm.sh finish <epic>` for each epic that `next` names in a `finish <epic>` line, when the agreed HLD over it grants `epics` (`swarm.sh grants <epic>`) or `lead_epics` is `on`.
  Otherwise it finishes nothing and says `need: finish: epic <epic> has no story left on the board, and no HLD over it grants epics with lead_epics off: check its Done when, then run swarm.sh finish <epic>`.
  For a split epic the line says `has no child epic left on the board` instead.
  When the grants cannot be read, the line names the failed `swarm.sh grants <epic>` in place of the grant, and the tick finishes nothing.
  It runs the finish while a red main's fix-main waits too, as the board PR it opens still waits for its merge.
- `swarm.sh review <slug> --head <sha> <PR URL>` for a review pass that `review` held until the story's parents finished, once every parent is done and the PR's head is still the reviewed one.
- `swarm.sh merge --head <sha> <PR URL>` right after that review, on the same head, when the swarm merges the story's PR and GitHub reads the PR as mergeable, so no new review round runs.
  The swarm merges it under `merge = agent`, or where `swarm.sh grants <slug>` names `merge`.
  While GitHub is still working out whether such a PR is mergeable, the tick runs neither step and keeps the record for the next tick.
  A held pass the user merges, or one that conflicts with its base, gets the review alone; wait --lead's `unmerged:` or `conflict:` line then names it.
  When that review fails, the merge does not run, and the tick prints `drive: merge --head <sha> <PR URL> not run (the review before it failed)`.
  `swarm.sh merge` still applies every rule it has, and the tick waits for it, CI on main included.
- `swarm.sh tell <conductor> note <file>` for each conductor that `stalls` shows idle with stories it could start.
  It wakes the conductor only when those stories are not the ones its last wake was for, or when it had no wake; a wake that failed does not count.
  While they stay the same it says `need: idle: conductor <conductor> is still idle after the last tick's wake` instead, however many ticks ago that wake was.
- `swarm.sh step-up --resume <slug>` for a failed step-up that `stalls` lists, one story a tick and at most 3 times a story.
- `swarm.sh conduct <epic>` for an epic that `next` names in a `conduct <epic>` line, one epic a tick.
  It starts the epic it tried longest ago, one never tried first, so an epic whose start keeps failing does not hold up the rest.
  It starts none while herdr cannot list its agents, or while a running conductor with no report, its turn ended, shows its pane stopped on an expired login or an API error, as `next` starts none then.
  A pane read that fails or is cut short stops every start too, since it could hide such a stop.
  It says `need: conduct: no conductor started: <conductor> stopped on an API error, which would stop a new one too` (or `on an expired login`) instead.
  It starts none for an epic whose conductor's last report is newer than every story and epic file, the board's two folders and the board state of the epic and its stories, as `next` starts none then.
  It says `need: conduct: no conductor started for epic <epic>: no story or epic changed after <report>, so a new one would stop as the last did; read it` instead.
  For an epic whose conductor has reported, it starts one only in a tick that also collects that report, after the close, since `swarm.sh conduct` deletes an earlier run's report.
  Otherwise it says `need: conduct: no conductor started for epic <epic>: its conductor's report <report> is not collected yet, and a new conductor would delete it; a later tick collects it, then starts one`.
  It starts conductors while a red main's fix-main waits too, as every conductor builds a fix-main first.
- `swarm.sh tidy --yes` once `tidy_minutes` have passed since the last tidy, or after a collect.

It never acts on a `kind: lead` story or epic, never releases or edits code, and merges only a held review pass's PR, as above.
While `_load-hold` would hold a new build (`max_load`), `wait --lead` passes `--load-held`, and the tick wakes no conductor and resumes no step-up.
Nor does it start a conductor: it says `need: load: over max_load, so no conductor is started for epic <epic>` for each epic that waits.
With `max_load = off`, `_load-hold` holds nothing, so the tick always starts one.
Each step prints a `drive: <form>` line, such as `drive: close conduct-<epic>` or `drive: tidy --yes`, with ` failed (<why>)` after a step that failed.
Those lines do not end the wait.
Each thing that needs a person prints a `need: <line>` line: a report it collected (`need: report: <conductor> reported, kept in <file>`), a ready `kind: lead` story or epic, a conductor still idle with the same stories its last wake was for, a wake or a step-up resume held for load, a held review pass whose head moved, a failed step-up its 3 resumes did not start, or a report it could not keep.
A ready `kind: lead` story or epic's line is `need: lead: <slug> is a ready kind: lead story, an owner's decision`, or `need: lead: <slug> is a ready kind: lead story, the lead's to run, decided: ...` once every **You:** step of it has a decision ([§ Pre-answered decisions](#pre-answered-decisions)).
A need is printed once while it stands, and again only after it goes away and comes back.
A lock a dead tick left is the exception: its `need: lock: ...` line comes on every poll until the lead removes the lock, as no tick runs until then.
A poll whose tick printed a `need:` line still reads the queue, then returns 0, as one with a queue item does.
Neither kind of line goes into `.swarm/lead/seen` or logs a `lead-woken` line.
The tick logs each step in events.tsv as `drive <form> ok|failed` ([reference-logs.md](reference-logs.md)).
A tick that fails, such as one with no binary or a board it cannot read, prints a warning on stderr, and the wait goes on.

**A story PR left unmerged, or conflicting with its base, wakes the lead too.** The same heads pass that
reads the PR heads (on a run's first read, then at most once every `SWARM_LEAD_HEADS_EVERY` seconds) lists
the open PRs of every repo the board's stories name: the project's own, and each story's `repo:`. Each repo
costs one `gh repo view` a run, to find its owner and name from its origin as `swarm.sh watch` does, and one
`gh pr list` a pass. Each gh read is cut off after 30 seconds (`SWARM_LEAD_PRS_WAIT`) and then counts as
failed; so is each PR head the pass reads, a held PR's included, and a head it could not read leaves the
hold standing.
When `gh_api`'s rule gives REST, or GitHub's hourly limit refuses `gh pr list`, the pass lists the repo by REST instead.
That is the open list, 100 PRs a page, then for each `story/` PR its `mergeable`, its head's check runs and its head's statuses, each a conditional read.
A page or a read that fails, or a head with over 100 check runs or over 100 statuses, fails the repo's whole list, so no PR looks green with a check missing.
The pass writes what it read to `.swarm/lead/prs`, and each poll joins that file with the board as it
is then, with no gh call. A PR counts when it is an open `story/<slug>` PR in its story's own repo, and its
story is ready or in review and is one an agent builds (never a `lead` story's), under either merge mode and
whether a builder is at work or not. For each one it prints:

- `unmerged: <slug> <PR URL>, exit: swarm.sh merge --head <sha> <PR URL>` when GitHub reads the PR as
  mergeable, its checks are green, `.swarm/reviews/<slug>.md` is a pass on its head (as `_review-pass` reads
  it), and the PR was opened and that file last written `queue_minutes` or more ago. `<sha>` is that
  reviewed head, so a push after the line leaves merge refusing the PR, unless it added only git's own
  clean merges of the base, or merges of it that leave the PR's own diff as it was. When the file lists findings, the
  exit is `triage .swarm/reviews/<slug>.md, then swarm.sh merge --head <sha> <PR URL> once every finding is
  declined`: a pass means only that a review finished on the head. Green here is narrower than
  `ci_gate`'s rule: every check run and status in the rollup GitHub returns passed (success, skipped or
  neutral), with at least one check run. A required check that never reported is not seen; `swarm.sh merge`
  runs the full rule. There is no `unmerged:` line for a kept story's PR (its `kept:` line comes first), for
  a PR that already has a `merge:` line, or for one a running `swarm.sh merge` is merging, such as a PR
  waiting in a merge queue (one `ps` read, only on a poll that has such a line due). When that `ps` read
  fails, nothing says whether a merge is running: the PR keeps the `unmerged:` line it had in
  `.swarm/lead/seen`, and gets no new one until a poll reads the process list again.
  There is none either while `swarm.sh merge` would refuse the PR for its base: a check the base requires was red at its head when the last heads pass read it, or a fix-main story for that base is open.
  The base's `main-red:` line (below) wakes the lead for that, and the `unmerged:` line comes back, and wakes the lead, once merges into the base are allowed again.
  The fix-main story's own PR keeps its line, as merge takes it.
  So does a PR into a branch the heads pass does not read, which is one that is neither its repo's base nor the base of a logged red main.
  Unless the last heads pass read the PR's review threads at that head and found no open review-bot thread, the exit first asks for each open one to be fixed or answered and resolved, naming each, or for the threads to be read with `swarm.sh _review-threads <PR URL>`, and its merge waits until none is open.
  When that pass's read was refused for a spent GraphQL budget, the PR keeps the `unmerged:` line it had in `.swarm/lead/seen`, and gets no new one until a pass reads its threads (above).
- `conflict: <slug> <PR URL>, exit: tell its builder to merge the base in` when GitHub reads the PR as
  conflicting with its base, which runs no checks on it. A PR with a `stuck:` line gets that line instead.
  The line comes only once two heads passes have read the same head as conflicting, since GitHub can read a new PR as conflicting and then, minutes later, as mergeable.
  On the first pass that reads the conflict, the PR keeps the `conflict:` line it had in `.swarm/lead/seen` and gets no new one.
  A mergeable read in between, or a new head, starts the count again.
  A conflict that `.swarm/lead/pr-heads` shows was first seen before this run's first heads pass counts as read twice, so it prints on that pass.
- `queue-dropped: <slug> <PR URL> (the merge queue removed it at <time>: <reason>, and no swarm.sh merge waits on it), exit: find why with gh pr view <PR URL>, have its builder fix it, then queue it again`
  when the PR's last merge-queue event is its removal, it is not in the queue now, and no live `swarm.sh merge` claims it (`.swarm/merge-waiters`).
  `<reason>` is GitHub's, such as `failed_checks`.
  A PR a story's `prs:` names counts as that story's on any branch, such as the PR its own PR was combined into.
  The heads pass reads each repo's open PRs and their last queue event in one GraphQL read and writes `.swarm/lead/queue-dropped`; each poll reads that file and the claims, with no gh call.
  A repo whose read fails keeps its rows as last read, so its lines stand, and so does every repo the pass did not name while it could not read one.
  This covers a PR the user queued by hand, which no `swarm.sh merge` watches.
- `stuck: <slug> <PR URL> (<findings|conflict> pending <N> min), exit: swarm.sh tell <slug> resume <file>`
  when the story's builder has sat on a pending item for N minutes on the same head. N is 60
  (`SWARM_STUCK_MINUTES` overrides it). The item is either findings told to the builder (an `events.tsv`
  `tell` or `tell:findings` line that went through since the build started), counted from the newest one,
  or a conflict with the base, counted from when a poll first saw it on that head. A push resets both. A
  head whose review passed (`.swarm/reviews/<slug>.md` is a pass on it) has no pending findings, since the PR
  then waits on its merge. A conflict on such a head is still pending. The builder must also be live in
  the poll's herdr list and idle, with no background task in its session launched less than 3 times
  `stall_minutes` ago (a swarm.sh wait counts at any age; a task whose process has ended counts at
  no age) and no test suite running in its
  pane (`make test`, `make check`, `scripts/test.sh` or `go test`). `.swarm/lead/pr-heads` keeps each open PR's head
  and when a poll first saw it. Findings told before then do not count, so a head seen first after a long gap
  in `wait --lead` waits for its next findings. The line names N, never the minutes that passed, so it
  reads the same on every poll and wakes the lead once. When herdr's list or Claude Code's list of sessions
  cannot be read, the PR keeps the `stuck:` line it had in `.swarm/lead/seen`. An `UNKNOWN` mergeable state
  keeps it too, but only on the same head.
  A `SWARM_STUCK_MINUTES` that is not a whole number fails the poll, with a line on stderr that names it.

A line wakes the lead once, and again only after a poll finds it gone and it comes back. Each is an alert: a run that
starts with no `.swarm/lead/seen` prints them on its first read, since nothing else shows them. As the
file is a heads pass's, a line comes up to 5 minutes after its PR changes.
A `conflict:` line no earlier pass read waits for a second pass, on a run's first read too, so it comes up to 10 minutes after the conflict.
A PR whose mergeable state GitHub has not worked out yet keeps the lines it had in `.swarm/lead/seen`. So does each story of a repo
whose read failed. When a repo's read fails on 3 heads passes in a row (`SWARM_LEAD_PRS_WARN_AFTER`),
`wait --lead` prints one `warning: wait --lead could not read the open PRs of ...` line on stderr. The lead
clears it: check `gh auth status` and that gh can see the repo. A repo with no clone or no origin has no
PR to list.

**A stacked story whose parent merged with no builder to restack it wakes the lead too.**
When reconcile sees a parent's PR merged, it restacks each story stacked on it ([reference-building.md § Building](reference-building.md#building), Stacked builds).
A child whose builder is open is told to merge the base in.
A child with no builder open, or whose builder could not be told (a tell refused or replaced, or a base reconcile could not read), gets a line instead:

- `restack: <slug> <PR URL> (parent <p> merged), exit: start a builder in <slug>'s worktree to merge the base in and push, as its Stacked line in swarm.sh status says`

The lead runs the exit, or hands it to the child's conductor.
The builder's brief is the one the conductor's Stacked rule gives for a `(no builder)` line.
The line reads `.swarm/restack/<slug>` and the last heads pass's `.swarm/lead/prs`, so a poll makes no gh call.
It goes for good once a heads pass made after the merge reads the child's PR on a new head.
An older pass's head says nothing about a push since the merge, so it keeps the line.
The record goes once the story is off the board or done.
A PR the heads pass did not list keeps its line.

**A red base wakes the lead too, whoever merged into it.** The same heads pass reads the base of the
project's repo and of each repo the board's stories name, picked as a build picks it: the first
`base_branches` entry GitHub has, else the repo's default branch, asked once a run. It also reads the base
of each red main still logged in events.tsv. For each base it reads the head commit (cut off after 30
seconds) and that commit's CI (cut off after 60 seconds), and writes what it found to `.swarm/lead/bases`.
The CI is green when every check run and commit status passed, with at least one of either: a base may post
only statuses.
A failed or cancelled check that a newer run of the same workflow replaced does not count ([reference-merging.md § Merging](reference-merging.md#merging)).
A Dependabot update's check does not count either, by the rule that section gives.
For a red head the pass also reads the checks the base requires, and adds a `closed` line to that file when one of them is red or they cannot be read: that line holds back the base's `unmerged:` lines (above).
A head read green or pending has no `closed` line, and a read of the head or its CI that fails keeps the last pass's.
A head whose CI is pending, has no check run or status yet or could not be read is read again on
the next pass, and so is a red one. A green head is read again for 2 hours, so a rerun that fails on the
same commit still counts. After that it is read again only once the base moves, unless a rerun was seen
under way: that is read until it concludes, however long the head has stood. A read that fails keeps
what the last pass found, even once the base has moved on to a head whose CI it could not read. So does a
repo gh could not name, a base it could not tell (nothing reads the branch it had, which may be the base no
longer), and a rerun under way on a red head. A repo with no clone or no origin cannot be read by any pass, so
its lines go, as its PRs' lines do. Each poll then prints, with no gh call:

- `main-red: <short sha> <owner/repo> <base> (<red checks>), exit: <exit>`, one line per red base: the red
  main logged there (`main-red` in events.tsv, by `swarm.sh merge` or by the run below) that no `main-green`
  has cleared, else the head the last pass read red there. The checks are the red ones alone, cut to 300 characters. A head
  read red again keeps its line as first read, so a check that finishes later does not wake the lead a
  second time. The exit follows the base's fix-main story:
  - `fix-main-<short sha> waits on the lead: handle its held: or escalated: line` when it is held or
    escalated.
  - `wait for fix-main-<short sha>, whose build has started, to merge` once its build has begun, or it is
    in review.
  - `build fix-main-<short sha>, which next names first` while `next` would name it: ready, one an agent
    builds, and no build begun. When two such stories stand, `next` names the newest red's first, and each
    other's exit is `build fix-main-<short sha>, which next names after fix-main-<that one's short sha>`.
  - `fix-main-<short sha> is not one next builds: check its status and kind` for any other story.
  - `wait for fix-main-<short sha>, which a fix-main run is writing and next then names first` when there
    is none yet and the run below is writing it or waits to start. The line changes, and wakes the lead
    again, once the story is there.
  - `read .swarm/lead/fix-main-<short sha>.log, as no run wrote fix-main-<short sha>, then fix <base> by
    hand` once 2 runs failed. This is the lead's check: the log says why each run failed.
    It is the lead's check too once no run has been running for 10 minutes since the head first read red or its last run started, as when a `swarm.sh merge` holds every start back (below); the log may then not be there.
  - `fix <base> by hand, as no fix-main story covers it yet` when there is none and no run writes one: the
    red's story has left the board, or the head is red only on checks the base does not require (below).

  A fix's merge takes the red's story off the board before the base's new head has finished its checks.
  So a logged red with no story on the board gives way to a newer head of its base:
  - While that head's CI is pending, there is no `main-red:` line.
  - If its CI fails, that head gets its own `main-red:` line.
  - If its CI passes, the red clears (below).
  - Once that head has been pending for 2 hours, the red's own line comes back, since a head that never gets a check run stays pending.

**A red base head gets its fix-main story from a run of its own.** On each poll, for each base head the last
pass read red that no `main-red` covers (none logged, or one a `main-green` has cleared), `wait --lead` starts
`swarm.sh _fix-main <repo> <base> <sha>`. `<repo>` is the board's name for the repo, `.` for the project's
own. The run is detached in a session of its own and pinned to the project, so it goes on after `wait --lead`
returns or a new run stops it. Its output goes to `.swarm/lead/fix-main-<short sha>.log`. It reads the base's
head again (cut off after 30 seconds), then that commit's CI (cut off after 60 seconds) for the red checks
and their URLs. Then it writes the story as `swarm.sh merge` does (§ Merging), with its log reads cut off
after 60 seconds, and logs `main-red`. The story says no `swarm.sh merge` wrote a fix for the red, and names
no merged story. When the base has moved off that commit since the pass, or its CI now reads green or
pending, the pass's read is out of date: the run writes nothing, and its log's last line starts `stale:`.
Such a run does not count as a failed one. No run starts for that head again until the next heads pass has
read the base. A head red only on checks the base does not require gets no story either: before it writes,
the run asks `ci_gate fixed` whether the head is its own red's fix, as the next pass's clear would, and when
it is, the log's last line starts `not required:`. That run does not count as failed, and no run starts for
that head again. When none of the red checks is one the base requires, and a required check is still
running, whether the red is one the base requires is not known: that run writes nothing either, and ends
`stale:` as above. When a required check has no run yet, the run ends `absent:`, naming it. That run counts,
and the next starts only after the next heads pass, so a required check that never reports on the base ends,
after 2 runs, in the lead's check, never in an endless wait.

A head red only on checks that were cancelled or timed out gets one rerun before it gets a story, as the runner may be at fault and not the code:

- The run reruns them when every red check is `(cancelled)` or `(timed_out)` in a GitHub Actions run of that repo, and each such run is on its first attempt.
- It reruns each run's failed jobs (`gh run rerun <id> --failed`), writes no story, and its log's last line is `rerun: <run URLs>; no fix-main story written`.
- Such a run does not count as failed, and the next starts only after the next heads pass.
- While the rerun goes, the head's `main-red:` line keeps its `wait for` exit.
- A rerun that goes green clears the line with no story.
- A head still red after its rerun gets its story, and so does one whose run was already at attempt 2 or later, whose attempt gh could not read, or whose rerun GitHub refused.
- A `note:` line first among that story's CI output says which.
- A head with any check that failed outright gets its story at once, with no rerun.

No run starts while one for that head is running, or while `ps` shows a `swarm.sh merge` of
a PR in that repo. `ps` shows neither the merge's base nor its project, so any such merge holds the run back,
since the merge's own fix may log the red. Any other run that ends with no `main-red` logged has failed, and
the next poll starts another. One still running after 10 minutes is stopped, and counts as failed. For each
run it stops or counts as failed, `wait --lead` adds a line to the log, since a killed run writes nothing of
its own there. After 2 failed runs no more start. A repo `wait --lead` cannot name (no story names it, or gh
failed) gets no run, and its line stays as it was, so a gh failure wakes no one; a later pass that names it
starts one.
What each head's runs did is in `.swarm/lead/fixes`.
The poll's one `ps` read for these runs is cut off after 10 seconds, and one cut off or failed leaves each head's row as it was and starts or stops no run.

When a base with a logged red main reads green, or red only on checks the base does not require, the pass
clears it as reconcile does (§ Merging): once that head shows the red fixed (`ci_gate fixed`, which judges
the required checks alone once each has a run), it logs `main-green` and retires the red's fix-main story
if nobody has started it, and the line goes on that poll. With such an optional check still red, that poll
prints the head's own `main-red:` line for it, with the by-hand exit, since no story covers it. A red the pass found itself goes once the base's head reads
green, or moves to a head whose CI is read. The line is an alert: a run that starts with no `.swarm/lead/seen` prints it on its first
read. As the file is a heads pass's, a line comes up to 5 minutes after CI on the base finishes. When a
base's read fails on 3 heads passes in a row (`SWARM_LEAD_PRS_WARN_AFTER`, the same count as the open PRs'),
`wait --lead` prints one `warning: wait --lead could not read CI on <base> of <owner/repo> ...` line on
stderr, or `could not tell the base of <owner/repo>` when it could not pick the base. The lead clears it:
check `gh auth status`, that gh can see the repo, and `base_branches`.

**The poll loops slow down as GitHub's REST budget runs low.**
Between 2026-12-04 21:41 and 2026-12-05 10:32 UTC the swarm spent all 5,000 of its hourly REST calls four times.
Each time, `watch`, `wait-pr` and `wait --lead` polled at full speed until the budget hit 0, then every gh call failed until the reset, and merges stopped partway.
So the gh shim takes the REST budget from each conditional read's reply (`X-RateLimit-Remaining`, `X-RateLimit-Limit` and `X-RateLimit-Reset`) and writes it to `.swarm/gh-rate`, as its first line: `<remaining> <limit> <reset, in epoch seconds>`.
It does the same with each read it makes by REST under `gh_api` ([§ Settings](reference-models.md#settings)).
`watch`'s reads and `wait-pr`'s CI reads are those conditional reads ([§ Flow and features](reference-logs.md#flow-and-features)).
Before each pause, `watch`, `wait-pr` and `wait --lead` read that line.
`wait --lead`'s own reads are not conditional, but for its list of open PRs by REST, so it goes by the line the other two leave: run alone, it keeps its normal interval once that line's reset has passed.
Under 20% of the limit left, they pause twice their interval.
Under 10%, they pause four times their interval.
Under 2%, when the next read cannot go by GraphQL instead, they wait until 5 seconds past the reset, and say so once on stderr: `swarm: <loop>: waiting for GitHub's API budget until <UTC time>, when it resets (<remaining> of <limit> REST calls left)`.
A missing file, one that cannot be read, and one whose reset time has passed mean the normal interval.
`wait-pr` treats that wait like its wait for a spent budget: the default deadline and the no-check grace move by it.
With `--timeout`, a longer pause is cut to end two seconds before the deadline, as its queued back-off is, so it still reads once more there.
`wait --lead` never sleeps past its timeout.
Merges and one-off reads are never slowed, and neither is merge's own wait for CI.
`watch` and `wait-pr` start on GraphQL and change to REST as `gh_api` says ([§ Commands](reference-merging.md#commands)), and each GraphQL reply's `rateLimit` goes to `.swarm/gh-rate` as its second line: `graphql <remaining> <limit> <reset, in epoch seconds>`.
`merge`'s read of its head's checks writes that line too ([§ Merging](reference-merging.md#merging)).
Each writer keeps the other's line.
After a poll that read by GraphQL, the pause goes by GraphQL's line, with the same thresholds, so a spent REST budget does not slow it.
Under 2% of GraphQL's limit, the next polls read by REST, and REST's line sets their pauses.
With `gh_api = rest`, polls read by REST, and by GraphQL while REST is under 2% of its limit.
With `gh_api = auto`, the default, they read by the budget with more room ([reference-models.md § Settings](reference-models.md#settings)).
Under `rest` and `auto` the pause goes by the budget the next poll spends, so neither sleeps until REST's reset while GraphQL has room.
When GitHub refuses one of `wait-pr`'s REST reads for a spent budget, its next poll comes after the retry pause and reads by GraphQL, if GraphQL has room.
A poll that read by both, such as a watch over repos read each way, takes the slower of the two pauses.
When both are nearly spent and GraphQL's resets first, the wait ends at GraphQL's reset: `swarm: <loop>: waiting for GitHub's API budget until <UTC time>, when GraphQL's resets (<remaining> of <limit> REST calls and <remaining> of <limit> GraphQL points left)`.
`wait --lead` goes by REST's line while that has 2% or more left, and by GraphQL's once it has not.
So it sleeps until a reset only when both are nearly spent, and then until the sooner one.
A GraphQL budget with no line in the file counts as full.
While `.swarm/gh-graphql-spent` names a time still ahead, and no more than 61 minutes, GraphQL counts as spent until then, whatever its line says.
With the two loops polling by GraphQL, fewer reads write REST's line, so it is more often past its reset, and then `wait --lead` keeps its normal interval.

**A usage estimate past `usage_warn_percent` wakes the lead once a week.** With the key set, each poll
reads the session logs at most once every 10 minutes (`SWARM_USAGE_EVERY`, 600 seconds). The first time
the estimate of the week's share, or of Fable's own limit, reaches the key, the poll prints `usage: estimate
<N>% of the week from <YYYY-MM-DD> and <M>% of Fable's own limit, at or past usage_warn_percent <P> (...; /usage is the truth),
exit: check /usage, as nothing stops on this`. Once the line has printed, it writes the time of that estimate to
`.swarm/lead/usage-warned`, and no poll reads the logs again while that time is in the current usage week,
even when a reading added or changed later moves the week's edges. It is an estimate and a warning, never a gate. A read that fails or takes
over 60 seconds prints a warning on stderr and no line. How the estimate is made, and how to calibrate
it, is in reference-models.md § Settings.

**A brief left in an idle agent's input box is submitted once.** herdr types a long brief into the
pane as a collapsed paste (`[Pasted text #1 +40 lines]`), and an agent can sit idle with it still in
its input box. On each read, `wait --lead` takes the agents this project opened that the read's one
herdr list shows idle. For each one it finds the newest `events.tsv` line that gave the agent a
prompt. That is `story`, `escalate` (a ladder step-up), `step-up`, `restart` or a `tell` of any kind
but `note` for the builder, `review-agent` for `review-<slug>`, `conduct` for a conductor, and `agent` for an
agent started by name. The line must end `ok`, or in the delivery's error after herdr sent the
prompt or may have (`herdr sent it the brief`, `may or may not have the brief`, `herdr's reply to
the brief could not be read`), which is how a brief that was never taken up ends. A tell that failed before sending
delivered nothing, and the line before it counts. A start that failed before sending leaves its
agent alone: it may have opened the pane and recorded a new session with no turn in it, so its box
holds no older brief. A note (`tell:note`) goes to a conductor's inbox, and the prompt that wakes
the conductor is one line, never a collapsed paste. If that line is new, it reads the agent's pane
once. The read and the Enter each get 10 seconds, and no read starts 20 seconds into the pass (the
rest wait for the next read), so a hung herdr cannot hold up the items the read found for the lead.
It sends the pane Enter (`herdr pane send-keys <pane> Enter`) and logs `resend <agent>` when the
input box holds the paste and no turn has started since the brief went out. A turn start is a prompt
in the agent's Claude session log (not a tool result or a `/goal`). An agent with no Claude session
on record, or no log of it, is left alone: Claude Code writes the log before the first prompt, so a
missing one says nothing. Its pane is read again on the next read. A start opens its own session, so
any turn start in it counts. The line is written only when its command returns, so for a tell any
turn start later than seven times `PROMPT_TIMEOUT_MS` (7 minutes) before the line counts. A tell
sends nothing to a working agent (it queues the tell). Each of a delivery's two tries can wait two `PROMPT_TIMEOUT_MS`, and
with `goal` on the findings' `/goal` can wait two more. So a tell sent within 7 minutes of a turn
start is left alone: the log cannot tell that turn from one the tell started. An agent that took the
brief has had a turn, so a later, unrelated paste is left alone. A paste in a prompt already
submitted above the box does not count either. Each line it is done with goes in
`.swarm/lead/resend`, and the pane is not read again until a newer line comes, except once after
an Enter (the `.unsent` marker, below). Before the Enter the
line goes in marked `pending`, which does not count as done, and a line it cannot write gets no
Enter. A run stopped before its Enter is tried again by the next read, which reads the box first, so
a brief that did go is not sent twice. A failed read, a check that fails unexpectedly, or an Enter
herdr could not send (its line stays `pending`), notes nothing, so the next read tries again; the
failed Enter is logged as the `resend` line's outcome. A working agent's pane is never read. Nor is
the pane of an agent that a `swarm.sh` command is still delivering to: a `story`, `tell`,
`review-agent`, `conduct`, `step-up` or `agent` naming it, and for a conductor any `next` or
`merge`, which start conductors. That command's new line is not written yet, and an Enter could
submit the brief it is sending. The process list is read again just before an Enter, and the Enter
waits for the next read if `events.tsv` gained a line while the pane was read, since that line may
be a newer delivery. While an upgrade runs, which restarts agents, no pane is read at all. It never
resends through `tell`, which would log a second `tell:findings` line and count a review round
twice. The resend prints nothing and wakes no one. The stall rule skips `resend` lines. A brief
still in the box on the read after the Enter wakes the lead through an `.unsent` marker (below).
Each read of the process list is cut off after 10 seconds, and one cut off reads no pane that poll, as a failed read does.

**An agent stuck where no agent can help wakes the lead too.** `wait --lead` prints
`prompt: <agent> (<kind>), exit: <exit>` for an agent this project opened that its one herdr list
shows blocked, idle or done, and whose pane shows it stuck. A working agent's pane is never read. These
are skipped: a retired agent (`<name>-done`), a co-writer that talks with you in its own pane (an
`agents.tsv` role of `hld` or `epic`), and an agent a `swarm.sh` command is delivering a prompt to, as
the resend skips it. The check uses the process list the resend read in the same poll, and reads its
own only when the resend read none. While `swarm.sh upgrade` runs, no pane is read, as for the resend.

The check runs after the resend and shares its budget: 10 seconds a read, and none started 20 seconds
into the poll's reads. A pane the resend read in that poll is not read again, and one it failed to read
waits for the next poll. `.swarm/lead/stuck` keeps, for each agent, its herdr status, the time of
the newest entry of its own work in its Claude session log (an assistant message or a tool result),
what its pane showed and when it was last read. A write to the log that is not the agent's work, such
as a resume prompt, a compaction or Claude Code's own API error entry, leaves that time as it was. So
does work in its Task subagents' logs: a subagent still at work would otherwise make one stop new on
every poll. A pane last found clear is read again when the status or the work time has changed, or after 5 minutes
(`promptRecheck` in `internal/leadprompt/prompt.go`), since manual mode turned on or a dialog opened at an idle box changes neither. A pane
last found stuck is read every poll, since you can clear it without a turn. Agents are read oldest read
first, so slow reads that use up one poll's budget leave the rest first in line for the next. Each
poll's first read of its own goes even past the budget, so a loaded machine still reads one a poll.

The kinds and their exits:

- `prompt`: a permission prompt, a menu or a dialog waits on an answer, with no command running
  under it. Exit: `the user answers it in pane <pane>`. Claude Code's usage-limit dialog is not one:
  `wait` answers it.
  `.swarm/lead/stuck` also keeps when the stop was first found on the prompt.
  Once it has waited `question_minutes` (default 60), the line comes again with its wait: `prompt: <agent> (prompt) waiting <N> min, exit: <exit>`.
  N counts whole periods of `question_minutes`, so the line changes, and prints again, once each period.
  A stop that has waited less gets its line once, with no wait in it.
  `swarm.sh status` lists each such agent first under Waiting on you, as `question: <agent> waiting <N> min, exit: <exit>`, with N in whole minutes and the exit its last `prompt:` line named.
  It lists one only while herdr still shows it blocked, idle or done in that pane, and its session log shows no work since `wait --lead` last read it.
- `login`: the turn ended on "Please run /login". Exit: `the user runs /login, then swarm.sh tell
  <agent> resume <file>`.
  On Bedrock or Foundry (`CLAUDE_CODE_USE_BEDROCK` or `CLAUDE_CODE_USE_FOUNDRY` is 1 or true in the session that runs `wait --lead`), /login renews nothing, and a resumed agent keeps its dead token.
  The exit there starts a new agent where a command can, and the new agent takes the lead's live token.
  For a ready story's builder the exit is `herdr pane close <pane> then swarm.sh restart <slug>, or swarm.sh hold <slug> <reason>`, as a `no-agent:` line would name it.
  For a builder whose story is not ready it is `tell the user: no login command renews a <Bedrock or Foundry> token, and no command starts a fresh session for a builder whose story is not ready`, since `swarm.sh restart` refuses that story.
  For any other agent it is `start <agent> again by the restart rule in commands/swarm.md, which closes its pane first`.
  `swarm.sh status` lists each such agent under Waiting on you, as `login: <agent>, its login expired, exit: <exit>, waiting <age>, pane <pane>`, with the same exit.
- `api-error`: the turn ended on Claude Code's `API Error:` (or `API Error (<model>):`) line, a model
  error among them. It comes only while no
  `swarm.sh wait` naming the agent runs, since a running `wait` resumes it and ends once it gives
  up. A running `wait` never resumes a model error: it ends at once on `stuck: model error`. While
  the wait runs, `.swarm/lead/stuck` keeps the work time from before it, so when the wait ends the
  same API error wakes the lead again only if the agent did new work in between. Exit:
  `herdr agent read <agent>, then tell the user what it shows`.
- `sleep`: the turn ended on Claude Code's `API Error: Your computer went to sleep mid-response`, which it prints when the machine the swarm runs on sleeps mid-turn.
  `wait --lead` resumes the agent itself, with `swarm.sh tell <agent> resume <file>` run in the background.
  The file, `.swarm/lead/resume/<agent>.md`, says the machine slept and asks the agent to check again the state it was acting on before it repeats any step.
  The tell logs its own `tell:resume` line.
  Exit: `none, wait --lead resumed it (swarm.sh tell <agent> resume <file>)`.
  The exit is `swarm.sh tell <agent> resume <file>, which wait --lead could not start` when no resume started.
  That happens when the file cannot be written, when another poll holds `.swarm/lead/resume/<agent>.lock` while it starts one, or when the tell for an earlier stop still runs.
  It resumes once per stop: the next poll of the same stop, with no new turn, sends nothing.
  Neither does a poll that overlaps the one that resumed it, while a new `wait --lead` takes over, when it reads the same pane and turn as the one the resume was sent on.
  If the tell ends without sending the resume or queueing it, the next poll of that stop wakes the lead with `swarm.sh tell <agent> resume <file>, since wait --lead's resume did not go (<the tell's output file>)`.
  If it failed after herdr may have sent it, the exit is `herdr agent read <agent>, then swarm.sh tell <agent> resume <file> only if it is still on the sleep stop, since wait --lead's resume may have reached it (<the tell's output file>)`.
  A sleep stop after the agent moved on, or after a turn, is a new stop and gets one more resume.
  So is one in a new pane, and one whose turn, from its last prompt to the error, differs from the one resumed, as when the resumed turn hit the sleep error again before it did any work of its own.
  Text in the input box or the footer, and lines that scroll off above that prompt, do not count.
  When the prompt is missing from either read, the error line decides, as it does for the stops `wait` logs.
  Such a new stop wakes the lead with its line again, as any new stop does.
  Each resume's text ends with its time, so two resumed turns never read the same.
  Like `api-error`, it comes only while no `swarm.sh wait` naming the agent runs, since that wait resumes it as an API error.
- `outage`: the turn ended on an `API Error:` line for a network error, such as `ENOTFOUND`, `ECONNRESET`, `ETIMEDOUT`, `Can't reach the API server` or `Request timed out`, and the network answers.
  `wait --lead` checks the network by connecting to the agents' API host, once a poll and only when a pane shows such a stop.
  The host comes from `ANTHROPIC_BASE_URL`, then Bedrock's, Vertex's or Foundry's settings, else `api.anthropic.com`.
  With `HTTPS_PROXY` set, and `NO_PROXY` not naming that host, it connects to the proxy instead.
  While the network does not answer, the same stop reads `api-error`, since a resume then would end on the same error.
  `wait --lead` resumes an `outage` stop as it does a `sleep` stop: once per stop, with the same exits.
  Its file says the last turn ended on a network error.
- `manual`: the footer under the input box says manual mode. Exit, for a ready story's builder:
  `herdr pane close <pane> then` the restart or hold a `no-agent:` line names (restart refuses a
  builder herdr still lists). For any other agent: `the user turns manual mode off in pane <pane>`.
  For a ready story's builder, the line also writes `.swarm/lead/manual/<agent>`, which holds the
  builder's session.
  A restart of a marked builder starts a fresh session, because a resumed session comes back in
  manual mode.
  A later read that finds the pane out of manual mode drops the mark, and so does the restart.
  A permission prompt with that footer under it (a builder in manual mode is nearly always on one)
  is `manual` for a ready story's builder, whose restart clears both. For any other agent it is a
  `prompt` whose exit adds `, and turns manual mode off there`.

The line wakes the lead once per stop. It stays in `.swarm/lead/seen` while the agent is stuck. A
skipped agent, a pane read that fails, and a herdr list, list parse or `ps` that fails all keep the
last poll's line, so a missed read neither drops it nor wakes the lead again. A new stop wakes the lead
even when its line reads the same: one found after the agent moved on, after a turn (new work in its
session log), or in a pane the agent came back in. Manual mode is a state, not a stop, so a builder in it
answering prompt after prompt wakes the lead once, and its line stays while it works between them. A
pane the resend sent Enter to in a poll is left for the next poll to read.

**A started story with no agent wakes the lead too.** `wait --lead` also prints
`no-agent: <slug>, exit: <exit>` for a story whose build started and that nothing works on. It
counts a story only when all of these hold:

- It is ready, or in review under `merge = agent`. A story waiting on the user is left out:
  awaiting their merge under `merge = human`, `costs: money` (with `merge_costs` off) or `kept:`, green or not. A story in
  review under a `merge` grant counts until an ok close ends its builder's newest start, as the
  handover's close does; after that it gets only the `no-review:` line (below).
- It is of a kind an agent builds. That rules out `kind: lead`, and so every held or escalated
  story. A blocked story is never counted.
- It has a build record: an ok builder start that no close ended or, for a story with any start
  line, its worktree or `story/<slug>` branch.
- No `swarm.sh upgrade` runs in this project for its epic, its backlog or every agent: an upgrade
  stops agents and starts them again. Its ok events line counts as a start, except for a story
  reconcile reopened: an upgrade restarts only running agents, so that story stays left out.
- herdr lists no pane this project opened under its builder's name or `review-<slug>`. No
  `swarm.sh wait-pr` or `swarm.sh merge` runs on its PR.
- No tell is pending. While a `tell`, `story`, `agent`, `review-agent`, `step-up` or `restart` command runs for
  the slug, its answer is still on the way: each writes its own events.tsv line when it exits.
- A ready story has no `.swarm/briefs/<slug>.step-up` marker. A failed step-up has a line of its own
  (below).

Something must explain why no agent is there: an ok close of the builder or the review agent, or a
failed start, with no later start, ok tell or hold. A story reconcile reopened (its PR closed
unmerged) is left out until a new start: `unblock --startable` already names it for the lead, from
the reopen being its last events line, which a line written here would hide. When a pane went with
no such event, the poll that first sees it writes a `no-agent <slug>` events.tsv line and stays
silent, and the next poll wakes the lead. The exit for a ready story is
`swarm.sh restart <slug>, or swarm.sh hold <slug> <reason>`. Restart brings the builder back in its
worktree, so the next poll is quiet. A story that restart would refuse gets `swarm.sh hold <slug>
<reason>` alone: one held until its parents merge (`held_by:`), one whose worktree is gone and only
its branch is left, or one with no builder in `.swarm/agents.tsv` (its first start failed before the
builder was recorded). A hold answers the alert but starts nothing, so if no agent is
back by the next poll, that poll writes a new `no-agent` line and the alert comes back. For a story in
review the exit is never an unpinned merge. With one PR and a findings file
`.swarm/reviews/<slug>.md` that passes on its 40-hex `head:` line, it is
`swarm.sh merge --head <sha> <PR URL>`, which refuses a head that moved since, unless the move added
only git's own clean merges of the base, or merges of it that leave the PR's own diff as it was ([reference-merging.md § Merging](reference-merging.md#merging),
Held for dropped base lines). With several PRs, or
no passing review, it is `swarm.sh review-agent <slug> <PR URL>` for
each. The lead runs `swarm.sh wait-pr <PR URL>` first and acts on its exit, once per head. On 0 it
compares the head wait-pr printed with the exit's `<sha>`: the same, it merges; different, the PR was
pushed after its review, so it runs `swarm.sh review-agent <slug> <PR URL>` instead: merge refuses
the old pin unless the push added only merges of the base that it takes, and the line, already seen, would
not come back. On 1 (red) it starts a builder in the story's worktree with a brief naming the failing
checks, or lists the story in its report with the reason, since `swarm.sh hold` takes only a ready
story. On 2 it reads why: on a conflict with the base, a builder in the story's worktree merges the
base in and pushes; on a gh error or the timeout, it runs wait-pr once more, and if it ends the same
way, lists the story in its report with the reason. On no check runs, or an expected workflow that
never started (wait-pr names it), it reads the checks once with `gh pr checks <PR URL>`: a builder
fixes a workflow that failed to start, else it runs wait-pr once more, and if that ends the same way,
it lists the story in its report with the reason. A story in review with no PR URL gets the exit
`gh pr list -R <the story's repo's origin> --head story/<slug>, then swarm.sh review-agent <slug> <PR URL>`. The line is quiet
while wait-pr runs and may come back once after it ends.

**A review agent that never started, or started and went, wakes the lead too.** `wait --lead` prints
`no-review: <slug> <PR URL>, exit: swarm.sh review-agent <slug> <PR URL>, or the fallback reviewer`
for a story that passes the `no-agent:` filters on status, kind, `held_for:`, `kept:`, `costs:`,
upgrades and a ready story's step-up marker, that has a build record as `no-agent:` needs it (an ok
builder start no close ended, or its worktree or `story/<slug>` branch), and whose review start is
on record: a `review-agent <slug>` events line since its last ok `story` start or reopen. A build a
close cleared has no PR left to review. It comes whether or not the builder is listed. Under
`merge = human` it also comes for a story in review when the agreed HLD over it grants `merge`. The
lead merges that PR once it is reviewed, so a review agent gone leaves it unreviewed. The grant is
read from the board (the story's epic, its parents and the HLD), with no gh call. Once an ok close
ends its builder's newest start, as the handover's does (the review agent's `swarm.sh review`, then
the conductor's `close` on the note it sends), such a
story gets no `no-agent:` line, and the lead's `merge:` item covers the PR. Until then, a builder
gone with no close still gets its `no-agent:` line: one whose pane died before the handover, or one
started again since to fix a later review's findings. For that one the findings round keeps
`no-review:` quiet, so `no-agent:` is the only alert. One of these must hold:

- Never started: the newest `review-agent <slug>` line is not ok.
- Started and went: that line is ok and `.swarm/reviews/<slug>.head` was written, but no findings
  file passes on that head (as `_review-pass` reads it) and no ok `close review-<slug>` line came
  since the start. A close is an act of the lead's or reconcile's, never a
  review agent's own end.

A refusal that leaves an earlier ok start of this build running, with no close since, changes nothing: `review-<slug>`
still reviewing, or its name still held. That review's own end decides. With no such start, the
name is held by something else (another project's agent, say), and the refusal counts as a failed
start.

It stays quiet while a round is under way:

- herdr lists `review-<slug>` in a pane this project opened;
- a findings round came after the newest review start in events.tsv, so the builder is fixing what
  it was told. A findings round is a findings tell that is ok or that herdr sent, or a findings
  step-up (`escalate ... ok (findings-N: ...)`), as the review round count reads them. An ok
  `review-agent:next` line (`review-agent --next`, the review agent's next round in its own session)
  counts as a start, so once it runs the review agent owns the PR again. A failed one started no
  round and changes nothing;
- that start was refused because the builder is still at work (its worktree not at the PR's head,
  or with uncommitted changes), and a findings round is on record;
- a process answers for the story, as for `no-agent:`: a `tell`, `story`, `agent`, `review-agent`,
  `step-up` or `restart` naming it, or a `swarm.sh wait-pr` or `swarm.sh merge` on its PR, on
  `prs:` or on the PR its review brief names.

The PR comes first from a failed start's message, unless that message refused it as not a PR URL.
It counts only when `prs:` is empty or holds it. Next comes the first line of
`.swarm/briefs/review-<slug>.md`, but only when the newest start wrote that brief: an ok start, or
one that failed after it (did not start, a start that was unclear, a brief taken before an expired
login, or a failed `mktemp`). A preflight that fails before the brief is written leaves an earlier
attempt's brief, which may be for another PR. Last comes `prs:` when it holds one URL. With no PR,
the line is
`no-review: <slug>, exit: gh pr list -R <the story's repo's origin> --head story/<slug>, then swarm.sh review-agent <slug> <PR URL>, or the fallback reviewer`.

**A green PR that waits with no review wakes the lead too, whether or not a review agent ever started.**
The review case above needs a review start on record, so a PR whose conductor never started a review agent, or whose head moved after a review that passed and closed, got no line from it.
`wait --lead` prints `no-review: <slug> <PR URL> green with no review on <sha7>, exit: swarm.sh review-agent <slug> <PR URL>, or tell its conductor to start it` for a story that passes the `no-agent:` filters on status, kind, `held_for:`, `kept:` and upgrades, when all of these hold:

- the last heads pass (`.swarm/lead/prs`) read its open PR as mergeable and green, draft or not, and the story is not `kept:`;
- a poll first saw that head (`.swarm/lead/pr-heads`), and the PR opened, `queue_minutes` or more ago;
- herdr lists no `review-<slug>` in a pane this project opened;
- no review is on that head: neither the findings file `.swarm/reviews/<slug>.md` nor the round file `.swarm/reviews/<slug>.round.md` beside it is a finished review of it (its `head:` line, a line that starts `## Findings` and no `head moved:` line), and `_review-pass` does not pass it;
- no findings tell reached the builder since a poll first saw that head (a `tell:findings` or `tell` events line that is ok or that herdr sent, as the `stuck:` line reads them);
- no process answers for the story on that PR, as for `no-agent:`.

A story in review under `merge = human` with no `merge` grant counts too, unless an upgrade covers it: a review that passed handed it to the user, and a newer head may have none.
A round with findings on the head, or a findings tell since it was first seen, leaves the builder a push to make, and the `stuck:` line watches that.
A review that stopped before its findings names the head but reviewed nothing, so the line still comes.
A `wait --lead` that stopped polling leaves `.swarm/lead/prs` behind, so a list written more than 15 minutes ago gives no line.
A story that has a `no-agent:` line this poll gets no green line.
A story with both lines due gets the green one in place of the review case's, which names no head.
When the review case's says this poll started its review agent again (`(started N of 3)`), or that a try was cut off mid-start, that line stands alone instead: the review agent may be up.
The line names the head, so a new head that waits too wakes the lead again.
It makes no gh read: a head no poll has seen yet has no age, and waits for the next poll.
`status` lists it under No agent, as it lists the review case.
`next` prints it after its `queued:` lines, unless a `queued:` line names the same story and head.

`next`'s own `queued: <repo> #<n> <branch> green <m>m with no review on <sha7> (<conductor>)` line comes for each running conductor with no report, idle or working, for an open, mergeable PR its watch covers that has been green by `ci_gate` for `queue_minutes` with no review on its head and was not sent to it before ([reference-building.md](reference-building.md#building)).
A read of them that the deadline cuts gives a `not checked:` line in their place, and a cut of the whole read is named `queued: lines` on the skipped line.

**`wait --lead` starts a review agent again when its start was cut short.** `review-agent` makes up
to 3 starts itself, and logs each try as it begins, before the brief goes out, as
`review-agent:try <slug> (try N of 3) started`. A command cut off partway, by a conductor's tool
timeout for example, leaves tries unused. For a story that gets a `no-review:` line, the poll reads
its `review-agent`, `review-agent:try` and `review-agent:restart` lines since its newest ok `story`
start or reopen, or its newest ok `review-agent` start. The tries spent are the highest try number
on record. It starts the next try when all of these hold:

- the newest outcome is a start that ran nothing (a `review-agent` line ending `(try N of 3)`) or one
  of the poll's own restarts, and a trailing `interrupted` line changes nothing;
- fewer than 3 tries are spent;
- the PR is known. The poll takes it from the brief, which the cut-off command wrote, ahead of
  `prs:`, which may still name an older PR. With no brief it uses the sources above.

It first logs `review-agent:restart <slug> started (try N of 3)`, then runs
`swarm.sh review-agent <slug> <PR URL>` detached, starting at that try, with its output in
`.swarm/lead/review-<slug>.restart`. Two polls overlap only while a new `wait --lead` takes over.
Then the lock `.swarm/lead/review-<slug>.restart.lock` lets one of them start it, and the restart's
pid, in `.swarm/lead/review-<slug>.restart.pid`, keeps the other from starting the next try while it
runs. A poll killed while it holds that lock leaves it behind, and the story's line then comes with no
restart until you remove it. The line reads
`no-review: <slug> <PR URL> (started N of 3), exit: swarm.sh review-agent <slug> <PR URL>, or the fallback reviewer`.
While that command runs, the next poll is quiet, as for any `review-agent` naming the story. A
restart killed before its command logs a line still spends its try, so the poll stops at 3 starts in
all.

A try that began and has no outcome, because its command was interrupted or killed mid-start, may
have sent the brief. The poll never starts it again, and the line names the check:
`no-review: <slug> <PR URL> (try N of 3 was cut off mid-start and may have sent the brief), exit: check that no pane holds review-<slug> (swarm.sh status, then swarm.sh tidy for an empty one), then swarm.sh review-agent <slug> <PR URL>, or the fallback reviewer`.
Any other case prints the line as above. `next` and `status` print the same lines but start
nothing: where the poll would start the next try, they print the line with no `(started N of 3)`.

A story whose `no-agent:` line printed in the same poll gets no `no-review:` line, because that
line's exit comes first. In review it already names `swarm.sh review-agent`. For a ready story the
restart brings the builder back, and the next poll prints `no-review:`. The exit starts `review-<slug>`, so the next poll
is quiet. When no review agent can start, the exit's `or the fallback reviewer` means the lead
reviews the PR itself with `swarm.sh codex-review`, run from the story's worktree (codex-review
reviews the directory it runs in) with `SWARM_STORY=<slug>`: codex, or at codex's usage or rate limit, an unreachable codex or a timeout the
model `fallback_reviewer` names. The lead runs it only while the worktree is at the PR's head with
nothing uncommitted, as `review-agent` checks; otherwise the builder is still at work.
With `codex = off`, that run prints `codex skipped: off` and reviews nothing, so the lead triages the PR's review bot comments in its place, from both comment stores, as a review agent does (reference-building.md § Building).
Its findings
go to the builder with `swarm.sh tell <slug> findings <file>`, which is a round under way, so the
line goes quiet. A clean run clears nothing: the line stays in `status` until a
review agent starts on the PR, findings go to the builder, or the PR merges and the story leaves the
board. The line reads the same herdr list, events.tsv and `ps` as `no-agent:`, with one more read of
events.tsv for the stories with a build record, one more for each story that gets the line, and no gh
call.
With no PR known, it runs `git remote get-url` on the story's repo for the exit.

Each poll reads `herdr agent list` once, killed after `SWARM_LEAD_LIST_WAIT` seconds (default 30): a
hung herdr counts as a failed list, and the other lines still wake the lead. Front matter and
events.tsv are read every poll; git only for a story with a start line and no current builder; herdr's
JSON and `ps` once, whenever a story with a build record or a ready story with a step-up marker is
left after those reads, before the listing is checked. No gh call is made for these lines. Outside
herdr, or when herdr's list or `ps` fails, it prints none. A run with no `.swarm/lead/seen` yet prints
these lines on its first read, and every other line except `held:`, `escalated:`, `kept:`, `merge:` and
`idle:` lines, `tell undelivered:` and `tell goal failed:` lines (§ A tell to a busy agent is queued)
included. Other commands already show those five, so the first read notes them without printing them.

**A review agent's stop note wakes the lead too.** A review agent that stops
writes its note to `.swarm/reviews/<slug>.stop.md` and tells it to the story's conductor (§ Building).
`wait --lead` prints
`stopped: <slug> (<the note>), exit: act on its why as <conductor>'s review rule says, or start a conductor for the story and send it the note with swarm.sh tell <conductor> note <file>`
for each such file whose story is on the board and `ready` or in `review`, once the note is 120 seconds old
(`SWARM_STOP_GRACE`). The agent writes the note, then tells it a
model turn later, so a younger note may be on its way to its conductor.
A tell that reached a conductor leaves `.swarm/reviews/<slug>.stop.told` naming it, and the line comes all the same, since a conductor that got the note can still sit on it.
The tell does not change the line's text, so a tell after the line neither hides it nor wakes the lead with it again.
When the marker names a conductor that still runs, the lead reads that conductor's pane once and leaves the note to it if it is acting on it; otherwise the lead acts on the note as for an untold one.
A story in
review whose PR waits on the user's merge gets no line: under `merge = human` with no `merge` grant,
one that costs money (with `merge_costs` off), or one whose merge `held:` it for the user. An `unconfirmed` merge, or one to
check by hand, goes to the lead, so its note does get a line.
So under `merge = agent` each refused merge of a passed PR reaches the lead within one poll, while its conductor runs.
A refusal the agent sends as a stop note (a head not green twice, a moved head, a base merged in red or conflicting, a PR not marked ready) gives its `stopped:` line on the first poll past the grace.
A `held:` one (money, a protected path, a protected-path check that could not read the files or run, dropped base lines) gives its `merge:` line on the first poll, and `TestMovedLeadQueueLines` in `cmd/swarm/moved_lead_queue_lines_test.go` holds each.
So does one held for a review the repo requires, and `TestMovedMergeGatesReviewRequired` in `cmd/swarm/moved_merge_gates_test.go` holds it.
A refusal that ends `run merge --head <sha> <PR URL> again`, an `unconfirmed` merge, or a base red or timed out after the merge may also give a `note:` line for the same PR, from the conductor's note (below).
The `stopped:` or `merge:` line is the review agent's account and the `note:` line is the conductor's, so the lead acts on the refusal once.
`review-agent` removes the note when it starts a new agent, so the line goes
then; a start that fails with no agent running puts the note back. It reads the same herdr list as
`no-agent:`; a poll whose list failed keeps the `stopped:` lines it saw last.

**A review agent that stopped with nothing written wakes the lead too.**
A review agent can end its turn on a question and write neither its review file nor a stop note.
Its conductor then counts the review as running, and nothing else names it.
A review file older than the agent's brief, which is written as the agent starts, is an earlier round's and counts as none.
`wait --lead` prints `review-idle: <slug> (review-<slug> idle <N> min, no review file), exit: swarm.sh close review-<slug>, then swarm.sh review-agent <slug> <PR URL>` for it once its session shows no own work for the stop grace, the `SWARM_STOP_GRACE` seconds (120 by default) that `stopped:` lines wait.
A review agent that waits on its builder runs a background `swarm.sh wait --stall`, which counts, so one with no background task and nothing written is stuck already.
`swarm.sh stalls` waits `stall_minutes` for the same line.
It takes the line by the rules § `swarm.sh stalls` gives, over the same herdr list as `no-agent:`.
N is the wait in whole minutes, rounded up, so the line reads the same each poll and wakes the lead once.
A poll whose list failed keeps the `review-idle:` lines it saw last.
The line goes once the agent writes its review file or stop note, does work again, or leaves herdr's list.

**Plan swarm lines.** A plan swarm whose agents have all written their output wakes the lead too.
`/plan-epic` opens its agents in a tab recorded as `.swarm/state/scope-<epic>`, and `/plan-hld` in
`plan-<hld>`. The record has a `<pane> <name>` line for each agent still open. Each agent writes
`.swarm/<epic>/<name>.json`, where `<name>` is the record's name less a trailing `-<epic>`
(`survey-<epic>` writes `survey.json`). When every listed agent's file counts, `wait --lead` prints
`planned: <epic> (<names> done), exit: /swarm-dev:plan-epic <epic>`, or
`planned: <hld> (<names> done), exit: /swarm-dev:plan-hld <hld>` for an HLD's plan. A file counts
when it parses as JSON and is newer than its planner's resume reference. For `/plan-epic` that is
the epic file, and for its split critic the plan's board PR worktree. For `/plan-hld` it is
`.swarm/<hld>/base-rev`, or the HLD file on a board outside the repo. A malformed file, or one
from an earlier attempt, does not count, and neither does a `.partial`. There is no `planned:` line while
the plan's board PR worktree exists (`<repo>-wt/_board-scope-<epic>`, or `_board-plan-<hld>`),
from `board-pr start` until `board-pr done`: the plan is then in its board PR, or about to be.
As `/plan-hld` makes its worktree before it starts an agent, an HLD's plan gets this line only
when its worktree is gone. The lead runs the exit, which reuses the outputs and starts the next step.
The next step's agents change the names, so the line comes again when that step ends.

An agent that ended without its output gets a line of its own:
`plan-missing: <epic> <name> ended without its output, exit: /swarm-dev:plan-epic <epic> (it starts that agent again)`,
with the `/swarm-dev:plan-hld <hld>` exit for an HLD's plan. The record alone cannot say which
agents a plan expects: a start that fails closes its pane, you can close one by hand, and the next
start in the tab then drops that pane's line from the record. So `swarm.sh agent` also leaves a start mark,
`.swarm/<epic>/started/<name>`, before it opens the pane. The plan's agents are the record's and
those whose mark is newer than the same resume reference; an older mark is an earlier attempt's.
A plan with marks and no record at all, because its first start failed before a tab opened, is read
too. It can get `plan-missing:` lines but never `planned:`, which needs a record that lists an agent:
the marks stay after a finished plan's tab is closed.
A marked agent gets the line when its file does not count, its mark is older than the longest
a start can take (10 minutes by default: two tries at the pane's shell, two at herdr's start, and
the brief's delivery, which a larger `SWARM_PROMPT_TIMEOUT_MS` makes longer), and the poll's herdr list shows it in no pane of this plan's own
tab records, or shows it idle or done with no background task still running in its session that it
launched less than 3 times `stall_minutes` ago (a swarm.sh wait counts at any age; a task whose
process has ended counts at no age). An agent
of the same name in another plan's pane does not count: plans started before agents were named per
plan share bare names such as `critic`. While any agent's file does not count, there is no `planned:` line. The board PR
worktree does not hold this line back, so an in-repo HLD plan, which runs with its worktree there
from the start, gets it too. A split critic can be named only while that worktree, its reference,
exists. A poll
whose herdr list failed keeps the `plan-missing:` lines it saw last. Both lines read the tab
records, the start marks, the board, `.swarm` files, the poll's herdr list and each idle agent's
session log, and make no gh or herdr call of their own. Both are alerts, so a run's first
read prints them.

An agent that stays in one turn and writes nothing gets a line too:
`plan-stalled: <epic> <name> (output unchanged 60 min, working), exit: herdr pane close <pane>, then /swarm-dev:plan-epic <epic> (it starts that agent again from its .partial)`,
with the `/swarm-dev:plan-hld <hld>` exit for an HLD's plan.
It comes for a marked agent whose file does not count, that the poll's herdr list shows working in a pane of this plan's own tab records, and whose start mark, output file and `.partial` (those that exist) are all 60 minutes old or more.
An agent whose `.partial` changed in that time is not stalled.
The line always says 60 min, so a later poll with nothing written reads the same line and prints nothing new: one line per stall.
A note sent with `swarm.sh tell` queues behind the stalled turn and never arrives, so close the pane the line names, then run the exit, whose resume rule starts the agent again and carries on from its `.partial`.
A poll whose herdr list failed keeps the `plan-stalled:` lines it saw last.
It is an alert, so a run's first read prints it.

**A conductor that reported with agent work left wakes the lead too.** A conductor writes
`.swarm/conduct-<epic>.report.md` as its last act, and a new `swarm.sh conduct` removes an earlier
run's report before it starts, so a report on disk is the newest run's. For each one, `wait --lead`
prints:

- `reported: <epic> (<n> stories still an agent's), exit: swarm.sh conduct <epic>` while a story of
  the epic is still an agent's, by the rule the `finish:` line uses (§ Merging): ready, blocked on
  an agent's story, or in review with a review agent still to act. `<n>` is how many such stories
  there are. It includes two kinds the conductor's brief has it list for the lead: a build that
  died and a `not held:` line.
  It leaves out a story under the lead's hold (`swarm.sh hold --lead`), so an epic whose only stories are held gets no line.
  A story blocked on an epic counts only while an open story of that epic is an agent's, so one that waits on an epic with only lead work left is not counted.
  For the backlog
  conductor's report, `conduct-backlog.report.md`, the line counts the stories with no epic and
  reads `reported: backlog (...), exit: swarm.sh conduct --backlog`. The conductor stopped with
  work left, and the exit starts a fresh one. Collect a conductor still in its pane first, since
  the exit retires it and deletes its report. Then read the report: a new conductor cannot clear
  the stories it lists for the lead, so clear those first (`commands/swarm.md`'s wait arm says
  how). The line makes no herdr or gh call. It reads the board, `.swarm/board-state`, `events.tsv`,
  the tab records and the story worktrees. A report whose group no story's `epic:` line names is
  skipped without reading further, unless a fix-main story is on the board. The line goes once
  that work is done or a new conductor starts.

**Builders that cannot sign their work wake the lead too.** `wait --lead` prints one line for all of them:
`sign-blocked: <slug>, <slug> (their signing key is locked; unsigned work in their worktrees), exit: unlock your signing key in your shell (gpg-agent or ssh-agent), then swarm.sh tell <slug> resume <file> for each`.
A builder is on it when four things hold. Its newest `sign-blocked:` or `sign-clear:` incident in
`events.tsv` is a `sign-blocked:` one. It still runs in a pane of the poll's herdr list. Its worktree still
has uncommitted work (`git status --porcelain`). Its worktree's last commit is still the one the incident
names in `unsigned work since <time>`. The probe runs only on a builder that looks stalled, so a builder
that was unblocked and went back to work gets no `sign-clear:`; a commit since the incident shows it
signed. Each git read runs with
`GIT_OPTIONAL_LOCKS=0` and is cut off after 10 seconds, so a read that is cut off leaves no `index.lock` to
fail the builder's next commit. A read that fails or is cut off says nothing either way: the builder stays
on the line if the line the last poll saw names it, and is left off if not. A builder whose worktree is
gone leaves the line. The slugs are sorted, so the
line reads the same from poll to poll and wakes the lead once. It changes, and wakes the lead again, when a
builder joins or leaves it. The poll asks no signer: it runs no gpg, gpg-connect-agent, ssh-add or
ssh-keygen. The incidents come from the conductors' `wait --stall`, which probes the signer only once a
builder looks stalled (§ Building), so the line can come up to `stall_minutes` after the key locked. It
reads the same herdr list as `no-agent:`; a poll whose list failed keeps the `sign-blocked:` line it saw
last.

**A builder that has not pushed after a clean codex round wakes the lead too.** `wait --lead` prints:
`unpushed: <slug> (codex clean <N> min ago, nothing pushed), exit: swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>, in the background`.
The builder's brief says to commit and push right after a clean codex round and to start its tests after the push, and a builder can still sit on a slow local run.
A builder is on it when five things hold.
The story's last `codex-review` line in `events.tsv` says codex or the fallback reviewed with `findings=0`, `queue_minutes` or more ago.
The story is ready or in review, and an agent builds it.
The builder still runs in a pane of the poll's herdr list, so the tell can reach it.
Its worktree has work origin lacks: a change `git status --porcelain --untracked-files=normal` lists, or commits that no remote-tracking branch reaches.
`origin/story/<slug>` has not moved since that codex line: there is no such ref, or its reflog's newest entry (a push writes one) is older.
A codex line from before `findings=` was logged, or with `findings=-`, is not a clean round.
A ref with no reflog does not say when it moved, so it counts as a read that failed.
So does an origin whose fetch refspec does not map `story/<slug>` to `origin/story/<slug>`, as in a single-branch clone, since a push there moves no ref.
`<N>` is `queue_minutes`, never the minutes that passed, so the line reads the same on every poll and wakes the lead once.
Every read is local, with no fetch, `ls-remote` or gh call.
Each git read runs as the `sign-blocked:` line's do: `GIT_OPTIONAL_LOCKS=0`, cut off after 10 seconds.
A read that fails keeps the line the last poll saw for that story.
A poll whose herdr list failed keeps every `unpushed:` line it saw last.
The line goes once the builder pushes.

**A builder left idle with uncommitted edits wakes the lead too.** `wait --lead` prints, after the `unpushed:` lines:

- `idle-builder: <slug> (idle <N> min with uncommitted edits and no background task running), exit: swarm.sh tell <slug> nudge <file>`

It catches a builder whose background test run ended without Claude Code telling it, so it never went on.
A ready story's builder gets the line when it has been idle in a pane of the poll's herdr list for `queue_minutes`, counted from the first poll that saw it so.
In that time no poll saw it working, saw its session do newer own work (its subagents' logs count too), or saw a background task of its session running.
Its worktree must hold a change `git status --porcelain --untracked-files=normal` lists, and no test suite may run under its pane.
A builder that a `stuck:` or `unpushed:` line names this poll, or that LEAD_SEEN has a `prompt:` line for, gets only that line, and its clock starts again.
`<N>` is `queue_minutes`, never the minutes that passed, so the line reads the same on every poll and wakes the lead once.
The clock lives in `.swarm/lead/idle-builders`, one `<slug> <own work or -> <first idle poll>` line per builder, rewritten by each poll that changes it.
The poll shares the `stuck:` lines' one `claude agents --json` read, and runs the test-run and git reads only once a builder's record is `queue_minutes` old.
Each of those reads is cut off after 10 seconds, and a test-run read that fails or is cut off sees no run.
A state or git read that fails keeps the line the last poll saw for that builder, and a poll whose herdr list failed keeps every `idle-builder:` line it saw last.
A session log that cannot be read shows no own work and no background task, as the `stuck:` lines read it.
The lead clears it: it writes a file telling the builder it has sat idle with uncommitted edits and no background task, asking it to read any background output and carry on, and sends it with `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background.
The line goes once the builder works again.

**A conductor's note to the lead wakes the lead too.** A conductor that needs the lead between its reports writes `.swarm/inbox/to-lead-<epic>-<topic>.md`, as its brief says, since `swarm.sh tell` sends a note only to a conductor.
A conductor sends a refused merge this way at once, with topic `merge-<slug>` and the refusal as the note's first line, and still names it in its report (docs/reference-merging.md § Merging lists which refusals).
A conductor sends a refused tell the same way, with topic `tell-<slug>` and the refusal as the note's first line.
For each such file, `wait --lead` prints, after the `idle-builder:` lines:

- `note: <file>: <its first non-empty line>, exit: read it, then delete it`

`<file>` is the note's full path, and its first line has the spaces at its ends cut.
A note with no text reads `(the note has no text)` in place of that line.
The line reads the same on every poll while the file stands, so it wakes the lead once.
It wakes the lead again when the note's first line changes, or when the note comes back after the lead deleted it.
A change below the first line wakes no one, so a conductor with new news writes a new topic or a new first line.
The line makes no herdr, gh or git call: it reads only `.swarm/inbox`.
The line goes once the lead deletes the file.

**A note no conductor will read goes to the lead the same way.**
Its file is `.swarm/inbox/to-lead-<conductor>-<UTC time>.md`, with `-2`, `-3` and so on after the time when two come in one second, so each note has its own file.
The first line is `Note for <conductor> from <sender>, not delivered: <why>`, and the note's text follows unchanged.
These write one:

- `swarm.sh conduct`, once its conductor has started, for the old inbox `<conductor>.md` and for `<conductor>.reading.md`, a read the old conductor had begun and may have acted on in part.
- `swarm.sh tell <conductor> note`, when it refuses the note because the conductor has retired, is gone or has written its report ([the command](#commands)).

The new conductor is not given the note: the lead decides whether it still applies.

**A store that was moved aside gets a note to the lead too.**
A write that finds `.swarm/store.db` damaged renames it to `.swarm/store.db.damaged-<UTC time>`, and its journal, if it has one, to the same name with `-journal` after it.
It leaves the note `.swarm/inbox/to-lead-store-<UTC time>.md`, with the same time in its name.
The note's first line gives the new name and what SQLite says is wrong, and never quotes what was stored.
What was stored is in the renamed file, and not in the store made next.
The note is written before the file moves: when the file it names is missing within 30 days, the repair was cut short, and a later note holds in its place.
[`swarm.sh tidy --yes`](#commands), which needs herdr, removes the renamed file, its journal and the note once 30 days have passed since the time in the name.
[What you asked for](running.md#what-you-asked-for) says how to get the open requests back from that file.

**A failed step-up wakes the lead too, through a marker file.** A marker is
`.swarm/briefs/<stem>.<kind>`, where `<stem>` names the agent's brief (the slug for a builder) and
`<kind>` says what it marks. Its first line holds the marker's own fields. A `pid <n>` line names the
swarm.sh process that wrote it. A later one-word line, such as `closed`, records a step the writer
got past. `wait --lead` reads `.step-up` markers in the same pass as its `no-agent:`
lines, from the poll's one `herdr agent list`, events.tsv and one `ps`, with no gh call. It reads
`.unsent` markers just after the resend, which writes and removes them. Outside
herdr, or while herdr's list or `ps` fails, it prints no marker line either: without the list it
cannot tell whether the builder is still open. It prints `<what>: <stem>, exit: <exit>`. The
`.step-up` marker works like this:

- Path: `.swarm/briefs/<slug>.step-up`. A step-up writes it just before it closes the builder,
  and removes it again if the close fails, since the builder may still be open. Once the builder
  is closed it writes it again with a `closed` line. A resume takes `.swarm/locks/step-up-<slug>`
  first, then writes it again with its own pid and `closed`, since a resume only follows a close.
  A resume refused because another step-up holds the lock leaves it as it is. It goes once the
  next model's builder has started.
- First line: `<trigger> <from> <to> <role>`, which `step-up --resume` reads to start the rung.
- Failure line: each point where a step-up stops after closing the builder logs
  `step-up:failed <slug>` with `ok (<why>)` in events.tsv. Those are an unreadable worktree, a git
  step left unfinished in it, an unread default branch, a failed `mktemp`, and a start that failed
  or that herdr could not confirm. A start that failed logs `ok (start failed)` whether or not the
  new builder's pane could be closed. Only the step-up's output says when the pane was kept, and
  it names the agent to read it by. Any other failure after the close, or of a resume once it holds
  the lock, logs it too. A failure with a die message logs that message's first line. One with no
  message logs only `ok (exit <n>)`, whoever ran the step-up: a `set -e` failure, or any failure of
  a step-up swarm.sh ran itself (from `close`, `tell`, `wait --stall`, `watch` or a review pane's
  `wait-pr`), which has no message to log. Its error is in the output of whatever ran the step-up:
  the conductor's pane for one `close`, `tell`, `wait --stall` or `watch` ran, the review agent's
  pane (`herdr agent read review-<slug>`) for one a review pane's `wait-pr` ran, the command's own
  output for one run by hand. `flow` reads the line as an ok line.
- Lead line: `step-up failed: <slug>, exit: swarm.sh step-up --resume <slug>`. It is printed for a
  story whose marker's pid is no longer a running `swarm.sh step-up` or `_step-up`, whatever the
  failure line or the `.swarm/locks/step-up-<slug>` lock says, so a step-up killed before it could
  log its failure line counts too. The process must name the slug, so a pid reused by another
  story's step-up does not count. While that process runs, the step-up is under way and the line
  stays quiet. It stays quiet too while herdr lists a pane under the builder's name and the marker
  has no `closed` line: the step-up stopped inside the close, so that pane may be the old builder,
  still at work. With the `closed` line that pane is the new rung's, kept by a start that failed
  or that herdr could not confirm, or left by a step-up killed after it opened the pane, and the
  line is printed. The resume's own start refuses the name while that pane's agent is working or
  waiting and retires it when idle, so it starts no second builder beside a live one. A marker gone
  by the time its pid is read is a rung that started, not a failure. The story must be ready, since
  only a ready story steps up, and pass the `no-agent:` filters on kind and `held_for:`. A story in
  review keeps to the `no-agent:` line, marker or not.
- Exit: the lead first reads the output of whatever ran the step-up, in every case. For a step-up
  swarm.sh ran itself that is the conductor's pane, and for one run by hand the command's own
  output. The failure line says where it stopped, and the output says why. With no failure line,
  the step-up was killed partway. With the cause fixed, the exit is
  `swarm.sh step-up --resume <slug>`. A pane may still be open under the builder's name, kept by
  the failed start or left by a killed step-up. The resume retires an idle agent in it and starts
  the rung (`swarm.sh tidy` closes the retired pane), and refuses while that agent is working or
  waiting, naming it. A working one took up its brief, so the lead tells the user instead of
  resuming again, since no swarm.sh command records that rung. The conductor leaves the story
  alone and does not list it in its report.

The `.unsent` marker works like this:

- Path: `.swarm/briefs/<stem>.unsent`, where `<stem>` is the brief's file name without `.md`: the
  slug for a builder, `review-<slug>` for a review agent, `conduct-<epic>` for a conductor and
  `conduct-backlog` for the backlog's conductor. The resend writes it, on the first read after its
  Enter, when the agent is idle, its input box still holds the paste and its session shows no turn
  since the brief went out. That read is made once per Enter. As before an Enter, the process list
  is read again first, and nothing is written while a `swarm.sh` command is delivering to the agent
  or when `events.tsv` gained a line during the read, since that line may be a newer delivery. An agent started by name with
  `swarm.sh agent` gets the resend but no marker: no command starts it again. The delivery never
  writes it, since it has returned before the resend. A tell's marker takes the role of the
  agent's last start line (`story`, `review-agent` or `conduct`), or, with none, of the name it was
  told by: `conduct-<epic>` or the backlog's conductor is a conductor, `review-<slug>` a review agent,
  and any other name a builder.
- First line: `<agent> <pane> <role>`, the agent's herdr name, its pane and `builder`, `review` or
  `conductor`. Then `pid <n>`, the `wait --lead` that wrote it.
- Lead line: `unsent brief: <stem>, exit: <exit>`.
- Exit: for the builder of a ready story, `herdr pane close <pane> then <the no-agent: exit>`,
  which is `swarm.sh restart <slug>, or swarm.sh hold <slug> <reason>`. Its pane is closed with
  herdr, not `swarm.sh close`: on a ready story with no PR that close counts a failed attempt and
  clears the worktree, and restart then refuses. A builder whose story is in any other state, such
  as one in review whose findings sit in its box, is kept, since restart refuses a story that is not
  ready: the exit is `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <a file asking it to
  act on the brief in its input box>`, which herdr types after the paste and sends with it. With no story file the exit is
  `herdr pane close <pane>` alone. For a review agent it is
  `swarm.sh close review-<slug> then swarm.sh review-agent <slug> <PR URL>`, once per PR on the
  story (`<PR URL>` itself when it has none). For a conductor it is
  `swarm.sh close conduct-<epic> then swarm.sh conduct <epic>`, and for the backlog's,
  `swarm.sh close <its agent name> then swarm.sh conduct --backlog`.
- It goes on the read that finds its agent working, blocked or done, that finds herdr no longer
  lists the agent in that pane (an agent herdr lists with no status is still listed), or that reads its box clear or finds a turn started in its session
  since the brief went out (it took the brief, then got a new paste). Its line then leaves
  `.swarm/lead/seen` too. While the agent stays idle, its pane is read once each poll. A failed read
  leaves the marker as it is.

**`next` and `status` name it first too.** `next` reads the same `no-agent:` lines, without writing
an events.tsv line, and prints the first as its step, `no-agent <slug>`. A pane that went with no
event shows there once a `wait --lead` poll has written its `no-agent` line. The why ends with the
line's exit. The step comes after `fix-main` and before a conductor's `wait` or `collect`, since
the lead would otherwise wait on the conductor and never see the story. While a conductor works,
`next` still starts conductors for other ready work on this step, as it does on a `wait`.
`next` names each line once. It skips a line that `swarm.sh next` has already named
(`.swarm/lead/next-seen`, which only `next` run inside herdr writes) and goes on to the other steps.
So an exit that clears nothing, such as a merge refused on a red head, does not hold the lead's loop.
`next` forgets a line once a read that checked no longer has it (its agent came back, a hold), so the
line is named again if it comes back. A run that stopped at `fix-main`, or whose read could not
check, forgets nothing. `wait --lead` keeps its own record, so the lead may hear of a line from both.
Two `next` runs at once may both name the same line, and a `next` that cannot write the file still
prints its step. A `step-up failed:` line is never the step: `wait --lead`
hands that one to the lead. Working out the step makes no gh call, because `status` reads it on every call and the lead's Stop hook
on most. `status` hands `next` the lines it has already read, so it does not ask herdr and `ps`
twice.

**`next` names a review that waits on its review agent.**
After the gate, `next` names `conduct <epic>` (or `conduct --backlog`) for a story in review whose review agent merges it under `merge = agent` or an HLD that grants `merge`, because only that group's conductor starts the review agent.
So `next` never says `done` while such a story is open.

**`next` names a PR of yours that no story lists.** `swarm.sh merge` refuses a PR that no story or
epic lists on its `prs:` line, so a lead's own PR (a config change, a doc fix) used to wait unseen. After
the step's lines, `next` prints one line per open PR in the project's origin that you opened
(`gh pr list --author @me`), whose head is not a `story/*`, `board/*` or `release/v*` branch, and that
no story or epic lists: `unlisted: <PR URL> (<head>): no story or epic lists it; list it under the kind:
lead story that covers it with swarm.sh review <slug> <PR URL>, then swarm.sh merge <PR URL>; with none, it
waits on the user`. It is one gh call, the last of `next`'s reads, under the same deadline. When that
read fails, is cut at the deadline or gets no list of PRs back, `next` prints `unlisted: not checked:
open PRs of yours that no story or epic lists (<why>)` in its place, such as `(gh pr list cut at 30 s)`. Only that
line names a cut of this read; the `skipped` line keeps naming the reads the step was worked out
without.
When `gh_api`'s rule gives REST, or GitHub's hourly limit refuses that call, `next` reads your login with `gh api user` and then the origin's open PRs by REST, and keeps those you opened.
A read of those that is cut or fails says `gh api` in the `not checked:` line, such as `(gh api cut at 30 s)`.
A project with no origin has no PR to list, and `next` prints no unlisted line for it.
With no lead story to list it under, `swarm.sh merge --lead <PR URL>` merges it under `merge = agent`, as yours ([reference-merging.md § Merging](reference-merging.md#merging)).
When the user asks for it, `swarm.sh merge --asked-file <file> <PR URL>` merges it on their words, under the holds that section lists.
`status` and `hooks/lead-stop.sh` work out the step without this read, so they make no such
call.

`status` prints a `No agent` section before its agents, one line per story: `<slug>, exit: <exit>`,
`<slug> (step-up failed), exit: swarm.sh step-up --resume <slug>` for a failed step-up, or the
`no-review: <slug> <PR URL>, exit: <exit>` line as `wait --lead` prints it for a PR whose review
agent never started or went, whose builder may still be at work. With no
such story it prints no section. It needs only herdr's agent list, so a failed pane list still shows
it, and the Agents line then says herdr gave no pane list. Outside herdr, or when herdr gives no agent
list, it says it did not check. It says so too when a started story is left to check and herdr's list
cannot be read or `ps` fails, so an empty section always means every started story has an agent. `hooks/lead-stop.sh` does not know the `no-agent` step, so it allows
the lead's stop on it.

**A conductor's wait still names a due release or retro.**
While a conductor works, the step is `wait <conductor>`, and that step comes before the release step.
A due release would never show, so the `wait` step runs the release step's reads too and prints what that step would name after the why, as one line.
The line is `also: retro v<x.y.z>: <why>` or `also: release ...: <why>`: the release step and its why, joined by `: `.
With no release due it prints no line.
A `release-held:` line prints after the step as it does for the release step.
When the release reads fail, `next` names no release, still prints the wait, and says the error on stderr.
The lead does the retro or release step while the conductor's wait and `wait --lead` keep running.
On 2026-12-12 v0.45.0 waited hours unseen behind working conductors before the user caught it.

**`next` reads the release and stage tags from origin.**
Its `release` step and its `stage v<T>` step read the `v<x.y.z>` tags with one `git ls-remote origin refs/tags/v*`, as `merge --release` reads them, never your clone's own tags.
So a tag you made but never pushed opens no stage and makes no release due, and `next` never offers a release that the gate would refuse.
An annotated tag counts at its commit, and the release step counts and checks the commits since origin's commit for the tag.
The answer is kept in `.swarm/origin-tags` for 300 seconds, so a tag pushed or deleted on origin shows within 5 minutes.
When origin cannot be read, `next` prints neither step and adds a `release-held:` line that names the read.
`swarm.sh _step`, which the Stop hook reads, prints neither step either.
A failed read is not kept, so the next run reads origin again.
The rules for each step are in [reference-merging.md § Releases](reference-merging.md#releases).

**`next` can hold a patch.**
Where `next` would name a patch, it names none when no change since the tag is from a `fix: true` story or bumps a dependency that ships.
With a fix among them, it names none while a port group with a merged port still has an epic on the board.
It names none either while fewer than `patch_batch` fixes have merged since the tag and none is `loop: true`.
It then prints a line for each reason, after the stage's own `release-held:` line:

- `release-held: no patch is named, as no change since <tag> is from a fix: true story or bumps a dependency that ships`
- `release-held: port group <n> has open epics: <slugs>, so its patch waits`
- `release-held: <k> of <batch> fixes since <tag>, none loop: true: the patch waits (patch_batch)`

When the changes' kinds cannot be read, it names no patch, and its line is `release-held: no patch is named, as the kinds of the changes since <tag> could not be read: <the error>`.
`status` shows the same lines under Next, and the Stop hook allows the lead's stop on them.
The rule is in [reference-merging.md § Releases](reference-merging.md#releases).

**`status` names each agent still on an older plugin.**
herdr's agent list carries no version, so `status` reads it from `.swarm/events.tsv` and `.swarm/versions/<agent>`.
Every line in `events.tsv` ends with its writer's `version=<v>`, and its fourth column is the writer's herdr pane.
`.swarm/versions/<agent>` holds the version the agent last started on, or the one `swarm.sh upgrade` last moved it to.
An agent's version is the one on the last line `swarm.sh` wrote from its pane, when that line was logged after the agent's `versions` file was written.
Otherwise it is the one in the `versions` file, so an agent that `upgrade` has just moved is not named as old.
With no `versions` file, the last line alone gives it.
A line the lead or a conductor wrote about the agent is not the agent's own, so it does not count.
A line a hook wrote from the pane does not count either: the merge guard's `incident` (target `-`, outcome `merge-blocked:` or `guard-blocked:`) and the Stop hook's `lead-stop`.
With two swarm-dev installs enabled, the other install's hooks write those lines with their own version.
For each agent herdr lists in a pane this project opened, whose version is lower than the installed one (`swarm.sh version`), `status` prints one line under its Agents rows, sorted by agent name: `old version: <agent> on <v> (installed <installed>), exit: swarm.sh upgrade`.
An agent with no `swarm.sh` line from its pane is left out, and so is one whose version is not a dotted run of numbers: its version is not guessed.
A retired agent (`<name>-done`) is left out too, since `swarm.sh upgrade` does not move it.
So is an agent whose Claude session has ended, which `status` shows as gone and `swarm.sh upgrade` skips as closed.
When an agent's last hook line is on another version than its last `swarm.sh` line, `status` prints one line for each such pair of versions after the old version lines: `hooks on <v>, swarm.sh on <w>: more than one swarm-dev install may be enabled (claude plugin list)`.
It suggests no upgrade, which cannot fix it.
A hook line logged before the agent's `versions` file was written is left out of that comparison.
When the installed version or `events.tsv` cannot be read, it prints `old version: not checked, <why>` in place of those lines.
On 2026-12-08 the backlog conductor was still on 0.39.0 a day after the update to 0.40.0, and nothing said so until its old code hung.

**The lead's Stop hook reuses a step it read in the last minute.**
When a turn of the lead's ends, `hooks/lead-stop.sh` reads `next`'s step with `swarm.sh _step`, and blocks the turn's end while that step has not started.
On a busy board that read takes 30 to 60 seconds.
The hook gives up after 45 seconds and lets the turn end.
Inside that read, the release step's `gh repo view` of the origin and the patch gate's `gh pr list` share one 30-second wait (`SWARM_NON_FIX_WAIT`), which the first call starts, so the second gets only what is left of it.
So the hook keeps the step in `.swarm/lead/stop-step`, dated to when its read started, and reuses it for 60 seconds.
A story or epic changed since the read started makes the next stop read the step again: a file in the board's `stories/` or `epics/`, or either folder, newer than the kept step.
`swarm.sh hold --lead` and `hold --release` remove the kept step, since a hold changes no file on the board.
A kept `collect` step is read again too, since collecting it changes no story or epic.
Callers of `swarm.sh _step` within 3 seconds of each other on an unchanged board share one read of the step, and a caller that finds a read under way waits for its answer ([the step cache](reference-logs.md)).
The board and the panes the hook checks to tell whether the step has started are read on every stop.
The hook makes that decision in the swarm binary (`_lead-stop`), so a plugin copy with no binary yet lets every turn end.
With `lead_stop = off`, the hook lets every turn end at once, reads no step and logs no `lead-stop` line.
That suits a lead that waits on `wait --lead` between turns: each poll's tick of the drive (above) does the steps a `/loop` did.

**The lead's Stop hook lets a superseded session's turn end.**
When the lead file (`.swarm/lead/leads.tsv`) marks the session superseded, the hook allows its stop and logs `lead-stop superseded allowed`.
That stop reads no kept step, runs no `swarm.sh _step` and writes no `.swarm/lead/stop-step`, so the kept step never passes from one session to another.
The hook learns the session from the `session_id` in its input, and reads no session log.
A session whose `CLAUDE_PID` and that process's start match the current lead row is the lead whatever its id, and its stop goes on as above.
With `CLAUDE_PID` unset, the check is by id alone.
The lead's own stop goes on as above too, and so does a stop with no session id or with a lead file that is missing or cannot be read.
The check comes after `stop_hook_active` and `lead_stop = off`, so a superseded session's stop logs no line under either, as any stop's does.

**The lead's Stop hook reads the project the session started in.**
The hook looks for the lead in this order:

1. From the folder Claude Code started the session in (`CLAUDE_PROJECT_DIR`).
   When that names no folder, the shell's current folder (`cwd` in the hook's input) takes its place, with no check of the lead file.
2. When the start folder is in no swarm project, from the shell's current folder.
   A project found this way counts only when its lead file names this session as the lead.

So a lead whose shell is in the plugin's copy, reading docs, still gets its own project's `next`.
A lead started in `~/Work` that works in `~/Work/app` gets the `next` of `~/Work/app`.
The second step needs the lead file because a parent folder can hold several projects, and another session there is not the lead.
The session matches as in `swarm.sh lead`: by its `session_id`, or by its `CLAUDE_PID` and that process's start.
When neither matches, or the lead file is missing or cannot be read, the hook allows the stop and logs nothing.
An agent's session, a linked worktree and a plugin copy are refused in both steps, and a start folder that is refused ends the search.
A folder in a plugin copy (under `plugins/cache/` or `plugins/marketplaces/` in the Claude config folder) is no lead's project: the hook allows the stop and runs no `next`.
`hooks/user-caught-reminder.sh` finds the lead the same way.

**The lead is reminded to log what the user caught.** `/swarm-dev:swarm` tells the lead to run
`swarm.sh intervene user-caught <cause> "<what they found>"` as soon as the user finds a problem the
swarm missed. That rule lives only in the lead's prompt, and the lead forgot it: on 2026-10-25 the user
caught three problems and none was logged until they asked how such things reach the retro. So a
UserPromptSubmit hook (`hooks/user-caught-reminder.sh`) adds this line of context to each of your
messages to the lead: `If this message points out a problem the swarm or the lead missed, log it
first: swarm.sh intervene user-caught <cause> "<what they found>". The cause is one word from the
list in /swarm-dev:swarm; an unknown one fails and lists them.` It runs only in the lead's session,
found as the lead's Stop hook finds it (`internal/leadsession`): no `SWARM_AGENT` or
`SWARM_GH_CALLER` in its environment (every agent has one), a session folder outside any worktree, and a swarm
project. Anywhere else it prints nothing. It never blocks a message.
Both hooks ask the swarm binary whether a session is the lead's, so a plugin copy with no binary yet gets no reminder.

**The prompt log shows which prompts reach the lead's hooks.**
It is off until you make the file `.swarm/lead/prompt-log` by hand, and deleting that file turns it off again.
The next prompt follows the change, with no restart.
There is no setting or command for it, and what the file holds does not matter.
Claude Code runs the `UserPromptSubmit` hook for a prompt you type, and also for a `/loop` tick, a background subagent's report and a message from another session.
It runs the `UserPromptExpansion` hook when a command you typed expands into its prompt.
While the file is there, `hooks/user-caught-reminder.sh` adds one [`prompt-hook` line](reference-logs.md#logs-and-outcomes) to `.swarm/events.tsv` for each of those events.
The line has the time, the event, the prompt's id and the names of the fields in the hook's input.
It never has the prompt or its length, the session's title, or any other field's value.
Only the session that the lead file (`.swarm/lead/leads.tsv`) names as the lead is logged, so a second session you open in the project is not, and neither is an agent's.
If the line cannot be written, the prompt goes through as usual and nothing says so.

### Pre-answered decisions

When the user will be away, they can answer a `kind: lead` story's **You:** steps ahead of time.
The lead writes each answer in the story's `decisions:` block and lands it in a board PR, so a lead on any machine reads it, where a session's memory reaches only that session.
An epic or an HLD can hold the block too; `board-pr open` checks it there, and `next` acts only on a story's.

The block goes in the front matter, one indented line for each step:

```yaml
decisions:
  - 7 2026-12-18 user: go, with step 5's speed rows waived
  - you-1 2026-12-18 user: 20
```

A blank line inside the block does not end it.
Each line is `- <step> <YYYY-MM-DD> <who>: <answer>`: the step's id, the date of the answer, who gave it (one word) and the answer.
A step's id is the number of the numbered step it starts or sits under, indented: `7` for `7. **You:** run the tag` or `7) **You:** run the tag`, and `3` for a **You:** line indented under `3. Lead: ...`.
A **You:** step in no numbered step is `you-1`, `you-2` and so on, in the order they come.
A line counts as a step only when it starts with **You:**, after its indent and any list marker.
A **You:** line inside a code fence counts too, so a fence read wrong can never hide a step after it.
Two **You:** lines under one numbered step are one step, and one decision covers both.

Once every **You:** step of a ready `kind: lead` story has a decision, the story is the lead's to run, with no stop for the user:

- the gate, and so `status`'s Waiting on you, leaves it out;
- `next` gives it a front line whatever it holds, with its decisions before the exit: `lead <slug> is ready[ and holds <epics>][ (<n> agent stories wait on it)], decided: <step> (<who>, <date>): <answer>; ..., exit: do its steps, then swarm.sh finish <slug>`;
- the drive's need line names the decisions in place of `an owner's decision`.

A story with a step left undecided, or with no **You:** step at all, stays the user's, as before.
So does one whose block does not read; `board-pr open` refuses such a block, and one that names a step the story does not have.
A decision covers one named step, never a class of steps: an HLD's `grants:` stay as they are.

## Commands

**`/swarm-dev:swarm`**
Run everything after the design, stopping when a decision is yours.

**`swarm.sh _scar-review [--memory <dir>] [--notes <file>|-] [--since <version>] [--upgrade]`, `swarm.sh _scar-review [--memory <dir>] delete|issue <id>`**
The upgrade scar review: it finds the lead's notes that work around a swarm-dev gap a newer version closed.
A lead that keeps a swarm running gathers such notes, and a note keeps steering the lead after a release fixes its gap.
It reads, on this machine only, the memory notes in Claude Code's folder for the project (`--memory <dir>` names another), the user's `CLAUDE.md` (in `CLAUDE_CONFIG_DIR`, else `~/.claude`) and the project's `CLAUDE.md`.
It follows a symlink only for the user's own `CLAUDE.md`, never for the project's `CLAUDE.md` or `MEMORY.md`.
It keeps only the notes and lines that name swarm-dev: `swarm-dev` or `swarm.sh` in any case, a setting key with an underscore, or the board's `stories/` or `epics/` folder.
It reads only the regular `*.md` files in the memory folder, never `MEMORY.md`, a dot name or a symlink, so a link to a key file is never read.
Each one gets a verdict against the installed version's `AGENTS.md` and `docs/*.md` and, with `--notes`, the release notes `swarm.sh upgrade` prints (`-` reads them on stdin).
`covered`: a release note names a PR or issue the note names; the line names that PR.
`unclear`: a doc line names a PR or issue it names (a doc may name a PR as history), or a release note names a `swarm.sh` command or setting key it names; the line names that doc line or PR.
A PR or issue that two or more notes or lines name does not count on a doc line, since notes that cite one PR say nothing about whether a doc covers either.
`check`: a docs line that changed since the older version names a `swarm.sh` command, a flag of one, a swarm-dev slash command or a setting key with an underscore that the note quotes; the line names up to three such docs lines as `<file>:<n>`, for the lead to read and decide.
A `check` wins over an `unclear` that rests only on a release note's command or setting key, since `check` names the docs lines to read.
`still needed`: nothing in the installed version names it.
The older version is `--since <version>`, or else the version the `--notes` start from.
It reads that version's docs from its install beside this one in Claude Code's plugin cache, and only when that install's `plugin.json` names that version.
A changed line is one the older version's same doc does not hold, once both are trimmed.
A command counts as named by `swarm.sh <cmd>` or by a code span that starts with it, such as `` `finish <slug>` ``, never by a word that only holds it, such as `review-finished`; a flag counts when its command is named on the same line.
With no older version named, or no install of it on this machine, the report's first line says so and lists no `check` lines.
It matches only the exact PR or issue number on the plugin's repo.
The report prints one line per note or line, by id (`memory:<file>`, `user-claude:<n>` or `project-claude:<n>`), then a `Lead notes:` line with the counts and how many memory notes it left out.
It writes nothing and runs no gh.
It also lists the lead's own scripts: each regular file with an execute bit in the memory folder, a folder below it, or the project's `.swarm/`, past dot names and symlinks.
A script's `script:` line names the swarm-dev command or change that now does its job, with a prompt to delete it, when its file name or its first `#` comment names a known job.
The jobs are a table in Go (`internal/scarreview/scripts.go`), one row each, such as a lock steward, whose job board-lock-stale now does.
A job matches on two words, one of them swarm-dev's own (board, swarm, PR, review, test, lead), so a script such as `unlock-keychain.sh` gets no suggestion.
A script that does no known job is listed with no suggestion.
It reads a script's first comment only to match a job, never prints it, and reads none from a file over 1 MiB.
The last line counts the scripts that do a known job, of all it lists, when it lists any.
`delete` and `issue` act on notes and lines alone: the lead deletes a script by hand, and only on the user's yes.
With `--upgrade`, as `swarm.sh upgrade` runs it, it prints nothing when no note or line names swarm-dev and no script is there to list, and names each one by its id alone, since upgrade's log keeps what it prints.
`delete <id>` shows the note or line and asks; only a `y` or `yes` on stdin deletes it.
First it keeps a copy of the file as it was in the project's `.swarm/scar-review/`, readable by the user alone, then it deletes the note, with its line in `MEMORY.md` (a copy of that kept too), or takes out the one line of `CLAUDE.md`.
A no, or no answer, leaves every file as it was, and so does a note or line that changed, or became a symlink, while it asked.
Taking out a line moves the line numbers below it, so run the report again before acting on another `CLAUDE.md` line.
`issue <id>` shows a draft issue that quotes the note, for the plugin's repo, and asks; only a yes files it, through `gh api` with its title and body in a temp file readable by the user alone.
A no sends nothing.
Nothing a note holds leaves the machine but the issue a yes files.
The lead shows the user the report, asks about each covered and still-needed one, and runs `delete` or `issue` with the user's answer on stdin (`echo y | swarm.sh _scar-review delete <id>`); the lead never answers for the user.
For a `check` one, the lead reads the docs lines it names, tells the user whether they cover the note, and asks whether to delete it.

**`swarm.sh board-pr start|open|done <name>`**
Make a board edit in its own worktree (`<repo>-wt/_board-<name>`) and open it as a PR.
It refuses a change outside the board, and never touches the main checkout.
In a session that the lead file marks superseded, `board-pr` refuses with `superseded: another lead took over at <time>, exit: end this session`, and so do `finish` and `drop` on a board in the repo.
`open` also refuses a story named `fix-main-*` that the base does not track: git ignores that name, so the commit would leave the story out without a word.
`open` also refuses a new story whose slug starts with `conduct-` or `review-`, which a conductor's and a review agent's names start with: its builder takes the slug as its agent name, and commands would read it as theirs.
It names the slug and suggests one without the prefix.
`open` also refuses a new story or epic whose slug ends in `-done`, with or without digits after it (`x-done`, `x-done2`): swarm.sh gives a retired agent's name that ending and tells one by it alone, so `tidy` would close the item's live agents as retired.
It names the file and asks for another slug; `x-done-y` and `done-x` pass.
A story or epic the base already tracks passes all of these.
`open` also refuses a story the PR adds or changes whose `repo:` and `touches` name two repos, and names both: the story would open a PR in each, and its review agent reviews only its own repo's.
`open` also refuses a story, epic or HLD the PR adds or changes whose `decisions:` block has a line it cannot read, names a step twice, or names a step that is none of its **You:** steps ([§ Pre-answered decisions](#pre-answered-decisions)).
`open scope-<epic>` counts the split critic's `.swarm/<epic>/split-critic.json` as newer than the worktree only when its mtime is in a later whole second than the worktree's `.git`, on every bash.
`open` warns on stderr for each new `kind: code` story that no plan wrote, and still opens the PR.
A story with no `kind:` counts too, since it is built as code.
No plan wrote a story when no `/plan-epic` run's `.swarm/<epic>/lead.json` names it and the PR is not its epic's `scope-<epic>`.
The warning skips a `fix: true` story and one whose body links the GitHub issue it was filed from.
`open` also warns on stderr for each relative Markdown link to a file the PR deletes or moves away, and still opens the PR: `warning: <file>:<line> links to <deleted file>, exit: change that link in a PR that merges first`.
It reads the worktree's tracked `.md` files and the root `llms.txt`, and skips a link inside a code fence.
A board-only PR skips the docs tests on its head, so without the warning such a link first fails in the merge queue.
`finish` and `drop` print it too, as they open their board PR the same way.
Each git or gh call it makes stops after 60 seconds when it reaches origin or GitHub (`SWARM_BOARD_PR_WAIT`), or after 600 when it is local, the signed commit included (`SWARM_BOARD_PR_LOCAL_WAIT`), and then fails as a failed call does, except where that would pass a check: there it stops with `cannot tell`.
A call whose failure has no message of its own, such as `git worktree prune` in `done`, ends the command with exit 142 and no message when it runs out of time.
A Ctrl-C, or a TERM or HUP, kills the call under way and ends the command, with exit 130, 143 or 129.
Its read and fetch of origin's base branch keep a limit of their own, 5 minutes a call, and so do the reads of `open`'s epic checks, 30 seconds a call.
Each call runs in a process group of its own, so an ssh passphrase or signer prompt on the terminal hangs until that limit: use ssh-agent, and a gpg agent or a GUI pinentry.
The lead runs it for each board edit.

**`swarm.sh finish <slug>`, `swarm.sh drop <slug> <reason>`**
Take a merged story or epic (or, with `drop`, an escalated story) off the board.
`drop` also takes a fix-main story off the board when swarm.sh wrote it and nobody has started it, such as a second story for one red.
It takes that one off in place, as a retired fix-main story goes: git ignores fix-main stories in the main checkout, so no board PR could delete one.
On a board in the repo it deletes any other file in the board PR `finish-<slug>` (or `drop-<slug>`), never in the main checkout, and prints the `swarm.sh merge --board <url>` that lands it.
Each git call it makes there to delete the file, or to clear away a board PR that failed, stops after 60 seconds (`SWARM_REMOVE_WAIT`), and then counts as a call that failed.
For an HLD, a git read of it or of its epics on origin's base that fails or runs out of time refuses the delete: `cannot tell whether the HLD <slug> is finished on origin/<base>, so it stays`.
So does an epic file on the board that cannot be read: `cannot tell whether the HLD <slug> still has epics on the board, so it stays`.
`finish` takes one slug, and refuses a call with none or with more.
A Ctrl-C, or a TERM or HUP, kills the git or gh call `finish` has under way and ends it, with exit 130, 143 or 129.
`drop` ends the same way on each of them.
The board PR's own start and open take `swarm.sh board-pr`'s limits.
On a board outside the repo it moves the file to `done/<slug>.md` in its folder (`epics/done/`, `stories/done/` or `hld/done/`) and prints `moved: <old> -> <new>`.
The project's git does not keep that board's files, so the moved file is the item's record. No board reader looks in `done/`.
The moved file says `status: done` in its front matter, in place of its old `status:` line or as a new one, and every other line is as it was.
A second record of the slug goes to `<slug>.2.md`, so none is written over.
When the board folder is a git checkout and git has not committed the file's edits, the `moved:` line says so.
A move that fails stops the command and leaves the file where it was.
A file that is a symlink is refused the same way, since moving the link would not keep the record.
`reconcile` takes a merged item's file off such a board the same way.
For an epic, `finish` first reads the open PR on each story's branch (`story/<slug>`, in the story's repo) for every story that still counts in the epic.
It also reads the state of each PR the story's `prs:` names, since reconcile points `prs:` at the PR a story's PR was combined into, which can be on any branch.
While one is open it refuses, naming each open PR and its story, and opens no board PR: `finish: epic <epic> has an open story PR: <PR URL> (<slug>); ...`.
A read that fails, or a story whose repo it cannot tell, refuses too, since whether a PR is open is then not known.
On a board in the repo it also checks the stories of origin's base as the board PR's worktree has them, just fetched, so a story planned there and not yet pulled counts too.
That refusal removes the board PR's worktree and branch, and closes an earlier run's PR on it.
This stops an epic being finished on the word that its last PR merged when the merge queue had dropped that PR.

**`swarm.sh hold <slug> <why>`**
Log that a conductor held a ready story back this wave, and why: what it clashes with (a story or PR) and the shared files, or the other reason.
The reasons:

- `not held:`
- closed this wave
- the give-up rule
- what it clashes with (a story or PR) and the shared files

It writes one `hold` line, target the slug, outcome `ok (<why>)`.
It dies, writing nothing, on:

- a slug that is not a ready story on the board
- one whose PR was closed unmerged (its last event is reconcile's reopen): that story is the lead's, and a `hold` line would drop the mark `unblock --startable` prints for it
- an events.tsv it cannot read, since it then cannot tell whether the story's PR was closed unmerged

The conductor runs it for each `startable:` story it does not start, other than a closed-unmerged one: at most once per wave for a story, and in a later wave only when the reason changed.

**`swarm.sh hold --lead <slug> <why>`, `swarm.sh hold --release <slug>`**
The lead's hold: keep a story back from every build until the lead lifts it.
`hold --lead` takes any story on the board, ready or not, and a why that is not blank.
It also takes an active epic that has no story on the board (**A held epic**, below).
It writes one `hold` line with outcome `lead (<why>)` and prints what it held.
While the hold stands:

- `unblock --startable` prints no `startable:` line for the story, whatever `hold` line a conductor logs after the lead's
- `swarm.sh story` and `swarm.sh restart` refuse it, starting nothing
- `swarm.sh step-up` refuses it, so no ladder trigger steps it up
- `swarm.sh close` of its builder pauses the build: it counts no attempt, logs no `idle-no-pr` incident and starts no rung, even with `escalate_ladder` set, and it needs no cause with goal on
- `next` and `status` print a `lead-hold: <slug> (<why>): no conductor starts it and no step-up runs; swarm.sh hold --release <slug> lifts it` line after the step
  The story gets no `idle: <slug> is ready with no build` line, and gives its epic no `conduct <epic>` line and no conductor start from `next`.
- `next`'s step passes the story over: it is no reason for `conduct <epic>`, and a one-off gets no `story <slug>`
  A one-off whose build has started is still named, as `resume <slug>`.
  When held stories are all that is left, the step is `gate`, with a `held story: <slug>, swarm.sh hold --release <slug> lets it build` row each, and never `done`.
- the story, ready or blocked, counts as no agent's work left, and so does a story blocked only on it while it is ready: a conductor whose only stories are held ends, and `wait --lead` prints no `reported:` line for it

A builder already running when the hold starts goes on until the lead closes it.
The paused close clears the build the way a `paused` close does.
It keeps a worktree that holds work origin does not have.
With a PR open, the story goes to review, as with any close.
`hold --release` writes one `hold` line with outcome `released`, and the next `unblock --startable` prints the story once it is ready.
It is refused for a story or an epic under no lead hold.
Both remove the step the lead's Stop hook keeps (`.swarm/lead/stop-step`), so the next turn's end reads the step again.
Both refuse, writing nothing, when `events.tsv` cannot be read or written.
A start, close or step-up that cannot read the holds stops, doing nothing.

**A held epic.** Hold an active epic that has no stories yet while its plan waits on an answer from the user.
It is the same command, the same `hold` line and the same `hold --release`.
While the hold stands:

- `next` gives no `plan-epic <epic>` step and no `idle: epic <epic> has no plan running` line for it, and goes on to the next epic that can be planned, or to the next step
- the lead's Stop hook no longer holds the turn open for that plan
- `next` and `status` print a `lead-hold: <epic> (<why>): no plan of this epic starts; swarm.sh hold --release <epic> lifts it` line after the step
- when held epics are all that is left, the step is `gate`, with a `held epic: <epic>, swarm.sh hold --release <epic> lets its plan start` row each, beside any held story's, and never `done`

A plan already running goes on.
`hold --lead` refuses an epic with a story on the board (hold its stories instead), one that is not `active`, and a slug with no file, and logs nothing.
A slug that a story and an epic share is the story's.

**`swarm.sh lead`**
Take the board's lead file for this Claude session, or learn that it leads already or was superseded (the lead file, § The lead).
It learns its session from `CLAUDE_CODE_SESSION_ID` and `CLAUDE_PID`, which Claude Code sets in the session's shell, and reads no session log.
An agent's session (`SWARM_AGENT` or `SWARM_GH_CALLER` set) is never the lead: it exits 1 with one line.
With no board yet (neither `<board>/stories` nor `<board>/epics` is a folder, whether or not `stories/README.md` exists), no session id or one that is not a session id, or a lead file it cannot read, it prints why no lead is recorded and exits 0.
A session that leads already prints `lead: this session is the lead already`, and a superseded one prints `superseded: another lead took over at <time>, exit: end this session`.
Neither logs anything, and at the recorded pid neither writes to the lead file or reads `ps`, so a `/loop` tick costs one read of that file, and for the lead one of the list of projects below.
A lead whose `CLAUDE_PID` is not the recorded pid, as after `claude --resume`, costs one `ps` read, and appends a row with its new process once the recorded one has gone (the lead file, § The lead).
When that row cannot be written, stderr gets one line, and stdout and the exit stay the same.
A superseded session reads `ps` only when its `CLAUDE_PID` is the lead's pid: one read tells whether its id is an old id of the lead's own process, which is the lead already.
Otherwise it reads the session's start from one `ps` read and appends its claim.
Before a claim that would take the lead from another session, a second `ps` read tells whether this session is in the background; one that is prints the `superseded: a background session takes no lead` line and writes nothing (the lead file, § The lead).
It then reads the file again and prints what the replay now says: `lead: this session took the lead`, `lead: this session took the lead from session <id> (pid <pid>)` (`pid not recorded` for a pid of 0), or the superseded line when another claim landed after its own.
A session whose id changed in the lead's own process (a `/loop` tick after `/clear`) appends a row with its new id and prints `lead: this session is the lead already (its id changed from <old id>)`.
A new id in the process of a superseded session is superseded too, at the time that process lost the lead, and writes nothing.
Only a claim that moves the lead logs a `lead` line in `events.tsv` (the audit log, [reference-logs.md](reference-logs.md#logs-and-outcomes)).

Each run that ends with its session the lead, `--take-back` and a session that leads already included, also keeps this machine's list of projects, which `swarm.sh waits --projects` reads.
The list is `$HOME/.swarm/projects`: one absolute path a line and nothing else.
The run adds its project only when no line holds it, and says `lead: added <project> to the list of this machine's projects, <file>` on stderr.
An agent, a superseded session, a background session that takes no lead and a folder with no board add nothing.
`$HOME/.swarm` must be a folder of yours and no symlink, and is made at 0700 when it is missing.
The list itself must be a regular file: a symlink there is refused, and the file it leads to is left as it is.
When the project cannot be added, stderr gets one line, `lead: this project could not be added to the list of this machine's projects: <why>`, and the run's stdout and exit are as they would be without it.
`SWARM_PROJECTS` names another file, by its absolute path and in a folder that is there, and `SWARM_PROJECTS=` (set empty) keeps no list.
No command removes a line: delete one yourself once its project is gone.
The list names folders on this machine, so `swarm.sh handover` leaves it out.

**`swarm.sh lead --take-back`**
Take the lead back for this session, even from a session that superseded it; no other command can.
Only the user types it, as `! swarm.sh lead --take-back` in the session they want to lead; `/swarm-dev:swarm` and a `/loop` tick never run it.
The code cannot tell a typed command from one the model runs, so that rule lives in `commands/swarm.md`.
It reads the session's start from one `ps` read, appends a `take-back` row unless the session leads already, reads the file again and prints what the replay now says.
That is `lead: this session took the lead back from session <id> (pid <pid>)`, `lead: this session took the lead` on an empty file, `lead: this session is the lead already`, or the superseded line when another claim landed after its own.
A take-back that moves the lead logs one `lead` line with outcome `took-back <old id>`, and the session it took the lead from is superseded at the take-back's time, so that session's `/loop` ticks take nothing back.
An agent's session exits 1, as `swarm.sh lead` does.
With no board, no session id or one that is not a session id, a lead file it cannot read, or an append that fails, it exits 1 with one line on stderr and writes nothing, since the user asked for an act it cannot do.
After it, run `/swarm-dev:swarm` again in that session (and `/loop /swarm-dev:swarm` too, if you use the optional loop): the superseded line ended its loop.

**`swarm.sh optimise [--file <n>[,<n>...]]`**
Find what in the repo slows the swarm down, and the fix for each.
Once its arguments parse, it reads GitHub's budget before anything else, as `flow` does ([reference-logs.md § Flow and features](reference-logs.md#flow-and-features)): under half, or a read that fails, stops it with exit 1.
It prints one numbered line per finding, worst first by the minutes it cost: `<n>. <kind>: <what and its numbers>. Fix: <fix>.`
A row that only reports, such as a `lead share` at or under its level, has no fix: `<n>. <kind>: <what and its numbers>.`
A blocking finding, such as a required check the merge queue never gets, comes first, and one with no minutes to count comes last.
A kind with no evidence prints nothing, and a read that failed prints a `skipped:` line saying which and why.
The kinds:

- `ci`: from gh, over the newest 100 runs.
  Of each workflow's newest green run, it reads the longest: its slowest jobs, and its slowest Go packages from its jobs' logs (go test's `ok` and `FAIL` lines; at most 20 logs, with `--allow-escape-sequences` where gh knows it).
  A package in the module the project's `go.mod` names is named by its folder, which is the `touches` of the story `--file` writes; any other keeps its import path and gives no `touches`.
  A check that was red on one attempt and green itself on the rerun of the same head (at most 10 reruns read).
  A required check of the default branch (from its rulesets and classic branch protection) that no workflow file running on `merge_group` may give, while the branch has a merge queue (GitHub's `mergeQueue` answer, from a ruleset or classic protection).
  It prints none of these while a workflow file could not be read, as that file may be the one.
  A required check whose workflow passed 20 of the runs or more and failed none; a cancelled or skipped run counts as neither, and a workflow whose `name:` another file shares gets no such line, as the runs name workflows by `name:`.
- `clashes`: the file:part entries behind the most clash-hold minutes over 30 days, as `flow`'s holds section counts them, read from each `hold` reason's `on <file>:<part>`.
  A list file `swarm.sh merge` unions (internal/listfile's set) is counted whole, apart from the rest, and only for holds whose shared files are all list files: a hold that also shares code would still wait.
  For another file that held 3 stories or more, it suggests one file per entry in a folder, as the Go port registers each command from its own file.
- `holds`: per kind, the merge holds over 30 days that asked for the PR's answer and ended with the PR merged by hand, not by a later `swarm.sh merge`, with no commit on the PR after the hold.
  The user reads the answer before a hand merge, so such a merge with nothing changed is the user ruling the hold false.
  The PR is the one the story's last `review` line names, and gh reads its commits, for at most 40 PRs.
  A PR gh cannot read, or one with 100 commits or more, is not counted false.
  Nor is a story whose review line names several PRs, or one PR under two owners that GitHub does not resolve to one repo.
- `lead notes`: how many of the lead's memory notes and `CLAUDE.md` lines that name swarm-dev are unclear or still needed against this version's docs, as `swarm.sh _scar-review` finds with no release notes, with that review as its fix.
  It counts none covered, since only the release notes `swarm.sh upgrade` passes can show one covered, and it prints only the counts, never a note.
- `lead share`: the lead's working minutes and turns over 30 days against the agents' working minutes, and the lead's share of them all.
  A session's working minutes are the gaps of 5 minutes or less between its log's entries; a longer gap is the session waiting.
  A turn is a prompt typed or pasted in, not a tool result, a subagent's prompt or a line Claude Code writes itself.
  The lead's sessions are the logs in its own Claude Code folder for the project that `.swarm/agents.tsv` does not name.
  The agents' sessions are the claude sessions `agents.tsv` names, read from Claude Code's log or else close's copy in `.swarm/sessions`.
  Above 25% its fix is to hand the lead's work off by **Where each job goes** in `commands/swarm.md`: a change bigger than one PR through `/epic` and `/plan-epic`, a one-off change as a story with `fix: true` or its issue, an investigation to a `survey` agent through `swarm.sh agent`; and its cost is the lead's minutes above that share.
  At or under 25% the row has no fix.
  With no lead log in the window the row says the lead's share is unknown, and with no log of anyone's there is no row.
- `settings`: a setting whose value does not fit the repo's numbers, with its value, the value it suggests and the numbers behind it.
  `codex` is checked against how many of 20 recent merged PRs (the newest by creation) a review bot reviewed, with no line on a repo where no bot reviewed any.
  `queue_minutes` is checked against the median CI time of PR heads.
  `tidy_minutes` is checked against the median time between conductor collects over 14 days, rounded to 15 minutes and kept within 15 to 240.
  A collect is an ok `swarm.sh close` of a `conduct-` agent, and the check needs 5 gaps between collects.
  It prints a line only when the setting and the suggestion differ by more than half the smaller of the two.
  While `stack_on_clash` is off, optimise suggests `on` when a story waited more than 60 minutes on a clash with one open PR in the last 30 days, timed from that `hold` line to the story's build.
  A later `hold` line with another reason, such as a load hold, stops the clock until the next clash hold, as the setting would not have started the story then.
  The line gives how many such holds there were, the longest wait and the median.
  A hold counts when its reason names one PR, by URL or `#<n>`, or calls the story it clashes with open or in review.
  A reason that names a build, a load hold or a reason the conductor brief skips a story for (the give-up rule, closed this wave, `not held:`) outside its shared files, a second story or a second clash does not count, as that hold waits with the setting on too.
  The reasons are free text, so a reason these rules cannot read as one clash, such as one whose part has " on " in it, is left out too, and the count can only err low.
  `plan_parallel` gets none: the swarm records no plan that waited for a free slot.
  `stall_minutes` gets none: the swarm records no time a test run took.
- `tidy`: a tidy is overdue and has something to tidy, with `swarm.sh tidy --yes` as its fix.
  It is overdue when `tidy_minutes` is set and the last ok `tidy` line in events.tsv is older than twice `tidy_minutes`; only `swarm.sh tidy --yes` logs one.
  Events with no ok `tidy` line say nothing of when the last tidy ran, so they are not overdue.
  Only then does optimise run `swarm.sh tidy`, the list form that changes nothing, and count the panes it would close and the worktrees it marks `remove`.
  A worktree `tidy` keeps, such as one with uncommitted work, does not count, and a `tidy` that fails prints a `skipped:` line.

It reads each record once and writes nothing; the gh shim logs its gh calls in `.swarm/gh-calls.tsv`.
It never changes a setting.
With `--file <n>,...`, it writes the findings of those numbers as `later` stories in one board PR, `optimise-<YYYYMMDD>-<HHMMSS>` (UTC), through `swarm.sh board-pr start` and `open`.
It prints each slug and the PR's URL.
It never sets a story `ready`: the lead reads each one and does that.
It refuses a row with no fix, since its story would have nothing to change.

**`swarm.sh reconcile`**
Finish each story whose PRs merged, and act on each one in review whose PR closed unmerged ([reference-merging.md § Merging](reference-merging.md#merging)).
Before it reopens a story, it reads who closed each closed PR and that PR's comments: two gh reads per closed PR.
A comment counts only when the login that closed the PR wrote it.
Only the first such comment that says `combined into #<n>` counts (case-sensitive, `<n>` a whole number).
The outcomes:

- combined: the closer said `combined into #<n>`.
  The story stays in review, its `prs:` names #<n> in place of the closed PR, and reconcile logs `reconcile <slug> ok (combined into #<n>)`.
  Once #<n> merges, reconcile retires the story as it would for its own PR.
- no marker: no comment of the closer's says so.
  reconcile reopens the story: it sets it `ready` and logs `reconcile <slug> ok (reopened)`.
- unread: a gh read failed for one of the story's closed PRs, even if another closed PR has no marker.
  The story keeps its status and `prs:`, reconcile logs `reconcile <slug> skipped (combined read failed)`, and the next reconcile reads again.
  Until then reconcile pulls nothing, as it does for a PR it cannot read, since the PR this one was combined into may have merged and deleted the story.

reconcile also keeps `.swarm/pr-ends.tsv`, a list of ended board and release PRs, for `swarm.sh tidy`.
It asks GitHub for the newest PR of each `board/<name>` and `release/v<x>` branch that has a worktree right under `<repo>-wt/`.
A branch with any character but letters, digits, `.`, `_` and `-` in `<name>` or `<x>` is not asked about.
The file has one tab-separated row for each branch whose newest PR merged or closed: branch, state (`MERGED` or `CLOSED`), PR URL and head commit.
A branch whose newest PR is open, or that has no PR, gets no row.
reconcile rewrites the whole file each time GitHub answers for every branch it asked about.
It leaves the file as it was when there is no such worktree, when git cannot list the worktrees, and when the GitHub call fails, times out, hits the rate limit or gives no answer for one of the branches.
None of these stops the rest of reconcile.
The read is part of the call that reads the project's stories, and costs one call of its own when there are none to read.

Last, reconcile marks each open request of the user's as done once the story, epic or PR it points to has ended.
It stores the time it saw this and prints a line such as `request 3: done (story add-cart)`.
It does this only in the lead's session, the drive's run included, and only once all its other work went well.
The reconcile that a merge runs (`reconcile --pid`) leaves the requests alone.
What counts as ended:

- A PR: it has merged, at any time. A closed one has not ended.
- A story: its file is off the board or done, and `events.tsv` has an ok `finish` line or a `reconcile` line that starts `ok (finished` for it.
  The line must be from the second the request was pointed at the story, or later.
  An ok `drop` line after it cancels it: that is a slug that finished, came back and was dropped.
  A story that `swarm.sh drop` or a hand edit took off the board leaves its request open, as what the user asked for is not finished.
- An epic: its file is off the board or done, and no ok `drop` line from that second or later names it.
  Most epics leave with their last story's PR, which writes no line for the epic.
  An epic file that someone deleted by hand ends its request too, so read the line reconcile prints.

A standing request and one that points to nothing stay open.
reconcile reads each PR that an open request points to from GitHub once, unless its read of the board's PRs already had it.
A PR it cannot read gets a warning on stderr, and its request stays open until a later run.
A store that is locked, full, damaged or from a newer version gets a warning too.
None of this changes reconcile's exit code.

**`swarm.sh request add [--standing] <file>`**
Store one line that says what the user asked for in the project's store, `.swarm/store.db`, and print its id: `request 3: recorded`.
The first request makes the store.
Each request has the owner `lead` and the time it was recorded.
`--standing` marks work with no end, such as what stays on the lead's loop.

- Write the line to `.swarm/request.txt` with the Write tool, then run `swarm.sh request add .swarm/request.txt` from the project's root.
  Git ignores that file, and `swarm.sh handover` does not copy it.
- Delete the file once the command says that the request is recorded.
- Never put the words in the command, in a heredoc either: the shell's own argument then holds them, and every user of the machine can read the process list.

The file must be a regular one: a pipe, `/dev/stdin`, a folder and a symlink are refused and never read.
It holds one line of at most 2000 bytes, with no tab and no other character that does not print.
No error quotes the line or an argument, and the command's line in `events.tsv` names neither.

Only the session that the lead file (`.swarm/lead/leads.tsv`) names as the lead may run it, and a `/clear` keeps it the lead.
An agent's session, where `SWARM_AGENT` or `SWARM_GH_CALLER` is set, is refused, and so is any other session.
This is a check in the command and no wall: a process with your own rights can open the store's file.
A subagent that the lead starts runs in the lead's own session, so it passes the check.

A run that stores nothing exits 1 and says why, and wrong arguments exit 2 with the usage.
Once the file has been read, the reason ends `The file still holds the text.`, so nothing is lost: put right what it says and run the command again.

- A full disk gives `the disk is full, and nothing was stored`, with SQLite's words after it.
- A store that another process holds for 5 seconds gives `the store is locked, and nothing was stored`.
- A store that a newer swarm-dev wrote is left as it is, and the line names the release to install.
- A damaged store is no failure: it is moved aside, a note tells the lead where it is, and the request goes in a new store ([§ The lead](#the-lead)).

**`swarm.sh request point <id> story|epic <slug>`** or **`swarm.sh request point <id> pr <URL>`**
Say which story, epic or PR an open request is about, and print `request 3: points to story add-cart`.
The store keeps the kind, the slug or URL, and the time, and never how the item stands.
Run it again to point the request at another item.

It refuses these, says why and stores nothing:

- A slug with no story or epic of the kind you name on the board, or one that is the other kind's.
- A slug that a story and an epic on the board share, since `events.tsv` gives a finished item's slug and not its kind.
- A story or epic whose status is `done`.
- A PR URL that is not `https://github.com/<owner>/<repo>/pull/<number>`.

It asks GitHub nothing, so it takes a PR that has merged, and does not notice one that does not exist.

**`swarm.sh request drop <id>`**
End an open request that the user no longer wants, a standing one too, with the time, and print `request 3: dropped`.

**`swarm.sh request forget <id>`**
Remove a request from the store, open or ended, and print `request 3: removed from the store`.
SQLite overwrites the words, so they are in no part of `.swarm/store.db` after that.
A store that was moved aside as damaged (`.swarm/store.db.damaged-<time>`) keeps them until `swarm.sh tidy --yes` removes that file, 30 days after the move.
So does a copy of the store that `swarm.sh handover` made, until you delete it.

`point`, `drop` and `forget` are the lead's alone, by the same check as `add`.
Each says what it did by the id, never by the words.
The id is the whole number that `add` printed.
Each exits 1 and changes nothing when no request has that id, and when another process changed the request after the command read it.
`point` and `drop` do the same for a request that has ended.
A full disk, a locked store and a newer version's store end them as they end `add`.
They move a damaged store aside too, and then find no request in the new one, so they exit 1.

**`swarm.sh restart <slug>`**
Start a builder again when its pane is gone.
It runs on a ready story that has a worktree and whose builder herdr no longer lists, and it uses the same worktree, branch and tab.
If the builder's last Claude session left a resume command, and that session took its brief, restart reopens it and tells the builder to carry on.
A resume command moved to a new session by `/clear` reopens the new one.
If not, it starts a fresh builder on the last model, with a handover brief like a step-up's.
It starts a fresh builder, too, when `wait --lead` last saw the builder in manual mode in that same session (the `manual` kind of `prompt:` line marks it), since a resumed session comes back in manual mode.
That brief adds a note: the builder was restarted out of manual mode, the open PR or that none is open, and the branch head.
Its line is `restart <slug> ok (fresh on <model>: out of manual mode)`.
It refuses, and starts nothing, while herdr still lists the builder, and when the story:

- has a PR that merged or is set to auto-merge
- has a step-up waiting (run `swarm.sh step-up --resume <slug>` for that)
- has a worktree with a git step left unfinished (a merge, rebase, cherry-pick or revert, or an `index.lock`) or one off `story/<slug>`
- has no worktree
- is `kind: lead`, held or escalated
- is not ready

It holds the story's step-up lock while it runs: a second restart of the story is refused, and an automatic step-up of it is skipped.
A restart is refused, too, while an automatic step-up holds that lock.
Its reads of herdr's agent list and of the story's PRs each stop after `SWARM_RESTART_READ_WAIT` seconds (30 by default), and a read that fails or stops refuses the restart and lets the lock go.
When herdr sends the brief or the prompt to carry on but does not show the builder taking it up, restart reads the builder once more.
If that read does not show it either, restart fails without an ok line, keeps the pane, and says what to send the builder.
It logs `restart <slug> ok (...)`.
The story's `attempts:`, its review round and the build the step-up triggers count from stay as they were.
In `outcomes`, a resumed session is the same build row, and a fresh builder is a new row with the next attempt number, as for any new builder.

**`swarm.sh stalls`**
List the work that waits on nobody, one line per stall, with how long it has waited and its exit.
`next` cuts its reads at 30 seconds, so its `idle:` lines can go missing on a large board; `stalls` has no such limit.
Its lines take the forms of next's `idle:` lines and wait --lead's `unmerged:` line, with the age before the exit:

- `idle: <slug> is ready with no build, for <age>, exit: <exit>`: a ready story an agent builds, with no build started and no `story/<slug>` branch, ready past `queue_minutes`, and clashing with no running build. The exit is a note to its running conductor, else `swarm.sh story --strict <slug>`.
  While that conductor has the `unread-note:` line below, the exit is that line's restart, and no idle conductor's line takes the story.
  A story under the lead's hold gets no such line, and no idle conductor's line names it.
- `idle: <slug> is blocked but every story it depends on has merged, for <age>, exit: swarm.sh unblock`: no entry of its `depends_on` is still on the board unfinished. The age runs from the newest `merge` line of those stories in `events.tsv`. Its epic's `depends_on`, less the epic's `parent:`, has nothing open either, as `unblock` reads it.
- `idle: <slug> is blocked by its epic's dependency <epic>, for <age>, exit: swarm.sh finish <epic>`: in place of the unblock line, for each open entry of its epic's `depends_on` that has the no-stories-left line below. An entry still being built gets no line, as the story waits on its builds. The age is the unblock line's.
- `idle: epic <epic> has no stories left, for <age>, exit: swarm.sh finish <epic>`: an active epic with an ok `conduct` line in `events.tsv`, no story on the board whose `epic:` names it, and no child epic. A `kind: lead` story waiting on it with `after:` still names it, so that epic gets no line. The `conduct` line shows it was planned, since an epic nobody planned has no stories either. The age runs from its newest `conduct` or `report` line, since `events.tsv` does not say which epic a story was in.
- `unmerged: <slug> <PR URL>, for <age>, exit: <exit>`: a ready story whose open PR's head passed review `queue_minutes` or more ago, which nobody merged or handed over with `swarm.sh review`. The exit is `swarm.sh review <slug> --head <sha> <PR URL>`, then with `merge = agent` `swarm.sh merge --head <sha> <PR URL>`, since merge takes only a story in review. It starts with a triage of the findings file when that lists findings.
- `idle: conductor <name> is idle with <slug>[, <slug>...] startable, for <age>, exit: swarm.sh tell <name> note <file>`: a running conductor that herdr shows idle, in place of the ready lines of its stories. herdr cuts names at 32 characters, so the name is matched to its epic by that cut.
  The exit reaches a conductor whose turn ended on its own `swarm.sh watch` (§ `swarm.sh tell` below).
- `idle: <slug>'s step-up failed to start, for <age>, exit: swarm.sh step-up --resume <slug>`: a ready story an agent builds, not held, whose step-up closed its builder and could not start the next.
  Its `.swarm/briefs/<slug>.step-up` marker is there, and its last step-up line in `events.tsv` is `step-up:failed`.
  No step-up of it runs: the pid on the marker is gone, or the marker is older than that failure.
  herdr lists no builder of it in this project's panes.
  The age runs from the first failure since its last step-up or build started.
- `review-idle: <slug> (review-<slug> idle <N> min, no review file), exit: swarm.sh close review-<slug>, then swarm.sh review-agent <slug> <PR URL>`: a story an agent builds, ready or in review, whose review brief, `.swarm/briefs/review-<slug>.md`, is there, and whose review agent has written neither `.swarm/reviews/<slug>.md` nor its stop note.
  The brief marks the review's start, since a start cut short after the brief went logs no ok `review-agent` line.
  A findings file older than the brief is an earlier round's, so it counts as none.
  A story in review counts for a re-review after a new push, which moves the passed findings file aside.
  herdr lists the review agent idle or done in this project's panes, and its last `agents.tsv` line has the `review` role, since a builder of story `review-<slug>` has the same name.
  Its session log shows no own work for `stall_minutes`, and it runs no background task that counts, such as a `wait-pr`.
  N is `stall_minutes`, never the minutes elapsed, so the line reads the same on each run.
  `wait --lead` prints the line after the stop grace in place of `stall_minutes`, with N that wait in whole minutes ([§ The lead](#the-lead)).
  The PR URL is the one on the first line of its brief, else `<PR URL>`.
- `unread-note: <conductor> (note <age> old, not read), exit: swarm.sh close <conductor>, then swarm.sh conduct <epic>`: a running conductor whose inbox, `.swarm/inbox/<conductor>.md`, has held a note for over 60 minutes.
  `swarm.sh tell <conductor> note` appends each note there, and the conductor moves the file to `.reading.md` when it reads it, so a note still there is unread.
  A conductor on its own long background wait reads its inbox only between turns, so another note would go unread too.
  The age runs from the first note's `From <sender> (<time>):` line, since each later note moves the file's mtime.
  The exit is the restart that `/swarm-dev:swarm`'s restart rule gives a conductor; the backlog's conductor restarts with `swarm.sh conduct --backlog`.
  That start hands the lead the unread notes as `note:` lines.

It prints nothing when nothing stalls, and exits 0.
It writes nothing and takes no lock.
It reads gh only for a ready story with a findings file, one `gh pr list` per repo (1000 open PRs at most).
When `gh_api`'s rule gives REST, or GitHub's hourly limit refuses that call, it lists the repo's open PRs by REST, as `wait --lead`'s heads pass does ([§ The lead](#the-lead)).
It reads no more once `.swarm/gh-rate` says the GraphQL and the REST budget are both under 2% before their resets, which it checks before each repo.
With one of them spent it reads on by the other.
It reads herdr's agent list only when a ready line names a running conductor, or a story's step-up failed and left its marker.
When herdr cannot be read, it prints no failed step-up line.
It reads herdr's agent list for the review-idle line only when a ready or in-review story with no review file as new as its brief has a review brief.
A read that fails prints a `warning: stalls:` line on stderr and leaves out the stalls it would have shown.

**`swarm.sh stalls --ready`**
List the open story PRs that passed review on their current head and wait only on a merge, one line each, in place of the stalls.
Each line is `ready: <slug> <PR URL> head <sha>, merges: <who>`, sorted by slug.
A story is listed at once, with no `queue_minutes` wait, when all of these hold:

- it is ready or in review, of a kind an agent builds, and not kept
- it has no `held_by:`, and no `depends_on` or `stacked_on` story still open
- its PR is not a draft and does not conflict with its base
- its PR's head is green: at least one check run, and every check a success, skipped or neutral, as `wait --lead` reads it
- its findings file is a pass on that head and lists no finding

A head that `swarm.sh merge` or `swarm.sh review --head` made by merging the base into a passed head counts as passed, as at the review gate.
The `base-merged` and `base-accepted` lines in `events.tsv` record it.
`<who>` is `the swarm (merge = agent)` or `the swarm (HLD <name> grants merge to its stories; swarm.sh grants <PR URL> checks its files)` when `swarm.sh merge` would merge it unasked.
The HLD must be the one agreed HLD over the story and every story whose `prs:` lists the PR.
An HLD whose `grants:` holds a value `swarm.sh grants` refuses grants nothing.
Otherwise `<who>` is `the user (<why>)`.
`<why>` is `merge = human, and no HLD grants merge for it`, a `held by swarm.sh merge: <what>` hold recorded on that head on any story or epic, or a `held:` line for a `costs:` hold.
Under `merge = agent` with `merge_protected = on`, a recorded protected-path hold is lifted, as `swarm.sh merge` lifts it; a hold on unreadable files or dropped base lines stays.
A hold for a review the repo requires stays too.
The `costs:` hold is read on the story, on every story whose `prs:` lists the PR, and on the open stories they depend on or are stacked on.
It applies under an HLD's merge grant whatever `merge_costs` says, and under `merge = agent` unless `merge_costs = on`, as `swarm.sh merge` applies it.
`--ready` reads no PR's files, so it misses a protected path that no `swarm.sh merge` has held yet.
Under an HLD grant, a PR that changes a protected path or another HLD's epic or story is under no HLD and waits on the user; `swarm.sh grants <PR URL>` reads its files and says which on its `held:` line.
It reads gh as `stalls` does, for stories in review too, asking for each head's checks, `mergeable` and `isDraft` in the same `gh pr list`, or the same list by REST.
It never reads herdr.

**`swarm.sh tell <slug> <kind> <file>`**
A note reaches a conductor whose only live background task is a `swarm.sh` wait, watch or `wait-pr`, once herdr reads it done or idle and its session log shows its turn ended: tell prompts it, though Claude Code still reads its session busy.
Any other live task, such as a `make test` or a `swarm.sh merge` (which still waits for CI on main after its PR merges), keeps it busy: the note waits in its inbox, and no prompt goes.
tell prints `noted <conductor>`, and when the prompt went, `noted <conductor>, and prompted it to read its inbox now`.
A note is not lost when the conductor moves its inbox as tell writes, but it may arrive twice ([the inbox](reference-review-before-closing.md)).
A note is refused, and tell exits 1, when no conductor will read it:

- its name is a retired conductor's (`conduct-<epic>-done`)
- no agent of this project holds the name
- its Claude session has ended
- it has written its report, where the refusal also says to read the report, run `swarm.sh close <conductor>`, then `swarm.sh conduct <epic>` (`--backlog` for the backlog's)

The note's text then goes to the lead in a file of its own, which `wait --lead` prints as a `note:` line ([§ The lead](#the-lead)).
The refusal ends `the lead has the note's text, in <file>, so do not send it again`.
When that file cannot be written, it ends `the note could not be handed to the lead (<error>), so only you have its text, in <file>`.
Any other refused note stays with its sender alone: herdr could not list its agents, another project's agent holds the name, the file is missing, or the agent is no conductor.
A findings, nudge or resume tell to such an agent is sent at once.
`status` shows such an agent as `idle: between turns, only its own swarm.sh wait or watch runs`.
`close` does not refuse such a conductor as working.
`next`'s why for `wait <conductor>` says it is between turns.

**`swarm.sh tidy [--yes]`**
List the panes that have nothing left to read and the worktrees that have nothing left to lose.
With `--yes`, close those panes and remove those worktrees.
The panes are the empty ones, where a start failed, and those of retired agents.
It also closes a builder's, review agent's or epic conductor's pane once herdr has the agent done or idle and its story or epic is off origin's board (as the clone last fetched it), listing it as `close <name> (done; its story left the board)`, but keeps and names one whose worktree holds uncommitted or unpushed work.
It closes such a pane only when the agent's session log shows its turn ended with every live background task a `swarm.sh wait`, `watch` or `wait-pr`, and keeps and names one with a live background `swarm.sh merge`, any other live background task, a turn under way, or a session log it cannot read.
The worktrees are the project repo's, under `<repo>-wt/`.
A worktree is removed only when all of these hold:

- its folder name is not a story on the board
- git has not locked it
- its branch is not a `board/<name>` branch with no `origin/board/<name>` ref yet, which is how `board-pr start` leaves it until the first push
- no herdr pane is open in it
- its branch has no open PR, so a board-pr or release worktree still in use stays
- `git status --porcelain` in it prints nothing
- its HEAD is on origin: `origin/<its branch>`, as the clone last saw it, or the base branch contains it

A `board/<name>` or `release/v<x>` branch whose PR ended goes by its row in `.swarm/pr-ends.tsv`, which `swarm.sh reconcile` writes.
These replace its checks on the `origin/board/<name>` ref and on HEAD being on origin, and every other check above still holds:

- its HEAD is exactly the head the PR merged or closed at, so a commit made since keeps it as unpushed work
- its branch is not checked out in another worktree or in the main checkout
- for a `board/plan-*`, `board/scope-*` or `board/stage-v*` branch, the PR merged

A plan, scope or stage worktree whose PR closed unmerged stays until the lead runs `swarm.sh board-pr done <name>`.
Any other board or release worktree goes whether its PR merged or closed.
A row `tidy` cannot read keeps its worktree.
When the whole file cannot be read, `tidy` says so once on stderr and judges every worktree by the first list alone.
`tidy` asks GitHub nothing about these PRs, so one that ended since the last reconcile waits for the next one.

`tidy` lists each one it would remove, then each one it keeps, with the first reason that kept it.
`tidy --yes` removes them with `git worktree remove` without `--force`, so git refuses one that has gained uncommitted changes since the check, then runs `git worktree prune`.
It prints `removed <n> of <m> worktrees, freed <size>`.
The main checkout is never listed.
For a board or release worktree removed by its PR's row, `tidy --yes` also deletes the local branch, and prints `deleted branch <branch>`.
It leaves a branch that moved since the check, and prints `could not delete branch <branch>: ` with git's reason.
After that, `swarm.sh board-pr done <name>` still deletes `board/<name>` on origin, and refuses, changing nothing, when origin has none either.
Every other local branch stays, and so do the branches on origin and the worktrees of a story's other repo (`repo:`).
Run it when nothing is starting: a pane whose agent is still starting looks empty.

After the worktrees, `tidy --yes` removes each store that was moved aside as damaged (`.swarm/store.db.damaged-<UTC time>`) 30 days or longer ago, with its journal and the lead's note of it.
The lead's drive runs `tidy --yes` every `tidy_minutes`, so this happens unasked: take what you need from the file before then.
The age comes from the time in the name, never from the file's own time.
Only a name that a repair makes counts, so a file you renamed by hand stays.
It prints `store: removed <name>, moved aside <n> days ago` for the journal and for the store.
A removal that fails is a warning on stderr, and the exit code stays the same.
Like the rest of `tidy --yes` it needs herdr, so outside herdr these files stay.
Plain `tidy` leaves them and does not list them.

Next, `tidy --yes` removes each of the user's requests in the store that was done or dropped 30 days or longer ago.
It counts from when the request ended, so an open one stays, however old it is.
It prints `requests: removed <n> that ended 30 days ago or more`, and nothing when none was due.
The store overwrites what it deletes, so a removed request's words cannot be read from its file.
A failure, such as a store that is locked or damaged, is a warning on stderr, and the exit code stays the same.
It leaves a damaged store where it is, and removes nothing from it.
It makes no store, and plain `tidy` removes no request.

In swarm-dev's own repo, `tidy --yes` ends by trimming Go's build cache once it is over `go_cache_gb`, or while under 10 GB of disk is free ([reference-models.md § Settings](reference-models.md#settings)).
It prints `go cache: ` with what it freed and logs a `go-cache-trim` line, or prints nothing when there was no cause to trim.
Plain `tidy`, and `tidy --yes` in any other project, leave the cache alone.

Plain `tidy` ends with the processes that still run under a superseded lead, a session that another one took the lead from.
It only lists them: `swarm.sh tidy --stop-old-lead`, below, stops the ones it calls `target`.
`tidy --yes`, which the lead's drive runs, leaves this section out, and so does plain `tidy` when no session was superseded.
`.swarm/lead/leads.tsv` records each lead session's Claude process by pid and start time.
For each superseded session, `tidy` looks that process up and prints one line for each process under it:

- `target` is a `swarm.sh wait --lead` or `swarm.sh watch`, or a process one of them started.
- `keep` is anything else: a running `swarm.sh merge` with all that is under it, a `wait --lead` or `watch` that has a merge under it, one whose start is unknown or before the session's, and every other process.

A line holds the pid, the kind (`wait --lead`, `watch`, `merge` or `other`) and why it is kept, never the command line.
A session whose process has ended is only counted, and one whose pid or start was not recorded says so.
A Claude process can serve more than one session, as a background daemon does, and stopping what runs under it would then hit the other session.
So `tidy` calls the process shared, says why and lists nothing under it when any of these holds:

- where the current lead runs is not known: its pid or start was not recorded, or that process is gone, as after `claude --resume` until the resumed session next runs `swarm.sh lead`
- the current lead has the same pid, or runs under that process or over it
- another session was recorded with the same pid and start, or with the same pid and no start
- another `claude` runs under it
- it is not a `claude` itself

When the lead file or `ps` cannot be read, `tidy` says so in one line and its exit code stays the same.

**`swarm.sh tidy --board`**
List the stories and epics for the lead to go through with the user.
It changes no file, makes no gh call and needs no herdr pane.
Each line names the story or epic, every reason it is listed, and the day git last changed its file.
A file with uncommitted changes, or never committed, counts as changed today.
It lists:

- a story whose status is `later` or `blocked` and whose file no commit changed in 30 days
- a story whose `epic:` names an epic not on the board
- a story whose `depends_on` names a slug that is neither on the board nor a story or epic file in the board's git history (a hand step such as `operator:<x>` is skipped)
- an active epic whose stories have all left the board but that is still there, a missed finish: `swarm.sh finish <epic>` takes it off

The swarm cannot tell on its own that a story is no longer wanted, so it only lists them.
The retro step in commands/swarm.md has the lead run it and go through each line with the user.
A story the user drops leaves the board in a board PR, or through `swarm.sh drop <slug> <reason>` when it is escalated, as `drop` takes no other story the user planned.
A keep needs nothing.
On a board outside git it reads no dates or history: it says so, judges no story's age and reads every `depends_on` not on the board as gone.

Its last section, `decided by the lead:`, lists every call the lead made alone and wrote into an epic, so the user can read and overrule them in one place.
A call is a `- ` item right under a line that starts `**Decided by the lead (<YYYY-MM-DD>)`.
An indented line goes on with the item above it, and any other line, a blank one too, ends the list.
Each call is one line, `<day>  <epic>  <text>`, newest day first.
With no such list on the board, the section is one line that says so.
To overrule a call, the user changes it in its epic in a board PR.

**`swarm.sh tidy --delete-origin`**
Delete the board and release branches left on origin after their PRs ended.
`board-pr done` deletes a board PR's branch, but it is not run for every one, such as a branch whose worktree the drive's tidy removed.
The user or the lead types it, and the lead's drive never runs it.
It needs no herdr pane, and it closes no pane and removes no worktree or local branch.
It takes nothing before or after it, so `tidy --yes --delete-origin` is refused and does neither.
It also refuses to run in an agent's session.

It reads origin's `board/*` and `release/v*` branches once, and never a `story/*` one.
A branch is deleted only when all of these hold:

- a PR whose head is the branch's tip merged or closed
- no PR from the branch is open
- no open PR has the branch as its base
- `base_branches` does not name it

A branch with 100 PRs or more is kept, since the read may have missed an open one.
The delete is a lease on the tip it read, so git refuses it for a branch that has moved since, and the branch stays.
Each branch gets one line, `deleted <branch> (its PR <state> at tip <commit>)` or `kept <branch>: <why>`.
A read or delete that fails keeps its branch and names what failed, and the run goes on to the next.
The last line is `deleted <n> of <m> board and release branches on origin`, or `no board/* or release/v* branch on origin` when there is none.

GitHub's rate limit stops the run at once, with a line that names how many branches it left unread; run it again once the limit resets.
It deletes nothing when `git ls-remote` fails, or when origin's URL names no GitHub repo.
Nor does it when origin pushes to another repo than it fetches from (a `pushurl`), as the PRs it reads would not be that repo's.
It exits 1 in each of those cases, when it is refused, when the rate limit stopped it, or when a branch's read or delete failed.
Any other run exits 0, whatever it kept.
It writes no line to `.swarm/events.tsv`.

**`swarm.sh tidy --stop-old-lead`**
Stop what a superseded lead left running: each process plain `tidy` lists as a `target`.
The user or the lead types it, and the lead's drive never runs it.
It needs no herdr pane, and it closes no pane and removes no worktree.
It takes nothing before or after it, so `tidy --yes --stop-old-lead` is refused and does neither.
It also refuses to run in an agent's session.

It finds the targets once, by plain `tidy`'s rule, and signals them children first.
Right before each signal it reads the lead file and `ps` again.
It sends TERM only when the target has the same start time, and the same processes over it up to the session's Claude process, as when it was listed.
It also needs that rule to still call the process a target: a merge may run there by then, the session's process may have become shared, or the session may have taken the lead back.
TERM is the only signal it sends.
A process may finish its step before it ends, so about 2 seconds after the last TERM one more `ps` read says which still run.

Each target's line holds its pid, its kind and what became of it:

- `sent TERM`: it has ended.
- `sent TERM, still running`: it had not ended by that last read.
- `sent TERM, could not re-read`: that last read failed, so whether it ended is not known.
- `left: could not re-read`: a read before its signal failed, so it got none.
- `left: gone before the signal`: it had ended by then.
- `left: the start of a process over it is unknown`: `ps` gave a start time `tidy` cannot read for a process between it and the session's Claude process, so nothing shows that process is the same one.
- `left: changed since the list`: the pid is another process now, what runs over it changed, or plain `tidy` would no longer call it a target.
- `left: the signal could not be sent`: the system refused the signal.

`keep` lines, shared processes and sessions with no process read as they do in plain `tidy`, and none of them gets a signal.
It exits 1 when it is refused, or when the lead file or the first `ps` read cannot be read, and then it has stopped nothing.
Any other run exits 0, whatever it left.
It writes no line to `.swarm/events.tsv`.

**`swarm.sh unblock`, `swarm.sh unblock --startable <epic>|--backlog`**
Ready each blocked story whose `depends_on` has finished, with a `ready: <slug>` line for each ([reference-merging.md § Merging](reference-merging.md#merging)).
`--startable` then prints a `startable: <slug>` line for each ready story in that scope whose build has not started.
A story whose only build is `origin/story/<slug>`, built on another machine, gets `started elsewhere: origin/story/<slug> has no worktree here` in place of its line, unless reconcile reopened it.
That line ends `(stacked on <parents>)` while the story's `depends_on` names open stories.
An open epic or a hand step in `depends_on` adds nothing to the line, since no build starts on one.
Either form stops after 3 minutes, so a read that hangs, such as a gh call, cannot keep it running for hours.
Each git and gh call it makes to find a parent's open PR, or a story's branch, stops after 60 seconds (`SWARM_UNBLOCK_WAIT`), and then counts as a call that failed.
It then lets go of any lock it holds and exits 1 with `swarm: unblock: stopped after <N>s at <what it was reading>`: a story's file, or the board read it was in.
Run it again.
If it stops at the same place again, the read it names is the one that hangs.

**`swarm.sh wait --lead`**
Wait until the lead's queue gains one of these, and print each new one:

- a story PR that conflicts with its base (`conflict: <slug> <PR URL>, exit: tell its builder to merge the base in`)
- a held, escalated or kept story
- a blocked story whose dependency it shares no touches with (`idle: <story> waits on <dep> but shares no touches part with it and needs nothing from it`)
- an epic that can start or has no plan running (`idle: epic <epic> can start, ...`, `idle: epic <epic> has no plan running, ...`), as `next` prints them (`wait --lead` takes no step of its own, so its epic lines include the one `next`'s `plan-epic` step names)
- an active epic whose plan stopped once its lead was done (`idle: epic <epic> has a plan whose lead is done with <n> stories, and its reviewers come next, ...`), in place of its `has no plan running` line
- an active epic that waits on another epic for order only (`idle: epic <epic> waits on epic <dep> for order only: ...`), as `next` prints it
- a ready story with no build past `queue_minutes` (`idle: <story> is ready with no build, exit: <exit>`)
- a ready story past `queue_minutes` that a clash with a story in review holds back (`idle: <story> is ready with no build, waits on <blocker>'s PR (<file:part>), exit: merge <blocker>'s PR, or add it to <story>'s depends_on`)
- a green PR in review that waits on you
- a PR in review whose head, CI or review-bot threads the heads pass could not read, on a line the lead has not seen (`unread: <slug> <PR URL>[ <PR URL>...] (wait --lead could not read a PR's head, CI or review-bot threads: gh failed or timed out), exit: check gh auth status and that gh can see the repo, and tell the user if either fails`)
- a started story with no live agent (`no-agent: <slug>, exit: <exit>`)
- a PR whose review agent never started or went (`no-review: <slug> <PR URL>, exit: swarm.sh review-agent <slug> <PR URL>, or the fallback reviewer`; for a review-agent start cut short with tries left, it starts the next try itself and the line says `(started N of 3)` after the PR, [§ The lead](reference-lead.md#the-lead))
- a green PR whose head has waited `queue_minutes` with no review and no review agent (`no-review: <slug> <PR URL> green with no review on <sha7>, exit: swarm.sh review-agent <slug> <PR URL>, or tell its conductor to start it`, [§ The lead](reference-lead.md#the-lead))
- an agent stuck on a prompt, a dialog, an expired login, an API error or manual mode (`prompt: <agent> (<kind>), exit: <exit>`)
- an agent still on the same prompt after each `question_minutes` (`prompt: <agent> (prompt) waiting <N> min, exit: <exit>`)
- a failed step-up (`step-up failed: <slug>, exit: swarm.sh step-up --resume <slug>`)
- a review agent's stop note past its grace, told to a conductor or not (`stopped: <slug> (<the note>), exit: <exit>`)
- a review agent idle past the stop grace with no review file and no stop note (`review-idle: <slug> (review-<slug> idle <N> min, no review file), exit: swarm.sh close review-<slug>, then swarm.sh review-agent <slug> <PR URL>`), as `swarm.sh stalls` lists it after `stall_minutes`
- a story PR whose idle builder has sat 60 minutes on findings or a conflict (`stuck: <slug> <PR URL> (<findings|conflict> pending <N> min), exit: swarm.sh tell <slug> resume <file>`)
- a builder with work not pushed `queue_minutes` after a clean codex round (`unpushed: <slug> (codex clean <N> min ago, nothing pushed), exit: swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>, in the background`)
- a ready story's builder idle `queue_minutes` with uncommitted edits and no background task running (`idle-builder: <slug> (idle <N> min with uncommitted edits and no background task running), exit: swarm.sh tell <slug> nudge <file>`)
- a story PR reviewed, green and left unmerged past `queue_minutes` (`unmerged: <slug> <PR URL>, exit: swarm.sh merge --head <sha> <PR URL>`)
- a story PR the merge queue dropped that no `swarm.sh merge` waits on (`queue-dropped: <slug> <PR URL> (the merge queue removed it at <time>: <reason>, and no swarm.sh merge waits on it), exit: <exit>`)
- a stacked story whose parent merged and that has no builder to restack it (`restack: <slug> <PR URL> (parent <p> merged), exit: <exit>`)
- a brief still unsent after its resend (`unsent brief: <stem>, exit: <exit>`)
- with `usage_warn_percent` set, a usage estimate that reaches it, once a usage week (`usage: estimate <N>% of the week from <YYYY-MM-DD> and <M>% of Fable's own limit, ...`; reference-models.md § Settings)
- once its poll runs the drive (`swarm.sh _drive tick`), a held review pass the drive recorded once every parent in `.swarm/review-held/<slug>` is done and the PR's head is still the recorded one (`drive: review <slug> --head <sha> <PR URL>`), or one whose head moved since (`need: review: <slug>'s held pass was on <sha>, but its head is now <new sha> (<PR URL>)`)
- once its poll runs the drive, the merge of that held pass's PR on the same head, when the swarm merges it and GitHub reads it as mergeable (`drive: merge --head <sha> <PR URL>`)
- once its poll runs the drive, a failed step-up that `swarm.sh stalls` lists, resumed one story a tick (`drive: step-up --resume <slug>`).
  It logs `drive step-up started on=<slug>` before each resume, so a tick killed in one still counts it.
  After three resumes since the first failure it stops, and says `need: step-up: <slug>'s step-up failed to start, and the drive's 3 resumes did not start it, exit: swarm.sh step-up --resume <slug> once the cause is fixed`.
  While load is over `max_load` it resumes nothing and says `need: load: over max_load, so <slug>'s failed step-up is not resumed`.
- once its poll runs the drive, a conductor for an epic that `next` names in a `conduct <epic>` line, one epic a tick (`drive: conduct <epic>`).
  While load is over `max_load` it starts none and says `need: load: over max_load, so no conductor is started for epic <epic>`.
- any other line [§ The lead](reference-lead.md#the-lead) lists

A PR `swarm.sh merge` held for a protected path is `merge: <slug> <PR URL> (held: changes <path>; exit: the user merges it)`.
One held because its merge of the base dropped base lines is `merge: <slug> <PR URL> (held: dropped base lines: <n>, first <file>: <text>; exit: the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand)`.
One whose check could not run is `merge: <slug> <PR URL> (held: dropped base lines unchecked: <why>; exit: the user checks the merge by hand and merges it, or runs swarm.sh merge again)`.
One held for a review the repo requires is `merge: <slug> <PR URL> (held: the repo requires an approving review; exit: the user merges it)`.
One with a review bot's thread still unresolved is `merge: <slug> <PR URL> (held: open review-bot thread: <path>:<line>: <first line>; exit: tell its builder to fix or answer each thread swarm.sh _review-threads <PR URL> lists, then resolve it with _review-threads --resolve)`, whatever else holds it.
One whose threads could not be read just before it printed is `merge: <slug> <PR URL> (held: review-bot threads not read for <PR URL>: <why>; exit: read its review-bot threads with swarm.sh _review-threads <PR URL> and have each open one fixed or answered, then resolved)`.
Every other exit but a KILL or a failure before the run starts prints one line too: `timeout:` at its timeout (exit 1), `replaced:` when a newer run stopped it (exit 143), and `wait-failed: exit <rc>` on an error, with that exit code ([§ The lead](reference-lead.md#the-lead)).
`wait --lead 0` prints nothing when nothing is new.
Each poll first runs a tick of the drive, unless `SWARM_LEAD_DRIVE` is `off` ([§ The lead](reference-lead.md#the-lead)).
A tick prints `drive: <form>` for each step it ran, which does not end the wait.
It prints `need: <line>` for each new thing that needs a person, which ends the wait with exit 0 once that poll's queue read is done.
Each step is logged in events.tsv as `drive <form> ok|failed` ([reference-logs.md](reference-logs.md)).

**`swarm.sh work`**
First list what the user asked for, from the project's store (`.swarm/store.db`), then the board's work.
Every request in the store has a row, with the line the lead recorded at its end:

`request 3: owner lead, points to story add-cart; recorded 2 d ago (2026-12-30T09:12:40Z), last moved 3 h ago (2027-01-01T10:02:11Z commit on its branch): Let a shopper add an item to the cart`

- The open ones come first, the longest quiet first. A request for work with no end says `standing` after its owner.
- One that points to a story or an epic that is open on the board takes that item's last movement, from the item's row below.
- Any other was `last touched then`, when it was recorded. One whose story or epic is no longer open on the board says that too.
- The ended ones follow, the longest ago first, each `done` or `dropped` with the date.

The owner of a request is always the lead, so a list under the requests gives each session that led over the last 30 days, and from when to when, from the lead file (`.swarm/lead/leads.tsv`).
A session that led before then counts from 30 days ago, and one that took the lead back has a row for each time.
The last row gives the time of the file's first row, and says that who led before it is not known.
A machine that took a handover starts a new lead file, so there the list starts after the handover.
A lead file that cannot be read gives `not known: <why>`, and with no lead recorded the list says so.

With no store or no request, the part is `no request is recorded`, with no list under it.
A store that is damaged, locked or written by a newer version gives `the requests cannot be read: <why>`.
Neither changes the exit.
With `SWARM_AGENT` or `SWARM_GH_CALLER` set, as in every agent's pane, `work` reads neither file and prints none of this, not even that the store cannot be read.

Then list each story and epic on the board that is not done, `later`, `draft` and `split` ones included, the longest quiet first.
A row gives the owner, what the item waits on, and when it last moved, as an age, a UTC time and the event:

`story add-cart: owner builder, waits on builder: add-cart; last moved 3 h ago (2027-01-01T10:02:11Z, commit on its branch)`

A story and an epic may share a slug, and each then has its own row.
One that never moved comes before the rest: `last moved not known: no counted event was found`.

These events count as a movement:

- `commit on its branch`: the newest commit on `story/<slug>`, here or on origin, that is not on the base or on a branch it is stacked on.
- `PR opened`: when its PR was opened.
- `PR's new head`: the date of the PR's head commit.
- `review`: a review on GitHub by anyone but the PR's author, or a review round of the swarm's that finished.
- `check's result`: when the newest finished check on the PR's head ended.
- `merge`: when its PR merged.
- `board commit`: a commit that changed the story's or the epic's file. For an epic, one that added or removed a file of its stories counts too.
- `builder's tool activity`: its builder's own work in any of its sessions, an edit in its worktree, or a test run or background task that is live now.
  A restart or a step-up starts a new session for the builder, and what it did in the earlier ones still counts.
  A session whose log is gone counts for nothing, and the row says so only when no session of the builder has a log.

A tell, a note, a report and a hold do not count: agents write those, and the work can stand still under them.
Of `.swarm/events.tsv`, only the ok lines of a merge and of a finished review round are read.
An epic moves with its own file and with each of its stories that is not done.

The first row that fits a story gives its owner:

| Owner | When |
|---|---|
| `not known` | A read the owner turns on failed, such as its PR's or herdr's agent list. The row says which, after `not read:`. |
| `review agent` | Its PR is in the merge queue. |
| `lead` | Its PR merged, and no reconcile has taken the story off the board yet. |
| `user` | `swarm.sh waits` lists it, or one of its agents is stopped on a prompt. |
| `lead` | The lead holds it, it was escalated, no agent builds its kind, or it is blocked on a step no merge clears. |
| `conductor` | Its build has not started, and something it or its epic depends on is open. |
| `builder` | A check on its PR's head failed. With no live builder it is the conductor's. |
| `review agent` | Its review passed on the head, its checks are green and the swarm merges it. |
| `builder` | Its builder is in a turn, has no PR yet, or has findings to fix. |
| `review agent` | A review round is under way. |
| `conductor` | Anything else: it waits on CI, a review agent, a hold, a clash or a build. |

An epic is the `user`'s when `swarm.sh waits` lists it or its conductor is stopped on a prompt.
It is the `conductor`'s while it is active, depends on nothing open and has a story that is not done.
Otherwise it is the `lead`'s: to set active, to plan, to finish, or to wait for its child epics or a dependency.

What a review agent that is gone would own is the conductor's, and what a conductor that does not run would own is the lead's.

After `not read:`, a row gives each read that failed and why.
When that read could have shown a later movement, the age ends in `or less`.
Its GitHub, git and herdr reads have 30 seconds in all.
A last `skipped (over 30 s): ...` line names each read that time cut, and the rows it touches say so too.
Before each repo's GitHub read it checks GitHub's two API budgets, and with both spent it makes none and says so.
Outside a herdr pane the agents are not checked, so a story that may have one is `not known`.
It changes no file of the project but the log of its `gh` calls (`.swarm/gh-calls.tsv`), and adds no line to `.swarm/events.tsv`.
Any argument exits 2 with the usage.
