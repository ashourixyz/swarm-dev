---
story: lead-claim-cmd
kind: stage
---

# usage names swarm.sh lead

The story adds `swarm.sh lead`, which takes the board's lead file for this Claude session or prints that it leads already or was superseded, so swarm.sh's usage gains its line after `next`'s.
The fixture is `usage`.

## usage stdout

```diff
 #   swarm.sh next                                           the chain's next step, read from the board (resumable)
+#   swarm.sh lead                                           this Claude session (CLAUDE_CODE_SESSION_ID, with CLAUDE_PID and its start) takes the board's lead file, .swarm/lead/leads.tsv, or prints that it leads already or was superseded; logs a lead line only when the lead moves (took, took-over <id>, rekeyed <id>); an agent's session exits 1; no board, no session id or a lead file it cannot read records no lead and exits 0
```
