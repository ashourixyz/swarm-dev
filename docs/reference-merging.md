# Reference: Merging and releases

Part of [the reference](reference.md), which lists every section and the file that holds it.

## Merging

With `merge = human` (the default) no agent merges unless an HLD grants `merge`: each agent starts unable to run
`gh pr merge`, its brief forbids every other route, and the plugin's merge guard (below) refuses the common ones. When a story's PR passes review, its
review agent runs `swarm.sh review <slug> --head <SHA> <PR URL>` on the head it reviewed; for an item no
review agent hands over (an epic, or a story with several PRs), the lead or a conductor runs
`swarm.sh review <slug> <PR URL>...`. Either sets the item `status: review` with its PRs on a
`prs:` line, and `next` lists it as awaiting your merge. For a story under `merge = human`, or one
that costs money, `review` also notes the story's running conductor that it is in review, a note
that ends with the `finish:` line once the epic has no agent work left (§ Building). When the stories left in an epic are all
in review and its **Done when** will hold once they merge, the conductor puts the epic in review
too, with every PR still waiting. A `kind: lead` story whose `after:` names its own epic does not count in it
(alone or in a list; an `after:` that does not name its own epic is ignored), so an epic with only
such stories is still planned.
Under `merge = agent`, or an agreed HLD that grants `merge`, a story's review agent merges the story's one PR, so `next` and `status` list that PR only when `swarm.sh merge` holds it for you: a protected path, dropped base lines, `costs: money`, or a merge since its review that handed it back to you.
A PR held for a review the repo requires is listed too.
An active epic that had code stories planned (on the board, in its git history, or a board not in
git, which has none to read), none of them open, counts as done in `next` and
`status` while its `after:` stories wait, so an epic or story that `depends_on` it goes
ahead. On a board in the story's repo, its last code story's PR deletes the epic file without them.
The `after:` story stays on the board and is listed with the lead's stories. You merge on GitHub; the next `/swarm-dev:swarm` runs `swarm.sh reconcile`,
which finishes each item whose PRs have all merged and sends back to `ready` any story with a PR
closed unmerged; that item keeps its `attempts:`, and reconcile never counts one.
An epic in review with a PR closed unmerged goes back to `active` instead, since `ready` is no status of an epic, with its `prs:` cleared, and reconcile prints `back to active: <epic> (closed without merging: <PR URL>)`.
While the story file still names its repo, it also clears each story's build away: its worktree, and `story/<slug>`
here and on origin. A merged story's build always goes; if its builder is still open, reconcile
closes it first, which counts nothing while the story is in review. It closes the story's review
agent, `review-<slug>`, too. When reconcile runs in that agent's own pane, as a `swarm.sh merge` run
there does, it retires the agent instead, under a `-done` name (`review-<slug>-done` for a short
slug), so the pane running the merge stays open. A detached waiter then closes that pane once the
merge has exited and the agent's turn has ended, and logs `close-when-idle review-<slug> closed`. If
the agent is still not idle 20 minutes after the merge exited, the waiter leaves the pane open and
logs `close-when-idle review-<slug> left open: ...`, naming its state. Close it then with
`swarm.sh tidy --yes`. Its session is archived to `.swarm/sessions` when it is retired, so that copy stops
at the merge. The review pane closes the same way after a handover. With `merge = human` and no HLD
`merge` grant over the story, the review agent hands the PR to you with `swarm.sh review` and merges
nothing. When that command runs in `review-<slug>`'s own pane, it retires the agent, and the waiter
closes the pane once the command has exited and the agent's turn has ended. Run from any other pane
(yours, a conductor's), or under `merge = agent` or a `merge` grant, it closes nothing. Each herdr
call it makes for the close has a time limit. If herdr hangs, or cannot rename the agent, the story
stays in review, the pane stays open, and `swarm.sh review` says which command closes it:
`swarm.sh close review-<slug>` for an agent it did not retire, `swarm.sh tidy --yes` for one it did. A review
agent that is working or waiting in another pane is left open, and reconcile says so: it may be
running its own merge, whose reconcile then retires it. After a PR closed unmerged, the
build goes only when no builder is open, and the story can then be built again. An open builder may
be fixing that PR, so reconcile keeps its build and prints `build kept: <slug>`. It does the same when
herdr cannot list its agents, since a builder may then be open unseen. After a merge it clears the
build even then, and prints `build cleared: <slug>`: close that builder's pane yourself with
`swarm.sh close <slug>`. Outside herdr it treats every builder as closed and never calls herdr.
Then it pulls the board's repo, fast-forward only. swarm.sh keeps its own keys out of tracked files
(§ Building, Board state), so a main checkout with no edits pulls as it is. With nothing to pull (the
main checkout already has every upstream commit), reconcile goes on and leaves every edit as it is.
reconcile touches nothing, and stops naming why, when the main checkout cannot fast-forward (it has
local commits), or when a tracked file the incoming commits change is changed there too, staged or
not. A changed file the pull leaves alone, such as Obsidian's own settings, stays as it is. A story
or epic the pull changes whose only uncommitted change is to swarm.sh's keys, as an older swarm.sh
wrote them, does not stop it: reconcile moves the values, as the item reads them, into its state and
checks the file out, so the item reads as it did. It stops instead, naming the file, when the incoming
commits change that file's `depends_on` or the same keys, since the old values would read over the new
ones (a status flipped to `ready` over a new dependency): check the file out, and once the pull is in,
set its keys again through swarm.sh. The same value on both sides goes through. A `status` and `prs`
the incoming commits change are the exception: the old ones give way and are dropped, so a story
whose merged PR set `status: done` reads as done. reconcile names each uncommitted value it dropped
that way, with the one that replaced it, so you can set it again if you meant it; an older
swarm.sh's `review`, `building` or held status that an incoming `status: done` finishes is not named.
Each git call of the pull stops after a bound and then fails as a failing call does: the fetch after 60 seconds (`SWARM_PULL_WAIT`), and each local call after 600 seconds (`SWARM_PULL_LOCAL_WAIT`), the longer bound since a call stopped mid-write can leave `index.lock` and a half-updated main checkout.
When the bound cuts a read that the check on swarm.sh's keys needs, reconcile stops and names the file, since the check would otherwise let the old keys read over the new ones.
An untracked board file whose bytes match the incoming file's is removed, and the pull brings it back. A pull git refuses (an untracked file it
would overwrite) also stops reconcile, and reconcile puts back each of those changes first, so a
failed pull changes nothing. On a stop for changed files, it names each of them and logs an
`incident` line in events.tsv with the outcome `pull-failed: <files>`, once while the same stop
lasts. For a board
file it says to land the edit through `swarm.sh board-pr` or check the file out to drop it; for any
other file, to commit or move the change. Then run `swarm.sh reconcile` again. On a board in the
repo, reconcile never deletes a tracked file in the main checkout. An item whose PR merged but left
its file on the board is marked `done` in its state after a pull, or at once when the checkout's
branch has no upstream (there is nothing to pull), and stays on the board until
`swarm.sh finish <slug>` takes it off through a board PR. When reconcile holds the pull because it
cannot read a PR in review, the item stays in review until a later reconcile pulls. A story whose
file a pull already took off the board before reconcile saw its PRs merge (you pulled by hand, or a
reconcile stopped after its pull) is finished after the pull in the same way: its builder and idle review agent closed (or the review agent retired, when reconcile runs in its pane),
its build cleared in the repo the deleted file named, and `reconcile <slug> ok (finished)` logged.
When its builder's pane cannot be closed, its build and state stay, and the next reconcile tries
again. One whose PRs did not all merge, such as a story a board PR dropped, only loses its state. On a board outside the repo it moves the file of the item that merged to `done/<slug>.md` in its folder, as `finish` does.
reconcile finishes three more kinds of story once their PR has merged.
A story whose review was held for its parents (`blocked`, with its `prs:` line) is finished like one in review once every PR on that line merged, and is otherwise left as it is.
So is a `ready` story that kept its `prs:` line when `unblock` readied it.
A story with its worktree in place that is in review with no `prs:` line, or `ready` (its PR merged before its review), is finished when the newest merged PR on `story/<slug>` holds the worktree's HEAD and no PR on that branch is open.
A merged PR whose head the worktree is past is an earlier story's under the same slug, and is never taken for it.
reconcile never clears the build of a story it finishes this way while the worktree holds work the merged PR does not: uncommitted changes, or commits made after the merge.
It keeps the story as it is, prints a `kept:` line naming the worktree, and holds the pull.
reconcile first puts each such story in review with its merged PRs on its `prs:` line, and prints a `found:` line naming them.
So the close of its builder counts nothing, and a reconcile that holds the pull finishes it next time.
When gh cannot read a story's branch, reconcile holds the pull, as it does for a PR it cannot read.
reconcile reads every PR and branch it needs in one `gh api graphql` call per repo (50 reads a call), so a board of 100 stories costs a few gh calls.
The project's call also asks for the newest PR of each board and release branch with a worktree ([`swarm.sh reconcile`](reference-lead.md#commands)).
A repo with nothing but a single PR to read reads it with `gh pr view`, which costs the same.
A PR that call leaves out is read on its own with `gh pr view`, and a branch with `gh pr list`.
Each of these gh calls, and the `gh repo view` that names a repo whose origin is no github.com URL, gets 60 seconds (`SWARM_RECONCILE_READ_WAIT`).
A call still running then is stopped and counts as unread, so reconcile holds the pull.
When GitHub's rate limit refuses a `gh api graphql` call, reconcile makes no more of them in that run, and reads each PR and branch it still needs on its own.
When the limit refuses a branch's `gh pr list` too, reconcile reads that branch's open and closed PRs through GitHub's REST API, which has a budget of its own.
A list of 100 PRs or more may be cut, so the branch then counts as unread.
When the limit refuses a read that has no other form left, reconcile stops and says when the limit resets, if GitHub gave a time. Run `swarm.sh reconcile` again after that.
Reconciles in one project run one at a time (merges through a merge queue run side by side): one
waits up to 300 seconds (`SWARM_RECONCILE_WAIT`) for `.swarm/reconcile.lock`, then stops naming it.
A merge takes that lock only once its PR has merged, for the reconcile it then runs, and frees it as that reconcile ends.
So a merge that waits on its PR, for a review or for CI, never keeps another reconcile out.
Reconcile holds the lock while it tells the builders of stories stacked on a merged one, and each `claude agents --json` such a tell runs is stopped after 30 seconds.
A reconcile lock left by a reconcile that died is removed and taken by the next one, as a board state lock is ([reference-building.md § Building](reference-building.md#building), **Board state.**).
Direct merges (no merge queue) into one repo's base also run one at a time in a project, from the
check that the base has not moved through `gh pr merge` and its read back, so two review agents
that pass at once cannot both merge a head the other's merge left untested. A merge waits up to 900
seconds (`SWARM_MERGE_LOCK_WAIT`) for `.swarm/merge-<owner>-<repo>-<base>.lock`, then stops naming the
pid that holds it. A lock whose pid is gone, or that has no pid file 10 seconds after it was made, was
left by a merge that died: merge takes it over and says so, one merge at a time. A merge that has
GitHub merge a moved base into its PR frees the lock while it waits for the new head's CI, and takes
it again before it checks the base once more (§ Merging, Waiting for the new head).
A merge through a merge queue takes the same lock for its enqueue alone, and `merge --release` holds it until the release has merged (§ Merge queue).
One merge of a PR runs at a time in a project: every form of `swarm.sh merge` claims its PR as it starts, in `.swarm/merge-waiters/<owner>/<repo>/<n>`, with its pid, start and command.
A second merge of a PR whose claim's pid still runs refuses at once and merges nothing: `another swarm.sh merge already waits on <PR URL> (pid <pid>, swarm.sh <command>, since <time>): this run did nothing, and that one says how the merge ends`.
A claim whose pid no longer runs, or one more than an hour past the limit below, is taken over.
While a merge waits for the lock, it reads its PR when it first finds the lock held, every 20 seconds (`MERGE_POLL`) after that, and once more as it takes the lock.
A PR merged meanwhile ends the wait with `already merged: <PR URL> merged while this run waited, by another swarm.sh merge or by hand; this run merged nothing`, as after a base merge's wait (§ Merging, Waiting for the new head).
A PR closed meanwhile refuses.
The whole wait, from the merge's start until the PR merges, has a limit of 4 hours (`WaitLimit` in `internal/merge/waiter_ends.go`).
A merge past it merges nothing and refuses with `timed out: this run has waited on <PR URL> for <time>, past merge's limit of 4h0m0s on the whole wait; nothing was merged: run this swarm.sh merge again`.
The lock's wait checks the limit on each read of the PR, and a merge checks it again before it enqueues and before each wait for a new head's CI (§ Merging, Waiting for the new head).
That wait for a new head's CI gets no more than the whole wait has left, and one cut short there refuses with the limit's line.
In the merge queue the wait ends at the limit as for a signal: `merge` turns auto-merge off, takes the PR out of the queue, and adds what that did to the line (§ Merge queue).
`swarm.sh unblock` then readies a
blocked story once every slug in its `depends_on` is finished.
A story waits on its epic's `depends_on` too: while one of those slugs is open, unblock leaves it blocked and does not stack it.
It leaves an old `blocked_by` line as it is, since nothing reads it.
With `merge = agent` each story's review agent merges that story's PR instead, only through `swarm.sh merge`, except for a story with `costs: money`: `swarm.sh merge` holds a PR whose story, or a story it stacks on, has `costs: money` or any other value but `none` for you, on every route (`held: <slug> costs money`).
A `costs:` of `none` or empty merges, and an unreadable board story holds every PR (it fails closed).
When another merge deletes a story file after `swarm.sh merge` listed the board, `merge` lists the board again, once, and reads it again.
If a story file on that second list is gone by its read too, or a file is there but unreadable, the PR is still held, and a review agent merging its own story's PR is refused in the same cases.
With `merge_costs = on` in `.claude/swarm/config`, `swarm.sh merge` does not hold a PR for a story's `costs:`.
It prints `costs: <slug> has costs: <value>, merged under merge_costs = on`, naming the story whose `costs:` held it, which may be a parent the PR stacks on. It logs that line as a `merge` line under the item it merges (the PR URL with `--board` or `--release`), never under a parent, and merges the PR as it does any other.
A `--board` PR that changes a `costs:` line gets `costs: <PR URL> changes a costs: line in <path>, merged under merge_costs = on` in place of its hold, logged under the URL.
The setting lifts only that hold. A board story it cannot read still holds the PR, and the protected-path hold (unless `merge_protected` is on too), the dropped-lines hold, the CI gate, the review gate and the guard hook's refusals all stay.
With it on, the rest of the swarm stops counting such a PR as yours: `status` gives it no `(costs money)` tag, `wait --lead` does not list it as a merge that waits on you, and the epic's conductor does not finish while its review agent still has the merge to make.
`flow`'s `lead_queue` no longer counts such a PR's wait on you, but still counts one whose story it cannot read.
It ships `off`, and it changes nothing under `merge = human`, where an HLD's `merge` grant still leaves a `costs: money` PR, and a board PR that changes a `costs:` line, for you.
To turn it on, set `merge = agent` and add the line `merge_costs = on` to `.claude/swarm/config`.
What you give up is your look at each `costs: money` PR before it merges and starts to spend money.
`swarm.sh merge` also holds a story PR that changes `.claude/`, `.github/`, `hooks/` or a root `Makefile`, `GNUmakefile` or `makefile`, in any case of letters, a renamed or removed file's old path included (`held: <slug> changes <path>, which only the user merges; the user merges it`).
In swarm-dev's own repo (the repository its `plugin.json` names, in any case of letters), it also holds a story PR that changes `internal/guard/`, `internal/merge/`, `internal/release/`, `internal/agentenv/` or `.claude-plugin/`, again in any case of letters; when it cannot read a repository from `plugin.json`, it holds those paths in every repo and the hold line says `plugin_repo` could not answer.
It treats `internal/layers/` the same way: its Go checks keep the guard, merge, release and agent-start rules inside those four packages, so one PR cannot move a rule out and widen the imports a check allows in the same diff.
It does so after the story lookup and the head's CI check, reading the PR's files at the head it pinned, from GitHub's compare of the base with that head, so a later push cannot hide one (the review agent sends its conductor a `passed on` note on either hold, and the conductor closes the builder); a transient gh error is read again, three reads in all, and the read stops after 60 seconds (`BASE_MOVED_WAIT`).
When it still cannot read them, it holds the PR and says why.
A hold from a passing error (three 5xx in a row, a read past the bound, a file count GitHub briefly reports wrong) clears on the next `swarm.sh merge`, so run it again; a PR of over 300 files (the most the compare lists) or of no file is never readable, so that hold stands.
A story PR of over 300 files is refused before that, when its review would start: `swarm.sh review-agent`, and its `--next` and `--recheck`, read the PR's changed file count with its head.
The refusal names the count and starts nothing: `review-agent: <PR URL> changes <n> files, and swarm.sh merge can read at most 300, so it would hold the PR after its review; nothing was started: split it into PRs of 300 files or fewer`.
When the check itself cannot run, because swarm-dev's binary fails on it, it holds the PR too: `held: <slug> (the protected-path check on its files at <head> exited <n>, so whether it changes a path only the user merges is unknown); the user merges it`.
`swarm.sh grants` then exits non-zero and names no HLD, so a merge grant does not cover it either.
`--board` PRs cannot change those paths; a `--release` PR changes `.claude-plugin/plugin.json`, and goes unheld because its route never runs this hold.
Nothing else lifts a protected-path hold for one PR but `swarm.sh merge --asked-file` (below): otherwise you merge it by hand, and the next reconcile finishes the story.
With `merge_protected = on` in `.claude/swarm/config`, `swarm.sh merge` does not hold a story PR that changes a protected path.
It prints `protected path: <path>, merged under merge_protected = on`, logs that line as a `merge` line, drops the item's `protected:` record and merges the PR as it does any reviewed story PR.
With `merge_protected = code`, it does so only for a story PR whose protected paths are all under swarm-dev's own Go packages, in any case of letters: `internal/guard/`, `internal/merge/`, `internal/release/`, `internal/agentenv/` and `internal/layers/`.
The line it prints and logs then ends `merge_protected = code`.
A PR that also changes `.claude/`, `.github/`, `hooks/`, a root makefile or `.claude-plugin/` (which the release reads) is held as with `off`, and the `held:` line names the first such path.
The setting lifts only that hold. A file list it cannot read still holds the PR, and the `costs: money` hold, the dropped-lines hold, the CI gate, the review gate and the guard hook's refusals all stay.
`merge_costs = on` lifts the `costs: money` hold as well (above).
It ships `off`.
Under `merge = human`, with `merge_protected = off`, an HLD's `merge` grant does not cover a protected path: `swarm.sh grants` prints `held: the PR changes <path>, which only the user merges`, and `swarm.sh merge` says it waits on your merge.
With `on`, the grant covers it: `swarm.sh grants` names the HLD, and once the grant passes `swarm.sh merge` prints and logs the same `protected path:` line and merges the PR.
With `code`, the grant covers only the paths `code` lifts, and a PR that also changes another protected path waits on your merge.
The grant reads the paths as written, so a path that differs only in case of letters (`Hooks/x.sh`) passes it, and `swarm.sh merge` then holds the path unless `merge_protected` lifts it (`off` lifts none): `held: <slug> changes <path>, which only the user merges; the user merges it`.
So under `merge = human` a story PR that changes a protected path, in any case of letters, waits on you whatever its HLD grants, unless `merge_protected` lifts that path.
Under `merge = human`, `swarm.sh merge --asked-file` merges one PR that no HLD grant covers, or whose HLD or `grants:` it cannot read, and prints and logs `asked: <slug> has no merge grant it could read under merge = human, lifted on the user's words`.
It still refuses a PR whose head or base it reads as moved off the pin, and of the holds after the grant it goes past only the two below.
`swarm.sh merge` records each hold on the item in review, as `protected: <PR URL> <head> <time> <path>` (or `unreadable: <why>` in place of the path) in its board-state file, and drops it when a later `swarm.sh merge` of that PR finds no protected path.
`status` and `wait --lead` read the record with no gh call.
They leave it out once a `wait --lead` heads pass made after the hold read the PR at another head (`.swarm/lead/held`); with no such pass, as when no `wait --lead` runs, the hold stands.
A held PR's review agent leaves it for your merge.
When you ask the lead to merge one PR, `swarm.sh merge --asked-file` goes past two of these holds for that run, whatever `merge_costs` and `merge_protected` say:

- A story's `costs:`, under either `merge` setting: it prints `asked: <slug> costs money, lifted on the user's words`, for `money` and for any other value but `none`.
- A protected path, under either `merge` setting: it prints `asked: <slug> changes <path>, a protected path, lifted on the user's words`, naming the first one, and drops the item's `protected:` record.

It logs each line as a `merge` line under the item it merges.
For a PR that no story or epic lists (below), the protected-path line names the PR's URL in place of `<slug>` and is logged under it.
The line says `lifted` because a later refusal may still end the run.
It lifts nothing where it cannot tell what it would lift, so these PRs are held as they are without it:

- A board story it cannot read, or a `costs:` it cannot read.
- A file list it cannot read.
- A path held only because swarm-dev's own repository cannot be read from `plugin.json`.

A draft still takes more than one run: the first marks it ready and merges nothing, and a run while the head's checks are pending merges nothing.
In a repo whose workflows run when a PR is marked ready, a second run made before GitHub has registered those runs reads the checks the draft had, so wait for them with `swarm.sh wait-pr` first.

The conductor merges no story PR: the story's review agent does, and the lead may.
Every agent, the conductor included, still starts unable to run `gh pr merge`.
The head a review passed is the `head:` line of the
story's findings file. The review agent runs `swarm.sh review <slug> --head <that SHA> <PR URL>`, then
`swarm.sh merge --head <that SHA> <PR URL>`, which merges by the literal PR number
with `--match-head-commit` (with `--auto` only to enqueue it on a base with a merge queue), waits for CI on the base, and runs `swarm.sh reconcile`.
`review --head` and `merge --head` refuse a head pushed since the review, unless all the push
added is git's own clean merges of the base, or merges of the base that leave the PR's own diff as it was: `review` puts the story in review on that head and
`merge` merges it, with no new review (Held for dropped base lines, below). Reconcile pulls the board the way it does for you, and finishes
the story, closing its builder. Nobody closes the builder before that, because closing
a story that is still `ready` counts a failed build. Each review agent merges as soon as its own
review passes, so on a base with a merge queue the queue tests the PRs together and merges them in
batches. Otherwise each `swarm.sh merge` waits for any other merge into the same repo and base in
this project to finish first. A note in the conductor's inbox says each story PR that merged
(`swarm.sh merge` sends it). After each wait, once it has
read its inbox, the conductor runs `swarm.sh unblock --startable <epic>` (`--backlog` for the backlog conductor) and,
in the same run, starts each story printed as `startable:` that clashes with no running one (§
Building, Pick the wave). `--startable` runs unblock, then prints `startable: <slug>` for every `ready` story in that
scope with no worktree yet, whether or not this unblock readied it. A story that a board PR adds
already `ready` starts the same way. It reads the board as reconcile last left it and never pulls:
pulling is reconcile's job, which `swarm.sh merge` runs. A line ends `(stacked on <parents>)` while
the story's `depends_on` has open stories, and `(its PR <url> was closed unmerged)` when reconcile
last sent it back to ready; the conductor leaves that one for the lead.
A story whose only build is `origin/story/<slug>`, from another machine, is printed `started elsewhere: origin/story/<slug> has no worktree here` in place of `startable:`, and the conductor leaves it for the lead too.
A build cleared on error or given up on stops that: it starts nothing more in
the wave. Once the epic's file is gone (its last story's PR deletes it), `--startable` still runs unblock
but lists nothing. The
conductor skips a story it closed in this wave (it may start it again in a later one), one its give-up rule says not to start again, and one
a `not held:` line left `ready` for the lead. If the last inbox pass before its report reads a note,
it runs `--startable` once more, and if that starts a builder, it goes back to waiting instead of
reporting. It never writes its report while agent work is left: a story of the epic, of a kind an
agent builds, that is ready (to start, building, or with its PR open and not yet in review), blocked
on an agent's work, or in review with one PR and its review agent still to act on it (a story a close
kept, or one its review agent merges next, under `merge = agent` or a `merge` grant, unless it costs
money (with `merge_costs` off) or `swarm.sh merge` has handed it to you or the lead since its last review, as `events.tsv`
records: a hold, an unconfirmed merge, the epic guard), or a
fix-main story it started (the `story` line in `events.tsv` names its pane), which no other conductor
counts. A story reconcile reopened after its PR closed unmerged is the lead's, and a story blocked only on a
reopened one waits on you too.
A story under the lead's hold (`swarm.sh hold --lead`, until `hold --release`) is the lead's too, ready or blocked, and so is a story blocked only on a held ready one.
A story blocked only on
a `kind: lead` story or a hand step, blocked by hand with no `depends_on`, blocked only on stories that
wait on you that way, or in a `depends_on` cycle, waits on you: it holds nothing up, and the report lists it under
Waits on the user. Neither does a story the brief has the conductor list for the lead: a build that
died, a `not held:` line, a PR closed unmerged, or a story in review with several PRs, kept or not. The note after the last such story's merge or handover ends `finish: epic <epic> has no agent
work left` (§ Merging); the conductor then closes each idle `review-<slug>` of its own still open,
with `swarm.sh close review-<slug>`, and writes its report. A working one is still handing its PR on,
so it is left for reconcile or `tidy` to close. With no such note it judges by the same rule.
A report written while a review agent still owned a PR would leave that PR's escalations with nobody,
since `next` collects a conductor on its report alone. Under `merge = agent` it also stops when CI
on the base timed out, or is red with no `fix-main:` line, saying so in its report.
It also stops when what is left needs the lead: a story only the lead can finish. If
CI on the base goes red, `swarm.sh merge` prints `fix-main:` and writes the fix-main story (below),
which `next` names to the lead first; the lead's note asks the conductor to start its builder at
once, ahead of every other story and whatever its scope, under either merge setting. `watch` says no
fix-main PR opened, so the conductor starts that PR's review agent once the builder replies with its
URL. A merge that `swarm.sh merge` refused or could not confirm, other than `held:`, a `base merged:`
line or a moved base (below), ends the review agent with the line in its reply and in a stop note to
its conductor, which nudges the builder on a dequeue and takes the rest to the lead.
It sends the lead a to-lead note at once, and names the merge in its report too, for a second refusal that ends `run merge --head <head> <PR URL> again`, an unconfirmed merge, and a base red or timed out after the merge.
The lead merges
with `swarm.sh merge`: a one-off story with `merge = agent`. Under `merge = human` it merges a story
PR or board PR only when the agreed HLD over it lists `merge` in its `grants:` (the HLD
`swarm.sh grants <PR URL>` prints). It reads that grant once the PR's head is green. With the grant,
the `costs:` hold of `merge = agent` applies too, whatever `merge_costs` says, so a `costs: money` story's PR, and a board PR that changes a
`costs:` line, still wait for you; the protected-path hold is `merge = agent`'s alone, since under
`merge = human` the grant lookup already refuses a PR that touches one of those paths, the names as written. Without it, `merge` refuses with
`<PR URL> waits on the user's merge (merge = human, and no HLD grants merge for it)`. When a board
story, the PR's files, or its head or base cannot be read, so the HLD over it is unknown, it refuses with
`cannot tell which HLD <PR URL> is under, so it waits on the user's merge`. `merge` reads the grant,
and the PR's files, at the head and base branch it pinned. When the PR's head has moved off it,
`merge` refuses with `the head of <PR URL> is <sha>, not <pinned sha>, so no grant covers it: review
the new head`, and when the PR has been retargeted, with `the base of <PR URL> is <branch>, not
<pinned branch>, so no grant covers it: review it against <branch>`. GitHub lists 300 files at most
at a given head, so a PR that changes more gets `cannot tell which HLD`. When the HLD's `grants:`
holds a value swarm.sh does not know, or is not a one-line `[..]` list, it prints the line naming the
HLD's file and line, then refuses with
`the grants: of <HLD file> cannot be read, so <PR URL> waits on the user's merge`. Under `merge = human`,
`--release` merges only when the release is covered: at least one story file was deleted by the
base's own commits since origin's tag `v<base version>` (a merge commit's deletions count against
its first parent), and every such story, read as it was just before the commit that deleted it,
falls under an agreed HLD that lists `release`. It reads the board from the base on origin, since
your checkout may not have pulled. The story's epics are read as they were then, except that the
base's copy wins where it still has one. Its HLD comes from the base alone, so deleting an HLD, or
taking a grant off one, stops it counting once that change is on the base. A
story the base's board still holds, marked `done` in your board state because its PR left the file
in place, must fall under such
an HLD too when a PR from its `story/<slug>` branch merged since the tag, and then counts as a story
merged, or when gh cannot list those PRs or gives no answer within 30 seconds, and then does not. Otherwise it refuses with `<PR URL> waits on
the user's merge (merge = human, and story <slug>, merged since v<version>, is under no agreed HLD
that grants release)`, naming the
first story it found uncovered. A board outside the project's repo never covers a release. A
covered release still goes through the docs check below.

