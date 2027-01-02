# Running swarm-dev: the details

*For v0.30.0.* The [README](../README.md) is the short introduction. This page holds the detail for
someone already running a swarm: each step of a run, every stop and what to do, the commands for
watching it, the safety rules, updating, and the test tooling. The full rules, settings and logs are
in the [reference](reference.md).

## Each step of a run

1. **Write the work.** `/swarm-dev:hld <title>` opens a co-author agent in its own pane. Together
   you write the high-level design (HLD): a release's worth of work, and the `grants:` that say
   what the swarm may do under it without asking you. A reviewer agent attacks the draft. Once you
   agree it, `/plan-hld` splits it into epics. You agree each epic with `/swarm-dev:epic <title>`,
   which also writes a single epic from scratch: the problem and its evidence, goals that can be
   checked (**Done when**), what is out of scope, and your part. Nothing is planned until you
   agree it. `swarm.sh board-pr` refuses a board PR that sets an epic `active` without your
   agreement, a parent epic, an HLD that grants `epics`, or `lead_epics = on`.
2. **Plan.** `/swarm-dev:swarm` splits the agreed epic into stories of one PR each. A survey agent
   reads the code, a lead agent writes the stories, and skeptic agents (on risky stories only), codex and a critic try to
   refute them. You approve the result, which is then written to the board. An epic too large for
   one run is split into smaller epics first.
3. **Build.** A conductor agent starts one builder per story. Each builder works in its own git
   worktree and opens a PR. When the PR opens, the conductor starts a review agent for it, and from
   then on the PR is that agent's: the conductor never reviews or merges it. The builder had codex
   review its change before it committed. Once CI is green, the review agent checks the PR (the
   dropped-lines check, and that the PR body records the codex loop), and the builder fixes what it
   finds. When a review finds
   nothing left to fix, the review agent merges the PR or hands it to you (step 4). A story that fails twice is rebuilt once on Fable, the most capable model,
   then handed to the lead. One story waits for another only when they clash: their `touches`
   name the same file in the same repo, and either the same part or both the bare file. Parts match
   word by word, skipping a leading `§`, `#`, "the", "a" or "an", and a part also matches a longer
   one that starts with it: `merge` matches `merge queue`, and `merge queue` does not match
   `merge base`. A bare file does not clash with a part of that file.
4. **Merge.** By default you merge each green, reviewed PR yourself. The lead, or the PR's review
   agent, merges one only when the agreed HLD over its work lists `merge` in its `grants:`.
   The lead also merges one you ask it to, with `swarm.sh merge --asked-file` and your words.
   With `merge = agent`, the review agent merges it, except a story marked `costs: money` and a story PR
   that changes `.claude/`, `.github/`, `hooks/` or a root `Makefile`, which wait for you.
   `merge_costs = on` lets it merge the `costs: money` ones, and `merge_protected = on` the others.
   Or ask the lead to merge one of them, and it does with `swarm.sh merge --asked-file`.
   In that mode no conductor starts until your Claude Code settings allow
   `swarm.sh merge` (step 3 of Getting started names the rule). `swarm.sh conduct` prints the rule
   to add, and so does `swarm.sh next` while it waits on a working conductor. After a merge, main is
   judged by the checks it requires, and any other red check prints a `warning:` line. A required
   check that fails in GitHub Actions is rerun once; if it passes then, merge prints a `flaky:`
   line. If main is still red, the swarm writes a story to fix it and builds that first.
   A PR the merge queue drops only on a flaky test it does not change goes back in the queue once.

