---
story: status-switch
kind: stage
---

# status runs in the binary, and reads herdr's agent list once

swarm.sh status moves from bash to the binary (cmd/swarm/status_cmd.go), and status's bash goes.
What it prints on stdout stays the same, and so do its exit and the files it writes, on every fixture.
Its calls change, and on two fixtures the words of its errors.

- status reads herdr's agent list once and hands that one list to every later read.
  bash's status ran forms of the binary that read herdr's agent list again for themselves, such as `_next-form idle-warned` for its idle: lines.
  So a later `herdr agent list` call goes from calls:fg in each fixture that runs status past its Agents section.
  In status_upgrade one more goes: the Upgrade block's own read (upgrade_status), which bash made through status's herdr wrapper and the `_next-reads` arm now answers from that one list.
- The Stacked section's `gh pr list` reads run in the binary, where bash ran each in a pipeline element of stacked_parent's `$( )`.
  So they move, in the same order, from the background step `[bash <tree>/bin/swarm.sh status] ...` to calls:fg.
- When next's step cannot be worked out, status stops there and exits 1, as bash's did, and says why in the binary's words, `next: the step could not be worked out: ...`, where bash's `_next-form next-lines:` said it.
  On a board with a story file no one can read, status names the file in one more `swarm: open ...` line where bash's sed named it (lead_noagent_held_unreadable, status_board_unreadable).
- status_body is new, and the base's binary has no status entry: its run there fails with `the binary has no command 'status'`, and its hunks give the entry's output.

The hunks are diff-run's own --draft, from a run of these fixtures on macOS, with bash's sed lines as GNU sed on Linux prints them, as CI's diff-run shows them.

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

## lead_noagent_held_unreadable stderr

```diff
-swarm: open <root>/proj/docs/stories/na-lock.md: permission denied
-sed: can't read <root>/proj/docs/stories/na-lock.md: Permission denied
```

```diff
-swarm: _next-form next-lines: the step could not be worked out: open <root>/proj/docs/stories/na-lock.md: permission denied
+swarm: open <root>/proj/docs/stories/na-lock.md: permission denied
+swarm: next: the step could not be worked out: open <root>/proj/docs/stories/na-lock.md: permission denied
```

## lead_noagent_held_unreadable calls:fg

```diff
 herdr tab list
-herdr agent list
```

## next_report_status file:<root>/agents.log

```diff
 tab list
-agent list
```

## next_report_status calls:fg

```diff
 herdr tab list
-herdr agent list
```

## status_board_unreadable stderr

```diff
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
```

## status_body stdout

```diff
^
+Agents: 0 need a look or are working, 1 idle or done
+  (swarm.sh status --all lists them all)
+
+Waiting on you
+  nothing
+
+Next
+  story a
+  a is ready and belongs to no epic
```

## status_body stderr

```diff
-swarm: the binary has no command 'status'
```

## status_body exit

```diff
-2
+0
```

## status_body calls:fg

```diff
^
+herdr agent list
+herdr pane list
+herdr workspace list
+herdr tab list
+herdr agent read w:1 --source recent-unwrapped
```
