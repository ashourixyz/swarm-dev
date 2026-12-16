---
kind: lead
status: blocked
epic: readers-exit
risk: high
port: true
depends_on: [helpers-shared, helpers-ci-gate, helpers-flow-queues, helpers-panes, helpers-reports, helpers-flow-reviews, port-board-readers, port-reports, port-release-gates, port-next, port-lead-queue-prs, port-lead-queue-agents, port-status, foundation-exit, board-store, helpers-shared, helpers-ci-gate, helpers-dropped-lines, helpers-flow-queues, helpers-panes, helpers-reports, helpers-flow-reviews, port-board-readers, port-reports, port-release-gates, port-next, port-lead-queue-prs, port-lead-queue-agents, port-status, order-board]
needs: the epics this one waits on (foundation-exit, board-store, helpers-shared, helpers-ci-gate, helpers-dropped-lines, helpers-flow-queues, helpers-panes, helpers-reports, helpers-flow-reviews, port-board-readers, port-reports, port-release-gates, port-next, port-lead-queue-prs, port-lead-queue-agents, port-status): this epic is planned ahead of them, so every story waits until they land
touches: [board/stories/stage2-exit.md]
estimate_lines: 0
easy: true
---

# Lead: stage 2's exit, from the last release to stable on it

Needs no story's code: it uses no Go package, entry or rule. It is written status: blocked with depends_on the 13 blocker epics still on the board, since unblock skips a blocked story whose depends_on is empty (bin/lib/board.sh:3101) and readies one only once its epic's depends_on is met too (:3102). status-switch lists epic slugs in depends_on the same way (board/stories/status-switch.md:7). foundation-exit, board-store and helpers-dropped-lines have left the board.
It reads only what the blocker epics' stories leave, by story slug: the 17 reader markers from config-port, policy-port, base-port, grants-port (port-board-readers), flow-port, outcomes-port, dataset-port, retro-port, findings-port, lessons-port, moved-port for cost, review-yield and features (port-reports), next-switch (port-next), and status-switch, where-switch, swarms-switch (port-status, on main's board since 6afc39c0); docs/port/sites.tsv emptied by helpers-panes' stories; and each bin/lib .py outside the five shared modules deleted by its own story (such as panes-py-delete for panes.py, and oj-switch for outcomes_join.py, recurring.py, retro_recurring.py and retro_report.py: board/stories/oj-switch.md:19).
No story deletes the five shared modules (clock, events_outcome, gh_cache, report, touches_rows). Each goes with the PR that removes its last docs/port/copies.tsv row, and report.py imports clock and gh_cache (bin/lib/report.py:2), so while report.py stays, both stay.
The one story of readers-exit (X1): no PR of its own, no after: line, no stage: line, no costs: line. Modelled on stage1-exit (git show 1f7478aa^:board/stories/stage1-exit.md). Steps, in X4's order:
1. Lead: start once unblock readies this story, when every other stage-2 epic has left the board and no stage-2 PR is open.
2. Lead: if `swarm.sh next` prints `retro v<x.y.z>`, go through it with the user first (next's step). When it prints `release`, cut it with `swarm.sh merge --release`. Check the four binaries, SHA256SUMS, the attestation and that prerelease is on the tag. Name the tag here: the epic's 'v0.32.x' is a tag after v0.38.0 now.
3. Lead: on that tag, after `gh api rate_limit`, dispatch once each: diff-run.yml with stage=2 and from=<the tag stable is on> (scripts/allow/stage-1/ and stage-2/, less the entries that tag already holds), and speed.yml with base=<the tag stable is on>. The user chose that base on 2026-12-13 (stable was on v0.45.0), in place of v0.31.2, whose tree lacks most of the commands the fixtures run; stage-run-from-stable adds the from input. Record here by board PR: each run's URL, commit and conclusion; each differing fixture with the merged fix: true story or the stage-1 or stage-2 allow entry that explains it, or 'not explained'; each allow entry whose hunks no longer apply; the speed rows (median wall time and process starts, both trees) and each command slower than on that tag; bash lines (bin/swarm.sh, bin/lib/*.sh, hooks/*.sh), Python lines and files (bin/lib/*.py), and lines naming python3 outside comments in bin/ and hooks/; the 17 markers in bin/ported/; the data rows left in docs/port/sites.tsv; and every row docs/port/copies.tsv still lists, as module, importer, and the story and epic that will remove it, or 'no story'.
4. Lead: a difference marked not explained, a stale allow entry, a slower command, or a run that errored, did not count process starts or ran on another commit holds the exit and the stable move. Each becomes a story of its own (fix: true where it changes behaviour). Once they merge, go back to step 2 for a new tag and read step 3 again on it. The user may instead waive each one, by fixture or command name, in the dated go.
5. **You:** switch the second Mac to swarm-dev@swarm-dev-pre (docs/lead-by-hand.md § Switching to the prerelease): add the pre-marketplace if it is missing, install swarm-dev@swarm-dev-pre, uninstall swarm-dev@swarm-dev, restart its sessions, run `swarm.sh version`.
6. **You:** run the tag on both Macs and read step 3's figures. Agree scripts/allow/stage-2/. Agree the shared modules left under bin/lib, with the importers and owners step 3 lists, or ask for the stories that move them off first. Name each item of step 4 you waive. Then say go.
7. **You:** right after the go and before stable moves, switch the second Mac back: install swarm-dev@swarm-dev, uninstall swarm-dev@swarm-dev-pre, restart its sessions. That installs the old stable.
8. Lead: run `git ls-remote origin stable prerelease`, move stable to step 2's tag with the user present (at stage 1 auto mode refused the lead's push and the user pushed it), then check both refs are on the tag.
9. **You:** update the second Mac with no other step, then run `swarm.sh version` and `swarm.sh status`. If the update fails, the exit stays open and the fix is a fix: true story.
10. Lead: quote the user's go with its date here. Record here that .swarm/events.tsv has no unblock line for a story of a stage-3 epic (one whose epic's depends_on names readers-exit) and that each such story is still blocked. Then `swarm.sh finish stage2-exit`, a board PR.
11. Lead: after it merges, `swarm.sh finish readers-exit`, a board PR, whose body says the same of events.tsv up to then. After that PR merges, run `swarm.sh reconcile`, `swarm.sh unblock` and `swarm.sh next`, and add their output to that PR's body: unblock readies only the stage-3 stories whose own and epic's depends_on have no open slug left, the rest stay blocked, and next's step names stage-3 work. next readies nothing itself (bin/lib/board.sh:3094-3118, commands/swarm.md:71).
After each update, the lead and the user run `swarm.sh version` once before other work.

