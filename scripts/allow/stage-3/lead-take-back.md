---
story: lead-take-back
kind: stage
---

# usage names swarm.sh lead --take-back

The story adds `swarm.sh lead --take-back`, the one typed command that takes the lead back, so swarm.sh's usage gains its line after `swarm.sh lead`'s.
The fixture is `usage`.

## usage stdout

```diff
 #   swarm.sh lead                                           this Claude session (CLAUDE_CODE_SESSION_ID, with CLAUDE_PID and its start) takes the board's lead file, .swarm/lead/leads.tsv, or prints that it leads already or was superseded; logs a lead line only when the lead moves (took, took-over <id>, rekeyed <id>); an agent's session exits 1; no board, no session id or a lead file it cannot read records no lead and exits 0
+#   swarm.sh lead --take-back                               typed by the user, never run by /swarm-dev:swarm or a /loop tick: this session takes the lead back, even from a session that superseded it, and prints the took-back line (or took, already, or superseded when another claim landed after its own); logs took-back <id>; an agent's session, no board, no session id or a lead file it cannot read exits 1 with one line, writing nothing
```
