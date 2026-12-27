---
title: "swarm-dev v0.48: port by velocity, operator merges"
date: 2026-12-13
status: agreed
grants: [epics, stories]
planned: 2026-12-13
---

# swarm-dev v0.48: port by velocity, operator merges

v0.48 builds stage 3 of the Go port in the order that speeds the swarm up most, and lands each fix inside the PR that ports its code.
It lets the operator ask the swarm to merge one held PR, makes a hold say why, and makes the lead's loop harder to lose.
It also cuts what the swarm spends on GitHub's API, on wakes that lead to nothing and on waiting for review.

The scope and every decision here are the user's, from 2026-12-13.
It ships in three steps: v0.48.0 with the work that needs no port, then the ports in four patches, then v0.49.0.

## Problem

All reads are on `main` at `2222b3d6c`, 2026-12-13, unless a line says otherwise.

### Stage 3 would start with nothing putting the merge path first

- Stage 2 ended on 2026-12-13. Stable moved from v0.45.0 to v0.47.2 on the user's go (`board/stories/stage2-exit.md:52-62`).
- Stage 3 is already planned. Its 21 epics hold 444 stories, every one `blocked` (`board/stories/stage2-exit.md:64`). They were planned on 2026-12-06, ahead of the epics they wait on (`board/epics/port-merge.md:38`).
- Six of those epics wait on nothing but the stage-2 exit: port-agent-starts, port-board-pr, port-board-writers, port-release, port-wait-agent and port-wait-pr (line 4 of each file under `board/epics/`). Once the exit epic leaves the board, all six can start.
- Every epic that can start gets a conductor (`internal/next/front.go:130-131`). Conductors start no new build while load per core is above `max_load`, 3 on this board (`.claude/swarm/config`). So the six would share the machine, and the three the merge path needs would get no more of it than the other three. That is read from the code. Nobody has measured it.
- The plans are a week old. The scope note counts 9 PRs that ported parts of `wait --lead` since they were written, so some stories describe bash that is gone.

### Fixes are waiting in bash the port is about to delete

Six problems were reported on 2026-12-13, all seen on 0.45.0 on another board. Each needs a re-check on v0.47.2 before it is built.

- A PR that passed review and cannot merge is reported nowhere, and its conductor says done: https://github.com/ashourixyz/swarm-dev/issues/2032.
  A conductor puts a refused merge in its report, which it writes last (`bin/lib/build.sh:155-160`). The lead's queue leaves out a PR held for the user (`internal/prqueue/stops.go:100-126`).
- Notes a conductor writes to `.swarm/inbox/to-lead-*.md` never reach the lead. 45 had piled up in a week: https://github.com/ashourixyz/swarm-dev/issues/2033.
  No code writes or reads such a file: the name is nowhere in the repo. `tell` sends a note only to a conductor (`bin/lib/agents.sh:2418`). So a conductor has no way to reach the lead before its last report, and the conductor on that board made a file up.
- `merge` merged a PR while the base was red: https://github.com/ashourixyz/swarm-dev/issues/2034. The story merge-refuse-red-base already covers it (`board/stories/merge-refuse-red-base.md`), blocked in port-merge.
- `reconcile` leaves `status: review` or `status: blocked` on files it moves to `done/`: https://github.com/ashourixyz/swarm-dev/issues/2035.
  On a board outside a repo the move is a rename with no write (`internal/finishsafe/finishsafe.go:105`). The live status is kept under `.swarm/board-state/` and dropped at the move, so the file keeps the `status:` line it was written with.
- A fix-main story on a board outside a git repo gets no `repo:` line, and a duplicate cannot be dropped: https://github.com/ashourixyz/swarm-dev/issues/2036.
  The writer adds `repo:` only when the merged story's file still exists and has one, or on `wait --lead`'s path for a repo that is not the project's own (`bin/lib/merge.sh:2497-2498`, `:2520`). `drop` refuses every story that is not escalated (`bin/lib/board.sh:1533`).
- A review stops when the base is merged into its PR, and restarting it takes several hand steps. `next` also says `exit: collect it`, and there is no `collect` command: https://github.com/ashourixyz/swarm-dev/issues/2037.
  The line is for a conductor that has reported (`internal/next/front.go:121`). Collecting is a list of steps in `commands/swarm.md:599-601`, not a command.

The rule today sends each fix to the bash first. The Go rewrite HLD says "A fix to a command still in bash lands in bash with its test, and the port inherits the test" (`board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:352-353`), and AGENTS.md says such a fix "stays small and in place" (`AGENTS.md:355`). That writes each fix twice: once in bash, once when the port carries it over.

### A hold gives no reason, and one PR has no way through

- `swarm.sh grants <PR URL>` prints `none` for a PR that changes a protected path, with no reason (`internal/merge/prhld.go:144-146`, `cmd/swarm/grants.go:55`). It never reads `costs:` either. One doc line says it "reads its files and says which" (`docs/reference-lead.md:1430`), and it does not. On another board two review agents read that as "no grant" and handed both PRs to the user: https://github.com/ashourixyz/swarm-dev/issues/2041. Both PRs touched `.github/`, and one touched `AGENTS.md`.
- The only way past a protected-path hold is a setting for the whole project. The reference says "Nothing else lifts a protected-path hold for one PR: you merge it by hand" (`docs/reference-merging.md:143`).
- `merge_costs = on` exists and is documented (`bin/settings/230-merge_costs`, `docs/reference-merging.md:128-133`, `README.md:169`). This board does not set it. A test shows `merge` lifts the hold (`tests/merge_costs_setting_test.sh:58-65`), but it runs outside a review agent's pane.
- With `merge_costs = on`, two places still treat such a PR as the user's. `swarm.sh review` tells the conductor the PR waits to be merged (`bin/lib/board.sh:1715`). The lead queue's waits count it as waiting on the user (`internal/leadqueue/waits.go:285-290`).
- Nothing records who asked for a merge. `merge` takes `--board`, `--lead`, `--release`, `--upgrade` and `--head`, and refuses any other flag (`bin/lib/merge.sh:1733-1744`).

### The lead's loop can be lost or doubled

- A review agent stopped and the lead heard nothing for 15 minutes, because a conductor was still running: https://github.com/ashourixyz/swarm-dev/pull/2027.
  The lead's `stopped:` line is skipped while a running conductor has the stop note (`internal/prqueue/stops.go:167-169`). `review-idle:` waits `stall_minutes` (`internal/stalls/reviewidle.go:75`), which is 105 on this board. A review agent that just ends prints nothing.
- The stop itself came from a flake in the differential run, `STUCK swarms_cut (a): still running 10s after the command exited`: https://github.com/ashourixyz/swarm-dev/actions/runs/49105428690/job/151052846825.
- After a restart, the old lead session kept running in Claude's background daemon. It opened a duplicate board PR and fought the new session's `wait --lead`. A new `wait --lead` stops the earlier one, with USR1 and then KILL (`bin/lib/lifecycle.sh:4530-4545`), so two sessions take the wait from each other in turn. The pid file names the running `wait --lead`, not the lead session (`bin/lib/lifecycle.sh:3014`), and nothing tells one session about the other.
  A lead session has no id on record. It is any session with no agent variables, in the main checkout of a swarm project (`hooks/lead-session.sh:11-23`).
- An old lead that is left running keeps its processes: its `wait --lead`, its conductor watches and its merges. Nothing lists them or stops them.
- `_lead-heads` fails with `green.new: no such file or directory` when one `wait --lead` replaces another.
  Every run uses one temp file name, `.swarm/lead/green.new` (`internal/prqueue/heads.go:42`, `internal/prqueue/review.go:325`). The run that ends second fails when it removes a file the first already removed (`internal/prqueue/review.go:414`). The likely path: a stopped `wait --lead` leaves its heads pass running, and the new run starts its own.
