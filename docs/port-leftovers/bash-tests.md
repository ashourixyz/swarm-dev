# What the bash tests check, and what Go already checks

The list is [bash-tests.tsv](bash-tests.tsv), one row for each of the 319 `tests/*_test.sh` files that is not a `diff_*`, `nopy_*` or `speed_*` file (survey-port-tools lists those).
Seconds come from CI run 52529483256 on cb2cdbd1c, one full run.
Lines are counted on the base of this PR.

## Totals by verdict

| verdict | files | lines | seconds |
|---|---|---|---|
| delete | 6 | 2879 | 319 |
| go | 19 | 3326 | 678 |
| keep | 294 | 72394 | 5976 |
| all | 319 | 78599 | 6973 |

Rows by `sure`: 30 `checked`, 289 `guess`.
Every `guess` row is `keep`, as the story requires, and its `why` starts with `leans delete: `, `leans go: ` or `leans keep: `, the way its reader leaned: 70 lean delete, 125 lean go, 94 lean keep.
A `checked` row has no `leans` text.
Reading the 195 rows that lean delete or go is the next step before any file goes.

## What the delete rows are

Six rows are `delete`, and each was read against its Go test.
For each of them (merge_main_ci, merge_queue, retire_fixes_ancestry, dropped_lines, fail_lines, merge_requeue) a break was made in a scratch copy and both the bash test and the named Go test failed (the PR body has the FAIL lines).
So all six `delete` rows are proven by a break, four short of the ten the story asks for.

Ten rows the proofs and the review moved from `delete` to `go`, and three more rows proved `go` (wait_poll_loop, close, next_time_limit; they too fail only in bash when the cmd/swarm wiring breaks), and rows like them are the likeliest mistakes among the `leans delete` rows:
- tell_note: a break to the `.upgrade` freshness bound failed only the bash test.
- queue_dropped: a break to the cmd/swarm call into the merge waiter failed only the bash test.
- board_worktree_guard: dropping the `story.WorktreeGuard` call from cmd/swarm/story.go fails only the bash test.
- merge_freeze and merge_lock: the Go tests cover each case but not the wiring (no gh call, lock freed after a refusal).
- lib_path: the bash test also runs the live bin/swarm.sh wrapper (_archive with no binary), which no Go test checks.
- wait_past: the Go tests call the helpers directly; the wiring of `wait --past` in cmd/swarm/wait.go is checked only by bash.
- merge_protected_hold: no Go test covers the hung-read bound (`SWARM_BASE_MOVED_WAIT`) the bash test exercises.
- usage_estimate: the wait --lead call that passes the readings is checked only by bash.
- roles: the Go scan checks that each policy role has a caller, not that each started role is known to policy.

The pattern: Go covers a rule well, and the call that wires it into the command is checked from outside only.

## The core set (proposed, to keep)

The smallest set that runs each main command end to end through bin/swarm.sh, the hooks and the gh shim, named from the rows, not yet proven minimal:
- `merge_test.sh`, `next_test.sh`, `init_test.sh`, `review_agent_test.sh`, `wait_lead_test.sh`, `tell_queue_test.sh`, `close_test.sh`, `doctor_test.sh`, `conduct_preflight_test.sh`.
- Hooks: `hooks_json_test.sh`, `guard_forms_test.sh`, `lead_stop_test.sh`, `agent_state_test.sh`.
- Starters: `binary_dispatch_test.sh`, `binary_fetch_test.sh`, `gh_calls_test.sh`.
- `bin/binary.sh` and the shim have no Go owner, so the `binary_*` rows stay `keep`.

## What the list is unsure of

- 289 of 319 rows are guesses made from a test's header and the Go test names, without reading both bodies.
- The slowest 50 files take 4552 of 6973 seconds (65%, not the 58% the story names, which was counted on another base). Most of them are guesses too.
- The flow-section tests (features, flow_merges, time_in_state and others) have no per-section Go test, so they lean `go`.
- Doc-grep tests (hld_command, plan_epic, swarm_lead_rules, board_readme) have no Go counterpart.
- Six delete rows are proven by a break, and no more rows are `delete`, not the ten the story asks for. The lead accepted that: the later stories that read the 195 leaning rows meet the ten.
