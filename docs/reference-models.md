# Reference: Models and settings

Part of [the reference](reference.md), which lists every section and the file that holds it.

## Model and effort

Every agent's model and effort come from its role, set in one place: the role table in
`internal/policy/policy.go` (`swarm.sh policy <role>` prints it). Spend on judgment, save on reading:

- **Design is Fable.** An epic is co-written at `high`, because the user waits on every turn, and
  attacked at `xhigh` before it is agreed.
- **Judgment is Opus.** An epic's decomposition into stories runs at `xhigh`. Skeptics and the
  critic run at `high`; a `risk: high` story gets a skeptic, and the critic checks every story.
- **Reading is Sonnet, and so are chores.** Surveys read and cite at `high`, since they feed the
  lead, and docs run on Sonnet at `medium`. Chores run at `medium`: their result is a mechanical
  diff, checked by the conductor. Their policy model is Haiku, which `min_model` raises to Sonnet.
- **Building code is Opus at `high`**, and at `xhigh` for a story marked `risk: high`
  (`risky_effort` sets that effort). To find out whether Sonnet would do as well,
  `sonnet_share = N` builds one in N of the other code stories marked `easy: true` on Sonnet at
  `high` (`code-sonnet`); every other code story stays on Opus. The slug fixes the pick, a retry
  goes back to Opus, and each build's agents.tsv line says which model built it. It ships off (`0`).
- **`min_model` is the floor** (`sonnet` by default).
  `swarm.sh policy <role>` puts any Claude role whose model is below it on `min_model` instead, at the role's own effort.
  On another swarm, Haiku chore builds invented GitHub Action SHAs and stopped on permission prompts, so a chore builds on Sonnet unless a board sets `min_model = haiku`.
  `min_model = opus` puts every Claude role on Opus or Fable.
  A full model name in `fallback_reviewer`, and codex, are left as set.
- **Codex is the cross-model check**, read-only, because a different model family shares fewer
  blind spots with the one that wrote the plan.
- **Below the design level, Fable is escalation only**: a story that failed twice, or an epic whose
  contradictions no one can reconcile. A story whose `attempts:` has reached `escalate_after` (2 by
  default) is built as `escalate`, on Fable at `xhigh`, ahead of `risk: high` and `sonnet_share`.
  A `kind: lead` story never escalates, since no agent builds it. `swarm.sh close <slug>` counts a
  failed build of a code, docs or chore story. When the story is still `ready`, its builder is still
  open and no PR on `story/<slug>` has merged or is open with auto-merge set, it raises `attempts:`
  by one and clears the attempt away: it removes the worktree and `story/<slug>`, here and on
  origin. The next build then starts fresh, and the third runs on Fable.

  While a PR on `story/<slug>` is open, a bare close closes the builder alone and puts the story in
  review with that PR, as `swarm.sh review` does (held instead, as review holds it, while a parent
  is open). The PR, its branch and worktree stay, nothing is counted, and close prints `kept:`
  naming the PR. It reads the head's checks and review once, and prints `kept (not green)` (or
  `checks not read` when gh could not tell), `kept (not reviewed)` or both when they have not
  passed. The story's state gets a `kept: <date> close <cause> (<what has not passed>)` line, so
  nothing takes it for reviewed: `status` and `wait --lead` list it as `kept: <slug> <PR URL> (not
  reviewed)`, never as one to merge, a conductor does not count
  it as in review for its epic's end, and `swarm.sh review <slug> <PR URL>` clears the line once it
  passes. It is logged as a `kept`
  event, never a `review`, so no report counts a give-up as a hand-off. The state is written before
  the builder closes, and goes back to `ready` when its pane cannot be closed. Reconcile then finishes the story when the PR merges, or sends it back to `ready`
  when it closes unmerged. `swarm.sh close <slug> [cause] --drop` clears the attempt even then,
  including after a bare close kept it (in review, or held) and its builder has gone, as long as the
  PR is open. It counts the attempt, sends a story in review back to `ready` once the count or hold
  is written (a step that fails first leaves it in review with its PR), closes each open PR unmerged with a
  comment naming the attempt, and prints each step that succeeded as `dropped:`, with the head SHA
  of each branch (read before it is deleted) and of each PR, so the work can be restored.

  Any other close after `review` or a merge, or after the builder has gone, counts nothing, and
  `reconcile` sending a story back to `ready` never counts. If gh cannot list the PRs, the close
  counts and clears nothing and says why on stderr; if its list cannot be read, nothing closes.
  `swarm.sh close <slug> <cause> [--drop]` also says why the builder stopped: `met`, `stalled` and
  `bound` count as above, while `impossible`, `paused` and `cleared-on-error` are not attempts and
  leave `attempts:` as it was. Those three hand the story to the lead and clear its build, so while
  its PR is open they are refused without `--drop`, before anything closes. `impossible` clears the
  build away whenever it hands the story on (below).
  `paused` and `cleared-on-error` clear it when the close ends a build under the same conditions; otherwise they clear nothing and print
  `not held:`. An unknown cause
  is refused before anything closes, and with `goal` on, so is a close with no cause while the story
  is `ready`. `impossible` means the builder replied `IMPOSSIBLE:`, so the **Done when** cannot be
  met: the story becomes `kind: lead` with `escalated_from:` and a block with the lead's choices
  (re-scope the **Done when**, then `swarm.sh reset <slug> <reason>`, or `swarm.sh drop <slug>
  <reason>`). Like a failed Fable build it is the lead's, with no **You:** step, so `next` prints
  `escalated <slug>` for it and it is never under waiting on you. `paused` and `cleared-on-error`
  hold the story the same way, with `held_for: <cause>`, whenever they clear its build. The lead lifts
  the hold with `swarm.sh reset <slug> <reason>`, which puts the kind back and keeps `attempts:`.
  That is not the story's one reset, and a later pause or error holds it again. `impossible` hands on
  any story still `ready` of a kind an agent builds, and clears its worktree and
  `story/<slug>` here and on origin so a reset builds it again. When the close lists the story's PRs,
  it closes each open one with `gh pr close`. When it lists none (its builder is gone, gh cannot list
  them), a bare close is refused before anything closes, because deleting `story/<slug>` on origin
  makes GitHub close any PR still open on that branch. With `--drop` it goes ahead, running no
  `gh pr close`, and the block says the PRs were not listed, so the lead looks before resetting.
  While a PR merged or is merging (auto-merge set), `impossible` is refused, `--drop` or not. Any
  other story, and a name with no story file, is refused before anything closes.
- **A close never clears unpushed work.** Before any close clears a build, once the builder's pane has closed, it looks for work origin does not have.
  That is a commit on `story/<slug>` or the worktree's HEAD that no branch on origin reaches, read from origin itself, or a tracked file changed and not committed.
  A new file never added to git counts too, unless `.gitignore` covers it.
  With any, or when git cannot read origin or the worktree, the worktree and branch stay, and stderr names both with the count.
  The close then closes the pane only: nothing is counted, held, handed on or cleared.
  Push the work, or remove the worktree and branch by hand once the work is not wanted.
  For a story still `ready` with no hold (`held_by:`), the line adds that `swarm.sh restart <slug>` starts its builder there again.
  A branch on origin whose tip this clone lacks, such as a `main` that moved on since the last fetch, can still hold those commits.
  So when the count is not 0, the close fetches those branches and counts again; a clean close in a clone that is up to date fetches nothing.
