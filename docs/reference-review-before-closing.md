# Reference: Review before closing

Part of [the reference](reference.md), which lists every section and the file that holds it.

**Review before closing.** A PR that changes only board files (no code) gets one
`swarm.sh codex-review` pass plus the lead's own reading, not repeated passes. A story is reviewed when its latest head has passed
codex. When `watch` says a
story's PR opened (`<repo> #<n> story/<slug> opened`), the conductor starts a review agent for it,
once, with `swarm.sh review-agent <slug> <PR URL>`. It starts one for every PR that opens, without
waiting for other PRs or reviews, so PRs that land together are reviewed together. It starts one the
same way on a `queued:` line, and for a story `status` lists as `kept:` once that story's builder is
open (with a `kept:` line of several PRs left to the lead). It starts one again on each
`<repo> #<n> story/<slug> checks finished on <sha>` line, so a new head gets a review at once after
the agent before it stopped; while that agent still reviews, `review-agent` refuses and nothing
starts. When `review-agent` refuses because the
worktree is not at the PR's head or has uncommitted changes, the conductor
starts it again once its `wait` on the builder returns, or on `watch`'s next line for that PR,
whichever comes first; a refusal because the agent is still reviewing needs nothing, since that
agent has the PR. A refusal that says the PR's head is GitHub's merge of the base needs nothing
either: the review agent merging the PR waits on that head. With no such head, a second refusal on
the same head with the builder idle has the builder pull the PR's head, or commit, push or set aside
its uncommitted changes (below, under a worktree behind the PR). From then on the PR is the review agent's: the
conductor never waits on the PR or the agent, reads its review file, triages, tells the builder
findings, logs a finding, closes the agent or merges. The command returns straight away, and records the head it reviews
in `.swarm/reviews/<slug>.head`. The agent, `review-<slug>`, never edits the PR's code and runs in the story's worktree and tab.
Before it reviews, it waits for the PR's checks with `swarm.sh wait-pr`, and a head counts green only
once it has also triaged `swarm.sh findings`: the notes on every check run and
the PR's open code-scanning alerts.
findings also prints a `rules-unchecked` line for each test the PR creates whose FAIL line the PR body lacks ([reference-logs.md § The outer loop](reference-logs.md#the-outer-loop)).
Each real finding, a red check or a conflict goes to the builder
as `swarm.sh tell <slug> nudge`; the rest get a reason in a PR comment.
GitHub's runner-migration notice (a runner image such as `ubuntu-latest` moving to a new version) is not about the PR and is not a finding: the agent nudges, rebuts and logs nothing for it.
After a nudge the agent waits
for the builder, then for green on the head the builder pushed. The green step runs once per round,
on the first head and then on the head the builder pushes after each findings `tell`, and each run is
bounded: at most two nudges, and at most two heads `wait-pr` calls red. Before any findings or wording nudge went to the builder, when
a green head is not the one the agent was started on, the agent follows it in the same session (below, under a moved head).
When the builder goes idle without pushing, `wait-pr` ends the same way twice,
or the bound is reached, it writes a not-green file, which ends the green step: a round file
(`.swarm/reviews/<slug>.round.md`, below) whose
`head:` line is the head `wait-pr` waited on last and whose `## Findings` has one item,
`wait-pr: not green: <the red check, the conflict, or what wait-pr printed last>`. The
agent sends that to the builder as a findings round, as any finding, so a PR that stays red
climbs the findings ladder instead of being reviewed again and again. With `escalate_ladder` set, a
`wait-pr` that steps the build up ends the agent with `head moved: stepped up: ...`: the PR's head
has not moved, so the conductor waits on the new builder, as for its own step-ups, and the head that
builder pushes gets a new review agent when `watch` reports its checks finished. One whose step-up
failed after closing the builder ends the agent with that `step-up failed:` line as the one
finding; the line itself says to leave the story alone, as `wait --lead` tells the lead, whose exit
is `step-up --resume`. Each round, once the head is green, it runs `swarm.sh dropped-lines
<owner/repo> <n> <head> <base>` in the background on the round's head: the head its brief names on
round 1, and from round 2, or on a moved head it follows, the command `review-agent --next` prints, on the head that round pins. A
run that is killed, or that exits with anything but 0 or 1, counts as exit 2. On exit 1, each line
it printed is a base line one of the PR's own merges dropped that the round's head has not put back:
the check counts the head's copies of it, so a line the builder restored no longer prints
([reference-merging.md § Commands](reference-merging.md#commands)). Each line it printed is a
finding to fix this round, whatever else the round finds, and the builder is told to restore it in a
commit of its own. Once a later round's run no longer prints it, it is logged
`log-finding --reviewer conductor --round <n> dropped-lines <PR URL> "<first line>"`. When the
builder answers in the PR that the drop is meant, the agent may accept that as a decline. Its reply
on the pass then names the drop and the answer, so whoever merges sees it.
An exit 2 whose line starts `stacked parent open: ` is a wait: the PR merged in the branch of a PR it is stacked on, and that PR is still open.
The agent runs the check no second time and nudges no builder.
It stops with no pass, its review file holding `head:` and `stopped: held: <slug> waits for <parents> to merge`, and the conductor acts on that stop note as on a held stacked story's, below.
Any other exit 2 (it could not
check) is run once more, since a GitHub or fetch error can clear. On a second, the agent nudges the
builder with the line and stops with no pass: its review file holds `head:`,
`dropped-lines unchecked: <the line>` and a `stopped:` line, and the stop note goes to the conductor.
It runs no codex and no `/code-review`, on any round: codex reviews each story in its builder alone,
before the builder commits, and the builder records that loop in the PR body. So the round's last gate
is the PR body (`gh pr view <PR URL> --json body`): it must name a codex run that came back clean, a
`codex skipped: <why>` line or a `reviewed by fallback <model>: <why>` line.
A codex round counts as clean when every finding it raises is a nit, a repeat of a finding declined in an earlier round on the story with the reason the PR body names, or low value: a P3, or a case the builder shows cannot happen.
The builder's brief and the review agent's brief give that rule in the same words.
The builder stops its loop at such a round and names each finding it cleared, and why, in the PR body's codex section.
The agent passes the gate on that record.
A new P1 or P2 finding is never cleared this way, even when the body declines it.
When the last round raised one, the agent nudges the builder to fix or decline it, run codex-review again and record the round that comes back clean.
For a `risk: high` story, a `codex skipped: <why>` line with no clean codex run or `reviewed by fallback` line beside it does not pass: no reviewer read the diff, so the agent stops with `stopped: no reviewer read the diff of a risk: high story (codex skipped: <why>)` and the merge waits for the lead.
With no such record or line, the
agent nudges the builder to add it, which is no round, and stops with
`stopped: the PR body records no codex loop` when the nudge adds nothing. A read of the body that
fails twice stops it with `stopped: could not read the PR body: <gh's last line>`. The agent never
reads the diff itself, not even when the body says `codex skipped:`: it passes that line on, second in
its review file and in its reply, so whoever merges sees that no codex reviewed the PR. Its only
findings are the gates': red checks, conflicts and dropped lines. It runs no tests of its own
and trusts CI, unless `review_verify = full`: then round 1 may also run the project's tests for the
changed files and check the builder's mutation proofs, and later rounds still trust CI (reference-models.md
§ Settings). `review-agent` counts the round
from the findings rounds since the story's last build started: each findings `tell` that went out,
or that herdr sent without seeing it taken up, and each findings step-up, whose brief carries the
findings in place of a tell. A `review-agent --recheck` refused with a full round due counts too, at
most once per round. A step-up or a restarted builder does not start the count again. Nor does a
build started after a kept close (its `kept` event, then that close's own line; reference-models.md
§ Model and effort), unless the slug has a later ok close, reset or drop, or reconcile reopened it
because the kept PR closed unmerged: until then the kept PR is still the one under review.
After each review the agent triages its own findings. It never edits the code: a finding that is
real and inside the story goes to the builder to fix. From round 2 the round cap narrows that: the
round's line, in the brief or from `review-agent --next`, has the agent send only a regression the PR
introduces or a line now false about the code, and decline the rest as `deferred`. With
`demote_kinds` set, round 1 does the same for the kinds it lists, and send the other kinds to the
builder as before (reference-models.md § Settings). A deferral carries no `--because`, since the builder gave no reason and the call is the agent's. Each declined
finding gets a reason (nit, wrong, out-of-scope, deferred, or the reason an earlier round gave), and
the agent rebuts them all in one PR comment. It logs each declined finding at once, with
`log-finding --declined <reason> --reviewer <who> --round <n>`; a dropped-lines finding is logged
with `--reviewer conductor`. It logs the ones to fix once the
builder has pushed and `wait-pr --head` has found the PR at that head, never from the worktree's
commit alone: from the builder's reply and the gates on that head, never its diff (a red check fixed once
the head is green, a dropped line once a later round's check no longer prints it), each one fixed as fixed, and each one
the builder declined with a reason the agent accepts as declined, with the builder's reason in
`--because "<one line>"`, rebutted in the PR; one declined
with a reason it rejects is not logged and comes up again next round. Then it writes the review. A round with nothing
to fix is a pass, and the agent writes its review file, `.swarm/reviews/<slug>.md`, first: a
`wait review-<slug>` (the lead's, for a kept story) ends on that file, and once the PR merges, the merge's reconcile retires the agent and
removes its worktree; its pane closes once the agent's turn ends (§ Merging). Then it hands the PR on itself. It runs `swarm.sh review <slug> --head <SHA> <PR URL>` with the head it reviewed, which
puts the story in review.
The agent closes the story's red runs at two points: at the start of each round, and once a round has passed.
At the start of each round it runs `swarm.sh _red-runs --early <slug> <PR URL>`, the early pass: before the green step in the first round, and once `review-agent --next` has printed the round in a later one.
It closes each open red run of the story whose checks have finished with at least one failed.
Its comment says that the red was seen, and names the failed checks and the story's PR; a closed PR keeps the links to its runs.
A red run with checks still running, with no failed check or whose checks cannot be read stays open, and so does one whose close fails.
The early pass prints each of those as `left open: <PR URL>: <why>`, records nothing and exits 0: a later round, or the run after the round passes, tries it again.
Once a round has passed, just before that `review`, the agent runs `swarm.sh _red-runs <slug> <PR URL>` for the red runs still open.
It runs first because `review` can tell the conductor that its last story is done, and the conductor's report would miss a record made after it.
It closes each of them, whatever its checks say, and comments on each one with a link to the passing PR.
A red run is a do-not-merge PR that shows a new test going red.
It comes from a `story/<slug>-red` branch (`-red2` and `-red-<word>` count too), or the PR's body links it on a line that says red run.
A PR from another board story's branch is never closed, even when the body links it, whether that branch is the story's own or its red run's.
When two stories' red runs both fit a branch, the longer slug owns it: `story/s1-red-team-red` belongs to `s1-red-team`, not `s1`.
Both runs follow these rules on which PRs are the story's.
When a close fails after the round has passed, it prints the red run as `not closed:` and records it in `.swarm/red-runs/<slug>` for the conductor's report.
When it cannot list a story's red runs then, it prints that as `not closed:` too and records the story with no PR, so the report never names the passing PR as one to close ([reference-lead.md § The lead](reference-lead.md#the-lead)).
After `_red-runs` and before `review`, the agent runs `swarm.sh _pr-ready <slug> <PR URL>`.
The builder opened the PR as a draft, and this marks it ready for review when the findings file is a pass of the PR's head ([reference-building.md § Building](reference-building.md#building)).
With `codex = off` or `builder_codex = off` the builder opened it ready, and the step leaves it as it is.
When it marked the PR ready, the agent waits with `swarm.sh wait-pr --head <SHA> <PR URL>` before it merges, as a workflow that runs on `ready_for_review` may have started again on the head.
When `merge` refuses the head as not green after that, the agent waits the same way and runs the merge once more.
When `merge` refuses after it marked a draft itself, the agent runs the `wait-pr` that the refusal names, on the head it names, then the merge once more.
Then, under `merge = agent` or when `swarm.sh grants <PR URL>` lists
`merge`, it runs `swarm.sh merge --head <SHA> <PR URL>` on that head. Otherwise the review is the
handoff, and the PR waits on your merge; `swarm.sh review` then retires the agent, and its pane closes
once its turn ends (§ Merging).
When `grants` prints a `held:` line, the agent puts it in its reply: it is the reason the PR waits on your merge.
A `grants` that fails is run once more, and a second failure
hands the PR over too. `review --head` and `merge --head` refuse a head pushed since the review,
unless the push added only git's own clean merges of the base, or merges of the base that leave the PR's own diff as it was. `review --head` also needs that head's
own CI green, since the agent waited for green on the head it reviewed. It then puts the story in
review on that head, logs `base-accepted <slug> <new head> from <reviewed head>` and prints an
`accepted:` line. `merge --head` merges it. Neither needs a new review
([reference-merging.md § Merging](reference-merging.md#merging), Held for dropped base lines). When
`review --head` refuses, the story is not in review yet, and the agent follows the new head in the
same session (below, under a moved head). It first moves its pass of the old head aside to
`.swarm/reviews/<slug>.md.prev`, so no review file stands while it follows: a `wait` on the agent,
or a review agent's start on `watch`'s line for the new head, would read that file as a finished
review.
When `merge --head` refuses, `review` has already put the story in review on a head nobody reviewed.
The agent writes `head moved:`, sends its conductor a stop note naming that line (below), and stops,
and its reply says first that the story is in review on an unreviewed head. The conductor starts a
new review agent on the new head on that note (the lead does when no conductor runs). `review --head`
also refuses while the story has a PR the agent did not review, on its `prs:` line or open from its
branch `story/<slug>`, so a story with two PRs never finishes with one of them still open. When the base gained code since the head's CI ran,
`merge` merges the base in, waits for the new head's CI and merges that head itself (§ Merging,
Waiting for the new head), so after `base merged:` the agent leaves it running until it exits. A
`base merged, <cause>:` refusal goes back to the conductor or the lead as any other refusal does. A
`held:` refusal leaves the PR for you.
The round passed, so the agent writes no stop note: it sends its conductor `review-<slug> passed on <sha>: <the held: line>`, and the conductor closes the builder.
A stacked story that `review` holds until its parents merge
(`held: <slug> waits for <p> to merge`, printed after `swarm: `) sends that line as its stop note.
So does one whose dropped-lines check waits for an open parent, above. The conductor then nudges
no builder and starts no review agent. Once <p> merges, its Stacked rule has the builder merge it
in, and the new head gets a review agent.
It replies with the file and what the last command printed. A round whose findings the builder
declined, each with a reason the agent accepts, and pushed nothing for, passes the same way. Every
`swarm.sh` call in its brief names the project (`SWARM_PROJECT`), as the agent runs in the story's
worktree. With findings to fix, it writes the
review to `.swarm/reviews/<slug>.round.md` instead: the review file is read as a finished review of
the head on its `head:` line the moment it exists, by `swarm.sh wait review-<slug>` and by the
`queued:` check of which heads have a review, so the agent writes it only on a pass or when it stops. It then runs
`swarm.sh wait --stall <slug>` and `swarm.sh tell <slug> findings <the round file>`, so the findings
go at once and count their round now; a tell that finds the builder busy is queued and sent when its
turn ends (above), and the agent then waits out that turn, then the delivery, with one bounded
command in the background (its marks under `.swarm/tells/` gone but `.sent`, 15 minutes at most,
since a check that has not looked for 10 minutes counts as stopped; an `.undelivered.md` there, or
the limit, stops the agent). A delivery
that held the story for the lead or stepped the build up leaves `.sent` too, so before it waits for
the fix the agent reads the story's `held_for:` line, which stops it, and the events log's
`escalate` line for a findings step-up, after which it tells the new builder nothing and waits on
it. Every wait on the builder that is not for a fix is `wait --stall <slug>`, which ends once the
builder's turn has. That includes the wait before a tell, so the tell goes at once. It also includes
the wait before the bounded delivery check of a queued tell, so a push cannot end it and leave the
queued tell to land on another head. Every wait for a fix is `wait --stall --past <head> <slug>`. It
comes after a findings tell, after a wording nudge or a green-step nudge, after a queued tell is
delivered (a delivery that stepped the build up too), after the round file goes as a nudge to a
stepped-up build, and when `review-agent --next` refuses because the builder is still at work in the
worktree. `<head>` is the head the fix goes on. After a tell,
that is the worktree's HEAD just before the tell goes. For a queued tell, it is HEAD just before
the agent waits for the delivery check. A push the builder made before it had the tell then does not end
the wait. The wait also ends with `pushed <sha>` once the builder has pushed a new head (the
`wait --past` paragraph above). The agent goes on from it at once and reads the builder's pane for
declined findings, without waiting for the turn to end. The agent carries on when a wait prints
`idle`, or `done` for a builder with no Claude session. With
`escalate_ladder` set, a stall it steps up (`stepped up:`), or a step-up or restart already running
(`stepping up:`), is waited on again, and a build stepped up after the round's findings were told
gets the round file as a nudge, since its handover brief pastes only the review file; a wait that
ends any other way (stalled, stuck, timed out) stops the agent. When `tell` says the build was
stepped up, the agent waits on the new builder, which has the findings in its handover brief. A
`tell` that fails but says the findings count as delivered, or as a round, was sent: the agent
reads the builder's pane when `tell` says to, resends the findings as a nudge only when they never
arrived, and carries on. When `tell` says the story is held for the lead, or its step-up failed
partway, the agent stops. Once the
builder has pushed, the agent runs the green step on the new head with `wait-pr --head <that head>`,
since right after a push GitHub can still report the old one; when that wait says the PR's head is
another, the push never landed, and the agent nudges the builder naming both heads and runs
`wait-pr --head` on the same HEAD again before it calls the builder idle without a commit, then
`swarm.sh review-agent --next
<slug> <PR URL>`, and reviews the round that prints in the same session. When every finding to fix
is wording (a comment, doc or error-text line that misstates the code), each citing the one
`file:line` it rewrites, the agent sends the round file as a nudge instead of a findings `tell`. A
nudge is no round, so the ladder does not move. Once the builder's push is green, the agent runs
`swarm.sh review-agent --recheck <slug> <PR URL> <the head it reviewed> <each file:line>`, each path
relative to the repo root, in place
of `--next`. A pass writes the review file, and the agent hands the PR on as for any pass, with the
rechecked head. A refusal that names `--next` counts
the round, and the agent runs `--next` and a full round. If the builder goes idle
without pushing, the round passes when the builder declined each finding with a reason the agent
accepts, rebutted in the PR as its own declines are; the agent stops otherwise, as it does when the
wait fails. A stop before a pass writes the review file
with two lines, `head: <the PR's head>` and `stopped: <why>`: with no `## Findings` heading it is no
pass. The agent then tells its conductor with a note, `review-<slug> stopped on <sha>: <why>`
(`swarm.sh tell <conductor> note`), since the conductor reads no review file. The conductor acts on
the why as on its own wait on the builder: a stall or a stuck builder by its give-up and stuck rules,
and a builder that pushed nothing with one nudge, then a new review agent once the builder is idle.
A second stop of the story for the same reason goes to the lead. With no conductor running, the
tell fails, and the agent's reply says the lead takes the story; `wait --lead`'s `stopped:` line
(§ The lead) brings it to the lead. The next head the builder pushes
gets a new review agent when `watch` reports its checks finished.
A wait or merge the agent runs in the background that is killed, or exits with none of the endings its brief names, runs once more.
A second such end is a stop, `stopped: <the command> ended twice with no answer: <what it printed last>`.
After a pass, that stop keeps the pass file and sends only the stop note, as a failed merge does.
The agent never ends its turn on a question, since no one reads its pane.
How each kind of stop reaches an owner:

- A moved head. A builder can push while the old review agent is still in its session (mid-round,
  or after a pass while `swarm.sh merge` runs). `watch` prints `checks finished` for that head once,
  and `review-agent` refuses the conductor's start then. So the agent follows the new head in the
  same session at three points: in the green step, when the builder
  pushed past the start head before any findings went out; at the review's end, when the worktree's
  HEAD moved; and on `review --head`'s refusal. It writes no review file for the old head, runs the green
  step on the new head (`wait-pr --head <that head>`), then `swarm.sh review-agent --next <slug>
  <PR URL>`, and does the round that prints: the same round on the new head, with its dropped-lines
  check and PR body check again. When `--next` refuses because the worktree is not at the PR's head or has
  uncommitted changes, the builder is still at work: the agent waits for it and follows again. A
  second such refusal on the same head ends the agent with `head moved:` and a stop note. A worktree
  that has uncommitted changes at the review's end, with HEAD still at the head it reviewed, is no
  moved head. The gates read GitHub and the PR's merges, never the worktree, so what they found
  stands. Round 1's tests under `review_verify = full` run in the worktree and may have read those
  changes, so the agent drops what they found. It waits for the builder and checks again. It follows
  HEAD if HEAD moved by then. If the worktree is clean at that head, it reviews the head again in the
  same session and round: the PR body again, and the tests its round line lets it run. Otherwise it ends with `head moved:`
  and a stop note. Besides those two, only `merge`'s moved-head refusal and a step-up still end the
  agent with `head moved:`.
  The merge one sends the conductor the stop note, its why that `head moved:` line, and the
  conductor starts the review agent again on it. A `head moved: stepped up:` stop sends none: the
  head is the same, and the new builder's push gets its review from `watch`. When
  `review-agent` refuses because `review-<slug>` is still working (it is ending the turn that sent the
  note), the conductor starts it again once `swarm.sh wait review-<slug>` returns, the one wait on a
  review agent it runs.
- A worktree behind the PR. `review-agent` refuses while the story's worktree is not at the PR's
  head. When events.tsv has `merge <slug> base-merged <that head>`, the head is GitHub's merge of the
  base into the PR, and the refusal says so: the merge that made it waits on it, so the conductor
  starts nothing. With no such line, a second refusal on the same head with the builder idle gets
  one nudge, by what the refusal says. A worktree at another commit is behind the PR, so the builder
  pulls the PR's head (`git pull --ff-only origin story/<slug>`). A worktree with uncommitted changes
  is not fixed by a pull, so the builder commits and pushes them, or discards each by copying its file
  aside. The conductor starts the review agent again once the builder is idle.
- A PR in another repo. `review-agent` reviews a PR only in the story's worktree, so it refuses a PR
  whose owner/name differs from the one the worktree's GitHub origin names, a fork of the same name
  included. When they differ, `gh api` reads each repo's current owner/name, so a repo that was renamed
  or moved still matches. When gh cannot read one, `review-agent` refuses and starts nothing. It records the PR in `.swarm/unreviewed/<slug>`, under the story's epic, and the
  copy of the conductor's report the lead's drive keeps names it under `## PRs no review agent reviewed`.
  The conductor starts nothing for that PR and names it in its report as not reviewed.
- A passed head. `review-agent` refuses a head its findings file already passes (as `_review-pass`
  reads it) once the story has left `ready`, so a `checks finished` line after a pass never starts a
  second review that could send findings to a PR its merge is landing. A story still `ready` never
  got its hand-off (`review --head` failed), so a new review is how it goes on. The lead moves the
  file aside first to review a handed-off head again.
- A held stacked story. Its stop note waits for the parent's merge, as above.
- A fix-main story. It has no epic, but an epic's conductor builds it. The review agent's stop note
  goes to the conductor that started its build (the pane on its `story` line in events.tsv, named in
  a tab record as a conductor), as a merge note does, not to the backlog's.
- A merge that Claude Code denied. The agent runs nothing in its place, and its stop note gets a second line, `needs-user: merge refused by Claude Code: <the reason it gave>`, which puts the PR on the user's list ([a merge Claude Code refused](reference-merging.md#merging)).
- No conductor. When the note's tell reached no conductor that still runs (no pane, its report
  written, or started again since), `wait --lead` prints `stopped: <slug> (<the note>), exit: ...`
  until a review agent starts on the story again, the story is no longer `ready` or in `review`, or it
  leaves the board. A story in review that
  waits on the user's merge gets none, and a note younger than 120 seconds waits for its tell.
It judges each finding against the story's touches and **Done when**. A point that only a change to a file
outside the touches can fix is out of scope; a gap in the PR's own code is a finding, even where the
touches do not name it. Its brief also carries the rules a builder gets, in the same order:
swarm-dev's [`rules.md`](../rules.md) first, then the project's own. It carries no checklist, since
the agent reads no diff. The fallback reviewer, which reads the diff in codex's place, gets the same
scope rule and rules, and the checks the lead used to make by hand. Two of them are exceptions to the
scope rule, and both are findings even when the file to fix is outside the touches. A comment, doc or error-text line that the changed code no longer matches
is reported at its `file:line`. A PR that changes what a user runs, sees or must do, and does not
update README.md, AGENTS.md, docs/ or the command text to match, is reported at the stale doc's
`file:line`, or at the change when no doc covers it yet. The brief's example is swarm-dev's own
`env:` line, which kept describing the old env allowlist after the code changed. After the checks, the
fallback's brief carries the lines of the story and its epic that hold a `(user, <date>)` mark. Each is printed as it stands, with
its `path:line`, cut at 1500 bytes on a character boundary, and that brief tells the fallback to read
each decision in full at that line. Together they take at most 2000 bytes; past that, the brief says
how many were left out and which files hold them. A mark inside code or a fenced block, or in the
story's own **Done when** (which the brief already quotes), is not a decision. A PR that contradicts
a decision is a finding, even when the PR is stricter. The fallback reviewer gets the decisions
only when codex-review knows the story (`SWARM_STORY`). The review agent writes to the absolute
path `<project>/.swarm/reviews/<slug>.md` (its working directory is the worktree, outside the
project), and replies with that path. It writes the file in one go once the round's gates are done,
after `review-agent` has removed the one from an earlier head. The file starts with `head: <SHA>`,
the PR's head, which `review-agent` reads from `gh` and puts in the brief, then `codex skipped:
<why>` when the PR body says codex was skipped. Under them go the findings to fix,
each with its reviewer and file:line, then, under one `## Handled by the review agent` heading, the
findings it declined with their reasons and the points raised outside the story, marked out of
scope. It uses no `## Declined` or `## Out of scope` heading, since it has logged and rebutted
those already.
With findings to fix, the same review
goes to `.swarm/reviews/<slug>.round.md`, the round file the agent tells the builder, and the
review file is written only on a pass or a stop (above).
`review-agent` refuses, starting nothing and leaving the last review's file in place, when the board has a story named
`review-<slug>` (whose builder would hold the same agent name), when the worktree is not at the PR's
head or has uncommitted changes, when its findings file is a pass of the PR's head and the story is
no longer `ready`, when another agent of the project runs under `review-<slug>`'s agent name, or when
`review-<slug>` is still working or still open with no findings file (idle while a background wait
runs, not finished). Agent names are compared at herdr's 32-character cut. herdr refuses a longer name, so
swarm.sh cuts every name to its first 32 characters. Two slugs that share those characters then share
one herdr agent: `review-review-pane-closes-after-merge` and `review-review-pane-closes-after-handover`
were both `review-review-pane-closes-after-`, and the second story's review read the first one's agent
as its own review still running. So when the cut name is held by an agent with a different full name,
`review-agent` refuses with a line naming both agents and the limit, as every agent start does
([reference-building.md](reference-building.md#building), **Agent names past 32 characters**). Two names
within 32 characters are never cut and start as before. It moves the last review's file aside
before the new agent's brief goes, puts it back if herdr cannot start the agent, and deletes it once
the agent has started.
It also refuses, the same way, a story whose text below the front matter changed after its build began ([reference-building.md](reference-building.md#commands)).
When the start fails, `review-agent` first reads the error. If herdr may
have sent the brief (its reply could not be read, or the brief was sent and not taken up) and
`review-<slug>`'s session reads busy or waiting (herdr's working or blocked for codex), or reads idle
with the brief in its log (a review agent sits idle while a background wait runs) and its login has not
expired since, it says the
agent is running, records the head, keeps the file aside as `<slug>.md.prev` and exits 0; `wait
review-<slug>` then waits for a new file. If herdr may have sent the brief to an agent that is not
running, it keeps the file aside, records no head and fails, saying how to close the pane and start the
review again; so does a start whose agent herdr cannot list, since its state is unknown. In every
other case (herdr surely sent nothing, no pane, a session that is gone, or one herdr has no status
for), it closes the pane, puts back the file it moved unless a new findings file is already there,
and fails. A `.prev` an earlier start left, with no findings file since, stays where it is. For a story stacked on
parents, the brief names their branches: their code is in the diff against the base, but the agent
lists it neither as a finding nor as out of scope. A wait on a review agent, `swarm.sh wait
review-<slug>` in the background, is the lead's, for a kept story; the conductor runs one only to
start a review again after a stop note on a moved head, once the agent that sent it ends its turn. A review
agent goes idle while its waits run in the background, so for an agent agents.tsv records as role
`review`, that wait, like a wait on a conductor, holds on until the findings file exists, and fails if
it times out without one. That wait's limit is an hour by default (`swarm.sh wait review-<slug> [ms]`);
a review agent that spans rounds (a builder's fix and CI each) can outlive it. The review
agent sends its own findings to the builder with `swarm.sh tell <slug> findings`, and logs them. A
round is one review whose findings went to the builder; a review started again (head moved, no
findings section, a review agent that timed out or crashed) is not one. A review on the latest head
whose findings are all declined is a pass, never sent to the builder. Each declined finding is
rebutted in the PR with a reason and logged with `log-finding --declined <reason> --reviewer <who>`:
`nit` for a nit, an edge case or a low-value point, `out-of-scope` or `wrong` where they apply,
`deferred` for one the round cap holds back from round 2 or `demote_kinds` holds back before it, and a point already declined with the
reason it was first declined with. Before a story goes to review or
merges, `review --head` and `merge --head` check that the PR's head is still the one the agent
reviewed. Both also take a head that adds only git's own clean merges of the base to it.
They take a head whose only new commits merge the base in and leave the PR's own diff as it was too, and print `review carried: <old> -> <new> (base merged only)`.
A PR whose head has been green and mergeable for `queue_minutes` with no
review agent on that head is `queued`: `watch` returns `queued: <repo> #<n> <branch> green <m>m with no review on <sha>`,
and `next` prints the same line, naming the conductor, for the lead to send it (§ Settings, `queue_minutes`). `tell`'s kind (`findings`, `nudge`
or `resume`) is required and goes in the audit log. `tell` sends only to an idle session. A tell
to a builder that is still working is queued and sent when its turn ends (§ A tell to a busy
agent is queued). So is one to a builder waiting on a prompt (the line names what the prompt is), or
whose session gives no state. `tell` refuses a builder whose session is gone. A builder listed as waiting whose pane shows an empty input box
is told (§ Building, under **The goal.**). herdr can read a pane idle through a whole turn, so a message or brief
(a `tell`, or a start's brief) counts as taken when the agent's own Claude session shows it, too: the
session reads busy or waiting (when it read idle before the send), or its log
has the message as a new prompt (for a `tell`, the file's first line). herdr's own status, even
`unclear`, does not outweigh that. When the session read idle before the send and shows no sign of it,
the message goes once more, and the command fails if it still shows nothing. A message herdr sent to
an agent whose session was not idle before the send (not listed yet, busy, or unreadable) counts as
taken only when its log has it, and is never sent again; neither is one to an agent with no session
to read (codex). When nothing shows a turn, the command succeeds and warns that herdr sent it the
brief and did not show the turn start, but only if herdr read the agent before the send and reads
it, with no turn finished since, idle both times or done. With no read from before the send, it
fails, saying the agent may or may not have it. To reach a busy conductor, the lead runs
`swarm.sh tell conduct-<epic> note <file>`. It appends the file under a timestamped header to
`.swarm/inbox/conduct-<epic>.md`, and only for a live conductor of this project.

- The header says who sent the note, by the pane `tell` ran in: `From conduct-<epic> (<UTC time>):` from a conductor's, `From review-<slug> (<UTC time>):` from a review agent's.
- A note from any other pane is headed `From the lead (<UTC time>):`, and so is one whose pane cannot be matched to a running agent of this project.
- A note to a conductor that has written its report is refused with the exit: read the report, close the conductor, and start a new one with `swarm.sh conduct <epic>` or `swarm.sh conduct --backlog`.
- That note's text goes to the lead, as does one to a conductor that has retired or is gone ([reference-lead.md](reference-lead.md#the-lead)).
- A note is not lost when the conductor moves its inbox while `tell` writes: `tell` reads the inbox back, and writes the note again when it is not there.
- So a note may arrive twice, under the same header both times.
- When the inbox moved during each of 5 writes, `tell` exits 1 and says to send the note again.

A conductor
whose turn has ended (idle, or busy only with background jobs, as `upgrade` reads it) also gets a
short prompt telling it to process its inbox now, by the steps below, run `swarm.sh unblock
--startable <epic>` (or `--backlog`) and start what it prints, then end its turn, leaving any wait or
watch it has running alone (it starts one only if none runs). A wait can run a long time before it
returns. `tell` sends the prompt once and returns without waiting for it to be taken up. One
conductor gets at most one such prompt a minute: `.swarm/inbox/conduct-<epic>.woke` holds the last
one's time, set under `conduct-<epic>.lock` so of two notes at once one sends it (a lock left over a
minute is cleared; one held past 5 s is warned of). A note also leaves one check pending in the
background (`conduct-<epic>.later`): once the minute since the last prompt is up, it prompts the
conductor that holds the name then, if the inbox is still there and no prompt went out meanwhile. A
prompt sent while the check waits moves the check once, to the end of that prompt's minute. So a
burst of notes sends one prompt now and one a minute later, and a prompt that was dropped, or
answered without reading the inbox, is sent once more.

- The check runs in a session of its own, from the project's main checkout.
- So it outlives the command that left the note, that command's pane, and the worktree the command ran in, which a merge removes.
- A signal that ends that command while it still runs ends the check with it.
- It does not outlive a restart of the machine: a note left over 3 minutes after the check began starts another.

A prompt that fails is warned of and its time
taken back, so the next note tries again. No prompt goes to a conductor mid-turn, one that has
written its report since the note, or one that `upgrade` asked for a handover and has not yet told to carry on
(`conduct-<epic>.upgrade`, which upgrade touches each round and which is ignored once an hour old). After each `wait` or `watch` returns, the
conductor moves the inbox with `mv` to `conduct-<epic>.reading.md` beside it (so a note added
meanwhile starts a new file), reads that copy, acts on it and deletes it. A copy already there is a read that was cut off,
so the conductor reads and deletes it first. It does all of this once more just before it writes its
report, so a note left after its last wait is still read. Once a new conductor has started,
`conduct` hands the lead the notes in both files, then clears them and the `.woke`, `.later` and `.upgrade` beside them, so it never acts on notes left for the one before.
A file it could not hand over stays, with a warning. A `conduct` refused
because the epic's conductor is still running leaves them alone. The conductor closes a builder only after both
reviews pass, so the fixes are made by the agent that wrote the code, with its context. A pass
that finds only nits, edge cases outside the story, or points already declined counts as passing: a
reviewer built to find edge cases never comes back empty, so waiting for an empty pass never ends. Each builder
also proves its tests can fail: it breaks its fix and watches a test fail. Before its PR opens it
breaks the fix in place and restores it with cp; after the PR opens it breaks the fix in a copy of
the worktree without `.git`, made outside the worktree, and deletes the copy, so the worktree stays
clean for the review agent.
