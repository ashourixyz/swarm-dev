---
story: status-switch
kind: stage
---

# status runs in the binary, and reads herdr's agent list once

swarm.sh status moves from bash to the binary (cmd/swarm/status_cmd.go), and status's bash goes.
What it prints stays the same: every status, stacked and stacked git fixture's stdout, stderr, exit and written files match.
Its calls change in two ways.

- status reads herdr's agent list once and hands that one list to every later read.
  bash's status ran its idle: lines' check through the binary's `_next-form idle-warned`, which read herdr's agent list again for itself.
  So the last `herdr agent list` call of calls:fg goes, in each status fixture that reaches the Next section.
  In status_upgrade one more goes: the Upgrade block's own read (upgrade_status), which bash made through status's herdr wrapper and the `_next-reads` arm now answers from that one list.
- The Stacked section's `gh pr list` reads run in the binary, where bash ran each in a pipeline element of stacked_parent's `$( )`.
  So they move, in the same order, from the background step `[bash <tree>/bin/swarm.sh status] ...` to calls:fg.

The hunks are diff-run's own --draft, from a run of these fixtures on macOS.

## stacked_bad_name calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_bad_name calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_child_local calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_child_local calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_deadline calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_deadline calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_gh_fails calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_gh_fails calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_git_ssh calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_git_ssh calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_git_ssh_command calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_git_ssh_command calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_left_merged calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_left_merged calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/q --state all --json state

```diff
-gh pr list --head story/q --state all --json state
```

## stacked_left_merged calls:fg

```diff
^
+gh pr list --head story/q --state all --json state
+gh pr list --head story/p --state all --json state
```

## stacked_left_open calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_left_open calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/q --state all --json state

```diff
-gh pr list --head story/q --state all --json state
```

## stacked_left_open calls:fg

```diff
^
+gh pr list --head story/q --state all --json state
+gh pr list --head story/p --state all --json state
```

## stacked_merge_parent calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_merge_parent calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_no_builder calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_no_builder calls:fg

```diff
-herdr agent list
-herdr agent list
+gh pr list --head story/p --state all --json state
```

## stacked_parent_branch_gone calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_parent_branch_gone calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_parent_closed calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_parent_closed calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_parent_merged calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_parent_merged calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
```

## stacked_two_children calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/p --state all --json state

```diff
-gh pr list --head story/p --state all --json state
```

## stacked_two_children calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/q --state all --json state

```diff
-gh pr list --head story/q --state all --json state
```

## stacked_two_children calls:[bash <tree>/bin/swarm.sh status] gh pr list --head story/r --state all --json state

```diff
-gh pr list --head story/r --state all --json state
```

## stacked_two_children calls:fg

```diff
^
+gh pr list --head story/p --state all --json state
+gh pr list --head story/r --state all --json state
+gh pr list --head story/q --state all --json state
```

## status_agents calls:fg

```diff
 herdr agent read w1:p8 --source recent-unwrapped
-herdr agent list
```

## status_agents_all calls:fg

```diff
 herdr agent read w1:p8 --source recent-unwrapped
-herdr agent list
```

## status_agents_not_json calls:fg

```diff
 herdr tab list
-herdr agent list
```

## status_backlog calls:fg

```diff
 herdr tab list
-herdr agent list
```

## status_blocked calls:fg

```diff
 herdr tab list
-herdr agent list
```

## status_blocked_all calls:fg

```diff
 herdr tab list
-herdr agent list
```

## status_idle calls:fg

```diff
 herdr tab list
-herdr agent list
```

## status_no_agent_list calls:fg

```diff
 herdr agent list
-herdr agent list
```

## status_question calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
-herdr agent list
```

## status_upgrade calls:fg

```diff
-herdr agent list
-herdr agent list
```
