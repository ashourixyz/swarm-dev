---
story: patch-hold
kind: stage
---

# config lists patch_batch

The story adds the `patch_batch` setting, which next's patch rule reads for how many fixes since the tag name a patch on their own.
`swarm.sh config` prints every setting in its files' order, so it now prints `patch_batch` at its default, after `watch_poll`.
`config --table` gets the setting's row at the same place, and the unknown-key error lists the new key.
The fixture is `config_show`.

The story also adds `group:` to the epic format and `loop:` to the story format in `templates/docs/`.
init copies those READMEs into each new project's board, so the three init fixtures write the new lines.
The six init fixtures in `tests/diff_fixtures_init.sh`, which a later PR adds, write them in each board they make, so each gets the same two hunks.
So does `init_body`, which the PR that runs init in Go adds.

## config_show stdout

```diff
 stall_minutes = 45    (<root>/rel/.claude/swarm/config:4)
 queue_minutes = 30    (default)
 question_minutes = 60    (default)
 sonnet_share = 0    (default)
 min_model = sonnet    (default)
 risky_effort = xhigh    (default)
 escalate_after = 2    (default)
 escalate_ladder =     (default)
 step_up_findings = 3    (default)
 top_rung_rounds = 2    (default)
 builder_subagent_model =     (default)
 goal = off    (default)
 codex = on    (default)
 builder_codex = on    (default)
 codex_minutes = 10    (default)
 codex_web = live    (default)
 fallback_reviewer =     (default)
 bot_logins =     (default)
 lead = off    (default)
 merge_admin = off    (default)
 merge_protected = off    (default)
 merge_costs = off    (default)
 review_verify = ci    (default)
 demote_kinds =     (default)
 lead_epics = off    (default)
 lead_stop = on    (default)
 commit_trailers =     (default)
 agent_env =     (default)
 usage_warn_percent =     (default)
 plan_parallel = 3    (default)
 max_load = off    (default)
 stack_on_clash = off    (default)
 tidy_minutes = 30    (default)
 wake_action_floor = off    (default)
 watch_poll = 60    (default)
+patch_batch = 1    (default)
```