Order note (stage3-order, https://github.com/ashourixyz/swarm-dev/pull/2053, order-exit-hold step 1): this story also waits on order-board, so it cannot finish before the order board PR merges.

**Done when:**
- (1) Step 2's tag has four binaries, SHA256SUMS and an attestation, and `git ls-remote origin stable prerelease` shows both refs on it. (2) bin/ported/ has config, policy, base, grants, flow, outcomes, dataset, retro, findings, lessons, cost, review-yield, features, next, status, where and swarms. (3) docs/port/sites.tsv has no line but # comments. `ls bin/lib/*.py` prints only modules that docs/port/copies.tsv still lists on the tag, and this file names each with its importers and their owners, the set the user's go agrees. (4) This file records both runs by URL, each run on the tag's commit, with the speed rows and the three counts. Each run's conclusion is success, or the user's dated go waives each failing fixture and each slower command by name; no difference is marked not explained without such a waiver. (5) It quotes the user's go with its date. (6) The second Mac updated on stable with no other step and ran `swarm.sh status`. (7) Before the finish PRs, this file records that events.tsv has no unblock line for a stage-3 story and that each is still blocked. After readers-exit's finish PR merges, that PR's body shows unblock's `ready:` lines only for stage-3 stories whose own and epic's depends_on are all met, and next's step naming stage-3 work.

## Step 3, read on v0.47.2 (751121b), 2026-12-13

The release was checked first: five assets uploaded (four binaries and SHA256SUMS), and prerelease on 751121b. Stable is on v0.45.0 (8387ed8). Both runs started from v0.45.0, the tag stable is on, as the user chose on 2026-12-13. An earlier pair on v0.46.0 from v0.31.2 (diff-run https://github.com/ashourixyz/swarm-dev/actions/runs/49084999189, speed https://github.com/ashourixyz/swarm-dev/actions/runs/49085001448) is superseded by these.

**Differential run.** https://github.com/ashourixyz/swarm-dev/actions/runs/49112365296 (diff-run.yml, stage=2, from=v0.45.0), on 751121b: failure. The four shards passed; diff-run-repeat failed. Of 797 fixtures, 748 are the same and 49 differ. The entries v0.45.0 already holds were skipped (the run's `skipped (in tree a):` line). Every applied entry applied in full but review-open-threads-gate, 189 of 194 hunks.

- 48 fixtures (20 lead_noagent_*, 20 lead_stuck_*, 8 lead_queue_*): not explained. The only difference is `gh pr list -R o/r --state open ... isCrossRepository`, made in a child stream on v0.45.0 and on calls:fg on v0.47.2. https://github.com/ashourixyz/swarm-dev/pull/1933 (4326ee016) moved it into the binary (internal/prqueue/repos.go:67). Those fixtures came later (https://github.com/ashourixyz/swarm-dev/pull/1958, https://github.com/ashourixyz/swarm-dev/pull/1964, https://github.com/ashourixyz/swarm-dev/pull/1968), so no PR's own run ever saw it. No output, exit or file differs: a stable user sees nothing. Story stage2-allow-lead-queue adds the hunks to scripts/allow/stage-2/prq-bases-switch.md.
- review-open-threads-gate's 5 failed hunks (entry lines 50, 329, 710, 1589, 1843): they match the shape after #1933, which no earlier entry gives these fixtures. They apply once the 48 hunks are in. Same story.
- lead_queue_idle_fails: not explained. One new stderr line, `warning: the idle check failed (touches_rows.py --idle); ...`, most likely from https://github.com/ashourixyz/swarm-dev/pull/1948 (internal/touchesrows/idle.go:121), which reads every epic's front matter. A user sees it only when an epic's board-state file cannot be read. Same story, a new entry for #1948.

**Speed.** https://github.com/ashourixyz/swarm-dev/actions/runs/49112368478 (speed.yml, base=v0.45.0), on 751121b: failure. 88 commands timed, process starts counted. One is slower: status_agents, 560 ms on v0.45.0 and 687 ms on v0.47.2 (127 ms over, past the 100 ms margin), with process starts down from 171 to 151. No MORE-STARTS row. Story status-agents-speed.

**Counts on v0.47.2.** Bash: 23683 lines (bin/swarm.sh, bin/lib/*.sh, hooks/*.sh). Python: 5 files, 684 lines (clock, events_outcome, gh_cache, report, touches_rows). Lines naming python3 outside comments in bin/ and hooks/: 51. bin/ported/ holds 156 markers, the 17 this exit names among them. docs/port/sites.tsv: no data rows. docs/port/copies.tsv: clock (2 py importers), events_outcome (1 py, 19 tests), gh_cache (1 py, 1 test), report (3 tests), touches_rows (2 tests); no story removes them yet, so each is 'no story' for the user to agree at step 6.

## The go, 2026-12-13

The user's go, on 2026-12-13: "i agree go with the waiver i want 47.2 released now".
It waives, by name, what step 3's v0.47.2 runs found:
- the 48 fixtures whose only difference is the moved `gh pr list` call: the 20 lead_noagent_*, 20 lead_stuck_* and 8 lead_queue_* fixtures the record above names;
- lead_queue_idle_fails, its one new stderr warning;
- review-open-threads-gate's 5 hunks that did not apply (entry lines 50, 329, 710, 1589, 1843);
- status_agents, 127 ms slower than on v0.45.0.

stage2-allow-lead-queue and status-agents-speed stay on the board as ordinary fixes, and the exit no longer waits on them.
The go skips steps 5 to 7: the second Mac stayed on stable and was not switched to the prerelease, so v0.47.2 ran on this Mac only before the move. The user agreed scripts/allow/stage-2/ and the five shared modules left under bin/lib (clock, events_outcome, gh_cache, report, touches_rows; no story removes them yet) by the same go.

Step 8: stable moved from v0.45.0 (8387ed8) to v0.47.2 (751121b) as a fast-forward. The `locked` ruleset refused the lead's push, so the user turned it off, pushed stable and turned it back on. `git ls-remote origin stable prerelease` then showed both on 751121babffe57631fe294d6a3cd6821e4829b01, and the ruleset read active.

Step 10, read on 2026-12-13 before the finish PR: .swarm/events.tsv has no unblock line for any of the 444 stories of the 21 stage-3 epics (those whose depends_on names readers-exit). Each is still blocked, except lead-stop-wakes, parked as later on 2026-12-13 when network-stop-screen was dropped.

Step 9 waits on the user: update the second Mac on stable, then run `swarm.sh version` and `swarm.sh status`.

## Step 9, 2026-12-16

The user ran step 9 on the second Mac, which was on the stable marketplace, and reported it on 2026-12-16:

1. `claude plugin marketplace update swarm-dev` exited 0 ("Successfully updated marketplace: swarm-dev").
2. `claude plugin update swarm-dev@swarm-dev` exited 0 and updated swarm-dev from 0.48.0 to 0.48.1, with no other step.
3. `swarm.sh version`, run from 0.48.1, printed `swarm-dev 0.48.1` with no warning.
4. `swarm.sh status` exited 0 and ran cleanly. Its only new lines were `old version: <agent> on 0.48.0 (installed 0.48.1), exit: swarm.sh upgrade`, one for each agent still running.

The user then ran `swarm.sh upgrade`, which moved the running agents with nothing failing. The update worked, so no fix story is needed. Two notes from its output: it found no "What every project gets on upgrade" section on https://github.com/ashourixyz/swarm-dev/pull/2221 (the release PR used another heading) and pointed at the release page instead; and its lead-notes check kept one CLAUDE.md line on purpose, since it is a different rule from the lead-bottleneck line it matched.

Stable moved twice since step 8, each on the user's go of 2026-12-15, by `swarm.sh stable <tag>` with the `locked` ruleset turned off for one fast-forward push and turned back on: v0.47.2 (751121b) to v0.48.0 (b96c164), then v0.48.0 to v0.48.1 (7a8b707). `git ls-remote origin stable prerelease` shows both on 7a8b70720cc4f4b5a21498de3c08030978e59a57, so step 9's update ran on the tag stable is on.

Step 10, read again on 2026-12-16 before the finish PR: .swarm/events.tsv has no unblock line for any of the 445 stories of the 21 stage-3 epics (those whose depends_on names readers-exit). Each is still blocked, except lead-stop-wakes, parked as later on 2026-12-13. The five reread-* gates that unblock readied on 2026-12-15 (port-agent-starts, port-board-pr, port-release, port-wait-agent, port-wait-pr) have no epic, so they are not stage-3 epic stories.
