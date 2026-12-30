---
description: Use when asked to plan an epic or split it into stories. Scopes an epic (docs/epics/<slug>.md) into adversarially-checked stories with a herdr swarm — every agent in its own pane
argument-hint: "<epic-slug>  e.g. firewall-end-to-end"
---

The board is the directory `swarm.sh config board_dir` prints (`docs/` unless the project's
`.claude/swarm/config` says otherwise); every `docs/epics/` and `docs/stories/` below
is inside it.

Scope the epic `$1` into stories. Run it as a swarm so the user can watch every agent; do not
decompose it yourself in one pass, except for a small epic (step 0). Requires herdr (`HERDR_ENV=1`); if not inside herdr, say so and
stop. If `$1` is empty, list `docs/epics/*.md` (not the README) and ask which. If the epic does not
exist, help the user write it from `docs/epics/README.md` first.

Every agent writes its answer as JSON to `.swarm/$1/<name>.json` — with its `.json.partial`, the only files it may write —
and replies with that path. Put each prompt below in `.swarm/briefs/$1/<name>.md`, then:

    swarm.sh agent scope-$1 <name>-$1 "$PWD" <role> .swarm/briefs/$1/<name>.md
    swarm.sh wait <name>-$1        # run in the background, one per agent

`<name>` is the agent's name below (`survey`, `lead`, `skeptic-<slug>`, `codex`, `critic`, `split-critic`).
Its agent runs as `<name>-$1` (`lead-$1`, `skeptic-<slug>-$1`), and its brief sits under `.swarm/briefs/$1/`, so another epic's plan can run at the same time with no clash.
Use `<name>-$1` wherever a command below takes the agent's name.
An agent name is cut at 32 characters; when two would share their first 32, `swarm.sh agent` refuses the second and says why.
A plan started before agents were named per epic has agents named `<name>` alone, which `swarm.sh wait --lead` still reads.
On a resume of such a plan, close each of those still open (`swarm.sh close <name>`) before you start `<name>-$1`, even one with only its `.partial`: the new agent carries on from it, and two agents must never write one file.

**Closing.** Once you have read an agent's `.swarm/$1/<name>.json`, run `swarm.sh close <name>-$1` for
it (each survey, the lead, each skeptic, codex, the critic and the split critic): its work is done,
and an open pane sits idle for hours. Never close an agent while only its `.partial` exists: that
run is unfinished, and the agent may be started again from it. The one exception is an agent stuck
on an error, which you restart as /swarm-dev:swarm says: `swarm.sh close <name>-$1`, then start it
again. A pane still working is left open, and your report names it. Once every pane is closed and
before the board PR opens, `swarm.sh next` offers `plan-epic $1`, either as its step or as the line
`idle: epic $1 has no plan running, exit: /swarm-dev:plan-epic $1`, and `swarm.sh wait --lead` can
print that line. Either one is this run waiting for the user's approval, not a plan to start again.
Once the lead is closed and before a reviewer has written its file, the line is `idle: epic $1 has a plan whose lead is done with <n> stories, and its reviewers come next, exit: /swarm-dev:plan-epic $1`, and the step's why says the same.
That one waits on nobody: start step 3's reviewers.

**An expired login.** If a `wait` prints `auth`, that agent stopped on "Login expired · Please run
/login". No agent can fix that, and only the user's `/login` clears it. Stop, and tell the user to
run `/login` and nothing else. Once they say it is done, write a file that says "Your login is
renewed: resume where you stopped.", run `swarm.sh tell <name>-$1 resume <file>` for each agent whose
`wait` printed `auth`, and wait on each again in the background.

**Resuming.** An interrupted run picks up where it stopped: before starting an agent, check for
its output file. If it exists, parses as JSON and is newer than `docs/epics/$1.md`, reuse it and do not
start that agent again; an older one belongs to a previous plan, so start the agent. A `.partial` file is an unfinished run, not a result: start the agent, which carries on from it. Delete a `.partial` that is not newer than `docs/epics/$1.md` (for the split critic's, than the board PR's worktree) first: it belongs to a previous plan. A resume also starts a skeptic for each story the critic's file moves to `risk: high` that has no skeptic file yet.

