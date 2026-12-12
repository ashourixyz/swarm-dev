---
story: next-switch
kind: stage
---

# next and _step run in the binary, and read herdr's agent list once

next and _step move from bash to the binary (cmd/swarm/next.go), and next's bash goes.
What they print stays the same: every next, _step, gate, stage, hook and status fixture's stdout, exit and written board files match.
Their calls change in two ways.

- _step reads herdr's agent list once and answers every later read from it, as next already did.
  So the `herdr agent list` calls bash's _step made for each reader of the list (running_conductors, agent_field, turn_ended, upgrade_sid) go, and each fixture that runs _step and then next makes fewer.
  The `herdr agent read` calls, one per conductor_stop, stay where they were.
  A herdr stub that logs its calls to a file (next_report_status's agents.log) logs fewer list calls the same way.
- next's queued-line reads and its conductor starts run in a bash or a command the binary waits on, where bash ran them in a pipeline element or an `&` job of next's own.
  So their gh and herdr calls, in the same order, move from the background step `[bash <tree>/bin/swarm.sh next] ...` to calls:fg, after the agent read and before the unlisted read.

status's next lines, waiting rows and idle lines run through the binary's `_next-form` entry too.
On a board with a story file no one can read (status_board_unreadable), its read errors are said in the Go's words, `swarm: open <file>: permission denied`, where bash's sed and _reader named them.

The hunks are diff-run's own, from a run of every fixture on Linux.

## ci_gate_next_queued calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## ci_gate_next_queued calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## hook_stop_none calls:fg

```diff
 herdr agent list
-herdr agent list
```

## hook_stop_step calls:fg

```diff
 herdr agent list
 herdr agent list
-herdr agent list
```

## next_report_backlog calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_backlog calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_idle_blocked calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_idle_blocked calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_idle_epic_start calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_idle_epic_start calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_idle_ready calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_idle_ready calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_merge_rule calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_merge_rule calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_mid_edit calls:[bash <tree>/bin/swarm.sh next] gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"

```diff
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_mid_edit calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_mid_edit calls:fg

```diff
^
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

```diff
 gh pr list -R <root>/origin.git --author @me --state open --limit 1000 --json url\,headRefName
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_name_held calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_name_held calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_no_change calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_no_change calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_queued calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
-gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## next_report_queued calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/check-runs\?per_page=100
+gh api --paginate repos/o/r/commits/1111111111111111111111111111111111111111/status\?per_page=100
```

## next_report_reported calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_reported calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_seen calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_seen calls:fg

```diff
 herdr agent list
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_start_fails calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_start_fails calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_started calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_started calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_status calls:fg

```diff
 herdr tab list
 herdr agent list
-herdr agent list
```

```diff
-herdr agent list
-herdr agent list
-herdr agent list
```

## next_report_status file:<root>/agents.log

```diff
 tab list
 agent list
-agent list
```

```diff
-agent list
-agent list
-agent list
```

## next_report_stop_auth calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_stop_auth calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_stop_model calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_stop_model calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_stop_stuck calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_stop_stuck calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_uncollected calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_uncollected calls:fg

```diff
 herdr agent list
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_unlisted calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_unlisted calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_unlisted_cut calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_unlisted_cut calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_unlisted_fails calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_unlisted_fails calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_unlisted_no_list calls:[bash <tree>/bin/swarm.sh next] gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
-gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_report_unlisted_no_list calls:fg

```diff
 herdr agent read w:c --source recent-unwrapped
+gh repo view <root>/origin.git --json nameWithOwner -q .nameWithOwner
+gh pr list -R o/r --state open --json number\,headRefOid\,headRefName\,mergeable -q .\[\]\ \|\ select\(\(.headRefName\ \|\ startswith\(\"story/\"\)\)\ and\ .mergeable\ ==\ \"MERGEABLE\"\)\ \|\ \"\\\(.number\)\ \\\(.headRefOid\)\ \\\(.headRefName\)\"
```

## next_step_collect calls:fg

```diff
 herdr agent list
 herdr agent list
-herdr agent list
```

## next_step_no_agent calls:[bash <tree>/bin/swarm.sh next] gh repo view '' --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view '' --json nameWithOwner -q .nameWithOwner
```

## next_step_no_agent calls:fg

```diff
 herdr agent list
 herdr agent list
+gh repo view '' --json nameWithOwner -q .nameWithOwner
```

## next_step_no_agent_seen calls:[bash <tree>/bin/swarm.sh next] gh repo view '' --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view '' --json nameWithOwner -q .nameWithOwner
```

## next_step_no_agent_seen calls:fg

```diff
^
-herdr agent list
-herdr agent list
```

```diff
 herdr agent list
-herdr agent list
-herdr agent list
-herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
+gh repo view '' --json nameWithOwner -q .nameWithOwner
```

## next_step_plan_epic_working calls:[bash <tree>/bin/swarm.sh next] gh repo view '' --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view '' --json nameWithOwner -q .nameWithOwner
```

## next_step_plan_epic_working calls:fg

```diff
^
-herdr agent list
-herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
+gh repo view '' --json nameWithOwner -q .nameWithOwner
```

## next_step_plan_later_working calls:[bash <tree>/bin/swarm.sh next] gh repo view '' --json nameWithOwner -q .nameWithOwner

```diff
-gh repo view '' --json nameWithOwner -q .nameWithOwner
```

## next_step_plan_later_working calls:fg

```diff
^
-herdr agent list
-herdr agent list
```

```diff
 herdr agent read w:7 --source recent-unwrapped
 herdr agent list
 herdr agent read w:7 --source recent-unwrapped
+gh repo view '' --json nameWithOwner -q .nameWithOwner
```

## next_step_wait_also calls:fg

```diff
^
-herdr agent list
-herdr agent list
```

```diff
 herdr agent list
-herdr agent list
-herdr agent list
-herdr agent list
```

## next_step_wait_auth calls:fg

```diff
^
-herdr agent list
-herdr agent list
```

## next_step_wait_between calls:fg

```diff
^
-herdr agent list
-herdr agent list
```

```diff
 herdr agent list
-herdr agent list
-herdr agent list
-herdr agent list
```

## next_step_wait_model calls:fg

```diff
^
-herdr agent list
-herdr agent list
```

```diff
 herdr agent list
-herdr agent list
```

## next_step_wait_stuck calls:fg

```diff
^
-herdr agent list
-herdr agent list
```

```diff
 herdr agent list
-herdr agent list
```

## status_board_unreadable stderr

```diff
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
-swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
-swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
-swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
-swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
-swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
-swarm: _reader blocked-why: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
```

```diff
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
-sed: can't read <root>/proj/docs/stories/rev-unreadable.md: Permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
+swarm: open <root>/proj/docs/stories/rev-unreadable.md: permission denied
```
