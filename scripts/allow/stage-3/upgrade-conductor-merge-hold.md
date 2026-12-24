---
story: upgrade-conductor-merge-hold
pr: 2111
kind: fix
---

# upgrade waits while a merge started from an agent's own pane runs, conductors included

upgrade_round and upgrade_end hold an idle agent of any role, a conductor included, while a swarm.sh merge claim's pid runs under its pane's shell (upgrade_pane_merging), where before only a review agent whose story's PR a live claim named was held.
upg-diff-fixtures' upgrade_merge_hold runs a second upgrade while a stand-in merge claims a PR from the conductor's own pane, its wait ending with the first round.
Before, that conductor was restarted and moved, and the run ended 0; now no key reaches its pane, it is told to carry on, and it is left on 0.21.0 for that merge, so the run fails with exit 1.
So the run's lines, its exit and events.tsv's line for it, its herdr calls and log, its version record and the restart's files all change, and the claude stub counts one call more.

## upgrade_merge_hold stdout

```diff
 
 Release pages: https://github.com/ashourixyz/swarm-dev/releases/tag/v<version> https://github.com/ashourixyz/swarm-dev/releases
 will move: conduct-e
-moved: conduct-e: 0.21.0 to <version>
 b1: already on <version>
 b2: already on <version>
 review-b1: already on <version>
-conduct-e: 0.21.0 -> <version>
-upgrade done: 1 moved, 0 left (exit 0)
---- swarm.sh SWARM_UPGRADE_WAIT_MS=1 upgrade e --foreground: exit 0
+conduct-e: left on 0.21.0: its swarm.sh merge of https://github.com/o/r/pull/8 still ran at the end of the wait
+upgrade stopped (time limit): 0 moved, 1 left (exit 1); not moved: conduct-e
+--- swarm.sh SWARM_UPGRADE_WAIT_MS=1 upgrade e --foreground: exit 1
 --- a round held review-b1 for its merge: yes
 --- its merge at its start: ended
 --- herdr log
```

```diff
 agent prompt w:c swarm.sh upgrade is moving this epic's agents to swarm-dev <version>, restarting each with --resume, so it keeps its context. Write a handover to <project>/.swarm/handover-e-<date>-2.md: each open PR with its review round, what its builder still owes, and any findings you have not sent. Then end your turn: start nothing and run no wait or watch until upgrade tells you to carry on. --wait --until working --until blocked --timeout 60000 
 claude 15
 agent list 
+pane process-info --pane w:c 
+agent list 
+agent list 
 claude 16
+pane process-info --pane w:c 
 agent list 
-pane process-info --pane w:c 
-pane send-keys w:c ctrl+c ctrl+c 
-pane process-info --pane w:c 
-pane run w:c exec /usr/bin/env -i HERDR_ENV=1 HERDR_PANE_ID="$HERDR_PANE_ID" HERDR_TAB_ID="$HERDR_TAB_ID" HERDR_WORKSPACE_ID="$HERDR_WORKSPACE_ID" HERDR_SOCKET_PATH="$HERDR_SOCKET_PATH" HERDR_BIN_PATH="$HERDR_BIN_PATH" /bin/bash <h>/my\ proj/.swarm/launch/conduct-e.1 
-pane wait-output w:c --match swarm: agent environment ready <pid>.1 --timeout 60000 
-agent start conduct-e --kind claude --pane w:c --timeout 60000 -- --resume sc --model opus --effort high --permission-mode auto --disallowedTools Bash(gh pr merge:*) --settings {"env":{"SWARM_AGENT":"conduct-e"}} 
-pane report-agent w:c --source swarm --agent claude --state idle --seq <seq> --agent-session-id sc -- python3 -I <root>/claude-config/swarm-dev/resume/sc.py claude --resume sc --model opus --effort high --permission-mode auto --disallowedTools Bash(gh pr merge:*) --settings {"env":{"SWARM_AGENT":"conduct-e"}} 
+claude 17
 agent get w:c 
-claude 17
-agent prompt w:c swarm.sh upgrade restarted you on swarm-dev <version>. Its swarm.sh is <tree>/bin/swarm.sh: use that path wherever your brief names another. The restart stopped any background command, subagent or monitor you had running (a wait-pr, a codex-review, a watch): start again any you still need. Your handover is <project>/.swarm/handover-e-<date>-2.md. Builders restarted on swarm-dev <version>: none. Left on their old version: none. Carry on where you stopped. --wait --until working --until blocked --timeout 60000 
+claude 18
+agent prompt w:c swarm.sh upgrade did not move you, as a swarm.sh merge you started still runs: ignore its request, and carry on as before, on the version you run. --wait --until working --until blocked --timeout 60000 
 agent list 
 --- versions
 b1: <version>
 b2: <version>
-conduct-e: <version>
+conduct-e: 0.21.0
 review-b1: <version>
 x1: 0.21.0
 --- handovers
```

