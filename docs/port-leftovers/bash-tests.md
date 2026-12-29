# What the bash tests check, and what Go already checks

The list is [bash-tests.tsv](bash-tests.tsv), one row for each of the 319 `tests/*_test.sh` files that is not a `diff_*`, `nopy_*` or `speed_*` file (survey-port-tools lists those).
Seconds come from CI run 52529483256 on cb2cdbd1c, one full run.
Lines are counted on the base of this PR.

## Totals by verdict

| verdict | files | lines | seconds |
|---|---|---|---|
| delete | 0 | 0 | 0 |
| go | 25 | 6205 | 997 |
| keep | 294 | 72394 | 5976 |
| all | 319 | 78599 | 6973 |

Rows by `sure`: 30 `checked`, 289 `guess`.
Every `guess` row is `keep`, as the story requires, and its `why` starts with `leans delete: `, `leans go: ` or `leans keep: `, the way its reader leaned: 70 lean delete, 125 lean go, 94 lean keep.
A `checked` row has no `leans` text.
Reading the 195 rows that lean delete or go is the next step before any file goes.

## What became of the delete rows

No row is `delete`.
Fifteen rows went through a break in a scratch copy, and on nine of them (merge_main_ci, merge_queue, merge_protected_hold, retire_fixes_ancestry, dropped_lines, wait_past, fail_lines, merge_requeue, usage_estimate) the bash test and a named Go test both failed on a break of the rule.
Each codex round then found, for one of them, a call that wires the rule into the command which only the bash test checks, so each moved to `go`.
That is the finding: Go covers the rules well, and the wiring is the gap, so no bash test is shown deletable yet.
The nine are the first to read: each needs a Go test of its wiring, and then it is `delete`.
The story asks for ten proven `delete` rows; none is. The lead accepted fewer than ten, and this is fewer still, for the reason above.

Rows that were `delete` and are now `go`, because Go covers a rule but the call that wires it into the command is checked only by bash (or was not shown covered):
- tell_note: a break to the `.upgrade` freshness bound failed only the bash test.
- queue_dropped: a break to the cmd/swarm call into the merge waiter failed only the bash test.
- board_worktree_guard: dropping the `story.WorktreeGuard` call from cmd/swarm/story.go fails only the bash test.
- merge_freeze and merge_lock: the Go tests cover each case but not the wiring (no gh call, lock freed after a refusal).
- merge_protected_hold: no Go test covers the hung-read bound (`SWARM_BASE_MOVED_WAIT`).
- retire_fixes_ancestry: no Go test covers the `RefWait` wiring in newFixMain.
- wait_past: the `wait --past` wiring in cmd/swarm/wait.go is checked only by bash.
- usage_estimate: the wait --lead call that passes the readings is checked only by bash.
- roles: the Go scan checks that each policy role has a caller, not that each started role is known to policy.
- lib_path: the bash test also runs the live bin/swarm.sh wrapper (`_archive` with no binary), which no Go test checks.
- dropped_lines, fail_lines, merge_requeue: a rule-level break failed bash and Go, but the wiring was not broken in the proof, so these are `go` until it is.
- wait_poll_loop, close, next_time_limit: a break to the cmd/swarm wiring failed only the bash test.

The pattern: Go covers a rule well, and the call that wires it into the command is checked from outside only.

## The core set (proposed, to keep)

The smallest set that runs each main command end to end through bin/swarm.sh, the hooks and the gh shim, named from the rows, not yet proven minimal:
- `merge_test.sh`, `next_test.sh`, `init_test.sh`, `review_agent_test.sh`, `wait_lead_test.sh`, `tell_queue_test.sh`, `close_test.sh`, `doctor_test.sh`, `where_test.sh`, `wait_pr_test.sh`, `conduct_preflight_test.sh`.
- Hooks (resume_report and user_caught_reminder run the hooks themselves; hooks_json only reads the config): `hooks_json_test.sh`, `guard_forms_test.sh`, `lead_stop_test.sh`, `agent_state_test.sh`, `resume_report_test.sh`, `user_caught_reminder_test.sh`.
- Starters: `binary_dispatch_test.sh`, `binary_fetch_test.sh`, `gh_calls_test.sh`.
- `bin/binary.sh` and the shim have no Go owner, so the `binary_*` rows stay `keep`.

## What the list is unsure of

- 289 of 319 rows are guesses made from a test's header and the Go test names, without reading both bodies.
- The slowest 50 files take 4552 of 6973 seconds (65%, not the 58% the story names, which was counted on another base). Most of them are guesses too.
- The flow-section tests (features, flow_merges, time_in_state and others) have no per-section Go test, so they lean `go`.
- Doc-grep tests (hld_command, plan_epic, swarm_lead_rules, board_readme) have no Go counterpart.
- No row is `delete`, not the ten the story asks for. The lead accepted that: the later stories that read the 195 leaning rows meet the ten.