```diff
 == rel: config --table
 | Key | Default | What it does |
 |---|---|---|
 | `board_dir` | `docs` | where the board is, relative to the project unless absolute; a `"` or `\` in it is refused, since init writes it into quoted strings |
 | `repos_dir` | the project's parent | where a story's `repo: <name>` is found |
 | `base_branches` | origin's default branch | branches to try, in order, as the base: `dev main` means `dev` where origin has it, else `main`. A repo that has none of them stops the command |
 | `sign_commits` | `false` | `true`: every builder's and conductor's brief tells it to sign each commit and merge with `-S`, and to stop if it cannot; `swarm.sh board-pr`'s commit and a stacked start's merge pass `-S` too |
 | `merge` | `human` | `human`: a green, reviewed PR waits for you. The lead merges one only when the agreed HLD over it grants `merge`, and never a `costs: money` one; under that grant a story's review agent may also merge that story's PR. `agent`: each story's review agent merges that story's PR, except a story with `costs: money` or a story PR that changes `.claude/`, `.github/`, `hooks/` or a root makefile, which `swarm.sh merge` holds for you (reference-merging.md § Merging); the conductor merges no story PR |
 | `stall_minutes` | `30` | a working builder with no sign of life this long is `stalled?`, and `wait --stall` flags it; `wait` also returns `stuck` on a busy agent whose pane has not changed this long while it runs no background task launched less than 3 times this long ago (a background `swarm.sh` wait, watch, wait-pr or merge counts at any age). A running test suite, or for up to 3 times this long a background task its session waits on while its process still runs, keeps it from being stalled or stuck (reference-models.md § Settings, reference-building.md § Building) |
 | `queue_minutes` | `30` | a story PR green and mergeable this long with no review agent on its head is `queued:` in `watch` and `next` (reference-building.md § Building); one reviewed and left unmerged this long is `unmerged:` in `wait --lead` |
 | `question_minutes` | `60` | an agent `wait --lead` finds on the same prompt this long gets its `prompt:` line again, naming its wait, once each period: `prompt: <agent> (prompt) waiting <N> min, exit: <exit>`. `swarm.sh status` lists it under Waiting on you (reference-lead.md § The lead) |
 | `sonnet_share` | `0` | `N`: one in N `kind: code` stories marked `easy: true` and without `risk: high` is built on Sonnet, to compare it with Opus. `0` is off (reference-models.md § Model and effort) |
 | `min_model` | `sonnet` | `haiku`, `sonnet`, `opus` or `fable`: the lowest model any Claude role runs on. `swarm.sh policy` raises a role below it to it, keeping its effort, and `escalate_ladder` skips the rungs below it. `haiku` keeps chores on Haiku (reference-models.md § Settings) |
 | `risky_effort` | `xhigh` | the effort a `kind: code` story marked `risk: high` is built at, on Opus: `xhigh`, or `high` to trial it (reference-models.md § Settings) |
 | `escalate_after` | `2` | `N`: a story whose `attempts:` has reached N is built on Fable. `0` is off (reference-models.md § Model and effort) |
 | `escalate_ladder` | empty | models from low to high, each once, such as `sonnet,opus,fable`: swarm.sh steps a struggling build up to the next one in the same worktree. Empty is off (reference-models.md § The escalation ladder) |
 | `step_up_findings` | `3` | `N`: with `escalate_ladder` set, a build's Nth round of review findings steps it up instead of being sent (reference-models.md § Settings) |
 | `top_rung_rounds` | `2` | `N`: with `escalate_ladder` set, the Nth round of review findings on its top rung holds the story for the lead instead; at least `2` (reference-models.md § Settings) |
 | `builder_subagent_model` | empty | a model such as `haiku` that builders' subagents run on. Empty leaves Claude Code's choice (reference-models.md § Settings) |
 | `goal` | `off` | `N`: each builder gets a `/goal` condition and N more turns to meet it. Needs Claude Code 2.1.269 or later (reference-building.md § Building) |
 | `codex` | `on` | `off`: for a project whose PRs already have a review bot. Builders run no codex review, and each story PR's review agent triages the bot's comments in codex's place, waiting up to `codex_minutes` for its review. `swarm.sh codex-review` runs no codex for any caller, so the planning passes get no codex review either (reference-building.md § Building) |
 | `builder_codex` | `on` | `off`: for a project whose PRs already have a review bot, but whose plans should still get codex. Builders run no codex review, and each story PR's review agent triages the bot's comments, as under `codex = off`. The planning passes still run `swarm.sh codex-review`, which still runs codex. `codex = off` turns both off (reference-building.md § Building) |
 | `codex_minutes` | `10` | `swarm.sh codex-review` stops codex after this many minutes. A retry after a rate limit counts inside it (reference-building.md § Building) |
 | `codex_web` | `live` | `off`: a codex agent started in a pane (a planning pass's reviewer) gets no web search. `live` lets it search, except where codex's own `model_provider` is Bedrock, which cannot: there the start turns search off and says so. `swarm.sh codex-review` never searches, whatever this says (reference-models.md § Settings) |
 | `fallback_reviewer` | empty | a model such as `sonnet` that reviews in codex's place when codex hits its usage or rate limit, cannot reach its provider or times out. Empty skips the review (reference-building.md § Building) |
 | `bot_logins` | empty | logins, separated by commas, that count as a review bot beside GitHub's bot accounts: a review pass, and wait --lead's merge: and unmerged: lines, wait while a thread one opened on the PR is unresolved (reference-building.md § Review bots' threads) |
 | `lead` | `off` | read by nothing since the terminal dashboard was deleted; a config that sets it still loads (reference-models.md § Settings) |
 | `merge_admin` | `off` | `on`: `swarm.sh merge` passes `--admin` to `gh pr merge`, for a repo whose ruleset requires an approving review, but only once its own checks pass and the base has no other rule `--admin` would skip (reference-models.md § Settings) |
 | `merge_protected` | `off` | `on`: under `merge = agent` or an HLD merge grant, `swarm.sh merge` merges a story PR on a protected path unheld, and says so. `code`: only on swarm-dev's protected Go packages. Other holds stay (reference-merging.md § Merging) |
 | `merge_costs` | `off` | `on`: under `merge = agent`, `swarm.sh merge` merges a PR whose story, or a story it stacks on, has `costs: money`, and a board PR that changes a `costs:` line, instead of holding them for you. It says so when it does. Every other hold and gate stays (reference-merging.md § Merging) |
 | `review_verify` | `ci` | `full`: a review agent's first round may run the project's tests for the changed files and check the builder's mutation proofs; later rounds trust CI. `ci`: every round trusts CI (reference-models.md § Settings) |
 | `demote_kinds` | empty | finding kinds, comma-separated, such as `duplicate-code,efficiency`: on round 1, a review agent sends the builder a finding of one of them only when it is a regression the PR introduces or a line now false about the code, and declines the rest as `deferred`. Empty: off (reference-models.md § Settings) |
 | `lead_epics` | `off` | `on`: the lead may set an epic `active` on its own. `off`: an epic that is not `active` yet (new, draft, `later`, `split`, `review` or `done`) goes `active` only with your agreement (`agreed:`), a `parent:`, or an HLD that grants `epics` (`swarm.sh grants`; reference-models.md § Settings), and `swarm.sh board-pr` refuses a board PR that sets one `active` with none of them |
 | `lead_stop` | `on` | `off`: the lead's Stop hook lets every turn end at once, and reads no step. It suits a lead that waits on `wait --lead`, whose drive does the steps a `/loop` did. `on`: the hook blocks a turn's end while `next`'s step has not started, and reuses a step it read in the last minute (reference-lead.md § The lead) |
 | `commit_trailers` | empty | trailers such as `Co-Authored-By: Name <email>`, `;` between several, that every builder's brief tells it to end each commit with (reference-models.md § Settings) |
 | `agent_env` | empty | variable names, separated by spaces, that every agent of every role gets with your session's values, such as a provider's key and endpoint (reference-models.md § Settings) |
 | `usage_warn_percent` | empty | a whole number from 1 to 100: `wait --lead` prints one `usage:` line the first time a usage week's estimate reaches it. It is only an estimate, from the session logs, and it counts Fable low until you give it a `/usage` reading; `/usage` is the only truth. A warning, never a gate. Empty is off (reference-models.md § Settings) |
 | `plan_parallel` | `3` | a whole number from 1: how many epics the lead plans at once. Each plan runs up to about 9 agents, so a higher number costs more load and tokens (reference-planning.md § Scoping an epic) |
 | `max_load` | `off` | a positive number such as 1.5, a load average per core: while the load per core, recent starts included, is over it, `swarm.sh story --strict` refuses a new build, naming both, and a conductor holds the story until the load drops. Builds already running go on. `off` checks nothing. Under a cap in `~/.swarm/test-cap`, a run of swarm-dev's own `make test` waits for the load too (reference-models.md § Settings) |
 | `stack_on_clash` | `off` | `on`: a ready story whose only reason to wait is a clash with one open PR starts stacked on that PR's branch, as a stacked `depends_on` build does, and its PR says `Merge after` that PR. A clash with two or more open PRs, or with a build that has no PR yet, still waits. `off`: every clash waits (reference-building.md § Building, **Stacking on a clash.**) |
 | `tidy_minutes` | `30` | a whole number of minutes from 1: how often the lead's drive is to run the safe part of `swarm.sh tidy`, and the interval `swarm.sh optimise` checks the last tidy against. The drive and `swarm.sh optimise` read it (reference-models.md § Settings) |
 | `wake_action_floor` | `off` | a whole number from 1 to 100: a conductor's `watch` line whose reason led to action in under that percent of its wakes over the last 7 days waits until the repo's median CI time has passed since the PR last changed, and returns at once on any other line. Only a `no-checks` line can wait; a line that needs action never does. `flow`'s `conductor_wakes` section shows the shares (reference-models.md § Settings) |
 | `watch_poll` | `60` | a whole number of seconds from 1: how long `swarm.sh watch` waits between polls. Each poll costs GitHub one GraphQL read of each watched repo's open PRs, so a larger number lets a board with many conductors stay inside GitHub's hourly limit, at the price of seeing a change that much later (reference-models.md § Settings) |
+| `patch_batch` | `1` | a whole number from 1: how many fixes since the tag, none of them `loop: true`, name a patch on their own. With 1, each fix names a patch at once. A `loop: true` fix names it at once whatever the number, and a port of a `group:` waits for that group's last epic (reference-merging.md § Releases) |
```

```diff
 == rel: config nokey
-swarm: unknown key 'nokey' (known: project board_dir repos_dir base_branches sign_commits merge stall_minutes queue_minutes question_minutes sonnet_share min_model risky_effort escalate_after escalate_ladder step_up_findings top_rung_rounds builder_subagent_model goal codex builder_codex codex_minutes codex_web fallback_reviewer bot_logins lead merge_admin merge_protected merge_costs review_verify demote_kinds lead_epics lead_stop commit_trailers agent_env usage_warn_percent plan_parallel max_load stack_on_clash tidy_minutes wake_action_floor watch_poll)
+swarm: unknown key 'nokey' (known: project board_dir repos_dir base_branches sign_commits merge stall_minutes queue_minutes question_minutes sonnet_share min_model risky_effort escalate_after escalate_ladder step_up_findings top_rung_rounds builder_subagent_model goal codex builder_codex codex_minutes codex_web fallback_reviewer bot_logins lead merge_admin merge_protected merge_costs review_verify demote_kinds lead_epics lead_stop commit_trailers agent_env usage_warn_percent plan_parallel max_load stack_on_clash tidy_minutes wake_action_floor watch_poll patch_batch)
```

```diff
 stall_minutes = 30    (default)
 queue_minutes = 30    (default)
 question_minutes = 60    (default)
 sonnet_share = 0    (default)
 min_model = sonnet    (default)
 risky_effort = xhigh    (default)
 escalate_after = 2    (default)
 escalate_ladder =     (default)
 step_up_findings = 3    (default)
 top_rung_rounds = 2    (default)
 builder_subagent_model =     (default)
 goal = off    (default)
 codex = on    (default)
 builder_codex = on    (default)
 codex_minutes = 10    (default)
 codex_web = live    (default)
 fallback_reviewer =     (default)
 bot_logins =     (default)
 lead = off    (default)
 merge_admin = off    (default)
 merge_protected = off    (default)
 merge_costs = off    (default)
 review_verify = ci    (default)
 demote_kinds =     (default)
 lead_epics = off    (default)
 lead_stop = on    (default)
 commit_trailers =     (default)
 agent_env =     (default)
 usage_warn_percent =     (default)
 plan_parallel = 3    (default)
 max_load = off    (default)
 stack_on_clash = off    (default)
 tidy_minutes = 30    (default)
 wake_action_floor = off    (default)
 watch_poll = 60    (default)
+patch_batch = 1    (default)
```

```diff
 == unset: config --table
 | Key | Default | What it does |
 |---|---|---|
 | `board_dir` | `docs` | where the board is, relative to the project unless absolute; a `"` or `\` in it is refused, since init writes it into quoted strings |
 | `repos_dir` | the project's parent | where a story's `repo: <name>` is found |
 | `base_branches` | origin's default branch | branches to try, in order, as the base: `dev main` means `dev` where origin has it, else `main`. A repo that has none of them stops the command |
 | `sign_commits` | `false` | `true`: every builder's and conductor's brief tells it to sign each commit and merge with `-S`, and to stop if it cannot; `swarm.sh board-pr`'s commit and a stacked start's merge pass `-S` too |
 | `merge` | `human` | `human`: a green, reviewed PR waits for you. The lead merges one only when the agreed HLD over it grants `merge`, and never a `costs: money` one; under that grant a story's review agent may also merge that story's PR. `agent`: each story's review agent merges that story's PR, except a story with `costs: money` or a story PR that changes `.claude/`, `.github/`, `hooks/` or a root makefile, which `swarm.sh merge` holds for you (reference-merging.md § Merging); the conductor merges no story PR |
 | `stall_minutes` | `30` | a working builder with no sign of life this long is `stalled?`, and `wait --stall` flags it; `wait` also returns `stuck` on a busy agent whose pane has not changed this long while it runs no background task launched less than 3 times this long ago (a background `swarm.sh` wait, watch, wait-pr or merge counts at any age). A running test suite, or for up to 3 times this long a background task its session waits on while its process still runs, keeps it from being stalled or stuck (reference-models.md § Settings, reference-building.md § Building) |
 | `queue_minutes` | `30` | a story PR green and mergeable this long with no review agent on its head is `queued:` in `watch` and `next` (reference-building.md § Building); one reviewed and left unmerged this long is `unmerged:` in `wait --lead` |
 | `question_minutes` | `60` | an agent `wait --lead` finds on the same prompt this long gets its `prompt:` line again, naming its wait, once each period: `prompt: <agent> (prompt) waiting <N> min, exit: <exit>`. `swarm.sh status` lists it under Waiting on you (reference-lead.md § The lead) |
 | `sonnet_share` | `0` | `N`: one in N `kind: code` stories marked `easy: true` and without `risk: high` is built on Sonnet, to compare it with Opus. `0` is off (reference-models.md § Model and effort) |
 | `min_model` | `sonnet` | `haiku`, `sonnet`, `opus` or `fable`: the lowest model any Claude role runs on. `swarm.sh policy` raises a role below it to it, keeping its effort, and `escalate_ladder` skips the rungs below it. `haiku` keeps chores on Haiku (reference-models.md § Settings) |
 | `risky_effort` | `xhigh` | the effort a `kind: code` story marked `risk: high` is built at, on Opus: `xhigh`, or `high` to trial it (reference-models.md § Settings) |
 | `escalate_after` | `2` | `N`: a story whose `attempts:` has reached N is built on Fable. `0` is off (reference-models.md § Model and effort) |
 | `escalate_ladder` | empty | models from low to high, each once, such as `sonnet,opus,fable`: swarm.sh steps a struggling build up to the next one in the same worktree. Empty is off (reference-models.md § The escalation ladder) |
 | `step_up_findings` | `3` | `N`: with `escalate_ladder` set, a build's Nth round of review findings steps it up instead of being sent (reference-models.md § Settings) |
 | `top_rung_rounds` | `2` | `N`: with `escalate_ladder` set, the Nth round of review findings on its top rung holds the story for the lead instead; at least `2` (reference-models.md § Settings) |
 | `builder_subagent_model` | empty | a model such as `haiku` that builders' subagents run on. Empty leaves Claude Code's choice (reference-models.md § Settings) |
 | `goal` | `off` | `N`: each builder gets a `/goal` condition and N more turns to meet it. Needs Claude Code 2.1.269 or later (reference-building.md § Building) |
 | `codex` | `on` | `off`: for a project whose PRs already have a review bot. Builders run no codex review, and each story PR's review agent triages the bot's comments in codex's place, waiting up to `codex_minutes` for its review. `swarm.sh codex-review` runs no codex for any caller, so the planning passes get no codex review either (reference-building.md § Building) |
 | `builder_codex` | `on` | `off`: for a project whose PRs already have a review bot, but whose plans should still get codex. Builders run no codex review, and each story PR's review agent triages the bot's comments, as under `codex = off`. The planning passes still run `swarm.sh codex-review`, which still runs codex. `codex = off` turns both off (reference-building.md § Building) |
 | `codex_minutes` | `10` | `swarm.sh codex-review` stops codex after this many minutes. A retry after a rate limit counts inside it (reference-building.md § Building) |
 | `codex_web` | `live` | `off`: a codex agent started in a pane (a planning pass's reviewer) gets no web search. `live` lets it search, except where codex's own `model_provider` is Bedrock, which cannot: there the start turns search off and says so. `swarm.sh codex-review` never searches, whatever this says (reference-models.md § Settings) |
 | `fallback_reviewer` | empty | a model such as `sonnet` that reviews in codex's place when codex hits its usage or rate limit, cannot reach its provider or times out. Empty skips the review (reference-building.md § Building) |
 | `bot_logins` | empty | logins, separated by commas, that count as a review bot beside GitHub's bot accounts: a review pass, and wait --lead's merge: and unmerged: lines, wait while a thread one opened on the PR is unresolved (reference-building.md § Review bots' threads) |
 | `lead` | `off` | read by nothing since the terminal dashboard was deleted; a config that sets it still loads (reference-models.md § Settings) |
 | `merge_admin` | `off` | `on`: `swarm.sh merge` passes `--admin` to `gh pr merge`, for a repo whose ruleset requires an approving review, but only once its own checks pass and the base has no other rule `--admin` would skip (reference-models.md § Settings) |
 | `merge_protected` | `off` | `on`: under `merge = agent` or an HLD merge grant, `swarm.sh merge` merges a story PR on a protected path unheld, and says so. `code`: only on swarm-dev's protected Go packages. Other holds stay (reference-merging.md § Merging) |
 | `merge_costs` | `off` | `on`: under `merge = agent`, `swarm.sh merge` merges a PR whose story, or a story it stacks on, has `costs: money`, and a board PR that changes a `costs:` line, instead of holding them for you. It says so when it does. Every other hold and gate stays (reference-merging.md § Merging) |
 | `review_verify` | `ci` | `full`: a review agent's first round may run the project's tests for the changed files and check the builder's mutation proofs; later rounds trust CI. `ci`: every round trusts CI (reference-models.md § Settings) |
 | `demote_kinds` | empty | finding kinds, comma-separated, such as `duplicate-code,efficiency`: on round 1, a review agent sends the builder a finding of one of them only when it is a regression the PR introduces or a line now false about the code, and declines the rest as `deferred`. Empty: off (reference-models.md § Settings) |
 | `lead_epics` | `off` | `on`: the lead may set an epic `active` on its own. `off`: an epic that is not `active` yet (new, draft, `later`, `split`, `review` or `done`) goes `active` only with your agreement (`agreed:`), a `parent:`, or an HLD that grants `epics` (`swarm.sh grants`; reference-models.md § Settings), and `swarm.sh board-pr` refuses a board PR that sets one `active` with none of them |
 | `lead_stop` | `on` | `off`: the lead's Stop hook lets every turn end at once, and reads no step. It suits a lead that waits on `wait --lead`, whose drive does the steps a `/loop` did. `on`: the hook blocks a turn's end while `next`'s step has not started, and reuses a step it read in the last minute (reference-lead.md § The lead) |
 | `commit_trailers` | empty | trailers such as `Co-Authored-By: Name <email>`, `;` between several, that every builder's brief tells it to end each commit with (reference-models.md § Settings) |
 | `agent_env` | empty | variable names, separated by spaces, that every agent of every role gets with your session's values, such as a provider's key and endpoint (reference-models.md § Settings) |
 | `usage_warn_percent` | empty | a whole number from 1 to 100: `wait --lead` prints one `usage:` line the first time a usage week's estimate reaches it. It is only an estimate, from the session logs, and it counts Fable low until you give it a `/usage` reading; `/usage` is the only truth. A warning, never a gate. Empty is off (reference-models.md § Settings) |
 | `plan_parallel` | `3` | a whole number from 1: how many epics the lead plans at once. Each plan runs up to about 9 agents, so a higher number costs more load and tokens (reference-planning.md § Scoping an epic) |
 | `max_load` | `off` | a positive number such as 1.5, a load average per core: while the load per core, recent starts included, is over it, `swarm.sh story --strict` refuses a new build, naming both, and a conductor holds the story until the load drops. Builds already running go on. `off` checks nothing. Under a cap in `~/.swarm/test-cap`, a run of swarm-dev's own `make test` waits for the load too (reference-models.md § Settings) |
 | `stack_on_clash` | `off` | `on`: a ready story whose only reason to wait is a clash with one open PR starts stacked on that PR's branch, as a stacked `depends_on` build does, and its PR says `Merge after` that PR. A clash with two or more open PRs, or with a build that has no PR yet, still waits. `off`: every clash waits (reference-building.md § Building, **Stacking on a clash.**) |
 | `tidy_minutes` | `30` | a whole number of minutes from 1: how often the lead's drive is to run the safe part of `swarm.sh tidy`, and the interval `swarm.sh optimise` checks the last tidy against. The drive and `swarm.sh optimise` read it (reference-models.md § Settings) |
 | `wake_action_floor` | `off` | a whole number from 1 to 100: a conductor's `watch` line whose reason led to action in under that percent of its wakes over the last 7 days waits until the repo's median CI time has passed since the PR last changed, and returns at once on any other line. Only a `no-checks` line can wait; a line that needs action never does. `flow`'s `conductor_wakes` section shows the shares (reference-models.md § Settings) |
 | `watch_poll` | `60` | a whole number of seconds from 1: how long `swarm.sh watch` waits between polls. Each poll costs GitHub one GraphQL read of each watched repo's open PRs, so a larger number lets a board with many conductors stay inside GitHub's hourly limit, at the price of seeing a change that much later (reference-models.md § Settings) |
+| `patch_batch` | `1` | a whole number from 1: how many fixes since the tag, none of them `loop: true`, name a patch on their own. With 1, each fix names a patch at once. A `loop: true` fix names it at once whatever the number, and a port of a `group:` waits for that group's last epic (reference-merging.md § Releases) |
```

```diff
-swarm: unknown key 'nokey' (known: project board_dir repos_dir base_branches sign_commits merge stall_minutes queue_minutes question_minutes sonnet_share min_model risky_effort escalate_after escalate_ladder step_up_findings top_rung_rounds builder_subagent_model goal codex builder_codex codex_minutes codex_web fallback_reviewer bot_logins lead merge_admin merge_protected merge_costs review_verify demote_kinds lead_epics lead_stop commit_trailers agent_env usage_warn_percent plan_parallel max_load stack_on_clash tidy_minutes wake_action_floor watch_poll)
+swarm: unknown key 'nokey' (known: project board_dir repos_dir base_branches sign_commits merge stall_minutes queue_minutes question_minutes sonnet_share min_model risky_effort escalate_after escalate_ladder step_up_findings top_rung_rounds builder_subagent_model goal codex builder_codex codex_minutes codex_web fallback_reviewer bot_logins lead merge_admin merge_protected merge_costs review_verify demote_kinds lead_epics lead_stop commit_trailers agent_env usage_warn_percent plan_parallel max_load stack_on_clash tidy_minutes wake_action_floor watch_poll patch_batch)
```

## merge_rule_init_rule file:<root>/proj/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## merge_rule_init_rule file:<root>/proj/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## merge_rule_init_origin file:<root>/proj/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## merge_rule_init_origin file:<root>/proj/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## merge_rule_init_none file:<root>/proj/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## merge_rule_init_none file:<root>/proj/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_auto_mode file:<root>/am/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_auto_mode file:<root>/am/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_board_dirs file:<root>/b-board/board/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_board_dirs file:<root>/b-board/board/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_board_dirs file:<root>/b-dot/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_board_dirs file:<root>/b-dot/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_board_dirs file:<root>/b-link/real/board/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_board_dirs file:<root>/b-link/real/board/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_board_dirs file:<root>/b-out-board/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_board_dirs file:<root>/b-out-board/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_existing file:<root>/e-husky/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_existing file:<root>/e-husky/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_existing file:<root>/e-other/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_existing file:<root>/e-other/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_existing file:<root>/e-ours-nogate/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_existing file:<root>/e-ours-nogate/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_existing file:<root>/e-ours/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_existing file:<root>/e-ours/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_body file:<root>/body/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_body file:<root>/body/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_fresh file:<root>/fresh/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_fresh file:<root>/fresh/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```

## init_settings_home file:<root>/sh/docs/epics/README.md

```diff
 stage: v<x.y.0>           # only on an epic in a staged HLD's Rollout: the release that ships it
+group: <n>                # only on a port epic: its port group, a whole number from 1; a patch waits while its group has an epic on the board
```

## init_settings_home file:<root>/sh/docs/stories/README.md

```diff
 In any other repo it counts for nothing, and `fix: true` wins when a story has both.
 New behaviour never carries it.
+
+`loop: true`, beside `fix: true`, marks a fix to the swarm's own loop: the conductor, the review agent, the guard or the `wait` commands.
+`swarm.sh next` names a patch at once for such a fix, where other fixes wait until `patch_batch` of them have merged (swarm-dev `docs/reference-merging.md` § Releases).
+`merge --release` does not read it.
+Leave the field off every other story.
```
