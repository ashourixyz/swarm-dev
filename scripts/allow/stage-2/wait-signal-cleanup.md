---
story: wait-signal-cleanup
pr: 1880
kind: fix
---

# wait runs its body in a background subshell, so a signal ends its herdr wait too

wait_command now runs every form but --lead in a subshell started with `&` and waited on at once (wait_stoppable), with INT, TERM and HUP trapped, as main runs a logged command's dispatch.
Each fixture that runs wait makes the same calls in the same order.
What moves is where diff_run places some of them.
bash starts an `&` subshell with SIGINT and SIGQUIT ignored, and the subshell cannot reset them, so every call in it is flagged background, where the base flagged them foreground.
Such a call stays on the foreground path only when each process in its chain was waited on.
A call made from inside a pipeline (`pane_text | pane_stop | cut`, and the like) has a pipeline element in its chain that is not its parent's youngest child, so it becomes a step of its own, labelled with the wait's argv and its first call.

## bg_running_notified calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_notified calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_held calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_held calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_unheld calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_unheld calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_async calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_async calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_monitor calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_monitor calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_task_update calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_task_update calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_wait_past_cap calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_wait_past_cap calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_old calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_old calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_sidechain calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_sidechain calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## bg_running_sign_cap calls:[bash <tree>/bin/swarm.sh wait --stall bg 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## bg_running_sign_cap calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## herdr_events_idle calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
^
+herdr agent list
```

## herdr_events_idle calls:[bash <tree>/bin/swarm.sh wait cx 20000] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## herdr_events_idle calls:fg

```diff
-herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## herdr_events_closed calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
^
+herdr agent list
```

## herdr_events_closed calls:fg

```diff
-herdr agent list
```

## herdr_events_close calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
^
+herdr agent list
```

## herdr_events_close calls:[bash <tree>/bin/swarm.sh wait cx 20000] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## herdr_events_close calls:fg

```diff
-herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## herdr_events_busy calls:[bash <run>/meta/shims/herdr agent list] herdr agent list

```diff
^
+herdr agent list
```

## herdr_events_busy calls:[bash <run>/meta/shims/herdr agent list] herdr agent list #2

```diff
^
+herdr agent list
```

## herdr_events_busy calls:fg

```diff
-herdr agent list
-herdr agent list
```

## longest_child calls:[bash <tree>/bin/swarm.sh wait --stall s-hung 3000] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## longest_child calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## longest_child_background calls:[bash <tree>/bin/swarm.sh wait --stall s-hung 3000] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## longest_child_background calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## longest_child_no_tool calls:[bash <tree>/bin/swarm.sh wait --stall s-hung 3000] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## longest_child_no_tool calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## longest_child_no_info calls:[bash <tree>/bin/swarm.sh wait --stall s-hung 3000] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## longest_child_no_info calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## longest_child_no_ps calls:[bash <tree>/bin/swarm.sh wait --stall s-hung 3000] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## longest_child_no_ps calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## login_expired calls:[bash <tree>/bin/swarm.sh wait a] herdr agent read w:1 --source recent-unwrapped

```diff
^
+herdr agent read w:1 --source recent-unwrapped
```

## login_expired calls:fg

```diff
-herdr agent read w:1 --source recent-unwrapped
```

## login_wait_automated calls:[bash <tree>/bin/swarm.sh wait a] herdr agent read w:1 --source recent-unwrapped

```diff
^
+herdr agent read w:1 --source recent-unwrapped
```

## login_wait_automated calls:fg

```diff
-herdr agent read w:1 --source recent-unwrapped
```

## login_wait_sidechain calls:[bash <tree>/bin/swarm.sh wait a] herdr agent read w:1 --source recent-unwrapped

```diff
^
+herdr agent read w:1 --source recent-unwrapped
```

## login_wait_sidechain calls:fg

```diff
-herdr agent read w:1 --source recent-unwrapped
```

## login_wait_resumed calls:[bash <tree>/bin/swarm.sh wait a] herdr agent read w:1 --source recent-unwrapped

```diff
^
+herdr agent read w:1 --source recent-unwrapped
```

## login_wait_resumed calls:fg

```diff
 herdr agent read w:1 --source recent-unwrapped
