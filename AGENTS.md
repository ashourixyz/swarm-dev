# AGENTS.md

swarm-dev is a Claude Code plugin that turns an agreed high-level design (HLD) into merged PRs.
Agents plan it into epics, split each epic into one-PR stories and build them in parallel, each in
its own herdr pane and git worktree.
Read [`docs/method.md`](docs/method.md) before you run anything.
[`docs/lead-by-hand.md`](docs/lead-by-hand.md) lists the steps a lead still takes by hand.
[`llms.txt`](llms.txt) maps the rest of the docs.

## Before you start

Check these first. If any fails, stop and tell the user which one:

```bash
[ "$HERDR_ENV" = 1 ]            # you are inside a herdr pane; agents open in herdr workspaces (docs/running.md: Workspace labels)
command -v swarm.sh             # the plugin is installed and this session started after it
gh auth status                  # PRs, checks and merges go through gh
git remote get-url origin       # a GitHub origin; swarm.sh resolves the owner from it
```

`swarm.sh doctor` runs these checks and the rest a first run needs, one line each, with the command that fixes each missing piece.
A read-only review (codex, /code-review, a skeptic) skips these four checks.
It reads a diff and needs none of them, and `gh auth status` fails inside codex's sandbox.

Then set the project up and run the chain, in order:

1. `swarm.sh init`, from the project's git root.
   It leaves the board (`docs/epics/`, `docs/stories/`), `.claude/swarm/` with a config, the `.gitignore` lines, a CI workflow and a pre-commit hook that run `make check`.
   Both refuse files under `.swarm/`, the swarm's local state.
   With no `check` target in the Makefile, init says so. Add one, or CI fails every change that is not board-only.
2. `/hld <title>` (full name `/swarm-dev:hld`).
   It leaves `docs/hld/<date>-<slug>.md`, `status: draft` until the user agrees it, then `agreed`.
   Its `grants:` (`epics`, `stories`, `merge`, `release`) say what the swarm may do under it unasked. Only the user sets them.
   One epic with no HLD starts with `/epic <title>` instead; it leaves `docs/epics/<slug>.md`, `active` once the user agrees it.
3. `/swarm-dev:swarm`.
   It reads the board with `swarm.sh next`, plans the HLD into epics and stories, builds them, and loops until the user must decide.
   With the default `merge = human` the user merges each PR, unless the HLD over it grants `merge`. With `merge = agent` the swarm merges them.
   Run it again after each decision.

The board is `swarm.sh config board_dir` (`docs` by default).
If neither `<board>/stories` nor `<board>/epics` is a folder, run `swarm.sh init` and follow the root README.md's § Getting started from step 3.
Ask the user for the contents of `.claude/swarm/brief.md` (their commit trailers, where credentials live, commands that must not run). Do not invent them.

## Rules you must not break

Each rule has its reason after the colon.
The detail is in [docs/method.md](docs/method.md) and the `docs/reference*.md` page that [docs/reference.md](docs/reference.md) names.

### Every agent

