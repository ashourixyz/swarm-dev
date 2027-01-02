# Reference: Building

Part of [the reference](reference.md), which lists every section and the file that holds it.

## Building

`swarm.sh conduct <epic>` starts a fresh conductor that drives the epic's stories to merge, then
stops and reports; the session it was started from stays free. Its last act is writing that report
to `.swarm/conduct-<epic>.report.md`, and that file, not the agent going idle, is how
`/swarm-dev:swarm` knows it has finished: a conductor is idle whenever it waits on its own
background work. When it starts, an epic still `later` is set `active` (in
`.swarm/board-state/epics/<slug>`, which `conduct` reports in one line), so `status` and `next`
stop listing it as waiting on you. It runs in a herdr workspace labelled for its project and the epic's `parent:` if it has one (epics with the same
parent share it), or else for the epic (see **Workspace labels** below), in a tab named for the epic, in a pane named `conductor`. Each story it starts gets a pane in
that tab, named for the story; a tab holds four panes, and the fifth opens `<epic>-2`. A pane
opens in the workspace of the agent that starts it. One the lead starts opens in
`<project> · lead-agents`, except a conductor, which opens in its epic's. A tab whose panes are in
another workspace counts as full, so that pane opens `<epic>-2` there instead. A one-off
story gets a tab of its own. Conductors of different epics can run side by side (each watches only its own epic's PRs, with
`watch --epic`, and a fix-main story's, which a conductor builds first when the lead's note asks), as long as their stories touch different files; shared files are the lead's alone.

**A built epic.** An active epic is built when all its stories have left the board: no story file
names it, and either a deletion of one is not committed yet, or the board's history passes two reads:
a story under the epic's slug finished at some time (deleted by its merge), and a story naming the
epic was deleted, by a merge or a board-only drop, since the epic's file was last added (a file HEAD
has). So a new epic that takes a finished epic's slug is planned, until a story of its own is dropped
from the board, when it reads as built. Its file stays until its conductor's Finish PR deletes it.
`next` never plans a built epic again. While its report is missing, or older than the newest commit
that deleted one of its stories, `next` prints `conduct <epic>`, after the `stage` step and before
`plan-epic`; the why says the epic is built and whether its report is missing or stale. The conductor
that step starts has no agent work left, so it writes its report and Finish PR at once. Once the
report is newer than that commit, the epic gets no step. On a board with no git history (not in git,
or no commit yet) no epic reads as built, so an active epic with no stories is still planned
there.