`swarm.sh merge [--board|--lead|--release [--upgrade]] [--head <sha>] <PR URL>` merges one PR. It refuses, merging nothing,
unless the PR is open, its head is `<sha>` when `--head` names one (or adds to `<sha>` only git's own
clean merges of the base, Held for dropped base lines), and a story or epic in `review`
lists the URL on its `prs:` line. With `--board`, for a board-only PR, the PR must be in the
board's own repo (its origin) and every path it changes, a renamed file's old path too, must be
under the board instead. Under either merge mode, it also refuses a story PR or a `--board` PR that
sets an epic `active` with no ticket, as `board-pr open` does (§ The lead), or before the base allows
its stage ([§ Writing an epic](reference-planning.md#writing-an-epic), Staged epics). Once the head is green,
it reads each epic and HLD through gh at the PR's base branch and head SHA; for a story PR it first
lists the PR's files at that head. A renamed epic is read at its old path on the base (GitHub's
`previous_filename`), as `board-pr open` reads it: its `agreed:` is compared under any heading, its `active` carries over only while the heading is the same. An `agreed:` date that an epic the PR removes or renames away had on the base is no ticket for any epic the PR sets `active`, including one GitHub lists as added, and the refusal names the deleted epic. § The lead says what to do when two epics were agreed the same day. The epic guard's list of the PR's files is read once per merge, within `BASE_MOVED_WAIT`, and read again only after a transient gh error, as the pinned list is. Any read error refuses, as does a 404 at the head on a file the PR
does not remove or rename away. For a story PR each of those reads, the file list included, stops after
60 seconds (`BASE_MOVED_WAIT`) and refuses the same way. For a `--board` PR the epic and HLD reads and the
epic guard's file list stop there; the path list `--board` checks first has no limit. A read cut off that
way is a passing error, which the next `swarm.sh merge` reads past. The refusal starts `--board:` or `--lead:` only on that route. A story
PR is not checked when the board is not in the project's repo. Nor is one whose story names another
repo (`repo:`) and whose PR is outside the board's repo, since its `epics/` files are that repo's own;
when gh cannot name the board's repo, merge refuses, says why, and you run it again; when the project
has no origin remote, it says to add one, or to merge the PR by hand, since running it again fails the
same way. Under
`merge = human`, a story PR whose files cannot be read at the head waits on your merge. With
`--release`, for a release PR, the PR must be in the project's own
repo and go into its base, and it may change only `"version"` in `.claude-plugin/plugin.json`, since
hooks, MCP servers and command paths there run code. The new version must be MAJOR.MINOR.PATCH and
greater than the base's. When `bin/`, `commands/` or `hooks/` changed between the tag
`v<base version>` and the base but README.md, AGENTS.md and `docs/` did not, it refuses and names
the changed paths, unless the PR body has a `Docs: none — <reason>` line. That line may be a `- `
or `* ` list item and may use `-` or `--` for the dash. The reason must be longer than one byte, so one
ASCII letter is too short and one accented letter such as `é` is enough,
and a placeholder such as `<reason>` does not count, nor does a line inside a ```` ``` ```` fence or
a `>` quote. A change to `commands/*.md` is the text a user reads, so it covers itself when nothing
else in the code changed; next to a `bin/` or `hooks/` change it does not.
In swarm-dev's own repo, `cmd/`, `internal/` (Go test files included) and `go.mod` count as code too, and when the plugin's `plugin.json` names no GitHub repository they count in every repo.
The swarm binary runs every `--release` check on this page: the base and version check, [the retro gate](#the-retro-gate), the grant, this docs check, the read of origin's tag and the base-move check below.
When the binary is missing or crashes, merge refuses with `--release: the swarm binary exited <n>`, and [Cutting a release by hand](lead-by-hand.md#cutting-a-release-by-hand) has the steps to ship the PR yourself.
A release freeze holds every merge but the release while the lead cuts it.
The lead freezes by writing `.swarm/release-freeze` with one line, `<version> <time>`, and lifts the freeze by deleting the file.
While the file is there, every `swarm.sh merge` but `--release` refuses before it claims the PR, reads GitHub or enqueues anything.
Story, `--lead`, `--board` and fix-main merges all refuse with `held: release freeze for v<version> since <time>; rerun this merge after the lead lifts it` and exit 1.
A file whose first line is not those two words holds too, and the refusal says `held: release freeze file .swarm/release-freeze cannot be read; rerun this merge after the lead lifts it`.
A review agent stops on that line as on any `held:` refusal, its passed head recorded, and the conductor or the lead runs `swarm.sh merge --head <passed head> <PR URL>` once the file is gone.
In a session that the lead file marks superseded, `swarm.sh merge` refuses with `superseded: another lead took over at <time>, exit: end this session` on every route, before it claims the PR or reads GitHub ([the lead](reference-lead.md#the-lead)).
A lead file it cannot read gives one `warning:` line on stderr, and the merge goes on.
The board's own paths
(`stories/`, `epics/`, `hld/`, `Board.base`, `.obsidian/` and the retro files `retros/*.md`) are not
docs, even when the board is `docs/`; the rest of `docs/` is. It compares against origin's tag by its
SHA and never fetches over your local tag. It refuses when origin has no
such tag or the tag is not on the base. No story or epic need list it. These checks all read one
commit of the base: `--release` fetches the base from origin first and remembers what it got. Right
before `gh pr merge` it fetches the base again. If the base moved, it prints `origin/<base> moved
from <old> to <new> since the release check, so it runs again`, runs every `--release` check again
on the new base, and refuses if one fails. A story that landed in between under no HLD granting
`release` is refused like any other.
Each fetch, and the `git ls-remote` that follows a failed one, may take 60 seconds (the binary's `RefReadWait`).
A fetch that runs out refuses the release as a failed one does, so a hung origin cannot hold it.
With `--lead`, for a PR you opened that no story or epic lists, such as a config change or your own doc fix, `swarm.sh merge` takes the PR as yours.
It runs only under `merge = agent`.
Under `merge = human` it refuses, since no HLD's grant covers a PR outside every story, and you merge it.
A PR that a story or epic lists on its `prs:` line is refused: merge that one without `--lead`.
That holds for a `prs:` line that names the PR under the repo's old owner too.
So is a PR on a `story/<slug>` branch, which is a builder's: run `swarm.sh review <slug> <PR URL>` first.
Inside herdr it runs only from your own pane, never a conductor's or a review agent's.
It prints `lead PR: no story or epic lists <PR URL>, so it merges as the lead's own` and logs it as a `merge` line under the URL.
Then it holds the PR for a protected path (under `merge_protected`), for an epic set `active` with no ticket, and for dropped base lines, as it holds a story PR.
It records these holds nowhere on the board, since no item is in review.
It holds a PR that changes a `costs:` line, as it holds a `--board` PR.
On the direct path it refuses a PR whose base has code the head lacks (`--lead: <base> has <n> commits <sha> lacks, ...`): merge the base in, push, and run it again once the new head is green.
It waits for CI on its own merge commit and runs no reconcile.
The head must be green: at least one check run, every run
completed as success, skipped or neutral, and every commit status a success.
Merge also checks the PR's expected workflows, as `swarm.sh wait-pr` does (§ Commands): each workflow that a `pull_request` into the base runs with the PR's files needs a `pull_request` run on the head that finished green.
An expected workflow with no run on the head yet counts as pending, so a head with one fast green check is refused as not green, naming the workflow: `the head <sha> is not green: <path> (no run on <sha>)`.
A workflow whose triggers cannot be read is not waited on, and merge prints wait-pr's `not waited on: <path> (triggers not read: <why>)` line for it.
A workflow that runs when a PR opens but not on a push (its `types` skip `synchronize`) is not waited on either.
When it has no run on the head, merge prints wait-pr's `not run on <sha7>: <path> (its types skip synchronize)` line for it.
The CI gate keeps each workflow listing and workflow file it reads at a full 40-hex commit on disk, since a commit's files never change, and later reads of them in the project make no GitHub call.
So those reads drop out of `.swarm/gh-calls.tsv`, and the cache adds no read of its own.
Its folder is `.swarm/workflow-cache`, or the one `SWARM_WORKFLOW_CACHE` names; set empty, the cache is off, as every test sets it.
A symlink, or a folder at any mode but 0700, turns it off too.
A listing keeps only each entry's type, name and path.
An entry goes once it is 7 days old, and the folder keeps at most 2,000.
Merge reads the head's check runs, commit statuses and workflow runs in one GraphQL query, as wait-pr's polls do ([§ Commands](#commands)).
It spends 1 point of GitHub's GraphQL budget as a rule, in place of 3 REST calls.
The expected workflows' files are still read by REST, and the reply's budget goes to `.swarm/gh-rate` ([§ The lead](reference-lead.md#the-lead)).
When that query fails or takes over 120 seconds (`MERGE_GRAPHQL_SECONDS`), or the GraphQL budget is under 2% of its limit, merge reads the head by REST as before.
With `gh_api` at `auto`, the default, or `rest`, it can read by REST first ([§ Settings](reference-models.md#settings)).
It says so on stderr, as wait-pr does: `swarm: merge: the GraphQL read of <owner/repo> failed (<why>), so polls read it by REST until one succeeds`.
When the read of the head's CI fails on the network, merge reads it again: 3 tries in all, about 2 and then 5 seconds apart.
A failure on the network is a gh error with no HTTP status: a timeout, a reset or refused connection, an EOF, or a TLS or DNS error.
When the last try fails too, merge refuses with `cannot tell whether the head <sha> is green: the read failed on the network after 3 tries: <gh's error>; run swarm.sh merge again`, and never calls the head red.
An HTTP error, such as a 404, a 422 or a 403 rate limit, is read once and refused as before.
The dropped-lines check's reads of the PR's commits (below) are tried again the same way, every try inside their 60 seconds.
After their last try, the hold's `<why>` says the read failed on the network after 3 tries.
The read of the repo's merge methods (below) is tried again the same way, and after its last try merge refuses with `gh cannot read <owner/repo>'s merge methods: the read failed on the network after 3 tries: <gh's error>; run swarm.sh merge again`.
`review-agent --recheck` and the lead's queue (`wait --lead`) read a head the same way: the recheck refuses it as CI not finished, and the lead's queue does not count it green.
The swarm's procedure (`commands/swarm.md`) still runs wait-pr before each merge. Merge reads every page,
and any gh error or answer it cannot read is a refusal. It merges with the repo's method (squash
when allowed, else a merge commit, else rebase) and `--match-head-commit`, so a head that moved
after the check stops the merge. It never passes `--auto`, except to join a merge queue (below). It passes `--admin` only with `merge_admin = on`, and only after `ci_gate admin` passes (§ Settings).
When GitHub refuses the merge for a required review (gh's output says `REVIEW_REQUIRED` or gives its `--admin` hint, and the PR's `reviewDecision` reads `REVIEW_REQUIRED`), `merge` holds the PR for you with `held: <PR URL> (the repo requires an approving review); the user merges it` and `hold=review`, and never tries again with `--admin`.
It records the hold on the item in review, as a protected-path hold is: `protected: <PR URL> <head> <time> the repo requires an approving review`.
So `status` lists the PR as `awaiting your merge (review required)`, and `wait --lead` prints its `merge:` line once, under either `merge` setting ([reference-lead.md § The lead](reference-lead.md#the-lead)).
`merge_protected` never lifts this hold, and a push makes the record stale until a `swarm.sh merge` holds the PR at its new head.

**A merge the user asks for.** `swarm.sh merge --asked-file <file> [--head <sha>] <PR URL>` merges a PR the user named, and logs the words they asked with.
The lead writes those words to `<file>` with its Write tool, and `-` reads them from stdin.
They never go on the command line, where the shell would run a backtick or a `$( )` in them.
Merge turns each tab and newline in them, and each ` ~~ `, into a space, and trims the ends.
Each `merge` line the run writes to `events.tsv` then holds them in its `asked=` field ([the log](reference-logs.md)).
Merge refuses these before it claims the PR or reads GitHub:

- `--asked-file` with a route flag: `--asked-file does not go with <flag>`, for `--board`, `--lead` and `--release`.
- An empty path: `--asked-file takes a file, or - for stdin`.
- A file it cannot read: `--asked-file: cannot read <file>: <why>`.
- A file with no words in it: `--asked-file: <file> holds no words once tabs, newlines and the field separator are taken out`.
- A conductor's pane, which may run a plain merge under `merge = agent`: `pane <id> is a conductor's, and --asked-file merges only from the lead's own pane`.
- A review agent's pane, for its own story's PR too: `review-<slug> merges only story <slug>'s PR, never with --asked-file`.
- Any other pane this project started, as for a plain merge.

Every refusal and hold of a plain merge still stands, unless a line in this section says `--asked-file` goes past it.

A version bump merges only with `swarm.sh merge --release`, so once the head's checks are green merge also refuses these:

- A PR that changes, renames or removes `.claude-plugin/plugin.json`, in any case of letters: `--asked-file: <PR URL> changes .claude-plugin/plugin.json; a version bump merges with swarm.sh merge --release`.
- A PR whose files it cannot read: `--asked-file: cannot tell whether <PR URL> changes .claude-plugin/plugin.json (its files at <sha> could not be read: <why>); a version bump merges with swarm.sh merge --release`.

A PR that no story or epic lists merges on the user's words too, though no review agent has read it.
Merge prints `asked: no story or epic lists <PR URL>, lifted on the user's words`, logs that line under the URL, and then checks the PR as it checks a story PR.
Under `merge = human` it also prints and logs `asked: <PR URL> has no merge grant it could read under merge = human, lifted on the user's words`.
It must be able to read the whole board to know that nothing lists the PR, so it refuses these first:

- A board it cannot read in full: `--asked-file: cannot read <path>, so whether a story or epic lists <PR URL> is unknown`.
- An item that lists the same PR number under another owner, when gh cannot say which repo that is: `--asked-file: cannot read <path> (gh cannot say which repo <owner/repo> is now), so whether a story or epic lists <PR URL> is unknown`.
- A PR that a story or epic lists while it is not in review: `<slug> is <status>, not review`.
- A PR listed in a form a plain merge does not match, such as `[<PR URL>]`, upper case or the repo's old owner: `--asked-file: story <slug> lists <PR URL> on its prs: line, so it does not merge as unlisted` (`epic <slug>` for an epic).
- A PR on a builder's branch: `--asked-file: <PR URL> is on story/<slug>, a builder's branch: run swarm.sh review <slug> <PR URL> first`.
- A PR whose branch gh did not give: `--asked-file: gh named no head branch for <PR URL>, so whether it is a builder's is unknown`.

Once the PR has merged, merge waits for CI on the merge commit.
It runs no reconcile, since the PR has no item on the board.

Every `--asked-file` run also reads the PR's diff, for a listed PR too.
A diff that changes a `costs:` line is held as a `--board` PR's is, and one that gh cannot read is refused: `--asked-file: gh cannot read the diff of <PR URL>, so whether it changes a costs: line is unknown`.
The check passes over one change: when a story lists the PR, the deletion of that story's own file, which its builder is told to make when the board is in the PR's repo.
A change to a `costs:` line in any other file still holds the PR, and so does an edit of the story's own `costs:` line.

**A red base.** A story PR does not merge while its base is red, unless it is the fix.
Right before the merge or the enqueue, under merge's lock, `merge` reads the base's head and that head's CI with `ci_gate base`, the rule `wait --lead`'s heads pass reads a base by.
It reads them after every wait, for the lock or for CI on a head the base was merged into (below), so a base that went red meanwhile stops the merge.
Only the checks the base requires count, as its rulesets and classic branch protection list them, since `swarm.sh _fix-main` writes a fix-main story only for a red one of those ([reference-lead.md § The lead](reference-lead.md#the-lead)).
A head red only on checks the base does not require merges as before, since no fix-main story would turn it green.
When the base requires no checks, every check run and commit status on the head counts.
A failed or cancelled check that a newer run of the same workflow file replaced does not count, whatever event started either run ([§ Commands](#commands) gives the rest of the rule).
The check run of a Dependabot update (GitHub's own workflow at `dynamic/dependabot/dependabot-updates`) does not count either, as it says only whether Dependabot could make its PR.
It counts when the base requires it, or when `merge` cannot read which workflow it is from or what the base requires.
The wait for CI on a merge commit, and the read that clears a red main, judge by the same rule.
A scheduled workflow's run counts as a push run does, since GitHub puts its checks on the commit it ran on.
A red head refuses with `<base> is red at <sha7>: <red required checks>; nothing but a fix-main story's PR merges into <base> until CI there is green; run swarm.sh merge again then`.
An open fix-main story refuses too, whatever the head reads: one on the board for a red of the same repo and base that no `main-green` has cleared.
Its line is `fix-main-<sha7> is open, as <base> of <owner/repo> went red: nothing but a fix-main story's PR merges into <base> until that fix lands and CI there is green; run swarm.sh merge again then`.
A head that is pending, or has no check run or status yet, merges as before.
Once the base takes merges again, `swarm.sh watch` says so with a `base-green:` line that lists the reviewed PRs refused this way ([reference-building.md § Building](reference-building.md#building)).
A read that fails refuses with `cannot tell whether <base> is green at <sha7>: <why>; run swarm.sh merge again`.
When the head's commit itself cannot be read, the line is `cannot tell whether <base> is green: its head cannot be read: <why>; run swarm.sh merge again`.
When the head is red and the checks the base requires cannot be read, the `<why>` names the red checks and that read's error.
A read that fails on the network is tried again first, as the PR's head is.
An `events.tsv` that is there but cannot be read refuses with `cannot tell whether a fix-main story is open for <base>: <path> cannot be read; run swarm.sh merge again once it can`.
A fix-main story's own PR merges over the red, since it is the fix: its slug is `fix-main-<sha7>`, and `events.tsv` has a `main-red` for the same repo and base at a commit that starts with `<sha7>`.
`--board`, `--lead` and `--release` are not refused.
A board PR changes only the board, a lead PR may be the fix itself, and a release changes only `.claude-plugin/plugin.json` under its own checks (§ Releases).

**Unlisted test files.** In swarm-dev's own repo, `merge` refuses the PR of a `port: true` story that changes a `tests/` file its touches do not list on the base.
[The retro gate](#the-retro-gate) would refuse the next patch over that PR, and once the PR has merged its story file is gone, so no touches line is left to mend.
A PR that merged that way needs a `Patch-touches` line, as that section says.
The refusal comes before the PR is merged or enqueued, and it names every such file: `#<n> changes tests/<a>, tests/<b>, not in <board>/stories/<slug>.md's touches on <base>, so merge --release would refuse the next patch: add each to the story's touches in a board PR, merge <base> into the PR's branch, and run swarm.sh merge again`.
Both checks run the same rule, so they name the same files.
This one reads the base as it is now: if another PR lands the same change to a file first, run the merge again and it passes.
A `fix: true` story, a change only under `tests/` and the board, a fix-main build and a `--board`, `--lead` or `--release` PR are not checked, and neither is a PR in any other repo.
When the diff or the touches cannot be read, or the PR conflicts with the base in a file merge does not resolve itself, it warns `warning: merge: cannot tell whether the story's touches list each tests/ file <PR URL> changes (<why>); merge --release checks it again` on stderr, and merges.

**A draft PR.** A story PR opens as a draft, and its review's pass marks it ready for review ([reference-building.md § Building](reference-building.md#building)).
Once every check above has passed, `merge` runs `swarm.sh _pr-ready --merge <head> <PR URL>`, which marks an open draft ready for review, since `gh pr merge` refuses a draft.
It prints nothing for a PR that is not a draft, and merge goes on.
A draft whose head is no longer the head merge checked is not marked, since nobody reviewed the push: merge refuses with `not marked ready: <PR URL> is left a draft, as its head is <sha7>, not <sha7>, the head merge checked: review the new head`.
A draft it marks is never merged in the same run: a workflow that runs when a PR is marked ready may start again on the head after merge checked its CI.
So merge then refuses with `marked ready for review: <PR URL> was a draft, which gh pr merge refuses, and a workflow that runs when a PR is marked ready may start again on <sha7>: run swarm.sh merge again once swarm.sh wait-pr --head <sha> <PR URL> exits 0`.
The next run finds the PR ready and merges it as usual.
When `gh pr ready` fails on a draft, merge refuses with `<PR URL> is a draft, which gh pr merge refuses, and gh pr ready failed: <gh's error>`.
When the PR cannot be read, the step warns on stderr and merge goes on once the read of its review threads below finds none open, since GitHub refuses to merge a draft whatever the step read.
Before it marks or leaves an open PR, the step reads its review threads again, so merge itself holds a PR on a bot's thread opened after the review passed, before GitHub refuses it with a message that names no thread.
While a bot's thread is open, merge refuses with `held: open review-bot thread: <path>:<line>: <first line>; the review agent sends it to the builder as a round, then merges the new head`.
When the threads cannot be read, it refuses with `held: the review threads of <PR URL> cannot be read, so whether a review bot's thread is open is unknown: <why>; run swarm.sh merge again`.
A thread a person opened holds nothing.

**The rate limited line.** `gh pr merge`, `gh pr ready`, the review threads and the merge queue have no REST form, so `merge` cannot go on once GitHub's GraphQL budget is spent.
A wait inside the run would miss a push, a release freeze or a new lead, so `merge` ends at once, with the refusal and exit code it gives for that read, then a last line on stderr: `rate limited: GitHub's GraphQL budget resets at <time>; run swarm.sh wait-github in the background, then run this command again`.
Run [`swarm.sh wait-github`](#commands), then the same merge again: it makes every check afresh, the PR's head included.
`_review-threads`, `_pr-ready` and `review` end the same way.
The line comes only when the command fails after GraphQL refused one of its gh calls for a spent budget, and the reset is still ahead.
A secondary limit, a spent REST budget and a read that goes on by REST print no such line.
`wait --lead` finds the same reset when a read of review threads is refused, and goes on with a `not checked:` line in place of this one ([reference-lead.md](reference-lead.md#the-lead)).
The time is kept in `.swarm/gh-graphql-spent`, in epoch seconds.
The command first writes 5 minutes from now there, with no gh call.
Then it asks GraphQL for its `rateLimit`, up to 3 times, and takes the reset of the first answer with 0 points left.
It does not ask `gh api rate_limit`: GitHub keeps two GraphQL counters for a login, and that read can show room in one while the other refuses every call.
With no such answer, or a reset over 61 minutes ahead, the 5 minutes stand.
A time still ahead is never moved earlier, and one over 61 minutes ahead counts as none.
The wait in the merge queue (below) is apart from this: the PR stays queued there, and `merge` waits itself.

**Held for dropped base lines.** A builder that merges the base into its branch and resolves a
conflict can drop a line the base had, and neither CI nor the review may notice
([#693](https://github.com/redscaresu/swarm-dev/issues/693)). Under either merge mode, `merge` checks a
story PR or a `--board` PR at the head it pinned, after the epic guard and before the HLD grant. It
first lists the PR's commits through gh, every page, within 60 seconds (`BASE_MOVED_WAIT`).
It reads the list from gh's stdout alone, so a hint line gh prints on stderr beside it is no part of the list, and a failed read still names gh's own error.
When the
list holds that head and none of them is a merge commit, there is nothing to check. A list that lacks
the head belongs to another head or is stale. When the PR now has another head, `merge` goes on, and
its pinned `gh pr merge` refuses that head; otherwise the PR is held, unchecked. When the list holds a merge commit,
`merge` runs `swarm.sh dropped-lines` on that head (§ Commands). A line both sides added is expected
once when the merge base's file has no copy of it, as when one change reaches the base by a squash
merge and the branch by its own commit. The merge then owes as many copies as the side with more of
them, so a resolution that keeps one copy has dropped nothing. If the merge base's file already has
the line, each side's new copy is still owed, since two new copies of a `}` or a `fi` can be two
separate additions.
A stacked build's merge of the base can hold one addition on both sides: the build's side has the parent's commit that added the copy, and the base side has the parent's squash, which the merge base of the two sides lacks.
Such a copy is owed once, however many of the parent's commits the build merged, when the squash made the same change to the file as one of those commits, with the same 3 lines of context.
A copy the parent's branch moved before its squash, or that either side moved since, is still owed by each side, and so is one whose 3 lines of context the file holds twice.
The merge still owes at least as many copies as either side holds.
Counting these copies twice held [#1276](https://github.com/ashourixyz/swarm-dev/pull/1276) on 2026-12-06 on `else`, `fi`, `done` and `}` in one shell file, though its head had as many copies of each as the base.
A line the base itself no longer has does not count: when the base's file has
no copy of it at the base's tip, or at the PR's merge base with the base, the line is not printed.
A file the base has deleted since the merge counts no line either: when the base's tip has no such file under any name git finds, no line of it is printed.
On 2026-12-06 counting such lines held [#1272](https://github.com/ashourixyz/swarm-dev/pull/1272) and [#1274](https://github.com/ashourixyz/swarm-dev/pull/1274) on a story file main had deleted.
A rename past what git detects looks the same, so the renamed file's lines are not checked.
When the head has no such file, the PR deleted it, and only the base's own changes to it can be lost.
A line prints only for the copies the base side holds beyond the merge base of the merge's two parents, so only a line the base added or changed since then.
A deleted file the base has not changed since then prints nothing.
Before this, a merge that deleted a file the base had changed printed every line of it, such as all 289 lines of the Python dropped-lines helper on [#1229](https://github.com/ashourixyz/swarm-dev/pull/1229).
A stacked build keeps its parent's merges in its history after the parent's squash
merge lands on the base, so a line one of those merges dropped on purpose stops counting once the
squash has taken it off the base.
Once the parent's PR has merged, the build's own merge of the parent's branch is checked against
that PR's squash commit on the base, the way a merge of the base is checked against the base.
The base squash-merges, so the parent's own commits never reach it, and its squash commit stands for them.
A line the merge dropped counts when the squash commit's file has it, or the file of a base commit the build's side already holds, and prints while the base still has it.
A line the parent added counts from the build's first merge of the base after the parent's squash: before that, the PR's merge base with the base has no copy of it, so the PR's merge cannot delete it.
The build's side of that merge can hold commits of the base that the parent's branch lacks: it started on another parent's branch, cut from a newer base, or it merged the base itself.
Such a merge is checked whether git made it or the builder resolved it by hand.
The build's side of a conflict in it is read too, since it can hold the base's lines.
When the build's own commits added copies of a line dropped there, a count cannot tell whose copy went, and the merge is unchecked.
Before this check, a merge resolved by hand whose build side held newer base commits could not be checked even after the parent merged, as with fetch-ensure's merge of fetch-download on [#1126](https://github.com/redscaresu/swarm-dev/pull/1126).
`dropped-lines` asks gh which PRs hold the merge's second parent.
It takes the merge commit (`merge_commit_sha`) of each one that has merged, with that commit on the base, as a squash.
Stacked PRs share commits, so gh can list more than one, and a line counts when any of those squashes has it.
gh lists no PR at all for a commit that was force-pushed off its PR, so after a parent's branch is rewritten, no merged PR stands for a merge the build made of it before.
`dropped-lines` then reads the PR's own body for the PRs it is stacked on (its `Merge after` line).
One of them stands for the merge when it has merged, its squash commit is on the base, and that squash holds every file the merge brought in exactly as the merge's second parent has it.
The files the merge brought in are those its second parent changed since the merge base of the merge's two parents.
The merge is then checked against that squash, the way a merge whose parent gh lists is checked.
Otherwise the merge stays unchecked, and the stop names its second parent, the PRs gh lists for it, and why each stacked PR does not stand for it, such as `<url>'s squash <sha7> does not hold <file> as the merge brought it in`.
When one stands, a later merge of the base counts a copy that the build's side holds through that merge and the base side through that squash as one addition, as it does for a parent that gh lists.
Until the parent's PR merges, the merge cannot be checked.
While every PR the `Merge after` line names is still open, the stop starts with `stacked parent open: `, and the check still exits 2, so `merge` holds the PR as unchecked.
On that prefix the review agent waits: it runs the check no second time, nudges no builder, and stops the round with `held: <slug> waits for <parents> to merge`, which its conductor acts on as on a story `swarm.sh review` holds for its parents ([Review before closing](reference-review-before-closing.md)).
A stop for any other reason has no prefix: a stacked PR closed unmerged, a squash that is not on the base, or a body with no `Merge after` line.
The check
used to refuse such a merge even after the parent merged, which stopped the review of four story PRs
that had merged their parent's branch while stacked
([#879](https://github.com/redscaresu/swarm-dev/pull/879),
[#909](https://github.com/redscaresu/swarm-dev/pull/909),
[#956](https://github.com/redscaresu/swarm-dev/pull/956) and
[#905](https://github.com/redscaresu/swarm-dev/pull/905)); each time, the lead had the builder
rebuild the branch as one commit on the base.
A story PR deletes its own story file, so on a story PR no line of that file counts when the PR's head deletes it.
A line the base added to the file after the branch was cut, such as a board PR setting a field, goes with the file and is no drop.
Counting such a line held 3 of the 8 v0.31.2 story PRs ([#1003](https://github.com/redscaresu/swarm-dev/pull/1003), [#1006](https://github.com/redscaresu/swarm-dev/pull/1006) and [#1008](https://github.com/redscaresu/swarm-dev/pull/1008)), and each was cleared by a commit that put the file back.
The story's own file still counts when the head keeps it, and so does every other story's file that no commit of the PR's own deleted.
A `--board` PR, or one an epic lists, counts every file.
A line the PR's own merge drops while the base still has it still
prints. A line the PR's head still holds does not count, so a commit that puts a dropped line back
clears the hold on the next `swarm.sh merge`. After reading every merge, the check counts the line's
copies in the head's file. The head must hold at least the copies the merge kept plus the ones it
dropped. It must also hold at least as many as the base's file has at the PR's merge base with the
base, less any the PR's own commits had removed before the merge. The first number catches a drop
that the PR's own copies would hide: when the PR added a `}` of its own and its merge dropped the
base's `}`, the head has as many as the base, but one fewer than the merge kept and dropped together.
The second catches a copy the base added after the merge standing in for the dropped one. The head
owes the larger of the two. Adding them would ask a stacked build's head twice for its parent's own
copies, which reach the base through the parent's squash merge. The line prints once for each copy
the head is short, so a head that put back one of two dropped copies still prints the other. The
check counts copies and cannot tell one from another. A copy the PR adds after the merge for a reason
of its own counts as put back. So does a copy the base adds after the merge, when the PR holds a copy
the base does not. A line the head extends does not count either. When a line in the head's file is
the dropped line with words of its own added, or with only its spacing changed, the dropped line is not
printed. That covers a PR that adds a section to a table row the base also changed. The head line must
hold every word of the dropped line in the same order, and the dropped line's words must be more than
half of its own. So a longer line that only happens to hold those words, such as `[ -n "$x" ] || exit 1`
for a dropped `exit 1`, does not clear it. Only a line the head added can stand in: a copy beyond the
most the base's file holds at its tip or at the PR's merge base with it, whose text is not itself one of
the dropped lines. A base line the resolution kept never clears another, and when either of those
commits has no such file under any name git finds, no line stands in. Each head line stands in for one
dropped line, so two base lines joined into one still print one. A dropped line of fewer than three
words, such as `}` or `exit 1`, never clears this way, since many lines a PR writes contain one. A line
with a word changed, taken out or moved still prints.
A file the head holds exactly as the base does, at the base's tip or at the PR's merge base with the base, counts no line.
The PR's diff leaves that file as the base has it, so nothing in it can be dropped, however many copies the PR's side held at a merge.
On 2026-12-06 counting such a file held [#1279](https://github.com/ashourixyz/swarm-dev/pull/1279) on 5 lines: one merge on the PR's side left a second copy of a block, a later merge took that copy out, and the check read both copies as owed.
A line the PR's own commits edited does not count either.
The check reads the PR's own commits, never its merges of the base.
When one of them changed a line of the file, and the head's file holds the dropped line with that same edit made at the same place, the dropped line is not printed.
That covers a PR that rewords a line the base also got through a squash of the same change ([#1169](https://github.com/redscaresu/swarm-dev/pull/1169)).
It also covers both sides adding a word to the same list line ([#1042](https://github.com/redscaresu/swarm-dev/pull/1042)).
The dropped line must start and end the way the edited line did around the part the edit changed.
When the PR edited the dropped line itself, the merge base of the merge's two parents must have no copy of it, since the count above already lets the PR remove a copy that merge base has.
Edits of the dropped line clear no more copies of it than the PR's side of the merge holds fewer than the base's side, so a copy an earlier merge put back is one no edit clears.
When the PR edited another line, the base's change must have turned that line into the dropped line: of the lines removed by the hunk that added the dropped line, the edited line is the one most like it.
The PR and the base must also have edited the same copy of that line: the copies each side edited are together more than the merge base's copies, counting only copies a hunk paired with an added line, not those it deleted.
That difference is also the most dropped lines that edits of that line can clear this way.
In either case the edit must come from a commit the PR's side of the merge holds, not one made after the merge.
That side must also still hold the PR's new version of the line, so no later commit of the PR's own undid the edit before the merge, in one step or several.
That new version clears no more dropped lines than the copies of it the PR's side holds beyond the merge base.
In a hunk that changes several lines, each added line counts as an edit of the removed line most like it.
Each copy of a line the PR's commits edited clears one dropped line, however many lines the edit made of it, and an edit that a later commit of the PR's own undid clears none, whether it removed the edit's new line (reverting it, editing it again or deleting it) or added the old line back.
A commit that only moves the edit's new line, in one hunk that only removes it and another that only adds it back, leaves the edit standing, so it still clears its line.
An earlier merge of the PR's that undid an edit counts as such a commit, though a merge's own changes are never an edit that clears a line.
A dropped line that clears by extending itself with one of those edits made in it, or a longer line that extends that, uses up that edit too.
A resolution that kept the PR's line and lost the base's edit still prints.
So does a line that only a merge changed, which no commit of the PR's own touched, as all eight of [#1068](https://github.com/redscaresu/swarm-dev/pull/1068)'s were.
The same limits apply as for an extended line: a line of fewer than three words never clears, and each head line the PR added stands in for one dropped line.
A line that a commit of the PR's own removed does not count either, for the copies that commit removed.
The commit must be an ordinary one, not a merge, and its parent must hold at least as many copies of the line as the base side of the merge that dropped it.
So a copy the base added that the PR's side never held still prints, unless it sits inside code the PR's own commit deleted (below).
That covers a stacked build whose own commit deleted or rewrote its parent's lines before the parent's squash reached the base, and whose merge of the base kept that change, as on [#1083](https://github.com/ashourixyz/swarm-dev/pull/1083).
It also covers a builder who puts a dropped line back and then removes it in a commit of its own, as on [#1649](https://github.com/ashourixyz/swarm-dev/pull/1649).
So a change to a base line that a merge's resolution made can be made again in an ordinary commit, where the PR's own diff shows it.
A removal that a later commit or merge undid, by adding the line back, clears nothing.
Nor does a removal whose copy an edit of the PR's own already cleared, so one rewrite never clears two dropped copies.
A removal made before the merge clears a line only where the merge base of the merge's two parents has no copy of it, as for an edit: the count above already lets the PR remove a copy that merge base has, and a copy the PR added and took out again cannot be told from one the base added.
It also clears no more copies than the PR's side of the merge held fewer than the base's side, so removing an extra copy of the PR's own never clears a copy the merge lost.
A removal after the merge must come after it in the PR's history, so a removal on another branch that the merge does not hold clears nothing.
The file is read only under the head's name for it, or the merge's where the head has no such file, and only since the file was last made there.
So a removal from a file the PR renamed is not seen, and another file at that name, before or after, never stands for it.
A merge counts as a merge by its own parents, so a merge's resolution never passes as the PR's own removal.
A line that only a merge's resolution rewrote still prints, since the base's own change to it may be lost.
A base line inside code that an ordinary commit of the PR's own deleted does not count either, when the merge kept that deletion.
Two cases count: the commit deleted the whole file, or it deleted the base's change and everything around it.
In the second case the commit must have deleted the 3 lines each way around the base's change, as well as any line the change replaced.
Fewer than 6 deleted lines in a row count as an edit of those lines and not as deleted code, unless they are the whole file.
A line the base added beside the deleted code, such as a new function after the file's last one, still prints.
A line of the deleted code itself clears too, as when a parent's squash brings to the base a file that a stacked build's own commit had deleted.
Every later commit of the PR must still lack the deleted lines, the merge and the head included.
So a deletion that a later commit undid clears nothing, even once the code is taken out again, and neither does one that only a merge made.
Code that the PR's diff adds elsewhere, in any file and at any indent, was moved or rewritten and not deleted, so a line the base added to it still prints.
It counts as moved when the PR's diff adds at least half of the lines of three words or more around the base's change, or at least half of all those lines where none is that long.
Before this, the check held [#2363](https://github.com/ashourixyz/swarm-dev/pull/2363) on 305 lines of code its own commit had deleted, and the builder cleared them with a commit that put them back and another that deleted them again.
When
`dropped-lines` prints lines, `merge` holds the PR for you, with the count and the first
line: `held: <slug> (dropped base lines: <n>, first <file>: <text>); the builder restores them in a
commit of its own, or the user reads the PR's answer and merges by hand`. When the check cannot run, it
holds the PR too and says why: `held: <slug> (dropped base lines unchecked: <why>); the user checks the
merge by hand and merges it, or runs swarm.sh merge again`. That covers a gh or fetch error,
git below 2.36, a merge the scan cannot read (an octopus, or a stacked build's merge of a parent
branch whose PR has not merged), and a PR with 250 or more commits, the most GitHub lists. A passing error clears on the next
`swarm.sh merge`. When the PR's head moved on GitHub meanwhile (`refs/pull/<n>/head` is another commit,
or gh no longer lists the head), `merge` refuses for a new review instead, with a line that ends
`review the new head`. On a `--board` PR the held line names the PR's URL in place of a slug, and
nothing is recorded. On a story PR either hold is recorded on the item in review, as a protected-path
hold is: `protected: <PR URL> <head> <time> dropped base lines: ...`, with each `|` written as `¦`,
since the record separates its entries with ` | `. A later `swarm.sh merge` that finds nothing dropped
removes the record. `--release` reads no commits, since a release PR changes only `plugin.json`.

Under `merge --head <reviewed>`, a head that has moved past the reviewed one is checked first, at
the head check. `merge` takes it with no new review when every commit on its first-parent chain back
to `<reviewed>` is a merge with two parents, the second on the base, and an empty `git show
--remerge-diff`. Such a merge holds exactly the tree git's own merge of its parents makes,
so a resolved conflict, a dropped line or a hand edit cannot hide in it. It prints `accepted: <PR URL>'s head <new> adds only clean merges of <base> (<merges>) to
<reviewed>, the reviewed head; merging <new>`, and every check after that, the dropped-lines check
included, reads the new head.
A merge of the base with a non-empty remerge-diff still keeps the review when the PR's own diff is the same on both heads.
That is the lead's force-push check: `git diff-tree -r --no-renames --ignore-submodules=none` from each head's merge base with the base lists the same paths, modes and blob SHAs, the same compare as `_review-carry`.
`merge` then prints `review carried: <reviewed> -> <new> (base merged only)` in place of the `accepted:` line, and goes on as for an accepted head.
A conflict inside a file the PR changes always changes that file's blob SHAs, so it still needs a new review.
What carries is a merge that leaves every file of the PR's diff as it was, such as one that keeps the PR's file where it was when the base renamed its folder.
Any other head is refused with a line that says why and ends `review the new head`: a
commit of the PR's own, a merge whose resolved conflict or edit changes the PR's own diff, a merge of a branch that is not
on the base, a reviewed head that is not on the new head's first-parent chain (a branch reset to the
commit before it and merged with the base, say), or git below 2.36. A merge that drops a base line
always has a non-empty remerge-diff and changes the PR's own diff, so under `--head` it is refused there, for a new review, before
the dropped-lines check could hold it.
The refusal of a merge with a non-empty remerge-diff ends `and the PR's own diff is not the same: <why>`, where `<why>` names the first path that differs.
The check fetches the way `dropped-lines` does, into refs of
its own, and deletes them when it ends.

**A base that moved.** A PR's CI ran against its base as the base was then. Two PRs can each pass
alone and break the base together: in v0.28.0, #527 and #530 each passed CI before #529 landed, and
main went red. So, on the direct path, a story PR's `merge` compares the head with the base
(`compare <head>...<base>`) once the head is green, just before `gh pr merge`. The direct path is
every merge that does not join a merge queue: a base with no queue, and every merge under
`merge_admin = on`, which never reads whether the base has one. When the base has
commits the head lacks and any of them changes a path off the board, `merge` does not merge that
head. It has GitHub merge the base into the PR's branch, waits for the new head's CI and merges the new
head instead (Merging the base in, and Waiting for the new head, below). The board's paths are `board_paths`' entries, which the board-only CI gate from `swarm.sh
init` skips: `stories/`, `epics/`, `hld/`, `Board.base`, `.obsidian/` and the retro files
`retros/*.md` under the board, and only in the board's own repo. `retros/*.md` is a glob, so a script
under `retros/` is off the board. Commits that change only those run no tests there, so they do not
count. A `README.md` there counts as code, since a test may check it: swarm-dev's own CI gate tests the board
READMEs. When the base gained only board paths and the board's repo cannot be read (no origin, or gh
cannot tell which GitHub repo it is), `merge` refuses naming that read, with gh's own error line.
That refusal also ends `merge cannot go ahead until the head has <base> in it, and then nothing is
left to check: merge origin/<base> in, push, and merge the new head`: once the head has the base,
there is nothing to read. A compare it cannot read
refuses too, and so does one listing 300 files or more, since GitHub lists no more, or one that lists
no file for the commits (a commit and its revert give no file). The 300-file and no-file refusals end
the same way, since merging the base in clears them, and the conductor handles them as it does the
moved-base refusal. A transient gh error (a 5xx, a rate limit, a timeout)
is read again, three reads in all; any other read error refuses at once. Each read, the compare's
retries included, stops after 60 seconds and refuses naming the wait. The check is cautious on purpose. GitHub ran the PR's CI
on a merge ref, which may already hold some of those commits, and the price is one more CI run.
Nothing locks the compare against the `gh pr merge` that lands the PR. Two merges into one base, such
as two epics' conductors, can both read the base as unchanged and both land seconds apart. Only a
merge queue closes that window. `--board` and `--release` skip the check. A PR that joins a merge
queue skips it too, since the queue tests each PR on top of the base. Under `merge_admin = on` no PR
joins one, so the check runs on every story merge.
Under `merge_admin = on`, a base that requires PRs to be up to date is still `ci_gate admin`'s to
refuse.

**Merging the base in.** For a PR whose base moved, `merge` sends `PUT
repos/<owner>/<repo>/pulls/<n>/update-branch` with `expected_head_sha` set to the head it read, so
GitHub refuses if the branch moved since. GitHub merges in the background, so `merge` then reads the
PR's head up to 20 times, 3 seconds apart (`MERGE_READ_WAIT`), until it moves.
It accepts the new head only when GitHub made it, its first parent is the old head, its second is a
commit on the base (the base's head, or a commit behind it: `compare <parent>...<base's head>` says
`ahead` or `identical`), and every file it changes is that commit's own version of a file the PR
left alone. Then the only new content is the base's, and nothing of the PR's is lost. GitHub made it when its committer is `web-flow` and its signature is verified, as on GitHub's
own merges. A builder's own merge of the base, pushed while GitHub's was pending, has the same parents
but may hold more. A pusher can name `web-flow` as the committer, but cannot sign as GitHub. What it
changes is checked too, since a conflict resolved in GitHub's web editor is also a verified `web-flow`
merge of those two parents. `compare <old>...<new>` must list the same files as `compare
<old>...<second parent>`, each with the same status, old path and blob, and none of them may be a
file `compare <second parent>...<old>` lists, the PR's own changes. So a file the PR changed too is
refused for review, even when GitHub merged it cleanly. Matching patch lines would pass a base change
made at another place, and a matching blob alone would pass a resolution that dropped the PR's edit
for the base's version. A list of 300 files or more refuses too, since GitHub lists no more. It logs `merge <slug> base-merged <new head> from <old head>`
in events.tsv, so later steps can tell this head from a builder's push, and prints `base merged:
<PR URL> is now <new> (<old> with <base> merged in); waiting up to <seconds>s for its CI`. Each of its
reads stops after 60 seconds (`BASE_MOVED_WAIT`), as the compare's does. Before it has a new head it
refuses, naming the cause. Only a conflict asks the builder to merge the base in, since only the
builder can resolve one. A request that fails another way, a request with no answer in time, a 422
whose head gh cannot read again and a head that never moves are failures of GitHub's request, which
`merge` makes again on its next run. Those refusals ask for no merge-in and end `merge brings <base>
in itself, with no merge-in from the builder: run merge --head <head> <PR URL> again`. A new head that
GitHub did not make, or that `merge` cannot check, is a new head to review:

- GitHub answers 422 and the head has not moved, a conflict: `the base <base> moved past <sha>'s CI
  (<n> commits it lacks), and GitHub cannot merge it in, a conflict (HTTP 422: <GitHub's message>),
  which only the builder can resolve: merge origin/<base> in, push, and merge the new head`. GitHub
  also answers 422 when the head has moved since `merge` read it, so `merge` reads the head again.
  When it has moved, that head goes through the checks above: a builder's push is a new head to
  review, and GitHub's own merge of the base is accepted. When gh cannot read it again, `merge`
  refuses naming the 422 and says to run merge again, whose next run tells a conflict from a push.
  Before it refuses a conflict, `merge` tries to resolve it itself (**Base merge conflicts in list
  files**, below), and prints a `not resolved:` line saying why when it cannot.
- The request fails another way: `..., and asking GitHub to merge it in failed (<error>): merge
  brings <base> in itself, ...`.
- GitHub does not answer the request within 60 seconds: `..., and GitHub did not answer the
  request to merge it in within 60s (it may yet push its merge, a head to review): merge brings
  <base> in itself, ...`. When GitHub's merge lands before the next run, that run refuses it as a
  new head, for a review.
- The head has not moved by the last read: `...; GitHub took the request to merge it in, but its head
  was still <sha> after 20 reads 3 s apart (it may yet push its merge, a head to review): merge brings
  <base> in itself, ...`.
- GitHub did not make the new head, it has other parents (a builder pushed at the same moment, say),
  a file it changes is one the PR changed too or is not the base's version, or gh cannot read its
  parents, the base's head or the compares: `base merge unchecked: <PR URL>'s head moved from <old> to <new>, <why>: review the new
  head as for any new head`.

From the second round on, and for a head an earlier `merge` run made (its `base-merged` line in
events.tsv), the PR's branch holds GitHub's merge, which the builder's worktree lacks. So the
conflict says `pull the branch first (it holds GitHub's merge <head>), then merge origin/<base> in,
push, and merge the new head`, the run-merge-again refusals name that head in `merge --head`, and
the base check's own refusals, with a compare that fails, say the builder pulls its branch first too.

**Base merge conflicts in list files.**
Most Go-port PRs add rows to the same few list files, so two of them often conflict there and nowhere else.
When GitHub answers 422 and the head has not moved (a conflict), `merge` first tries to resolve the conflict itself.
It does the same for a story PR that the merge queue will not take, or drops, for a conflict (**Merge queue**, below).
It fetches the PR's head and the base into the repo's clone, as the dropped-lines check does, and has `git merge-tree` merge them with diff3 conflict markers, which touches no branch, worktree or index.
It resolves the conflict only when every conflicted file is an append-only list file: a `.tsv` file right under `docs/port/`.
The clash rule reads the same set, from `internal/listfile`, so two stories that both name a list file build at once ([reference-building.md](reference-building.md), § Pick the wave).
Each conflicted file must have three plain-file versions (the common ancestor's, the PR's and the base's), none with a line that starts like a conflict marker, and git must report only content conflicts.
In every conflict hunk the base part must be empty, so both sides only added lines there.
Each hunk then becomes the PR's lines, then the base's; everything outside the hunks stays as git merged it.
The merge commit, its parents the PR's head and the base, is signed (`-S`, whatever `sign_commits` says) and ends with the brief's trailers.
`merge` pushes it to the PR's branch with a plain push, never a forced one, and only while origin's branch is still the head it read.
It never pushes to a PR whose branch is in a fork (gh's `isCrossRepository`), even when origin has a branch of the same name.
It logs `merge <slug> base-resolved <new head>`, then `merge <slug> base-merged <new head> from <old head>`.
It prints `resolved: <PR URL>'s conflict with <base> was only in <files>, where both sides only added lines: merge kept both sides (ours, then theirs) in <new>, a signed commit it pushed to <branch>`, then the `base merged:` line.
From there `merge` treats the new head as it treats GitHub's merge: it pulls the builder's worktree forward, waits for the head's CI and merges it, with no new review.
Once its CI is done, `merge` also runs the dropped-lines check on it, as on any head; the check scans this merge, though it skips GitHub's (the `base-resolved` line tells them apart).
A later `merge --head <the reviewed head>` refuses this head for a review, since it is not git's own clean merge; `merge --head <new head>` merges it.
Any other conflict stops as before, for the builder: a file off the list, a hunk where a side changed or deleted a line of the base, git older than 2.38 (the first with `merge-tree --write-tree`), a signer that fails, a PR from a fork, a branch that moved, and a fetch or push that fails.
Then `merge` prints `not resolved: <PR URL>'s conflict with <base>: <why>` before its conflict refusal.
On 2026-12-05 two reviewed, green PRs went back to their builders this way, and each builder only kept both sides of `docs/port/swarm-names.tsv`: https://github.com/ashourixyz/swarm-dev/pull/1219 and https://github.com/ashourixyz/swarm-dev/pull/1230.

**Pulling the builder's worktree forward.** After each base merge, `merge` brings the story's worktree to the new head before it waits on that head's CI.
For a head an earlier `merge` run made (its `base-merged` line), it does this before it checks the head's CI, so a run that refuses a red or pending head still moves the worktree.
A worktree with nothing uncommitted (`git status --porcelain`) at the old head is fetched and fast-forwarded (`git merge --ff-only`), and `merge` prints `pulled: <slug>'s worktree <path> is now at <new>, fast-forwarded from <old> to GitHub's merge of <base>`.
After `merge`'s own merge of a list-file conflict, that line ends `to merge's own merge of <base>, keeping both sides of a list-file conflict`, and the nudge below says `merge` merged the base in itself.
Any other worktree is left as it is: one with uncommitted changes, one at another commit, and one whose fetch or fast-forward fails, or whose fetch takes over 120 seconds (`PULL_FORWARD_WAIT`).
So is one whose `git status --porcelain` cannot start or runs over 120 seconds, and its nudge says `git status --porcelain failed: <why>`.
Its builder gets a nudge through `swarm.sh tell <slug> nudge`, queued while the builder is busy, that names the new head and says to run `git pull --ff-only origin <branch>` before its next push.
`merge` prints `nudged: <slug>'s builder to pull <new> into its worktree (<why>): <tell's line>`, or a warning when the tell fails.
`PullForward` in `internal/merge/` runs these git steps; when it fails, `merge` prints `warning: <slug>'s worktree may lack <new>, and its builder was not told: _pull-forward failed (exit <n>)` and goes on.
A worktree that already holds the new head is left alone, and so is a PR with no story worktree (a board PR, a lead's PR).
Each refusal still ends with its pull-first text.
Between v0.30.3 and v0.31.1, 7 of the 35 merges stalled here without it: #914 four times, #987 three times, and #964, #970, #974, #992 and #997.
The review agent refused to start on a worktree behind the PR's head, and the lead pulled the worktree or told the builder by hand.

**Waiting for the new head.** Once it has a new head, `merge` waits for that head's CI itself, with
`swarm.sh wait-pr`'s own loop: every 20 seconds (`MERGE_POLL`, longer while every check is queued), for up to 30 minutes
(`MERGE_CI_SECONDS`), it reads the head's check runs and commit statuses, and the runs of each workflow
that a pull request into the base runs with the PR's files. A spent rate limit is waited out to its
reset, and a conflict with the base ends the wait, as in wait-pr. Its grace for no check runs, or for
an expected workflow with no run, is 60 seconds (`MERGE_CI_GRACE`) here, not wait-pr's 5 minutes. While
it merges the base in and waits, it frees the merge lock, so other merges into the base go on, and it
takes the lock again after the wait. A merge that cannot take it again within 15 minutes refuses,
naming the new head's `wait-pr --head` and `merge --head`.

Then it reads the PR again. If the PR merged during the wait, by another `swarm.sh merge` or by
hand, it prints `already merged: <PR URL> merged while this run waited on <head>, by another swarm.sh
merge or by hand; reconciling`, logs `merge merged elsewhere` and merges nothing. It skips its own
`merge ok` and its wait for CI on the base, and runs `swarm.sh reconcile`, since a merge by hand has
no other run to do it; after another run's reconcile it finds nothing left. Then it notes the story's
running conductor that the PR merged, as after any merge, naming a reconcile that failed. The note
also says this run did not wait for CI on the base, which after a merge by hand nothing does, so the
conductor starts no story that waits on this one until CI on the base is green. A PR closed meanwhile
refuses. A head an earlier `merge` run made by merging the base in (its `base-merged` line) gets the
same wait before its base check. Merge's own check on the head comes first and reads its expected workflows,
as on any head, so one with no run yet is refused as not green there. A head that moved (a push during the wait) refuses as `base
merged, head moved:`, for a review of the new head. Otherwise it compares the head with the base
again, right before `gh pr merge`. If the base gained more code during the wait, `merge` merges it in
again and waits again, for 3 rounds at most (`MERGE_BASE_ROUNDS`). If the base has moved again after
the third, it refuses. Under `merge_admin = on`, `ci_gate admin` then checks the new head as it
checked the old one, since `--admin` skips every rule on the base, and refuses with `--admin may not
merge <new head> into <base>: <why>` when it fails. Otherwise it merges with `--match-head-commit <new
head>` and goes on as for any merge, so events.tsv shows each `base-merged` line, then `merge ok`. A
merge whose base moved can therefore run up to 30 minutes longer for each round.

The wait refuses, merging nothing, as `base merged, <cause>:`, naming wait-pr's reason:

- `red`: a check on the new head failed. The refusal names the red checks.
- `no check runs`: the new head still has no check run 60 seconds after the first read that found none.
- `no workflow run`: a workflow a pull request into the base runs has no run on the new head 60
  seconds after the first read that found it missing. The PR's merge ref follows the base, so a
  workflow the base gained after GitHub made the head is expected there though it never runs on it.
  So when the base has moved since, `merge` merges it in again, a new round, instead of refusing.
- `timed out`: the new head is still pending after 30 minutes, or a rate limit resets past the
  deadline. The refusal names what is pending.
- `unread`: gh failed to read its CI, past wait-pr's retries.
- `conflict`: the new head conflicts with the base. The refusal ends `pull the branch first (it holds
  GitHub's merge <new head>), then merge origin/<base> in, push, and merge the new head`, as the
  moved-base refusals do.
- `head moved`: the PR's head moved during the wait, a push. Its red, if it had one, is the old
  head's, so this cause wins over `red`. The refusal says to review the new head as for any new head.
- `still moving`: the base gained more code after the third round.

Each but `conflict` says the builder pulls its branch (`git pull --ff-only`) before it pushes, since
GitHub's merge commit is on the PR's branch but not in the builder's worktree. All but `red`,
`conflict` and `head moved` also name the next step, `wait-pr --head <new head> <PR URL>, then merge
--head <new head> <PR URL>`, which for a base still moving waits until the base is quiet.

A head that merge made this way is not new work. `swarm.sh watch` reads the `base-merged` lines in
events.tsv. For a head one of them names, it prints no `checks finished on <sha>` line and no `opened`
line, so no review starts for it, and it leaves the head out of the ladder's red heads, as a review
pane's `wait-pr` does. It still reads the PR's mergeable state, and says when that head conflicts with
its base. A builder's later push is a new head, and watch reports it as before. The review checks
count a `base-merged <head> from <old head>` head as reviewed when `<old head>` passed review. They
count a `base-accepted <slug> <head> from <old head>` head the same way: a builder's merge of
the base that `review --head` took. They follow each link, 10 at most. `queued:` lines, the lead's `unmerged:` line and a give-up's `kept:` note
all read it so. So a reviewed PR whose merge stopped on such a head still comes back to the lead as
`unmerged:` once `queue_minutes` pass.

Two `swarm.sh merge` runs of one PR at once (a review agent's and the lead's, say) both read the same head
and both ask GitHub to merge the base in. If GitHub takes both requests, each run reads the head until
it moves. If GitHub answers the second with a 422 because the first merge has moved the head, the
second run reads the head again. Either way, each run puts the head it reads through the same checks.
A head that is GitHub's merge of the old head and the base passes them, so both runs print the same
`base merged:` line and wait on that head, and events.tsv gets two `base-merged` lines for it. Any
other head is a new head to review.

Each of these lines goes to whoever ran `swarm.sh merge`, with the step to take in its message. Under
`merge = agent` or a `merge` grant that is the story's review agent, never a conductor. On `base
merged:`, the new head needs no new review, since its only new content is the base's: `merge` waits
for its CI and merges it, and the review agent leaves it to finish; on `already merged:` merge has
reconciled, and nothing is left to do. On `base merged, red:` or `base merged, conflict:`, and on a
refusal that ends `merge origin/<base> in, push, and merge the new head`, the review agent nudges the
builder, naming the red check or the base to merge in, and telling it to pull its branch first with
`git pull --ff-only origin story/<slug>` (GitHub's merge commit is not in its worktree), then stops.
The pull names the branch, since a story's worktree tracks origin/<base>, and a stacked story's
tracks nothing. It sends its conductor the same stop note as for any other refusal, and the
conductor starts a new review agent on the head the builder pushes once `watch` reports its checks
finished, so that head is reviewed before it merges. A `base merged, head moved:`
refusal is a moved head: the review agent stops with `head moved:`, and the new head is reviewed the
same way. On a refusal that ends `run merge --head <head> <PR URL> again`, GitHub did not merge the
base in and no conflict is known: the review agent nudges nobody and runs that merge once more. A
second such refusal is one of the others below, which its conductor sends the lead at once. Any other refusal, another `base merged, <cause>:` or a merge lock it could not take again
included, ends the review agent with the line in its reply and in a stop note to its conductor, which
acts on a dequeue and takes the rest to the lead; with no conductor running, the lead acts on it. On `base merge unchecked:`, the review agent moves its pass aside and reviews the new head in the
same session with `review-agent --next`, which fast-forwards a clean worktree behind that head by
merges alone, so no builder need be open. It nudges the builder to pull its branch (`git pull --ff-only
origin story/<slug>`) only when `--next` refuses, and a tell that cannot reach one goes in its stop
note to the conductor. That
head may be a builder's push, a merge made by hand, or GitHub's own merge of the base that touches a
file the PR changed too. When that review sends findings, the builder pulls its branch first, since
a merge commit on the branch is not in its worktree and its push would be refused.

**A merge Claude Code refused.**
Claude Code can deny a review agent's `swarm.sh merge` before it runs, and then only you can answer.
The agent runs nothing in its place.
It sends its conductor the stop note as for any other refusal, with one more line: `needs-user: merge refused by Claude Code: <the reason it gave>`.
While the story is in review with a PR, `swarm.sh status` and `swarm.sh waits` list it as `refused merge: <slug> <PR URL>, ...`, and a [notification](running.md#notifications) comes at once.
No other stop gets that line: a refusal `swarm.sh merge` itself prints is the swarm's to act on, or has a row of its own.

**init's Claude Code checks.** An agent's `swarm.sh merge` runs only when a `permissions.allow`
rule in Claude Code's settings allows it. Without one, under `merge = agent` or an HLD that grants
`merge`, Claude Code refuses every `swarm.sh merge` an agent runs. In v0.28.0 that left 8 approved
PRs for the user to merge by hand. `swarm.sh init` reads `permissions.allow` in three files: your
settings (`settings.json` under `CLAUDE_CONFIG_DIR`, or `~/.claude/settings.json`), and the
project's `.claude/settings.json` and `.claude/settings.local.json`. It pools their rules and checks
every form an agent runs, on two PR numbers and head SHAs of the project's GitHub origin, so a rule
tied to one PR or SHA does not count: a conductor's
`swarm.sh merge --head <sha> <PR URL>` and `swarm.sh merge --board <PR URL>`, and the lead's
`swarm.sh merge --release --head <sha> <PR URL>` and `swarm.sh merge <PR URL>`. One rule that covers
them all is `Bash(swarm.sh merge *)`, the older `Bash(swarm.sh merge:*)`, or a wider one such as
`Bash(swarm.sh *)`. `Bash` alone and `Bash(*)` do not count: agents run in auto mode, which sets
such broad rules aside. When the rules miss a form, init names the files it read and prints your
step: add `"Bash(swarm.sh merge *)"` to `permissions.allow` in your settings file, which it names. A
file that is missing or is not JSON counts as having no rule. init reads only these allow lists, so
a deny or ask rule, or managed settings, can still block a merge it found allowed. It reads nothing
else in these files, since they can hold tokens under `env`, and it never writes them or
`~/.claude.json`.

init also checks that auto mode has learned your environment. In v0.28.0 the 'Teach auto mode'
dialog and auto mode's permission prompts left at least six builder panes stuck for hours. Claude
Code's `/auto-mode-setup` reads the project and your recent sessions and writes a list of
`autoMode.environment` entries to your settings file. Claude Code offers the dialog only while that
list is empty. It merges the list from your settings, settings passed with `--settings` and managed
policy settings, and ignores `autoMode` in a project's settings files. init reads only your settings
file, and only that list. When the list there is empty or missing, init prints your step: run
`/auto-mode-setup` once in `claude`, then `swarm.sh init --auto-mode-done` from the project's root.
If your organisation sets the list in managed settings, you never see the dialog, so just run
`swarm.sh init --auto-mode-done`. That command writes today's date to `.swarm/auto-mode-done`, and
its own line to `.swarm/events.tsv`, and nothing outside `.swarm/`. It does not set the project up.
Once that file exists, or once your settings have the list, init no longer prints the step.

**The conduct preflight.** Under `merge = agent`, no conductor starts while the three settings files
init reads lack the `swarm.sh merge` rules it checks for, since Claude Code would refuse every merge
the conductor's review agents run. `swarm.sh conduct` (an epic's or `--backlog`) exits 1 with this line before it writes a
brief or opens a workspace or tab: `no conductor started: merge = agent and no allow rule for
swarm.sh merge in <files read>; add "Bash(swarm.sh merge *)" to permissions.allow in one of them
(swarm.sh init checks it)`. While `swarm.sh next` waits on a working conductor, it starts none for
other ready work, logs no `conduct` line, and prints the same line once, however many epics wait.
With no conductor working, `next` names the `conduct` (or `story`) step, and the line comes from the
`swarm.sh conduct` that step runs. The line names every file it read, so a rule written in a form
swarm.sh does not read (a full path to `swarm.sh`, say) still shows why no conductor starts. Under
`merge = human` nothing is checked.
When the check itself cannot run (no binary, or one that fails), no conductor starts either, and the line says the check failed.
`next` also prints the line itself, once, after any step inside herdr, for an epic or the backlog whose story in review waits on a review agent with no conductor running.
That is a conductor `next` would start ([§ The lead](reference-lead.md#the-lead)).

**Merge queue.** With `merge_admin` off, `merge` asks GitHub whether the base has a merge queue
(GraphQL `repository.mergeQueue(branch:)`, which covers a ruleset's `merge_queue` rule and classic
branch protection alike) before it merges. When it has one, `merge` enqueues the head with
`gh pr merge --auto --match-head-commit <head>` (the queue picks the method) instead of merging.
The queue tests the PR on top of the base and the PRs queued ahead of it, so two PRs that are each
green alone but red together never land. `merge` reads the PR back even when gh fails, since an
error can follow an enqueue GitHub made, and a PR already in the queue is waited on as if it had
just joined it. It prints `merge queue: <base> has one` first, whatever happens next. Then it reads
the PR every 20 seconds until it merges or leaves the queue, and checks its head on every read.
While the PR sits in the queue, each nap is 60 seconds, or the poll when that is longer, since a group takes 15 minutes or more and a read every 20 seconds spends GitHub's GraphQL budget.
A `SWARM_MERGE_POLL` that is set keeps its value there too.
Once the PR's own merge group starts, the queue's own limit ends the wait for its checks: the ruleset's `check_response_timeout_minutes`, 60 in swarm-dev's own repo.
GitHub drops a PR whose checks are still queued or running then, with the reason `checks_timed_out`, and `merge` reports it as a dequeue.
The 30 minutes `merge` waits for CI elsewhere (`MERGE_CI_SECONDS`) do not apply to a merge group.
Waiting its turn behind other PRs, or for auto-merge to enqueue it, has a bound of 3 hours, six times those 30 minutes, which starts again when the queue takes its group apart.
Past the whole wait's limit of 4 hours (§ Merging), `merge` takes the PR out of the queue itself, even while a group's checks run.
A head other than the one it checked stops the wait:
`merge` turns auto-merge off and takes the PR out of the queue (GraphQL
`disablePullRequestAutoMerge` and `dequeuePullRequest`), so a push made before the PR reached the
queue never merges unreviewed. If the PR has already merged at another head, `merge` logs
`merge merged at head <sha>, not <sha>, ...`, runs reconcile (main has changed) and exits non-zero,
so the merged code gets a review. A merged PR logs `merge ok`, and a
`main-ci` wait follows before reconcile, which the queue's own run may stand for (below): the queue ran the PR's checks on its group, but the
workflows that run only on a push to the base (a release, a deploy) run where the base was pushed.
The queue pushes a batch of PRs at its last commit, so `merge` waits on the base's head once it holds
the PR's merge commit, not on that commit itself. A PR that reads merged
before GitHub shows its merge commit is read again, up to three times.
A removal whose reason is `merged` is the queue merging the PR, which GitHub can still read as open: `merge` reads it again, and calls it a dequeue only when three reads find it still open.
When a read fails because GitHub's GraphQL budget is spent, `merge` does not count it as a failed read: it prints `rate limited: GitHub's GraphQL budget resets at <time>; #<pr> stays queued with auto-merge on, and a push is seen only after the wait; waiting until then`, sleeps until the reset that `gh api rate_limit` names, and moves the 3-hour bound above, and its own 4-hour bound on a running group, on by that sleep; the whole wait's limit does not move.
Once those sleeps add up to more than 4 hours, such a read counts as failed again.
A push made during the sleep is seen only when the sleep ends, by the first read after it.
A rate limit with GraphQL budget left (GitHub's secondary limit) does not count either, and the next read comes a minute later.
A PR that leaves the queue
unmerged is a dequeue when GitHub logged its removal after this enqueue (one dropped within seconds
for a conflict counts, an earlier run's does not), even while its auto-merge still reads on, which
`merge` then turns off; or when three reads in a row, after one showed it
queued or waiting for auto-merge, find it out of the queue and not merged. `merge` exits non-zero with one
`merge dequeued (<GitHub's reason>): <checks>` line naming the checks that were red or unfinished on
the merge group's commit. That commit is the one seen while the PR was queued, or, for a PR that
joined and left between two reads, the one its `merge_group` run names; the reason is GitHub's only
for a removal after this enqueue. The review agent that ran `merge` sends its conductor a stop note
naming the dequeue (`review-<slug> stopped on <sha>: ...`), and the conductor handles it like a red
check: it nudges the builder with the failing checks, the builder merges the base in (the queue ran
those checks with the base merged in, which the PR's own CI did not), fixes them and pushes, and
the new head gets a review agent of its own, which merges it once it passes. A wait that runs out or errors, a PR that never reads as queued, and a TERM, HUP or INT
while `merge` enqueues or waits each turn auto-merge off and take the PR out of the queue. Each is logged as
unconfirmed (`stopped by SIGTERM` for a signal), naming anything it could not undo for you to do by
hand; running `merge` again enqueues it again. A PR that never reads as queued after gh failed on
the enqueue is a refusal instead. If the queue cannot be read (three tries), `merge` refuses and merges nothing: on a
base with a queue, a direct merge would enqueue the PR with nothing watching its head.
A dequeue for failed checks (GitHub's reason `failed_checks`) that was a flake goes back in the queue once, at the same head.
It was a flake when every red check on the merge group's commit is an Actions job whose log names failing tests, none of which the PR changes, and each of which passed on the PR's head.
A failing test is a Go package that `go test` prints as `FAIL <package> <time>`.
It counts as changed when the PR changes any file under its folder, and a package that did not build is never a flake.
A red job whose log names no failing test passes only when its workflow says it `needs:` a red job of the same run that names one, as CI's `go-checks` needs each `go-checks-shard`.
A board-only PR, whose every file is on the board's paths and none a `README.md`, changes no test, and its failing tests need not have passed on its head, since CI runs no test there.
`merge` then logs `merge requeued (flake: <tests>)`, takes the merge lock again and enqueues the same head, and a second dequeue fails as the first would have.
When the check finds no flake, `merge` prints `not requeued: <why>` and fails as before, and so does any other dequeue, without that line.
A release never requeues: it joins only an empty queue.
A PR with no queue entry that GitHub reads as DIRTY (a conflict with the base) never joins the queue, so the first read that shows it ends the wait, and `merge` turns auto-merge off.
A dequeue whose reason is `merge_conflict` is a conflict too.
On either, for a story PR, `merge` first tries to resolve the conflict itself, as § Merging says under **Base merge conflicts in list files**.
When it can, it waits for the new head's CI with the merge lock free, takes the lock again, reads the PR again, runs the dropped-lines check and the red-base check, and enqueues the new head.
It does not ask whether the base has moved since, as the queue tests the head on the base it lands on.
It resolves 3 conflicts at most in one run; at the next it prints `not resolved: <PR URL>'s conflict with <base>: this run has resolved 3 already`.
A refusal after a resolved conflict also says the builder pulls its branch before it pushes.
When it cannot, it prints the `not resolved:` line, then refuses: a dequeue with its `merge dequeued (merge_conflict): <checks>` line, and a DIRTY PR with `#<pr> conflicts with <base> (GitHub reads it DIRTY), and the merge queue never takes a PR that conflicts (<what the stop did>), which only the builder can resolve: merge origin/<base> in, push, and merge the new head`.
The review agent nudges the builder, as it does for any refusal with that ending.
When `merge` cannot turn auto-merge off, a push could merge unreviewed, so it resolves nothing.
It then logs a DIRTY PR's conflict as unconfirmed instead, with what is left to do by hand, and asks for no push; a dequeue's line ends with what is left to do by hand.
GitHub normally adds a PR waiting for auto-merge within seconds when it reads CLEAN, HAS_HOOKS or UNSTABLE, as nothing holds it back.
If such a PR reads so, with no queue entry, for 5 minutes in a row, `merge` turns auto-merge off and logs it as unconfirmed: `error auto-merge is on and GitHub reads #<pr> as <state>, but has not added it to the merge queue in 300 seconds`.
A PR waiting for auto-merge, with no queue entry, whose `reviewDecision` reads `REVIEW_REQUIRED` needs an approving review, which no agent can give.
The first read that shows it ends the wait: `merge` turns auto-merge off and holds the PR for you with `held: <PR URL> (the repo requires an approving review); the user merges it` and `hold=review`, as a direct merge does (§ Merging).
When `merge` cannot turn auto-merge off, it logs the PR as unconfirmed instead, with what is left to do by hand.
In any other state (BLOCKED for a check still running, say) it waits up to the bound above.
Each enqueue first takes the project's merge lock (`.swarm/merge-<owner>-<repo>-<base>.lock`, § Merging), and a story or board merge frees it once it has enqueued.
`merge --release` goes through the queue too, but joins it only while it is empty: a PR queued with the release could land in the same push, and the release workflow would tag that push's commit.
It takes the lock, runs the release check again if the base moved, and reads the queue's entries just before it enqueues.
While the queue holds any other PR, it refuses and enqueues nothing: `--release: the merge queue on <base> holds #<n>, so #<pr> was not enqueued`, naming each PR and ending with the same command to run again once they have landed.
It refuses the same way when that read fails.
The read gets 30 seconds; one that runs longer is refused as `cannot read the merge queue on <base> (gh ran past 30 s)`.
It holds the lock until the release has merged, so no other `swarm.sh merge` in the project enqueues behind it: each waits on the lock, up to its 900 seconds.
The lock does not hold back a PR queued by hand or from another machine.
So once the release has merged, `merge` checks that its `v<version>` tag is on the release's own merge commit.
A tag on another commit means another PR landed in the release's push: `merge` prints `warning: v<version>'s tag is on <sha>, not on <sha>, the release's own merge commit through the merge queue`, and updates no plugin and moves no agent.
A release the queue drops on a failed check exits 1 with the `merge dequeued (<reason>): <checks>` line, as a red head does, and nothing runs again.
Otherwise it goes on as a direct release does: CI on the base, the release check (the tag, its files uploaded, `prerelease` at the tag's commit), the plugin update and, with `--upgrade`, the agents' upgrade.
With no queue the path is the one above.

To turn a queue on for a base, in GitHub, either add a ruleset on the base branch with the
`merge_queue` rule, or turn on the merge queue in the base's branch protection. Every workflow the
base requires must also run on `merge_group`, or its check never reports on the group, and the queue drops the
PR once its check timeout passes. Add `merge_group:` to that workflow's `on:` triggers. ci.yml and zizmor.yml run on
`merge_group`, and ci.yml's board-only gate skips nothing there,
so the required checks report on each group. infrafactory keeps no queue: its ruleset needs an approving review, and `merge_admin = on`
merges with `--admin`, which would skip a queue. `ci_gate admin` refuses a base with a
`merge_queue` rule for that reason. So a base with a queue cannot also use `merge_admin = on`: leave `merge_admin` off there.
In swarm-dev's own repo, the required `macos-tests` check runs on macOS only on `merge_group` and on a push to `main`.
On `main` one of its runs goes at a time and only the newest waits: a merge cancels the run still waiting for an older commit, which passed macOS in its own merge group.
It is green only when each of its 4 `macos-shard` jobs passed, each running a quarter of `cmd/swarm`'s tests.
On a PR, macos.yml runs each shard as a quick Linux job that passes, since a PR must pass its required checks before it can join the queue.
A merge group that changes only files under `board/` skips macOS too: a `scope` job in macos.yml diffs the group's base against its head, and each shard then runs as a quick Linux job that passes.
It fails closed: an empty diff, a base it cannot read, a failed git or a `scope` job that did not succeed runs the macOS tests, and so does a group that changes macos.yml or a version bump.
The merge queue's run skips each test named `TestBashCompare`, which checks a package's Go against the bash it replaced, and the run on `main` keeps them.
It also skips each test whose name starts with `TestMoved`, a check of a whole command, which `go-checks` runs on Linux in the queue, and the run on `main` keeps them.

It reads the PR back after `gh pr merge`, whether gh succeeded or not, since an error can follow a
merge GitHub made. A PR that does not read as merged is read again a few times, then logged as
unconfirmed, for you to check by hand: it may well have merged. Only a failed `gh pr merge` on a PR
that still reads open or closed is a refusal. Then it waits up to 30 minutes for CI on the merge
commit, so run it in the background: each workflow whose `on: push` filters cover the base and the
files the PR changes must have a run on that commit, and every run and check there must pass. The
commit needs no check run of its own when no workflow is expected on it, but then it waits a minute
before calling main green, for checks other apps post just after the push. A failed read is a
missed poll, and three in a row end the wait as an error. When the base requires status checks (its
rulesets and branch protection, read once per merge, each check bound to the app the rule names),
only those can make main red. When any part of the rules cannot be read, merge prints `warning:
could not read <base>'s required checks (<why>), so every check counts`, and every check does. Any
other red check or workflow run waits until each required check has a run on the merge commit (a
workflow that never started holds main until the wait runs out, and the timeout names the required
checks with no run). Once every workflow expected on the push has finished, a required check still
with no run (a `pull_request`-only one, say) will never get one, so every check counts from then
on. Otherwise, once each required check has a run, a red that is not required prints `warning: <check> is red on <base>, which does not require it` and
leaves main green. Once every required check has finished green, nothing else is waited on.
A required check that passed in one Actions run (the merge queue's, say) waits while a newer run of the same workflow on that commit (the push run) is still going.
In that run, a job that needs other jobs, like a `test` job over its shards, gets its check run only once they end.
A red whose every check is a GitHub Actions job gets one rerun per run: once those runs have
finished, merge reruns their failed jobs (`gh run rerun --failed`) and waits again, for the full
time. A red whose run, or rerun, is still going when the wait runs out is red. A transient gh error on the
rerun (a 5xx, a rate limit, a dropped connection) is a missed poll, and three in a row end the wait
as an error. If a rerun goes green, merge
prints `flaky: <jobs> (<the FAIL lines of the attempt that failed>), green on rerun` and logs a
`flake` line. If it goes red again, merge writes the fix-main story. A red that is not an Actions
job writes the story at once, and so does a rerun GitHub refuses. A `note:` line first among the
story's CI output, and among merge's, says that the rerun failed too, or why GitHub refused it, and
names any rerun still under way. `swarm.sh reconcile` clears a red main by the same rule: once each required check
has a run, only those must pass.

How the wait for CI on the merge commit polls:

- It reads CI there every 20 seconds (`MERGE_POLL`) at first.
- After each read that finds no run started or ended since the read before, it waits twice as long before the next, up to 120 seconds (`MERGE_POLL_MAX`, or `SWARM_MERGE_POLL_MAX` in seconds).
- A run that starts or ends brings it back to 20 seconds.
- While a story's merge waits, it keeps a record of the wait in `.swarm/main-waits/`.
- A newer story merge into the same repo and base may wait on a commit that holds the older merge's commit and expects every workflow the older one expects.
- The older merge then leaves the wait to the newer one.
- It reads the compare of the two commits once to tell whether the newer commit holds its own.
- The older merge prints `main-ci: covered by <sha> (PR #<n>)`, naming the newer merge's commit and PR.
- It goes on as after a green main, except that it clears no red main.
- Its note to the story's conductor reads as after a green main too, with the stories it made ready, since no later note would lift a hold.
- Only the base's newest merge reads CI there.
- When CI on its commit goes red, that merge alone prints `fix-main:` and writes the story.
- A `--board` or `--release` merge always waits on its own commit, since what it does next needs that commit green.

How a merge through a merge queue reads CI on the base:

- The queue already ran CI on the commit it pushed, so `merge` first asks the binary's `_ci-gate queue-main` whether that run stands for CI on the base.
- It does when the base requires checks, each of them passed in a `merge_group` run on that commit, none comes from another app or a commit status, and no run of one is red there.
- A workflow that a push of that commit starts is covered when the queue ran it on that commit and every such run passed.
- `merge` then waits only for the push runs of the rest, the push-only workflows (a release, a deploy), for up to 30 minutes.
- Once they pass, it prints `main-ci: ok (queue run on <sha>)` and goes on as after a green main: it may clear a red main, a `--board` merge tells the conductors what it made ready, and a `--release` merge updates the plugin.
- It clears a red main only once every run on that commit of a check the base requires has passed, the push's runs included; while one still runs, a later reconcile or `wait --lead` clears it.
- This wait keeps no record in `.swarm/main-waits/`, so an older merge never leaves its own wait to it.
- When the queue's run does not stand for the base, a push-only run goes red or is still going after 30 minutes, or a read fails, `merge` waits for CI on the base as above, with the same lines.
- When `queue-main` itself fails, `merge` first prints `warning: could not tell whether the merge queue's run on <sha> stands for CI on <base> (exit <n>: <its last line>), so merge waits for CI there itself`.
- A direct merge never asks.

Without
`--board` or `--release` it then runs `swarm.sh reconcile`, also after a red main, since the PR has merged.
For a story's PR it then sends the story's running conductor (the backlog conductor, for a story with
no epic) one note: the PR merged, and these stories of its epic are ready now. They are the blocked
stories whose `depends_on` names the merged story and has nothing open left, which the conductor's
`swarm.sh unblock` readies.
A story whose epic's `depends_on` still has an open slug is left out, since unblock leaves it blocked.
It asks the conductor to start only those `unblock --startable` would
print, so a `kind: lead` story or one whose build is already there is left out. A held child review
among them is named apart: unblock readies it as held, so the conductor has its builder merge the
base in and starts its review agent again, and never starts a build for it.
When reconcile fails, when it leaves the story in review (it held the pull, or could not read the
PR), when CI on the base is not green (red, timed out or an error), or when the merge queue merged a
head nobody checked, the note says so in place of those stories. After a base that is not green, or
that queue merge, it also asks the conductor to start none of them, as a `--board` merge tells no
conductor on a red main. That note says it overrides the startable pass its wake prompt asks for:
reconcile has finished the story, so `unblock` would ready them. Merge still exits non-zero after each of these but a story left in review.
When the note names no such reason and the epic has no agent work left after the merge
(§ Building lists what counts), the note ends with a line `finish: epic <epic> has no agent work left`
(`finish: the backlog has no agent work left` for a story with no epic): the conductor's cue to close
the review agents it left and write its report. The handover note `swarm.sh review` sends ends the
same way. A fix-main story's handover note goes to the conductor that started it. Its merge note, with
the stories it made ready, goes to the backlog's conductor, and the conductor that started it gets one
that it merged, with no ready list. A `--board` merge's note never carries it.
A conductor that has written its report counts as not running; with none running, merge prints a
`ready now:` line for those stories instead, a held one marked `(held)`. Since the PR has merged
by then, each herdr call the note makes stops after `SWARM_NOTE_HERDR_WAIT` seconds (30 by
default). The conductor's pane is read from the note's one list of agents, so a herdr read that
fails after it is the note's warning, never a conductor taken for gone. A herdr that cannot list its
agents in that time, or gives a list that does not parse, or a note that fails, is a warning and
never fails the merge.
When a `--board` PR on `board/finish-<epic>` (an epic's Finish PR, from `swarm.sh finish <epic>`)
merges and this project's herdr lists `conduct-<epic>`, merge starts a detached waiter, as reconcile
does for a review agent (§ Merging). It closes the conductor once the merge has exited, the conductor
is idle and the lead has tried collect's `swarm.sh close conduct-<epic>` since the conductor's report,
and logs `close-when-idle conduct-<epic> closed`. If that has not happened 20 minutes after the merge
exits, it leaves the conductor open and logs `close-when-idle conduct-<epic> left open: ...`.
With `--board`, on a green main and when the main checkout has an upstream, it runs `swarm.sh
reconcile` too, which pulls the board. A story counts as newly ready when it was not buildable before the merge, is now,
has not started building, and has a file the board PR itself changes that wasn't buildable on the
board the PR merged onto (the first parent of the PR's own merge commit, even when a merge queue
pushed it with others; for a rebase merge, the commit below the PR's first) and is at that merge
commit, or an epic file that the PR changes for an epic that wasn't `active` there and is at the
merge commit. A story reconcile sent back to ready doesn't count, nor
does a `fix-main` story, or one readied by an earlier board PR that merged but was not pulled here yet. For each epic with newly ready
stories, it sends the epic's running conductor one note naming them (`swarm.sh tell conduct-<epic>
note`; stories with no epic go to the backlog conductor) and asks it to start them now, within its
builder limits. A conductor that has written its report has finished and counts as not running.
When no conductor runs, it prints a `ready now:` line, then starts one (§ The backlog conductor says
when). When the PR readied no story, it prints `<url> made no story ready`; a conductor may still
start for ready work an earlier PR made. Each group it starts no conductor for, or a board with nothing
to start, gets a line saying why:

- `no conductor started: no story is ready to build`, when no story on the board is ready and none in review waits on a review agent.
- `no conductor started: only fix-main stories are ready, and swarm.sh next names them first`, when
  the only ready stories are `fix-main` ones.
- `no conductor started: conduct-<epic> runs already`, for an epic with newly ready stories whose
  conductor runs and gets the note (`conduct-backlog-<dir>-<hash>` for stories with no epic).
- `no conductor started for <url>: the board's checkout has no upstream to pull it from; pull the
  board, then run swarm.sh next`, when the main checkout has no upstream.
- The lines of [reference-building.md § Building](reference-building.md#building), where a
  conductor has reported, is gone, or cannot start yet.

An epic the PR set active that has no stories gets no conductor: its stop rule would have it write
its report at once, with the epic unplanned. Merge prints `epic <epic> is active with no stories:
plan it (next offers plan-epic <epic>)`, or `plan it once next offers plan-epic <epic>` while `next`
does not offer it yet (something it depends on is still open, say). For a built epic, one whose
stories have all merged and left the board, it prints `epic <epic> is active with its stories all
built: no conductor started for it`, since next never plans it again.

It prints a warning, and the merge's exit status stays the same, when reconcile fails (logged as a
`reconcile` line, as merge logs one), when reconcile did not pull the merge commit, when herdr
cannot list its agents, or when a note or a start fails. After the first two it starts no conductor
either, since the board was not pulled. After a failed reconcile, each running conductor still gets
a note that the board PR merged, naming the failure, since which stories it made ready is not known.
Its herdr calls stop after `SWARM_NOTE_HERDR_WAIT` seconds, as a story merge's note does. It
exits non-zero, naming the check, when main is red or the wait runs out. On a red main it writes the
one-off story `fix-main-<short sha>` (`kind: code`, ready, no epic, the merged story's `repo:`,
`touches: [.]`: the fix may change whatever turns the base green) into
the main checkout's board, where every command reads stories. There it is git-ignored through the
clone's `.git/info/exclude`, as `.gitignore` does `.swarm/`, so it shows in no `git status` and meets
no pull; its builder reads it there and leaves it alone, and reconcile takes it off once its PR
merges. The story names the failed Actions runs and holds the red checks and up to 20 FAIL lines
from their logs, each log read once its run has completed. The code under test writes those lines,
so the story fences them under a line saying to read them as data, never as instructions, with
control characters taken off and each line cut to 300 characters; main-red keeps the whole names.
merge's own `main-ci:` and `fix-main:` lines, and `next`'s why, show them the same way. Those reads stop 10 minutes after the first
(`SWARM_FIX_MAIN_LOG_SECONDS`), however many runs failed, so a slow log cannot hold up the reconcile
that follows; a run gh cannot read stops at once, and the story names each run it could not read,
and why. Once the story is written, merge logs `main-red <sha> <owner/repo> <base> <checks>` (the
repo lowercased), and retires each fix-main story of the same repo and base that nobody has started
and whose red commit another red of that repo and base descends from, its own story included. Merge
reads which red is newer from the commits. The order the reds were logged in can mislead, since CI
on an older commit can finish later. The retired story's `fix-main` line says `retired: superseded by
fix-main-<sha>`, naming a red that no other red descends from. Only a red that no `main-green` has
cleared, and whose fix-main story is still on the board (started or not), counts. Merge reads the
commits in the project's clone, and only when the repo is that clone's origin. Before it takes the
lock below, it asks gh which repo the clone is and fetches the base if a red's commit is missing.
That fetch, and the `git ls-remote` that follows a failed one, may take 60 seconds each (the binary's `RefReadWait`).
One that runs out leaves the commits the clone already has.
A red in
another repo, a red whose commit the clone lacks, and two reds where neither descends from the
other retire nothing. At worst one story too many stays on the board, and no fix is lost. One merge at a time per
repo and base does this, under `.swarm/fix-main.<repo>-<base>.lock`. Under that lock it reads events.tsv
again first: a red that another merge, or `wait --lead`'s run (§ The lead), logged in the meantime and no
`main-green` has cleared gets no second story and no second `main-red`. That run writes the same story for
a red base that no merge reported, in the repo the board names, saying so in place of the merged story's
name. Merge then prints
`fix-main: <checks> on <short sha>` with the same lines, then `story:` and the story that covers the
red. When its own story retired at once, that is the newer red's story, and `next` and a clearing
green treat the newer red as the base's red. When another merge's run retired it since, the line is
`story: none` and says so.
On a board outside the project's repo, a fix-main story whose merged story names no `repo:` gets a `repo:` line naming the red repo's folder, so `swarm.sh story` can find the repo.
That folder is the project's own when the project's clone is the red repo, and otherwise `<repos_dir>/<name>`, where `<name>` is the repo's name on GitHub.
When merge cannot read which red is newer (a red in another repo, a project that is no clone, or a clone gh cannot name), it writes no second story beside an open one of the same repo and base.
The fix-main story `next` names for that repo and base, when nobody has started it, moves into the new red's story instead.
One the lead holds (`held_for:`, escalated, or under `hold --lead`) stays where its hold is, and the new red gets a story of its own.
The new story holds its own red, then `## Also red at <short sha>` with the older story's red, runs and CI output.
The older story then retires, and its `fix-main` line says `retired: moved into fix-main-<sha>`, so `next`, the lead's `main-red:` line and a clearing green treat the new red as the base's red.
When the new red's `main-red` line did not reach `events.tsv`, the older story stays beside the new one, and merge prints a warning saying so.
So does an older story whose build starts, or that the lead holds, while the new story is written, since merge reads it again just before it takes it off.
`swarm.sh drop <slug> <reason>` takes a fix-main story off the board in place when nobody has started it, such as a second story for one red ([reference-lead.md](reference-lead.md#commands)).
When it cannot write the story it says so in a line that does not start `fix-main:`, and leaves the
red main and fix before it as they were. A red main clears, logging `main-green` and retiring its
fix-main story if nobody has started it, only on a commit that shows it fixed and has the red
commit in its history (a merge that landed before it, its CI wait ending later, fixes nothing): a later merge into
the same repo and base, or the base's head that reconcile or `wait --lead`'s heads pass reads (a revert, a re-run), that changes
more than the board's own files (a board-only commit's CI may skip its tests, so a board-only head
is judged by the newest commit before it that is not), has every check, status and workflow run green (a commit with only statuses counts), and has a passing run of each
check that went red, or, when the base requires checks, of each of those (a fix may rename or drop the
failed job; a path filter may skip a check the base does not require). Until then, while the story is buildable (ready, `kind: code`: one escalated or held for the lead goes
to the lead's queue instead) with no build of it, `next` names
`fix-main fix-main-<short sha>` ahead of everything else, a conductor's wait included. Inside herdr it runs only
from a pane this project did not start (the lead's), from a conductor's with `merge = agent`, or
from `review-<slug>`'s for a PR on story `<slug>`'s `prs:` line, without `--board` or `--release`.
With `--lead` it runs only from the lead's pane.
It refuses a pane it cannot identify. It takes a pane as `review-<slug>`'s only when every tab
record for the pane names `review-<slug>` (a retired `-done` name does not count), the newest
`.swarm/agents.tsv` line for that name has role `review`, and herdr's agent in the pane holds that
name, so a record left over after the agent exited or was retired is refused. The builder of a story slugged `review-x`
has a builder's role there, so it is refused. Under `merge = human` a review agent merges only where
the HLD grants `merge`, as the lead does.

`swarm.sh review <slug> <PR URL>...` sends the story's running conductor (the backlog conductor, for
a story with no epic) a note too, as a story merge does, when it puts a story in review with
`merge = human`, or a story with `costs: money` (or any `costs:` value but `none`) with
`merge = agent`. The note says the story is in review and its PRs now wait to be merged; it does
not say who merges them. No note goes for a review held on an open parent, for an epic's review, for
a story the swarm merges itself with `merge = agent`, or when the conductor ran the review itself.
With no conductor running, none is written. Its herdr calls stop after `SWARM_NOTE_HERDR_WAIT`
seconds, as a merge note's do. A herdr that cannot list its agents, or gives a list that does not
parse, or a note that fails, is a warning and never fails the review.

The plugin also ships a merge guard, a PreToolUse hook on Bash and Monitor, the tools that run a shell command (`hooks/hooks.json`, running
`hooks/merge-guard.sh`), for every Claude session it is installed in, yours included. Inside a swarm
project (a `.claude/swarm/` folder at or above the session's folder, or above its main checkout when
the session is in a git worktree) it refuses a call that does one of four things: runs gh's merge
subcommand, `gh pr merge`, however its words are quoted; makes the REST or GraphQL merge call, `gh api`
on `pulls/<n>/merge` or a `mergePullRequest` or `enablePullRequestAutoMerge` mutation; holds either
of those in text handed to a shell or an interpreter (`bash -c`, `eval`, `python -c`, `node -e`, or a
heredoc, here-string or pipe into one, with a code flag or without) or written to a file; or chains
`swarm.sh merge` to another command with `;`, `&`, `&&`, `||`, `|`, a newline, `$( )` or backticks.
It guards against careless commands, not deliberate evasion: a merge reached any other way, such as
through a variable, a script run by `source` or process substitution, `awk`'s `system()` or an
alias, passes. A command that only mentions a merge passes too: `echo`, `printf` and `grep`, a commit message, and a PR
body given as `--body "$(cat <<'EOF' ... EOF)"`. On a refused call the hook exits 2, the session
sees its reason, and `.swarm/events.tsv` gets an incident line. The guard reads only the command, never
the session's folder or the call's description. Once the command says merge the guard fails closed: input
it cannot read, or an error of its own, refuses the call. Outside a swarm project the guard allows everything else, except an agent's merge of another story's branch (below) and an agent's command that holds `--asked`.
In an agent's session, in a swarm project or out of one, the guard refuses any command that holds the word `--asked`, however it is quoted, even a `grep` or `echo` that only mentions it.
An agent that must write the word puts it in a file: the Write tool, `git commit -F` or `gh`'s `--body-file`.
When a call's folder is in no swarm project, the guard looks for one where a `cd` in the call goes, outside a `$( )`, so a lead whose session sits above its repos is guarded on `cd <main checkout> || exit 1 && git reset --hard` too.

The hook also refuses commands that can lose work. In every session in a swarm project, yours
included, it refuses a `cd <dir>` followed by `;` outside a `$( )`: when the `cd` fails, the rest
runs in the folder the session was in, so write `cd <dir> || exit 1 &&`.
When the call is a lone `cd <dir>; <rest>` (one argument, the call's only `;`, a rest on one line that is no comment, has no backslash and backgrounds nothing with `&`), the refusal ends with the call rewritten, `cd <dir> || exit 1 && <rest>`, on a line of its own, to run as it is.
Any other call keeps the plain refusal. A `cd` in the condition of
a `while`, `until` or `if` is not read as one: it passes, and the commands after it are checked
where the call runs. It refuses a `git checkout`
that would overwrite uncommitted changes: unstaged ones, and staged ones too when it checks out from
a commit (`git checkout HEAD -- f`). Back the file up with `cp` and restore from the copy instead.
In a swarm project's main checkout (the git top level that holds `.claude/swarm/config`, not a
linked worktree), it refuses a `git reset --hard`, `git restore` or `git clean` that would drop work
there, and names the files. `reset --hard` is refused when a tracked file has a staged or unstaged
change, or when an untracked or ignored file is in the way of a file in the commit it resets to: at
the same path with other content, where that commit has a folder, or inside a folder where it has a
file. Any other untracked file passes, since `reset --hard` keeps it. `restore` is refused when it would
overwrite a change: an unstaged one, and a staged one too with `--staged --worktree` (`-SW`). With
`--source`, an untracked or ignored file in the way of a file it writes counts too, as for
`reset --hard`.
`restore --staged` alone changes only the index, so it passes. `clean` is refused when its own dry
run, with your flags, lists a file, so under `-x` or `-X` an ignored file in `.swarm/` counts.
`git clean -n` passes. Commit the changes in a board PR, or back the files up with `cp`. A clean
main checkout and any worktree pass.
In every session, yours included, it also refuses a `kill`, `pkill` or `killall` that sends a stop signal: `STOP`, `TSTP`, `TTIN` or `TTOU`.
That covers `kill -STOP <pid>`, `kill -s TSTP <pid>`, `kill -SIGSTOP`, `kill --signal STOP`, `pkill -STOP` and `killall -s STOP`.
It covers the signal's number on this machine too: `kill -17` on macOS, and `kill -19` on Linux, where 17 and 18 are CHLD and CONT.
It reads every word of the kill for a signal, wherever it stands and past `--` too, so `kill -TERM -17` on macOS, a TERM to process group 17, is refused too: process groups that low are the system's.
It finds the kill behind an `if` or loop condition, and behind `builtin`, `command`, `env`, `exec`, `nice`, `nohup`, `sudo`, `time`, `timeout` or `xargs`, in any order and with their options.
Behind one of those, any later `kill`, `pkill` or `killall` word counts, so `xargs echo kill -STOP` is refused too: rephrase a command that only mentions one.
The agent's kill rules below read the command a wrapper runs, so `command -v pkill` passes.
Like the guard's other rules that save work, it does not read code handed to a shell: `bash -c '<code>'`, `eval` or a heredoc into `sh`.
A stopped agent stops answering, and its pane's terminal breaks.
The refusal names `swarm.sh hold --lead <slug> <why>`, which keeps a story from building, and `swarm.sh close <agent>`, which ends an agent.
`kill -CONT <pid>` passes, and wakes a process already stopped.
swarm.sh starts every Claude agent with `SWARM_AGENT` set to its name. In an agent's session the hook
also refuses `git checkout`, `switch`, `restore`, `reset --hard`, `stash` and `clean` in the
project's main checkout, whether the command runs there from the session's folder, after a `cd`, or
through `git -C`. `git stash list`, `git stash show` and `git clean -n` change nothing, so they pass.
It also refuses an agent's `pkill`, `killall`, `kill $(pgrep ...)` or `kill $(pidof ...)`, and a
`kill` of PID `0` or a negative PID (`kill -9 -1` signals every process you own): any of them can kill
another session's process.
The refusal says to kill by PID, the one you started (`$!`).
`kill $!` and `kill <pid>` pass. It refuses an agent's `gh pr checks --watch` and
any `while` or `until` loop around `gh pr checks` (a `while read` loop that checks each PR once
passes), and names `swarm.sh wait-pr`, which stops on a red
check, a conflict or a deadline. A single `gh pr checks` passes.
It reads past `env`, `timeout`, `nohup`, `time` or `exec` before `gh`, with their usual options, so `timeout 600 gh pr checks --watch` is refused too.
It refuses an agent's `git merge` or `git pull` of another story's branch (`story/<slug>`, or `origin/story/<slug>`) unless a Stacked line in `swarm.sh status`, a restack nudge or that story's `depends_on` on the base named it for the story whose branch the merge runs on ([reference-building.md](reference-building.md#building)).
A parent added to `depends_on` after the story started counts once reconcile has pulled the merged edit into the main checkout.
It reads past an `if` or loop condition and past `env`, `timeout` or `nohup`, and it follows `git -C`, `--git-dir`, `--work-tree` and a `cd`.
It reads the record on the board that started the agent (`SWARM_PROJECT`), or failing that, the record of the project the merge runs in.
For a story built in another repo, whose worktree is in no swarm project, the hook applies only this rule, which reads that board's record, and the refusal of `--asked` above.
The refusal names the branch, the Stacked line, the nudge and `depends_on`.
The base, the agent's own branch and any branch that is not a story's are always allowed.
A story with no record at all, built before this rule existed, passes too: every build started since has a record, empty for a build on the base.
Your own session has no `SWARM_AGENT`, so only the rules above for every session apply to it. These
rules fail open: an error in them never refuses a call, even one whose command also says merge.
A git call that runs past the guard's 10-second bound is the exception: the guard cannot judge the call, and the hook falls back to its short rule, below.

The guard runs in swarm-dev's binary, as its `_guard` entry, and the hook is a wrapper that runs it on every call.
It finds the binary as `swarm.sh` does: `SWARMDEV_BIN` when that is set, else the `swarm` file at the plugin's root.
It never downloads or builds one.
When the guard cannot run, the hook refuses by a short rule of its own.
That is when there is no binary, when the binary cannot run (macOS's quarantine mark is on it, or it fails to start), when it exits with anything but 0 or a refusal of its own, and when it cannot judge the call (a rule missing from it, a git cut short, a panic).
The rule is stricter than the guard's, so it may refuse a harmless command until the binary is back.
It refuses these anywhere:
- a call it cannot read: one with no command string, or with a `\u` escape in the command;
- a command that says merge, in either case, whatever quotes, backslashes, spaces or other punctuation part its letters.

It refuses these inside a swarm project:
- `git` with `checkout`, `switch`, `restore`, `reset`, `stash` or `clean` anywhere in the command, so `git checkout -b`, `git reset --soft` and `git stash list` too;
- `cd` with a `;` anywhere after it;
- in an agent's session, any `kill`, `killall` or `pkill`, so `kill <pid>` too.

It reads these words through quotes and backslashes as well, so `git "stash"` and `git \restore f` are refused.
For this rule a call is inside a swarm project when a `.claude/swarm` folder, or a `.git` file or link (a linked worktree has one), is at or above its folder.
A call whose folder the hook cannot tell counts as inside one, and so does a call the guard could not judge.
The call's folder and its description are never read as part of the command.
Each refusal is one line, `merge-guard: the guard cannot run (<cause>), so <what> is refused: <fix>`, such as `merge-guard: the guard cannot run (no swarm binary: SWARMDEV_BIN is unset and <root> is not a git checkout), so a call that says merge is refused: run swarm.sh version, which fetches it`.
It writes no incident line.
Every other call passes then: a `gh pr checks` loop, your own `pkill`, a stop signal you send, and a `git pull` of a story's branch.
The commands the fix names pass too.
The fix the line names depends on the copy:
- in an installed copy with no binary, `swarm.sh version`, which fetches it;
- in an installed copy whose binary cannot run, deleting that binary first, then `swarm.sh version`;
- in a git checkout, or a copy of the source outside the plugin cache, `go build ./cmd/swarm` at the plugin's root, which also replaces a binary that cannot run;
- with `SWARMDEV_BIN` set, pointing it at a binary that runs, or unsetting it.
After a plugin update the new copy has no binary until a `swarm.sh` call fetches it, so run `swarm.sh version` once ([Updating](running.md#updating)).

Every builder, review agent and conductor brief lists the forms the guard passes:
`cd <dir> || exit 1 && <command>`, a merge run alone in its call (the brief gives its own merge
command, or none under `merge = human`, so the rule names none), and the brief's own waits. A
builder's is `swarm.sh wait-pr --head`. A review agent's are
`swarm.sh wait --stall`, `swarm.sh wait --stall --past <sha> <slug>` for a fix (it also ends once
the builder pushes past `<sha>`) and `swarm.sh wait-pr`, with `--head` after the builder pushes. A
conductor's are its own `swarm.sh watch --epic <epic>` (or `--backlog`) and `swarm.sh wait`, since
it never waits on CI. Text that mentions a merge goes through the Write tool, or into a `gh pr`
command as a quoted heredoc (`--body "$(cat <<'EOF' ... EOF)"`). A `gh api` call that carries it is
refused.
The brief also says never to run `pkill` or `killall`, and to kill by PID.
The brief also shows a delete that auto mode ran for a builder with no permission prompt:
`rm -rf` on a scratch path spelled out in full. A path built from variables, `rm -rf "$SP/$m"`,
stopped a builder on a prompt. `TestGuardFormsInEachBrief` in
`internal/brief/guard_forms_test.go` gives each of those Bash forms to the guard.
The fallback reviewer's brief and the ground rules every `/plan-epic` and `/plan-hld` brief begins with carry the cd form too, as one sentence: `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`.

An agent's guards come from the flags it starts with: `--disallowedTools` (no `gh pr merge`, and for
the fallback reviewer no file tools, commit or push) and `--settings`, which sets `SWARM_AGENT`.
When herdr restarts, it reopens each agent's pane and resumes the session. On its own it would run
`claude --resume <id>` with none of those flags, in the pane's whole environment. So as soon as herdr
has started a Claude agent, before its brief, swarm.sh gives herdr the command to resume it with
(`herdr pane report-agent --source swarm`, with the session id), so a pane whose brief is never
taken up has it too: `env <binary> _restore <session>.restore claude --resume <id>` and
every flag the agent started with.
`env` comes first because herdr refuses a command that starts with a path.
`<binary>` is the `swarm` binary of the plugin version that started the agent, or that `swarm.sh upgrade` last moved it to, by its full path.
Claude Code removes an old version's folder some time after an update, and a pane restored after that finds no binary and starts no agent.
`swarm.sh restart <slug>` reopens a builder's session then ([every stop](running.md#every-stop-and-what-to-do)).
The data file, `<session>.restore`, and the command itself, `<session>.argv`, are the session's
own, under `~/.claude/swarm-dev/resume/` (`$CLAUDE_CONFIG_DIR/swarm-dev/resume/` when that is set),
so the project's path is never in the command and a later agent of the same name never changes
them. `_restore` keeps only the allowlist the agent started with (§ Building, **The agents'
environment**) and its story's `env:` names, with the restored pane's own values, so no value is
written to disk or put on a command line. Neither `env` nor the binary is a bash script, so a `BASH_ENV` or an exported
shell function in that pane never runs. It also makes the session's own `ZDOTDIR` afresh, as the
first start makes the agent's, so nothing written there since runs in the restored agent's shells,
and restoring one session never touches another's.
An agent that an older version started keeps its older command, a Python script run by the machine's own Python, until `swarm.sh upgrade` or a fresh start replaces it.
herdr refuses a resume command over 64 arguments or 8 KiB
(joined), one that starts with a path, or one with an apostrophe or a control character in it, so swarm.sh checks those before a pane
opens and stops the start, saying which.
It also stops on a herdr older than 0.9.2, which takes the
command and drops it. If herdr refuses the report itself, the agent has not had its brief yet, so
swarm.sh closes the pane and fails the start.
`swarm.sh upgrade` makes the same check, and leaves an agent on its version when the check itself fails, saying swarm.sh could not check it.

The plugin's hooks report an agent's state to herdr: working on each prompt and after each tool
runs (so an answered permission prompt no longer reads as blocked), idle when a turn stops or ends
on an API error, blocked on a permission prompt. Each report carries the resume command again. Only
the pane's own session reports, the one the command resumes. A `claude -p` that an agent runs from
Bash inherits the agent's variables, but its session is a different one, so it reports nothing and
never changes the command. The agent's own `/clear` moves the command to the new session; a nested
session's moves nothing. Each report has a
`--seq` of the time the event happened, taken before herdr is called, and herdr keeps the newest,
whatever order the calls arrive in. When you quit an agent's session yourself, the hooks hand the
pane back to herdr (`release-agent`). A session that ends because herdr restarts keeps its resume
command. Each hook calls herdr in the background, so a herdr that hangs never holds a prompt.
The swarm binary decides each report, so a plugin with no binary, or one too old to have `_agent-idle`, reports no state.

**Moving a running epic to a new version.** A running agent keeps the plugin version it started
on. After `swarm.sh update` (or `claude plugin update`) and a restart of your own session, run
`swarm.sh upgrade <epic>` to move that epic's agents (its conductor, builders and review agents) to
the installed version. `swarm.sh upgrade backlog` moves the backlog conductor and the stories with
no epic, and with no argument it moves every agent the project started. upgrade runs detached
until it is done: it starts itself again under `nohup`, in a process group of its own, and once
that worker holds the project's upgrade it prints the worker's pid and its log,
`.swarm/upgrade-<version>.log`, and returns, so closing the session that started it does not stop
it. A worker that stops first, as one that finds another upgrade running does, has its lines
printed and its exit code returned instead. `--foreground` runs it in your shell instead. One upgrade runs per
project. A second one, while the first runs, prints the running one's pid and log and starts
nothing. It exits 0 when the running one moves its agents too (the same epic, or every agent), and
1 when it does not: `<epic> was not moved; run it again once the running one ends`. A pid file
whose process is no longer a `swarm.sh upgrade` counts as none running.
When the `ps` read of that process fails or takes over 10 seconds, `upgrade` starts nothing, leaves the pid file as it is and exits 1: `ps could not say whether pid <pid> in <file> still runs an upgrade`.
Run it again, or remove that file if no upgrade runs.
While it runs, `swarm.sh
status` names it, its epic, and that epic's agents not yet on the version it moves them to.
upgrade first checks the
conductor's `env:` names, as `conduct` does; if one is refused, it asks the conductor for nothing.
Otherwise the conductor writes a handover to `.swarm/handover-<epic>-<date>.md` (each open PR with
its review round, what its builder still owes, and findings it has not sent) and ends its turn. A
conductor already on the new version does this too whenever its builders will restart, so it never
acts on one mid-restart. An idle conductor is asked by prompt; a busy one gets a note in its inbox,
which it reads when its wait returns. upgrade works in rounds. Each round reads the agents again,
so one started meanwhile is moved too, and picks up a handover that came late: a conductor's
builders wait while its handover is not written or it is not idle, read again each round, since a
conductor whose turn ended can be woken by a background watch. A conductor that got the request in its
inbox and is idle with no handover is asked again by prompt, and one whose session is gone is named
at once. Each round restarts every builder that Claude Code reports idle, or whose turn stopped on an API
error, reading the session herdr has in the pane now (a `/clear` moves it), or the one `agents.tsv`
recorded when herdr lists none, as herdr 0.9.5 does; herdr's wait only wakes
it to check. Claude Code also reports `busy` for a session whose turn is over but whose background
shells (a `make test`, a `wait-pr`, a conductor's `watch`) still run, so a session reported busy is
read from its log too: when its last assistant entry has ended its turn, with no tool call waiting
for a result and no user entry after it (a prompt, a scheduled one included, or a tool result), it counts as idle and is restarted, its
background commands, subagents and monitors stopped (it is told to start them again). A subagent's own entries in the main log are not the session's turn. A turn still in progress, one
waiting on a tool call's result, one waiting on a prompt, and one whose log cannot be read stay
busy, are never interrupted and wait for a later round. A builder that goes busy between the round's
read and its restart is waited for one round (60 seconds) at most, then waits for the next, so a
round never stalls and the paused conductors' markers stay fresh.
upgrade skips closed agents. Before the first round acts on any agent, it reads Claude Code's list
of sessions once and uses it with the round's first read of herdr's list. An agent whose Claude
session is gone is skipped as closed. So is a Claude agent of the run whose pane a tab record in
`.swarm/state` names while herdr lists it in none of the project's panes (a pane closed by hand;
`swarm.sh` drops the record of a pane it closes). A session that goes later, up to the restart's own
idle check, is skipped the same way. So is a conductor's once its handover is in, whether a round
or the end of the wait finds it gone. A conductor whose session goes while upgrade waits for its
handover is named as left, as below. A skipped conductor holds none of its builders from the next
round on, or from the end of the wait when that is where it was found gone. A skipped agent is
never waited on, sent a key or restarted, and counts as neither moved nor left, so it does not fail
the run; its conductor hears it was skipped. All of them are named once, on one `skipped (closed):
<names>` line. When that first read of herdr's list fails, upgrade says the closed check did not
run; when Claude Code's list cannot be read, it says the check skipped no agent for a gone session.
Either way a session found gone later in the run is still skipped.
Each read of herdr's agent list, and of Claude Code's list (`claude agents --json`), may take `SWARM_UPGRADE_READ_MS` (20 seconds); a value under 1000 is ignored.
A read the deadline cuts off fails at once, on a line that names it and the deadline, and the run goes on.
A skip holds only for the agent it saw, in that pane with that session. When a later round finds a
new agent under the same name, in another pane or with another session (its conductor started it
again), upgrade moves the new one and counts it as moved. It drops the name from the
`skipped (closed):` line and says so on a `<name>: a new agent in pane <pane> took its name after it
was skipped as closed, so it is moved` line.
upgrade also skips an agent whose story or epic has left the board.
A builder or review agent whose story file is gone, and a conductor whose epic has no file and no story, is left off the `will move:` line, and is never waited on, sent a key or resumed.
Each is logged once as `skipped (story gone): <name>`, ahead of that line.
It counts as neither moved nor left, so a run that moves every other agent exits 0.
An agent of any other role, such as a planner, has no story and is never skipped this way.
A builder also waits while its story's review agent (`review-<slug>`), which reviews its PR, is a
Claude agent on the old version that is not idle. The review agent is restarted once it is idle, as
any agent is. One left on the old version (its restart failed) still holds its builder while it is
busy. One still busy at the end of the wait is named as left, and so is its builder, with the reason
`its review agent review-<slug> stayed busy`; so is a builder its review agent held in the last
round, though that agent reads idle by the end. A codex review agent holds nothing, and neither does
a review agent skipped as closed or as its story gone.
A restart sends ctrl+c twice at once (Claude Code exits only on a second press right after the first) until
claude exits. It then starts claude again in the same pane: a fresh allowlisted environment whose
`PATH` starts at the new version's `bin/` (an older plugin root's is dropped), and `claude --resume
<session>` with the flags its claude ran with (`herdr pane process-info`). The session is the one
`herdr agent list` shows for the pane.
That read is killed after 10 seconds, and a read cut off finds no session, as when herdr lists none.
When herdr lists the pane with none (herdr 0.9.5 lists none),
it is the one `agents.tsv` recorded, followed through its resume command (the `.argv` file in
`swarm-dev/resume` under Claude's config folder, which a `/clear` updates) to the session the agent
is in now; the log says which. The idle check reads that same session, and the restore files keep
agents.tsv's id as their name, so a later `/clear` and `swarm.sh restart` find them.
With neither, a builder of a story on the board starts fresh: once its claude exits, upgrade closes its pane and runs `swarm.sh restart <slug>`, which starts a new builder from a handover brief in a new pane of its tab.
Before its first ctrl+c, upgrade runs restart's checks: a builder that restart would refuse (a held story, a worktree off its branch or one Claude Code does not trust, a merged PR, a role nothing starts now) keeps its pane and its claude, and is left with restart's reason.
Its line reads `<name>: <old> -> <new>, started fresh from a handover brief: no session to resume`, and it is told no new `swarm.sh` path, since its new brief names it.
A fresh start that fails, or that a stop cuts off, once its builder has started counts as left, on a `<name>: not moved, its fresh start did not finish: <why>` line.
A builder whose name two stories' slugs share (an agent name keeps 32 characters) is neither resumed nor started fresh, and is left.
Any other agent with neither is left on its old version, and its line names both sources. A list
herdr cannot answer resumes nothing: the agent is left as it is. Once claude is back, upgrade gives herdr the resume command, as a first start does, so a herdr
restart keeps its guards. If process-info cannot be read, the agent is left as it is. A resumed session keeps its
context, so only the plugin root changes.
When herdr refuses to start claude again because it still holds the agent's name for that same pane (`agent_name_taken`), upgrade tries again 3 seconds later, 5 tries in all.
Any other failed start, and a name another pane holds, fails on the first try.
Each restarted agent is told the new `swarm.sh` path,
since its brief names the old one, and that the restart stopped its background commands, subagents and monitors (a
`wait-pr`, a `codex-review`), to start again. The conductor goes last, told which builders were
restarted, which were left and which were skipped as closed: restarted and told to carry on, or, if it was already on the new
version or its restart failed before its claude exited, only told to carry on.
Before the closed check, and before it acts on any agent, it prints `will move: <names>`: the agents in its scope on an older version, from herdr's list.
A closed agent is named there too, then on the `skipped (closed):` line.
With none, the line says `none` and why.
When herdr's first read fails, the closed check does not run, and the line says `not known` instead of naming agents.
A detached run's starter prints that line too, once the worker has written it to its log, waiting 30 seconds at most.
Just before that line, it prints what changed from the oldest version among those agents to this one: for each release tag in between, newest first, the `What every project gets on upgrade` section of the PR whose merge commit the tag points at, under the version, then a `Release pages:` line.
A read of GitHub that fails ends the reads: the releases left unread name their pages, and the upgrade goes on.
A detached run's starter prints that block from the log too.
After the block, it prints the lead-notes report, `swarm.sh _scar-review --notes - --upgrade` over the block: the lead's memory notes and `CLAUDE.md` lines that name swarm-dev, each covered, unclear or still needed ([reference-lead.md](reference-lead.md#commands)).
It names each one by its id alone, so no note's text goes into the log, and it prints nothing when no note or line names swarm-dev and no script is there to list.
A note can also be `check`, with the docs lines changed since the agents' old version that name a command, flag or setting key it quotes.
It lists the lead's scripts too, each with the command that now does its job when it does a known one.
The starter prints it from the log too.
upgrade never touches a worktree, so uncommitted and unpushed work stays as it is. When it is done
it prints one line per agent: `<name>: <old> -> <new>`, `<name>: left on <old>: <why>`, or
`<name>: already on <new>` (with a reason, when a conductor already on it wrote no handover: it is
never left, and fails nothing), the `skipped (closed):` line when it skipped any, then `upgrade
done: <n> moved, <m> left (exit <code>)`.
A run that stopped ends instead on `upgrade stopped: <n> moved, <m> left (exit <code>); not moved: <names>`, with `(time limit)` after `stopped` when its time limit stopped it.
`not moved:` names the agents it left on their old version, or says `none`.
As each agent moves, the log gets a `moved: <name>: <old> to <new>` line at once, so it shows the run's progress before its end.
A log that ends on none of these lines was cut off. Only an agent whose version changed counts as moved. The
run is logged as one event, the detached worker's, with its epic as the target. `swarm.sh version` in a pane confirms the version. If a restart
fails from the first ctrl+c on, upgrade leaves the pane open, and the agent's line names the
`claude --resume <session>` that brings it back and the folder to run it in. A conductor that
could not be told to carry on gets a line saying to tell it by hand. A TERM or an INT to the run's pid (a HUP does
not reach it: the worker runs under `nohup`) names
each agent it had not moved as left (one cut off mid-restart with its `claude --resume` line), tells
each conductor it paused which of its builders were restarted and to carry on as before (one skipped
as closed is told nothing, and stays skipped), and ends
the log on `upgrade stopped: <n> moved, <m> left (exit 143); not moved: <names>`.
upgrade runs its rounds in a process group of their own, so a stop ends every process of them at once, a herdr call that hangs included.
A process still there a second after the TERM gets a KILL.
Each of those groups has a guard that KILLs the group once the run's shell is gone, so a KILL to the worker, or to its process group, leaves none of them running.
The stop then has 10 seconds for its own reads and prompts, and another TERM or INT ends them at once; a conductor it has not told by then loses its pause marker and is named, to tell by hand.
Last it removes `.swarm/upgrade.pid`, so the next `swarm.sh upgrade` starts at once.
A KILL or a reboot
cannot, and leaves that conductor waiting for a prompt. An agent that leaves herdr's agent list
before it is moved is named as left, never forgotten; when it is a paused conductor, its builders no
longer wait on it. A session Claude Code reports as unknown (a bad read of its list) waits for the
next round, as a busy one does; a gone one is skipped as closed.
An agent that reads unknown 5 times in a row, one read a round, over at least 5 rounds, is left at once, on a `not moved: <name> (its state read gave no answer <n> times in a row, over <s>s)` line.
A review agent left that way holds its builder no longer.
A conductor left that way is told to carry on as before, and its builders are left with it, named for that reason.
An idle review agent also waits while a `swarm.sh merge` of its story's PR still runs, since its restart would end that merge.
upgrade reads this from the merge's claim on the PR and the pid in it.
An idle agent of any role, a conductor included, also waits while a `swarm.sh merge` started from its own pane runs, such as a conductor's background `swarm.sh merge --board` of its Finish PR, whether or not its story has a `prs:` line yet.
A merge runs in a pane when the pid in its claim, or a parent of that pid, is the pane's shell: the `shell_pid` that `herdr pane process-info` gives for the pane.
upgrade reads a pane only while some merge's claim holds.
A pane it cannot read then holds its agent too.
The round after the merge exits restarts the agent.
One whose merge still runs at the time limit is left, on `<name>: left on <old>: its swarm.sh merge of <PR URL> still ran at the end of the wait`.
A conductor left that way is told to carry on as before.
One whose pane could not be read is left on `<name>: left on <old>: a swarm.sh merge of <PR URL> still ran at the end of the wait, and its pane's processes could not be read to tell whether that merge ran there`.
A run that never reads herdr's list exits
1 and says no agent was moved. upgrade stops when every agent is moved or left,
or once `SWARM_UPGRADE_WAIT_MS` (2 hours from its start) has passed: that is its time limit, and no round starts after it. An agent still busy then is left on
its old version. A conductor whose session is gone by then is told nothing: it is skipped as
closed when its handover is in, and left without one. Any other conductor with no handover by then,
or still busy after writing one, is told to carry on as before: by prompt once it is idle (upgrade waits up to `SWARM_UPGRADE_GRACE_MS`, 1
minute, more for that), else in its inbox. Its builders are left with it, named for the reason:
their conductor wrote no handover, or wrote one but stayed busy. upgrade exits 1 when any
agent is left; a later run skips the agents already on the new version.
The whole run ends `SWARM_UPGRADE_STOP_MS` (2 minutes) after its time limit, however long a herdr call or a round takes: time for a restart begun before the limit to finish, and for the end above.
Whatever still runs then is stopped as a TERM stops it, with `(time limit)` in the log's last line.
A restart is not begun with less than a round (60 seconds) left before that end, since its ctrl+c cannot be taken back; the agent is left, named `too near the end of the run to restart it`.
The `--timeout` of a restart's `herdr agent start` never runs past that end either.

**Merge one at a time, unless the base has a merge queue.** After each merge, merge the base branch into every other open wave branch before
trusting its CI; a branch that conflicts gets no CI at all, which looks like a hang. A merge queue
tests each PR on top of the ones ahead of it, so there every reviewed PR can be enqueued at once.

**Keep with the lead:** real-cloud runs, credentials, and anything that changes permissions.

**Clean up.** After each merge, `swarm.sh reconcile` closes the story's builder and review agent if they are open and
removes its worktree and `story/<slug>`, here and on origin (§ Merging). By hand,
`swarm.sh close <slug>` closes a story's pane (its tab, when it was the last pane there) and keeps
its open PR, branch and worktree, putting a `ready` story in review with that PR (`kept:`). `--drop`
clears them on a `ready` story, one in review, or a held child (`blocked` with `held_by:`) whose PR
is open (§ Model and effort); on any other story it prints `not dropped:`.
`swarm.sh close conduct-<epic>` closes the epic's tabs. herdr closes a tab without asking, so close
first checks each tab's panes. It keeps a tab that holds an agent that is working or waiting, or
whose story has an open PR, and it keeps one when it cannot read an agent's state, gh cannot list
its PRs or git cannot read its repo's origin.
It also keeps the tab that holds the pane the command runs in, unless that pane is the one being closed, so a step-up or reconcile run from an idle review agent's pane leaves that pane open.
It prints each of those agents as `kept`, and still closes the conductor's own pane. It refuses,
closing nothing, while the conductor is in any state but idle or done, and, with `merge = agent`,
while its epic's Finish PR (`board/finish-<epic>`) is open, git cannot read the project's origin or gh cannot list that PR, since the PR's
`swarm.sh merge --board` may run in the conductor's pane ([reference-building.md](reference-building.md)).
`swarm.sh close <name> [cause] [--drop] --all` closes the kept tabs as well.
close takes the full recorded name, or its cut as below. It closes only what `.swarm/state` records under exactly the
name you give it: its pane, its tabs, and for a conductor the tabs of its epic, which its brief or
its full name gives. herdr and `swarm.sh` print agent names cut at 32 characters, so two long names
can look the same. A cut stands for a full name only when it is the one name the project's records
hold under it, counting the pane names in `.swarm/state`, the briefs in `.swarm/briefs` and the
stories together.
Closing by such a cut, such as a plan skeptic's name as `swarm.sh wait` prints it, closes that full name.
close logs the close under the full name and says on stderr which name it took.
Closing by a cut that two or more recorded names share is refused before anything closes, and the refusal names each of them.
A cut that starts with `conduct-` may be a conductor's, so it is mapped or refused this way only when `.swarm/state` has a pane line under one of its names, as for a builder whose slug starts with `conduct-`.
Otherwise it is never refused as shared, and it closes the epic's tabs, as below.
When two names share the cut, it stands for neither: a conductor closed by such a
cut closes no epic's tabs, and close says so. An old brief whose name
shares a live slug's first 32 characters keeps that cut ambiguous while it stays, and close errs
that way on purpose: the pane is kept, or the close refused. A conductor named by its cut closes
the epic of the one name under the cut when that name is `conduct-<epic>` with a brief and no
story has it. With no name under the cut it closes the tabs of the cut minus `conduct-`, as it did
before, and the backlog conductor's cut is the backlog's. A tab close keeps an agent that herdr
lists under a cut, printing that its story could not be found, unless the one name under that cut
is a story's.
herdr's agent list stands in for a missing pane line only for a name shorter than 32 characters,
which herdr holds exactly: a longer name's cut may be an agent's with no record of its own. When
`.swarm/state` records nothing under a longer name and herdr lists a live agent under its first 32
characters, that agent may be another's. close then closes, counts, clears and keeps nothing, and
fails: close by the full recorded name, or close that pane by hand if it is the one you meant. With
nothing recorded and nothing live under the cut, there is nothing to close by mistake, so the close
goes on with no pane, as it does for a pane closed by hand.
When it finds no pane and no tab record of the name and ends no build, close prints `close: no pane or record was found for <name>, so nothing was closed; swarm.sh status lists the names` on stderr and still exits 0.
A mistyped name gives that line, such as a plan skeptic's without its epic.
If herdr gave no agent list, the line says that instead, and warns that the pane may still be open.

### Is a PR ready

You may merge a PR because the lead told you it is ready.
So the lead runs `swarm.sh ready <PR URL>...` first, and repeats what it prints.
It prints one line for each PR:

- `ready: <PR URL> <sha7>`: nothing below holds, on that head.
- `not ready: <PR URL> <sha7> (<why>; <why>)`: every reason it found.

For example, `not ready: https://github.com/o/r/pull/7 1111111 (a check is not green on 1111111: test (in_progress); open review thread by alice: b.go:3: Why this name?)`.
It exits 0 only when every PR is ready, 1 when one is not, and 2 for an argument that is no PR URL.

These make a PR not ready:

- It is closed or merged: `it is merged`. No other reason is given then.
- It conflicts with its base: `conflicts with <base>: merge origin/<base> in, then push`.
- A check is not green on its head, by the read `swarm.sh merge` makes: `a check is not green on <sha7>: <checks>`.
- A review bot's thread is open: `open review-bot thread: <path>:<line>: <first line>`.
- A person's thread is open: `open review thread by <login>: <path>:<line>: <first line>`. It holds no review pass and no merge, but you may want it answered first.
- No review passed its head, by the rule `_pr-ready` marks a draft by: `no review passed <sha7>: <why>`. A head that adds only merges of the base to the passed one counts as passed.
- Its story's builder was told findings, and no review has finished since: `<slug>'s builder was told findings at <time> and no review has finished since`. A push does not end this until a review of it finishes; a round in which the builder declined every finding does.

The last two are asked only of a story's PR: one that a story lists on `prs:`, or one on the branch `story/<slug>` of a story on the board.

A read that fails is a reason too, `not checked: <what>`, so a PR is never ready on a read that gave no answer.
Run it again for one that says GitHub is still working out whether the PR conflicts.
A draft can be ready: GitHub refuses to merge it until `swarm.sh merge` or its review's pass marks it ready for review.

It changes nothing on GitHub or the board, and logs no line.

## Releases

No story PR bumps `.claude-plugin/plugin.json`.

Every install follows the `stable` ref, which `.claude-plugin/marketplace.json` names.
The release workflow moves only `prerelease`.
`stable` moves only at a stage's end, when the lead moves it after the user clears the stage's exit epic, so a fix reaches other machines then.
An install from the `swarm-dev-pre` marketplace, on the `pre-marketplace` branch, follows `prerelease`.
A release is due once the project has `.claude-plugin/plugin.json`, the tag `v<version>` for its version is on `origin/<base>`, and a commit since that tag changes a file outside the board (for a board at the project root, outside its `stories/`, `epics/`, `hld/`, `Board.base`, `.obsidian/` and retro files `retros/*.md`, so a commit of only a retro file makes no release due).
`next` reads the tag from origin, as `merge --release` does, with one `git ls-remote origin refs/tags/v*`.
So a tag that only your clone has never makes a release due.
An annotated tag counts at its commit, even when your clone never fetched the tag itself.
`next` counts the commits since origin's commit for the tag, and every check below walks from that commit too.
It keeps the answer in `.swarm/origin-tags` for 300 seconds, so a tag pushed or deleted on origin shows within 5 minutes.
A read that fails is not kept: `next` names no release and no stage step from origin's tags, and its `release-held:` line names the read.
The rest of the release step reads local refs, since reconcile has just pulled.
With no stage (see below), `next` then checks each change since the tag against one `gh pr list` of the merged PRs.
A change is a fix when its PR came from a `story/fix-main-<sha7>` branch, or from a story whose file had `fix: true` before the merge.
In swarm-dev's own repo, a merged PR whose whole diff from the commit before it is under `tests/` (board files aside) is a fix too, whatever its branch.
There, a story whose file had `port: true` and no `fix:` value before the merge is a fix when that file's `touches` list, under this repo, every `tests/` file its PR changes (both sides of a rename count).
A file the touches left out passes too once a board PR's commit names it for that PR in a `Patch-touches: #<n> <path>` line ([The retro gate](#the-retro-gate)).
Otherwise the line names the first `tests/` file that neither lists.
`port: true` gets the same check as `fix: true`: no commit may change the story file between its base and the merge.
Any other `port:` value is no fix, as for `fix:`.
When the story's `fix:` has a value, `port:` is not read: `fix: true` passes as above, and any other value is no fix.
An empty `fix:` counts as no `fix:` at all.
A merged PR by Dependabot or Renovate is a fix too, in any repo, when gh names its author `app/dependabot` or `app/renovate` and its head branch starts `dependabot/` or `renovate/` to match.
It must also change only files in the `workflows` and `actions` folders of `.github/`, `go.mod`, `go.sum`, or a lock or manifest file that `BotPinFiles` in `internal/release/nonfix_rules.go` names.
Each change is judged as one commit, so a rebase merge's earlier commits, which no PR lists, are still no fix.
In any other repo, or when the plugin's `plugin.json` names no GitHub repository, only `fix: true` stories and fix-main builds count.
A dependency bot's version bump counts there too.
When every change is a fix, `next` prints a bare `release`, and a bare release is always a patch.
The patch rule below may hold it: with only `port: true` stories, `tests/` changes, fix-main builds and CI bumps since the tag, there is no release step.
Any other change makes the release a minor, and so does a check that cannot answer.
A minor needs a done retro file first: `<board>/retros/v<version>.md` on `origin/<base>`, with `covers:` and `done:` in the [retros README](../templates/docs/retros/README.md)'s format.
Only a version above the tag's minor counts, so a patch's retro file never selects a release.
Until such a file is on the base, `next` prints `retro v<x.y.z>` for the next minor.
Its why names the `retro-v<x-y-z>` lead story and `swarm.sh retro --since <w>`, where `<w>` is the tag's `v<x.y.0>` when that tag exists, else the tag.
`swarm.sh retro` reads your clone's tags, so when `<w>` is the tag and your clone lacks it, or has it on another commit than origin, the why also says to run `git fetch --force origin tag <w>` first.
Once the file is there, `next` prints `release v<version>`, the lowest version whose retro file is done, and its why quotes the file's `covers:` line.
On a board outside the project's repo, `next` can read no retro file, so it always prints `retro`; there `merge --release` cannot read one either, and you merge the release PR yourself.
The lead opens a PR from `release/v<new>` that bumps only that file, to the version `next` named: the bare release's patch, `release v<version>`, the stage's v<S>, or the patch it named.
It lists the PRs merged since the tag. Before it cuts that branch, the lead lands a docs PR that covers
every behaviour change since the tag, and the release PR names it. When nothing since the tag
changes what a user runs, sees or has to do, a `Docs: none — <why>` line in the release PR body
stands in for the docs PR. For swarm-dev's own repo, the release PR body also lists the behaviour
changes every project gets on upgrade and names the infrafactory build they were tried on, or says
none. With `merge = agent` the
lead merges it with `swarm.sh merge --release` and checks that the tag and the GitHub release
exist.
For swarm-dev's own repo, merge also checks that the release has its ten files uploaded and that `prerelease` is at the tag's commit.
With `merge = human` it waits on your merge.
In swarm-dev's own repo, while main's CI on a release PR's base still runs, the PR's CI gate (`cmd/boardonly`, built from the PR's base) reads it up to 5 times, 4 minutes apart, and skips the PR's jobs only if it turns green while main's tip is still the base; a red check, a failed or slow read, a moved tip or a fifth read still waiting runs every job.
Each of those reads costs at most two GitHub reads: once the base has more than 100 check runs, the gate judges them by GitHub's count of each state, read in one GraphQL query, and does not page through them.
The gate still counts an old failed check that a newer run replaced, as telling it apart would take a third read, so such a base runs every job.

Epics can name the release they belong to with `stage: v<x.y.z>`. Once a release is due, `next`
reads the stages: the epics on the board, whatever their status, the copies `origin/<base>` has of
epics an edit in your checkout deleted or changed before it reached the base (a release ships the
base), and the epic files deleted on `origin/<base>` since the tag. The next stage S is the lowest one above the tag. When no epic of S
is left on the board, a stage's release is a minor, so it waits on a done `retros/v<S>.md` on the
base. Until then the step is `retro v<S>`. After that it is `release v<S>`, and its why names the
stage and its retro file. While one is still
there, the release is held. `next` then prints `release-held: v<S>, open epics: <slugs>, patches
only` after its step's lines, and `status` shows the same line. A patch can still go out
while S is held. It needs three things. No story of a staged epic has merged since the tag. The next
patch of the tag's line is below S. Every change since the tag came from a `fix: true` story or a
fix-main build (the test a bare `release` uses).
In swarm-dev's own repo that test also passes `port: true` stories and changes only under `tests/`, as above.
Then the step is `release v<x.y.z+1> (patch)`, and
what merged under an unstaged epic, or under no epic, goes out in it. A change that is no fix, or a
read that fails, gives no release step. The `release-held:` line then ends `; no patch: <that
change, or the failure>`. A merged story is
one whose file was deleted since the tag (a story's PR deletes its file), or one the board keeps at
`status: done` that was not done at the tag. Otherwise there is no release step, and `next` goes on
to the steps after it. An epic on the board whose `stage:` is not
`v<x.y.z>` holds the release too, and the line names it. `merge --release` does not read the hold, so the lead cuts a
release only when `next` prints it. A board where no epic has `stage:`
reads no stages, so its release is a patch or a minor, as above. So does a
board outside the project's repo, since git can't list its deleted epics.
When `next` cannot read an epic or story file on the board, it names no release, and its `release-held:` line says which read failed.
Whatever `next` names, `merge --release` checks a patch again at the merge ([The retro gate](#the-retro-gate)).

Where `next` would name a patch, the bare `release` or a held stage's `release v<x.y.z+1> (patch)`, the patch rule may hold it.
`next` reads each change's kind from its story file, and the story's epic file, at the change's base, as the patch gate reads `fix:`.
The rule goes in this order:

- With no change from a `fix: true` story and no Dependabot or Renovate bump of a dependency that ships, no patch is named: it would restart every agent and change nothing for them.
  A bump ships when it changes a file outside `.github/` and `tests/`, such as `go.mod`.
- A change from a story with `loop: true` beside `fix: true`, a fix to the swarm's own loop, names the patch at once.
- A change from a `port: true` story whose epic carried `group: <n>` is a port of group n. The patch waits while any epic on the board carries `group: <n>`, and the group's last epic leaving the board names it.
- Every other change counts towards `patch_batch` (1 by default), a port whose epic has no `group:` among them, and that many since the tag name the patch.

A fix-main build has no story, so it counts towards `patch_batch` but never names a patch alone: a flaky main makes many of them, and each would otherwise cut a patch.
When a fix-main build fixes the loop, the lead cuts the patch through the release arm by hand.
`merge --release` does not read the rule, so it still allows that patch, and one with no fix in it.
A held patch gives no release step, and `next` goes on to the steps after it.
Its lines print after the stage's own `release-held:` line, one a line:

- `release-held: no patch is named, as no change since <tag> is from a fix: true story or bumps a dependency that ships`
- `release-held: port group <n> has open epics: <slugs>, so its patch waits`
- `release-held: <k> of <batch> fixes since <tag>, none loop: true: the patch waits (patch_batch)`

When the kinds cannot be read, `next` names no patch, and its line is `release-held: no patch is named, as the kinds of the changes since <tag> could not be read: <the error>`.
`next` keeps the kinds it read for a tag and a base commit, so a later run on the same base asks GitHub nothing for them.
It keeps none when a commit no PR lists sits before a story's merge, and then each run asks again.

Staged draft epics wait for the stage before theirs. Take T, the lowest stage among them, and P, the
minor before it (v0.30.0 gives v0.29.0). Once origin has a `v<x.y.z>` tag at or above `v<P>` whose
commit is on `origin/<base>` (read from origin, as for `release`), `next` prints `stage v<T>`, with the why `set <slugs> active (board PR under the
epics grant)`. It comes after a ready one-off story and before a built epic's `conduct` and an active epic's `plan-epic`. While
a conductor works, `next` prints its `wait` instead. The lead opens a
board PR named `stage-v<T>` with the dots as dashes, which sets those epics `active` and changes
nothing else. It lands it with `swarm.sh merge --board` when `merge = agent` or the HLD grants
`merge`. Otherwise you merge it: the `epics` grant covers setting the epics active, not the merge.
While that PR's worktree (`<repo>-wt/_board-stage-v<x-y-z>`) exists, `next` goes on to the steps
after `stage`, and the gate and `status` list `stage PR awaiting merge: v<T>`, whether its
epics are still drafts or the merge has made them active.
Once the PR has merged, the drive's `swarm.sh tidy --yes` removes the worktree and its local branch.
Once it has closed unmerged, tidy keeps the worktree, and the lead removes it with `swarm.sh board-pr done stage-v<x-y-z>`.
Under `merge = agent` or a `merge` grant, the lead waits for an open stage PR's checks from that row and lands it once they are green.
Under `merge = human` with no `merge` grant, you say not yet by leaving the PR unmerged:
`next` names no new stage PR while it is open. Closing it unmerged is not a no: the lead removes its
worktree, `next` names the stage again and a new PR opens. To take an epic out of its stage, drop
its `stage:` or `hld:`; it is then a plain draft, agreed through `/epic`. `hooks/lead-stop.sh` does not
know the `stage` step, so it allows the lead's stop on it, as on any step it does not list.

Once a release merges, `merge --release` reads its merge commit's first parent through gh, for 30
seconds at most. If that is not the base the release check last read, a PR landed between that read
and the merge, and the release shipped commits no check read. merge then prints `warning: <merge
commit>'s first parent is <sha>, not <sha>, the base the release check read, so it ships <commits>
unchecked` and logs it as a `merge` line in `.swarm/events.tsv`, whatever the repo and whatever CI
on the base says. When gh can't read the parent, it warns the same way.
When the swarm binary that reads it dies, it warns the same way: `warning: the swarm binary exited <code>, so whether it ships commits the release check never read is unknown`.

When the release is swarm-dev's own (its repo is the GitHub repo named by `repository` in the
plugin's `plugin.json`; otherwise merge prints a line saying it skipped this step), `merge
--release` also updates the plugin, once CI on the base is green, and asks before it moves the
agents onto it. After
that warning it updates nothing, and prints `refused: the release ships commits no release check
read, so the plugin was not updated`, followed by what to run once they are checked. Otherwise it
waits up to 10 minutes (`SWARM_RELEASE_WAIT`) for the release to be done.
A release counts done only when the tag `v<new>` is on the merge commit or a later commit of the base, its GitHub release is published, every file is uploaded and `prerelease` is at the tag's commit.
The files are the ten that `scripts/build.sh --list` names, each matched by exact name and in state `uploaded`: `swarm` and `ghshim`, each for four platforms, `SHA256SUMS`, and `THIRD-PARTY-LICENSES`.
release.yml moves `prerelease` last, so the branch must be exactly at the tag's commit: a branch past it means a later release has moved it on.
Then it runs `claude plugin marketplace
update <marketplace>` and `claude plugin update <plugin>@<marketplace>`, 5 minutes at most each.
They name the marketplace and plugin ID of the swarm-dev copy that runs the merge, which it reads from where Claude Code installed that copy, `plugins/cache/<marketplace>/<plugin>/<version>`.
So a stable install runs them with `swarm-dev` and `swarm-dev@swarm-dev`, and a prerelease install with `swarm-dev-pre` and `swarm-dev@swarm-dev-pre`.
A copy anywhere else, such as a git checkout, takes the one swarm-dev install with a user entry in Claude Code's `installed_plugins.json`, under `CLAUDE_CONFIG_DIR` or `~/.claude`.
With none there, or more than one, it updates nothing and moves no agent, and prints a `warning:` naming the installs it found and the `claude plugin update <plugin>@<marketplace>` to run.
Once the new version's `swarm.sh` is in the plugin cache, it moves the agents only with `--upgrade`. Without
it, on a terminal it asks `Move the running agents onto v<new> now? [y/N]` and moves them only on
`y`. With no terminal (the lead runs merge in the background), or any other answer, it moves none
and prints `upgrade not run: <why>`, naming `--upgrade` for next time and the `swarm.sh upgrade`
to run in each project. The release arm of `/swarm-dev:swarm` asks you before the merge and passes
`--upgrade` when you say yes. To move them, it runs that version's `swarm.sh upgrade`
(detached) in every swarm project where herdr runs an agent, and prints each upgrade's log path and its `will move:` line;
each one gets 2 minutes to start its worker. The old version's `bin/` is taken off that upgrade's
PATH, so each agent it restarts finds the new `swarm.sh`.
Each upgrade starts with no `SWARMDEV_` variable, so it runs the new version's binary, not the one the old merge found.
An agent's project is the `SWARM_PROJECT`
its restore data file (`<session>.restore`, or an older version's Python script) sets, so a builder of an external board counts; with neither, it is the
project its folder is in, and with no agent in herdr's list, or a list it can't read, this project,
with a warning saying why.
Last, moved or not, it asks you to restart the lead session (`/exit`,
then `claude --continue`) in this project and in every project it found. The update is global, Claude Code loads
a plugin's hooks only at startup, and until a lead restarts, the `swarm.sh` on its PATH is the old
one. When CI on the base is not green, the release can't be confirmed or the update fails, it prints
a warning naming the new version's `swarm.sh upgrade` to run once the plugin is updated, and
upgrades nothing.
When the release can't be confirmed, the warning says what was missing:
- `no tag v<new> on the base at or after <sha7> with a published GitHub release`: the tag is not on the base, or the release is still a draft or gh can't read it.
- `v<new>'s GitHub release has no uploaded <file>, ...`: each file the release lacks, or has not finished uploading.
- `prerelease is at <sha7>, not at v<new>'s tag commit <sha7>`: release.yml has not moved the branch yet, or a later release moved it on.
  When gh can't read the branch, it names `a commit gh cannot read`.
- `scripts/build.sh --list cannot name the files v<new>'s release must hold (<why>)`: the copy that runs merge has no `scripts/build.sh`, or its `--list` failed or broke the contract, so merge does not wait.

An upgrade that fails, takes too long to start, or finds another upgrade already
running in its project and starts nothing gets the same kind of warning, and merge moves on to the
next project. Neither these warnings nor the refusal above changes merge's exit code.

### The build check

In swarm-dev's own repo, the `build-check` job (`.github/workflows/build-check.yml`) runs on every pull request and merge group.
On a PR that changes `.claude-plugin/plugin.json`, as a release PR does, it runs `scripts/build.sh` to build the eight binaries `scripts/build.sh --list` names.
It then checks that `dist/` holds exactly those files, `SHA256SUMS` and `THIRD-PARTY-LICENSES`, none of them empty, and that `sha256sum -c SHA256SUMS` passes.
A binary that fails to build turns it red, and its error names the program and the platform.
A linked module with no licence file turns it red too, and its error names the module.
On any other PR or merge group it skips its build steps and still reports green, with the log line `build check: skipped: the PR does not change .claude-plugin/plugin.json`.
It builds when it cannot tell: when the event has no base SHA, or the diff against the base fails or names no file.
It does not run on a push to `main`, where `go.yml`'s build-contract step already builds the eight and checks their sums.
Its only permission is `contents: read`.

### The retro gate

`merge --release` checks the bump against the same retro rule as `next`, under `merge = agent` and `merge = human` alike.
It runs right after the version check, before the release grant and the docs check, so the grant's refusal cannot hide it.
When the base moves before the merge, it runs again with the rest of the release check.
It reads git at the base commit the release check fetched, never your checkout.
A minor is a bump whose major.minor rises (0.30.2 to 0.31.0, or to 1.0.0); any other bump is a patch.
A minor needs a done `<board>/retros/v<new>.md` on the base, in the [retros README](../templates/docs/retros/README.md)'s format, whose `covers:` ends at the new version and starts at or before the old one.
Without one, merge refuses with `--release: v<new> is a minor, and <why>: run its retro first (swarm.sh next prints retro v<new>)`.
`next` and `merge --release` read the retro file with one `git show`, given 30 s: when git does not answer in that time, the file counts as not done, and `<why>` is `git show <ref>:<path> gave no answer within 30 s`.
For a minor, the gate reads no tag.
A patch reads origin's tag `v<old>` by its SHA, never your local tag, and the grant and the docs check compare against that same commit.
A tag that is missing, or not on the base, refuses the patch, even one whose body has a `Docs: none` line.
There is no pass for a first release: tag the last release on origin.
Every change from that tag to the base must come from a `fix: true` story or a `story/fix-main-<sha7>` build, as `next` tells a fix (§ Releases above).
In swarm-dev's own repo it may also come from a `port: true` story whose changed `tests/` files are all in its `touches`, or change only files under `tests/`.
In any repo it may also be a dependency bot's version bump: a merged PR whose author gh names `app/dependabot` or `app/renovate`, whose head branch starts `dependabot/` or `renovate/` to match, and which changes only dependency pins (§ Releases above).
merge reads the merged PRs from gh each time, skipping the cache `next` uses.
A change that is no fix refuses with `--release: v<new> is a patch, but <change>: cut a minor after its retro`.
In swarm-dev's own repo, a merged `port: true` PR may have changed a `tests/` file its touches left out.
The lead can let that file through with a board PR whose commit message has this line, naming the PR and the file:

```text
Patch-touches: #<n> <path>
```

The gate lets `<path>` through for PR `#<n>` alone, and a message may hold several such lines.
The line counts only on a first-parent commit of the base, after origin's tag `v<old>`, whose merged PR came from a `board/` branch.
A file with no line still refuses the patch, and no line lets through a change that is neither a fix nor from a `port: true` story.
`next` reads the same lines, so it offers the patch once the board PR is on the base.
`merge --release` prints each line it used before its pass line, as `accepted: #<n> <path> (Patch-touches in <commit>)`.
The gate judges neither change of a revert pair: a change, and a later change in the range whose message names it and whose diff outside the board is exactly its diff reversed.
The message names it as git revert does (`This reverts commit <full sha>`) or as GitHub's revert PR does (`Reverts <owner>/<repo>#<n>`), and the diffs are compared without their index lines.
A change is in one pair at most, so a revert of a revert is judged on its own, and a read that fails pairs nothing.
`merge --release` prints `accepted: <sha7> #<n> reverted by <sha7> #<m>` for each pair before its pass line.
[lead-by-hand.md](lead-by-hand.md#letting-a-patch-past-an-unlisted-test-file) has the steps.
Once a feature lands, no patch can go out until the next minor, which needs its retro.
In swarm-dev's own repo, `swarm.sh merge` warns when it merges a story PR that will force this.
Before the merge it prints `note: <slug> has no fix: true or port: true, so the next release after it is a minor`, and then merges as before.
It reads the two keys from the story's front matter as the gate does.
For a PR that `--asked-file` merges and no story lists, the note is `note: <PR URL> is in no story, so it has no fix: true or port: true, and the next release after it is a minor`.
It prints no note for a story with either key set to `true`, or for a PR that changes only files under `tests/` and the board.
There it also refuses, before the merge, the PR of a `port: true` story that changes a `tests/` file its touches do not list, since the gate would refuse the next patch over it ([§ Merging](#merging)).
A read that fails refuses too, naming it.
On a pass, merge prints `retro gate: v<new> is a minor; <board>/retros/v<new>.md covers v<a.b.c>..v<new>, done <date>`, or `retro gate: v<new> is a patch; every change since v<old> is from a fix: true story, a fix-main build or a dependency bot's version bump`.
In swarm-dev's own repo the patch's line is `retro gate: v<new> is a patch; every change since v<old> is from a fix: true or port: true story, a fix-main build, a dependency bot's version bump or a change only under tests/`.
On a board outside the project's repo, git holds no retro file or story history to read, so the gate refuses every release, and the refusal ends `merge it yourself if it may ship without a retro`.

### Publishing a release

In swarm-dev's own repo, `.github/workflows/release.yml` runs on every push to `main`.
Its attestation's signing certificate names that push's commit and `refs/heads/main`.
An installed copy's fetch takes a binary only when both match: the ref, and the commit the release's tag `v<version>` is at ([running.md § First run](running.md#first-run)).
The workflow must keep its push-to-main trigger, and the tag must stay a plain tag on the pushed commit.
Each of its two jobs sets up Go and runs `go run ./cmd/releaseplan`, which prints the steps the push needs: `none`, or some of `draft`, `attach`, `publish` and `move`, in that order.
A push with no bump plans `none` and makes no gh call, so it publishes nothing and moves nothing.

The `build` job has only `contents: read`.
Its token cannot see a draft release, so its plan decides only whether to build.
When that plan names `attach`, the job builds the eight binaries with `scripts/build.sh`: `swarm`, and `ghshim`, the gh shim's lean binary, each for four platforms.
`scripts/build.sh` also writes `THIRD-PARTY-LICENSES`: the whole text of each licence file of each module a binary links on any platform, under a line with the module, its version and the file's path.
It takes each file whose name holds LICENSE, LICENCE, COPYING, COPYRIGHT, NOTICE or PATENTS in any case, in any folder of the module but `testdata/`, and no `.go` file.
The build fails, with no `SHA256SUMS`, when a linked module has no such file, when `swarm` links no module, or when `go list` fails.
The job checks that `dist/` holds exactly the files `scripts/build.sh --list` names, none of them empty, that `SHA256SUMS` lists each binary and nothing else, and that `sha256sum -c` passes.
It then uploads `dist/` as an artifact kept for one day.

The `publish` job runs only when the build job's plan is not `none`.
It alone has `contents: write`, `id-token: write` and `attestations: write`.
It runs plan again with its write token and takes only the steps that this plan prints, in this order:

1. With `attach`: download the build job's artifact, check it as the build job did, and attest the eight binaries.
   All three come before the draft, so a bad artifact leaves no draft.
2. `draft`: `gh release create v<version> --draft --target <commit> --generate-notes`.
3. `attach`: upload the eight binaries, `SHA256SUMS` and `THIRD-PARTY-LICENSES` to the draft with `--clobber`, replacing any file it holds.
   It fails if the release is no longer a draft.
4. `publish`: `gh release edit v<version> --draft=false`, which creates the tag `v<version>` on the commit.
   It fails if the tag is not on the commit.
5. `move`: fast-forward `prerelease` to the commit, then read the branch back and print where it moved from and to.
   GitHub refuses a move that is not a fast-forward.

A move-only run downloads, checks and attests nothing.
A step that fails stops the job and no later step runs, so `prerelease` stays where it was.
The move comes last, so `prerelease` moves only once the release is published with every file.
The workflow never moves `stable`.
`swarm.sh stable <tag>` checks a published release before the lead moves `stable` to it, and prints the three commands that move it ([§ Commands](#commands)).
`prerelease` must exist: plan refuses a bump when it is missing, since a release never creates it.
Runs go one at a time, in the `release` concurrency group.
GitHub cancels a run still waiting its turn when a newer push's run queues behind it.

Re-run a red or cancelled run on a bump's push with 'Re-run all jobs', never 'Re-run failed jobs'.
The artifact lasts one day, and the build job rebuilds whenever the plan still needs `attach`.
The publish job downloads only the artifact its own attempt built, so a 'Re-run failed jobs' that still needs `attach` fails at the download, before any draft.
The rerun plans again and finishes what the failed run left: it attaches and publishes a draft, and for a published release with every file it only moves `prerelease`.
It never replaces a file of a published release: plan names `attach` only for a draft or a new release, and refuses a published release that lacks a file.
After a rollback moves `prerelease` back by hand, 'Re-run all jobs' on a release's run moves it forward again, to that release's commit.

## Commands

**`swarm.sh dropped-lines [--story <slug>] <owner/repo> <n> <head> <base>`**
Print the lines of `<base>` that PR `<n>`'s own merge commits dropped.
It changes nothing and logs nothing.
With `--story <slug>` naming the PR's own story, no line of `<board>/stories/<slug>.md` counts when `<head>` deletes that file.
That holds only when the board is in the project's repo and gh names that repo `<owner/repo>`; a story PR in another repo counts the file as any other.
`swarm.sh merge` passes `--story` for a story PR.
It works in the clone of `<owner/repo>` (the project, or `<repos_dir>/<name>`), whose origin must be that repo.
An `<owner/repo>` that is not origin's still passes when `gh api repos/<owner/repo>` names origin's repo, as GitHub does for a moved repo's former owner (one read within 60 seconds, `BASE_MOVED_WAIT`); a read that fails, or names another repo, stops it as before.
It checks that gh lists `<head>` among the PR's commits, fetches `refs/pull/<n>/head` and `<base>` into refs of its own, and checks that the fetched commit is `<head>`.
Then it scans each merge on `<head>`'s first-parent chain since the fetched `<base>`, with `git show --remerge-diff`, for a line the base side had that the merge dropped, and that the PR's own commits had neither removed nor deleted the code around.
A line counts only while the base still has it, both at the fetched `<base>` and at the PR's merge base with it.
It also counts only while `<head>` has not put it back: `<head>`'s file must hold at least the copies the merge kept plus the ones it dropped, and at least as many as the base's file has at the PR's merge base with it, less any the PR's own commits had removed before the merge. The line prints once for each copy `<head>` is short.
A line the head extends does not count either: a line that `<head>` added, beyond the base's own copies, holds all of its words in the same order, and they are more than half of that line's words, so a line only re-indented counts as extended too. Each such line stands in for one dropped line, and a dropped line of fewer than three words always counts.
It skips only the merges that `swarm.sh merge` recorded as `base-merged` in events.tsv: GitHub's own merges of the base, which it checked bring nothing else.
A merge `swarm.sh merge` made itself, keeping both sides of a list-file conflict, has a `base-resolved` line too, and is scanned.
Any other merge is scanned, a GitHub web-editor merge included.
For a merge with neither parent on the fetched `<base>`, it asks gh which PRs hold the merge's second parent (`repos/<owner/repo>/commits/<sha>/pulls`).
When one of them has merged and its merge commit is on the fetched `<base>`, the merge is a stacked build's merge of its parent's branch: it is scanned with that branch in the base's place, and a line it dropped counts only while the base still has it.
A dropped line counts as the base's when one of those merge commits (the parents' squashes) has it, or a commit of `<base>` that the merge's first parent holds has it, whether git made the merge or a builder resolved it by hand.
When gh cannot list those PRs, it exits 2 naming the merge.
When gh lists no merged PR for the second parent, it asks gh for the body of `<owner/repo>`'s PR `<n>` and the PRs its `Merge after` line names.
It checks the merge against the squash of each that has merged into the fetched `<base>` and holds every file the merge brought in as the second parent has it.
With none, it exits 2 naming the merge, its second parent, the PRs gh lists for that commit, and why each stacked PR does not stand for it.
When every one of those stacked PRs is still open, that line starts with `stacked parent open: `: it clears once they merge.
Those reads are each tried once, within 60 seconds: one that fails leaves the merge unchecked, and the stop names the read.
Each of its other gh reads is tried again when it fails on the network, 3 tries in all, every try inside the read's 60 seconds (`BASE_MOVED_WAIT`): the same retry `swarm.sh merge` gives its read of the head's CI.
Each dropped line prints as `<sha7> <file>: <text>`.
It exits 0 when nothing was dropped, 1 when it printed a line, and 2 when it cannot check: bad arguments, another origin, a head that moved or a stale fetch (naming both SHAs), git below 2.36, or a merge it cannot scan (an octopus, or one with neither parent on the base that neither a merged PR holding its second parent nor a PR it is stacked on stands for).

**`swarm.sh init`**
Set a project up, from its git root:
- the board templates (a file that exists is left, except a `Board.base` that is a past template nobody edited, which it replaces with the current one and says `updated`, or stops when it cannot write the replacement; an edited one is left, with the `diff` command that compares it with the current template),
- `.claude/swarm/` with a commented `commit_trailers` line,
- the `.gitignore` lines,
- a `ci.yml` that runs `make check` on each PR and on pushes to origin's default branch, and fails when make has no `check` target, with a gate (`.github/swarm-board-only.sh`) that skips a PR or push changing only the board's own files (with workflows already there, it writes the gate and prints the steps to add; a board outside the repo gets no gate; when origin's default branch can't be found, no CI),
- and a pre-commit hook that runs `make check` except on a commit that changes only the board's own files (when a hook exists or `core.hooksPath` is set, it writes none and prints the lines to add before any `exec`, or, for a global `core.hooksPath`, says to add them nowhere there).

The hook and the `ci.yml` also refuse files under `.swarm/`, the swarm's local state:
- The hook stops a commit that adds or changes a file there, before its other checks, and prints each path and the command that unstages them (`git rm -r -f --cached -- :/.swarm/`, which keeps them on disk).
- The `ci.yml` step `Refuse files under .swarm/` fails when the commit under test tracks a file there, and names each one. It runs on a board-only change too.
- Removing a tracked file there passes both. `.claude/swarm/` is another folder, and stays allowed.
- For a board outside the repo with workflows already there, init prints only the `Refuse files under .swarm/` step to add, and no gate step; it writes nothing to the workflows.

To get these checks in a project that already has the hook and the workflow:
- The hook: delete `.git/hooks/pre-commit` in the main checkout, then run `swarm.sh init` again. Linked worktrees share that hook, but each clone has its own.
- The workflow: if `ci.yml` is the only one, and you have not edited it, run `git rm .github/workflows/ci.yml`, then `swarm.sh init`, and commit the new one.
- If you edited either, or have other workflows, copy the new lines in by hand from the plugin's [`templates/pre-commit`](../templates/pre-commit) and [`templates/ci/ci.yml`](../templates/ci/ci.yml).

It never rewrites a gate or hook that exists, so a project set up before `retros/*.md` joined the board's own paths keeps the old list in both until you delete `.github/swarm-board-only.sh` and the hook swarm-dev wrote, then run init again.
It ends by listing the files it wrote that git does not track yet, to commit.
When no `permissions.allow` rule in Claude Code's settings lets `swarm.sh merge` run, it then prints your step to add `Bash(swarm.sh merge *)`.
Until auto mode has learned your environment, it prints your step to run `/auto-mode-setup`, then `swarm.sh init --auto-mode-done`, which only records that you did, in `.swarm/auto-mode-done`, and writes nothing outside `.swarm/` (§ Merging, init's Claude Code checks).
Each local git read it makes, and its `make -n check`, stops after 60 seconds (`SWARM_INIT_WAIT`) and then fails as a failed call does: a `make` that never ends counts as no `check` target, and a `core.hooksPath` read that fails writes no hook.
A second run changes nothing.

**`swarm.sh merge <PR URL>`**
Merge a green PR whose story is in review, pinned to the head that passed, then wait for CI on the base branch and take the story off the board.
With `merge = human` the lead runs it only for a PR whose agreed HLD grants `merge`, and you merge the rest.
You can also ask the lead to merge one PR that no grant covers, and it runs `swarm.sh merge --asked-file <file> <PR URL>` with your words in `<file>` ([§ Merging](reference-merging.md#merging)).
`swarm.sh merge --release [--upgrade] <PR URL>` merges the lead's version-bump PR, which changes only `.claude-plugin/plugin.json`; for swarm-dev's own release it updates the plugin, then asks before it moves the running agents onto it (`--upgrade` moves them unasked, and with no terminal it moves none and prints `upgrade not run:`).
It refuses the bump while the code changed since the last tag and the docs did not, unless its body has a `Docs: none — <reason>` line.
It refuses a minor with no done retro file for it, and a patch with a change since origin's tag that is not a fix, under either merge mode ([The retro gate](reference-merging.md#the-retro-gate)).
With `merge = human` it merges only when at least one story merged since the last tag and every one of them is under an agreed HLD that grants `release`.
It refuses a story PR, or a board PR under `--board`, that sets an epic `active` with no ticket (the epic guard, [§ Merging](reference-merging.md#merging)) or before the base allows its stage ([§ Writing an epic](reference-planning.md#writing-an-epic)).
Where the base has a merge queue, `merge` enqueues the PR.
Where it has none and the base gained code since the head's CI ran, `merge` has GitHub merge the base in, waits for the new head's CI and merges that head ([§ Merging](reference-merging.md#merging)).
If CI on the base goes red on a commit it merged, it writes a `fix-main` story ([§ Merging](reference-merging.md#merging)).
Under either merge mode it holds a story or `--board` PR whose own merge of the base dropped a line of the base that its head has not put back, or whose merges it cannot check, and refuses one whose head moved on GitHub for a new review ([§ Merging](reference-merging.md#merging), Held for dropped base lines).
With `--head <sha>`, it merges a head that moved past `<sha>` only when all it added is git's own clean merges of the base (same section).
It also takes a head whose only new commits merge the base in and leave the PR's own diff as it was, and prints `review carried: <sha> -> <new> (base merged only)` (same section).

**`swarm.sh ready <PR URL>...`**
Say whether each PR may be called ready, one line each, with every reason one is not.
It exits 0 only when all are ready, and it is read-only ([Is a PR ready](#is-a-pr-ready)).

**`swarm.sh review <slug> [--head <sha>] <PR URL>...`**
Put a story or epic whose PRs are green and reviewed in review, with its PRs on its `prs:` line; a story whose `depends_on` parents are still open is held instead.
With `--head`, it refuses, changing nothing, while the item has a PR it does not name: one on its `prs:` line or, for a story, one open from its branch `story/<slug>` (one review agent passes one PR).
After a repo moves owner, GitHub redirects the former owner's URLs, so one PR can be recorded under both owners.
Two such URLs count as one PR when the repo name and PR number match and `gh repo view <former owner>/<repo>` names the current owner; gh is asked once per repo per run.
Two repos or two PR numbers stay two PRs, and so do two URLs whose gh read fails.
A story whose `prs:` line holds one owner's URL is found for the other owner's URL of the same PR too, wherever a command looks up a PR's stories (the money hold, the HLD grant, `review`'s own-story check), when `gh api repos/<owner>/<repo>` names the project's origin for the owner that is not origin's; gh is asked only about a URL that differs in its owner or repo name alone.
A review that names both URLs of one PR puts only the current owner's URL on the `prs:` line, and a refusal lists the current owner's URL.
A review that names only the former owner's URL keeps that URL on the `prs:` line, because the review agent's `merge` names the same URL.
It then reads each PR's head (each gh read 60 seconds at most) and refuses unless every head is still `<sha>`, the head the review passed, or adds to `<sha>` only git's own clean merges of the PR's base, as `merge --head` reads them.
For that it reads the PR's base branch and changed file count too, one more gh read, and fetches the PR's head and base, 120 seconds at most; a fetch that fails or runs out refuses as a moved head does.
It takes such a head only when its own CI is green (each read 60 seconds at most), since the review waited for green on `<sha>` alone.
Green means what `wait-pr` waits for:
every check is green, and so is each workflow that a `pull_request` into the base runs for the PR's files.
A workflow with no run on the new head yet counts as not finished, and the refusal names it (`<path> (no run on <new>)`).
A head that is red, not finished or unread is refused as a moved head, with a line on stderr naming its CI state and the `wait-pr --head <new> <PR URL>` to run before `review --head <sha>` again.
Once the story goes to review, and not for a review held for its parents, it prints `accepted: <PR URL>'s head <new> adds only clean merges of <base> (<merges>) to <sha>, the reviewed head; its pass counts for <new>` and logs `base-accepted <slug> <new head> from <sha>`, so the lead's `unmerged:` line and `queued:` count the new head as reviewed.
It takes a green head whose only new commits merge the base in and leave the PR's own diff as it was the same way, as `merge --head` reads it, and prints `review carried: <sha> -> <new> (base merged only)` in place of the `accepted:` line.
Any other moved head needs a review of its own: the refusal names `swarm.sh review-agent --next <slug> <PR URL>`, run from `review-<slug>`'s pane after a pass as after findings, and a new `swarm.sh review-agent <slug> <PR URL>` once `review-<slug>` is gone.
A read that fails says to run it again.
A review that succeeds is logged in events.tsv as `review <slug> ok (<PR URLs>)`, with or without `--head`.
With `--head`, when round N sent the builder findings and the head is still the one that round started on (not one a wording recheck passed), a `decline-only <slug> ok (round N)` line goes just before it: the builder declined every finding and pushed nothing.
A `--head` review that succeeds also writes `review-finished <slug> ok` just before its own line, with `head=`, the sha `--head` gave.
Each line carries `round=` and `verdict=` (`pass`, `decline-only`, or `held` on a refusal `held:`), as [§ Logs and outcomes](reference-logs.md#logs-and-outcomes) says.

**`swarm.sh stable [--after] <tag>`**
Check the release `<tag>` before `stable` moves to it, and print the commands that move it.
It never runs them, never changes a ruleset and never pushes.
It writes nothing but a temp folder of the release files it downloads, which it removes before it exits.
It reads the plugin's repo from `.claude-plugin/plugin.json`, and the release contract from `scripts/build.sh --list`.
Its gh calls are `gh api --method GET` reads, `gh release download` and `gh attestation verify`, each under a deadline; its one git call is `git ls-remote`.
It checks that the release is no draft and holds every file the contract names, uploaded: the binaries, the checksum file and `THIRD-PARTY-LICENSES`, which it does not download.
It checks that each download's SHA-256 is its digest in the release, and that each binary's matches its line in the checksum file.
It checks that each binary has an attestation signed by the contract's workflow on `refs/heads/main`, built at the tag's commit.
It checks that `prerelease` is on the tag's commit, that `stable` is behind it so it moves as a fast-forward, and that one ruleset of the repo's own is named `locked`.
It prints each miss as `<kind>: <text>` and exits 1.
A binary whose `gh attestation verify` fails prints a `verify-failed:` line with gh's exit and first stderr line, then misses as `unattested`.
With no miss it prints the three commands, one per line, and exits 0: turn the `locked` ruleset off, push the tag's commit to `stable`, and turn the ruleset on again.
The push has no `--force`, so git refuses a move that is not a fast-forward.
With `--after`, it reads only the refs and the rulesets, and exits 0 only when `stable` and `prerelease` are on the tag's commit and the `locked` ruleset is `active`; else it prints each miss and exits 1.
A tag that is not `v<major>.<minor>.<patch>` exits 2 before any call.
A read that fails or is cut, or an answer it cannot read, exits 2 with a line naming it.
[What the lead still does by hand](lead-by-hand.md#moving-stable) gives the steps.

**`swarm.sh upgrade [<epic>|backlog] [--foreground]`**
After a plugin update, move a running epic's (or the backlog's) agents to the new version: its conductor writes a handover, then each agent, once idle, restarts in its pane with `--resume`, keeping its context.
It runs detached, in rounds, until every agent is moved or 2 hours pass, logging to `.swarm/upgrade-<version>.log`; one runs per project.
It prints each one's old and new version and never touches a worktree.
Before it moves any agent, and before its closed check, it prints a `will move:` line naming them.
Before that line, it prints what changed since the oldest version among those agents: each release's `What every project gets on upgrade` section from its release PR, newest first, then the release pages.
After those, it prints the lead's notes on swarm-dev, each covered, unclear or still needed by those releases (`swarm.sh _scar-review`, in [reference-lead.md](reference-lead.md#commands)), when any note names swarm-dev.
It lists the lead's own scripts there too, with the swarm-dev command that now does each known one's job.
A note can also be `check` there, beside the docs lines changed since the agents' old version that name a command, flag or setting key it quotes.
A builder with no session to resume starts fresh from a handover brief, as `swarm.sh restart` starts one.

**`swarm.sh wait-github`**
Wait until GitHub's GraphQL budget resets, after a command whose last line is `rate limited: ...` ([§ Merging](#merging), The rate limited line).
It waits until the time in `.swarm/gh-graphql-spent` has passed, prints one line and exits 0.
With no time there, or one that has passed or is over 61 minutes ahead, it exits 0 at once.
It reads the file again every 30 seconds, so it follows a time that another command moves later.
It makes no GitHub call.
It can take an hour, so run it in the background; a TERM, HUP or INT ends it with exit 143, 129 or 130.

**`swarm.sh wait-pr [--timeout <seconds>] --head <sha> <PR URL>`**
Wait for the checks on a PR's head and print the head SHA and each check.
It exits 0 when all are green and 1 on red.
Right after a push, GitHub can still report the old head.
With `--head <sha>` (a full SHA or a prefix of 7 or more), wait-pr reads the PR again each poll until its head starts with `<sha>`, printing `pending: head <old>, not <sha>`, and reads no checks before then.
If the head is still another one 5 minutes after the first read that found it (`SWARM_WAIT_PR_GRACE`), it exits 2, naming both.
Without `--head` it waits on whatever head GitHub reports at its first read, so a wait started right after a push can end green on the old head before the new one has run a check.
An agent that waits right after its own push passes `--head`.
Green also needs a `pull_request` run of each workflow that a pull request into the base runs with the PR's files (its `branches` and `paths` filters).
It reads the workflows once per wait, on its first read: at the PR's merge commit (`refs/pull/<n>/merge`), which is what GitHub runs them from, or at the head when that merge commit is missing or does not include the head yet.
GitHub rebuilds the merge commit when the base moves, so a base commit pushed after the head that adds a `pull_request` workflow, or widens one's `branches` or `paths`, makes wait-pr wait on a workflow that never ran on this head.
It then exits 2 after the grace, on every run, until you merge the base in and push.
A workflow Actions has disabled is not waited on, and neither is one whose `types` leave out `opened` or `synchronize`.
An expected workflow that has not started counts as pending, as `<path> (no run on <sha>)`, and so does one whose newest run has not finished, even when every check already there is green.
If that newest run finished as anything but success, skipped or neutral, the head is red.
A `push` run of the same workflow does not count.
Each check is judged by its newest run too: a failed, cancelled or unfinished check no longer counts once a newer run of the same workflow file, on the same event, has a check of that name.
A newer check that was skipped replaces nothing, and while the newer run is still going the check is pending, even when its own job there has passed.
A check from another app, one of the same name in another workflow, and one whose workflow runs cannot be read keep counting, and so does a cancelled run that no newer run followed.
When an old run is run again after the newer one, its new checks count.
A workflow whose triggers it cannot read is not waited on, and a line of its own names it: `not waited on: <path> (triggers not read: <why>)`.
A workflow whose `types` hold `opened`, `reopened` or `ready_for_review` but not `synchronize` runs when a PR opens, reopens or is marked ready, and never after a push.
It is not waited on, and when it has no `pull_request` run on the head, a line of its own names it: `not run on <sha7>: <path> (its types skip synchronize)`.
The line does not change the wait or its exit, and wait-pr prints it once per head.
When no other workflow is waited on and the head's runs cannot be read, the line is `not checked on <sha7> (its runs could not be read: <why>): <path> (its types skip synchronize)`, and the wait goes on as if the read had not been needed.
It exits 2 when gh fails (a dropped connection, timeout or rate limit is retried first, up to 3 times in a row), at once when the PR conflicts with its base (`conflicts with <base>: merge origin/<base> in, then push`; GitHub's `UNKNOWN` on an open PR, still computing, is read again each poll, with the checks read beside it), when no check run appears within 5 minutes of the first read that found none (`SWARM_WAIT_PR_GRACE`) or an expected workflow still has no run by then (naming it), and when it is still waiting after `--timeout` seconds (30 minutes by default, `SWARM_MERGE_CI_SECONDS`), naming it; a read that hangs ends there too.
Exit 1 always means a red check: any other failure, a bad config line included, exits 2.
The first rate limit that comes while the budget it came from (GraphQL's for a `GraphQL:` error, else REST's) is spent is not retried that way: wait-pr prints `rate limited: GitHub's API budget resets at <time>; waiting until then`, waits until that time, moves its deadline back by the same amount, and starts its count of retries over.
With `--timeout`, a reset past that deadline ends the wait at once, naming the reset time.
A rate limit while the budget is not spent is GitHub's secondary, per-minute limit, sometimes in the same words.
It is retried after the retry pause plus up to half again, so waits started together spread out, and the budget is not read again once the one reset wait is spent or the error says `secondary rate limit`.
The no-check grace moves with the reset wait.
It polls every 20 seconds (`SWARM_MERGE_POLL`), so run it in the background.
A TERM, HUP or INT, to its pid or to its process group, ends it at once with exit 143, 129 or 130, and it reads nothing after.
While every pending check run and workflow run is `queued` (no runner has it yet), it polls less often.
Each read that finds the same pending checks as the read before, all of them queued, waits twice as long as the last before the next, up to 120 seconds (`SWARM_WAIT_PR_POLL_MAX`).
A check that starts, finishes or appears, a pending commit status, or no check runs at all brings it back to 20 seconds.
Once a check is read in progress, its red ends the wait within one 20-second poll.
One that goes from queued to red between two reads is seen at the next read, up to 120 seconds later.
A longer wait that would end less than two seconds before the deadline is cut to end two seconds before it, so the wait still reads once more before it times out.
While the budget the last poll spent is low (GraphQL's after a GraphQL poll, REST's after a REST one, the slower of the two after both), each pending pause is two or four times as long, and while it is nearly spent the wait lasts until just past the budget's reset ([§ The lead](reference-lead.md#the-lead) gives the thresholds).
Concurrent waits on one head, such as a builder's, its review agent's and the lead's, share each poll's reads.
A wait keeps each check-runs, commit-status and workflow-runs read it makes in `.swarm/poll-cache/` for under one poll: one second less than the poll or the retry pause, whichever is shorter (19 seconds by default).
Another wait on that head takes a read that recent instead of asking GitHub, and two waits that need it at once make one read between them.
A wait that took a read N seconds old waits N seconds less before its next poll, so the waits poll in step and each sees a change within one poll.
A wait alone never reads its own, and `merge` and `review-agent --recheck` read GitHub every time.
Each of those reads is a conditional request: the gh shim keeps its ETag and output in `.swarm/gh-etag/`, and the next read sends that ETag in `If-None-Match`.
When nothing changed, GitHub answers `304 Not Modified`, which costs no rate limit, and the shim prints the kept output, so the wait sees what a plain read would.
A kept file that is missing, unreadable, or changed since it was written means a read with no ETag.
The head read goes through GraphQL, which has no conditional form, so it always counts.
Each poll reads the PR and its head's checks in one GraphQL query instead, which spends 1 point of GitHub's GraphQL budget as a rule and makes no REST call.
Its answer stands in for the head read and the check reads above, and wait-pr prints and exits as those reads would.
The first poll that judges the head still reads the PR's workflow files once by REST, as above.
A workflow file the workflow-file cache already keeps is read from there ([§ Merging](#merging)).
A GraphQL poll is never shared with another wait, and never conditional.
When the GraphQL read fails, that poll takes the REST reads above, said once on stderr until a GraphQL read succeeds: `swarm: wait-pr: the GraphQL read of <owner/repo> failed (<why>), so polls read it by REST until one succeeds`.
When the GraphQL budget its last reply left is under 2% of its limit, polls take the REST reads until it resets, said once: `swarm: wait-pr: GitHub's GraphQL budget is nearly spent (<remaining> of <limit> points left), so polls read by REST until it resets at <UTC time>`.
With `gh_api` at `auto`, the default, or `rest`, polls can take the REST reads first, and GraphQL once REST is nearly spent ([§ Settings](reference-models.md#settings)).
Then, and after a GraphQL read that hit a rate limit, the head read goes through REST's pull request endpoint in place of the GraphQL head read above, so a spent GraphQL budget alone cannot stop the wait.
Merge's own wait for CI, on a head it made by merging the base in, polls by GraphQL the same way.
From the story's review pane (`review-<slug>`'s, by the record `merge` and `tell` go by) with `escalate_ladder` set, a red head also counts toward the ladder's ci-red trigger, and the build's second red head steps it up, printing `stepped up: <slug>` ([§ The escalation ladder](reference-models.md#the-escalation-ladder)).