Every brief begins with the ground rules: *You are scoping docs/epics/$1.md; read it first, then read `${CLAUDE_PLUGIN_ROOT}/rules.md` (its full path written out).
Read-only — write nothing except your output file and its `.partial`, never commit, never touch real cloud or
credentials. Write `cd <dir> || exit 1 && <command>`, never `cd <dir>; <command>`. If `<output>.partial` exists, a run was cut off: start from it and carry on, do not redo it. Write your findings early to `<output>.partial` and update it as you go, so a timed-out turn loses one item, not all, then rename it to the output file as your last step: only the output file means you finished. Cite evidence as file:line. Keep free text short.*

**0. Size** — judge the epic from its **Done when**. An epic of at most 3 stories with no `risk: high` is
planned by the lead alone: you write the stories in a board-PR worktree (`swarm.sh board-pr start scope-$1`),
not the main checkout, commit them there, since codex sees only committed changes, run one `swarm.sh codex-review`
pass over them in that worktree, and report as below. A story whose merge can spend money (it adds or changes a CI job or schedule that runs against real cloud, raises a spend cap, or turns on something billed) gets `costs: money`, as in step 2. Check every story's `touches` yourself, since your codex pass is the only review: a bare file where the story changes only part of the file gets one `file:part` entry per part instead. A board outside the project's repo is edited where it is
(`board-pr` refuses it): write the stories there and skip the worktree and the commit. Skip steps 1 to 3, and start no agent.
A large epic, one you judge at more than 8 stories (too big for one full run) whose **Done when** holds goals that can ship apart, becomes child epics instead of stories, planned by the lead alone in the same board-PR worktree (or, for a board outside the project's repo, where it is, with no worktree and no commit, as the small path does): write one `docs/epics/<child>.md` per goal, with front matter `status: active` (`status: later` when $1 is `later`, so its children wait for the user as it did), `parent: $1`, and `depends_on` (the parent's dependencies plus any sibling it builds on, never the parent itself), and a body with its own **Done when**, out of scope, constraints and your part, and an **Areas:** line naming the `file:part` areas it will change, each child small or medium.
Set the parent's `status: split`: nothing plans a split epic, and it counts as done once none of its children is left on the board.
`swarm.sh next` offers `plan-epic <child>` for each child in turn.
**The split critic.** No child's verifiers see the whole split, so before the board PR start one `split-critic` agent, role `critic` (read-only), on the parent and the drafted children (its brief names their paths).
It answers four things: every parent **Done when** item maps to exactly one child (it names the missing and the duplicated items); the children build in their `depends_on` order; no child is too big for one full plan; no child's **Areas:** line names a bare file where only part of it will change (the finding names the `file:part` entries to write instead).
Output `.swarm/$1/split-critic.json` `{findings:[{kind, why, fix}]}`; `swarm.sh board-pr open scope-$1` refuses a split with no such file, or one older than the board PR's worktree, and records the PR in `.swarm/$1/split-pr`, so `flow` counts a split whose critic found nothing too.
On a resume, reuse its answer only when it is newer than the board PR's worktree (not, as **Resuming** says for the other agents, than `docs/epics/$1.md`); an older one is an earlier draft's, so start the critic again.
Fix or decline each finding.
Then commit (in the worktree), run one `swarm.sh codex-review` pass, report the children with their **Done when** and `depends_on` and the critic's findings with what you did about each, and open the board PR as the small path does.
Skip steps 1 to 3, and start no agent but the split critic.
Once the board PR is open, log each split-critic finding against it: `swarm.sh log-finding --reviewer split-critic <kind> <board PR URL> '…'` when you fixed it, and `swarm.sh log-finding --declined <reason> --reviewer split-critic <kind> <board PR URL> '…'` when you did not.
**What the split critic missed.** When a child's own plan, a later board PR or a build finds a gap that belonged to the split (a parent **Done when** item no child covers, a missing child epic, a dependency order fix), log it against the split's board PR: `swarm.sh log-finding --reviewer escaped split-gap <split's board PR URL> '…'`. `swarm.sh flow`'s reviewers section sets the critic's fixes beside these escaped split-gaps, per split, and its cost section gives the split critic's tokens a row of its own. On a board outside the project's repo there is no board PR: the critic still runs and you fix or decline each finding, but log-finding needs a PR, so neither its findings nor later split-gaps are logged, and `flow` does not count that split.
A medium epic, any other, gets the full run.

