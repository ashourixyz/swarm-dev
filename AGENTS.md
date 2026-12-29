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
- While a check a base requires is red at its head (any check, when it requires none), or its fix-main story is open, `swarm.sh merge` refuses every story PR into it but that fix-main story's own: wait for the fix, never merge around it. `tests/merge_test.sh`'s red base cases hold this.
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
- The guard refuses an agent's `make test` with no `TESTS=` where the checkout has `scripts/select-tests.sh`: run the tests mapped to your change.

### Builders

- Run tests only through `make test` or `scripts/select-tests.sh --run`, never a test file by hand: the runner gives each file its own sandbox.
- Docs move with behaviour: a PR that changes what a user runs, sees or must do updates every doc that states it (README.md, AGENTS.md, `docs/`, `commands/`, `skills/swarm-dev/`) in the same PR, never a later one.
- In the docs, a new event, field, line kind, flow section, setting or command goes in as its own list item or block, at its sorted place, one sentence per line.
- Never lengthen a table row, or a sentence that lists them: git conflicts by line, so two PRs that extend one line clash.
- `tests/doc_check_test.sh` fails any line over 150 words outside a code fence, but it cannot catch a short sentence that many PRs extend.
- Open a story PR as a draft (`gh pr create --draft`), unless the brief says codex is off: GitHub will not merge a draft, so nobody merges it before its review passes.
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
- Before it hands a passed PR on, it marks the draft ready with `swarm.sh _pr-ready <slug> <PR URL>`, which refuses a PR whose findings file is no pass on its head.
- The full flow (dropped-lines check, ladder, rounds) is in [reference-building.md](docs/reference-building.md).

### The lead

