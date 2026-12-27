---
kind: lead
status: blocked
epic: loop-exit
risk: high
port: true
depends_on: [ghshim-release-binary, readers-exit, port-wait-agent, port-wait-pr, port-agent-starts, port-board-pr, port-board-writers, port-release, port-tell, port-story, port-close, port-merge-base, port-reconcile, port-review-agent, port-conduct, port-step-up, port-merge, port-lead-wait, port-upgrade, lead-wait-fixes, port-guard, port-hooks]
needs: the epics this one waits on (readers-exit, port-wait-agent, port-wait-pr, port-agent-starts, port-board-pr, port-board-writers, port-release, port-tell, port-story, port-close, port-merge-base, port-reconcile, port-review-agent, port-conduct, port-step-up, port-merge, port-lead-wait, port-upgrade, lead-wait-fixes, port-guard, port-hooks): this epic is planned ahead of them, so every story waits until they land
touches: [board/stories/stage3-exit.md]
estimate_lines: 0
easy: true
---

# Lead: stage 3's exit, from the last release to stable on it

Needs no story's code: it uses no Go package, entry or rule.
The lead writes it status: blocked, with depends_on the 21 open blocker epics of board/epics/loop-exit.md:4. unblock skips a blocked story whose depends_on is empty (bin/lib/board.sh:3101), and readies one only once its epic's depends_on is met too (:3102).
It reads only what the blocker epics' stories leave, by story slug:
- The 33 command markers stage 3 adds: version (version-switch), update (update-switch), agent (start-agent-go), story (story-port), conduct (conduct-go), codex-review (codex-review-go), close (close-switch), tidy (tidy-switch), step-up (step-up-switch), restart (restart-switch), tell (tell-switch), wait (wait-agent-switch), wait-pr (wait-pr-switch), watch (watch-switch), merge (merge-switch), dropped-lines (dropped-switch), review (review-switch), reconcile (reconcile-switch), review-agent (review-agent-go), board-pr (board-pr-switch), init (init-switch), upgrade (upg-switch), unblock (unblock-switch), and handover, log-finding, intervene, hold, finish, reset, drop, dialog and plan-unasked (handover-port, log-finding-port, intervene-port, hold-port, finish-port, reset-port, drop-port, dialog-port, plan-unasked-port), and stable (stable-command).
- wait --lead keeps a bash dispatch line ahead of the is_ported line (wait-agent-lead-arm; bin/swarm.sh:842 on main) until lw-switch removes it (board/epics/port-wait-agent.md:34, board/stories/lw-switch.md Done when (1)). So a marker alone does not show a loop command runs in Go.
- The other 17 public names in docs/port/names.tsv get their markers at stage 2, and stage2-exit checks them. doctor, optimise and stalls already have theirs on main.
- The hook wrappers. hooks/merge-guard.sh runs pg-run-go's `_guard` entry, which has no bin/ported marker (pg-switch). hooks/lead-stop.sh, hooks/agent-state.sh, hooks/user-caught-reminder.sh and bin/gh-shim/gh run `_lead-stop`, `_agent-state`, `_user-caught-reminder` and `_gh-shim`, each with its marker (hook-stop-switch, hook-state-switch, hook-reminder-switch, ghshim-switch). port-guard's and port-hooks' stories are on main's board (plan PRs https://github.com/ashourixyz/swarm-dev/pull/1440 and https://github.com/ashourixyz/swarm-dev/pull/1441, merged).
- The fifth hook, hooks/lead-session.sh, is sourced by the others and is not in hooks/hooks.json. lead-project-go makes it a wrapper over `_lead-project`, with its marker.
- The guard's live check is pg-live-check (done on v0.48.11, #2880). The hooks' live checks run here, on this stage's release, in step 3's trial (the user's one-release choice, 2026-12-26): the reminder line in the lead's session and none in an agent's (hook-reminder-switch); an agent's /clear moving its resume command to the new session, and a quit releasing its pane (hook-state-switch); a `gh pr view` that logs its line to .swarm/gh-calls.tsv and an INT that ends it with 130 (ghshim-switch); a turn that ends with next naming a step not started is refused, and allowed once it starts (hook-stop-switch). Quote each one.
- wait --lead's fix-main run: lw-fix-run-go starts `_fix-main`, and mainfix-switch gives it its Go entry and bin/ported/_fix-main, on mainfix-go's internal/fixmain and mainfix-fixtures' fixtures (port-reconcile, filed by https://github.com/ashourixyz/swarm-dev/pull/1445).
- The `_` bridge arms that Go entries start in bash and that no board story marks or removes (see contradictions): `_api-stopped` and `_record-incident` (tell-arms; started by check-wire, close-keep-go, close-agent-wire and tell-deliver-go), `_conductor-report` and `_report-collected` (close-arms; started by close-idle-go, close-idle-wire and step-up-note-wire), `_lead-reads` (prq-arms, with lqa-arms' kinds), `_next-reads` (next-arms, with status-read-kinds' kinds; report-deadline-outside and status-switch keep the bash it runs), and `_lead-starts`' sleep-exit kind (lqa-starts; lw-switch deletes only its review-restart kind).
- The 15 folded and deferred items (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:318-332), each with the port it follows: merge-refuse-red-base and protected-hold-grant (merge-switch); next-origin-tags and next-starts-gaps (next-switch); board-worktree-guard (story-port); lead-stop-wakes, lead-queue-failed-read, lead-conflict-settle and lead-idle-builder (lw-switch); name-clash-all-starts and calls-with-deadlines (start-agent-go); note-sender-header (tell-switch); retro-local-day (retro-port); fail-line-check and review-start-ahead (review-agent-go).
- The stage-3 allow entries, scripts/allow/stage-3/<slug>.md, from agent-field-go, board-worktree-guard, codex-stop-grace, fail-line-check, lead-conflict-settle, lead-idle-builder, lead-queue-failed-read, lead-stop-wakes, merge-refuse-red-base, name-clash-all-starts, note-sender-header, pg-nopy-refusals, pg-switch, protected-hold-grant, release-calls-in-budget, review-start-ahead, split-critic-seconds, tell-switch, version-update-need-binary and wait-agent-switch.
- The speed rows stage-3 stories add to tests/speed_list.txt, among them the guard lines (pg-switch), gh_shim (ghshim-switch), hook_state_working (hook-state-switch) and hook_caught_lead (hook-reminder-switch).
cmd/swarm/optimise.go:588,624 and cmd/swarm/stalls.go:257 still run board-pr and `_conductor` through bin/swarm.sh. By the tag each runs a marker (board-pr-switch, conduct-names-go), so they hand no work to bash.
This is loop-exit's one story: no PR of its own, no after: line, no stage: line, no costs: line. Modelled on stage2-exit (board/stories/stage2-exit.md, on main since its plan PR https://github.com/ashourixyz/swarm-dev/pull/1442 merged as 794cae65). Steps, in the order board/epics/loop-exit.md's X4 gives:
1. Lead: start once unblock readies this story, when every other stage-3 epic has left the board and no stage-3 PR is open.
2. Lead: if `swarm.sh next` prints `retro v<x.y.z>`, go through it with the user first. When it prints `release`, cut it with `swarm.sh merge --release`. Check the four binaries, SHA256SUMS, the attestation and that prerelease is on the tag. Name the tag here: it is a tag after v0.38.0, not a v0.32.x.
3. Lead: the trial on the lead's machine. Update it to the newest tag (`claude plugin update swarm-dev@swarm-dev-pre`) and run `swarm.sh version` once, so the guard has its binary.
   **You:** restart every Claude Code session on the lead's machine, the lead's own included. Hooks load only when a session starts (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:453), so a session left running keeps the old hooks.
   Lead: before the trial story starts, record here: `claude plugin list`'s swarm-dev entries (only swarm-dev@swarm-dev-pre, its Version the tag, enabled); `swarm.sh version`'s line; and the guard's refusal of `gh pr merge 0`, run in the restarted lead session inside the swarm project, with its `merge-blocked:` line from .swarm/events.tsv. Outside a swarm project the guard allows all (hooks/merge-guard.sh:24). The refusal shows the guard works. The line's version= being the tag, with Done when (2)'s wrapper, shows it is the tag's Go guard.
   Then the swarm builds, reviews and merges one story with it, every agent started after the restart. Record the story's slug, its PR URL and its events.tsv lines from start to merge. Record that the tag's bin/ported/ has a marker for each loop command (wait, wait-pr, watch, merge, review, reconcile, conduct, story, agent, review-agent, codex-review, tell, close, step-up, restart and upgrade), and that its bin/swarm.sh dispatch has no arm and no line ahead of the is_ported line for any of them, wait --lead included.
   **You:** name the trial story if step 5 has filed none. A fix: true story is the kind main takes under the fix-inside-the-port rule of board/hld/2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges.md § 2. A story step 5 files, built on a step-2 tag, counts as the trial.
4. Lead: when `swarm.sh next` prints `release` after the trial, cut it as in step 2. On the newest tag, after `gh api rate_limit`, dispatch once each: diff-run.yml with stage and from left empty, so it reads scripts/stage-from.txt (the stage and the tag stable is on, with scripts/allow/stage-1/ to stage-3/), and speed.yml with base = that tag. Record here, by board PR:
   - each run's URL, commit and conclusion, and whether it ran in full: every fx_ fixture of tests/diff_fixtures_*.sh ran on both trees with none broken (tests/diff_run.sh:911), and every line of tests/speed_list.txt has both trees' median wall time and process starts, with no BUILD-FAIL or red row (tests/speed_run.sh:304,320);
   - each differing fixture with the merged fix: true story or the stage-1, 2 or 3 allow entry that explains it, or 'not explained';
   - each allow entry whose hunks no longer apply, and each entry of scripts/allow/stage-3/ with its merged PR;
   - the speed rows (median wall time and process starts, both trees), each command slower than on the from tag, and the process starts the gh shim adds to each gh call and the guard adds to each Bash tool call;
   - the three counts: bash lines (bin/swarm.sh, bin/lib/*.sh, hooks/*.sh, and bin/gh-shim/gh on its own line), Python lines and files (bin/lib/*.py), and lines naming python3 outside comments in bin/ and hooks/;
   - the markers in bin/ported/, by name, against the 49 public names of docs/port/names.tsv plus doctor, optimise, stalls and stable, with each one missing;
   - each of the five hooks and bin/gh-shim/gh, with the entry it runs;
   - every `_` arm left in bin/swarm.sh's dispatch, with its callers in cmd/, internal/, hooks/ and bin/gh-shim/. Name each arm that a Go entry or a hook starts and that has no marker in bin/ported/, the seven bridge arms above among them where still there;
   - the 15 folded and deferred items by slug, each with its merged PR URL and the PR URL of the port it follows.
5. Lead: a change in stdout, stderr, exit code, files written, the order of calls, or a new or dropped call holds the exit, except a call the run names on a `moved:` line and a fixture on the `skipped (no such command in tree a):` line. Any of these holds the exit and the stable move too: a difference marked not explained, a stale allow entry, a slower command, a missing marker, an arm named in step 4's `_` item, a folded item not merged, or a run that did not run in full. Each becomes a story of its own: fix: true where it changes behaviour, port: true where it only moves code to Go. Once they merge, go back to step 2 for a new tag and read step 4 again on it.
   The user may instead waive, by name in the dated go, a measured item: a difference, a stale allow entry, a slower command, a missing marker or an arm. A run that errored, timed out, was cancelled, ran on another commit, left a broken fixture or a BUILD-FAIL or red row, or did not count process starts is never waived: the lead fixes the cause and dispatches it again.
6. Dropped (one machine, below).
7. Lead: give the user step 4's figures, scripts/allow/stage-3/ and each item step 5 lets them waive, in one message.
   **You:** agree the allow list, name each item you waive, and say go.
8. Lead: before stable moves, make an empty folder and, with `CLAUDE_CONFIG_DIR` set to it, add the stable marketplace and install swarm-dev@swarm-dev. Record `claude plugin list` there, which shows the old stable's version, so the check after the move is a real update.
9. Lead: run `git ls-remote origin stable prerelease` and record stable's commit here, since a rollback moves stable back to it. Run `swarm.sh stable <step 4's tag>` and record its output.
   **You:** run the three commands it prints, in order: they turn the locked ruleset off, push stable and turn the ruleset back on.
   Lead: run `swarm.sh stable --after <step 4's tag>` and record its exit, which checks both refs are on the tag.
10. Lead: in the same throwaway config, run `claude plugin marketplace update swarm-dev` and `claude plugin update swarm-dev@swarm-dev`. `claude plugin list` there must show the tag. Run that copy's `bin/swarm.sh version`, which must print the tag, and record both here. Then remove the folder. If the update fails, the exit stays open and the fix is a fix: true story.
11. Lead: a PR sets scripts/stage-from.txt to `4 <the tag stable moved to>`, so stage 4's tag runs start there.
12. Lead: quote the user's go with its date here. Record that .swarm/events.tsv has no unblock line for a stage-4 story (one whose epic's depends_on names loop-exit: port-frame, bash-retired, retire-exit), that each such story is still blocked, and that `swarm.sh next` prints no plan step for a stage-4 epic. Then `swarm.sh finish stage3-exit`, a board PR.
13. Lead: after it merges, `swarm.sh finish loop-exit`, a board PR whose body says the same of events.tsv and next up to then. After that PR merges, run `swarm.sh reconcile`, `swarm.sh unblock` and `swarm.sh next`, and add their output to that PR's body. unblock readies only the stage-4 stories whose own and epic's depends_on have no open slug left, the rest stay blocked, and next's step names stage-4 work: a plan step for a stage-4 epic with no stories, or a story unblock readied. This step comes after this story has left the board, so it checks the epic's Done when, not this story's.
To roll back after step 9, move stable back to the commit step 9 recorded and restart the sessions on each machine that follows stable. That rolls the hooks back too (board/hld/2026-11-18-swarm-dev-v0-32-go-rewrite.md:203-205).
After each update, the lead and the user run `swarm.sh version` once before other work, so the guard has its binary.

**Step 4, static facts.** Read from release/v0.49.1's tree (03b535c81, main c67d10e22 plus the version bump).

**Counts.**
- Bash: 6159 lines in bin/swarm.sh (658), bin/lib/*.sh (5147) and hooks/*.sh (354). bin/gh-shim/gh: 65 more.
- Python: 687 lines in 5 files: clock.py 21, events_outcome.py 31, gh_cache.py 148, report.py 330, touches_rows.py 157.
- Lines naming python3 outside comments in bin/ and hooks/: 4. bin/swarm.sh:370 (`json`), bin/lib/lifecycle.sh:169 (`close_when_idle`), :315 (`stacked_pr`) and :568 (`wait_lead_resume`).

**Markers.** All 49 public names of docs/port/names.tsv, and doctor, optimise, stalls and stable, have a marker in bin/ported/. So do _lead-stop, _user-caught-reminder, _gh-shim, _lead-project and _fix-main. **Missing: `_agent-state`.** hook-state-switch (https://github.com/ashourixyz/swarm-dev/pull/2912) added no such entry: the hook runs `_agent-idle`, which has a marker. Done when (2) names an entry that does not exist.

**Hooks.**
- hooks/merge-guard.sh runs `_guard`.
- hooks/lead-stop.sh runs `_lead-stop`.
- hooks/agent-state.sh runs `_agent-idle`, then herdr with the arguments it prints.
- hooks/user-caught-reminder.sh runs `_user-caught-reminder`.
- hooks/lead-session.sh runs `_lead-project`.
- bin/gh-shim/gh runs the lean ghshim binary where it is there, else `_gh-shim`; with neither, the real gh.

**`_` arms left in dispatch: 15.**

Live bash that Go starts, with no marker. **Eight arms hold the exit unless fixed or waived by name:**
| Arm | Go callers | On the story's list of seven |
|---|---|---|
| `_record-incident` | cmd/swarm/close.go:271, tell.go:630 | yes |
| `_api-stopped` | cmd/swarm/close.go:364, tell.go:243, tell_check.go:193 | yes |
| `_next-reads` | cmd/swarm/next.go:401,410, status.go:278, status_arms.go:54, where.go:45, note_wake.go:159 | yes |
| `_lead-reads` | cmd/swarm/lead_bases.go:237, lead_heads.go:169, lead_lines.go:305, lead_stuck.go:179 | yes |
| `_lead-starts` (sleep-exit) | cmd/swarm/no_agent.go:315, from prompt_lines.go:391 | yes |
| `_restack-children` | cmd/swarm/reconcile_arms.go:12, from reconcile.go:251 | no |
| `_close-idle-start` | cmd/swarm/reconcile_arms.go:24, from reconcile.go:338, review.go:144, merge_after_steps.go:165 | no |
| `_epic-planned` | cmd/swarm/unblock_scan.go:60, from next_front.go:57, drive.go:869 | no |

The other two of the seven, `_conductor-report` and `_report-collected`, are gone from the dispatch.

The other seven arms:
- `_findings-goal` has a marker, so its arm is unreachable. The is_ported branch still goes through bash's `findings_goal`, which runs the binary (caller: cmd/swarm/tell.go:734).
- `_name` and `_board-rel` have no marker. Their only Go caller is the wrapper-fixture test entry (cmd/swarm/frame.go:457).
- `_target` has no marker and no caller in code. The conductor's brief tells agents to run it (internal/brief/conduct_rules.go:151).
- `_mtime`, `_trusted` and `_pane` have no marker and no caller in cmd/, internal/, hooks/ or bin/gh-shim/: test hooks.

No other board story names the eight arms. board/stories/frame-go-wire.md:23 says a bash-only bridge arm stops that story for the lead.

**The 15 folded and deferred items.** 14 merged. lead-stop-wakes did not: the user dropped it on 2026-12-26.
- merge-refuse-red-base: https://github.com/ashourixyz/swarm-dev/pull/2665, after merge-switch (https://github.com/ashourixyz/swarm-dev/pull/2662)
- protected-hold-grant: https://github.com/ashourixyz/swarm-dev/pull/2663, after merge-switch (https://github.com/ashourixyz/swarm-dev/pull/2662)
- next-origin-tags: https://github.com/ashourixyz/swarm-dev/pull/1923, after next-switch (https://github.com/ashourixyz/swarm-dev/pull/1920)
- next-starts-gaps: https://github.com/ashourixyz/swarm-dev/pull/1922, after next-switch (https://github.com/ashourixyz/swarm-dev/pull/1920)
- board-worktree-guard: https://github.com/ashourixyz/swarm-dev/pull/2590, after story-port (https://github.com/ashourixyz/swarm-dev/pull/2589)
- lead-stop-wakes: not merged, dropped by the user, after lw-switch (https://github.com/ashourixyz/swarm-dev/pull/2776)
- lead-queue-failed-read: https://github.com/ashourixyz/swarm-dev/pull/2798, after lw-switch (https://github.com/ashourixyz/swarm-dev/pull/2776)
- lead-conflict-settle: https://github.com/ashourixyz/swarm-dev/pull/2808, after lw-switch (https://github.com/ashourixyz/swarm-dev/pull/2776)
- lead-idle-builder: https://github.com/ashourixyz/swarm-dev/pull/2832, after lw-switch (https://github.com/ashourixyz/swarm-dev/pull/2776)
- name-clash-all-starts: https://github.com/ashourixyz/swarm-dev/pull/2366, after start-agent-go (https://github.com/ashourixyz/swarm-dev/pull/2364)
- calls-with-deadlines: https://github.com/ashourixyz/swarm-dev/pull/2706, after start-agent-go (https://github.com/ashourixyz/swarm-dev/pull/2364)
- note-sender-header: https://github.com/ashourixyz/swarm-dev/pull/2426, after tell-switch (https://github.com/ashourixyz/swarm-dev/pull/2424)
- retro-local-day: https://github.com/ashourixyz/swarm-dev/pull/1877, after retro-port (https://github.com/ashourixyz/swarm-dev/pull/1875)
- fail-line-check: https://github.com/ashourixyz/swarm-dev/pull/2627, after review-agent-go (https://github.com/ashourixyz/swarm-dev/pull/2625)
- review-start-ahead: https://github.com/ashourixyz/swarm-dev/pull/2628, after review-agent-go (https://github.com/ashourixyz/swarm-dev/pull/2625)

**scripts/allow/stage-3/: 116 entries, each with its merged PR.** The story's own list of 20 is out of date.
- agent-field-go: https://github.com/ashourixyz/swarm-dev/pull/2312
- asked-flag: https://github.com/ashourixyz/swarm-dev/pull/2917
- base-ci-switch: https://github.com/ashourixyz/swarm-dev/pull/2421
- base-merge-pull-head: https://github.com/ashourixyz/swarm-dev/pull/2210
- base-update-switch: https://github.com/ashourixyz/swarm-dev/pull/2427
- board-pr-bounds: https://github.com/ashourixyz/swarm-dev/pull/2278
- board-pr-switch: https://github.com/ashourixyz/swarm-dev/pull/2553
- board-worktree-guard: https://github.com/ashourixyz/swarm-dev/pull/2590
- brief-push-after-codex: https://github.com/ashourixyz/swarm-dev/pull/2123
- build-exists-origin: https://github.com/ashourixyz/swarm-dev/pull/2163
- close-switch: https://github.com/ashourixyz/swarm-dev/pull/2538
- collect-exit-steps: https://github.com/ashourixyz/swarm-dev/pull/2083
- conduct-go: https://github.com/ashourixyz/swarm-dev/pull/2701
- conductor-merge-note: https://github.com/ashourixyz/swarm-dev/pull/2911
- dataset-pr-cache: https://github.com/ashourixyz/swarm-dev/pull/2122
- done-status-on-move: https://github.com/ashourixyz/swarm-dev/pull/2109
- dropped-own-delete: https://github.com/ashourixyz/swarm-dev/pull/2500
- dropped-switch: https://github.com/ashourixyz/swarm-dev/pull/2428
- escalate-hold-switch: https://github.com/ashourixyz/swarm-dev/pull/2718
- fail-line-check: https://github.com/ashourixyz/swarm-dev/pull/2627
- finish-port: https://github.com/ashourixyz/swarm-dev/pull/2569
- fix-notes-switch: https://github.com/ashourixyz/swarm-dev/pull/2533
- flow-stale-count: https://github.com/ashourixyz/swarm-dev/pull/2926
- free-name-go: https://github.com/ashourixyz/swarm-dev/pull/2336
- gh-env-go: https://github.com/ashourixyz/swarm-dev/pull/2960
- go-cache-trim: https://github.com/ashourixyz/swarm-dev/pull/2980
- grants-held-lines: https://github.com/ashourixyz/swarm-dev/pull/2149
- grants-money-hold: https://github.com/ashourixyz/swarm-dev/pull/2156
- guard-cd-line-prompts: https://github.com/ashourixyz/swarm-dev/pull/2131
- guard-watch-monitor: https://github.com/ashourixyz/swarm-dev/pull/2495
- hook-state-switch: https://github.com/ashourixyz/swarm-dev/pull/2912
- impossible-hold-switch: https://github.com/ashourixyz/swarm-dev/pull/2720
- intervene-port: https://github.com/ashourixyz/swarm-dev/pull/2289
- ladder-step-switch: https://github.com/ashourixyz/swarm-dev/pull/2728
- lead-claim-cmd: https://github.com/ashourixyz/swarm-dev/pull/2190
- lead-conflict-settle: https://github.com/ashourixyz/swarm-dev/pull/2808
- lead-idle-builder: https://github.com/ashourixyz/swarm-dev/pull/2832
- lead-queue-failed-read: https://github.com/ashourixyz/swarm-dev/pull/2798
- lead-queue-merge-costs: https://github.com/ashourixyz/swarm-dev/pull/2065
- lead-take-back: https://github.com/ashourixyz/swarm-dev/pull/2196
- log-finding-stale: https://github.com/ashourixyz/swarm-dev/pull/2916
- main-red-stuck-write: https://github.com/ashourixyz/swarm-dev/pull/2874
- mainfix-switch: https://github.com/ashourixyz/swarm-dev/pull/2548
- merge-lists-tests: https://github.com/ashourixyz/swarm-dev/pull/2525
- merge-rate-limit-wait: https://github.com/ashourixyz/swarm-dev/pull/2066
- merge-red-base-bash: https://github.com/ashourixyz/swarm-dev/pull/2099
- merge-rows-go: https://github.com/ashourixyz/swarm-dev/pull/2661
- merge-switch: https://github.com/ashourixyz/swarm-dev/pull/2662
- name-clash-all-starts: https://github.com/ashourixyz/swarm-dev/pull/2366
- note-sender-header: https://github.com/ashourixyz/swarm-dev/pull/2426
- outcomes-merge-fields: https://github.com/ashourixyz/swarm-dev/pull/2081
- outcomes-pr-cache-widen: https://github.com/ashourixyz/swarm-dev/pull/2062
- patch-gate-accept: https://github.com/ashourixyz/swarm-dev/pull/2555
- patch-hold: https://github.com/ashourixyz/swarm-dev/pull/2142
- patch-revert-cancels: https://github.com/ashourixyz/swarm-dev/pull/2873
- pg-nopy-refusals: https://github.com/ashourixyz/swarm-dev/pull/2862
- pg-switch: https://github.com/ashourixyz/swarm-dev/pull/2864
- pr-url-renamed-repo: https://github.com/ashourixyz/swarm-dev/pull/2186
- protected-hold-grant: https://github.com/ashourixyz/swarm-dev/pull/2663
- push-after-codex: https://github.com/ashourixyz/swarm-dev/pull/2923
- queue-dirty-list-union: https://github.com/ashourixyz/swarm-dev/pull/2981
- reconcile-read-bounds: https://github.com/ashourixyz/swarm-dev/pull/2544
- reconcile-switch: https://github.com/ashourixyz/swarm-dev/pull/2565
- red-main-story-repo: https://github.com/ashourixyz/swarm-dev/pull/2134
- red-scan-switch: https://github.com/ashourixyz/swarm-dev/pull/2299
- release-check-switch: https://github.com/ashourixyz/swarm-dev/pull/2365
- release-confirm-switch: https://github.com/ashourixyz/swarm-dev/pull/2344
- release-docs-switch: https://github.com/ashourixyz/swarm-dev/pull/2346
- release-grant-switch: https://github.com/ashourixyz/swarm-dev/pull/2361
- release-reads-switch: https://github.com/ashourixyz/swarm-dev/pull/2359
- restart-switch: https://github.com/ashourixyz/swarm-dev/pull/2735
- resume-starts-go: https://github.com/ashourixyz/swarm-dev/pull/2340
- review-agent-go: https://github.com/ashourixyz/swarm-dev/pull/2625
- review-base-merge-pull: https://github.com/ashourixyz/swarm-dev/pull/2135
- review-brief-held-reason: https://github.com/ashourixyz/swarm-dev/pull/2161
- review-brief-switch: https://github.com/ashourixyz/swarm-dev/pull/2622
- review-delivery-wait-flake: https://github.com/ashourixyz/swarm-dev/pull/2970
- review-pass-open-thread: https://github.com/ashourixyz/swarm-dev/pull/2211
- review-required-handoff: https://github.com/ashourixyz/swarm-dev/pull/2158
- review-skip-hold: https://github.com/ashourixyz/swarm-dev/pull/2574
- review-switch: https://github.com/ashourixyz/swarm-dev/pull/2623
- review-thread-merge-line: https://github.com/ashourixyz/swarm-dev/pull/2151
- review-wait-section: https://github.com/ashourixyz/swarm-dev/pull/2136
- review-wait-spans: https://github.com/ashourixyz/swarm-dev/pull/2117
- run-times-go: https://github.com/ashourixyz/swarm-dev/pull/2954
- split-critic-seconds: https://github.com/ashourixyz/swarm-dev/pull/2261
- stable-command: https://github.com/ashourixyz/swarm-dev/pull/2153
- stacked-fetch-window: https://github.com/ashourixyz/swarm-dev/pull/2606
- step-up-switch: https://github.com/ashourixyz/swarm-dev/pull/2734
- stepped-up-since-go: https://github.com/ashourixyz/swarm-dev/pull/2733
- stopped-line-told: https://github.com/ashourixyz/swarm-dev/pull/2094
- tell-switch: https://github.com/ashourixyz/swarm-dev/pull/2424
- test-cap-load-gate: https://github.com/ashourixyz/swarm-dev/pull/2113
- tidy-ended-trees: https://github.com/ashourixyz/swarm-dev/pull/2927
- tidy-keeps-new-board: https://github.com/ashourixyz/swarm-dev/pull/2419
- tidy-lead-list: https://github.com/ashourixyz/swarm-dev/pull/2919
- tidy-minutes-30: https://github.com/ashourixyz/swarm-dev/pull/2084
- tidy-origin-delete: https://github.com/ashourixyz/swarm-dev/pull/2930
- tidy-stop-lead: https://github.com/ashourixyz/swarm-dev/pull/2924
- tidy-switch: https://github.com/ashourixyz/swarm-dev/pull/2492
- tidy-watcher-close: https://github.com/ashourixyz/swarm-dev/pull/2121
- to-lead-notes: https://github.com/ashourixyz/swarm-dev/pull/2130
- top-rung-go: https://github.com/ashourixyz/swarm-dev/pull/2727
- top-rung-hold-switch: https://github.com/ashourixyz/swarm-dev/pull/2732
- top-rung-since-go: https://github.com/ashourixyz/swarm-dev/pull/2730
- undecided-input-stop: https://github.com/ashourixyz/swarm-dev/pull/2106
- union-switch: https://github.com/ashourixyz/swarm-dev/pull/2423
- upg-switch: https://github.com/ashourixyz/swarm-dev/pull/2825
- upg-tell-fills: https://github.com/ashourixyz/swarm-dev/pull/2819
- upgrade-conductor-merge-hold: https://github.com/ashourixyz/swarm-dev/pull/2111
- version-update-need-binary: https://github.com/ashourixyz/swarm-dev/pull/2251
- wait-agent-pane-wire: https://github.com/ashourixyz/swarm-dev/pull/2483
- wait-agent-switch: https://github.com/ashourixyz/swarm-dev/pull/2725
- wait-pr-switch: https://github.com/ashourixyz/swarm-dev/pull/2369
- watch-switch: https://github.com/ashourixyz/swarm-dev/pull/2367
- workspaces-go: https://github.com/ashourixyz/swarm-dev/pull/2290

**The eight arms.** The user can waive each by name in the go (step 5). Each has a story in port-frame that ports it before frame-go-wire: arm-incident-stops-go, arm-restack-go, arm-close-idle-go, arm-epic-planned-go, arm-lead-starts-go, arm-lead-reads-go, arm-next-agents-go, arm-next-board-go.

**One machine (2026-12-27):** the user said swarm-dev is developed on this machine only, so no exit step uses a second Mac. The lead checks the stable update here instead, in a throwaway `CLAUDE_CONFIG_DIR`: it installs swarm-dev@swarm-dev at the old stable before the move, updates it after, and reads the version.

**Done when:**
- - (1) Step 4's tag has four binaries, SHA256SUMS and an attestation, and `git ls-remote origin stable prerelease` shows both refs on it.
- (2) On that tag, bin/ported/ has a marker for each of the 49 public names in docs/port/names.tsv, for doctor, optimise, stalls and stable, and for _lead-stop, _agent-idle (the entry hooks/agent-state.sh runs, #2912), _user-caught-reminder, _gh-shim, _lead-project and _fix-main. This file names each of the five hooks and bin/gh-shim/gh with the entry it runs, hooks/merge-guard.sh's being `_guard`.
- (3) On that tag, bin/swarm.sh's dispatch has no arm, and no line ahead of the is_ported line, for any loop command of step 3, wait --lead included.
- (4) This file lists every `_` arm left in the tag's bin/swarm.sh dispatch, with its callers. No arm that a Go entry or a hook starts lacks a marker in bin/ported/, the seven bridge arms the scope names included, unless the user's dated go waives it by name.
- (5) It lists the 15 folded and deferred items by slug, each with its merged PR URL (lead-stop-wakes aside, which the user dropped on 2026-12-26) and that of the port it follows, and each entry of scripts/allow/stage-3/ with its merged story, the set the go agrees.
- (6) It records both runs by URL, each on the tag's commit and each run in full: every fx_ fixture ran on both trees with none broken, or is on the `skipped (no such command in tree a):` line, and every speed row has both trees' wall time and process starts, with no BUILD-FAIL or red row. A fixture left out any other way, one broken, and one not explained still hold the exit. It records the speed rows, the process starts the gh shim and the guard add per call, and the three counts. Each run's conclusion is success, or the go waives each differing fixture and each slower command by name. No difference is marked not explained without such a waiver, and no run that did not run in full is waived.
- (7) It names the trial story by slug and PR URL, merged on the lead's machine with that story's events.tsv lines from start to merge. Before it started, after the sessions restarted, it records `claude plugin list` showing only swarm-dev@swarm-dev-pre at the trial tag (step 2's), `swarm.sh version` printing the trial tag, and the lead session's `merge-blocked:` line for `gh pr merge 0` with version= the trial tag. When the trial's fix: true story makes step 4 cut a newer release, the story records that release tag separately, and the later checks name it.
- (8) It quotes the user's go with its date.
- (9) It has step 8's and step 10's `claude plugin list` lines from the throwaway config, the old stable before the move and the tag after it, and that copy's `swarm.sh version` line, which prints the tag.
- (10) Before the finish PR, it records that events.tsv has no unblock line for a stage-4 story, that each is still blocked, and that `swarm.sh next` printed no plan step for a stage-4 epic.

## Records

**Step 2 (2026-12-27).** The retro ran solo under the user's go of 2026-12-26/27 (board/retros/v0.49.0.md, https://github.com/ashourixyz/swarm-dev/pull/2975). The release checks ran on main 29a843d from v0.48.11 (diff-run https://github.com/ashourixyz/swarm-dev/actions/runs/52077625512 success, its 13 allow entries applied in full; speed https://github.com/ashourixyz/swarm-dev/actions/runs/52077627916 success, 152 of 152 rows ok). The tag is v0.49.0, cut by `swarm.sh merge --release --upgrade` from https://github.com/ashourixyz/swarm-dev/pull/2976 on merge commit 51bbaf0e7cf64aeeab3d2343c3ff990fd549b2d9. The tag sits on that commit. Its release has the four swarm binaries, the four ghshim binaries and SHA256SUMS, and swarm-darwin-arm64 passed both `shasum -a 256 -c` and `gh attestation verify`. `git ls-remote` shows prerelease on 51bbaf0 and stable still on f3bef62 (v0.48.7).

**Step 3, before the trial story (2026-12-27).** The plugin updated to 0.49.0 during the release step. The user then restarted every session on the lead's machine, and the restarted lead session took the lead from c95dda88 (pid 38929, since exited).
- `claude plugin list`: one swarm-dev entry, `swarm-dev@swarm-dev-pre`, Version 0.49.0, Scope user, Status enabled.
- `swarm.sh version`: `swarm-dev 0.49.0`.
- `gh pr merge 0`, run in the restarted lead session in /Users/ehsanashouri/Work/swarm-dev, was refused. Its .swarm/events.tsv line: `2026-12-27T10:24:35Z	incident	-	w1:p1	merge-blocked: gh pr merge ~~ version=0.49.0`.
- The tag's bin/ported/ has a marker for each loop command of this step: wait, wait-pr, watch, merge, review, reconcile, conduct, story, agent, review-agent, codex-review, tell, close, step-up, restart and upgrade. The tag's bin/swarm.sh dispatch has no arm for any of them, wait --lead included. Before the is_ported line (bin/swarm.sh:427) it runs only lead_rename, which labels the workspace for every command not starting with `_`.
- Trial story: go-cache-trim, chosen by the lead under the user's go (2026-12-26/27, "You pick it"). It and the other three fix: true stories the retro filed (fail-closed-reads, slow-test-caps, queue-dirty-list-union) are set ready in the same board PR, under the grant to start later stories.
- Also logged before the trial: a second session, also restarted, ran the same check at 10:22:46Z (`merge-blocked: gh pr merge ~~ version=0.49.0`). One Claude Code session on the machine, pid 53283, started 2026-12-21 in the home folder and outside any swarm project, was not restarted. The user was told on 2026-12-27.

**Step 3, the trial story (2026-12-27).** go-cache-trim, https://github.com/ashourixyz/swarm-dev/pull/2980, merged at 2026-12-27T12:17:14Z as c763dc6. Its builder, its review agent and the backlog conductor all started after the restart. The review passed in round 1, and the review agent merged it. The PR closed no other story. Its .swarm/events.tsv lines from start to finish, each with version=0.49.0:

    2026-12-27T10:39:16Z story go-cache-trim ok
    2026-12-27T11:02:26Z codex-review slug=go-cache-trim codex=reviewed findings=0
    2026-12-27T11:03:40Z pr-opened go-cache-trim url=https://github.com/ashourixyz/swarm-dev/pull/2980
    2026-12-27T11:03:55Z review-agent:try go-cache-trim (try 1 of 3) started
    2026-12-27T11:04:00Z review-agent go-cache-trim ok round=1
    2026-12-27T11:07:33Z tell:nudge go-cache-trim queued (busy)
    2026-12-27T11:08:38Z tell:nudge go-cache-trim ok
    2026-12-27T11:27:26Z first-green go-cache-trim sha=10c85950281b42a8ca010a731f30759037a67e17
    2026-12-27T11:29:27Z review-agent go-cache-trim still reviewing, nothing started
    2026-12-27T11:38:24Z review-agent go-cache-trim still reviewing, nothing started
    2026-12-27T11:39:36Z reap tests/diff_run_test.sh TIMEOUT after 1800s slug=go-cache-trim role=builder
    2026-12-27T11:48:10Z reap tests/nopy_test.sh TIMEOUT after 1800s slug=go-cache-trim role=builder
    2026-12-27T12:07:24Z review-agent:next go-cache-trim ok (round 1)
    2026-12-27T12:07:56Z _red-runs go-cache-trim ok
    2026-12-27T12:08:04Z _pr-ready go-cache-trim ok
    2026-12-27T12:08:12Z review-finished go-cache-trim round=1 verdict=pass
    2026-12-27T12:08:12Z review go-cache-trim ok (https://github.com/ashourixyz/swarm-dev/pull/2980) round=1 verdict=pass
    2026-12-27T12:17:22Z merge go-cache-trim ok
    2026-12-27T12:18:35Z main-ci go-cache-trim ok (queue run on c763dc6)
    2026-12-27T12:18:36Z pane-closed go-cache-trim pane=w7B:p5 role=code
    2026-12-27T12:18:39Z reconcile go-cache-trim ok (finished by its PR)
    2026-12-27T12:18:52Z pane-closed review-go-cache-trim-done pane=w7B:p8 role=review
    2026-12-27T12:18:52Z close-when-idle review-go-cache-trim closed (pane w7B:p8)

The two reaps are slow-test-caps' known caps on the builder's local run (tests/diff_run_test.sh and tests/nopy_test.sh), not failures of the change. CI ran both in full and passed. go-cache-trim is a fix: true story, so the next release after it is a patch. Step 4 cuts it when `swarm.sh next` prints `release` (patch_batch, 2026-12-27: 3 of 5 fixes since v0.49.0), and this file records that tag separately.