**1. Survey** — role `survey`, in parallel: one agent (lands, constraints and overlaps together) unless the epic's text names another repo, three then (one, when a survey already exists; see below). The single agent is named `survey`, so its output is `.swarm/$1/survey.json`. Output `{summary, facts:[{fact, evidence}]}`.
- `survey-lands`: where the change lands — packages, functions, tests, fixtures, golden files,
  and which existing tests must change.
- `survey-constraints`: the project's ADRs, policies, safety rules and
  `AGENTS.md` rules, and hygiene and audit tests it would trip.
- `survey-overlaps`: `docs/stories/`, `docs/epics/`, open PRs, the last 20 merges; which existing
  stories this epic absorbs, blocks or depends on.

When a survey already exists (the user's, yours, or one from an earlier plan for a similar repo),
start one `survey` agent that checks it against the code and covers only what it misses, and give
the lead that survey and any earlier plan too. One survey is enough for a
one-repo epic; the review in step 3 is where the plan's bugs turn up.

**2. Decompose** — one agent, `lead`, role `lead`, given the survey files. Output
`{stories:[{slug, title, kind, risk, costs, repo, scope, done_when, needs, touches, depends_on, estimate_lines, easy, fix, port}], waves, contradictions}`.
`needs` names each `depends_on` story with what the story uses from it (the file, the function, or a `kind: lead` story's **You:** step), empty when it has none; the scope's opening line is written from it, so the two agree.
`touches` entries are `file:part`, the part starting with the function or section name the story changes. Write a bare file only when the story changes the whole file: a bare file clashes only with the same bare file, so a bare file hides a clash with a story that names a part.
`repo` is the repo the story changes, by its directory name in `swarm.sh config repos_dir`; leave it
empty for the project's own repo. It is required when the project is not a git repo.
An agent's story changes one repo: when the change spans two (a template repo and an app rendered from it), write one story per repo, since `board-pr open` refuses a story whose `repo` and `touches` name two repos.
Do not split a plan further than the work. Fold these shapes, and name each fold under `contradictions`:
- The same steps repeated for each item (a namespace, an app, an account) are one story that runs them in order and stops at the first failure, unless the items need separate merges or approvals. The one-repo rule and the size cap below still hold for an agent's story.
- One small change in many repos that one tool run makes is one `kind: lead` story whose run opens the PRs. Its `repo` and `touches` name only the repo the tool runs from, and its scope lists the others.
- A step the survey found already done is no story.
`estimate_lines` is the lead's guess at the PR's size; `easy` is true when it is under about 100 lines, adds no new command and no shared helper in `bin/swarm.sh`. A story is capped at one new command or one changed behaviour and about 300 lines; split a bigger one. A story that adds detection logic (a new alert, check or classifier) and runs over about 200 lines is split before the board PR.
One agent story is one PR (a `lead` story may end with no PR, for example an approval, or with one in each repo its run changes); `done_when` must be able to fail; `kind` is code | docs | chore |
lead (real cloud, credentials, or a step by the user, marked **You:**), by swarm-dev
`docs/method.md` § Who does what; every step in the epic's **Your part** is in a `lead` story,
and a merge is never a story of its own; `risk: high` only for real-cloud, teardown,
credentials and safety paths; `costs: money` on any story whose merge can spend money (it adds or
changes a CI job or schedule that runs against real cloud, raises a spend cap, or turns on something
billed): with `merge = agent`, `swarm.sh merge` holds its PR for the user; no shared hot file (`AGENTS.md`, `STATUS.md`, and the config, schema and
check files `AGENTS.md` names as shared) in more than one story; give a story `depends_on` only when it uses something the other adds (named in `needs`) or shares a `touches` part, never for ordering alone (waiting on a `lead` story's **You:** step is a real need): maximise concurrency by default; a `depends_on` chain is at most 3 stories deep, and a story's scope opens with what it needs from each `depends_on`: the file, the function, or a `kind: lead` story's **You:** step;
reuse existing
stories by slug; record every disagreement with the epic under `contradictions`. If a survey
failed, it says what it could not check. A check that several stories repeat (a freeze, a pinned
SHA, an empty deploy queue) is written once, in the epic, under **Checks before every stage**,
and each story points at it: copied into five stories, one wrong assumption needs five fixes.
Code that adds a flag or setting ships with it off, so merging the code changes no behaviour; turning
it on is a separate `lead` story with its own PR. A PR that both adds code and switches it on cannot
tell you which of the two broke something, and cannot be rolled back one half at a time.

**3. Verify** — in parallel, a chain at most 3 deep (this session, the one running plan-epic, checks chain depth over the whole graph):
- one `skeptic-<slug>` per `risk: high` story, role `skeptic`, capped at five (say which were not checked), given the `depends_on` graph. An epic with no `risk: high` story gets no skeptic.
  It tries to refute the story: a `depends_on` chain through it more than 3 stories deep, wrong about the code, too big for one PR (over the cap of one new command or one changed behaviour and about 300 lines in step 2, by its `estimate_lines`), a story that adds detection logic (a new alert, check or classifier) and runs over about 200 lines by its `estimate_lines`, an unstated dependency, a `done_when` that passes while the work is broken.
  Output `{sound, problems:[{why}], fix}`; unsure means `sound: false`.
  It also asks the security pass's questions of the plan, as codex asks them of the story's code (**The security pass** in docs/reference-building.md): how it handles and logs secrets, its auth and permission checks, injection and input validation, least privilege, and what fails open.
  Each such problem's `why` starts with its kind: `security-secrets`, `security-auth`, `security-injection`, `security-privilege` or `security-fails-open`.
- one `codex`, role `codex` (read-only, a different model family): missing stories, stories too
  big for one PR, `done_when` criteria that could pass on broken work, and overlaps within a wave.
  Its brief says the review needs no GitHub login: a repo's `AGENTS.md` may ask for
  `gh auth status` first, which fails inside codex's sandbox, and codex then stops without reviewing.
- one `critic`, role `critic`, given the `depends_on` graph and the waves: what the plan missed — a change the epic's
**Done when** needs that no story makes, an unrespected constraint, a test or doc nobody updates, a
  real-cloud step hidden inside an agent story.
  For every story, skeptic or not, it also checks: a story that should carry `risk: high` (real cloud, teardown, credentials, a safety path) and does not, a `touches` clash inside a wave, a bare-file `touches` entry in a story that changes only part of the file (the finding names the `file:part` entries to write instead), a `depends_on` story that shares no `touches` part with it and that its `needs` does not name, for each dependency (disjoint touches: drop the dependency, or name it in `needs`; a `kind: lead` dependency's **You:** step counts as the need when `needs` names it),
  and a `needs` entry that names nothing the dependency's own scope adds (a file or function it creates or changes, or a `kind: lead` dependency's **You:** step), a wrong `kind` (an agent story that needs real cloud, credentials or a person), and a missing or wrong `costs: money` (a story whose merge can spend money).
  A story's **Done when** names only what the builder's session can show, never something only the conductor or a merge can.
  It also answers one question for the whole plan: what is the smallest set of stories that meets the epic's **Done when**?
  It names each story, `lead` step or decision the plan adds beyond that as a finding of kind `over-built`, with what it would drop.
  It reports each shape step 2 folds that the plan still splits, and each story that is only a merge, as a finding of kind `over-split`, with the count of stories the fold would save.
  The lead adopts or declines each as with any finding.
  Under 250 words for the whole-plan part, plus one short line for each story that has a problem.
  Output `{findings:[...], stories:[{slug, why}]}`.
  A story moved to `risk: high` in review (by the critic or this session) gets its `skeptic-<slug>` before the report, within the cap of five.

**The size line comes first in the report.**
It gives the count of stories and the plan's summed `estimate_lines`, beside the epic's own stated size ("no size stated" when the epic gives none).
When the summed lines are more than twice the stated size, the line says so in plain words, so the lead can split the epic or tell the user.

**Then report**, after the size line, in this order: which stories had a skeptic (or "no skeptic: no `risk: high` story"); refuted stories and why, with the critic's per-story problem lines beside them; contradictions; codex and critic findings
the plan does not answer; the surviving stories with `kind`, `estimate_lines`, `touches` and waves; which stories carry `risk: high` and why; stories ÷ longest chain (this session checks chain depth over the whole graph, since skeptics run only on `risk: high` stories); then **What you will do**: every `lead`
story, what each needs from the user (its **You:** steps), and, with `merge = human`, that the user
merges the resulting PRs. Ask before
writing anything. Before each approval point (this one, and the small path's and the split's question
before `board-pr open`), run `swarm.sh grants $1`: when it lists `stories`, the epic's HLD lets you
write the stories and open the board PR without asking, and the report says the HLD's `stories` grant
did that. Without it, ask. (The small path has already written and committed the stories and run codex: it asks before
`swarm.sh board-pr open scope-$1 "<title>" <body-file>`, and runs `swarm.sh board-pr done scope-$1` once the PR
has merged, and has no agent to close.) On approval write one `docs/stories/<slug>.md` per story (front matter `kind`, `repo`
when set, `status: ready`, or `blocked` with `depends_on` and no other blocker line, `epic: $1`, `depends_on`, `needs` when a dependency shares no `touches` part, `touches`, `estimate_lines`, `easy`, `fix: true` only on a story that fixes shipped behaviour, `risk` when
high, `costs: money` when set; body: scope and **Done when**, with review fixes folded into each story's scope and Done when, never in a block of their own; a `lead` story also says what it needs from the user, one **You:** line per step that is theirs), open the board PR `scope-$1` with one `swarm.sh codex-review` pass, and `swarm.sh close
scope-$1`.
Give a story `loop: true` beside `fix: true` only when it fixes the swarm's own loop (the conductor, the review agent, the guard or the `wait` commands): `swarm.sh next` then names its patch at once.
A story the base already has under another epic, or under no `epic:`, is not this plan's: give this plan's story another slug, unless the plan folds that story in on purpose (the same topic).
To fold it in, name the fold under `contradictions` and put the line `Folds in: <slug>` in the board PR's body file, one slug to a line.
Without that line, `board-pr open scope-$1` refuses the PR and names the slug and its epic.
Never start a slug with `fix-main-`: swarm.sh keeps that prefix for its own stories, git ignores those files, and `board-pr open` refuses them.
Never start a slug with `conduct-` or `review-`, which a conductor's and a review agent's names start with: `board-pr open` refuses a new one.
Never end a slug in `-done`, or `-done` and a number: a retired agent's name ends that way, so swarm.sh would close the story's live agents as retired, and `board-pr open` refuses a new one.
In swarm-dev's own repo, write `port: true` on a story that ports code or rewrites tests and changes no behaviour, and list in its `touches` every `tests/` file it changes: its PR then ships in a patch.
Once the board PR is open, log every skeptic, codex and critic finding against it:
`swarm.sh log-finding --reviewer skeptic|codex|critic <kind> <board PR URL> '…'` when the plan adopted the finding, and
`swarm.sh log-finding --declined <reason> --reviewer skeptic|codex|critic <kind> <board PR URL> '…'` when it did not.
A skeptic, codex or critic finding the plan had already fixed when it was raised is logged with `--stale "<why>"` in place of `--declined <reason>`.
The kind is a short kebab-case name for the class of mistake, and `<reason>` is `out-of-scope`, `nit` or `wrong`. Waves are then built with `swarm.sh story <slug>`.