- You supervise; the agents do the work. Do not write an epic or story plan yourself when a command exists for it. The exception is a small epic (three stories or fewer, none `risk: high`), which `/plan-epic` has the lead plan alone.
- Never hand a `kind: lead` story (real cloud, credentials, or a step that is the user's) to an agent. List them for the user.
- A question for the user is a `kind: lead` story with a **You:** step, not a line in chat.
- One conductor per epic. Two stories clash only when their `touches` name the same file in the same repo and the same part, or a part and a longer one that starts with its words (past a leading `§`, `#`, "the", "a" or "an"), or both name the bare file. Clashing stories in two epics get a `depends_on`.
- Two entries that both name a list file never clash, whatever their parts, since `swarm.sh merge` keeps both sides of a conflict in one: a `.tsv` file right under `docs/port/`, `tests/nopy_list.txt`, `tests/speed_list.txt` or `scripts/test-map.tsv`.
- Only the lead edits the shared files the project's `AGENTS.md` names.
- Remove nothing a board sets (a config key, a story or epic field, a brief form the guard accepts) until every board the user runs has been checked for it.
  swarm-dev has no list of those boards: the planner asks the user to name them, and the removal PR quotes the check on each.
  A removed key in `REMOVED_KEYS` still loads for at least one release: it is ignored, with a warning on stderr naming it and its line (`tests/removed_test.sh` pins this).
- A fix to the swarm's own loop (the conductor, review agent, guard or `wait` commands) ships as a patch release soon after it merges. The lead cuts it through the release arm, never a builder's story PR.
  Its story carries `loop: true` beside `fix: true`, so `swarm.sh next` names the patch at once, where other fixes wait for `patch_batch` of them; `TestPatchHoldBatch` in `internal/next/patch_hold_test.go` holds it.
  The release moves `prerelease`, so the machine on `swarm-dev@swarm-dev-pre` gets the fix at once.
  Every other machine follows `stable`, which the lead moves when the stage ends.
- Before each port patch's bump, the lead dispatches `diff-run.yml` with `from` set to the tag `prerelease` is on and `speed.yml` with `base` set to that tag, once each, and reads both.
  After the patch it watches the first merges on `prerelease` before it cuts the next patch.
  Groups may build at the same time; the checkpoint holds only the next release.
- To freeze merges for a release, the lead writes `.swarm/release-freeze` (`<version> <time>`) with the Write tool, and deletes it once the release has merged: while it is there, every `swarm.sh merge` but `--release` refuses ([the freeze](docs/reference-merging.md#merging)).
- A patch ships only when every change since the tag is from a `fix: true` story or a fix-main build.
  In swarm-dev's own repo, a PR that changes only files under `tests/`, and a `port: true` story's PR whose changed `tests/` files are all in its `touches`, ship as a patch too.
  A `tests/` file that such a merged PR changed outside its touches ships in a patch once a board PR's commit names it in a `Patch-touches: #<n> <path>` line ([the steps](docs/lead-by-hand.md#letting-a-patch-past-an-unlisted-test-file)).
  A change and a later change in the range that reverts it exactly outside the board (git's or GitHub's revert message naming it) are judged by neither, so a patch ships past a reverted feature.
  In any repo, a Dependabot or Renovate PR on its own `dependabot/` or `renovate/` branch that changes only dependency pins ships as a patch too.
  Otherwise `merge --release` refuses the patch, and the fix ships in the next minor, after its retro.
- Before a minor release that no done retro file covers, `swarm.sh next` prints `retro v<x.y.z>`: go through the retro with the user first ([the retro gate](docs/reference-merging.md#the-retro-gate)).

## Levers

These levers trade speed, cost and control.
Each line says what it changes, what it costs and where its full entry is.

### Speed

- `plan_parallel`: how many epics the lead plans at once. A higher number costs more load and tokens. [Setting](docs/method.md#configuring-a-project), [scoping an epic](docs/reference-planning.md#scoping-an-epic).
- `queue_minutes`: how long a green PR waits for a review agent before `watch` and `next` call it queued. A lower number nudges sooner and costs more noise. [Setting](docs/method.md#configuring-a-project), [building](docs/reference-building.md#building).
- The merge queue: with one on the base, reviewed PRs are enqueued at once and tested together. It costs a branch-protection rule, and it rules out `merge_admin = on`. [Merge queue](docs/reference-merging.md#merging).
- `~/.swarm/test-cap`: caps how many `make test` runs go at once on the machine. A low cap protects the machine and makes runs wait. `swarm.sh optimise` suggests a value. [Working on this repository](#working-on-this-repository).
- `max_load`: a load average per core above which conductors start no new build. A low number protects the machine and makes builds wait. Under a cap in `~/.swarm/test-cap`, a run of this repo's `make test` waits for the load too. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `stall_minutes`: how long a quiet builder has before it is flagged `stalled?`. A lower number catches hangs sooner and flags slow builds. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `stack_on_clash`: `on` starts a story that clashes with one open PR on that PR's branch, in place of waiting for its merge. It cuts waiting and costs a later merge of the base into the stacked branch. `swarm.sh optimise` suggests it from the repo's clash waits. [Setting](docs/method.md#configuring-a-project), [stacked builds](docs/reference-building.md#building).
- `watch_poll`: how many seconds `swarm.sh watch` waits between polls. A longer wait costs GitHub fewer points an hour, which a board with many conductors needs to stay inside its limit, and a change reaches a conductor later. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).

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
- `go_cache_gb`: in swarm-dev's own repo, how large Go's build cache may grow before `make test` trims it, 30 GB by default. A lower number keeps more disk free and makes builds compile again what was trimmed; `0` trims nothing. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).
- `tidy_minutes`: how often, in minutes, the lead's drive is to tidy panes and worktrees on its own. A lower number tidies sooner and costs more tidy runs. [Setting](docs/method.md#configuring-a-project), [settings](docs/reference-models.md#settings).

## Commands

One line each. The full form of each is in [docs/reference.md](docs/reference.md), which names the group file that holds it.

The chain:

- `swarm.sh doctor`: checks this machine for everything a first run needs, and prints the command that installs or fixes each missing piece.
- `swarm.sh next`: the next step, without doing it (also `release`, `retro v<x.y.z>`, `stage v<T>` and `idle:` lines).
- `swarm.sh lead`: this Claude session takes the board's lead file, or learns it leads already or was superseded.
- `swarm.sh lead --take-back`: the user types it, never the swarm or a `/loop` tick, to take the lead back from the session that superseded this one.
- `/swarm-dev:swarm`: runs the chain from wherever it stands; run it again after each user decision.
- `/hld <title>`, `/plan-hld <hld>`, `/epic <title>`, `/plan-epic <epic-slug>`: HLD, epics, one epic, stories.
- `swarm.sh conduct <epic-slug>|--backlog`: a conductor that starts builds and review agents and ends with the epic's report; it never reviews or merges a PR.
- `swarm.sh review-agent <slug> <pr-url>`: a review agent for one PR ([reference-building.md](docs/reference-building.md)).
- `swarm.sh review <slug> <PR URL>`: hand a reviewed PR to the user.

Watching:

- `swarm.sh status [--all]`: agents that need a look and what waits on the user.
- `swarm.sh stalls`: every stall `next`'s 30-second limit can cut, one line each with its age and exit; read-only.
- `swarm.sh where <agent>`, `swarm.sh swarms`: where an agent is, and every swarm on this machine.
- `swarm.sh tidy [--yes]`: close empty panes, retired agents' panes and done agents' panes whose story or epic left the board, and remove the worktrees whose story left the board and that hold nothing uncommitted or unpushed ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy [--yes]` also removes a board or release worktree, and its local branch, once its PR ended at the worktree's HEAD; a plan, scope or stage PR must have merged ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy --board`: list stale stories and epics for the lead to go through with the user, changing nothing ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy --delete-origin`: the user or the lead types it, never the drive, to delete each `board/*` and `release/v*` branch on origin whose PR merged or closed at its tip and that no open PR is stacked on ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh tidy --stop-old-lead`: the user or the lead types it, never the drive, to send TERM to each `wait --lead` and `watch` still running under a superseded lead; a running merge is left alone ([reference-lead.md](docs/reference-lead.md#commands)).
- `swarm.sh wait --lead`: returns when the lead has something to do; [reference-lead.md](docs/reference-lead.md#the-lead) lists every line it prints.
- `swarm.sh watch [--epic <slug>|--backlog] [repo...]`: returns when a story PR needs the lead; with `--epic` or `--backlog` it also returns once when a story PR of theirs opens, and once when one merges.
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
- `swarm.sh policy <role>`: model and effort for a role, its model raised to `min_model`.
- `swarm.sh stable [--after] <tag>`: check a release tag and print the three commands that move `stable` to it, running none; `--after` checks the move ([reference-merging.md](docs/reference-merging.md#commands)).

Records:

- `swarm.sh intervene lead-hand|user-caught <cause> "<one line>"`: log a time a person had to step in.
- `swarm.sh log-finding [--declined <reason> | --filed] <kind> <pr> <text>`: log a finding; `outcomes`' recurring block and `swarm.sh retro`'s recurring list name the kinds fixed on 3+ PRs.
- `swarm.sh log-finding --stale "<why>" <kind> <pr> <text>`: log a finding the code had already fixed when it was raised.
- `swarm.sh optimise [--file <n>[,<n>...]]`: what in the repo slows the swarm down, worst first, each with its fix; `--file` files the ones the lead picks as `later` stories in one board PR.
- `swarm.sh outcomes`, `swarm.sh flow [--since YYYY-MM-DD]`: one row per build, and the project's numbers by section.
- `swarm.sh retro [--since <tag>]`: the release retro's report, read-only.
- `swarm.sh handover <dir>`: what another machine needs that git does not carry, copying from `.swarm/` only the records it lists.
- `swarm.sh dataset`: one JSON line per merged story, its plan beside what the build took.

Never run `flow`, `outcomes`, `retro` or `dataset` against the real repo in a loop: see [Working on this repository](#working-on-this-repository).

## When something goes wrong

If you see this, do that. Each entry is as the code stands at the base of this PR.

- **"Not logged in · run /login" on an agent, on Bedrock or Foundry:** close the pane and start a fresh session. `/login` does nothing there, and a resume keeps the dead token. The `bedrock-login-exit` story changes `wait --lead`'s exit line to say so.
- **`swarm.sh review` refuses with "also has https://github.com/<old-owner>/<repo>/pull/<n>" after a repo move:** pass both URLs to `swarm.sh review <slug>`.
- **"API rate limit exceeded" (HTTP 403):** wait for the reset time `gh api rate_limit` names. If REST is spent, use the GraphQL budget for a PR create. The `gh-limit-backoff` and `gh-graphql-polls` stories slow and move the polls.
- **"Your computer went to sleep mid-response":** resume the agent with `swarm.sh tell <agent> resume <file>`. The `sleep-resume` story makes `wait --lead` do it.
- **`swarm.sh merge` refuses with "the read failed on the network after 3 tries":** run `swarm.sh merge <url>` again. Merge already retried the read 3 times and never calls the head red on a network failure.
- **A reviewed green PR conflicts at merge in a list file (`docs/port/*.tsv`, `tests/*_list.txt`):** do nothing when `swarm.sh merge` prints `resolved:`, as it kept both sides itself, with or without a merge queue. After `not resolved:`, pull, merge origin/main into the branch, keep both sides of the list, push.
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
go.mod                the Go module github.com/redscaresu/swarm-dev: the Go port of swarm.sh, standard library only
cmd/swarm/            the Go command, the wiring layer: the table of entries by name and the frame each runs in
                      (frame.go), which main.go builds from the project swarm.sh was called in; each entry
                      registers into the table from an init in its own file, such as trusted.go;
                      main.go writes the events.tsv line of each logged command, and
                      wrapper-fixture in frame.go is for the wrapper's tests
                      bridge.go runs another command as a process of its own, `bash bin/swarm.sh <name>`
cmd/ghshim/           the gh shim's lean binary, which bin/gh-shim/gh runs from beside the swarm binary; its
                      wiring is cmd/ghshim/shim, which the swarm binary's _gh-shim entry runs where there is none
internal/iface/       the four interfaces the rules packages take (agent runner, code host, repo, store),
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
                      disk.go's DiskUsage gives a folder's size on disk in KB, each inode counted once, as du -sk does
                      move.go's Mover moves a file to a new name only where nothing is, as mv -n does, through a hard link
                      owner.go's OwnerStore is the store with one more method: it says whether this user owns a path, without following a last symlink
                      output.go's OutputStore is the store with one more method: it opens a file for a detached run's output, as a shell's > or >> does
                      gocache.go's GoCacheStore is the store with three more methods: it finds Go's build cache folder without starting go, lists its entries with their size and last use, and reads the free disk
                      load.go's LoadStore is the store with one more method: it reads the 1-minute load average from the kernel, starting no process
                      the code host's Run, which runs gh and gives a GhResult (its output, exit code and how it ended)
internal/adapter/     the one implementation of each: herdr/, gh/, git/ (each runs its program from PATH)
                      and store/ (.swarm/, the board's files, and a file bash names,
                      such as .claude.json)
internal/clock/       the one package that may read the time
internal/layers/      the Go checks over the module's code, in tests only
internal/<name>/      every other package is a rules package: a helper or a command moved from bash to Go, and
                      named for it (trust/ decides whether Claude Code trusts a folder)
commands/             /epic, /plan-epic, /swarm (Markdown the plugin loads)
hooks/                hooks.json; merge-guard.sh (runs the binary's guard on merges and commands that lose work), agent-state.sh
                      (an agent's state for herdr), lead-stop.sh (the lead's turn ends only when next allows)
                      and user-caught-reminder.sh (reminds the lead to log a time a person had to step in)
scripts/              test.sh (the make test runner), select-tests.sh and select_tests.py (the tests a branch's
                      changes map to), test-map.tsv (that map), lint (make check: JSON a test feeds must
                      parse, and no test pipes into grep -q), pre-commit, board-only.sh
                      lint also fails a comment in bin/ or tests/ shell that holds a ' inside a quoted
                      program or a multi-line $( ) or <( )
scripts/build.sh      the release contract: builds the swarm-<os>-<arch> and ghshim-<os>-<arch> binaries, four of each, and SHA256SUMS into dist/;
                      --list prints the assets, checksum file and signer without running go
tests/                *_test.sh, run by make test; doc_check_test.sh checks the docs name only what swarm.sh has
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
make hooks                                  # once: the gitleaks pre-commit hook
shellcheck bin/swarm.sh bin/binary.sh bin/gh-shim/gh hooks/*.sh scripts/pre-commit scripts/*.sh tests/*.sh
python3 -m py_compile scripts/select_tests.py
make check                                  # scripts/lint over tests/*.sh and bin/'s shell files
gofmt -l .                                  # must print nothing
go vet ./...
errcheck ./...                              # at the version .github/workflows/go.yml pins; scripts/select-tests.sh --run runs it on a .go change
go test ./...
scripts/select-tests.sh --run               # start it in the background after the push; commit and push right after a clean codex round; at JOBS=4
                                            # it never runs the full suite: it names each changed file that would select every test,
                                            # which CI's full run covers, and runs the tests for the rest
# make test                                # optional, the whole suite: every tests/*_test.sh: in parallel, SLOW files first, SERIAL ones alone
                                            # the guard refuses it in an agent's session; an agent names TESTS= or runs select-tests.sh --run
                                            # a file past TEST_FILE_TIMEOUT (600 s, 3x for SLOW) is killed and fails as TIMEOUT
                                            # each file runs from its own TMPDIR with SWARM_PROJECT naming a stand-in project, and fails
                                            # if its swarm.sh reaches it; an unpinned swarm.sh call stops there
                                            # before any file runs, it builds ./cmd/swarm once and hands it to every test in SWARMDEV_BIN
                                            # it needs go on PATH: with no go, or a build that fails, it fails before any file runs
claude plugin validate .
```

Do the mutation proofs, then run the codex loop until a round is clean, commit, push and open the draft PR at once, with no test, build or check between that round and the push.
Then start `scripts/select-tests.sh --run` in the background: it also builds the branch merged with its Go siblings.
If a file or a build fails, fix it and push again.
It never runs the full suite, even for a file the
map does not know.
When the tests it selects are over half of `tests/*_test.sh`, it runs none of them: it prints `local run skipped: <n> of <m> test files selected, over 50%; CI's full run covers them`, names the changed files that pulled in the most, and exits 0.
`SELECT_TESTS_LOCAL_LIMIT_PCT` sets that percent; a test sets it.
CI's sharded run is the gate: `test` is the required check, and it passes when its
14 `test-shard` jobs do. The full `make test` is for when you want the whole suite locally.
`make test` needs Go wherever it runs, and so does `scripts/select-tests.sh --run`, which runs make test.
On a `story/<slug>` branch that changes a `.go` file, `scripts/select-tests.sh --run` first builds and vets HEAD merged with each ref `swarm.sh _go-siblings <slug> --refs` prints (each open sibling's branch on origin, then `origin/main`) in a scratch worktree outside the checkout, and fails, naming the ref and the first error, when one does not merge or build.
When every conflict is in a list file that `swarm.sh merge` keeps both sides of, the check keeps both sides too and goes on to the build.
A conflict in any other file fails it, naming that file.
On a branch that changes a `.go` file, `scripts/select-tests.sh --run` then runs errcheck over `./...` at the version `.github/workflows/go.yml` pins, as go-checks does, and fails when it exits non-zero.
With errcheck missing or at another version, it prints the `go install` line to run and fails; it installs nothing.
On a branch with merges of `origin/main` that origin does not have yet, `scripts/select-tests.sh --run` runs `swarm.sh _dropped-lines` over them, the check `swarm.sh merge` holds a PR on, and fails naming each line of `origin/main` a merge dropped.
It also runs shellcheck over the shell files those merges changed, of the ones CI's shellcheck job checks, and fails on a `scripts/test-map.tsv` row that names a plain path the tree lacks, naming the row.
A path that `origin/main`'s map names too, and `origin/main` lacks too, passes, as main maps some files it may yet gain, such as `go.sum`.
On a branch whose only commits since origin last had it are merges of `origin/main` that git made clean, with nothing uncommitted, `scripts/select-tests.sh --run` runs no test file and says why: push the merge at once and let CI test it.
Before its first test file, `make test` trims Go's build cache once it is over `go_cache_gb` (30 GB by default), or while under 10 GB of disk is free: the longest unused entries go first, and any used in the last 2 hours stay.
It prints what it freed and adds a `go-cache-trim` line to `.swarm/events.tsv`; `tests/go_cache_trim_test.sh` holds it.
On a slow machine, where the binary times a process start at over 0.5 s, `make test` and so `scripts/select-tests.sh --run` run their files through `make test-docker` when docker answers, and otherwise give each file three times its `TEST_FILE_TIMEOUT`.
A nested run, a run inside that container and a run with `SWARM_SLOW_CHECK=off` skip the check.
Each run builds `./cmd/swarm` from the tree it runs in, once, before any test file starts.
When a test starts a make test of the same tree while the run that built the binary is still going, that make test reuses the binary and builds nothing.

The `speed` job (`.github/workflows/speed.yml`) runs on each PR that is not board-only.
It times only a PR that changes code it runs: a path under `bin/`, `cmd/`, `internal/` or `hooks/`, `go.mod`, `go.sum`, `tests/speed_run.sh`, `tests/speed_list.txt`, a `tests/diff_fixtures_*.sh` file, `scripts/speed-paths.sh` or `speed.yml` itself.
`scripts/speed-paths.sh` decides it from the paths `scripts/board-only.sh` would read, and the job skips the timing and passes on any other PR.
A run by hand, and a PR whose paths cannot be read, are timed in full.
It installs strace, then runs `tests/speed_run.sh --require-count` with the PR's base as tree a and the PR's merge commit as tree b.
It runs as four `speed-shard` jobs, each timing every fourth command of `tests/speed_list.txt` through `tests/speed_run.sh`'s `SHARD=i/N`, and a final job named `speed` that fails when any shard did.
So a run by hand, which times every command, finishes well inside each shard's 45-minute limit.
The merge commit is the head merged into the base, which GitHub checks out, so the run measures only the PR's own change.
Tree a is where the merge commit meets the base branch, since the event's `base.sha` stays where the branch was when the PR opened.
Each shard's log has one row for each of its commands, with each tree's median wall time and process starts.
It fails a command the merge commit runs slower than the base by more than 20% and at least 100 ms, and a run where strace cannot count.
It also fails a command whose merge-commit run starts more processes than the base's by more than 15% and at least 50 (MORE-STARTS), which catches a reader that starts one process per story on `tests/diff_fixtures_large_board.sh`'s 150-story board, where the wall-time margin misses it.
A self-check step in the first shard then times a copy of the merge commit with one extra exec (`/usr/bin/true` after `bin/swarm.sh`'s shebang) on the `usage` command.
It fails unless the copy counts exactly one more process start than the merge commit.
A run by hand (`workflow_dispatch`) takes a `base` ref, such as a tag, to time the dispatched ref against.
It is not a required check, but `swarm.sh merge` waits for it like every other pull_request workflow, and a red run holds the merge.
A port epic adds each command it ports to `tests/speed_list.txt`, one fixture name to a line.
Each name needs a fixture `fx_<name>` in a `tests/diff_fixtures_<area>.sh` file, or the run is red.

`tests/diff_run.sh` is the differential run: it runs each fixture against two trees and compares what the two runs did.
A fixture is an `fx_<name>` function in a `tests/diff_fixtures_<area>.sh` file, and the run loads every such file.
The `diff-run` job (`.github/workflows/diff-run.yml`) runs `tests/diff_run.sh --base <base> <head>` on each PR, and runs the merge fixtures ten times, head against head.
On a PR, `<base>` is where GitHub's merge commit meets the base branch, as for `speed`, so a change main gained after the PR opened does not count as the PR's.
`--base` applies only the allow-list entry of the head's own story, `scripts/allow/stage-<n>/<slug>.md` for branch `story/<slug>`.
A stacked PR's run also applies the entry of each parent up its `depends_on` and `stacked_on` chain whose PR has not merged and whose branch head the PR's checkout contains.
So a port PR passes only with no difference, and a PR that changes output on purpose adds its story's entry in the same PR, naming each difference by its exact lines.
`scripts/allow/README.md` gives the entry format, and `--draft` prints the hunks to start from.
The `diff-run` check runs in shards: `tests/diff_run.sh` takes `SHARD=i/N`, and the workflow runs the `--base` run as four shard jobs, the ten-run step in its own job, and a final job named `diff-run` that fails when any of them did.
The job has no push trigger, so main's CI after a merge does not wait for it.
A stage's exit runs the workflow by hand; with `stage` and `from` left empty it reads both from `scripts/stage-from.txt` (`<n> <tag>`, the tag stable is on), and a typed value wins.
Its `tests/diff_run.sh --stage <n>` compares that tag with the new tree.
It skips each entry whose file or PR the tag already holds, as the tag has that change too, and names them on its `skipped (in tree a):` line.
Its `--moved` passes a read call moved from a background step onto the foreground, and is for stage and tag runs only: `--base` and `--only` refuse it, and `tests/diff_allow_test.sh`'s cases hold it.
On a PR, the ten-run job also runs the fixtures the PR added or edited against the tag `scripts/stage-from.txt` names, through `scripts/tag-run-pr.sh` and `scripts/tag-run.sh`.
It reads that file, `stage-from.sh` and `tag-run.sh` from the PR's base when the base has them, so a PR is never judged by a tag or a pick it changed.
A difference there that a merged story's change made is covered by hunks in that story's entry, never the PR's own (`scripts/allow/README.md` § On each PR).
A dispatch with `since` set to a tag runs the fixtures added or edited since that tag against the `from` tag, in place of the stage run.

Development rules for anyone, agent or person, working in this repository:

- Run tests only through `make test` or `scripts/select-tests.sh --run`, never a test file by hand.
- A new registry that many stories will add to is a folder of one file per entry, read in a fixed order, never one shared line or table.
  Two PRs that each extend one line conflict, and two stories that name it in `touches` clash and wait for each other.
  The settings are one: a new setting is a file `bin/settings/<NNN>-<key>`, and [settings.go](bin/settings/settings.go) there gives its form.
- While the port to Go runs, new commands and new logic land in Go, not in more bash or Python.
  A new command is a binary entry (its own file under `cmd/swarm/`), with its rules in a rules package under `internal/`.
  New logic in an area the port already has in Go goes in that Go package.
  A fix to bash or Python not yet ported goes into the PR that ports that code.
  That PR gives the fix its own test and a stage allow entry that names each line the fix changes.
  The rule is in [the v0.48 HLD](board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md).
  One exception: a bug that breaks the swarm's own loop gets a small fix in place, and its PR names the port story that picks it up.
  A second exception: a one-sentence change to an agent's brief may land in place.
- Go layers: a rules package (every package but `cmd/` and those under it, `internal/iface`, `internal/clock` and the four adapters under `internal/adapter/`) starts no process, touches no file, uses no network and imports no adapter.
  Only `internal/clock` reads the time.
  Wiring imports no `os/exec` either, except `cmd/swarm/bridge.go`, which runs another command through `bin/swarm.sh`.
  `bridge.go` also starts the binary's own detached form (`_report-read --fill`) in a process group of its own, so a report read cut at `next`'s deadline still lands in the cache.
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
  `signals.go` also ignores SIGQUIT for `_clean-env` when it started with SIGINT ignored, as a bash `&` job ignores both, so the herdr it starts holds both ignored as bash's did.
  `status` ignores it too, so a reader that stops early leaves the report to run to its end and remove its files.
  `signals.go` also ignores SIGQUIT for `_next-pane` when it starts with SIGINT ignored, as bash starts each `&` job, so a herdr it starts from a background job ignores both, as under bash.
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
  `status` (`cmd/swarm/status_cmd.go`) runs it, and a signal to `swarm.sh` reaches it, as the binary runs in `swarm.sh`'s own process; `tests/report_deadline_test.sh`'s TERM checks hold both.
  `signals.go` also holds the same catch for the `wait` entry (`signalsWaitCatch`, `cmd/swarm/wait.go`), which leaves a signal the wait started with ignored ignored, so a TERM, HUP or INT kills its herdr wait in flight; `tests/wait_signals_test.sh` holds it.
  `signals.go` also catches USR1, TERM, INT and HUP for wait --lead's loop (`leadSignals`), sending each on a channel as `internal/leadwait` names it, and leaves INT or HUP ignored when the run started with it ignored, as bash's trap could not set it.
  Its `leadQuiet` ignores all four once the run has said why it ends, as bash's `lead_exit` did with its empty trap.
  `signals.go` also gives `bridge.go`'s detached start (`bridgeStart`) a session of its own (`signalsSessionAttr`), as `setsid` does, so a fix-main or review-agent run, or the tell that resumes an agent, outlives the wait --lead that started it; the store opens the file that gets its output.
  `bridge.go`'s `bridgeOrphan` starts the waiter that closes a finished pane, in a session apart from the command's too, through an `sh` that exits at once.
  So the waiter is no child of that command, and the TERM that ends an interrupted merge and every process under it never reaches the waiter; `TestReconcileArmsCloseIdleStartDetaches` in `cmd/swarm/reconcile_arms_test.go` holds it.
  `bridgeStart` also starts the check a tell leaves for a note or a queued tell, in a session of its own from the project's root, so the check outlives the tell's pane and a worktree a merge removes; `TestTellStartsItsChecksApart` in `cmd/swarm/tell_test.go` holds it.
  `signals.go` also holds upgrade's stops and its worker's start: `upgradeSignals` sends every TERM, INT and HUP on a channel, but leaves one the run started with ignored ignored, and the detached worker (`cmd/swarm/upgrade_start.go`) starts under `workerStartSignals`, with INT at its default.
  `signals.go` also holds `frameStop`, which `mainLogged` (`cmd/swarm/main.go`) runs each logged command under.
  On a TERM, HUP or INT it writes the command's `interrupted` line, ends the command with every process under it and exits 128+N.
  An entry that armed its own stop gets each signal instead and ends itself; `tests/events_test.sh` holds both.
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
  So does a start of a shell that runs a `-c` script, and of a wrapper such as `env`, `nohup`, `time`, `command`, `exec`, `nice` or `xargs`.
  The program must be a string literal or a module constant, or the deadline check fails the start; a line that ends `// no-timeout: <reason>` passes, and one with no reason fails.
  The pattern of a regexp compile or match, or of a `path.Match`, `filepath.Match` or glob, is string literals, constants and `regexp.QuoteMeta` calls; a variable in one fails the variable-pattern check unless the line ends `// loose-match: ok <reason>`.
  `internal/layers` holds the checks, and `go test -v ./internal/layers/` prints what each covers.
- A PR that adds a `SWARM_` name, a lock take site, an inline Python site or a test that reaches inside the code adds its row under `docs/port/`; [docs/port/README.md](docs/port/README.md) says which list holds what.
- In a test or a helper under `tests/`, never pipe into `grep -q`: under `pipefail` the pipeline
  returns 141 once grep's input passes 64 KB, since grep exits at its first match and the writer
  gets SIGPIPE.
  Write `grep -q <pattern> <<< "$(...)"`, or drop the `-q` and send grep's output to `/dev/null`.
  `make check` fails such a line; one that only quotes the pipe (a doc's text) says
  `# grep-q-pipe: ok, <why>` on its line or its heredoc's `<<` line.
- In bin/ and tests/ shell, write no `'` in a comment inside a single-quoted program (`perl -e '...'`, `awk '...'`, `bash -c '...'`) or a multi-line `$( )` or `<( )`.
  In the program it ends the quote, and the shell reads the rest of the program as words; in a `"$( )"` or `<( )` macOS's bash 3.2 reads it as a quote and fails, while `bash -n` and shellcheck pass.
  `make check` fails such a line; one that must keep it says `# quote-in-comment: ok, <why>` at its end.
  A quoted heredoc's body is read as shell too, as a stub's is; a heredoc that is data (a fixture, an awk or Python program) says it on its `<<` line.
- Unset `SWARM_PROJECT` for any test-like command run outside `make test` (a `swarm.sh` call by
  hand, a hook): a builder's shell exports it, and the call then reaches the real repo.
  `make test` already unsets it.
- Never run `flow`, `outcomes`, `retro` or `dataset` against the real repo in a loop, in parallel or
  over days, even when a story's Done when names a multi-day window. Run it once, after
  `gh api rate_limit`, and say so in the PR: `flow` and `outcomes` with `--since <today>`, `retro` and
  `dataset` as they are (`dataset` takes no `--since`; `retro` takes a tag). After a test run, check that no
  `swarm.sh flow --since` from your worktree is left. Kill by PID only what names your worktree or
  a test temp dir.
  `optimise` reads gh as these do: run it once against the real repo, after `gh api rate_limit`.
  `flow`, `outcomes`, `dataset`, `optimise` and `retro` each read GitHub's two budgets first, and refuse to run while either is under half its limit or `gh api rate_limit` cannot be read; `cmd/swarm/report_budget_test.go` holds it.
- A stress or load run uses at most 4 CPUs in all, with `make test` at `JOBS=4` or fewer, and you
  tear every load process and container down when the check ends.
- Prove a mutation without git. Before the PR opens, copy the file aside, break the original, then
  copy it back. After the PR opens, prove it on a copy of the worktree without `.git`, never in
  place: a broken file in the worktree leaves it dirty, and the review agent refuses to start. Make
  the copy in a new directory outside the worktree, as a copy inside it leaves the worktree dirty
  too. Use the copy before the PR opens too when you have more than two proofs, or one on a SLOW
  test file.
  In the copy, break the fix, run `make test TESTS=<file> JOBS=1 TEST_RUNS_LOG=`, keep the FAIL
  lines and delete the copy.
  make test in the copy builds the copy's own Go, so a fix in Go is tested there too.
  So does any other `swarm.sh` call in the copy, which rebuilds a `./swarm` older than the copy's Go and never downloads a release binary.
  If the copy's Go does not build, the run fails before any test file starts.
  Say in the PR that you used the worktree copy. Push what is ready, and
  put further points in the PR body rather than in more pushes. Never use `git checkout` or
  `git restore` on uncommitted work.

The machine-wide cap on `make test` is the file `~/.swarm/test-cap`, read by `scripts/test.sh`, and by `swarm.sh optimise` to suggest a value.
A run that takes a slot logs how long it waited in `.swarm/test-waits.tsv`, beside `test-runs.tsv`.
A whole number N lets at most N runs go at once on the machine, whatever their project. A run waits
for a free slot under `~/.swarm/test-slots/`. The wait has no time limit: a holder that is stopped (Ctrl-Z) or hung keeps its slot until it ends or you `rm -r` the slot directory the waiting message names. A missing file, an empty file or 0 means no cap, and
nothing is made under `~/.swarm`. A `make test` that a test starts inside another run is nested: it
skips the cap and takes no slot. It is no `swarm.sh` setting, so it has no file in `bin/settings/`.
Under a cap, a run of this repo's `make test` also waits while the load per core is over `max_load` in the checkout's `.claude/swarm/config`: it checks the load before each try for a slot, prints the load and `max_load` each time either changes, and leaves the seconds the load held it out of `test-waits.tsv`.

Every `tests/*_test.sh` sources `tests/test_helpers.sh` as its first command after `set -euo pipefail`. It
drops the pane's `SWARM_*` settings and `HERDR_SOCKET_PATH`, which name the lead's real project and herdr.
It points git at `/dev/null` for its global config and no system config, and `GNUPGHOME` and `SSH_AUTH_SOCK` at paths that do not exist, so no fixture commit or tag signs with the user's key.
It sets `SWARMDEV_REPORT_BUDGET=off`, so no test's `flow`, `outcomes`, `dataset`, `optimise` or `retro` reads the budget from its gh stub; no agent gets that variable, and `tests/env_allowlist_test.sh` holds it.
It sets `SWARM_WORKFLOW_CACHE` empty, so no test's ci_gate reads the workflow-file cache; a test of the cache unsets it, and `cmd/swarm`'s `TestMain` sets it empty too.
It sets `SWARM_SHARED_CACHE` empty, so no test makes the machine-wide poll cache under the real `$HOME`; `cmd/swarm`'s `TestMain` sets it empty too.
`make test` runs each file from its own `TMPDIR`, where a `swarm.sh` call a test leaves unpinned (no `cd`
into a project of its own, no `SWARM_PROJECT` on the call) stops at "not in a swarm project", and with
`SWARM_PROJECT` naming a stand-in project, failing a file whose `swarm.sh` reaches it. Both name the
checkout the tests run from (its main checkout, from a worktree) in `SWARM_FORBID_PROJECT`, and `swarm.sh`
refuses to act on that project, named directly or through a worktree of it, so such a `swarm.sh` call stops
before it writes. The hooks' own event lines (`hooks/merge-guard.sh` through the binary's `_guard`, and `hooks/lead-stop.sh` through
its `_lead-stop`) are not `swarm.sh` calls, so each entry checks `SWARM_FORBID_PROJECT` itself and writes no line to that project. `tests/live_logs_test.sh` checks the source line in every file and the runner's check, that
`events_test.sh`, whose fixtures once reached the real logs, leaves a copy of the checkout's `findings.tsv`,
`events.tsv` and `.swarm/lead/pid` as they were under `make test`, that a test naming the copy, or a
worktree of it, is refused and writes nothing there, and that both hooks, run from a worktree of the copy,
leave its `events.tsv` as it was.

A test that starts a background process calls `stop_test_group` from `tests/test_helpers.sh` in its EXIT trap, before it removes its temp root.
`make test` starts each file as the leader of its own process group.
A background job stays in that group with everything it starts, even after it is re-parented to init.
`stop_test_group` kills every other process in the group, so nothing the test leaves behind keeps writing into its root.
It spares a process whose parent is the test's parent, such as the `tail` in `bash tests/x.sh | tail`.
When the file does not lead its group, such as a file run by hand from a shell without job control, `stop_test_group` stops nothing.
A group the test makes itself with `in_new_group` is stopped by `stop_group`, or by `stop_groups` in the trap.
`tests/test_helpers_test.sh` checks it.

Three tests too long for their time cap on a loaded machine run in parts: `tests/diff_run_test.sh`, `tests/nopy_test.sh` and `tests/review_agent_test.sh`.
`tests/<name>_test.sh` is part 1 and says in `PARTS` how many there are; `tests/<name>_part<k>_test.sh` sets `TEST_PART` and sources it.
`scripts/test-map.tsv` names `tests/<name>_test.sh` alone, and `scripts/select-tests.sh` adds its parts.
To run the whole test by hand, name them all: `make test TESTS="tests/nopy_test.sh tests/nopy_part*_test.sh"`.
`tests/test_shard_test.sh` fails when a part has no file, or when the parts of `diff_run_test.sh` or `nopy_test.sh` do not run each fixture once.

In a test, never replace a variable's text in a whole brief with `${brief//"${x}"/}`: macOS's bash 3.2 takes minutes on one of 60 KB.
Pipe the brief through `perl -pe`, or replace a line at a time.

`tests/nopy_list.txt` lists the differential run's fixtures whose command must not start a program: one line per fixture, its name and then each program.
`tests/nopy_test.sh` and its parts run each listed fixture through `tests/diff_run.sh` with those programs replaced on PATH by a stub that logs its call and exits 1.
It fails when the command starts one of them, even when the command swallows the failure.
The fixture's build and the gh and herdr stubs keep the real programs.
A program started by its absolute path is out of its reach.
Every line names python3, awk, sed, perl and curl, the programs the port removes, and may name others after them.
A story that ports a command adds a fixture's line once its command starts none of the five.
Every command `swarm.sh _commands` prints with no leading `_`, every command line in `hooks/hooks.json` and `bin/gh-shim/gh` needs a line that ends in the word `covers`.
That line's fixture runs it and sets `FX_EXPECT`, a line only its body prints.
`tests/nopy_test.sh` runs the `covers` lines and fails, naming each command, hook line or shim that no passing one runs; its header says how it reads what a fixture runs.
So a story that adds a command adds its `covers` line in the same PR.

Before the PR opens, run the humanizer skill (`humanizer:humanizer`) over the prose it changes for people to
read: README.md, docs/, epics, the text in commands/ that the user sees, and the PR description. Say
in the PR that you did. Story files and briefs are written for agents and need no pass.

Secrets are stopped at three layers: the pre-commit hook, the CI gitleaks job over the full
history (required on `main`), and GitHub push protection. Keep template links as markdown links,
never `[[wikilinks]]`.

`bin/swarm.sh`, `bin/binary.sh`, the hooks and `bin/gh-shim/gh` must run on macOS's bash 3.2: no `mapfile`, no associative arrays. Pin every GitHub
Action to a commit SHA, with `persist-credentials: false` and read-only permissions; zizmor fails
the PR otherwise. CI (shellcheck, test, plugin-validate, gitleaks, zizmor) is required on `main`; `test` passes when its 14 `test-shard` jobs do (`SHARD=i/N` runs one locally).
The `shellcheck` job checks only the changed shell files on a PR, and every shell file in the merge queue and on a push to `main`.
`go-checks` (`.github/workflows/go.yml`) is required on `main` too: it runs gofmt, go vet, go test and the Go layer checks.
`build-check` (`.github/workflows/build-check.yml`) is required on `main` too: on a PR that changes `.claude-plugin/plugin.json` it builds the eight binaries and checks them against `scripts/build.sh --list`, and on every other PR it skips those steps and passes.
`macos-tests` (`.github/workflows/macos.yml`) runs `go test ./...` and a small subset of the bash tests on macOS arm64, under macOS's bash 3.2.
The merge queue's run skips each test named `TestBashCompare` (a package's Go against the bash it replaced) to stay under 3 minutes, and the run on `main` keeps them.
Nothing is cached: a warm Go build cache did not shorten the run.
It runs on the merge queue and on `main`, not on a PR push: on a PR it is a quick Linux job that passes, and the queue holds the PR until the macOS run passes on its merge group.
It is required on `main` too.
Marking a PR ready for review starts no workflow: no `pull_request` trigger lists `ready_for_review`, since a draft already runs every job on its head, and `tests/workflow_triggers_test.sh` fails, naming the file, on a workflow that lists it.
A push to a PR cancels the runs of its older head: each workflow that runs on `pull_request` has a `concurrency` group keyed by the workflow and the PR number.
On any other event the group is the run's own id, so a merge queue or `main` run is never cancelled by it and never waits on another.
`tests/workflow_triggers_test.sh` fails, naming the file, on a `pull_request` workflow without that block, or with a job that has `if: always()`.
Such a job still starts on a cancelled run, and the new head's run waits until it has had a runner.
Before a minor release that no done retro file covers, `swarm.sh next` prints `retro v<x.y.z>`, and the lead goes
through the retro with the user first.
When `swarm.sh next` prints `release` (`main` has changes since the last `v<version>` tag and, for a numeric `x.y.z` tag, every one is a fix: a patch), the lead cuts a
release through `/swarm-dev:swarm`'s release arm and `swarm.sh merge --release`: a PR that bumps `version` in
`.claude-plugin/plugin.json` and nothing else. `claude plugin update` fetches nothing while the version is
unchanged. No story PR bumps it, and a story PR without a bump is not a review finding. Merging a version
bump to `main` publishes the release and its `v<version>` tag (`.github/workflows/release.yml`).
The workflow attaches the eight binaries (`swarm` and `ghshim`, each for four platforms) and `SHA256SUMS`, then moves `prerelease`.
It never moves `stable`; the lead does that when the stage ends.
A merge without a bump publishes nothing. Before a release, bring AGENTS.md, README.md, docs/ and commands/ in
line with everything merged since the last tag. `merge --release` refuses the bump while `bin/`,
`commands/` or `hooks/` changed since that tag and README.md, AGENTS.md and `docs/` did not, unless
the release PR body has a `Docs: none — <reason>` line.
In swarm-dev's own repo, that check also counts `cmd/`, `internal/` and `go.mod` as code.
It also refuses a minor bump with no done `<board>/retros/v<new>.md` on `main` covering it, and a patch bump while a change since origin's tag is not from a `fix: true` story or a fix-main build, under either merge setting ([§ The retro gate](docs/reference-merging.md#the-retro-gate)).
In swarm-dev's own repo, that patch check also passes a change only under `tests/`, and a `port: true` story whose `touches` list every `tests/` file it changes.
In any repo, that patch check also passes a Dependabot or Renovate PR that changes only dependency pins.
