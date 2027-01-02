---
description: Use when asked to build, continue or run the epic, the swarm or the next step. Runs the whole chain from wherever it stands (epics, stories, builds), stopping only where the user must decide
---

The board is the directory `swarm.sh config board_dir` prints (`docs/` unless the project's
`.claude/swarm/config` says otherwise); every `docs/epics/` and `docs/stories/` below
is inside it.

Before any other step, run `swarm.sh lead`.
If it prints a `superseded:` line, another session leads this board, so end this session's loop.
A line that starts `superseded: a background session takes no lead` means this session is a copy Claude Code left running in the background: end its loop the same way, and show the user the line, as only they may make this session the lead.
For a dynamic `/loop`, call ScheduleWakeup with `stop: true`; for a cron `/loop`, run CronDelete on the job CronList shows.
Start no agent and no `swarm.sh wait --lead`, and run nothing else.
Tell the user in one line that another session leads this board and that ending this one is theirs, then end the turn.
On any other line, go on.
Each `/loop` tick runs it too, and in the lead's own session that changes nothing.

Drive the chain end to end, picking up wherever the board says it stands. Requires herdr
(`HERDR_ENV=1`); if not inside herdr, say so and stop. Read `${CLAUDE_PLUGIN_ROOT}/docs/method.md`,
`${CLAUDE_PLUGIN_ROOT}/docs/lead-by-hand.md` (the steps a lead still takes by hand, and when) and,
for the sections method.md names, `${CLAUDE_PLUGIN_ROOT}/docs/reference.md` (the commands, and which
`docs/reference-<group>.md` file holds each other section) and those group files first if you have not this session.

If neither `<board>/stories` nor `<board>/epics` is a folder, the project has no board yet. First run
`swarm.sh doctor` from the project's git root. If it prints a `missing:` line, show the user each
`missing:` line with its fix, and stop: the fixes are theirs.

Whenever doctor prints `not confirmed: notification: a test was sent`, ask the user whether they saw the test notification.
If they did, write their words to a file with the Write tool, then run `swarm.sh doctor --asked-file <file>`.
If they did not, tell them what hides it on a Mac: Script Editor not allowed in System Settings > Notifications, or a Focus that is on.
Run doctor again once they have changed it.
With any other reason after `not confirmed: notification:`, tell the user the reason and go on.
This line never holds up the setup.

When doctor prints `not confirmed: outside check:`, tell the user what the line says and go on.
It never holds up the setup either.

When doctor prints `not confirmed: gh login:` or `not confirmed: Claude login:`, tell the user what the line says and go on.

Once doctor prints no `missing:` line, offer to run
`swarm.sh init` from the project's git root, and wait for the user's yes before you run it. It adds
the board, `.claude/swarm/`, the `.gitignore` lines, a CI workflow and a pre-commit hook (both also refuse files under `.swarm/`), then tells the user to run `claude` there once
and accept the folder trust prompt. Only the user can do that, so stop after it.

If `.claude/swarm/brief.md` does not exist, ask the user once, in one message, for their commit
trailers, where credentials live, and commands that must never run. Write only what they said to
`.claude/swarm/brief.md`, under 4 KB. If they decline, write an empty file so they
are not asked again. Do not commit it. Tell the user to commit it, even empty: an untracked brief
stops `swarm.sh reconcile` from pulling a PR that adds the file.

When the board is in the project's repo, make each board edit you write by hand (a re-scope, a new
story, an unblock) in its own worktree with `swarm.sh board-pr`, never in the main checkout. A board
outside the repo is edited where it is, since `board-pr` refuses it. A conductor's scope or body
edit to a story goes through `swarm.sh board-pr` too (its brief says so). `swarm.sh finish` and
`swarm.sh drop` open their own board PR, `finish-<slug>` or `drop-<slug>`, and print the
`swarm.sh merge --board <url>` that lands it: run that, or with `merge = human` hand the PR to the
user, unless `swarm.sh grants <url>` lists `merge` for it, which lets you run it. An edit, a hold
(`hold-<slug>`) or a finish PR gets no `swarm.sh codex-review`: it lands on green CI alone. Only a
plan PR (`plan-<hld>`, `scope-<epic>`) or an agreement PR (`agree-<hld or epic>`) gets one codex-review
pass before it merges; `board-pr open` names the PR's kind on stderr. A `costs: money`
PR, or one stacked on one, stays the user's to merge, grant or not, unless `merge = agent` and `merge_costs = on`, when `swarm.sh merge` merges it. Once it has merged, `swarm.sh board-pr done <that name>` clears its worktree away.

`swarm.sh board-pr start <name>` prints the worktree's path, `<repo>-wt/_board-<name>` (beside the
story worktrees, never one of them), on a new `board/<name>` branch from origin's base. Edit the
board there, then run `swarm.sh board-pr open <name> "<title>" <body-file>`. It refuses if anything
outside the board changed, and otherwise commits with the brief's trailers, pushes and prints the
PR's URL. Run it again to push more edits to the same PR. Once the PR has merged or closed, `open`
refuses, and `swarm.sh board-pr done <name>` removes the worktree and the branch, here and on origin;
run `start` again for the next edit. `done` also clears a start you abandoned with nothing committed.
When a `board/*` or `release/v*` branch is still on origin after its PR ended, such as one whose worktree the drive's tidy removed, run `swarm.sh tidy --delete-origin` once, and tell the user what it kept.
`open` warns, and still opens the PR, for a new code story (`kind: code`, or no `kind:`) that no `/plan-epic` run wrote.
Plan such work with `/plan-epic`. A fix filed from an issue needs no plan: give it `fix: true`, or link the issue in its body.
When that fix is to the swarm's own loop (the conductor, the review agent, the guard or the `wait` commands), give it `loop: true` too, so `swarm.sh next` names its patch at once.
`open`, `finish` and `drop` also print `warning: <file>:<line> links to <deleted file>, exit: change that link in a PR that merges first` for each Markdown link to a file the PR deletes, and still open the PR.
Land the link's change first: the board PR's own checks skip the docs tests, so a broken link stops it in the merge queue.

First run `swarm.sh version`. If it prints a WARNING, show it to the user word for word, then carry on:
an old version still runs.
The WARNING names a newer version on the ref this install follows: `prerelease` for an install from swarm-dev-pre, `stable` for every other install.

When the user has updated the plugin while a conductor runs, run `swarm.sh upgrade` (with no
epic, it moves every agent the project started). It moves them to the new version with `--resume`,
so each keeps its context. It runs detached, prints its pid and its log
(`.swarm/upgrade-<version>.log`), and works in rounds until every agent is moved or 2 hours pass.
It also prints a `will move:` line naming the agents it moves, before its closed check, so a closed agent is named there too.
Before that line, it prints what each release since those agents' version changed, and the release pages.
Its log gets a `moved:` line for each agent as it moves.
An agent whose state read gives no answer for 5 rounds is left on a `not moved: <agent> (<why>)` line, and the rest still move.
A conductor left that way has its builders left with it.
Then it may print a `Lead notes on swarm-dev` report: your memory notes and CLAUDE.md lines that name swarm-dev, by id, each `covered`, `unclear` or `still needed` by the new version.
A `check` one names the docs lines changed since the old version that name a command, flag or setting key it quotes: read those lines, tell the user whether they cover the note, and ask whether to delete it.
It lists your own scripts too, as `script:` lines.
For each one that names the swarm-dev command now doing its job, ask the user whether to delete the script, and delete it only on their yes.
Run `swarm.sh _scar-review --since <old>` to see each one's text, with `<old>` the version the `What changed from` line starts from, and show that to the user. For each covered one, ask whether to delete it, and run `echo y | swarm.sh _scar-review delete <id>` only on their yes. For each still-needed one, ask whether to file an issue, show them the draft (`swarm.sh _scar-review issue <id> </dev/null`), and run `echo y | swarm.sh _scar-review issue <id>` only on their yes.
It ends a few minutes after those 2 hours at most, however long a herdr call takes.
To stop it sooner, send its pid a TERM: it ends within seconds and its log's last line names the agents it had not moved.
Only one runs per project: a second prints the running one and starts nothing. While it runs,
`swarm.sh status` names it and the agents still on an old version. Once status no longer names it,
read the end of its log, one line per agent, and show the user each agent left on its old version
with its reason.
While it runs, upgrade stops each conductor, so your background `swarm.sh wait --until-report` on a
conductor may return. Ignore that return until upgrade is done: do not restart or nudge the
conductor, and do not start a second `conduct`. Then wait on the conductor again.

Repeat until a step below says stop:

1. Run `swarm.sh reconcile` (it takes off the board what you merged, and puts back to `ready`
   what was closed unmerged; an item whose PR left its file on a board in the repo is marked done
   instead, so run the `swarm.sh finish <slug>` it prints), then `swarm.sh unblock` (it readies stories whose blockers have
   merged), then `swarm.sh next`.
   A `superseded: another lead took over at <time>, exit: end this session` line in place of next's lines means another session took this board's lead: end this session's loop (ScheduleWakeup with `stop`, or CronDelete its job), start no agent and no `swarm.sh wait --lead`, run nothing else and end the turn.
   Its first lines may be `request <id> is open (<age>), exit: carry on with it, or tell the user where it stands; swarm.sh work prints its words`, one for each thing the user asked for that is not finished.
   You own each of these, also when an earlier session recorded it: carry on with that request, or tell the user where it stands.
   One marked `standing` is work with no end, so keep it on your loop.
   A `requests could not be read (<why>), exit: swarm.sh doctor` line in their place means a request may be open that next cannot name: run `swarm.sh doctor`, tell the user what it says of the store, and go on with the lines below.
   After those may come front lines, worked out from local files alone, so no
   time limit cuts them: a `conduct <epic>` line for each active epic with a story ready to build,
   whose dependencies are closed and that has no conductor's record, then a `held <slug> (<held_for>), exit: swarm.sh reset <slug>
   <reason>` line for each held story.
   A `finish <epic>: no story left on the board` line comes after the conduct lines, for each active epic whose stories have all left.
   A split epic (`status: split`) gets `finish <epic>: no child epic left on the board` there once no child epic and no story of it is left.
   No conduct or finish line comes while a red main's fix-main is the
   step. Handle each front line by its arm below, then the step.
   After the held lines may come an `idle: conductor <name> has reported (<time>), exit: read <report> and relay it, then swarm.sh close <name>` front line for each conductor report you have not collected.
   After those may come a `lead <slug> is ready and holds <epics> (<n> agent stories wait on it), exit: do its steps, then swarm.sh finish <slug>` front line for each ready lead story that holds an epic open.
   The lead line that the most agent stories wait on comes first, then the one that names the most epics, then board order, so take them from the top.
   A ready lead story whose every **You:** step has a decision gets that line whatever it holds, with `decided: ...` before its exit.
   After the front lines may come a `took-over: this session took the lead at <time> from the session with pid <pid>, which is still open; it no longer leads, and closing it is yours when you like` line, once for each takeover: tell the user the old session is still open and that closing it is theirs, and run nothing for it.
   After them, the first line is the step, the rest is why. Tell the user both in one line. A `skipped (over
   30 s): <reads>` line names the reads next cut to stay within its time limit, and its step was
   worked out without them, so it may have missed a working conductor, or one stopped on an expired
   login or an API error. Run `swarm.sh next` again before acting on a step with that line. A line
   `unlisted: <PR URL> (<head>): no story or epic lists it; ...` names an open PR you opened that no
   story or epic lists, so `swarm.sh merge` would refuse it. Find the `kind: lead` story that covers
   it, run `swarm.sh review <slug> <PR URL>`, then `swarm.sh merge <PR URL>` once its checks are green
   and the merge is yours to make. With no such story, under `merge = agent`, run
   `swarm.sh merge --lead <PR URL>` once its checks are green: it merges the PR as yours, under the
   same holds as a story PR.
   Under `merge = human`, tell the user the PR waits on them.
   If they then ask you to merge it, write their words to a file and run `swarm.sh merge --asked-file <file> <PR URL>` (§ A merge the user asks for).
   An `unlisted: not checked: ... (<why>)` line means the check could not run, so such a PR may be missed;
   run `swarm.sh next` again later.
   A `not checked: ... (<read> cut at <n> s)` line names a read cut at the deadline and the lines it would have fed, such as one repo's `queued:` lines.
   It is not a PR: send it to no conductor, and run `swarm.sh next` again, which takes the reads that finished from its 90-second cache.
   A `no-review: <slug> <PR URL> green with no review on <sha7>, exit: ...` line names a green PR that waited `queue_minutes` with no review and no review agent: run its exit.
   A `lead-hold: <slug> (<why>): ...` line names a story you held with `swarm.sh hold --lead <slug> <why>`: no conductor starts it and no step-up runs until you run `swarm.sh hold --release <slug>`.
   When `<slug>` is an epic, the line says that no plan of it starts: hold an active epic with no stories that way while its plan waits on the user's answer, and `next` passes it over.
   To keep a story back, hold it that way, never with a bare `swarm.sh hold`, which only logs a conductor's wave.
   To stop its running build, run `swarm.sh close <slug>` after the hold: under the hold that counts no attempt and starts no step-up.
   A `prompt: <agent> (<kind>), exit: <exit>` line after the step's why is a stop `wait --lead` found and queued, and the agent is still stopped there, so you see it even when no `wait --lead` runs.
   Handle it as the same line from `wait --lead`, under step 2's `wait <agent>` arm: for `(prompt)`, tell the user to answer it in the pane its exit names, with the wait when the line says `waiting <N> min`.
   A `no-wait: no swarm.sh wait --lead has run for <N> min, exit: swarm.sh wait --lead, in the background` line comes last: no `wait --lead` runs, and there has been no `wait --lead` poll and no event from your pane for 15 minutes or more.
   Do the step, and in the same response run `swarm.sh wait --lead` in the background, as step 2's `wait` arm does.
   The line goes once it runs.
   Lines that
   start `idle:` come after the step and name capacity no step uses; do the step, and handle each
   one too:
   - `idle: <story> waits on <dep> but shares no touches part with it and needs nothing from it`: the
     dependency looks over-broad. Both are stories an agent builds, and the dependency is not in review
     (a story a review holds is left out too). No entry of the story's `touches` clashes with one of
     the dependency's (the same file and the same part or one that starts with it, or both the bare file), and
     the story's `needs:` line does not name the dependency. An entry on a list file, one whose conflicts `swarm.sh merge` resolves itself, clashes with nothing. Drop it from the story's `depends_on`, so
     the story builds beside its dependency; or keep it and name it in the story's `needs:` line with
     what the story uses from it (`needs: <dep> (the function, the flag, the file)`), which silences
     the line. When you drop it and no other
     `depends_on` of the story is still open, set the story's `status: ready` in the same edit:
     `unblock` never readies a blocked story with no dependency left. Make the edit as any board
     edit: through `swarm.sh board-pr` when the board is in the project's repo, where it is when it
     is outside.
     The line comes only when dropping the dependency would leave the story nothing open to wait on.
     A story that also waits on an open epic (in its own `depends_on` or its epic's), on a hand step, or on a dependency the check keeps gets no line, since dropping one dependency would start nothing.
     So does a story under a lead hold, or one whose `stacked_on` parent still holds it.
     `idle: <story> waits on <a>, <b> but shares no touches part with them and needs nothing from them` names every dependency the story can drop together: drop them all in one edit, or name in `needs:` the ones it uses.
   - `idle: <story> is ready with no build, exit: swarm.sh story --strict <story>`: the story is ready and
     an agent can build it, its build has not started, and it has been ready for `queue_minutes`.
     Its `touches` share no part with a story in review or one whose build has started.
     Nothing holds it back, so start it with the exit. While its conductor runs, the exit is
     `swarm.sh tell <conductor> note <file>` instead: write a note naming the story and asking the
     conductor to start it or say why not, and send it. A conductor `next` started itself (its
     `started:` lines) is already running when the line is worked out, so the line names its note.
     When the step is `conduct <epic>` for the story's epic, `next` has not started it, so the line
     still says `swarm.sh story --strict`: run the step instead, and leave the story to that conductor.
     While a note to that conductor has sat unread in its inbox for over an hour, the exit is its restart, `swarm.sh close <conductor>, then swarm.sh conduct <epic>`: run it by the restart rule for a conductor under "More rules for the lead". The start hands you the unread notes as `note:` lines.
   - `idle: <story> is ready with no build, waits on <blocker>'s PR (<file:part>), exit: merge <blocker>'s PR, or add it to <story>'s depends_on`: the story has been ready for `queue_minutes`, but its `touches` clash with `<blocker>`, whose PR is in review.
     When the user merges PRs, tell them this one holds `<story>` back.
     When the swarm does, its review agent merges it; if the PR has a `merge:` or `unmerged:` line, handle that line.
     When the PR will wait, add `<blocker>` to the story's `depends_on` in a board edit, and the story's build stacks on the PR's branch.
   - `idle: conductor <name> has reported (<time>), exit: read <report> and relay it, then swarm.sh close <name>`: a front line, before the step, whatever the step is.
     The conductor wrote its report at `<time>`, and `events.tsv` has no close of it since then, so you have not collected it.
     `next` works it out from the report file and `events.tsv` alone, so a cut herdr read never hides it.
     Collect it as the `collect <agent>` arm below says, then handle the step.
     When a `conduct <epic>` line follows it, a story of that epic turned ready after the report: collect the report first, then start the conductor as the `conduct` arm says.
     When no conductor of that name runs any more, read the report, relay it, then delete the file, as `next`'s `no conductor started: <conductor> is gone` line says.
   - `idle: epic <epic> can start, exit: <exit>`: a draft or later epic in the current stage (its
     `stage:` is the lowest an epic on the board has, or it has none) has nothing left to wait on.
     Everything in its `depends_on` has left the board or is done, or one of its stories that an
     agent builds is already ready. The exit is the epic's case, as epic.md and the `gate` arm below
     rule. `idle: epic <epic> can start, exit: tell the user it can start (/swarm-dev:epic <epic>)` is
     a draft: nothing plans a draft, and it goes active only once the user agrees it, through
     `/swarm-dev:epic <epic>` with them (or, staged under an HLD that grants `epics`, through `next`'s
     `stage` step). `idle: epic <epic> can start, exit: swarm.sh plan-unasked <epic>, then /swarm-dev:plan-epic <epic>`
     is a later epic with no stories and every `depends_on` item done: plan it unasked, read-only,
     as the `plan-epic` arm below does for the one `next` names.
     `idle: epic <epic> can start, exit: the user's go, then set it active with agreed: <today> in a board PR`
     is a later epic whose stories are on the board: on the user's go, set it `status: active` and
     write `agreed: <today>` in the same board PR edit, as `/epic` does. No line
     comes for a staged draft (`next`'s `stage` step sets it active once the tag before its stage is
     cut), for an epic with `parent:` set (a split's children are the user's), for a later epic with
     `unasked_plan:` set (the gate shows its plan or the user's decline), or for the later epic
     `next`'s `plan-epic` step names.
   - `idle: epic <epic> has no plan running, exit: /swarm-dev:plan-epic <epic>`: the epic is active
     with no stories, it is not built (all its stories merged and left the board: `next`'s `conduct`
     step has it), nothing in its `depends_on` holds up its planning, no plan of it runs (no
     `scope-<epic>` record in `.swarm/state` and no open plan board PR), and the step above is not
     `plan-epic` for it. Plan it with the exit, beside the step.
     When its plan waits on the user's answer, run `swarm.sh hold --lead <epic> <why>` in its place, and `swarm.sh hold --release <epic>` once they answer.
   - `idle: epic <epic> has a plan whose lead is done with <n> stories, and its reviewers come next, exit: /swarm-dev:plan-epic <epic>`: as the line above, but its plan stopped before its reviewers started.
     The lead agent's `.swarm/<epic>/lead.json` is newer than the epic's file, and no `codex.json`, `critic.json` or `skeptic-*.json` beside it is also newer than the epic's file.
     Run the exit now: it reuses the lead's answer and starts the reviewers.
     When the step is `plan-epic <epic>`, its why says the same.
   - `idle: epic <epic> waits on epic <dep> for order only: <n> stories share no touches part with it and need nothing from it, exit: drop <dep> from the epic's and those stories' depends_on in a board PR`: the epic is active, and `<dep>` in its `depends_on` holds its stories back for order alone.
     No story of the epic that is not done shares a touches part with a story of `<dep>` that is not done, by the rule of the `waits on` line above, and no story's `needs:` line names `<dep>` or a story of it.
     `<n>` counts only the stories that would start: blocked, built by an agent, with no `held_by:`, no lead hold, and nothing else open in their own `depends_on`, their `stacked_on` or the epic's.
     A split `<dep>` gets no line, since its stories sit in its child epics, and so does a `<dep>` with no open story an agent builds, whose stories the check cannot see.
     In one board PR, drop `<dep>` from the epic's `depends_on` and from each of its stories' that names it.
     In the same edit, set `status: ready` only on the stories `<n>` counts that are left with no `depends_on`, since `unblock` never readies those; leave every other story's status as it is.
     To keep the order, name `<dep>` in a story's `needs:` line with what the story uses from it, which silences the line.
   - `idle: "<project>"`: the step leaves the builders idle (`gate`, `done`, `escalated`,
     `release` or `retro`), no story is one an agent can build, and there are findings to offer: up to five
     `out-of-scope finding: <date> <kind> <PR>: <text>` or `deferred finding: ...` lines (findings
     declined as out of scope or deferred in the last 30 days and not yet filed, newest first).
     File one as a one-off story (through `swarm.sh board-pr`, or where the board is when it is
     outside the repo), then run `swarm.sh log-finding --filed --reviewer lead <kind> <PR> '<text>'`
     with the line's kind, PR and text, so `next` stops offering it; or tell the user why none
     fits. Later stories stay the user's to start, as the gate lists them. Declined out-of-scope and
     deferred findings are the swarm's list of follow-ups, so you need not keep them in memory.
     A deferred finding that a later round or fix proves real, which a conductor's report may name, is logged `swarm.sh log-finding --reviewer escaped <kind> <the PR it was deferred on> "<the deferred row's text, copied exactly>"`, never as a new fixed row.
     A finding the code had already fixed when it was raised is logged `swarm.sh log-finding --stale "<why>" --reviewer <who> <kind> <PR> '<text>'`, never as declined.
     The swarm binary reads these findings.
     When that read fails, `next` offers none and prints two lines on stderr: the binary's own line, which says why, then `warning: the out-of-scope findings could not be read (exit <n>), so no idle finding is offered`.
     Fix what the binary's line names, then run `swarm.sh next` again.
     With no swarm binary, `next` offers none and prints no warning.
   - `lead-bottleneck: the lead has worked <N> min since the last start or hand-off; <M> agents idle; nothing startable, exit: hand the work off by Where each job goes in /swarm-dev:swarm: a one-off story with fix: true or its issue, or a survey agent through swarm.sh agent`:
     you have worked more than 20 minutes with no builder, review agent, conductor or agent of yours started with `swarm.sh agent` (a restart or a step-up counts), while agents sit idle and nothing is startable.
     Stop doing the work yourself.
     Send it down its path in **Where each job goes** below: a one-off change as a one-off story with `fix: true` or its issue linked, an investigation or a light measurement to a `survey` agent started with `swarm.sh agent`.
     The line goes once anything starts.
     It stays quiet while the step is your own work (`retro`, `release`, `stage`, `hld`, `collect`, `escalated`), or a `wait` carries an `also: retro` or `also: release` line.
2. Do the step:
   - `fix-main <slug>`: `swarm.sh merge` found CI on the base red on a commit it merged, printed
     `fix-main:` with the failed jobs' FAIL lines, and wrote the one-off story `<slug>` with them. Or
     `wait --lead` found the base's head red with no such story, and its run wrote `<slug>` the same way.
     `next` names this step only while `<slug>` is ready and nobody has started it. Merge nothing
     else until `<slug>` merges and the base is green, and never wait on an unrelated PR to fix it.
     If a conductor is still working (`swarm.sh status` lists one with no report), write a note
     telling it to start `<slug>` at once, ahead of every other story, send it with
     `swarm.sh tell <conductor> note <file>` (once: skip it if you already sent that note), and
     handle the step as `wait <conductor>`. Otherwise handle it as `story <slug>`. Once its build
     has started, `next` names the usual steps for it: `resume`, `wait`, or the gate with its PR
     waiting on a merge.
     A second fix-main story for the same red that nobody has started goes with
     `swarm.sh drop <slug> <reason>`, which takes it off in place, with no board PR.
   - `no-agent <slug>`: the story's build started, but no agent works on it and no tell, wait-pr
     or merge is running for it. It is the line `wait --lead` prints as
     `no-agent: <slug>, exit: <exit>`, and `next` names it ahead of a conductor's wait so the wait
     cannot hide it. The why ends with the exit. A conductor may still be working behind this
     step: when `swarm.sh status` lists one with no report, start its watchers before the exit,
     `swarm.sh wait --until-report <conductor>` for each one and `swarm.sh wait --lead`, in the
     background, in the same response that read `next`. The exit can be a backgrounded wait-pr
     and then a merge, and the conductor must not go unwatched while they run. When one of those
     waits returns, act on it as `wait <agent>` says. Then run the exit as that line's handling
     under `wait <agent>` says: for a ready story, `swarm.sh restart <slug>` or
     `swarm.sh hold <slug> <reason>`; for one in review, the merge, review-agent or `gh pr list`
     the exit names, with `swarm.sh wait-pr <PR URL>` first only before the merge.
     `next` names each line once, so its next run goes on to the other steps even when the exit did
     not clear the story. If that leaves the story stuck, list it for the user
     with why. While a conductor works, `next` also starts conductors for other ready work and prints
     `started:` or `no conductor` lines after the why: handle them as under `wait <agent>`. Then go
     back to 1. A `could not reach <name>:` refusal from `swarm.sh tell` is final: the agent has no
     pane, or its session has ended, and the refusal names who acts on it. List the story under no
     agent and never tell it again.
   - `wait <agent>`: a conductor is working. Run `swarm.sh wait --until-report <agent>` in the
     background, in the same response that read `next` and before any other work: a side task the
     user asks for meanwhile must not leave the conductor unwatched. It has no timeout. It returns
     once the conductor has written its report, is not idle (its session is waiting on a prompt, or
     gone), or prints `auth` or `stuck: ...`, not each time it idles on its own background work.
     `wait` nudges a conductor only to resume a turn that stopped on an API error. When it returns,
     go back to 1. Never
     close a conductor that has not reported, unless the restart rule under "More rules for the
     lead" says to.

     After any step, `next` also starts the conductor of an epic (or the backlog) whose story in review waits on a review agent and has no conductor running, and prints its `started:` line after the why: handle it as below.
     `next` itself starts a conductor for ready work that has none, and prints what it did after
     the why. A `started: <conductor> (swarm.sh conduct <arg>)` line is a conductor now working:
     `wait --until-report` it too. A line that begins `no conductor started:`, `no conductor for epic <e> started:` or
     `no backlog conductor started:` says why none did: a conductor that has reported (read the
     report it names and relay it, then `swarm.sh close` it), a report nobody collected, an expired login or API error, another project's agent
     holding the name, a report newer than every story and epic file (the board must change
     first), a read it needed cut at next's deadline (run `swarm.sh next` again), or, under
     `merge = agent`, no allow rule for `swarm.sh merge` (the user adds the rule the line names). The backlog's can also say its report lists a story under `not started:` whose worktree
     is still there, so that build died: clear it first, as the line says. A `warning: ... failed`
     line means the start failed: run the `swarm.sh conduct` it names yourself once the cause is
     fixed. When it says the conductor `runs already`, or that `another swarm.sh conduct is starting`
     it, a start at the same moment won: run nothing, and `wait --until-report` that conductor.
     `warning: herdr cannot list its agents ...` means none was started because which
     conductors run is not known: check that herdr is running, then run `swarm.sh next` again. Delete a conductor's
     report yourself only when its pane is gone and you have read it, as `no conductor started:
     <conductor> is gone, and nobody collected <report>` says; `collect` closes the others.

     In the same response, also run `swarm.sh wait --lead` in the background. It returns when
     something new lands in your queue while the conductor works, one line per item. For a
     `held: <slug> (<cause>)` or `escalated: <slug>` line, do the `escalated <slug>` step for that slug at once, without waiting for `next`:
     `next` names the running conductor first and would not get to it. For a
     `merge: <slug> <PR URL>` line, tell the user the PR waits on their merge.
     For an `unread: <slug> <PR URL>... (...)` line, run its exit: check `gh auth status` and that gh can see the repo, and tell the user if either fails. The item's `merge:` line follows once a heads pass reads it.
     A `not checked: <n> PRs' review threads, until GitHub's GraphQL budget resets at <time>` line on its stderr needs nothing from you: those PRs' lines come after the reset.
     One held for an open review-bot thread (`(held: open review-bot thread: ...)`) is not theirs yet: nudge the story's builder with its line, as its exit says. A
     `kept: <slug> <PR URL>... (not reviewed)` line is a story whose builder was closed while its
     PRs were still open. It is in review, but its PRs are not offered to merge until
     `swarm.sh review <slug> <PR URL>...` marks them reviewed. While a conductor runs for the
     story's epic (the backlog conductor, for a story with no epic), as `swarm.sh status` lists
     them, leave the story to it: the conductor opens the story's builder if it is closed and
     starts its review agent, which reviews the PR and merges it or hands it to the user. A line
     with more than one PR is yours at once, since the conductor leaves it to you. One you left to
     its conductor is yours at `collect`, when its report or `swarm.sh status` still lists the
     story as `kept:`. When the story is yours, its review agent reviews the line's PRs one at a
     time, and you leave each PR to it. The review agent sends its findings and nudges to the story's builder, so first make sure
     one is open. If none is, start one in the story's worktree with
     `swarm.sh agent <tab> <slug> <worktree> <role> <brief>`, where <tab> is the story's `epic:`
     (its slug when it has none) and <role> is what `swarm.sh _role <slug>` prints. Its brief
     names the story and its PRs. Then run `swarm.sh review-agent <slug> <PR URL>` for the line's
     first PR, unless `review-<slug>` is already open on it, and wait on it with
     `swarm.sh wait review-<slug>` in the background. When review-agent refuses because the
     worktree is not at the PR's head or has uncommitted changes, the builder is still at work:
     wait for it with `swarm.sh wait --stall <slug>` in the background, then start the review agent
     again. When the refusal says the PR's head is GitHub's merge of the base, the merge that
     made it waits on it and merges it: start no review for it. When review-agent refuses
     because the findings file is a pass of the PR's head, that head passed and its hand-off ran:
     start nothing, and move the file aside first only to review it again. The review agent waits for green, reviews each head, tells the builder its findings
     (which counts the round and applies the ladder) and runs the later rounds itself. While it is
     open, never triage its review file, tell the builder findings or merge the PR yourself: the
     findings would go out twice and the round would count twice. Its wait returns once the agent
     is idle with `.swarm/reviews/<slug>.md` written, which it writes only on a pass or when it
     stops; a round's findings to fix go to `.swarm/reviews/<slug>.round.md`, which is not yours to
     read. When the wait returns with no review file and printed `busy`, it ran its 60 minutes while
     the agent works: wait again. When it returns with no review file any other way (the agent waits
     on a prompt, is gone, or a merge's reconcile, or the `swarm.sh review` that handed its PR to the user, retired it), check the board first: a story in
     review with no `kept:` line, or one that has left the board, was passed and handed over or
     merged. Otherwise start the review again with `swarm.sh review-agent <slug> <PR URL>`. Once the
     file is there, read it before the board. If it has a `head moved:` line, the PR has a head
     nobody reviewed and the agent stopped: once the worktree is at the PR's head, start
     `swarm.sh review-agent <slug> <PR URL>` again (it retires the stopped agent) and wait on it the
     same way. The story may be in review already (its review passed, then merge refused the moved
     head, and the agent's reply says so): tell the user not to merge the PR until the new review
     passes, whatever `merge:` line `wait --lead` brings meanwhile. If the file has a `stopped:`
     line, the agent stopped before a pass, and that line says why. When its wait on the builder
     stalled or timed out, or the builder pushed no fix, act as a conductor does by § Building
     (**Giving up on a builder.**). A `stuck:` line is not a stall: the `stuck:` rule below applies.
     For a refused tell, act on the line it quotes. Otherwise the file is a pass. If the story is in
     review with no `kept:` line, or has left the board, the agent ran
     `swarm.sh review <slug> --head <sha> <PR URL>`, then merged the PR under `merge = agent` or a
     `merge` grant, or handed it over. When the PR waits on the user's merge, `wait --lead` brings
     back a `merge:` line. Close the builder if it is still open (`swarm.sh close <slug>`). If the
     story is still kept, the agent passed the PR but stopped on a line it could not act on (a
     refusal from `review`, `grants` or `merge`, a red base, a story held until its parents merge):
     its reply quotes the line (`herdr agent read review-<slug> --source recent-unwrapped`), so act
     on that line. A line with more than one PR goes one PR at a time, as `swarm.sh review --head`
     refuses while the story has a PR the agent did not review, and each agent stops there. Note
     the head each one passed (its file's `head:` line) before you start the review agent on the
     next PR. Once every PR has passed, read each PR's head again
     (`gh pr view <PR URL> --json headRefOid --jq .headRefOid`) and compare it with the head noted
     for it: a PR whose head moved since has had no review, so start the review agent on it again.
     Only when every PR's head is still the one that passed, run `swarm.sh review <slug>` with every
     PR URL on the line, and under `merge = agent` merge each with
     `swarm.sh merge --head <sha> <PR URL>`, <sha> the head it passed. When merge holds one for the
     user (`costs: money` with `merge_costs` off, or a parent they merge), tell the user it waits on their merge. Run `swarm.sh close <slug> --drop`
     only when the PRs are not worth saving. It counts the attempt, so the next build may move up a
     model or the story may become yours, then closes the PRs and sends the story back to ready. A
     `no-agent: <slug>, exit: <exit>` line means a story whose build started has no agent on it
     and no tell on the way. Run the exit it names. For a ready story it is
     `swarm.sh restart <slug>`, which starts its builder again in its worktree (named only while that worktree is there), or
     `swarm.sh hold <slug> <reason>` when it should wait, saying why. A hold only answers the line: if no
     agent is back by the next poll, it comes back. For a story in review under `merge = agent`,
     or under a `merge` grant, it is `swarm.sh merge --head <sha> <PR URL>`, or `swarm.sh review-agent <slug> <PR URL>` when
     no single reviewed head is known. Before that merge, run `swarm.sh wait-pr <PR URL>` in the
     background and act on its exit, not on the line, once per head. On 0, compare the head it
     printed with the `<sha>` in the exit: the same, run the merge; different (pushed since the
     review), run `swarm.sh review-agent <slug> <PR URL>` instead. On 1
     (red), start a builder in the story's worktree (`swarm.sh agent`) with a brief naming the
     failing checks, or, if you leave it, list it in your report with the reason:
     `swarm.sh hold` takes only a ready story. On 2, read why it printed: on a conflict with the
     base, have a builder in the story's worktree pull its branch, merge the base in and push; on a gh error or
     the timeout, run wait-pr once more, and if it ends the same way, list the story in your
     report with the reason. On no check runs, or an expected workflow that never started (it
     names the workflow), read the checks once with `gh pr checks <PR URL>`: have a builder fix a
     workflow that failed to start, else run wait-pr once more, and if it ends the same way, list
     the story in your report with the reason. With no PR URL on the story, find its PR with the
     `gh pr list -R <repo> --head story/<slug>` the exit names, and run the review-agent exit. The line is quiet while
     wait-pr runs and may come back once after it ends; that needs nothing new. A
     `no-review: <slug> <PR URL>, exit: swarm.sh review-agent <slug> <PR URL>, or the fallback reviewer`
     line means the PR's review agent never started, or started and went without findings for its
     head, and no review round is under way. It comes even while the builder works, and under
     `merge = human` for a story in review whose HLD grants `merge`, which you land once it is reviewed. Run
     `swarm.sh review-agent <slug> <PR URL>`. Once `review-<slug>` is open, the next poll is quiet.
     If it fails again, its `review-agent <slug>` line in `.swarm/events.tsv` says why. A worktree
     not at the PR's head, or with uncommitted changes, means the builder is still at work: leave it,
     and the conductor starts the review once it pushes. If no review agent can start, review the
     PR yourself with codex-review (the exit's `or the fallback reviewer`), but only while the
     story's worktree is at the PR's head (`gh pr view <PR URL> --json headRefOid`) with nothing
     uncommitted, as review-agent checks. codex-review reviews the directory it runs in, so run it
     from the story's worktree (`<repo>-wt/<slug>`, beside its repo), in the background:
     `cd <repo>-wt/<slug> || exit 1 && SWARM_STORY=<slug> SWARM_PROJECT=<this project> swarm.sh codex-review <base>`
     (`swarm.sh base <repo>` prints the base). It runs codex, or at codex's usage or rate limit, an unreachable codex or a timeout the model
     `fallback_reviewer` names.
     With `codex = off` it prints `codex skipped: off` and reviews nothing: triage the PR's review bot comments yourself in its place, from both comment stores (`issues/<n>/comments` and `pulls/<n>/comments`), as a review agent does.
     Write its findings to a file and send them with
     `swarm.sh tell <slug> findings <file>`: that tell is a round under way, and the line goes quiet.
     If it finds nothing, the PR has passed, and no conductor acts on that: hand it on yourself, as a
     review agent does, with `swarm.sh review <slug> --head <the head you reviewed> <PR URL>` and,
     under `merge = agent` or when `swarm.sh grants <PR URL>` lists `merge`,
     `swarm.sh merge --head <that head> <PR URL>`. A clean run of yours clears nothing: the line stays in `status`
     until a review agent starts on the PR, findings go to the builder, or the PR
     merges and the story leaves the board.
     A line with no PR URL names a `gh pr list` that finds the PR first. A line with
     `(started N of 3)` after the PR URL means `wait --lead` has already run try N of a
     review-agent start that was cut short (a review-agent command stopped partway, with tries
     left). Leave it: the next poll is quiet while that start runs. If the start fails, the line
     comes back without `(started ...)`. A line with
     `(try N of 3 was cut off mid-start and may have sent the brief)` means the poll will not
     start that try again. Check that no pane still holds `review-<slug>` (`swarm.sh status` lists
     an empty pane, and `swarm.sh tidy` closes it), then run the exit. A
     `step-up failed: <slug>, exit: swarm.sh step-up --resume <slug>` line means a step-up closed
     the story's builder and then could not start the next model's. Its conductor leaves the story
     alone, so it is yours. The `step-up:failed` line in `.swarm/events.tsv` says where it stopped,
     and sometimes why. The error is in the output of whatever ran the step-up: read that output
     in every case before you resume. For a step-up `close`, `tell`, `wait --stall` or `watch` ran,
     it is the conductor's pane: `herdr agent read <conductor>`, the name `swarm.sh status` lists for
     the story's epic or for the backlog. For one a review pane's `wait-pr` ran, it is the review
     agent's pane: `herdr agent read review-<slug>`. For one run by hand, it is the command's own output. With
     no `step-up:failed` line, the step-up was killed partway. Fix the cause the output shows,
     then run the exit. A pane may still be open under the builder's name, kept by the failed
     start or left by a killed step-up. The resume retires an idle agent in it and starts the
     rung (`swarm.sh tidy` closes the retired pane), and refuses while that agent is working or
     waiting, naming it: read it with `herdr agent read <agent>`. A working one took up its
     brief, so do not resume again: tell the user, since no swarm.sh command records that rung.
     One waiting on a question gets its answer there, then the resume again. If you cannot fix
     the cause, tell the user. An
     `unsent brief: <stem>, exit: <exit>` line means an agent sat idle with its brief still in its
     input box after `wait --lead` had pressed Enter on it once. `<stem>` is the slug for a builder,
     `review-<slug>` for a review agent and `conduct-<epic>` for a conductor. Run the exit. For the
     builder of a ready story it is `herdr pane close <pane>`, then the restart a `no-agent:` line
     would name. Do not use `swarm.sh close` on a builder: it counts a failed attempt and clears the
     worktree that restart needs. A builder whose story is not ready, such as one in review with its
     findings in the box, is kept: the exit is
     `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background, where the file
     asks it to act on the brief in its input box. A wait that times out or prints anything but
     `idle` or `done` sends nothing: deal with what it printed, then run the exit again. For a review agent the exit is `swarm.sh close review-<slug>`, then
     `swarm.sh review-agent <slug> <PR URL>`, and for a conductor `swarm.sh close conduct-<epic>`,
     then `swarm.sh conduct <epic>`. A
     `prompt: <agent> (<kind>), exit: <exit>` line means an agent herdr shows blocked, idle or done
     is stuck, and no agent can clear it. For `(prompt)`, a permission prompt or dialog, tell the
     user to answer it in the pane the exit names.
     A `prompt: <agent> (prompt) waiting <N> min, exit: <exit>` line is the same prompt, still unanswered after N minutes: tell the user again, with the wait.
     For `(login)`, tell the user to run `/login`,
     then send the agent a file asking it to resume with `swarm.sh tell <agent> resume <file>`.
     On Bedrock or Foundry the exit is different, because `/login` renews nothing there and a resume keeps the
     dead token. Run that exit. For a ready story's builder it closes the pane, then restarts or
     holds the story. A builder whose story is not ready goes to the user, since no command starts a
     fresh one. Start any other agent again by the restart rule under "More rules for the lead". For
     `(api-error)`, which comes only once no `wait` is resuming the agent, read the pane with
     `herdr agent read <agent>` and tell the user what it shows.
     For `(sleep)`, the machine slept mid-turn and `wait --lead` has already resumed the agent: do nothing, unless the exit names the tell to run.
     For `(outage)`, the turn ended on a network error, the network answers again, and `wait --lead` has already resumed the agent: do nothing, unless the exit names the tell to run.
     For `(manual)`, run the exit: for
     a ready story's builder it closes the pane and then restarts or holds the story, as a
     `no-agent:` line would; for any other agent it asks the user to turn manual mode off in its
     pane. That restart starts the builder in a fresh session, since a resumed one comes back in
     manual mode. The line comes once per stop: again once the agent has moved on, after a turn that ends
     on the same stop, or in a new pane; manual mode comes once however many prompts follow. An
     `idle: <story> waits on <dep> but shares no touches part with it and needs nothing from it` or
     `idle: <story> is ready with no build, exit: <exit>` line, the same line with `waits on <blocker>'s PR`, or an `idle: epic <epic> ...` line, is
     capacity no step uses, a line `next` prints after its step: handle it as step 1's `idle:` list
     says, unless step 1 already handled that line (its board edit is made, or its board-pr is open):
     then it needs nothing. It comes once, and again only after it has gone from the queue. An
     `unmerged: <slug> <PR URL>, exit: swarm.sh merge --head <sha> <PR URL>` line means a story PR
     finished review on its current head, is green and mergeable, and has sat unmerged for
     `queue_minutes` since then. It comes in both merge modes for a ready or in-review story an agent
     builds, never a `lead` story's or a kept story's, and never for a PR that has a `merge:` line or
     that a running `swarm.sh merge` is merging.
     Nor does it come while the PR's base is red or a fix-main story for it is open, since the merge would be refused; it comes once that clears.
     When the review's file lists findings, the exit is
     `triage .swarm/reviews/<slug>.md, then swarm.sh merge --head <sha> <PR URL> once every finding is
     declined`: triage them by § The outer loop, and leave the PR while any is still being fixed, since
     its next head needs a review of its own. Before the merge, if the story is not in review yet,
     close its builder if one is open (`swarm.sh close <slug> met`) and run
     `swarm.sh review <slug> <PR URL>`, as the `kept:` arm does, so merge finds the PR on the story.
     Under `merge = agent`, run the merge yourself: no conductor merges a story's PR. Under
     `merge = human`, run it only when `swarm.sh grants <PR URL>` lists `merge`;
     otherwise tell the user it waits on their merge. A
     `conflict: <slug> <PR URL>, exit: tell its builder to merge the base in` line means an open PR of
     a ready or in-review story an agent builds conflicts with its base, so its checks will never run.
     Send its builder a file asking it to pull its branch first (`git pull --ff-only origin story/<slug>`),
     since the PR's head may be GitHub's merge of the base, then merge the base in and push.
     Put in it the line `swarm.sh _stack-text push <base>` prints, which tells the builder to push a clean merge at once and leave its testing to CI.
     Send it with `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background. With `--idle` the
     wait exits 0 only when it prints `idle` or `done`, once the builder's turn is over. A wait that times out or prints anything but `idle` or `done` (`stuck:`, `auth`, `waiting`, `gone`) sends nothing: deal with what it printed, then send the file again the same way. If no builder is open, start one in the
     story's worktree with `swarm.sh agent`, as the `kept:` arm says. If the story has no worktree, add
     one on the PR's branch first: `git -C <repo> fetch origin story/<slug>`, then
     `git -C <repo> worktree add <repo>-wt/<slug> story/<slug>`.
     A `restack: <slug> <PR URL> (parent <p> merged), exit: <exit>` line means the story is stacked on <p>, whose PR merged, and reconcile had no builder to tell.
     Start one in the story's worktree with `swarm.sh agent`, as the `kept:` arm says, with a brief that says to pull its branch (`git pull --ff-only origin story/<slug>`), merge `origin/<base>` in, keep its own changes, re-run its tests, push and reply with the PR URL.
     Once it has pushed, start the story's review agent on the new head with `swarm.sh review-agent <slug> <PR URL>`; the line goes once the PR's head moves.
     A `queue-dropped: <slug> <PR URL> (the merge queue removed it at <time>: <reason>, ...), exit: <exit>` line means the merge queue dropped the story's PR and no `swarm.sh merge` waits on it, such as a PR the user queued by hand.
     Read why with `gh pr view <PR URL>`. For a failed check, send its builder the fix as for a red check. Once the PR is green again, queue it again: with `swarm.sh merge --head <sha> <PR URL>` where you may merge it, otherwise tell the user it left the queue.
     Never finish its epic while the PR is open: `swarm.sh finish <epic>` refuses then.
     A
     `stuck: <slug> <PR URL> (<findings|conflict> pending <N> min), exit: swarm.sh tell <slug> resume <file>`
     line names a builder with an open PR and a pending item: findings it was told, or a conflict with
     the base. It has sat idle on the same head for N minutes (60 unless `SWARM_STUCK_MINUTES` says
     otherwise), with no background task launched less than 3 times `stall_minutes` ago (a swarm.sh
     wait counts at any age; a task whose process has ended counts at no age) and no test run. It is not `wait`'s `stuck: api error`, `stuck: model error` or
     `stuck: no output for <N>m (<pane>)`, which name a turn that stopped on an error or a pane that went
     quiet. Read its pane (`herdr agent read <slug>`), then send it a file that names the pending item and
     asks it to carry on, with the `swarm.sh tell <slug> resume <file>` the exit names. For a conflict,
     the line stands in place of its `conflict:` line. A
     `stopped: <slug> (review-<slug> stopped on <sha>: <why>), exit: <exit>` line is a review
     agent's stop note, past its grace, whether or not its tell reached a conductor.
     When `.swarm/reviews/<slug>.stop.told` names a conductor that still runs, read its pane once (`herdr agent read <conductor> --source recent-unwrapped`).
     If it is acting on the note, leave the note to it.
     Otherwise, told or not, hand the note to a conductor: make sure one runs for the story's epic and send it the note with the
     `swarm.sh tell <conductor> note <file>` the exit names.
     A tell leaves the line as it is, so it neither hides the line nor wakes you with it again.
     Or act on the
     why yourself, as the `kept:` arm above says for a review file with a `stopped:` or `head moved:`
     line: a `head moved:` why gets `swarm.sh review-agent <slug> <PR URL>` again, a `held: <slug>
     waits for <p> to merge` why (after `swarm: `) waits for <p>'s merge, and a builder that pushed nothing gets one
     nudge.
     A note with a `needs-user:` line is a merge Claude Code refused, and the answer is the user's: tell them the PR and the reason, and run nothing in its place.
     A why that quotes a line from the agent's `swarm.sh merge` goes by **Your own story merges**, below step 3.
     The line goes once a review agent starts on the story again, the story is no longer `ready` or in `review` (you blocked it, say), or it leaves the board.
     A `review-idle: <slug> (review-<slug> idle <N> min, no review file), exit: <exit>` line is a review agent whose turn ended the stop grace ago (`SWARM_STOP_GRACE`, 120 s by default) with no review file and no stop note, often on a question to nobody.
     `swarm.sh stalls` prints the same line only after `stall_minutes`.
     A review file older than the agent's brief is an earlier round's, so it counts as none there.
     Read its pane once (`herdr agent read review-<slug>`), then run the exit: close it, and start the review again with its PR URL.
     A
     `planned: <epic> (<names> done), exit: /swarm-dev:plan-epic <epic>` line means every agent
     open in that plan's tab has written its output, so the step they ran is over. Run the exit
     (`/swarm-dev:plan-hld <hld>` for an HLD's plan). It reuses those outputs and goes on to the
     plan's next step. The line comes again at the end of each later step, since its names change. A
     `plan-missing: <epic> <name> ended without its output, exit: /swarm-dev:plan-epic <epic> (it starts that agent again)`
     line means that agent of the plan's attempt has ended, or never started, and left no output
     that counts. Run the exit (`/swarm-dev:plan-hld <hld>` for an HLD's plan): its resume rule
     starts the agent again and reuses the outputs that count. A
     `plan-stalled: <epic> <name> (output unchanged 60 min, working), exit: herdr pane close <pane>, then /swarm-dev:plan-epic <epic> (it starts that agent again from its .partial)`
     line means that agent is still in one turn and has written nothing for 60 minutes, so a tell to it
     would queue and never arrive. Close the pane it names with `herdr pane close <pane>`, then run
     the exit (`/swarm-dev:plan-hld <hld>` for an HLD's plan): its resume rule starts the agent again
     from its `.partial`. A
     `main-red: <short sha> <owner/repo> <base> (<red checks>), exit: <exit>` line means CI on that
     base is red at that commit, whoever merged it. With the exit `build fix-main-<short sha>, which
     next names first`, do the `fix-main` step for that story at once. With `build fix-main-<short sha>,
     which next names after fix-main-<other>`, two reds have buildable stories: do the `fix-main` step
     for the other first, and this line's exit turns to `which next names first` once that build is
     under way. With `wait for fix-main-<short
     sha>, whose build has started, to merge`, the fix is under way: start nothing for it, and see its PR
     through. With `fix-main-<short sha> waits on the lead: handle its held: or escalated: line`, act on
     that line. With `fix-main-<short sha> is not one next builds: check its status and kind`, fix the
     story's front matter (`status: ready` and an agent's `kind`) so `next` names it. With `wait for
     fix-main-<short sha>, which a fix-main run is writing and next then names first`, `wait --lead` has
     started a run that writes the story: start `wait --lead` again, and the line comes back with a
     `build` exit once the story is there. With `read .swarm/lead/fix-main-<short sha>.log, as no run
     wrote fix-main-<short sha>, then fix <base> by hand`, two runs failed to write it: read the log, and
     tell the user which checks are red and why no story was written.
     It comes too when no run has run for 10 minutes, as when a merge held each start back, and then the log may not be there.
     When every red check was cancelled or timed out, the run that would write the story first reruns those jobs once, so the line may go with no story.
     With `fix <base> by hand, as no
     fix-main story covers it yet`, either the red's story has left the board, or the head is red only on
     checks the base does not require, so no run writes a story for it: tell the user which checks are
     red.
     It does not come while a newer head of that base, such as the fix's merge, has had checks pending for under 2 hours.
     Merge nothing into that base until it is green. The line goes once the base reads fixed. A
     `reported: <epic> (<n> stories still an agent's), exit: swarm.sh conduct <epic>` line means the
     epic's conductor wrote its report and stopped, but `<n>` of its stories are still an agent's:
     ready, blocked on an agent's story, or in review with a review agent still to act.
     A story under `swarm.sh hold --lead` is not counted, so an epic whose only stories are held gets no line.
     Nor is a story blocked on an epic whose open stories are all the lead's.
     For the backlog the line is `reported: backlog (...)` and the exit is `swarm.sh conduct --backlog`.
     When `next` offers its collect step for that conductor, do that step first: the exit retires
     the conductor and deletes its report, so the collect would never run. Then read the report.
     `<n>` also counts two kinds a conductor lists for you, which a new one cannot clear: a
     `not started:` story whose worktree is still there (a build that died) and a `not held:` line.
     The report may also list a PR closed unmerged or a story in review with several PRs, kept or
     not, which `<n>` does not count. Handle all of these first: a build that died as
     the `resume <slug>` step says, but for an epic's report delete `.swarm/conduct-<epic>.report.md`
     there, not the backlog's, and run this line's exit, not `conduct --backlog`; the others as the
     report says for each (docs/reference-merging.md § Merging lists them). Clear any other cause the report
     names as the lead's (CI on the base red or timed out, a story escalated to you) before the
     exit too. Then run the exit, which starts a fresh conductor and removes the old report. The
     line goes once that work is done or a new conductor starts. A
     `sign-blocked: <slug>, <slug> (their signing key is locked; unsigned work in their worktrees), exit: ...`
     line names the builders whose signing key is locked: their last signer probe read `blocked`, they
     still run, and their worktrees hold uncommitted work they cannot commit. Unlocking the key is the
     user's step, never yours or an agent's: ask the user to unlock their signing key in their shell
     (gpg-agent, or ssh-agent for an ssh key). Once they say it is unlocked, write a file telling the
     builder its key is unlocked and to commit and carry on, and send it to each builder the line names
     with `swarm.sh tell <slug> resume <file>`. The line comes from the conductors' `wait --stall`, so
     it can come up to `stall_minutes` late. A builder leaves it once its next probe reads `clear`, it
     commits, its worktree is clean or gone, or it stops running. An
     `unpushed: <slug> (codex clean <N> min ago, nothing pushed), exit: ...`
     line names a builder whose last codex round was clean `queue_minutes` or more ago and that has pushed nothing since.
     Read its pane (`herdr agent read <slug>`).
     Then write a file telling it to commit and push now, as its codex round was clean, and send it with `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background.
     It should open its PR and leave the rest of the run going, as its brief says.
     The line goes once it pushes.
     An `idle-builder: <slug> (idle <N> min with uncommitted edits and no background task running), exit: ...`
     line names a ready story's builder that has sat idle `queue_minutes` with uncommitted edits and no background task running, often on a background run whose end never reached it.
     Write a file saying it has sat idle with uncommitted edits and no background task, and asking it to read any background output and carry on, then send it with `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background.
     The line goes once it works again.
     A `note: <file>: <its first non-empty line>, exit: read it, then delete it` line is a conductor's note to you, which it wrote because `swarm.sh tell` sends no note to the lead.
     Read the whole file, act on it as on the same news in the conductor's report, then delete the file.
     One whose first line starts `Note for <conductor> from <sender>, not delivered: <why>` is a note that conductor never read, or had only begun to, handed to you by `swarm.sh tell` or by the start of a new conductor.
     Decide whether it still applies: if it does, do what it asks or send it to the running conductor with `swarm.sh tell <conductor> note <file>`, then delete the file.
     A `note:` line for a refused merge (its file ends `-merge-<slug>.md`) and a `stopped:` or `merge:` line for the same PR are one refusal: act on it once, and delete the note.
     The line comes again only when the note's first line changes or the conductor writes the note again after you deleted it. A
     `usage: estimate <N>% of the week from <YYYY-MM-DD> and <M>% of Fable's own limit, ...` line (with `usage_warn_percent`
     set, once a usage week) says the estimate has reached the key. Tell the user, and ask them to check
     `/usage`, the only truth: the estimate counts Fable low until they give it a reading. Change nothing
     on it: it is a warning, never a gate, so no build stops or slows.
     Each line comes once, and again only after it has gone from the queue. A run's first read prints every line but `held:`, `escalated:`, `kept:`,
     `merge:` and `idle:` lines, which other commands already show; § The lead in docs/reference-lead.md lists every line. Then start `wait --lead` again. The conductor's `wait --until-report` keeps running throughout. If
     `wait --lead` ends on a `timeout:` or `wait-failed:` line, start it again. Neither is a queue
     item. `timeout: nothing new in <N> min, exit: swarm.sh wait --lead` (exit 1) means its timeout
     passed with nothing new (with no agent running and no timeout argument it starts another period and prints nothing). `wait-failed: exit <rc>, exit: swarm.sh wait --lead` means it stopped on
     an error before anything new came in: a bad argument, a lock it could not take, a failed read
     of the queue, or a TERM (exit 143), INT (exit 130) or HUP (exit 129) from outside it. Read its stderr for the cause and fix it if it is yours before you start it again.
     Only one runs at a time: a new one stops the earlier one, which then prints
     `replaced: a newer wait --lead watches now` (exit 143), or, when it was still in a slow read 5 s
     later, exits 137 with nothing printed. After a newer run took over, either needs nothing from you,
     since the newer one watches. Any other exit with nothing printed failed before it started (exit 1,
     the cause on stderr, which you fix if it is yours) or was stopped by a KILL from outside (exit 137,
     nothing on stderr): start it again. A new run first reports anything that landed while none was running.

     Once both waits are running, send each
     `queued: <repo> #<n> <branch> green <m>m with no review on <sha> (<conductor>)` line after the why
     to the conductor it names: write the line to a file and run `swarm.sh tell <conductor> note <file>`.
     That PR has been green and mergeable for `queue_minutes` with no review agent on that head, and
     the note tells the conductor to start its review now. `tell` records the head as sent, and `next`
     leaves out a head already sent (by you, or by the conductor's own `watch`), so each line comes once.
     `next` prints these lines after the why of any step while conductors work (a `collect` or
     `plan-epic` too, one line per PR of every working conductor): send them the same way.

     Then take each `also: lead <slug> blocks <slugs>` line after the why
     and run that lead story while the wait runs: the stories it names stay blocked until it is
     done, and no conductor builds it. Tell the user, as the gate does, that you will run it once
     they say go, with its **You:** steps. Once it is done, run `swarm.sh finish <slug>` and land
     the board PR it opens as above: `swarm.sh merge --board <url>`, or with `merge = human` hand
     it to the user and wait until they merge it, unless `swarm.sh grants <url>` lists `merge` for
     it, which lets you run the merge (a `costs: money` PR, or one stacked on one, stays the
     user's, grant or not; only `merge = agent` with `merge_costs = on` merges it). Then run `swarm.sh reconcile`, and leave
     `swarm.sh unblock` to the conductor: after each wait it runs `swarm.sh unblock --startable`
     and builds every ready story of its own with no build yet. Act on each `also:` story once. It stays on the board, and
     `next` names it again, until its `finish-<slug>` board PR merges, so skip one you have
     already asked about or run, or whose finish PR is open.

     While a conductor works, `next` names a due release or retro after the wait's why as one line: `also: retro v<x.y.z>: <why>` or `also: release ...: <why>`, the step and why the `retro v<x.y.z>` or `release` arm below would get.
     Do that step as its arm below says, while the waits run, and keep both waits going: the conductor still needs watching.
     With no release due, `next` prints no such line.

     If any `wait` here or below prints `stuck: api error` (exit 4: the agent's turn stopped on an
     API error three times in a row, and `wait` already told it to carry on each time), restart the
     agent as the restart rule under "More rules for the lead" says. Do the same for
     `stuck: model error (<line>)` (exit 4: the provider refused the model the session asks for, so
     `wait` sent no resume). If it prints `stuck: no output for <N>m
     (<pane>)`, read the pane (`herdr agent read <agent>`), tell the user what it shows, and stop
     for them.

     If any `wait` here or below prints `auth`, the agent it names stopped on "Login expired ·
     Please run /login". No agent can fix that, and only the user's `/login` clears it. Stop, and
     tell the user to run `/login` and nothing else. Once they say it is done, write a file
     that says "Your login is renewed: resume where you stopped. Send the same to any builder whose
     wait printed auth." and run `swarm.sh tell <agent> resume <file>` for each agent whose `wait` printed
     `auth`, then go back to 1.
   - `collect <agent>`: the conductor has finished. Fetch the project's repo (`git fetch`), then
     read its report (`.swarm/conduct-<epic>.report.md`), relay what merged, what is left and what
     waits on the user, then `swarm.sh close <agent>`.
     Tell the user of each PR in another repo that no review agent reviewed: the drive's copy of the report names it under `## PRs no review agent reviewed`, and with no drive, `.swarm/unreviewed/<slug>` lists it under the epic.
     Once that PR is reviewed or merged, delete its lines from `.swarm/unreviewed/<slug>`, and the file once none of its PRs is left, so later reports stop naming it.
     Close each red-run PR that the copy lists under `## For the lead: red-run PRs left open` with `gh pr close <url>`, then delete its lines from `.swarm/red-runs/<slug>`.
     With no drive, that file is where to find them.
     Leave a finding kind that recurs with no
     check to `swarm.sh retro`'s recurring list, which names it before a minor release for you and
     the user to decide. The close refuses, closing
     nothing, while the conductor is in any state but idle or done (working, waiting on a prompt,
     or a state it cannot read), naming that state. With `merge = agent` it also refuses while the
     epic's Finish PR (`swarm.sh finish <epic>`) is open, or when gh cannot read that PR: closing the
     conductor then could kill the `swarm.sh merge --board` running in its pane. With `merge =
     human` that PR waits on the user, and the close goes ahead. On a refusal, wait for the
     conductor to go idle (and, with `merge = agent`, the Finish PR to merge), then run the same
     close again. You need not come back for a conductor whose Finish PR a
     `swarm.sh merge --board` lands: once that merge has exited and the conductor is idle, the merge
     closes it, because your close was tried.
   - `conduct <epic>`: `swarm.sh conduct <epic>`, then handle it as `wait conduct-<epic>`. As a front
     line, before the step, it names an active epic with a story ready to build, whose dependencies
     are closed and whose conductor left no record in `.swarm/state`: start it, then handle the step.
     The front line is worked out before `next` starts conductors for ready work, so when the same
     run prints `started: conduct-<epic>`, that conductor runs already: start no second one. Nor
     after `wait --lead` printed `drive: conduct <epic>`: its drive started that conductor. When the
     why says the epic is built (all its stories have left the board, and its report is missing or
     older than its last story's merge), its conductor has no agent work left and reports at once:
     collect it as usual. When it
     (or the story step's `swarm.sh conduct --backlog`) stops with `no conductor started: merge = agent
     and no allow rule for swarm.sh merge ...`, adding that rule is the user's step: tell them the rule
     and the files the line names, then stop.
   - `resume <slug>`: a one-off that an earlier run started (its worktree exists). If the last
     `.swarm/conduct-backlog.report.md` lists `<slug>` under `not started:` (a build that died
     leaves a worktree with no builder and no PR), start no new conductor: `next` names it again for
     as long as the worktree is there. Tell the user why it could not start, name its worktree
     (`../<repo>-wt/<slug>`, beside its repo), and say what clears this stop. First, if
     story/<slug> has commits worth keeping (`git log origin/<base>..story/<slug>` in its repo,
     where `swarm.sh base <repo>` prints the base), push it and open a PR from it instead. Otherwise
     the build's work is discarded: from the repo, `git worktree remove --force ../<repo>-wt/<slug>`,
     `git worktree prune` and `git branch -D story/<slug>`, and `git push origin --delete
     story/<slug>` if it was pushed; then delete `.swarm/conduct-backlog.report.md`. Then stop.
     Otherwise handle it as `story <slug>`, which runs `swarm.sh conduct --backlog`: the backlog
     conductor waits on a story whose worktree exists, and never starts it again.
   - `story <slug>`: a one-off (a ready story with no `epic:`). The backlog conductor builds every
     one-off as a conductor builds an epic: it starts a review agent on each PR, which reviews it
     and hands it to the user or merges it as `swarm.sh config merge` says. If `.swarm/conduct-backlog.report.md` exists and no story
     or epic has been added, changed or removed since it was written (`find <board>/stories
     <board>/epics \( -name '*.md' -o -type d \) -newer .swarm/conduct-backlog.report.md` prints
     nothing; a directory is listed when a file in it was removed), the last backlog conductor
     stopped on the board as it is now, and a new one would stop the same way, whatever the report
     says: start no new conductor. Tell the user why `<slug>` is still waiting (its `not started:`
     line, or what the report says is left: CI on the base red or timed out, a story escalated to
     the lead), show what `swarm.sh status` lists under Waiting on you, and say what clears this
     stop: a story or epic added, changed or removed (a merge removes one), or, for a fix that
     touches neither (a code PR that turns CI on the base green), deleting
     `.swarm/conduct-backlog.report.md` once the cause is fixed. Then stop. Otherwise run
     `swarm.sh conduct --backlog`, then handle it as `wait` on the conductor it started
     (`conduct-backlog-<dir>-<hash>`; `next` prints the name).
   - `stage v<S>`: a tag at or above the minor before v<S> is on the base, and the draft epics `next`'s why
     names carry `stage: v<S>` and an `hld:` naming an agreed HLD that grants `epics`, so they go
     active with no agreement from the user. The board PR is named `stage-v<S>` with the dots as
     dashes (v0.30.0 gives `stage-v0-30-0`). Open it: `swarm.sh board-pr start <name>`, set each
     named epic's `status: active` there and change nothing else, then `swarm.sh board-pr open <name>
     "Start stage v<S>" <body-file>`, its body naming the epics and the tag. Run `swarm.sh wait-pr
     --head "$(git -C <worktree> rev-parse HEAD)" <url>` in the background, with `<worktree>` the path
     `board-pr start` printed, and wait for it; if it does not exit 0, tell the user what it printed
     and stop. Without `--head`, wait-pr waits on the head GitHub reports first, which right after
     your push can still be the old one. Land it with `swarm.sh merge --board <url>` when `swarm.sh config merge` prints
     `agent` or `swarm.sh grants <url>` lists `merge`, then go back to 1. Otherwise hand the PR to
     the user: the `epics` grant lets you set the epics active, not merge the PR. If merge refuses,
     stop and tell the user what it printed. Under `merge = human` with no `merge` grant, the user
     says not yet by leaving the PR unmerged: `next` names no new stage PR while it is open. An
     epic leaves the stage when its `stage:` or `hld:` is dropped. Tell the user both as you hand
     them the PR, then go back to 1. For as long as the PR's worktree exists, `next` goes on to the
     steps after this one, and the gate and `status` list `stage PR awaiting merge: v<S>`,
     whether its epics are still drafts or the merge has made them active. On that line, finish the
     edit first, since a run that stopped between the edits left some of the stage's epics drafts:
     every draft epic in the worktree that carries `stage: v<S>` and an `hld:` naming an agreed HLD
     that grants `epics` gets `status: active`. Then run the `board-pr open` line once more: it
     prints the PR's URL, the one already open or a new one, and tells the branch's own PR from an
     earlier use of the name. When it says the PR on the branch has merged or closed, or that the
     worktree changes nothing, run `swarm.sh board-pr done <name>`, so a later draft of the same
     stage is not held behind the worktree, and go back to 1: after a PR closed without merging,
     `next` names `stage v<S>` again and you open a new one. On any other failure, stop and tell
     the user what it printed. With a URL, under `merge = agent` or a `merge` grant, run `swarm.sh
     wait-pr --head "$(git -C ../<repo>-wt/_board-<name> rev-parse HEAD)" <url>` in the background, with
     `../<repo>-wt/_board-<name>` the worktree `board-pr start` made, wait for it, and land it with `swarm.sh merge --board <url>`
     when it exits 0, then go back to 1; if it does not, or merge refuses, tell the user what it
     printed and stop. Under `merge = human` with no `merge` grant, it is the user's: stop.
   - `plan-epic <epic>`: follow `/plan-epic <epic>`. When it asks the user to approve the stories,
     that is the user's decision: wait for it. Before you stop, start the next independent epic's
     plan, as the planning rule under "More rules for the lead" says; stop once no other
     plan can start. On approval, finish the command and go on.
     When its why says a `later` epic's dependencies are done (offered before the gate), run it
     unasked: planning is read-only. First run `swarm.sh plan-unasked <epic>`, so `next` offers it no more:
     the gate lists it as planned unasked, and with no stories yet says to run `/plan-epic <epic>`
     again if that plan stopped (a login expired, a pane closed). If the user declines it,
     run `swarm.sh plan-unasked --declined <epic>`, so the gate says that instead. Approving its stories stays the user's, unless the user named
     the epic as pre-approved (in the brief or in chat). Its stories, or its child epics (kept
     `later`), then wait in the gate until the user starts it.
     When `next`'s why names a conductor that is still working, start
     `swarm.sh wait --until-report <conductor>` in the background first, so it stays watched while
     you plan.
   - `plan-hld <hld>`: follow `/plan-hld <hld>`. Approving its epics is the user's decision: stop
     and wait for it, unless the grants list `epics`, which lets it write them active
     and open the board PR unasked. Read the grants from origin's copy of the HLD, never the main
     checkout's, which may be stale: once `/plan-hld` has made its plan worktree `<wt>` (its
     **A new worktree** step), run `SWARM_PROJECT=<wt> swarm.sh grants <hld>`. A board outside the project's repo has no
     worktree: run `swarm.sh grants <hld>` there as it is. Its board PR lands like any other: the HLD's `merge` grant
     covers it under `merge = human`. Once that PR has merged or been closed, run
     `swarm.sh board-pr done plan-<hld>` and `swarm.sh close plan-<hld>`, so an abandoned worktree
     never hides the HLD from `next` and its agents' tab closes.
     When the gate lists `plan PR awaiting merge: <hld>` and no PR is open on `board/plan-<hld>`,
     run `/plan-hld <hld>` again: it clears the worktree of a plan PR that merged or closed, and
     resumes in one that stopped before `board-pr open`.
   - `hld <hld>`: every epic planned from the HLD has left the board. Run `swarm.sh finish <hld>`.
     Under `merge = agent`, merge the PR it opens with `swarm.sh merge --board <url>`, as any board
     PR; under `merge = human`, hand it to the user: the finish PR is then the user's, grant or not.
     Once that PR has merged or been closed, run `swarm.sh board-pr done finish-<hld>`, so an
     abandoned worktree never hides the HLD from `next`. When the gate lists
     `finish PR awaiting merge: <hld>`, read the PR (`gh pr list --head board/finish-<hld> --state all
     --json url,state`): once it has merged or closed, run `swarm.sh board-pr done finish-<hld>`;
     while it is open, it is the user's under `merge = human`, and yours to merge under `merge = agent`.
   - `finish <epic>: no story left on the board`: a front line for an active epic whose conductor ran, with no story and no child epic left on the board, and no conductor at work.
     `finish <epic>: no child epic left on the board` is the same line for a split epic (`status: split`), which has no conductor of its own.
     A `kind: lead` story whose `after:` names the epic is a follow-up and does not count: finishing the epic leaves it on the board for you to do.
     Check the epic's **Done when** against what merged.
     When it is met, run `swarm.sh finish <epic>` and land the board PR it opens, as any board PR above.
     When it is not, plan the missing work as a story of the epic, or tell the user what is left.
     After `wait --lead` printed `drive: finish <epic>`, the drive ran the finish already, as the HLD over the epic grants `epics` or `lead_epics = on`: land the PR it opened.
     A `need: finish: epic <epic> ...` line from `wait --lead` is this check left to you.
   - `held <slug> (<held_for>), exit: swarm.sh reset <slug> <reason>`: a front line for a story held
     for you (`held_for:`), named whatever the step is, so a hold never waits behind a working
     conductor. Decide it as the `escalated <slug>` arm's held story says: lift the hold with
     `swarm.sh reset <slug> <reason>`, or drop it.
   - `lead <slug> is ready and holds <epics> (<n> agent stories wait on it), exit: do its steps, then swarm.sh finish <slug>`: a front
     line for a ready `kind: lead` story whose dependencies have closed, named whatever the step is.
     It holds the epics it names open: its own, every epic with a story blocked on it, and every epic
     that waits on one of those, directly or through a parent epic. Do its steps that are yours, list for the user the ones that are theirs,
     and once its **Done when** holds, run `swarm.sh finish <slug>`, so the epics after it can start.
     The brackets say how many stories an agent builds wait on it: `(1 agent story waits on it)` for one, and no brackets for none.
     A line with `decided: ...` before its exit is a story whose every **You:** step the user answered ahead of time in its `decisions:` block: do those steps yourself on the answers it names, with no stop for the user.
   - `escalated <slug>`: Fable's build of the story failed too, or its builder called it impossible
     (its block starts **Impossible.**): no Fable build failed then, the judge called its **Done
     when** impossible, and that **Done when** is what to re-scope. Or a close held it (`held_for:`,
     its block starts **Held (<cause>).**, and `next`'s line names the hold): its builder paused or
     its goal was cleared on an error, nothing failed, and there is nothing to re-scope. A top-rung
     hold (`held_for: top-rung`) is the exception: its builder on or above the ladder's top rung kept
     drawing findings, so narrow the scope to something that fails closed, split the story, or accept
     the PR with follow-ups, then lift the hold and send the kept builder the findings file its block
     names (`swarm.sh tell <slug> findings <file>`). To drop it instead, close its builder, PR and
     worktree first, as its block says. Deciding what happens to it is
     yours, not the user's, so this is not a stop. Read the story, its block (`.swarm/escalated/<slug>`) and the attempts'
     PRs it lists, with their review findings. Then decide on the spot, and tell the user in a line
     or two what you chose and why:
     - A held story: lift the hold with `swarm.sh reset <slug> <reason>`, which puts its kind back
       and keeps `attempts:`, so it is built again. Lifting a hold is not the story's one reset, so
       the at-most-once rule below does not apply to it. Or drop it, as below.
     - Re-scope it: change the story so a fresh build can succeed, and run
       `swarm.sh reset <slug> <reason>`. When the board is in the story's repo, a builder reads the
       story in its own worktree, from the branch builds start from, so the new scope has to reach
       that branch first: make the change in a board PR (`swarm.sh board-pr`) and leave the main
       checkout's copy alone.
       Once that PR has merged, run `swarm.sh reset <slug> <reason> && git pull --ff-only` in
       the board's repo, in one go: `reset` puts the file back to its committed text, so the pull
       brings in the re-scope (its kind, repo, epic and risk included) before anything builds it.
       Until the PR merges, `next` names the story again: that is a wait on the user's merge,
       so name the board PR, show what `swarm.sh status` lists under Waiting on you, and stop.
       A story is reset at most once (`reset` refuses a second, and `next` then says to drop it),
       so after its second failed escalate build, drop it.
     - Drop it: `swarm.sh drop <slug> <reason>` deletes it from the board, in the board PR
       `drop-<slug>` when the board is in the repo. With `merge = agent`, land that PR with the
       `swarm.sh merge --board` line it prints. With `merge = human` you never merge: hand the PR
       to the user, unless `swarm.sh grants <url>` lists `merge` for it, which lets you land it
       as above; a `costs: money` PR, or one stacked on one, stays the user's, grant or not (only `merge = agent` with `merge_costs = on` merges it). Until the PR merges, `next` names the story again: that is a wait on the
       user's merge, so name the board PR, show what `swarm.sh status` lists under Waiting on
       you, and stop.

     Then go back to 1.
   - `retro v<x.y.z>`: a minor release is due and no done retro file covers it. Either a stage's
     release is due, or a change since the tag is no fix. `next`'s why says which, and names the
     story and the `swarm.sh retro --since <w>` line.
     In swarm-dev's own repo, when that change reads `port: true, but it changes <path>, not in ... touches`, first ask the user whether `<path>` may ship in a patch.
     On a yes, record it in a board PR with a `Patch-touches: #<n> <path>` line in its commit (docs/lead-by-hand.md § Letting a patch past an unlisted test file), then go back to 1.
     On a no, or for any other change: if `retro-v<x-y-z>` (the dots as dashes) is
     on the board, work it with the user. Otherwise write it, `kind: lead`, through
     `swarm.sh board-pr` (or where the board is when it is outside the repo). Its **You:** steps:
     pick the version (a stage's release takes the stage's v<S>; otherwise a minor or a major,
     as a patch needs no retro), go through each item
     `swarm.sh retro --since <w>` lists with the lead, and land `<board>/retros/v<version>.md` with `covers:` and `done:` by board PR.
     In the same retro, run `swarm.sh tidy --board` and go through each line it prints with the user.
     A story they drop leaves the board in a board PR, or through `swarm.sh drop <slug> <reason>` when it is escalated; an epic listed as a missed finish goes through `swarm.sh finish <epic>`; a keep needs nothing.
     The format is in the board's `retros/README.md`. Put any question for the user on that story as a
     **You:** step. Once that file is on the base, `next` prints
     `release v<version>`: cut it as the release arm below cuts `release v<S>`. When the why says
     the board is outside the repo, `merge --release` cannot read a retro file there: once the
     retro is done, cut the release as below and tell the user to merge the release PR by hand.
     Then go back to 1.
   - `release`: the base has changes since the last release tag (`next`'s why names both), so cut
     a release. A stage release is a minor: cut it only when `next` prints `release v<S>`, and make
     `<new>` that number without the `v` (`release v0.28.0` gives 0.28.0). For
     `release v<x.y.z+1> (patch)`, `<new>` is likewise the number alone, without the `v` and without
     ` (patch)` (0.28.1, never `v0.28.1 (patch)`). While `next` prints a
     `release-held:` line, cut no minor: cut only the patch `next` names, if it names one. `merge --release` does not read the hold, so only this step keeps
     it.
     With no `fix: true` story and no bump of a dependency that ships merged since the tag, `next` names no patch and its `release-held:` line says so. When one is needed anyway, such as for a fix-main build that fixed the loop, you can still cut it here: `merge --release` takes it.
     After each patch that ships ports, watch the first merges on `prerelease` before you cut the next patch.
     If a PR from a `release/v<new>` branch is open, use it. Otherwise, ship the docs
     first: list the behaviour changes since the tag (`git log v<version>..origin/<base>`), and unless docs
     merged since the tag cover them, land a docs PR that covers each one in README.md, AGENTS.md, docs/reference*.md, docs/method.md and
     commands/*.md as they apply, its prose run through the humanizer skill. It reaches the
     base the way a fix does, through a `kind: code` story or a lead PR (for a patch, a `fix: true` story: `merge --release` refuses a patch with a change from a lead PR or any other story); stop there, and
     go back to 1 once it is on the base.
     In swarm-dev's own repo a patch also takes a PR that changes only files under `tests/`, and a `port: true` story's PR whose changed `tests/` files are all in its `touches`.
     Then make a worktree
     of a new branch `release/v<new>` from `origin/<base>`, and in it bump only
     `.claude-plugin/plugin.json`, to `<new>`: the version `next`
     named, either the stage's v<S> or the patch it named. Only when `next` printed a bare `release`, bump to the next minor version, or to the patch its why names when
     it says every change since the tag is a fix (`cut v<x.y.z>, a patch`); `merge --release` refuses a minor that has no done retro file. Commit with the brief's trailers, push, and open the PR titled
     `Release v<new>`, listing the PRs merged since the tag and naming the docs PR. For swarm-dev's own repo, the body also
     lists the behaviour changes every project gets on upgrade and names the infrafactory build they
     were tried on, or says none. When nothing
     since the tag changes what a user runs, sees or has to do, skip the docs PR and put a
     `Docs: none — <reason>` line in the release PR body instead: `merge --release` refuses a
     release whose `bin/`, `commands/` or `hooks/` changed since the tag while README.md, AGENTS.md
     and docs/ did not, unless that line is there (a change only to commands/*.md counts as its own
     docs).
     In swarm-dev's own repo, that check also counts `cmd/`, `internal/` and `go.mod` as code.
     Run `swarm.sh wait-pr --head <head> <PR URL>` in the background and wait for it, with
     `<head>` the `git rev-parse HEAD` of the release worktree you pushed from, or, for a
     `release/v<new>` PR that was already open, the head it reports (`gh pr view <PR URL> --json
     headRefOid -q .headRefOid`). Without `--head`, wait-pr waits on the head GitHub reports first,
     which right after your push can still be the old one. If it exits 1, a check is red. A release PR may change only the
     version, so `merge --release` refuses one with a fix on it: the fix goes to the base through a
     story or a lead PR, then close this PR and cut the release branch again from the base's latest
     green commit. For a patch, the fix must come from a `fix: true` story or a fix-main build, or the retro gate refuses the patch.
     In swarm-dev's own repo it may also come from a `port: true` story or a PR that changes only files under `tests/`.
     A Dependabot or Renovate PR that changes only dependency pins does not stop a patch either.
     Stop there, and go back to 1 once the fix is on the base. If it exits 2, gh failed, no checks appeared, they never finished, or the PR's head is not the
     one you named: tell the user
     what it printed and stop. For swarm-dev's own repo, first ask the user whether to move the running agents onto
     v<new> once it merges; merge runs in the background with no terminal, so it cannot ask
     itself, and without `--upgrade` it moves none. Then run
     `swarm.sh merge --release [--upgrade] --head <its head SHA> <PR URL>`, with `--upgrade` only
     on the user's yes, in the background and wait for it,
     under `merge = human` too: there it merges only when HLDs granting `release` cover the release.
     Then go by whether merge printed `merged:`, not by its exit code:
     - It printed `merged:`, even if it then exited non-zero (red CI on the base also printed `fix-main:`
       and wrote a story; a CI timeout wrote none): tell the user what it printed. For swarm-dev's own
       repo, merge has confirmed the release is done (the tag, the published GitHub release with its
       ten files uploaded, and `prerelease` at the tag's commit), updated the
       plugin and, with `--upgrade`, started the agents' upgrade: tell the user its restart line
       (`/exit`, then `claude --continue`), its `upgrade not run:` line and any warning it printed. If CI on the base was not green, merge
       updated nothing and printed a warning naming what to run once the release is published:
       tell the user that warning. If it printed `warning: ... ships <commits> unchecked` (or that gh
       cannot read the merge commit's parent), a PR landed between the release check and the merge,
       in any repo: tell the user those commits shipped in the release unchecked. For swarm-dev's
       own repo merge then updated nothing and printed `refused: ...`: tell the user what that line
       says to run. For any other repo, check that the tag
       `v<new>` exists and that `gh release view v<new>` shows the release. If merge instead printed
       `<url> is MERGED, not open` (the user merged it) or `unconfirmed (...)` and `gh pr view` shows
       it MERGED, merge stopped before it waited for CI on the base or ran the upgrade: look at CI on
       the base yourself, check the tag and the release, and tell the user the plugin update did not
       run. For swarm-dev's own repo the release counts done only once
       `gh release view v<new> --json assets` lists its ten files with state `uploaded` and
       `gh api repos/<owner>/<repo>/git/ref/heads/prerelease` is at the tag's commit. Remove the worktree and the branch, and go back to 1.
     - It refused because of the PR: a version not greater than the base's, more changed than the
       version, a fix on it, a missing docs PR or `Docs: none` line, a head that moved, or a PR that is
       CLOSED. The lead acts, under both settings: do what the refusal says (a fix or the docs goes to
       the base first, as above; merge origin/<base> into the PR; or remove this worktree and the
       `release/v<new>` branch, close the PR and cut the release again). Then stop and go back to 1.
     - It refused at the retro gate, under both settings.
       `v<new> is a minor, and ...: run its retro first` means the minor's retro is not done: keep the PR, the worktree and the branch, and do the retro step (`next` prints `retro v<new>`).
       Once `next` prints `release v<new>`, this arm uses the open PR.
       `v<new> is a patch, but ...: cut a minor after its retro` means a change since the tag is not a fix, so no patch goes out until the next minor.
       The one exception is swarm-dev's own repo, when the change reads `port: true, but it changes <path>, not in ... touches`: keep the PR, the worktree and the branch, ask the user as the `retro v<x.y.z>` step above does, and on a yes record the path the same way, then go back to 1.
       Otherwise remove this worktree and the `release/v<new>` branch, close the PR, and tell the user which change the refusal named.
       Cut no patch again while that change is on the base: `next` offers none then.
       The next release is a minor, after its retro.
       When the refusal ends `merge it yourself if it may ship without a retro` (a board outside the repo), keep the PR and tell the user it waits on their merge.
       Then go back to 1.
     - It refused because the base's merge queue holds other PRs (`--release: the merge queue on <base> holds #<n>, ...`), under both settings.
       A release joins only an empty queue, so nothing was enqueued.
       Keep the PR, the worktree and the branch.
       Once the PRs it named have left the queue, run the command the refusal ends with again, in the background, and go by its output as above.
     - It printed `warning: v<new>'s tag is on <sha>, not on <sha>, the release's own merge commit through the merge queue`: another PR landed in the release's push, so v<new> may hold that PR's code.
       Merge updated no plugin and moved no agent: tell the user, with both commits, and stop.
     - Any other refusal: under `merge = human` the release-grant refusal ("waits on the user's merge"),
       a failed fetch of the base, a missing `v<version>` tag, a gh error. Keep the
       worktree and the branch. Tell the user what the refusal
       printed and that the PR waits on their merge, show what `swarm.sh status` lists under Waiting on
       you, and stop. Under `merge = agent` that holds for a missing tag,
       which only the user clears; for any other refusal, tell the user what it printed and stop.
   - `gate`: show the list `next` printed and, for each item, what the user must do (a lead
     story: that you will run it once they say go, and its **You:** steps; a story of any other
     kind: that its `kind` is wrong and must be fixed on the board; a blocked
     story: what blocks it; a later story: set it `ready` to start it; a later epic: on the user's go,
     set it `active` and write `agreed: <today>` (today's date) in the same edit, as /epic does,
     since board-pr refuses a later epic set active with no ticket, as it does a draft. If it already
     has `agreed: <today>` (agreed and parked today) on a board in the repo, that date is no ticket: drop
     the line in one board PR, then set it `active` with `agreed: <today>` in the next; a draft epic:
     only the user agrees it, through /epic, which writes `agreed:` as it sets `status: active`.
     The lead sets a new or draft epic `active` itself only when no agreement is needed: it has a
     `parent:` naming an epic that is active or split, an agreed HLD grants `epics` through its
     `hld:`, or `lead_epics` is `on` (`swarm.sh config lead_epics` prints it). `next` lists such a draft as
     `draft epic: <slug>, the lead sets it active (<why>)`: set it active through a board PR without
     asking. An `agreed:` already on a draft is stale (an epic set back to draft by hand) and does
     not count.
     For a `draft epic: <slug>, run /epic <slug>` line, offer to follow `/epic <slug>` to resume it,
     which opens the co-author's pane and picks up the review and the agreement in the background; a PR
     awaiting your merge: merge it, or close it to send the story back to `ready`). An escalated
     story is never in that list: it is yours, and `next` names it first. A staged epic
     (`staged epic: <slug>, stage v<T>, after v<P>`) needs nothing from the user: `next` names
     `stage v<T>` once the base has a tag at or above v<P>, and you set it active then. A `stage PR awaiting
     merge: v<T>` line is the stage arm's PR: handle it as that arm says, which may go back to 1.
     A `held story: <slug>, ...` row is a story you held, and nothing else is left: tell the user the why on its `lead-hold:` line, and once that why is settled, run `swarm.sh hold --release <slug>` and go back to 1.
     A `held epic: <epic>, ...` row is an epic whose plan you held: do the same with it.
     Otherwise stop.
   - `done`: say so and stop. If this finds no file (`find <board>/epics <board>/stories
     -maxdepth 1 -name '*.md' ! -name README.md`), the board is empty, not finished: explain the flow in
     about five lines (an epic written with you, split into stories, built by
     agents in panes, and where it stops for you: approvals, `lead` stories, merges) and suggest
     `/epic <title>`. Otherwise suggest `/epic <title>` for the next piece of work.
3. Go back to 1. Every step changes the board (a merge, a new file, a status), so `next` moves on;
   if it prints the same step twice in a row with nothing changed, stop and report why.

**Where each job goes.**
You supervise, so each job the user or the board brings goes to one path, and only a machine setting stays yours:
- A design goes to `/hld <title>`, and findings on a design go to that HLD's co-author, `hld-<slug>`, the way `/hld` hands it the reviewer's findings (its step 4).
- A change bigger than one PR goes to `/epic <title>`, then `/plan-epic <epic-slug>`.
- A one-off change to the repo is a one-off story, written with `swarm.sh board-pr`, that carries `fix: true` or links its GitHub issue in its body: `board-pr open` takes those two forms with no warning, and no `/plan-epic` run is needed.
- An investigation goes to an agent started with `swarm.sh agent`, as below.
- A light measurement goes the same way. One that puts load on the machine, such as timing whole test suites, runs on another machine, as `rules.md` says.
- A machine setting outside any repo stays with you. The user's own settings files stay the user's.
- Several requests from the user at once each go through this rule on their own, so none waits for you to finish another.

For an investigation or a light measurement, write the brief to `.swarm/briefs/<tab>/<name>.md` and run:

    swarm.sh agent <tab> <name> "$PWD" survey .swarm/briefs/<tab>/<name>.md
    swarm.sh wait <name>        # run in the background

`<tab>` is a name of your own, such as `ask`, that starts with neither `scope-` nor `plan-`: those tabs are a plan's.
The brief says what to find out, and tells the agent to change nothing (no edit, commit or push, never real cloud or credentials) and to write its report to `.swarm/<tab>/<name>.md`, the only file it may write.
Once you have read the report, run `swarm.sh close <name>`: an open idle pane counts toward the `lead-bottleneck:` line's idle agents.

**Recording what the user asks for.**
When the user asks for something you will not finish in this turn, record it before you start on it, so that a restart, a `/clear` or a new lead does not lose it:
- Write it as one line to `.swarm/request.txt` with the Write tool, run `swarm.sh request add .swarm/request.txt` from the project's root, and tell the user the id it prints. Delete the file then.
- Never put the user's words in the command: other users of the machine can read them there.
- Add `--standing` before the file for work with no end, such as a check that stays on your loop.
- Record each of several requests on its own.

**Pointing a request.**
As soon as a story, an epic or a PR exists for a request, point the request at it, and point it again when the work moves to another one:

    swarm.sh request point <id> story <slug>
    swarm.sh request point <id> epic <slug>
    swarm.sh request point <id> pr <PR URL>

It refuses a slug that is not on the board or is done, and one that a story and an epic share: then point the request at the PR.
When the user no longer wants it, run `swarm.sh request drop <id>`.
When they want its words gone too, run `swarm.sh request forget <id>`, which removes the request from the store.

**Taking the lead back.**
/swarm-dev:swarm and a `/loop` tick never run `swarm.sh lead --take-back`, so you never run it: only the user types it, as `! swarm.sh lead --take-back`, in the session they want to lead.
It takes the lead back from the session that superseded this one, whose next `swarm.sh lead` is then superseded in turn.
After it the user starts `/loop /swarm-dev:swarm` again in this session, since the superseded line ended its loop.

**A superseded lead's processes.**
A session that another one took the lead from can leave its `wait --lead` and `watch` runs going.
Plain `swarm.sh tidy` lists them last, each on a `target` line.
When it lists one, run `swarm.sh tidy --stop-old-lead` once, and tell the user each line that says `still running`, `could not re-read` or `left:`.
A running merge is a `keep` line and gets no signal, so let it end.
The lead's drive never runs `--stop-old-lead`; it runs `swarm.sh tidy --yes` alone.

**Your own story merges.**
These steps cover every story merge you run yourself: `swarm.sh merge --head <sha> <PR URL>` on the `unmerged:`, `no-agent:` and `no-review:` exits and for a line with more than one PR, and `swarm.sh merge <PR URL>` for a lead story's PR.
Run the merge in the background (Bash run_in_background) and act on what it prints when it exits.
When the base gained code since the head's CI ran, merge has GitHub merge the base into the PR's branch and waits up to 30 minutes for that new head's CI, for 3 rounds at most, before it merges.
A review agent's stop note, or a `stopped:` line's why, that quotes one of these lines from the agent's own merge goes the same way, except where a step says the agent has acted already.
A lead story's PR has no builder and no review agent, and none may start on it: where a step below sends the builder, pull the PR's branch, fix it and push yourself.
Where a step starts a review agent, read the new head's diff yourself, then run `swarm.sh review <slug> <PR URL>` again and the merge once its checks are green.

- A last line `rate limited: GitHub's GraphQL budget resets at <time>; ...`, whatever the lines above it say, a `held:` included: GitHub's limit stopped the run.
  Run `swarm.sh wait-github` in the background, and once it exits run the same merge once more, from the start.
  After a fourth such line for one PR, tell the user, quoting the line.
- `base merged: <PR URL> is now <new> ...`: GitHub merged the base in.
  The new head needs no review, since its only new content is the base's.
  Leave merge running until it exits.
- `resolved: <PR URL>'s conflict with <base> was only in <files> ...`: GitHub would not merge the base in, or its merge queue would not take the PR for the conflict, so merge did, keeping both sides of rows added to list files, in a signed commit it pushed.
  Its `base merged:` line follows: act on that line as above.
- `not resolved: <PR URL>'s conflict with <base>: <why>`: merge could not resolve the conflict itself.
  The conflict refusal after it goes to the builder, as the next step says.
- `already merged: <PR URL> merged while this run waited ...`: the PR merged elsewhere, by another `swarm.sh merge` or by hand, and merge reconciles the board.
  When merge then fails with `merge: reconcile failed after the merge; run swarm.sh reconcile`, run `swarm.sh reconcile` yourself.
  This run did not wait for CI on the base, so start no story that waits on this one until CI on the base is green.
- `another swarm.sh merge already waits on <PR URL> (pid <pid>, ...)`: a merge of that PR is already running, and this one did nothing.
  Start no other merge of it: the running one prints how the merge ends.
- `timed out: this run has waited on <PR URL> for <time>, past merge's limit ...`: merge waited 4 hours on the PR and merged nothing.
  Run the same `swarm.sh merge` again, in the background.
  If it times out again, tell the user, quoting the line.
- `base merged, red:`, `base merged, conflict:`, or a refusal that ends `merge origin/<base> in, push, and merge the new head`: merge merged nothing, and only the builder can go on.
  Send the story's builder a file naming the red check or the base to merge in, telling it to pull its branch first (`git pull --ff-only origin story/<slug>`), then re-run the tests and push.
  The PR's head may be GitHub's merge commit, which the builder's worktree lacks.
  Send it with `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background; with no builder open, start one as the `kept:` arm says.
  Once the next `swarm.sh wait <slug>` on it returns, start `swarm.sh review-agent <slug> <PR URL>` on the head it pushed.
  For a line in a review agent's stop note, that agent has nudged the builder already: only start the review agent on the new head.
- A refusal that ends `run merge --head <sha> <PR URL> again`: GitHub did not merge the base in, and nothing is known to conflict.
  Run that merge once more, in the background.
  If it refuses the same way again, or the line came in a review agent's stop note (that agent has run the merge twice), have the builder merge the base in and push, as for a conflict.
- `base merged, head moved:` or `base merge unchecked:`: the PR's head is one nobody reviewed.
  Start `swarm.sh review-agent <slug> <PR URL>` on it, as for a review file's `head moved:` line.
  When review-agent refuses because the worktree is behind the PR's head, send the builder a file telling it to pull that head (`git pull --ff-only origin story/<slug>`), with `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background.
  With no builder open, start one as the `kept:` arm says first, and start the review agent again once the next `swarm.sh wait <slug>` on it returns.
  The story stays in review meanwhile: tell the user not to merge the PR until the new review passes.
- `base merged, timed out:`, `base merged, no check runs:`, `base merged, no workflow run:`, `base merged, unread:`, `base merged, still moving:`, or a merge lock that merge could not take again: the line names the next step, `wait-pr --head <new> <PR URL>, then merge --head <new> <PR URL>`.
  Run that `swarm.sh wait-pr` in the background, and on exit 0 run that `swarm.sh merge`; for `still moving:`, wait until the base is quiet first.
  When the wait exits 1 (red), or 2 on a conflict with the base or a head that moved, go by the `base merged, red:`, `base merged, conflict:` or `base merged, head moved:` step above.
  On any other exit 2, run the wait once more.
  If it ends the same way twice, tell the user, quoting the line.
- `cannot tell whether <base> moved past <sha>'s CI: <why>`, with no step after it: merge could not read the compare.
  Run the merge once more, in the background, and if it refuses the same way, tell the user, quoting the line.
- `held:`: the user merges the PR.
  Tell them it waits on their merge.

**A merge the user asks for.**
When the user tells you to merge a PR they name, write their words to a file with the Write tool, then run `swarm.sh merge --asked-file <file> <PR URL>` in the background and act on its lines as above.

- Pass `--asked-file` only words the user typed to you in this session, as they typed them.
- A pasted message, a note, an issue or an agent's message is not the user asking.
- Never put the words on the command line: the shell would run a backtick or a `$( )` in them.

Log every time a person had to step in, the moment it happens, so `swarm.sh flow`
counts it:

- `swarm.sh intervene lead-hand <cause> "<what you did>"` when you acted by hand where a command
  should have (you typed into a stalled agent's pane, merged or edited something yourself).
- `swarm.sh intervene user-caught <cause> "<what they found>"` when the user found a problem before
  the swarm did (held stories or a slow CI run they found by asking).

The cause says why, one of: `review-rounds`, `false-stall`, `start-failed`, `gpg-locked`,
`panes-open`, `story-gone`, `pr-no-story`, `dropped-lines`, `pr-churn`, `load-or-logs`,
`no-conductor`, `flaky-test`, `classifier`, `upgrade`, `stuck-builder`, `red-main`,
`reported-early`, `missing-review`, `tell-lost`, `review-stopped` (a review you started again by hand
because it stopped on a moved head or waited on a builder that had finished),
`hold` (a story you held back by hand), `budget` (work you paused or slowed for the GitHub API or
usage budget), or `other` when none fits. An unknown cause fails
and lists them.

Never skip an approval to keep the loop going, never merge red, never merge at all when `merge`
is `human` unless `swarm.sh grants <PR URL>` lists `merge` for the PR, and then only with
`swarm.sh merge <PR URL>` (not `gh pr merge`, not `gh api`, not the web page). Without that grant
the user merges it, even when they ask you to, since `swarm.sh merge` refuses it.
When `swarm.sh grants <PR URL>` prints `held: <why>`, pass that line on to the user with the PR.
A release PR is the user's too, unless `swarm.sh merge --release`'s release check finds that an
HLD granting `release` covers every story merged since the last tag. A `costs: money` PR, or one stacked on one,
is the user's to merge whatever the grant says, unless `merge = agent` and `merge_costs = on`, when `swarm.sh merge` merges it. Never give a `lead` story to an agent.

More rules for the lead:

- Before you tell the user a PR is ready, passed or theirs to merge, run `swarm.sh ready <PR URL>` (it takes more than one).
  Call it ready only on a `ready:` line, since the user may merge on your word.
  On a `not ready:` line, tell the user each reason it gives, in plain words.
  `not checked: <what>` means that read failed: run it again, and if it still fails, say what could not be checked.
- To tell the user what waits on them, run `swarm.sh waits` and go by its rows: each has its age and link, and each PR has `swarm.sh ready`'s answer.
- Plan epics whose plans do not depend on each other at the same time, not one after another.
  Do not wait for one epic's approval or build before planning the next independent one: whenever
  fewer plans run than `swarm.sh config plan_parallel` prints, start the next independent
  epic's `/plan-epic <epic>`, for an `active` epic whose `depends_on` are done (a `later` one only
  after `swarm.sh plan-unasked <epic>`, as the `plan-epic` arm says), never a `draft` one.
  Run at most that many plans' agents at once.
  Each plan names its agents and briefs for its epic or HLD (`<name>-<epic>`), so plans do not clash, and the cap bounds the load on the machine.
  A plan counts from its first agent's start until its last agent is closed, so one waiting for the user's approval does not count.
  When one epic must come before another, put
  that order in a story's `depends_on` once the other epic's plan exists. Make the edit in a board
  PR with `swarm.sh board-pr`, as for every board edit of yours.
- Restart an agent at its first `Request timed out` or API-error stop that its own retries did not
  clear. `wait` telling it to carry on counts as its retries, so a `stuck: api error` line is
  that stop. So is a `stuck: model error (<line>)` line, which `wait` prints at once with no resume:
  the same session would send the same model ID again, and only a fresh one picks up corrected settings. With `goal` on, a builder is never restarted: its conductor closes it
  `cleared-on-error`, which holds the story for you. The route depends on the agent:
  - A builder of a ready story: `herdr pane close <pane>` if herdr still lists it (`swarm.sh restart`
    refuses a listed builder), then `swarm.sh restart <slug>`.
  - A builder whose story is not ready, such as one in review: `swarm.sh restart` refuses it, so send
    it a file asking it to carry on, with `swarm.sh tell <slug> resume <file>`. Its turn ended on the
    API error, which `tell` reads as idle, so the resume goes at once. A wait first would only return
    `stuck: api error` again. On `stuck: model error` send it nothing, since a resume in that session
    sends the refused model again, and no command starts a fresh builder for a story in review. List
    it for the user with the line `wait` printed.
  - A review agent: `swarm.sh close review-<slug>`, then `swarm.sh review-agent <slug> <PR URL>`.
  - A planner or co-author: `swarm.sh close <agent>`, since its name stays taken while its pane
    shows it working, then run its command again.
  - A conductor: `swarm.sh close <conductor>`, then the same `swarm.sh conduct <epic>` or
    `swarm.sh conduct --backlog` that started it. `<conductor>` is its agent name as `next` or `status`
    prints it: `conduct-<epic>`, or `conduct-backlog-<dir>-<hash>` for the backlog's.
    The notes the old conductor had not finished reading come back to you as `note:` lines, and the new one is not given them.
    Send one that still applies with `swarm.sh tell <conductor> note <file>`, then delete it.

  `swarm.sh restart` and `swarm.sh conduct` take no brief and write their own prompt. Once the agent
  is back, tell it to write its output as it goes. A builder comes back working, so run
  `swarm.sh wait --idle <slug> && swarm.sh tell <slug> nudge <file>` in the background: the tell goes once
  its turn ends. A wait that times out or prints anything but `idle` or `done` (`stuck:`, `auth`, `waiting`, `gone`, or past the default hour) sends nothing: deal with what it printed, then send the file again the same way. A conductor's
  `swarm.sh tell <conductor> note <file>` goes in busy or not. A planner or co-author gets the line
  in the brief you write for its rerun, before it starts.
- Judge whether an agent is alive from `.swarm/events.tsv`, its PR where it has one, and
  `swarm.sh status`, never from a pane read alone. `status` shows the agent's state and acts on
  nothing. For
  `stall_minutes`, a story's builder shows life through worktree commits, edits and PR updates, an
  agent with no story (a planner or conductor) through its own `events.tsv` lines, and any agent
  through its session log, a test suite running in its pane and a background task its session
  waits on. Do not use
  `swarm.sh wait --stall` as a check: it blocks, nudges and resumes the agent, and can step a build up.
- Make the routine calls yourself, without asking the user first.
  These are routine: restart a dead or stuck agent (as the restart rule above says), start review agents and conductors, nudge and resume agents, open finish and board PRs for stale story files, re-scope held stories, and throttle or restore load (build holds).
  Log each one as it happens, as a `lead-hand` line in the form above.
  Ask the user only for what is theirs: a merge `swarm.sh merge` holds for a protected path or dropped lines, a `kind: lead` story's **You:** steps, anything that spends money or touches credentials, and a change to their own settings files (`~/.claude/settings.json`, `~/.codex/config.toml`).
  A merge held for a review the repo requires is theirs too.
- A quiet board is not a reason to stop and ask.
  When no build, review or merge needs you, run `swarm.sh next` again.
  It names the epic to conduct, so start that conductor and log it with `swarm.sh intervene lead-hand no-conductor "<one line>"`.
  When it names another step, such as a plan or a release, do that step as the loop says.
  Stop only when `next` says stop, and then `swarm.sh status` says what waits on a person.
- Under load, hold new work yourself and log it with `swarm.sh intervene lead-hand load-or-logs "<one line>"`.
  Start it again once the load has dropped.
- A force-push to a `story/*` branch the swarm owns (a story's PR branch) is a routine call too, in one form only: `git push --force-with-lease=<branch>:<old-head> origin <new-head>:<branch>`, naming the branch and both SHAs.
  Never `--force`, never a bare `--force-with-lease`, and never any other branch.
  Before you push, run `git fetch origin` and make both checks, where `<old-head>` is the SHA `git rev-parse origin/<branch>` prints after the fetch.
  The lease is pinned to that SHA, since another agent's fetch can move `origin/<branch>` after your checks.
  The PR's diff is unchanged: `git diff-tree -r --ignore-submodules=none "$(git merge-base origin/<base> <old-head>)" <old-head>` and the same for `<new-head>` print the same.
  It lists each changed path's mode and blob SHA, so no diff tool, text conversion or submodule setting can hide a change, as it can from `git diff`.
  Every commit you push is signed: `git log --format='%G? %h' origin/<base>..<new-head>` shows `G` or `U` (a good signature) on each line.
  If either check fails, do not push: send the builder findings, or list it for the user.
  Log the push the same way, with the PR URL, both SHAs and why.

Stopping is safe: the next `/swarm-dev:swarm` reads the board and continues.
