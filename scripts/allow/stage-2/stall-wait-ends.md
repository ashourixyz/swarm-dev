---
story: stall-wait-ends
kind: fix
---

# wait --stall reads herdr's agent list to see whether its agent is gone

Each wait --stall poll of a busy agent, the first one too, now runs `_wait-ends check`, which reads
`herdr agent list` once, so each wait fixture logs one more `herdr agent list` call per poll.
The `wait` usage line names the new exits 6 and 7 and the turn-over end.

## bg_running_async calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_held calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_monitor calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_notified calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_old calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_sidechain calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_sign_cap calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_task_update calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_unheld calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## bg_running_wait_past_cap calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## longest_child calls:fg

```diff
^
+herdr agent list
 herdr agent list
 herdr agent wait w:7 --timeout 1000
+herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
```

## longest_child_background calls:fg

```diff
^
+herdr agent list
 herdr agent list
 herdr agent wait w:7 --timeout 1000
+herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
```

## longest_child_no_info calls:fg

```diff
^
+herdr agent list
 herdr agent list
 herdr agent wait w:7 --timeout 1000
+herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
```

## longest_child_no_ps calls:fg

```diff
^
+herdr agent list
 herdr agent list
 herdr agent wait w:7 --timeout 1000
+herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
```

## longest_child_no_tool calls:fg

```diff
^
+herdr agent list
 herdr agent list
 herdr agent wait w:7 --timeout 1000
+herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
```

## sign_blocked_clear calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
 herdr agent list
+herdr agent list
+herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
```

## sign_blocked_unknown calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
 herdr agent list
+herdr agent list
+herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
 herdr pane process-info --pane w:7
```

## sign_cached calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## sign_clean calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## sign_hang calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## sign_ssh_listed calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## sign_ssh_unlisted calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## sign_uncached calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## stall_busy calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## stall_done2 calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## stall_epoch calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## stall_iso calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## stall_skipped calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
 herdr agent read w:7 --source recent-unwrapped
```

## test_running_no_shell calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:p1 --source recent-unwrapped
 herdr agent read w:p1 --source recent-unwrapped
```

## test_running_other_pane calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:p1 --source recent-unwrapped
 herdr agent read w:p1 --source recent-unwrapped
```

## test_running_pane calls:fg

```diff
^
+herdr agent list
+herdr agent list
 herdr agent list
 herdr agent read w:p1 --source recent-unwrapped
 herdr agent read w:p1 --source recent-unwrapped
```

## usage stdout

```diff
 #   swarm.sh agent <tab> <name> <cwd> <role> <prompt-file>   start one agent in its own pane
 #   swarm.sh story [--strict] <slug>                        build one <board>/stories/<slug>.md; warn when another epic's open story touches the same part (or one that starts with it) of a file or both name the bare file, and with --strict refuse
 #   swarm.sh conduct <epic>|--backlog                       a fresh conductor for one epic, in the workspace <project> · <its parent: epic, else the epic>; --backlog: for the ready stories with no epic, in <project> · backlog
-#   swarm.sh wait [--stall] [--idle] [--past <sha>] <name> [timeout-ms]  block until the agent settles (a review agent: until its findings file exists too); exit 1 at the timeout; exit 4 with "stuck: api error" (an API-error stop wait's resumes did not clear), "stuck: model error (<line>)" (a 400 or 404 that names the model, never resumed) or "stuck: no output for <N>m (<pane>)"; on the usage limit it picks "continue automatically" and waits on; --stall: also exit 3 when a builder stalls; --idle, on a builder's wait (not a conductor's or a review agent's): exit 5 when it ends on anything but idle or done (auth, waiting, gone, stepped up:, stepping up:); --idle on a conductor: also return idle or done, report or not, once its turn is over with no background task live; --past <sha>, on a builder (<name> its story's slug): also exit 0 with "pushed <new sha>" on the first poll its story worktree is clean at another commit that is the PR's head (gh is asked only once the worktree has moved); a short <sha>, a conductor, a review agent, --until-report, --lead or a name with no story or worktree is refused
+#   swarm.sh wait [--stall] [--idle] [--past <sha>] <name> [timeout-ms]  block until the agent settles (a review agent: until its findings file exists too); exit 1 at the timeout; exit 4 with "stuck: api error" (an API-error stop wait's resumes did not clear), "stuck: model error (<line>)" (a 400 or 404 that names the model, never resumed) or "stuck: no output for <N>m (<pane>)"; on the usage limit it picks "continue automatically" and waits on; --stall: also exit 3 when a builder stalls, end with its turn-over done or idle, exit 6 with "ended: ..." once the agent is closed or retired or its story left the board, and exit 7 with "already waiting: ..." when another wait --stall on it runs from the same pane; --idle, on a builder's wait (not a conductor's or a review agent's): exit 5 when it ends on anything but idle or done (auth, waiting, gone, stepped up:, stepping up:); --idle on a conductor: also return idle or done, report or not, once its turn is over with no background task live; --past <sha>, on a builder (<name> its story's slug): also exit 0 with "pushed <new sha>" on the first poll its story worktree is clean at another commit that is the PR's head (gh is asked only once the worktree has moved); a short <sha>, a conductor, a review agent, --until-report, --lead or a name with no story or worktree is refused
 #   swarm.sh wait --until-report conduct-<epic>             block, with no timeout, until the conductor reports, waits on a prompt, is gone or needs a login; exit 4 when stuck, as wait
 #   swarm.sh wait --lead [timeout-ms]                       block until the lead's queue gains a held, escalated or kept story, a green PR in review that waits on the user (merge = human, or merge holds it), a started story with no live agent (no-agent: <slug>, exit: <exit>), a PR whose review agent never started or went (no-review: ...), a failed step-up (step-up failed: ...), a brief still unsent (unsent brief: ...), an agent stuck on a prompt, a dialog, an expired login, an API error or manual mode (prompt: <agent> (<kind>), exit: <exit>), a blocked story whose dependency shares no touches part with it (idle: <story> waits on <dep> ...), or a ready story with no build past queue_minutes (idle: <story> is ready with no build, exit: <exit>), as next prints them, a reviewed green story PR left unmerged past queue_minutes (unmerged: <slug> <PR URL>, ...), a story PR that conflicts with its base (conflict: <slug> <PR URL>, ...), or any other line § The lead in docs/reference-lead.md lists; print each new one
 #   swarm.sh policy <role>                                  print the model and effort for a role
```
