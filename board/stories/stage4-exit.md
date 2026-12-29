---
kind: lead
status: blocked
epic: retire-exit
risk: high
port: true
depends_on: [loop-exit, port-frame, bash-retired, loop-exit, port-frame, bash-retired]
needs: next-switch (port-next: `swarm.sh next` in Go, with its `retro v<x.y.z>`, `release` and `hld` lines), merge-switch (port-merge: `swarm.sh merge` in Go on every route, --release and --board among them), release-check-switch and release-confirm-switch (port-release: merge --release's version check, and its check that the tag, its files and prerelease are in place), version-switch (port-release: `swarm.sh version`), status-switch (port-status: `swarm.sh status` over internal/status), finish-port (port-board-writers: `swarm.sh finish` over internal/boarditem) and retro-port (port-reports: `swarm.sh retro`). It runs these entries and changes none of them. It also reads bash-retired's test that runs every command, the five hooks and the gh shim with python3, awk, sed, perl and curl replaced by failing programs (board/epics/bash-retired.md:13; that epic has no stories yet, so no slug).; the epics this one waits on (loop-exit, port-frame, bash-retired): this epic is planned ahead of them, so every story waits until they land
touches: [board/stories/stage4-exit.md, board/epics/retire-exit.md]
estimate_lines: 0
easy: true
---

# Lead: stage 4's exit, from the last release to stable on it

Needs, by story slug, the Go entries its steps run: next-switch (port-next: `swarm.sh next` in Go, with its `retro v<x.y.z>`, `release` and `hld` lines), merge-switch (port-merge: `swarm.sh merge` in Go on every route, --release and --board among them), release-check-switch and release-confirm-switch (port-release: merge --release's version check, and its check that the tag, its files and prerelease are in place), version-switch (port-release: `swarm.sh version`), status-switch (port-status: `swarm.sh status` over internal/status), finish-port (port-board-writers: `swarm.sh finish` over internal/boarditem) and retro-port (port-reports: `swarm.sh retro`). It runs these entries and changes none of them. It also reads bash-retired's test that runs every command, the five hooks and the gh shim with python3, awk, sed, perl and curl replaced by failing programs (board/epics/bash-retired.md:13; that epic has no stories yet, so no slug).
It writes no code and plans no copy of any of them. Write it status: blocked with depends_on [loop-exit, port-frame, bash-retired]: unblock skips a blocked story whose depends_on is empty (bin/lib/board.sh:3101) and readies one only once its epic's depends_on is met too (:3102). Each story named above is in an epic that loop-exit waits on, directly or through readers-exit (board/epics/loop-exit.md:4, board/epics/readers-exit.md:4), so it has merged before this story starts.
The one story of retire-exit (X1): no PR of its own, no after: line, no stage: line, no costs: line. Modelled on stage2-exit (board/stories/stage2-exit.md). It drops stage2-exit's check that the next stage stays blocked: no epic names retire-exit in depends_on. Each fix the exit finds is a new story on the backlog, fix: true where it changes behaviour, never a second story under retire-exit, which X1 forbids.
Steps, in X4's order:
1. Lead: start once unblock readies this story: loop-exit, port-frame and bash-retired have left the board, and no story PR of theirs is open.
2. Lead: if `swarm.sh next` prints `retro v<x.y.z>`, go through it with the user first (next's step). When it prints `release`, cut it with `swarm.sh merge --release`. When it prints no `release` because the last patch is already tagged, use that tag, if every commit on main since it is board-only: `git log --oneline v<tag>..origin/main -- . ':!board/'` prints nothing. Check the tag has the four binaries, SHA256SUMS and an attestation, and that prerelease is on the tag's commit. Name the tag and its commit here: the epic's 'last v0.32.x' is a tag after v0.38.0 now.
3. Lead: on that tag, after `gh api rate_limit`, dispatch once each: `gh workflow run diff-run.yml --ref v<tag> -f stage=4` (from v0.31.2, with scripts/allow/stage-1/ to stage-4/; a missing stage-4/ is skipped, tests/diff_allow.py:244-252), and `gh workflow run speed.yml --ref v<tag> -f base=v0.31.2`. speed.yml's self-check step runs only when its timing step passed (.github/workflows/speed.yml:78-82). So when the timing step failed on SLOWER rows alone, run `gh workflow run speed.yml --ref v<tag> -f base=v<tag>` once more, the tree against itself, for its self-check. Record here, by board PR:
- each run's URL, commit and conclusion, and each step's conclusion;
- each differing fixture, with the merged fix: true story or allow entry that explains it, or 'not explained';
- each allow entry whose hunks no longer apply;
- the speed row of every command tests/speed_list.txt lists on the tag (median wall time and process starts, both trees), and each SLOWER row;
- the conclusion of ci.yml's push run on the tag's commit (`gh run list --workflow ci.yml --commit <commit> --event push`), whose test job runs bash-retired's test;
- the three counts of step 4, with the commands that took them.
4. Lead: take the three counts on the tag with these commands, always. Put the count bash-retired's last PR quotes beside them, never in their place. They cover bin/, hooks/, cmd/ and internal/, what a user's install runs. They leave out the wrappers bin/swarm.sh, bin/binary.sh (added by the user's yes of 2026-12-29), hooks/*.sh and bin/gh-shim/gh (the epic's exception), and *_test.go and testdata/, which only contributors run, as they run tests/ (HLD:103) and scripts/ (HLD:105). tests/, scripts/, templates/ and .github/ are outside the four folders.
Lines of bash and of Python. Bash is a .sh file or a file whose first line is a sh or bash shebang; Python is a .py file or a python shebang. Run in bash:
```bash
git ls-tree -r --name-only v<tag> -- bin hooks cmd internal | grep -v -E '^(bin/swarm\.sh|bin/binary\.sh|hooks/[^/]*\.sh|bin/gh-shim/gh)$|_test\.go$|/testdata/' | while read -r f; do first="$(git show "v<tag>:$f" | sed -n 1p)"; case "$f" in *.sh) k=bash ;; *.py) k=python ;; *) case "$first" in '#!'*python*) k=python ;; '#!'*sh*) k=bash ;; *) continue ;; esac ;; esac; echo "$k $(git show "v<tag>:$f" | wc -l | tr -d ' ') $f"; done | awk '{print; n[$1]+=$2} END {print "total bash", n["bash"]+0; print "total python", n["python"]+0}'
```
python3 start sites. List every line naming python:
```bash
git grep -n python v<tag> -- bin hooks cmd internal ':!bin/swarm.sh' ':!hooks/*.sh' ':!bin/gh-shim/gh' ':!*_test.go' ':!*/testdata/*'
```
Sort each line as a start or name-only. A start is an exec of python3 or python (by name or by path), a shell line that runs it, or the constant or variable a start uses as its program. Name-only is a comment, a message or any other string. The count is the starts; list the name-only lines too. On main 3f2bebbc (2026-12-07) the one Go start is doctor's `python3 --version` (internal/adapter/store/store.go:399, run for cmd/swarm/doctor.go:64): it counts.
Each count must be 0. Beside them, for the user's read: each wrapper's line count (`git show v<tag>:<file> | wc -l`), and each wrapper, *_test.go and testdata file naming python with its count (`git grep -c python v<tag> -- bin/swarm.sh 'hooks/*.sh' bin/gh-shim/gh '*_test.go' '*/testdata/*'`).
5. Lead: any of these holds the exit and the stable move:
- a difference marked not explained, or a stale allow entry;
- a SLOWER row: over v0.31.2 by more than 20% and at least 100 ms (tests/speed_run.sh:28-31,49-50);
- a count above 0;
- ci.yml's push run on the tag's commit not green;
- a run cancelled or timed out, or run on another commit; a step that failed for any cause but differing fixtures or SLOWER rows; a step skipped other than diff-run.yml's two pull-request steps, which a dispatch skips by design, and speed's self-check after a SLOWER-only failure; a NOT-COUNTED, UNKNOWN, TIMEOUT, RUNAWAY, STUCK, RUNNER-FAIL or BUILD-FAIL row; a fixture or listed command with no result; a self-check that did not pass.
Each becomes a story of its own on the backlog, fix: true where it changes behaviour. Once they merge, go back to step 2 for a new tag, and take steps 3 and 4 again on it. In the dated go the user may waive only a differing fixture or a SLOWER row, each by name. Nothing else can be waived: a count above 0 needs the user's edit to the epic's Done when, and a run error needs a new run.
6. Dropped (one machine, below).
7. Lead: on the tag, run the shadow check (below) in this project, and record its output and the stub's log here. **You:** read the figures of steps 3 and 4. Agree scripts/allow/stage-4/; if no story added that folder, the agreed list is 'none'. Name each item of step 5 you waive. Then say go. A line in the stub's log holds the go, and cannot be waived.
The shadow check. On a Mac, /usr/bin holds python3 beside tools swarm.sh needs, so python3 cannot leave PATH. The check puts a python3 that logs and fails first on PATH, as HLD goal 1 phrases it (HLD:60) and tests/nopy_test.sh does. Make /tmp/nopy/python3, executable, whose three lines are `#!/bin/sh`, `echo "$0 $*" >> /tmp/nopy/calls` and `exit 1`, and copy it to /tmp/nopy/python. Remove /tmp/nopy/calls. Run `PATH=/tmp/nopy:$PATH swarm.sh status`, then `PATH=/tmp/nopy:$PATH swarm.sh doctor`; doctor's own result is read, not judged. Then `cat /tmp/nopy/calls` must print nothing (a missing file passes). A start by absolute path escapes the stub, as it escapes nopy_test.sh: step 4's count catches that one.
8. Lead: before stable moves, make an empty folder and, with `CLAUDE_CONFIG_DIR` set to it, add the stable marketplace and install swarm-dev@swarm-dev. Record `claude plugin list` there, which shows the old stable's version, so the check after the move is a real update.
9. Lead: run `git ls-remote origin stable prerelease` and `git rev-parse v<tag>^{commit}`. Record stable's commit here as the rollback target, before anything moves. Move stable to the tag's commit with `gh api -X PATCH repos/ashourixyz/swarm-dev/git/refs/heads/stable -f sha=<commit> -F force=false`, a fast-forward: GitHub refuses anything else (.github/workflows/release.yml:198-205). The user runs it, or the lead runs it with the user present: at stage 1, auto mode refused the lead's push and the user pushed it (b64c30a3). Then run `git ls-remote origin stable prerelease` again: both must be on the tag's commit. These are git refs: no Terraform manages them.
10. Lead: in the throwaway config, run `claude plugin marketplace update swarm-dev` and `claude plugin update swarm-dev@swarm-dev`. That copy's `bin/swarm.sh version` must print the tag. Then run step 7's shadow check with that copy's bin/swarm.sh, record both outputs and the stub's log here, and remove the folder.
If the update fails, or `swarm.sh status` fails with python3 on PATH: the lead moves stable back to the commit step 9 recorded (step 9's command with that commit and force=true, the user present), and `git ls-remote origin stable` must show it. Step 10's two update commands run again in the throwaway config, whose `swarm.sh version` must then print the old stable's version, pasted here (HLD:204-205). The exit stays open, and the fix is a fix: true story. If only the shadow check fails, stable stays, since the old stable needs python3 too. The exit stays open, and the fix is a fix: true story.
11. Lead: quote the user's go here with its date, each item it waives, and the user's answer to each 'user:' question of this plan. Then `swarm.sh finish stage4-exit`, a board PR, landed with `swarm.sh merge --board`.
12. Lead: after it merges, `swarm.sh finish retire-exit`, a board PR. Its body quotes the go with its date and says the freeze is lifted. Nothing in code holds the freeze (HLD:349-354): from that merge, main takes any change, and the first that is not a fix makes `next` ask for a minor and its retro. Once no epic names the v0.32 HLD, next prints `hld 2026-11-18-swarm-dev-v0-32-go-rewrite` (bin/lib/board.sh:681-683; commands/swarm.md:635): that finish is next's step, not this story's.
After each update, the lead and the user run `swarm.sh version` once before other work.

**One machine (2026-12-27):** the user said swarm-dev is developed on this machine only, so no exit step uses a second Mac. The lead checks the stable update here instead, in a throwaway `CLAUDE_CONFIG_DIR`: it installs swarm-dev@swarm-dev at the old stable before the move, updates it after, and reads the version.

**Done when:**
- (1) Step 2's tag has four binaries, SHA256SUMS and an attestation. `git ls-remote origin stable prerelease` shows both refs on its commit, and this file records stable's commit from before the move. (2) This file records the three counts on the tag's commit, each 0, taken with step 4's commands over bin/, hooks/, cmd/ and internal/, leaving out only the wrappers, *_test.go and testdata/. Its sorted list has no start of python3, doctor's `python3 --version` in internal/adapter/store/store.go included. Each wrapper's line count, and each wrapper, test and testdata file naming python, are listed beside the counts, with bash-retired's quoted count. (3) It records each run of step 3 by URL. Each completed on the tag's commit with no step skipped, except diff-run.yml's two pull-request steps, which a dispatch skips, and speed's self-check after a SLOWER-only failure, which the second speed run then passed. Every fixture has a result, and every command tests/speed_list.txt lists has a row with process starts counted on both trees. Each run's conclusion is success, or its only failures are differing fixtures and SLOWER rows that the user's dated go waives by name. No difference is marked not explained without such a waiver. ci.yml's push run on the tag's commit is green. (4) It quotes the user's go with its date. The go agrees scripts/allow/stage-4/ or names it absent. It holds step 7's shadow check from the trial, with an empty stub log. (5) It holds the throwaway config's output on swarm-dev@swarm-dev after the stable move: `swarm.sh version` printing the tag, and the shadow check's `swarm.sh status` report and `swarm.sh doctor` run with an empty stub log. (6) The finish PRs for stage4-exit and then retire-exit have merged, and the second one's body says the freeze is lifted. `git show origin/main:board/epics/retire-exit.md` then fails.

## The record (2026-12-29)

**Tag:** v0.50.0, commit `de3aea1bea75b01a600e7d9e45a396c96cc610f0`. Its release holds the four binaries and SHA256SUMS; each binary matches SHA256SUMS and is attested. `prerelease` is on that commit. Rollback target, stable's commit before any move: `0df3808fb6b839630f5cb8c373dd0357dc6eeeac` (v0.49.1).

**Compared with v0.49.1, not v0.31.2.** The steps above and the epic say v0.31.2. `scripts/stage-from.txt` has named v0.49.1, the tag stable is on, since #3011, as stage 3's exit did with its own tag.

**Runs, each on the tag's commit:**
- [Differential run](https://github.com/ashourixyz/swarm-dev/actions/runs/52445032351), stage 4: success. All 1644 fixtures in `tests/diff_fixtures_*.sh` gave `same`; none is unexplained. The allow entries in scripts/allow/stage-4/ applied in full: retired-doctor-no-python 2 of 2 hunks, restore-wrapper-binary 497 of 497, arm-lead-reads-go 2 of 2, frame-events-go 19 of 19, frame-go-wire 2 of 2. Its "skipped (in tree a)" line names older entries v0.49.1 already holds. Every step a dispatch does not run was skipped by its own `if:`: the base-against-head pair in the four shards, and in diff-run-repeat the merge fixtures, the base checkout, the PR's fixtures and the `since` fixtures. Step 3's "two pull-request steps" is out of date.
- [Speed](https://github.com/ashourixyz/swarm-dev/actions/runs/52445035472), base v0.49.1: success. All 151 commands in tests/speed_list.txt have an `ok` row counted on both trees; none is SLOWER. Summed medians 65,759 ms to 41,388 ms, process starts 12,359 to 9,295. The self-check passed (5 starts, then 6). It runs in shard 1 alone, by design.
- ci.yml's push run [52444425600](https://github.com/ashourixyz/swarm-dev/actions/runs/52444425600): success. Go and macOS are green on it too.

**The three counts, by step 4's commands:**
- Lines of Python: 0.
- python3 start sites: 0. 103 lines name python and none starts it: 96 are whole-line comments, and the other 7 are a pattern, messages, strings and two trailing comments, listed at the end. `internal/restart/session.go`'s `python3 -I` only recognises the command an older version stored.
- Lines of bash: **880, all in `bin/binary.sh`**. That is above 0, so step 5 holds the exit until the user edits the epic's Done when. #3072's body quotes 0, taken with `bin/binary.sh` left out, and 880 without that. **You:** say whether `bin/binary.sh`, which fetches or builds the swarm binary before any Go can run, counts as a wrapper. The bash-retired plan meant it to; the board PR that would have said so was never made.

Wrapper lines: bin/swarm.sh 171, bin/gh-shim/gh 60, hooks/merge-guard.sh 231, hooks/agent-state.sh 46, hooks/lead-stop.sh 30, hooks/user-caught-reminder.sh 24.

**Shadow check on the tag:** with a failing python3 and python first on PATH, `swarm.sh status` and `swarm.sh doctor` each exited 0 and the stub's log stayed empty.

**Throwaway config before the move:** `claude plugin list` shows `swarm-dev@swarm-dev`, version 0.49.1, enabled.

**Speed rows** (command, v0.49.1 ms, v0.50.0 ms, starts on each):

```
agent_claude_builder 233 145 71 57
agentnames_body 206 207 37 37
archive_session 116 57 24 12
base_pick 131 76 18 13
bg_running_monitor 88 56 33 29
board_pr_cycle 699 479 260 212
brief_plain 67 23 10 5
builder_model_body 108 111 8 8
clean_env_body 129 129 15 15
close_conductor 416 138 85 53
close_idle_review 158 80 22 16
close_review 143 41 29 13
codex_declines 110 53 19 7
codex_review_body 22 22 5 5
config_show 1414 746 121 61
dataset 307 228 128 122
deliver_body 543 544 54 54
dialog 105 45 17 5
drop 2111 1145 508 356
dropped_entry_scan 163 107 36 31
dropped_own_story 126 87 53 48
findings 159 106 66 61
finish 2759 1548 850 648
finished_story_merge 214 72 35 22
fix_main_run 2049 1486 669 629
fix_main_slug_story_planner 111 46 18 5
flow_ci_health 629 476 372 366
flow_cost 240 160 111 105
flow_epic_totals 250 170 82 76
flow_features 152 78 30 24
flow_gh_calls 82 35 13 7
flow_holds 439 324 152 146
flow_idle_slots 264 182 88 82
flow_incidents 191 121 82 76
flow_lead 249 173 85 79
flow_lead_queue 81 35 13 7
flow_merge_ins 553 399 255 249
flow_merges 108 45 11 5
flow_model_fit 259 160 82 76
flow_panes 137 63 11 5
flow_predictions 136 64 11 5
flow_review_loops 196 124 84 78
flow_reviewers 199 127 84 78
flow_run_times 143 64 11 5
flow_sections 79 34 11 5
flow_start_failures 105 50 11 5
flow_tell_refusals 81 35 13 7
flow_test_runs 106 45 11 5
flow_throughput 263 178 89 83
flow_time_in_state 323 209 82 76
frame 710 390 67 37
gate_next_cached 340 140 53 40
gate_next_fix_true 211 92 63 50
gh_shim_pass 19 17 8 8
goal_entry 203 134 88 77
grants_paths 223 140 48 38
handover 153 90 40 28
herdr_events_idle 481 433 33 28
hold 130 64 15 5
hook_caught_lead 4 4 1 1
hook_guard_ls 3 3 1 1
hook_guard_merge 3 3 1 1
hook_idle 12 12 6 6
hook_state_working 10767 10771 501 501
hook_stop 20 20 10 10
hook_stop_agent 6 6 3 3
hook_stop_kept 29 29 10 10
hook_stop_step 4 4 1 1
init_fresh 243 109 81 50
intervene 3304 1610 498 168
ladder_reads 891 483 104 54
ladder_step_body 18 21 2 4
lead_block_cleared 300 128 61 45
lead_block_escalated 533 145 141 89
lead_block_impossible 656 285 171 123
lead_noagent_poll 575 163 106 73
lead_prs_poll 778 321 143 117
lead_wait_poll 316 134 98 79
log_finding 3598 1221 484 131
login_expired 96 58 17 12
longest_child 148 90 52 42
merge_direct 515 335 225 207
moved 1042 548 91 46
mtime 90 51 10 5
next 198 48 20 7
next_board 270 71 19 6
next_large_board 158 45 19 6
next_pane_body 160 165 79 79
oosf_next 192 56 22 9
outcomes 215 140 60 54
pane_stop 321 286 52 47
plan_unasked 112 47 17 5
policy_roles 2640 1258 401 201
prompt_lines 210 86 38 26
pull_board_reconcile 618 335 129 93
rate_backoff 2327 2232 102 97
reconcile_merged 577 124 106 53
release_check_more 291 180 68 57
resend_box 170 69 41 29
resend_delivery 225 101 41 29
reset 125 50 19 5
restart_manual 287 201 96 86
restart_session_body 23 22 3 3
restart_took 181 121 67 57
retro_default_tag 138 87 35 30
retro_lists 169 110 35 30
retro_sections 75 41 17 12
review 823 403 163 77
review_brief_stacked 161 65 18 5
review_head 2296 1390 622 496
review_next_round2 140 61 41 27
review_pass_body 29 29 5 5
review_round_kept 358 191 31 16
rules_review_r1 162 65 18 5
screen_tell_typed 140 67 29 16
session_state_waiting 229 82 31 15
session_took_log 210 158 40 27
sign_clean 126 89 39 35
stage_next_held 374 97 48 27
stall_reads 296 188 149 132
stall_skipped 165 112 38 34
start_conduct 197 136 83 71
status 232 50 20 6
status_agents 557 127 98 65
status_board 443 72 27 5
status_large_board 223 91 19 5
step_up_findings 271 169 99 86
story_env_body 83 35 11 5
story_stacked_one 240 170 100 88
stuck_rows_blocked 230 89 37 25
swarms 133 82 20 16
tell_body 52 55 23 25
test_running_pane 95 60 36 31
tidy 162 83 43 30
tidy_worktrees 183 107 49 43
top_rung_hold_refused 290 162 40 25
top_rung_since_body 21 23 2 4
trusted_git 70 36 11 6
turn_over_ended 252 86 51 31
unblock 127 77 48 38
unblock_scan 184 115 35 25
update_checkout 53 52 11 9
upgrade_move 963 832 273 256
usage 115 63 10 5
usage_estimate 143 45 25 13
version_newer 23 19 4 2
wait_idle 144 99 42 37
wait_pr_green 182 129 74 69
watch_finished 136 84 26 22
watch_waiting 178 113 33 29
where 213 73 33 21
```

Wrappers, tests and testdata that name python, with their line counts (473 lines in 172 files):

```
bin/swarm.sh:1
cmd/swarm/bg_running_test.go:1
cmd/swarm/guard_version_test.go:1
cmd/swarm/lead_stop_test.go:2
cmd/swarm/reconcile_arms_test.go:4
cmd/swarm/restart_session_test.go:2
cmd/swarm/tell_test.go:1
cmd/swarm/upgrade_start_test.go:1
hooks/merge-guard.sh:1
hooks/user-caught-reminder.sh:1
internal/adapter/store/store_test.go:9
internal/agentenv/args_test.go:1
internal/agentenv/restore_env_test.go:2
internal/agentenv/restore_test.go:10
internal/agentstate/idle_test.go:1
internal/agentstate/testdata/decide.json:1
internal/allowrule/allowrule_test.go:1
internal/brief/testdata/review_green/record.sh:1
internal/cihealth/flaky_test.go:3
internal/cihealth/reads_test.go:3
internal/cihealth/testdata/flaky.json:1
internal/cihealth/testdata/reads.json:1
internal/cihealth/testdata/time.json:1
internal/cihealth/testdata/window.json:1
internal/cihealth/time_test.go:4
internal/cihealth/window_test.go:3
internal/clock/clock_test.go:3
internal/clock/compare_test.go:5
internal/clock/testdata/py/clock.json:1
internal/clock/zone_test.go:2
internal/dataset/dataset_test.go:2
internal/dataset/git_test.go:1
internal/dataset/records_test.go:2
internal/dataset/testdata/git.json:1
internal/eventsoutcome/compare_test.go:4
internal/eventsoutcome/testdata/py/outcome.json:1
internal/faillines/names_test.go:2
internal/faillines/testdata/names.json:1
internal/flowcost/rungs_test.go:2
internal/flowcost/testdata/rungs.json:1
internal/ghcache/compare_test.go:3
internal/ghcache/records_compare_test.go:2
internal/ghcache/testdata/py/cache.json:1
internal/ghcache/testdata/py/records.json:1
internal/guard/fields_test.go:1
internal/guard/shell_test.go:2
internal/guard/testdata/mergerules.json:33
internal/guard/testdata/shell.json:4
internal/guard/verdict_test.go:6
internal/handover/copy_test.go:2
internal/handover/handover_test.go:3
internal/handover/names_test.go:2
internal/handover/notes_test.go:1
internal/handover/slugs_test.go:2
internal/handover/testdata/notes.json:1
internal/hookinput/hookinput_test.go:6
internal/hookinput/testdata/cases.json:3
internal/idleslots/board_test.go:1
internal/idleslots/spans_test.go:1
internal/idleslots/sweep_test.go:2
internal/idleslots/testdata/spans.json:1
internal/leadqueue/board_test.go:5
internal/leadqueue/noagent_test.go:1
internal/leadqueue/testdata/board.json:1
internal/leadqueue/testdata/noagent.json:1
internal/leadqueue/testdata/waits.json:1
internal/leadqueue/waits_test.go:4
internal/leadstart/testdata/fixrun/record.sh:2
internal/leadstop/started_test.go:2
internal/leadstop/verdict_test.go:1
internal/merge/behind_test.go:1
internal/merge/contents_test.go:2
internal/merge/dropped_counts_test.go:1
internal/merge/dropped_edits_test.go:1
internal/merge/expected_test.go:2
internal/merge/files_test.go:1
internal/merge/fixed_test.go:16
internal/merge/gh_test.go:11
internal/merge/globs_test.go:4
internal/merge/head_test.go:1
internal/merge/mainpoll_test.go:6
internal/merge/mainwait_test.go:1
internal/merge/pages_test.go:1
internal/merge/pollcache_cmd_test.go:1
internal/merge/pollcache_test.go:1
internal/merge/pyexport_test.go:1
internal/merge/pyvalues_test.go:7
internal/merge/queue_test.go:1
internal/merge/queued_test.go:2
internal/merge/reads_test.go:12
internal/merge/rerun_test.go:8
internal/merge/route_test.go:1
internal/merge/rules_test.go:14
internal/merge/stop_test.go:1
internal/merge/testdata/pyexport.json:1
internal/merge/testdata/workflows/ci.yml:1
internal/merge/triggers_test.go:10
internal/mergeins/git_test.go:4
internal/mergeins/testdata/git.json:1
internal/outcomesjoin/phases_test.go:1
internal/outcomesrows/testdata/logs/README.md:1
internal/outcomesrows/testdata/steps/README.md:1
internal/panes/listed_test.go:1
internal/panes/plan_word_test.go:1
internal/panes/session_test.go:1
internal/panes/testdata/session.json:1
internal/plugin/newer_test.go:3
internal/plugin/testdata/install.json:1
internal/plugin/testdata/newer.json:1
internal/plugin/testdata/repo/answers:1
internal/prqueue/testdata/repos/README.md:1
internal/pyfmt/add_minutes_test.go:5
internal/pyfmt/floats_test.go:4
internal/pyfmt/numbers_test.go:4
internal/pyfmt/testdata/floats.json:1
internal/pyfmt/testdata/numbers.json:1
internal/pyfmt/testdata/time.json:1
internal/pyfmt/time_test.go:19
internal/pyjson/compare_test.go:15
internal/pytext/compare_test.go:12
internal/pytext/testdata/text.json:1
internal/pytext/text_test.go:6
internal/questionwaits/testdata/record.sh:1
internal/recurring/boardlog_test.go:1
internal/recurring/git_test.go:1
internal/recurring/recurring_test.go:2
internal/release/agents_test.go:1
internal/release/check_test.go:1
internal/release/testdata/upgrade.json:1
internal/release/upgrade_test.go:1
internal/report/findings_compare_test.go:1
internal/report/fixes_compare_test.go:1
internal/report/gh_compare_test.go:2
internal/report/logs_compare_test.go:3
internal/report/merged_compare_test.go:3
internal/report/rework_compare_test.go:1
internal/report/text_compare_test.go:3
internal/resend/rows_test.go:1
internal/restart/recorded_test.go:2
internal/restart/restart_test.go:1
internal/restart/session_test.go:13
internal/restart/start_test.go:2
internal/restart/testdata/restart/record.sh:2
internal/resumestart/resumestart_test.go:2
internal/reviewers/codex_test.go:1
internal/reviewers/splits_test.go:3
internal/reviewers/testdata/codex.json:1
internal/reviewers/testdata/splits.json:1
internal/reviewloops/loops_test.go:2
internal/reviewloops/testdata/loops.json:1
internal/sections/flow_predictions_test.go:1
internal/sections/retro_events_test.go:2
internal/sections/retro_notes_test.go:3
internal/sections/testdata/events.json:1
internal/sections/testdata/notes.json:1
internal/stacked/lines_test.go:2
internal/stall/stall_test.go:1
internal/startcheck/startcheck_test.go:1
internal/telldeliver/deliver_test.go:1
internal/tellrounds/rounds_test.go:3
internal/testrun/testrun_test.go:1
internal/throughput/builds_test.go:4
internal/throughput/testdata/builds.json:1
internal/touchesrows/files_compare_test.go:1
internal/touchesrows/text_compare_test.go:1
internal/trust/trust_test.go:1
internal/upgradeclosed/closed_test.go:9
internal/upgradeflags/testdata/flags.json:1
internal/upgradeone/upgradeone_test.go:1
internal/upgraderun/testdata/detach.json:1
internal/upgradestate/state_test.go:1
internal/workspaces/testdata/record.sh:1
```

The 7 lines naming python that are not whole-line comments, none a start:

```
internal/guard/mergerules.go:32: mergeRulesInterpreter = regexp.MustCompile(`^(?:python[0-9.]*|node|perl|ruby|php|deno|bun|osascript)$`)
internal/merge/pyvalues.go:55: ErrNotJSON = errors.New("not JSON as python3's json.loads reads it")
internal/merge/route.go:345: t = 0 // -0.0 is python's 0
internal/restart/session.go:16: sessionPython = "python3 -I"
internal/restart/session.go:23: sessionProgram = 0 // python3, then -I; or, past env, the binary, then _restore
internal/startcheck/startcheck.go:213: return "python3 could not parse it"
internal/startcheck/startcheck.go:217: return "python3 could not parse it"
```

The 96 comment lines:

```
bin/binary.sh:775
cmd/swarm/agent.go:50
cmd/swarm/agent.go:267
cmd/swarm/agent_where.go:70
cmd/swarm/bridge.go:279
cmd/swarm/bridge.go:359
cmd/swarm/finished.go:41
cmd/swarm/goal_entry.go:38
cmd/swarm/lead_stop.go:106
cmd/swarm/longest_child.go:15
cmd/swarm/resend_box.go:38
cmd/swarm/session_log.go:28
cmd/swarm/session_mtime.go:41
cmd/swarm/session_state.go:45
cmd/swarm/session_took.go:47
cmd/swarm/signals.go:333
cmd/swarm/stall.go:28
cmd/swarm/stall.go:68
cmd/swarm/status_agents.go:30
cmd/swarm/stuck_kinds.go:52
cmd/swarm/tzrule.go:5
cmd/swarm/upgrade_start.go:10
cmd/swarm/upgrade_start.go:14
cmd/swarm/wait.go:57
internal/agentenv/args.go:100
internal/agentstate/decide.go:40
internal/agentstate/idle.go:59
internal/boardpr/publish.go:66
internal/cihealth/reads.go:15
internal/clock/zone.go:9
internal/clock/zone.go:18
internal/dataset/records.go:477
internal/findings/findings.go:7
internal/flowcost/rungs.go:331
internal/guard/shell.go:19
internal/hookinput/hookinput.go:2
internal/hookinput/hookinput.go:3
internal/hookinput/hookinput.go:8
internal/hookinput/hookinput.go:9
internal/hookinput/hookinput.go:41
internal/hookinput/hookinput.go:48
internal/hookinput/hookinput.go:53
internal/hookinput/hookinput.go:58
internal/hookinput/hookinput.go:90
internal/hookinput/hookinput.go:91
internal/leadqueue/board.go:390
internal/leadstop/started.go:64
internal/leadstop/started.go:178
internal/leadstop/started.go:321
internal/leadstop/started.go:347
internal/leadstop/started.go:348
internal/leadstop/started.go:398
internal/leadstop/verdict.go:44
internal/leadstop/verdict.go:45
internal/leadstop/verdict.go:61
internal/merge/expected.go:471
internal/merge/pyvalues.go:61
internal/merge/pyvalues.go:65
internal/merge/pyvalues.go:66
internal/merge/route.go:281
internal/merge/route.go:304
internal/merge/route.go:328
internal/next/report.go:75
internal/next/report.go:396
internal/outcomesjoin/phases.go:9
internal/outcomesjoin/phases.go:98
internal/outcomesrows/outcomesrows.go:157
internal/plugin/newer.go:14
internal/prqueue/repos.go:5
internal/pyfmt/export.go:10
internal/pyfmt/floats.go:444
internal/pyfmt/numbers.go:59
internal/pyfmt/numbers.go:189
internal/pyfmt/time.go:46
internal/pyfmt/time.go:52
internal/recurring/recurring.go:6
internal/report/rework.go:161
internal/report/text.go:329
internal/resend/box.go:27
internal/restart/session.go:14
internal/restart/session.go:55
internal/resumestart/resumestart.go:31
internal/sections/flow_holds.go:295
internal/sections/flow_predictions.go:152
internal/sections/flow_predictions.go:210
internal/sections/flow_predictions.go:281
internal/sections/flow_predictions.go:319
internal/sections/flow_predictions.go:322
internal/sections/flow_reviewers.go:72
internal/sections/flow_test_runs.go:83
internal/stacked/lines.go:256
internal/startcheck/startcheck.go:209
internal/tellrounds/rounds.go:231
internal/upgrade/list.go:206
internal/usage/usage.go:16
internal/usage/usage.go:497
```

## The go and the move (2026-12-29)

**The user's go, 2026-12-29:** asked "Do you agree to the 5 changes, to counting bin/binary.sh as a wrapper, and to moving stable from v0.49.1 to v0.50.0, with a force-push back to v0.49.1 if the update fails?", the user answered "yes". The 5 changes are scripts/allow/stage-4/'s entries, so that list is agreed. Nothing is waived. With `bin/binary.sh` left out as a wrapper, the count of bash is 0.

**The locked ruleset:** the first try, step 9's `gh api -X PATCH`, was refused: ruleset 27812633 locks `stable`. `swarm.sh stable v0.50.0` exited 0 and printed the three commands. Asked whether the lead may turn that rule off, move `stable` and turn it straight back on, and do the same to move back if the update fails, the user answered "yes" the same day.

**The move:** `stable` went from `0df3808fb6b839630f5cb8c373dd0357dc6eeeac` to `de3aea1bea75b01a600e7d9e45a396c96cc610f0`, a fast-forward. `swarm.sh stable --after v0.50.0` exited 0: "stable and prerelease are on v0.50.0's commit de3aea1bea75b01a600e7d9e45a396c96cc610f0, and the locked ruleset is active". `git ls-remote origin stable prerelease` showed both on it.

**The throwaway config after the move:** `claude plugin marketplace update swarm-dev`, then `claude plugin update swarm-dev@swarm-dev`: "updated from 0.49.1 to 0.50.0 for scope user". `claude plugin list` showed 0.50.0, enabled, and that copy's `swarm.sh version` printed `swarm-dev 0.50.0`. The shadow check on that copy: `swarm.sh status` exit 0, `swarm.sh doctor` exit 0 with every line `ok`, and the stub's log empty. `swarm.sh status` with the real python3 on PATH also exited 0. The folder is removed.