## upgrade_merge_hold exit

```diff
-0
+1
```

## upgrade_merge_hold files

```diff
-written <root>/claude-config/swarm-dev/resume/sc.argv
-written <root>/claude-config/swarm-dev/resume/sc.py
 written <root>/claude-config/swarm-dev/resume/sr.argv
```

```diff
 written <root>/h/gh.log
-written <root>/h/launch-w:c
 written <root>/h/launch-w:r
```

```diff
+written <root>/h/my proj/.swarm/versions/conduct-e
 written <root>/h/my proj/.swarm/versions/review-b1
```

```diff
-written <root>/h/my proj/.swarm/zdotdir/conduct-e/.zprofile
-written <root>/h/my proj/.swarm/zdotdir/conduct-e/.zshenv
 written <root>/h/my proj/.swarm/zdotdir/review-b1/.zprofile
```

## upgrade_merge_hold file:<root>/h/claude.count

```diff
-17
+18
```

## upgrade_merge_hold file:<root>/h/my proj/.swarm/events.tsv

```diff
 <time>	upgrade	e	w:lead	ok ~~ version=<version>
-<time>	upgrade	e	w:lead	ok ~~ version=<version>
+<time>	upgrade	e	w:lead	failed (exit 1) ~~ version=<version>
```

## upgrade_merge_hold file:<root>/h/my proj/.swarm/versions/conduct-e

```diff
^
+0.21.0
```

## upgrade_merge_hold calls:fg

```diff
 herdr agent list
+herdr pane process-info --pane w:c
+herdr agent list
 herdr agent list
 herdr pane process-info --pane w:c
-herdr pane send-keys w:c ctrl+c ctrl+c
-herdr pane process-info --pane w:c
-herdr pane run w:c exec\ /usr/bin/env\ -i\ HERDR_ENV=1\ HERDR_PANE_ID=\"\$HERDR_PANE_ID\"\ HERDR_TAB_ID=\"\$HERDR_TAB_ID\"\ HERDR_WORKSPACE_ID=\"\$HERDR_WORKSPACE_ID\"\ HERDR_SOCKET_PATH=\"\$HERDR_SOCKET_PATH\"\ HERDR_BIN_PATH=\"\$HERDR_BIN_PATH\"\ /bin/bash\ <root>/h/my\\\ proj/.swarm/launch/conduct-e.1
-herdr pane wait-output w:c --match swarm:\ agent\ environment\ ready\ <pid>.1 --timeout 60000
-herdr agent start conduct-e --kind claude --pane w:c --timeout 60000 -- --resume sc --model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"conduct-e\"\}\}
-herdr pane report-agent w:c --source swarm --agent claude --state idle --seq <seq> --agent-session-id sc -- python3 -I <root>/claude-config/swarm-dev/resume/sc.py claude --resume sc --model opus --effort high --permission-mode auto --disallowedTools Bash\(gh\ pr\ merge:\*\) --settings \{\"env\":\{\"SWARM_AGENT\":\"conduct-e\"\}\}
+herdr agent list
 herdr agent get w:c
-herdr agent prompt w:c swarm.sh\ upgrade\ restarted\ you\ on\ swarm-dev\ <version>.\ Its\ swarm.sh\ is\ <tree>/bin/swarm.sh:\ use\ that\ path\ wherever\ your\ brief\ names\ another.\ The\ restart\ stopped\ any\ background\ command\,\ subagent\ or\ monitor\ you\ had\ running\ \(a\ wait-pr\,\ a\ codex-review\,\ a\ watch\):\ start\ again\ any\ you\ still\ need.\ Your\ handover\ is\ <root>/h/my\ proj/.swarm/handover-e-2026-10-20-2.md.\ Builders\ restarted\ on\ swarm-dev\ <version>:\ none.\ Left\ on\ their\ old\ version:\ none.\ Carry\ on\ where\ you\ stopped. --wait --until working --until blocked --timeout 60000
+herdr agent prompt w:c swarm.sh\ upgrade\ did\ not\ move\ you\,\ as\ a\ swarm.sh\ merge\ you\ started\ still\ runs:\ ignore\ its\ request\,\ and\ carry\ on\ as\ before\,\ on\ the\ version\ you\ run. --wait --until working --until blocked --timeout 60000
 herdr agent list
```
