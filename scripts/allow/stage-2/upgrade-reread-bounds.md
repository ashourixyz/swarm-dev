---
story: upgrade-reread-bounds
kind: stage
---

# usage says upgrade's will move: line comes from herdr's list

The story makes swarm.sh upgrade print its `will move:` line from herdr's list, before the closed check, so the line no longer leaves closed agents out.
upgrade's line in swarm.sh's usage says so.
The fixture is in tests/diff_fixtures_cmds.sh.

## usage stdout

```diff
-#   swarm.sh upgrade [<epic>|backlog] [--foreground]        after claude plugin update: runs detached (log .swarm/upgrade-<version>.log; one per project, a second names it), first printing a will move: line that leaves closed agents out, in rounds: the epic's (backlog: the stories with no epic) conductor writes a handover (.swarm/handover-<epic>-<date>.md) and ends its turn, then each of its Claude agents (every one this project started, with no epic), once idle, is restarted in its pane with --resume on this version (its PATH's swarm.sh this one's; a builder with no session to resume starts fresh, as restart does), a builder not while its Claude review agent is busy on the old version; one still busy after SWARM_UPGRADE_WAIT_MS (2 hours) in all is named and left on its old version; worktrees are never touched; prints each agent's old and new version, exits 1 if any is left
+#   swarm.sh upgrade [<epic>|backlog] [--foreground]        after claude plugin update: runs detached (log .swarm/upgrade-<version>.log; one per project, a second names it), first printing a will move: line from herdr's list, in rounds: the epic's (backlog: the stories with no epic) conductor writes a handover (.swarm/handover-<epic>-<date>.md) and ends its turn, then each of its Claude agents (every one this project started, with no epic), once idle, is restarted in its pane with --resume on this version (its PATH's swarm.sh this one's; a builder with no session to resume starts fresh, as restart does), a builder not while its Claude review agent is busy on the old version; one still busy after SWARM_UPGRADE_WAIT_MS (2 hours) in all is named and left on its old version; worktrees are never touched; prints each agent's old and new version, exits 1 if any is left
```
