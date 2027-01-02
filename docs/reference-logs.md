# Reference: Logs and outcomes

Part of [the reference](reference.md), which lists every section and the file that holds it.

## Logs and outcomes

**The audit log.** Every `swarm.sh` command appends one line to `.swarm/events.tsv`: the time, the command, its target, the herdr pane that ran it, and how it ended: `ok`, `interrupted`, the first line of the error that stopped it, or `failed (exit N)` when the error came from a nested step, whose message a caller may have handled (it still reaches the terminal).
A logged command whose output nobody reads any more, as in `swarm.sh close <agent> | head -1`, runs to its end and logs how it ended.
Only the read-only commands are exempt (`readOnly` in `cmd/swarm/readonly.go`: `status`, `next`, `config`, `policy`, `grants`, `cost`, `outcomes`, `flow`, `dataset`, `retro`, `review-yield`, `features`, `lessons`, `findings`, `dropped-lines`, `where`, `swarms`, the `wait`, `wait-pr` and `watch` that conductors and the lead run all the time, `base`, and `tidy` without `--yes`), so a new command is logged until someone names it read-only.
A command is read-only too when `bin/readonly/` holds a file named after it, whose one line says what it writes, if anything.
A new read-only command goes there, so stories that each add one never edit the shared list.
It also needs a file of its name in `cmd/swarm/testdata/store_reads/`, with the arguments and stub answers a test runs it with.
`TestMovedStoreReadsChangeNothing` runs every read-only command with and without a store in `.swarm/`, and fails on one that has no such file, changes the store or exits differently beside one.
`tidy --stop-old-lead` writes no line either, though it sends signals: nothing would read one.
`tidy --delete-origin` writes none for the same reason, though it deletes branches on origin.
The exception is `wait`, `wait --lead`, `wait-pr` and a conductor's `watch`, whose lines are below.
Their `nudge`, `resume`, `resend`, `pr-opened` and `first-green` lines each have the outcome `ok`, with the PR's URL in the field `url=` or the head SHA in `sha=`.
Builders open their PRs with `gh pr create`, so no `swarm.sh` command runs at that moment to log it.
A line `watch` or `wait-pr` cannot write changes nothing they print or exit with.
The stall rule skips those lines, because none is a sign of life.

- `api-error`, `auto-denied`, `model-error`: When `status` or `wait` reads an agent's pane, herdr says its turn ended (idle or done), and the turn ended on an `API Error:` line or on the tool result Claude Code gives for a denial (`Error: Permission for this action was denied by the Claude Code auto mode classifier.`), it writes `api-error` or `auto-denied` with that line, once per stop.
  An `API Error` line whose status is 400 or 404 and whose text names the model (`model ID`, `model identifier`, `inference profile`, `model_not_found`) is `model-error` instead.
  An `API Error:` (or `API Error (<model>):`) line counts only after `⏺` or `●` at the margin, where Claude Code prints its own.
  An agent's own indented text does not count, and neither does a tool's output (`⎿`) that prints `API Error:` or quotes the denial.
  `next` and `tell` only read.
  `status` and `wait` keep `.swarm/panes/<agent>`: the pane's checksum, when they last saw it change, and which stop was logged last.
  Stops are told apart by the lines from the last prompt above the stop down to it, or by the stop's line alone once that prompt has scrolled out of the window.
  The record drops it when a read of the pane shows no stop.
  Reading the same stopped pane again, after it scrolls or after a resume it has not shown yet, adds nothing.
  A stop after a new prompt is a new one, even when the resume and the second error both come between two reads.
  A retired agent's record moves to its new name, and a new agent of the name starts with none.
- `board-lock`: A board state write that breaks a lock its holder left behind writes `board-lock <lock> stale (pid <p>, swarm.sh <command>)`, its target the lock's folder and `<command>` the subcommand and arguments the holder ran.
  A lock is broken when its holder's pid no longer runs, or when it has no holder file and is older than the write's wait.
  In the second case the outcome is `stale (no holder)`.
  A holder file that names no command, as one an older swarm.sh wrote, gives `stale (pid <p>)`.
  `board-lock` is no command of its own: the write that broke the lock logs its own line too.
- `close`: A `close` that ends a build with no open or merged PR on `story/<slug>` writes `idle-no-pr`, unless its cause is `stalled`, `paused`, `cleared-on-error` or `impossible`; the waits on that builder write none, so one stuck builder is one incident.
  A close of a story under the lead's hold (`hold --lead`) writes none either.
  A `close` with a cause is logged the same way as a `tell` (below), as `close:<cause>`, and one with no cause as plain `close`.
  A close with an unknown cause is refused and logged as plain `close`, and the word that was given never reaches the log.
  The `close` that hands its story to the lead writes one more line of its own (§ Model and effort).
- `close-when-idle`: When a merge's reconcile retires the story's review agent in its own pane, the waiter that later closes the pane writes one `close-when-idle review-<slug>` line.
  Its outcome is `closed (pane <pane>)`, or `left open: <why>` when the agent was still not idle, or the merge still running, after the waiter's limit.
  A `swarm.sh review` that hands a PR to the user from the review agent's own pane, under `merge = human` with no HLD `merge` grant, retires the agent too, and its waiter writes the same line.
  A `merge --board` that lands an epic's Finish PR starts the same waiter for the epic's conductor, which logs `close-when-idle conduct-<epic>` the same way; its `left open:` also says when the lead had not yet tried collect's close.