- A lead that restarts has no `wait --lead` running, and nothing says so. That is from the one restart on 2026-12-13.
- `wait --lead` printed `no-review:` for https://github.com/ashourixyz/swarm-dev/pull/2042 while its review agent was already reviewing it. It was seen once, and no code line is found for it yet.
- `status` says "awaiting your merge" for story PRs the swarm merges under `merge = agent`.
  `status` is Go, but it still takes these rows from bash (`bin/lib/board.sh:1153`, through `bin/lib/merge.sh:3197-3209`). The bash reads neither the `merge` setting nor a grant. No planned story names that bash.
- A finding the code had already fixed has no outcome of its own. `--declined` takes only `out-of-scope`, `nit`, `wrong` or `deferred` (`bin/lib/reports.sh:17`). `log-finding` is still bash.
- A builder holds its push until long local runs end. The `unpushed:` line fired twice on 2026-12-13.
  The brief ties the first push to the mapped tests passing, or to `stall_minutes` (`bin/lib/build.sh:472-477`). `unpushed:` fires `queue_minutes` after a clean codex round (`internal/leadagents/unpushed.go:101`). This board has `stall_minutes = 105` and `queue_minutes = 10`, so the line fires long before the brief lets the builder push. The brief is still bash.
- A release PR changes one line and can still run every CI job. Its steps are skipped only when main's CI on its base is already green at the one moment the gate reads it (`scripts/board-only.sh:87-89`). If that CI is still running, every job runs in full.
- `tidy` leaves board and release worktrees behind. It removes a worktree whose story left the board (`AGENTS.md:171`), and nothing else. On 2026-12-13 the lead ran `board-pr done` after every board PR and removed both release worktrees by hand.
- The drive tidies every `tidy_minutes`, 60 by default (`bin/settings/325-tidy_minutes`, `cmd/swarm/drive.go:92`). `.swarm/events.tsv` shows it at 12:26 and 13:26 UTC on 2026-12-13. An hour lets that day's leftovers pile up.

### The stage run finds differences too late, and holds on ones no user sees

- The stage-2 run found 49 of 797 fixtures differing with no allow entry (`board/stories/stage2-exit.md:40`). 48 of them came from one PR, https://github.com/ashourixyz/swarm-dev/pull/1933, which moved a `gh pr list` call from a child process into the binary. The fixtures were added by later PRs, "so no PR's own run ever saw it" (`board/stories/stage2-exit.md:42`).
- A PR's run compares its base with its head, with the head's fixtures on both sides. Only a run started by hand compares against the stage's `from` tag (`.github/workflows/diff-run.yml:90`, `:142-149`).
- For those 48, "No output, exit or file differs: a stable user sees nothing" (`board/stories/stage2-exit.md:42`). The exit's rule still held on them: any difference marked not explained holds the exit and the stable move (`board/stories/stage2-exit.md:23`). The user waived them by name (`board/stories/stage2-exit.md:52-57`).

### Releases cost more than they need to

- Four versions were tagged on 2026-12-13: v0.46.0, v0.47.0, v0.47.1 and v0.47.2. The scope note puts each patch at about 25 minutes of CI and an upgrade of every agent.
- AGENTS.md asks for a patch "soon after it merges" only for a fix to the swarm's own loop (`AGENTS.md:106`). Nothing says what the other fixes wait for.
- Moving stable is three hand steps around a ruleset. At stage 2 the `locked` ruleset refused the lead's push, so the user turned it off, pushed and turned it back on (`board/stories/stage2-exit.md:62`).

### The GitHub budget runs out

The counts in this section and the next two come from the telemetry read of 2026-12-13, kept at `~/vault/prompts/2026-12-13 - swarm-dev v0.48 telemetry.md` (`flow`, `outcomes`, `optimise` and `retro`, each run once). Its window is 2026-11-13 to 2026-12-13 unless a line says otherwise. They were not run again for this design.

- GitHub's GraphQL limit is 5,000 points an hour for the whole account, shared by both of the user's machines. It hit 0 at 14:25 UTC on 2026-12-13 and again at 14:37. The other machine had 11 `watch` loops and 46 agents open.
- `swarm.sh merge` took https://github.com/ashourixyz/swarm-dev/pull/2031 out of the merge queue at 14:03 after 3 reads failed on that limit. The PR was green and reviewed.
- `.swarm/gh-calls.tsv` covers 42 hours, from 2026-12-11 20:19 to 2026-12-13 14:00, and holds 50,185 gh runs. `wait-pr` made 19,505 (39%), `merge` 13,121 (26%) and `watch` 9,166 (18%).
- 7,942 of those 50,185 runs read workflow files. Each use lists `.github/workflows` and reads every file in it again (`internal/merge/files.go:257-282`), though a file at a commit never changes. 3,593 of them were REST reads, 23% of the 15,585 REST runs.
- `flow` and `outcomes`, run once each, made about 1,640 gh runs in 35 minutes. They read every merged PR again on each run. AGENTS.md's rule, run once after `gh api rate_limit`, did not protect the merge above.
- Every `watch` reads its repo's open PRs once a `watch_poll`, and the cost adds up over every watch the login has going. The docs' own sum: 54 watches of one repo cost about 6,500 points an hour at 60 seconds, more than the whole budget (`docs/reference-models.md:299-300`).
- Some sharing exists. Concurrent watches and waits in one project share reads through a poll cache under that project's `.swarm/` (`internal/merge/pollcache.go:17`, `docs/reference-models.md:304`). It is per project, so two boards that watch one repo share nothing.
- A `watch` already slows to 2 or 4 times `watch_poll` when the budget runs low (`docs/reference-models.md:303`). `merge` did not wait: it gave up after 3 reads.
- When a GraphQL read fails or the budget runs low, a watch already falls back to conditional REST reads, which cost nothing when the reply is unchanged (`docs/reference-models.md:301-302`). `wait-pr` already waits for the reset a rate-limit error names (`bin/lib/merge.sh:3740-3757`). So the gap is `merge`, and every caller's lack of a shared read.
- `swarm.sh reconcile` crashed with a Python traceback when its gh read hit the GraphQL limit at 15:09 on 2026-12-13. A rate-limited read should say so and stop, naming the reset time.

### Wakes, flakes and holds cost tokens and hand steps

- 4,854 of 6,630 conductor wakes (73%) led to no action, at a median of 620k tokens read each. `task` wakes led to nothing 89% of the time (of 1,104), and `wait:busy` 90% (of 512). `wake_action_floor` can hold only a `no-checks` line (`internal/sections/wake_delay.go:24`). It ships `off` (`bin/settings/330-wake_action_floor`), and this board does not set it.
- A person stepped in 301 times in the 30 days. Load was the top named cause, 55 of 301. The lead changed `~/.swarm/test-cap` by hand 7 times on 2026-12-12.
- 30 of the 301 were flaky tests, and 9 a red main. The flakes named so far: `swarms_cut`, `tests/diff_run_test.sh`, `tests/watch_cache_test.sh`, `tests/upgrade_detached_test.sh`, `tests/watch_opened_test.sh` and `TestPollLoopStaysQuiet`.
- 25 of the 301 were upgrades. The 0.45.0 upgrade stopped two review agents' merges mid-queue, so https://github.com/ashourixyz/swarm-dev/pull/1933 and https://github.com/ashourixyz/swarm-dev/pull/1943 were left passed and unmerged.
- 173 of 202 guard blocks were the `cd <dir>;` rule, 90 of them from the survey role. Each costs an agent a turn.
- 15 of the 36 dropped-lines holds that ended were false: a hand merge with no new commit cleared them. They waited 3,128 minutes in all. That shows a person merged past the check. It does not yet show that no line was dropped.

