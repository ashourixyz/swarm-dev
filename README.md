# swarm-dev

[![CI](https://github.com/ashourixyz/swarm-dev/actions/workflows/ci.yml/badge.svg)](https://github.com/ashourixyz/swarm-dev/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/ashourixyz/swarm-dev/badge)](https://scorecard.dev/viewer/?uri=github.com/ashourixyz/swarm-dev)

swarm-dev is a Claude Code plugin that turns a piece of work you describe into reviewed, merged pull requests.
You agree what to build with one agent.
Other agents split it into small stories, build them in parallel and review each other's PRs.
You get one PR per story, each checked by CI and reviewed before it merges.
The run stops whenever a decision is yours.

## Who it is for

You have a GitHub repository and a piece of work bigger than one PR, such as a feature, a release or a clean-up.
You use Claude Code.
You want the work planned and split into PRs that you can review one at a time.
Every agent runs in its own terminal pane, so you can watch any of them.

## What you need

| Needs | Version | What for |
|---|---|---|
| [Claude Code](https://claude.com/claude-code) | 2.1.145+ | runs every agent |
| [herdr](https://herdr.dev) | 0.9.2+ | the terminal multiplexer: one pane per agent |
| [GitHub CLI](https://cli.github.com) | 2.68.0+, logged in | PRs, CI checks, merges, and fetching the `swarm` binary |
| [codex CLI](https://github.com/openai/codex) | logged in | the second reviewer, a different model family |
| `git`, `bash` | any recent | the `swarm.sh` scripts |
| [Go](https://go.dev/dl/) | 1.27.1+ (go.mod's), optional | builds the `swarm` binary from source when the download cannot work |
| a GitHub repo | with `make check` | CI and the pre-commit hook run it |
| [Obsidian](https://obsidian.md) | optional | browse the board as a vault |

## Getting started

Install herdr, gh and codex first: [What you need](#what-you-need) links each one.
Then install the plugin, and restart Claude Code.
This installs the stable release, which moves when a stage ends.

```bash
claude plugin marketplace add ashourixyz/swarm-dev
```

```bash
claude plugin install swarm-dev@swarm-dev
```

Then, in your project:

1. Run `claude` once in the project's folder and accept "do you trust this folder?".
   Agents cannot start in a folder you have not trusted.
2. Inside herdr, run `claude` in the project's folder and ask it to run `swarm.sh doctor`.
   Claude Code puts the plugin's `bin/` on its own PATH, not your shell's.
   doctor prints `ok` or `missing:` for each thing the swarm needs, with the command that installs or fixes each missing one.
   It also sends a test desktop notification and prints `not confirmed:` until you say you saw it.
3. Inside herdr, run `claude`, then `/swarm-dev:swarm`. Type the whole name.
   With your yes, it sets up the board, a CI workflow and a pre-commit hook.
   Both run `make check`, and both refuse files under `.swarm/`, the swarm's local state.
   A project set up before v0.54.0 keeps its old workflow and hook: [Updating](docs/running.md#updating) says how to get the new ones.
   It also tells you about any Claude Code setting to add first, such as the rule that lets agents run `swarm.sh merge`.
4. Run `/swarm-dev:swarm` again.
   The first time, it asks a few questions for the builders: your commit trailers, where credentials live, and commands that must never run.
   Commit the `.claude/swarm/brief.md` it writes.
5. Run `/swarm-dev:hld <title>` and write your first design with the co-author.
   When you agree it, run `/swarm-dev:swarm`.
   From then on it plans, builds and reviews, and stops each time it needs you.
   Run `/swarm-dev:swarm` again after each stop.

You can ask your agent "how do I use swarm-dev?" or "why did /swarm-dev:swarm stop?" at any time.

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/swarm-flow-dark.png">
  <img alt="How the swarm turns a design into merged PRs: design, epics, stories, builders, reviews, merge. You and the lead watch and decide." src="docs/assets/swarm-flow-light.png">
</picture>

[See the same flow animated](docs/assets/swarm-flow.gif).

1. **You describe the work.** `/swarm-dev:hld` opens a co-author agent.
   Together you write a short design: the problem, the goals you can check, and what is out of scope.
   To start from one epic instead, use `/swarm-dev:epic`.
2. **Agents plan it.** The design is split into epics, and each epic into stories of one PR each.
   Other agents try to break the plan before you see it.
   You agree each epic and approve its stories.
   Nothing is built until you do.
3. **Agents build it.** A conductor starts one builder per story, each in its own git worktree.
   Stories that do not touch the same code are built at the same time.
4. **Agents review it.** Each builder has codex, a reviewer from a different model family, review its change before it commits.
   Each PR then gets a review agent.
   It waits for green CI and checks the PR body records the codex review.
   The builder fixes what they find.
   A repo that already has a review bot can set `codex = off`: the review agent then triages the bot's comments in codex's place.
   `builder_codex = off` does that for the story PRs alone, and keeps codex on the plans.
5. **It merges.** By default you merge each green, reviewed PR.
   You can also ask the lead to merge one PR: it runs `swarm.sh merge --asked-file` with your words.
   You can let the agents merge instead.
   Even then, a PR that touches CI, hooks or the build waits for you, unless `merge_protected` is `on`.
   That holds for a PR an HLD's `merge` grant covers too.
   So does a PR whose story is marked `costs: money`, unless `merge_costs` is `on`.
   Ask the lead for one held for either, and it merges that one too.

Your own Claude session is the **lead**.
It runs `/swarm-dev:swarm`, watches the agents, and does the steps no agent may: anything with real cloud access, credentials, or that is hard to undo.
One session leads a board at a time: the newest that ran `/swarm-dev:swarm`, and an older one stops itself.
The swarm keeps its state on a **board**: plain Markdown files in your repo.
A run can stop anywhere, and the next `/swarm-dev:swarm` picks up where it left off.
[Each step of a run](docs/running.md#each-step-of-a-run) has the detail.

## When `/swarm-dev:swarm` stops for you

It stops only for decisions that are yours.
The common ones:

| You see | Do |
|---|---|
| a draft design or epic | finish it with the co-author, then agree it |
| proposed epics or stories | approve them, or say what to change |
| a `lead` story | say go, and do its **You:** steps (cloud, credentials, anything hard to undo) |
| a PR waiting for you | review and merge it, or close it to send the story back |
| a retro before a minor release | go through its list with the lead and land the retro file; the release comes next |
| an agent's login expired | on a Claude subscription, run `/login`, then tell `/swarm-dev:swarm` it is done; on Bedrock or Foundry, restart the agent in a fresh session |
| an agent waiting on a prompt | answer it in the pane the lead names |
| `superseded:`, another session leads this board | this session's loop has stopped; close it, and drive the board from the session that leads it, or type `! swarm.sh lead --take-back` in the session you want to lead |
| `release-held: v<x.y.z>`, an epic of that stage is still on the board | nothing to do: the swarm cuts no minor release until that epic leaves the board, and may cut a patch |

[Every stop, and what to do](docs/running.md#every-stop-and-what-to-do) has the full list.
To see what needs a look, run `swarm.sh status`.
[Watching a run](docs/running.md#watching-a-run) lists the other commands, such as `swarm.sh flow`.
[Notifications](docs/running.md#notifications) says what shows on your desktop when something waits on you.
`swarm.sh retro` and `swarm.sh handover <dir>` are in [the reference](docs/reference.md#commands).

## Running it day to day

Talk to the lead for everything except a design or an epic you are co-writing, which has its own pane.

- **Keep it going.**
  Run `/swarm-dev:swarm` once in the lead's session: its background `swarm.sh wait --lead` wakes the lead and does the board's upkeep every 10 minutes.
  It works only while that session is open and the computer is awake.
  `/loop /swarm-dev:swarm` is an optional backup that brings the lead back if that watcher stops.
  The outside check tells you when the lead stops; it does not restart it.
- **Before you leave.**
  Ask "what do you need from me before I go?" and answer it all at once.
  Say what may go ahead without you.
  An agreed design's `grants:` can let the swarm plan, merge and release under it unasked.
- **When you come back.**
  Ask "what is waiting on me, and what is stalled or blocked?", or run `swarm.sh status`.
- **When it goes quiet.**
  Run `/swarm-dev:swarm` in the lead's session.
  It reads the board again and picks up what stopped.
- **When you merge a PR.**
  You need not report it: the next `/swarm-dev:swarm` reads it from GitHub.
- **When you want something new.**
  Ask the lead to put it on the board as an epic or a story.
  Work that is only in the chat, or in a list you keep yourself, is easy to lose.
- **When you repeat yourself.**
  Put a rule for the builders in `.claude/swarm/brief.md`, and one for the lead in your project's `CLAUDE.md`.
- **Between panes.**
  Ask the lead to pass a decision to a co-author.
  A co-author that is waiting on your answer gets the message only after you answer.

## Cost and safety

Every agent is a full Claude Code session on your own logins, so a run spends real tokens.
`swarm.sh flow` shows where they went.
`usage_warn_percent` makes `wait --lead` warn when its usage estimate passes that percent. [docs/method.md](docs/method.md) has the setting.
Agents run on the same provider as your session: a Claude subscription, Azure Foundry or AWS Bedrock.
[Cost and safety](docs/running.md#cost-and-safety) says what passes to them on each.

- No agent touches real cloud or credentials. That work is a `lead` story, done in your own session while you watch.
- Agents start with a short list of environment variables. Nothing else you exported reaches them unless you allow it.
- A hook guards every session: it refuses raw PR merges and git commands that would throw away work.
- Nothing merges until you say so, unless you choose to let the agents merge.
  When you ask the lead to merge one PR, it runs `swarm.sh merge --asked-file`, which logs your words with the merge.
  Even then, PRs that change CI, hooks or the build wait for you, unless `merge_protected` is `on`.
  That holds for PRs an HLD's `merge` grant covers too.
  So do PRs whose story is marked `costs: money`, unless `merge_costs` is `on`.
  Ask the lead for one held for either, and it merges that one too, with your words logged.
- `swarm.sh merge` reads a PR's CI again, up to 3 tries, when GitHub cannot be reached, and refuses without calling the PR red if every try fails.
- `swarm.sh merge --release` refuses a minor release until its retro is done, and a patch that ships anything but fixes.

## Levers

These settings tune the swarm.
Each line says what it changes, what it costs and where its full entry is.

### Speed

- `plan_parallel`: how many epics the lead plans at once. A higher number costs more load and tokens. [Setting](docs/method.md#configuring-a-project), [scoping an epic](docs/reference-planning.md#scoping-an-epic).
- `queue_minutes`: how long a green PR waits for a review agent before `watch` and `next` call it queued. A lower number nudges sooner and costs more noise. [Setting](docs/method.md#configuring-a-project), [building](docs/reference-building.md#building).
- The merge queue: with one on the base, reviewed PRs are enqueued at once and tested together. It costs a branch-protection rule, and it rules out `merge_admin = on`. [Merge queue](docs/reference-merging.md#merging).
- `max_load`: a load average per core above which conductors start no new build. A low number protects the machine and makes builds wait. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `stall_minutes`: how long a quiet builder has before it is flagged `stalled?`. A lower number catches hangs sooner and flags slow builds. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `stack_on_clash`: `on` starts a story that clashes with one open PR on that PR's branch, in place of waiting for its merge. It cuts waiting and costs a later merge of the base into the stacked branch. [Setting](docs/method.md#configuring-a-project), [stacked builds](docs/reference-building.md#building).
- `watch_poll`: how many seconds `swarm.sh watch` waits between polls. A longer wait costs GitHub fewer points an hour, which a board with many conductors needs to stay inside its limit, and a change reaches a conductor later. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `gh_api`: which of GitHub's two hourly budgets a read spends. `auto`, the default, takes the one with more room, so reads go on after something else on your login has spent GraphQL's. `graphql` and `rest` each prefer one budget, and a REST poll costs more calls than a GraphQL one. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).

### Cost

- `codex`: `off` skips the codex review where a review bot already reviews. It saves tokens and leaves the bot as the only second look. [Setting](docs/method.md#configuring-a-project), [building](docs/reference-building.md#building).
- `min_model`: the lowest model any role runs on, Sonnet by default. `haiku` puts chores back on Haiku, which costs less and makes more mistakes. [Setting](docs/method.md#configuring-a-project), [model and effort](docs/reference-models.md#model-and-effort).
- `sonnet_share`: builds one in N easy code stories on Sonnet. It is cheaper and may need more review rounds. [Setting](docs/method.md#configuring-a-project), [model and effort](docs/reference-models.md#model-and-effort).
- The model policy: each role has a model and effort. `swarm.sh policy <role>` prints it. Changing it is a code change. [Model and effort](docs/reference-models.md#model-and-effort).
- `escalate_ladder`: steps a struggling build up to the next model. It costs more only on builds that struggle, and is off by default. [Setting](docs/method.md#configuring-a-project), [the ladder](docs/reference-models.md#the-escalation-ladder).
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

## Updating

```bash
swarm.sh update
```

It updates the plugin, then runs the new version's `swarm.sh version` once so its binary is ready.
Restart Claude Code afterwards.
After a plain `claude plugin update`, run `swarm.sh version` once yourself.
Until a copy has its binary, its merge guard cannot run, so it refuses by a short, stricter rule: every call that says merge and, in a swarm project, every `cd` before a `;` and every git command that names `checkout`, `switch`, `restore`, `reset`, `stash` or `clean` ([the guard](docs/reference-merging.md#merging)).
[Updating](docs/running.md#updating) has the commands it runs, and how to move running agents to the new version.
The maintainer moves `stable` to a release with `swarm.sh stable <tag>`, which checks the tag and prints the commands; [reference-merging.md](docs/reference-merging.md#commands) has it.

## More

- [Running swarm-dev: the details](docs/running.md): each step of a run, every stop, watching, safety, updating and the test tooling.
- [The method](docs/method.md): who does what, and every setting.
- [What the lead still does by hand](docs/lead-by-hand.md): known gaps, each with its open issue.
- [Reference](docs/reference.md): every rule, setting, command and log, by topic.
- [AGENTS.md](AGENTS.md) for working on swarm-dev itself, and [SECURITY.md](SECURITY.md) for reporting a vulnerability.

## License

Apache-2.0.