Your own Claude session is the lead. It runs `/swarm-dev:swarm`, watches the agents, and does the
stories no agent may: real cloud, credentials and anything hard to undo. Your steps in those are
marked **You:**.
It makes the routine calls without asking you: restarting a stuck agent, starting reviews and conductors, throttling load, and a `--force-with-lease` push to a story branch once the PR's diff is unchanged and every commit is signed.
It logs each one with `swarm.sh intervene`, and still asks you about held merges, **You:** steps, money, credentials and your own settings files ([the lead's rules](../commands/swarm.md)).
The board is plain Markdown in your repo, so a run can stop anywhere and the next
`/swarm-dev:swarm` picks up where it left off.

## Every stop, and what to do

| You see | Do |
|---|---|
| a draft HLD | finish it with the co-author, then agree it; its `grants:` are yours to set |
| proposed epics | agree each with `/swarm-dev:epic`, or say what to change |
| a draft epic | finish it with the co-author, then agree it |
| a draft epic the lead sets active (`draft epic: <slug>, the lead sets it active (<why>)`) | nothing: its `parent:` is active or split, an agreed HLD over it grants `epics`, or `lead_epics = on`, so the lead sets it active in a board PR |
| a staged epic (`staged epic: <slug>, stage v<T>, after v<P>`) | nothing: once the base has a tag at or above `v<P>`, the lead sets it active in a board PR, which you merge unless `merge = agent` or the HLD grants `merge`. Leave that PR unmerged to say not yet. To take an epic out of its stage, drop its `stage:` or `hld:` |
| proposed stories | approve them, or say what to change |
| a `lead` story | say go, and do its **You:** steps |
| `superseded: another lead took over at <time>, exit: end this session` | end that session: another session leads the board, and this one started nothing |
| `superseded: a background session takes no lead from session <id>, exit: end this session, or the user types swarm.sh lead --take-back in it if it should lead` | end that session: it is the background copy Claude Code left when you exited a session and kept its tasks. If it should lead, type `! swarm.sh lead --take-back` in it |
| a PR waiting for you | merge it, ask the lead to, or close it to send the story back; one under an HLD that grants `merge` the lead lands itself |
| a PR waiting for its review agent in an epic with no conductor | nothing: `swarm.sh next` starts that epic's conductor after any step, and prints `started: <conductor> (swarm.sh conduct <epic>)`; the conductor then starts the review agent |
| a session that took the lead from one still open (`took-over: this session took the lead at <time> from the session with pid <pid>, ...`) | nothing: the old session no longer leads. Close it when you like; `next` says this once |
| a retro before a minor release (`retro v<x.y.z>`) | do the `retro-v<x-y-z>` lead story's **You:** steps with the lead: pick the version, decide what becomes of each item `swarm.sh retro` lists, and land `retros/v<version>.md` by board PR. Then `next` offers `release v<version>` |
| a `blocked` or `later` item | nothing, or set it `ready` / `active` to start it. For a `later` epic, say go and the lead sets it `active` with `agreed: <today>` |
| an agent's login expired | run `/login`, then tell `/swarm-dev:swarm` it's done |
| `<slug> was not started: the gh login has expired or is missing` (or `the Claude login`) | run the exit it names, `gh auth login` or `/login`. Each conductor tries its story again every 5 minutes, so its builds then go on by themselves. If you started the story by hand, start it again |
| an agent says "Not logged in · run /login" on Bedrock or Foundry | close the pane and start a fresh session: `/login` does nothing there, and a resume keeps the dead token |
| `swarm.sh review` refuses with "also has <url>" after a repo move | run `swarm.sh review <slug>` again with both PR URLs |
| "API rate limit exceeded" (HTTP 403) | nothing for a read `gh_api` covers: it goes by GitHub's other budget. For any other call, wait for the reset and run it again; `gh api rate_limit` can show GraphQL with room while GitHub refuses it. With REST alone spent, create a PR with `gh pr create`, which spends GraphQL |
| the wrong session leads (`superseded: another lead took over at <time>` in the one you want) | type `! swarm.sh lead --take-back` in the session you want to lead, then run `/swarm-dev:swarm` there again |
| "Your computer went to sleep mid-response" on an agent | nothing: `wait --lead` resumes it once per stop |
| "API Error: Can't reach the API server (ENOTFOUND)" or another network error on an agent | nothing: once the network answers, `wait --lead` resumes it once per stop |
| `swarm.sh merge` refuses with "the read failed on the network after 3 tries" | run `swarm.sh merge <url>` again: the head was never read as red |
| `swarm.sh merge` stopped a PR while GitHub's budget was spent, and its line ends `turn auto-merge off by hand` | wait for the reset `gh api rate_limit` names, then turn auto-merge off and take the PR out of the merge queue on GitHub |
| a reviewed green PR conflicts at merge in a list file (`docs/port/*.tsv`) | nothing when `swarm.sh merge` prints `resolved:`, as it kept both sides itself. After `not resolved:`, pull, merge origin/main into its branch, keep both sides of the list, push |
| the guard refuses a merge as "joined to another command" or "written to a file" | run `swarm.sh merge <url>` alone in its Bash call, and write text that quotes a merge with the Write tool |
| a restored pane with no agent, whose shell says the `swarm` binary its command starts is not there | run `swarm.sh restart <slug>`: it reopens the builder's session in a new pane. Claude Code has removed the plugin version that started the builder, so run `swarm.sh upgrade` too, or the next herdr restart ends the same way |
| an agent waiting on a prompt or a dialog, or in manual mode | answer the prompt in the pane the lead names, or turn manual mode off there. The lead hears of most within a poll. Manual mode turned on, or a dialog opened, at an idle box can take up to 5 minutes, and a slow pane read ahead of it can add a poll. A ready story's builder in manual mode it handles itself: it closes the pane, then restarts or holds the story |
| an agent stuck | read its pane (`herdr agent read <agent>`), then type into it or close it (`swarm.sh close <agent>` keeps its open PR and puts the story in review with it; add `--drop` to close the PR and build the story again) |

## Watching a run

| Command | What it shows |
|---|---|
| `swarm.sh status` | First, a No agent section for any story whose build started but has no agent working on it, or whose PR's review agent never started or went, each with the command that fixes it. Then agents that need a look, each with its pane, workspace and tab, what waits on you, and what runs next, with any `idle:` lines `next` prints for blocked stories, ready stories with no build, epics that can start and active epics with no plan running. |
| `swarm.sh waits` | What waits on you and nothing else: each merge, decision, question and expired login, with how long it has waited and its link. |
| `swarm.sh waits --decisions` | Only what you have to decide or answer, oldest first, each with the stories and epics it holds up. Read it before you leave the swarm to run. |
| `swarm.sh where <agent>` | Which workspace and tab one of this project's agents is in, and its pane id. `<agent>` is a story's slug, `review-<slug>`, `conduct-<epic>` or the agent's herdr name. |
| `swarm.sh work` | Every story and epic that is not done, the longest quiet first, each with its owner, what it waits on and when it last moved. |
| `swarm.sh swarms` | Every swarm running on this machine, whichever project you run it from: each `swarm-lead · <project>` workspace with the folder its lead runs in, then that project's other workspaces with their agents. |
| `swarm.sh flow` | Cost, CI health and the flaky tests, where stories spent their time (including how long a ready story waited for its build, how long a green PR waited for its next review round, and how long ready work sat with no build while its conductor ran), how each model did, how well the planner guessed which stories were easy and how big, what each review round found, and which agents spend GitHub's API budget. Finished GitHub history is cached in `.swarm/gh-cache/`, so a second run asks GitHub only for what is open or new (`--no-cache` reads it all again). |

`swarm.sh work` also lists what you asked for, above those rows ([Where everything stands](#where-everything-stands)).

`swarm.sh status` gives its herdr, gh and claude reads, each agent's pane read included, and its git fetch and ls-remote, 30 seconds in all, and a last `skipped (over 30 s): ...` line names any read it cut.
The Stacked, Waiting on you and Next sections start only before that deadline.
One due past it is skipped: its heading says `skipped (over 30 s)`, and the last line names it after the cut reads.
A section that started in time finishes.
To see where a slow `swarm.sh status` run spends its time, run `SWARM_REPORT_TIMES=1 swarm.sh status`.
It writes one `time: <section> <seconds>` line to stderr per section, in order (no-agent, agents, stacked, waiting, next, idle), then `time: total <seconds>`.
Stdout does not change.

`swarm.sh waits` lists what `swarm.sh status` has under Waiting on you, without the rest of the report.
It checks each PR as `swarm.sh ready` does: a row that ends `ready: <sha7>` is yours to merge, and one that starts `not ready:` gives every reason.
`swarm.sh status` checks none, so its PR rows say `(ready: not checked)`.
A `refused merge:` row is a PR whose merge Claude Code denied the swarm, with its reason: it waits for your yes.
Outside herdr it says that the questions and logins were not checked, since only herdr knows the agents.
A login that kept a build from starting is listed there too.
Once you have logged in again, the next `swarm.sh waits` takes it off the list.
`swarm.sh waits --projects` prints that list for every project you have led on this machine, each under its path.
It names a project whose folder has gone.

### Where everything stands

`swarm.sh status` and `swarm.sh waits` list what needs someone now.
`swarm.sh work` lists the rest too: each story and epic on the board that is not done, later and draft ones included.
Run it when you want to know who has a piece of work, or which one nothing has happened to for a while:

```text
What you asked for, the longest quiet first
  request 3: owner lead, points to story add-cart; recorded 2 d ago (2026-12-30T09:12:40Z), last moved 3 h ago (2027-01-01T10:02:11Z check's result): Let a shopper add an item to the cart
  request 1: owner lead, points to nothing; recorded 9 d ago (2026-12-23T16:20:05Z), dropped 4 d ago (2026-12-28T08:01:37Z): Try a darker theme
Who led over the last 30 days, and so had the requests
  session 1f0c7a52-6d0e-4a55-9a53-0c1b8e0d7f21: since 2026-12-20T08:55:10Z
  who led before 2026-12-20T08:55:10Z is not known: the lead file starts then

Open stories and epics, the longest quiet first
  epic checkout: owner user, waits on the user: draft epic; last moved 12 d ago (2026-12-20T09:14:02Z, board commit)
  story add-cart: owner builder, waits on failed check: https://github.com/o/shop/pull/7; last moved 3 h ago (2027-01-01T10:02:11Z, check's result)
```

The first part is what you asked for, as the lead recorded it.
A request stays there after it is done or dropped, with the date.
The lead has every request, so the list under them says which session led, and when.
With none recorded, the part says `no request is recorded`.
When the requests cannot be read it says so and why, which does not mean that there are none.
An agent that runs `swarm.sh work` does not see this part.

In the second part, the owner is whoever has to act next.
The last movement is something that happened to the work, such as a commit or a finished check.
A note, a report or a hold is no movement, so a story that agents only talk about still grows old in the list.
When something could not be read, the row says what and why after `not read:`, and its age becomes `3 h ago or less`.
Run it inside a herdr pane: outside one it cannot see the agents, so a story that may have one has the owner `not known`.
It changes nothing. [reference-lead.md § Commands](reference-lead.md#commands) says which events count and how the owner is chosen.

The other commands are ones the lead runs. [reference.md § Commands](reference.md#commands)
links to the Commands section at the end of each reference file.

## What you asked for

The lead can record what you ask for, so that a restart, a `/clear` or a new lead does not lose it.
It writes your request as one line to a file and runs `swarm.sh request add <file>`, which prints the request's id.
Only the lead's own session may do this; an agent is refused.
Once the story, epic or PR that a request points to has merged or finished, the lead's next `swarm.sh reconcile` marks the request done, with the time.
The requests are in `.swarm/store.db`, a SQLite file on this machine that only you can read and that git ignores.

The lead also notes which story, epic or PR your request became, once there is one (`swarm.sh request point`).
Tell it when you no longer want something, and it drops the request (`swarm.sh request drop <id>`).
To have your words removed from the store as well, ask it to forget the request (`swarm.sh request forget <id>`).
A store that was moved aside as damaged, as below, keeps them until that file is removed.

On a full disk, or when another process has the store locked, the command says that nothing was stored, and the lead still has the text in its file.

When the store is damaged, the next command that writes to it moves it aside as `.swarm/store.db.damaged-<UTC time>` and starts a new one.
It leaves the lead a note that names the moved file.
The new store starts empty, with its ids at 1 again.
To get your open requests back, run this from the project's root, with the file the note names:

```bash
sqlite3 <the file the note names> "SELECT id, line FROM requests WHERE ended IS NULL"
```

Then have the lead record each one again.
How much it prints depends on the damage: where SQLite cannot read the file, those requests are gone.
`swarm.sh tidy --yes`, which the lead runs by itself, removes the moved file after 30 days.

When you go back to an older version, it refuses a store that a newer version has changed, and leaves it as it is.
It says which version to install, so `swarm.sh update` puts it right.

[reference-lead.md § Commands](reference-lead.md#commands) has the command's full entry.

## Notifications

While `swarm.sh wait --lead` runs, it shows you a desktop notification when something new waits on you, so you need not watch the lead's pane.
Each thing is sent once, and everything new at one moment comes in one notification.
One item gives its name and link, such as `shop: merge add-cart https://github.com/o/shop/pull/7`.
Several give a count of each kind, such as `shop: 4 new: 4 merge. See swarm.sh waits`.

These come at once:

- a question an agent asks, with its pane
- an expired login that stopped an agent or kept a build from starting
- a merge that Claude Code refused the swarm, once for each PR, whatever its checks say
- a PR that is yours to merge, once `swarm.sh ready` would call it ready
- a decision that holds up other work, such as a `kind: lead` story that blocks another

A PR that could not be checked comes with `(not checked)`, so it may not be ready.
A PR comes again when it is reviewed at a new head.

These are grouped, and come at most once every `notify_minutes` (30 by default):

- a `kind: lead` story that holds up nothing
- a story or an epic set `later`
- a draft epic or HLD that waits for you
- an HLD that cannot be planned
- a PR that closing its agent left open with no review

Two settings in `.claude/swarm/config` change when they come:

- `notify_minutes`: the least time between two grouped notifications.
- `quiet_hours`: when none comes, such as `22:00-07:00` in local time. What is new then comes after the quiet hours end.

To turn them off, set `SWARM_NOTIFY=off` in the environment of the session that runs `swarm.sh wait --lead`.
None comes over SSH or from an agent's session either.

On a Mac the sender's name is Script Editor, since macOS's own `osascript` shows them.
If none shows, allow Script Editor in System Settings, under Notifications.
On Linux they go through `notify-send`, which has not been tried on a real desktop.

### What the outside check sends

When the lead itself stops, no `swarm.sh wait --lead` is left to tell you anything. The outside check covers that case.
It runs outside any Claude session, every 5 minutes, and looks at each project by itself.
It only sends notifications. It starts no session or agent, and never merges, answers or stops anything.
[The outside check](#the-outside-check) says how it is installed and removed.

It sends these at once:

- The lead's session has ended. It waits for a second run to find the same, so this takes up to 10 minutes.
- The lead's session is open, but no `swarm.sh wait --lead` has run and the lead has done nothing for 15 minutes. A long turn looks the same from outside, so it says only that the lead is quiet.

Each stop is sent once, and only when an agent is at work or something waits on you.
The same notification counts what waits on you, such as `shop: the lead has been quiet for 20 min: in its session, run swarm.sh wait --lead. 12 waiting on you, 12 new: 12 merge. See swarm.sh waits`.

While no `swarm.sh wait --lead` runs, it also sends what newly waits on you, by the rules and settings above.
While one runs, it sends those things itself and the check leaves them out.

Some things it cannot see:

- A question an agent asked after the last `swarm.sh wait --lead` ended is in no record. You hear only that the lead has stopped.
- A lead you resumed but have not yet told to run `/swarm-dev:swarm` still counts as ended.
- When `gh`'s only login is a token set in a shell, the check has none. It then sends each PR as `(not checked)`.

## The outside check

When the lead's session ends, or stops watching, nothing inside Claude Code can tell you.
The outside check can, as your system's scheduler runs it: launchd on macOS, systemd on Linux.
It looks at all your projects every 5 minutes, starts no session and only ever shows you a desktop notification.

The lead installs it once you say yes.
It writes your words to a file and runs `swarm.sh outside-check --install --asked-file <file>` from a swarm project.
You need it once for each machine: every run of the job looks up the installed version of the plugin, so an update needs no new install.
If you switch to another install of the plugin, such as the prerelease, run it again from there, and the new job takes the old one's place.
It covers the projects whose lead has run `swarm.sh lead` since v0.54.0, which adds each to `$HOME/.swarm/projects`, and no others; `swarm.sh waits --projects` lists the same ones.
The job keeps the environment it was installed with (`PATH`, the herdr socket, `SWARM_PROJECTS`): after you change one, install it again.
After a plugin update the job finds no binary for the new version until any `swarm.sh` command has run in it, which fetches the binary; the job then starts again by itself.

The install makes these files and prints each one:

- `~/.swarm/outside-check/swarm`, a copy of the plugin's binary, which no plugin update removes.
- On macOS, `~/Library/LaunchAgents/swarm-dev.outside-check.plist`.
  When it is loaded, macOS shows a notice of its own about a background item, which is this job.
- On Linux, `swarm-dev.outside-check.service` and `swarm-dev.outside-check.timer` in `~/.config/systemd/user`.
  systemd adds its own link to the timer in `timers.target.wants` there.
  The Linux job has been tested only against a stand-in for systemd, never with a real one.

The job's runs keep one more file, `~/.swarm/outside-check/ran`, with when the last one began and what it could not check.

To take it all out, run `swarm.sh outside-check --remove` from a swarm project.
It unloads the job, then deletes those files and the `outside-check` folder.
It works with any of them missing, and says so when nothing was installed.
`SWARM_NOTIFY=off` in your shell does not reach the job, so `--remove` is what turns the outside check off.
Do this before you uninstall the plugin: the command goes with the plugin, and the job would stay.

When one of them stops, it prints one line that says why and exits 1:

- `--install` changes nothing, and leaves a job that is already there loaded, when:
  - the file is missing or holds no words;
  - this is not the copy Claude Code's record names for your user: restart Claude Code after an update, and do not run it from a checkout;
  - `SWARMDEV_BIN` names another binary than the plugin's own;
  - this version's binary has no `_outside-run`, the command the job runs;
  - no notification can be shown from here, such as over SSH;
  - other users can write to a folder that one of the files goes in.
- If the job cannot be written or loaded, `--install` takes out all it wrote.
  The old job has gone by then, so nothing is installed.
- If the scheduler still holds the old job after 70 seconds, or gives no answer, both keep every file. Run the command again.
- `--remove` deletes nothing in a folder that other users can write to, and names what it left there. The job is unloaded all the same.
- Neither runs in an agent's session.

## Workspace labels

Every herdr workspace swarm.sh opens for a conductor or the lead's agents, and the lead's own, is
labelled with its project:

- `swarm-lead · <project>`: the lead's own workspace and tab, relabelled by the first swarm.sh
  command the lead runs there after `swarm.sh init` (any but `version` and `update`).
  The swarm binary does it just before it runs that command.
- `<project> · <epic>`: an epic's conductor and its builders.
- `<project> · backlog`: the backlog conductor and the one-off stories it builds.
- `<project> · lead-agents`: the agents the lead starts itself, such as the HLD co-author or a
  planner, so they stay out of the lead's own workspace.

`<project>` is the project folder's name, with a short hash of its path after it when another folder
of the same name already has a workspace. A conductor reuses a workspace only when its panes say it
is this project's. Two folders of the same name can still get the same label, for example when
both start a conductor at the same moment, when one sits in a folder whose name ends in `-wt`, or
when one's workspace has only its builders left
([reference-building.md § Building](reference-building.md#building)).

## Cost and safety

Every agent is a full Claude Code session on your own logins, so a run spends real tokens. On one
project a story's build averaged $5.75, or about $9 per merged PR with planning and review
included, at list prices. `swarm.sh flow` shows where your own tokens went.

- No agent touches real cloud or credentials. That work is a `lead` story, done in your session
  while you watch.
- Agents start with a short list of environment variables. Any other variable you exported reaches
  an agent only when its story names it under `env:` or the board's config lists it in `agent_env`.
  With Foundry on, its `ANTHROPIC_FOUNDRY_*` and model settings pass to every agent too. With Bedrock
  on, so do its `AWS_BEARER_TOKEN_BEDROCK` key and model settings. On a Claude subscription there
  is nothing to pass: agents use your logins through `HOME`. On Bedrock, `AWS_ACCESS_KEY_ID`,
  `AWS_SECRET_ACCESS_KEY` and `AWS_SESSION_TOKEN` pass only when a story's `env:` or the board's `agent_env` names them; a profile
  or SSO login reaches agents through `HOME` and `AWS_PROFILE`.
- In a swarm project, a plugin hook guards every Claude session. It refuses raw PR merges (merges
  go through `swarm.sh merge`), a `git checkout` that would drop changes, a `git reset --hard`,
  `restore` or `clean` that would drop uncommitted work in the main checkout, and an agent's `pkill`.
  In every session, yours too, it refuses a `kill`, `pkill` or `killall` that sends a stop signal (`kill -STOP`), since a frozen agent breaks its pane: hold a story with `swarm.sh hold --lead`, or end an agent with `swarm.sh close`.
- Nothing merges until you say so, unless you set `merge = agent`, or the agreed HLD over the work
  lists `merge` in its `grants:`, which only you set. `swarm.sh grants <PR URL>` shows the HLD and
  its grants. `swarm.sh merge` reads the grant at the head it merges, and refuses if a push has moved
  the head. Under `merge = human`, the lead merges a release only when every story merged since
  the last tag is under an agreed HLD that lists `release`.
  `swarm.sh merge --release` refuses, under either mode, a minor release with no done retro file for it, and a patch with a change since the tag that is not a fix ([reference-merging.md § The retro gate](reference-merging.md#the-retro-gate)).
  Under either mode, a PR that changes
  `.claude/`, `.github/`, `hooks/` or a root `Makefile` waits for you to merge it by hand. So does a
  PR whose own merge of the base dropped a line of the base that its head has not put back, or whose
  merges `swarm.sh merge` cannot check.
  So does a PR GitHub will not merge without an approving review, unless `merge_admin = on`.
  A PR held only for one of those paths also merges when you ask the lead to merge it (`swarm.sh merge --asked-file`).
- Under either merge mode, `swarm.sh merge --board` refuses the same epic changes as
  `swarm.sh board-pr open`, and a plain `swarm.sh merge` refuses a story PR that sets an epic
  `active` with no ticket in the same way ([reference-merging.md § Merging](reference-merging.md#merging)).
- Unless a story PR joins a merge queue (it never does under `merge_admin = on`), `swarm.sh merge`
  does not merge a head that lacks commits on the base that change more than board files. It has
  GitHub merge the base into the PR's branch and checks that the new head adds only the base's
  commits. Then it waits up to 30 minutes for the new head's CI and merges that head, so the merge
  takes longer.
  If the base moves again during the wait, it does all this again, for 3 rounds at most. When GitHub cannot merge
  the base in (a conflict, say), the builder does, and the new head is reviewed before it merges
  ([reference-merging.md § Merging](reference-merging.md#merging)).
  A conflict that is only rows both sides added to an append-only list file, such as `docs/port/*.tsv`, is the exception.
  `swarm.sh merge` keeps both sides itself, in a signed commit it pushes, and goes on as after GitHub's merge.
  It does this for a story PR the merge queue will not take for such a conflict too, and enqueues the new head once its CI is green.
- Only a plan or agreement board PR gets a codex review. A board PR that edits a story's scope,
  holds a story or finishes an item lands on green CI alone. `swarm.sh board-pr open` prints the
  PR's kind ([reference-lead.md § The lead](reference-lead.md#the-lead)).

Settings live in `.claude/swarm/config`; [reference-models.md § Settings](reference-models.md#settings)
lists them all.

## doctor

`swarm.sh doctor` checks this machine for everything a first `/swarm-dev:swarm` needs.
Run it from the project's folder, a git repo; outside one, swarm.sh stops with `not in a swarm project`.
Run it through Claude Code (ask it to, or let `/swarm-dev:swarm` do it): Claude Code puts the plugin's `bin/` on its own PATH, not your shell's.
It prints one line per check, in this order:

- `claude` is on PATH, and Claude Code trusts the project's main checkout, as the check before each agent starts reads it.
- `herdr` is on PATH at 0.9.2 or later, and this shell is inside herdr (`HERDR_ENV=1`).
- `gh` is on PATH, and its login works.
- `git` is on PATH, and `origin` is a GitHub repo.
- `sha256sum` or `shasum` is on PATH.
- `bash` is on PATH.
- `codex` is on PATH, with `codex = on`.
  - With `codex` on PATH, the line reads `ok: codex: provider <p>, codex_web <setting>: <live|off>`.
    It names the provider in codex's `config.toml` and the web search a pane codex (such as a planning pass's reviewer) starts with.
    On Bedrock with `codex_web = live`, it adds `, as Bedrock cannot search`.
    It ends by saying that `codex exec review` never searches.
- The swarm binary: swarm.sh fetches or builds it before any command runs, so doctor runs in it. A fetch that fails stops swarm.sh with its `binary:` line first, as [First run](#first-run) says.
- The merge rule: with `merge = agent`, Claude Code's settings allow `swarm.sh merge`, as `swarm.sh init` checks it.
- Go's build cache, with `go` on PATH: its size and folder, and whether it is over `go_cache_gb`. A large cache can fill the disk, but it is never `missing:`, and doctor trims nothing.
  Only `swarm.sh tidy --yes` in swarm-dev's own repo trims it ([reference-models.md § Settings](reference-models.md#settings)). In another project, `go clean -cache` empties it; run that with no build going, as it can fail one.
- The project's SQLite store, `.swarm/store.db`, with SQLite's own check of it on each run. doctor only reads it, and never makes, moves or repairs it.
  - With no store, or an empty file, the line is `ok: store: not made yet (.swarm/store.db)`.
  - With nothing wrong in it, the line is `ok: store: fine, <size> (.swarm/store.db)`.
  - A damaged store is `missing: store: .swarm/store.db is damaged (<what SQLite says is wrong>)`, which never quotes what was stored.
    You repair nothing by hand: the next command that writes to the store moves it aside, starts a new one and tells the lead where the old one is.
  - A store that a newer swarm-dev wrote is `missing:` too, with the release to install through `swarm.sh update`.
    When the store names no newer release, the line says to install the latest one.
  - A store that could not be read or checked is `missing: store: .swarm/store.db cannot be read: <why>`.
    See that you may read the file and that nothing holds it, then run doctor again.
  - When a write to the store was cut short, the line says so, and the next command that writes to the store puts it right without you.
- The notification: doctor sends one test desktop notification on each run until you say you saw one.
  Its line is never `missing:`.
  - After a test, the line is `not confirmed: notification: ...`, since a Mac can report success with its notifications off.
    Claude asks you whether you saw it.
  - If you did, Claude writes your words to a file and runs `swarm.sh doctor --asked-file <file>`.
    That logs the words, and from then on the line is `ok: notification: you said on <date> that you saw the test` and no test is sent.
  - If you did not, on a Mac allow Script Editor in System Settings > Notifications and turn off any Focus.
    Then run doctor again.
  - A test that could not be sent is `not confirmed:` too, with the reason.
  - In your `quiet_hours` no test is sent, and the line says when they end.
  - Over SSH, with no desktop session, or on Linux with no `notify-send`, the line says the machine shows none and why, so you get only the list, `swarm.sh waits`.
  - In an agent's session, in codex's sandbox or with `SWARM_NOTIFY=off`, the line is `ok: notification: not checked (<why>)`.
- The outside check: a job of the system's scheduler that looks at your projects every 5 minutes, outside any Claude session, and tells you when the lead has stopped.
  doctor only reads it: it installs, loads and removes nothing.
  - Not installed, the line is `ok: outside check: not installed, ...` with the command that installs it, which takes your yes ([The outside check](#the-outside-check)).
    doctor then asks the scheduler nothing.
  - Installed, it is `ok: outside check: installed, last ran <N> min ago, runs <version>, the installed one`.
    The time is that of the last run that was not cut short.
    The version is the one the job would run now, since the job looks it up on each run.
  - It is `not confirmed:` when that run is more than 15 minutes ago, since the machine may have slept, and when no run has ended yet.
    Run doctor again in 5 minutes.
  - It is `not confirmed:` too when the last run was cut or could check no project, or when no project is listed.
  - When the scheduler or a file could not be read, it is `not confirmed: outside check: could not be read: <why>`.
  - It is `missing:`, with what to run, when the scheduler has not loaded the job, or when the job's file, its program or the installed version it runs is gone.
  - The line then says when the check does not run: while the machine sleeps, and on Linux after you log out, unless you ran `loginctl enable-linger`.
  - On a Mac it names each listed project that is in a folder macOS protects: `~/Desktop`, `~/Documents`, `~/Downloads`, iCloud Drive, `~/Library/CloudStorage` or `/Volumes`.
  - It ends with what the last run could not check, and why.
  - The outside check is not tested on a real Linux machine.
- The login that your agents run Claude on, last.

doctor checks these logins with the same check that each build makes before it starts ([The login check](reference-building.md#building)):

- gh's, with a read of GitHub's rate limit that costs nothing.
  An expired or missing login is `missing:`, with `gh auth login`.
  With no network, or an error from GitHub, the line is `not confirmed: gh login: GitHub did not answer, so it was not checked`.
- Claude's, on a Claude subscription, with `claude auth status`.
  A missing login is `missing:`, with `/login`.
  When Claude Code does not say whether it is logged in, the line is `not confirmed: Claude login: ...`.
  The check asks no server, so a login the server has ended still reads as `ok:`, and you find out when an agent stops on it.

On Bedrock, Foundry or Vertex, neither doctor nor a build checks the login, since no command checks it without sending its key or token.
The line is then `ok: <provider> login: not checked, ...`, and it never changes doctor's exit code.

Each check runs with the part of your environment that an agent gets.
So gh's login can be `missing:` while `gh` works for you, when your shell has a `GH_TOKEN` that `agent_env` does not name.
doctor does not read the `env:` of a story, so a token that only a story names reads as `missing:` here and still works for that story.
doctor prints no account name, and no other word of what gh or Claude Code says.

`swarm.sh doctor --asked-file <file>` runs no check.
`-` in place of the file reads the words from stdin.
It refuses, and records nothing, when the file is missing or holds no words, when no test was sent in this project, and in an agent's session.

Each line is `ok: <check>: <what it found>`, `missing: <check>: <what it is for>. Fix: <command>` or `not confirmed: <check>: <what to do>`.
The fix command fits the machine: brew's when `brew` is on PATH, else apt's when `apt-get` is, else the project's own install link.
Where apt has no package, the line gives the project's own install command or page, such as herdr's install script.
An optional check says it is not needed: `ok: codex: not needed (codex = off)` with `codex = off`, the merge rule's line under `merge = human`, and the Go cache's with no `go` on PATH.
doctor exits 0 when no line is `missing:`, and 1 otherwise.
It installs nothing, and never changes Claude Code's settings or trust.
The one file it writes is `.swarm/notified.tsv`, where it keeps when it sent the test and when you said you saw it ([reference-logs.md](reference-logs.md#logs-and-outcomes)).
The gh shim logs its one gh call, the login check, in `.swarm/gh-calls.tsv`, as it logs every gh call.

## First run

An installed copy of swarm-dev has no `swarm` binary until its first `swarm.sh` call fetches one.
Every call does this, inside a project or not, `swarm.sh update` included.
`swarm.sh update` then runs the newly installed copy's `swarm.sh version`, which fetches that copy's binary.
Each version fetches its own binary once:

1. `gh release download` fetches the release's binary for this machine, and its `SHA256SUMS`, into a new `.fetch-<pid>` folder in the plugin folder.
2. swarm.sh checks the binary's SHA-256 against its line in `SHA256SUMS`.
3. swarm.sh reads the commit of the release's tag `v<version>` with `gh api`, then `gh attestation verify` checks that swarm-dev's release workflow built the binary from `main` at that commit.
   A binary signed for another release fails this check, even under this release's name with its sum in `SHA256SUMS`.
4. swarm.sh moves the binary to `swarm` in the plugin folder, then removes the `.fetch-<pid>` folder.

The same download fetches `ghshim`, the small binary that swarm-dev's gh-shim runs for each gh call.
swarm.sh puts it through the same checks and moves it in beside `swarm`.
When the release has no `ghshim`, or it fails a check, swarm.sh installs `swarm` without it, and gh calls run `swarm` in its place, a few milliseconds slower each.
A failed check prints one line that starts `binary: the gh shim's binary`, and the command goes on.

Later calls find `swarm` there and check nothing again, except on macOS, where every call checks it, and `ghshim`, for the quarantine mark.
The fetch runs the real `gh`, past swarm-dev's gh-shim, and needs gh 2.68.0 or newer, logged in.
A git checkout of swarm-dev never fetches: it builds the binary from its own tree.
Nor does a copy of the source with no `.git` (one with `go.mod` and `cmd/swarm/`) outside Claude Code's plugin folder, such as a worktree copied to prove a mutation: it builds from its tree too, and rebuilds a `swarm` older than its Go files.
The first build of either needs the network once, as [Offline](#offline) says.
Every call but `swarm.sh version` and `swarm.sh update` runs the binary once, to read the settings, so a checkout with no Go and no `SWARMDEV_BIN` stops there with one `binary:` line.
`swarm.sh version` in such a checkout prints its version line, then that `binary:` line, and exits 0 without checking for a newer version, since the binary runs the check.
With `SWARMDEV_BIN` set, swarm.sh runs that file and fetches nothing.

When the download cannot work here (no binary for this platform, no gh, a gh older than 2.68.0, or a failed `gh release download`), a machine with Go builds the binary from source instead, as [Offline](#offline) says.
Otherwise, or when that build fails too, the call stops with one line that starts `binary:`, and the command does not run.
`swarm.sh version` and `swarm.sh update` still exit 0.
`swarm.sh version` prints that line after its version line and stops there, so it does not check for a newer version.
`swarm.sh update` prints that line, then `warning: the plugin was not updated: this copy has no swarm binary to run the update; run claude plugin marketplace update <marketplace>, then claude plugin update <plugin ID>`, and runs neither: run the two commands yourself.
What each line means:

- `swarm-dev publishes no binary for <os>/<arch>`: build one with `go build ./cmd/swarm` and set `SWARMDEV_BIN` to its path.
- `gh is not on PATH`: install the GitHub CLI and run `gh auth login`.
- `gh <version> is older than 2.68.0`, or `gh --version's first line ... is not 'gh version X.Y.Z'`: upgrade gh. Nothing was downloaded.
- `gh release download ... failed`: the line quotes gh. Fix what it says (no network, or no login), then run the command again.
- `gh attestation verify failed`, with `(no answer within 60 s)` when gh did not answer: check that gh is 2.68.0 or newer, logged in and online.
- `is attested at commit <A>, but v<version>'s tag is at commit <B>`: the release holds another release's signed binary under this one's name, so it was not installed. Report it.
- `gh api could not read v<version>'s tag`: the line names the `gh api` command that shows why. Fix what it says, then run the command again.
- `gh api gave no answer within 60 s`: check that gh is logged in and online, then run the command again.
- `v<version>'s tag ... reads '<text>', not 'commit <sha>'`: the release's tag does not point at a commit, so the binary's commit cannot be checked. Report it.
- `the SHA-256 of ... does not match`: the file is not the one the release lists, so it was not installed. Run the command again, and report it if it fails the same way.
- `names ... on <n> lines, not one`, or `left no`: the release is not laid out as swarm-dev expects. Run the command again, and report it if it fails the same way.
- `could not take the SHA-256`: install `sha256sum` or `shasum`.
- `cannot read this copy's version`: the plugin folder is broken, or its `plugin.json` gives a version that is no plain name. Reinstall swarm-dev.
- `could not make` or `could not move`: the plugin folder is not writable.
- `is a folder`: something left a folder named `swarm` in the plugin folder. Remove it.
- `carries macOS's quarantine mark`: macOS puts this mark on a file that a browser, AirDrop or a mail app writes, and swarm.sh will not run a binary that has it. It checks the download, and on every call it checks the `swarm` file in the plugin folder, as copying the plugin folder can add the mark later. Delete that `swarm` file and run the command again: the call downloads and checks a new copy. If the download itself had the mark, run the command again, and report it if it fails the same way. A line that says `/usr/bin/xattr is not an executable file`, or that it `could not list the extended attributes`, means swarm.sh could not check for the mark, so it did not run the binary.
  A line that names the `ghshim` file beside it means that file has the mark. Delete it and run the command again: gh calls then run `swarm` in its place.
- `the gh shim's binary, <name>, was not installed`: the download's `ghshim` failed the check the line names, and the command went on with `swarm` alone. To fetch both again, delete the `swarm` file in the plugin folder and run any `swarm.sh` command.

A fetch stopped by Ctrl-C or a TERM removes its `.fetch-<pid>` folder.
A KILL leaves the folder with the downloaded files in it, none of them executable.
No call runs them, the next call fetches again, and you can delete the folder.
Two calls at once each fetch into a folder of their own, then move their checked binaries into place, so both run a whole binary.

## Offline

With no network, an installed copy's first call cannot download its binary.
If Go is installed, it builds the binary from the source in the plugin folder instead, prints one line, `binary: built from source, as <why the download could not work>`, and the command runs.
It builds the same way whenever the download cannot work here: no binary for this platform, no gh, a gh older than 2.68.0, or a failed `gh release download`.
The build needs the Go version that the plugin's go.mod names, or newer.
An older Go fetches that version itself, which needs the network.
The build also needs the Go modules the binary links, about 45 MB.
Go downloads them once and keeps them in its module cache, so a machine whose cache lacks them needs the network for that build.
If Go is missing or the build fails, the call stops with one `binary:` line, then any error Go printed, and the command does not run.
The line names why the download could not work, the Go version go.mod names, and why the build failed.
A download that fails a check (a wrong SHA-256, a failed attestation, or an attestation at another commit) never builds, whether or not Go is installed: the call stops with the check's line.
A build that is stopped part way leaves no `swarm`.
It can leave a `swarm.build-<pid>` file in the plugin folder, which no call runs; the next call builds again, and you can delete the file.
Once the binary is there, a call needs no network to find it.
`swarm.sh version` and `swarm.sh update` need the binary too, but they still exit 0 without it.
`swarm.sh version` tries the download and the build, prints their `binary:` lines after its version line, and skips the check for a newer version.
`swarm.sh update` tries them for the running copy first, and with no binary prints the two `claude plugin` commands to run in place of running them.
Once it has the binary, it updates and runs the new version's `swarm.sh version` once, which tries the download and the build for that copy.

## Updating

When the lead merges a swarm-dev release with `swarm.sh merge --release`, it updates the plugin.
It starts `swarm.sh upgrade` for the running agents only once you agree. The lead asks you before
the merge and passes `--upgrade` when you say yes; run by hand on a terminal, merge asks
`Move the running agents onto v<new> now? [y/N]` itself. With no terminal and no `--upgrade`, it
moves no agent and prints `upgrade not run:` with the command to run in each project. Either way,
it then asks you to restart the lead session (`/exit`, then `claude --continue`). If a PR landed on the base after the release was
checked, it names the commits that shipped unchecked and updates nothing. In that case, or when
you release some other way, run `swarm.sh update`.

`swarm.sh update` updates the plugin ID this copy is installed as.
It first fetches or builds this copy's binary, as every call does ([First run](#first-run)).
When it can do neither, it prints the `binary:` line and a `warning:` naming the `claude plugin marketplace update` and `claude plugin update` to run, runs no update, and exits 0.
From a copy outside the plugin cache, such as a git checkout, it updates the one swarm-dev install with a user entry in Claude Code's `installed_plugins.json`.
With none there, or more than one, it runs no update, and prints a `warning:` naming the installs it found and the `claude plugin update` to run.
For a stable install it runs:

```bash
claude plugin marketplace update swarm-dev && claude plugin update swarm-dev@swarm-dev
```

For a prerelease install it runs:

```bash
claude plugin marketplace update swarm-dev-pre && claude plugin update swarm-dev@swarm-dev-pre
```

Then it runs the new version's `swarm.sh version` once, within 5 minutes, and shows its output.
That fetches the new version's binary, as [First run](#first-run) describes, or builds it, as [Offline](#offline) describes, before your next session starts.
It finds the new version in Claude Code's `installed_plugins.json`, by the one user entry for the plugin ID.
When it cannot find it there, or that run fails or takes longer than 5 minutes, it prints one line saying the new version's binary was not fetched and that `swarm.sh version` after the restart fetches it.
It still exits 0.
A TERM, HUP or INT to `swarm.sh update` (Ctrl-C sends an INT) stops the `claude` or `swarm.sh version` it is running, with every process that one started, and update then exits 128 plus the signal's number.
Restart Claude Code afterwards.

After a plain `claude plugin update`, run `swarm.sh version` yourself once Claude Code has restarted.
Until then the new copy has no binary, so its merge guard cannot run and refuses by a short, stricter rule: a call that says merge, and in a swarm project the commands that can lose work ([reference-merging.md](reference-merging.md#merging)).
When it can neither fetch nor build the binary, it says why after its version line, in one line that starts `binary:` and then any error Go printed, and still exits 0.
It then skips the check for a newer version, so it prints no WARNING until the binary is there: fix what the `binary:` line says first.
The next `swarm.sh` call tries again.

Agents already running stay on the old version until
`swarm.sh upgrade <epic>` restarts them on the new one, each resuming its own session.
They keep their old briefs: a resumed agent is sent no new one, and only an agent started fresh gets the current brief. A builder
waits while the Claude review agent reviewing its PR is busy and still on the old version. upgrade
runs detached until every agent is moved, and prints its log, `.swarm/upgrade-<version>.log`.
It also prints a `will move:` line naming the agents it moves, before its closed check, so a closed agent is named there too.
Before that line, it prints what each release since those agents' version changed, and the release pages.
A builder with no session to resume starts fresh from a handover brief.
Its log gets a `moved:` line for each agent as it moves.
An agent whose state read gives no answer for 5 rounds is left on a `not moved: <agent> (<why>)` line, and the rest still move.
A conductor left that way has its builders left with it.
A review agent whose `swarm.sh merge` still runs is restarted only once that merge exits, so the restart never ends it.

swarm-dev's rules, [rules.md](../rules.md), ship with the plugin, so a project gets new rules with
`claude plugin update`. They reach the agents started after the update. `swarm.sh upgrade` resumes
each running agent's own session and sends it no new brief, so a resumed agent keeps the rules it
started with.

An epic with `stage: v<x.y.z>` holds its release. Until every epic of that stage has left the board,
`next` prints a `release-held:` line and offers at most a patch.
Then it prints `retro v<x.y.z>` until the stage's retro file is done, and `release v<x.y.z>` after that.

A project set up before v0.54.0 keeps its CI workflow and pre-commit hook, so neither refuses files under `.swarm/`.
Run `swarm.sh init` again: it leaves a workflow that swarm-dev wrote, and prints the hook lines to add to your hook.
To get the new workflow when `ci.yml` is the only file in `.github/workflows/`, delete that folder before you run init.
With other workflows there, keep `ci.yml` and copy the `Refuse files under .swarm/` step from the plugin's `templates/ci/ci.yml` into its job, before `make check`.

Upgrading to 0.27: an HLD that was split into epics before 0.27 has no `planned:` line. Once its
epics leave the board, `next` offers to plan it again. Add `planned: <date>` to its front matter
by hand.

On a board inside the project's repo, an agreed HLD must end with a line that is exactly
`## Epics`, followed only by blank lines and links `- [<slug>](../epics/<slug>.md)` to epics on the
board. `next` offers no `/plan-hld` for any other HLD, and the gate says what to change.

On a board outside the project's repo, `/plan-hld` writes epics in place. If a run stops part way,
`next` offers `/plan-hld <hld>` again, and the rerun overwrites the epics that run wrote. Once work
starts on one of those epics, `next` stops offering it.

## Rolling back a prerelease

Use this when a port released to prerelease stalls the swarm.
Stable is not touched: it moves only when the lead ends a stage.

1. Revert or fix the port on `main` first. The next release moves prerelease forward past the rollback.
   Before you go on, run `swarm.sh work` in each project and keep what it prints: an older version may not read the store, and this prints every request in it.
2. Find the commit of the last good release's tag:

```bash
git rev-parse v<good>^{commit}
```

3. Move prerelease back to that commit. This is a force-push, so it needs the admin role: `github.token` may not do it.

```bash
gh api -X PATCH repos/ashourixyz/swarm-dev/git/refs/heads/prerelease -f sha=<commit> -F force=true
```

4. In each session that follows prerelease, update the marketplace:

```bash
claude plugin marketplace update swarm-dev-pre
```

5. Then update the plugin:

```bash
claude plugin update swarm-dev@swarm-dev-pre
```

6. Restart the session. The update rewrites the install path and the restart loads it. No uninstall or cache clear is needed. The older plugin.json, hooks and binary come back this way.
7. Check that stable and prerelease point at their tags. Everyone shares one gh login, so the ruleset cannot tell a stray push from yours.
8. Do not re-run the release run of the version you rolled back from, in either form ("Re-run all jobs" or "Re-run failed jobs"). A rerun finishes that release and moves prerelease forward again.

## Test tooling

- In swarm-dev's own repo, `swarm.sh tidy --yes`, which the lead's drive runs every `tidy_minutes`, checks the free disk and Go's build cache. Once the cache is over `go_cache_gb` (30 GB by default), or while under 10 GB of disk is free, it removes the longest unused entries and prints what it freed:
  `go cache: 41.2 GB in <folder>, over go_cache_gb = 30: freed 18.7 GB (210334 entries, the longest unused first), leaving 22.5 GB`.
  It adds that line to `.swarm/events.tsv` as a `go-cache-trim` line. An entry used in the last 2 hours stays, since a build going now may be reading it.
- Each `swarm.sh status` and `next` run adds a row to `.swarm/run-times.tsv`: when it started, the command, the seconds it took and the load average. `swarm.sh flow` reads it in its `run_times` section: per command, the runs, the median and p90 seconds, and the share that took over a minute, then a by-load block with each command's runs and median seconds per load band (under 10, 10-20, 20 and over, or `-` with no load).
- On Bedrock, Vertex or Foundry, agents take the provider and model settings from your session;
  see [reference-building.md § Building](reference-building.md#building).