- `codex-review`: When `codex-review` retries codex after a rate limit, it writes a `codex-retry` line, not a second incident: target `codex-<story>` (`codex-<base>` with no `SWARM_STORY`), outcome `rate limit: retrying in <N> s`, and the same tail as its `codex-limit` incident ([§ Building](reference-building.md#building)).
- `doctor`: `swarm.sh doctor --asked-file <file>` writes one line when it records that the user saw the test notification.
  Its target is `-`, its outcome `confirmed`, and its `asked=` field holds the user's words, query-escaped.
  One it refuses writes none, and neither does a plain `swarm.sh doctor`.
- `drive`: Each step a tick of the drive runs (each `wait --lead` poll's, [reference-lead.md § The lead](reference-lead.md#the-lead)) writes one line: command `drive`, target the step's form (`close`, `tell`, `finish`, `review`, `step-up` or `tidy`), outcome `ok` or `failed`.
  It carries `on=<what it acted on>` when the step names a conductor, epic or story, and `exit=<code>` when the step's command exited non-zero.
  A wake writes a `drive tell started` line too, before its tell runs, so a tick killed while the note lands sends no second one.
  Each `drive tell` line carries `stories=<slug>[,<slug>...]`, the stories the conductor could start, which the next ticks compare before they wake it again.
  A step-up resume writes a `drive step-up started` line before it runs, so a tick killed in one still counts it.
  A conductor start writes target `conduct`, with `on=<epic>`, and `swarm.sh conduct` writes its own `conduct` line too.
  The merge that follows a held review pass's review writes a line with target `merge` too; when that review failed, the merge does not run and writes none.
  The step's own `swarm.sh` command (`close`, `tell`, `finish`, `review`, `step-up`, `tidy`) logs its own line as any command does, and the tick's `reconcile` and `unblock` a line per item they move.
- `go-cache-trim`: `swarm.sh tidy --yes` in swarm-dev's own repo writes one when Go's build cache was over `go_cache_gb`, or the disk nearly full ([reference-models.md § Settings](reference-models.md#settings)).
  Its target is `-`, and its outcome is the line tidy printed: the cache's size and folder, why it trimmed, and how much it freed or that nothing could go.
  Its tail is `version=` alone.
  A tidy that had no cause to trim writes none, and nor does one stopped during the trim.
- `hold`: `swarm.sh hold <slug> <why>`, a conductor's, writes one `hold` line, target the slug, outcome `ok (<why>)`.
  `hold --lead <slug> <why>` writes one with outcome `lead (<why>)`, and `hold --release <slug>` one with outcome `released`.
  The slug of the lead's two is a story's, or that of an active epic with no story.
  A story or epic is under the lead's hold while its last `lead` or `released` line is a `lead` one, so a conductor's `ok` line never lifts it.
  The last-line read for a reopen skips the lead's two kinds, so a lead hold drops no reopen mark.
- `incident`: Something that went wrong is an `incident` line, its outcome `<kind>: <detail>`, which `flow`'s `incidents` section counts.
  An incident on an agent (`api-error`, `model-error`, `auto-denied`, `stalled`, `wait-timeout`, `login`, `stale-blocked`, `sign-blocked`, `sign-clear`, `idle-no-pr`, `codex-limit`, `codex-unreachable`) ends in a `slug=<slug> role=<role>` tail.
  `role=` is the agent's role in `.swarm/agents.tsv`, and is absent when the agent has no line there.
  `slug=` is the story the command was working on.
  Where the command knows only the agent's name, the slug comes from the name.
  A builder's name (an agent with a building role, or a name a story on the board has) is the slug, and `review-<slug>` and `conduct-<epic>` give what follows the prefix.
  It is absent for any other agent, for the backlog's conductor, and for a name of 32 characters, which may have been cut short.
  An agent name gets an `s` in front when its slug starts with a digit, so a builder named `s<digit>…` gets `slug=` only when the board holds a story under exactly one of the two names, with or without the `s`.
  A `-done<N>` name reads as the name before it when it is under 32 characters.
  A longer one may hold a cut name, so it gets neither `slug=` nor `role=`.
  `codex-limit` and `codex-unreachable` take their slug from `SWARM_STORY` and their role from the agent running `codex-review`.
  The stall rule skips incident lines as it skips nudges and resumes.
- `intervene`: `swarm.sh intervene <kind> <cause> "<one line>"` writes an incident with target `-` and the outcome `<kind>: <line>`, for each time a person had to step in: `lead-hand` when the lead did by hand what a command should have, `user-caught` when the user found a problem first.
  The cause says why they stepped in.
  It is one of `Causes` in `internal/intervene/intervene.go` and goes in the field `cause=<cause>`.
  Any other kind or cause, an empty line, or an events.tsv it cannot write fails and writes nothing, and an unknown cause's error lists the causes.
  So does the old form with no cause, `swarm.sh intervene <kind> "<one line>"`.
  `flow`'s `incidents` section sets the `user-caught` lines beside what the swarm noticed first ([who noticed first](#flow-and-features)).
- `lead`: `swarm.sh lead` writes one line, target the session's id, each time the lead moves: outcome `took` when no session led, `took-over <old id>` when it took the lead from another session, and `rekeyed <old id>` when the lead's own process claimed under a new id.
  A call that does not move the lead (the lead already, a superseded session, an agent, no board, no session id or a lead file it cannot read) logs nothing.
  Neither does the claim of a background session while another session leads.
  `swarm.sh lead --take-back` writes outcome `took-back <old id>` when it takes the lead back from another session, and `took` on an empty file.
- `lead-stop`: The lead's Stop hook (`hooks/lead-stop.sh`) writes a `lead-stop` line for each verdict, target the step `next` named and outcome `blocked` or `allowed`, with `role=lead` and `version=`.
  In a session the lead file marks superseded, the target is `superseded` and the outcome `allowed` ([the lead](reference-lead.md#the-lead)).
- `lead-woken`: `wait --lead` writes one line for each line it wakes the lead with, target the word the line names and outcome `ok (<kind>)`, the kind being the line's text before its first `: `.
  `swarm.sh next` writes one too when it prints its `no-wait:` line, target `-` and outcome `ok (no-wait)`, once for each time the watch stopped.
  When it cannot write the event, `next` still prints its line and says why on stderr.
- `merge`: `merge` writes all its own lines, under the story's or epic's slug (the PR URL with `--board` or `--lead`, or before it knows the item):
  a refusal is one `merge` line saying why, and nothing else (a hold for the user, `held: ...`, ends in a `hold=` field: `hold=protected` for a protected path, `hold=money` for a `costs:` line, and `hold=dropped-lines` when the PR's own merges of the base dropped base lines or could not be checked for them; no other refusal has a `hold=` field);
  a hold for a review the repo requires ends in `hold=review` (§ Merging);
  each merge of the base into the PR's branch is one `merge base-merged <new head> from <old head>` line, before the `merge ok` or the refusal that follows it, or `merge merged elsewhere` when the PR merged during the wait, by another `swarm.sh merge` or by hand (§ Merging);
  a merge of the base that `merge` made itself, keeping both sides of a list-file conflict, has a `merge base-resolved <new head>` line just before its `base-merged` line;
  a `--lead` PR gets one `merge lead PR: no story or epic lists <PR URL>, so it merges as the lead's own` line, with no field, before its holds' lines and `merge ok`;
  a `--asked-file` PR that no story or epic lists gets one `merge asked: no story or epic lists <PR URL>, lifted on the user's words` line, under the URL and with no `hold=` field, before its holds' lines and `merge ok`;
  a story PR that changes a protected path, under `merge_protected = on`, gets one `merge protected path: <path>, merged under merge_protected = on` line, with no field, before the `merge ok` or the refusal that follows it;
  a PR whose story, or a story it stacks on, has a `costs:` line, under `merge_costs = on`, gets one `merge costs: <slug> has costs: <value>, merged under merge_costs = on` line under the item merged, never under a stacked parent the line names, with no field, before the `merge ok` or the refusal that follows it;
  a `--board` PR that changes a `costs:` line, under `merge_costs = on`, gets one `merge costs: <PR URL> changes a costs: line in <path>, merged under merge_costs = on` line, with no field, in the same place;
  a PR that no HLD grant covers, on a `merge --asked-file` run under `merge = human`, gets one `merge asked: <slug> has no merge grant it could read under merge = human, lifted on the user's words` line (the PR's URL in place of `<slug>` when no story or epic lists it), with no `hold=` field, before the `merge ok` or the refusal that follows it;
  a PR that `gh pr merge` ran on but that never reads as merged is one `merge unconfirmed (<state>)` line;
  otherwise `merge ok`, then `main-ci` with `ok`, `red <checks>`, `timeout (<what it waited on>)` or `error <why>` (a red one followed by `main-red`, target the merge commit, outcome its repo, base and checks; an ok one that clears a red main of that repo and base by `main-green`, outcome its repo, base and the red commit it clears, and a `fix-main` line, outcome `retired: <why>`, for each unstarted fix-main story that retires), then reconcile's lines.
  Under `merge_protected = code`, the protected-path line ends `merged under merge_protected = code` instead.
  A `merge --asked-file` run that goes past a hold gets one `merge asked: <slug> costs money, lifted on the user's words` line, or one `merge asked: <slug> changes <path>, a protected path, lifted on the user's words` line, in place of the setting's line, with no `hold=` field, before the `merge ok` or the refusal that follows it.
  For a PR that no story or epic lists, the protected-path line is under the PR's URL and names it in place of `<slug>`.
  A story's merge that left its wait to a newer merge (§ Merging) logs `main-ci` with `covered by <short sha> (PR #<n>)`, naming that merge's commit and PR.
  A merge through a merge queue whose own run stands for CI on the base (§ Merging) logs `main-ci` with `ok (queue run on <short sha>)`, a green main.
  Before an ok `main-ci` comes a `flake` line for each run whose rerun went green, outcome `<jobs> <run URL>: <FAIL lines>`, a record that no command reads yet.
  Through a merge queue (§ Merging) it is the same `merge ok`, `main-ci` and reconcile lines, or a single line: `merge dequeued (<reason>): <checks>`, `merge closed while queued`, `merge the head is <sha>, not <sha>, the head that was checked; ...`, `merge gh pr merge --auto failed: <error>`, `merge could not read whether <base> has a merge queue: <error>`, or `merge unconfirmed (<why>)` for a timeout (`timeout (<what it waited on>)`), an error, a PR never read as queued, or a merge with no merge commit.
  A dequeue that was a flake (§ Merging) logs `merge requeued (flake: <tests>)` first, then the lines of its second run through the queue.
  A PR that conflicts with its base while it has no queue entry logs `merge #<pr> conflicts with <base> (GitHub reads it DIRTY), ...`, the refusal that has the builder merge the base in.
  When `merge` resolves that conflict, or one the queue dropped the PR for, it logs the `merge base-resolved` and `merge base-merged` lines in its place, then the lines of the new head's run through the queue.
  A merge at a head other than the checked one is `merge merged at head <sha>, not <sha>, ...` and then reconcile's lines.
  A `--release` that finds other PRs in the queue logs one line, `merge --release: the merge queue on <base> holds #<n>, so #<pr> was not enqueued: ...`, under the PR's URL.
  Each `merge` line of a `merge --asked-file` run ends in an `asked=` field: `asked=<the user's words, query-escaped>`.
- merge guard: The plugin's merge guard (§ Merging) writes an `incident` line, target `-` and outcome `merge-blocked: <form>` or `guard-blocked: <form>`, for each call it blocks.
  A swarm agent's call (`SWARM_AGENT` set) adds the fields `slug=` and `role=`.
  The role comes from `.swarm/agents.tsv`.
  The slug follows the rule for incident lines above as far as the guard can without the board.
  An agent with a building role has its whole name as the slug.
  A `review-<slug>` or `conduct-<epic>` name gives what follows the prefix when its role is review or conduct, or unknown (no line in agents.tsv, or a file the guard cannot read).
  The backlog's conductor gets none, and so does an agent with any other role.
  With the role unknown, any other name is the slug, as a builder's is.
  A name of 32 characters, which may have been cut, and an `s<digit>…` name, which only the board can settle, get no `slug=`.
  Every line adds `version=`, the plugin's version from its `.claude-plugin/plugin.json`.
  A field the guard cannot read is left out, and a failed read or write never changes its verdict.
  None of the hooks that write lines (this one, `lead-stop` and `prompt-hook`) writes to the checkout the tests run from (`SWARM_FORBID_PROJECT`), or to a worktree of it.
- `outside-check`, target `-`: `_outside-check`, the check of one project that the job runs, writes one line when it showed the user a notification, with outcome `ok (<what> <how many>, ...)`, such as `ok (lead-quiet 1, waits 12)`.
  `lead-gone` is a lead whose session has ended, `lead-quiet` a lead that does nothing, and `waits` the things that newly wait on the user.
  A run that showed none writes no line ([the outside check's reads](reference-lead.md#the-lead)).
- `outside-check`: `swarm.sh outside-check` writes one line for each run, target `--install` or `--remove`, outcome `ok` or why it stopped ([The outside check](running.md#the-outside-check)).
  The line of an `--install` that read the user's yes ends in `asked=<the user's words, query-escaped>`, whether or not the job then went in.
- `pane-closed`: A `pane-closed` line records a pane `swarm.sh` closed.
  It is not a command of its own.
  Its target is the agent name the pane was closed under, or `-` when its tab record names none, and its outcome is `ok`.
  Its tail is `pane=<pane id>`, then `slug=` and `role=` as on an incident line.
  They are read from the name the pane's tab record held, which is never cut, so a name of 32 characters or more keeps its slug.
  A retired `<name>-done` reads the name it had before.
  When `swarm.sh` retires an agent, it keeps that name in `.swarm/retired.tsv`, one line per retirement: the pane, the new name and the old one.
  A close writes one line for a pane it closes by itself, and one for each pane in the tab record of a tab it closes.
  That covers `close`, by an agent's name or by a tab's label (a conductor's epic tab, tabs that share a label), the same closes inside `merge`, `reconcile` and `step-up`, and the pane of a review agent's start that went wrong.
  A tab record's `conductor` line is logged under its conductor's name.
  `tidy --yes` writes one line for each pane it closes.
  A pane herdr could not close gets no line.
  When herdr answers a pane close with `pane_not_found`, the pane is already gone: the close drops it from its tab record, logs it as it logs a pane it closed, and says it was gone.
  Nor does a pane in a closed tab that no tab record holds, or a pane closed after a failed `restart` or a failed start of any agent but a review agent.
  The stall rule does not count a `pane-closed` line as a sign of life.
  `unblock --startable`, `hold` and a conductor's check for work left skip it when they read a story's last line for a reopen.
- `prompt-hook`: While the file `.swarm/lead/prompt-log` is there, the lead's prompt hook (`hooks/user-caught-reminder.sh`) writes one line for each `UserPromptSubmit` and `UserPromptExpansion` event in the lead's session ([the prompt log](reference-lead.md#the-lead)).
  Its target is the event's name and its outcome is `ok`.
  Its tail is `id=<the prompt's id> keys=<name>,<name>,...`, then `version=`.
  `id=` is the input's `prompt_id`, or `-` when there is none or it is not 1 to 64 letters, digits, `_` and `-`.
  `keys=` is the names of the input's top-level keys, sorted, with `-` for a name that is not of that form.
  No other value of the input is in the line.
  Its pane is always `-`, since a prompt is no work of the lead's and the checks for a quiet lead count the lines from its pane.
- `reap`: A `reap` line records something swarm-dev killed for running too long.
  Its target is what was killed and its outcome says why.
  `codex-review` writes one when `codex_minutes` runs out, with target `codex-<story>` (`codex-<base>` with no `SWARM_STORY`) and the outcome `timed out after <N> min`.
  It takes the incidents' tail.
  Its `slug=` is `SWARM_STORY`, absent when that is unset, and its `role=` that of the agent running it.
  Its own `codex-review` line carries the same `slug=` and `role=`, and `codex=`, how the run ended: `reviewed` (codex reviewed), `fallback`, `skipped` or `failed` (codex exited non-zero with no limit, timeout or unreachable output); flow's `reviewers` section reads it.
  With `codex = off`, every run says `codex=off`: it started no codex.
  A run says `codex=prompted` when codex asked for approval or input and so reviewed nothing.
  A run that reviewed (`codex=reviewed` or `fallback`) also says `findings=<n>`: how many finding lines (`- [P<0-3>] ...`) the review printed, or `-` when its output could not be read; `wait --lead`'s `unpushed:` line reads `findings=0` as a clean round.
  A codex that finishes in time writes no `reap` line.
  Only `codex-review` writes it.
  A fallback reviewer, or its agent when it writes no findings in time, is killed with no `reap` line, so the count is not every kill.
- `reconcile`: `reconcile` writes a line per item it moves.
  `reconcile` writes one, target `-` and outcome `pull-failed: <files>`, when changed tracked files stop its pull (§ Merging), once while the same stop lasts, and one with outcome `key-dropped: <file> <key>: <yours> -> <theirs>` for each uncommitted `status` or `prs` its pull replaced.
  `pull-failed` and `key-dropped` have target `-` and no `role=`.
  They get `slug=` only when the line names one story file.
  For a story whose PR closed unmerged, it writes `ok (combined into #<n>)` when the closer marked the PR combined ([reference-lead.md § Commands](reference-lead.md#commands)).
  It writes `skipped (combined read failed)` when it could not read whether the closer did, and that line moves nothing.
- `request`: `swarm.sh request` writes one line for each run, target `-`, outcome `ok` or why it stopped.
  The line names no verb and no file, since the user's words may have been typed in the place of either.
- `review`: Review lines carry the round in their tail (below).
  A `review` has `verdict=pass` when it succeeds and `verdict=held` when it is refused `held:`; a story's also has `round=`.
  A `review --head` that succeeds can write a line before its own: `decline-only <slug> ok (round N)`.
  It writes one when review round N sent the builder findings and the PR's head is still the one that round started on, as `.swarm/reviews/<slug>.head` and the round's findings file record it.
  A head a wording recheck passed is not that one.
  The line means the builder declined every finding and pushed nothing.
  It has `round=N verdict=decline-only`, and so does the `review` line after it.
  A `review --head` that succeeds also writes `review-finished <slug>`, outcome `ok`, just before its own line; a review refused `held:` writes none.
  It has the same fields and `head=`, the sha `--head` gave, so a second run on that head can be told from a review of a new one.
  A line an older version wrote has no `head=`.
  A `review --head` that takes a green head adding only git's own clean merges of the base to the reviewed one, and is not held, writes `base-accepted <slug>`, outcome `<new head> from <reviewed head>`, once per such PR, before its own line.
  It writes the same line for a head whose review carried: one whose merges of the base leave the PR's own diff as it was.
  Neither `decline-only`, `review-finished` nor `base-accepted` is a command of its own.
- `review-agent`: A `review-agent` start and a `review-agent:next` line (outcome `ok (round N)`) have `round=`, the round each starts.
  A round ends with one of four verdicts in `verdict=`, beside its `round=`.
- `status`: `status` and `next` log their run times to a file of their own (the run-times log, below).
- `step-up`: A step-up for a stall logs its `escalate` line, `ok (stalled: <from> -> <to>)`, with the same three fields as the `stalled` line of `wait --stall` (below).
  A step-up the wait's stall started logs the values the wait read, so again all `0`.
  A `swarm.sh step-up <slug> stalled` run any other way (by hand, say) reads them fresh before it closes the builder, and a `1` there means the builder was still working.
  In Goal 3's bar (`flow incidents`, § Flow and features), a `1` therefore comes only from a step-up run outside the wait.
- `story`: A `story` that starts an `escalate` build writes one more line of its own (§ Model and effort).
- `tell`: A `tell` is logged as `tell:<kind>` with the slug as its target, or as plain `tell` when the kind is missing or wrong.
  One that reached the builder counts as a swarm action on the story.
  The stall rule skips `tell:nudge`, since it is a nudge too, and any tell that ended other than `ok`, since it never reached the builder.
  It also skips `tell:note`: a note the lead leaves a conductor says nothing about whether the conductor is working.
  A tell refused because of the state it read has `state=` in its outcome's tail.
  The value is `none` when no agent this project started holds the name, or `gone` when its Claude session has ended.
  Older lines also have `unknown`, `herdr:unknown`, `waiting:<what>` (what the agent waits on, with its spaces made `_`) and `herdr:blocked`: a tell that reads one of those is now queued, and its `queued:` line names the state.
  Any other status herdr gives is logged as `herdr:<status>`, the status a `could not reach` refusal names.
  A tell refused before it read a state (a bad kind, a missing file, herdr could not list its agents) or on its queue's lock has no `state=`.
  Neither has a tell that was sent, queued or replaced.
  A findings `tell` that counts as a round has `verdict=findings`: its `ok` line, a failure that says herdr sent it the brief, and the refusal that says it was stepped up with the findings in its handover brief.
  With `goal` on, a findings tell whose goal step fails after the send has it on its `ok` line, not on its failure line.
  A tell that was never sent, or that a top-rung hold stopped, has none.
  A hold on the ladder's top rung writes `review-finished` with `verdict=held` and the round whose findings it held.
  `tell` writes `stale-blocked` when herdr refused a tell as blocked though the agent's pane read clear, so `tell` reported the agent idle to herdr.
- `unblock`: `unblock` writes a line per item it moves.
- `wait`: `wait` logs each nudge it sends as `nudge <agent>` and each API-error resume as `resume <agent>`.
  `wait` writes two kinds: `wait-timeout` when its wait runs out (not when herdr's wait fails sooner, not for a `wait --until-report` hour that it waits again, and not while the agent is still working: its session `busy`, or, for an agent herdr answers for, herdr's `working`), and `login` when it returns `auth`, once per expired login: a second wait adds none, and a `tell` (the resume after the `/login`) starts a new one.
  A `wait-timeout` carries `activity=` when the agent made no progress during the wait: no commit or edit in its story's worktree and no assistant message or tool line in its session log since the wait began.
  Its value names what was still running when the wait ran out, comma-joined: `bg` (a background task of the session), `test` (a test suite in its pane), `sign` (work its signer cannot sign), or `none`.
  With progress, the line has no `activity=`.
  A `wait` that times out with no progress writes `sign-blocked` and `sign-clear` too, as it reads `activity=`.
  With `wake_action_floor` on, a conductor's `wait` logs `wake-held <conductor>` with `reason=wait:busy` when it held a busy end and the hold ran out ([reference-models.md § Settings](reference-models.md#settings)).
- `wait --lead`: `wait --lead` logs each Enter it sends an unsent brief as `resend <agent>`.
- `wait --stall`: `wait --stall` writes `sign-blocked` when a builder it would otherwise call stalled, with no sign of life for under 3 times `stall_minutes`, cannot sign its uncommitted work, and `sign-clear` when that builder can sign again.
  Each is written once per change of state ([§ Building](reference-building.md#building)).
  Neither ends a login episode.
  `wait --stall` writes `stalled` when a builder shows no sign of life for `stall_minutes`.
  The line carries three inputs: `bg=` (a background task of its session), `test=` (a test suite in its pane) and `sign=` (work its signer cannot sign), each `1` when it read so.
  The wait calls a builder stalled only when all three read `0`, so its line always has `bg=0 test=0 sign=0`.
- `wait-pr`: `wait-pr` logs `first-green <slug>` the first time a PR on `story/<slug>` is green, once per PR, even when two waits on it go green at once (a PR on any other branch logs none).
- `watch`: A conductor's `watch` (`--epic` or `--backlog`) logs `pr-opened <slug>` when it says a story PR opened (the lead's bare `watch` logs none).
  With `wake_action_floor` on, it logs `wake-held <conductor>` when it held the line it found ([reference-models.md § Settings](reference-models.md#settings)).

The log is local to the machine and append-only, holds names and paths but never a brief's or a message's contents, and a write that fails never fails the command.
The outcome field is the one place free text gets in: the reason given to a `reset` or `drop`, the answer given to `dialog`, the PR URLs a `review` names (`ok (<PR URLs>)`), and the first line of a failed command's error.
An `asked=` field is the one exception to both: it holds the words the user typed, query-escaped. The list below names each command that passes one.

The outcome field can end in a tail of `key=value` fields, for example
`ok (round 2) ~~ round=2 verdict=pass`. The separator is ` ~~ ` (a space, two tildes, a space),
`Sep` in `internal/events`. Every line that package writes has a tail that ends in
`version=`, the installed plugin's version from its `.claude-plugin/plugin.json`, read once per
process. When that file cannot be read, the line has no `version=` and the command still succeeds.
Callers can pass fields of their own, which come before `version=`:

- `codex-review` passes `slug=`, `role=` and `codex=` on its own line.
- `decline-only` passes `round=` and `verdict=`.
- `doctor` passes `asked=` on its `confirmed` line.
- `drive` passes `on=` and, when the step's command exited non-zero, `exit=`.
- `first-green` passes `sha=`.
- The incident lines above pass `slug=` and `role=`.
- `intervene` passes `cause=`.
- `merge` passes `hold=` on its held lines.
- `merge` passes `asked=` on every `merge` line of a `--asked-file` run, after any `hold=`.
- `outside-check` passes `asked=` on the line of an `--install` that read the user's yes.
- `pane-closed` passes `pane=`, `slug=` and `role=`.
- `pr-opened` passes `url=`.
- `prompt-hook` passes `id=` and `keys=`.
- The reap lines above pass `slug=` and `role=`.
- `review-finished` passes `round=`, `verdict=` and, from a `review --head`, `head=` (the sha `--head` gave).
- `wake-held` passes `reason=` (the held line's reason) and `seconds=` (how long the watch or wait held it).

A logged command's fields come from two places, in this order: the ones its command line gives before
it runs (`internal/cmdevent`), then the ones it keeps while it runs (`eventFields` in
`cmd/swarm/frame.go`). `eventFields` turns whitespace in a value into `_`, and an empty value into `-`.
The two hooks that write events.tsv themselves, the merge guard and the lead's Stop hook, write the same
tail. The appender (`internal/events`) first takes every separator out of the outcome text: each one
becomes a space. It also drops a trailing ` ~~`, which the tail's separator would complete, and
then any trailing spaces. That way the first separator in the field is always where the tail starts,
and an outcome that ends in one is written without it. Fields are separated by spaces. A key is
lowercase letters and `_`. A value is not empty and holds no whitespace.
A pair that breaks these rules is left out, with a warning on stderr, and the line is still written
with the valid pairs. Readers strip the tail with `Outcome` in `internal/eventsoutcome`, and `Fields`
there returns the fields. Rows written before the tail existed have none, and `Outcome` returns their
outcome unchanged.

**The run-times log.** Each `status` and `next` run appends one row to
`.swarm/run-times.tsv`: when it started (UTC), the command, the seconds it took (to the millisecond)
and the 1-minute load average at its start (`-` when the system gives none). Nothing else writes
there: `_step`, which the lead's stop hook runs, and the polls of `wait --lead` read the board as
`next` does but log no row. A `swarm.sh` run under a timed one logs none, so a run is one row. A run
that fails logs none, nor does a project with no `.swarm/` yet. A load read or a write that fails
never fails the command. Rows a log holds from before `dash` was deleted count nowhere. `flow`'s `run_times` section reads it.

**The notified record.** `.swarm/notified.tsv` lists what the user was shown as a desktop notification, so each wait notifies once.
`swarm.sh wait --lead` writes it ([running.md § Notifications](running.md#notifications)).
So does `swarm.sh _outside-check` ([running.md § What the outside check sends](running.md#what-the-outside-check-sends)).
`swarm.sh doctor` writes its `test` and `yes` rows ([running.md § doctor](running.md#doctor)).
Each row is tab-separated: its name, then the time it was written (UTC).

- `failed`: the last notification that could not be shown. None is tried for 5 minutes after it.
- `group`: the last notification that held an item of the kinds that are grouped.
- `held`: an item held back because its check says it does not wait on the user yet. It is asked about again after 5 minutes.
- `lead-gone:<session>:<pid>`: the lead of this session was found gone, and when. The next check that still finds it gone notifies the user. One that finds it alive drops the row. `swarm.sh _outside-check` writes it.
- `sent`: an item that was in a notification.
- `test`: the last test notification `swarm.sh doctor` sent.
- `yes`: when the user said they saw the test. With it there, `swarm.sh doctor` sends no more.

A `held` or `sent` row ends with what makes the item one wait: its kind, its slug, its link, and the PR's head or the time a question, a login's refusal of a build or the lead's stop began.
For the lead's stop, the slug is its session and the link its pid.
For a login that stopped a build, the slug is the login and the link its exit.
The link of a PR known only by its branch is that branch.
It holds no other text of the item.
An item that leaves the list loses its row, so one that comes back notifies again.
Two senders take turns through `.swarm/notified.lock`.
A sender killed between its notification and its record shows that notification once more.
A handover leaves the file behind.

**The login check's time.** `.swarm/logins.checked` holds when a poll of `swarm.sh wait --lead` last checked the logins in `.swarm/logins` again (UTC).
The next poll to check them waits until a minute after it, in a new run of `wait --lead` too ([reference-lead.md](reference-lead.md#the-lead)).

**The last-run file.** `$HOME/.swarm/outside-check/ran` says how the last run of the scheduler's check went.
`_outside-run`, the entry the scheduler's job runs every 5 minutes, writes it as each run ends.
`swarm.sh outside-check --install` installs that job ([The outside check](running.md#the-outside-check)).
Its first line holds two times (UTC), parted by a tab: when the last run began, and when the last whole run ended, or `none`.
A whole run is one in which each listed project had its turn, whatever it gave.
A run that was cut, or that found no installed version or could not read the list, keeps the time of the whole run before it.
Each line after that is one thing the run could not check, and why:

- `<project>: could not be read: <why>`: its check failed, or ran past 42 seconds.
- `<project>: gone: no such folder` or `<project>: no swarm config there`: the list names a folder with no project in it.
- `<project>: not done when the run was cut`: its check had not ended by then.
- `no project is listed yet: ...` or `no list of projects: ...`: there was nothing to check.
- `the installed version of <plugin> was not found: <why>`: no check was started.
- `the list of projects could not be read: <why>`: no check was started.
- `the run was cut after 45s`: something held it, such as a folder that does not answer.
- `<binary> recorded no run`: the installed version's binary ended without writing the file.

`swarm.sh outcomes [--since YYYY-MM-DD]` joins the logs per build. It prints one TSV row for each
builder in `.swarm/agents.tsv` with the story's slug, kind and risk, the model and effort, the cost
and tokens from the session's own log, the tells it took by kind (`tells_findings`, `tells_nudge`, `tells_resume`; a bare `tell` from older logs counts as findings, and a refused tell, which never reached it, is not counted) and its `close` lines in this log (any cause), the findings logged
against its PR, the PR and its state from `gh`, and which attempt at the story it was. Then come
`started` (the first timestamp in the session log, in UTC, or empty with no log), the tokens by type
(`tokens_input`, `tokens_cache_write`, `tokens_cache_read` and `tokens_output`, which add up to
`tokens`), `close_cause` (the cause on the build's last close, empty for a plain `close`), and when
each escalation step was logged: `escalate_at`, `dialog_at` with `dialog` (`accepted` or `dismissed`,
otherwise empty), `escalated_at`, `reset_at` and `drop_at`. The reason given to a reset or drop is
never printed. After those: `epic` (the story's `epic:`), `merged_at` (when the build's PR merged),
`story_merged` (`true` on every row of a story when any of its PRs merged, `false` when `gh` found
none merged, and empty when that is unknown: the story is gone, it names no repo here, or `gh`
failed), `findings_declined`, and `findings_fixed_by` and `findings_declined_by`, which count each by
reviewer as `<reviewer>:<n>` pairs in name order (`unknown` for rows logged before the reviewer
column). Four more columns come from `gh`: `pr_created_at` (UTC), `start_to_pr_min` (minutes from
`started` to `pr_created_at`, empty when the build started after its PR already existed, as a retry
does), `pr_to_merge_min` (minutes from `pr_created_at` to `merged_at`), and `main_merges`, the
commits on the PR whose headline merges the base branch into it (`Merge origin/main into …`,
`Merge branch 'main' into …`, `Merge remote-tracking branch 'origin/main' into …`). Each is empty
when its inputs are. `pr_created_at`, `pr_to_merge_min` and `main_merges` describe the PR, not the
build, so they repeat on every build that shares it: count a retried PR once when you sum or average them. Last
come `subagent_cost_usd`, the estimated cost of the builder's subagents, `subagent_cost_by_model`,
the same cost split by model as `<model>:<usd>` pairs joined by commas (`haiku:1.00,opus:2.00`, with
`other` for a model that has no price), and
`subagent_tokens`, their tokens of every type. A
subagent turn is one with `parent_tool_use_id` or `isSidechain` set in the builder's session log, or any
turn in the `subagents/*.jsonl` logs in the folder named after the session, next to its log. `cost_usd`
and the tokens columns count the builder's own turns only, so `cost_usd` plus `subagent_cost_usd` is
the whole build. The subagent columns are empty when there is no session log. When only the copy
`close` keeps of a deleted log is left, they count the subagent turns inside that log alone: the copy
leaves out the `subagents/` logs beside it. After them come five columns that split the minutes
from `started` to `merged_at` into phases: `building_min`, `ci_min` (a check
on the PR's head was running), `review_wait_min` (from `pr_created_at` to the first `review`
event after it, which hands the PR to the merger, or to the merge), `fixing_min` (from each
`tell:findings` logged between `pr_created_at` and the merge to whichever comes first: the PR's
next commit (a commit that merges the base in does not count), the next check start, `review` or
`tell:findings` event, or the merge) and
`merge_wait_min` (from that first `review` event to the merge). A `review` event, of the story or
of its epic (`swarm.sh review <epic> <PRs>`), counts for the PRs it names in its outcome. One logged
before reviews named their PRs (a bare `ok`) counts for its story's PR when exactly one was open then. Where two phases cover the same
minute, the higher one takes it: fixing, then CI, then review wait, then merge wait; a minute none
covers is building. The five add up to the whole minutes from `started` to `merged_at`, and are
empty when either is missing. The events are those of every build of the story, so a retry's tells
count in the first build's minutes too, and the first build's in the retry's; a tell on an earlier,
abandoned PR is not counted, as it came before this PR was created. `gh` gives only the latest run of
each check on the PR's last head, so other CI counts as whichever phase lies under it. A check cancelled while
queued, which `gh` dates to the year 1, adds no CI. The four after `building_min` cover a PR's time
in review, from `pr_created_at` to the merge, so they add up to `pr_to_merge_min`.
The report's last column, `review_wait_spans` (after `green_to_review_min` below), lists the pieces of this split that went to review wait.
Each piece is `<from>-<to>` in whole minutes after `started`, and pieces are joined by `;`, as in `10-20;27-30;35-45`.
It and `review_wait_min` come from one split, so the pieces add up to `review_wait_min` to the minute.
It is empty where `review_wait_min` is empty, because the minutes could not be split, and where `review_wait_min` is 0, because no minute was review wait.
After the five phases comes
`rework`: 1 when a later fix reworked the build's merged PR and 0 when none did, as defined under `flow`'s `model_fit` section
(below). Any PR merged in the repo can be the fix, whether or not a build made it: `outcomes` lists
the repo's merged PRs once with `gh`, from the first merge day of the builds it judges to 8 days after
the last (`gh` dates in UTC, and a local 7th day can be the next day in UTC). It judges the PRs merged
from 7 days before `--since` on (`flow`'s `--since`, when `flow` runs it), so a 1 shows as soon as a fix
merges, while a 0 waits until 7 days after the merge. The cell is empty on a PR that never merged, on an
earlier build that shares the PR (so a reworked PR counts once), on a PR merged 7 days ago or less with
no fix yet, and where rework is unknown: a PR merged before that window, every PR when `gh` failed, and
a PR merged before the oldest PR of a `gh` list that came back 1000 long, whose fix the list may have
missed. A line on stderr names each of the last two cases. `outcomes` alone
computes rework; `flow`'s `model_fit` and `reviewers` sections read this column. The next column,
`held_min`, is on a story's first build alone: the minutes it sat ready and unstarted under the
conductor run the build started in, counted from the later of the run's start and the story's ready
time. The conductor is its epic's, or the backlog conductor (`conduct --backlog`) for a story with
no epic. The story became ready at its last `ok` `unblock` event, or commit on the board's default
branch that set its `status: ready` (a story added ready, or readied by hand), before the build. A
commit that set it `status: blocked` after that leaves no ready time. A run starts at an `ok`
`conduct` event and ends at the next one, at an `ok` close of the conductor, or when it wrote its
report, whichever comes first. The report's time is its file's (`.swarm/conduct-<epic>.report.md`)
until the next `conduct` removes the file; that `conduct` logs it first as a `report <epic>` line in
events.tsv, `ok (<UTC time>)`. A build that started after its run ended, or with no run, held 0.
`held_min` is empty when the build has no `started` or the story has no ready time by then, and on a
retry, whose own wait is not counted. After it, `ready_wait_min`, also on a first build alone, is the
whole wait from that ready time to the build's start, with or without a conductor running. A story
with no ready signal before its build started (it was readied only after) waited 0. Otherwise it is
empty where `held_min` is for want of a ready time. A step-up rung keeps attempts at 1, so it carries
its own `held_min` and `ready_wait_min`, timed to its own start; `flow`'s `time_in_state` counts each
story once, by its earliest build. Then `green_to_review_min` is the minutes from the
later of the PR's head going green and the PR opening to its next review round's start; § time_in_state below says how. A story the lead holds after an escalation (`kind: lead` with
`escalated_from:`) shows the kind it was built as. New columns only ever go on the end, so
`flow`, which reads them by name, and anything that cuts columns by position keep
working. The slug comes
from the session's worktree, because agents.tsv cuts names at 32 characters. Each build gets its own
PR: the last of the story's PRs that its session log names, so a retried story shows the first build's
closed PR beside the retry's merged one. A build whose log names none of them has no PR, and a build
with no log left gets the story's PR only when it has exactly one. A story that merged and
left the board is read from git history. If `gh` fails, the PR columns stay empty. Each finding counts
for one build: the latest build on its PR that started on or before the day it was logged, so a
retry that reuses a PR doesn't count the first build's findings again. It writes nothing.

After the rows and a blank line, `outcomes` lists the finding kinds that keep coming back: every kind
fixed (or escaped) on 3 or more distinct PRs in the last 30 days, today included, most PRs first, as
TSV with the columns `recurring prs_30d check check_merged before_30d since_30d`. A declined finding
does not count, and neither does a row whose date is impossible or in the future. Once a story that
names the kind in its front matter (`checks: <kind>`) has merged, which means it was deleted on the
default branch (`origin/HEAD`, or `HEAD` when there is none) and git still has it, `check` is its
slug and `check_merged` is the day of the commit on that branch that deleted it (the merge commit,
for a merged branch). `before_30d` is how many PRs the kind was fixed on in the 30 days before that
day, and `since_30d` the same for the 30 days from it, so you can see whether the check helped. Until
30 days have passed, `since_30d` reads `<n>/<days>d`, the days it covers so far: `1/3d` three days
after the merge is too soon to judge. With nothing recurring, the block is left out. `flow` and `review-yield` skip these lines.

Each `events.tsv` line counts for one build, so a retried story's tells and closes are split among
its builds. A line whose time does not parse counts for none. An escalation step goes by the order of the log. Each `escalate` opens a cycle for the
story's next escalate build in agents.tsv that has none yet. A later escalate build takes the cycle
instead when its session log started nearer this `escalate` than any other of the story's, and nearer
than that first build. So a build whose brief was never taken up (it logged no `escalate`) cannot take
its retry's cycle, and a build whose log is gone keeps its own. The cycle runs until the
story's next `reset`, `drop` or `escalate`, and every step logged in between belongs to that build.
If a step repeats in one cycle, the last one counts. A tell or close goes to the story's build that started last at or before it. A build whose
session log is gone starts at 00:00 local time on its agents.tsv day, converted to UTC.


`swarm.sh close` keeps the Claude session log of each agent it closes (every agent in a tab it closes), because Claude Code deletes those after
`cleanupPeriodDays` (30 by default) and they hold every tool call and the model of every turn. The log
is copied, gzip'd, to `.swarm/sessions/<date>-<agent>-<session>.jsonl.gz`, once per session; a codex
agent has none to keep, and neither has an agent whose name runs past 32 characters: `agents.tsv` keeps
only the cut name, whose newest session may be another agent's that is still running. Nothing is redacted, because a list of what to scrub misses whatever it
doesn't list, so the copy holds whatever the session held. The copy is readable by its owner only,
and `.swarm/` is git-ignored: the archive stays on the machine, and is never committed or uploaded.
Flow's `cost` section and `outcomes` read a session's live log while it exists and this copy once
Claude Code has deleted it, matching the copy on its session id, so their tokens, cost and slugs
outlast the 30 days. The stall rule and the goal check never read the copy: an archive is
no sign that an agent is alive.

## Flow and features

`swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]` prints the project's
numbers in sections, one per section in name order, each under a `## <name>` line:
`ci_health`, `cost`, `epic_totals`, `features`, `gh_calls`, `holds`, `idle_slots`, `incidents`, `lead_queue`, `merge_ins`, `merges`, `model_fit`, `panes`, `predictions`, `review_loops`, `reviewers`, `run_times`, `start_failures`, `tell_refusals`, `throughput` and `time_in_state`. Each section gets the window (`--since` and
`--until`, which must be real dates, and `--epic`), the log paths and the `outcomes` rows, and calls
`gh` itself if it needs to. A new section is a new file, so adding one changes neither `flow` nor
the others.
Each section is written in Go and has a marker, an empty file named `<name>` in bin/sections/flow/.
`flow` runs its sections in its own process, each under its `## <name>` line.
A section that fails prints `error: <name>: <message>` under its heading, or `error: <name>: exit <code>` when it fails with no message; the other sections still run, and `flow` exits 1.
Once one section spends gh's hourly rate limit, no section after it makes a gh call.
`flow` hands the limit between them through an empty file under `TMPDIR`, which it names in `SWARM_GH_STATE` and removes when the run ends.
So `flow` needs the swarm binary, as every command but `version` and `update` does; without one, it stops before any section runs.
Before it reads anything, `flow` reads GitHub's two budgets with one `gh api rate_limit`.
When either has under half its limit left, or the read fails, `flow` exits 1 and makes no other gh call; its line names the budget, what is left and the time it resets, or why the read failed.
The `outcomes` run inside `flow` reads the budget no more, and neither do the report reads of `next` and `status`.
`flow` writes nothing but its own gh calls' lines in `.swarm/gh-calls.tsv` and its cache (below), except that `merge_ins` may fetch a PR's head into its repo, and its `git merge-tree` writes the trees and blobs of each re-merge into the repo's object store. For one release, the old `cost`, `features` and `review-yield`
commands still run, and each prints which section now holds its numbers.

GitHub history that is finished never changes, so `flow`
reads it from `gh` once and keeps it in `.swarm/gh-cache/<owner>--<repo>/` (`internal/ghcache`),
one JSON file per record: a merged PR; a closed PR's commits and runs, once `gh` lists some runs and
none of them is still running; a completed run's jobs and earlier attempts; the `FAIL` and `TIMEOUT`
lines of a red attempt's log (never the whole log, and never an empty answer, which comes back while
GitHub is still archiving a log); a PR's `createdAt` and branch; the merged PRs `rework` searches,
for the last 120 days; and the repo's completed runs that the flaky tests read, for the last 90 days
(each kept for the window, if longer). An open PR and a run still in progress are read fresh every time. A closed PR that was not
merged can be reopened, so it is read again every time, and its commits and runs are read again
once its `updated_at` moves; records kept under an earlier `updated_at` are deleted then.

The two listings ask `gh` for the window while nothing is cached, then only for what is new, and the
window is served from the cache. Merged PRs are searched from a day before the newest cached one's
day, because GitHub's search can list a merge late. Runs are listed from three days before the
newest cached one's day, or from the oldest day with a run still running (a run queued for over a
day holds nothing), or from the window's start when that is later. A run listed again while a rerun
of it is running is dropped until the rerun ends. A rerun keeps its run's creation time, so a rerun
of a run created more than three days before the newest cached day is not seen. A runs listing
that GitHub cuts at 1000 (the newest) is listed again up to the oldest day it reached, until it is
whole; only a single day of more than 1000 runs is left out. What a cut listing leaves out (the
merged PRs before a cut list's oldest, or such a day of runs) is kept as the cache's hole, listed
again first on every run whose window reaches it, and every such run that finds it still cut says
so: a `flaky tests:` line, or `rework` unknown for the PRs merged before the cutoff. A file is written to a
temp file and renamed, so a parallel `flow` never reads half of one; one that cannot be read or
parsed is read from `gh` again and rewritten, and one that would not change is not written.
`--no-cache` reads nothing from the cache, `.swarm/outcomes-prs.tsv` included, and writes what `gh`
answers over it, so it also shows a rerun the cache missed.
It also shows a PR opened by hand for a story whose PRs outcomes kept, which no other run sees until that story's next build.
Setting `SWARM_GH_CACHE` empty turns the
cache off (the tests whose `gh` stub changes between runs do).

`swarm.sh wait-pr` and `swarm.sh watch` keep their CI reads in `.swarm/poll-cache/`
(the swarm binary's `_ci-gate` entry for wait-pr, and watch's own reads) for under one poll. Waits on one head share them, and so do watches on one
repo (the open-PR list and the check-run and status reads), and `swarm.sh next`'s `queued:` lines
share the check-run and status reads with them. Each file is one read's output, named by a
hash of the gh command and its output filter, and holding both and when the read started. A different
command never reads it, neither does the same path read with another filter, and a slow read is kept
as old as it is. A read is kept only once it parsed whole (for watch's own reads, once gh exited 0),
written to a temp file and renamed. While one wait, watch or `next` makes a read, a `.lock` file
holding its pid makes the others wait for the result instead of reading too. `next` waits only until
its report deadline (`SWARM_REPORT_SECONDS`, 30 s by default, counted from its start), which can come
before the 59 s it would otherwise wait; the read is then cut and named `ci_gate age` on its
`skipped:` line. A lock whose pid has exited, or one older than the waiting reader's max age (its
reader stopped, hung, or killed before it wrote its pid), no longer holds the others, and neither does any lock once a reader has waited its max age. Any file
in the directory older than 10 minutes is deleted whenever a read is kept.

watch keeps its open-PR list in the machine-wide `<root>/<host>/<login>-<c>/` in place of `.swarm/poll-cache/`, so watches from two boards share it under one gh host, login and config folder.
`<root>` is `SWARM_SHARED_CACHE`, else `$HOME/.swarm/poll-cache`; `<host>` is `GH_HOST`, else `github.com`; `<login>` is the `user:` of that host in gh's `hosts.yml`, and `<c>` the first 12 hex characters of the sha256 of gh's config folder.
Each level is made at 0700 and must be a folder of yours at 0700, not a symlink; otherwise, and while a gh token variable such as `GH_TOKEN` is set, the list stays in `.swarm/poll-cache/`.
The login is read on each list read, so after `gh auth switch` the next read goes to the new login's folder.
The check-run and status reads stay in `.swarm/poll-cache/`, which `next`'s `queued:` lines read.
`SWARM_SHARED_CACHE=` (set empty) turns the sharing off.

`swarm.sh next` keeps the reads it makes once per repo for its `queued:` and `unlisted:` lines (each repo's `gh repo view` of its origin and `gh pr list` of its open PRs, and the list of your own open PRs) in `.swarm/report-cache/` for 90 seconds.
By REST it keeps each page of the open list, and your login, in the same way, and never a PR's `mergeable`.
Its files have the same form as `.swarm/poll-cache/`'s, and are written by the swarm binary's `_report-reads` entry, which runs the repos' reads all at once, and by its `_report-read` entry.
A `next` within 90 seconds takes a kept answer instead of asking GitHub, even past its deadline.
Each read runs in a detached copy of the binary, so a read that `next`'s deadline cuts goes on until it ends or 90 seconds pass, and its answer is kept as if it had finished in time.
A failed read is never kept.
`SWARM_REPORT_CACHE_SECONDS` sets another time, and 0 turns the cache off, so `next` makes those reads one after another; the tests set it to 0, as their gh stubs change between runs.

`swarm.sh _step` keeps its answer in `.swarm/step-cache` (the swarm binary's `_step` entry) for 3 seconds after the run that worked it out ended.
The file holds a hash of what the step reads, then when that run ended, then the answer.
The hash covers every `.md` file under the board, each file in `.swarm/board-state/`, `events.tsv` and `.swarm/lead/next-seen`, each with its modification time and size.
It also covers the caller's settings, as the project's config and its `SWARM_<key>` overrides resolve them, every `SWARM_` variable the caller has, and its `HERDR_ENV`, `HERDR_SOCKET_PATH` and `PATH`.
So a story or epic written, added or removed, or a new `events.tsv` line, makes the next call work the step out again.
While one call works it out, it holds the lock `.swarm/step-cache.lock`, and another call waits up to 120 seconds for its answer instead of working the step out too.
A call still waiting after 120 seconds, or one that cannot make the lock, works the step out itself without the lock.
A lock whose holder no longer runs is broken, with a line on stderr.
A run that fails keeps no answer, and a project with no `.swarm/` keeps none.

`swarm.sh wait-pr`'s CI reads and `swarm.sh watch`'s reads are conditional requests, made by the gh shim (`bin/gh-shim/gh`), which keeps each one's answer in `.swarm/gh-etag/`.
So are the REST reads behind a list of open PRs, for `next`, `stalls` and `wait --lead` ([reference-models.md § Settings](reference-models.md#settings)).
A file there is named by a checksum of the call's arguments and `GH_HOST`, and holds them, the ETag GitHub sent, a checksum of the output and the output gh printed.
The next such call sends that ETag in `If-None-Match`, and on `304 Not Modified` the shim prints the kept output and exits 0; a 200 replaces the file.
A file is written to a temp file and renamed over the old one, and read in one open, so two calls at once never pair one call's ETag with another's output.
A file whose arguments or ETag do not match, or whose output is not the one its checksum names, is not used, and that call reads with no ETag.
A read of many pages is not kept: the shim reads it again plainly and marks its file, so the next reads of it run plainly at once.
A 304 names no next page, so a kept full page cannot show that a second page appeared; watch's list puts the most recently updated PR first for that reason, and the CI reads carry a total count, which changes when they grow.
A `-q` filter that reads the clock or the environment (jq's `now`, `env` or `$ENV`) is never conditional, since a kept output would hold an old value.
About one write in 1000 (`SWARM_GH_TRIM_EVERY`) deletes the files there older than a day, so a marked list is tried again.
A conditional read's reply also names GitHub's REST budget, and the shim writes it to `.swarm/gh-rate` as its first line, `<remaining> <limit> <reset epoch>`, through a temp file it renames; the poll loops read it before each pause ([§ The lead](reference-lead.md#the-lead)).
So does the reply of a read the shim makes by REST under `gh_api` ([§ Flow and features](#flow-and-features)).
The shim keeps the file's `graphql` line after it.
That line is written by wait-pr's and watch's GraphQL polls and by merge's GraphQL read of its head.

The `ci_health` section prints one TSV row, `prs heads ci_min_median red_runs_per_pr flakes`, over
the github.com PRs of the `outcomes` rows dated in the window (with `--epic`, that epic's); a PR
elsewhere, such as GitHub Enterprise, is left out. Each PR costs three or more `gh` calls, so without
`--since` the window is the 30 days up to `--until` (or today), and a line above the row says so. For each PR, `gh` gives its commits and its
branch's completed workflow runs, and a run counts when its head is one of those commits. `ci_min_median` is the median, over head SHAs, of the minutes from a head's first run
created to its last run updated. `red_runs_per_pr` is the red runs (a failure, a timeout or a run that could not
start; a cancelled or skipped run is not red) over the PRs. `flakes` counts each red run followed by a green one of the
same workflow and event on the same head, so a workflow red on push and green on pull_request is no
flake. `gh run list` shows only a rerun's last attempt, so the section reads each earlier attempt's
conclusion from `gh api`. A run whose times do not parse adds no minutes. It reads each PR over gh's REST API, whose hourly limit is separate from the GraphQL one a swarm's `gh pr` commands spend. A reset connection or a 5xx is tried three times, 1 and then 2 seconds apart. Any other error is not tried again, and after `API rate limit exceeded` the section makes no more `gh` calls. A PR that `gh` cannot read, or whose call takes over 10 seconds, is left out of the row. A line under the row says how many, and a `ci health: left out <PR>: <the gh call>: <gh's last line of error>` line names each one. The ci time table below does the same with `ci time:` lines.

After the ci time table, so its reads never starve that table, a `test flaky_runs last_seen example_run` table names the tests that fail and then pass on the same commit, worst first.
It reads go test's output.
A row's `test` is the package and the test, such as `cmd/swarm TestX`, with the module path of the project's `go.mod` taken off.
A package whose log names no failed test, such as one that timed out, is a row by itself.
A package of another module keeps its whole import path.
It lists the runs created in the window, one `gh api` call over GitHub's UTC days, in the repos of the window's PRs (one `gh` could not read too) and in the project's origin, so runs on main and on the lead's own PRs count too.
With `--epic`, it reads only that epic's PRs' runs.
A flaky run is the one `flakes` counts: a red attempt that a green one on the same head, workflow and event follows, in the same run or a later one.
For each one, `gh run view --log-failed` gives its red attempts' failed steps.
A package counts by its `FAIL <package> <n>s` line, and its tests by the `--- FAIL: <test> (<n>s)` lines before that one in the same job and step, each once for the run.
Each line must come whole, right after the log's `<job> <step> <timestamp>` prefix, so a subtest's indented line does not count, and neither does a line that a test's output quotes, indents or diffs.
A package that did not build (`[build failed]` or `[setup failed]`) is no flake, and gives no row.
A run from before CI's tests moved from bash to `go test` gives no row either.
A log cached by a swarm-dev version that read only the bash lines gives none until `flow --no-cache` reads it again.
`last_seen` is the day the test's latest flaky run was created, and `example_run` links that run's attempt.
It reuses the attempts the row already read, reads the newest runs first, makes at most 100 `gh` invocations (not REST requests: the listing pages up to 10, a log download takes several, and a 5xx is tried up to 3 times), and stops at `API rate limit exceeded`, keeping what it read.
A `flaky tests: stopped at` line names the repos it did not list and how many runs it left.
Lines starting `flaky tests:` also say when GitHub listed fewer runs than the window has (it lists at most 1000), and name each run or log `gh` could not read.
Of the flaky runs whose logs were read, one counts those with no `FAIL <package> <n>s` line (a build that failed, or `pytest` output, say).
Another says `none in the <n> runs read` (each run once) when every listing was read in full, nothing stopped, and nothing was flaky.

The `conductor_wakes` section measures what a conductor costs each time it wakes.
It only reads: it writes no file, makes no gh call and changes nothing about when a conductor wakes.
A wake is a turn of a conductor's session (an agents.tsv `conduct` line dated up to the window's end) that something outside it started while the session sat idle, counted when its own local day is in the window; a log last changed before the window is not read.
Its reason is `start` (the brief), `note` (the prompt a note from the lead sends), `prompt` (any other prompt), `task` (the end of a background task that is no `swarm.sh` wait), or `<command>:<kind>` for the end of a `watch`, `wait` or `wait-pr`.
The kind comes from the line the conductor then read from that task's output: for `watch`, `opened`, `checks-finished`, `conflict`, `queued`, `no-checks`, `agents-waiting`, `epic-done`, `base-green`, `stepped-up` or `step-up-failed`, any of them before `no-checks` or `other` when the output has both; for a `wait` or `wait-pr`, the first word of its last line that is one of the command's verdicts, such as `idle`, `stalled`, `pushed`, `stepped` or `red`.
A line with any other first word is skipped, such as wait-pr's `head` and `pending:` lines or the output of a command chained after the wait.
It is `unread` when the turn never read the output, and `other` for output with none of these.
When the turn reads the output in parts, the first part with a kind names it.
A turn ends at its `end_turn` (at that message's last record, as Claude Code logs a message's blocks apart), or at the record Claude Code writes for a turn an API error stopped, so a resume after it is a wake of its own.
Its tokens are the turn's cache-read input tokens, each message once: the session it re-read.
A subagent's records (its own, or inline in the session's log) and a compaction's summary start no wake, and nor does a prompt nothing answered; a scheduled prompt is a wake once answered, and an interrupt ends the turn it cut short.
It acted when the turn ran a `swarm.sh` `story`, `tell`, `review-agent`, `review`, `close`, `agent`, `step-up`, `board-pr`, `dialog`, `merge`, `reset`, `drop`, `finish` or `hold`, a `herdr pane send-keys`, a `kill <PID>`, or wrote its report (with the Write or Edit tool, or a Bash `>`, `>>` or `tee` into it).
A tell behind a wait (`wait --stall --idle <slug> && tell <slug> nudge <file>`) counts when the turn starts it, since the turn decided and sent it; the wait only holds its delivery.
Text a command only writes or never runs, in a heredoc, a comment or quotes (a nudge file's, even beside a `$(...)` in it), is no action; the commands inside a `$(...)` still count.
Its event-to-action time runs from the wake to that first action.
Each `wake-held` line goes to its conductor's first `watch` wake in the 2 minutes after it, and that wake adds the held seconds when its reason is the line's `reason=`.
A `reason=wait:busy` line goes to its conductor's first `wait:busy` wake in the 2 minutes after it instead, and only such a wake takes it, since a conductor's other waits end beside it.
A `watch` wake for another reason, such as a conflict that ended the hold, takes the line and adds nothing, so no later wake inherits it; a note or a wait's end takes nothing.
The first table totals the wakes.
The next gives each reason's wakes, how many acted, the share that did not, the median tokens read and the median and p90 event-to-action seconds.
The next gives the median tokens read by the wake's place in its session (1-10, 11-50, 51-200, 201 and on), which shows whether re-reads grow with session age.
The pace table reads events.tsv's lines dated in the window: CI minutes per PR from its first `pr-opened` line (each `url=` once, as two watches can say one PR opened) to the slug's next `first-green`, review minutes per round from its start (an ok `review-agent` line or a `review-agent:next` line) to the slug's next round end as `review_loops` reads one, and PRs opened per day with any line.
A round ends on an ok `tell:findings`, a step-up its findings set off (or a `tell:findings` whose step-up failed partway), a `review-finished`, or an ok `review` or `merge`.
It also gives outcomes' `merge_wait_min` once per PR, the minutes from the review's hand-off to the merge, which hold any merge-queue time; no event marks an enqueue, so the queue alone is not measured.
Medians and p90s are by nearest rank.
With `--epic` it counts that epic's conductor alone and lists each wake.
A cell with no sample is `-`, which the section's last line says, and a window with no wake prints `no conductor wakes:` in place of the wake tables.

The `cost` section shows where the tokens went: tokens and estimated cost per role for the agents
started in the window, with a `lead` row for your own sessions (by their first timestamp's local
day). With `--epic` it still counts every agent in the window, and says so.

Under `### per rung` it then prints one row for each step-up of the escalation ladder logged in the
window (an `escalate` line such as `ok (findings-3: opus -> fable)`). A row gives the trigger, the
two models, the tokens and estimated cost of the story's builder sessions on each rung (the
`agents.tsv` lines for its builder, summed by model; `-` for a rung with no session log), and how
the build ended. The ending comes from the story's `outcomes` rows, so a PR merged on GitHub or by
another run counts as `merged` with no `merge` line of this run. It is `lead` when the story was
held or escalated for the lead after the step-up and before its next build started (a `held`,
`escalated` or `close:impossible` line). It is `failed` when the story was built again or its last
rung closed with no PR open (as far as `gh` could tell), and `open` otherwise, including a story with no `outcomes` row yet. A
window with no step-up prints `none`. A second table then gives, for each rung, how many builds in the window reached it and their
share of all builds in the window. A build is a story's attempt, and a step-up's new rung is part of
the same attempt. With `--until`, neither table counts a session or rung that started after it.

The `epic_totals` section prints one TSV row per epic and a last `all` row, over the `outcomes` rows
dated in the window. With `--epic` it prints that epic's row alone. Each row sums `cost_usd` and
`start_to_pr_min` over its builds. It counts each PR once, however many builds share it:
`pr_to_merge_min` is summed per PR, `merged_prs` is the merged PRs whose `main_merges` `gh` could
read, `main_merged` is how many of those had main merged in, and `main_merged_share` is that
percentage. An open or abandoned PR is left out of the share, as it was from leaner-faster-swarm's
baseline of 55%, which a line after the table gives to compare against. `cost_usd` says how many
builds have no cost (no session log, or a codex agent), as `cost` does: `4.25 (1 not in the logs)`.
The minutes sums skip empty cells: `outcomes` leaves `start_to_pr_min` empty for a retry that started
after its PR was created and for a build with no PR.

The `merge_ins` section says why the PRs that `epic_totals` counts under `main_merged` merged their base
in: the PRs of the window's outcomes rows (or `--epic`'s), one row per PR, that merged with
`main_merges` above 0. With neither `--since` nor `--epic` it reads the 30 days up to `--until` (or
today), as each PR costs two `gh` calls, and a line says so. It reads each PR and its commits over gh's
REST API, with `ci_health`'s retries and its stop once the hourly limit is spent. A merge-in is a commit
whose headline merges the base in, the same rule `main_merges` counts by. `git merge-tree` re-merges the
commit's two parents in its story's repo (its `repo:`, or the project). When the commit is not there and
the repo's origin is the PR's repo, the section fetches the PR's `refs/pull/<n>/head` from origin once,
and a `merge ins: fetched` line says so. Every git call it makes runs as `dataset`'s fetch does: with no
prompt, ssh in batch mode, and a 60-second limit. A merge that conflicts is `conflict`. So is one git
merges clean but whose commit differs from that clean merge on a path the PR changes, a fix made by hand
before committing; a difference on other paths comes from another merge strategy (GitHub's "Update
branch", an older git) and counts as clean. A clean merge is `behind` when the base had commits the
branch lacked, and `neither` when it had none. `unread` counts a PR `gh` cannot read or whose answer
names no base branch, the merge-ins `main_merges` counted that `gh` does not list, a sha that is not 40
hex digits, a commit git cannot find, a merge-in whose `git log`, `merge-tree`, `diff` or `merge-base`
fails or runs out of time, and a "merge" with one parent (a squash or a rebase); a `merge ins: left out
<PR>: <why>` line names each. It prints TSV `cause merge_ins prs reference_docs`, a row per cause (a PR
with merge-ins of two causes counts in both). `reference_docs` counts, on the `conflict` row, the conflict
merge-ins whose files include `docs/reference.md` or a `docs/reference-*.md`, once each however many of
those files it hit. A 0 there means no conflict touched those files. The other rows read no files, so
they print `-`. The pattern is swarm-dev's own doc layout, so another project reads 0. Then comes
`file conflicts`, the three files conflicts and hand fixes hit most (control characters dropped from the
names); or `none conflicted`, or `none read` when it read no merge-in.

The `merges` section reads `events.tsv` alone. Its first table, `day finished`, gives the stories
finished per local day: a `finish` line with outcome `ok`, or a `reconcile` line whose outcome starts
`ok (finished`. Each slug counts once, on the day of its newest such line. After a blank line comes `day dropped_lines protected money review unmarked`: the `merge` lines
whose outcome starts `held:`, per local day, counted by their `hold=` field (§ Logs and outcomes). A
held line with no field, written before `merge` passed one, counts under `unmarked`, as does one with a
kind the section does not know. So a 0 in the other four means none of that kind was held. A day with
no held line has no row. `--epic` does not narrow either table.

The `gh_calls` section shows how the swarm spends GitHub's two hourly budgets (5000 GraphQL points
and 5000 REST requests). swarm.sh's binary puts `bin/gh-shim` first on its own PATH and on every agent's, a
restored agent's too. The lead's own gh calls outside swarm.sh, and a person's, do not go through it
and are not counted.
The calls that fetch an installed copy's binary on its first run go to the real `gh`, past the shim, so they are not counted either.
`bin/gh-shim/gh` runs the shim as the lean `ghshim` binary beside the `swarm` binary, which a git checkout builds and an installed copy fetches with it, so a gh call pays none of the swarm binary's start-up.
Where no `ghshim` is beside it, as in an installed copy whose release held none or whose download of it failed a check, the swarm binary's `_gh-shim` entry runs the same shim, at a few milliseconds more a call.
With no binary (an installed copy before its first fetch, or a git checkout before its first build), the shim runs the real `gh` alone: it logs no line, makes no read conditional and turns none into REST, so `gh_calls` counts nothing until the binary is there.
A shim that finds itself as the next gh on PATH (a copy outside a `gh-shim` folder), or that runs 4 shims deep (`SWARM_GH_SHIM_DEPTH`), prints which gh it found and exits 1 at once, instead of starting itself over and over.
The shim runs the real `gh` with `CLAUDECODE`, `CLAUDE_CODE_ENTRYPOINT` and `AI_AGENT` unset, so a gh that prints hints for an agent session prints none for a swarm call.
A conditional read (wait-pr's and watch's, below) differs: the shim adds `-i` and, once it holds an ETag, `If-None-Match`, and on a 304 prints the kept output and exits 0, so the caller sees what a plain call prints.
A read of one PR, a PR list or a repo that has a REST form differs too: a `pr view`, `pr list` or `repo view` with `--json` and only fields REST gives the same.
The shim makes it by GraphQL, as gh does, or by one `gh api repos/...` call, as `gh_api` says ([§ Settings](reference-models.md#settings)), and prints the same bytes either way.
swarm.sh hands the shim that setting in `SWARM_GH_API`. An agent keeps the value it started with, and with none the shim goes by `graphql`.
When the REST call fails, the shim runs the read as it was written.
When GitHub refuses the GraphQL one because that budget is spent, the shim writes `.swarm/gh-graphql-spent`, a time 5 minutes ahead, and makes the read by REST.
Until that time every such read goes by REST first.
GitHub's secondary limit spends no budget, so its error goes to the caller as it is.
Each form runs once at most, and when both fail the caller gets the error and exit code of the read as it was written.
A TERM, INT or HUP during either one ends the read.
The shim prints only the run it answers with.
A read that names no repo has a REST form only when every git remote of the folder names one github.com repo and `gh repo set-default` chose no other.
Every other call, and every call with `SWARM_GH_LOG` unset, runs as it was written.
Each gh run has its own line in the log below, so a read made by REST counts as `api repos/...` and `rest`, and one that fell back has two lines.
Except for those two kinds of read, the shim runs the real `gh` with the same arguments, stdin and exit code (an
INT ends it and exits 130, as an interrupted gh would), then appends a line to the project's
`.swarm/gh-calls.tsv`: the UTC time; the agent (its name, or `-` outside any agent); the via
(`swarm.sh <command>` when swarm.sh made the call, a builder's `swarm.sh wait-pr` among them, else
`-`; the outermost command's, so what a command runs through another swarm.sh, such as
`merge`'s wait, counts as the command that caused it, while an agent's own
swarm.sh starts afresh); the subcommand (`pr view`, `api graphql`, or `api <path>` with the query
and any host cut off and each path segment that holds a digit shown as `:id`, flags before either
word skipped); the budget (`graphql` for `api graphql`, `status`, `label list` and the `pr` (except
`pr diff`), `issue`, `repo` and `project` groups; `none` for a run that spends neither budget:
`config`, `alias`, `completion`, `browse`, `help`, `--version`, any `--help`, a bare `gh`, `auth
token`, `auth git-credential`, `auth setup-git`, `api rate_limit` and `search`, which has a limit of
its own; `rest` for everything else); `many` (`paginate` for `--paginate`, `watch` for `--watch` and
`run watch`, else `-`); and the exit code. It logs nothing past the subcommand and API path, so
never a token, body or header, and a log it cannot write never fails the call. The read-only
commands (`wait-pr`, `watch` and the others) log their gh calls there too; it is the one
file they write under `.swarm`. A row counts gh runs, not API requests: a `many` run spends several
requests, and a GraphQL query costs a point or more, so the share is a floor. The section prints a
line saying so, and that role `-` is a call outside any agent and share `-` a `none` run; then TSV
`hour api role runs many share`: for each local hour in the window and budget, an `(all)` row, then
one row per role (the agent's `agents.tsv` role; an agent it does not name as itself; `-` outside
any agent), most runs first, with how many were `many` runs and the share of the 5000 (`<0.1%` below
that, and `-` for `none`). After a blank line it prints the same per subcommand, `via swarm.sh
<command>` added when swarm.sh ran it. With no log yet, or no lines in the window, it prints a line
that says which. The section walks the log from its end and stops two days before `--since`. The
shim keeps the log from growing without end: about one call in 1000 counts its lines, and past
50,000 keeps the newest 50,000. GitHub's hour starts at a budget's first call, not on the clock, so
one hour here can straddle two of GitHub's. `--epic` does not narrow it.
A conditional read that GitHub answered `304 Not Modified` is logged with the budget `304` and many `-`, as it spends no budget and makes one request.
Its rows show share `-`, and the section's first line says so.
The `incidents` section prints TSV `day kind incidents`: the `incident` lines in events.tsv
(§ Logs and outcomes) counted per local day in the window and per kind, whatever the kind, one row
for each pair with any. An incident's target is an agent name, which can be cut short of its slug,
so `--epic` does not narrow it. After a blank line, TSV `epic kind stops` counts the `api-error`,
`model-error` and `auto-denied` lines per epic: a builder's or `review-<slug>`'s epic is its story's, a
`conduct-<epic>`'s its epic, as `outcomes` gives them, and `-` when none does. `--epic` keeps that
epic's rows. Three more parts follow, each after a blank line, over every epic. TSV `kind cause
incidents` counts the window's incidents per kind and `cause=` field, which `swarm.sh intervene`
writes; a line with no `cause=` counts under `-`. TSV `time agent bg test sign event` lists each
`stalled` incident (`event` is `incident`) and each stalled step-up, an ok `escalate` line
`ok (stalled: <from> -> <to>)` whose agent is the story's slug (`event` is `escalate`), with its
`bg=`, `test=` and `sign=` fields as written (§ Logs and outcomes says which path writes which value).
A field the line does not have was not measured and prints `-`, not 0. The line after that table is Goal 3's bar,
`false stalls: <n> (<a> stalled incidents or step-ups with an input at 1, <b> lead-hand or
user-caught with cause=false-stall)`. `<a>` counts the rows of that table with any of the three at 1,
and `<b>` the `lead-hand` and `user-caught` lines
with `cause=false-stall`. The bar is 0.

**Who noticed first.** The `incidents` section ends with a table that sets what the swarm noticed beside what the user did.
It is TSV `noticed first`, `kind or cause`, `problems`: a `swarm` row for `all` and one per kind, then a `user` row for `all` and one per cause.
It is a measure only, with no target, and `--epic` does not narrow it.

- The swarm's count is the window's `lead-woken` lines (§ Logs and outcomes) whose kind names a problem.
- Those kinds are `no-agent`, `no-review`, `review-idle`, `stuck`, `stopped`, `prompt`, `conflict`, `main-red`, `queue-dropped`, `unsent brief`, `step-up failed`, `plan-missing`, `plan-stalled`, `unpushed`, `sign-blocked`, `tell undelivered`, `tell goal failed`, `held`, `escalated` and `no-wait`.
  The list is `flowNoticedKinds` in `internal/sections/flow_noticed.go`.
- Every other kind is left out, and the table's last line says so.
  That covers plain news (`merge`, `reported`, `planned`, `idle`, `note` and `usage`) and any kind the list does not name, such as `unmerged`.
- The same target and kind within an hour of its last line is the same problem, since a line can go and come back.
  It counts once, in the window that holds its first line.
- The user's count is the window's `user-caught` lines, which `swarm.sh intervene` writes.
- A side with no line in the window prints `not measured`, never 0, because there may have been problems that nobody logged.
  A `0` for the swarm means it woke the lead in the window, and for none of these kinds.

The `model_fit` section sets cost against results. It prints one TSV row per model and effort
crossed with a story class, over the stories whose first build is dated in the window (with
`--epic`, that epic's). A story counts under the model and effort of its first build, so a story
escalated to Fable stays under the model it started on, while its cost, attempts and findings
include every build. The class is the story's `kind`, `risk`, a size bucket from `estimate_lines`
(`<=100`, `<=300`, `>300`, or `none`) and the area most of its `touches` files are in: each file's
top-level folder, such as `bin/` or `src/`, or `root` for a file at the project's root (on a tie,
the first one named). Touches split as the
overlap check splits them, so `bin/swarm.sh:f, g` names one file, a bare name such as `Makefile`
is a file when the project has one, and a note in parentheses names none. Each story is read from the board or
from git history, so merged stories keep their class. The columns are:

- `stories`, the stories built;
- `cost_per_merged_usd`, the cost of all their builds, subagents included, over the stories that merged, ending `(N not in the logs)` for builds with no cost, as in `epic_totals`;
- `first_attempt_merge_rate`, the share that merged on their only build, out of those whose merge
  `gh` could read, leaving out a story still in flight (no merge, an open PR); `-` when none is left;
- `mean_attempts`, builds per story;
- `findings_per_pr`, findings fixed (declined ones left out) over their PRs;
- `rework`, the stories with a merged PR that a later PR fixed within 7 days;
- `escaped`, the escaped findings on their PRs;
- `start_to_merge_min`, the mean minutes from the first build's start to the merge.

A PR is rework when a PR merged after it, on its merge day or up to 7 days later, says it fixes it,
or when a `log-finding --reviewer escaped` row dated up to 7 days after its merge day points at it.
Both count calendar days from the merge day in local time, as `findings.tsv` dates its rows. Saying so
means a fix verb (`fix`, `fixes`, `fixed`, `fixing`, `hotfix`, `bugfix` or `quickfix`), `rework of`
or `regression from` in the title or body, then the PR within 40 characters in the same clause
(clauses end at a sentence end, a `;` or a line break): its URL, `owner/repo#N`, or `#N` from the
same repo. A clause with `merge after`, `depends on`, `stacked on` or `merged origin/main` names a
PR without fixing it. Each reference is judged by the nearest fix verb before it, and a negation
directly before that verb (`doesn't fix`, `not fixing`, `never fixed`) cancels it, so "Fixes #1 and
doesn't fix #4" fixes #1 alone. A negation anywhere else, as in "Fixes #1, which was not a
regression", leaves the fix standing. A release PR (one that changes only `.claude-plugin/plugin.json`)
fixes nothing. The section reads `outcomes`' `rework` column, so a story merged 7 days ago or less
counts as rework only once its fix has merged. `outcomes` lists the merged PRs with `gh`, the last 1000 per repo. A line on stderr
says when a list comes back that long, leaving rework unknown for the PRs merged before its oldest.
When `gh` fails or a list is that long, unknown rework counts as none, and a line under the table says
so, as under `reviewers`. A `mergedAt` that does not parse leaves its PR
out, counted in one line on stderr. A cell with fewer than 5 stories prints its count and `-` in the other columns,
as too few to judge. After a blank line, a `by_risk` block gives one row per model, effort, `kind`
and `risk`, adding up that class's stories over every size and area, with the same columns. It
counts them the same way and uses the same 5-story floor. A few stories of one risk, spread over
sizes and areas, show no figures in the table above but can reach 5 here. After another blank
line, a `subagents` block gives a row per model and effort of
the builds whose subagents cost more than zero (`outcomes` writes `0.00` for a build that ran
none): what their subagents cost, the build cost (theirs plus the
builder's own), and the subagents' share of it.

The `panes` section shows how long a review agent's pane stays open once its work is done. It reads
`events.tsv` alone and prints TSV `story from minutes pane`, one row per review pane. A pane's start
is its story's handover. The review agent hands over with `review --head`, which writes an ok
`review-finished` line and then an ok `review` line (target `<slug>`, outcome `ok (<PR URLs>)`), both
from the agent's own pane. So the line's pane column names the pane, and a story whose review agent
restarted in a new pane while the old one stayed open gets a row for each. A `review` line with no
`review-finished` line of the same slug and pane before it, such as the lead's own `review` with no
`--head`, had no review pane, so it is skipped. So is a pair from pane `-`, written outside herdr,
where no review agent runs. The lead's own `review --head` from a herdr pane writes the same pair as a
review agent's, and the section cannot tell it apart: it reads as an open review pane. When the story merges before the pane closes (a `merge` line with outcome `ok` or `merged
elsewhere`, whose target is the slug or a PR URL a `review` line named), the merge is the start of
each of the story's open review panes instead. `from` names which it was, `merge` or `handover`. A
later handover in the same pane before the close moves the start to it, since the pane worked again;
a merge stays the start, even when a later `merge` line follows. `minutes` runs to the pane's first close after the start: a `pane-closed`
line with `slug=<slug>`, `role=review` and that pane's `pane=`. An ok `close review-<slug>` line
written before 0.30.1 closes every open review pane of the story; a later one has its `pane-closed`
lines, so it closes none. It pairs by those fields and never by the
line's target, so a retired pane whose close names `review-<cut>-done` still pairs. `pane` is
`closed`, or `open` with the minutes so far when no close followed. An open pane whose handover line (its newest, even when a merge is the start) has
no `version=`, or one before 0.30.1, reads `unlogged`, with `-` for its minutes: those releases
logged no `pane-closed` line for the closes swarm.sh made itself (reconcile's, after a merge), so the
pane may have closed unseen, and it is not measured. A row counts when its start's local day is in
the window. After a blank line, `over_30` counts the rows whose `minutes`, as shown, is past 30, open ones included and
unlogged ones never. With no row in the window it prints the header and `over_30` 0. `--epic` does
not narrow it.

The `predictions` section scores the planner's `easy` labels and `estimate_lines` against what the
builds took. It reads `.swarm/dataset.jsonl`, which `swarm.sh dataset` writes, and counts the stories
merged in the window. With `--epic`, it counts only the stories whose text has that `epic:`. It prints TSV `planner_model stories easy_precision easy_recall estimated
est_err_median est_err_mean`, one row per planner model (`-` when `dataset` found none) and a last
`all` row:

- `easy_precision`, of the stories labelled `easy: true`, the share that `was_easy`;
- `easy_recall`, of the stories that `was_easy`, the share labelled `easy: true`;
- `estimated`, the stories with both an `estimate_lines` and a diff size;
- `est_err_median` and `est_err_mean`, the median and mean number of lines those stories' estimates were off by.

Both shares print as `hits/total percent`, or `-` with none to count. A story whose `easy` or
`was_easy` is unknown counts in neither. A window with no stories prints a line saying so in place of
the table. A last line counts the file's lines the section could not score: lines that are not JSON,
or that have no `inputs` and `results`. With no `.swarm/dataset.jsonl`, the section prints a line
saying to run `swarm.sh dataset`.

The `throughput` section prints one TSV
row per epic and a last `all` row for the project, over the `outcomes` rows dated in the window and
the `events.tsv` lines whose local day is in it. With `--epic` it prints that epic's row alone. `builders_mean` and `builders_max` say how many builds ran at once,
weighted by time, from the first build's start to the last one's end. A build runs from its
`outcomes` `started` until its first `close` after that which no earlier build of the story took,
and before the story's next build with a known start, or else its session log's last entry, and never past local midnight at the end of
the `--until` day. A build with no `started` starts at 00:00 local time on its agents.tsv day, or
when the story's last build with a known end ended, if that is later. A build whose start can't be read is left
out.
`stories` counts the slugs built, `longest_chain` is the longest `depends_on` chain among them (each
story is read from the board or from git history, so merged stories count), and
`stories_per_chain` divides the two. `review_wait_min` is the mean time in minutes from a PR's
`createdAt` (from `gh`) to the first `review-agent` event for its slug. A PR with no such event goes
into `proxy_review_wait_min` instead, timed to its first `tell:findings`, `tell` or `review` event. Those events
come when a review ends, so the two columns are never averaged together.
A `gh` read of a `createdAt` that fails, or runs past 30 seconds, leaves that PR out of both columns.
`stacked`
counts the `stacked` events for the epic's slugs, or all of them on the `all` row. The project
row comes last, so an epic named `all` still gets its own row above it.

The `time_in_state` section prints TSV `epic prs hours largest_first ready_wait_median ready_wait_p90
green_to_review_median green_to_review_p90 review_wait_median review_wait_p90`, one row per epic and a last
`all` row. With `--epic` it prints that epic's row alone. The five phases are summed over the
`outcomes` rows dated in the window that have the phase columns (their PR merged). Each PR counts
once, by its build that started first, since a retried PR repeats its phases on every build, and is
in the window only when that build's date is. `held` is over the same PRs: the `held_min` of each of
their stories, once, from its earliest build. `hours` is all six together, and `largest_first` gives each as
`<state>:<hours>h/<share>%`, the largest first, where the share is of `hours`. So
`held:3h/64% review_wait:0.6h/12% fixing:0.4h/9% ci:0.2h/5% merge_wait:0.2h/5% building:0.2h/4%`
says the epic's stories spent most of their time waiting to start. The next two columns,
`ready_wait_median` and `ready_wait_p90`, are the median and 90th percentile (nearest rank) of
`ready_wait_min` in minutes, over the stories whose first build is dated in the window, merged or
not. They are empty when there is none, and an epic with only such builds still gets a row.
Then `green_to_review_median` and `green_to_review_p90` are the median and 90th
percentile of `green_to_review_min` over the row's merged PRs, the ones the phases count, and empty
when none has one. The last two, `review_wait_median` and `review_wait_p90`, do the same for the
`review_wait_min` phase of those merged PRs, in minutes. They are empty when the row has no merged PR.

`green_to_review_min`, an `outcomes` column, is the minutes from the later of a PR's head going
green and the PR opening to the first review round that started after that, before the PR closed.
A round starts at an events.tsv `review-agent` line for the slug, a review agent's start, whose
outcome is a bare `ok` (today the conductor starts an agent so for every round, and the agent waits
for green itself, so a start can come before the head is green), or at a `review-agent:next` line,
a round run in the same session, whose outcome is `ok (round <n>)`; only those lines carry the
round, though a `review-agent` line that did would count the same. A start before the head's green
is not after it and does not count, and a round before the PR opened is an earlier PR's of the
slug. The head went green at the end of its last check run, and
only when every run on it concluded `SUCCESS`, `NEUTRAL` or `SKIPPED`. gh gives the runs of the PR's
latest head alone, so an earlier head that failed counts for nothing and a later head counts from
its own green. A head pushed after the last round, as a base merge before the merge often is, has
no round after it, so the column is empty and `time_in_state`'s median and p90 leave that PR out. A
check rerun on the same head after a round started moves its green past that round, so the column
then runs to the next round, or is empty. A run that failed, is still going or has no conclusion
means no green. A commit status counts at the time it was set, and a green entry with no time at
all leaves the green unknown. A PR record cached before conclusions were read has none, so its
green is unknown, and so is every story that finished before this column existed, until
`flow --no-cache` reads their PRs from gh again and rewrites the cache. The column is empty with no
green, or no round after it.

The `review_wait` section splits each PR's review wait into what it waited on.
It prints TSV `epic prs review_wait_min stacked merges stopped rounds quiet not_logged merge_ins_unread other`, one row per epic with a PR and a last `all` row, or the `--epic` row alone.
Its PRs are the ones `time_in_state` counts, each once by its build that started first, so the `all` row's `review_wait_min` is the same total as `time_in_state`'s review wait.
It cuts each PR's `review_wait_spans` by the stretches events.tsv's own lines give each cause, and a minute two causes cover goes to the first of stopped, rounds, stacked, merges and quiet.
Each PR reads only its own build's lines, from that build's `stacked` or `story` line on, so an earlier build of the same slug adds nothing, whether its PR merged or closed.
`stacked` runs from the PR's `stacked` line to the last of its parents' merges.
`merges` runs from each merge of main into the branch to the next review agent start or hand-off.
`stopped` runs from a review pane's close in an open round, or a nudge or resume told to the review agent, to the next start, round end or hand-off.
`rounds` runs from a review agent's start to its `review-finished` line or the tell that hands its findings to the builder.
Then the minutes no part explains: `quiet` is a review agent that started and ended no round before the next start or the hand-off.
`not_logged` is the quiet minutes of a PR whose lines are from before v0.30.1, which logged no pane close, so a stopped agent there looks quiet.
`merge_ins_unread` is the quiet minutes, and the minutes no cause covers, of a PR whose merges of main could not be read, even one from before v0.30.1.
`other` is the minutes no cause covers, mostly the wait for a review agent to start.
The parts and the remainders of a row add up to its `review_wait_min`.
Each cell is `<minutes>/<share>%`, the share of the row's `review_wait_min`, and `<1%` for minutes that round to 0%.
A cell with no minutes says why: a part says `none logged`, and a remainder `none`.
`stopped` says `not measured` instead when every PR of the row is from before v0.30.1.
The section reads the merges of main and their committer dates through the PR cache, and only for a PR whose `main_merges` is above 0, so with the cache warm it makes no `gh` call.
A commits record cached before the cache kept the committer date has none, so that PR counts as unread until `flow --no-cache` reads it again.
The last line names the part with the most minutes in the last row, with its minutes and share, as `largest part: rounds, 60 of 220 minutes of review wait (27%)`.
A tie goes to the first in column order, and with no part's minute the line says so.

The `idle_slots` section asks whether the swarm sat idle while work was ready. It prints TSV `epic
idle_min no_conductor_min most_ready`, one row per epic and a last `all` row, or the `--epic` row
alone. When no story (or none of that epic) waited in the window, the line `no story was ready in
the window` (or `no story of epic <slug> ...`) replaces a row of zeros; a story covered by its own
running build did not wait. `idle_min` is the minutes in the window when at least one of the epic's
stories was ready with no build while its conductor ran. A story goes ready at an `unblock`,
`reconcile ... ok (reopened)`, `reset` or `reset:held` event, or at a close that sent it back to
ready. That is any close except the first one after a `review` or `kept` event for the build, which
leaves the story in review (a later close, the drop, sends it back). Every wait counts: the first
runs from the first build's start less its `ready_wait_min` (or from a later event that readied the
story, such as a reset), and each later one from the story going ready again to its next build. A
story is not waiting while its own build runs. A story on the board now that `next` would build
(`status: ready` with `.swarm/board-state` laid over its file, a kind an agent builds, no epic or an
`active` one, and not held) with no build since it went ready waits until the end of the window. A
build since is one that ran past that time and started at it or later; a build the readying close
ended, however short, is not. For that wait, the board's last commit to its status line on the
default branch, dated by the merge, also readies it. A ready story that clashes with a running build
(their `touches` in the same repo, as the clash rule reads them, with the project's `repos_dir`,
unless one depends on the other) could not start, so those minutes are not idle. A build from before
`--since` still clashes: its story is read from the board or, once merged, from git. When a git call
fails, the section warns once on stderr, as what it reads is then left out. The same minutes with no
conductor of the epic running go under `no_conductor_min`. `most_ready` is the most of its stories
ready with no build at once, clashing or not. The `all` row counts a minute once however many epics
were idle in it, and it includes the stories with no epic, under the backlog conductor. Builds keep
`agents.tsv`'s order. Each runs from its start to its slug's next ok close or `reconcile ... ok
(finished...)` (reconcile closes a merged story's builder itself), else to its next build, else to
the end of the window. A build with no session log yet starts at 00:00 on its `agents.tsv` day, and
no earlier than the build before it ended. Such a build counts as built since its story went ready,
unless a close readied the story. A conductor runs as `held_min` reads it: from an ok `conduct`
event until the next one, a close of its agent or its report. A backlog run ends on a close of
`conduct-backlog` or of the project's own backlog conductor name. Stories count by their full slug
and conductors by their exact name. A close may name an agent by herdr's name, and a build with no
session log has only `agents.tsv`'s. Both are agent names, cut to 32 characters, with an `s` in
front of a slug that starts with a digit. Such a name counts as the one record whose agent name it
is. The records are the board's stories and those its history deleted, the briefs, `conduct-<epic>`
for each ok `conduct` event, the slugs session logs name, and the targets of `unblock`, `reset`,
`reconcile`, `review` and `kept` events. With no record, or two, the name stays as it is, so two
slugs that share their first 32 characters never merge. A build with no session log under a name
two or more records share may be any of theirs. While it runs, none of those stories waits idle,
and any other story clashes with what each of them touches.

The `features` section asks whether each feature is worth keeping. It reads the project's own
`docs/features.tsv`, or the file `SWARM_FEATURES` names. With neither, it prints one line saying
there is no feature list, so a project never sees swarm-dev's own features judged against its logs.
The file lists every feature with when it landed (a date, a `#PR` or an epic), the metric it
should move (as a `flow` section or `outcomes` reports it), that metric's baseline
from before it landed (a value naming the command and window it came from, or `unavailable: <why>`),
and its uses. A use is an `ok` `event:<command>` line in events.tsv, by its local day (a `tell` also matches
`tell:findings`), a `role:<role>` or `agent:<name>` line in agents.tsv, or a `reviewer:<who>` row in
findings.tsv. A read-only command leaves no events line, so its uses say `unlogged: <why>`. The
report prints each feature's uses in the window, its metric and its
baseline, and marks `delete?` a feature with no metric, or one whose logged uses have none in the
last 30 days. A feature still settling in is never marked `delete?` for having no uses: one that
landed in the last 30 days, or whose `landed` names an epic still on the board. Both are read in the
repo that holds the features file, since its PRs and epics are there and not in the project being
reported on. A `#PR` landed on the day of the oldest commit whose subject ends `(#N)`. An epic is on
the board while `<board_dir>/epics/<name>.md` exists there, and landed on the day git log shows that
file deleted. The installed plugin carries its board but is not a git checkout, so
`docs/features.tsv` itself gives dates. An epic with neither is judged by its uses, and so is a
`landed` that can't be read, with a warning on stderr. An unlogged feature is judged on its metric alone.
A feature whose uses say `effect:<name>` shows what it did in place of a use count.
`effect:stall`, on the `stall_minutes` row, counts the stalls `wait --stall` caught (its `stalled` incidents, one per stall even when it steps the build up) and the nudges sent (`nudge` and `tell:nudge` lines), each also per 100 builds.
It also counts the nudged builds that moved within `stall_minutes` of a nudge: their PR opened or went green, or they ran `codex-review`.
Each start of a story (`story`, a step-up's `escalate`, or a `restart` in a fresh session) is a build of its own, and a nudge that names an agent name cut to 32 characters counts for the one story whose slug cuts to it.
`effect:goal`, on the `goal` row, counts the builds closed under a goal (`close:met`, `close:bound` or `close:impossible`) and how many of them met it.
While the project's `goal` is `off`, that row shows `-` and the verdict `off`, never `delete?`.
An effect is marked `delete?` only when its setting is on, it has settled in, and it did nothing in the last 30 days: no stall caught and no nudged build moved, or no build met its goal.
Without `--since`, the window is the 30 days up to `--until` (or up to today). The section ignores
`--epic`.

`cmd/swarm/features_list_test.go` checks swarm-dev's own `docs/features.tsv`. A metric that names
`flow <section>` must name a section that `swarm.sh flow` runs: flow prints
its `## <section>` line and no `error: <section>:` line under it. A metric written `flow:` with
no section, or with no `flow` at all, passes. A row whose `landed` is an epic of the 0.30 and 0.31 HLD
(dated 2026-10-28) must also name a column after the colon,
`flow <section>: <column>`, and that section must print the column as a header. The test keeps its own
list of that HLD's epics, so the check still holds after `swarm.sh finish` deletes the HLD. The lead reads one
such row by hand at the release, so the test exempts it by name: `lead-woken incidents`, whose reading
needs a count of merged story PRs that no section prints. Each bar of that HLD's Goals 1 to 5 has one section that reads it, except
Goal 5's first bar, which the lead reads by hand:

| Goal | Bar | Read by |
|---|---|---|
| 1. Review rounds end | review wait median under 60 minutes | `flow time_in_state: review_wait_median` |
| 1. Review rounds end | PRs with four or more rounds under 15% | `flow review_loops: prs_4plus_rounds`, its percentage |
| 2. Every agent's tell is delivered or explained | agent-pane tells refused under 10% | `flow tell_refusals: refused`, over `tells` on the `agent all` row |
| 3. No false stall step-up | 0 false stall step-ups | `flow incidents: bg`, `test` and `sign`, and its `false stalls` line |
| 4. A failed start is retried, then reaches the lead | 0 review agents not restarted within 10 minutes | `flow start_failures: not_restarted` |
| 5. Nothing waits for the lead unseen | lead-hand incidents under 15 per 100 merged story PRs | by hand: `flow incidents`' lead-hand lines over a hand count of merged story PRs (`flow epic_totals: merged_prs` leaves out any PR whose `main_merges` is unknown) |
| 5. Nothing waits for the lead unseen | lead queue p90 under 30 minutes | `flow lead_queue: p90_min` |

The `reviewers` section shows what review yields, so the
reviewers can be tuned. The first block is TSV `reviewer kind raised fixed declined stale decline_rate rework deferred`,
counted from `findings.tsv` rows dated in the window. Each reviewer gets an `all` row and then
a row per kind, most declined first. Rows from before the reviewer column count as `unknown`. Then
come an `all <kind>` row per kind across reviewers and a last `all all` row. The decline rate is
declined over raised as a whole percent. `rework` counts the PRs that line raised a finding on in the window and that
`outcomes` shows as reworked. `deferred` counts the declined findings whose reason is `deferred`: findings
held back, not sent to the builder. It is part of `declined`, so it shows how much of a kind's declines were held back.
A row with no reason field, such as one logged before the reason existed, counts 0 here. That 0 means the
reason is unknown, not that nothing was held back. When `gh` failed for `outcomes`, a last line says rework is unknown. After a blank line, the second block is TSV `prs rounds
rounds_per_pr max_rounds`: the `tells_findings` of every `outcomes` row that has a PR and is dated in
the window, summed per PR, so a PR built twice counts the rounds of both builds and a retry
with its own PR keeps its own. A tell names no reviewer, so rounds are not split by one. With no
`agents.tsv` the second block is all zero. So the window keeps the findings dated in it and the
rounds of builds started in it. `--epic` keeps only the PRs whose builds carry that `epic`
in `outcomes`, in both blocks, and lists in a third block every PR that either block counted, so you
can check what was covered.

`stale` counts the findings logged with `log-finding --stale "<why>" --reviewer <who>`: the code had already fixed them when they were raised.
`raised` and `decline_rate` count fixed and declined findings only.
A stale row counts in no `rework` and adds no PR to `--epic`'s list.
A reviewer or kind with only stale rows still gets its row, with `raised` 0 and `decline_rate` `-`.

When a large epic was split, a block between the two is TSV `split critic_fixed critic_declined
escaped_split_gaps`, one row per split's board PR: the split critic's fixed and declined findings
beside the `split-gap`s logged `--reviewer escaped` against that PR, the gaps it missed. Every
split `board-pr open` recorded in `.swarm/<epic>/split-pr` has a row, a clean one (the critic found
nothing) as `0 0 0`, dated by the day it opened; a split with no record is dated by its first row.
A split is in the window when that day is, and every escaped split-gap counts against it whatever
its own day. `--epic` keeps the splits of that epic or of its `parent:` (read from the board, or
from its last version in the board's git history once the child is gone). The record names a
split's epic; for one with no record `gh` reads the PR's branch (`board/scope-<epic>`), and when gh
fails a note says how many splits it could not place. The split critic's tokens have their own `split-critic` row in `cost`.

Once a row in the window has a review round (`--round` on its findings), two more blocks follow the
rounds. The first is TSV `round reviewer fixed declined nit out-of-scope wrong deferred share_fixed`: per
round, each reviewer and then `all`, the findings fixed, declined in all and by reason, and fixed
over raised as a whole percent. Round `0` is a plan or board PR, and `unknown` holds the rows logged
without a round. The second is TSV `story pr stopped_round why`, one row per story PR with a round
of 1 or more: the round its review stopped in, and why. A final pass that finds nothing logs no
row, so the stop is the review after the PR's last round of findings sent to its builder (the
`tells_findings` of all its builds, whatever their date, plus one), or its last logged round when
that is later. A PR is listed when the window has a row of it with a round, and where it stopped is
read from all its rows, whatever their date. For a merged PR, `pass` means the stop round fixed nothing and `merged-after-fixes`
that it fixed something. A PR that has not merged shows `unmerged`, since its review may still be
going. `--epic` narrows both blocks as it does the others.

The last block, `merged without codex`, is the list to re-review once codex is back after an outage.
It is TSV `merged_without_codex pr merged rounds`, one row per story PR merged in the window (by its merge's local day) whose every `codex-review` run on its story ended without codex reviewing.
The runs counted are those from the start of the PR's first build up to its merge, so when a retry opened a PR of its own, the first PR's runs do not count for it.
The first column is the story's slug and `merged` the merge's day.
`rounds` lists how each run ended, in order and separated by commas: `fallback` (the fallback reviewer reviewed in codex's place), `skipped` (nobody reviewed, after a limit, an unreachable codex or the timeout) or `failed` (codex exited non-zero for none of those).
A run that ended `prompted` (codex asked for approval or input) is listed the same way.
A PR with any run that codex reviewed is left out.
It reads `codex-review`'s own `events.tsv` line, which says how the run ended (`codex=`, with `slug=`).
A line written before that field existed counts only after a `codex-<story>` line on the same pane: a `reap` line `timed out after <N> min`, or a `codex-limit:` or `codex-unreachable` incident.
The run is then `fallback` when the `codex-review` line is `ok`, else `skipped`; one that codex's rate-limit retry got through also reads as `fallback`.
Older runs that codex reviewed name no story, so for those lines a PR is listed on the runs that failed.
A PR whose merge time `gh` did not give is left out.
The block reads only `events.tsv` and the merged PRs `outcomes` already fetched, so it makes no `gh` call of its own.
With no such PR it prints its heading and `none`.
`--epic` keeps that epic's PRs.

The `review_loops` section shows what each review round cost and what it bought, so the stop and
escalation rules can be tuned. It reads `events.tsv`, `findings.tsv` and `agents.tsv`, and calls no
`gh`. Each build of a story (an `ok` `story` line, an `ok` `agent` line for a builder a conductor
started, or an `escalate` build's `ok (attempt N)` with the `story` line after it) is its own loop,
with its own rows; a `merge` line ends its loop, and the lines after it count for none until the next
build starts. A loop is listed when a `review-agent`,
`tell:findings` or `escalate` line of it falls in the window, by local day, and `--epic` keeps that
epic's stories (from `outcomes`). A `review` line counts once for each PR it names, as that PR's
story's (found through `outcomes`, so an epic's review reaches its stories), else as its target's. A
loop's PR is the URL on its `ok` `review` line, else its build's `outcomes` row's (the row of its
builder's latest `agents.tsv` line, as `outcomes` has one row per 7-field line), else `-`. Rounds
count per PR, as findings' `--round` numbers them (the n-th review of a PR is its round n): a build
on a PR starts after the rounds of the builds on it before. Each finding with a `--round` goes to one
loop, the one whose rounds hold its round (the last on its PR takes any later round), so two builds
on one PR never count a finding twice. A finding with no `--round`, or on a PR no loop has, counts
nowhere. Its rounds go in log order: an `ok` `review-agent` opens one, and a review agent started again
before the round closed moves its start; an `ok` `tell:findings`, a `findings-*` step-up (which takes
the tell's place), or the `ok` `review` or `merge` after the last tell closes it. A `decline-only`
line after that tell means the builder declined the findings and pushed nothing, so the `review` or
`merge` after it closes no new round. A `decline-only` line that comes while a round is still open
closes that round: its findings went by a line `flow` does not close a round on, such as a tell that
failed after herdr had sent it. The line names the round it ended, counted from the story's last
`story` line; when the builds since that line have fewer rounds, the build it ends gets rows up to it,
as a build does for a finding on a later round. A round no review agent opened has no minutes.

The first block is TSV `story pr round model minutes fixed declined step_up`, a row per round: the
builder's model (each build start and each step-up takes the next of the builder's `agents.tsv`
lines in a builder role, and a step-up's model is its `to`), the minutes from the review agent's
start to the round's close, the findings fixed and declined given to the loop with that `--round`,
and each step-up in the round as `<trigger>: <from> -> <to> ok`, or `failed` for one that failed
partway, after its builder was closed: a `step-up` or `step-up --resume` whose error says the builder
is closed, but the next did not start (trigger `?`), or a `tell` or `close` whose step-up failed
partway (a tell's has trigger `findings` and closes the round, and a findings step-up resumed after
it goes on that round). A step-up refused before it changed anything (`nothing was closed`) is not
one. A step-up before the first round shows on round 1, ending `before review`; a loop with no round
shows its step-ups on a row whose round is `-`. A PR whose findings name a later round than its
events gets rows up to it. The second block is TSV `story pr rounds end`, for each loop with a round, `rounds` its PR's last
round in that loop:
`held-for-lead` after an `escalated` line, or after a `review-finished` line with `verdict=held`
(and no `review-agent` start since) while the PR has not merged. Otherwise, once the PR merged (a
`merge` line, or merged in `outcomes`), `decline-only` when its last round ended on a `decline-only`
line or a `review-finished` line since the last `review-agent` start says `verdict=decline-only`,
`pass` when its last round fixed nothing and `merged-after-fixes` when it fixed something; else
`open`, which includes a PR that `review` handed over, with `verdict=pass` or none, and that has not merged. The last is one TSV
row over the loops with a round: the PRs (each once, loops with PR `-` left out), the median and p90
(nearest rank) of their rounds, the minutes spent in round 3 and later (a round with unknown minutes
adds none), the fixes, the share of them found in round 1, round 2, round 3
and later, and on the top rung (`escalate_ladder`'s last model; `-` with no ladder), the builds that
stepped up with their fixes per round up to and after the first step-up, and the failed step-ups.
Three more columns read the same PRs. `deferred` counts their findings declined with reason
`deferred`, read from all their `findings.tsv` rows, whatever their date. `deferred_proved_real` is
`<n> of <deferred>`, where `n` is the deferred findings that an escaped row on the same PR repeats
word for word. A row whose text only starts the same way does not count, and a deferred finding that
escaped twice counts once. It is `-` when nothing was deferred. `prs_4plus_rounds` is the share of
the PRs with four or more rounds, as `<pct>% (<n> of <prs>)`, or `-` with no PR.
With no story in the window it prints one line saying so.

The `start_failures` section asks whether a review agent that failed to start was started again.
A failed start is a `review-agent` line in events.tsv whose outcome begins `review-agent:
review-<slug> did not start`, `review-agent: review-<slug>'s start was unclear` or
`review-agent: review-<slug> took its brief`: the agent it opened did not start, may not have, or
took its brief and stopped on an expired login. A refusal before that, such as a bad PR URL or a builder
still at work, is not counted. It prints TSV `day failed restarted_10m
not_restarted`, one row per local day in the window with a failed start. `failed` counts the failed
starts that day. `restarted_10m` counts those followed, later in the log and within 10 minutes, by
an ok `review-agent` line of the same story; each failed start counts on its own, so a story that
failed twice before one ok start can count once each way. `not_restarted` is the rest. After a
blank line, TSV `slug failed_at` lists each failed start not restarted, with its UTC time from the
log. With no failed start in the window, the line `no failed review-agent start in the window`
replaces both. After a blank line, TSV `day retried saved` counts the starts swarm.sh tried once
more in a fresh pane because the first pane's shell did not take the agent's environment
([§ Building](reference-building.md#building), the agents' environment). Each such start is one
`start-retry` line in events.tsv. There is one row for each local day in the window that has any, and
`saved` counts the `ok` lines, where the fresh pane's shell took the environment. With none in the
window, the line `no start retried in a fresh pane in the window` replaces the block. `--epic` does
not narrow either block.

The `tell_refusals` section counts how often a tell was refused, by where it went and the state it
read. It reads the `tell` and `tell:<kind>` lines in events.tsv whose local day is in the window. A
refusal is a line whose outcome is not `ok` and is not a `queued:` or `replaced:` line. A `tell` or
`tell:findings` line whose outcome holds `herdr sent it the brief` is no refusal either: the
findings count as delivered, as the tell's round count does (internal/tellrounds' `FindingsTold`). It prints TSV `pane state tells
refused`. `pane` is `agent` when the agent name of the line's target has a line in agents.tsv (on
any day), and `other` when it has none. The target is the slug as it was typed, and its agent name
is the one `agent_name` gives it: lowercased and cut to 32 characters, among other changes. `state` is the line's `state=` field (§ Logs and outcomes). It
is `-` on a line with no `state=`: a tell that was sent, queued or replaced, a refusal before the
state was read, or a line written before the field existed. `tells` counts the lines and `refused`
the refusals among them. A queued tell has two lines, its `queued:` line and the line its delivery
logs, so it counts twice in `tells`. Each pane gets an `all` row first, then one row per state in
name order.
After a blank line, TSV `target could_not_reach` gives the refusals whose outcome starts `could not
reach`, per target, most first. With no tell in the window, the line `no tell in the window` replaces
both blocks. With tells but no `could not reach` refusal, the line `no could not reach refusal in the
window` replaces the second. `--epic` does not narrow it.

The `run_times` section shows how long `status` and `next` take, from the run-times log
(§ Logs and outcomes). Over the rows whose start falls in the window, by local day, it prints TSV
`command runs median_s p90_s over_60s`: one row per command, in name order, with its runs, the median
and p90 (nearest rank) seconds and the share of runs over 60 seconds. After a blank line, a by-load
block, TSV `command load runs median_s`, splits each command's runs by the 1-minute load at their
start: one row per command and load band (`<10`, `10-20`, `20+`, and `-` for a load that is `-` or
not a number), in command-name order then band order, with the runs and median seconds. A load of
exactly 10 or 20 goes in the band above. A command's time follows the machine's load, so a median
means little without it. Torn rows count nowhere: one
cut short, a time that does not parse, seconds that are not digits, or a command other than those three. With no log it prints a line saying so, and with no row in
the window another. `--epic` does not narrow it.

## The outer loop

Each finding that review fixed is logged with
`swarm.sh log-finding --reviewer <who> <kind> <PR> "<one line>"`, where the kind names the class of mistake
(`vacuous-test`, `denylist`) and `<who>` is the reviewer that raised it: `codex`, `fallback` (the agent codex-review starts in codex's place on a usage or rate limit, an unreachable codex or a timeout), `code-review` (round 1's `/code-review`, in rows from when a review agent still ran it), `ci` (a
PR review bot, a check-run note or a code-scanning alert), `conductor` or `lead`, or `skeptic` and `critic` for a plan review's finding on a board PR, and `split-critic` for the check on a large epic's split (commands/plan-epic.md step 0). A defect that a later fix finds in merged work is logged against the original PR with `log-finding --reviewer escaped <kind> <original PR>`. Its outcome is `escaped`: it counts toward the `recurring` block, but `outcomes` and flow's `reviewers` leave it out, since review missed it. A finding declined as `deferred` that a later round or fix finds real, and fixes, is logged the same way, against the PR it was deferred on, with its line copied exactly from the deferred row's text, so the two rows match. Each finding declined is logged with `log-finding --declined <reason> --reviewer <who>`, where the
reason is `out-of-scope` (outside the story's touches and **Done when**), `nit`, `wrong` or `deferred` (a finding the round cap held back from round 2, or one of the kinds `demote_kinds` lists held back before it, logged with no `--because`, since holding it back is the review agent's own call), and the row keeps it as a seventh field; `outcomes` counts fixed and declined apart, and its
`recurring` block counts the fixed and escaped ones, never the declined. `--round <n>` records the
review round a finding came from: the n-th review of a story PR is round n, the passing one included,
and a plan or board PR is round 0. The review agent and the conductor pass it on each finding they log, and flow's `reviewers` counts each round's yield from it.
A finding the code had already fixed when it was raised is logged with `log-finding --stale "<why>" --reviewer <who>`: its outcome is `stale`, the why is the row's ninth field, and only flow's `reviewers` counts it, in its `stale` column.
Before a minor release, `swarm.sh retro` lists each recurring kind that has no check yet
(§ swarm.sh retro, **recurring**), and you and the lead decide each.
A check is a story with `checks: <kind>` that adds a test, lint rule, hook or review-prompt line
that catches the kind, since a rule pasted into a prompt does not stop the mistake by itself.
Once the check merges, `outcomes` shows whether the kind came back less often.
The log is `.swarm/findings.tsv`, local to
the machine: date, kind, PR, the line, its outcome (`fixed`, `declined` or `escaped`; rows written before the
outcome column count as fixed) and the reviewer (`unknown` when a row was logged without `--reviewer`
or before that column existed), then a declined row's reason and, with `--round`, the round (after an
empty reason on a fixed row). A row with no round is round unknown. A declined row logged with
`--because "<one line>"` (the builder's own reason for declining) keeps it as a ninth field, after an
empty round when it has none, with tabs and newlines turned to spaces and cut to 200 characters as
the line is. The reports read only the first eight fields, so they count the row as they would
without it. `codex-review` with `SWARM_PR` shows it to codex (reference-building.md § Building). Columns added later go on the end,
so readers ignore any they do not know.

**Green means more than green checks.** A check can pass and still carry a failure note (a
code scanner often does), so the lead also triages `swarm.sh findings <repo> <pr>`: the notes on
every check run of the PR's head, and its open code-scanning alerts (the first 100 of each). Each is fixed, or rebutted in
the PR with a reason; none is silenced or dismissed.
GitHub's runner-migration notice (a runner image such as `ubuntu-latest` moving to a new version) is not about the PR and is not a finding, so it is neither fixed nor rebutted.
findings also reads the PR's diff and body.
A test the PR creates needs a line in the body with FAIL and its name, which the builder pastes from the mutation run.
A test is named on a line the diff adds: Go `func TestX`, Python `def test_x`, a `check` line in `tests/*_test.sh`, a JS `it(` or `test(`.
findings prints each test without one as `rules-unchecked`, with the command that logs it, `log-finding --reviewer ci`.
A test whose name is on a test line the diff removes is not new, so it is skipped: the PR changed its lines, or moved it from another file or elsewhere in the same one.
A removed line counts only where an added one would: in a test file, outside a heredoc.
A test named on no line the diff adds, such as a Go test whose body changed below its `func` line, needs no FAIL line.
A Go test whose body starts by skipping unless a flag is set is a recorder, and needs no FAIL line: it records a fixture when run with its flag, and skips in every other run, so it guards no rule.
Its first statement, past blank and comment lines, is `if !*<flag> {` or `if *<flag> == "" {`, and the next a `t.Skip`, `t.Skipf` or `t.SkipNow` call.
A builder runs the same check before the PR opens, with `swarm.sh fail-lines <body-file>` ([reference-building.md](reference-building.md#commands)).
A new `tests/*_test.sh` file is one test, named by its path.
A FAIL line covers it when it names the file by its path or bare file name, such as a bash runner's `FAIL <path> 3s`, or names one of its checks.
A stacked PR's diff holds its parents' commits until it merges the base in, and its body names each parent's PR after `Merge after`.
findings reads each parent's diff and skips each test a parent adds in the same file under the same name, so only the PR's own new tests need a FAIL line.
A new `tests/*_test.sh` file that a parent also creates is not one test: each check in it that the parent lacks needs its own FAIL line.
Each parent's diff is read from its base to the merge base of its head and the PR's head: the newest parent commit the PR holds, as the parent may have moved on after the PR's branch took it in.
A parent that `story` left out of the branch, for a conflict, has a merge base already on the base, so its diff is empty and it skips no test.
A parent gh cannot read gets a line, `FAIL lines: stacked parent <PR URL> not read (<the gh call> failed), so its new tests count as this PR's`.
Each gh call findings makes has 60 seconds; one that takes longer fails as gh failing would, with a line on stderr saying so.
A check run's notes or the PR's body that findings cannot read, or code-scanning alerts that are not JSON, stop it with exit 1 and a line naming what it could not read.
A list of check runs it cannot read prints no notes, and findings goes on.

### swarm.sh retro

`swarm.sh retro [--since <tag>] [--memory <dir>]` prints the report the lead works through at a release retro.
It is read-only: it changes no file in the project and logs no event.
Its one `gh` call is `gh api rate_limit`, once its flags parse: when either of GitHub's budgets has under half its limit left, or the read fails, it exits 1 before it prints the report, as `flow` does ([§ Flow and features](#flow-and-features)).
A refusal before a release names the reset time: wait for it, then run the retro again.
Its window starts on the tag commit's local day: the day its committer time (`git log -1 --format=%ct <tag>`) falls on in local time.
Each `findings.tsv` row is dated in local time too, so a decline logged on that day is in the window.
`--since` defaults to the newest `v<x.y.z>` tag on origin's default branch (the local `origin/HEAD`), without a fetch.
With `origin/HEAD` unset it stops and asks for `--since <tag>`, and a tag the repo does not have stops it with an error that names the tag.
The first line names the tag and the window's first day.
The second names the `swarm.sh` that wrote the report: its short commit when it runs from the top of a git checkout, or else the version in its `.claude-plugin/plugin.json` and that it is not a git checkout, as in the plugin cache.
Then the swarm binary runs each section in name order, under a `## <name>` heading.
Each list is a Go section with its marker, an empty file named `<name>` in bin/sections/retro/.
Each section gets the tag, the window's day, the project and board folders, the paths of `events.tsv` and `findings.tsv`, the memory folder, and a file of the declined out-of-scope and deferred findings since that day that no story has picked up.
A section that fails prints `error: <name>: exit <code>` under its heading and its cause on stderr, the other sections still run, and retro exits 1.
`retro` prints the lists together once every section has run, so anything a section writes to stderr comes before them.
A new list is a new Go section with its marker, and the runner does not change.
The whole command runs in the swarm binary.
With no binary, `retro` prints nothing on stdout: it stops with the binary's error on stderr and exits 1.
The lists, in name order:

**findings.** The declined out-of-scope and deferred findings since the tag that no story has picked up.
It lists a finding only while its newest row in `findings.tsv` is that decline, so a later `--filed` or fixed row drops it.
It also drops a finding whose text a story carries, by the same rule `swarm.sh next` uses for the findings it offers.
Each line is `<reason> <date> <kind> <PR>: <text>`, newest first.
With none, it prints `no out-of-scope or deferred findings open since <tag>`.

**incidents.** Each `user-caught` and `lead-hand` line (`swarm.sh intervene`) since the tag, with its date and text, and the other incident lines.
It reads `events.tsv` and takes each line's day in local time, as `flow`'s `incidents` section does, and leaves out a line dated before the window's first day.
Every `lead-hand` and `user-caught` line comes first, in full and oldest first, as TSV `day kind cause text`.
The text is what follows `<kind>: ` in the line's outcome, and the cause is its `cause=` field.
After a blank line come the other kinds that `flow`'s `incidents` section counts, as TSV `kind cause incidents first last`: the other `incident` lines, such as `wait-timeout` and `login`, and each stalled step-up, as kind `stalled step-up`.
Each kind and cause gets one row, with its count and the first and last day it was seen, and a line with no `cause=` field has cause `-`.
A part with no lines prints `no lead-hand or user-caught lines since <day>` or `no other incidents since <day>` in its place.
A missing `events.tsv` prints `no incidents: <path> does not exist`.
`flow`'s `incidents` section counts these kinds and prints no line's text.

**memories.** The lead's swarm-dev memory notes that are not yet placed in a story, a check or a rule.
The memory folder can be a store that also holds notes for other projects, so only swarm-dev notes are listed.
It prints one line for each swarm-dev note in the folder, `*.md` except `MEMORY.md`, the index: `<file>: <name> — <description>`, from the note's `name:` and `description:` lines.
A note counts as a swarm-dev note when its front matter has `project: swarm-dev`, at the top level or under `metadata:`, or when its `name:` or `description:` contains `swarm` in any case.
The filter reads only the front matter, so a note with `swarm` only in its body, or with no front matter, is skipped.
After the list, one line counts the notes it skipped, `<n> other notes skipped (not tagged project: swarm-dev)`, so a swarm-dev note that lacks the tag still gets noticed.
It reads only the `*.md` files in that one folder, never a subfolder or a session log.
`--memory <dir>` names the folder.
By default it is Claude Code's memory folder for the project: the projects folder (`CLAUDE_PROJECTS_DIR`, or `projects` under the Claude config folder), then the main checkout's path with each character outside `A-Za-z0-9` turned into `-`, then `memory`.
An empty folder prints `no memory notes: <dir> holds none`, and a missing one `no memory notes: <dir> does not exist`.

**reaped.** What was killed for running too long since the tag, from the `reap` lines in `events.tsv`.
It prints one row for each `reap` line on or after the window's day, in local time: the line's local day, its target and its outcome, then its `slug=` and `role=` fields when it has them.
Then it prints a count for each target, the most first.
The last line says that a fallback reviewer killed on its timeout writes no `reap` line, so the list is not every kill.
With no `reap` line since the day it prints `no reap lines since <day> in <events.tsv>`, and with no `events.tsv` it prints `no reap lines: <events.tsv> does not exist`.

**recurring.** The finding kinds that keep coming back and still have no check, with related kinds counted together.
It lists each kind fixed or escaped on 3 or more distinct PRs from the window's day to today, from `findings.tsv`.
Kinds are folded first, as `Fold` in `internal/recurring` sets out: `docs-misstate-code`, `stale-docs` and `docs-stale` count as `docs`, and `test-coverage` and `missing-case` count as `test-gap`.
A folded kind has a check once a `checks:` story for any name folded into it has merged, as `outcomes` finds one, and then it is left out.
So a kind whose check story waits in an open PR still shows until that story merges.
Each line reads `<kind>: <n> PRs, as <names>`, most PRs first, where the names are the kinds in `findings.tsv` that were folded into it.
With none, it prints one line saying no kind fixed on 3 or more PRs since the window's day lacks a merged check.
The `recurring` block of `outcomes` does not fold.

## Commands

**`swarm.sh dataset`**
Write `.swarm/dataset.jsonl`, one JSON line per merged story.
It reads GitHub's budget first, as `flow` does ([§ Flow and features](#flow-and-features)): under half, or a read that fails, stops it with exit 1 and the file left as it was, and the `outcomes` run inside it reads the budget no more.
Each line holds the story as the board PR merged it (text, kind, risk, touches, `depends_on`, `estimate_lines`, `easy` and the planner's model), and what happened: diff lines and files of its newest merged PR (the story and epic files left out), builds, findings rounds, fixed findings, rework within 7 days on any of its PRs (`outcomes`' rework column, which flow's `model_fit` reads too; null when `outcomes` could not judge one of its PRs, or one merged in the last 7 days), cost, minutes from start to merge, every model that built it and each escalation with its trigger.
`was_easy` is true when the story merged on its first build with at most one findings round, no rework and a diff under 100 lines (`was_easy_rule: 1`), and null when an unknown diff or rework is all that could decide it.
Nothing from the environment or the transcripts goes in.
It takes each merged story's PRs (URL, merge time, merge commit and commit headlines) from the PR list the `outcomes` run inside it made, or from the outcomes cache, with no gh call of its own.
It lists a merged story's PRs with `gh pr list --state merged` only where `outcomes` handed it none.
A story whose repo cannot be found, or whose PRs `gh` cannot read, is skipped and keeps its line from the last run, and so does any story the run does not read, so the file never loses a story.
When `gh` itself is down (`gh auth status` fails) or the logs cannot be read, it stops and leaves the file as it was.

**`swarm.sh flow [--since YYYY-MM-DD] [--until YYYY-MM-DD] [--epic <slug>] [--no-cache]`**
The project's numbers, a section each:

- `ci_health` (median CI minutes per PR head, red runs per PR and flakes, and the tests that failed in a run whose rerun went green)
- `conductor_wakes` (each conductor wake's reason, cache-read tokens, turn length, whether it acted and its event-to-action time, per reason and by session age; and the repo's pace: CI, review round, PRs opened and merge wait)
- `cost` (where the tokens went, with a row for the lead's own sessions, then the tokens on each ladder rung per step-up with how its build ended, and the share of builds that reached each rung)
- `epic_totals` (each epic's cost, start-to-PR and PR-to-merge minutes, and the share of its PRs that needed main merged in, beside the 55% baseline)
- `features` (each feature in `docs/features.tsv` against its metric and baseline, with the ones nobody uses or measures flagged for deletion)
- `gh_calls` (gh runs per hour by agent role and by subcommand, GraphQL and REST apart, with the paginated and watching runs that spend many requests, and each hour's share of the 5000, from the gh shim's `.swarm/gh-calls.tsv`)
- `holds` (one row per hold of a ready story: its epic, the first hold's reason and the minutes until its next build started, or how it ended with no build (`dropped`, or `removed` once its story file left the board), or `open`; then the built holds' minutes per reason class, `clash` when the reason names a PR or a hyphenated story that had started by then, `other` for anything else, give-up, closed this wave and `not held:` included)
- `idle_slots` (per epic, the minutes a story sat ready with no build and nothing it clashed with running, while its conductor ran and while none did, and the most ready at once)
- `incidents` (incident lines per day and kind, then API-error and auto-mode stops per epic, incidents per kind and cause, the stalled incidents and stalled step-ups with their bg, test and sign inputs, and the count of false stalls)
  Its last table counts the problems the swarm noticed first and those the user did.
- `lead_queue` (per day, the median and longest wait on the lead, and what still waits: held, escalated and kept stories, and PRs waiting for a merge; a kept story waits from its `kept` line until it is reviewed, closed with `--drop`, finished, dropped or reconciled; below it, when the window has any, a table of no-agent items: a started story with no agent (`no-agent`), a failed step-up (`step-up-failed`) and a review agent that never started (`no-review`).
  Under `merge = agent` a PR waits for a merge only when its story has a `costs:` value other than empty or `none`, unless `merge_costs = on`, and always when its story cannot be read from the board or git.
  Each runs to its `lead-woken` line from the newest close of the story's builder or review agent, or, with no close since its last start, from the first `no-agent` line or failed start.
  A `step-up:failed` line, a review agent's failed start and a `review` or `kept` line restart the clock, and a failed start while the builder still runs starts it only when nothing waits, and never opens an item.
  An ok start, an ok tell, a hold, an ok `upgrade` of the story's epic (but not for a failed step-up) and a reconcile that reopens the story end the wait unmeasured.
  Per day it gives the median and longest minutes (`-` when no item entered that day, though a wake did), the items not yet woken (open only while the story is ready) and `woken_while_working`: no-agent wakes for a story whose builder had started with no close or `step-up:failed` line since.
  A builder whose pane died without a close line looks the same in `events.tsv`, so a nonzero count is either an alert while the builder was working or a real alert for a pane that went with no close; the story's events and herdr show which.
  A failed review-agent start wakes the lead as `ok (no-review)` while its builder is listed, and as `ok (no-agent)` when the builder is gone too, since that poll prints the `no-agent:` line.
  Last, after a blank line, one row over the per-day table's items in the window, never the no-agent ones: `items`, `median_min`, `p90_min` (by nearest rank) and `max_min`, with `-` in each column when there is none)
- `merge_ins` (why PRs merged main in: a conflict, a clean merge while behind, or neither, with how many conflicts hit `docs/reference*.md` and the files conflicts hit most)
- `merges` (the stories finished per day, then merge's holds per day by kind)
- `model_fit` (cost against results per model and story class, then per model, effort, kind and risk over every size and area in a `by_risk` block, and builder subagents' share of build cost)
- `panes` (per review pane, the minutes from its story's merge or handover to its pane's close, or `open` with the minutes so far, then `over_30`, the panes past 30 minutes)
- `predictions` (per planner model, the precision and recall of `easy` against `was_easy`, and how many lines its size estimates were off by, from `.swarm/dataset.jsonl`)
- `review_loops` (per story PR, each review round's builder model, minutes, findings fixed and declined and step-up, how its loop ended, and totals for tuning the stop and escalation rules, among them the deferred findings, how many of those later proved real, and the share of PRs with four or more rounds)
- `review_wait` (per epic and over all, where the review wait of the PRs `time_in_state` counts went: stacked on a parent, merges of main, stopped review agents and review rounds, then the minutes no cause explains, and last the largest part)
- `reviewers` (findings each reviewer raised per kind, fixed or declined, the split critic's fixes beside the split-gaps it missed per split, review rounds per PR, and once findings carry `--round`, each round's yield and the round each story's review stopped in; `--epic` counts only that epic's PRs and lists them)
- `run_times` (per command, how many `status` and `next` runs, their median and p90 seconds and the share over 60 seconds, from `.swarm/run-times.tsv`, then a by-load block with each command's runs and median per load band)
- `start_failures` (per day, the review agents that did not start, how many of them an ok start of the same story followed within 10 minutes and how many it did not, then each one not restarted; then per day the starts tried once more in a fresh pane and how many that saved)
- `tell_refusals` (tells and refused tells per pane kind, agent or other, and the state each refusal read, then the `could not reach` refusals per target)
- `throughput` (builders at once, stories per chain, review wait and stacked starts, per epic)
- `time_in_state` (hours per epic in each state: held ready before a build, building, CI, review wait, fixing and merge wait, with each one's share, largest first, then the median and p90 minutes from a story going ready to its build starting, and from a PR going green, or opening if later, to its next review round starting, and the median and p90 minutes of the review wait phase)

**`swarm.sh handover <dir> [--memory <dir>]`**
Write into `<dir>` what another machine needs that git does not carry.
`<dir>` must be new or empty, and outside the project's repo and the board's, so the handover cannot be committed.
It must also be outside the `--memory` folder.
It holds `swarm/`, the project's `.swarm/` without session logs (no `*.jsonl` or `*.jsonl.gz`, nothing under a `sessions` folder).
No agent session id comes with it: `agents.tsv`'s session column is `-`, and so is every UUID in the files it copies but the store, since `events.tsv` names sessions in free text.
It also leaves out what belongs to this machine: `state/` (herdr pane records, which would claim panes of the same id on another machine), `launch/` (agent launch wrappers, which hold the environment values an agent started with), `locks/`, the lead's herdr workspace records, every lock and pid file, and `auto-mode-done`, which on a new machine would hide that auto mode's setup has not run there.
Of what is left, it copies only the records swarm.sh writes, each named in the `Keep` allowlist in `internal/handover/copy.go`.
Any other file is never read, and `RESTORE.md` lists it as skipped, so you can copy it by hand if the new machine needs it.
It does not list the store's own files (`store.db`, `store.db-journal` and `store.lock`), since a copy of them by hand can be torn.
It also holds `swarm/store.db`, a whole copy of the project's store (`.swarm/store.db`) that SQLite makes, so it is sound even while another command writes.
Only its owner can read that copy.
Nothing is taken out of it, while the other files lose their UUIDs.
With a store, `handover` prints `handover: swarm/store.db is a whole copy of the store, with the lead's request lines in it, and only you can read it`.
With none it prints `handover: no store to copy, as .swarm/store.db is not made yet`, and the handover holds no `store.db`.
A store that is damaged, or cannot be copied for another reason, fails `handover`, which gives the reason and exits 1.
Once the store holds the lead's requests, an open one belongs to whoever leads on the machine that takes the copy.
It also holds `board.patch` (the main checkout's uncommitted board edits, new files too, against its `HEAD`), `snapshot.md` (the open PRs and this project's agents) and `RESTORE.md` (the commands that restore each part into a fresh clone, run from the clone's root with `HANDOVER_DIR` set to the handover's path on the new machine; with the board in a repo of its own, the patch goes in that repo's clone, and `board_dir` may need to name its new path).
A file or folder whose name looks like a token, key, secret or password is never read; `RESTORE.md` lists it as skipped, beside any symlink.
A name that is a story, epic or agent slug swarm.sh knows, alone or with `.md`, is its own record, such as `board-state/stories/<slug>`, and is copied whatever words the slug holds.
A credential file's type (`.pem`, `.key`, `.env` and the like) is skipped whatever its name.
The lead's memory folder goes in `memory/` only when `--memory <dir>` names it.
Of that folder, it copies only the notes (the `*.md` files at any depth) and lists every other file as skipped.
Nothing is pushed or published.
Each git, gh and herdr call it makes stops after 60 seconds (`SWARM_HANDOVER_WAIT`), and then counts as a call that failed.

**`swarm.sh intervene <kind> <cause> "<one line>"`**
Log a time a person had to step in: `lead-hand` (the lead acted by hand where a command should have) or `user-caught` (the user found a problem first), and why, a cause from `Causes` in `internal/intervene/intervene.go`.
It writes one `incident` line with the field `cause=<cause>`, which `flow`'s `incidents` section counts.
An unknown cause fails and lists the causes.

**`swarm.sh log-finding [--declined <reason> [--because <why>] | --filed | --stale <why>] [--reviewer <who>] [--round <n>] <kind> <PR URL> <text>`**
Log a review finding by kind.

- `--because "<one line>"` adds the builder's own reason for the decline, which codex sees on the PR's next review; it is refused without `--declined`.
- `--declined <reason>` records one that was declined (`out-of-scope`, `nit`, `wrong` or `deferred`).
- `--filed` records that the lead filed a declined out-of-scope or deferred finding as a story, so `swarm.sh next` stops offering it; no report counts a filed row.
- `--round <n>` records the review round it came from (0 for a plan or board PR).
- `--stale "<why>"` records one the code had already fixed when it was raised, and why in one line; it is refused beside `--declined` or `--filed`.

The reviewer is codex, fallback, code-review, ci, conductor, lead, skeptic, critic, split-critic (the check on a large epic's split), or escaped for a defect found after its PR merged; a gap in a split that a later plan or build finds is logged `--reviewer escaped split-gap` against the split's board PR.

**`swarm.sh outcomes`**
It reads GitHub's budget first, as `flow` does ([§ Flow and features](#flow-and-features)): under half, or a read that fails, stops it with exit 1 and no row.
One row per build: model, cost and tokens by type, review rounds and other tells, its epic, whether its PR and its story merged and when, findings fixed and declined by reviewer, when it started, why it was last closed, its escalation steps, and minutes from start to PR and from PR to merge.
Once a story's PRs can no longer change, they are read from gh once and kept in `.swarm/outcomes-prs.tsv`.
That is a story off the board, with its text or without, or on the board with status `blocked`.
Its gh answer must also have no PR open and no check still running; an answer with no PR at all is kept too.
A story on the board in any other status is read every run, since its build may not have opened its PR yet.
A gh read that fails is never kept, and neither is a story whose text could not be read.
Each kept line also holds the URL, merge time, merge commit and commit headlines of each of the story's merged PRs, and is empty there when none merged.
`flow` then reads them from there instead of asking GraphQL on every run, and `dataset` reads them there too.
`dataset` also takes each merged story's PRs from the merged lines `outcomes` hands it, kept or just read, so a kept story costs no gh call in any order of `flow`, `outcomes` and `dataset`.
The cache is keyed by the story's newest build, so a rebuild reads gh again.
A PR opened by hand for a kept story, with no new build, stays unseen until `flow --no-cache`.
A cache that cannot be written is said on stderr and the report still prints.

**`swarm.sh retro [--since <tag>] [--memory <dir>]`**
The release retro's report, read-only, whose one `gh` call is the budget read: the tag and the day its window starts, the `swarm.sh` that wrote it, then one list per section. [§ swarm.sh retro](#swarmsh-retro) describes the window, the runner and each list.

**`swarm.sh swarms`**
Print every swarm herdr runs on the machine.
For each workspace labelled `swarm-lead · <label>` it prints `<label>  <dir>`, then a line per workspace of that project, the lead's first: `<workspace label>: <agent>, ...`, or `no agents`.
An agent herdr gives no name shows as `<pane id> (no name)`.
An agent's state is left out: herdr's word for it is not its session's, and the sessions are other projects'.
The lead's dir is its first pane's.
Each pane counts as in the nearest folder at or above its own that has `.claude/swarm/config`.
A pane in a story worktree (`<dir>-wt/<slug>`, or a folder in it) counts as in `<dir>` when `<dir>` has that config.
A pane in another repo's worktree (a `-wt` folder with no swarm config) is skipped.
A workspace's dir is its first pane's, as conductors find their own workspace.
Another workspace is the project's when its dir is the lead's, or is a project whose last `board_dir` holds the lead's dir (a board kept outside the repo), or when the project's `.swarm/lead/agents-workspace` record holds the workspace's id and label, as for a lead-agents workspace whose panes are all in other repos' worktrees.
That record is read from each project some pane is in.
A lead that runs in a board outside the repo, with no pane open in the project itself, leaves nothing that names the project, so its lead-agents workspace is left out until a pane opens there.
Its label must also start `<part> · `, where `<part>` is the lead's label, the folder's name, or the folder's name with that folder's own path hash.
So `app-2 · e1` never lands under `app`, and two folders called `app` keep their own workspaces.
A workspace no lead owns is left out, and so is one an older swarm.sh labelled without ` · ` (a bare `backlog` or `<epic>`).
With no lead workspace it says so.
It reads herdr's workspace, pane and agent lists once each, each cut after 30 s (`SWARM_REPORT_SECONDS`), and exits 1 naming the list when herdr cannot give one in time.

**`swarm.sh where <agent>`**
Print where one of this project's agents is: its pane id, its workspace's label and its tab's label, as `<agent>: pane <pane>, workspace <label>, tab <label>`.
The workspace label is `-` when herdr gives none: the workspace has no label, or herdr could not list them.
A tab herdr gives no label for, or whose list herdr could not give, shows the name swarm-dev gave the tab (its tab record's) with the tab's id, `tab t1 (w1:t3)`, as `status` does, so it reads apart from a herdr label.
When herdr gives no tab id either, the name shows alone.
`<agent>` is a story's slug, `review-<slug>`, `conduct-<epic>` or a herdr agent name. herdr lists every project's agents, and two can share a name, so only an agent in a pane this project opened counts.
When herdr lists no such agent there, it says so and exits 1.
Each of its herdr reads is cut after 10 s: a cut agent list exits 1 with `herdr gave no agent list`, and a cut workspace or tab list shows as one herdr could not give.
When it cannot read the panes this project opened from its tab records, it says so and exits 1.