- Never merge a PR whose checks are not all green on its head commit: a red head ships a broken main.
- Merge only with `swarm.sh merge <PR URL>`, run alone: the guard refuses any other merge, and `swarm.sh merge` pins the head and waits for CI on main ([merging](docs/reference-merging.md#merging)).
- While a check a base requires is red at its head (any check, when it requires none), or its fix-main story is open, `swarm.sh merge` refuses every story PR into it but that fix-main story's own: wait for the fix, never merge around it. `TestMovedMergeCommandRedBase` in `cmd/swarm/moved_merge_command_test.go` holds this.
- With `merge = human` (the default), never merge: the user does.
  Two exceptions: a PR whose agreed HLD grants `merge` (`swarm.sh grants <PR URL>`), and the version bump when every story merged since the last tag is under an HLD that grants `release`.
  A third is the lead's alone: a PR the user asked it to merge in this session, with `swarm.sh merge --asked-file`.
  Otherwise `swarm.sh review <slug> <PR URL>` hands the PR to the user.
- Never accept the trust prompt for the user: if `swarm.sh` says "Claude Code does not trust <folder> yet", ask them to run `claude` there and accept the prompt. Never accept it for them, and never edit `~/.claude.json`.
- If `swarm.sh` is missing, the user runs `claude plugin marketplace add ashourixyz/swarm-dev` and `claude plugin install swarm-dev@swarm-dev`, then restarts Claude Code.
- Agents start with an allowlisted environment (`AGENT_ENV` in internal/agentenv/lists.txt, plus `LC_*`, `SWARM_*` and `XDG_*`): a variable you exported reaches an agent only when its story names it under `env:` or the board's config lists it in `agent_env`.
- With Foundry on (`CLAUDE_CODE_USE_FOUNDRY`), the session's `ANTHROPIC_FOUNDRY_*` and `ANTHROPIC_DEFAULT_<MODEL>_MODEL` settings pass to every agent too.
- With Bedrock on (`CLAUDE_CODE_USE_BEDROCK`), so do `AWS_BEARER_TOKEN_BEDROCK` and the model settings.
- On a Claude subscription nothing extra passes: the login lives under `CLAUDE_CONFIG_DIR` (or `~/.claude`), which every agent already gets.
- Keep links in docs as markdown links, never `[[wikilinks]]`: the board's files are plain markdown.
- The plugin's guard hook refuses these in any session, the lead's too:
  - a raw merge;
  - a `cd <dir>` followed by `;` (write `cd <dir> || exit 1 &&`);
  - a `git checkout` that drops uncommitted changes;
  - a `kill`, `pkill` or `killall` that sends a stop signal (`-STOP`, `-TSTP`, `-s STOP` or its number), which freezes an agent and breaks its pane: hold a story with `swarm.sh hold --lead`, or end an agent with `swarm.sh close`;
  - a `git reset --hard`, `restore` or `clean` that would drop uncommitted changes or untracked files in the main checkout.
- The guard also refuses these for an agent: `git checkout`, `switch`, `restore`, `reset --hard`, `stash` or `clean` in the main checkout; `pkill`; `killall`; `gh pr checks` loops (use `swarm.sh wait-pr`).
- The guard refuses an agent's command that holds the word `--asked`, in or out of a swarm project: write the word in a file (the Write tool, `git commit -F`, `gh --body-file`).

### Builders

- Run `go test -p 4 -parallel 4 -timeout 30m` over only the packages you changed, one run at a time, and in `./cmd/swarm` name your tests with `-run`.
- Never run `go test ./...` or a bare `make test`, which is the same run: CI runs the whole module.
- Stop a test run by its background task: a `kill` of go's PID leaves its test binary running.
- Docs move with behaviour: a PR that changes what a user runs, sees or must do updates every doc that states it (README.md, AGENTS.md, `docs/`, `commands/`, `skills/swarm-dev/`) in the same PR, never a later one.
- In the docs, a new event, field, line kind, flow section, setting or command goes in as its own list item or block, at its sorted place, one sentence per line.
- Never lengthen a table row, or a sentence that lists them: git conflicts by line, so two PRs that extend one line clash.
- `TestDocsTextLineCap` in `cmd/swarm/docs_text_test.go` fails any line over 150 words outside a code fence, but it cannot catch a short sentence that many PRs extend.
- Open a story PR as a draft (`gh pr create --draft`), unless the brief says codex is off: GitHub will not merge a draft, so nobody merges it before its review passes.
- Open a PR's body with the problem it solves, in short plain sentences with a small example, then say how it solves it.
- Never bump `version` in a story PR: the lead cuts releases.
- Never hand-write a CI wait: use `swarm.sh wait-pr --head <sha> <pr-url>`.
- The rest of the builder's rules (layers, mutation proofs, load limits) are in [Working on this repository](#working-on-this-repository).

### Review agents

- A review agent never edits the PR's code: it sends fixes to the builder and reviews the builder's next head in the same session.
- It runs no codex of its own, and never reads the diff itself, not even when the PR body says `codex skipped:`: codex reviews each story in its builder alone, before the builder commits.
- With `codex = off`, for a repo that already has a review bot, the builder runs no codex and the review agent triages the bot's comments in codex's place.
- With `builder_codex = off`, the same holds for builders alone: the planning passes still run codex.
- From round 2 (the round cap) it sends only a regression the PR introduces or a line now false about the code, and declines the rest as deferred.
- Whatever the codex setting, a round passes only once `swarm.sh _review-threads <PR URL>` prints no open review-bot thread: each one is a finding, and the agent resolves each it logs with `_review-threads --resolve`. `_pr-ready` refuses while one is open or the threads cannot be read.
- A round with nothing to fix is a pass. The review agent then merges with `merge = agent` or an HLD `merge` grant, and otherwise hands the PR to the user.
- When Claude Code denies its merge, it runs nothing in its place and adds a `needs-user:` line to its stop note, which puts the PR on the user's list ([a merge Claude Code refused](docs/reference-merging.md#merging)).
- Before it hands a passed PR on, it marks the draft ready with `swarm.sh _pr-ready <slug> <PR URL>`, which refuses a PR whose findings file is no pass on its head.
- The full flow (dropped-lines check, ladder, rounds) is in [reference-building.md](docs/reference-building.md).

### The lead

- You supervise; the agents do the work. Do not write an epic or story plan yourself when a command exists for it. The exception is a small epic (three stories or fewer, none `risk: high`), which `/plan-epic` has the lead plan alone.
- Never hand a `kind: lead` story (real cloud, credentials, or a step that is the user's) to an agent. List them for the user.
- A question for the user is a `kind: lead` story with a **You:** step, not a line in chat.
- When you go through questions with the user, ask one at a time, in plain words, each with your recommendation.
- State a risk once, then leave the decision to the user.
- Tell the user what waits on them without being asked: each PR, approval or answer, with its link and how long it has waited. Say so when nothing does.
- Never call a PR ready or passed until `swarm.sh ready <PR URL>` prints `ready:` for it, since the user may merge on your word.
  When it prints `not ready:`, tell the user each reason it gives ([Is a PR ready](docs/reference-merging.md#is-a-pr-ready)).
- After a long stretch on one thing, run `swarm.sh status` before you go on, and check that `swarm.sh wait --lead` still runs while agents work.
- When a decision made with you changes a design or an epic being co-written, pass it to the co-author with `swarm.sh tell`, and tell the user once it is delivered.
- One conductor per epic. Two stories clash only when their `touches` name the same file in the same repo and the same part, or a part and a longer one that starts with its words (past a leading `§`, `#`, "the", "a" or "an"), or both name the bare file. Clashing stories in two epics get a `depends_on`.
- Two entries that both name a list file never clash, whatever their parts, since `swarm.sh merge` keeps both sides of a conflict in one: a `.tsv` file right under `docs/port/`.
- Only the lead edits the shared files the project's `AGENTS.md` names.
- Remove nothing a board sets (a config key, a story or epic field, a brief form the guard accepts) until every board the user runs has been checked for it.
  swarm-dev has no list of those boards: the planner asks the user to name them, and the removal PR quotes the check on each.
  A removed key in `REMOVED_KEYS` still loads for at least one release: it is ignored, with a warning on stderr naming it and its line (`TestRemovedKeysWarnAndLoadOn` in `internal/config/config_test.go` pins this).
- A fix to the swarm's own loop (the conductor, review agent, guard or `wait` commands) ships as a patch release soon after it merges. The lead cuts it through the release arm, never a builder's story PR.
  Its story carries `loop: true` beside `fix: true`, so `swarm.sh next` names the patch at once, where other fixes wait for `patch_batch` of them; `TestPatchHoldBatch` in `internal/next/patch_hold_test.go` holds it.
  The release moves `prerelease`, so the machine on `swarm-dev@swarm-dev-pre` gets the fix at once.
  Every other machine follows `stable`, which the lead moves when the stage ends.
- After each port patch, the lead watches the first merges on `prerelease` before it cuts the next patch.
  Groups may build at the same time; the checkpoint holds only the next release.
- To freeze merges for a release, the lead writes `.swarm/release-freeze` (`<version> <time>`) with the Write tool, and deletes it once the release has merged: while it is there, every `swarm.sh merge` but `--release` refuses ([the freeze](docs/reference-merging.md#merging)).
- A patch ships only when every change since the tag is from a `fix: true` story or a fix-main build.
  In swarm-dev's own repo, a PR that changes only files under `tests/`, and a `port: true` story's PR whose changed `tests/` files are all in its `touches`, ship as a patch too.
  A `tests/` file that such a merged PR changed outside its touches ships in a patch once a board PR's commit names it in a `Patch-touches: #<n> <path>` line ([the steps](docs/lead-by-hand.md#letting-a-patch-past-an-unlisted-test-file)).
  A change and a later change in the range that reverts it exactly outside the board (git's or GitHub's revert message naming it) are judged by neither, so a patch ships past a reverted feature.
  In any repo, a Dependabot or Renovate PR on its own `dependabot/` or `renovate/` branch that changes only dependency pins ships as a patch too.
  Otherwise `merge --release` refuses the patch, and the fix ships in the next minor, after its retro.
- `swarm.sh next` names a patch only once a `fix: true` story or a bump of a dependency that ships has merged since the tag.
  Ports, `tests/` changes, fix-main builds and CI bumps wait for one. `merge --release` still takes a patch of them alone.
- Before a minor release that no done retro file covers, `swarm.sh next` prints `retro v<x.y.z>`: go through the retro with the user first ([the retro gate](docs/reference-merging.md#the-retro-gate)).

## Levers

These levers trade speed, cost and control.
Each line says what it changes, what it costs and where its full entry is.

### Speed

- `plan_parallel`: how many epics the lead plans at once. A higher number costs more load and tokens. [Setting](docs/method.md#configuring-a-project), [scoping an epic](docs/reference-planning.md#scoping-an-epic).
- `queue_minutes`: how long a green PR waits for a review agent before `watch` and `next` call it queued. A lower number nudges sooner and costs more noise. [Setting](docs/method.md#configuring-a-project), [building](docs/reference-building.md#building).
- The merge queue: with one on the base, reviewed PRs are enqueued at once and tested together. It costs a branch-protection rule, and it rules out `merge_admin = on`. [Merge queue](docs/reference-merging.md#merging).
- `max_load`: a load average per core above which conductors start no new build. A low number protects the machine and makes builds wait. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `stall_minutes`: how long a quiet builder has before it is flagged `stalled?`. A lower number catches hangs sooner and flags slow builds. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `stack_on_clash`: `on` starts a story that clashes with one open PR on that PR's branch, in place of waiting for its merge. It cuts waiting and costs a later merge of the base into the stacked branch. `swarm.sh optimise` suggests it from the repo's clash waits. [Setting](docs/method.md#configuring-a-project), [stacked builds](docs/reference-building.md#building).
- `watch_poll`: how many seconds `swarm.sh watch` waits between polls. A longer wait costs GitHub fewer points an hour, which a board with many conductors needs to stay inside its limit, and a change reaches a conductor later. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `gh_api`: which of GitHub's two hourly budgets a read spends. `auto`, the default, takes the one with more room, so reads go on after something else on your login has spent GraphQL's. `graphql` and `rest` each prefer one budget, and a REST poll costs more calls than a GraphQL one. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).

### Cost

- `codex`: `off` skips the codex review where a review bot already reviews. It saves tokens and leaves the bot as the only second look. [Setting](docs/method.md#configuring-a-project), [building](docs/reference-building.md#building).
- `builder_codex`: `off` skips only the builder's codex review, and keeps codex on the plans. It saves tokens on each story and leaves the bot as its only second look. [Setting](docs/method.md#configuring-a-project), [building](docs/reference-building.md#building).
- `codex_web`: `live`, the default, lets a planning pass's codex reviewer search the web, so plan reviews can look things up. It costs more tokens and a call outside the machine, and turns itself off where codex's provider cannot search (Bedrock). [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `min_model`: the lowest model any role runs on, Sonnet by default. `haiku` puts chores back on Haiku, which costs less and makes more mistakes. [Setting](docs/method.md#configuring-a-project), [model and effort](docs/reference-models.md#model-and-effort).
- `sonnet_share`: builds one in N easy code stories on Sonnet. It is cheaper and may need more review rounds. [Setting](docs/method.md#configuring-a-project), [model and effort](docs/reference-models.md#model-and-effort).
- The model policy: each role has a model and effort. `swarm.sh policy <role>` prints it. Changing it is a code change. [Model and effort](docs/reference-models.md#model-and-effort).
- `escalate_ladder`: steps a struggling build up to the next model. It costs more only on builds that struggle, and is off by default. [Setting](docs/method.md#configuring-a-project), [the ladder](docs/reference-models.md#the-escalation-ladder).
- `wake_action_floor`: holds a conductor's `no-checks` watch line or `busy` wait end, when that reason rarely leads to action, until the repo's median CI time has passed since the PR last changed. Fewer wakes re-read the session. It is off by default, and a line that needs action is never held. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `patch_batch`: how many fixes since the tag name a patch on their own, 1 by default. A higher number cuts fewer patches, and a fix waits longer to reach `prerelease`; a `loop: true` fix still ships at once. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).

### Control

- `merge`: `agent` lets each story's review agent merge its PR. It saves your clicks and gives up your look at each PR. [Setting](docs/method.md#configuring-a-project), [merging](docs/reference-merging.md#merging).
- HLD `grants:`: what the swarm may do under one agreed HLD without asking. Only you set them. [The method](docs/method.md#the-planning-chain).
- `merge_protected`: under `merge = agent` or an HLD merge grant, lets PRs on protected paths merge unheld. It removes a safety stop. [Setting](docs/method.md#configuring-a-project), [merging](docs/reference-merging.md#merging).
- `merge_costs`: under `merge = agent`, lets `costs: money` PRs merge unheld. It removes a safety stop. [Setting](docs/method.md#configuring-a-project), [merging](docs/reference-merging.md#merging).
- `lead_stop`: `off` lets the lead's turns end at once. It suits a lead that waits on `wait --lead`, whose drive does the steps a `/loop` did, and the lead may stop with work left. [Setting](docs/method.md#configuring-a-project), [the lead](docs/reference-lead.md#the-lead).
- `lead_epics`: `on` lets the lead set an epic `active` alone. It skips your agreement. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `go_cache_gb`: in swarm-dev's own repo, how large Go's build cache may grow before `swarm.sh tidy --yes` trims it, 30 GB by default. A lower number keeps more disk free and makes builds compile again what was trimmed; `0` trims nothing. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `tidy_minutes`: how often, in minutes, the lead's drive is to tidy panes and worktrees on its own. A lower number tidies sooner and costs more tidy runs. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).

## Commands

One line each. The full form of each is in [docs/reference.md](docs/reference.md), which names the group file that holds it.

The chain:

- `swarm.sh doctor`: checks this machine for everything a first run needs, and prints the command that installs or fixes each missing piece.
- `swarm.sh doctor --asked-file <file>`: records that the user saw doctor's test notification, with their words in `<file>`; the lead runs it, never an agent ([doctor](docs/running.md#doctor)).
- `swarm.sh next`: the next step, without doing it (also `release`, `retro v<x.y.z>`, `stage v<T>` and `idle:` lines).
- `swarm.sh next` also names each open request of the user's, before any other line, by its id and its age and never by its words.
- `swarm.sh lead`: this Claude session takes the board's lead file, or learns it leads already or was superseded.
- `swarm.sh lead --take-back`: the user types it, never the swarm or a `/loop` tick, to take the lead back from the session that superseded this one.
- `/swarm-dev:swarm`: runs the chain from wherever it stands; run it again after each user decision.
- `/hld <title>`, `/plan-hld <hld>`, `/epic <title>`, `/plan-epic <epic-slug>`: HLD, epics, one epic, stories.
- `swarm.sh conduct <epic-slug>|--backlog`: a conductor that starts builds and review agents and ends with the epic's report; it never reviews or merges a PR.
- `swarm.sh review-agent <slug> <pr-url>`: a review agent for one PR ([reference-building.md](docs/reference-building.md)).
- `swarm.sh review <slug> <PR URL>`: hand a reviewed PR to the user.

Watching:

- `swarm.sh status [--all]`: agents that need a look and what waits on the user.
- `swarm.sh ready <PR URL>...`: whether each PR may be called ready, with every reason one is not; exit 0 only when all are ([Is a PR ready](docs/reference-merging.md#is-a-pr-ready)).
- `swarm.sh stalls`: every stall `next`'s 30-second limit can cut, one line each with its age and exit; read-only.
- `swarm.sh outside-check --install --asked-file <file>`: on the user's yes, whose words are in `<file>`, has the system's scheduler check every project from outside any session; the lead runs it, never an agent ([the outside check](docs/running.md#the-outside-check)).
- `swarm.sh outside-check --remove`: takes that job and its files out again; run it before the plugin is uninstalled.
- `swarm.sh where <agent>`, `swarm.sh swarms`: where an agent is, and every swarm on this machine.
- `swarm.sh tidy [--yes]`: close empty panes, retired agents' panes and done agents' panes whose story or epic left the board, and remove the worktrees whose story left the board and that hold nothing uncommitted or unpushed ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy [--yes]` also removes a board or release worktree, and its local branch, once its PR ended at the worktree's HEAD; a plan, scope or stage PR must have merged ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy --yes` also removes a store that was moved aside as damaged, with its journal and its note, once 30 days have passed since the time in its name ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy --yes` also removes each request that was done or dropped 30 days ago or longer, and says how many; an open one stays.
- `swarm.sh tidy --board`: list stale stories and epics for the lead to go through with the user, changing nothing ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy --delete-origin`: the user or the lead types it, never the drive, to delete each `board/*` and `release/v*` branch on origin whose PR merged or closed at its tip and that no open PR is stacked on ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy --stop-old-lead`: the user or the lead types it, never the drive, to send TERM to each `wait --lead` and `watch` still running under a superseded lead; a running merge is left alone ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh wait --lead`: returns when the lead has something to do; [reference-lead.md](docs/reference-lead.md#the-lead) lists every line it prints.
  It also shows the user a desktop notification of what newly waits on them ([Notifications](docs/running.md#notifications)).
- `swarm.sh waits`: what waits on the user alone, as `status` lists it, each with its age and link.
- `swarm.sh waits` also checks each PR on its list as `swarm.sh ready` checks it: the row ends `ready: <sha7>`, or starts `not ready:` and gives every reason.
- `swarm.sh waits --since <time>`: what merged, what was held or escalated and what came to wait on the user from that time on, read from `events.tsv` and `waits` alone, with no gh call.
- `swarm.sh waits --decisions`: the decisions and questions alone, oldest first, each with what it holds up.
- `swarm.sh waits --projects`: the same for every project on this machine, which `swarm.sh lead` lists in `$HOME/.swarm/projects` ([reference-building.md](docs/reference-building.md#commands)).
- `swarm.sh work`: each open story and epic with its owner, what it waits on and when it last moved, the longest quiet first; read-only ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh work` also lists what the user asked for, each request with its words, and which session led when; in an agent's session it prints none of this.
- `swarm.sh watch [--epic <slug>|--backlog] [repo...]`: returns when a story PR needs the lead; with `--epic` or `--backlog` it also returns once when a story PR of theirs opens, and once when one merges.
  It returns too, with a `base-green:` line, when a red base that reviewed PRs waited on takes merges again.
- `swarm.sh wait-github`: after a command whose last line is `rate limited: ...`, wait in the background until GitHub's GraphQL budget resets, then run that command again; it makes no gh call ([merging](docs/reference-merging.md#merging)).
- `swarm.sh wait-pr --head <sha> <pr-url>`: wait for a PR's checks on that sha; exit 0 green, 1 red, 2 on an error or a conflict. Every CI wait goes through it.
- `swarm.sh fail-lines <body-file>`: from a builder's worktree, before `gh pr create` and each push that adds a test, a line for each new test whose FAIL line the body file lacks; exit 1 when it prints one.
- `herdr agent read <name> --source recent-unwrapped`: what an agent is doing.

Moving work:

- `swarm.sh tell <slug> <kind> <file>`: send an agent findings, a nudge or a resume; `tell conduct-<epic> note <file>` appends to a conductor's inbox.
- `swarm.sh merge [--board|--lead|--release [--upgrade]] <pr-url>`: merge a green PR with its head pinned, wait for CI on main, then reconcile ([merging](docs/reference-merging.md#merging)).
- `swarm.sh merge --asked-file <file> <pr-url>`: from the lead's own pane only, merge the PR the user asked for in this session, with the user's own words in `<file>` logged beside it; an agent never runs it ([merging](docs/reference-merging.md#merging)).
- `swarm.sh step-up <slug> <trigger>`: hand a struggling build to the next model in `escalate_ladder` (off by default).
- `swarm.sh close <agent>`: close an agent and keep its open PR (`--drop` closes the PR).
- `swarm.sh hold --lead <slug> <why>`: keep a story out of every conductor's start and every step-up until `swarm.sh hold --release <slug>`; a close of its builder then counts no attempt.
- `swarm.sh hold --lead <epic-slug> <why>`: keep `swarm.sh next` from offering the plan of an active epic with no story, such as one that waits on the user's answer, until `swarm.sh hold --release <epic-slug>`.
- `swarm.sh policy <role>`: model and effort for a role, its model raised to `min_model`.
- `swarm.sh stable [--after] <tag>`: check a release tag and print the three commands that move `stable` to it, running none; `--after` checks the move ([reference-merging.md](docs/reference-merging.md#commands)).

Records:

- `swarm.sh intervene lead-hand|user-caught <cause> "<one line>"`: log a time a person had to step in.
- `swarm.sh log-finding [--declined <reason> | --filed] <kind> <pr> <text>`: log a finding; `outcomes`' recurring block and `swarm.sh retro`'s recurring list name the kinds fixed on 3+ PRs.
- `swarm.sh log-finding --stale "<why>" <kind> <pr> <text>`: log a finding the code had already fixed when it was raised.
- `swarm.sh optimise [--file <n>[,<n>...]]`: what in the repo slows the swarm down, worst first, each with its fix; `--file` files the ones the lead picks as `later` stories in one board PR.
- `swarm.sh request`: keep what the user asked for in the project's store until it is finished; only the lead's own session may run it, and the words go in a file, never in the command ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh outcomes`, `swarm.sh flow [--since YYYY-MM-DD]`: one row per build, and the project's numbers by section.
- `swarm.sh retro [--since <tag>]`: the release retro's report, read-only.
- `swarm.sh handover <dir>`: what another machine needs that git does not carry, copying from `.swarm/` only the records it lists.
  It also makes a whole copy of the store, `.swarm/store.db`, that only its owner can read.
- `swarm.sh dataset`: one JSON line per merged story, its plan beside what the build took.

Never run `flow`, `outcomes`, `retro` or `dataset` against the real repo in a loop: see [Working on this repository](#working-on-this-repository).

## When something goes wrong

If you see this, do that. Each entry is as the code stands at the base of this PR.

- **"Not logged in · run /login" on an agent, on Bedrock or Foundry:** close the pane and start a fresh session. `/login` does nothing there, and a resume keeps the dead token. The `bedrock-login-exit` story changes `wait --lead`'s exit line to say so.
- **`swarm.sh review` refuses with "also has https://github.com/<old-owner>/<repo>/pull/<n>" after a repo move:** pass both URLs to `swarm.sh review <slug>`.
- **"API rate limit exceeded" (HTTP 403):** do nothing for a read that `gh_api` covers, as it goes by GitHub's other budget while that has room.
  For any other call, wait for the reset and run it again.
  `gh api rate_limit` names REST's reset, but it can show room in GraphQL while GitHub refuses every GraphQL call.
  If REST alone is spent, create a PR with `gh pr create`, which spends GraphQL.
- **A `merge`, `review`, `_pr-ready` or `_review-threads` run ends with "rate limited: GitHub's GraphQL budget resets at <time>":** run `swarm.sh wait-github` in the background, then the same command again.
- **"Your computer went to sleep mid-response":** resume the agent with `swarm.sh tell <agent> resume <file>`. The `sleep-resume` story makes `wait --lead` do it.
- **`swarm.sh merge` refuses with "the read failed on the network after 3 tries":** run `swarm.sh merge <url>` again. Merge already retried the read 3 times and never calls the head red on a network failure.
- **A reviewed green PR conflicts at merge in a list file (`docs/port/*.tsv`):** do nothing when `swarm.sh merge` prints `resolved:`, as it kept both sides itself, with or without a merge queue. After `not resolved:`, pull, merge origin/main into the branch, keep both sides of the list, push.
- **The guard refuses a merge as "joined to another command" or "written to a file":** run `swarm.sh merge <url>` alone in its Bash call. Write text that quotes a merge with the Write tool and pass it with `--body-file`.

For every other stop, see [docs/running.md](docs/running.md#every-stop-and-what-to-do).

## Working on this repository

```
bin/swarm.sh          the entry point: finds the swarm binary and execs it, as swarm.sh; version and update first say what they
                      can in a copy with no binary
bin/binary.sh         finds, fetches, checks and builds the swarm binary an installed copy runs
bin/settings/         one file per setting, <NNN>-<key>: its default, its check and its table row;
                      internal/config embeds them through settings.go
bin/gh-shim           the gh every agent runs: logs each call to .swarm/gh-calls.tsv, then runs the real gh
go.mod                the Go module github.com/redscaresu/swarm-dev: the Go port of swarm.sh; its binaries link
                      the standard library and the modules in internal/layers/modules.txt, and nothing else
                      (TestLinkedModules in internal/layers/modules_test.go)
cmd/boardonly/        CI's board-only gate: it prints its verdict and writes board_only to GITHUB_OUTPUT;
                      each gated job of ci.yml and go.yml builds it from the PR's base, so no PR is judged by its own
cmd/swarm/            the Go command, the wiring layer: the table of entries by name and the frame each runs in
                      (frame.go), which main.go builds from the project swarm.sh was called in; each entry
                      registers into the table from an init in its own file, such as trusted.go;
                      main.go writes the events.tsv line of each logged command, and
                      wrapper-fixture in frame.go is for the wrapper's tests
                      bridge.go runs another command as a process of its own, `bash bin/swarm.sh <name>`
                      docs_text_test.go checks the docs name only what swarm.sh has
cmd/ghshim/           the gh shim's lean binary, which bin/gh-shim/gh runs from beside the swarm binary; its
                      wiring is cmd/ghshim/shim, which the swarm binary's _gh-shim entry runs where there is none
cmd/releaseplan/      prints the steps a push to main needs to release, over internal/release/publish.go; both jobs of release.yml run it
internal/iface/       the interfaces the rules packages take (agent runner, code host, repo, store, desktop, record),
                      the store's methods for reading, stating, resolving and appending to a file, for listing, writing and removing one and making a folder, and the store's types
                      the store also makes a file only where none is, removes an empty folder and checks a pid
                      the store also makes a folder only where none is, as mkdir(2) does
                      the store also writes a file whole and renames a file over another
                      the store also lists a folder, and copies a file's mode and times to another
                      the store also removes a tree as rm -rf does, and makes a folder at 0700 and a file at 0600 whatever the umask
                      the store also sets a file's mode as chmod does, and makes a new temp folder as mktemp -d does
                      the store also writes a file whose new mode is a perm less the umask, as cp does, and runs make -n to say whether a folder's make has a target
                      stamp.go's StampStore is the store with two more methods: it makes a temp file beside a path and sets a file's times
                      stable_store.go's StableStore is the store with two more methods: it runs the plugin's scripts/build.sh --list and makes a folder at 0700 only where none is
                      regular.go's RegularStore is the OwnerStore with two more methods: it reads and appends to a regular file alone, following no last symlink
                      disk.go's DiskUsage gives a folder's size on disk in KB, each inode counted once, as du -sk does
                      move.go's Mover moves a file to a new name only where nothing is, as mv -n does, through a hard link
                      owner.go's OwnerStore is the store with one more method: it says whether this user owns a path, without following a last symlink
                      output.go's OutputStore is the store with one more method: it opens a file for a detached run's output, as a shell's > or >> does
                      gocache.go's GoCacheStore is the store with three more methods: it finds Go's build cache folder without starting go, lists its entries with their size and last use, and reads the free disk
                      load.go's LoadStore is the store with one more method: it reads the 1-minute load average from the kernel, starting no process
                      the code host's Run, which runs gh and gives a GhResult (its output, exit code and how it ended)
                      desktop.go's Desktop shows a notification on this machine, and says why when it cannot
                      it also loads a job file into the user's scheduler, unloads a job and says whether one is loaded
                      job_reload.go's JobDesktop is the desktop with two more methods: it says which scheduler it has, and has it read its folders again once a job's files are gone
                      record.go's Record is the project's SQLite store: it says whether there is one, and the number its tables are at
internal/adapter/     the one implementation of each: herdr/, gh/, git/ (each runs its program from PATH)
                      and store/ (.swarm/, the board's files, and a file bash names,
                      such as .claude.json)
                      desktop/ shows a notification, with osascript on macOS and notify-send on Linux
                      desktop/job.go loads and unloads a job, with launchctl on macOS and systemctl --user on Linux
                      desktop/job_reload.go says whether the scheduler is launchd, and runs systemctl --user daemon-reload on Linux
                      sqlite/ reads and writes the project's store, .swarm/store.db, through modernc.org/sqlite, which cmd/swarm alone links
internal/boardonly/   the rules cmd/boardonly runs: whether a pull request changes only the board's files, or only
                      plugin.json's version on a main whose CI is green
internal/clock/       the one package that may read the time
internal/layers/      the Go checks over the module's code, docs/port/'s lists, removed names and the workflows, in tests only
internal/<name>/      every other package is a rules package: a helper or a command moved from bash to Go, and
                      named for it (trust/ decides whether Claude Code trusts a folder)
commands/             /epic, /plan-epic, /swarm (Markdown the plugin loads)
hooks/                hooks.json; merge-guard.sh (runs the binary's guard on merges and commands that lose work), agent-state.sh
                      (an agent's state for herdr), lead-stop.sh (the lead's turn ends only when next allows)
                      and user-caught-reminder.sh (reminds the lead to log a time a person had to step in, and logs
                      which prompts reach the lead while .swarm/lead/prompt-log is there)
scripts/              pre-commit, the hook make hooks installs
scripts/build.sh      the release contract: builds the files scripts/build.sh --list names into dist/;
                      --list prints them and the signer without running go
tests/                files Go tests read: fixtures/ (an events.tsv, agents' screens) and dropped_holds_cases/ (recorded merges for the dropped-lines check)
docs/method.md        the method; change it when behaviour changes
docs/reference*.md    every rule, setting, command and log; reference.md lists which file holds each §
board/                this repo's own board (board_dir = board); docs/ holds user docs, and docs/port/ is the one
                      contributor folder under it: the lists the Go port is checked against
skills/swarm-dev/     the plugin skill that answers "how do I use swarm-dev?"
templates/docs/       what a project copies: the board formats and Obsidian views
.claude-plugin/       plugin and marketplace manifests
```

Before you open a PR:

```bash
make hooks                                  # once, and again when scripts/pre-commit changes: the .swarm/ and gitleaks pre-commit hook
shellcheck bin/swarm.sh bin/binary.sh bin/gh-shim/gh hooks/*.sh scripts/pre-commit scripts/*.sh
make check
gofmt -l .                                  # must print nothing
go vet ./...
errcheck ./...                              # at the version .github/workflows/go.yml pins
go test -p 4 -parallel 4 -timeout 30m <packages>  # the packages you changed but ./cmd/swarm, one run at a time; start it in the background after the push
go test -p 4 -parallel 4 -timeout 30m -run '<your tests>' ./cmd/swarm  # the whole package takes many minutes: CI runs it
claude plugin validate .
```

Do the mutation proofs, then run the codex loop until a round is clean, commit, push and open the draft PR at once, with no test, build or check between that round and the push.
Then start the tests for your change in the background, and build your branch merged with each ref `swarm.sh _go-siblings <slug> --refs` prints.
If a test or a build fails, fix it and push again.
CI is the gate: `test` runs every package's tests but `cmd/swarm`'s, and `go-checks` runs those.
After a merge of `origin/main` that had conflicts, run `swarm.sh _dropped-lines <dir> <origin/main's sha> <HEAD's sha>` before the push: `swarm.sh merge` refuses a PR whose merge dropped a line of `origin/main`.
In this repo, `swarm.sh tidy --yes`, which the lead's drive runs every `tidy_minutes`, trims Go's build cache once it is over `go_cache_gb` (30 GB by default), or while under 10 GB of disk is free: the longest unused entries go first, and any used in the last 2 hours stay.
It prints what it freed and adds a `go-cache-trim` line to `.swarm/events.tsv`; `TestTidyTrimsTheGoCache` in `cmd/swarm/go_cache_test.go` holds it.

Development rules for anyone, agent or person, working in this repository:

- Run `go test` over only the packages you changed and name your tests in `./cmd/swarm`, as [Builders](#builders) says.
- A new registry that many stories will add to is a folder of one file per entry, read in a fixed order, never one shared line or table.
  Two PRs that each extend one line conflict, and two stories that name it in `touches` clash and wait for each other.
  The settings are one: a new setting is a file `bin/settings/<NNN>-<key>`, and [settings.go](bin/settings/settings.go) there gives its form.
- New commands and new logic land in Go.
  A new command is a binary entry (its own file under `cmd/swarm/`), with its rules in a rules package under `internal/`.
  New logic in an area a Go package already has goes in that package.
  Bash stays on purpose in the starter and the hooks (`bin/swarm.sh`, `bin/binary.sh`, `bin/gh-shim/gh`, `hooks/*.sh`, `scripts/*.sh`, `scripts/pre-commit`): a fix there lands in place, with a Go test.
- Go layers: a rules package (every package but `cmd/` and those under it, `internal/iface`, `internal/clock` and the adapters under `internal/adapter/`) starts no process, touches no file, uses no network and imports no adapter.
  Only `internal/clock` reads the time.
  Wiring imports no `os/exec` either, except `cmd/swarm/bridge.go`, which runs another command through `bin/swarm.sh`.
  `bridge.go` also starts the binary's own detached form (`_report-read --fill`) in a process group of its own, so a report read cut at `next`'s deadline still lands in the cache.
  `bridge.go`'s `bridgeProgram` runs the installed version's binary for the scheduler's job (`_outside-run`), and a TERM, HUP or INT to the job ends that run and each check under it; `TestOutsideRunSignal` in `cmd/swarm/outside_run_test.go` holds it.
  Nor does it import `os/signal` or `syscall`, except `cmd/swarm/signals.go`, which catches TERM, HUP and INT while ci_gate's queued waits and ignores them while its stop runs.
  `_board-lock` runs its take and release under the same ignore, so a signal never leaves a board lock half taken.
  `_state-set` runs its take, its write and its release under it too, so a signal never leaves an item's state half written or its lock held.
  `signals.go` also gives the bridge's bounded form its process group and the kill of that group, so `_lead-stop` leaves no `swarm.sh _step` running past its deadline.
  Its group functions are `signalsGroupAttr`, `signalsTermGroup`, `signalsGroupGone` and `signalsKillGroup`.
  `signals.go` also holds upgrade's group end, `signalsEndGroup` (a TERM, a read until the group is empty or its grace passes, then a KILL), which `bridgeWithin` uses for bash's group too, and the group join and TERM catch of `_upgrade-guard` (`cmd/swarm/upgrade_guard.go`), which KILLs the group it leads once the worker that started it is gone.
  `bridge.go`'s `bridgeFor` runs the bounded form for a time left: none left starts nothing, as wait-pr's guard before its `within` does, and under a second left gets a second, as `within`'s floor gives.
  `signals.go` also catches TERM, HUP and INT for `reconcile`, but leaves one that was ignored when it started ignored: the signal kills the read in flight, and `reconcile` frees `.swarm/reconcile.lock` before it exits 128+N.
  `signals.go`'s `stopContext` catches TERM, HUP and INT for any entry that must clean up before it exits, and `codex-review` (`cmd/swarm/codex_review.go`) runs under its kept form (`signalsKeptStopContext`), which leaves one it started with ignored ignored, so a TERM or HUP stops codex's tree or the fallback before it exits 143.
  `signals.go` also catches TERM, HUP and INT for `merge` (`signalsMergeCatch`): outside the merge queue's wait it frees merge's lock and exits 128+N, as merge's EXIT traps did, and in that wait the queue stops the PR first and merge refuses.
  `signals.go` also ignores SIGPIPE for `next` and `_next-form`, so a reader that stops after the first line leaves them exiting 0.
  `signals.go` also ignores SIGPIPE for `_pull-board-repo`, so a stopped pull puts the user's files back though the bash that reads its stderr is gone.
  `signals.go` also ignores SIGQUIT for `cleanEnvCmd` (`cmd/swarm/clean_env.go`), which `restart` runs, when it started with SIGINT ignored, as a bash `&` job ignores both, so the herdr it starts holds both ignored as bash's did.
  `status` ignores it too, so a reader that stops early leaves the report to run to its end and remove its files.
  `signals.go` also ignores SIGQUIT for `nextPaneRun` (`cmd/swarm/next_pane.go`), which `_pane` and `restart` run, when it starts with SIGINT ignored, as bash starts each `&` job, so a herdr it starts from a background job ignores both, as under bash.
  `signals.go` also ignores SIGQUIT for the lead's workspace label (`cmd/swarm/lead_rename.go`) when the command starts with SIGINT ignored, for the same reason.
  That label runs `signalsWaitCatch` too, or `signalsReportCatch` before `status`, so a TERM, HUP or INT kills its herdr call in flight and records nothing; `TestLeadRenameSignal` in `cmd/swarm/lead_rename_test.go` holds it.
  In a command that logs an `events.tsv` line, the label runs under `frameStop` in their place, so the signal is logged as `interrupted` too; `TestMainLogsASignalInTheLabel` in `cmd/swarm/main_test.go` holds it.
  Once that signal is ending the run, the label says and records nothing and the command never starts, as each waits on the lock the end holds (`frameStopRest`); `TestLeadRenameKeepsQuietOnceTheRunEnds` and `TestMainStartsNoEntryOnceTheRunEnds` hold it.
  `next` and `_step` run `signalsWaitCatch` around each stop read (`nextWire.stop`), so a TERM, HUP or INT kills the herdr or claude in flight; `TestNextAgentsSignal` in `cmd/swarm/next_agents_test.go` holds it.
  `next` runs it around each read of the board and of the `queued:` lines too (`nextWire.live`), so the signal kills the git or gh in flight.
  `signals.go` also ignores SIGQUIT for `agent` and `_start-agent` when they start with SIGINT ignored, once the start's Claude Code check has run, so each herdr a start runs from a background job (codex-review's fallback reviewer) holds the signals it held under bash.
  `signals.go` also ignores SIGQUIT for `review-agent` from its start when it starts with SIGINT ignored, so each program a review start runs from wait --lead's restart holds both ignored, as under bash.
  `signals.go` also holds this system's numbers for the four signals that stop a process, which `_kill-check` refuses a kill to send.
  `signals.go` also ends the watch entry on SIGALRM with 142, as the system's default action ends a process, where Go's runtime catches it and does nothing.
  `signals.go` also holds a report entry's catch of TERM, HUP and INT: the first cancels the context the report's reads run under, so each read in flight is killed.
  Once the entry has returned, or its bound (`signalsReportUnwind`) has passed, the catch runs the report's cleanup once and exits 128+N, as bash's `status` did on those signals.
  `status` (`cmd/swarm/status_cmd.go`) runs it, and a signal to `swarm.sh` reaches it, as the binary runs in `swarm.sh`'s own process; `TestStatusCmdSignalEndsRead` in `cmd/swarm/status_cmd_test.go` and `TestMovedStatusDeadlineTerm` in `cmd/swarm/moved_status_deadline_test.go` hold both.
  `signals.go` also holds the same catch for the `wait` entry (`signalsWaitCatch`, `cmd/swarm/wait.go`), which leaves a signal the wait started with ignored ignored, so a TERM, HUP or INT kills its herdr wait in flight; `TestMovedWaitSignals` in `cmd/swarm/moved_wait_signals_test.go` holds it.
  `signals.go` also catches USR1, TERM, INT and HUP for wait --lead's loop (`leadSignals`), sending each on a channel as `internal/leadwait` names it, and leaves INT or HUP ignored when the run started with it ignored, as bash's trap could not set it.
  Its `leadQuiet` ignores all four once the run has said why it ends, as bash's `lead_exit` did with its empty trap.
  `signals.go` also gives `bridge.go`'s detached start (`bridgeStart`) a session of its own (`signalsSessionAttr`), as `setsid` does, so a fix-main or review-agent run, or the tell that resumes an agent, outlives the wait --lead that started it; the store opens the file that gets its output.
  `bridge.go`'s `bridgeOrphan` starts the waiter that closes a finished pane, in a session apart from the command's too, through an `sh` that exits at once.
  So the waiter is no child of that command, and the TERM that ends an interrupted merge and every process under it never reaches the waiter; `TestReconcileArmsCloseIdleStartDetaches` in `cmd/swarm/reconcile_arms_test.go` holds it.
  `bridgeStart` also starts the check a tell leaves for a note or a queued tell, in a session of its own from the project's root, so the check outlives the tell's pane and a worktree a merge removes; `TestTellStartsItsChecksApart` in `cmd/swarm/tell_test.go` holds it.
  `signals.go` also holds upgrade's stops and its worker's start: `upgradeSignals` sends every TERM, INT and HUP on a channel, but leaves one the run started with ignored ignored, and the detached worker (`cmd/swarm/upgrade_start.go`) starts under `workerStartSignals`, with INT at its default.
  `signals.go` also holds `frameStop`, which `mainLogged` (`cmd/swarm/main.go`) runs each logged command under.
  On a TERM, HUP or INT it writes the command's `interrupted` line, ends the command with every process under it and exits 128+N.
  An entry that armed its own stop gets each signal instead and ends itself; `TestMainLogsASignal` in `cmd/swarm/main_test.go` holds the end of one that armed none.
  A signal that comes while such an entry runs a step nothing may cut (`ignoreStops`), such as step-up's failure note, is logged at once and reaches the entry once that step ends; `TestFrameStopSaysItsLineInAnOwnStopsHold` in `cmd/swarm/signals_test.go` holds it.
  Once the first signal has cancelled such an entry's context, the processes that were under it get a TERM, but for `codex-review`, `upgrade` and `conduct`, whose stops end their own (`frameStopOwnTree`).
  So a call that TERM kills never reads as a failure in an entry that does not know yet it was stopped; `TestFrameStopWaitsForEachStop` and `TestFrameStopWaitsOnEachStopsContext` in `cmd/swarm/signals_test.go` hold it.
  An entry that goes on after it released its own stop, as `_ready-tell` does after its reconcile, is ended like one that armed none; `TestFrameStopEndsARunWhoseStopIsReleased` in `cmd/swarm/signals_test.go` holds it.
  `frameStop` also catches SIGPIPE and drops it, so a logged command whose reader has gone runs to its end and logs how it ended; `TestMainLogsPastAClosedPipe` in `cmd/swarm/main_test.go` holds it.
  Nor does wiring import `crypto/rand`, except `cmd/swarm/agent.go`, which mints a Claude agent's session id.
  Nor does it import `os/user`, except `cmd/swarm/guard.go`, which looks up a user's home folder for the guard's rules.
  The four protected packages (`internal/guard/`, `internal/merge/`, `internal/release/` and `internal/agentenv/`) import no package of the module but each other, `internal/iface` and `internal/clock`.
  A process start in the module is an `exec.Command` or `exec.CommandContext` call and nothing else: `os.StartProcess`, the `syscall` starts, an `exec.Cmd` literal and a dot import of `os`, `os/exec` or `syscall` fail the process-start check.
  So does an `exec.Cmd` literal whose type an outer array, slice or map literal leaves out, and a conversion to `exec.Cmd` or `*exec.Cmd`.
  A start of `gh`, `herdr`, `curl` or `claude` needs a context from `context.WithTimeout` or `context.WithDeadline`, made in the function that starts it.
  So does a start of `osascript` or `notify-send`, which show a desktop notification.
  So does a start of `launchctl` or `systemctl`, which load and unload the scheduler's job.
  So does a start of a shell that runs a `-c` script, and of a wrapper such as `env`, `nohup`, `time`, `command`, `exec`, `nice` or `xargs`.
  The program must be a string literal or a module constant, or the deadline check fails the start; a line that ends `// no-timeout: <reason>` passes, and one with no reason fails.
  The pattern of a regexp compile or match, or of a `path.Match`, `filepath.Match` or glob, is string literals, constants and `regexp.QuoteMeta` calls; a variable in one fails the variable-pattern check unless the line ends `// loose-match: ok <reason>`.
  `internal/layers` holds the checks, and `go test -v ./internal/layers/` prints what each covers.
- A PR that adds a `SWARM_` name or a lock take site adds its row under `docs/port/`; [docs/port/README.md](docs/port/README.md) says which list holds what.
- In a Go test that calls `t.Parallel`, or a helper it reaches, make every write of a program (a stub `gh`, a `bin/swarm.sh`) under `syscall.ForkLock`, as `writeExecutable` in `cmd/swarm/main_test.go` does.
  Otherwise Linux can refuse to run it with "text file busy", since a child another test forks holds the file open for writing.
  `TestParallelTestsWriteProgramsUnderForkLock` in `cmd/swarm/exec_write_test.go` fails on a write at an executable mode with no lock, in any package, naming its file and line.
  It does not see a plain write that a chmod then makes a program: write that one with `writeExecutable` too.
- Unset `SWARM_PROJECT` for a `swarm.sh` call or a hook you run by hand to try a change: a builder's shell exports it, and the call then reaches the real repo.
  `cmd/swarm`'s `TestMain` drops it for the Go tests there.
- Never run `flow`, `outcomes`, `retro` or `dataset` against the real repo in a loop, in parallel or
  over days, even when a story's Done when names a multi-day window. Run it once, after
  `gh api rate_limit`, and say so in the PR: `flow` and `outcomes` with `--since <today>`, `retro` and
  `dataset` as they are (`dataset` takes no `--since`; `retro` takes a tag). After a test run, check that no
  `swarm.sh flow --since` from your worktree is left. Kill by PID only what names your worktree or
  a test temp dir.
  `optimise` reads gh as these do: run it once against the real repo, after `gh api rate_limit`.
  `flow`, `outcomes`, `dataset`, `optimise` and `retro` each read GitHub's two budgets first, and refuse to run while either is under half its limit or `gh api rate_limit` cannot be read; `cmd/swarm/report_budget_test.go` holds it.
- A stress or load run uses at most 4 CPUs in all, with `go test` at `-p 4 -parallel 4`, and you
  tear every load process and container down when the check ends.
- Prove a mutation without git. Before the PR opens, copy the file aside, break the original, then
  copy it back. After the PR opens, prove it on a copy of the worktree without `.git`, never in
  place: a broken file in the worktree leaves it dirty, and the review agent refuses to start. Make
  the copy in a new directory outside the worktree, as a copy inside it leaves the worktree dirty
  too. Use the copy before the PR opens too when you have more than two proofs.
  In the copy, break the fix, run `go test -count=1 -run <Test> ./<package>`, keep the FAIL
  lines and delete the copy.
  A `swarm.sh` call in the copy runs the copy's Go too: it rebuilds a `./swarm` older than that Go and never downloads a release binary.
  Say in the PR that you used the worktree copy. Push what is ready, and
  put further points in the PR body rather than in more pushes. Never use `git checkout` or
  `git restore` on uncommitted work.

`cmd/swarm`'s `TestMain` keeps its Go tests off the real project, herdr, git config and signing key (`mainKeepOff`), and `TestMainKeepsOffThePanesProject` holds it.
It drops every `SWARM_`, `SWARMDEV_` and `HERDR_` name a builder's pane exports.
It sets `SWARM_WORKFLOW_CACHE` and `SWARM_SHARED_CACHE` empty, so no test reads the workflow-file cache or makes the machine-wide poll cache under the real `$HOME`.
It sets `SWARM_PROJECTS` empty too, so no test adds a project to the real `$HOME/.swarm/projects`.
It names the checkout the tests run from (its main checkout, from a worktree) in `SWARM_FORBID_PROJECT`, and `swarm.sh` refuses to act on that project, named directly or through a worktree of it, before it writes.
A Go test there that counts git calls, or stubs git with one that hangs, sets `SWARM_FORBID_PROJECT` empty for its child, since that check runs git.
The hooks' own event lines (`hooks/merge-guard.sh` through the binary's `_guard`, and `hooks/lead-stop.sh` through its `_lead-stop`) are not `swarm.sh` calls.
Nor is the prompt log's line (`hooks/user-caught-reminder.sh` through its `_user-caught-reminder`).
So each of those entries checks `SWARM_FORBID_PROJECT` itself and writes no line to that project; `TestMovedHooksForbid` in `cmd/swarm/moved_hooks_forbid_test.go` and `TestPromptLogOtherSessions` in `cmd/swarm/prompt_log_test.go` hold it.
`TestMain` also sets `SWARM_NOTIFY=off` (`desktopOff`), which hides every desktop notification, so no test puts one on the user's screen; `TestDesktopOff` in `cmd/swarm/desktop_off_test.go` holds it.
A test that builds its child's environment from nothing passes `SWARM_NOTIFY=off` too.
No test reaches the real `launchctl` or `systemctl`, whatever its environment: in a test binary, `jobTestHold` (`internal/adapter/desktop/job.go`) lets a job's call start only a stub in the temp folder.
It does not hold a binary that a test builds, so only tests in `cmd/swarm` may run `outside-check`; `internal/adapter/desktop/job_hold_test.go` holds both.
A test that sets `SWARMDEV_REPORT_BUDGET=off` lets `flow`, `outcomes`, `dataset`, `optimise` and `retro` skip their budget read. No agent gets that variable, and `TestLaunchTextReadBack` in `internal/agentenv/launch_test.go` holds it.

No file in `bin/` or `hooks/` calls python, awk, sed, perl, curl or grep, the programs the Go port removed from what a user runs.
`TestStarterText` in `internal/layers/starter_text_test.go` fails on one, in a string or a `#!` line too, naming its file and line.
It also fails on shell there that waits on `gh run` or herdr, reads herdr's word for an agent's state, or matches a regex or a glob built from a variable.
A regex or glob line that is right ends with `# loose-match: ok <reason>`.
The one call that stays is the test's `starterTextKeptCall`: the perl in `bin/binary.sh` that puts a time limit on the release download.

Before the PR opens, run the humanizer skill (`humanizer:humanizer`) over the prose it changes for people to
read: README.md, docs/, epics, the text in commands/ that the user sees, and the PR description. Say
in the PR that you did. Story files and briefs are written for agents and need no pass.

Files under `.swarm/`, the swarm's local state, never go in a commit.
The pre-commit hook refuses a staged one, and a step in CI's gitleaks job, which board-only PRs run too, fails a commit that tracks one.
Removing a tracked one passes both, and `.claude/swarm/` is not affected.
`TestSwarmFilesHooks` in `internal/initproject/swarm_files_test.go` and the two tests in `internal/layers/swarm_files_test.go` hold this, for the hook and workflow `swarm.sh init` writes too.

Secrets are stopped at three layers: the pre-commit hook, the CI gitleaks job over the full
history (required on `main`), and GitHub push protection. Keep template links as markdown links,
never `[[wikilinks]]`.

`bin/swarm.sh`, `bin/binary.sh`, the hooks and `bin/gh-shim/gh` must run on macOS's bash 3.2: no `mapfile`, no associative arrays. Pin every GitHub
Action to a commit SHA, with `persist-credentials: false` and read-only permissions; zizmor fails
the PR otherwise. CI (shellcheck, test, plugin-validate, gitleaks, zizmor) is required on `main`.
`test` runs `go test` over every package but `cmd/swarm`.
It has no `if:` and no `needs:`, since GitHub counts a skipped job as passed.
`TestEveryPackageIsTested` in `internal/layers/workflow_jobs_test.go` fails when `test` has either, or when `test` and `go-checks-shard` do not test every package once between them.
`test`, `go-checks-main` and each `go-checks-shard` job stop at 35 minutes, so a hung one does not hold the merge queue for GitHub's 6 hours.
The `shellcheck` job checks only the changed shell files on a PR, and every shell file in the merge queue and on a push to `main`.
`go-checks` (`.github/workflows/go.yml`) is required on `main` too: it runs gofmt, go vet, staticcheck, errcheck, the Go layer checks and `cmd/swarm`'s tests.
It is green only when `go-checks-main` (every check but `cmd/swarm`'s tests) and each of the 4 `go-checks-shard` jobs (those tests, split by name through `GO_TEST_SHARD=i/N`, which `shardRun` in `cmd/swarm/shard_test.go` reads) passed; a shard that failed, was cancelled or never ran leaves it red.
`build-check` (`.github/workflows/build-check.yml`) is required on `main` too: on a PR that changes `.claude-plugin/plugin.json` it builds the eight binaries and checks them against `scripts/build.sh --list`, and on every other PR it skips those steps and passes.
`macos-tests` (`.github/workflows/macos.yml`) runs the Go tests on macOS arm64, with macOS's bash 3.2 first on `PATH` for those that run `bin/swarm.sh` and the hooks.
It is green only when each of the 4 `macos-shard` jobs passed: each runs a quarter of `cmd/swarm`'s tests (`GO_TEST_SHARD=i/4`), and shard 1 also runs every other package's.
A merge group whose every changed file is under `board/` skips them: its `scope` job says so, each shard runs on Linux and passes, and any doubt (empty diff, unreadable base, a changed macos.yml) runs macOS.
The merge queue's run skips each test named `TestBashCompare` (a package's Go against the bash it replaced) to keep the run short, and the run on `main` keeps them.
It also skips each test whose name starts with `TestMoved` (a check of a whole command, in `cmd/swarm`), which `go-checks` runs on Linux on each PR and in the queue, and the run on `main` keeps them.
A test in a `moved_*_test.go` file starts with `TestMoved` and no other test does: `TestWorkflowTriggersMovedTests` in `internal/layers/workflow_triggers_test.go` fails, naming the test, on one that breaks this.
`TestWorkflowTriggers` there fails on a workflow's `go test ./...` with no `-timeout`.
Nothing is cached: a warm Go build cache did not shorten the run.
It runs on the merge queue and on `main`, not on a PR push: on a PR it is a quick Linux job that passes, and the queue holds the PR until the macOS run passes on its merge group.
It is required on `main` too.
Marking a PR ready for review starts no workflow: no `pull_request` trigger lists `ready_for_review`, since a draft already runs every job on its head, and `TestWorkflowTriggers` in `internal/layers/workflow_triggers_test.go` fails, naming the file, on a workflow that lists it.
A push to a PR cancels the runs of its older head: each workflow that runs on `pull_request` has a `concurrency` group keyed by the workflow and the PR number.
On any other event the group is the run's own id, so a merge queue or `main` run is never cancelled by it and never waits on another.
`macos.yml` differs on `main`: its runs there share one group, so one runs, only the newest waits, and GitHub cancels the waiting run a newer merge replaces.
`TestWorkflowTriggers` fails, naming the file, on a `pull_request` workflow without that block, or with a job that has `if: always()`.
Such a job still starts on a cancelled run, and the new head's run waits until it has had a runner.
Before a minor release that no done retro file covers, `swarm.sh next` prints `retro v<x.y.z>`, and the lead goes
through the retro with the user first.
When `swarm.sh next` prints `release` (`main` has changes since the last `v<version>` tag and, for a numeric `x.y.z` tag, every one is a fix, at least one of them a `fix: true` story or a bump of a dependency that ships: a patch), the lead cuts a
release through `/swarm-dev:swarm`'s release arm and `swarm.sh merge --release`: a PR that bumps `version` in
`.claude-plugin/plugin.json` and nothing else. `claude plugin update` fetches nothing while the version is
unchanged. No story PR bumps it, and a story PR without a bump is not a review finding. Merging a version
bump to `main` publishes the release and its `v<version>` tag (`.github/workflows/release.yml`).
The workflow attaches the files `scripts/build.sh --list` names, then moves `prerelease`.
It never moves `stable`; the lead does that when the stage ends.
A merge without a bump publishes nothing. Before a release, bring AGENTS.md, README.md, docs/ and commands/ in
line with everything merged since the last tag. `merge --release` refuses the bump while `bin/`,
`commands/` or `hooks/` changed since that tag and README.md, AGENTS.md and `docs/` did not, unless
the release PR body has a `Docs: none — <reason>` line.
In swarm-dev's own repo, that check also counts `cmd/`, `internal/` and `go.mod` as code.
It also refuses a minor bump with no done `<board>/retros/v<new>.md` on `main` covering it, and a patch bump while a change since origin's tag is not from a `fix: true` story or a fix-main build, under either merge setting ([§ The retro gate](docs/reference-merging.md#the-retro-gate)).
In swarm-dev's own repo, that patch check also passes a change only under `tests/`, and a `port: true` story whose `touches` list every `tests/` file it changes.
In any repo, that patch check also passes a Dependabot or Renovate PR that changes only dependency pins.