-herdr agent read w:1 --source recent-unwrapped
```

## login_wait_bracket calls:[bash <tree>/bin/swarm.sh wait a] herdr agent read w:1 --source recent-unwrapped

```diff
^
+herdr agent read w:1 --source recent-unwrapped
```

## login_wait_bracket calls:fg

```diff
 herdr agent read w:1 --source recent-unwrapped
-herdr agent read w:1 --source recent-unwrapped
```

## screen_wait_dialog calls:[bash <tree>/bin/swarm.sh wait b1 0] herdr agent read w:9 --source recent-unwrapped

```diff
^
+herdr agent read w:9 --source recent-unwrapped
```

## screen_wait_dialog calls:fg

```diff
-herdr agent read w:9 --source recent-unwrapped
```

## screen_wait_waiting calls:[bash <tree>/bin/swarm.sh wait b1 0] herdr agent read w:9 --source recent-unwrapped

```diff
^
+herdr agent read w:9 --source recent-unwrapped
```

## screen_wait_waiting calls:fg

```diff
-herdr agent read w:9 --source recent-unwrapped
```

## screen_wait_clear calls:[bash <tree>/bin/swarm.sh wait b1 0] herdr agent read w:9 --source recent-unwrapped

```diff
^
+herdr agent read w:9 --source recent-unwrapped
```

## screen_wait_clear calls:fg

```diff
-herdr agent read w:9 --source recent-unwrapped
```

## stall_skipped calls:[bash <tree>/bin/swarm.sh wait --stall s-a 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## stall_skipped calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## stall_iso calls:[bash <tree>/bin/swarm.sh wait --stall s-a 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## stall_iso calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## stall_epoch calls:[bash <tree>/bin/swarm.sh wait --stall s-a 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## stall_epoch calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## stall_busy calls:[bash <tree>/bin/swarm.sh wait --stall s-a 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## stall_busy calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## stall_done2 calls:[bash <tree>/bin/swarm.sh wait --stall s-b-done2 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## stall_done2 calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## test_running_pane calls:[bash <tree>/bin/swarm.sh wait --stall tr 1] herdr agent read w:p1 --source recent-unwrapped

```diff
^
+herdr agent read w:p1 --source recent-unwrapped
```

## test_running_pane calls:fg

```diff
 herdr agent read w:p1 --source recent-unwrapped
-herdr agent read w:p1 --source recent-unwrapped
```

## test_running_other_pane calls:[bash <tree>/bin/swarm.sh wait --stall tr 1] herdr agent read w:p1 --source recent-unwrapped

```diff
^
+herdr agent read w:p1 --source recent-unwrapped
```

## test_running_other_pane calls:fg

```diff
 herdr agent read w:p1 --source recent-unwrapped
-herdr agent read w:p1 --source recent-unwrapped
```

## test_running_no_shell calls:[bash <tree>/bin/swarm.sh wait --stall tr 1] herdr agent read w:p1 --source recent-unwrapped

```diff
^
+herdr agent read w:p1 --source recent-unwrapped
```

## test_running_no_shell calls:fg

```diff
 herdr agent read w:p1 --source recent-unwrapped
-herdr agent read w:p1 --source recent-unwrapped
```

## sign_clean calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_clean calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## sign_cached calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_cached calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## sign_uncached calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_uncached calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## sign_ssh_listed calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_ssh_listed calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## sign_ssh_unlisted calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_ssh_unlisted calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## sign_blocked_clear calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_blocked_clear calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped #2

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_blocked_clear calls:fg

```diff
^
 herdr agent list
 herdr agent list
 herdr agent list
-herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## sign_blocked_unknown calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_blocked_unknown calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped #2

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_blocked_unknown calls:fg

```diff
^
 herdr agent list
 herdr agent list
 herdr agent list
-herdr agent read w:7 --source recent-unwrapped
```

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```

## sign_hang calls:[bash <tree>/bin/swarm.sh wait --stall s-sign 1] herdr agent read w:7 --source recent-unwrapped

```diff
^
+herdr agent read w:7 --source recent-unwrapped
```

## sign_hang calls:fg

```diff
 herdr agent read w:7 --source recent-unwrapped
-herdr agent read w:7 --source recent-unwrapped
```