### Review wait is the largest stage

- Over 627 merged PRs, out of 906 builds, review wait is 39% of all time from start to merge. Building is 33%, merge wait 23% and CI 3%. The median from start to merge is 192 minutes and the p90 is 831.
- In the slowest 10% (62 PRs) review wait is 53%.
- Three causes were seen on 2026-12-13: review agents that stop, CI running again when a draft is marked ready (fixed in https://github.com/ashourixyz/swarm-dev/pull/2039), and repeated merges of main. 148 of the 627 PRs merged main in 3 or more times. The files that conflict most are `bin/swarm.sh` (139), `tests/events_test.sh` (131) and `internal/iface/iface.go` (53).
- Nobody has measured which cause is largest.

## Goals

Porting and fixes:

1. Stage 3's epics build in an order the user agreed, the merge path first, since the fixes that cost the most waiting sit behind it. No figure says what a ported `merge` or `wait-pr` saves by being Go.
2. Before a stage-3 epic builds, its stories have been read against `main`. A stale one is dropped or re-scoped.
3. A fix lands inside the PR that ports its code. The one exception is a bug that breaks the swarm's own loop: it gets a small fix in place.
4. Each of the six reported problems is re-checked on v0.47.2, then fixed or closed with the reason.

Merging:

5. The operator can have the swarm merge one PR they name: `swarm.sh merge --asked "<the user's words>" <PR URL>`, from the lead's pane only. It logs the user's words. It never merges a head that is not all green, a story PR that has not passed review, or past a red base or the retro gate.
6. A hold says why. `grants <PR URL>` names the reason it holds a PR, and a review agent passes that reason on.
7. `merge_costs = on` is shown to work from review to merge, and the docs say how to turn it on.

The lead's loop:

8. The lead's loop stays `/loop /swarm-dev:swarm`. `wait --lead` prints a line when a review agent stops. `next` says when no `wait --lead` is running.
9. The newest lead on a board wins, by session id. A superseded lead stops itself, and cannot take the lead back by looping.
10. These lead-loop problems are fixed: `_lead-heads`' temp file, the false `no-review:` line, `status` saying "awaiting your merge", a builder holding its push, and a release PR running every job.
11. The drive's own tidy also removes board and release worktrees whose PR has merged or closed. Stopping a superseded lead's processes and deleting branches on origin need a flag that only a person or the lead types.
12. `tidy_minutes` defaults to 30. The setting stays.

Stages and releases:

13. A PR that adds a fixture runs it against the stage's `from` tag, so a difference shows on that PR.
14. A stage exit holds on a change in stdout or stderr text, in an exit code, in the files written, or in the calls made. It does not hold when the same calls only come from another process.
15. A patch goes out at once only for a fix to the swarm's own loop. Other fixes wait for a batch or the next minor. The ports go out in four patches.
16. `swarm.sh stable <tag>` checks a tag, prints the three commands the user runs, and checks the refs after.
17. The v0.48.0 release brings README.md and AGENTS.md fully in line with what v0.48 adds or changes, and trims what is out of date.

The GitHub budget:

18. All watchers of a repo on one machine share one read of its open PRs, at most once a `watch_poll`.
19. `wait-pr`, `merge` and `watch` slow down when the budget is low. `merge` waits for the reset and never takes a PR out of the queue because a read was rate-limited.
20. `flow`, `outcomes`, `optimise` and `retro` refuse to run below half the budget. `flow` and `outcomes` read a merged PR once and keep it.
21. A workflow file at a commit is read once.
22. A setting `gh_api` (`graphql`, `rest` or `auto`) picks the bucket for the swarm's own reads. `auto`, the default, uses the one with more left.

Tokens, reliability and review wait:

23. Fewer conductor wakes lead to nothing: `wake_action_floor` can also hold `wait:busy` lines, and `task` lines if they can be held at all. The plan sets the target share from `flow`'s `conductor_wakes` section.
24. For each of the six flakes named in § Problem, the cause is found and fixed, with a proof that the test can fail and repeat runs on CI, never on this machine.
25. `upgrade` waits for a running merge.
26. The agents that hit the guard's `cd <dir>;` rule are told of it in their prompt.
27. The cap on test runs follows the machine's load.
28. Each of the 15 holds is read. The ones that dropped no line pass after the fix, and the other 21 of the 36 still hold.
29. Review wait is split into its causes, and the largest is fixed. The plan sets the target from the measure.

## Non-goals

- A long-running watcher pane, or waking the lead from events. `/loop` stays as it is.
- A lead lock that blocks. A lock that waits would slow restarts.
- The lead's drive stopping a process or deleting a branch on origin by itself. Those need a typed flag. The old lead stops itself.
- Merging a head whose checks are not all green, by any route. A pending head and a head with no checks count as not green. Nor past a red base or the retro gate.
- `merge --asked` skipping the pinned head or the dropped-lines check, or running from a review agent's pane.
- `swarm.sh stable` changing a ruleset. The user turns it off and on.
- Moving the stage-3 port epics out from under the Go rewrite HLD, or changing which commands it ports. Dropping or re-scoping a stale port story is in scope.
- A new setting for the order of epics, or for tidy.
- A quarantine system for flaky tests. Each flake is fixed.
- A new repeating read of GitHub, until the budget work is released. A read that runs once, such as the measure of review wait, is not a poll.
- Building the draft epic the-lead-hands-work-off.
- A patch after every port or every port epic.

## Current state

- Stage 2 of the port is done and stable is on v0.47.2. 156 commands and helpers have a marker in `bin/ported/`. 23,683 lines of bash are left, with 5 Python files (`board/stories/stage2-exit.md:48`). `next`, `status`, `grants` and the `_lead-*` reads behind `wait --lead` already run in the binary (`bin/ported/`). `merge`, `reconcile`, `tell`, `wait-pr`, `upgrade`, `log-finding`, tidy's worktree part and `wait --lead`'s own loop are still bash.
- In stage 3, port-merge waits on port-merge-base, port-reconcile, port-release and port-wait-pr (`board/epics/port-merge.md:4`). port-merge-base waits on port-wait-pr. port-reconcile waits on port-tell, which waits on port-agent-starts. So the merge path is seven epics, port-merge last.
- Every stage-3 story is `port: true`, `fix: true` or tests-only (`board/epics/port-merge.md:63`). A fix that rides with a port is its own `fix: true` story after the port (`board/epics/port-merge.md:69`). A port PR must show no difference in the differential run, apart from what its own story's allow entry names (`tests/diff_run.sh:256-263`).
- This board runs `merge = agent` and `merge_protected = on` (`.claude/swarm/config`). A story's review agent merges its PR. `merge` holds a `costs: money` PR for the user unless `merge_costs = on` (`docs/reference-merging.md:124-128`). It holds a protected path unless `merge_protected` lifts it (`docs/reference-merging.md:134-146`). `internal/merge/` is itself a protected path.
- `merge` is one bash function for all its routes (`bin/lib/merge.sh:1731`). The rules it asks are Go already: the CI gate, the dropped-lines check, the protected paths and the grant are in `internal/merge/`. A review agent may merge only its own story's PR, and `--lead` runs only from the lead's own pane (`bin/lib/merge.sh:316-327`). The guard hook lets `swarm.sh merge` through when it is run alone, and reads none of its words (`hooks/merge-guard.sh:315`).
- Each command that changes state adds a line to `.swarm/events.tsv`. Its outcome column is the one place free text may go (`bin/lib/agents.sh:929-931`).
- `wait --lead` keeps one run per board through a pid file, and a new run stops the old one (`bin/lib/lifecycle.sh:4530-4545`). The lead's session has no such file. Hooks already receive each session's id (`internal/hookinput/hookinput.go:29`).
- A patch ships only when every change since the tag is a fix (`AGENTS.md:109`). A minor needs a retro first. A new command, flag or setting is not a fix, so once one merges the next release is a minor. A release moves the prerelease ref, which only the lead's machine runs. Stable moves when a stage ends.
- The grants `merge` and `release` are read only under `merge = human` (`docs/reference-merging.md:7`, `:1671-1675`).

## Design

### 1. Port by velocity

The stage-3 port epics stay under the Go rewrite HLD. This HLD sets the order they build in and adds fix stories to them.

The order is by what the swarm waits on most: its CI waits, its agent waits and its merges.

1. First: port-wait-pr, port-agent-starts, port-release and port-wait-agent. The first three are what the merge path needs of the six free epics, and every conductor runs the fourth. port-board-writers builds beside them, since it is small (13 stories).
2. Then port-merge-base and port-tell.
3. Then port-reconcile, and port-merge after it.
4. port-close and port-story need only port-agent-starts, so they build as soon as it lands. port-review-agent follows port-story.
5. The other 9 stage-3 epics, 164 stories, follow under the Go rewrite HLD's own rules. This design does not wait on them.

Groups 1 to 4 each ship as one patch (§ Rollout).

The order is held by `depends_on` lines, added to the epics in a board PR. It adds only the lines that put the merge path first: an epic outside groups 1 to 4 waits on port-merge. The dependencies the epics already have are kept as they are. The user sees the exact lines on that PR.

Before each epic builds, its stories are read against `main`, starting with the first group. That holds for every blocked port story, stage 4's 44 included. A story whose bash is already gone is dropped. One whose line numbers or callers moved is re-scoped. The lead does this through the planning commands, not by hand.

### 2. A fix lands inside the PR that ports its code

A fix to code still in bash is not written in bash. It goes into the PR that ports that code to Go, with its own test and an entry on the stage's allow list that names each line it changes.

This overrides four rules of the Go rewrite HLD, for the fixes this design names:

- A port PR changes no behaviour (`board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:61-65`). Here it changes what its allow entry names.
- A port PR changes no test file but the ones its story lists (`:261-262`). Here it also brings the fix's test.
- A fix is its own story after the port (`:320-322`, and rule P7 in each port epic, such as `board/epics/port-merge.md:69`).
- `main` takes only ports, their test rewrites, fixes and fix-main builds (`:349-354`). Here it also takes this design's new commands, flags and settings.

The board PR that sets the order also changes P7 in the port epics, and a story changes `AGENTS.md:355`, so the planners and builders read the new rule.
The fix stories already planned as their own stories, such as merge-refuse-red-base, stay as they are unless the re-check folds them in.

The one exception is a bug that breaks the swarm's own loop. It gets a small fix in place now, in the bash, and its PR names the port story that picks it up.
Two such bugs are named here: `upgrade` stopping a running merge, and `merge` taking a PR out of the queue when a read is rate-limited.

A change to one sentence of an agent's brief may also land in place. A brief is bash text with no logic, and two of this design's fixes are only that: the review agent passing on why a PR is held, and the prompt line on the `cd <dir>;` rule.

| Problem | Port that carries the fix |
|---|---|
| https://github.com/ashourixyz/swarm-dev/issues/2032, a passed PR that cannot merge | port-merge |
| https://github.com/ashourixyz/swarm-dev/issues/2034, a merge on a red base | port-merge, as merge-refuse-red-base |
| https://github.com/ashourixyz/swarm-dev/issues/2037, the review restart after a base merge | port-review-agent, which owns the refusal (`bin/lib/build.sh:1176-1177`) |
| https://github.com/ashourixyz/swarm-dev/issues/2035, the stale `status:` in `done/` | port-reconcile |
| https://github.com/ashourixyz/swarm-dev/issues/2036, fix-main's `repo:` line | port-reconcile, which owns fix-main's writer |
| https://github.com/ashourixyz/swarm-dev/issues/2036, dropping a story that is not escalated | port-board-writers, which owns `drop` |
| `reconcile` crashing on a rate-limited read | port-reconcile |
| `swarm.sh review` telling the conductor a `merge_costs` PR waits | port-reconcile |
| The builder's push after codex | none: a change to a brief's wording, in place |
| `merge` giving up on a rate-limited read | none: the exception, a small fix in place that port-merge picks up |
| `status` saying "awaiting your merge" | no port story yet: the re-check gives its bash one |
| `upgrade` waiting for a running merge | none: the exception, a small fix in place that port-upgrade picks up |

- The scope note put both halves of https://github.com/ashourixyz/swarm-dev/issues/2036 in port-board-writers. The code splits them.
- For https://github.com/ashourixyz/swarm-dev/issues/2033 the fix is a way for a conductor to send the lead a note that `wait --lead` prints. Reading a file name one conductor made up would fix nothing.
- `next`'s `exit: collect it` is already Go. Its exit names what to run, with no port needed.
- Two rows of an earlier draft are new behaviour, not fixes, so they are stories of their own after the port: a conductor's note to the lead, after port-tell, and tidy's new clean-ups, after port-close.

A new flag or command on code still in bash is no fix, so it gets its own story on the Go, right after the port: `merge --asked` after port-merge, and `log-finding --stale` after port-board-writers.

### 3. Merge controls

The new route is `swarm.sh merge --asked "<the user's words>" <PR URL>`, in Go in `internal/merge`.

- It runs from the lead's pane only, never a review agent's.
- It gets past four holds: `costs: money`, a protected path, `merge = human`, and a PR that no story lists.
- It never gets past a head whose checks are not all green, a red base or the retro gate. A pending head and a head with no checks count as not green.
- It refuses a PR that changes `.claude-plugin/plugin.json`. A version bump goes through `merge --release`, which holds the retro, patch and docs checks.
- It does not go with `--board`, `--lead` or `--release`.
- Its story depends on merge-refuse-red-base, so the red-base check exists before `--asked` does.
- It logs the user's words with the merge in `.swarm/events.tsv`, with tabs, newlines and the field separator taken out, and where no reader of the log matches on them. Today `wait --lead` matches the text "the user merges it" in a merge's outcome (`internal/prqueue/stops.go:58`). A test logs words that hold that text.
- The guard hook refuses the word `--asked` in an agent's session. It tells an agent's session by `SWARM_AGENT` in the session's own environment (`hooks/merge-guard.sh:363`), which a command cannot change.

Every other refusal `merge` makes today is kept (`bin/lib/merge.sh:1731-1910`):

| Refusal today | With `--asked` |
|---|---|
| `held: <slug> costs money` | lifted |
| A protected path | lifted |
| `merge = human` with no grant | lifted |
| No story or epic lists the PR | lifted |
| The story is not in review | kept: a story's PR passes review first |
| The head is not all green, or cannot be read | kept |
| The head is not the one pinned | kept |
| Dropped base lines | kept |
| The base moved, is red or cannot be read | kept |
| The PR sets an epic active with no ticket | kept |
| A board PR changes a `costs:` line | kept |
| The PR is not open, or another merge waits on it | kept |
| The merge queue's and the merge method's refusals | kept |
| A draft is marked ready first | kept |

A hold says why: `grants <PR URL>` prints the reason when it holds a PR, such as `held: touches .github/workflows/charts.yml (protected)`, in place of `none`. A review agent that meets a held PR tells the operator the reason.

The fix first traces how the third PR on https://github.com/ashourixyz/swarm-dev/issues/2041 found its story with no `prs:` line in any file. The code points at the story's state file: the lookup reads `prs:` from `.swarm/board-state/` before the front matter (`internal/storyprs/storyprs.go:29-30`), and `swarm.sh review` writes it there (`bin/lib/board.sh:1935-1937`). A fixture of a board outside a repo proves it. If that route works, the `story/<slug>` branch fallback is dropped, and the issue is told so. If not, the fallback is added.

For `merge_costs`, a test takes a `costs: money` story's PR from a passed review to a merge, run as its review agent with a pinned head, under `merge = agent` with `merge_costs = on`. With it on, `swarm.sh review` no longer tells the conductor the PR waits to be merged, and the lead queue no longer counts it as waiting on the user. The docs gain one place that says how to turn it on and what it gives up.

### 4. The lead's loop

`/loop /swarm-dev:swarm` stays as it is. Three additions:

1. `wait --lead` prints a line when a review agent stops, even while a conductor runs.
2. Newest lead wins, by session id.
3. `swarm.sh next` prints a line when no `wait --lead` is running, so a lead after a restart starts one again.

For newest lead wins, a per-board lead file holds the lead's session id.

- A session takes the file over when it runs `/swarm-dev:swarm` and has never been this board's lead. It never waits on the file, so a restart is never blocked.
- The file remembers the sessions that were superseded. A superseded session never takes the file over by running `/swarm-dev:swarm`, so an old lead that is still looping cannot take it back.
- A `/loop` rerun in the lead's own session has the same id, so it changes nothing. A plain side session never runs `/swarm-dev:swarm`, so it never takes over.
- A superseded lead refuses to merge or open PRs, and says another lead took over at <time>. Its `wait --lead` exits with the `superseded:` line, so two sessions no longer fight over the wait.

A superseded lead stops itself, and no process kills it.

- In the older session, `swarm.sh next` prints `superseded: another lead took over at <time>, exit: end this session`.
- `/swarm` takes that line as a stop: it cancels the loop, starts nothing and ends the turn.
- In the new session, `next` prints one line that names the old session's pid, so the user knows it is there.

If the wrong session took over, the user types one command in the session they want, and it takes the lead back. `/loop` never runs that command.
How a `swarm.sh` call learns its session's id is for the story to prove, with two sessions on one board (§ Open questions).

Of the other fixes, these are in Go or CI today:

- `_lead-heads` no longer fails when one `wait --lead` replaces another. Each run writes through a temp file of its own.
- `wait --lead` prints no `no-review:` line for a PR whose review agent is working on it.
- A release PR's checks wait for main's CI on the base, and do not fall back to running every job.

These are in bash, so they follow § 2:

- `status` does not say "awaiting your merge" for a PR the swarm will merge.
- `log-finding --stale "<why>"` logs a finding the code had already fixed.
- A builder pushes once codex is clean, and finishes long local runs after the push.

The scope note listed the last three as code already in Go, and they are bash.

### 5. The stage run

- A PR that adds a fixture also runs that fixture against the stage's `from` tag. A difference then shows on the PR that added the fixture, with an allow entry or a fix in the same PR.
- A stage exit does not hold on a moved call: the same calls, with the same arguments, in the same order, made from another process. That is what the 48 fixtures of stage 2 showed.
- It still holds on a change in stdout or stderr text, in an exit code or in the files written. It also holds on a change in the order of calls, a new call or a dropped call. A merge made before its CI read would show only there, and so would a budget fix that came undone.

### 6. Tidy

The drive runs `swarm.sh tidy --yes` by itself once `tidy_minutes` have passed (`docs/reference-lead.md:309`). So the new clean-ups are split by what they can break.

What the drive's tidy does, with nobody looking:

- It removes `_board-*` and `release-*` worktrees once their PR has merged or closed, with their local branches. It already does this for a story's worktree once the story has left the board.
- It closes an idle agent that still runs a watcher only when its story or epic has left the board, the rule tidy has today for a done agent's pane. A review agent waiting on its builder is left alone.
- It adds no repeating gh read of its own. It reads PR states from the shared read of § 8.

What needs a separate flag, typed by a person or the lead and never passed by the drive:

- Deleting the branches of those worktrees on origin.
- Stopping the processes of a superseded lead's own session: its `wait --lead`, its conductor watches and its merges. Plain `swarm.sh tidy` lists them. The flag stops them, after it checks each pid's start time against the record, so a reused pid is never stopped. It never stops a running merge, the current lead's processes or an agent's.
- The flag never stops a daemon that other Claude sessions share. The story first checks whether the daemon an old lead ran under is shared.

`tidy_minutes` defaults to 30 in place of 60, so the drive's clean-ups do not wait an hour. The setting stays.

### 7. Releases and docs

- A fix to the swarm's own loop ships as a patch at once. Any other fix waits until several have merged, or for the next minor.
- The ports ship in four patches, one for each group of § 1. Each patch costs about 25 minutes of CI and a restart of every agent, so there are four and not one per port.
- `swarm.sh stable <tag>` checks the tag has its assets and attestation and that prerelease is on it. It prints the three commands for the user: disable the `locked` ruleset, push stable, enable it. After, it checks both refs. It never changes the ruleset.
- Before the v0.48.0 bump, README.md and AGENTS.md get one pass against everything v0.48 adds or changes. The same pass trims what they say that is out of date.
  Each PR still updates the docs it makes false, as AGENTS.md asks (`AGENTS.md:74`). This pass is the check that nothing was missed, and the place where old text goes.

### 8. The GitHub budget

1. One shared read per repo. `watch`, `wait` and `wait-pr` read a repo's open PRs from one cached copy on the machine, refreshed at most once a `watch_poll`, however many conductors or boards run. It widens the poll cache in `internal/merge/pollcache.go`. The scope note names `internal/ghcache`, but `merge`'s reads cannot use it: a protected package imports only the other three, `internal/iface` and `internal/clock` (`AGENTS.md:370`).
2. Back off on a low budget. `watch` already slows down, and `wait-pr` already waits for the reset. `merge` gains the same: when a read fails on the rate limit, it waits for the reset the error names and keeps the PR in the queue. `merge`'s three reads are bash (`bin/lib/merge.sh:139`), which already has the helper that reads the reset time. It is a small fix in place, in v0.48.0.
3. Heavy reports check first. `flow`, `outcomes`, `optimise` and `retro` read the rate limit and refuse below half the budget, with a line that says when it resets. `flow` and `outcomes` cache their reads of merged PRs.
4. Workflow files are cached by commit.
5. `gh_api` = `graphql` | `rest` | `auto`. One choice point serves the swarm's own reads in `wait-pr`, `watch`, `merge` and `next`. Each read needs a REST form, and some cost a few more calls.

No new poll is added before these land. A change that adds gh reads says which caller in `.swarm/gh-calls.tsv` pays for them.

### 9. Tokens and reliability

1. `wake_action_floor` can hold `wait:busy` lines as well as `no-checks`. It stays `off` by default. A `task` wake is the end of a background task that is no `swarm.sh` wait (`internal/sections/conductor_wakes.go:46`), so no `swarm.sh` process stands in its way. Its story first shows whether it can be held, and drops that half if not.
2. The six flakes are fixed, each in its own test: the cause named, a proof the test can fail, and repeat runs on CI.
3. `upgrade` skips or waits for an agent whose merge is running. It is a small fix in place, in v0.48.0.
4. One prompt line on the guard's `cd <dir>;` rule, for the roles that hit it most: survey and the fallback reviewer.
5. `scripts/test.sh` takes a test slot only while load per core is under `max_load`, with `~/.swarm/test-cap` as the ceiling. That runner is this repo's own, so the change helps this board only.
6. The dropped-lines check is fixed from the 15 holds a person merged past. The fix starts by reading those PRs to see which dropped no line. The other 21 holds become fixtures the fix must leave red.

### 10. Review wait

First measure, then fix the largest cause. The measure is in v0.48.0, and the fix follows it: in a patch if it is a fix, and in v0.49.0 if it adds something. The measure splits review wait for the 627 PRs into its parts: waiting on a stacked parent, merges of main and their CI, a review agent that stopped, and review rounds.

Two candidate fixes are already in this design: the lead's line when a review agent stops (§ 4), and the review restart after a base merge (§ 2).
The third candidate is the conflicts. `internal/iface/iface.go` is one file every port story adds to, and it has no folder of one file per entry yet.

### 11. The draft epic the-lead-hands-work-off

It goes on the board as a draft epic, in a board PR. Nothing builds it under this HLD. https://github.com/ashourixyz/swarm-dev/issues/1702 stays open.

## Alternatives

- Fix in bash first, as the freeze says. It is quicker for one fix, and writes each fix twice.
- Keep each fix as its own story after the port, as the Go rewrite HLD has it. A reviewer then reads a port with no behaviour change in it. The user chose one PR per piece of code.
- Write a fix's logic in Go at once and have the bash call it in one line, before the port. It would bring fixes forward, and leaves a second call site for the port to remove.
- Start all six free epics at once and let the board's order decide. The merge path would then wait behind work that speeds nothing up.
- Hold the order by hand, with the lead starting conductors. A restart or a second lead would lose it.
- Move the stage-3 epics under this HLD. That edits `hld:` on 21 epics and replaces parts of an agreed design.
- Turn `merge_protected` and `merge_costs` on for the whole project in place of `merge --asked`. That lifts the hold for every PR, when the operator looked at one.
- Have the user type the merge themselves. The words are then theirs for certain. The user asked for the swarm to do it on their word, and can already merge by hand on GitHub.
- Widen `--lead`, which already merges a PR no story lists from the lead's pane. `--lead` lifts no hold today, and stays that way.
- Use conditional REST reads for every poll in place of `gh_api`. An unchanged reply costs nothing (`docs/reference-models.md:302`). It may be the better answer, and the `gh_api` story weighs it first.
- Chain all four groups with `depends_on`. port-close, port-story and port-review-agent would then wait behind 204 stories they do not need.
- Let `merge --asked` merge a red head, or let a review agent run it. The user said no to both.
- Let `merge --asked` merge a story PR that is still in review. The user first allowed it, then kept the review gate: open findings would merge unseen.
- Carry all four grants. The user first asked for them, then dropped `merge` and `release`: here they do nothing but weaken the switch that stops a bad run.
- Let the drive run every new clean-up. It would stop processes and delete branches on origin with nobody looking.
- Let a stage exit pass a change in the order of calls. A merge made before its CI read would show only there.
- A watcher pane or event-driven waking for the lead. The user chose to keep `/loop` and add three small things.
- A lead lock where the second lead waits or is refused. A dead or forgotten session would then block a restart.
- Let any session the lead rule matches take the lead file over. A plain Claude session in the main checkout would then silence the lead.
- Let any session with another id take over on `/swarm-dev:swarm`. An old lead that is still looping would take the file back on its next tick.
- Always add the `story/<slug>` branch fallback to `grants`. Any PR from a branch with that name would take the story's grant.
- One release that holds everything. It would wait on 260 port stories, and the lead's machine would get them all at once.
- A patch after every port epic, 11 in all. A bad port would show sooner, at about 4.5 hours of CI and 11 restarts of every agent.
- Hold stage 3's ports until v0.48.0 is out, so the improved swarm builds them. The port would then wait on v0.48.0, and slip with it.

## Risks and safety

Merging:

- `merge --asked` is a way past four safety holds. It rests on the words being the user's. The log is the record, and nothing can prove who typed them.
- `merge --asked` on a PR no story lists merges a PR no review agent has read. `merge` reads no review file: today it asks only that a story lists the PR and is in review.
- `merge`'s check of the calling pane trusts the caller's environment: with no `HERDR_ENV`, or from a pane this project did not start, the caller counts as the lead (`bin/lib/merge.sh:303`, `:313`). So "the lead's pane" also lets in a side session or another board's pane. The guard hook's refusal of `--asked` in an agent's session is the second check.
- The lead is a model. A pasted "can you merge this" is not the user asking. The lead's instructions say `--asked` takes only words the user typed to it, in that session.
- This board has `merge = agent` and `merge_protected = on`, and this HLD grants `stories`. So a story that changes `internal/merge`, `merge --asked` included, could be written, built and merged with no stop for the user. The carve-out in § Grants is that stop, and its holds are in the code.
- This design changes `internal/merge` in five places: `--asked`, the red base, the dropped-lines check, the workflow-file cache and the `gh_api` choice point. 74 of stage 3's 444 stories name a protected path, by the reviewer's count.
- A dropped-lines check that holds less can miss a real drop. The 21 true holds stay as fixtures.

Porting:

- A port PR that also holds a fix is harder to review. The reviewer must tell a port mistake from the change that was meant. The PR's allow entry names each line the fix changes, and any other difference is a mistake.
- Reordering stage 3 changes no code, but a wrong order starves the merge path.
- Dropping or re-scoping planned stories can lose a rule the old plan had covered. Each drop names why.

Releases:

- A port patch brings many stories of Go to the lead's machine at once: up to 110 planned stories in the first, and 43, 51 and 76 in the others. A bad port is one among that many. The differential run on each PR is the check before that.
- Each release moves only the prerelease ref. Stable stays on v0.47.2 until stage 3's exit, so other machines are not exposed.
- To roll back, the lead moves the prerelease ref back and restarts the sessions.
- A patch restarts every agent. The 0.45.0 upgrade stopped two merges that way, and the fix for it is in v0.48.0, before the first port patch.

The lead and tidy:

- Newest lead wins blocks nothing, so it cannot lock a lead out. Its risk is the other way: a session that is not the lead takes the file over, and the real lead goes quiet. Only a session that runs `/swarm-dev:swarm` and was never the lead can, and one typed command puts it right.
- Stopping a superseded lead's processes can stop the wrong ones. Only the typed flag does it, only for a process the superseded lead's own record names and whose start time matches, never one matched by name, and never a shared daemon or a running merge.
- Deleting a branch on origin cannot be undone from here. Only the typed flag does it, only for a branch whose PR GitHub reports merged or closed, and never for one another open PR is stacked on.
- The drive's tidy closing an idle agent with a watcher must not close one that a conductor still waits on. It closes only one whose story or epic has left the board.

Budget and wakes:

- Holding more wakes can hold one that needed action. The floor's rule today is that a line that needs action is never held (`internal/sections/wake_delay.go:17-23`), and 11% of `task` wakes did lead to action. The hold is bounded in time, and the setting stays `off` by default.
- A cached read can be stale. A merged PR and a file at a commit never change, so those two are safe. The shared open-PR read is at most one `watch_poll` old.
- `gh_api = auto` gives every read two forms. The two must give the same answer, or a merge decision changes with the bucket.
- A report that refuses below half the budget can refuse the retro's own reads before a release. The refusal names the reset time, and the user can wait for it.
- A test cap that follows load can make a run wait a long time, since the wait for a slot has no limit today.
- A merge that waits for the budget's reset holds its claim. `merge`'s whole wait is 2 hours (`internal/merge/waiter_ends.go:27`), and `upgrade` waits on a running merge, so an upgrade can wait that long.
- `gh_api` needs a REST form for each read, and no one has listed the reads that lack one.

No cloud and no credentials are touched, and CI gains no LLM cost.

### Grants

Set by the user on 2026-12-13: `epics` and `stories`. They cover this HLD's own epics. The stage-3 port epics stay under the Go rewrite HLD and its grants, which are the same two.

- `epics`: `/plan-hld` writes this HLD's epics `active` and opens the board PR without asking. It covers the epics § Design names. The epic for the review-wait fix is not one of them: its cause is not known yet, so the user agrees that epic through `/epic` once the measure names it.
- `stories`: `/plan-epic` writes each epic's stories and opens the board PR without asking.
- `merge` and `release` are not carried. This board runs `merge = agent`, so they would change nothing day to day. `merge` would only keep these PRs merging after the user set `merge = human`, which is the switch that stops a bad run. `release` could not take effect, since the port stories are under an HLD that does not grant it.
- To stop a bad run, the user sets `merge = human` in `.claude/swarm/config`. With no `merge` grant, every merge then waits on the user.
- The carve-out, as in the Go rewrite HLD: the board PR lists for the user any story that touches the guard, `merge` or the release gates, or names `env:`, and waits for the user's go on those. The plan's board PR writes each listed story as `status: later`, so no conductor starts it, and the lead sets it `ready` on the user's go. (`swarm.sh hold --lead` cannot be used here: it refuses a story whose file is not on main yet.) A port story the re-check changes is listed again, even if the user cleared it before.

## Rollout

Three steps. The user first answered one release with no patches, then chose these three on 2026-12-13, on seeing that one release would wait on 260 port stories.
The ports build from the start, beside v0.48.0's work and under `max_load`. A port that merges before v0.48.0 ships in it.

A merged feature blocks every patch until the next minor (`docs/reference-merging.md:1572`). So two things follow:

- While v0.48.0 builds, no patch can go out. If the swarm's own loop breaks then, the lead cuts v0.48.0 early with what has merged.
- The new-behaviour stories of step 3 merge only after patch 4.

Step 1, v0.48.0: the work that needs no port, since its code is Go, tests or CI today. About 30 to 40 new stories, by the co-author's estimate; the plan gives the real number.

- The GitHub budget: the shared read, the back-off, the two caches, and the reports' check. `gh_api` is here if its reads are all in Go; the plan checks, and if not it goes to v0.49.0, since a new setting is a feature and cannot ship in a patch.
- The lead's loop: newest lead wins, the `superseded:` line, `next`'s line for no `wait --lead`, the line when a review agent stops, the false `no-review:`, and `_lead-heads`' temp file.
- Merging: `grants` saying why, the review agent passing that reason on, and `merge_costs` in the lead queue.
- `upgrade` waiting for a running merge, `merge` keeping a PR queued on a rate-limited read, the builder's push after codex, and the prompt line on the `cd <dir>;` rule.
- `swarm.sh stable <tag>`, `tidy_minutes` at 30, and `tidy` closing idle agents whose story has left the board.
- The wake floor, the dropped-lines false holds, the six flakes and the load-following test cap.
- The stage-run rule, and the release PR's wait for main's CI.
- The measure of review wait.
- The docs pass over README.md and AGENTS.md, then the retro, as the retro gate asks for a minor.

Step 2, four port patches: stage 3's ports, in the order of § Design 1, each fix inside the PR that ports its code. The lead has each group's stories read against `main` before it builds.

| Patch | Ports | Planned stories | Fixes inside its port PRs |
|---|---|---|---|
| 1 | port-wait-pr, port-agent-starts, port-release, port-wait-agent, port-board-writers | 110 | the drop of a story that is not escalated |
| 2 | port-merge-base, port-tell | 43 | none |
| 3 | port-reconcile, port-merge | 51 | the passed PR that cannot merge, the red base, the stale `status:`, fix-main's `repo:` line, and `reconcile`'s crash on a rate-limited read |
| 4 | port-close, port-story, port-review-agent | 76 | the review restart after a base merge |

Patch 1 ships without six port-wait-agent stories (the user, 2026-12-17). wait-agent-lead-arm, wait-agent-pane-check, wait-agent-pane-wire, wait-agent-rules-go, wait-agent-stall-wire and wait-agent-switch wait on port-tell, port-reconcile, port-close, port-review-agent and port-step-up, which later patches build. Each ships in the patch where its last dependency lands.

A patch holds ports and fixes only, as the patch gate asks. Before each bump the lead runs the differential and speed runs once, from the tag prerelease is on, and reads them.

After each patch the lead watches the first merges and waits on the prerelease before it cuts the next patch. Groups may build at the same time: the checkpoint holds the next release, not the next build.

Step 3, v0.49.0, with its retro: what is new behaviour on code the patches ported. `merge --asked`, `log-finding --stale`, a conductor's note to the lead, and tidy's new clean-ups.

The other 9 stage-3 epics build after group 3 and ship as the Go rewrite HLD's own patches. Neither release here waits on them.

Stable moves at stage 3's exit, as the Go rewrite HLD has it, with `swarm.sh stable <tag>`.

The user's part:

- Agree the `depends_on` lines on the board PR.
- Clear, on each board PR, the stories the carve-out lists.
- Go through the v0.48.0 and v0.49.0 retros.
- Set `wake_action_floor` in this board's config if the wider hold is wanted here. It is `off` today, so it changes nothing until set.
- Run the three commands `swarm.sh stable` prints, when stable moves.

## User decisions

Decisions the user gave the lead ahead of time, so a lead on any machine reads them here rather than from one session's memory.

2026-12-15, the user away when v0.48.0 lands:

- The lead runs the v0.48.0 retro alone: it writes and lands `board/retros/v0.48.0.md`, decides each recurring finding (file it, or log why not), and says in the file that the user was not there.
- The lead cuts v0.48.0 with `swarm.sh merge --release --upgrade`, moving this machine's running agents onto it.
- Stable does not move at v0.48.0. It stays where it is until stage 3's exit, as § Rollout says, and the user turns the `locked` ruleset off and on then.
- Later on 2026-12-15 the user changed this: "move stable to 48". The lead ran `swarm.sh stable v0.48.0` (its checks passed), turned the `locked` ruleset off, pushed stable from v0.47.3 (c23820c) to v0.48.0 (b96c164) as a fast-forward, and turned `locked` back on. Stable and prerelease are both on v0.48.0, so other machines on stable get it.
- order-board: patch 1 waits as the plan has it (its step 3); both readings in its step 6 are agreed; the 18-deep chain in its step 8 is accepted. The lead merges its PR with `swarm.sh merge --board` once its cycle and order proofs pass, its codex review is clean and CI is green.

2026-12-16, the user going away for a few hours ("can i approve them in advanced? I want you to crack on by urself"):

- The lead approves, without asking, every carve-out story the stage-3 re-read gates list (reread-port-*, reread-bash-retired, reread-lead-wait-fixes), and lands each gate. This approves the stories to build. It does not merge their PRs: `merge_protected` still holds a PR touching a protected path for the user's own merge.

2026-12-18, after v0.48.2 shipped ("i give you permission to move the stable release"):

- Stable moved to v0.48.2. The lead ran `swarm.sh stable v0.48.2` (its checks passed), turned the `locked` ruleset off, pushed stable from v0.48.1 (7a8b707) to v0.48.2 (bd4f2b0) as a fast-forward, and turned `locked` back on. `swarm.sh stable --after v0.48.2` passed: stable and prerelease are both on v0.48.2.

2026-12-19 ("approved", on the lead's recommendation):

- The user approved three of the five `later` fix stories filed in #2406: guard-watch-monitor, red-base-required-only and dropped-own-delete. Each is set `ready`, since none has a depends_on entry. patch-gate-accept and decisions-block stay `later`.
- `max_load` goes from 3 to 4 (the user: "sure"). The idle agent sessions alone kept load near 3 a core, so conductors held starts for hours.
- `merge_protected` stays `on` (the user: "yes its fine"): the swarm keeps merging PRs that touch protected paths itself.

2026-12-19, later, as v0.48.3 shipped:

- v0.48.3 is patch 2. `merge --release` refused it at the patch gate, as it did v0.48.2: #2387, a `port: true` story, changed tests/review_agent_test.sh, which its touches did not name. The user merged the release PR (#2506) by hand.
- The lead moves the running agents onto v0.48.3 (the user: "yes to all").
- Stable moved to v0.48.3 (the user: "happy for you to move stable to that version too"). The lead ran `swarm.sh stable v0.48.3` (its checks passed), turned the `locked` ruleset off, pushed stable from v0.48.2 (bd4f2b0) to v0.48.3 (61b26ed) as a fast-forward, and turned `locked` back on. `swarm.sh stable --after v0.48.3` exited 0.
- A push to a PR cancels the CI runs of its older head: ci-cancel-superseded.
- The merge queue's `check_response_timeout_minutes` stays at 60. The lead proposed 180, and the user found it too long.

2026-12-21 to 2026-12-23, v0.48.4 to v0.48.8:

- Standing grant (2026-12-21, the user: "yes you have permission"): the lead cuts each port patch with `merge --release --upgrade` without asking. A minor still needs the user.
- v0.48.7 (f3bef62) was merged by hand by the user (#2669): `merge --release` refused it over #2637, a one-line config change from a `lead/` branch. Config changes go through a fix story from now on.
- Stable moved to v0.48.7 (the user, 2026-12-22: "can we change the stable version to the latest version"), by the same steps as v0.48.3.
- v0.48.8 (#2746, 12584ff) is the first patch cut with the Go `merge --release --upgrade`, with no hand merge, which meets port-merge's Done when (7) (port-merge-go-release). `swarm.sh next` named `plan-epic after-ports` ahead of the release arm. The user chose to cut the patch then rather than plan after-ports first (2026-12-23). The lead's hand checks: the tag v0.48.8 is on the merge commit 12584ff; the release has its five assets uploaded (swarm-darwin-arm64, swarm-darwin-amd64, swarm-linux-arm64, swarm-linux-amd64, SHA256SUMS, as `scripts/build.sh --list` names them); `prerelease` is on 12584ff; `stable` has not moved (f3bef62, v0.48.7); CI on 12584ff is green (CI 51334161474, Go, macOS, Release, zizmor, Scorecard).
- v0.48.11 (717fe4e, #2878), 2026-12-25: cut with the main checkout's own `bin/swarm.sh merge --release --upgrade` on the user's go, because the installed v0.48.10 patch gate predated patch-revert-cancels. #2861 (wake-floor-busy, not a fix) merged during the first freeze and was reverted (#2866). It lands again as wake-floor-reland.
- One release for stage 3 (the user, 2026-12-26: "What if we stopped patching and do 1 mega release"). The stage cuts no more patches. Its next release is stage3-exit's, at the end of loop-exit, and hook-live-checks' four checks move into stage3-exit's trial on that release. The four non-fix backlog stories that merged after v0.48.11 (#2879, #2883, #2885, #2886) stay merged, and wake-floor-reland may land now. The cost the user accepted: switches are checked live once, on that release, and loop fixes reach the running swarm only then.
- after-ports and merge-asked fold into v0.49.0 (the user, 2026-12-26). The one stage-3 release has to be v0.49.0, and v0.49.0 waited on these epics, whose stories waited on stage3-exit, so neither could finish. Their stories no longer wait on stage3-exit and build now. v0.49.0 is cut once they and stage 3 have merged.
- The guard's refusal of `--asked` lives in the Go guard (the user, 2026-12-26, asked-go's **You:** step). asked-guard goes from later to ready.
- `gh_api: dropped` (the user agreed gh-api-weigh's decision, 2026-12-26, gh-api-decide): "the three poll loops spend 285.3 GraphQL points an hour on average (5.7% of 5,000), under the 500 an hour threshold, so GraphQL has room for them and the 2% fallback already moves them to REST when it does not." gh-api-setting is removed and after-ports-gh-api is done. Burst limits (a flow run, many builders' wait-pr at once) stay with gh-limit-backoff and gh-graphql-polls.
- wait-agent-on-machine (2026-12-27, the lead, under the user's grant to do lead stories' own steps): push-after-codex went from `swarm.sh story` (2026-12-26T14:07:42Z) to merge as https://github.com/ashourixyz/swarm-dev/pull/2923 (15:19Z, main CI ok on b1e5856), every agent on v0.48.11. The installed plugin's bin/ported/ holds the `wait` marker, so its conductor's and review agent's waits ran the Go binary (#2725). port-wait-agent's last Done when item holds.
- Grants while the user was away (the user, 2026-12-26/27, "agree to loads of stuff up front"): the lead runs the v0.49.0 retro alone and decides each item, cuts v0.49.0 with `merge --release --upgrade` after the release checks, runs stage3-exit's trial and picks its trial story, and moves stable to v0.49.0 if `swarm.sh stable` passes. ghshim-switch may run up to 25% slower than v0.48.11 under a speed allow entry. `wake_action_floor` = 20. lead-stop-wakes is dropped. The lead may start later stories, plan new epics and do lead stories' own steps. Posting GitHub comments still needs the user, each time.

## Open questions

The user answered the design's questions on 2026-12-13. These are for the plan, each with who answers it and when.

1. How are the planned port stories re-read? `/plan-epic` has no form for an epic that already has stories, and no cost is given for 260 to 488 of them. The lead, with the user, before group 1 builds.
2. Which story owns the bash rows `status` still reads (`bin/lib/board.sh:1153`)? The re-check, before group 3 builds.
3. How does a `swarm.sh` call learn its session's id? Hooks receive it, and `next` and `merge` are not hooks. The lead-file story, proved with two sessions on one board, before it builds.
4. Where does a PR's run read the stage's `from` tag, and what does it do for a command the tag lacks? The stage-run story, before it builds.
5. Which reads lack a REST form, and is `gh_api` better than conditional REST reads for every poll? The `gh_api` story, before it builds.
6. Can a `task` wake be held at all? The wake-floor story, before it builds.
7. What is the largest cause of review wait? The measure, in v0.48.0. Its fix cannot be planned before then.

## Epics

- [stage3-order](../epics/stage3-order.md)
- [hold-reasons](../epics/hold-reasons.md)
- [lead-loop](../epics/lead-loop.md)
- [newest-lead](../epics/newest-lead.md)
- [stages-and-releases](../epics/stages-and-releases.md)
- [gh-budget](../epics/gh-budget.md)
- [reliability](../epics/reliability.md)
- [flakes](../epics/flakes.md)
- [shared-pr-read](../epics/shared-pr-read.md)
- [wake-floor](../epics/wake-floor.md)
- [merge-asked](../epics/merge-asked.md)
- [after-ports](../epics/after-ports.md)
  - [after-ports-tidy](../epics/after-ports-tidy.md)
  - [after-ports-gh-api](../epics/after-ports-gh-api.md)
  - [after-ports-lead-items](../epics/after-ports-lead-items.md)
