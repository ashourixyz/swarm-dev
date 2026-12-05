# swarm-dev

[![CI](https://github.com/ashourixyz/swarm-dev/actions/workflows/ci.yml/badge.svg)](https://github.com/ashourixyz/swarm-dev/actions/workflows/ci.yml)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/ashourixyz/swarm-dev/badge)](https://scorecard.dev/viewer/?uri=github.com/ashourixyz/swarm-dev)

swarm-dev is a Claude Code plugin that turns a piece of work you describe into reviewed, merged
pull requests. You agree what to build with one agent. Other agents split it into small stories,
build them in parallel and review each other's PRs. You watch, and the run stops whenever
a decision is yours.

## Who it is for

You have a GitHub repository, a piece of work bigger than one PR (a feature, a release, a
clean-up), and Claude Code. You want it planned, split into PRs that can each be
reviewed, tested in CI, and merged only after a review. Every agent runs in its
own terminal pane, so you can watch any of them at work.

## How it works

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/swarm-flow-dark.png">
  <img alt="How the swarm turns a design into merged PRs. You write a design with /swarm-dev:hld; /swarm-dev:swarm plans it into epics and stories; you agree each epic and approve the stories; the board holds them; a conductor starts builders, each builder has codex review its change, each PR gets a review agent, and green, reviewed PRs merge. The lead watches with swarm.sh wait --lead." src="docs/assets/swarm-flow-light.png">
</picture>

[See the same flow animated](docs/assets/swarm-flow.gif).

1. **You describe the work.** `/swarm-dev:hld` opens a co-author agent. Together you write a short
   design: the problem, the goals you can check, and what is out of scope. You can start from one
   epic instead with `/swarm-dev:epic`.
2. **Agents plan it.** Your agreed design is split into epics, and each epic into stories of one PR
   each. Other agents read your code and try to break the plan before you see it. You agree each
   epic and approve its stories. Nothing is built until you do.
3. **Agents build it.** A conductor starts one builder per story, each in its own git worktree.
   Stories that do not touch the same code are built at the same time.
4. **Agents review it.** Each builder has codex, a second reviewer from a different model
   family, review its change before it commits. Every PR then gets a review agent. It waits for
   green CI, checks that no line of the base was lost in a merge, and checks that the PR body records
   the codex review. The builder fixes what they find. From the second round, only regressions and
   false statements go back, so a review does not loop for ever.
   A repo that already has a review bot can set `codex = off`: the review agent then triages the
   bot's comments in codex's place.
5. **It merges.** By default you merge each green, reviewed PR. You can let the agents merge too.
   A PR that touches CI, hooks or the build always waits for you.
   So does a PR whose story is marked `costs: money`, unless you set `merge_costs = on`.

Your own Claude session is the **lead**. It runs `/swarm-dev:swarm`, watches the agents, and does
the steps no agent may: anything with real cloud access, credentials, or that is hard to undo.

The swarm keeps its state on a **board**: plain Markdown files in your repo (designs, epics and
stories). A run can stop anywhere, and the next `/swarm-dev:swarm` picks up where it left off.

## Requirements

| Needs | Version | What for |
|---|---|---|
| [Claude Code](https://claude.com/claude-code) | 2.1.145+ | runs every agent |
| [herdr](https://herdr.dev) | 0.9.2+ | the terminal multiplexer: one pane per agent |
| [GitHub CLI](https://cli.github.com) | 2.68.0+, logged in | PRs, CI checks, merges, and fetching the `swarm` binary |
| [codex CLI](https://github.com/openai/codex) | logged in | the second reviewer, a different model family |
| `git`, `python3`, `bash` | any recent | the `swarm.sh` scripts |
| [Go](https://go.dev/dl/) | 1.27.1+ (go.mod's), optional | builds the `swarm` binary from source when the download cannot work |
| a GitHub repo | with `make check` | CI and the pre-commit hook run it |
| [Obsidian](https://obsidian.md) | optional | browse the board as a vault |

## Getting started

1. Install the plugin, then restart Claude Code:

   ```bash
   claude plugin marketplace add ashourixyz/swarm-dev && claude plugin install swarm-dev@swarm-dev
   ```

   This installs the stable release, which moves when a stage ends.

2. In your project's folder, run `claude` once and accept "do you trust this folder?". Agents cannot
   start in a folder you have not trusted.
3. Inside herdr, run `claude`, then `/swarm-dev:swarm`. Type the whole name. With your yes, it sets
   up the board, a CI workflow and a pre-commit hook. It also tells you about any Claude Code
   setting to add first, such as the rule that lets agents run `swarm.sh merge`.
4. Run `/swarm-dev:swarm` again. The first time, it asks a few questions for the builders: your
   commit trailers, where credentials live, and commands that must never run. Commit the
   `.claude/swarm/brief.md` it writes.
5. Run `/swarm-dev:hld <title>` and write your first design with the co-author. When you agree it,
   run `/swarm-dev:swarm`. From then on it plans, builds and reviews, and stops each time it needs
   you. Run `/swarm-dev:swarm` again after each stop.

You can ask your agent "how do I use swarm-dev?" or "why did /swarm-dev:swarm stop?" at any time.

## When `/swarm-dev:swarm` stops for you

It stops only for decisions that are yours. The common ones:

| You see | Do |
|---|---|
| a draft design or epic | finish it with the co-author, then agree it |
| proposed epics or stories | approve them, or say what to change |
| a `lead` story | say go, and do its **You:** steps (cloud, credentials, anything hard to undo) |
| a PR waiting for you | review and merge it, or close it to send the story back |
| a retro before a minor release | go through its list with the lead and land the retro file; the release comes next |
| an agent's login expired | run `/login`, then tell `/swarm-dev:swarm` it is done |
| an agent waiting on a prompt | answer it in the pane the lead names |

[Every stop, and what to do](docs/running.md#every-stop-and-what-to-do) has the full list.

## Watching it

- `swarm.sh status`: what needs a look and what waits on you.
- `swarm.sh flow`: what the run cost, where the time went, and how the reviews did.
- `swarm.sh retro`: the lists a retro goes through with you before a minor release.
- `swarm.sh handover <dir>`: what another machine needs to carry on that git does not hold, with a RESTORE.md that says how to put it back.

## Cost and safety

Every agent is a full Claude Code session on your own logins, so a run spends real tokens.
Agents run on the same provider as your session. On a Claude subscription nothing extra is passed: the login lives in your Claude config folder. On Azure Foundry, with `CLAUDE_CODE_USE_FOUNDRY` on, swarm.sh passes `ANTHROPIC_FOUNDRY_*` and `ANTHROPIC_DEFAULT_*_MODEL` to every agent. On AWS Bedrock, with `CLAUDE_CODE_USE_BEDROCK` on, it passes `AWS_BEARER_TOKEN_BEDROCK` and `ANTHROPIC_DEFAULT_*_MODEL`.
`swarm.sh flow` shows where they went.
With `usage_warn_percent` set, `wait --lead` warns once a week when its usage estimate passes it.
It is only an estimate, and it counts Fable low until you give it a `/usage` reading. `/usage` is the only truth.

- No agent touches real cloud or credentials. That work is a `lead` story, done in your own session
  while you watch.
- Agents start with a short list of environment variables. Nothing else you exported reaches them
  unless you allow it.
- A hook guards every session: it refuses raw PR merges and git commands that would throw away work.
- Nothing merges until you say so, unless you choose to let the agents merge. Even then, PRs that
  change CI, hooks, Claude settings or the build always wait for you.
- `swarm.sh merge --release` refuses a minor release until its retro is done, and a patch that ships anything but fixes.

[Cost and safety](docs/running.md#cost-and-safety) has every rule.

## Updating

```bash
swarm.sh update
```

It updates the plugin, then runs the new version's `swarm.sh version` once, within 5 minutes, so that version's binary is ready.
For a stable install it runs `claude plugin marketplace update swarm-dev` and `claude plugin update swarm-dev@swarm-dev`.
For a prerelease install it runs `claude plugin marketplace update swarm-dev-pre` and `claude plugin update swarm-dev@swarm-dev-pre`.
If you run those two yourself, run `swarm.sh version` after the restart.

Restart Claude Code afterwards. [Updating](docs/running.md#updating) covers moving running agents
to the new version.

## More

- [Running swarm-dev: the details](docs/running.md): each step of a run, every stop, watching,
  safety, updating and the test tooling.
- [The method](docs/method.md): who does what, and every setting.
- [What the lead still does by hand](docs/lead-by-hand.md): known gaps, each with its open issue.
- [Reference](docs/reference.md): every rule, setting, command and log, by topic.
- [AGENTS.md](AGENTS.md) for working on swarm-dev itself, and [SECURITY.md](SECURITY.md) for
  reporting a vulnerability.

## License

Apache-2.0.