- **After Fable, the lead decides.** When the build a counted close ends was `escalate`, the close
  hands the story to the lead: `kind: lead`, `escalated_from:` its kind (`code (default)` when it
  had no `kind:` line), still `ready`, and a block with the attempts' PRs (from the same `gh pr
  list`) and the lead's two choices. The block is in `.swarm/escalated/<slug>`,
  not in the tracked story file. It has no **You:** step, because by the
  user's decision of 2026-10-15 the lead decides and then tells the user what it chose and why.
  `next` prints `escalated <slug>` for it, ahead of `gate`. The lead either re-scopes the story and
  runs `swarm.sh reset <slug> <reason>`, which removes `attempts:` and `escalated_from:` and deletes the block,
  or drops it. While the story still says `kind: lead`, reset puts its kind back (no `kind:` line
  for `code (default)`), so the file is its committed text again; a kind the lead set itself stays.
  A builder reads its story in its worktree, so when the board is in the story's repo the re-scope
  merges as a board PR first.
  Then the lead runs `reset` and pulls the board in one go: `reset` puts the file back to its
  committed text, so the pull brings in the re-scope, and `story` reads its kind, repo, epic and
  risk from that. `swarm.sh drop <slug> <reason>` takes a dropped story off the board as `finish`
  does.
  It also takes off, in place, a fix-main story nobody has started, as a retired one goes.
  It refuses any other story that is not escalated.
  On a board in the repo, `finish` and `drop` of any other item
  never touch the main checkout: each deletes the file in the board PR `finish-<slug>` or
  `drop-<slug>` (titled `Drop <slug>: <reason>`) and prints the `swarm.sh merge --board <url>` that
  lands it; a second run pushes to the same PR. A file that is not on origin's base yet (an unmerged
  board PR adds it) is refused, and the worktree and branch the failed run started are removed. On a
  board outside the repo they move the file to `done/<slug>.md` in its folder, as `finish` does. A story is reset at most once: `reset`
  refuses a slug that events.tsv already shows reset, and names when, and a story that escalates
  again after its reset is offered only drop, in its block and in `next`. An
  escalated story is the lead's, so it is not listed under waiting on you (`status`,
  `gate`). Each step is a line in events.tsv with its UTC time, for the training data:
  `escalate <slug>` when the build starts (`ok (attempt <n>)`), `dialog <slug>` when a conductor
  answers its usage-credits consent (`accepted` or `dismissed`), `escalated <slug>` at the close
  (`ok (attempts <n>, <k> PRs)`), and `reset` or `drop <slug>` with `ok (<reason>)`.
- **Measure before tuning.** `swarm.sh` records every agent it starts (role, model, effort,
  session) in `.swarm/agents.tsv`, and the `cost` section of `swarm.sh flow [--since YYYY-MM-DD]` turns that and Claude
  Code's logs into tokens and estimated cost per role, and per ladder rung for each step-up. The lead's own sessions count too, under
  `lead`: every session in the project's Claude Code directory that agents.tsv does not name. Change
  the role table from those numbers, not from a guess.
- **The conductor is Opus at `high`, one fresh session per epic**, on the standard context window,
  never 1M. A conductor re-reads its whole context every turn: on the project this came from, one
  long-lived lead session was 80% of all tokens over three days (3.6B of 4.5B, at up to 1M
  context). The board carries the state, so a new conductor costs little.
- **A review agent is Opus at `high`**, the model the conductor reviewed with before each PR got its
  own (role `review`, started by `swarm.sh review-agent`). One per PR, started when it opens, so
  reviews run side by side and the conductor's own context holds none of them.
- **The fallback reviewer runs on the model `fallback_reviewer` names, at `high`** (role
  `review-fallback`). codex-review starts it only when codex hits its usage or rate limit, cannot reach its provider or times out, and the key is set.

## Settings

The table in [the guide](method.md) lists every key. The rules the table leaves out:

- `merge` (default `human`): `human`: a green, reviewed PR waits for you. The lead merges one only when the agreed HLD over it grants `merge`, and never a `costs: money` one. Under that grant a story's review agent, `review-<slug>`, may also merge that story's PR (§ Merging). `agent`: each story's review agent merges that story's PR, except a PR `swarm.sh merge` holds for you (§ Merging); the conductor merges no story PR
  A PR that waits for you for want of a grant, for money or for a protected path also merges when you ask the lead to merge it ([`--asked-file`](reference-merging.md#merging))
- `stall_minutes` (default `30`): a story's builder that is working this long with no sign of life (no commit in its worktree, no edit there to a file `git status` lists, no update to its PR, no swarm action on its story) is `stalled?`: `wait --stall` returns on it.
  An agent with no story (a conductor or planner) has its own `events.tsv` lines as signs: those naming it, and once it has a start line, those its pane ran, nudges, resumes, resends, incidents and failed tells excepted.
  Any agent with a Claude session, builder or not, also counts its session log (`.jsonl`).
  For `wait --stall` that is the newest entry of the agent's own work (an assistant message, a tool call or a tool result) in the log or in its Task subagents' logs (`<session>/subagents/*.jsonl`).
  Compaction, summary and background-task entries do not count, because a session hung on a command keeps writing them.
  `wait` also counts a test suite running in the agent's pane as work: a process under the pane's shell that runs `make test`, `make check`, `scripts/test.sh` (through a shell, or run directly) or `go test`.
  While that run is alive, however long it has run, `wait --stall` finds no stall and `wait` does not say `stuck: no output`.
  A command that only names one, such as `grep scripts/test.sh` or `cat test`, is not a test run, and neither is one in another pane.
  When herdr's process info or the process list cannot be read, the run is not seen, and the stall fires as it would without one.
  A test run has no age limit, because a builder's own full suite can run for hours; a hung run keeps the agent working until someone reads its pane.
  A background task the agent's session waits on counts as work for `wait --stall` in the same way: a shell, an async subagent or a monitor it started, with no `<task-notification>` carrying a `<status>` for it since.
  It counts only while its launch is younger than 3 times `stall_minutes`, so a server left running in the background does not keep a builder from stalling.
  A background command that is only swarm.sh's own waits (`wait`, `watch`, `wait-pr` or `merge`, each of which ends on its own) counts at any age.
  A background shell whose process has ended does not count at any age, with or without a notification of its end.
  It has ended once no process holds the output file its launch result names (see `wait` in [§ Building](reference-building.md#building)).
  A codex builder has no session log, so it has no background task.
  For `wait --stall` alone, a builder whose signer cannot sign its uncommitted work (the signer probe says `blocked`) is not stalled either, while its last sign of life is under 3 times `stall_minutes` old (see `wait --stall` in [§ Building](reference-building.md#building)).
  When `wait --stall` finds a builder stalled, its `stalled:` line, and the `incident` line it logs in `events.tsv`, end `; longest-running: pid <PID>, <N> min: <program> (under <parents>)` when a foreground Bash call is running a command.
  That call is the newest of Claude Code's Bash tool shells, and it must have started after the builder's last own work: a shell started earlier (a `run_in_background` server, say) is not the foreground call, and the builder is hung somewhere else.
  From that shell the line follows the oldest child at each step down to the leaf, so a hung `sleep` under `make lint` names the `sleep`.
  Each process shows only its program name (ps's `comm`, so a path with spaces stays whole), never its arguments, which may hold a token.
  Processes outside a tool shell (caffeinate, an MCP or LSP server) are never named.
  When nothing is named, the line ends `; longest-running: none named (<why>)`: a codex builder, whose commands are not traced; no Bash tool call running a command; no tool shell started since its last own work; or a process list that could not be read.
  When the stall is stepped up (`escalate_ladder`), the `longest-running:` line follows `stepped up:` and says the step-up closed the pane, so the PID may be gone.
  The conductor checks the PID with `ps` and stops only a hung leaf with `kill <PID>`, then waits on the builder again; it closes the build as stalled when nothing is named or the builder stalls again.
  Working is its Claude session reporting busy, for `wait --stall`, and herdr's working for a codex builder
  For an agent with no story, the `pane-closed` lines `swarm.sh` writes when it closes a pane are excepted too: they are no sign of its own work.
- `queue_minutes` (default `30`): a story PR is queued when its head is green by `ci_gate`'s rule (every check run on every page and every commit status passed, at least one run), the last of them finished this many minutes ago, the PR is open and mergeable, its story is one an agent builds (never a `lead` story's), and that head has no review agent's review.
  A review counts when its findings file for the head is a pass (`## Findings`, no `head moved:`), or while the agent started on it (`.swarm/reviews/<slug>.head`) is still open in herdr with no file written: one that crashed, was closed or was tidied is no review.
  `watch` returns `queued: <repo> #<n> <branch> green <m>m with no review on <sha>` once per head, after it has reported the head's checks finished.
  `next`, while conductors work, prints the same line after its step's why for each such PR of every working conductor, ending in `(<conductor>)`, the one to send it to.
  A head is sent once: `watch` and `swarm.sh tell <conductor> note` (for each such line in the note) both record `queued <sha>` in `.swarm/state/watch-seen`, and neither `watch` nor `next` prints a recorded head again.
  `status` does not look. The same setting is how long a ready story waits with no build before `next` prints its `idle: <story> is ready with no build` line (see **`next`'s idle ready line** below).
  The same threshold sets when `wait --lead` prints `unmerged:` for a reviewed story PR left unmerged: its PR opened and its review written `queue_minutes` or more ago (§ The lead).
- `question_minutes` (default `60`): how long an agent can wait on the same prompt before `wait --lead` prints its `prompt:` line again ([reference-lead.md § The lead](reference-lead.md#the-lead)).
  The line then names the wait in whole periods of the setting: `prompt: <agent> (prompt) waiting <N> min, exit: <exit>`, so it comes again once each period.
  `swarm.sh status` lists each such agent under Waiting on you, as `question: <agent> waiting <N> min, exit: <exit>`.
  A value that is not a positive whole number stops `swarm.sh` with the file and line
- `sonnet_share` (default `0`): `N`: one in N `kind: code` stories marked `easy: true` and without `risk: high` is built on Sonnet (role `code-sonnet`), so `swarm.sh outcomes` can compare it with Opus. The pick is the `cksum` of the slug mod N, so a slug always gets the same model. Only a story's first build is picked: a retry is built on Opus, or on Fable once `escalate_after` applies. `0` is off (§ Model and effort)
- `min_model` (default `sonnet`): `haiku`, `sonnet`, `opus` or `fable`: the lowest model `swarm.sh policy` gives a Claude role. A role below it runs on it at its own effort, and `escalate_ladder` skips the rungs below it. `haiku` keeps chores on Haiku. Any other value stops `swarm.sh` with the file and line (§ Model and effort)
- `risky_effort` (default `xhigh`): the effort a `kind: code` story marked `risk: high` is built at, on Opus (role `code-risky`). `high` builds it at the effort other code stories get. It exists for a trial of `high` against `xhigh`, and `swarm.sh flow`'s `model_fit` section gives the figures. Any other value stops `swarm.sh` with the file and line. A `swarm.sh` older than the release that added the key refuses the line as an `unknown key`, so add it only once that release is installed
- `escalate_after` (default `2`): `N`: a story an agent builds whose `attempts:` has reached N is built on Fable (role `escalate`), whatever its kind, risk or `sonnet_share` pick. An absent `attempts:` is 0, and a value that is not a whole number is refused. `0` is off (§ Model and effort)
- `escalate_ladder` (default empty): models from low to high, separated by commas, such as `sonnet,opus,fable`.
  Each must be one of the models building roles run on (`haiku`, `sonnet`, `opus`, `fable`), named once and in that order (a skipped rung is fine, as in `opus,fable`), or the config is refused, so a step-up never steps down or comes back to a model.
  Empty is off, and `swarm.sh step-up` refuses (§ The escalation ladder).
  On or above the top rung, where no step-up is left (above it is a model past the ladder's top, such as an `escalate_after` Fable build with `sonnet,opus`), `swarm.sh tell <slug> findings` does not send a builder its `top_rung_rounds`-th findings round since it got there (or since the lead last reset the story), or any later one: the story is held for the lead (`kind: lead`, `held_for: top-rung`, for `reset` or `drop`) with those findings in its block, and the builder and its PR are kept
- `step_up_findings` (default `3`): `N`: with `escalate_ladder` set, `swarm.sh tell <slug> findings` steps a builder up instead of sending it its Nth findings round of the build, and the step-up trigger is `findings-N` (§ The escalation ladder). A value that is not a whole number of 1 or more is refused, naming the key
- `top_rung_rounds` (default `2`): `N`: with `escalate_ladder` set, a builder on or above the ladder's top rung is not sent its Nth findings round since it got there (or since the lead last reset the story), or any later one; the story is held for the lead instead (`escalate_ladder` above). A value that is not a whole number of 2 or more is refused, naming the key: at `1` every findings round after the lead lifts a hold would hold the story again
- `builder_subagent_model` (default empty): a model such as `haiku`: the agents that build a story start with `CLAUDE_CODE_SUBAGENT_MODEL` set to it and `CLAUDE_CODE_SUBAGENT_MODEL_FORCE=1`, so their subagents (an Explore search, say) run on it. Planners and conductors are unchanged. Empty leaves Claude Code's choice
- `goal` (default `off`): `N`, such as `goal = 5`: `swarm.sh story` writes each builder a goal condition beside its brief, in `.swarm/briefs/<slug>.goal.md`. It refers to the story by the path its brief gives (relative to the worktree when the board is in the repo it builds): every item under **Done when** and **From review**, if any, holds. Then it adds the reply the brief asks for, a way out (reply `IMPOSSIBLE: <why>` and stop) and `or stop after N more turns`. Claude Code queues a long paste as a prompt instead of running it as `/goal`, so a `/goal` message over `GOAL_SEND_MAX` characters stops `story` before it makes a branch or worktree. Needs Claude Code 2.1.269 or later. Once the brief is taken up, `story` sends the builder the goal and fails if its session log does not show it set (§ Building, **The goal.**)
- `codex` (default `on`): `off` turns codex off, for a project whose PRs already have a review bot. Builders run no codex review, `swarm.sh codex-review` prints `codex skipped: off` and starts no codex for any caller (the planning passes included), and each story PR's review agent triages the bot's comments in codex's place, waiting up to `codex_minutes` for the bot's review of the head. A value other than `on` or `off` is refused, naming the key (reference-building.md § Building).
- `codex_minutes` (default `10`): `swarm.sh codex-review <base>`, which a builder's brief, the planning commands and the lead use to run codex's review (a review agent runs none), stops codex after this many minutes, a retry after a rate limit included: TERM to its whole process tree, a few seconds' grace, then KILL to whatever is left. It then prints `codex skipped: timed out after <N> min` and exits non-zero, unless `fallback_reviewer` is set: then a fallback reviewer reviews in codex's place with a whole `codex_minutes` of its own. Its events.tsv line says the same, and a `reap` line names the codex it stopped (see the audit log). It ships on (§ Scoping an epic)
- `codex_web` (default `live`): `live` or `off`: the `web_search` a codex agent started in a pane (`swarm.sh agent <tab> <name> <dir> codex <brief>`, such as a planning pass's reviewer) starts with.
  `live` gives it `-c web_search="live"`, except when codex's provider is Bedrock: then it gets `-c web_search="disabled"`, and the start prints `swarm: <name>: codex starts with web search off, as its provider (<provider>) cannot run it` on stderr, since a Bedrock turn with search on fails (`web search is not supported for this request`).
  The provider is codex's own `model_provider`: the top-level `model_provider` key of `config.toml` under `CODEX_HOME` (or `~/.codex`).
  Only that key is read, never another line of the file, and a provider set in a profile or under a table header is not read.
  Bedrock is `bedrock` or codex's built-in `amazon-bedrock`.
  A Bedrock provider under another name, or one set in a profile, is not seen: set `codex_web = off` for it.
  `off` gives every pane codex `-c web_search="disabled"`, and prints nothing.
  Whatever it says, every pane codex also starts with `-c approval_policy="never"` beside its `-s` sandbox (read-only, or workspace-write on its tab's output folder), whose commands have no network: a command that would need approval fails back to codex, which carries on.
  `swarm.sh codex-review` is unchanged: its `codex exec review` never searches (reference-building.md § Building).
  A value other than `live` or `off` is refused, naming the file and line
- `fallback_reviewer` (default empty): a model such as `sonnet`. When codex reports a usage limit, or a rate limit that its one retry did not clear (or left no time to retry), or cannot reach its provider, or times out, `codex-review` starts a review agent on it in codex's place (role `review-fallback`), waits for its findings and prints them in codex's form. Empty keeps `codex skipped: usage limit` (or `rate limit`, `unreachable` or `timed out after <N> min`). § Building has the details
- `bot_logins` (default empty): logins, separated by commas, that count as a review bot beside GitHub's bot accounts and logins ending `[bot]`, such as a machine user a team runs its reviews from.
  A review pass, and `wait --lead`'s `merge:` and `unmerged:` lines, wait while a thread a bot opened on the PR is unresolved (reference-building.md § Review bots' threads).
  A value that is not logins (letters, digits and `-`, a bot's with its `[bot]`) separated by commas or blanks is refused, naming the file and line
- `lead` (default `off`): nothing reads it since the terminal dashboard was deleted. A config that sets it still loads, with no warning, until a release removes the key.
- `merge_admin` (default `off`): `on`: `swarm.sh merge` passes `--admin` to `gh pr merge`, so it merges in a repo whose ruleset requires an approving review, which no agent can give.
  It does so only after the checks it always makes: the head is green, no `costs: money` hold applies, the `--board` or `--release` scope holds, and the head is the one `--head` names, or adds to it only git's own clean merges of the base ([reference-merging.md § Merging](reference-merging.md#merging), Held for dropped base lines).
  `--admin` skips every rule on the base, not only the review, so `swarm.sh merge` first reads the base's rulesets and branch protection itself.
  It refuses while a status check they require is absent from the head, while they require the branch up to date (strict) and the head is behind the base, and whenever they hold a rule besides the review, the status checks and rules about pushes (deletion, force pushes, creation): a merge queue, required workflows, signatures, linear history, conversation resolution, deployments, code scanning or push restrictions.
  That includes the review rule's own thread resolution, and merge methods that leave out the one `swarm.sh merge` picks from the repo's settings.
  A classic protection field outside the few known to be safe is refused whatever its name, and a 404 from branch protection counts as unprotected only when GitHub says `Branch not protected`, since a token that cannot read protection gets a 404 too.
  The refusal names the rule.
  A red head, a held PR or a moved head with more than clean merges of the base is still refused before `gh pr merge` runs, and an accepted head goes through these reads like any other.
  A head whose merges of the base leave the PR's own diff as it was counts as accepted here too.
  Off, `swarm.sh merge` never passes `--admin` and reads none of these
- `merge_protected` (default `off`): `on`: under `merge = agent`, `swarm.sh merge` does not hold a reviewed story PR that changes a protected path (`.claude/`, `.github/`, `hooks/`, a root makefile, and in swarm-dev's own repo its four Go rule packages, `internal/layers/` and `.claude-plugin/`).
  It prints `protected path: <path>, merged under merge_protected = on`, logs that line, and merges the PR as it does any other.
  `code` does the same only for a PR whose protected paths are all under swarm-dev's own Go packages (`internal/guard/`, `internal/merge/`, `internal/release/`, `internal/agentenv/` and `internal/layers/`), and the line it prints ends `merge_protected = code`.
  It holds a PR that also changes any other protected path, `.claude-plugin/` included, as `off` does, and the `held:` line names that path.
  It lifts only that hold: the `costs: money` hold, the dropped-lines hold, the CI gate, the review gate and the guard hook's refusals stay, and a file list it cannot read still holds the PR ([reference-merging.md § Merging](reference-merging.md#merging)).
  Under `merge = human`, an HLD's `merge` grant covers a protected path that the setting lifts, and `swarm.sh merge` then prints and logs the same line; with `off`, the grant does not cover one.
  A value other than `off`, `on` or `code` is refused, naming the key and its line
- `merge_costs` (default `off`): `on`: under `merge = agent`, `swarm.sh merge` does not hold a PR whose story, or a story it stacks on, has `costs: money` or any other value but `none`, nor a `--board` PR that changes a `costs:` line.
  It prints `costs: <slug> has costs: <value>, merged under merge_costs = on` (for the board PR, `costs: <PR URL> changes a costs: line in <path>, merged under merge_costs = on`), logs that line, and merges the PR as it does any other.
  It lifts only that hold: the protected-path hold (unless `merge_protected` is on too), the dropped-lines hold, the CI gate, the review gate and the guard hook's refusals stay, and a board story it cannot read still holds the PR ([reference-merging.md § Merging](reference-merging.md#merging)).
  Under `merge = human` it changes nothing, an HLD's `merge` grant included. A value other than `off` or `on` is refused, naming the key and its line
- `review_verify` (default `ci`): what a story's review agent may run besides its gates (green CI, the dropped-lines check and the PR body's codex loop).
  `ci`: every round trusts CI for the tests, with no local test run and no mutation run.
  `full`: round 1 may also run the project's tests for the files the PR changes (as its `AGENTS.md` or Makefile selects them, never the whole suite) and check the builder's mutation proofs: each FAIL line in the PR body names a test the diff adds or changes, and a proof it runs again breaks the fix only in a copy of the worktree.
  It deletes any file the tests wrote, so the worktree is clean for its end-of-review check.
  Rounds 2 and later trust CI, as `ci` does, and so does a review agent started on round 2 or later; their line names `full` and the round.
  The brief and `review-agent --next` each print the line for their round.
  Any other value stops `swarm.sh` with the file and line
- `demote_kinds` (default empty): finding kinds, separated by commas, such as `demote_kinds = duplicate-code,efficiency`.
  On review round 1, the review agent sends the builder a real finding of one of these kinds only when it is a regression the PR introduces or a line now false about the code.
  It declines the rest as `deferred`, rebuts them in the PR with its other declines and logs each with `--declined deferred` and no `--because`, as the round cap does from round 2.
  From round 2 the round cap covers every kind, so the setting adds nothing there.
  The brief and `review-agent --next` each print the line for their round.
  Each kind is short kebab-case, at most 32 characters, as a logged finding's kind is.
  Set it per board, from the kinds that board's builders nearly always decline (`flow reviewers` shows the decline rate per kind).
  Empty is off and leaves the brief unchanged.
  Any other value stops `swarm.sh` with the file and line
- `lead_epics` (default `off`): `on`: the lead may set an epic `active` on its own. `off`: an epic goes `active` only through the user or a grant. Any other value stops `swarm.sh` with the file and line
- `lead_stop` (default `on`): `off`: the lead's Stop hook (`hooks/lead-stop.sh`) lets every turn end at once, reads no step and logs no `lead-stop` line ([reference-lead.md § The lead](reference-lead.md#the-lead)). Any other value stops `swarm.sh` with the file and line
- `commit_trailers` (default empty): one or more trailers, `;` between them, such as `commit_trailers = Co-Authored-By: Ann <ann@example.com> ; Signed-off-by: Bo <bo@example.com>`. Each is a `Token: value` pair; anything else is refused. A `#` starts a comment, so no trailer can hold one. Every builder's brief tells it to end each commit message with them, one per line, and `swarm.sh board-pr` adds them to its commit, ahead of the trailers the brief names. `swarm.sh init` writes the line commented out
- `agent_env` (default empty): variable names, separated by spaces, that every agent gets with the values of the session that starts it, such as a provider's key (§ Building, **The agents' environment.**)
- `usage_warn_percent` (default empty): a whole number from 1 to 100. `wait --lead` prints one line the first time either estimate reaches it in a usage week, and none again that week: `usage: estimate <N>% of the week from <YYYY-MM-DD> and <M>% of Fable's own limit, at or past usage_warn_percent <P> (<calibrated at | uncalibrated>; /usage is the truth), exit: check /usage, as nothing stops on this`.
  It is a warning, never a gate: nothing stops or slows on it.
  The estimate is the price-weighted tokens of every session log under Claude Code's projects directory (`CLAUDE_PROJECTS_DIR`) since the weekly reset.
  Of each log line it reads only `message.usage`, `message.model`, `message.id` and the timestamp, never the conversation, and it reads them at most once every 10 minutes (`SWARM_USAGE_EVERY`, 600 seconds).
  It is only an estimate, and `/usage` is the only truth.
  To calibrate it, copy a `/usage` reading into `.swarm/usage-reading` as one line, `<read at> <resets at> <week %> <fable %>`, such as `2026-11-14T10:00 2026-11-17T09:00 42 18` (ISO times, local unless they give an offset).
  A reading from this week is the base, and the estimate adds the spend since it, so it still counts with no logs from before it.
  With a reading, Fable's own limit is fitted from its share, and Fable gets its own weight in the week: its limit is taken to be 40% of the week's, from a night on Fable on 2026-10-25 that moved its limit 15 points and the week about 6.
  Without one, the week starts Monday 00:00 UTC, the limits are guesses, and Fable counts at its price alone, which counts it low: that day a single weighting read 90.6% where `/usage` showed 95%.
  A reading that is not in that form warns on stderr when the logs are read (at most once every 10 minutes, and not once the week's line has printed), and the estimate runs uncalibrated.
  Any other value of the key stops `swarm.sh` with the file and line
- `plan_parallel` (default `3`): a whole number from 1: how many epics the lead plans at once ([reference-planning.md](reference-planning.md)).
  Each plan runs up to about 9 agents, so a higher number costs more load and tokens.
  Any other value stops `swarm.sh` with the file and line.
- `max_load` (default `off`): a positive number such as `1.5`, a load average per core.
  While the machine's 1-minute load average (from `uptime`), plus 5 for each recent start, over its online cores (`getconf _NPROCESSORS_ONLN`) is over it, `swarm.sh story --strict` refuses a new build before it makes anything: `<slug>: the machine's 1-minute load is <load> on <n> cores, plus <5 × starts> for the <starts> builds of this project started in the last 60 seconds: <x> a core, over max_load <max>: hold it and start it once the load drops; builds already running go on`.
  A recent start is a `story` line with outcome `ok` in `.swarm/events.tsv` from the last 60 seconds, which each build's start leaves.
  They count because the 1-minute average rises only once a build has run a while, so starts a few seconds apart would all pass a check of the average alone.
  The 5 is about what one build added to this repo's load on 2026-12-12, when 18 starts in four minutes took it from 10 to about 100 on 14 cores.
  With no recent start, the line says `and no build of this project started in the last 60 seconds` in place of the `plus` part.
  A conductor then runs `swarm.sh hold <slug> '<the load>'` once and starts the story in a later wave, once the load has dropped ([reference-building.md § Building](reference-building.md#building)).
  Plain `swarm.sh story`, which the lead runs by hand, does not check the load.
  When the load or the core count cannot be read, the start goes ahead, with a warning on stderr that says so.
  Any other value stops `swarm.sh` with the file and line.
- `stack_on_clash` (default `off`): `on`: a ready story whose only reason to wait is a clash with one open PR starts stacked on that PR's branch, and its PR says `Merge after` that PR ([reference-building.md § Building](reference-building.md#building), **Stacking on a clash.**).
  A clash with two or more running builds, or with one that has no open PR yet, still waits.
  The trade is a later merge of the base for less waiting: try it on one epic, then compare its clash holds and merge-ins per PR (`swarm.sh flow`) with the epic before it.
  Any other value stops `swarm.sh` with the file and line.
- `tidy_minutes` (default `30`): a whole number of minutes from 1: how often the lead's drive is to run the safe part of `swarm.sh tidy` (empty and retired panes, and worktrees whose story left the board with nothing to lose), and the interval `swarm.sh optimise` is to check the last tidy against.
  The drive's tidy also removes the board and release worktrees whose PR ended, with their local branches ([`swarm.sh tidy`](reference-lead.md#commands)).
  `swarm.sh optimise` reads it, and so does the drive on each tick ([reference-lead.md § The lead](reference-lead.md#the-lead)).
  `swarm.sh config tidy_minutes` prints the value in force.
  Any other value stops `swarm.sh` with the file and line.
- `wake_action_floor` (default `off`): a whole number from 1 to 100, the percent of wakes that must lead to action for a conductor's `watch` line to wake it at once.
  Each conductor wake re-reads its whole session, so a wake that only starts its watch again costs tokens and does nothing.
  With the floor on, when a conductor's `watch` (`--epic` or `--backlog`) finds a line, it looks up the line's reason over every conductor's wakes of the last 7 days.
  Only a `no-checks` line can be held: a PR head that has had no check run for 10 minutes.
  It is held when that reason woke conductors at least 10 times and acted in under the floor's share of them.
  The hold lasts until the repo's median CI time (each PR's first `pr-opened` to its `first-green`, each `url=` once) has passed since the PR last changed, which the line's age gives.
  The watch polls on through the hold, and a line it finds meanwhile ends the hold at once: both lines print.
  Its last pause is cut to what is left of the hold, so the line comes within a poll's reads of the hold's end.
  A watch stopped by TERM, INT or HUP stops the watch it was running and prints every line found so far, so no line it marked seen goes unread.
  A line that needs action is never held: an opened PR, a queued head, a finished check (`watch` prints a red one the same as a green one), a step-up, a conflict, `epic-done`, an agent waiting, and a line of no known kind.
  Nor is any `wait-pr` line or any `wait` line but `busy` (a builder done, a review finished, a held or escalated story, an expired login, an API error), a note from the lead or any other prompt: no watch hold sits in front of them.
  A conductor's `wait` that reaches its deadline with the agent still at work (`busy`) is held under the same rule, its reason `wait:busy`, with the age the seconds the wait has run.
  It reads on at its usual slices until the hold ends.
  Any other read (idle, waiting, gone or unknown, a push on a `--past` wait, the usage limit, an API or model error, a stall or a quiet pane) ends the hold at once with that line, and only a hold that runs out prints `busy`.
  A wait that is not a conductor's (the lead's, a review agent's, or one run by hand) is never held.
  A `task` wake, the end of a background task that is no `swarm.sh` wait, cannot be held: Claude Code ends the task and wakes the session itself, and no `swarm.sh` command runs in between to hold it.
  A hold logs `wake-held` with `reason=` and `seconds=`, which `flow`'s `conductor_wakes` section adds to that wake's event-to-action time; a wait logs only a hold that ran out.
  A clock that cannot be read holds nothing, and `off` leaves every watch and wait as it was.
  Any other value stops `swarm.sh` with the file and line.
- `watch_poll` (default `60`): a whole number of seconds from 1: how long `swarm.sh watch` waits between polls.
  One poll reads each watched repo's open PRs with one GraphQL query: up to 100 PRs, each with its head, its mergeable state and its check run counts.
  GitHub prices that query at 2 points of the GraphQL budget, whatever the number of PRs (`rateLimit(dryRun: true) { cost }` on the query prints the price).
  A PR head that has finished its checks and waits for a review adds REST reads of its own each poll, through the poll cache, and `escalate_ladder` adds a scan of red heads.
  Watches of one repo under one gh host, login and config folder share that query's reply, up to `watch_poll` minus 1 seconds old, so one login reads each repo about once a poll however many watches it has going.
  That costs each login about `2 × repos × 3600 / watch_poll` points an hour, out of a budget of 5,000 an hour for the whole GitHub login: about 120 points an hour a repo at 60, and 40 at 180.
  A watch whose login cannot be told (a `GH_TOKEN`, or no `hosts.yml`) shares no reply, and costs that sum on its own.
  When a GraphQL read fails, or the budget runs low, a repo's poll falls back to REST reads: its list of open PRs, a mergeable read of each PR and a check-runs read of each head.
  Those are conditional reads, so a reply GitHub finds unchanged counts nothing against the REST budget, which is a separate 5,000 an hour.
  While GitHub's budget runs low a watch's pause is 2 or 4 times `watch_poll`, so the setting scales that pause too.
  Concurrent watches share a REST read up to `watch_poll` minus 1 seconds old.
  A longer poll means a change (a PR opened, a check finished, a conflict) reaches a conductor that much later.
  `swarm.sh config watch_poll` prints the value in force.
  Any other value stops `swarm.sh` with the file and line.
- `patch_batch` (default `1`): a whole number from 1: how many fixes since the tag name a patch on their own.
  With fewer, `next` names no patch and prints `release-held: <k> of <batch> fixes since <tag>, none loop: true: the patch waits (patch_batch)`.
  A `loop: true` fix names the patch at once whatever the number, and a fix-main build, a port with no group or a change only under `tests/` counts as one fix ([reference-merging.md § Releases](reference-merging.md#releases)).
  Whatever the number, `next` names no patch until a `fix: true` story or a bump of a dependency that ships has merged since the tag.
  `swarm.sh config patch_batch` prints the value in force.
  Any other value stops `swarm.sh` with the file and line.
- `go_cache_gb` (default `30`): a whole number of GB from 0: the size Go's build cache may reach.
  In swarm-dev's own repo, `swarm.sh tidy --yes`, which the lead's drive runs every `tidy_minutes`, looks at the cache once its panes and worktrees are done.
  A cache over the setting loses its longest unused entries, until it is at three quarters of the setting.
  While under 10 GB of disk is free, every entry not used in the last 2 hours goes, whatever the cache's size.
  An entry used in the last 2 hours always stays, since a build going now may be reading it, so a cache in heavy use can stay over the setting.
  Tidy prints one line with what it freed and adds it to `.swarm/events.tsv` as a `go-cache-trim` line ([reference-logs.md](reference-logs.md)); with no cause to trim it prints nothing.
  `0` trims nothing, on a low disk too.
  A trim that fails says why on stderr and leaves tidy's exit as it was.
  swarm-dev's own repo is the project whose `go.mod` starts with `module github.com/redscaresu/swarm-dev`.
  In any other project nothing trims the cache, and `swarm.sh doctor` prints its size beside the setting.
  `swarm.sh config go_cache_gb` prints the value in force.
  Any other value stops `swarm.sh` with the file and line.
- `gh_api` (default `graphql`): `auto`, `graphql` or `rest`: which of GitHub's two hourly budgets a read spends, where the read has both a GraphQL and a REST form.
  These reads follow it:
  - `watch`'s polls
  - `wait-pr`'s polls, merge's own wait for CI among them
  - the check of its head that `merge` and `swarm.sh ready` make
  - the lists of open PRs behind `next`'s `queued:` and `unlisted:` lines, `swarm.sh stalls` and `wait --lead`'s heads pass
  - each `gh pr view`, `gh pr list` and `gh repo view` of `swarm.sh` and its agents that has a REST form ([reference-logs.md § Flow and features](reference-logs.md#flow-and-features) says which, and what happens when one form fails); it remembers no last form, so `auto` starts each on GraphQL

  `graphql` reads by GraphQL, and by REST while GraphQL has under 2% of its limit left.
  `rest` reads by REST, and by GraphQL while REST has under 2% left.
  `auto` reads by the budget with the larger share left. A loop starts on GraphQL and changes only when the other budget's share is at least 10 points above, so it does not flip from one poll to the next.
  `auto` never chooses a budget under 2% while the other has more than that.
  When both are under 2%, every mode reads by REST, and a loop waits for whichever resets first.
  The shares come from `.swarm/gh-rate`, so the setting adds no gh call. A budget with no line there, or whose reset has passed, counts as full.
  When GitHub refuses a `gh pr view`, `pr list` or `repo view` because GraphQL is spent, `.swarm/gh-graphql-spent` names a time 5 minutes ahead, and until then every mode counts GraphQL as spent.
  When a poll leaves the preferred budget because it is nearly spent, the command says so once with the reset time: `swarm: <loop>: GitHub's REST budget is nearly spent (<remaining> of <limit> calls left), so polls read by GraphQL until it resets at <UTC time>`.
  `auto` prints nothing when it changes because the other budget has more room.
  The `gh pr view`, `pr list` and `repo view` reads say nothing when they change.
  Any command may also end with a line on stderr that names a spent budget: `GitHub's GraphQL budget is spent until <UTC time>, so reads go by REST until then`.
  Under `rest` it is for REST's budget, and the two names change places. Under `auto` it is for whichever budget is spent, and for GraphQL's when both are.
  GraphQL counts as spent while the time in `.swarm/gh-graphql-spent` is ahead, or while `.swarm/gh-rate` has it under 2%. REST counts as spent by `.swarm/gh-rate` alone.
  The line comes once per budget and reset, from whichever command ends first. `.swarm/gh-switched` keeps what was last said, and a handover leaves it behind.
  When the time in `.swarm/gh-graphql-spent` is 5 minutes ahead or less, the command first asks GraphQL for the real reset, up to 3 times.
  A command that another `swarm.sh` runs never prints the line, and neither does one that ends with `rate limited: ...`, which stays its last line.
  A command that a TERM, HUP or INT stops never prints it either.
  No other `gh` read follows the setting.
  [reference-lead.md § The lead](reference-lead.md#the-lead) says how a low budget slows the loops.
  `swarm.sh config gh_api` prints the value in force.
  Any other value stops `swarm.sh` with the file and line.
- `notify_minutes` (default `30`): a whole number of minutes from 1: the least time between two grouped desktop notifications.
  `swarm.sh wait --lead` reads it ([running.md § Notifications](running.md#notifications)).
  `swarm.sh config notify_minutes` prints the value in force.
  Any other value stops `swarm.sh` with the file and line.
- `quiet_hours` (default empty, for none): `HH:MM-HH:MM` in 24 hour time, read in this machine's local time, such as `22:00-07:00`.
  The range may cross midnight.
  The start is inside the quiet hours and the end is not, so `22:00-07:00` is quiet at 22:00 and not at 07:00.
  `swarm.sh wait --lead` sends no desktop notification in them ([running.md § Notifications](running.md#notifications)).
  `swarm.sh doctor` sends no test notification in them either ([running.md § doctor](running.md#doctor)).
  `swarm.sh config quiet_hours` prints the value in force.
  Any other value, equal ends among them, stops `swarm.sh` with the file and line and the form wanted.
- `SWARM_FORBID_PROJECT` (not a `swarm.sh config` key, an environment variable of swarm-dev's own tests): a project `swarm.sh` refuses to act on, named directly or through a worktree of it.
  The refusal says `SWARM_FORBID_PROJECT: <dir> is the checkout the tests run from, or a worktree of it`.
  `cmd/swarm`'s `TestMain` sets it to the checkout its tests run from (the main checkout, from a worktree), so a `swarm.sh` call a test leaves pointed there stops before it writes.
  The hooks that write event lines (`hooks/merge-guard.sh` through the binary's `_guard`, and `hooks/lead-stop.sh` through its `_lead-stop`) are not `swarm.sh` calls, so each entry checks `SWARM_FORBID_PROJECT` itself and writes no line to that project

### The swarm's GitHub reads

This section weighs the `gh_api` setting (HLD goal 22, open question 5) against conditional REST reads, and lists each read of the swarm's own that spends GraphQL with the REST form it would take.
It changes no code.

The sites come from one grep, run at this PR's head (`d493fd070`) from the repo root:

```
grep -rnE '"api", "graphql"|"pr", "(view|list|status|checks)"|"repo", "view"|"issue"|graphql\(' internal cmd --include='*.go' | grep -v -e '_test\.go' -e '/testdata/'
```

It prints 92 lines.
The groups below name all 92 `file:line` sites, and a few are named again in a note on their fields, so the two counts match.
`gh pr view`, `pr list`, `pr checks` and `repo view` all run a GraphQL query inside gh, so each costs GraphQL points.
`internal/waitpr/checks.go` prints no line: its GraphQL pass runs merge's `poll.go:190`.

#### Not a read of GitHub

- `internal/ghshim/log.go:42` is the shim's table of command groups, and `internal/merge/gh.go:172` and `internal/merge/gh.go:173` define the `graphql` helper, whose callers are named below.
- `cmd/swarm/scar_review.go:101` and `cmd/swarm/scar_review.go:139` match `"issue"`, which is a `scar-review` subcommand, not `gh issue`.

#### Reads with no REST form

A read with no REST form stays GraphQL under every value of a setting, so it gives one answer.

- The merge queue's state: `internal/merge/queue.go:94`, `internal/merge/stop.go:89`, `internal/merge/queued.go:193`, `internal/release/mergereads.go:64`, `internal/leadqueue/queuedrop.go:121` and `cmd/swarm/optimise.go:361`.
  REST has no merge-queue endpoint.
- The merge queue's stop is a mutation, `internal/merge/stop.go:126`: `none`, REST has no dequeue call.
- Review threads, `internal/review/threads.go:46`: `none`, REST lists review comments but not whether a thread is resolved.
- `reviewDecision`, `internal/merge/direct.go:263`: `none`, REST would need the reviews and the branch's protection rules, and would not give GitHub's own verdict.

#### Reads that already have both forms

- watch's poll: GraphQL at `internal/watch/reads.go:148`, REST in `internal/watch/reads.go:34-38` (the open list, each head's check runs and each PR's mergeable state).
- wait-pr's head read: GraphQL at `internal/waitpr/head.go:58`, REST `repos/<repo>/pulls/<n>` at `internal/waitpr/head.go:61`.
- merge's and wait-pr's shared poll: GraphQL at `internal/merge/poll.go:190`, REST as wait-pr's PR read (`internal/waitpr/head.go:61`) plus the `head` mode of `internal/waitpr/checks.go`, which runs `internal/merge/head.go`, `reads.go` and `rules.go`.
  Its endpoints are `commits/<sha>/check-runs`, `commits/<sha>/status` (`reads.go:246`), `actions/runs?head_sha=<sha>` (`rules.go:387`) and the branch's rules and protection (`rules.go:186`, `:201`).
- `internal/merge/gate.go:111` (the base-commit gate, not the poll) counts a base's check runs by GraphQL only when the base has more than one page of them, and `gate.go:56` pages by REST otherwise.

#### One PR's fields: `pr view` (REST: `GET repos/<o>/<r>/pulls/<n>`)

The field map:

- `state` is `MERGED` when REST's `state` is `closed` and `merged` is true, and `CLOSED` when it is closed and `merged` is false.
- `headRefOid` is `head.sha`, `headRefName` is `head.ref`, `baseRefName` is `base.ref`, `changedFiles` is `changed_files`, `body` is `body`, `url` is `html_url`, `createdAt` is `created_at`, `updatedAt` is `updated_at` and `isDraft` is `draft`.
- `isCrossRepository` is `head.repo.full_name != base.repo.full_name`, and `head.repo` is null when the fork was deleted.
- `mergeable` is `MERGEABLE`, `CONFLICTING` or `UNKNOWN` for true, false or null, as `internal/watch/reads.go:40` maps it.
- `mergeCommit.oid` is `merge_commit_sha` only once the PR is merged: before a merge, GraphQL's `mergeCommit` is null where REST's `merge_commit_sha` is the test merge.
- `commits` is a second read, `GET repos/<o>/<r>/pulls/<n>/commits`.

The sites, by the fields they read:

- `state` alone: `internal/reconcile/reads.go:327`, `internal/merge/waiter_ends.go:264` and `internal/finish/finish.go:71`.
- `headRefOid` alone: `internal/merge/enqueue.go:298`, `internal/merge/baseupdate.go:192`, `internal/redscan/review.go:28` and `cmd/swarm/dropped_hold.go:120`.
- `headRefOid` with `changedFiles`: `internal/reviewagent/athead.go:250`.
- `headRefOid` with `state`: `internal/merge/baseci.go:149`.
- `headRefOid` with `baseRefName`: `internal/reviewagent/faillines.go:99`, `internal/findings/findings.go:300` and `cmd/swarm/fail_lines.go:166`.
- `headRefOid`, `changedFiles` and `baseRefName`: `internal/merge/prhld.go:257`.
- With `state` too: `internal/prqueue/heads.go:131`; and with `headRefName`: `internal/merge/route.go:264`.
- `baseRefName` and `changedFiles`: `internal/reviewagent/recheck.go:179` and `internal/review/heads.go:294`.
- `headRefName` alone: `internal/reviewers/splits.go:240`.
- `body`: `internal/merge/dropped_stack.go:121`, `internal/reviewagent/faillines.go:50`, `internal/release/check.go:359` and `cmd/swarm/red_runs.go:110`.
- `body` and `url`: `internal/findings/findings.go:262`.
- `state` and `mergeCommit`: `internal/merge/dropped_stack.go:151` and `internal/merge/direct.go:214`.
- `state`, `isDraft` and `headRefOid`: `internal/review/ready.go:285`; and `state`, `headRefOid` and `mergeable`: `cmd/swarm/drive_review.go:180`.
- `url`, `state`, `headRefName` and `createdAt`: `internal/unblock/parent_branch.go:125`.
- `isCrossRepository`: `internal/merge/union.go:117`.
- `createdAt`: `internal/sections/flow_throughput.go:381`; `updatedAt`: `internal/stall/stalled.go:217`.
- `commits`: `cmd/swarm/merge_tail.go:101`.
- `internal/review/heads.go:261` reads `headRefOid` and `internal/waitagent/past.go:115` reads it for a branch name, not a number.
  The second needs a list by head (below), since REST's pull endpoint takes only a number.

#### A PR list: `pr list` (REST: `GET repos/<o>/<r>/pulls?state=<s>&head=<owner>:<branch>&per_page=100`)

The field map is the one above, with `state=closed` and `merged_at` not null for `--state merged`, and `state=all` for `--state all`.
Two differences hold for every list:

- REST's `head=<owner>:<branch>` matches no fork, where gh's `--head <branch>` does.
- `state=closed&per_page=<k>` counts closed PRs that were never merged, so a merged count needs `merged_at` read on each row.

The sites that list one story's PRs by head:

- `--state open`: `internal/review/heads.go:183`, `internal/unblock/unblock.go:474`, `internal/oldbuild/oldbuild.go:205`, `internal/finish/finish.go:58` and `cmd/swarm/restart.go:204`.
- `--state all`: `internal/reconcile/build.go:168`, `internal/boardpr/done.go:125`, `internal/boardpr/publish.go:59`, `internal/closebuild/decide.go:187`, `internal/waitagent/rules.go:80`, `internal/closeagent/keep.go:283`, `internal/stepup/story.go:147`, `internal/outcomes/meta.go:272`, `cmd/swarm/stacked.go:237` and `internal/rung/brief.go:288` (with `state=closed` and a count of merged rows).
- `--state merged`: `internal/dataset/report.go:186` and `internal/release/grant.go:196`.
- `internal/outcomes/meta.go:272` reads `statusCheckRollup` too, which REST gives only by a check-runs read and a `commits/<sha>/status` read of each head, since the rollup holds both check runs and legacy status contexts (`.conclusion // .state`).
- `internal/closebuild/decide.go:187` reads `autoMergeRequest`, which is REST's `auto_merge`.

The sites that list a repo's open PRs:

- `internal/closepanes/tabs.go:805`, `internal/handover/report.go:288`, `internal/prqueue/repos.go:145`, `cmd/swarm/red_runs.go:101`, `cmd/swarm/drive.go:636` and `cmd/swarm/stalls.go:366`.
- `cmd/swarm/next_queued.go:263` reads `mergeable` too, so REST costs a `pulls/<n>` read per story PR on top of the list.
- `cmd/swarm/drive.go:636` reads only `url`, `headRefName` and `isCrossRepository`, so the list alone gives them (`html_url`, `head.ref`, and `head.repo.full_name` against `base.repo.full_name`).
- `internal/prqueue/repos.go:145` reads `mergeable` and `statusCheckRollup` too, and `cmd/swarm/stalls.go:366` reads them and `isDraft` only with `--ready`; for both, REST costs a check-runs read, a `commits/<sha>/status` read and a `pulls/<n>` read per head on top of the list.
- `internal/next/report.go:282` filters `--author @me`, which `pulls` cannot do: REST reads the whole open list and filters on `user.login`.

The sites that list merged PRs by a search:

- `internal/release/nonfix.go:422` passes `--search merged:>=<day>`: REST is `search/issues` for the list, which spends `search`'s limit of 30 a minute in place of GraphQL points, and one `pulls/<n>` read for each PR's `headRefName` and `mergeCommit` (`merge_commit_sha`).
- `internal/report/gh.go:171` passes `--search merged:<lo>..<hi>` and reads each PR's `files`: REST is `search/issues` for the list, which spends `search`'s budget as GraphQL's `--search` does, and one `pulls/<n>/files` read for each PR.

#### The repo: `repo view` (REST: `GET repos/<o>/<r>`)

The field map: `nameWithOwner` is `full_name`, `squashMergeAllowed` is `allow_squash_merge`, `mergeCommitAllowed` is `allow_merge_commit`, `rebaseMergeAllowed` is `allow_rebase_merge`, and `defaultBranchRef.name` is `default_branch`.
The sites:

- `nameWithOwner`: `internal/fixmain/reds.go:360`, `internal/reconcile/reads.go:118`, `internal/merge/origin.go:78`, `internal/release/fixes.go:203`, `internal/prqueue/repos.go:105`, `internal/findings/findings.go:97`, `internal/review/heads.go:208`, `cmd/swarm/reader_prhld.go:154` and `cmd/swarm/red_scan.go:277`.
- The merge methods: `internal/merge/methods.go:70`.
- `defaultBranchRef`: `cmd/swarm/optimise.go:258`.

#### Other reads

- `pr checks`, `internal/rung/brief.go:256`: REST is `GET repos/<o>/<r>/commits/<sha>/check-runs` and `/status`, with `bucket` read from `conclusion` and `state`.
- The reads of up to 50 entries in one query, `internal/reconcile/reads.go:258`: a numbered PR is one `pulls/<n>` read, and a `ReadBranch` entry (the newest merged PR's URL and head, and the count of open PRs for a story branch) is two `pulls?head=<owner>:<branch>` lists, so a REST form costs up to 100 calls in the single-page case (two for each of 50 branch entries), and more pages where a branch has over 100 open PRs or closed-unmerged PRs hide its newest merged one, for the query's 1.
- The reviews of the last 20 merged PRs, `cmd/swarm/optimise.go:613`: REST is a list of 20 and one `pulls/<n>/reviews` read for each, 21 calls for the query's 1.

#### Reads still in bash

Checked at this head.
The tag read in `bin/binary.sh` (`binary_tag_commit`) is REST already and is not counted.

No other bash or Python that a command runs reads GitHub.

#### The weighing

Conditional REST reads cost nothing against either budget on a 304, and GraphQL has no conditional form (docs/reference-merging.md:1972 and :1977).
The shim makes a call conditional only through `internal/ghshim/cond.go:23-48` (`CondArgs`): `api`, one REST path, and only `--paginate`, `-H`, `-q`, `-X GET`, `--hostname` and `-p`.
It refuses `-f` and `-F` fields, a `{owner}` placeholder and a `graphql` path (`cond.go:47`, with `bin/gh-shim/gh:124-143` the bash it ports; `ghshim-switch` retires the bash).
So only a REST read with no body can be conditional, and the three poll loops already have one.

The numbers come from one pass over `.swarm/gh-calls.tsv`, run once after `gh api rate_limit` (GraphQL 4,937 of 5,000 left, REST 4,943 of 5,000).
The command was one `awk` program (quoted in the PR) over the file's 53,687 lines from `2026-12-23T12:01:25Z` to `2026-12-26T12:43:06Z`, which is 72.69 hours.
It summed `api graphql` rows by the `via` column, 2 points for each `swarm.sh watch` run (`rateLimit(dryRun: true) { cost }` on watch's query gave 2) and 1 for each other (it gave 1 on the poll query merge and wait-pr share).
No record holds how long GraphQL sat under 2%, so this section gives no such number.

GraphQL points an hour, by loop:

- `swarm.sh wait-pr`: 10,427 runs and points, 143.4 an hour.
- `swarm.sh merge`: 5,919 runs and points, 81.4 an hour.
  This is a ceiling for the head read, since merge's queue and gate reads are `api graphql` rows under `merge` too.
- `swarm.sh watch`: 2,195 runs, 4,390 points, 60.4 an hour.
- The three together: 20,736 points, 285.3 an hour, 5.7% of 5,000. The busiest clock hour (2026-12-24T12 UTC) spent 1,382.

The share of conditional reads answered 304 (the 304 rows over the 304 rows plus the REST `api repos/...` rows of the same `via`, so a floor: some REST rows of `merge` were never conditional):

- `swarm.sh wait-pr`: 1,608 of 4,603, 34.9%.
- `swarm.sh merge`: 431 of 5,687, 7.5%.
- `swarm.sh watch`: 337 of 7,243, 4.7%.
- All three: 2,376 of 17,533, 13.6%.

These shares are floors, so they do not show how often a conditional read is free, and the decision does not rest on them.
They show only that most of these loops' REST reads were not answered 304, since a head or a check changes between polls.

#### Checked against a real PR

Each form was read once with a read-only `gh api` GET against `ashourixyz/swarm-dev`, and set beside the GraphQL read of the same PR.

- PR 2906 (merged), `gh api repos/ashourixyz/swarm-dev/pulls/2906` against `gh pr view 2906`: `head.sha` and `headRefOid` were both `b5dcc551...`, `changed_files` and `changedFiles` both 23, `base.ref` and `baseRefName` both `main`, `merge_commit_sha` and `mergeCommit.oid` both `4ffde300...`, and `state: closed` with `merged: true` against `MERGED`.
  REST's `mergeable` was `null` where GraphQL gave `UNKNOWN`, as the map says.
- The workflow runs an expected-workflow judgement reads, same head: `actions/runs?head_sha=b5dcc551...&per_page=100` (`shaRuns`, `internal/merge/rules.go:386`) gave 7 `workflow_runs`, where GraphQL's `checkSuites.workflowRun` gave 7.
  Run 51946311639 matched field for field: `id` and `databaseId`, `event` `pull_request` on both, `html_url` and `url`, and `path` `.github/workflows/macos.yml` and `file.path`.
- The branch rules the expected-workflow judgement reads, base `main`: `rules/branches/main?per_page=100` gave 5 rules, with `type` `deletion`, `merge_queue`, `non_fast_forward`, `pull_request` and `required_status_checks`, and `branches/main/protection` gave HTTP 404 `Branch not protected`, so the rules are the ones in force.
  The GraphQL poll reads neither, so there is no GraphQL field to set beside them: the REST fallback already reads both today.
- The head's checks, same head: `commits/b5dcc551.../check-runs` gave `total_count` 33 with 33 completed, where GraphQL's `statusCheckRollup` held 33 `CheckRun` nodes.
  `commits/b5dcc551.../status` gave `total_count` 0 with `state: pending`, so a REST form reads a `total_count` of 0 as no status contexts.
- PR 2909 (open): `pulls/2909` gave `mergeable: true`, `mergeable_state: blocked` and `head.sha` `c7181d30...`, where GraphQL gave `MERGEABLE` and the same `headRefOid`; `head.repo.full_name == base.repo.full_name` agreed with `isCrossRepository: false`.
- The open list for watch: `pulls?state=open&per_page=100&sort=updated&direction=desc` gave 2908, 2909 and 2907 with the same `head.sha` and `head.ref` as `gh pr list --state open`'s `headRefOid` and `headRefName`.
- A list by head, for the lists and the merged-count reads: `pulls?head=ashourixyz:board/fold-into-v049&state=closed` gave #2906 with `merged_at` set and `merge_commit_sha` `4ffde300...`, as `gh pr list --head board/fold-into-v049 --state merged` gave `mergeCommit.oid`.
  `pulls?head=ashourixyz:story/gh-api-weigh&state=all` and gh's `--head` both gave an empty list, as this PR was not open yet.
- `repos/ashourixyz/swarm-dev` gave `full_name`, `allow_squash_merge`, `allow_merge_commit` and `allow_rebase_merge` as `ashourixyz/swarm-dev`, true, true and true, as `gh repo view` gave `nameWithOwner`, `squashMergeAllowed`, `mergeCommitAllowed` and `rebaseMergeAllowed`.

#### If the setting is kept: `auto`'s rule

The rule reads only `.swarm/gh-rate`, so it adds no gh call.
A bucket's share is its remaining points over its limit.
`auto` starts a loop on GraphQL and switches to REST only when REST's share is at least 10 points above GraphQL's, and back only when GraphQL's is at least 10 points above REST's.
Close shares keep the form the loop used last, so a loop does not flip from one poll to the next.
A tie keeps the form in use.
A bucket with no line in `.swarm/gh-rate`, or whose reset has passed, counts as 100%.
Today's 2% rule stays and comes first: GraphQL under 2% reads by REST whatever REST's share, even when REST is under 2% too, as today.
Otherwise, with GraphQL at 2% or more, REST is never chosen while its own share is under 2%.
Watch's REST form costs a list plus a read for each PR and head, which drains REST, so the margin is 10 points and not smaller.

#### The threshold, written before the numbers

Written on 2026-12-26 before any number above was read: keep `gh_api` only if the three poll loops spend more than 500 GraphQL points an hour (10% of the 5,000 limit) on average over the window.
At or under that, a GraphQL budget of 5,000 has room for the loops and the 2% fallback already moves them to REST when it does not.

The figure is 285.3 points an hour, under 500.

gh_api: dropped: the three poll loops spend 285.3 GraphQL points an hour on average (5.7% of 5,000), under the 500 an hour threshold, so GraphQL has room for them and the 2% fallback already moves them to REST when it does not.

Were the user to overrule it, the reads beyond the three loops worth a REST form are, by the GraphQL points the same pass counted for each (a floor, 1 point a run): `swarm.sh wait`'s `pr list` reads (1,195 points, 16.4 an hour), `swarm.sh unblock`'s `pr list` reads (1,009, 13.9 an hour), `swarm.sh status`'s `pr list` reads (915, 12.6 an hour) and the `pr view` reads outside any swarm.sh command (944, 13.0 an hour).
They are the PR-view and PR-list forms above.

## Cleanup, escalation and session logs

Every agent is a full Claude Code session, on a model chosen by its role, and planning one epic
on the full path (not the small path, which starts none, nor a split, which starts a split-critic) starts four agents, plus up to five skeptics, one per `risk: high` story, and two more surveys for a multi-repo epic. Agents use your own `claude`, `codex`, `gh` and `git` logins and never
touch real cloud or credentials. By default no agent merges unless an HLD grants `merge`; with `merge = agent` each
story's review agent merges that story's own PR, and no conductor merges one.

When `swarm.sh close` closes the builder of a code, docs or chore story that is still `ready`, it
counts a failed build in the story's `attempts:` and clears the attempt away: its worktree and its
`story/<slug>` branch here and on origin. While the story's PR is open it does neither: it closes the
builder alone and puts the story in review with the PR, unless it is `swarm.sh close <slug> --drop`,
which also closes the PR unmerged and prints the head SHAs it dropped. `swarm.sh reconcile`
removes the same worktree and branches once a story's PR merges, closing its builder first if it is
open. When a PR closes unmerged, it removes them only if no builder is open. That leaves nothing to
clean up by hand, unless reconcile prints `build kept: <slug>` or `build cleared: <slug>`, which say
what is left.
A close keeps the worktree and branch instead when they hold work origin does not have (§ Model and effort).
A story that has failed
twice is rebuilt on Fable, the most expensive model. This ships on as `escalate_after = 2` in `.claude/swarm/config`;
`escalate_after = 0` turns it off. If the Fable build fails as well, the story becomes a `lead`
story and the lead decides: it re-scopes the story and runs `swarm.sh reset <slug> <reason>` to build
it again (once per story), or drops it. Then it tells you what it chose and why. A Fable build
can stop to ask your consent to spend usage credits. The conductor accepts it for you, so a third
build can spend Fable usage credits. `swarm.sh outcomes` shows each build's attempt and the times
of its escalation steps.

### The escalation ladder

A step-up keeps the work done so far, where `escalate_after` clears a failed attempt away and the
next build starts from the base. With `escalate_ladder = sonnet,opus,fable`,
`swarm.sh step-up <slug> <trigger>` closes the story's builder without counting an attempt and starts
the ladder's next model in the same worktree and on the same `story/<slug>` branch, with any open PR
left as it is. The trigger says why: `findings-<step_up_findings>` (that round of review findings; the label follows the value, so it is `findings-3` at the default of 3 and `findings-2` with `step_up_findings = 2`), `ci-red-2` (CI
red twice), `stalled`, or `no-pr` (the builder stopped with no PR). The build is the newest
agents.tsv line for its builder, and the next model is the ladder's first one above that build's
model, so a chore on Haiku steps to the first rung. A rung below `min_model` is skipped, so with
`min_model = opus` that chore steps to Opus. The new builder keeps its build's role family. On
the escalate role's model (Fable) it runs as `escalate`. Otherwise a code build runs as `code-sonnet`
on Sonnet and as `code` on Opus, and a docs or chore build keeps its role, and that role's effort, on
the new model. `escalate_ladder` changes nothing about `escalate_after`: a step-up counts no
attempt, while a close that counts a build as failed raises `attempts:` and clears the build as
before, and the next `swarm.sh story` build is on Fable once `attempts:` reaches `escalate_after`.
The Fable rung is an `escalate` build, though, so a close that counts it as failed hands the story to
the lead, as after any failed escalate build, whatever `attempts:` says.
A story under the lead's hold (`swarm.sh hold --lead`) is never stepped up: `step-up` refuses it, and a close of its builder counts no attempt and starts no rung.
Nothing is closed when the ladder is empty, when the build is at or above the ladder's top rung, when
the story is not `ready`, not of a kind an agent builds, held for review as a stacked child
(`held_by:`), or has no worktree, when a PR on `story/<slug>` has merged or is set to auto-merge (the
build is done, as `close` also judges), when gh cannot list those PRs, when its `env:` names a
variable not set here, or when the build's role is one nothing starts now (a past `verify` build).

The old builder is closed first, since the new one takes its name, and only then is the handover
brief written, so it holds everything the old builder did. If closing it left a git step unfinished
in the worktree (an `index.lock`, or a merge, rebase, cherry-pick or revert in progress), step-up
stops and names it: finish or abort it there, then resume. If the start fails, step-up stops at the
step that failed, with that step's message, and logs nothing as an escalation. A builder's
brief is sent at most twice, and a Fable builder, which at xhigh can take longer to start, gets 300
seconds over both tries to show it took it (150 for its one try when it has no Claude session to
read yet, see `tell`); `SWARM_PROMPT_TIMEOUT_MS` overrides that.
When a new rung's brief may have gone out but still reads as not taken up, or unsure, or herdr sent
it once and did not show the turn start (the start's warning), step-up keeps
its pane, warns, and reads it once more over 300 seconds, then says `took up its brief after all`
if it did. A builder blocked on a question before its brief went is not read again. If herdr gives
no status for it during that read, step-up stops and keeps its pane and agents.tsv line: look at it
with `herdr agent read <name>` before you resume. One still idle
with no turn after that, or gone, has not started: it is closed and loses its agents.tsv line, so
the rung is on record once, when it starts. The worktree, branch and step-up marker are kept, and
`swarm.sh step-up --resume <slug>` writes the brief afresh and starts the rung once the cause is
fixed. A resume that starts logs the step-up and sends the `/goal` as step-up would have.

The new builder's brief is the usual one with a handover after it. The handover says why it took
over, and gives the story as the board holds it, since the last builder may have deleted the file
from its worktree. Next comes the diff: committed and uncommitted changes and untracked files, from
the build's merge-base with the base, so the base's newer commits are not in it. It stops at 400
lines, and the fence around it is longer than any run of backticks inside it. For a story stacked
on parents whose PRs are still open, the diff starts at their branches instead, and the handover
carries the story command's `Merge after <PRs>` note. When a parent's PR has merged (squashed, its commits
are on the base under other ids), the diff is of `origin/<base>` to the branch as if the base were
merged in, and the handover says to merge it in before pushing. If that merge would conflict, the
diff stays the one from the merge-base, with the parent's commits in it, and the handover says to
merge the base in and resolve it first. Then comes the review agent's review file,
`.swarm/reviews/<slug>.md`, pasted only when its `head:` line is the branch's HEAD; it holds a pass
or a stop, since the findings to fix go to the builder by `tell` from `.swarm/reviews/<slug>.round.md`,
and a step-up in place of a findings `tell` pastes that tell's file. A review file of an older head
may be stale, so the handover only names it. Last come the open PR's
failing checks. With none listed, it says that none are failing, that the PR has no checks
reported, or that gh could not read them. The handover also tells the builder to put a `Models:` line in the PR body naming
every model that worked on the story, in order.

You rarely run `step-up` yourself: with the ladder set, swarm.sh runs it on each trigger as it sees
it. A build here starts at the story's newest `story`, `escalate` or `agent` start.

- `close` steps up a builder it closes with no PR (no cause, `met` or `bound`) instead of counting
  an attempt.
- `wait --stall` steps up a builder it finds stalled, and prints `stepped up:` in place of
  `stalled:`.
- `tell <slug> findings` steps up a builder on its `step_up_findings`-th findings of the build (the third by default) or any after, and
  does not send them: they go into the handover brief, and the tell fails, saying so. The count is
  per rung. It runs from the build's newest start, and a step-up is a start, so at the default of 3
  each rung below the top is sent 2 findings rounds and steps up on the third. The top rung follows
  `top_rung_rounds` instead (below). An earlier
  tell counts when it went through, or when herdr sent the findings but the builder was not seen
  taking them up. That tell fails and says what to do. When the builder may or may not have the
  findings, do not send them again. When herdr read it idle with no turn after both tries ("not
  taken up"), read its pane, and if they never arrived send them again as `tell <slug> nudge`, which
  is not a round. One herdr never sent, or whose reply could not be read, does not count. Instructions
  that are not review findings, such as a stacked child's merge, go as `tell <slug> nudge`.
- `tell <slug> findings` holds the story for the lead when its builder is on or above the top rung,
  where no step-up is left, and the tell would be the `top_rung_rounds`-th findings round there (the second by default) or a later one (the
  block, the `held` line and the tell's message name the round). The rounds count from when
  the builder reached that rung, or from the build's start when it began there (an `escalate_after`
  Fable build, or the top of a two-rung ladder), or from the lead's last `reset` of the story,
  whichever is latest. The findings are not sent and the tell fails, saying so. The story turns
  `kind: lead` with `held_for: top-rung`, logged as `held` and as `review-finished` with
  `verdict=held` (the review ends there), and its block holds the findings, which
  are also kept in `.swarm/briefs/<slug>.held-findings.md`. The builder and its PR are kept. The lead
  narrows the scope, splits the story or accepts the PR with follow-ups, then lifts the hold with
  `reset` (which keeps `attempts:` and is not the story's one reset) and sends that file with
  `tell <slug> findings`; that tell counts like any other, so a later round holds the story again. Or
  the lead drops the story: `drop` leaves the builder, PR and worktree, so the block says how to close
  them first. A tell to a story already held is refused. A hold that fails after its block is written
  fails the tell, and the findings are not sent. Where a
  step-up would be refused (the story is not `ready`, is a held stacked child, or has a PR merged or
  set to auto-merge), nothing is held and the findings go as usual.
- `watch --epic` or `--backlog` steps up a story of its own whose builder is open, once the PR has
  gone red on two heads of the build. Every head it sees goes into `.swarm/red-heads.tsv`, and each
  is judged again on later polls until `ci_gate` calls it red or green, even after a new push. A
  head committed before the build started is not counted: a head's time in that file is its commit
  time (the committer date GitHub holds, read when the head is first noted; the scan's own time when
  that read fails), so a head the rung before pushed stays that rung's however late a scan first
  sees it. The lead's bare `watch` steps up nothing.
- `wait-pr` runs the same check when it ends red in the story's review pane, `review-<slug>`'s by
  the record `merge` and `tell` go by (its tab record, its role in `.swarm/agents.tsv` and herdr's
  list). The `<slug>` comes from the PR's `story/<slug>` branch, and the PR must be in
  the story's own repo. The review agent's own waits then count the red heads even when no watch is
  running. A `wait-pr` from the builder's pane or the lead's counts nothing and writes nothing to
  `.swarm/red-heads.tsv`, and so does one on a story whose repo cannot be read, which `wait-pr` says
  on stderr. Nor does a red on a head the builder had already replaced by the time `wait-pr` ended
  (the PR's head may be green by then), nor one on a story with `env:` names, which the review agent
  does not have, so a step-up from its pane would be refused and would stop the watch's on that head
  too: such a story is left to the watch. A watch and a review agent can both check one PR: each head counts once, however many
  of them judged it, and only one step-up of a story runs at a time. The scan runs in a swarm.sh of
  its own under `wait-pr`'s deadline, so a read that hangs still ends there; a step-up it started is
  killed with it at that deadline, and the lead's exit is then `step-up --resume`, as for any
  step-up killed partway.

Each prints `stepped up: <slug> ...`. The conductor's brief tells it to wait on that builder
again, not to close, retry or tell it; the review agent's brief has it stop with `head moved: stepped up: ...` after one from `wait-pr`, which the conductor's brief reads as a step-up to wait on, not a head to review again. A close that a step-up replaced logs no close: the escalate
line ends that build. One step-up of a story runs at a time, under `.swarm/locks/step-up-<slug>`, which a
top-rung hold and `swarm.sh restart` take too. No step-up is tried at the top rung or off the ladder, so the command
carries on as it would with the ladder empty, apart from the top-rung hold above. A step-up that is refused, or fails before it closes the builder, says why on stderr,
logs nothing (a refusal is no sign of life), and leaves the command to carry on the same way. `watch`
does not try it again on the same head. A step-up whose new builder does not start, after the old one
closed, prints `step-up failed: <slug>` and stops the command that ran it: a close counts nothing
and clears nothing. The story is then the lead's to resume (`step-up --resume`), and no trigger tries
that build again meanwhile. `wait --lead` tells the lead within one poll (§ The lead), so the
conductor leaves the story alone. The failed step-up also sends the story's conductor
(`conduct-<epic>`, or the backlog's) a note through `swarm.sh tell <conductor> note`, logged as
`tell:note`. Its first line says swarm.sh sent it, since the lead may not know yet. It names the
story, why the step-up failed and `swarm.sh step-up --resume <slug>`. A conductor whose turn has
ended is prompted to read it. When a review agent's `tell` ran the step-up, the note is how the
conductor hears of it, since that output goes to the review agent's pane. Nothing is sent when herdr
lists no conductor of the project, when the conductor has written its report, when the step-up was
refused inside the close, or when a `step-up --resume` fails, since the lead ran that. Reading
herdr's list and sending the note get 120 seconds between them. Past that, or when the list cannot
be read, the step-up prints a warning and ends as it would have.

A step-up is logged as `escalate` with `ok (<trigger>: <from> -> <to>)`; a `stalled` one also carries
`bg=`, `test=` and `sign=` ([§ Logs and outcomes](reference-logs.md#logs-and-outcomes)). Only a step to the
escalate role's model starts an escalate build, so `outcomes` pairs only those (and the story command's
`ok (attempt N)`) with an escalate build. In `outcomes` a
target's step-ups, in order, take its builds in agents.tsv order. The rungs of one build are one
attempt, and each replaced build has a close, with the cause `step-up:<trigger>`.

`swarm.sh close` keeps a copy of each closed agent's session log in `.swarm/sessions/`, because
Claude Code deletes them after 30 days. The copy is not redacted, so it can hold secrets the session
saw. Only your user can read it, and `.swarm/` is git-ignored, so it never leaves your machine.
Flow's `cost` section and `outcomes` read the copy once the original is gone.

## Commands

**`swarm.sh step-up <slug> <trigger>`**
Close a struggling build and start the next model in `escalate_ladder` on the same branch, without counting an attempt.
`<trigger>` is `findings-<step_up_findings>` (`findings-3` by default), `ci-red-2`, `stalled` or `no-pr`.
`swarm.sh step-up --resume <slug>` starts a rung whose start failed.
`close`, `tell`, `wait --stall`, `watch` and a review pane's `wait-pr` run it themselves.
Refused while the ladder is empty ([§ The escalation ladder](reference-models.md#the-escalation-ladder)).