**The backlog conductor.** `swarm.sh conduct --backlog` starts `conduct-backlog-<dir>-<hash>` (the
first 9 characters of the project directory's name, then 6 hex characters of a checksum of its path), which builds the ready stories with no `epic:` (the one-offs) the way an epic's conductor builds an epic: waves with
`story --strict`, and a review agent per PR, which hands it over or merges it the same way. It runs in its project's
`<project> · backlog` workspace and needs no epic file; a board with an `epics/backlog.md` makes it refuse. herdr's agent
names span every project, so naming it for the project's path lets two projects each run one at once,
even two directories with the same name. A name another project's agent holds is refused before the
old report or brief is touched, and the refusal says where that agent runs. An epic whose
conductor would take that name (`backlog-<dir>-<hash>` for this project) is refused too. It watches only
its stories' PRs (`watch --backlog`), and a story whose worktree already exists has started, so it
waits on that builder and never starts the story again. Its report,
`.swarm/conduct-backlog.report.md`, lists each one-off it could not start as
`not started: <slug> (<why>)`. With `merge = human`, a story refused because another of its
one-offs is in review is reported as `not started: <slug> (waits on <other>'s merge)`, since that
merge cannot happen while the conductor runs. `/swarm-dev:swarm` runs it for a `story` or `resume`
step. Until a story or epic is added, changed or removed under `stories/` or `epics/` (a merge
removes one), it starts no new backlog conductor while that report exists, whatever the report
says, and tells you why the story waits. For a `resume` step it also stops when the report lists
the story under `not started:` (a build that died), even after the board changes. If story/<slug>
has commits worth keeping (`git log origin/<base>..story/<slug>`), push it and open a PR from it.
Otherwise clear the stop by discarding the build from its repo
(`git worktree remove --force ../<repo>-wt/<slug>`, `git worktree prune`,
`git branch -D story/<slug>`, and `git push origin --delete story/<slug>` if it was pushed), then
deleting `.swarm/conduct-backlog.report.md`. A fix that touches no story or epic, such as a code PR
that turns CI on the base green, does not clear the stop either: once the cause is fixed, delete
`.swarm/conduct-backlog.report.md`.

Conductors also start on their own, the backlog's and an epic's alike: after `swarm.sh merge
--board` lands, once it has sent its notes (a conductor's own board merge included), and from
`swarm.sh next` when its step is `wait <conductor>`. For each active epic with a ready story an agent
builds (`kind` code, docs or chore) and no conductor running, it runs `swarm.sh conduct <epic>`; for
such stories with no epic, `swarm.sh conduct --backlog`. A conductor still in its pane counts as
running. When it has written its report, it prints `no conductor started: <conductor> has reported;
read <report> and relay it, then swarm.sh close <conductor>`: a new start would delete that report before the lead reads it. A conductor whose
pane is gone (closed by hand, a herdr restart, a crash) and whose report nobody collected (no `close`
of it in `events.tsv` since the report, as collect's `swarm.sh close` logs, and no `close-when-idle`
line saying a merge closed it) gets `no conductor started:
<conductor> is gone, and nobody collected <report>; read it, then delete it`.
Collect's `swarm.sh close conduct-<epic>` refuses, closing nothing and naming the state, while the
conductor is in any state but idle or done: working, waiting on a prompt, herdr's blocked, or a
state that cannot be read (Claude Code's list or herdr's failed). With `merge = agent` it also
refuses while its epic's Finish PR (`swarm.sh finish <epic>`, on `board/finish-<epic>`) is open, or
when git cannot read the project's origin or gh cannot list that PR. Closing the conductor then could kill the `swarm.sh merge --board`
running in its pane. With `merge = human` no conductor's pane merges a board PR, so that PR waits on
you and the close goes ahead. Wait for the conductor to go idle (and, with `merge = agent`, the PR to
merge), then close it again. An idle conductor with no Finish PR open closes as before. A `swarm.sh merge
--board` that lands an epic's Finish PR closes that epic's conductor itself once the merge has
exited, the conductor is idle and a `close` of it has been tried since its report, refused or not.
A conductor between turns counts as idle here, for collect's close and the merge's: herdr reads it done or idle, its session log shows its turn ended, and the only background tasks live in its session are its own `swarm.sh` wait, watch or wait-pr (a background `swarm.sh merge` keeps it busy).
Until then the conductor still has a report to collect, and `next` finds it only by its pane. If that
takes longer than 20 minutes, the merge leaves it open and logs `close-when-idle conduct-<epic> left
open: ...`; collect's close then closes it. When another
project's agent holds the conductor's name, it says so and starts none.
While a conductor works, `next` prints `also: lead <slug> blocks <slugs>` after the wait's why.
It names each story that a blocked story an agent builds depends on, when no agent builds the named story: a ready story of a kind no agent builds (a `lead` story), or such a story that is blocked with no `depends_on` (only the lead can ready it).
A story of a kind an agent builds, blocked with no `depends_on`, gets no `also:` line, because `finish` would close it unbuilt.
A story in a draft or `later` epic gets none, and neither does one with `after:`.
`status` reads a blocked story's line, of any kind, as `blocked: <slug> (by <parents>, which no agent builds)` when every open parent is work no agent builds.
That is a story of a kind no agent builds (in any status), a story blocked with no `depends_on`, or a hand step such as `operator:<x>`.
With an open parent an agent builds, or an open epic, it reads `blocked: <slug> (by <parents>)`.
With its own `depends_on` finished but its epic's still open, it reads `blocked: <slug> (its depends_on is finished, but its epic <epic> waits on <slugs>)`.
When `status` cannot read why the story waits, it reads `blocked: <slug> (why it waits could not be read)`.
A draft, `later` or `split` epic's stories start nothing, and
neither does a `fix-main-*` story, which every running conductor builds first. No conductor starts
for an epic or the backlog, and it says why, while that conductor's report is newer than every story
and epic file, and than the state files swarm.sh keeps in `.swarm/board-state` for that epic and its
ready stories (an `unblock` or a `reset` readies a story there): a new one would stop as the last did.
Another epic's state writes do not count. Nor does a backlog conductor start while its report
lists a one-off whose worktree is still there under `not started:` (the stops above). Nothing starts
while a working conductor has stopped on an expired login or an API error, which would stop a new one
too, or while herdr cannot list its agents, since what runs is then not known; each prints why. From
`swarm.sh next`, nothing starts once a read it needs was cut at next's deadline, since a cut read could
hide a stopped conductor: it prints `no conductor started: <conductor>: a read it needs was cut at the
report's deadline; run swarm.sh next again` for each one it would have started.
Under `merge = agent`, none starts without an allow rule for `swarm.sh merge` (§ Merging, the conduct
preflight).
Outside herdr it starts nothing and prints the `swarm.sh conduct` to run. Each start prints `started:
<conductor> (swarm.sh conduct <arg>)`, which `next` puts after the wait's why, so its first line is
still the step, and logs a `conduct` line in `events.tsv` as `swarm.sh conduct` does. A start that
fails prints a warning, logs its error as that line's outcome, and changes neither command's exit
status. The warning says to run the `swarm.sh conduct` yourself, or, when an agent's own board merge
started it with only that agent's environment, that the lead's `swarm.sh next` starts it. `/epic` reads next's step with `swarm.sh _step`, which starts nothing.
Two of these can run at once, such as the ends of two board merges.
The later start of a conductor is refused, and its warning quotes why: the conductor `runs already`, or `another swarm.sh conduct is starting` it.
That conductor is working, so there is nothing to run.

**Workspace labels.** herdr's workspaces span every project on the machine, so each label swarm.sh
gives one carries the project's label, joined to the rest by ` · `:

- `swarm-lead · <project>`: the lead's own workspace, and the tab the lead's session runs in.
- `<project> · <epic>`: an epic's conductor, its stories' builders and their review agents. For a
  child epic of a split one, `<epic>` is its `parent:`, so the children share the workspace.
- `<project> · backlog`: the backlog conductor and the one-offs it builds.
- `<project> · lead-agents`: every agent the lead starts itself, such as the HLD co-author, a
  planner or a builder it restarts. Its first agent makes the workspace, and swarm.sh keeps its id
  and label in `.swarm/lead/agents-workspace`, so the workspace is reused while herdr lists it under
  that label, even once its panes are all in other repos' worktrees, whose paths say nothing about
  whose they are; one relabelled is left alone, and a new one made. An agent started outside the
  project, as from a board kept outside the repo, opens there only behind a first pane at the
  project directory, so the workspace stays the project's. In a new workspace that is the
  placeholder's pane, kept open; in a found one it may be a project agent's own pane, such as the
  HLD co-author's. In a workspace with no pane swarm.sh reads for its directory (see below),
  swarm.sh makes one. A new pane goes after the others, so once the first pane is outside the
  project none can be put first. That happens when every pane at the project ahead of the outside
  agent's has closed: the kept pane, or a project agent's own pane once that agent retires. A
  project pane opened later goes after the outside one and does not help. Then the next agent
  started outside the project opens in the lead's own workspace, and swarm.sh says so. It does the
  same when, within a few seconds, herdr gives no list or no workspace, or will not open the pane
  at the project directory. Two first agents started at once share one workspace: the record is
  made under a lock, and the second waits for the first's. A conductor still opens in its epic's
  workspace, and `conduct` refuses an epic named `lead-agents`, or with that `parent:`, as it
  refuses one named `backlog`.

`<project>` is the project directory's name. When herdr already lists a workspace labelled
`<that name> · ...` for another directory, it is the name, a dash and 6 hex characters of a checksum
of the project's path (the hash the backlog conductor's name ends with), so `/a/app` gets `app`
and `/b/app` gets `app-<hash>`. herdr gives a workspace no directory of its own, so a workspace's
directory is that of its first pane in `herdr pane list`: the conductor's or a review agent's, and
in `<project> · lead-agents` a lead agent's, or the pane at the project directory swarm.sh keeps
ahead of a lead agent started outside the project. A
builder's pane in the project's own story worktree (`<project>-wt/<slug>`) counts as the project's;
one in any other repo's (`<repo>-wt/<slug>`) is skipped, since its path does not say whose it is. `conduct` takes a
workspace only when its directory is the project's: one under either form of the project's label, or
one under the bare `<epic>` or `backlog` label an older swarm.sh gave with no other project's pane in
it, so a conductor started before the upgrade keeps its workspace and never takes one another project
shares. Otherwise it makes a new one. A tab record that still lists a live pane in a workspace an
older swarm.sh shared counts as full (see above), so the conductor, its builders and its review
agents open a new tab in the project's own workspace. Labels can still repeat, for example: two
projects of one name that start a conductor at the same moment both make `<name> · <epic>`; a
project inside a folder whose name ends in `-wt` is skipped like a story worktree, so another
project of its name takes the plain label too; and a project's workspace with only its builders
left (in `<project>-wt/<slug>`) has no directory for another project, which makes the plain label
as well. Each still reuses only its own workspace. A workspace left with only other repos' builders
has no directory, so the next conductor makes a second one.
Each herdr call `conduct` makes to find or make its workspace is cut off after 30 seconds, and a list cut off counts as none: `conduct` stops and says herdr gave no workspace or pane list.
`close` and `tidy` find tabs and panes from `.swarm/state`, not from labels, so a relabelled
workspace closes as before.

The first `swarm.sh` command the lead runs in a workspace, once the project is set up, labels that
workspace and its tab (`herdr workspace rename`, `herdr tab rename`) and adds the workspace's id to
`.swarm/lead/workspace`, one line per workspace. The `init` that sets the project up comes before
there is a lead, and `version` and `update` run before swarm.sh looks for a project, so none of the
three labels anything. A later command from any workspace listed there
sends herdr nothing, so a lead that moves to another workspace and back has only the new one
labelled. Each time it labels one, it drops from the record any workspace herdr no longer lists, and
any lead workspace herdr lists with another label; a refused or kept workspace stays recorded while
herdr lists it. Each herdr call it makes is cut off after `SWARM_LEAD_HERDR_WAIT` seconds (default
5). This check runs before the command's own work, outside the deadline `status` and `next` give
their reads: the lead's first `status` or `next` in a workspace can take up to 20 seconds more by
default (four herdr calls), and while herdr hangs on its list, each command from that workspace
waits up to 5 seconds for it. When herdr gives no workspace list, or one without the lead's
workspace (herdr restarting), or a call is cut off, nothing is recorded and the next command tries
again. When herdr refuses a rename, swarm.sh says so once, on stderr, naming the workspace or the
tab alone, and records it, so it does not try again there; the message names
`.swarm/lead/workspace`, which you delete to try again.
When `SWARM_LEAD_HERDR_WAIT` is no number of seconds, swarm.sh says so on stderr and labels nothing.
A lead opened in a workspace swarm.sh
labelled for a conductor or its agents (`<project> · <label>`, or an older swarm.sh's bare `backlog`
or `<epic>`) leaves it that label, says so once and records it as `kept`, so the next `conduct`
still finds it. The same goes for a workspace another project's lead labelled, `swarm-lead · <name>`
with a directory in neither this project nor its board: its label stays, so the other lead's record
stays true. The lead's `<project>` also gets
the hash when herdr lists another lead's `swarm-lead · <that name>` workspace: one the record does
not hold with that label and whose directory is neither in the project nor in its board, so the
second lead of one name gets a label of its own and the lead's own workspaces never count. Two
first commands at the same moment both send
the rename; a record line is lost only when their writes land at the same instant, and that
workspace's next command labels it again. swarm.sh tells the lead the way the plugin's Stop hook
does: a session with no agent's environment (no `SWARM_AGENT` or `SWARM_GH_CALLER`), in a swarm
project, from a folder that is not a worktree. swarm.sh takes its own folder, where the hook takes the session's. A lead whose folder is in no project, such as a board
kept outside the repo, belongs to the project `SWARM_PROJECT` names. Nothing is renamed from an
agent's pane, outside herdr, without herdr's socket (`HERDR_SOCKET_PATH`), by a `swarm.sh` another
one runs (a release's `swarm.sh merge --release` runs `swarm.sh upgrade` for each project with agents), by a command run from one project's
folder for another (`SWARM_PROJECT`), by a test hook (a command starting `_`), or by a command whose
stderr goes to `/dev/null`, as the Stop hook's do, since a refusal said there would be lost.

**`next`'s idle dependency line.** After its step, `next` prints `idle: <story> waits on <dep> but
shares no touches part with it and needs nothing from it` for each blocked story an agent builds,
with no `held_by:`, whose `depends_on` story an agent builds too and is neither done nor in review.
Both must have `touches`. It compares them by part, as `story --strict` does: two entries share a
part when they name the same file and the same part, or a part and a longer one that starts with its words (past a leading `§`, `#`,
"the", "a" or "an"), or both name the bare file. Another part of the same file shares nothing.
An entry on a list file shares nothing (§ Pick the wave).
The
line stays quiet when a word of the story's `needs:` line is the dependency's slug, so
`needs: <dep> (its --flag)` keeps a dependency the check calls over-broad. The lead
either drops the dependency or names it in `needs:` (step 1 of `/swarm-dev:swarm`).
The line comes only when dropping the dependency would leave the story nothing open to wait on.
A story that also waits on an open epic (in its own `depends_on` or its epic's), on a hand step, or on a dependency the check keeps gets no line, since dropping one dependency would start nothing.
So does a story under `swarm.sh hold --lead`, or one whose `stacked_on` parent still holds it.
A story that can drop several dependencies together gets one line naming them all: `idle: <story> waits on <a>, <b> but shares no touches part with them and needs nothing from them`.

**`next`'s idle epic-order line.** `next` also prints `idle: epic <epic> waits on epic <dep> for order only: <n> stories share no touches part with it and need nothing from it, exit: drop <dep> from the epic's and those stories' depends_on in a board PR`.
It comes for an active epic and an open epic `<dep>` in its `depends_on`, less its `parent:`.
No story of the epic that is not done may share a touches part with a story of `<dep>` that is not done, compared as the line above compares them.
Each of those stories an agent builds must have `touches`, or the check cannot tell, and there is no line.
No `needs:` line of the epic's stories may name `<dep>` or a story of it.
`<n>` counts only the stories that would start: blocked, of a kind an agent builds, with no `held_by:`, no `swarm.sh hold --lead`, and nothing else open in their own `depends_on`, their `stacked_on` or the epic's; with none there is no line.
A story in review in the epic's `depends_on` counts as open there, since `unblock` stacks only on a story's own dependencies.
A split `<dep>` gets no line, since its stories sit in its child epics, which the check does not read.
Nor does a `<dep>` with no story left open that an agent builds: one not planned yet, or one left with only an `after:` lead story, which `unblock` counts closed.
A story in review counts as not holding a story's own `depends_on` only when both are in the same repo, since `unblock` stacks only there.
The lead drops `<dep>` from the epic's `depends_on` and from each story's that names it, in one board PR, or names `<dep>` in a story's `needs:` line, which silences the line (step 1 of `/swarm-dev:swarm`).

**`next`'s idle ready line.** `next` also prints `idle: <story> is ready with no build, exit: <exit>`
for a story it would build (`status: ready`, a kind an agent builds, no `held_by:`, and no epic or an
active one) whose build has not started and that has been ready for `queue_minutes`. A build has
started when the story's worktree exists, or an ok `story <slug>` line in events.tsv is no older than
its ready time. A `story/<slug>` branch left with no worktree also silences the line, since
`swarm.sh story` refuses to build over it. The ready time is the newest of the story file's mtime, its board-state file's mtime
and its ok `unblock`, `reset`, `reset:held`, `reconcile` and `close` lines. A later edit restarts the
clock, so the line errs towards silence. The story must also share no `touches` part (by the rule
above) with a running build: a story in review, or one whose build has started (a held stacked
story keeps its worktree). A story it
depends on, or one that depends on it, does not count, since a stacked story starts on its parent's
branch.
A clash with a story in review changes the line, and a clash only with builds not in review silences it (**`next`'s idle clash line** below).
The exit is `swarm.sh tell <conductor> note <file>` while the story's conductor runs (the
epic's, or the backlog's for a story with no epic). It runs from an ok `conduct` line until a close
of its agent or a `report` line, and not while its report file is there (`conduct` removes the last
one before it starts). With none running the exit is
`swarm.sh story --strict <slug>`, which refuses a clash with a builder herdr lists.
A story under the lead's hold (`swarm.sh hold --lead`) gets no line, since no conductor starts it.
The check reads the board, its state, events.tsv and
one git read of the `story/*` branches per checkout that has a story that would get the line, with no
gh or herdr call. A git read that takes more than 5 seconds counts every branch as there and ends git
reads for that run, so the check stays quiet and waits on git at most once.
Because it never asks herdr, a conductor that went with none of those lines and no report (herdr
restarted, it crashed, or its pane was closed by hand) still counts as running. The line then keeps
naming its note, which nobody reads. When a note gets no answer, check the conductor with
`swarm.sh status`: `swarm.sh next` starts a conductor for ready work that has none, or you can run
`swarm.sh story --strict <slug>` yourself.
While a note has sat unread in that conductor's inbox, `.swarm/inbox/<conductor>.md`, for over an hour, the exit is the conductor's restart in place of another note: `swarm.sh close <conductor>, then swarm.sh conduct <epic>`, or `--backlog` for the backlog's.
To judge that, the check also reads the running conductor's inbox, and dates it by its first note's `From <sender> (<time>):` line.

**`next`'s idle clash line.** `next` prints `idle: <story> is ready with no build, waits on <blocker>'s PR (<file:part>), exit: merge <blocker>'s PR, or add it to <story>'s depends_on` for a story the ready line's rules pass but for a clash with a story in review.
The PR can wait hours for its merge, and the ready story waits with it.
`<file:part>` is the first entry of the blocker's `touches` that clashes, or the bare file.
With several such stories in review the line names the first by slug, and names the next once that one has merged.
Merging the PR ends the clash; naming the blocker in the story's `depends_on` stacks the story's build on the PR's branch.
The ready and clash lines come before the dependency and epic-order lines.

**`next`'s idle epic lines.** `next` prints `idle: epic <epic> can start, exit: <exit>` for a draft
or later epic in the current stage that has nothing left to wait on. The current stage is the lowest `stage:` an epic on the board carries, whatever its status. An
epic with no `stage:` is in it, so when no epic carries one, every epic is. An epic whose `stage:` is
not `v<x.y.z>` gets no line. Nothing is left to wait on when the epic's `depends_on` lists something
and every item it lists has left the board or is `done`, or when one of the epic's stories that an
agent builds is `ready`. An active epic whose only open stories are lead `after:` ones counts as done
here, as it does wherever `next` reads a dependency. A later epic with no `depends_on` and no such
ready story waits only on the user, so it gets no line. Nor does an epic with `parent:` set (a split's
children are the user's), one with `unasked_plan:` set (the gate already shows its plan or the user's
decline), or a staged draft (`next`'s `stage` step sets it active once the tag before its stage is
cut, and the gate lists it until then). The epic the step `next` takes names (`plan-epic <epic>`) gets none
either: the lines are for capacity no step uses. `next` and `status` drop that epic's line;
`wait --lead` takes no step, so it prints every such epic's line. The exit is the epic's case: `tell
the user it can start (/swarm-dev:epic <epic>)` for a draft, which nothing plans and only the user
agrees (or, staged under an HLD that grants `epics`, the `stage` step sets active);
`swarm.sh plan-unasked <epic>, then /swarm-dev:plan-epic <epic>` for a later epic with no stories
and its `depends_on` done, planned unasked as the `plan-epic` step does; and `the user's go, then
set it active with agreed: <today> in a board PR` for a later epic whose stories are on the board,
as `/epic` does. `next` also prints `idle: epic <epic>
has no plan running, exit: /swarm-dev:plan-epic <epic>` for an active epic with no stories and
nothing in its `depends_on` holding up its planning, and not built (**A built epic**, above), as the `plan-epic` step judges it, that the step
`next` takes does not name, while no plan of it runs: no `scope-<epic>` tab record (or numbered
`scope-<epic>-<n>` one) in `.swarm/state`, and no open plan board PR (its `_board-scope-<epic>`
worktree). A plan's
record goes when its panes close, so the line comes back for a plan that stopped with no stories and
no PR, and for a full `/plan-epic` run whose panes the lead closed while it waits for the user's
approval, before its board PR opens. A lead story whose `after:` names its epic does not count as one of the epic's stories. An epic
that a rerun of an interrupted `/plan-hld` will overwrite gets no line, as `next` leaves it to that
rerun. Both lines come from the predicates `next`'s steps use, so they read what those read: the
board, `.swarm/state`, the board PR worktrees and, for an active epic with no open story, the board's
history.
An epic under the lead's hold (`swarm.sh hold --lead`) gets no `has no plan running` line (**A held epic** in [reference-lead.md](reference-lead.md#commands)).

**A plan whose lead is done.** When a plan stopped between its lead and its reviewers, the no-plan line says so.
It is then `idle: epic <epic> has a plan whose lead is done with <n> stories, and its reviewers come next, exit: /swarm-dev:plan-epic <epic>`.
It comes when `.swarm/<epic>/lead.json` holds a `stories` list and is newer than the epic's file, and no `codex.json`, `critic.json` or `skeptic-*.json` beside it is also newer than the epic's file.
An older `lead.json` is an earlier plan's and counts for nothing.
When `next`'s step is `plan-epic <epic>`, its why says the same in place of `has no stories yet`, unless a plan of the epic still runs.

**The lead-bottleneck line.** `next` and `status` print one more line after their `idle:` lines when the lead does the work itself:
`lead-bottleneck: the lead has worked <N> min since the last start or hand-off; <M> agents idle; nothing startable, exit: hand the work off by Where each job goes in /swarm-dev:swarm: a one-off story with fix: true or its issue, or a survey agent through swarm.sh agent`.
It shows when all of these hold:
- The lead's session has worked more than 20 minutes since the newest ok `story`, `restart`, `escalate`, `review-agent`, `conduct` or `agent` line in `events.tsv`, from any pane. That is a builder (a new one, a restart or a step-up onto the next model), a review agent, a conductor, or a planning pass or a `survey` agent the lead handed work to (`commands/swarm.md`, **Where each job goes**).
- No story is startable: the step `next` takes starts nothing (it is not `fix-main`, `no-agent`, `conduct`, `resume`, `story`, `plan-epic` or `plan-hld`), and no `idle:` line names a story or epic to start. The findings offer (`idle: "<project>"`) does not count.
- The lead is not on its own work: the step is not `retro`, `release`, `stage`, `hld`, `collect` or `escalated`.
- No later line of the step names one of those as `also: <step>`, as a conductor's `wait` does with a due retro or release (`also: retro v<x.y.z>: ...`, `also: release ...`).
- At least one agent in the project's panes, a conductor or any other, is idle or done as herdr reads it.

The lead's pane is the pane of the newest `lead-stop` line with `role=lead`, which the lead's Stop hook writes at each turn end.
With no such line, as with `lead_stop = off`, it is the pane that runs `next` or `status`, when no agent runs it.
A `lead-stop` line with target `superseded`, a superseded session's, does not count.
When the lead's pane is that line's pane, the lead's pane goes back to the pane that runs `next` or `status`.
Its working time is read from two sources: the `events.tsv` lines that pane wrote, and the session log herdr names for that pane.
Of the log, only work counts: assistant messages and tool results.
Prompts, background task notifications, and the synthetic messages, compactions and meta entries Claude Code writes itself do not count.
Each gap of 5 minutes or less between two of those times counts as work, and a longer gap is the lead waiting.
The lead must also be working now: its last activity is under 5 minutes old, and its turn is under way.
The turn is over when the session log's last entry of work ends it, or when the newest of the lead's activity is a `lead-stop` line that allowed the stop.
So the line goes as soon as anything starts, and it never shows while the lead waits on the user.
It reads only the last 2 MB of `events.tsv` and the last 4 MB of the session log, so a lead whose work is older than that shows fewer minutes.
The check is advisory: when it cannot read a file, it prints a warning on stderr, and `next` and `status` go on.

**The agents' environment.** herdr starts each agent in a pane's shell, which holds everything you
exported. Before the agent starts, swarm.sh has that shell replace itself, through `env -i`, with
`zsh -f` (no rc file runs) holding only:

- `PATH`, `HOME`, `TERM`, `USER`, `LOGNAME`, `TMPDIR`, `LANG` and the `LC_*` variables;
- where logins, config and logs live: `CLAUDE_CONFIG_DIR`, `CLAUDE_PROJECTS_DIR`, `CODEX_HOME`,
  `GH_CONFIG_DIR`, `GIT_CONFIG_GLOBAL`, `GNUPGHOME` and the `XDG_*` directories;
- the session bus, `DBUS_SESSION_BUS_ADDRESS`, through which `gh`'s keyring token and
  `git-credential-libsecret` reach the Secret Service on Linux;
- for a push: the ssh agent's `SSH_AUTH_SOCK` and `GIT_SSH_COMMAND`;
- for a proxy or an intercepting CA: `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY` and their lowercase
  forms, `SSL_CERT_FILE` and `NODE_EXTRA_CA_CERTS`;
- which provider and model Claude Code uses: `CLAUDE_CODE_USE_BEDROCK`, `CLAUDE_CODE_USE_VERTEX`,
  `CLAUDE_CODE_USE_FOUNDRY`, `ANTHROPIC_MODEL`, `ANTHROPIC_SMALL_FAST_MODEL`, `AWS_REGION`,
  `AWS_PROFILE`, `CLOUD_ML_REGION` and `ANTHROPIC_VERTEX_PROJECT_ID`;
- swarm.sh's own `SWARM_*` settings, with `SWARM_PROJECT` as the project's absolute path, so the
  agent's own `swarm.sh` finds the same project and settings from any directory;
- `SHELL`, set to that zsh; `ZDOTDIR`, set to the agent's own `.swarm/zdotdir/<agent>`; and
  `GPG_TTY`, set to the agent's own terminal, so pinentry asks there and never in yours. swarm.sh
  makes the `ZDOTDIR` afresh, 0700, at each launch, with only a `.zshenv` and a `.zprofile` that
  put back the `PATH` a login shell was given once `/etc/zprofile` has run (on macOS, its
  path_helper puts `/usr/bin` and `/bin` first), and removes it when `swarm.sh close` closes the
  agent;
- `HERDR_ENV=1`, and those of herdr's own variables for the pane that the pane has.

The others take swarm.sh's value, when it has one, except herdr's, which come from the new pane. A
story's `env: [NAME, ...]` adds those names for its builder, whether `story` starts it or a conductor
restarts it with `swarm.sh agent`. A conductor gets the names of its epic's open (`ready`, `blocked`
or `review`) code, docs and chore stories (for `conduct --backlog`, those with no epic), so the
builders it starts can receive them; a `lead` story's names stay with you. A conductor has only the
names its stories had when it started: for a story added later with a new name, restart it with
`swarm.sh conduct <epic>`, which its refusal names.
`conduct` also refuses when it cannot read a story's `epic:`, or the `status:` or `kind:` of a story in its epic, and names the file it could not read, such as a board-state file.
Each value comes from the session that runs
`swarm.sh`. `story`, `agent` and `conduct` refuse, before anything starts, an `env:` that is not a
one-line `[A, B]` list, a name that is not `[A-Z_][A-Z0-9_]*`, a name that session does not have,
and a reserved name: one from the list above or starting `LC_`, `SWARM_`, `XDG_` or `HERDR_`; the lead's
own Claude Code session's (`CLAUDECODE`, `CLAUDE_CODE_*`, `CLAUDE_PID`); and one that loads code
into what the agent runs (`BASH_ENV`, `ENV`, `DYLD_*`, `LD_*`). No value goes through a command line:
swarm.sh writes them to a 0600 file under `.swarm/launch/`, which the pane's shell runs and which
deletes itself, so the pane's scrollback shows the launch line with no value in it. swarm.sh then
waits up to 60 seconds for that shell to print that it has the agent's environment, and never starts
the agent in a pane where it did not. If the shell misses that wait, or herdr refuses twice to type
the line, a start that nothing else retries (`swarm.sh agent`, `conduct`, a step-up, a restart that
starts a fresh builder, the fallback reviewer) gets one more try: swarm.sh closes the pane, prints a
line on stderr saying the start is tried once more in a fresh pane, and runs the same steps there. A
second miss stops the start, as before. A restart that resumes the builder's session gets no retry
and stops at the first miss. Each retried start logs one `start-retry` line in events.tsv, `ok` when the fresh
pane saved it, and `flow`'s `start_failures` section counts these lines. A pane that cannot be closed
may still be open, so in that case the start stops at once and opens no second pane. `story` and
`review-agent` starts skip this retry, since they already start again on their own, up to 3 starts.

Under load, herdr can refuse a step of a start because it finds no agent or pane yet, and every start, `story` and `review-agent` included, tries that step again.
When herdr refuses `herdr agent start` as `pane_not_found`, `pane <id> not found` or `agent_not_found`, swarm.sh tries it up to twice more in the same pane, 3 seconds and then 6 seconds later.
When herdr refuses the brief as `agent_not_found` or `pane_not_found` and has sent nothing yet, swarm.sh sends it up to twice more, with the same waits.
Each of these retries prints a line on stderr with its wait.
A third refusal stops the start with the same message as before.
Any other refusal of `herdr agent start` still gets one retry, and a tell still fails at the first refusal.

`agent_env = NAME ...` in `.claude/swarm/config` adds names for every agent of every role: the HLD
and epic co-authors, planners, conductors, builders and review agents. A restart keeps the names.
`swarm.sh upgrade` gives them the values of the session that runs it. When herdr restores a pane, the
values come from that pane's new shell, since swarm.sh never writes a value to disk. So a key you
export only in the session that started the agent is gone after a herdr restore; export it from your
shell's startup files to keep it there. This is how a provider key that does not pass on its own
reaches agents: another provider's secret, say, or `ANTHROPIC_BEDROCK_BASE_URL`. Foundry's and
Bedrock's keys and model pins pass without it; see the exception below. Each value comes from the
session that starts the agent. A name that session does not have is skipped with a warning, so the
same board still runs from a session without the provider. When the config loads, `swarm.sh` refuses
a name that is not `[A-Z_][A-Z0-9_]*` or is reserved, by the same rules as `env:`, and names the line.

By default, a login read from the environment does not reach an agent either: `ANTHROPIC_API_KEY`,
`CLAUDE_CODE_OAUTH_TOKEN`, `OPENAI_API_KEY`, or a `GH_TOKEN` for `gh`. A story can name
`ANTHROPIC_API_KEY`, `OPENAI_API_KEY` or `GH_TOKEN` for its builder (never a `CLAUDE_CODE_*` one).
Agents with no story of their own (planners and review agents, and conductors beyond their stories'
names) get one only when `agent_env` names it, and then every agent gets it. Otherwise, log in
through each tool instead: `claude` then `/login`, `codex login`, and `gh auth login`. On Foundry, Bedrock or Vertex, the provider and model
selection above passes from the session that runs swarm.sh, or can go under `env` in
`~/.claude/settings.json`, which every Claude Code session reads. The credentials come from the
provider's own login or profile files (`aws sso login` or a profile in `~/.aws`,
`gcloud auth application-default login`). An exported secret such as `AWS_SECRET_ACCESS_KEY`
reaches agents only when `agent_env` names it. Foundry and Bedrock are the exceptions. Foundry's
endpoint and key exist only in the environment, so when `CLAUDE_CODE_USE_FOUNDRY` is `1` or `true`,
every agent also gets the session's `ANTHROPIC_FOUNDRY_*` and `ANTHROPIC_DEFAULT_*_MODEL` variables,
with no `agent_env` line. When `CLAUDE_CODE_USE_BEDROCK` is `1` or `true`, every agent gets the
session's `AWS_BEARER_TOKEN_BEDROCK` (Bedrock's API key) and `ANTHROPIC_DEFAULT_*_MODEL` variables the
same way. Without them an agent on Bedrock hangs at its first request. `AWS_ACCESS_KEY_ID`,
`AWS_SECRET_ACCESS_KEY` and `AWS_SESSION_TOKEN` are not passed: profile and SSO logins reach agents
through `HOME` and `AWS_PROFILE`, and a long-lived exported secret stays opt-in through `agent_env`.

Because `SHELL` is zsh and `ZDOTDIR` is empty, every shell an agent starts later, such as Claude
Code's Bash tool and codex's commands, reads none of your `~/.zshenv`, `~/.zprofile`, `~/.zshrc`,
`~/.zlogin`, `~/.bashrc` or `~/.bash_profile`, even when your own shell is bash. Only the system
files in `/etc` (`zshenv`, `zprofile`, `zshrc`, `zlogin`) still run, and a login shell's `PATH` is
put back as it was given after them.

**Agent names past 32 characters.** herdr refuses an agent name over 32 characters, so swarm.sh cuts every name to its first 32, and two names that share those characters share one herdr agent.
Every agent start refuses, starting nothing, when another agent of the project runs under its cut name with a different full name: `agent`, `story`, `review-agent`, `conduct`, `step-up` (`--resume` too), `restart` and codex-review's fallback reviewer.
The refusal names the command, both full names and the limit, and comes before the start frees the name, so an idle agent of the other name is never retired for it.
A conductor's tab record holds the word `conductor`, so a conductor is checked under its full `conduct-<epic>` (the backlog's under its own name), and its holder's full name is read from the label of the holder's tab.
Two names within 32 characters are never cut, and start as before.

**Board state.** swarm.sh keeps the front-matter keys it writes (`status`, `prs`, `attempts`, `kind`,
`escalated_from`, `held_for`, `held_by`, `kept` and `protected`) out of tracked story and epic files. `review`, `unblock`,
`close`, `reset`, `reconcile` and `conduct` write them as `key: value` lines to
`.swarm/board-state/stories/<slug>` or `.swarm/board-state/epics/<slug>`, so a story and an epic with
the same slug keep separate state, and `git status` in the main checkout stays clean.
`story` also writes `stacked_on` there, for a story that `stack_on_clash` stacks on a story it clashes with (**Stacking on a clash.**).
Every command
reads a key from that file first and from the item's front matter second, so a key with no line
there, as on an existing board, reads from the file. A line
with no value clears the key, and swarm.sh writes no line that would only repeat the file's value.
Beside each line it keeps a `<key>@base:` line with the file's value at the time.
Once the file's value differs from that (a board PR set the epic `later`, say), the file's value is
read, and the next write to the item drops the old line. A write holds the item's lock, a
`<slug>.lock` directory beside its state file, so two commands writing one item at once keep both
changes; a command that finds the lock still there after 10 seconds stops and names it, as one
does when a state file cannot be read or written.
The lock holds a `holder` file naming the pid that took it, when, and its swarm.sh command and arguments.
A lock whose holder no longer runs, or one with no `holder` file older than that wait, was left by a writer that died.
The next write removes it, says so on stderr, logs `board-lock <lock> stale (pid <p>, swarm.sh <command>)` and takes it, so the line names who left it.
A lock whose holder still runs is never taken, however old.
A writer killed while it removes a lock left behind can leave `<slug>.lock.clear`, and then no write removes that lock: a write that waits on it names the `.clear` on stderr, for you to remove.
`agents.tsv`'s lock, `.swarm/reconcile.lock` and fix-main's locks work the same way.
The escalated block `close` writes for the lead is in `.swarm/escalated/<slug>`. Taking an item's file
off a board outside the repo (`reconcile`, `finish` or `drop`, which move it to `done/`) deletes its state file
and escalated block too. `reconcile` also deletes them when an item's PR marked it `done`, and, on
a board in the repo, for each story or epic a commit deleted (its PR or a board PR), whether
reconcile pulled that commit or you did: the file is in neither `HEAD` nor the main checkout. A story
there still in review whose PR gh cannot read, or whose builder's pane could not be closed, keeps its
state until a later reconcile can finish it (§ Merging). When gh can never read that PR (its repo
deleted or renamed, a bad URL), reconcile says so each time: remove
`.swarm/board-state/stories/<slug>`, and `.swarm/escalated/<slug>` if it is there, by hand. A file removed only by hand, or never committed, keeps its state.
A person can still edit a tracked story file in the main checkout, for example to add a **From review**
item. On a board in the repo, a builder reads its story from its worktree, which starts from
`origin/<base>`, so it would never see that edit. `swarm.sh story` therefore refuses a story whose file
there has an edit `origin/<base>` lacks, uncommitted (staged or not) or in a local commit. It refuses
before any worktree or branch exists, and names the file. Land the edit with `swarm.sh board-pr` (or
push it), then start the story again. The check merges the main checkout's copy into origin's, from
their merge base. A main checkout that is only behind origin passes. An edit origin already has
passes too, even under another commit with later changes. So does an edit to only the keys above,
which an older swarm.sh wrote into the file. A story in a sibling repo is not checked, nor is an untracked
one (a fix-main story, which `internal/fixmain` writes), since its builder reads the board's own copy.

**Pick the wave.** Only `ready` stories that do not clash. Two stories clash only when their
`touches` name the same file in the same repo and the same part (`file:part`) or a part and a longer one that starts with its words, or when both name
the bare file. A bare file does not clash with a part of it. A part's words are compared past a leading `§`, `#`, "the", "a" or "an", so `x.md:merge queue` and `x.md:merge base` do not clash. Otherwise both build at once, even in the same file: git merges edits to
different parts of one file, and a story names the functions it changes.
A ready story that waits `queue_minutes` or more on a clash with a story in review gets an `idle:` line naming that PR (**`next`'s idle clash line** above).
Two entries that both name a list file never clash, whatever their parts, since `swarm.sh merge` keeps both sides of a conflict in one: a `.tsv` file right under `docs/port/`.
The set is the one merge uses ([reference-merging.md § Merging](reference-merging.md#merging), base merge conflicts in list files).
Every other file clashes as above, including `bin/swarm.sh:CONFIG_KEYS` and the settings tables.
A builder whose PR
conflicts with its base merges its base in, resolves it, reruns the tests and pushes; a conflict
never sends a story back to `ready`. A builder merges the base in only on a conflict or when a
swarm.sh line says to (a Stacked line, a merge refusal, a nudge), never just because the base moved:
`swarm.sh merge` brings the base in itself at merge time, and each merge-in reruns CI.
After a merge of the base that git made clean, with no change of its own, a builder pushes at once and waits on CI with `wait-pr`, running no local test.
It runs local tests only for the files it changed, such as a conflict it resolved.
The builder's brief, the restack nudge, a conductor's Stacked-line nudge to merge the base and every conflict nudge carry that rule, from `swarm.sh _stack-text push <base>`.
The conductor sends a nudge to merge the base in as a `nudge` tell, which is not a
review round, and starts a builder in the story's worktree when the one it had was closed after
`swarm.sh review`. The conductor sends every nudge to a builder that its brief names as
`swarm.sh wait --stall --idle <slug> && swarm.sh tell <slug> nudge <file>`, run in the background,
and the lead every nudge to a builder that `/swarm-dev:swarm` names as
`swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>`, without `--stall`, so its wait never
logs a stall or steps up a build a conductor owns. On a builder's wait (not a conductor's or a review
agent's), `wait --idle` exits 0 only when it prints `idle` or `done`, once the builder's turn is over. Where a plain `wait` would exit 0 on anything else (`auth`,
`waiting`, `gone`, `stepped up:` or `stepping up:`), it exits 5. So the tell never reaches a builder at
work, and a wait that times out, stalls, steps the build up or prints `stuck:` sends nothing. The
sender deals with what the wait printed and sends the nudge again the same way. The conductor's wait
is its one wait on that builder.
A builder's `wait --idle` reads its turn as over the way `tell` does: its session log ends on a reply that ended the turn, or herdr reads it done or idle with only `swarm.sh` waits live.
So the wait prints `idle` at once for a builder at its prompt with a test running in the background, even while Claude Code still lists its session busy.
A builder mid tool call stays busy.
Work that edits a shared file (`AGENTS.md`, root config, schemas, hygiene scripts) is done by the
lead, alone.

A wave only sees its own epic, so `story` also looks across epics. Before it makes anything, it
compares the story's `touches` with those of every story in another epic (a story with no epic
counts as another). If one of them is open (in review, or `ready` with its builder open) and touches the
same part (or one that starts with it) of a file, or both name the bare file, `story` prints `warning: <other> (epic <e>) is open and touches <entry>;
start <slug> after it merges` and starts the story anyway. `story --strict` refuses instead, naming
the other story, and leaves no branch, worktree, pane or brief behind. It also refuses when herdr
cannot list its agents or the board's `touches` cannot be read, where plain `story` warns that it
cannot tell. Then nothing is known to be open, so the message says to retry the story, not to wait
for a merge. `--strict` may come before or after the slug. Conductors always pass
`--strict`.
`story --strict` also refuses a slug that starts with `fix-main-`, unless swarm.sh wrote it as a fix-main story: the slug is `fix-main-<short sha>`, and `events.tsv` has the `main-red` line for that sha.
git ignores `<board>/stories/fix-main-*.md` in the clone, so a planner's story with that prefix never reaches a commit.

With `max_load` set, `story --strict` also refuses while the machine's 1-minute load per core, with each build started in the last minute counted in, is over it, naming the load and those starts (reference-models.md § Settings).
The conductor logs a `hold` line for the story with that load, and starts it in a later wave, once the load has dropped.
With nothing of its own running to end a wave, it waits 5 minutes and tries again.

**The login check.** Before it makes anything, `story`, with or without `--strict`, checks each login the builder needs that a command can check.

- gh: `gh api --hostname github.com --include rate_limit`, which costs nothing of GitHub's limits. GitHub's 401, or gh's exit 4 for no login, is a bad login.
- Claude: `claude auth status --json`, where only `loggedIn: false` is a bad login. It asks no network, so a login the server has ended still passes, and the agent then stops on it.
- On Bedrock, Foundry or Vertex it checks gh alone, since no command checks their key or token without sending it.

Each check runs in the environment the builder will get, so a `GH_TOKEN` that only your session has does not count, and one that `env:` or `agent_env` names does.
A bad login refuses the start: `<slug> was not started: the <gh|Claude> login has expired or is missing, exit: <gh auth login|/login>, then start it again`.
With both bad, it names each with its exit.
The refusal makes no worktree, branch or pane, and counts no attempt.
A check that finds no network, gets an error from GitHub or has no answer in 10 seconds stops nothing: `story` prints `<slug>: the <gh|Claude> login could not be checked, which does not stop its start` and goes on.
`.swarm/logins` has one line for each login that stopped a build: its name, a tab and the time of the first refusal (UTC).
When the refused story has an `env:`, a tab and the story's slug follow, so a later check runs with those variables too.
A start whose check passes takes that login's line out, and a check that got no answer leaves it.
So does a start on Bedrock, Foundry or Vertex for Claude's line, since no build there uses that login.
While the file has a line, `swarm.sh status`, `swarm.sh waits` and the polls of `wait --lead` run that login's check again too ([Commands](#commands)).
While the line is there, `swarm.sh status` and `swarm.sh waits` list the login, and `wait --lead` notifies you of it once.
`story` prints and keeps no other word of what gh or Claude Code says, since both name your account.
On this refusal a conductor starts no other story, and tries the same one again every 5 minutes until you have logged in.

A `<file>:<part>` entry matches an entry in the same file whose part has the same words, or where one part's words start the other's, past a
leading `§`, `#`, "the", "a" or "an".
So `docs/method.md:§ Building` matches `docs/method.md:Building` and `docs/method.md:Building waves`, and `docs/method.md:merge queue` does not match `docs/method.md:merge base`.
A
file-only entry matches only another file-only entry for that file.
An entry on a list file matches none (§ Pick the wave).
An entry with no `/` or `.` before its `:` names a fn in the previous entry's file and
repo, so `bin/swarm.sh:config defaults, CONFIG_KEYS` covers `bin/swarm.sh:CONFIG_KEYS`. When the
entry's own repo (its prefix, or the story's `repo:`) has a file of that name, it is that file
instead, so `Makefile` or `Makefile:lint` after another entry still matches. A `<repo>: ` prefix sets the entry's repo, and otherwise the
story's `repo:` does; the same file in another repo does not match. Parentheticals are dropped.

**Stacked builds.** A story need not wait for its parents to merge. `swarm.sh unblock` also readies
a blocked story that has no build yet (no worktree, no `story/<slug>` and no `origin/story/<slug>`) when each `depends_on` slug
is finished or is an open story in the same repo with an open PR (in `review` with a `prs:` line, or
one that `gh pr list --head story/<p>` finds), and prints `ready: <slug> (stacked on <parents>)`. A
parent that is blocked, has no open PR or lives in another repo keeps the story blocked, and so does
a gh failure. A story that only an old build keeps from starting stays blocked too, printed as
`not stacked: <slug>` for the lead.
`story` takes each parent's branch from its open PR: the one on `story/<p>`, or one its `prs:` line names, and the newest when more than one is open.
When the parent's PRs cannot be told apart (two opened in the same second, or a PR that cannot be read), `story` names every PR it found.
If a parent has no open PR, its PRs cannot be told apart or its branch cannot be fetched, the story goes back to `blocked` and nothing is made.
Otherwise the worktree starts at
the first parent's branch with each other parent's branch merged in, events.tsv gets a
`stacked <slug>` line (`ok (on <parents merged in>)`), and the brief says to open the PR against
the base with `Merge after <parent PR URLs>` in its body. A parent whose branch conflicts with one
already merged in is left out: `story` aborts that merge and goes on, so the worktree stays on the
parents merged so far. The stacked line then reads `ok (on <merged>; left <p>: conflicts with <q> in
<files>)`, and the brief names `<p>` too. `<p>`'s code reaches the child through the base once its PR
merges. Until then the child's Stacked line never says to merge `<p>`'s branch, since that merge
conflicts; once it merges, the line to merge `origin/<base>` covers it. Any other failed merge
(unrelated histories, say) fails, naming what the parent was merged into and git's reason, and
leaves no worktree or branch. The overlap check skips a story's own
parents and its own children, so neither holds the other back under `--strict`. While a parent is
still on the board, `swarm.sh review` holds the child: it sets it `blocked` with `held_by: <parents>`,
keeps its `prs:` line, builder, worktree and branch, puts nothing in review, and exits with
`held: <slug> waits for <p> to merge`, pointing at the child's Stacked line for what comes next. A held child still counts as open in the overlap check, since
its PR is. The child's review agent, which ran that review, stops there, and the child's builder
stays open. When a parent's branch moves, the conductor tells the child to merge it in, unless `story` left that parent out. A held child
is readied again only once every parent has finished, as `ready: <slug> (held: merge origin/<base>,
review again)` while its worktree is still there. With the worktree gone it is readied plainly,
without `held_by:` or the `prs:` line, and `story` builds it fresh. A parent squash-merges, so its
commits reach the base under new hashes: the child's builder (a new one in its worktree, when it was
closed) merges `origin/<base>`, and the child is reviewed again. `swarm.sh status` prints the same
instruction as the child's Stacked line, and the conductor acts on that line alone; a
`could not check` line there means nothing is known yet, never that the base is in. A review that
passes clears `held_by:`, and so does clearing the build (a counted, impossible, paused or
cleared-on-error close), which also drops the `prs:` line the hold kept. `story` refuses any story
whose worktree or branch already exists, and points a held one at its Stacked line.
A held `review --head <sha>` of one PR also writes `.swarm/review-held/<slug>`, which names the PR, the full reviewed head and the parents.
A held review with no `--head` writes no record.
The next review of the story that passes removes the record.
Parents always merge first: you are never handed a child before its parents, and `swarm.sh merge`
refuses one too, since it merges only an item in review.
A parent's merge restacks each stacked child once.
When reconcile sees every PR of a parent merged (in `swarm.sh merge`, or run by itself), it looks for the stories stacked on it.
A story is stacked on it when it is ready, blocked or in review, its `depends_on` names the parent, and its open PR's body says `Merge after` one of the parent's PR URLs, matched as a whole word.
A fork's PR on a branch of the same name does not count.
With the child's builder open, reconcile tells it, as a nudge, to pull its branch, fetch and merge `origin/<base>` in, keep its own changes, re-run its tests and push.
In a repo with a `go.mod`, the nudge also has the builder run `go build ./... && go vet ./...` after the merge and before the push, since a story merged since the branch started can declare a name the branch declares too.
Reconcile prints `restacked: <slug> <PR URL> (parent <p> merged): told <slug>`, and the conductor's review rule then starts the review on the new head.
With no builder open, a base it cannot read, or a tell that failed or that a newer nudge replaced, reconcile prints why, and `wait --lead` lists the child as `restack: <slug> <PR URL> (parent <p> merged), exit: ...` ([reference-lead.md § The lead](reference-lead.md#the-lead)).
`.swarm/restack/<slug>` records each merge handled, so a reconcile that sees the same merge again does nothing.
A PR that gh cannot read, or not within 60 seconds (`SWARM_RECONCILE_READ_WAIT`), is skipped with a line saying so, and the child's Stacked line still says what to do.
A conductor that reads the same Stacked line may nudge the builder too; the nudge says that a base already merged in needs nothing more.
Every builder's brief says to merge no other story's branch, not even a parent's its branch starts on, unless a Stacked line or a restack nudge names it.
A parent's code reaches the child through the parent's own PR, and an unmerged parent's branch merged in holds the dropped-lines check until that parent merges.
The guard refuses a builder's `git merge` or `git pull` of another story's branch, with or without a remote in front, unless the child's Stacked line, a restack nudge or the child's `depends_on` on the base named that branch ([reference-merging.md § Merging](reference-merging.md#merging)).
`.swarm/stack/<slug>` records the branches named: a stacked start writes the parents it merged in, never one it left out.
Reconcile adds the parent when it sends the restack nudge, if the story already has a record.
Reconcile also adds a parent that a merged board edit gave a started story's `depends_on`, when it pulls that edit into the main checkout.
It adds the parent only while parent and child are both open on the board and the child has a record, and prints `late parent: <slug>'s depends_on on the base names <p>, ...`.
An edit that is not on the base adds nothing, and neither does a parent the start left out for a conflict.
No Stacked line in `swarm.sh status` names such a parent, since those lines come from the build's start: tell the builder to merge `origin/story/<p>` yourself.
A start on the base writes an empty record, so no parent from an earlier build stays allowed.
A story with no record, built before the guard existed, may merge any branch.
The base, the builder's own branch and any branch that is not a story's are always allowed.

**Stacking on a clash.** With `stack_on_clash = on`, a story need not wait for a story it only clashes with.
A ready story with no open `depends_on`, no `held_by:` and no build yet looks at the stories whose `touches` clash with its own, in any epic, leaving out its parents and children.
When exactly one of them is running (in review, held, or ready with its build started), and that one is in the same repo, ready or in review, with an open PR, the story stacks on it.
`swarm.sh unblock --startable` then prints `startable: <slug> (stacked on <p>)`, and the conductor's brief says that clash no longer holds it back.
`story` writes `stacked_on: <p>` to the story's board state, skips `<p>` in the `--strict` overlap check, and starts it as a stacked `depends_on` build, with `Merge after <p's PR>` in its brief.
Every rule above then reads `<p>` as a parent: `review` holds the child until `<p>` merges, `unblock` readies it, and reconcile restacks it.
A clash with two or more running stories, or with one whose build has no open PR yet, waits as with `off`.
The trade is a later merge of the base for less waiting.
Try it on one epic first, and compare its clash holds and merge-ins per PR (`swarm.sh flow`, `merge_ins`) with the epic before it.

```bash
swarm.sh story [--strict] <slug>   # worktree on story/<slug>, a pane, the agent, its brief
swarm.sh wait <slug>       # in the background: returns when it settles
swarm.sh wait --until-report conduct-<epic>   # in the background: returns when the conductor reports
swarm.sh watch             # in the background: returns when a story PR needs the lead
```

`wait` returns when the agent's Claude session reports `idle`, `waiting` (printed with what it
waits on, such as `waiting: permission prompt`) or `gone` (its session has no entry in `claude agents
--json`, or one with no status: the process exited), which can be early. herdr is only the wake-up, in
slices of a minute (`SWARM_STALL_POLL_MS`); after each wake or slice `wait` reads the session once, and never
herdr's word for it.
A plain `wait <slug>` also prints herdr's `done` or `idle` and exits 0 once the agent's turn is over with nothing live, as `wait --stall` does, even while Claude Code still reads the session as busy.
A background task that still runs, such as the builder's own test run, keeps a plain `wait` going.
For one slice after `wait` sends its own nudge or resume, a plain `wait` does not check for this, since the session log may still end on the turn before.
With herdr's socket (`HERDR_SOCKET_PATH`), `wait` sits out the slices on herdr's event stream in its own process.
It starts no process in a slice where herdr gives no word, and each read it makes says the full read would end nothing.
Those reads are Claude Code's session file (busy), the pane's record (changed under `stall_minutes` ago), the pane's screen (no usage limit) and, on `wait --stall`, the story still on the board and the builder's age under `stall_minutes`.
herdr's `agent.get` must also still name the agent in its pane.
On `wait --idle`, the session log must also not end the turn.
On `wait --stall`, it must not end the turn on a question.
At the end of any other slice `wait` reads the session and runs its checks as before.
The binary reads the pane's screen each slice and keeps the pane's clock by the same checksum `wait` keeps.
When `wait` then reads that same screen, it takes the binary's time for the pane's last change, so a change the binary saw, even one changed back, is not timed from the slice that handed back.
With no socket, on `wait --past`, or when the stream fails, herdr's `agent wait` wakes every slice instead.
A session Claude Code gives no state for (`unknown`, or the list call failed)
is waited on, said once on stderr. At the timeout `wait` prints the last state and exits 1, and so
it does at once when herdr's wait fails other than by timing out and the session has not settled.
`wait`'s pane reads, herdr's `agent wait`, the usage-limit keypress, the pane process-info reads, the gh reads (the nudge's PR count, a stalled builder's PR updates, `--past`'s PR head) and the `git log` and `git status` reads of the worktree each have a time bound, so a call that never answers cannot hang the wait or the agent waiting on it.
A herdr read or send gets 10 seconds, herdr's `agent wait` 10 seconds past its own `--timeout`, a gh read 30 seconds at most and a git read 10 seconds.
A call cut there counts as one that failed: an empty pane read, no PR update, a push not seen yet, or a herdr wait that failed.
A conductor is idle whenever it waits on its own builders, so `wait` on one holds until its report
exists, its session is waiting or gone, or its login expired. `wait --until-report`, which
`/swarm-dev:swarm` runs, does that with no timeout: an epic that takes more than an hour is not cut
short. It takes only a conductor's name and fails on any other.
`wait --idle` on a conductor also returns, report or not, once herdr reads it done or idle, its session log shows its turn ended and no background task is live there (a `swarm.sh watch` counts as live).
It prints `idle`, or herdr's `done` or `idle` when Claude Code still reads the session busy or gives no state for it.
Such a conductor writes no report until someone prompts it.
`wait [--stall] --past <sha> <slug>` waits on a story's builder whose PR was at `<sha>`, such as a
builder the review agent sent findings to. It ends every way `wait` ends, and also prints
`pushed <new sha>` and exits 0 on the first poll where three things hold. The story's worktree is at
a commit other than `<sha>`. The worktree has no uncommitted changes (`git status --porcelain` prints
nothing). The PR's head is that commit, so it was pushed, not only committed. `wait` reads the
worktree with git on every poll, and asks for the PR's head (`gh pr view --json headRefOid`) only on
a poll where the worktree has moved and is clean, so a quiet poll makes no GitHub call. A push made before the
wait starts ends it on its first read. A builder `wait` follows through herdr (no recorded Claude
session) gets the same check. `--past` refuses a `<sha>` that is not 40 hex characters, a conductor,
a review agent, `--until-report`, `--lead`, and a name with no story file on the board or no
worktree. A refused wait waits on nothing.
`wait` tells a conductor from a builder whose slug starts with `conduct-` by the role on the name's newest `.swarm/agents.tsv` line, and takes a `conduct-` name with no line there for a conductor.
`swarm.sh close` tells them apart the same way, so such a builder closes on the first try, with no busy or Finish PR check and no epic's tabs closed.
A codex agent, or one with no recorded session, is waited on through herdr's status. `wait`
listens on herdr's event stream (the socket at `HERDR_SOCKET_PATH`, which herdr sets in every pane)
and returns the moment herdr says the agent is `idle`, `blocked` or `done`, or `gone` when its pane
closes or exits. With no socket, or a stream that fails, it falls back to herdr's `agent wait` for
the rest of each slice. A builder
whose session goes idle while its story is `ready` and has no open or merged PR (a closed one is an
earlier attempt's) has stopped early, perhaps on a failed request, and nothing else would wake it. `wait` tells it
why ("you are idle and story/<slug> has no PR") and waits again, up to three times. Nudges are at
least a slice apart unless the session turns busy in between. If herdr cannot deliver a nudge,
`wait` stops there and returns idle, and logs nothing for it. With `goal` on, `wait` nudges no builder, whatever its session log shows: a nudge would bury the reply and the goal entry the conductor reads the cause from, so `wait` returns idle and the conductor reads why it stopped. Only code, docs and chore stories are
nudged, never a conductor or a planner, and a gh or git call that fails counts as a
PR. An idle agent whose transcript (its session's `.jsonl`, the file flow's `cost` section reads) ends on Claude
Code's "Login expired · Please run /login", with no message sent to it since, is never nudged or
waited on: `wait` prints `auth` at once,
with a line on stderr naming it, for a builder and a conductor alike. Only the user's `/login` clears
it. Once they have run it, tell the agent to resume (`swarm.sh tell`), and a conductor tells the same
to each builder whose `wait` printed `auth`.
A turn can also stop on an API error while the session still reads busy, because background shells
the agent opened are still running. When herdr says the agent is `done` or `idle` and the last thing
in its pane is Claude Code's own error line (`⏺ API Error: ...` or `⏺ API Error (<model>): ...` at the left margin, with no reply or
submitted prompt after it; the input box, which may hold a suggestion, is not read), `wait` sends it "Your last turn stopped on an API error; carry on where you
stopped." and waits again. It logs each one as a `resume` line, not a nudge, conductors included. After three such stops
in a row (a turn that ends any other way resets the count), or if the message is not taken up, `wait`
prints `stuck: api error` and exits 4. A pane that still shows the old error after a resume (the
message has not shown yet) is no new stop. An idle session still on that same pane a slice later
never took the message up. With `goal` on it never resumes a builder: it returns
`stuck: api error` at once, so the transcript still ends on the error for the goal rule. A conductor
or review agent is resumed either way. A model error skips the resumes, because a resume in the same
session sends the same model ID again. A model error is an `API Error` line (`API Error:` or
`API Error (<model>):`) whose status is 400 or 404 and whose text names the model: `model ID`,
`model identifier`, `inference profile` or `model_not_found`. On it `wait` prints `stuck: model error
(<the line, cut to 200 characters>)` at once and exits 4, goal on or off. The lead's restart rule for
an API-error stop then starts the agent in a fresh session, which picks up the corrected settings. When the transcript ends on an expired login, `wait` prints
`auth` instead, busy session or not, and resumes nothing. `tell`
treats such an agent as idle and delivers, and `next` names a conductor's stop. Any `wait` also
prints `stuck: no output for <N>m (<pane>)` and exits 4 when a busy agent (its session busy, or
herdr's working for one herdr answers for) has not changed its pane for `stall_minutes` and its
transcript shows no background task still running (a shell, an async subagent or a monitor it
started, with no `<task-notification>` carrying a `<status>` for it since) that it launched less than
3 times `stall_minutes` ago. An older task, a background test run included, no longer counts, because a
task can hang for good: on #891 a review agent's background shell waited 17.5 hours on a read that
never ended, and nothing reported a stall. A background command that is only swarm.sh's own waits
(`wait`, `watch`, `wait-pr`, `wait-github` or `merge`, each of which ends on its own, with `swarm.sh tell` and shell
glue such as `unset`, `cd` and `echo` beside them) still counts at any age, so a conductor on a long
`watch` is not stuck. One that runs anything else as well is held to the bound. A background shell whose
process has ended does not count as life at any age, even with no `<task-notification>` for its end:
Claude Code's launch result names the task's output file, and once no process holds that file open,
the shell and everything it started have exited. On 2026-11-15 three builders (#826, #819 and #850)
sat idle for about 3 hours this way, each waiting on a background test run that had already finished,
and nothing reported a stall. When the file is gone or the process list cannot be read, the task counts
as before. A test suite running in
its pane (`make test`, `make check`, `scripts/test.sh` or `go test`, as under `stall_minutes`) also keeps it
from being stuck, for a conductor as for a builder, for as long as the run is alive, with no limit on
its age. It sends nothing when it says `stuck`: read the pane. `stuck` is
not a stall, and no close follows from it. When an agent's pane shows Claude Code's usage-limit dialog
("Stop and wait for limit to reset" / "Wait here, then continue automatically"), `wait` picks
"Wait here, then continue automatically" (the user's standing choice) once per dialog (a keypress
herdr fails to send is tried again on the next pass), logs one
`usage-limit` event for the agent in events.tsv, and keeps waiting. Only the live dialog counts: its
options among the pane's last lines with no input box under them, so a prompt quoting it sends nothing. A pane already waiting after that choice ("Usage
limit reached" with "limit resets" or "Continuing shortly") is handled the same way, with no keys
sent, while the session is busy or waiting; an idle session under that line is idle. Neither counts as a nudge or a resume, and neither turns into `stuck: no output` however long
it sits; at its timeout `wait` prints `usage-limit` and exits 1. Until the pane moves on, `status`
shows `usage-limit` for the agent in place of working or idle. `wait --stall
<slug>` also returns, with exit code 3 and `stalled: working <N> min with no commit, edit, own work in the session log or PR update`, when the
builder (busy, as above) has shown no sign of life (a worktree commit, an uncommitted edit in the
worktree, its own work in its session log, a PR update, a swarm action on its story, a background
task its session waits on, while its process still runs, up to 3 times `stall_minutes` old or a swarm.sh wait at any age, or a test suite running in its pane, at
any age) for `stall_minutes` since that wait began; the line names the longest-running command the builder runs, as under `stall_minutes`.
Before it calls a builder stalled, once its PRs show no update either, it asks the signer probe
(over the builder's worktree) whether git can sign the uncommitted work there without a
prompt. The probe says `blocked` when `commit.gpgsign` is on, the tree has changes, and gpg-agent holds no
cached passphrase for the signing key (or ssh-agent does not list the ssh key). A blocked builder is
waiting on a person to unlock the key, so the wait does not call it stalled while its last sign of life is
under 3 times `stall_minutes` old: its commits, edits, own session work, PR updates and the swarm's actions
on its story, never the start of the wait, which would keep a 60-minute wait under the cap. Past that it
may be hung on something else: the probe is not asked, and the builder stalls. A blocked builder whose pane has not changed for `stall_minutes` can still end the
wait as `stuck: no output`. The wait logs a `sign-blocked: <slug> (unsigned work since <time>)`
incident, `<time>` being the worktree's last commit in UTC, once per change of state: a later `blocked`
adds none unless a `sign-clear: <slug>` incident (the probe reading `clear` on a builder that was blocked)
or a new commit came between. When two waits on one builder probe at once, the one that takes the lock
(`.swarm/panes/<agent>.sign.lock`) logs and the other logs nothing. A probe that cannot tell (`unknown`)
changes nothing, and the builder can stall.

`wait --stall` also ends once there is nothing left to watch.
On each poll of a busy agent, the first one too, it reads herdr's agent list once.
It exits 6 with `ended: <agent> was retired as <new name>` when herdr lists the agent's pane under its retired `-done` name.
It exits 6 with `ended: <agent> was closed (...)` when herdr lists no agent in that pane, or another agent there.
It exits 6 with `ended: its story <slug> has left the board` once the story file it began with is gone from the board.
It reads these once more when the session settles idle, waiting or gone, since an agent is retired only once its turn is over, so a retired agent exits 6 there too.
It prints herdr's `done` or `idle` and exits 0 when the agent's turn is over with nothing live, as a conductor's `wait --idle` reads it, even while Claude Code still reads the session as busy.
When herdr gives no list, the wait goes on.
`wait --stall` also prints `idle` and exits 0 when the agent's turn ended on a question, even while a background shell of its own keeps the session busy.
It then names the agent on stderr: `swarm: <agent>: its turn ended on a question, though its session still reads busy; read its last message`.
It reads the last message in the session log, and herdr's word for the agent does not count.
The message asks a question when a sentence in it ends in a question mark, outside code and quoted lines.
An agent that ended its turn to wait on its own background task says so and asks nothing, so the wait holds as before.
A question put with no question mark is not seen, so the wait holds on it too.
With `--idle` as well, any ended turn ends the wait, so it prints `idle` with no such line.
Only one `wait --stall` on an agent runs from one pane at a time.
A second one, from the pane that started the first, exits 7 at once with `already waiting: a wait --stall on <agent> from this pane already runs as pid <pid>; act on its line when it ends`.
Each wait holds its claim in `.swarm/stall-waits/<agent>@<pane>`, which it removes as it exits.
A claim whose pid no longer runs is taken over, by one wait at a time.
A second wait that starts while the first is still writing its claim also exits 7, with `already runs (it is starting)` in place of the pid.
A wait from another pane, such as a review agent's beside its conductor's, still runs.

`wait --lead` reads these incidents for its `sign-blocked:` line (§ The lead).
So `wait` exits 0 when the agent settles (idle, waiting, gone or `auth`), 1 at the timeout or when
herdr's wait fails, 3 on a stall (`--stall` only) and 4 when stuck. `watch` is what the lead waits on: it
exits when a story PR's checks finish, when it conflicts with its base, when its head has had no checks
for 10 minutes, when it is queued (green and mergeable for `queue_minutes` with no review agent on
its head, reported once per head), or when an agent's session is waiting, and it names what the agent waits for. A
conductor's `watch --epic` or `--backlog` also returns `<repo> #<n> <branch> opened` the first time it
lists an open story PR of its own. It says this once per PR, and records it as `opened <repo>#<n>` in
`.swarm/state/watch-seen`. It says it before reading anything else about the PR, so the line costs no
gh call past the list. It never says it for a `lead` story's PR, which is the lead's, or for a
fix-main story's PR, which is in every conductor's scope. It also skips a PR whose head a review agent
has already reviewed or started on (the findings file's `head:` line, or the head on record in
`.swarm/reviews/`), so a PR reviewed before the watch first saw it is not reported as new. A rebuilt
story's new PR has a new head, so it is reported. Watches that run at once share `watch-seen`, and the
lead's rewrite of its waiting lines can drop an `opened` line written at the same moment, so a PR can
be reported opened twice; `review-agent` refuses a second start while the first is still reviewing.
The lead's bare `watch` never prints it.
With no repos named, `watch` polls the project's own repo, when the project is one, and each repo a story's `repo:` names.
A conductor's `watch --epic` or `--backlog` leaves out the repo of a story no agent builds, such as a `kind: lead` story that edits only a board kept outside any repo and so names the board's folder.
`watch` also leaves out a repo with no clone under `repos_dir`, and watches the rest.
It warns of each one on stderr, naming the repo and the story that names it.
With no repo left, it exits with `watch: no repo to watch`.
A conductor's `watch --epic` or `--backlog` also returns `merged: <slug> <PR URL>`, exit 0, when a story PR of its own has merged since a watch of the same epic, or of the backlog, saw it open.
It prints one such line for each PR that merged.
So a conductor whose next story waits on that merge wakes for it.
A conductor's `watch --epic` or `--backlog` reads its scope's story files again on each poll, so a story filed after the watch started is watched from the next poll, and one removed from the board no longer is.
The read takes file names and front matter only, with no extra `gh` call.
The watch records each of its PRs it lists as `open <repo>#<n> <slug> <epic, or - for the backlog>` in `watch-seen`, so it also catches a merge made while no watch ran, even after the merge deleted the story file.
It reads a recorded PR's state once, with one `gh api` call, when the PR leaves the open list.
That call is a REST read, so it counts toward the pause after the poll as watch's other REST reads do.
A merged PR is recorded as `merged <repo>#<n>` and reported once, by whichever watch reads it first.
A PR closed unmerged is recorded as `closed <repo>#<n>` and never reported or read again, even if it is reopened later.
A failed read is tried again on the next poll.
It never reports a fix-main story's PR, which is in every conductor's scope, and the lead's bare `watch` never prints the line.
`watch` also returns `base-green: <repo> <base> takes merges again: <slug> (swarm.sh merge <PR URL>), ...`, exit 0, when a red base takes merges again and reviewed PRs waited on it.
It lists each open PR of its scope whose head has passed review and whose last merge `swarm.sh merge` refused because the base was red or a fix-main story was open.
It asks the rule `merge` refuses by ([a red base](reference-merging.md#merging)), so the line comes only once `merge` would let a story PR into that base.
A base with checks still running counts as open there, as it does for `merge`.
It finds the waiting PRs in `events.tsv`, the board and the review files, so a watch with no such PR makes no GitHub read for this.
While PRs wait, each poll reads the base's head and its CI, by conditional requests, unless a fix-main story is open, which needs no read.
Why the base is still closed goes to stderr, once for each reason.
Each refusal gives the line once in each watch's scope, kept as `base-green <repo>#<n> <time of the refusal> <epic, - for the backlog, or nothing for the bare watch>` in `watch-seen`, so a PR refused again on a later red gets it again.
A story with several PRs gets it only when the refusal names the repo, as an open fix-main story's does, since the log names the story and not the PR.
The conductor then has each PR's review agent run its merge again, with `swarm.sh tell review-<slug> nudge <file>` and no wait first, since a tell to a busy agent is queued.
Before watch had this line, six reviewed PRs waited on 2026-12-30 after main's last check had passed, until the lead sent a note.
A conductor's `watch --epic <slug>`, with no repos named, also returns `epic-done: <slug> has no agent work left`, exit 0, on a poll where the epic has no agent work left and no PR of the epic's stories is open.
With `wake_action_floor` on, a conductor's watch may hold a `no-checks` line that rarely leads to action, and polls on meanwhile; a later line ends the hold at once ([reference-models.md § Settings](reference-models.md#settings)).
No agent work left is the rule the `finish:` line on a merge or handover note uses ([reference-merging.md § Merging](reference-merging.md#merging)), so a `kind: lead` story left does not hold it.
A poll whose PR list failed for any repo cannot tell, so the watch polls on.
Before it prints the line, it lists each repo again past the poll cache, since a shared list can be a poll old and no later poll would see a PR opened since.
That second list also takes in the repos the epic's stories name at that moment, so a story added in another repo after the watch started is checked too.
It leaves out a repo with no clone, since no agent can have opened a PR there, so a lead story whose repo has no clone does not hold the line.
It reads those repos from the story files alone, since the epic's last story PR deletes the epic file.
Each such repo is resolved once per watch.
Its owner and name come from `.swarm/repo-names`, which keeps a line for each origin URL read, so `gh repo view` is asked only for a URL the file does not hold yet, such as a changed origin.
A read that fails, or is cut at a deadline, keeps no line, so the next resolve asks gh again.
`swarm.sh merge` reads the board's repo from the same file.
When that resolve or the second list fails, the watch says so once on stderr, until the read next succeeds, and polls on.
A watch given repos sees only those, so it never prints the line.
The conductor then writes its report.
Without it, two conductors sat busy for hours on 2026-11-16 after their epic's last PR merged (15h28m after #968, 13h36m after #974), and `next` printed `wait conduct-<epic>` ahead of every later step until the lead killed each watch.
`watch --backlog` and the bare `watch` never print it.
It polls the open PRs every minute over gh's REST API, whose hourly limit is separate from the GraphQL one that `gh pr` commands spend: the list, then a PR's mergeable state, read only for its own stories' PRs and only when a conflict or a queued line could follow from it, so never for a head it has reported conflicting, or finished and queued.
A poll that reports one PR reads nothing past it.
A failed read counts as `UNKNOWN` for that poll and is said on stderr.
A failed list is said once, until a list succeeds again, and watch polls on.
A failed check-runs read counts as unknown for that poll and is said once per PR, with gh's reason, until a read of that PR succeeds.
Each poll reads a repo's open PRs, their mergeable states and their heads' check runs in one GraphQL query, which spends about 2 points of GitHub's GraphQL budget and makes no REST call.
It takes the REST reads below instead, said once on stderr, when that query fails or the GraphQL budget is under 2% of its limit, as wait-pr does ([§ Commands](reference-merging.md#commands)).
With `gh_api` at `auto`, the default, or `rest`, it can read by REST first ([§ Settings](reference-models.md#settings)).
A PR whose last commit is not its head, or whose head has more than 100 checks, has its check runs read by REST alone.
A GraphQL poll is never conditional.
Watches of one repo under one gh host, login and config folder share its reply through that login's machine-wide folder, kept whole for 59 seconds when gh exits 0; a failed read is never kept.
With no such folder (a `GH_TOKEN`, no `hosts.yml`, or `SWARM_SHARED_CACHE=` set empty) each watch makes its own GraphQL read and keeps none, as the project's `.swarm/poll-cache/` key names no login.
Concurrent watches, such as each conductor's and the lead's, share each poll's reads: the open-PR list, each head's check runs and the check-run and status reads behind a queued line.
A watch keeps each of those reads that succeeded in `.swarm/poll-cache/` for 59 seconds, one less than a poll, and another watch takes a read that recent instead of asking GitHub.
The open-PR list is kept in a machine-wide folder per gh host, login and config folder instead, so watches from two boards under one login share it too ([§ Flow and features](reference-logs.md#flow-and-features)).
`SWARM_SHARED_CACHE=` (set empty) keeps it in `.swarm/poll-cache/`.
Two watches that need one at once make one read between them.
A failed read is never kept, so the next watch reads again.
A shared read can be up to 59 seconds old, so a change can take one poll longer to show.
A watch running alone never reads its own entries.
The mergeable read is never shared: it is read by PR number, not head, so a kept `MERGEABLE` could hide a new conflict.
Each of watch's reads, the mergeable one included, is a conditional request, as wait-pr's are ([§ Commands](reference-merging.md#commands)): when nothing changed, GitHub answers `304 Not Modified`, which costs no rate limit, and watch gets the answer a plain read gives, so a kept `MERGEABLE` is never stale.
Their replies leave GitHub's REST budget in `.swarm/gh-rate`, and while it is low watch polls every two or four minutes, or waits until just past the budget's reset ([§ The lead](reference-lead.md#the-lead) gives the thresholds).
After a poll that read every repo by GraphQL, GraphQL's budget sets the pause in the same way.
After one that read by both, the slower of the two budgets sets it.
The list gives each PR's last update as a time, and watch takes the PR's age from the local clock, so a kept list never holds an old age.
The list asks for the most recently updated PRs first, so a PR that opens or reopens heads the first page and changes it, and a 304 never hides it on a second page.
`swarm.sh next`'s `queued:` lines use the same cached check-run and status reads: a `next` run within 59 seconds of a watch's poll takes that poll's reads of a head instead of asking GitHub, and a watch takes `next`'s.
A head that moved since is read fresh, as its reads are kept by head.
The open, mergeable PR list that `next` reads first is never shared with a watch, for the same reason.
`next` keeps that list, and each repo's origin, in its own report cache for 90 seconds (§ Commands, `swarm.sh next`), so a PR that conflicts with its base can keep its `queued:` line for up to 90 seconds.
By REST the list has no `mergeable`, so `next` keeps the list alone and reads `mergeable` afresh for each PR it is about to name, and a new conflict drops the line at once.
A codex
agent, or one with no session recorded, counts as waiting when herdr says it is blocked. Each agent's
wait is reported once, and again only after a poll finds that agent no longer waiting; a poll that
cannot read the agents changes nothing. herdr lists every project's agents, so
`watch`, and `next` when it looks for a running conductor, count only agents in panes this project
opened (recorded in `.swarm/state`); an agent started by hand is not watched.

**The goal.** With `goal = N`, once the builder has taken up its brief, `story` sends it `/goal`
followed by the condition in `.swarm/briefs/<slug>.goal.md`, joined onto one line, once, through
`herdr agent prompt`. The condition names the story by its path, so the line stays under
`GOAL_SEND_MAX` (`SendMax` in internal/goal, 700 characters), the length past which Claude Code takes it as pasted text. The builder is mid-turn by then; Claude Code still sets the goal straight
away, and runs one extra short turn after the brief's turn ends. From then on Claude Code's judge
keeps the builder working until the story's **Done when** holds, the builder replies
`IMPOSSIBLE: <why>`, or N more turns have passed. The judge records all three as met, and only its
reason text tells them apart. `story` looks for the goal in the builder's session log and does not
read the pane: it waits up to a minute for a `goal_status` entry with that condition (whitespace
aside), written after the send. If Claude Code refused
the goal (hooks restricted by settings or policy, or a folder it does not trust), or no entry came,
`story` fails, names the story and the reason, and leaves the builder open for the lead to look at.
If the log shows the `/goal` queued as a prompt instead, the failure says it was pasted as text.
It never sends the `/goal` again, because a second one would reset a goal that had set.
It types the `/goal` only once Claude Code reports the session busy. If the session is waiting on a
prompt, where Enter could approve what auto mode flagged, or is not busy within a minute, nothing is
typed and `story` fails. A failure after the brief went in says the brief was delivered, so no one
sends it again.
Once the builder takes up findings from `swarm.sh tell <slug> findings <file>`, `tell` sends it a
fresh `/goal` in the same turn, under the same rules. The goal holds until each finding is fixed, or
declined with a reason in the reply, and the builder has sent the reply its brief asks for, or until N
more turns have passed. `tell` fails and names the story unless the session log shows that goal set
after the tell began, and its message says the findings were delivered. A nudge or resume tell sends
no goal.
The text `tell` sends starts `From the conductor:`. Run from `review-<slug>`'s pane, by the exact
record `merge` goes by (the pane's tab records name `review-<slug>` and no retired name, the newest
`agents.tsv` line for that name has role `review`, and herdr's agent in the pane holds the name), it
starts `From the review agent:`, and the goal names the review agent's findings. The sender is read
once per tell, so the header and the goal agree. The builder of a story slugged `review-<x>` is not
x's review agent, and tells as the conductor. Findings from either count the same: as a round, toward
a step-up and toward a top-rung hold.
`tell` sends only to an idle agent. After the user clears a dialog, Claude Code can still list the
agent as waiting, and herdr as blocked. For such an agent, `tell` reads the pane once. It sends the
tell only when the pane shows an empty input box with no command running and no prompt, dialog,
manual mode, login or API error over it. Otherwise it queues the tell, as below, so its keys never
answer a permission prompt. The line names what the pane shows instead, or says it could not be read.
herdr refuses any prompt to an agent it reads as blocked, before sending a key, and clearing a dialog
fires no hook that would change that. So when herdr refuses a tell that way, `tell` reads the pane
again. If it is clear, `tell` reports a Claude agent idle to herdr with its session and resume
command, as the agent's Stop hook would. It says so, logs a `stale-blocked` incident, and sends the
tell once more.
An agent herdr answers for (codex, or a Claude agent with no session on record) gets no such report:
its blocked is herdr's own read of its screen. While herdr reads it blocked, the tell fails on
herdr's refusal even when the pane looks clear, and the message says no report was sent.
A tell to an agent with no pane, or whose Claude session has ended (gone), is refused once with
`could not reach <agent>: <why>; this refusal is final, so do not tell it again: <exit>`, and exits 1.
A note to a conductor whose pane is open but whose session has ended is refused the same way.
A refused note to a gone conductor goes to the lead with its text, and the refusal ends with the lead's file ([reference-lead.md](reference-lead.md#the-lead)). The
exit depends on the agent. For a story's builder (a story on the board holds its name) it is
`swarm.sh wait --lead`'s `no-agent:` line, and for a review agent its `no-review:` line. For a
conductor it is `swarm.sh next`, which starts a new one or says why not in a `no conductor started:`
line. The agent's role in `.swarm/agents.tsv` decides which, or its name (`review-<slug>`,
`conduct-<epic>`) when it has no line there. Any other agent, such as an epic or HLD writer, a planner
or a skeptic, has no such line: the exit says to start it again with the command that started it, or
to tell the user. None of those lines
comes while herdr still lists the agent, so when its session has ended with its pane still open, the
exit starts `its pane <pane> is still open: read it (herdr agent read <agent>) and close it; after
that, ...`. The lead and the conductor list the story under no agent and never tell it again. A
`could not reach <agent> (status ...)` refusal, for a state `tell` does not know, is not final. When
herdr cannot list its agents, or lists none at all (a restart, another socket), nothing shows the
agent gone: `tell` refuses with `tell: <agent> was not
told: herdr could not list its agents; tell it again`.

**A tell to a busy agent is queued.** On 2026-10-27 a builder never got its review findings: herdr
listed it as working, `tell` refused, nothing tried again, and the builder waited over an hour. A
findings, nudge or resume tell to an agent mid-turn (Claude Code lists its session busy, or herdr
lists it working) is now queued. `tell` saves the file as `.swarm/tells/<agent>.<kind>`, prints
`queued: <agent> (busy); delivered when its turn ends, so do not tell it again`, and exits 0.
events.tsv logs that line as the tell's outcome instead of `ok`, so queued findings are not yet a
review round. An agent whose turn is over counts as idle even while background shells keep its
session busy: its session log ends on the reply that ended the turn, as for a note's wake. So a
builder at its prompt with a test running in the background is told.
So is an agent whose turn is over while each background task it has running is a `swarm.sh` wait or was started `stall_minutes` or more ago: on 2026-12-17 two tells waited on hung background shells until the lead typed them in.
Close, tidy and status still count such a task as work at any age, since a close would kill it.
A resume to an agent whose pane shows its turn ended on a network error goes at once while the network answers, whatever herdr lists: after the 2026-12-08 outage, two resumes to such agents were queued as busy.

A tell to an agent that waits on a question, or whose session gives no state, is queued the same way, and exits 0.
Until 2026-12-31 `tell` refused these and kept the text nowhere: on that day 109 nudges were refused, 34 of them to an agent waiting on a question and 75 to one with no state.
The line says what holds the tell:

- `queued: <agent> (waiting on <what>); its pane <shows what, or could not be read>; answer it (herdr agent read <agent>), and the tell is delivered when its turn ends, so do not tell it again`, for an agent Claude Code lists as waiting, or herdr as blocked, whose pane is not clear.
- `queued: <agent> (no state); <Claude Code or herdr> gives no state for <it> (unknown); look at it (herdr agent read <agent>); delivered once it reads idle, so do not tell it again`, for an agent whose state could not be read.

`tell` keeps no copy of a tell it refuses: the text stays with the sender, and the refusal says why.

A newer tell of the same kind
replaces a queued one that has not been sent. So does a tell of that kind sent at once after the
agent goes idle. The newer of two tells is the one that read the agent's state later. `tell` takes
the time before it reads. A tell that goes, sent at once or claimed from the queue by its delivery,
leaves it in `.swarm/tells/<agent>.<kind>.sent`, and a queued one carries it in its file. Under the
queue's lock, a tell is the older when a tell of its kind that read the state after it has since gone,
or is now queued or on its way, whether this one then found the agent busy or idle. It prints
`replaced: <agent>'s <kind> tell, by a newer one
sent or queued meanwhile; not sent`, queues and sends nothing, and is logged with that line. The
lock covers that decision, not the send. So a tell on its way is marked until herdr has it:
`<agent>.<kind>.claimed.<token>` for a queued one its delivery claimed, `<agent>.<kind>.direct.<pid>`
for one sent at once. A newer tell of that kind that reads the agent idle meanwhile is queued behind
it, not sent at once, and a queued one's delivery waits for the next look. A mark whose process has
died counts for nothing. So a tell of a kind lands after every older tell of that kind that went and
before every newer one, the older of two that overlap is dropped, and the older never counts a round
after the newer.

Each agent with a queue has one check running in the background. It is its own process (`swarm.sh
_tell-queue-check <agent>`), so `wait --lead`'s resend pass and its `no-agent:` lines do not take it
for a tell under way. It runs in a session of its own from the project's main checkout, so it outlives the pane and the
worktree of the tell that started it. `<agent>.later` holds its last look's time, token and pid. Once a minute
(`SWARM_NOTE_WAKE_SECS`, the same minute a note's wake uses), the check reads the agent as `tell`
does. When the agent is idle, it sends the oldest queued tell through its own `swarm.sh tell`, from
the same sender, and only to the pane the tell was queued for. That tell is logged like any other,
so findings count as one round when they are delivered. If the agent is no longer idle by then (busy,
waiting on a question or with no state), the tell goes back in the queue. So does one whose own `swarm.sh tell` failed before it claimed the tell
(herdr down, say), up to 3 tries; the third goes to the lead. Findings that find the story's step-up
lock held (by a step-up, a restart or a hold) go back in the queue too. A step-up or a top-rung hold
that takes queued findings has delivered them: the handover or the lead's block holds them, and
`wait --lead` names a step-up that failed.

While the check sends a tell, the tell is `<agent>.<kind>.sending.<token>`, the token that
delivery's own. A newer tell of its kind can still replace it until the check's tell has read the
agent idle and claimed it. A tell replaced that way prints `replaced: <agent>'s queued <kind> tell,
by a newer one; not sent`, sends nothing, and is logged with that line. A delivery claims only its
own token, so a check that stalled past its `.later` never sends a newer tell's file. The check ends
when the queue is empty, and also when its plugin version's files are gone after an update. A check
counts as stopped once its process has ended or it has not stamped `.later` for 10 minutes; it stamps
it at each look, and once a minute while a delivery runs, so a long delivery is no stop. `wait --lead` then
hands each tell that agent has queued to the lead, as below, so none sits unseen, and the next
queued tell to that agent starts a new check. A tell a delivery had claimed when its check stopped
(`<agent>.<kind>.claimed.<token>`) goes to the lead too, as one that may have arrived. It goes first:
the lead has one line per kind, so a newer tell queued behind it is the one the lead sees.

The check drops a queued tell when the agent's pane has closed, another pane holds its name or its
Claude session has ended. It also drops one whose tell fails after claiming it, or fails before
claiming it for the third time, and `wait --lead` drops those of a stopped check. A look that gets
no agent list from herdr drops nothing, since the agent may still be there, but after 5 such looks
in a row the check hands every tell it holds to the lead. Each check counts its own looks, starting
from none: a count left by a check that ended does not shorten the next check's five. It keeps the
text of each tell it drops in
`.swarm/tells/<agent>.<kind>.undelivered.md`. A tell dropped before any `swarm.sh tell` ran for it
is logged as `tell:<kind>` with `undelivered: <why>`. A delivery that failed already has its own
tell's line, and a second line would count findings herdr sent as two rounds. `wait --lead` then
prints `tell undelivered: <slug> <kind> at <time> (<why>), exit: if it still applies, swarm.sh tell
<slug> <kind> <file>; then rm <marker> <file>` as an alert, like `no-agent:`. A later drop of the
same kind replaces the file and the line, and its own time wakes the lead again. When the why says
herdr may have sent it, the exit is `it may have arrived, so do as that says and never send it again
as <kind>`, because findings herdr sent count as a round already. With goal on, findings that
reached the builder before their `/goal` failed count as a round, and the line is `tell goal failed:
<slug> findings at <time> (<why>), exit: the findings were delivered and count as a round, and only
their goal failed, so never send them again; then rm <marker> <file>`.

The check also hands on a tell that is stuck.
An agent with a question open in its pane, or whose session gives no state, is neither idle nor busy, so the check cannot send to it.
After 30 such looks in a row, about 30 minutes, the check hands every tell that agent has queued to the lead.
The `<why>` in the `tell undelivered:` line gives the agent's last state and says the tell was never sent.
Answer the question, or look at the pane, before you send the tell again.
An idle or busy look starts the count again, so a long turn never reaches the limit.
The check counts looks, so a newer nudge that replaces a queued one does not put the limit off.
Each check starts this count from none too.

**Giving up on a builder.** A conductor gives up on a builder when `wait --stall` returns stalled,
or when it is idle with no PR after wait's nudges. A PR's review rounds are its review agent's and the
escalation ladder's to limit, never the conductor's. It runs `swarm.sh close <slug> --drop`, which, on a
code, docs or chore story still `ready`, counts the attempt and clears its worktree, branch and PR,
and starts the story again in a later wave with
`swarm.sh story --strict <slug>`; swarm.sh picks the model, Fable once the story has failed `escalate_after`
builds (2 by default). With `escalate_after = 0` it reports a story that has failed twice to the lead
instead. A story that comes back `kind: lead` with `escalated_from:` is the lead's to decide, never
the user's. With `goal` on, a builder idle short of its reply is not nudged: the conductor reads the
cause from its reply and the last met `goal_status` entry's `reason` in its session log, closes it with
`swarm.sh close <slug> <cause> --drop` (`stalled` for a stall), and on `cleared-on-error` starts nothing more
in the wave and lists the story for the lead. A Fable builder can stop on its usage-credits consent, which `wait` prints as
`waiting: dialog open`. Only for an escalate build, and only once `herdr agent read` shows that
consent, the conductor accepts it with `herdr pane send-keys` in the builder's pane, runs
`swarm.sh dialog <slug> accepted` (or `dismissed`, telling the lead), which logs `dialog <slug>`
with its time, and waits on the builder again. It never closes or tells a builder over a dialog, and
a dialog is not an attempt. Any other dialog, and every permission or tool prompt, it leaves alone.
`/swarm-dev:swarm` does the same for the lead's one-off stories.

**Watching it.** `swarm.sh status` first lists, under No agent, each started story no agent works on
and each PR whose review agent never started or went,
with its exit (§ The lead). Then it lists the agents that need a look (waiting on a prompt, an empty
pane where a start failed, a session gone or unknown, or `auth`: an idle agent whose login expired,
which only your `/login` clears), what waits on you, and the next step. A Stacked section, shown
only when it has a line or was skipped at the deadline, lists each stacked build that has to catch up with a parent. It reads the
parents the child's current build stacked on, and compares them with the child's branch on origin,
so a merge the child has not pushed still shows: `<child>: merge origin/story/<p>` when the parent's
open PR has commits the child lacks, `<child>: merge origin/<base> (<p> merged)` once the parent
merged and the child lacks the base's head (one line for all the merged parents; after a squash
merge, the child takes the base), and `<child>: lost story/<p>` when the parent's PR closed unmerged
(as a dropped parent's has), or its branch is gone while its PR is open or, still on the board, it
has no PR. A parent `story` left out because its branch conflicts (§ Stacked builds) gets no
`merge origin/story/<p>` line while its PR is open; once it merges, it is in the `merge origin/<base>`
line. A gh or git call that fails, or a git that cannot tell, gives a `could not check` line.
When status's time ran out before the child's own fetch finished, the lines compare against the `origin/story/<child>` the repo fetched earlier and end `(origin/story/<child> as last fetched)`.
With no such ref the child's line is `could not fetch story/<child> in status's time`.
Inside herdr, a line ends `(no builder)` when the child has no builder open. After each wait, watch
and new PR, the conductor runs `unblock --startable`, starts each story it prints as `startable:`
(§ Merging), and runs `status`, acting only on its own stories: its epic's, or for the backlog conductor those with no epic. It tells each child
with a merge line to merge that ref, re-run the tests and push, first starting a builder in the
child's worktree when the line says `(no builder)`, and reviews the new head, since a review from
before the merge is stale. A merge line stays until the child pushes, so the conductor sends each
one once and skips it until the child's builder replies. It closes a lost ready child whose builder
is open with `paused`, which holds it for the lead. It lists for the lead a lost child that has no
builder or that close did not hold. `next` says
`auth` too when the conductor's login expired. A Claude agent's state comes from its own session in `claude agents --json`, read once per
run: busy is working, idle is idle, waiting is WAITING with what it waits for, and a recorded
session with no entry in the list (`gone`: the session ended) or no state in it (`unknown`, also
when there is no `claude` to ask) needs a look. herdr's word stands only for codex agents, agents
with no session recorded, and retired panes.


The builder's brief is the story file plus the standing rules (never merge, no real cloud, the
codex loop through `swarm.sh codex-review <base>`, before it pushes re-read the comments, error text and docs that name each function, flag or error message its diff changes and fix the stale ones, reply with the PR URL when CI is green,
one order for the first push: do the mutation proofs and any check the brief asks for before the PR opens, run the codex loop until a round is clean, commit, then push and open the PR at once, with no test, build or check between that round and the push;
after that push start only the project's own tests for the change in the background, leave the full suite to CI, say in the PR body that the run starts after the push, then fix and push if a file fails;
a codex skip line (`codex skipped: <why>`, `codex did not review: <why>`) stands in for the clean round, and a fallback's clean round counts as codex's; with `codex = off` or `builder_codex = off` the tests start first, and the change's own test files passing, or the run reaching `stall_minutes`, stands in for it;
after review fixes start the tests again and push once the change's test files pass or the run reaches `stall_minutes`, run a long test run in the background (Bash `run_in_background`) so its end wakes it and act on the result when it ends,
before it pushes stop any other test run of its own still going (by its background task, or by its PID where that ends all it started, which for `go test` it does not; the guard refuses `pkill` and `killall`),
after the PR opens push what is ready and put further points in the PR body, and keep any load it starts on purpose within 4 CPUs in all, remove it when the check ends and never poll for it with a `pgrep -f` pattern that matches the poll itself), the epic's `check:` command when it has one
(the builder runs it before opening the PR), then swarm-dev's own rules from the plugin's
[`rules.md`](../rules.md), then the project's own rules from
`.claude/swarm/brief.md`, then the tagged rule lines (`<!-- lesson: <kind> -->`) of the project's
`AGENTS.md`, `CLAUDE.md` and `.claude/CLAUDE.md`, since a builder in another repo's worktree reads
that repo's files, not this project's. `herdr agent read <slug> --source recent-unwrapped` shows what an agent
is doing.

**Go siblings.** When a story's touches name a `.go` file, its brief lists the stories that build beside it in the same Go package, one `sibling <slug> <package dir>` line each.
Two stories whose touches name different files in one package do not clash, so they build at once, and a name both declare breaks only once both merge.
A sibling is another story in review, building (an older swarm.sh's status), held with its PR, or ready with its `story/<slug>` branch made, which neither story depends on, and whose touches name a `.go` file in a folder of the same repo where this story's touches name one.
The brief reads only the clone's branches, and `--refs` asks origin too, so it also names a sibling whose branch was pushed from another clone.
Every such brief, with siblings or none, tells the builder to name every Go helper after its file, and after a push to build its branch, in the background, merged with each ref `swarm.sh _go-siblings <slug> --refs` prints: each sibling's branch on origin as origin has it then, then always `origin/main`, where a sibling that merged has its files.
If a build fails, the builder fixes it, commits and pushes again.
The build holds no push: CI's go-checks and the merge queue catch a clash before the merge.
`_go-siblings` writes nothing, so it logs no event line.
When it fails, the brief says so, with its first line.

**Review before closing.** The rules for reviewing a PR before it closes are in [reference-review-before-closing.md](reference-review-before-closing.md).

**With `codex = off`.** A project whose PRs already have a review bot can turn codex off.
The builder's brief then names no `codex-review`, and its PR body says `codex: off (review bot)` where the record of its codex loop would go.
`swarm.sh codex-review` prints `codex skipped: off`, starts no codex and exits 0, so a call no brief asks for does nothing.
Its own `events.tsv` line then says `codex=off`.
That holds for every caller: the planning passes (`/hld`, `/epic`, `/plan-epic`, `/plan-hld`) run the same command, so they get no codex review either.
The review agent's last gate is then the review bot, in place of the PR body's codex loop.
It waits in the background for a review of the round's head by a bot, with `swarm.sh _bot-review <PR URL> <head>`, which reads the PR's reviews every 30 seconds until `codex_minutes` have passed.
A bot is a GitHub bot account, a login ending `[bot]`, or a login the `bot_logins` setting names.
It never sleeps past that time, though a read of GitHub still running then can take it past.
Then it reads both of GitHub's comment stores, `issues/<n>/comments` and `pulls/<n>/comments`, and the bot reviews' bodies.
The agent treats each bot comment that raises a point about the PR's code as any finding: the builder fixes it or the agent declines it, and the agent logs it with `log-finding --reviewer ci`.
One it logged as fixed or declined in an earlier round is done, and one it sent the builder that is still open is a finding again.
A bot comment that raises no point about the code, such as a summary or a status notice, is no finding.
A failed read of GitHub is never taken for no review: the agent stops with no pass when the wait fails every read on two runs, or a comment store fails twice.
When no bot review comes in time, the round goes on without one, and the review file's second line and the agent's reply say `no review bot review on <sha>`.

**With `builder_codex = off`.** A project whose PRs have a review bot, but whose plans should still get codex, can turn codex off for builders alone.
The builder's brief and the review agent's brief are then as under `codex = off`, and each names `builder_codex = off` as the reason.
`swarm.sh codex-review` still runs codex, so the planning passes keep their codex review.
`codex = off` turns codex off for both, whatever `builder_codex` says.

**Review bots' threads.** Whatever the codex setting, a review pass waits while a review bot's inline thread on the PR is unresolved.
A bot is a GitHub bot account, a login ending `[bot]`, or a login the `bot_logins` setting names.
A thread a person opened holds no pass and no merge, and a repo with no review bot has no bot thread, so nothing there waits.
`swarm.sh ready` does name a person's open thread, before the lead calls the PR ready ([reference-merging.md § Is a PR ready](reference-merging.md#is-a-pr-ready)).
The review agent's last gate ends with `swarm.sh _review-threads <PR URL>`, which reads the PR's review threads through GraphQL and prints one line for each open bot thread: `open review-bot thread: <path>:<line>: <first line> (<bot>, thread <id>)`.
It exits 0 with `no open review-bot thread on <PR URL>` when none is open, 1 when one is, and 3 when GitHub could not be read, which is no answer.
Each open thread is a finding from ci, fixed or declined as any finding, and the round passes only once none is open.
The agent resolves each thread once it logs it, with `swarm.sh _review-threads --resolve <PR URL> <id> <reply file>`, which posts the file on the thread and resolves it.
It refuses an id that is not one of the PR's open bot threads, so a person's thread is never resolved for them.
When GitHub's GraphQL budget is spent, either form ends with the last line `rate limited: GitHub's GraphQL budget resets at <time>; run swarm.sh wait-github in the background, then run this command again`, and so do `_pr-ready`, `review` and `merge` ([reference-merging.md § Merging](reference-merging.md#merging), The rate limited line).
That is no failed read and no stop: the agent runs `swarm.sh wait-github` in the background, then the same command again from the start.
After a fourth such line for one command it stops, as for any read that fails.
`_pr-ready` reads the threads too, and marks nothing while one is open or while they cannot be read: the agent then hands nothing on.
After the pass, `wait --lead`'s heads pass reads the threads again, so a thread a bot opens late, or on a new head, holds the PR's `merge:` and `unmerged:` lines ([reference-lead.md](reference-lead.md#the-lead)).
A bot that skips drafts reviews only once `_pr-ready` marks the PR ready, after every read above, so a green `merge:` line reads the threads once more just before it first prints, and is held when that read fails.
When GitHub's GraphQL budget is spent, neither read gives the lead a new line: `wait --lead` says on stderr that the threads were not checked, and reads them after the reset.
`swarm.sh review <slug> --head <sha> <PR URL>` reads them once more before it changes anything, so a thread a bot opened after the pass, or one the pass's read raced, sends the PR back as a round.
It refuses while a bot thread is open, naming each with `<PR URL> has a review bot's thread open: open review-bot thread: <path>:<line>: <first line> (<bot>, thread <id>)`, and while the threads cannot be read, and leaves the story as it was.
`swarm.sh merge` reads them again just before it asks GitHub, as [reference-merging.md § Merging](reference-merging.md#merging) says.

Every codex review a builder, a conductor or the lead runs goes through `swarm.sh codex-review
<base>`, in the worktree, with `SWARM_PROJECT` set to the project so a worktree of another repo still
reads its config. It runs `codex exec review --base origin/<base>` with no prompt (codex refuses one
beside `--base`) and stdin from `/dev/null`, and stops it after `codex_minutes`. With
`SWARM_STORY=<slug>` it passes a prompt in place of `--base`. The prompt asks codex to review the diff
against `origin/<base>`, uncommitted changes and untracked files included, so a builder's review
before its first commit sees its work. It lists the story's touches with its **Done when** and **From review** items,
and holds out of scope only a point that a change to a file outside the touches alone can fix. With
`SWARM_PR=<PR URL>` too (no brief passes it now, but codex-review still reads it when set by hand), the prompt ends with the findings declined on
that PR before: each `.swarm/findings.tsv` declined row whose PR is the same PR (a URL or `owner/repo#N`,
never one whose number only starts the same), with its round, its reason and its `--because`. A line
over them says each reason is the builder's claim, not a fact, and that codex ignores none of them.
With no such row, or with no `SWARM_PR` (a builder's own run, which never passes it, before or after its PR opens), the prompt is
unchanged. When codex hits a usage or rate limit, cannot reach its provider, or times out, the fallback reviewer's brief carries the same prompt. If `SWARM_STORY` is not a slug, names no story file,
or names a story with no **Done when** item, or `SWARM_PR` is set and is not a PR URL, codex-review fails before codex starts. An interrupted
codex-review stops codex the same way and exits only once it is gone. codex stays in the caller's
process group, so a harness that kills that group kills codex too. On macOS a KILL to the group can
miss a child that codex forks while the KILL is sent, so a harness that must leave nothing STOPs the
group first. Every brief says to run it in the
background (Bash `run_in_background`) and wait for it: Claude Code stops a foreground Bash call at 2
minutes by default and 10 at most, before the limit could apply. Whoever runs it waits for it to
exit and acts on what it prints last, since a usage or rate limit printed early may be followed by a
fallback's review. When it ends on codex's usage or rate limit or on `codex skipped: ...`, no one runs it again: a
builder carries on, and the PR says `codex
skipped: usage limit`, `codex skipped: rate limit` or `codex skipped: timed out`. When codex could not
reach its provider, it says `codex skipped: unreachable`. The story's review agent reads that line in
the PR body and never the diff: it says `codex skipped: <why>` in its reply and on its review file's
second line, so whoever merges sees that no codex reviewed the PR. The lead reviews the diff itself
when its own run is skipped. codex-review sends codex's
output, stderr merged into stdout, to the screen and to a log in a temp directory of its own (mode
700, so no other user can make or read it first), removed when it exits. Once codex exits,
it waits a few seconds for the output to finish, and on any way out (the timeout and an interrupt
too) it stops the copy, so a child of codex left holding the output cannot hang the caller. When codex
fails, codex-review keeps its last 20 lines in `.swarm/codex/<story>.tail` (`<base>.tail` with no
`SWARM_STORY`), under a line with the time and codex's exit, replacing that story's last one. The file
and its directory are readable by you only, as codex's output can hold command output or source. Two runs
that fail together on one story each replace the file whole, and the last to finish wins. A limit
message no pattern below matches can still be read there. If codex fails and its last 5 lines hold its
own limit message, codex-review logs a `codex-limit` incident in events.tsv, with `codex-<story>` as its
target (not the slug, which is the builder's own agent name). The outcome names the limit. `codex-limit:
usage limit` is codex's usage limit (`You’ve hit your usage limit`). `codex-limit: rate limit` is a rate
limit codex gave up on: `rate limit exceeded: <the provider's message>` or `exceeded retry limit, last
status: 429 Too Many Requests`. The line starts with the message, with `ERROR:`, `■` or nothing before it, and a review that only quotes the
words does not count. On Azure Foundry the rate limit reads `ERROR: rate limit exceeded: Your requests to
<model> for <model> in <region> have exceeded token rate limit.` That limit is the Foundry deployment's
capacity, its tokens per minute. You raise it in Azure, on the deployment or the quota behind it. The
swarm never changes it. On a rate limit, codex-review runs codex once more before anything else. It
prints `codex rate limit: retrying in 60 s`, logs a `codex-retry` line in events.tsv (target
`codex-<story>`, with the incident's `slug=` and `role=`), waits 60 seconds, and runs codex again with
the same prompt. The first run, the wait and the retry share the one `codex_minutes`: the retry gets
only what is left, and the timeout stops it as it would the first run. It retries only when at least
the wait plus two minutes are left. A rate limit on the retry logs no second incident, so one limit
counts once. A usage limit is never retried, since it resets in hours. When the retry hits the rate
limit too, or there was no time to retry, codex-review goes on as follows. With `fallback_reviewer`
empty, it exits as codex did. With
it set, it starts `fallback-<story>` in the worktree on that model, with codex's prompt. The agent
runs with no Edit, Write or NotebookEdit tool and cannot commit or push. It still has Bash, so
unlike codex's read-only sandbox its brief is what keeps it from changing the worktree. It gets what is left of `codex_minutes`, its start included, so the whole run stays within it, to write its
findings to `.swarm/reviews/fallback/<story>.md`, in a tab of its own (`fallback-<story>`). As it starts the agent, codex-review prints
`codex usage limit: fallback <model> reviews in its place, within <N> s` on stderr. It then prints `reviewed by fallback <model>:
codex usage limit` (`codex rate limit` on a rate limit) and then the findings, and closes the agent, findings or not; an interrupt closes
it too. The builder treats the findings as codex's, logs them with `--reviewer fallback`, and the PR
body carries that line instead of `codex skipped`. When the agent cannot start (outside herdr,
the start refusing, or its name, cut to 32 characters, held by another story's fallback) or writes
nothing in time, codex-review prints `codex skipped: <why>` (`usage limit`, `rate limit`, `unreachable` or `timed out after <N> min`, with its cause) and exits as codex did. It
waits for the file, not for the agent to go idle: an agent idle while a subagent or a background
call of its own runs has not finished. With
under two minutes of `codex_minutes` left, no fallback starts: it prints `codex skipped: usage limit
(no time left for a fallback)` (`rate limit` on a rate limit).

A timeout or an unreachable codex runs the fallback reviewer too. codex is unreachable when its output
ends in three or more `Reconnecting...` lines in a row, or in a `stream disconnected before completion`
line, with nothing after it but blank lines. Each line starts with the message, with `ERROR:`, `■` or
nothing before it. A reconnect line reads `ERROR: Reconnecting... 2/5` while codex retries a request, and
`ERROR: Reconnecting... waiting for network` when it cannot connect to its provider at all. One reconnect
line followed by a review does not count. While codex runs, codex-review reads its output every second. Once it has looked
unreachable for 15 seconds in a row, codex-review stops codex. It waits those 15 seconds because on Azure
Foundry codex prints five reconnect lines before its rate-limit line, and stopping it at the third would
skip the rate limit's retry. A codex that exits with its output ending that way counts too. Either way,
codex-review logs a `codex-unreachable` incident (target `codex-<story>`, with `slug=` and `role=`), and
there is no retry. With `fallback_reviewer` set, the fallback reviews in what is left of `codex_minutes`,
under `reviewed by fallback <model>: codex unreachable`. With it empty, codex-review prints `codex
skipped: unreachable` and exits 1. On the timeout, codex-review stops codex and logs its `reap` line as
before. With `fallback_reviewer` empty, it then prints `codex skipped: timed out after <N> min` and
exits 1. With it set, the fallback gets a whole `codex_minutes` of its own, since codex used up the
first, so the run can take twice `codex_minutes`. Its line is `reviewed by fallback <model>: codex
timeout`. A fallback that cannot start then prints `codex skipped: unreachable (<why>)` or `codex
skipped: timed out after <N> min (<why>)`. The planning `codex` panes of
`/plan-epic` are not run this way: `wait`'s timeout bounds them, and the lead closes them.

codex-review runs every codex with `-c approval_policy="never"`, `-c sandbox_mode="read-only"` and `-c web_search="disabled"`, so codex never stops to ask for approval and cannot reach the internet.
`codex exec review` takes no `-s` or `-a` flag, only `-c`, and codex 0.164.0 accepts each of these keys.
The read-only sandbox gives codex's commands no network, and with web search off codex has no other way to fetch a page.
A setting cannot turn web search on for a review: codex 0.164.0's review always runs with web search off (`start_review_conversation` in its `codex-rs/core/src/tasks/review.rs`).
When codex's output holds its exec mode's refusal of a request for approval or input (`<request> is not supported in exec mode`), codex reviewed nothing.
codex-review then keeps codex's last lines in the `.tail` file, logs `codex=prompted`, prints `codex did not review: <why>` with codex's line, and exits 1, even when codex exited 0.
When codex fails for no limit, timeout or unreachable output, codex-review prints `codex did not review: codex exited <n>` and exits as codex did.
Whoever runs codex-review treats either line as a skip: no one runs it again, a builder carries on, and the PR says `codex skipped: <why>`.

**Draft PRs.** A builder opens its story PR as a draft (`gh pr create --draft`), so nobody can merge it before its review passes.
Where the repo does not support draft PRs, it opens the PR without `--draft`.
With `codex = off` or `builder_codex = off`, the PR opens ready instead: the repo's review bot is then its only second look, and a bot may skip a draft.
CI runs on a draft as on any other PR, and `watch`, `wait --lead` and the `queued:` lines read a draft like any other PR.
When the review passes, the review agent runs `swarm.sh _pr-ready <slug> <PR URL>` before `swarm.sh review` hands the PR on.
`_pr-ready` marks the PR ready for review when `.swarm/reviews/<slug>.md` passes the PR's head with nothing to fix and the PR is an open draft.
A head that `swarm.sh merge` or `review --head` made by merging the base into the passed head counts as passed, as the `base-merged` and `base-accepted` lines in `events.tsv` record.
A round with findings writes them to the round file, not the findings file, so the PR stays a draft.
`_pr-ready` never turns a PR back into a draft, and leaves a PR that is not a draft as it is.
When it marks the PR, its line names the head it marked, and the agent waits on that head before any merge.
When it marks nothing, it prints `not marked ready: <PR URL> is left as it is, as <why>`.
It marks nothing while a review bot's thread on the PR is unresolved or its threads cannot be read (§ Review bots' threads), and exits 1 then, as for a file that is no pass.
Exit 5 means the PR's head moved since the review, or while `_pr-ready` read its threads: the agent goes on to `review`, which refuses that head as moved or takes it as adding only merges of the base.
When `review` takes it, the agent runs `_pr-ready` once more, which then finds the `base-accepted` line and marks the PR ready.
Exit 1 means the findings file is missing, unreadable or no pass, the PR is not open, or a review bot's thread on it is open or its threads cannot be read: the agent hands nothing on and sends its conductor a stop note.
Exit 3 means a read of the PR or `gh pr ready` failed after the findings file passed, and the agent runs it once more.
`swarm.sh merge` marks a draft ready itself once its checks have passed, since `gh pr merge` refuses a draft.
It then stops, and the merge comes in its next run ([reference-merging.md § Merging](reference-merging.md#merging)).
Board PRs are not story PRs, and still open ready.
A workflow whose `pull_request` trigger lists `ready_for_review` runs again on the head when the PR is marked ready.
So a review agent that marked its PR ready waits on `wait-pr --head` before it merges, and when `swarm.sh merge` refuses the head as not green, it waits the same way and runs the merge once more.
When merge stops after it marked a draft itself, the agent runs the `wait-pr` that merge's line names, on the head it names, and then the merge once more.
A run that GitHub starts only after that wait has ended is not waited on, so keep such a check required on the base: GitHub then holds the merge until it passes.
A workflow that skips draft PRs (`if: github.event.pull_request.draft == false`) runs nothing before the review, and a skipped check counts as passed, so drop that skip in a project the swarm builds.

**Mutation proofs.** A builder proves each new or changed test can fail: it breaks what the test guards, sees it go red, and pastes the test's FAIL line into the PR body.
When it opens a red run (a do-not-merge PR that shows the test going red in CI), its brief has it push nothing more to that branch once the target check has gone red: each push runs the whole CI again.
The review agent closes the red run at the start of its next round ([reference-review-before-closing.md](reference-review-before-closing.md)).
Before `gh pr create`, and before each push that adds a test, its brief has it write the PR body to a file and run `swarm.sh fail-lines <body-file>` in its worktree.
fail-lines runs the check `swarm.sh findings` runs once the PR is open ([reference-logs.md § The outer loop](reference-logs.md#the-outer-loop)).
So a missing FAIL line is fixed before the review round, not found in it.
Before its green step, a review agent's start brief lists each test the PR adds whose FAIL line the body lacks, as findings' `rules-unchecked` line; it lists nothing when every new test has one.
When gh cannot give the PR's body or diff, the brief says the check could not run and why; `review-agent --next` adds no list, since the green step's `swarm.sh findings` prints it each round.

**The security pass.** Some stories get a security checklist in codex's review prompt, after the scope rule.
A story gets it when it is `risk: high`, or when its touches, its title or its scope (the text above its first bold line) name credentials, tokens, secrets, auth, identity or permissions.
The match ignores case, and "author" does not count as auth.
The fallback reviewer gets the checklist too, since its brief carries the same prompt.
The checklist asks about five things, each with its own finding kind:
- `security-secrets`: a secret printed, logged, written to a file, a commit or a PR, passed on a command line, or inspected with a denylist.
- `security-auth`: an auth or permission check that is missing, skipped on one path, or checks the wrong subject.
- `security-injection`: outside input that reaches a shell, a query, a path or a pattern unvalidated.
- `security-privilege`: a token, role, scope, permission or file mode wider than the change needs.
- `security-fails-open`: an error, a timeout, a missing value or an empty result that lets the action go ahead.

codex starts each such finding's title with its kind, and the builder's brief says to log the finding under that kind.
So `swarm.sh flow reviewers` counts each kind apart.
At planning time, each `risk: high` story's skeptic in `/plan-epic` asks the same five questions of the plan.

### The driver's bumps

Dependabot opens one PR a month for the SQLite driver, `modernc.org/sqlite`, and the modules it links (the `gomod` entry of `.github/dependabot.yml`).
It is monthly because each merged bump names a patch release, which restarts every agent.
The driver and its `modernc.org/libc` move in one PR, as the entry's one `modernc.org/*` group does; `TestDriverBumpLibcMatchesSqlite` in `internal/layers/driver_bump_test.go` fails when go.mod's libc is not the version sqlite's own go.mod names.
The PR is reviewed and merged as an actions bump is, and ships as a patch ([a dependency bot's bump](reference-merging.md#releases)).
A bump that links a new module fails `TestLinkedModules` until the user agrees to that module and it is added to `internal/layers/modules.txt`.
CI caches no module: each job that builds downloads about 45 MB, and go.sum checks it.
An outage of Go's module proxy turns the required checks red until a rerun.
`TestGateSteps` and `release.yml` both want `cache: false`.

## Commands

**`swarm.sh conduct <epic>`**
Start a fresh conductor for one epic.
`swarm.sh conduct --backlog` starts one for the ready stories that have no epic.
`watch --backlog` follows their PRs.
It refuses, exits 1 and starts none while that conductor is in its pane with no report, whatever its state: `conduct: <conductor> runs already in pane <pane> and has not reported, so no second one was started; to replace it, run swarm.sh close <conductor> first`.
So a live conductor is never renamed `<conductor>-done`; only one that has reported and gone idle is.
It holds `.swarm/locks/<conductor>` from its first check to its end, so a second start in that time is refused too: `conduct: another swarm.sh conduct is starting <conductor>, so this one started none (<lock>: still held)`.
A lock whose holder was killed is taken over.
When herdr could not list its agents it starts none, since what runs is then not known.
Once the conductor has started, it hands the lead the notes an earlier one left in its inbox, and prints `handed the lead the old notes in <file>: <the lead's file>` for each file that held any ([reference-lead.md](reference-lead.md#the-lead)).
A note told while it does so stays in the inbox, for the new conductor.
Notes it could not hand over go back in the inbox, and a `warning:` line on stderr says why and which file they are in.
Under `merge = agent` it refuses while Claude Code's settings have no allow rule for `swarm.sh merge` (§ Merging, the conduct preflight).

**`swarm.sh fail-lines <body-file>`**
Check, before the PR opens, that the PR body in `<body-file>` has a FAIL line for each new test in the worktree.
It reads the diff from the merge base of `HEAD` and `origin/<base>` to the working tree, and counts each untracked test file git does not ignore as new.
It reads each stacked parent the body names after `Merge after` as findings does: from the parent's base to the merge base of its head and `HEAD`, so a parent's own tests need no line.
It asks gh for each parent's base and head, and fetches the base and, when the clone lacks the head, the parent PR's `refs/pull/<n>/head`, which stays after GitHub deletes a merged branch.
So the story's branch need not be pushed yet.
It prints findings' `rules-unchecked` line for each test with no FAIL line, naming `<PR URL>` for the PR, and exits 1.
With none it prints nothing and exits 0.
A parent gh or git cannot read prints `FAIL lines: stacked parent <PR URL> not read (<the call> failed), so its new tests count as this PR's`.
A body file, checkout, base or diff it cannot read exits 2 with one line.
It changes no file: its fetches update only origin's refs.

**`swarm.sh next`**
Print the next step, and why on the lines after it.
Before all else it prints a line for each open request of the user's, from the project's store ([§ The lead](reference-lead.md#the-lead)).
Before the step it prints its front lines from local reads that no time limit cuts ([§ The lead](reference-lead.md#the-lead)).
While a conductor works, it also starts a conductor for any ready work that has none (§ Building).
After any step inside herdr, it also starts one for an active epic, or the backlog, whose story in review waits on a review agent and has no conductor ([§ The lead](reference-lead.md#the-lead)).
For a conductor that herdr reads done or idle with only its own `swarm.sh` waits live, the why after `wait <conductor>` says it is between turns and that `swarm.sh tell <conductor> note <file>` prompts it.
Its reads of herdr, gh and Claude Code's session list share 30 s, counted from when it starts reading (`SWARM_REPORT_SECONDS`), the reads that decide a conductor start included.
It reads herdr's agent list once and answers every later agent list from it.
A read still running at that point is cut, the step is worked out without it, and a `skipped (over 30 s): <reads>` line after the step names each cut read, such as `herdr agent list`, `gh pr list` or `ci_gate age`.
The reads it makes once per repo for its `queued:` lines (each repo's `gh repo view` of its origin, then that repo's `gh pr list`) run all at once, through the binary's `_report-reads` entry, while the lines are worked out, so a board of many repos waits about as long as its slowest repo.
When `gh_api`'s rule gives REST, or GitHub's hourly limit refuses `gh pr list`, the PRs come from `gh api` instead: the open list, then `mergeable` for each PR about to get a `queued:` line ([reference-models.md § Settings](reference-models.md#settings)).
A repo whose name `.swarm/repo-names` keeps for its origin URL has no `gh repo view` among them, as under `swarm.sh watch`.
It keeps each answer in `.swarm/report-cache/` for 90 seconds, and the list of your own PRs behind the `unlisted:` lines too, and a `next` within that time takes it from there and asks GitHub nothing for that repo, even past its deadline.
A read of these that the deadline cuts goes on in the background until it ends or 90 seconds pass, and its answer is kept too, so the next `next` finds it.
A cut read of these also shows in the section it feeds, in place of its lines: `not checked: <repo>'s open PRs waiting for a review (gh pr list cut at 30 s) (<conductor>)`, or `(gh repo view cut at 30 s)` for its origin.
A cut read by REST says `gh api` there, and one of a PR's `mergeable` shows as `not checked: whether <repo> #<n> <branch> waits for a review (gh api cut at 30 s) (<conductor>)`.
A cut `ci_gate age` read of one PR shows as `not checked: whether <repo> #<n> <branch> waits for a review (ci_gate age cut at 30 s) (<conductor>)`.
A cut of the whole `queued:` read is named `queued: lines` on the skipped line.
After the `queued:` lines, `next` prints each green `no-review:` line `wait --lead` would print, which reads the heads pass's PR list and no gh, unless a `queued:` line names the same story and head ([§ The lead](reference-lead.md#the-lead)).
A cut read can change the step.
Without herdr's agent list it can miss a working conductor.
Without `claude agents` or `herdr agent read` it can show a conductor stopped on an expired login, an API error or a model error as still working. For a conductor stopped on a model error, the step is `wait <conductor>` with a `stuck:` line: a resume in the same session cannot clear it, so the restart rule starts the conductor in a fresh session.
Once a read that decides a start is cut, next starts no conductor, and names each one it would have started: `no conductor started: <conductor>: a read it needs was cut at the report's deadline; run swarm.sh next again`.
So run `next` again whenever it prints a skipped line.
Writes, and a start once begun, are never cut, so a slow start runs to its end.
After the step it prints an `unlisted: <PR URL> (<head>): ...` line for each open PR you opened whose head is not a `story/*`, `board/*` or `release/v*` branch and that no story or epic lists, or `unlisted: not checked: ... (<why>)` when that one gh read fails or is cut ([§ The lead](reference-lead.md#the-lead)).
Each run reads the board's story, epic and HLD files, and their board state, once at its start, so an edit made to them during the run shows on the next run.
A board-state change next makes itself, such as a conductor it starts, shows at once.

**`swarm.sh plan-unasked [--declined] <epic>`**
Record, in board state, that a `later` epic `next` offered (its dependencies done) has had its unasked plan.
The lead runs it before that `/plan-epic`.
`next` offers the epic no more.
The gate lists it as planned unasked on that date: with no stories yet, run `/plan-epic <epic>` again if that plan stopped; with stories, set it `active` with `agreed: <today>` to start it.
With `--declined`, the user declined the plan, and the gate says that instead.

**`swarm.sh review-agent <slug> <PR URL>`**
Start a review agent for one story's PR, scoped to its `touches` and **Done when**.
It writes `.swarm/reviews/<slug>.md` and returns at once; a conductor runs it once for each PR that opens.
When a start runs nothing, it waits 3 seconds and starts again, up to 3 starts in all, so it can take three times as long.
That covers herdr's `pane ... not found`, `the pane's shell did not take the agent's environment` and `agent_not_found` with nothing sent, and an unclear start that left no agent running (no pane, a session that is gone, or no status from herdr).
Each try logs `review-agent:try <slug> (try N of 3) started` in events.tsv as it begins, before the brief goes out.
Each failure it retries logs a `review-agent <slug>` line ending `(try N of 3)`, and a third failure is the command's own line, ending `(try 3 of 3)`.
An unclear start whose agent runs or cannot be listed is never tried again.
When the command is cut off with tries left, `wait --lead` runs it again from the next try ([§ The lead](reference-lead.md#the-lead)).
The agent never edits the PR's code.
When the PR body, or a file it names, says an input the change needs is undecided, left for the lead or made by nothing yet, the agent passes the PR only if a story the PR's story depends on supplies it, and otherwise stops with `stopped: <the input> is not supplied by any story <slug> depends on`.
It refuses a PR in another repo than the story's worktree, and records it in `.swarm/unreviewed/<slug>` for the conductor's report ([§ Review before closing](reference-review-before-closing.md)).
When the story's worktree is clean and behind the PR's head by merges alone, such as GitHub's merge of the base into the PR, it fast-forwards the worktree to that head, says so, and goes on.
The head is fetched from origin first when the worktree lacks it.
A worktree with uncommitted changes is refused with a line that names them, one that the head adds a commit to that is no merge is refused as before, and nothing starts.
`--next` and `--recheck` fast-forward the worktree the same way.
The plain start refuses a story whose text below the front matter changed after its build began: it names the sha256 of both texts, cut to 12 characters, and starts nothing.
`swarm.sh story` writes that hash to `.swarm/briefs/<slug>.story.sha` each time it writes the builder's brief.
A change to the front matter alone, such as a longer `touches`, does not stop the review, and neither does a missing hash file.
To build the changed story again, run `swarm.sh close <slug> --drop`, then `swarm.sh story <slug>`.
To keep the build and have it reviewed against the text as it is now, delete the hash file and run `review-agent` again.
`--next` and `--recheck` do not check the text.
A PR that changes over 300 files is refused with its count and `split it`, by `--next` and `--recheck` too, since `swarm.sh merge` cannot read that many ([§ Merging](reference-merging.md#merging)).
A read of the PR's head right after a push or a PR open can still give the head before the push.
When the clean worktree's HEAD descends from the head gh reports and origin's `story/<slug>` is at it, the plain start reads the head again, up to 3 more times, 2 seconds apart, and starts once gh reports that HEAD.
Every other worktree not at the head, and `--next` and `--recheck`, are refused after one read, with the same line as before.
When `swarm.sh merge` refuses with `base merge unchecked:` (GitHub merged the base into the PR, and merge could not check the new head), the agent moves its pass aside and runs `review-agent --next` at once, which fast-forwards its clean worktree to the new head with no builder open.
It then reviews the new head in the same session, with the green step and the round `--next` printed.
Only when `--next` refuses, as the worktree has uncommitted changes or is off the PR's line, does it nudge the builder to pull its branch (`git pull --ff-only origin story/<slug>`) and follow the new head.
When that nudge's tell refuses with `could not reach`, no builder is open, and the agent stops with a stop note to its conductor naming both refusals.
When Claude Code denies the agent's merge, it runs nothing in its place and adds a `needs-user:` line to its stop note, which puts the PR on your list ([a merge Claude Code refused](reference-merging.md#merging)).
On a pass it runs `swarm.sh review <slug> --head <SHA> <PR URL>` with the head it reviewed, then merges the PR with `swarm.sh merge --head` under `merge = agent` or a `merge` grant, or leaves it for you ([§ Building](reference-building.md#building)).

**`swarm.sh review-agent --next <slug> <PR URL>`**
Run by `review-<slug>` from its own pane: its next review round, in the same session, with no new agent.
Once the worktree is at the PR's head with nothing uncommitted, it moves the last findings to `.swarm/reviews/<slug>.md.prev`, records the head, and prints the round and what it runs (its gates and no codex, on every round, and from round 2 no tests of its own, whatever `review_verify` says; round 1 again, after a follow, prints round 1's line), then the `swarm.sh dropped-lines` command on the head it records, against the story's base (`base_for`).
It refuses, changing nothing, in these cases:
- when it cannot tell that base
- from any other pane
- when the board has a story named `review-<slug>`
- when no findings went to the builder since its build started, by a findings `tell`, a findings step-up or a `--recheck` refused with a full round due (round 1 is always a plain `review-agent` start)
- when this build has no ok `review-agent` start, so the pane is an earlier build's
- while that round has already started with no findings sent, and no such refused `--recheck`, since, so it never puts a finished review aside unread

Two of those refusals, the one for no findings since the build started and the one for a round already started, give way in one case: when this build has an ok `review-agent` start, no findings went out since that round started, and the PR's head is no longer the one in `.swarm/reviews/<slug>.head` (a push mid-review, or after a pass), it follows the new head.
It runs the same checks, moves the findings aside and records the new head as above, and prints the same round again, naming the new head and the one it moved from, so the round count stays.
Follows are not capped: each costs one review of the new head, as a new review agent would.
When it cannot read the PR's head to tell, it says to run `--next` again.
When herdr cannot list its agents, it says to run `--next` again, not to start a new review agent.
events.tsv logs it as `review-agent:next <slug> ok (round <n>)`, a follow with the round it repeats, which flow's review-agent start counts and review_wait do not read; `outcomes`' `green_to_review_min` reads it as a round start.

**`swarm.sh review-agent --recheck <slug> <PR URL> <old head> <file:line>...`**
Run by `review-<slug>` from its own pane after the builder pushes a wording fix, in place of a full review round.
`<old head>` is the head it last reviewed, as `.swarm/reviews/<slug>.head` records it, and that round's findings to fix must already be written to its round file, `.swarm/reviews/<slug>.round.md`.
Each `file:line` must appear in that file's `## Findings` section as a whole path (or under the worktree's own path), with the line number as at `<old head>`, every finding there must cite one of them, and every `file:line` a finding cites must be one of them (a range or list such as `doc.md:3-5` or `doc.md:3,8`, or a bare `:8` later in the finding, never is).
It passes only when the worktree is at the PR's new head with nothing uncommitted, `git diff <old head>..<new head>` rewrites each named line and nothing else, and the new head is green.
Green means what `swarm.sh wait-pr` waits for: every check is green, and so is each workflow that a `pull_request` into the base runs for the PR's files, so a workflow with no run on the new head yet counts as CI still running.
For that it reads the PR's base branch and changed file count first, within 60 seconds (`SWARM_RECHECK_CI_SECONDS`); a read that fails says to run `--recheck` again.
Every line the diff removes or rewrites must be named, and no hunk may add more lines than it removes.
A file added, deleted, renamed, binary or with a new mode fails it, and so does an empty diff.
On a pass it writes the new head's findings file, `.swarm/reviews/<slug>.md`, as a pass (its `head:` line, a `## Findings` section saying the wording recheck passed, and a `## Handled by the review agent` section carrying the round file's, the points the agent declined or found out of scope and already logged and rebutted), keeps any file already there as `<slug>.md.prev`, and records the new head. events.tsv logs it as `review-agent:recheck <slug> ok`, which counts no round, so the next `--next` prints the same round.
Otherwise it exits non-zero, writes nothing under `.swarm/reviews` and says why.
When the old head, its findings or the diff rule the recheck out, or the new head is red, it names `swarm.sh review-agent --next <slug> <PR URL>`, the full round that is now due.
That refusal counts the round the wording nudge did not, once per round, so the `--next` after it runs.
When CI on the new head is still running it says to wait (`swarm.sh wait-pr`) and run `--recheck` again, and when it cannot read CI within 60 seconds (`SWARM_RECHECK_CI_SECONDS`) it says to run `--recheck` again.
A bad argument, another pane, a board story named `review-<slug>`, herdr not answering, or a worktree not yet at the PR's head says what to fix first.

**`swarm.sh status`**
Show started stories with no live agent and PRs whose review agent never started or went (No agent, with each one's exit), agents that need a look (each row ends `[pane <pane>, workspace <label>, tab <label>]`, as `where` prints them, with herdr's workspace and tab lists read once, after the pane checks and before the binary's own pane reads for the rows, with the Stacked, Waiting on you and Next reads after them; a tab with no label shows the name swarm-dev gave it with the tab's id, `tab t1 (w1:t3)`), stacked builds whose parent moved or merged, what waits on you, and what runs next.
A Claude agent whose session reads busy while herdr reads it done or idle, with only its own `swarm.sh` waits live in the background, shows as `idle: between turns, only its own swarm.sh wait or watch runs`, and counts as idle.
Its herdr, gh and claude reads, each agent's pane read included, and its git fetch and ls-remote, share a 30-second deadline (`SWARM_REPORT_SECONDS` sets another, for a test).
One network read is left out on purpose: `git remote set-head origin --auto`, which a stacked build's check runs when `base_branches` is empty.
It writes `refs/remotes/origin/HEAD`, and cutting it mid-write would leave a stale ref lock.
A `git fetch` cut at the deadline can leave the same kind of lock: a `.lock` file under the repo's `.git/refs/` that fails later fetches of that ref, builds' and merges' included.
Deleting the file clears it.
A base pick (`swarm.sh base`, or the one a build start, a merge or a stacked check makes) also stops each of its git runs after 5 minutes, that set-head included, and then fails, its line ending `(git ran past 300 s)`.
A read cut off there, or due after it, counts as a failed read, so its section shows what it shows when that read fails, and a last line such as `skipped (over 30 s): herdr agent list, gh pr list` names it.
Each run reads the board's story, epic and HLD files, and their board state, once at its start, so an edit made to them during the run shows on the next run.
A board-state change any swarm.sh makes during the run shows on the next run too, as a file edit does.
The Waiting on you and Next sections are worked out by the swarm binary, which reads the board's files as they are when each of those sections runs.
The Stacked, Waiting on you and Next sections (Next with its `idle:` lines) each start only before the deadline.
One due at or past it does not run: its heading reads, for example, `Waiting on you: skipped (over 30 s)` with no rows, and the last line names it after the cut reads (`skipped (over 30 s): herdr pane list, Stacked, Waiting on you, Next`).
A section that started in time runs to its end, so a run takes at most the deadline plus its slowest section.

Each row under Waiting on you ends with how long it has waited and its link: `<row>, waiting <age>, <link>`.
The link is the PR's URL where the row names one, GitHub's search for a board branch's open PR, or the item's board file.
A stopped agent's login has the agent's pane for its link, and a question's row gives its own wait and exit.
A login that stopped a build has no link, since its exit is the command to run.
The age is in whole minutes, hours or days, and reads `age not known` when no record dates the wait.
A PR counts from the hold, its review or its close, a board PR's branch from its last push, and a board item from the commit that gave it its status.
A row that names several PRs counts from the first of them.
Every PR's row then ends `(ready: not checked)`, since status runs too often to check each one as `swarm.sh ready` does.
The section's last line names `swarm.sh waits`, which prints these rows alone and checks each PR.
Outside herdr, `questions and logins: not checked; run this inside a herdr pane` stands for both, and with no agent list from herdr the row says that instead.

Under Waiting on you, `login: <agent>, its login expired, exit: <exit>` is an agent the agents section calls auth.
Its exit is the one `wait --lead` gives that agent's `prompt: <agent> (login)` line: `/login`, or a fresh session on Bedrock and Foundry, where the row names the token too.
`login: not checked: <why>` means status could not read the agents' sessions, so an expired login may be waiting unseen.
`login: <gh|Claude>, expired or missing, so no build starts, exit: <gh auth login|/login>, waiting <age>` is a login that refused a build's start, from `.swarm/logins` ([The login check](#building)).
Its age counts from the first refusal.
Each `swarm.sh status` and `swarm.sh waits` runs that login's check again, as a start from the same session would, and drops the row when it passes.
It drops Claude's row too when the session runs on Bedrock, Foundry or Vertex, where no build uses that login.
It says so on stderr: `swarm: the <gh|Claude> login works again, so it is off the list`, or `swarm: no build here uses the Claude login, so it is off the list`.
The row stays while the login is bad, and when the check cannot tell: offline, with no answer in 10 seconds, or in a session without a variable the refused story's `env:` names.
A check that the report's deadline cuts keeps the row too, and the `skipped` line names it.
With no row, neither command checks a login.
It shows outside herdr too.
`login: not checked: .swarm/logins cannot be read: <why>, exit: remove the file, and the next start writes it again` stands in its place when that file cannot be read.
Under Waiting on you, `refused merge: <slug> <PR URL>, Claude Code refused the swarm's merge, so it waits for your yes (<reason>)` is a PR whose review passed and whose merge Claude Code denied the review agent.
The reason is the one Claude Code gave, and the wait counts from the review agent's stop note.
It is the PR's only row: a story with one has no `awaiting your merge` row.
It stays when the PR's head moves, and goes once the story leaves the board or a new review agent starts on it.
It comes from the `needs-user:` line of `.swarm/reviews/<slug>.stop.md` ([a merge Claude Code refused](reference-merging.md#merging)).
Under Waiting on you, `board PR open: <branch>, <link>` is a board or release PR the user merges, with GitHub's search for its open PR as the link.
It comes with `merge = human`, for a pushed `board/*` or `release/v*` branch that still has a worktree here, unless an HLD's `merge` or `release` grant covers the PR.
`board PR open: <PR URL>` is a PR the swarm was to merge and `swarm.sh merge` held for the user, as its last `merge` line in events.tsv says.
A hold for a release freeze has no row, since the lead lifts it.
`board PRs: not checked: <why>` means git could not list the branches.
Status reads the board PR rows from this clone and asks GitHub nothing, so a PR that ended on GitHub keeps its row until this machine fetches the merge or removes the worktree.

**`swarm.sh story [--strict] <slug>`**
Build one story.
It warns when an open story of another epic touches the same part (or one that starts with it) or both name the bare file; `--strict` refuses instead, and conductors always pass it ([details](method.md)).
It refuses while the gh login, or the Claude login of a session that runs on one, has expired or is missing ([§ Building](reference-building.md#building), The login check).
It refuses a story whose file in the main checkout has an edit `origin/<base>` lacks, uncommitted or in a local commit ([§ Building](reference-building.md#building), Board state).
Before it reads anything, it refuses a project that is a board PR's worktree, `<repo>-wt/_board-*`, as `SWARM_PROJECT` can name one: that worktree's board is a stale copy, and the refusal names the main checkout to run it from.
When a start runs nothing, it waits 3 seconds and starts the builder again in the same worktree with the same brief, up to 3 starts in all.
That covers herdr's `pane ... not found`, `the pane's shell did not take the agent's environment` and `agent_not_found` with nothing sent.
Each failure it retries logs a `story <slug>` line in events.tsv ending `(try N of 3)`, and a third failure is the command's own line, ending `(try 3 of 3)`.
A start whose brief may have gone (herdr may have sent it) is never tried again, and neither is one whose pane may still be open: it could not be closed, or herdr could not list its agents or panes.
Running `swarm.sh story` again on a story that has started is refused while its build is in use or holds work: it has a build already, and the refusal names what holds it.
Something holds it when herdr lists a builder or review agent of the slug, a pane is open in the worktree, or herdr cannot say.
It also does when the worktree has uncommitted work, a commit is on neither `origin/story/<slug>` nor `origin/<base>`, or `story/<slug>` has an open PR.
Once nothing holds it, as for a slug reused after its old build finished, `story` removes the old worktree and the local `story/<slug>`, says so, and starts afresh.
A story whose only build is `origin/story/<slug>`, with no worktree or local branch here, has started on another machine.
`story --strict` refuses it with `started elsewhere: origin/story/<slug> has no worktree here`, and starts nothing.
Plain `story` still refuses it while that branch has an open PR, and otherwise starts it afresh.
The new builder's brief says that origin may still have the old `story/<slug>`, which its first push replaces with `--force-with-lease`.

**`swarm.sh wait --until-report conduct-<epic>`**
Wait, with no timeout, until an epic's conductor writes its report, waits on a prompt, exits or needs a login.
`/swarm-dev:swarm` runs it for you.

**`swarm.sh waits`**
List what waits on the user and nothing else: the rows `swarm.sh status` prints under Waiting on you, without its last line, and with each PR checked.
Both commands build the rows with the same code, and each run works them out again, so an item goes once the board shows it done.
It reads herdr's agent and pane lists and `claude agents` once each, under status's 30-second deadline, and names a read cut there in a last `skipped (over 30 s): ...` line.
When that read is the one that dates a row, the row says `age not known`.
It reads no agent's pane and works out no next step.
It writes no line in events.tsv, and no file but what the PR reads keep: `.swarm/gh-etag`, `.swarm/gh-rate`, the log of its gh calls (`.swarm/gh-calls.tsv`) and the workflow-file cache.
Where `.swarm` cannot be written, it still prints every row.
An argument it does not know exits 2 with the usage.

It checks each PR on the list as `swarm.sh ready` does ([Is a PR ready](reference-merging.md#is-a-pr-ready)), up to 5 at once, and gives each PR a row of its own:

- A ready PR's row ends `ready: <sha7>`, the head it is ready on.
- Any other PR's row starts `not ready:`, keeps its tag such as `(protected path)`, and ends with every reason in brackets.
- A reason that starts `not checked: <what>` is a read that failed or that the 30-second deadline cut, and the PR may still be ready: run the command again.
  The last line then names `swarm.sh ready's reads` among the skipped reads.
- A merged or closed PR has no row, even before `reconcile` has moved its story on.
- A row that names only a branch, such as a plan PR's, gets the branch's PR from the project's own GitHub repo, and then links that PR.
  When gh finds none, the row stays as `not ready:`, with `not checked: the PR of <branch>: <why>`.

For example, `not ready: awaiting your merge (protected path): login https://github.com/o/r/pull/7, waiting 3 h (open review thread by alice: b.go:3: Why this name?)`.

The check makes 3 GraphQL calls a PR: the PR, its checks and its first page of review threads.
With 10 PRs in review that is 30 GraphQL calls a run, and 360 an hour at a run every 5 minutes.
It adds 3 REST calls a PR on a green head: its merge commit, the states of the repo's workflows and the files it changes.
The first run on a merge commit adds 1 for the list of its workflow files and 1 for each file, which the workflow-file cache then keeps.
A REST answer that has not changed since the last run costs none of REST's budget.
These numbers hold for a PR with one page of threads (100), whose row has its URL and whose checks are read by GraphQL.
Each more page of threads adds 1 GraphQL call, and so does each row that names only a branch.
While GraphQL's budget is nearly spent, or where `gh_api` says so, the checks are read by REST instead.
`TestWaitsReads` in `cmd/swarm/waits_ready_test.go` holds these numbers.

**`swarm.sh waits --decisions`**
List only what the user has to decide or answer, oldest first, with any of unknown age last.
That is each ready story no agent builds, each later epic, each draft epic and draft HLD that is the user's, each HLD that cannot be planned, and each agent's question.
Each row ends `holds up: <slugs>`, the open stories and epics that wait directly on it, or `holds up nothing on the board`.
A question holds up the story its agent builds or reviews, or the epic it conducts, until that is done.
It is for reading before the user leaves: the lead still asks one question at a time.

**`swarm.sh waits --projects`**
List what waits on the user in every project on this machine: each project's path, then what `swarm.sh waits` prints there.
The projects are those `swarm.sh lead` has listed in `$HOME/.swarm/projects`, in that file's order ([`swarm.sh lead`](reference-lead.md#commands)).
Run it from any project: the one you are in is there only if it is listed.
The projects' runs go at the same time, each with its own settings, gh log and caches, and each is cut 15 seconds past the 30-second deadline.
Each run checks its own project's PRs, so a slow or failed check leaves the other projects' sections as they are, and the GitHub calls of all the projects add up.
A project it cannot list has one line in place of its section: `gone: no such folder`, `no swarm config there` (no `.claude/swarm/config`), or `could not be read: <why>` for a run that failed or was cut.
It exits 0 all the same, and removes no line from the list.
With no project listed it says that `swarm.sh lead` adds each one, and with `SWARM_PROJECTS=` set empty it says the list is off.
A list it cannot read, such as a symlink, exits 1 with why.

**`swarm.sh waits --since <time>`**
Sum up what happened while you were away, in three parts: what merged, what was held or escalated, and what came to wait on you.
`<time>` is a duration back from now (`8h`, `90m`), a day (`2027-01-01`, from its local midnight) or a local minute (`2027-01-01T18:00`).
Any other text, and a time in the future, exits 2 with the usage.

- Merged has one line for each item, with its PR's URL when a `review` line in `.swarm/events.tsv` names it.
  It counts each `merge` line with outcome `ok`, and each merge you made yourself, which `reconcile` logs as `ok (finished by its PR)`.
  A merge that was refused, held or left unconfirmed is not listed.
- Held or escalated has each story whose lead hold was set or released since the time, with the hold's reason or that it was released.
  A story that moved to a stronger model reads `stepped up to a stronger model`, and one whose last build failed reads `handed to the lead, to reset or drop`, also when it has since been reset or has left the board.
  The holds a conductor makes to pace its builds are one count, since none of them lifts a lead hold.
- Came to wait on you has the rows of `swarm.sh waits` whose wait began at the time or after it.
  Rows whose age is not known are counted in a line of their own, blocked stories among them, since any of them may be new.

A part with no row says `none since <time>`.
When `.swarm/events.tsv` starts after the time or cannot be read, each part says that instead, as `not known: ...`, or as `there may be more: ...` under the rows it has.
This form asks GitHub nothing, so each PR's row ends `(ready: not checked)`, and its last line names `swarm.sh waits`.
